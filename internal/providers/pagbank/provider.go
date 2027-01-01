package pagbank

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
	"github.com/whoisclebs/PaymentDouble/internal/provider"
)

//go:embed errors.yaml
var errorsYAML []byte

type Provider struct {
	gsm *provider.GSMTable
}

func New() *Provider {
	tbl, err := provider.LoadGSM(errorsYAML)
	if err != nil {
		panic("pagbank GSM: " + err.Error())
	}
	return &Provider{gsm: tbl}
}

func (p *Provider) ID() string          { return "pagbank" }
func (p *Provider) DisplayName() string { return "PagBank" }
func (p *Provider) APIVersion() string  { return "orders-v4" }
func (p *Provider) GSM() *provider.GSMTable {
	return p.gsm
}

func (p *Provider) Policy() domain.ProviderPolicy {
	return domain.ProviderPolicy{
		PersistDeclined:         false,
		AllowPartialCapture:     true,
		AllowPartialRefund:      true,
		AutoCaptureDefault:      false,
		DuplicateReferenceError: true,
	}
}

func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.CapAuthorize,
		provider.CapLookupByID,
		provider.CapChargeLookup,
		provider.CapChargeCapture,
		provider.CapChargeCancel,
	}
}

func (p *Provider) AuthSpec() provider.AuthSpec {
	return provider.AuthSpec{Kind: provider.AuthBearerAny}
}

func (p *Provider) Routes() []provider.RouteBinding {
	return []provider.RouteBinding{
		{Method: http.MethodPost, Pattern: "/orders", Operation: provider.OpAuthorize, AuthRequired: true},
		{Method: http.MethodGet, Pattern: "/orders/:id", Operation: provider.OpLookup, AuthRequired: true},
		{Method: http.MethodGet, Pattern: "/charges/:id", Operation: provider.OpGetCharge, AuthRequired: true},
		{Method: http.MethodPost, Pattern: "/charges/:id/capture", Operation: provider.OpCaptureCharge, AuthRequired: true},
		{Method: http.MethodPost, Pattern: "/charges/:id/cancel", Operation: provider.OpCancelCharge, AuthRequired: true},
	}
}

func (p *Provider) EncodeError(err error) *provider.WireResponse {
	var derr *domain.DomainError
	if errors.As(err, &derr) {
		switch derr.Code {
		case domain.ErrUnauthorized:
			r, _ := provider.JSONResponse(http.StatusUnauthorized, map[string]string{"error": derr.Message})
			return r
		case domain.ErrNotFound:
			msg := "Order not found"
			if strings.Contains(strings.ToLower(derr.Message), "charge") {
				msg = "Charge not found"
			}
			r, _ := provider.JSONResponse(http.StatusNotFound, ErrorResponse{
				ErrorMessages: []ErrorMessage{{Description: msg}},
			})
			return r
		case domain.ErrDuplicateReference:
			r, _ := provider.JSONResponse(http.StatusConflict, ErrorResponse{
				ErrorMessages: []ErrorMessage{{Description: "Duplicate Reference"}},
			})
			return r
		case domain.ErrAmountExceeded:
			r, _ := provider.JSONResponse(http.StatusBadRequest, ErrorResponse{
				ErrorMessages: []ErrorMessage{{Description: derr.Message}},
			})
			return r
		case domain.ErrInvalidTransition:
			r, _ := provider.JSONResponse(http.StatusBadRequest, ErrorResponse{
				ErrorMessages: []ErrorMessage{{Description: derr.Message}},
			})
			return r
		case domain.ErrInvalidPayload:
			r, _ := provider.JSONResponse(http.StatusBadRequest, ErrorResponse{
				ErrorMessages: []ErrorMessage{{Description: derr.Message}},
			})
			return r
		}
	}
	r, _ := provider.JSONResponse(http.StatusInternalServerError, ErrorResponse{
		ErrorMessages: []ErrorMessage{{Description: "Internal error"}},
	})
	return r
}

// Authorizer

func (p *Provider) DecodeAuthorize(req *provider.WireRequest) (*domain.AuthorizeInput, error) {
	var body OrderRequest
	if err := req.DecodeJSON(&body); err != nil {
		return nil, domain.InvalidPayload("Invalid format")
	}
	if len(body.Charges) == 0 {
		return nil, domain.InvalidPayload("Charges missing")
	}

	mainCharge := body.Charges[0]
	charges := make([]domain.ChargeInput, len(body.Charges))
	for i, ch := range body.Charges {
		pmJSON, _ := json.Marshal(ch.PaymentMethod)
		charges[i] = domain.ChargeInput{
			ID:                "CHAR_" + shortHex(20),
			Reference:         ch.ReferenceId,
			Amount:            ch.Amount.Value,
			Currency:          ch.Amount.Currency,
			Installments:      ch.PaymentMethod.Installments,
			Capture:           ch.PaymentMethod.Capture,
			PaymentMethodType: ch.PaymentMethod.Type,
			CardNumber:        ch.PaymentMethod.Card.Number,
			ProviderMeta: map[string]any{
				"paymentMethodRaw": string(pmJSON),
			},
		}
	}

	capFlag := mainCharge.PaymentMethod.Capture
	return &domain.AuthorizeInput{
		PaymentID:         "ORDE_" + shortHex(20),
		Reference:         body.ReferenceId,
		Amount:            mainCharge.Amount.Value,
		Currency:          mainCharge.Amount.Currency,
		Installments:      mainCharge.PaymentMethod.Installments,
		Capture:           &capFlag,
		PaymentMethodType: mainCharge.PaymentMethod.Type,
		CardNumber:        mainCharge.PaymentMethod.Card.Number,
		HeaderScenario:    req.Header("X-PaymentDouble-Scenario"),
		Charges:           charges,
	}, nil
}

