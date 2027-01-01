package adiq

import (
	_ "embed"
	"errors"
	"net/http"
	"strings"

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
		panic("adiq GSM: " + err.Error())
	}
	return &Provider{gsm: tbl}
}

func (p *Provider) ID() string          { return "adiq" }
func (p *Provider) DisplayName() string { return "Adiq" }
func (p *Provider) APIVersion() string  { return "v1" }
func (p *Provider) GSM() *provider.GSMTable {
	return p.gsm
}

func (p *Provider) Policy() domain.ProviderPolicy {
	return domain.ProviderPolicy{
		PersistDeclined:         true,
		AllowPartialCapture:     false,
		AllowPartialRefund:      false,
		AutoCaptureDefault:      false,
		DuplicateReferenceError: false,
	}
}

func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.CapOAuth,
		provider.CapTokenize,
		provider.CapAuthorize,
	}
}

func (p *Provider) AuthSpec() provider.AuthSpec {
	return provider.AuthSpec{Kind: provider.AuthBearerStore}
}

func (p *Provider) Routes() []provider.RouteBinding {
	return []provider.RouteBinding{
		{Method: http.MethodPost, Pattern: "/v1/oauth", Operation: provider.OpOAuthToken, AuthRequired: false},
		{Method: http.MethodPost, Pattern: "/oauth2/token", Operation: provider.OpOAuthToken, AuthRequired: false},
		{Method: http.MethodPost, Pattern: "/v1/tokens", Operation: provider.OpTokenize, AuthRequired: true},
		{Method: http.MethodPost, Pattern: "/v1/payments", Operation: provider.OpAuthorize, AuthRequired: true},
	}
}

func (p *Provider) EncodeError(err error) *provider.WireResponse {
	var derr *domain.DomainError
	if errors.As(err, &derr) {
		switch derr.Code {
		case domain.ErrUnauthorized:
			r, _ := provider.JSONResponse(http.StatusUnauthorized, map[string]string{"error": derr.Message})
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
	clientID, clientSecret, _ := provider.ParseBasicAuthHeader(req.Header("Authorization"))
	return &domain.OAuthTokenInput{
		ClientID:     clientID,
		ClientSecret: clientSecret,
		Scope:        "GatewayEcommerce",
		ExpiresIn:    36000,
	}, nil
}

func (p *Provider) EncodeOAuthResponse(tok *domain.Token) (*provider.WireResponse, error) {
	return provider.JSONResponse(http.StatusOK, map[string]string{
		"accessToken": tok.Token,
		"tokenType":   "Bearer",
		"expiresIn":   "36000",
		"scope":       tok.Scope,
	})
}

// Tokenizer

func (p *Provider) DecodeTokenize(req *provider.WireRequest) (*domain.TokenizeInput, error) {
	var body TokenRequest
	if len(req.Body) > 0 {
		_ = req.DecodeJSON(&body)
	}
	return &domain.TokenizeInput{
		CardNumber: body.CardNumber,
		CardBrand:  body.Brand,
	}, nil
}

func (p *Provider) EncodeTokenize(res *domain.TokenizeResult) (*provider.WireResponse, error) {
	return provider.JSONResponse(http.StatusOK, TokenResponse{
		NumberToken: res.Token.Token,
	})
}

// Authorizer

func (p *Provider) DecodeAuthorize(req *provider.WireRequest) (*domain.AuthorizeInput, error) {
	var body PaymentRequest
	if len(req.Body) > 0 {
		if err := req.DecodeJSON(&body); err != nil {
			return nil, domain.InvalidPayload("Invalid payload format")
		}
	}
	currency := body.Payment.CurrencyCode
	if currency == "" {
		currency = "BRL"
	}
	return &domain.AuthorizeInput{
		PaymentID:         strings.ReplaceAll(uuid.New().String(), "-", ""),
		Amount:            body.Payment.Amount,
		Currency:          currency,
		Installments:      body.Payment.Installments,
		PaymentMethodType: body.Payment.TransactionType,
		CardNumber:        body.CardInfo.CardNumber,
		CardToken:         body.CardInfo.NumberToken,
		CardBrand:         body.CardInfo.Brand,
		HeaderScenario:    req.Header("X-PaymentDouble-Scenario"),
	}, nil
}

func (p *Provider) EncodeAuthorize(res *domain.AuthorizeResult, entry provider.GSMEntry) (*provider.WireResponse, error) {
	if entry.ExtraBool("is_504") {
		return provider.StatusResponse(http.StatusGatewayTimeout), nil
	}
	if entry.ExtraBool("is_array_host") {
		return provider.JSONResponse(entry.HTTPStatus, []ErrorItem{
			{
				Tag:         entry.Code,
				Description: entry.Message,
				Brand:       res.Payment.CardBrand,
			},
		})
	}
	return provider.JSONResponse(entry.HTTPStatus, PaymentResponse{
		PaymentAuthorization: PaymentAuthorization{
			ReturnCode:        entry.Code,
			Description:       entry.Message,
			PaymentId:         res.Payment.ID,
			AuthorizationCode: res.Payment.AuthCode,
			Amount:            res.Payment.Amount,
		},
	})
}
