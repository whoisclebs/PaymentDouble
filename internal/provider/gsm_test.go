package provider

import (
	"testing"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

func TestGSMResolution(t *testing.T) {
	raw := []byte(`
provider: demo
api_version: v1
default_decline:
  code: "%02d"
  message: "Generic decline"
  http_status: 400
  provider_status: "Denied"
success:
  authorized:
    code: "00"
    message: "Authorized"
    http_status: 201
    provider_status: "Authorized"
  captured:
    code: "00"
    message: "Captured"
    http_status: 201
    provider_status: "Approved"
scenarios:
  ScenarioInsufficientFunds:
    code: "51"
    message: "Insufficient funds"
    http_status: 400
    provider_status: "Denied"
    extra:
      status_code: 3
exact_amounts:
  3025:
    code: "3025"
    message: "Deny category 01"
    http_status: 400
    provider_status: "Denied"
`)
	tbl, err := LoadGSM(raw)
	if err != nil {
		t.Fatalf("LoadGSM: %v", err)
	}

	if got := tbl.Resolve(domain.ScenarioApproved, 1000, 0, true); got.ProviderStatus != "Approved" || got.HTTPStatus != 201 {
		t.Fatalf("expected captured Approved/201, got %+v", got)
	}
	if got := tbl.Resolve(domain.ScenarioInsufficientFunds, 1051, 51, false); got.Code != "51" {
		t.Fatalf("expected 51, got %+v", got)
	} else if sc, ok := got.ExtraInt("status_code"); !ok || sc != 3 {
		t.Fatalf("expected extra status_code=3, got %+v", got.Extra)
	}
	if got := tbl.Resolve(domain.ScenarioGenericDenied, 3025, 25, false); got.Code != "3025" {
		t.Fatalf("expected exact amount 3025, got %+v", got)
	}
	if got := tbl.Resolve(domain.ScenarioGenericDenied, 1099, 99, false); got.Code != "99" {
		t.Fatalf("expected formatted fallback 99, got %+v", got)
	}
}
