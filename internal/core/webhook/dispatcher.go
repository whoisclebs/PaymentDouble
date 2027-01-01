package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
	"github.com/whoisclebs/PaymentDouble/internal/core/storage"
)

// FormatFunc formats a canonical WebhookEvent into a provider-specific JSON payload.
// If nil or empty, the dispatcher falls back to the canonical event JSON.
type FormatFunc func(provider string, event *domain.WebhookEvent) ([]byte, string, error)

// Dispatcher manages lightweight in-process scheduled webhook delivery, duplicate emission,
// HMAC-SHA256 signing, and manual replay without Redis or external workers.
type Dispatcher struct {
	store     storage.Store
	client    *http.Client
	formatter FormatFunc

	wake   chan struct{}
	cancel context.CancelFunc
	wg     sync.WaitGroup
	mu     sync.Mutex
	closed bool
}

func NewDispatcher(store storage.Store, formatter FormatFunc, client *http.Client) *Dispatcher {
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Second}
	}
	return &Dispatcher{
		store:     store,
		client:    client,
		formatter: formatter,
		wake:      make(chan struct{}, 1),
	}
}

func (d *Dispatcher) Start(parent context.Context) {
	d.mu.Lock()
	if d.cancel != nil {
		d.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(parent)
	d.cancel = cancel
	d.wg.Add(1)
	d.mu.Unlock()

	go d.loop(ctx)
}

func (d *Dispatcher) Close() {
	d.mu.Lock()
	if d.closed {
		d.mu.Unlock()
		return
	}
	d.closed = true
	cancel := d.cancel
	d.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	d.wg.Wait()
}

func (d *Dispatcher) signal() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *Dispatcher) loop(ctx context.Context) {
	defer d.wg.Done()
	ticker := time.NewTicker(50 * time.Millisecond)
	defer ticker.Stop()

	for {
		d.processDue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-d.wake:
		case <-ticker.C:
		}
	}
}

func (d *Dispatcher) processDue(ctx context.Context) {
	due, err := d.store.ListDueWebhookDeliveries(ctx, time.Now().UTC(), 50)
	if err != nil || len(due) == 0 {
		return
	}
	for _, del := range due {
		if ctx.Err() != nil {
			return
		}
		d.deliver(ctx, del)
	}
}

// EnqueueForPayment schedules webhook deliveries for all endpoints matching event.RunID and event.Provider.
func (d *Dispatcher) EnqueueForPayment(ctx context.Context, event *domain.WebhookEvent) error {
	if event == nil {
		return nil
	}
	rid := domain.NormalizeRunID(event.RunID)
	event.RunID = rid
	if event.ID == "" {
		event.ID = "evt_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:16]
	}
	if event.CreatedAt.IsZero() {
		event.CreatedAt = time.Now().UTC()
	}

	endpoints, err := d.store.ListWebhookEndpoints(ctx, rid, event.Provider)
	if err != nil {
		return err
	}
	if len(endpoints) == 0 {
		return nil
	}

	var payload []byte
	eventType := event.Type
	if d.formatter != nil {
		formatted, customType, err := d.formatter(event.Provider, event)
		if err == nil && len(formatted) > 0 {
			payload = formatted
			if customType != "" {
				eventType = customType
			}
		}
	}
	if len(payload) == 0 {
		payload, err = json.Marshal(event)
		if err != nil {
			return err
		}
	}

	now := time.Now().UTC()
	for _, ep := range endpoints {
		if !endpointMatchesEvent(ep, event.Type, eventType) {
			continue
		}
		total := 1 + max(0, ep.DuplicateCount)
		scheduled := now.Add(time.Duration(max(0, ep.DelayMs)) * time.Millisecond)
		for i := 0; i < total; i++ {
			del := &domain.WebhookDelivery{
				ID:          "whd_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:16],
				EventID:     event.ID,
				EndpointID:  ep.ID,
				RunID:       rid,
				Provider:    strings.ToLower(event.Provider),
				EventType:   eventType,
				URL:         ep.URL,
				Secret:      ep.Secret,
				Payload:     string(payload),
				Status:      "pending",
				Attempts:    0,
				ScheduledAt: scheduled,
				CreatedAt:   now,
			}
			if err := d.store.CreateWebhookDelivery(ctx, del); err != nil {
				return err
			}
		}
	}

	d.signal()
	return nil
}

// Replay re-delivers an existing delivery immediately while preserving its EventID.
func (d *Dispatcher) Replay(ctx context.Context, runID, deliveryID string) (*domain.WebhookDelivery, error) {
	del, ok, err := d.store.GetWebhookDelivery(ctx, runID, deliveryID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.NotFound("webhook delivery not found")
	}
	d.deliver(ctx, del)
	updated, _, err := d.store.GetWebhookDelivery(ctx, runID, deliveryID)
	if err != nil {
		return nil, err
	}
	return updated, nil
}

func (d *Dispatcher) deliver(ctx context.Context, del *domain.WebhookDelivery) {
	del.Attempts++
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, del.URL, bytes.NewBufferString(del.Payload))
	if err != nil {
		del.Status = "failed"
		del.LastError = err.Error()
		_ = d.store.UpdateWebhookDelivery(ctx, del)
		return
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-PaymentDouble-Event-Id", del.EventID)
	req.Header.Set("X-PaymentDouble-Event-Type", del.EventType)
	req.Header.Set("X-PaymentDouble-Provider", del.Provider)
	req.Header.Set("X-PaymentDouble-Delivery-Id", del.ID)
	if del.Secret != "" {
		req.Header.Set("X-PaymentDouble-Signature", SignPayload(del.Secret, []byte(del.Payload)))
	}

	resp, err := d.client.Do(req)
	if err != nil {
		del.Status = "failed"
		del.LastError = err.Error()
		_ = d.store.UpdateWebhookDelivery(ctx, del)
		return
	}
	_ = resp.Body.Close()

	now := time.Now().UTC()
	del.LastStatusCode = resp.StatusCode
	del.DeliveredAt = &now
	if resp.StatusCode >= 200 && resp.StatusCode < 300 {
		del.Status = "delivered"
		del.LastError = ""
	} else {
		del.Status = "failed"
		del.LastError = fmt.Sprintf("http status %d", resp.StatusCode)
	}
	_ = d.store.UpdateWebhookDelivery(ctx, del)
}

// SignPayload computes an HMAC-SHA256 signature formatted as "sha256=<hex>".
func SignPayload(secret string, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

func endpointMatchesEvent(ep *domain.WebhookEndpoint, canonicalType, customType string) bool {
	if len(ep.Events) == 0 {
		return true
	}
	for _, ev := range ep.Events {
		if ev == "*" || strings.EqualFold(ev, canonicalType) || strings.EqualFold(ev, customType) {
			return true
		}
	}
	return false
}
