package main

import (
	"bytes"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"
	"unicode"
)

type scaffoldData struct {
	ID          string
	DisplayName string
	APIVersion  string
}

func main() {
	name := flag.String("name", "", "Provider identifier (lowercase, e.g. pagarme)")
	version := flag.String("version", "v1", "Provider API version (e.g. v1, v5)")
	outDir := flag.String("out", "internal/providers", "Parent directory for generated provider package")
	flag.Parse()

	if err := run(*name, *version, *outDir); err != nil {
		fmt.Fprintf(os.Stderr, "pdgen: %v\n", err)
		os.Exit(1)
	}
}

func run(rawName, version, outDir string) error {
	id := strings.ToLower(strings.TrimSpace(rawName))
	if id == "" {
		return fmt.Errorf("-name is required")
	}
	for _, r := range id {
		if !unicode.IsLower(r) && !unicode.IsDigit(r) && r != '_' {
			return fmt.Errorf("invalid provider name %q: use lowercase letters, digits, or '_'", rawName)
		}
	}
	if strings.TrimSpace(version) == "" {
		version = "v1"
	}

	data := scaffoldData{
		ID:          id,
		DisplayName: titleCase(id),
		APIVersion:  version,
	}

	target := filepath.Join(outDir, id)
	if err := os.MkdirAll(target, 0o755); err != nil {
		return err
	}

	files := map[string]string{
		"errors.yaml": errorsTemplate,
		"models.go":   modelsTemplate,
		"codec.go":    codecTemplate,
		"provider.go": providerTemplate,
	}
	for fname, tmplSrc := range files {
		tpl, err := template.New(fname).Parse(tmplSrc)
		if err != nil {
			return err
		}
		var buf bytes.Buffer
		if err := tpl.Execute(&buf, data); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(target, fname), buf.Bytes(), 0o644); err != nil {
			return err
		}
	}
	fmt.Printf("Generated provider scaffold at %s\n", target)
	fmt.Printf("Next step: register %s.New() in internal/app/app.go\n", id)
	return nil
}

func titleCase(s string) string {
	parts := strings.Split(s, "_")
	for i, p := range parts {
		if p == "" {
			continue
		}
		r := []rune(p)
		r[0] = unicode.ToUpper(r[0])
		parts[i] = string(r)
	}
	return strings.Join(parts, " ")
}

const errorsTemplate = `provider: {{.ID}}
api_version: {{.APIVersion}}

default_decline:
  code: "05"
  message: "Transaction declined"
  http_status: 400
  provider_status: "DECLINED"

success:
  authorized:
    code: "00"
    message: "Authorized"
    http_status: 201
    provider_status: "AUTHORIZED"
  captured:
    code: "00"
    message: "Captured"
    http_status: 201
    provider_status: "CAPTURED"

scenarios:
  ScenarioInsufficientFunds:
    code: "51"
    message: "Insufficient funds"
    http_status: 400
    provider_status: "DECLINED"
  ScenarioExpiredCard:
    code: "54"
    message: "Expired card"
    http_status: 400
    provider_status: "DECLINED"
`

const modelsTemplate = `package {{.ID}}

type AuthorizeRequest struct {
	Reference  string ` + "`json:\"reference\"`" + `
	Amount     int    ` + "`json:\"amount\"`" + `
	CardNumber string ` + "`json:\"cardNumber\"`" + `
	Capture    *bool  ` + "`json:\"capture,omitempty\"`" + `
}

type PaymentResponse struct {
	ID        string ` + "`json:\"id\"`" + `
	Reference string ` + "`json:\"reference,omitempty\"`" + `
	Amount    int    ` + "`json:\"amount\"`" + `
	Status    string ` + "`json:\"status\"`" + `
	Code      string ` + "`json:\"code\"`" + `
	Message   string ` + "`json:\"message\"`" + `
}
`

const codecTemplate = `package {{.ID}}

import (
	"net/http"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
	"github.com/whoisclebs/PaymentDouble/internal/provider"
)

func (p *Provider) DecodeAuthorize(req *provider.WireRequest) (*domain.AuthorizeInput, error) {
	var body AuthorizeRequest
	if err := req.DecodeJSON(&body); err != nil {
		return nil, domain.InvalidPayload("invalid JSON payload")
	}
	return &domain.AuthorizeInput{
		Reference:      body.Reference,
		Amount:         body.Amount,
		Currency:       "BRL",
		Capture:        body.Capture,
		CardNumber:     body.CardNumber,
		HeaderScenario: req.Header("X-PaymentDouble-Scenario"),
	}, nil
}

func (p *Provider) EncodeAuthorize(res *domain.AuthorizeResult, entry provider.GSMEntry) (*provider.WireResponse, error) {
	return provider.JSONResponse(entry.HTTPStatus, PaymentResponse{
		ID:        res.Payment.ID,
		Reference: res.Payment.Reference,
		Amount:    res.Payment.Amount,
		Status:    entry.ProviderStatus,
		Code:      entry.Code,
		Message:   entry.Message,
	})
}

func (p *Provider) DecodeLookup(req *provider.WireRequest) (*domain.LookupInput, error) {
	return &domain.LookupInput{ID: req.Param("id")}, nil
}

func (p *Provider) EncodeLookup(pay *domain.Payment, _ *provider.GSMTable) (*provider.WireResponse, error) {
	return provider.JSONResponse(http.StatusOK, PaymentResponse{
		ID:        pay.ID,
		Reference: pay.Reference,
		Amount:    pay.Amount,
		Status:    string(pay.Status),
	})
}
`

const providerTemplate = `package {{.ID}}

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
		panic("{{.ID}} GSM: " + err.Error())
	}
	return &Provider{gsm: tbl}
}

func (p *Provider) ID() string          { return "{{.ID}}" }
func (p *Provider) DisplayName() string { return "{{.DisplayName}}" }
func (p *Provider) APIVersion() string  { return "{{.APIVersion}}" }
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
	}
}

func (p *Provider) AuthSpec() provider.AuthSpec {
	return provider.AuthSpec{Kind: provider.AuthBearerAny}
}

func (p *Provider) Routes() []provider.RouteBinding {
	return []provider.RouteBinding{
		{Method: http.MethodPost, Pattern: "/{{.APIVersion}}/payments", Operation: provider.OpAuthorize, AuthRequired: true},
		{Method: http.MethodGet, Pattern: "/{{.APIVersion}}/payments/:id", Operation: provider.OpLookup, AuthRequired: true},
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
			r, _ := provider.JSONResponse(http.StatusNotFound, map[string]string{"error": derr.Message})
			return r
		case domain.ErrDuplicateReference:
			r, _ := provider.JSONResponse(http.StatusConflict, map[string]string{"error": derr.Message})
			return r
		default:
			r, _ := provider.JSONResponse(http.StatusBadRequest, map[string]string{"error": derr.Message})
			return r
		}
	}
	r, _ := provider.JSONResponse(http.StatusInternalServerError, map[string]string{"error": "internal error"})
	return r
}
`
