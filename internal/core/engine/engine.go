package engine

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/whoisclebs/PaymentDouble/internal/core/chaos"
	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
	"github.com/whoisclebs/PaymentDouble/internal/core/storage"
	"github.com/whoisclebs/PaymentDouble/internal/core/webhook"
)

// Engine orchestrates canonical payment flows across all providers.
// Provider-specific serialization lives strictly in adapters under internal/providers.
type Engine struct {
	store    storage.Store
	chaos    *chaos.Engine
	webhooks *webhook.Dispatcher
}

func New(store storage.Store, chaosEngine *chaos.Engine, webhooks *webhook.Dispatcher) *Engine {
	return &Engine{
		store:    store,
		chaos:    chaosEngine,
		webhooks: webhooks,
	}
}

func (e *Engine) Store() storage.Store {
	return e.store
}

func (e *Engine) Authorize(ctx context.Context, runID, providerID string, policy domain.ProviderPolicy, in *domain.AuthorizeInput) (*domain.AuthorizeResult, chaos.Result, error) {
	rid := domain.NormalizeRunID(runID)
	prov := strings.ToLower(providerID)

	cardNumber := in.CardNumber
	cardBrand := in.CardBrand
	if cardNumber == "" && in.CardToken != "" {
		if ct, ok, err := e.store.GetCardToken(ctx, rid, prov, in.CardToken); err == nil && ok {
			cardNumber = ct.CardNumber
			if cardBrand == "" {
				cardBrand = ct.CardBrand
			}
		}
	}

	simRes := e.chaos.Evaluate(ctx, chaos.EvalInput{
		RunID:          rid,
		Provider:       prov,
		Operation:      "authorize",
		Reference:      in.Reference,
		CardNumber:     cardNumber,
		Amount:         in.Amount,
		HeaderScenario: in.HeaderScenario,
	})

	// Blocking pre-chaos short-circuits before touching persistence.
	if simRes.PreAction.Type != chaos.ActionNone && simRes.PreAction.Type != chaos.ActionDelayThenContinue {
		return nil, simRes, nil
	}

	if policy.DuplicateReferenceError && in.Reference != "" {
		if _, exists, err := e.store.GetPaymentByReference(ctx, rid, prov, in.Reference); err != nil {
			return nil, simRes, err
		} else if exists {
			return nil, simRes, domain.DuplicateReference("duplicate reference: " + in.Reference)
		}
	}

	autoCapture := policy.AutoCaptureDefault
	if in.Capture != nil {
		autoCapture = *in.Capture
	}

	approved := simRes.Scenario == domain.ScenarioApproved || simRes.Scenario == domain.ChaosSlow || simRes.Scenario == domain.ChaosInconclusive
	status := domain.StatusDeclined
	capturedAmount := 0
	if approved {
		if autoCapture {
			status = domain.StatusCaptured
			capturedAmount = in.Amount
		} else {
			status = domain.StatusAuthorized
		}
	}

	now := time.Now().UTC()
	paymentID := in.PaymentID
	if paymentID == "" {
		paymentID = uuid.New().String()
	}
	extTID := in.ExternalTID
	if extTID == "" {
		extTID = shortHex(20)
	}
	nsu := in.NSU
	if nsu == "" {
		nsu = shortHex(10)
	}
	proof := in.ProofOfSale
	if proof == "" {
		proof = shortHex(10)
	}
	authCode := ""
	if approved {
		authCode = shortHex(6)
	}

	currency := in.Currency
	if currency == "" {
		currency = "BRL"
	}

	payment := &domain.Payment{
		ID:                paymentID,
		RunID:             rid,
		Provider:          prov,
		Reference:         in.Reference,
		ExternalTID:       extTID,
		NSU:               nsu,
		AuthCode:          authCode,
		ProofOfSale:       proof,
		Status:            status,
		Amount:            in.Amount,
		CapturedAmount:    capturedAmount,
		Currency:          currency,
		Installments:      in.Installments,
		PaymentMethodType: in.PaymentMethodType,
		CardLast4:         last4(cardNumber),
		CardBrand:         cardBrand,
		Scenario:          simRes.Scenario,
		ProviderMeta:      domain.CloneMap(in.ProviderMeta),
		CreatedAt:         now,
		UpdatedAt:         now,
	}

	if len(in.Charges) > 0 {
		payment.Charges = make([]*domain.Charge, len(in.Charges))
		for i, ci := range in.Charges {
			chID := ci.ID
			if chID == "" {
				chID = "CHAR_" + shortHex(20)
			}
			chStatus := domain.StatusDeclined
			chCaptured := 0
			if approved {
				if ci.Capture {
					chStatus = domain.StatusCaptured
					chCaptured = ci.Amount
				} else {
					chStatus = domain.StatusAuthorized
				}
			}
			chCurrency := ci.Currency
			if chCurrency == "" {
				chCurrency = currency
			}
			chCard := ci.CardNumber
			if chCard == "" {
				chCard = cardNumber
			}
			payment.Charges[i] = &domain.Charge{
				ID:                chID,
				PaymentID:         payment.ID,
				RunID:             rid,
				Provider:          prov,
				Reference:         ci.Reference,
				Status:            chStatus,
				Amount:            ci.Amount,
				CapturedAmount:    chCaptured,
				Currency:          chCurrency,
				Installments:      ci.Installments,
				PaymentMethodType: ci.PaymentMethodType,
				CardLast4:         last4(chCard),
				CardBrand:         ci.CardBrand,
				ProviderMeta:      domain.CloneMap(ci.ProviderMeta),
				CreatedAt:         now,
				UpdatedAt:         now,
			}
		}
	}

	if approved || policy.PersistDeclined {
		if err := e.store.CreatePayment(ctx, payment); err != nil {
			return nil, simRes, err
		}
	}

	if approved && e.webhooks != nil {
		evType := "payment.authorized"
		if status == domain.StatusCaptured {
			evType = "payment.captured"
		}
		_ = e.webhooks.EnqueueForPayment(ctx, &domain.WebhookEvent{
			RunID:     rid,
			Provider:  prov,
			Type:      evType,
			Payment:   domain.ClonePayment(payment),
			CreatedAt: now,
		})
	}

	return &domain.AuthorizeResult{
		Payment:  payment,
		Scenario: simRes.Scenario,
		Approved: approved,
		Captured: approved && autoCapture,
		Cents:    simRes.Cents,
		Amount:   in.Amount,
	}, simRes, nil
}

