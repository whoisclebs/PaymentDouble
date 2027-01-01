package storage

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/whoisclebs/PaymentDouble/internal/core/chaos"
	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

type runBucket struct {
	credentials       map[string]*domain.Credential      // provider:clientID
	tokens            map[string]*domain.Token           // provider:token
	cardTokens        map[string]*domain.CardToken       // provider:token
	payments          map[string]*domain.Payment         // provider:paymentID
	paymentByExtTID   map[string]string                  // provider:externalTID -> paymentID
	paymentByRef      map[string]string                  // provider:reference -> paymentID
	charges           map[string]*domain.Charge          // provider:chargeID
	chargesByPayment  map[string][]string                // provider:paymentID -> []chargeID
	refundsByPayment  map[string][]*domain.Refund        // provider:paymentID -> []*Refund
	rules             []*chaos.Rule
	requestLogs       []*domain.RequestLog
	webhookEndpoints  map[string]*domain.WebhookEndpoint // endpointID
	webhookDeliveries map[string]*domain.WebhookDelivery // deliveryID
}

func newRunBucket() *runBucket {
	return &runBucket{
		credentials:       make(map[string]*domain.Credential),
		tokens:            make(map[string]*domain.Token),
		cardTokens:        make(map[string]*domain.CardToken),
		payments:          make(map[string]*domain.Payment),
		paymentByExtTID:   make(map[string]string),
		paymentByRef:      make(map[string]string),
		charges:           make(map[string]*domain.Charge),
		chargesByPayment:  make(map[string][]string),
		refundsByPayment:  make(map[string][]*domain.Refund),
		webhookEndpoints:  make(map[string]*domain.WebhookEndpoint),
		webhookDeliveries: make(map[string]*domain.WebhookDelivery),
	}
}

// MemoryStore is a race-free, in-memory implementation of Store partitioned by runID.
type MemoryStore struct {
	mu   sync.RWMutex
	runs map[string]*runBucket
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		runs: make(map[string]*runBucket),
	}
}

func compositeKey(provider, id string) string {
	return strings.ToLower(provider) + ":" + id
}

func (s *MemoryStore) bucket(runID string) *runBucket {
	rid := domain.NormalizeRunID(runID)
	b, ok := s.runs[rid]
	if !ok {
		b = newRunBucket()
		s.runs[rid] = b
	}
	return b
}

func (s *MemoryStore) getBucket(runID string) (*runBucket, bool) {
	b, ok := s.runs[domain.NormalizeRunID(runID)]
	return b, ok
}

func clonePaymentWithRelations(b *runBucket, provider string, p *domain.Payment) *domain.Payment {
	cp := domain.ClonePayment(p)
	pk := compositeKey(provider, p.ID)
	if chIDs := b.chargesByPayment[pk]; len(chIDs) > 0 {
		cp.Charges = make([]*domain.Charge, 0, len(chIDs))
		for _, chID := range chIDs {
			if ch, ok := b.charges[compositeKey(provider, chID)]; ok {
				cp.Charges = append(cp.Charges, domain.CloneCharge(ch))
			}
		}
	} else {
		cp.Charges = nil
	}
	if rfs := b.refundsByPayment[pk]; len(rfs) > 0 {
		cp.Refunds = make([]*domain.Refund, len(rfs))
		for i, rf := range rfs {
			cp.Refunds[i] = domain.CloneRefund(rf)
		}
	} else {
		cp.Refunds = nil
	}
	return cp
}

// Credentials

func (s *MemoryStore) UpsertCredential(_ context.Context, cred *domain.Credential) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bucket(cred.RunID)
	cp := *cred
	cp.RunID = domain.NormalizeRunID(cred.RunID)
	cp.Provider = strings.ToLower(cred.Provider)
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	b.credentials[compositeKey(cp.Provider, cp.ClientID)] = &cp
	return nil
}

