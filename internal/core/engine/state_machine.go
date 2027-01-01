package engine

import (
	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

// CanCapture validates a capture transition against the canonical payment state machine.
// Returns (nextStatus, captureAmount, alreadyDone, error).
func CanCapture(status domain.PaymentStatus, authorized, alreadyCaptured, reqAmount int, allowPartial bool) (domain.PaymentStatus, int, bool, error) {
	switch status {
	case domain.StatusVoided, domain.StatusRefunded, domain.StatusDeclined:
		return "", 0, false, domain.InvalidTransition("cannot capture payment in status " + string(status))
	case domain.StatusCaptured:
		if reqAmount > 0 && reqAmount > authorized {
			return "", 0, false, domain.AmountExceeded("capture amount exceeds authorized amount")
		}
		return domain.StatusCaptured, alreadyCaptured, true, nil
	case domain.StatusAuthorized, domain.StatusPartiallyCaptured, domain.StatusCreated:
	default:
		return "", 0, false, domain.InvalidTransition("cannot capture payment in status " + string(status))
	}

	remaining := authorized - alreadyCaptured
	captureAmt := reqAmount
	if captureAmt <= 0 {
		captureAmt = remaining
	}
	if captureAmt > remaining {
		return "", 0, false, domain.AmountExceeded("capture amount exceeds authorized amount")
	}
	if !allowPartial && captureAmt < remaining {
		return "", 0, false, domain.InvalidTransition("partial capture is not allowed for this provider")
	}

	newCaptured := alreadyCaptured + captureAmt
	if newCaptured >= authorized {
		return domain.StatusCaptured, newCaptured, false, nil
	}
	return domain.StatusPartiallyCaptured, newCaptured, false, nil
}

// CanRefund validates a refund transition against the canonical payment state machine.
// Returns (nextStatus, refundAmount, newRefundedTotal, error).
func CanRefund(status domain.PaymentStatus, authorized, captured, alreadyRefunded, reqAmount int, allowPartial bool) (domain.PaymentStatus, int, int, error) {
	switch status {
	case domain.StatusDeclined, domain.StatusVoided, domain.StatusRefunded:
		return "", 0, 0, domain.InvalidTransition("cannot refund payment in status " + string(status))
	}

	base := authorized
	if captured > 0 {
		base = captured
	}
	remaining := base - alreadyRefunded
	if remaining <= 0 {
		return "", 0, 0, domain.InvalidTransition("payment has no remaining refundable amount")
	}

	refundAmt := reqAmount
	if refundAmt <= 0 {
		refundAmt = remaining
	}
	if refundAmt > remaining {
		return "", 0, 0, domain.AmountExceeded("refund amount exceeds remaining refundable amount")
	}
	if !allowPartial && refundAmt < remaining {
		return "", 0, 0, domain.InvalidTransition("partial refund is not allowed for this provider")
	}

	newTotal := alreadyRefunded + refundAmt
	if newTotal >= base {
		return domain.StatusRefunded, refundAmt, newTotal, nil
	}
	return domain.StatusPartiallyRefunded, refundAmt, newTotal, nil
}

// CanCancelCharge validates canceling/voiding a child Charge.
func CanCancelCharge(status domain.PaymentStatus, amount, alreadyRefunded, reqAmount int) (domain.PaymentStatus, int, int, error) {
	if status == domain.StatusVoided || status == domain.StatusRefunded || status == domain.StatusDeclined {
		return "", 0, 0, domain.InvalidTransition("charge already canceled or declined")
	}
	remaining := amount - alreadyRefunded
	cancelAmt := reqAmount
	if cancelAmt <= 0 {
		cancelAmt = remaining
	}
	if cancelAmt > remaining {
		return "", 0, 0, domain.AmountExceeded("cancel amount exceeds charge value")
	}
	newTotal := alreadyRefunded + cancelAmt
	if newTotal >= amount {
		return domain.StatusVoided, cancelAmt, newTotal, nil
	}
	return domain.StatusPartiallyRefunded, cancelAmt, newTotal, nil
}