func (e *Engine) Lookup(ctx context.Context, runID, providerID string, in *domain.LookupInput) (*domain.Payment, error) {
	rid := domain.NormalizeRunID(runID)
	prov := strings.ToLower(providerID)

	if in.ID != "" {
		p, ok, err := e.store.GetPaymentByID(ctx, rid, prov, in.ID)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, domain.NotFound("payment not found")
		}
		return p, nil
	}
	if in.Reference != "" {
		p, ok, err := e.store.GetPaymentByReference(ctx, rid, prov, in.Reference)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, domain.NotFound("payment not found")
		}
		return p, nil
	}
	return nil, domain.InvalidPayload("missing payment id or reference")
}

func (e *Engine) Capture(ctx context.Context, runID, providerID string, policy domain.ProviderPolicy, in *domain.CaptureInput) (*domain.CaptureResult, error) {
	rid := domain.NormalizeRunID(runID)
	prov := strings.ToLower(providerID)

	p, ok, err := e.store.GetPaymentByID(ctx, rid, prov, in.PaymentID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.NotFound("payment not found")
	}

	nextStatus, newCaptured, alreadyDone, err := CanCapture(p.Status, p.Amount, p.CapturedAmount, in.Amount, policy.AllowPartialCapture)
	if err != nil {
		return nil, err
	}
	if alreadyDone {
		return &domain.CaptureResult{
			Payment:        p,
			CapturedAmount: newCaptured,
			AlreadyDone:    true,
		}, nil
	}

	p.Status = nextStatus
	p.CapturedAmount = newCaptured
	if err := e.store.UpdatePayment(ctx, p); err != nil {
		return nil, err
	}

	if e.webhooks != nil {
		_ = e.webhooks.EnqueueForPayment(ctx, &domain.WebhookEvent{
			RunID:     rid,
			Provider:  prov,
			Type:      "payment.captured",
			Payment:   domain.ClonePayment(p),
			CreatedAt: time.Now().UTC(),
		})
	}

	return &domain.CaptureResult{
		Payment:        p,
		CapturedAmount: newCaptured,
	}, nil
}

