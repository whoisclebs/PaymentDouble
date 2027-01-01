package providers_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/whoisclebs/PaymentDouble/internal/app"
	"github.com/whoisclebs/PaymentDouble/internal/core/chaos"
	"github.com/whoisclebs/PaymentDouble/internal/core/webhook"
	"github.com/whoisclebs/PaymentDouble/internal/provider"
)

func startTestServer(t *testing.T, storageBackend string) (*app.App, *httptest.Server) {
	t.Helper()
	dsn := ""
	if storageBackend == "sqlite" {
		dsn = filepath.Join(t.TempDir(), "test.db")
	}
	application, err := app.New(app.Config{
		Storage:       storageBackend,
		DSN:           dsn,
		DisableBanner: true,
		EnableLogs:    false,
		ChaosConfig: chaos.Config{
			SlowDelay:     15 * time.Millisecond,
			DeadlockDelay: 25 * time.Millisecond,
		},
	})
	if err != nil {
		t.Fatalf("app.New(%s): %v", storageBackend, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	application.StartBackground(ctx)
	srv := httptest.NewServer(application.HTTPHandler())
	t.Cleanup(func() {
		srv.Close()
		cancel()
		_ = application.Close()
	})
	return application, srv
}

func doJSON(t *testing.T, client *http.Client, method, url string, headers map[string]string, body any) (*http.Response, []byte) {
	t.Helper()
	var reader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, url, reader)
	if err != nil {
		t.Fatalf("NewRequest: %v", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("request %s %s failed: %v", method, url, err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return resp, raw
}

func getRedeToken(t *testing.T, client *http.Client, baseURL, runID string, formEncoded bool) string {
	t.Helper()
	basic := base64.StdEncoding.EncodeToString([]byte("pv-demo:secret-demo"))
	var (
		ct   string
		body io.Reader
	)
	if formEncoded {
		ct = "application/x-www-form-urlencoded"
		body = strings.NewReader("grant_type=client_credentials")
	} else {
		ct = "application/json"
		body = strings.NewReader(`{"grant_type":"client_credentials"}`)
	}
	req, _ := http.NewRequest(http.MethodPost, baseURL+"/api/rede/oauth2/token", body)
	req.Header.Set("Authorization", "Basic "+basic)
	req.Header.Set("Content-Type", ct)
	if runID != "" {
		req.Header.Set("X-PaymentDouble-Run-Id", runID)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatalf("rede oauth: %v", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("rede oauth status=%d body=%s", resp.StatusCode, raw)
	}
	var tok struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(raw, &tok)
	if tok.AccessToken == "" {
		t.Fatalf("missing access_token in %s", raw)
	}
	return tok.AccessToken
}

func TestConformanceAndAdminMatrix(t *testing.T) {
	application, srv := startTestServer(t, "memory")

	// Verify /health
	resp, raw := doJSON(t, srv.Client(), http.MethodGet, srv.URL+"/health", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health status=%d body=%s", resp.StatusCode, raw)
	}

	// Verify every registered provider matches its declared capabilities & GSM loads.
	for _, p := range application.Registry().List() {
		if p.GSM() == nil || p.GSM().Provider != p.ID() {
			t.Fatalf("provider %s has invalid GSM table", p.ID())
		}
		for _, capName := range p.Capabilities() {
			switch capName {
			case provider.CapOAuth:
				if _, ok := p.(provider.OAuthProvider); !ok {
					t.Fatalf("%s declares CapOAuth without implementing OAuthProvider", p.ID())
				}
			case provider.CapAuthorize:
				if _, ok := p.(provider.Authorizer); !ok {
					t.Fatalf("%s declares CapAuthorize without implementing Authorizer", p.ID())
				}
			case provider.CapLookupByID, provider.CapLookupByReference:
				if _, ok := p.(provider.LookupProvider); !ok {
					t.Fatalf("%s declares lookup without implementing LookupProvider", p.ID())
				}
			case provider.CapCapture:
				if _, ok := p.(provider.Capturer); !ok {
					t.Fatalf("%s declares CapCapture without implementing Capturer", p.ID())
				}
			case provider.CapRefund:
				if _, ok := p.(provider.Refunder); !ok {
					t.Fatalf("%s declares CapRefund without implementing Refunder", p.ID())
				}
			case provider.CapListRefunds:
				if _, ok := p.(provider.RefundLister); !ok {
					t.Fatalf("%s declares CapListRefunds without implementing RefundLister", p.ID())
				}
			case provider.CapChargeLookup, provider.CapChargeCapture, provider.CapChargeCancel:
				if _, ok := p.(provider.ChargeProvider); !ok {
					t.Fatalf("%s declares charge capability without implementing ChargeProvider", p.ID())
				}
			case provider.CapTokenize:
				if _, ok := p.(provider.Tokenizer); !ok {
					t.Fatalf("%s declares CapTokenize without implementing Tokenizer", p.ID())
				}
			case provider.CapZeroAuth:
				if _, ok := p.(provider.ZeroAuther); !ok {
					t.Fatalf("%s declares CapZeroAuth without implementing ZeroAuther", p.ID())
				}
			case provider.CapCardBin:
				if _, ok := p.(provider.CardBinProvider); !ok {
					t.Fatalf("%s declares CapCardBin without implementing CardBinProvider", p.ID())
				}
			case provider.CapWebhooks:
				if _, ok := p.(provider.WebhookFormatter); !ok {
					t.Fatalf("%s declares CapWebhooks without implementing WebhookFormatter", p.ID())
				}
			}
		}
	}

	// Verify /_admin/providers lists all 4 providers.
	resp, raw = doJSON(t, srv.Client(), http.MethodGet, srv.URL+"/_admin/providers", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin providers status=%d body=%s", resp.StatusCode, raw)
	}
	var matrix struct {
		Providers []provider.ProviderInfo `json:"providers"`
	}
	_ = json.Unmarshal(raw, &matrix)
	if len(matrix.Providers) != 4 {
		t.Fatalf("expected 4 providers, got %d", len(matrix.Providers))
	}
}

func TestCieloFlowsAndQuickStart(t *testing.T) {
	_, srv := startTestServer(t, "sqlite")
	hdrs := map[string]string{
		"MerchantId":  "demo",
		"MerchantKey": "test",
	}

	// Missing auth -> 401.
	resp, _ := doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/cielo/1/sales", nil, map[string]any{})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without MerchantId/MerchantKey, got %d", resp.StatusCode)
	}

	// README quick start: Amount 1000 -> 201 ReturnCode "00".
	resp, raw := doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/cielo/1/sales", hdrs, map[string]any{
		"MerchantOrderId": "CIELO-OK-1",
		"Payment": map[string]any{
			"Type":       "CreditCard",
			"Amount":     1000,
			"CreditCard": map[string]any{"CardNumber": "4551870000000181"},
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("expected 201, got %d body=%s", resp.StatusCode, raw)
	}
	var sale struct {
		Payment struct {
			PaymentId  string `json:"PaymentId"`
			ReturnCode string `json:"ReturnCode"`
			Status     int    `json:"Status"`
		} `json:"Payment"`
	}
	_ = json.Unmarshal(raw, &sale)
	if sale.Payment.ReturnCode != "00" || sale.Payment.Status != 1 {
		t.Fatalf("unexpected cielo approved response: %s", raw)
	}

	// Lookup persisted sale.
	resp, raw = doJSON(t, srv.Client(), http.MethodGet, srv.URL+"/api/cielo/1/sales/"+sale.Payment.PaymentId, hdrs, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), sale.Payment.PaymentId) {
		t.Fatalf("lookup failed status=%d body=%s", resp.StatusCode, raw)
	}

	// Duplicate MerchantOrderId -> 409.
	resp, _ = doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/cielo/1/sales", hdrs, map[string]any{
		"MerchantOrderId": "CIELO-OK-1",
		"Payment": map[string]any{
			"Type":       "CreditCard",
			"Amount":     1000,
			"CreditCard": map[string]any{"CardNumber": "4551870000000181"},
		},
	})
	if resp.StatusCode != http.StatusConflict {
		t.Fatalf("expected 409 duplicate MerchantOrderId, got %d", resp.StatusCode)
	}

	// Amount 1051 -> 400 ReturnCode "51".
	resp, raw = doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/cielo/1/sales", hdrs, map[string]any{
		"MerchantOrderId": "CIELO-DECL-51",
		"Payment": map[string]any{
			"Type":       "CreditCard",
			"Amount":     1051,
			"CreditCard": map[string]any{"CardNumber": "4551870000000181"},
		},
	})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d body=%s", resp.StatusCode, raw)
	}
	_ = json.Unmarshal(raw, &sale)
	if sale.Payment.ReturnCode != "51" || sale.Payment.Status != 3 {
		t.Fatalf("expected ReturnCode=51 Status=3, got %s", raw)
	}

	// ZeroAuth & CardBin.
	resp, raw = doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/cielo/1/zeroauth", hdrs, map[string]any{
		"CardNumber": "4551870000000181",
	})
	if resp.StatusCode != http.StatusCreated || !strings.Contains(string(raw), `"ValidCvc":true`) {
		t.Fatalf("zeroauth failed status=%d body=%s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, srv.Client(), http.MethodGet, srv.URL+"/api/cielo/1/cardBin/512345", hdrs, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"Mastercard"`) {
		t.Fatalf("cardBin failed status=%d body=%s", resp.StatusCode, raw)
	}
}