func (s *MemoryStore) ValidateCredential(_ context.Context, runID, provider, clientID, clientSecret string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return false, nil
	}
	cred, exists := b.credentials[compositeKey(provider, clientID)]
	return exists && cred.ClientSecret == clientSecret, nil
}

// OAuth Tokens

func (s *MemoryStore) SaveToken(_ context.Context, tok *domain.Token) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bucket(tok.RunID)
	cp := *tok
	cp.RunID = domain.NormalizeRunID(tok.RunID)
	cp.Provider = strings.ToLower(tok.Provider)
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	b.tokens[compositeKey(cp.Provider, cp.Token)] = &cp
	return nil
}

func (s *MemoryStore) ValidateToken(_ context.Context, runID, provider, token string) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return false, nil
	}
	tok, exists := b.tokens[compositeKey(provider, token)]
	if !exists {
		return false, nil
	}
	return time.Now().Before(tok.ExpiresAt), nil
}

// Card Tokens

func (s *MemoryStore) SaveCardToken(_ context.Context, ct *domain.CardToken) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bucket(ct.RunID)
	cp := *ct
	cp.RunID = domain.NormalizeRunID(ct.RunID)
	cp.Provider = strings.ToLower(ct.Provider)
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	b.cardTokens[compositeKey(cp.Provider, cp.Token)] = &cp
	return nil
}

func (s *MemoryStore) GetCardToken(_ context.Context, runID, provider, token string) (*domain.CardToken, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, false, nil
	}
	ct, exists := b.cardTokens[compositeKey(provider, token)]
	if !exists {
		return nil, false, nil
	}
	cp := *ct
	return &cp, true, nil
}

// Payments

func (s *MemoryStore) CreatePayment(_ context.Context, p *domain.Payment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bucket(p.RunID)
	rid := domain.NormalizeRunID(p.RunID)
	prov := strings.ToLower(p.Provider)

	pk := compositeKey(prov, p.ID)
	if _, exists := b.payments[pk]; exists {
		return domain.DuplicateReference("payment id already exists")
	}
	if p.Reference != "" {
		rk := compositeKey(prov, p.Reference)
		if _, exists := b.paymentByRef[rk]; exists {
			return domain.DuplicateReference("reference already exists")
		}
		b.paymentByRef[rk] = p.ID
	}

	cp := domain.ClonePayment(p)
	cp.RunID = rid
	cp.Provider = prov
	now := time.Now().UTC()
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = now
	}
	if cp.UpdatedAt.IsZero() {
		cp.UpdatedAt = cp.CreatedAt
	}
	// Relations are stored in dedicated maps.
	charges := cp.Charges
	refunds := cp.Refunds
	cp.Charges = nil
	cp.Refunds = nil

	b.payments[pk] = cp
	if cp.ExternalTID != "" && cp.ExternalTID != cp.ID {
		b.paymentByExtTID[compositeKey(prov, cp.ExternalTID)] = cp.ID
	}

	for _, ch := range charges {
		chCopy := domain.CloneCharge(ch)
		chCopy.RunID = rid
		chCopy.Provider = prov
		chCopy.PaymentID = cp.ID
		if chCopy.CreatedAt.IsZero() {
			chCopy.CreatedAt = now
		}
		if chCopy.UpdatedAt.IsZero() {
			chCopy.UpdatedAt = chCopy.CreatedAt
		}
		b.charges[compositeKey(prov, chCopy.ID)] = chCopy
		b.chargesByPayment[pk] = append(b.chargesByPayment[pk], chCopy.ID)
	}
	for _, rf := range refunds {
		rfCopy := domain.CloneRefund(rf)
		rfCopy.RunID = rid
		rfCopy.Provider = prov
		rfCopy.PaymentID = cp.ID
		if rfCopy.CreatedAt.IsZero() {
			rfCopy.CreatedAt = now
		}
		b.refundsByPayment[pk] = append(b.refundsByPayment[pk], rfCopy)
	}
	return nil
}

