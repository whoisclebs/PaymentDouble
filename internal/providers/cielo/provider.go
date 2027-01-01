package cielo

import (
	_ "embed"
	"errors"
	"net/http"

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
		panic("cielo GSM: " + err.Error())
	}
	return &Provider{gsm: tbl}
}

func (p *Provider) ID() string          { return "cielo" }
func (p *Provider) DisplayName() string { return "Cielo" }
func (p *Provider) APIVersion() string  { return "1" }
func (p *Provider) GSM() *provider.GSMTable {
	return p.gsm
}

func (p *Provider) Policy() domain.ProviderPolicy {
	return domain.ProviderPolicy{
		PersistDeclined:         true,
		AllowPartialCapture:     false,
		AllowPartialRefund:      false,
		AutoCaptureDefault:      false,
		DuplicateReferenceError: true,
	}
}

func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{
		provider.CapAuthorize,
		provider.CapLookupByID,
		provider.CapZeroAuth,
		provider.CapCardBin,
	}
}

func (p *Provider) AuthSpec() provider.AuthSpec {
	return provider.AuthSpec{
		Kind:            provider.AuthHeadersAutoProvision,
		RequiredHeaders: []string{"MerchantId", "MerchantKey"},
	}
}

func (p *Provider) Routes() []provider.RouteBinding {
	return []provider.RouteBinding{
		{Method: http.MethodPost, Pattern: "/1/sales", Operation: provider.OpAuthorize, AuthRequired: true},
		{Method: http.MethodGet, Pattern: "/1/sales/:paymentId", Operation: provider.OpLookup, AuthRequired: true},
		{Method: http.MethodPost, Pattern: "/1/zeroauth", Operation: provider.OpZeroAuth, AuthRequired: true},
		{Method: http.MethodGet, Pattern: "/1/cardBin/:bin", Operation: provider.OpCardBin, AuthRequired: true},
	}
}

func (p *Provider) EncodeError(err error) *provider.WireResponse {
	var derr *domain.DomainError
	if errors.As(err, &derr) {
		switch derr.Code {
		case domain.ErrUnauthorized:
			r, _ := provider.JSONResponse(http.StatusUnauthorized, map[string]string{"Message": "Não autorizado. Credenciais ausentes."})
			return r
		case domain.ErrNotFound:
			r, _ := provider.JSONResponse(http.StatusNotFound, map[string]string{"error": "Transaction not found"})
			return r
		case domain.ErrDuplicateReference:
			r, _ := provider.JSONResponse(http.StatusConflict, map[string]string{"Message": "MerchantOrderId already exists in the system"})
			return r
		case domain.ErrInvalidPayload:
			r, _ := provider.JSONResponse(http.StatusBadRequest, map[string]string{"Message": "Invalid payload format"})
			return r
		}
	}
	r, _ := provider.JSONResponse(http.StatusInternalServerError, map[string]string{"Message": "Internal error"})
	return r
}

// Authorizer

func (p *Provider) DecodeAuthorize(req *provider.WireRequest) (*domain.AuthorizeInput, error) {
	var body SaleRequest
	if err := req.DecodeJSON(&body); err != nil {
		return nil, domain.InvalidPayload("Invalid payload format")
	}
	return &domain.AuthorizeInput{
		Reference:         body.MerchantOrderId,
		Amount:            body.Payment.Amount,
		Currency:          "BRL",
		Installments:      body.Payment.Installments,
		Capture:           body.Payment.Capture,
		PaymentMethodType: body.Payment.Type,
		CardNumber:        body.Payment.CreditCard.CardNumber,
		CardToken:         body.Payment.CreditCard.CardToken,
		CardBrand:         body.Payment.CreditCard.Brand,
		HeaderScenario:    req.Header("X-PaymentDouble-Scenario"),
	}, nil
}