func TestRedeFullLifecycleExactCodeAndInconclusiveReconciliation(t *testing.T) {
	_, srv := startTestServer(t, "sqlite")
	client := srv.Client()

	tok := getRedeToken(t, client, srv.URL, "run-rede", true)
	authHdrs := map[string]string{
		"Authorization":          "Bearer " + tok,
		"X-PaymentDouble-Run-Id": "run-rede",
	}

	// Missing bearer token -> 401.
	resp, _ := doJSON(t, client, http.MethodPost, srv.URL+"/api/rede/v2/transactions", nil, map[string]any{})
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401 without bearer token, got %d", resp.StatusCode)
	}

	// Authorize -> Lookup (tid & reference) -> Capture -> Partial Refunds -> Excess 373 -> List Refunds.
	resp, raw := doJSON(t, client, http.MethodPost, srv.URL+"/api/rede/v2/transactions", authHdrs, map[string]any{
		"capture":    false,
		"kind":       "credit",
		"reference":  "REDE-ORD-1",
		"amount":     1000,
		"cardNumber": "4551870000000181",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("rede auth status=%d body=%s", resp.StatusCode, raw)
	}
	var tx struct {
		Tid        string `json:"tid"`
		Status     string `json:"status"`
		ReturnCode string `json:"returnCode"`
	}
	_ = json.Unmarshal(raw, &tx)
	if tx.Status != "Authorized" || tx.ReturnCode != "00" {
		t.Fatalf("unexpected rede auth: %s", raw)
	}

	// Lookup by reference.
	resp, raw = doJSON(t, client, http.MethodGet, srv.URL+"/api/rede/v2/transactions?reference=REDE-ORD-1", authHdrs, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), tx.Tid) {
		t.Fatalf("lookup by reference failed: %d %s", resp.StatusCode, raw)
	}

	// Capture.
	resp, raw = doJSON(t, client, http.MethodPut, srv.URL+"/api/rede/v2/transactions/"+tx.Tid, authHdrs, map[string]any{"amount": 1000})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"status":"Approved"`) {
		t.Fatalf("capture failed: %d %s", resp.StatusCode, raw)
	}

	// Partial refund 400.
	resp, raw = doJSON(t, client, http.MethodPost, srv.URL+"/api/rede/v2/transactions/"+tx.Tid+"/refunds", authHdrs, map[string]any{"amount": 400})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("partial refund failed: %d %s", resp.StatusCode, raw)
	}
	// Lookup shows PartiallyRefunded (bug fixed!).
	resp, raw = doJSON(t, client, http.MethodGet, srv.URL+"/api/rede/v2/transactions/"+tx.Tid, authHdrs, nil)
	if !strings.Contains(string(raw), `"status":"PartiallyRefunded"`) {
		t.Fatalf("expected PartiallyRefunded after partial refund, got %s", raw)
	}

	// Excess refund 700 -> 400 returnCode 373.
	resp, raw = doJSON(t, client, http.MethodPost, srv.URL+"/api/rede/v2/transactions/"+tx.Tid+"/refunds", authHdrs, map[string]any{"amount": 700})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), `"returnCode":"373"`) {
		t.Fatalf("expected 373 excess refund error, got %d %s", resp.StatusCode, raw)
	}

	// Final refund 600 -> Canceled.
	resp, _ = doJSON(t, client, http.MethodPost, srv.URL+"/api/rede/v2/transactions/"+tx.Tid+"/refunds", authHdrs, map[string]any{"amount": 600})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("final refund failed: %d", resp.StatusCode)
	}
	resp, raw = doJSON(t, client, http.MethodGet, srv.URL+"/api/rede/v2/transactions/"+tx.Tid+"/refunds", authHdrs, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"refunds"`) {
		t.Fatalf("list refunds failed: %d %s", resp.StatusCode, raw)
	}

	// Exact documented Rede amount code (3025) returns 400 "3025" and does not persist.
	resp, raw = doJSON(t, client, http.MethodPost, srv.URL+"/api/rede/v2/transactions", authHdrs, map[string]any{
		"reference":  "REDE-3025",
		"amount":     3025,
		"cardNumber": "4111111111111111",
	})
	if resp.StatusCode != http.StatusBadRequest || !strings.Contains(string(raw), `"returnCode":"3025"`) {
		t.Fatalf("expected exact code 3025, got %d %s", resp.StatusCode, raw)
	}
	resp, _ = doJSON(t, client, http.MethodGet, srv.URL+"/api/rede/v2/transactions?reference=REDE-3025", authHdrs, nil)
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected declined REDE-3025 not persisted, got %d", resp.StatusCode)
	}

	// First Roadmap Milestone: Inconclusive connection drop via dynamic one-shot rule + reconciliation.
	resp, raw = doJSON(t, client, http.MethodPost, srv.URL+"/_admin/runs/run-rede/rules", nil, map[string]any{
		"provider":      "rede",
		"reference":     "REDE-INC-1",
		"scenario":      "ChaosInconclusive",
		"remainingUses": 1,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("add chaos rule failed: %d %s", resp.StatusCode, raw)
	}

	incBody, _ := json.Marshal(map[string]any{
		"capture":    true,
		"kind":       "credit",
		"reference":  "REDE-INC-1",
		"amount":     1500,
		"cardNumber": "4111111111111111",
	})
	req, _ := http.NewRequest(http.MethodPost, srv.URL+"/api/rede/v2/transactions", bytes.NewReader(incBody))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("X-PaymentDouble-Run-Id", "run-rede")
	if r, err := client.Do(req); err == nil {
		_ = r.Body.Close()
		t.Fatalf("expected TCP connection drop on ChaosInconclusive, got HTTP %d", r.StatusCode)
	}

	// Reconcile via lookup by reference: transaction MUST exist!
	resp, raw = doJSON(t, client, http.MethodGet, srv.URL+"/api/rede/v2/transactions?reference=REDE-INC-1", authHdrs, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "REDE-INC-1") {
		t.Fatalf("expected persisted transaction after ChaosInconclusive, got %d %s", resp.StatusCode, raw)
	}

	// Retry with same reference -> 409 returnCode 122 (no double charge!).
	resp, raw = doJSON(t, client, http.MethodPost, srv.URL+"/api/rede/v2/transactions", authHdrs, map[string]any{
		"capture":    true,
		"kind":       "credit",
		"reference":  "REDE-INC-1",
		"amount":     1500,
		"cardNumber": "4111111111111111",
	})
	if resp.StatusCode != http.StatusConflict || !strings.Contains(string(raw), `"returnCode":"122"`) {
		t.Fatalf("expected 409/122 duplicate on retry after inconclusive, got %d %s", resp.StatusCode, raw)
	}
}