func (e *Engine) Refund(ctx context.Context, runID, providerID string, policy domain.ProviderPolicy, in *domain.RefundInput) (*domain.RefundResult, error) {
	rid := domain.NormalizeRunID(runID)
	prov := strings.ToLower(providerID)

	p, ok, err := e.store.GetPaymentByID(ctx, rid, prov, in.PaymentID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.NotFound("payment not found")
	}

	nextStatus, refundAmt, newTotal, err := CanRefund(p.Status, p.Amount, p.CapturedAmount, p.RefundedAmount, in.Amount, policy.AllowPartialRefund)
	if err != nil {
		return nil, err
	}

	refundID := in.RefundID
	if refundID == "" {
		refundID = shortHex(20)
	}
	rf := &domain.Refund{
		ID:            refundID,
		PaymentID:     p.ID,
		RunID:         rid,
		Provider:      prov,
		Amount:        refundAmt,
		Status:        "Refunded",
		ReturnCode:    "00",
		ReturnMessage: "Cancelamento com sucesso",
		ProviderMeta:  domain.CloneMap(in.ProviderMeta),
		CreatedAt:     time.Now().UTC(),
	}
	if err := e.store.CreateRefund(ctx, rf); err != nil {
		return nil, err
	}

	p.Status = nextStatus
	p.RefundedAmount = newTotal
	p.Refunds = append(p.Refunds, rf)
	if err := e.store.UpdatePayment(ctx, p); err != nil {
		return nil, err
	}

	if e.webhooks != nil {
		_ = e.webhooks.EnqueueForPayment(ctx, &domain.WebhookEvent{
			RunID:     rid,
			Provider:  prov,
			Type:      "payment.refunded",
			Payment:   domain.ClonePayment(p),
			Refund:    domain.CloneRefund(rf),
			CreatedAt: rf.CreatedAt,
		})
	}

	return &domain.RefundResult{
		Payment: p,
		Refund:  rf,
	}, nil
}

func (e *Engine) ListRefunds(ctx context.Context, runID, providerID, paymentID string) ([]*domain.Refund, error) {
	rid := domain.NormalizeRunID(runID)
	prov := strings.ToLower(providerID)
	p, ok, err := e.store.GetPaymentByID(ctx, rid, prov, paymentID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return []*domain.Refund{}, nil
	}
	return e.store.ListRefundsByPayment(ctx, rid, prov, p.ID)
}

// Charge operations (keep child Charge AND parent Payment in sync).

func (e *Engine) GetCharge(ctx context.Context, runID, providerID, chargeID string) (*domain.Charge, error) {
	ch, ok, err := e.store.GetChargeByID(ctx, runID, providerID, chargeID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.NotFound("charge not found")
	}
	return ch, nil
}

func (e *Engine) CaptureCharge(ctx context.Context, runID, providerID string, policy domain.ProviderPolicy, in *domain.CaptureChargeInput) (*domain.Charge, error) {
	rid := domain.NormalizeRunID(runID)
	prov := strings.ToLower(providerID)

	ch, ok, err := e.store.GetChargeByID(ctx, rid, prov, in.ChargeID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.NotFound("charge not found")
	}

	nextStatus, newCaptured, alreadyDone, err := CanCapture(ch.Status, ch.Amount, ch.CapturedAmount, in.Amount, policy.AllowPartialCapture)
	if err != nil {
		return nil, err
	}
	if !alreadyDone {
		ch.Status = nextStatus
		ch.CapturedAmount = newCaptured
		if err := e.store.UpdateCharge(ctx, ch); err != nil {
			return nil, err
		}
		if err := e.syncParentPayment(ctx, rid, prov, ch.PaymentID); err != nil {
			return nil, err
		}
	}
	return ch, nil
}

func (e *Engine) CancelCharge(ctx context.Context, runID, providerID string, in *domain.CancelChargeInput) (*domain.Charge, error) {
	rid := domain.NormalizeRunID(runID)
	prov := strings.ToLower(providerID)

	ch, ok, err := e.store.GetChargeByID(ctx, rid, prov, in.ChargeID)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.NotFound("charge not found")
	}

	nextStatus, cancelAmt, newRefunded, err := CanCancelCharge(ch.Status, ch.Amount, ch.RefundedAmount, in.Amount)
	if err != nil {
		return nil, err
	}
	ch.Status = nextStatus
	ch.RefundedAmount = newRefunded
	if err := e.store.UpdateCharge(ctx, ch); err != nil {
		return nil, err
	}

	rf := &domain.Refund{
		ID:        "ref_" + shortHex(16),
		PaymentID: ch.PaymentID,
		ChargeID:  ch.ID,
		RunID:     rid,
		Provider:  prov,
		Amount:    cancelAmt,
		Status:    "CANCELED",
		CreatedAt: time.Now().UTC(),
	}
	_ = e.store.CreateRefund(ctx, rf)

	if err := e.syncParentPayment(ctx, rid, prov, ch.PaymentID); err != nil {
		return nil, err
	}
	return ch, nil
}

