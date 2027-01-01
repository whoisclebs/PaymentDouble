package domain

import "fmt"

// Scenario represents a canonical payment or chaos simulation outcome.
type Scenario string

const (
	ScenarioApproved           Scenario = "ScenarioApproved"
	ScenarioTimeoutAuth        Scenario = "ScenarioTimeoutAuth"
	ScenarioTimeoutCapture     Scenario = "ScenarioTimeoutCapture"
	ScenarioNotFound           Scenario = "ScenarioNotFound"
	ScenarioCancelFailed       Scenario = "ScenarioCancelFailed"
	ScenarioInsufficientFunds  Scenario = "ScenarioInsufficientFunds"
	ScenarioExpiredCard        Scenario = "ScenarioExpiredCard"
	ScenarioNotPermitted       Scenario = "ScenarioNotPermitted"
	ScenarioCommunicationError Scenario = "ScenarioCommunicationError"
	ScenarioGenericDenied      Scenario = "ScenarioGenericDenied"
	ScenarioInvalidMerchant    Scenario = "ScenarioInvalidMerchant"
	ScenarioPickUpCard         Scenario = "ScenarioPickUpCard"
	ScenarioDoNotHonor         Scenario = "ScenarioDoNotHonor"

	// Chaos Scenarios
	ChaosInterrupted  Scenario = "ChaosInterrupted"
	ChaosDeadlock     Scenario = "ChaosDeadlock"
	ChaosSlow         Scenario = "ChaosSlow"
	Chaos500          Scenario = "Chaos500"
	Chaos502          Scenario = "Chaos502"
	Chaos503          Scenario = "Chaos503"
	Chaos429          Scenario = "Chaos429"
	ChaosInconclusive Scenario = "ChaosInconclusive"
)

var validScenarios = map[Scenario]bool{
	ScenarioApproved:           true,
	ScenarioTimeoutAuth:        true,
	ScenarioTimeoutCapture:     true,
	ScenarioNotFound:           true,
	ScenarioCancelFailed:       true,
	ScenarioInsufficientFunds:  true,
	ScenarioExpiredCard:        true,
	ScenarioNotPermitted:       true,
	ScenarioCommunicationError: true,
	ScenarioGenericDenied:      true,
	ScenarioInvalidMerchant:    true,
	ScenarioPickUpCard:         true,
	ScenarioDoNotHonor:         true,
	ChaosInterrupted:           true,
	ChaosDeadlock:              true,
	ChaosSlow:                  true,
	Chaos500:                   true,
	Chaos502:                   true,
	Chaos503:                   true,
	Chaos429:                   true,
	ChaosInconclusive:          true,
}

// IsValidScenario reports whether s is a known canonical or chaos scenario.
func IsValidScenario(s Scenario) bool {
	return validScenarios[s]
}

// IsChaosScenario reports whether s injects transport/infrastructure chaos.
func IsChaosScenario(s Scenario) bool {
	switch s {
	case ChaosInterrupted, ChaosDeadlock, ChaosSlow, Chaos500, Chaos502, Chaos503, Chaos429, ChaosInconclusive:
		return true
	default:
		return false
	}
}

// ErrorCode identifies engine-level canonical errors independent of HTTP or providers.
type ErrorCode string

const (
	ErrInvalidPayload       ErrorCode = "INVALID_PAYLOAD"
	ErrUnauthorized         ErrorCode = "UNAUTHORIZED"
	ErrNotFound             ErrorCode = "NOT_FOUND"
	ErrDuplicateReference   ErrorCode = "DUPLICATE_REFERENCE"
	ErrInvalidTransition    ErrorCode = "INVALID_TRANSITION"
	ErrAmountExceeded       ErrorCode = "AMOUNT_EXCEEDED"
	ErrUnsupportedOperation ErrorCode = "UNSUPPORTED_OPERATION"
	ErrInternal             ErrorCode = "INTERNAL"
)

// DomainError is a structured error returned by the core engine and storage layer.
type DomainError struct {
	Code    ErrorCode      `json:"code"`
	Message string         `json:"message"`
	Details map[string]any `json:"details,omitempty"`
}

func (e *DomainError) Error() string {
	if e == nil {
		return ""
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

func NewDomainError(code ErrorCode, msg string, details ...map[string]any) *DomainError {
	var d map[string]any
	if len(details) > 0 && details[0] != nil {
		d = make(map[string]any, len(details[0]))
		for k, v := range details[0] {
			d[k] = v
		}
	}
	return &DomainError{
		Code:    code,
		Message: msg,
		Details: d,
	}
}

func InvalidPayload(msg string) *DomainError {
	return NewDomainError(ErrInvalidPayload, msg)
}

func Unauthorized(msg string) *DomainError {
	return NewDomainError(ErrUnauthorized, msg)
}

func NotFound(msg string) *DomainError {
	return NewDomainError(ErrNotFound, msg)
}

func DuplicateReference(msg string) *DomainError {
	return NewDomainError(ErrDuplicateReference, msg)
}

func InvalidTransition(msg string) *DomainError {
	return NewDomainError(ErrInvalidTransition, msg)
}

func AmountExceeded(msg string) *DomainError {
	return NewDomainError(ErrAmountExceeded, msg)
}

func UnsupportedOperation(msg string) *DomainError {
	return NewDomainError(ErrUnsupportedOperation, msg)
}

func InternalError(msg string) *DomainError {
	return NewDomainError(ErrInternal, msg)
}
