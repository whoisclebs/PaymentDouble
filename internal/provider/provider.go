package provider

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strings"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

// Capability declares what flows a provider implements (inspired by Hyperswitch ConnectorV2 traits).
type Capability string

const (
	CapOAuth             Capability = "oauth"
	CapAuthorize         Capability = "authorize"
	CapCapture           Capability = "capture"
	CapRefund            Capability = "refund"
	CapListRefunds       Capability = "list_refunds"
	CapLookupByID        Capability = "lookup_by_id"
	CapLookupByReference Capability = "lookup_by_reference"
	CapChargeLookup      Capability = "charge_lookup"
	CapChargeCapture     Capability = "charge_capture"
	CapChargeCancel      Capability = "charge_cancel"
	CapTokenize          Capability = "tokenize"
	CapZeroAuth          Capability = "zero_auth"
	CapCardBin           Capability = "card_bin"
	CapWebhooks          Capability = "webhooks"
)

// Operation identifies which core engine pipeline a route dispatches to.
type Operation string

const (
	OpOAuthToken    Operation = "oauth_token"
	OpAuthorize     Operation = "authorize"
	OpLookup        Operation = "lookup"
	OpCapture       Operation = "capture"
	OpRefund        Operation = "refund"
	OpListRefunds   Operation = "list_refunds"
	OpGetCharge     Operation = "get_charge"
	OpCaptureCharge Operation = "capture_charge"
	OpCancelCharge  Operation = "cancel_charge"
	OpTokenize      Operation = "tokenize"
	OpZeroAuth      Operation = "zero_auth"
	OpCardBin       Operation = "card_bin"
)

// AuthKind configures declarative transport-layer authentication.
type AuthKind string

const (
	AuthNone                 AuthKind = "none"
	AuthBearerStore          AuthKind = "bearer_store"
	AuthBearerAny            AuthKind = "bearer_any"
	AuthHeadersAutoProvision AuthKind = "headers_auto_provision"
)

type AuthSpec struct {
	Kind            AuthKind `json:"kind"`
	RequiredHeaders []string `json:"requiredHeaders,omitempty"`
}

// RouteBinding maps a provider-relative HTTP route to a core Operation.
type RouteBinding struct {
	Method       string    `json:"method"`
	Pattern      string    `json:"pattern"`
	Operation    Operation `json:"operation"`
	AuthRequired bool      `json:"authRequired"`
}

// WireRequest is a framework-agnostic representation of an inbound HTTP request.
type WireRequest struct {
	Method  string
	Path    string
	Params  map[string]string
	Query   url.Values
	Headers http.Header
	Body    []byte
	Form    url.Values
}

func (r *WireRequest) Header(name string) string {
	return r.Headers.Get(name)
}

func (r *WireRequest) Param(name string) string {
	if r.Params == nil {
		return ""
	}
	return r.Params[name]
}

func (r *WireRequest) QueryValue(name string) string {
	if r.Query == nil {
		return ""
	}
	return r.Query.Get(name)
}

func (r *WireRequest) FormValue(name string) string {
	if r.Form == nil {
		return ""
	}
	return r.Form.Get(name)
}

func (r *WireRequest) DecodeJSON(v any) error {
	return json.Unmarshal(r.Body, v)
}

// WireResponse is a framework-agnostic representation of an outbound HTTP response.
type WireResponse struct {
	Status      int
	ContentType string
	Headers     map[string]string
	Body        []byte
}

// JSONResponse encodes v as a JSON WireResponse with the given HTTP status.
func JSONResponse(status int, v any) (*WireResponse, error) {
	if v == nil {
		return &WireResponse{Status: status}, nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return &WireResponse{
		Status:      status,
		ContentType: "application/json",
		Body:        b,
	}, nil
}

// StatusResponse returns an empty response with the specified HTTP status code.
func StatusResponse(status int) *WireResponse {
	return &WireResponse{Status: status}
}

// Base Provider interface implemented by every gateway adapter.
type Provider interface {
	ID() string
	DisplayName() string
	APIVersion() string
	Policy() domain.ProviderPolicy
	Capabilities() []Capability
	AuthSpec() AuthSpec
	Routes() []RouteBinding
	GSM() *GSMTable
	EncodeError(err error) *WireResponse
}

// Optional capability interfaces — providers implement only the flows they support.

type OAuthProvider interface {
	DecodeOAuthRequest(req *WireRequest) (*domain.OAuthTokenInput, error)
	EncodeOAuthResponse(tok *domain.Token) (*WireResponse, error)
}

type Authorizer interface {
	DecodeAuthorize(req *WireRequest) (*domain.AuthorizeInput, error)
	EncodeAuthorize(res *domain.AuthorizeResult, entry GSMEntry) (*WireResponse, error)
}

type LookupProvider interface {
	DecodeLookup(req *WireRequest) (*domain.LookupInput, error)
	EncodeLookup(p *domain.Payment, gsm *GSMTable) (*WireResponse, error)
}

type Capturer interface {
	DecodeCapture(req *WireRequest) (*domain.CaptureInput, error)
	EncodeCapture(res *domain.CaptureResult) (*WireResponse, error)
}

type Refunder interface {
	DecodeRefund(req *WireRequest) (*domain.RefundInput, error)
	EncodeRefund(res *domain.RefundResult) (*WireResponse, error)
}

type RefundLister interface {
	DecodeListRefunds(req *WireRequest) (paymentID string, err error)
	EncodeListRefunds(refunds []*domain.Refund) (*WireResponse, error)
}

type ChargeProvider interface {
	DecodeGetCharge(req *WireRequest) (chargeID string, err error)
	DecodeCaptureCharge(req *WireRequest) (*domain.CaptureChargeInput, error)
	DecodeCancelCharge(req *WireRequest) (*domain.CancelChargeInput, error)
	EncodeCharge(ch *domain.Charge, gsm *GSMTable) (*WireResponse, error)
}

type Tokenizer interface {
	DecodeTokenize(req *WireRequest) (*domain.TokenizeInput, error)
	EncodeTokenize(res *domain.TokenizeResult) (*WireResponse, error)
}

type ZeroAuther interface {
	DecodeZeroAuth(req *WireRequest) (*domain.ZeroAuthInput, error)
	EncodeZeroAuth(res *domain.ZeroAuthResult, entry GSMEntry) (*WireResponse, error)
}

type CardBinProvider interface {
	DecodeCardBin(req *WireRequest) (bin string, err error)
	EncodeCardBin(info *domain.CardBinInfo) (*WireResponse, error)
}

type WebhookFormatter interface {
	FormatWebhook(event *domain.WebhookEvent) (payload []byte, eventType string, err error)
}

// ParseBasicAuthHeader extracts clientID and clientSecret from an Authorization Basic header.
func ParseBasicAuthHeader(authHeader string) (string, string, bool) {
	if authHeader == "" || !strings.HasPrefix(strings.ToLower(authHeader), "basic ") {
		return "", "", false
	}
	req := &http.Request{Header: http.Header{"Authorization": []string{authHeader}}}
	return req.BasicAuth()
}