func TestPagBankOrderAndChargeSync(t *testing.T) {
	_, srv := startTestServer(t, "sqlite")
	hdrs := map[string]string{"Authorization": "Bearer any-token"}

	resp, raw := doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/pagbank/orders", hdrs, map[string]any{
		"reference_id": "PB-ORD-1",
		"charges": []map[string]any{
			{
				"reference_id": "PB-CHG-1",
				"amount":       map[string]any{"value": 2000, "currency": "BRL"},
				"payment_method": map[string]any{
					"type":         "CREDIT_CARD",
					"installments": 1,
					"capture":      false,
					"card":         map[string]any{"number": "4551870000000181"},
				},
			},
		},
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("pagbank create order: %d %s", resp.StatusCode, raw)
	}
	var order struct {
		Id      string `json:"id"`
		Charges []struct {
			Id     string `json:"id"`
			Status string `json:"status"`
		} `json:"charges"`
	}
	_ = json.Unmarshal(raw, &order)
	if len(order.Charges) != 1 || order.Charges[0].Status != "AUTHORIZED" {
		t.Fatalf("expected AUTHORIZED charge, got %s", raw)
	}
	chID := order.Charges[0].Id

	// Capture charge -> BOTH /charges/:id and /orders/:id reflect PAID!
	resp, raw = doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/pagbank/charges/"+chID+"/capture", hdrs, map[string]any{
		"amount": map[string]any{"value": 2000},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"status":"PAID"`) {
		t.Fatalf("capture charge failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, srv.Client(), http.MethodGet, srv.URL+"/api/pagbank/orders/"+order.Id, hdrs, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"status":"PAID"`) {
		t.Fatalf("expected GET /orders/:id to reflect PAID charge, got %d %s", resp.StatusCode, raw)
	}

	// Cancel charge -> BOTH reflect CANCELED.
	resp, raw = doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/pagbank/charges/"+chID+"/cancel", hdrs, map[string]any{
		"amount": map[string]any{"value": 2000},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"status":"CANCELED"`) {
		t.Fatalf("cancel charge failed: %d %s", resp.StatusCode, raw)
	}
	resp, raw = doJSON(t, srv.Client(), http.MethodGet, srv.URL+"/api/pagbank/orders/"+order.Id, hdrs, nil)
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"status":"CANCELED"`) {
		t.Fatalf("expected GET /orders/:id to reflect CANCELED charge, got %d %s", resp.StatusCode, raw)
	}
}