func (s *MemoryStore) GetPaymentByID(_ context.Context, runID, provider, id string) (*domain.Payment, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, false, nil
	}
	prov := strings.ToLower(provider)
	p, exists := b.payments[compositeKey(prov, id)]
	if !exists {
		if mappedID, ok := b.paymentByExtTID[compositeKey(prov, id)]; ok {
			p, exists = b.payments[compositeKey(prov, mappedID)]
		}
	}
	if !exists {
		return nil, false, nil
	}
	return clonePaymentWithRelations(b, prov, p), true, nil
}

func (s *MemoryStore) GetPaymentByReference(_ context.Context, runID, provider, reference string) (*domain.Payment, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, false, nil
	}
	prov := strings.ToLower(provider)
	pid, exists := b.paymentByRef[compositeKey(prov, reference)]
	if !exists {
		return nil, false, nil
	}
	p, ok := b.payments[compositeKey(prov, pid)]
	if !ok {
		return nil, false, nil
	}
	return clonePaymentWithRelations(b, prov, p), true, nil
}

func (s *MemoryStore) UpdatePayment(_ context.Context, p *domain.Payment) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.getBucket(p.RunID)
	if !ok {
		return domain.NotFound("payment not found")
	}
	prov := strings.ToLower(p.Provider)
	pk := compositeKey(prov, p.ID)
	if _, exists := b.payments[pk]; !exists {
		return domain.NotFound("payment not found")
	}
	cp := domain.ClonePayment(p)
	cp.RunID = domain.NormalizeRunID(p.RunID)
	cp.Provider = prov
	cp.UpdatedAt = time.Now().UTC()
	cp.Charges = nil
	cp.Refunds = nil
	b.payments[pk] = cp
	if cp.ExternalTID != "" && cp.ExternalTID != cp.ID {
		b.paymentByExtTID[compositeKey(prov, cp.ExternalTID)] = cp.ID
	}
	return nil
}

func (s *MemoryStore) ListPayments(_ context.Context, runID, provider string) ([]*domain.Payment, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, nil
	}
	filter := strings.ToLower(strings.TrimSpace(provider))
	out := make([]*domain.Payment, 0, len(b.payments))
	for _, p := range b.payments {
		if filter != "" && p.Provider != filter {
			continue
		}
		out = append(out, clonePaymentWithRelations(b, p.Provider, p))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

// Charges

func (s *MemoryStore) CreateCharge(_ context.Context, ch *domain.Charge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bucket(ch.RunID)
	prov := strings.ToLower(ch.Provider)
	ck := compositeKey(prov, ch.ID)
	if _, exists := b.charges[ck]; exists {
		return domain.DuplicateReference("charge id already exists")
	}
	cp := domain.CloneCharge(ch)
	cp.RunID = domain.NormalizeRunID(ch.RunID)
	cp.Provider = prov
	now := time.Now().UTC()
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = now
	}
	if cp.UpdatedAt.IsZero() {
		cp.UpdatedAt = cp.CreatedAt
	}
	b.charges[ck] = cp
	pk := compositeKey(prov, cp.PaymentID)
	b.chargesByPayment[pk] = append(b.chargesByPayment[pk], cp.ID)
	return nil
}

func (s *MemoryStore) GetChargeByID(_ context.Context, runID, provider, id string) (*domain.Charge, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, false, nil
	}
	ch, exists := b.charges[compositeKey(provider, id)]
	if !exists {
		return nil, false, nil
	}
	return domain.CloneCharge(ch), true, nil
}

func (s *MemoryStore) ListChargesByPayment(_ context.Context, runID, provider, paymentID string) ([]*domain.Charge, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, nil
	}
	prov := strings.ToLower(provider)
	ids := b.chargesByPayment[compositeKey(prov, paymentID)]
	out := make([]*domain.Charge, 0, len(ids))
	for _, id := range ids {
		if ch, ok := b.charges[compositeKey(prov, id)]; ok {
			out = append(out, domain.CloneCharge(ch))
		}
	}
	return out, nil
}