func (e *Engine) syncParentPayment(ctx context.Context, runID, providerID, paymentID string) error {
	p, ok, err := e.store.GetPaymentByID(ctx, runID, providerID, paymentID)
	if err != nil || !ok {
		return err
	}
	if len(p.Charges) == 0 {
		return nil
	}
	totalCaptured := 0
	totalRefunded := 0
	allCaptured := true
	allVoided := true
	for _, ch := range p.Charges {
		totalCaptured += ch.CapturedAmount
		totalRefunded += ch.RefundedAmount
		if ch.Status != domain.StatusCaptured {
			allCaptured = false
		}
		if ch.Status != domain.StatusVoided && ch.Status != domain.StatusRefunded {
			allVoided = false
		}
	}
	p.CapturedAmount = totalCaptured
	p.RefundedAmount = totalRefunded
	switch {
	case allVoided:
		p.Status = domain.StatusVoided
	case allCaptured:
		p.Status = domain.StatusCaptured
	case totalRefunded > 0:
		p.Status = domain.StatusPartiallyRefunded
	case totalCaptured > 0:
		p.Status = domain.StatusPartiallyCaptured
	}
	return e.store.UpdatePayment(ctx, p)
}

// Auth, tokenization, zero-auth, and BIN helpers.

func (e *Engine) EnsureCredential(ctx context.Context, runID, providerID, clientID, clientSecret string) error {
	return e.store.UpsertCredential(ctx, &domain.Credential{
		RunID:        domain.NormalizeRunID(runID),
		Provider:     strings.ToLower(providerID),
		ClientID:     clientID,
		ClientSecret: clientSecret,
		CreatedAt:    time.Now().UTC(),
	})
}

func (e *Engine) ValidateCredential(ctx context.Context, runID, providerID, clientID, clientSecret string) (bool, error) {
	return e.store.ValidateCredential(ctx, runID, providerID, clientID, clientSecret)
}

func (e *Engine) IssueOAuthToken(ctx context.Context, runID, providerID string, in *domain.OAuthTokenInput) (*domain.Token, error) {
	rid := domain.NormalizeRunID(runID)
	prov := strings.ToLower(providerID)
	if in.ClientID != "" {
		_ = e.EnsureCredential(ctx, rid, prov, in.ClientID, in.ClientSecret)
	}
	expiresIn := in.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	now := time.Now().UTC()
	tok := &domain.Token{
		RunID:     rid,
		Provider:  prov,
		Token:     uuid.New().String(),
		Scope:     in.Scope,
		ExpiresAt: now.Add(time.Duration(expiresIn) * time.Second),
		CreatedAt: now,
	}
	if err := e.store.SaveToken(ctx, tok); err != nil {
		return nil, err
	}
	return tok, nil
}

func (e *Engine) ValidateOAuthToken(ctx context.Context, runID, providerID, token string) (bool, error) {
	return e.store.ValidateToken(ctx, runID, providerID, token)
}

func (e *Engine) TokenizeCard(ctx context.Context, runID, providerID string, in *domain.TokenizeInput) (*domain.TokenizeResult, error) {
	ct := &domain.CardToken{
		RunID:      domain.NormalizeRunID(runID),
		Provider:   strings.ToLower(providerID),
		Token:      uuid.New().String(),
		CardNumber: in.CardNumber,
		CardLast4:  last4(in.CardNumber),
		CardBrand:  in.CardBrand,
		CreatedAt:  time.Now().UTC(),
	}
	if err := e.store.SaveCardToken(ctx, ct); err != nil {
		return nil, err
	}
	return &domain.TokenizeResult{Token: ct}, nil
}

func (e *Engine) ZeroAuth(ctx context.Context, runID, providerID string, in *domain.ZeroAuthInput) (*domain.ZeroAuthResult, chaos.Result) {
	simRes := e.chaos.Evaluate(ctx, chaos.EvalInput{
		RunID:          domain.NormalizeRunID(runID),
		Provider:       strings.ToLower(providerID),
		Operation:      "zero_auth",
		CardNumber:     in.CardNumber,
		Amount:         0,
		HeaderScenario: in.HeaderScenario,
	})
	return &domain.ZeroAuthResult{
		Valid:      simRes.Scenario == domain.ScenarioApproved,
		Scenario:   simRes.Scenario,
		Cents:      simRes.Cents,
		IssuerTxID: uuid.New().String(),
	}, simRes
}

func (e *Engine) LookupCardBin(bin string) *domain.CardBinInfo {
	brand := "Visa"
	if strings.HasPrefix(bin, "5") {
		brand = "Mastercard"
	} else if strings.HasPrefix(bin, "3") {
		brand = "Amex"
	}
	return &domain.CardBinInfo{
		Bin:           bin,
		Status:        "00",
		Provider:      brand,
		CardType:      "Credit",
		ForeignCard:   false,
		CorporateCard: false,
		Issuer:        "Banco Simulado",
		IssuerCode:    "001",
	}
}

func shortHex(n int) string {
	s := strings.ReplaceAll(uuid.New().String(), "-", "")
	if n > len(s) {
		return s
	}
	return s[:n]
}

func last4(card string) string {
	if len(card) <= 4 {
		return card
	}
	return card[len(card)-4:]
}