func TestAdiqOAuthTokenizeAndArrayErrors(t *testing.T) {
	_, srv := startTestServer(t, "memory")

	basic := base64.StdEncoding.EncodeToString([]byte("adiq-client:adiq-secret"))
	for _, path := range []string{"/api/adiq/v1/oauth", "/api/adiq/oauth2/token"} {
		resp, raw := doJSON(t, srv.Client(), http.MethodPost, srv.URL+path, map[string]string{"Authorization": "Basic " + basic}, nil)
		if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), "accessToken") {
			t.Fatalf("adiq oauth %s failed: %d %s", path, resp.StatusCode, raw)
		}
	}

	resp, raw := doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/adiq/v1/oauth", map[string]string{"Authorization": "Basic " + basic}, nil)
	var tok struct {
		AccessToken string `json:"accessToken"`
	}
	_ = json.Unmarshal(raw, &tok)
	hdrs := map[string]string{"Authorization": "Bearer " + tok.AccessToken}

	// Tokenize card.
	resp, raw = doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/adiq/v1/tokens", hdrs, map[string]any{
		"cardNumber": "4551870000000181",
		"brand":      "VISA",
	})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("adiq tokenize failed: %d %s", resp.StatusCode, raw)
	}
	var cardTok struct {
		NumberToken string `json:"numberToken"`
	}
	_ = json.Unmarshal(raw, &cardTok)

	// Pay using numberToken (no raw cardNumber) with amount 1051 -> array error tag "51".
	resp, raw = doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/adiq/v1/payments", hdrs, map[string]any{
		"payment":  map[string]any{"transactionType": "Credit", "amount": 1051, "currencyCode": "BRL", "installments": 1},
		"cardInfo": map[string]any{"numberToken": cardTok.NumberToken, "brand": "VISA"},
	})
	if resp.StatusCode != http.StatusBadRequest || !strings.HasPrefix(strings.TrimSpace(string(raw)), "[") || !strings.Contains(string(raw), `"tag":"51"`) {
		t.Fatalf("expected array error tag=51 via resolved card token, got %d %s", resp.StatusCode, raw)
	}

	// Pay approved -> HTTP 200 returnCode "0".
	resp, raw = doJSON(t, srv.Client(), http.MethodPost, srv.URL+"/api/adiq/v1/payments", hdrs, map[string]any{
		"payment":  map[string]any{"transactionType": "Credit", "amount": 1000, "currencyCode": "BRL", "installments": 1},
		"cardInfo": map[string]any{"numberToken": cardTok.NumberToken, "brand": "VISA"},
	})
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(raw), `"returnCode":"0"`) {
		t.Fatalf("expected adiq 200 returnCode=0, got %d %s", resp.StatusCode, raw)
	}
}

