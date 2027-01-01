package webhook

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
	"github.com/whoisclebs/PaymentDouble/internal/core/storage"
)

func TestDispatcherDeliveryDuplicatesSignatureAndReplay(t *testing.T) {
	type received struct {
		eventID   string
		eventType string
		signature string
		body      string
	}
	var mu sync.Mutex
	var got []received

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, received{
			eventID:   r.Header.Get("X-PaymentDouble-Event-Id"),
			eventType: r.Header.Get("X-PaymentDouble-Event-Type"),
			signature: r.Header.Get("X-PaymentDouble-Signature"),
			body:      string(body),
		})
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	st := storage.NewMemoryStore()
	defer st.Close()
	d := NewDispatcher(st, nil, srv.Client())
	ctx := context.Background()
	d.Start(ctx)
	defer d.Close()

	const secret = "whsec_test_123"
	if err := st.CreateWebhookEndpoint(ctx, &domain.WebhookEndpoint{
		ID:             "ep-1",
		RunID:          "run-wh",
		Provider:       "rede",
		URL:            srv.URL,
		Secret:         secret,
		DelayMs:        25,
		DuplicateCount: 1,
	}); err != nil {
		t.Fatalf("CreateWebhookEndpoint: %v", err)
	}

	if err := d.EnqueueForPayment(ctx, &domain.WebhookEvent{
		RunID:    "run-wh",
		Provider: "rede",
		Type:     "payment.authorized",
		Payment:  &domain.Payment{ID: "p-1", Amount: 1000, Status: domain.StatusAuthorized},
	}); err != nil {
		t.Fatalf("EnqueueForPayment: %v", err)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(got)
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	mu.Lock()
	if len(got) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 deliveries (1 + 1 duplicate), got %d", len(got))
	}
	if got[0].eventID == "" || got[0].eventID != got[1].eventID {
		mu.Unlock()
		t.Fatalf("expected identical event IDs across duplicates, got %q and %q", got[0].eventID, got[1].eventID)
	}
	wantSig := SignPayload(secret, []byte(got[0].body))
	if got[0].signature != wantSig {
		mu.Unlock()
		t.Fatalf("signature mismatch: want %s, got %s", wantSig, got[0].signature)
	}
	firstEventID := got[0].eventID
	mu.Unlock()

	deliveries, err := st.ListWebhookDeliveries(ctx, "run-wh")
	if err != nil || len(deliveries) != 2 {
		t.Fatalf("expected 2 stored deliveries, got %d (err=%v)", len(deliveries), err)
	}

	replayed, err := d.Replay(ctx, "run-wh", deliveries[0].ID)
	if err != nil {
		t.Fatalf("Replay: %v", err)
	}
	if replayed.Attempts != 2 || replayed.Status != "delivered" {
		t.Fatalf("expected attempts=2 delivered, got %+v", replayed)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(got) != 3 || got[2].eventID != firstEventID {
		t.Fatalf("expected 3rd replayed delivery with eventID %s, got %d", firstEventID, len(got))
	}
}
