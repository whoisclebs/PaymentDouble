package engine

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/whoisclebs/PaymentDouble/internal/core/chaos"
	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
	"github.com/whoisclebs/PaymentDouble/internal/core/storage"
)

func newTestEngine(t *testing.T) *Engine {
	t.Helper()
	st := storage.NewMemoryStore()
	t.Cleanup(func() { _ = st.Close() })
	ch := chaos.NewEngine(st, chaos.Config{SlowDelay: 5 * time.Millisecond, DeadlockDelay: 10 * time.Millisecond})
	return New(st, ch, nil)
}

func TestLifecyclePartialRefundAndExcessRejection(t *testing.T) {
	eng := newTestEngine(t)
	ctx := context.Background()
	policy := domain.ProviderPolicy{
		PersistDeclined:         false,
		AllowPartialCapture:     true,
		AllowPartialRefund:      true,
		DuplicateReferenceError: true,
	}
	captureFalse := false

	authRes, _, err := eng.Authorize(ctx, "run-1", "rede", policy, &domain.AuthorizeInput{
		Reference:  "ORD-100",
		Amount:     1000,
		Capture:    &captureFalse,
		CardNumber: "4551870000000181",
	})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if !authRes.Approved || authRes.Payment.Status != domain.StatusAuthorized {
		t.Fatalf("expected approved AUTHORIZED, got %+v", authRes.Payment)
	}

	// Duplicate reference rejected.
	if _, _, err := eng.Authorize(ctx, "run-1", "rede", policy, &domain.AuthorizeInput{
		Reference:  "ORD-100",
		Amount:     1000,
		CardNumber: "4551870000000181",
	}); err == nil {
		t.Fatalf("expected duplicate reference error")
	} else {
		var derr *domain.DomainError
		if !errors.As(err, &derr) || derr.Code != domain.ErrDuplicateReference {
			t.Fatalf("expected ErrDuplicateReference, got %v", err)
		}
	}

	// Capture.
	capRes, err := eng.Capture(ctx, "run-1", "rede", policy, &domain.CaptureInput{
		PaymentID: authRes.Payment.ID,
		Amount:    1000,
	})
	if err != nil || capRes.Payment.Status != domain.StatusCaptured {
		t.Fatalf("expected CAPTURED, got %+v (err=%v)", capRes, err)
	}

	// First partial refund: 400 -> PARTIALLY_REFUNDED.
	rf1, err := eng.Refund(ctx, "run-1", "rede", policy, &domain.RefundInput{
		PaymentID: authRes.Payment.ID,
		Amount:    400,
	})
	if err != nil {
		t.Fatalf("Refund 1: %v", err)
	}
	if rf1.Payment.Status != domain.StatusPartiallyRefunded || rf1.Payment.RefundedAmount != 400 {
		t.Fatalf("expected PARTIALLY_REFUNDED 400, got %+v", rf1.Payment)
	}

	// Excess refund: 700 > 600 remaining -> ErrAmountExceeded.
	if _, err := eng.Refund(ctx, "run-1", "rede", policy, &domain.RefundInput{
		PaymentID: authRes.Payment.ID,
		Amount:    700,
	}); err == nil {
		t.Fatalf("expected excess refund error")
	} else {
		var derr *domain.DomainError
		if !errors.As(err, &derr) || derr.Code != domain.ErrAmountExceeded {
			t.Fatalf("expected ErrAmountExceeded, got %v", err)
		}
	}

	// Final partial refund: 600 -> REFUNDED.
	rf2, err := eng.Refund(ctx, "run-1", "rede", policy, &domain.RefundInput{
		PaymentID: authRes.Payment.ID,
		Amount:    600,
	})
	if err != nil {
		t.Fatalf("Refund 2: %v", err)
	}
	if rf2.Payment.Status != domain.StatusRefunded || rf2.Payment.RefundedAmount != 1000 {
		t.Fatalf("expected REFUNDED 1000, got %+v", rf2.Payment)
	}
}

func TestInconclusivePostChaosPersistsBeforeDrop(t *testing.T) {
	eng := newTestEngine(t)
	ctx := context.Background()
	policy := domain.ProviderPolicy{DuplicateReferenceError: true}

	authRes, chaosRes, err := eng.Authorize(ctx, "run-inc", "rede", policy, &domain.AuthorizeInput{
		Reference:  "ORD-INC",
		Amount:     1055,
		CardNumber: "5555000055550000",
	})
	if err != nil {
		t.Fatalf("Authorize: %v", err)
	}
	if !authRes.Approved || chaosRes.PostAction.Type != chaos.ActionPostDropConnection {
		t.Fatalf("expected approved with post drop, got approved=%v post=%+v", authRes.Approved, chaosRes.PostAction)
	}

	// Payment must be recoverable by reference.
	found, err := eng.Lookup(ctx, "run-inc", "rede", &domain.LookupInput{Reference: "ORD-INC"})
	if err != nil || found.ID != authRes.Payment.ID {
		t.Fatalf("expected persisted payment recoverable by reference, got %+v err=%v", found, err)
	}
}

func TestPersistDeclinedPolicy(t *testing.T) {
	eng := newTestEngine(t)
	ctx := context.Background()

	// PersistDeclined=true (Cielo/Adiq) stores declined payment.
	r1, _, err := eng.Authorize(ctx, "run-dec", "cielo", domain.ProviderPolicy{PersistDeclined: true}, &domain.AuthorizeInput{
		Reference:  "DEC-CIELO",
		Amount:     1051,
		CardNumber: "4551870000000181",
	})
	if err != nil || r1.Approved {
		t.Fatalf("expected declined result, got %+v err=%v", r1, err)
	}
	if _, err := eng.Lookup(ctx, "run-dec", "cielo", &domain.LookupInput{ID: r1.Payment.ID}); err != nil {
		t.Fatalf("expected declined payment persisted for cielo, err=%v", err)
	}

	// PersistDeclined=false (Rede/PagBank) does not store declined payment.
	r2, _, err := eng.Authorize(ctx, "run-dec", "rede", domain.ProviderPolicy{PersistDeclined: false}, &domain.AuthorizeInput{
		Reference:  "DEC-REDE",
		Amount:     1051,
		CardNumber: "4551870000000181",
	})
	if err != nil || r2.Approved {
		t.Fatalf("expected declined result, got %+v err=%v", r2, err)
	}
	if _, err := eng.Lookup(ctx, "run-dec", "rede", &domain.LookupInput{ID: r2.Payment.ID}); err == nil {
		t.Fatalf("expected declined payment NOT persisted for rede")
	}
}
