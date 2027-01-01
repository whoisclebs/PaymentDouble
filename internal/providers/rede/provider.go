package rede

import (
	_ "embed"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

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
		panic("rede GSM: " + err.Error())
	}
	return &Provider{gsm: tbl}
}

func (p *Provider) ID() string          { return "rede" }
func (p *Provider) DisplayName() string { return "Rede" }
func (p *Provider) APIVersion() string  { return "v2" }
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
		provider.CapOAuth,
		provider.CapAuthorize,
		provider.CapLookupByID,
		provider.CapLookupByReference,
		provider.CapCapture,
		provider.CapRefund,
		provider.CapListRefunds,
		provider.CapWebhooks,
	}
}

func (p *Provider) AuthSpec() provider.AuthSpec {
	return provider.AuthSpec{Kind: provider.AuthBearerStore}
}

func (p *Provider) Routes() []provider.RouteBinding {
	return []provider.RouteBinding{
		{Method: http.MethodPost, Pattern: "/oauth2/token", Operation: provider.OpOAuthToken, AuthRequired: false},
		{Method: http.MethodPost, Pattern: "/v2/transactions", Operation: provider.OpAuthorize, AuthRequired: true},
		{Method: http.MethodGet, Pattern: "/v2/transactions", Operation: provider.OpLookup, AuthRequired: true},
		{Method: http.MethodGet, Pattern: "/v2/transactions/:tid", Operation: provider.OpLookup, AuthRequired: true},
		{Method: http.MethodPut, Pattern: "/v2/transactions/:tid", Operation: provider.OpCapture, AuthRequired: true},
		{Method: http.MethodPost, Pattern: "/v2/transactions/:tid/refunds", Operation: provider.OpRefund, AuthRequired: true},
		{Method: http.MethodGet, Pattern: "/v2/transactions/:tid/refunds", Operation: provider.OpListRefunds, AuthRequired: true},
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
			r, _ := provider.JSONResponse(http.StatusNotFound, map[string]string{"error": "Transaction not found"})
			return r
		case domain.ErrDuplicateReference:
			r, _ := provider.JSONResponse(http.StatusConflict, map[string]string{
				"error":         "Duplicate Reference",
				"returnCode":    "122",
				"returnMessage": "Transação enviada anteriormente.",
			})
			return r
		case domain.ErrAmountExceeded:
			if strings.Contains(strings.ToLower(derr.Message), "capture") {
				r, _ := provider.JSONResponse(http.StatusBadRequest, map[string]string{
					"error":      "Capture amount exceeds authorized amount",
					"returnCode": "108",
				})
				return r
			}
			r, _ := provider.JSONResponse(http.StatusBadRequest, map[string]string{
				"error":      "Refund amount exceeds transaction amount",
				"returnCode": "373",
			})
			return r
		case domain.ErrInvalidTransition:
			r, _ := provider.JSONResponse(http.StatusBadRequest, map[string]string{"error": derr.Message})
			return r
		case domain.ErrInvalidPayload:
			r, _ := provider.JSONResponse(http.StatusBadRequest, map[string]string{"error": derr.Message})
			return r
		}
	}
	r, _ := provider.JSONResponse(http.StatusInternalServerError, map[string]string{"error": "Internal error"})
	return r
}

// OAuthProvider

func (p *Provider) DecodeOAuthRequest(req *provider.WireRequest) (*domain.OAuthTokenInput, error) {
	clientID, clientSecret, ok := provider.ParseBasicAuthHeader(req.Header("Authorization"))
	if !ok {
		return nil, domain.Unauthorized("Missing Basic Auth")
	}
	var tr TokenRequest
	if len(req.Body) > 0 && strings.Contains(strings.ToLower(req.Header("Content-Type")), "application/json") {
		if err := req.DecodeJSON(&tr); err != nil {
			return nil, domain.InvalidPayload(err.Error())
		}
	}
	if tr.GrantType == "" {
		tr.GrantType = req.FormValue("grant_type")
	}
	return &domain.OAuthTokenInput{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		GrantType:    tr.GrantType,
		Scope:        "transaction",
		ExpiresIn:    3600,
	}, nil
}

func (p *Provider) EncodeOAuthResponse(tok *domain.Token) (*provider.WireResponse, error) {
	return provider.JSONResponse(http.StatusOK, TokenResponse{
		AccessToken: tok.Token,
		TokenType:   "Bearer",
		ExpiresIn:   3600,
		Scope:       tok.Scope,
	})
}

// Authorizer

func (p *Provider) DecodeAuthorize(req *provider.WireRequest) (*domain.AuthorizeInput, error) {
	var body TransactionRequest
	if err := req.DecodeJSON(&body); err != nil {
		return nil, domain.InvalidPayload("Invalid JSON mapping")
	}
	capFlag := body.Capture
	hdrScenario := req.Header("X-PaymentDouble-Scenario")
	// Trigger exact documented Rede error codes (e.g. amount 3025) when no explicit override
	// or chaos card is used, while still letting dynamic rules override via Engine precedence.
	if hdrScenario == "" && body.CardNumber != "5555000055550000" {
		if _, exact := p.gsm.ExactAmounts[body.Amount]; exact {
			hdrScenario = string(domain.ScenarioGenericDenied)
		}
	}
	return &domain.AuthorizeInput{
		Reference:         body.Reference,
		Amount:            body.Amount,
		Currency:          "BRL",
		Installments:      body.Installments,
		Capture:           &capFlag,
		PaymentMethodType: body.Kind,
		CardNumber:        body.CardNumber,
		HeaderScenario:    hdrScenario,
	}, nil
}