func (s *MemoryStore) UpdateCharge(_ context.Context, ch *domain.Charge) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.getBucket(ch.RunID)
	if !ok {
		return domain.NotFound("charge not found")
	}
	prov := strings.ToLower(ch.Provider)
	ck := compositeKey(prov, ch.ID)
	if _, exists := b.charges[ck]; !exists {
		return domain.NotFound("charge not found")
	}
	cp := domain.CloneCharge(ch)
	cp.RunID = domain.NormalizeRunID(ch.RunID)
	cp.Provider = prov
	cp.UpdatedAt = time.Now().UTC()
	b.charges[ck] = cp
	return nil
}

// Refunds

func (s *MemoryStore) CreateRefund(_ context.Context, r *domain.Refund) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bucket(r.RunID)
	cp := domain.CloneRefund(r)
	cp.RunID = domain.NormalizeRunID(r.RunID)
	cp.Provider = strings.ToLower(r.Provider)
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	pk := compositeKey(cp.Provider, cp.PaymentID)
	b.refundsByPayment[pk] = append(b.refundsByPayment[pk], cp)
	return nil
}

func (s *MemoryStore) ListRefundsByPayment(_ context.Context, runID, provider, paymentID string) ([]*domain.Refund, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, nil
	}
	list := b.refundsByPayment[compositeKey(provider, paymentID)]
	out := make([]*domain.Refund, len(list))
	for i, rf := range list {
		out[i] = domain.CloneRefund(rf)
	}
	return out, nil
}

// Chaos Rules

func (s *MemoryStore) AddRule(_ context.Context, r *chaos.Rule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bucket(r.RunID)
	cp := *r
	cp.RunID = domain.NormalizeRunID(r.RunID)
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	b.rules = append(b.rules, &cp)
	return nil
}

func (s *MemoryStore) ListRules(_ context.Context, runID string) ([]*chaos.Rule, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, nil
	}
	out := make([]*chaos.Rule, len(b.rules))
	for i, r := range b.rules {
		cp := *r
		out[i] = &cp
	}
	return out, nil
}

func (s *MemoryStore) MatchAndConsumeRule(_ context.Context, in chaos.EvalInput) (*chaos.Rule, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.getBucket(in.RunID)
	if !ok {
		return nil, false, nil
	}
	for i, r := range b.rules {
		if chaos.RuleMatches(r, in) {
			matched := *r
			if r.RemainingUses > 0 {
				r.RemainingUses--
				if r.RemainingUses == 0 {
					b.rules = append(b.rules[:i], b.rules[i+1:]...)
				}
			}
			return &matched, true, nil
		}
	}
	return nil, false, nil
}

func (s *MemoryStore) ClearRules(_ context.Context, runID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if b, ok := s.getBucket(runID); ok {
		b.rules = nil
	}
	return nil
}

// Request Logs

func (s *MemoryStore) AppendRequestLog(_ context.Context, entry *domain.RequestLog) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bucket(entry.RunID)
	cp := *entry
	cp.RunID = domain.NormalizeRunID(entry.RunID)
	if entry.Headers != nil {
		cp.Headers = make(map[string]string, len(entry.Headers))
		for k, v := range entry.Headers {
			cp.Headers[k] = v
		}
	}
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	b.requestLogs = append(b.requestLogs, &cp)
	return nil
}

func (s *MemoryStore) ListRequestLogs(_ context.Context, runID string, limit int) ([]*domain.RequestLog, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, nil
	}
	logs := b.requestLogs
	if limit > 0 && len(logs) > limit {
		logs = logs[len(logs)-limit:]
	}
	out := make([]*domain.RequestLog, len(logs))
	for i, entry := range logs {
		cp := *entry
		if entry.Headers != nil {
			cp.Headers = make(map[string]string, len(entry.Headers))
			for k, v := range entry.Headers {
				cp.Headers[k] = v
			}
		}
		out[i] = &cp
	}
	return out, nil
}

// Webhooks