func (p *Provider) EncodeAuthorize(res *domain.AuthorizeResult, entry provider.GSMEntry) (*provider.WireResponse, error) {
	respCharges := make([]Charge, len(res.Payment.Charges))
	for i, ch := range res.Payment.Charges {
		respCharges[i] = toChargeDTO(ch, entry.Code, entry.Message, entry.ProviderStatus)
	}
	return provider.JSONResponse(entry.HTTPStatus, OrderResponse{
		Id:          res.Payment.ID,
		ReferenceId: res.Payment.Reference,
		CreatedAt:   res.Payment.CreatedAt.Format(time.RFC3339),
		Charges:     respCharges,
	})
}

// LookupProvider

func (p *Provider) DecodeLookup(req *provider.WireRequest) (*domain.LookupInput, error) {
	return &domain.LookupInput{ID: req.Param("id")}, nil
}

func (p *Provider) EncodeLookup(pay *domain.Payment, gsm *provider.GSMTable) (*provider.WireResponse, error) {
	respCharges := make([]Charge, len(pay.Charges))
	for i, ch := range pay.Charges {
		code, msg, status := resolveChargeOutcome(ch, gsm)
		respCharges[i] = toChargeDTO(ch, code, msg, status)
	}
	return provider.JSONResponse(http.StatusOK, OrderResponse{
		Id:          pay.ID,
		ReferenceId: pay.Reference,
		CreatedAt:   pay.CreatedAt.Format(time.RFC3339),
		Charges:     respCharges,
	})
}

// ChargeProvider

func (p *Provider) DecodeGetCharge(req *provider.WireRequest) (string, error) {
	return req.Param("id"), nil
}

func (p *Provider) DecodeCaptureCharge(req *provider.WireRequest) (*domain.CaptureChargeInput, error) {
	var body CaptureRequest
	if len(req.Body) > 0 {
		_ = req.DecodeJSON(&body)
	}
	return &domain.CaptureChargeInput{
		ChargeID: req.Param("id"),
		Amount:   body.Amount.Value,
	}, nil
}

func (p *Provider) DecodeCancelCharge(req *provider.WireRequest) (*domain.CancelChargeInput, error) {
	var body RefundRequest
	if len(req.Body) > 0 {
		_ = req.DecodeJSON(&body)
	}
	return &domain.CancelChargeInput{
		ChargeID: req.Param("id"),
		Amount:   body.Amount.Value,
	}, nil
}

func (p *Provider) EncodeCharge(ch *domain.Charge, gsm *provider.GSMTable) (*provider.WireResponse, error) {
	code, msg, status := resolveChargeOutcome(ch, gsm)
	return provider.JSONResponse(http.StatusOK, toChargeDTO(ch, code, msg, status))
}

func resolveChargeOutcome(ch *domain.Charge, gsm *provider.GSMTable) (code, msg, status string) {
	status = mapChargeStatus(ch.Status)
	code = ch.ReturnCode
	msg = ch.ReturnMessage
	if code == "" && gsm != nil {
		entry := gsm.Success.Authorized
		if ch.Status == domain.StatusCaptured {
			entry = gsm.Success.Captured
		}
		code = entry.Code
		msg = entry.Message
	}
	return code, msg, status
}

func toChargeDTO(ch *domain.Charge, code, msg, status string) Charge {
	var pm PaymentMethod
	if ch.ProviderMeta != nil {
		if raw, ok := ch.ProviderMeta["paymentMethodRaw"].(string); ok && raw != "" {
			_ = json.Unmarshal([]byte(raw), &pm)
		}
	}
	if pm.Type == "" {
		pm.Type = ch.PaymentMethodType
		pm.Installments = ch.Installments
	}
	return Charge{
		Id:          ch.ID,
		ReferenceId: ch.Reference,
		Status:      status,
		CreatedAt:   ch.CreatedAt.Format(time.RFC3339),
		Amount: Amount{
			Value:    ch.Amount,
			Currency: ch.Currency,
		},
		PaymentMethod: pm,
		PaymentResponse: &PaymentResponse{
			Code:    code,
			Message: msg,
		},
	}
}

func mapChargeStatus(st domain.PaymentStatus) string {
	switch st {
	case domain.StatusAuthorized:
		return "AUTHORIZED"
	case domain.StatusCaptured, domain.StatusPartiallyCaptured:
		return "PAID"
	case domain.StatusVoided, domain.StatusRefunded, domain.StatusPartiallyRefunded:
		return "CANCELED"
	case domain.StatusDeclined:
		return "DECLINED"
	default:
		return string(st)
	}
}

func shortHex(n int) string {
	s := strings.ReplaceAll(uuid.New().String(), "-", "")
	if n > len(s) {
		return s
	}
	return s[:n]
}
