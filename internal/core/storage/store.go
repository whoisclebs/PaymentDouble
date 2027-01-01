package storage

import (
	"context"
	"time"

	"github.com/whoisclebs/PaymentDouble/internal/core/chaos"
	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

// Store defines the unified persistence contract shared by MemoryStore and SQLiteStore.
// All records are strictly scoped by runID (normalized via domain.NormalizeRunID) so parallel
// test runs never collide and can be reset independently.
type Store interface {
	// Credentials
	UpsertCredential(ctx context.Context, cred *domain.Credential) error
	ValidateCredential(ctx context.Context, runID, provider, clientID, clientSecret string) (bool, error)

	// OAuth Tokens
	SaveToken(ctx context.Context, tok *domain.Token) error
	ValidateToken(ctx context.Context, runID, provider, token string) (bool, error)

	// Card Tokens
	SaveCardToken(ctx context.Context, ct *domain.CardToken) error
	GetCardToken(ctx context.Context, runID, provider, token string) (*domain.CardToken, bool, error)

	// Payments
	CreatePayment(ctx context.Context, p *domain.Payment) error
	GetPaymentByID(ctx context.Context, runID, provider, id string) (*domain.Payment, bool, error)
	GetPaymentByReference(ctx context.Context, runID, provider, reference string) (*domain.Payment, bool, error)
	UpdatePayment(ctx context.Context, p *domain.Payment) error
	ListPayments(ctx context.Context, runID, provider string) ([]*domain.Payment, error)

	// Charges (child records of Payments, e.g., PagBank Orders -> Charges)
	CreateCharge(ctx context.Context, ch *domain.Charge) error
	GetChargeByID(ctx context.Context, runID, provider, id string) (*domain.Charge, bool, error)
	ListChargesByPayment(ctx context.Context, runID, provider, paymentID string) ([]*domain.Charge, error)
	UpdateCharge(ctx context.Context, ch *domain.Charge) error

	// Refunds
	CreateRefund(ctx context.Context, r *domain.Refund) error
	ListRefundsByPayment(ctx context.Context, runID, provider, paymentID string) ([]*domain.Refund, error)

	// Chaos Rules
	AddRule(ctx context.Context, r *chaos.Rule) error
	ListRules(ctx context.Context, runID string) ([]*chaos.Rule, error)
	MatchAndConsumeRule(ctx context.Context, in chaos.EvalInput) (*chaos.Rule, bool, error)
	ClearRules(ctx context.Context, runID string) error

	// Request Logs
	AppendRequestLog(ctx context.Context, entry *domain.RequestLog) error
	ListRequestLogs(ctx context.Context, runID string, limit int) ([]*domain.RequestLog, error)

	// Webhooks
	CreateWebhookEndpoint(ctx context.Context, ep *domain.WebhookEndpoint) error
	ListWebhookEndpoints(ctx context.Context, runID, provider string) ([]*domain.WebhookEndpoint, error)
	CreateWebhookDelivery(ctx context.Context, d *domain.WebhookDelivery) error
	GetWebhookDelivery(ctx context.Context, runID, deliveryID string) (*domain.WebhookDelivery, bool, error)
	ListWebhookDeliveries(ctx context.Context, runID string) ([]*domain.WebhookDelivery, error)
	ListDueWebhookDeliveries(ctx context.Context, now time.Time, limit int) ([]*domain.WebhookDelivery, error)
	UpdateWebhookDelivery(ctx context.Context, d *domain.WebhookDelivery) error

	// Run Lifecycle
	ResetRun(ctx context.Context, runID string) error
	Close() error
}