func TestParallelRunIsolationAndWebhookEndToEnd(t *testing.T) {
	_, srv := startTestServer(t, "sqlite")
	client := srv.Client()

	// Parallel run isolation with identical reference.
	hdrA := map[string]string{"MerchantId": "m", "MerchantKey": "k", "X-PaymentDouble-Run-Id": "run-A"}
	hdrB := map[string]string{"MerchantId": "m", "MerchantKey": "k", "X-PaymentDouble-Run-Id": "run-B"}
	body := map[string]any{
		"MerchantOrderId": "SAME-REF",
		"Payment":         map[string]any{"Type": "CreditCard", "Amount": 1000, "CreditCard": map[string]any{"CardNumber": "4551870000000181"}},
	}
	respA, _ := doJSON(t, client, http.MethodPost, srv.URL+"/api/cielo/1/sales", hdrA, body)
	respB, _ := doJSON(t, client, http.MethodPost, srv.URL+"/api/cielo/1/sales", hdrB, body)
	if respA.StatusCode != http.StatusCreated || respB.StatusCode != http.StatusCreated {
		t.Fatalf("expected both runs to succeed with same ref, got %d and %d", respA.StatusCode, respB.StatusCode)
	}

	// Reset run-A leaves run-B intact.
	doJSON(t, client, http.MethodDelete, srv.URL+"/_admin/runs/run-A", nil, nil)
	_, rawA := doJSON(t, client, http.MethodGet, srv.URL+"/_admin/runs/run-A/payments", nil, nil)
	_, rawB := doJSON(t, client, http.MethodGet, srv.URL+"/_admin/runs/run-B/payments", nil, nil)
	if !strings.Contains(string(rawA), `"payments":[]`) || !strings.Contains(string(rawB), "SAME-REF") {
		t.Fatalf("expected run-A empty and run-B intact; A=%s B=%s", rawA, rawB)
	}

	// Audit log captured for run-B.
	_, reqLogRaw := doJSON(t, client, http.MethodGet, srv.URL+"/_admin/runs/run-B/requests", nil, nil)
	if !strings.Contains(string(reqLogRaw), "/api/cielo/1/sales") {
		t.Fatalf("expected request log for run-B, got %s", reqLogRaw)
	}

	// Webhook end-to-end with duplicate + signature + replay.
	var mu sync.Mutex
	type hook struct {
		eventID string
		sig     string
		body    []byte
	}
	var hooks []hook
	consumer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		hooks = append(hooks, hook{
			eventID: r.Header.Get("X-PaymentDouble-Event-Id"),
			sig:     r.Header.Get("X-PaymentDouble-Signature"),
			body:    b,
		})
		mu.Unlock()
		w.WriteHeader(http.StatusOK)
	}))
	defer consumer.Close()

	const secret = "whsec_e2e"
	resp, raw := doJSON(t, client, http.MethodPost, srv.URL+"/_admin/runs/run-wh/webhooks/endpoints", nil, map[string]any{
		"provider":       "rede",
		"url":            consumer.URL,
		"secret":         secret,
		"duplicateCount": 1,
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("register webhook endpoint: %d %s", resp.StatusCode, raw)
	}

	tok := getRedeToken(t, client, srv.URL, "run-wh", false)
	resp, raw = doJSON(t, client, http.MethodPost, srv.URL+"/api/rede/v2/transactions", map[string]string{
		"Authorization":          "Bearer " + tok,
		"X-PaymentDouble-Run-Id": "run-wh",
	}, map[string]any{
		"capture":    false,
		"kind":       "credit",
		"reference":  "REDE-WH-1",
		"amount":     1200,
		"cardNumber": "4551870000000181",
	})
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("rede auth for webhook: %d %s", resp.StatusCode, raw)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(hooks)
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}

	mu.Lock()
	if len(hooks) != 2 {
		mu.Unlock()
		t.Fatalf("expected 2 webhook deliveries, got %d", len(hooks))
	}
	if hooks[0].eventID == "" || hooks[0].eventID != hooks[1].eventID {
		mu.Unlock()
		t.Fatalf("expected identical event IDs, got %q and %q", hooks[0].eventID, hooks[1].eventID)
	}
	if want := webhook.SignPayload(secret, hooks[0].body); hooks[0].sig != want {
		mu.Unlock()
		t.Fatalf("invalid webhook HMAC signature: want %s got %s", want, hooks[0].sig)
	}
	evtID := hooks[0].eventID
	mu.Unlock()

	// Replay first delivery via Control API.
	_, raw = doJSON(t, client, http.MethodGet, srv.URL+"/_admin/runs/run-wh/webhooks", nil, nil)
	var list struct {
		Deliveries []struct {
			ID string `json:"id"`
		} `json:"deliveries"`
	}
	_ = json.Unmarshal(raw, &list)
	if len(list.Deliveries) != 2 {
		t.Fatalf("expected 2 deliveries in admin list, got %s", raw)
	}
	resp, raw = doJSON(t, client, http.MethodPost, srv.URL+"/_admin/runs/run-wh/webhooks/"+list.Deliveries[0].ID+"/replay", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("replay failed: %d %s", resp.StatusCode, raw)
	}

	mu.Lock()
	defer mu.Unlock()
	if len(hooks) != 3 || hooks[2].eventID != evtID {
		t.Fatalf("expected 3rd delivery with eventID %s, got %d", evtID, len(hooks))
	}
}