func (p *Provider) EncodeAuthorize(res *domain.AuthorizeResult, entry provider.GSMEntry) (*provider.WireResponse, error) {
	authCode := "000000"
	if res.Payment.AuthCode != "" && entry.Code == "00" {
		authCode = res.Payment.AuthCode
	}
	resp := TransactionResponse{
		ReturnCode:        entry.Code,
		ReturnMessage:     entry.Message,
		Tid:               res.Payment.ExternalTID,
		Nsu:               res.Payment.NSU,
		AuthorizationCode: authCode,
		DateTime:          res.Payment.CreatedAt.Format(time.RFC3339),
		Amount:            res.Payment.Amount,
		Installments:      res.Payment.Installments,
		Status:            entry.ProviderStatus,
		Reference:         res.Payment.Reference,
	}
	return provider.JSONResponse(entry.HTTPStatus, resp)
}

// LookupProvider

func (p *Provider) DecodeLookup(req *provider.WireRequest) (*domain.LookupInput, error) {
	tid := req.Param("tid")
	if tid != "" {
		return &domain.LookupInput{ID: tid}, nil
	}
	ref := req.QueryValue("reference")
	if ref == "" {
		return nil, domain.InvalidPayload("Missing tid or reference")
	}
	return &domain.LookupInput{Reference: ref}, nil
}

func (p *Provider) EncodeLookup(pay *domain.Payment, _ *provider.GSMTable) (*provider.WireResponse, error) {
	return provider.JSONResponse(http.StatusOK, toTransactionResponse(pay))
}

// Capturer

func (p *Provider) DecodeCapture(req *provider.WireRequest) (*domain.CaptureInput, error) {
	var body TransactionRequest
	if len(req.Body) > 0 {
		_ = req.DecodeJSON(&body)
	}
	return &domain.CaptureInput{
		PaymentID: req.Param("tid"),
		Amount:    body.Amount,
	}, nil
}

func (p *Provider) EncodeCapture(res *domain.CaptureResult) (*provider.WireResponse, error) {
	return provider.JSONResponse(http.StatusOK, toTransactionResponse(res.Payment))
}

// Refunder

func (p *Provider) DecodeRefund(req *provider.WireRequest) (*domain.RefundInput, error) {
	var body RefundRequest
	if len(req.Body) > 0 {
		_ = req.DecodeJSON(&body)
	}
	return &domain.RefundInput{
		PaymentID: req.Param("tid"),
		Amount:    body.Amount,
	}, nil
}

func (p *Provider) EncodeRefund(res *domain.RefundResult) (*provider.WireResponse, error) {
	return provider.JSONResponse(http.StatusCreated, RefundResponse{
		ReturnCode:    "00",
		ReturnMessage: "Cancelamento com sucesso",
		RefundId:      res.Refund.ID,
		Tid:           res.Payment.ExternalTID,
		Amount:        res.Refund.Amount,
		Date:          res.Refund.CreatedAt.Format(time.RFC3339),
		Status:        "Refunded",
	})
}

// RefundLister

func (p *Provider) DecodeListRefunds(req *provider.WireRequest) (string, error) {
	return req.Param("tid"), nil
}

func (p *Provider) EncodeListRefunds(refunds []*domain.Refund) (*provider.WireResponse, error) {
	if len(refunds) == 0 {
		return provider.JSONResponse(http.StatusNotFound, map[string]string{"error": "No refunds found"})
	}
	out := make([]RefundResponse, len(refunds))
	for i, r := range refunds {
		out[i] = RefundResponse{
			ReturnCode:    r.ReturnCode,
			ReturnMessage: r.ReturnMessage,
			RefundId:      r.ID,
			Tid:           r.PaymentID,
			Amount:        r.Amount,
			Date:          r.CreatedAt.Format(time.RFC3339),
			Status:        r.Status,
		}
	}
	return provider.JSONResponse(http.StatusOK, map[string]any{"refunds": out})
}

// WebhookFormatter

func (p *Provider) FormatWebhook(event *domain.WebhookEvent) ([]byte, string, error) {
	if event.Payment == nil {
		return nil, "", nil
	}
	payload := WebhookPayload{
		Event:     event.Type,
		Tid:       event.Payment.ExternalTID,
		Reference: event.Payment.Reference,
		Status:    mapStatus(event.Payment.Status),
		Amount:    event.Payment.Amount,
		DateTime:  event.CreatedAt.Format(time.RFC3339),
	}
	b, err := json.Marshal(payload)
	return b, event.Type, err
}

func toTransactionResponse(pay *domain.Payment) TransactionResponse {
	authCode := pay.AuthCode
	if authCode == "" {
		authCode = "000000"
	}
	returnCode := "00"
	returnMessage := "Transação autorizada com sucesso"
	if pay.Status == domain.StatusDeclined {
		returnCode = "05"
		returnMessage = "Transação Negada"
	}
	return TransactionResponse{
		ReturnCode:        returnCode,
		ReturnMessage:     returnMessage,
		Tid:               pay.ExternalTID,
		Nsu:               pay.NSU,
		AuthorizationCode: authCode,
		DateTime:          pay.CreatedAt.Format(time.RFC3339),
		Amount:            pay.Amount,
		Installments:      pay.Installments,
		Status:            mapStatus(pay.Status),
		Reference:         pay.Reference,
	}
}

func mapStatus(st domain.PaymentStatus) string {
	switch st {
	case domain.StatusAuthorized:
		return "Authorized"
	case domain.StatusCaptured, domain.StatusPartiallyCaptured:
		return "Approved"
	case domain.StatusPartiallyRefunded:
		return "PartiallyRefunded"
	case domain.StatusRefunded, domain.StatusVoided:
		return "Canceled"
	case domain.StatusDeclined:
		return "Denied"
	default:
		return string(st)
	}
}
