package domain

import "time"

// PaymentStatus represents the canonical lifecycle state of a Payment or Charge.
type PaymentStatus string

const (
	StatusCreated           PaymentStatus = "CREATED"
	StatusAuthorized        PaymentStatus = "AUTHORIZED"
	StatusCaptured          PaymentStatus = "CAPTURED"
	StatusPartiallyCaptured PaymentStatus = "PARTIALLY_CAPTURED"
	StatusPartiallyRefunded PaymentStatus = "PARTIALLY_REFUNDED"
	StatusRefunded          PaymentStatus = "REFUNDED"
	StatusVoided            PaymentStatus = "VOIDED"
	StatusDeclined          PaymentStatus = "DECLINED"
)

// Payment is the canonical stored representation of a payment or order.
type Payment struct {
	ID                string         `json:"id"`
	RunID             string         `json:"runId"`
	Provider          string         `json:"provider"`
	Reference         string         `json:"reference,omitempty"`
	ExternalTID       string         `json:"externalTid,omitempty"`
	NSU               string         `json:"nsu,omitempty"`
	AuthCode          string         `json:"authCode,omitempty"`
	ProofOfSale       string         `json:"proofOfSale,omitempty"`
	Status            PaymentStatus  `json:"status"`
	Amount            int            `json:"amount"`
	CapturedAmount    int            `json:"capturedAmount"`
	RefundedAmount    int            `json:"refundedAmount"`
	Currency          string         `json:"currency,omitempty"`
	Installments      int            `json:"installments,omitempty"`
	PaymentMethodType string         `json:"paymentMethodType,omitempty"`
	CardLast4         string         `json:"cardLast4,omitempty"`
	CardBrand         string         `json:"cardBrand,omitempty"`
	ReturnCode        string         `json:"returnCode,omitempty"`
	ReturnMessage     string         `json:"returnMessage,omitempty"`
	Scenario          Scenario       `json:"scenario,omitempty"`
	ProviderMeta      map[string]any `json:"providerMeta,omitempty"`
	Charges           []*Charge      `json:"charges,omitempty"`
	Refunds           []*Refund      `json:"refunds,omitempty"`
	CreatedAt         time.Time      `json:"createdAt"`
	UpdatedAt         time.Time      `json:"updatedAt"`
}

// Charge represents a child charge belonging to a parent Payment/Order (e.g. PagBank).
type Charge struct {
	ID                string         `json:"id"`
	PaymentID         string         `json:"paymentId"`
	RunID             string         `json:"runId"`
	Provider          string         `json:"provider"`
	Reference         string         `json:"reference,omitempty"`
	Status            PaymentStatus  `json:"status"`
	Amount            int            `json:"amount"`
	CapturedAmount    int            `json:"capturedAmount"`
	RefundedAmount    int            `json:"refundedAmount"`
	Currency          string         `json:"currency,omitempty"`
	Installments      int            `json:"installments,omitempty"`
	PaymentMethodType string         `json:"paymentMethodType,omitempty"`
	CardLast4         string         `json:"cardLast4,omitempty"`
	CardBrand         string         `json:"cardBrand,omitempty"`
	ReturnCode        string         `json:"returnCode,omitempty"`
	ReturnMessage     string         `json:"returnMessage,omitempty"`
	ProviderMeta      map[string]any `json:"providerMeta,omitempty"`
	CreatedAt         time.Time      `json:"createdAt"`
	UpdatedAt         time.Time      `json:"updatedAt"`
}

// Refund represents a refund or cancellation recorded against a Payment (and optionally a Charge).
type Refund struct {
	ID            string         `json:"id"`
	PaymentID     string         `json:"paymentId"`
	ChargeID      string         `json:"chargeId,omitempty"`
	RunID         string         `json:"runId"`
	Provider      string         `json:"provider"`
	Amount        int            `json:"amount"`
	Status        string         `json:"status"`
	ReturnCode    string         `json:"returnCode,omitempty"`
	ReturnMessage string         `json:"returnMessage,omitempty"`
	ProviderMeta  map[string]any `json:"providerMeta,omitempty"`
	CreatedAt     time.Time      `json:"createdAt"`
}

// Credential stores merchant/OAuth credentials scoped to a RunID and Provider.
type Credential struct {
	RunID        string    `json:"runId"`
	Provider     string    `json:"provider"`
	ClientID     string    `json:"clientId"`
	ClientSecret string    `json:"clientSecret"`
	CreatedAt    time.Time `json:"createdAt"`
}

// Token stores an OAuth bearer access token scoped to a RunID and Provider.
type Token struct {
	RunID     string    `json:"runId"`
	Provider  string    `json:"provider"`
	Token     string    `json:"token"`
	Scope     string    `json:"scope,omitempty"`
	ExpiresAt time.Time `json:"expiresAt"`
	CreatedAt time.Time `json:"createdAt"`
}

// CardToken maps a tokenized card number back to synthetic card metadata for a RunID and Provider.
type CardToken struct {
	RunID      string    `json:"runId"`
	Provider   string    `json:"provider"`
	Token      string    `json:"token"`
	CardNumber string    `json:"cardNumber"`
	CardLast4  string    `json:"cardLast4"`
	CardBrand  string    `json:"cardBrand,omitempty"`
	CreatedAt  time.Time `json:"createdAt"`
}

// CardBinInfo represents simulated BIN lookup metadata.
type CardBinInfo struct {
	Bin           string `json:"bin"`
	Status        string `json:"status"`
	Provider      string `json:"provider"`
	CardType      string `json:"cardType"`
	ForeignCard   bool   `json:"foreignCard"`
	CorporateCard bool   `json:"corporateCard"`
	Issuer        string `json:"issuer"`
	IssuerCode    string `json:"issuerCode"`
}

