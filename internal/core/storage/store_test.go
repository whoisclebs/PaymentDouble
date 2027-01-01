package storage

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/whoisclebs/PaymentDouble/internal/core/chaos"
	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

func TestStoreContract(t *testing.T) {
	factories := []struct {
		name string
		make func(t *testing.T) Store
	}{
		{
			name: "memory",
			make: func(t *testing.T) Store { return NewMemoryStore() },
		},
		{
			name: "sqlite",
			make: func(t *testing.T) Store {
				st, err := NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"))
				if err != nil {
					t.Fatalf("NewSQLiteStore: %v", err)
				}
				return st
			},
		},
	}

	for _, f := range factories {
		t.Run(f.name, func(t *testing.T) {
			st := f.make(t)
			defer st.Close()
			ctx := context.Background()

			// Run isolation with identical reference and payment IDs.
			pA := &domain.Payment{
				ID:          "pay-1",
				RunID:       "run-A",
				Provider:    "pagbank",
				Reference:   "REF-SHARED",
				ExternalTID: "tid-1",
				Status:      domain.StatusAuthorized,
				Amount:      1000,
				ProviderMeta: map[string]any{
					"order": true,
				},
				Charges: []*domain.Charge{
					{
						ID:        "ch-1",
						PaymentID: "pay-1",
						RunID:     "run-A",
						Provider:  "pagbank",
						Status:    domain.StatusAuthorized,
						Amount:    1000,
					},
				},
			}
			pB := domain.ClonePayment(pA)
			pB.RunID = "run-B"
			pB.Charges[0].RunID = "run-B"

			if err := st.CreatePayment(ctx, pA); err != nil {
				t.Fatalf("CreatePayment run-A: %v", err)
			}
			if err := st.CreatePayment(ctx, pB); err != nil {
				t.Fatalf("CreatePayment run-B: %v", err)
			}

			// Duplicate reference within same run fails.
			dup := domain.ClonePayment(pA)
			dup.ID = "pay-2"
			dup.Charges = nil
			if err := st.CreatePayment(ctx, dup); err == nil {
				t.Fatalf("expected duplicate reference error in run-A")
			}

			// Charge update reflected when loading parent payment.
			ch, ok, err := st.GetChargeByID(ctx, "run-A", "pagbank", "ch-1")
			if err != nil || !ok {
				t.Fatalf("GetChargeByID: ok=%v err=%v", ok, err)
			}
			ch.Status = domain.StatusCaptured
			ch.CapturedAmount = 1000
			if err := st.UpdateCharge(ctx, ch); err != nil {
				t.Fatalf("UpdateCharge: %v", err)
			}

			loaded, ok, err := st.GetPaymentByReference(ctx, "run-A", "pagbank", "REF-SHARED")
			if err != nil || !ok {
				t.Fatalf("GetPaymentByReference: ok=%v err=%v", ok, err)
			}
			if len(loaded.Charges) != 1 || loaded.Charges[0].Status != domain.StatusCaptured {
				t.Fatalf("expected updated child charge CAPTURED, got %+v", loaded.Charges)
			}
			if loaded.ProviderMeta["order"] != true {
				t.Fatalf("expected ProviderMeta preserved, got %+v", loaded.ProviderMeta)
			}

			// Refund creation reflected on payment load.
			if err := st.CreateRefund(ctx, &domain.Refund{
				ID:        "ref-1",
				PaymentID: "pay-1",
				RunID:     "run-A",
				Provider:  "pagbank",
				Amount:    400,
				Status:    "Refunded",
			}); err != nil {
				t.Fatalf("CreateRefund: %v", err)
			}
			loaded, ok, err = st.GetPaymentByID(ctx, "run-A", "pagbank", "tid-1")
			if err != nil || !ok {
				t.Fatalf("GetPaymentByID: ok=%v err=%v", ok, err)
			}
			if len(loaded.Refunds) != 1 || loaded.Refunds[0].Amount != 400 {
				t.Fatalf("expected 1 refund of 400, got %+v", loaded.Refunds)
			}

			// Credentials, OAuth tokens, and Card tokens.
			_ = st.UpsertCredential(ctx, &domain.Credential{RunID: "run-A", Provider: "rede", ClientID: "c1", ClientSecret: "s1"})
			valid, err := st.ValidateCredential(ctx, "run-A", "rede", "c1", "s1")
			if err != nil || !valid {
				t.Fatalf("expected valid credential, got %v %v", valid, err)
			}
			_ = st.SaveToken(ctx, &domain.Token{RunID: "run-A", Provider: "rede", Token: "tok-1", ExpiresAt: time.Now().Add(time.Minute)})
			tokValid, err := st.ValidateToken(ctx, "run-A", "rede", "tok-1")
			if err != nil || !tokValid {
				t.Fatalf("expected valid token, got %v %v", tokValid, err)
			}
			_ = st.SaveCardToken(ctx, &domain.CardToken{RunID: "run-A", Provider: "adiq", Token: "ct-1", CardNumber: "4551870000000181", CardLast4: "0181"})
			ct, ok, err := st.GetCardToken(ctx, "run-A", "adiq", "ct-1")
			if err != nil || !ok || ct.CardLast4 != "0181" {
				t.Fatalf("expected card token, got %+v ok=%v err=%v", ct, ok, err)
			}

			// Chaos rules (one-shot consumption).
			_ = st.AddRule(ctx, &chaos.Rule{ID: "r1", RunID: "run-A", Provider: "rede", Scenario: domain.Chaos503, RemainingUses: 1})
			matched, ok, err := st.MatchAndConsumeRule(ctx, chaos.EvalInput{RunID: "run-A", Provider: "rede"})
			if err != nil || !ok || matched.ID != "r1" {
				t.Fatalf("expected rule r1 matched, got %+v ok=%v err=%v", matched, ok, err)
			}
			_, ok, _ = st.MatchAndConsumeRule(ctx, chaos.EvalInput{RunID: "run-A", Provider: "rede"})
			if ok {
				t.Fatalf("expected one-shot rule to be consumed")
			}

			// Reset run-A leaves run-B intact.
			if err := st.ResetRun(ctx, "run-A"); err != nil {
				t.Fatalf("ResetRun: %v", err)
			}
			_, okA, _ := st.GetPaymentByID(ctx, "run-A", "pagbank", "pay-1")
			_, okB, _ := st.GetPaymentByID(ctx, "run-B", "pagbank", "pay-1")
			if okA || !okB {
				t.Fatalf("expected run-A cleared (%v) and run-B intact (%v)", okA, okB)
			}
		})
	}
}