func (p *Provider) EncodeAuthorize(res *domain.AuthorizeResult, entry provider.GSMEntry) (*provider.WireResponse, error) {
	statusCode, ok := entry.ExtraInt("status_code")
	if !ok {
		statusCode = 3
		if res.Approved {
			statusCode = 1
		}
	}
	authCode := ""
	if entry.Code == "00" || entry.Code == "4" {
		authCode = res.Payment.AuthCode
	}
	resp := SaleResponse{
		MerchantOrderId: res.Payment.Reference,
		Payment: PaymentResponse{
			PaymentId:         res.Payment.ID,
			Type:              res.Payment.PaymentMethodType,
			Amount:            res.Payment.Amount,
			Currency:          "BRL",
			Country:           "BRA",
			Provider:          "Simulado",
			ReturnCode:        entry.Code,
			ReturnMessage:     entry.Message,
			Status:            statusCode,
			Tid:               res.Payment.ExternalTID,
			ProofOfSale:       res.Payment.ProofOfSale,
			AuthorizationCode: authCode,
			Links: []Link{
				{Method: "GET", Rel: "self", Href: "/cielo/1/sales/" + res.Payment.ID},
			},
		},
	}
	return provider.JSONResponse(entry.HTTPStatus, resp)
}

// LookupProvider

func (p *Provider) DecodeLookup(req *provider.WireRequest) (*domain.LookupInput, error) {
	return &domain.LookupInput{ID: req.Param("paymentId")}, nil
}

func (p *Provider) EncodeLookup(pay *domain.Payment, gsm *provider.GSMTable) (*provider.WireResponse, error) {
	isCapture := pay.Status == domain.StatusCaptured
	cents := pay.Amount % 100
	if cents < 0 {
		cents = -cents
	}
	entry := gsm.Resolve(pay.Scenario, pay.Amount, cents, isCapture)
	statusCode, ok := entry.ExtraInt("status_code")
	if !ok {
		switch pay.Status {
		case domain.StatusAuthorized:
			statusCode = 1
		case domain.StatusCaptured:
			statusCode = 2
		case domain.StatusVoided, domain.StatusRefunded:
			statusCode = 10
		default:
			statusCode = 3
		}
	}
	authCode := ""
	if entry.Code == "00" || entry.Code == "4" {
		authCode = pay.AuthCode
	}
	resp := SaleResponse{
		MerchantOrderId: pay.Reference,
		Payment: PaymentResponse{
			PaymentId:         pay.ID,
			Type:              pay.PaymentMethodType,
			Amount:            pay.Amount,
			Currency:          "BRL",
			Country:           "BRA",
			Provider:          "Simulado",
			ReturnCode:        entry.Code,
			ReturnMessage:     entry.Message,
			Status:            statusCode,
			Tid:               pay.ExternalTID,
			ProofOfSale:       pay.ProofOfSale,
			AuthorizationCode: authCode,
			Links: []Link{
				{Method: "GET", Rel: "self", Href: "/cielo/1/sales/" + pay.ID},
			},
		},
	}
	return provider.JSONResponse(http.StatusOK, resp)
}

// ZeroAuther

func (p *Provider) DecodeZeroAuth(req *provider.WireRequest) (*domain.ZeroAuthInput, error) {
	var body ZeroAuthRequest
	if err := req.DecodeJSON(&body); err != nil {
		return nil, domain.InvalidPayload("Invalid payload format")
	}
	return &domain.ZeroAuthInput{
		CardNumber:     body.CardNumber,
		CardBrand:      body.Brand,
		CardType:       body.CardType,
		HeaderScenario: req.Header("X-PaymentDouble-Scenario"),
	}, nil
}

func (p *Provider) EncodeZeroAuth(res *domain.ZeroAuthResult, entry provider.GSMEntry) (*provider.WireResponse, error) {
	return provider.JSONResponse(entry.HTTPStatus, ZeroAuthResponse{
		ValidCvc:            entry.Code == "00",
		ReturnCode:          entry.Code,
		ReturnMessage:       entry.Message,
		IssuerTransactionId: res.IssuerTxID,
	})
}

// CardBinProvider

func (p *Provider) DecodeCardBin(req *provider.WireRequest) (string, error) {
	return req.Param("bin"), nil
}

func (p *Provider) EncodeCardBin(info *domain.CardBinInfo) (*provider.WireResponse, error) {
	return provider.JSONResponse(http.StatusOK, CardBinResponse{
		Status:        info.Status,
		Provider:      info.Provider,
		CardType:      info.CardType,
		ForeignCard:   info.ForeignCard,
		CorporateCard: info.CorporateCard,
		Issuer:        info.Issuer,
		IssuerCode:    info.IssuerCode,
	})
}