// RequestLog records an inbound API call for inspection via the Control API.
type RequestLog struct {
	ID         string            `json:"id"`
	RunID      string            `json:"runId"`
	Provider   string            `json:"provider,omitempty"`
	Method     string            `json:"method"`
	Path       string            `json:"path"`
	Query      string            `json:"query,omitempty"`
	StatusCode int               `json:"statusCode"`
	DurationMs int64             `json:"durationMs"`
	Headers    map[string]string `json:"headers,omitempty"`
	Body       string            `json:"body,omitempty"`
	Response   string            `json:"response,omitempty"`
	CreatedAt  time.Time         `json:"createdAt"`
}

// WebhookEndpoint registers a target URL to receive simulated webhook events.
type WebhookEndpoint struct {
	ID             string    `json:"id"`
	RunID          string    `json:"runId"`
	Provider       string    `json:"provider"`
	URL            string    `json:"url"`
	Secret         string    `json:"secret,omitempty"`
	Events         []string  `json:"events,omitempty"`
	DelayMs        int       `json:"delayMs,omitempty"`
	DuplicateCount int       `json:"duplicateCount,omitempty"`
	CreatedAt      time.Time `json:"createdAt"`
}

// WebhookEvent represents a canonical payment event eligible for webhook delivery.
type WebhookEvent struct {
	ID        string    `json:"id"`
	RunID     string    `json:"runId"`
	Provider  string    `json:"provider"`
	Type      string    `json:"type"`
	Payment   *Payment  `json:"payment,omitempty"`
	Charge    *Charge   `json:"charge,omitempty"`
	Refund    *Refund   `json:"refund,omitempty"`
	CreatedAt time.Time `json:"createdAt"`
}

// WebhookDelivery tracks one scheduled or completed webhook delivery attempt.
type WebhookDelivery struct {
	ID             string     `json:"id"`
	EventID        string     `json:"eventId"`
	EndpointID     string     `json:"endpointId"`
	RunID          string     `json:"runId"`
	Provider       string     `json:"provider"`
	EventType      string     `json:"eventType"`
	URL            string     `json:"url"`
	Secret         string     `json:"secret,omitempty"`
	Payload        string     `json:"payload"`
	Status         string     `json:"status"` // pending, delivered, failed
	Attempts       int        `json:"attempts"`
	LastStatusCode int        `json:"lastStatusCode,omitempty"`
	LastError      string     `json:"lastError,omitempty"`
	ScheduledAt    time.Time  `json:"scheduledAt"`
	DeliveredAt    *time.Time `json:"deliveredAt,omitempty"`
	CreatedAt      time.Time  `json:"createdAt"`
}

// Flow input/output structures.

type ChargeInput struct {
	ID                string
	Reference         string
	Amount            int
	Currency          string
	Installments      int
	Capture           bool
	PaymentMethodType string
	CardNumber        string
	CardBrand         string
	ProviderMeta      map[string]any
}

type AuthorizeInput struct {
	PaymentID         string
	ExternalTID       string
	NSU               string
	ProofOfSale       string
	Reference         string
	Amount            int
	Currency          string
	Installments      int
	Capture           *bool
	PaymentMethodType string
	CardNumber        string
	CardToken         string
	CardBrand         string
	HeaderScenario    string
	ProviderMeta      map[string]any
	Charges           []ChargeInput
}

type AuthorizeResult struct {
	Payment  *Payment
	Scenario Scenario
	Approved bool
	Captured bool
	Cents    int
	Amount   int
}

type LookupInput struct {
	ID        string
	Reference string
}

type CaptureInput struct {
	PaymentID string
	Amount    int
}

type CaptureResult struct {
	Payment        *Payment
	CapturedAmount int
	AlreadyDone    bool
}

type RefundInput struct {
	PaymentID    string
	RefundID     string
	Amount       int
	ProviderMeta map[string]any
}

type RefundResult struct {
	Payment *Payment
	Refund  *Refund
}

type CaptureChargeInput struct {
	ChargeID string
	Amount   int
}

type CancelChargeInput struct {
	ChargeID string
	Amount   int
}

type OAuthTokenInput struct {
	ClientID     string
	ClientSecret string
	GrantType    string
	Scope        string
	ExpiresIn    int
}

type TokenizeInput struct {
	CardNumber string
	CardBrand  string
}

type TokenizeResult struct {
	Token *CardToken
}

type ZeroAuthInput struct {
	CardNumber     string
	CardBrand      string
	CardType       string
	HeaderScenario string
}

type ZeroAuthResult struct {
	Valid      bool
	Scenario   Scenario
	Cents      int
	IssuerTxID string
}

// CloneHelpers for race-free in-memory storage.

func CloneMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

func CloneCharge(c *Charge) *Charge {
	if c == nil {
		return nil
	}
	cp := *c
	cp.ProviderMeta = CloneMap(c.ProviderMeta)
	return &cp
}

func CloneRefund(r *Refund) *Refund {
	if r == nil {
		return nil
	}
	cp := *r
	cp.ProviderMeta = CloneMap(r.ProviderMeta)
	return &cp
}

func ClonePayment(p *Payment) *Payment {
	if p == nil {
		return nil
	}
	cp := *p
	cp.ProviderMeta = CloneMap(p.ProviderMeta)
	if p.Charges != nil {
		cp.Charges = make([]*Charge, len(p.Charges))
		for i, ch := range p.Charges {
			cp.Charges[i] = CloneCharge(ch)
		}
	}
	if p.Refunds != nil {
		cp.Refunds = make([]*Refund, len(p.Refunds))
		for i, rf := range p.Refunds {
			cp.Refunds[i] = CloneRefund(rf)
		}
	}
	return &cp
}