func (s *MemoryStore) CreateWebhookEndpoint(_ context.Context, ep *domain.WebhookEndpoint) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bucket(ep.RunID)
	cp := *ep
	cp.RunID = domain.NormalizeRunID(ep.RunID)
	cp.Provider = strings.ToLower(ep.Provider)
	if ep.Events != nil {
		cp.Events = append([]string(nil), ep.Events...)
	}
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	b.webhookEndpoints[cp.ID] = &cp
	return nil
}

func (s *MemoryStore) ListWebhookEndpoints(_ context.Context, runID, provider string) ([]*domain.WebhookEndpoint, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, nil
	}
	filter := strings.ToLower(strings.TrimSpace(provider))
	out := make([]*domain.WebhookEndpoint, 0, len(b.webhookEndpoints))
	for _, ep := range b.webhookEndpoints {
		if filter != "" && ep.Provider != "" && ep.Provider != "*" && ep.Provider != filter {
			continue
		}
		cp := *ep
		if ep.Events != nil {
			cp.Events = append([]string(nil), ep.Events...)
		}
		out = append(out, &cp)
	}
	return out, nil
}

func cloneDelivery(d *domain.WebhookDelivery) *domain.WebhookDelivery {
	cp := *d
	if d.DeliveredAt != nil {
		t := *d.DeliveredAt
		cp.DeliveredAt = &t
	}
	return &cp
}

func (s *MemoryStore) CreateWebhookDelivery(_ context.Context, d *domain.WebhookDelivery) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b := s.bucket(d.RunID)
	cp := cloneDelivery(d)
	cp.RunID = domain.NormalizeRunID(d.RunID)
	cp.Provider = strings.ToLower(d.Provider)
	if cp.CreatedAt.IsZero() {
		cp.CreatedAt = time.Now().UTC()
	}
	if cp.ScheduledAt.IsZero() {
		cp.ScheduledAt = cp.CreatedAt
	}
	b.webhookDeliveries[cp.ID] = cp
	return nil
}

func (s *MemoryStore) GetWebhookDelivery(_ context.Context, runID, deliveryID string) (*domain.WebhookDelivery, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, false, nil
	}
	d, exists := b.webhookDeliveries[deliveryID]
	if !exists {
		return nil, false, nil
	}
	return cloneDelivery(d), true, nil
}

func (s *MemoryStore) ListWebhookDeliveries(_ context.Context, runID string) ([]*domain.WebhookDelivery, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	b, ok := s.getBucket(runID)
	if !ok {
		return nil, nil
	}
	out := make([]*domain.WebhookDelivery, 0, len(b.webhookDeliveries))
	for _, d := range b.webhookDeliveries {
		out = append(out, cloneDelivery(d))
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].CreatedAt.Before(out[j].CreatedAt)
	})
	return out, nil
}

func (s *MemoryStore) ListDueWebhookDeliveries(_ context.Context, now time.Time, limit int) ([]*domain.WebhookDelivery, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var due []*domain.WebhookDelivery
	for _, b := range s.runs {
		for _, d := range b.webhookDeliveries {
			if d.Status == "pending" && !d.ScheduledAt.After(now) {
				due = append(due, cloneDelivery(d))
			}
		}
	}
	sort.Slice(due, func(i, j int) bool {
		return due[i].ScheduledAt.Before(due[j].ScheduledAt)
	})
	if limit > 0 && len(due) > limit {
		due = due[:limit]
	}
	return due, nil
}

func (s *MemoryStore) UpdateWebhookDelivery(_ context.Context, d *domain.WebhookDelivery) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.getBucket(d.RunID)
	if !ok {
		return domain.NotFound("webhook delivery not found")
	}
	if _, exists := b.webhookDeliveries[d.ID]; !exists {
		return domain.NotFound("webhook delivery not found")
	}
	b.webhookDeliveries[d.ID] = cloneDelivery(d)
	return nil
}

// Run Lifecycle

func (s *MemoryStore) ResetRun(_ context.Context, runID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.runs, domain.NormalizeRunID(runID))
	return nil
}

func (s *MemoryStore) Close() error {
	return nil
}
