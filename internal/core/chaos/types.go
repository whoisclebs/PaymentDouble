package chaos

import (
	"time"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

// ActionType describes physical HTTP/transport chaos independent of any framework.
type ActionType string

const (
	ActionNone               ActionType = ""
	ActionDropConnection     ActionType = "DROP_CONNECTION"
	ActionDelayThenStatus    ActionType = "DELAY_THEN_STATUS"
	ActionDelayThenContinue  ActionType = "DELAY_THEN_CONTINUE"
	ActionHTTPStatus         ActionType = "HTTP_STATUS"
	ActionPostDropConnection ActionType = "POST_DROP_CONNECTION"
)

// Action instructs the transport layer how to execute a chaos scenario.
type Action struct {
	Type       ActionType        `json:"type"`
	Delay      time.Duration     `json:"delay,omitempty"`
	HTTPStatus int               `json:"httpStatus,omitempty"`
	Headers    map[string]string `json:"headers,omitempty"`
	Reason     string            `json:"reason,omitempty"`
}

// Result holds the resolved scenario and any pre/post transport chaos actions.
type Result struct {
	Scenario   domain.Scenario `json:"scenario"`
	Amount     int             `json:"amount"`
	Cents      int             `json:"cents"`
	IsChaos    bool            `json:"isChaos"`
	PreAction  Action          `json:"preAction"`
	PostAction Action          `json:"postAction"`
	RuleID     string          `json:"ruleId,omitempty"`
}

// Rule configures a dynamic scenario or chaos override scoped to a RunID.
type Rule struct {
	ID            string          `json:"id"`
	RunID         string          `json:"runId"`
	Provider      string          `json:"provider,omitempty"`
	Operation     string          `json:"operation,omitempty"`
	Reference     string          `json:"reference,omitempty"`
	CardNumber    string          `json:"cardNumber,omitempty"`
	Amount        int             `json:"amount,omitempty"` // 0 matches any amount
	Scenario      domain.Scenario `json:"scenario"`
	RemainingUses int             `json:"remainingUses,omitempty"` // 0 = unlimited, >0 = decremented on match
	CreatedAt     time.Time       `json:"createdAt"`
}

// EvalInput contains attributes evaluated by the chaos rule engine.
type EvalInput struct {
	RunID          string
	Provider       string
	Operation      string
	Reference      string
	CardNumber     string
	Amount         int
	HeaderScenario string
}

// Config tunes timing delays for slow/deadlock chaos scenarios.
type Config struct {
	SlowDelay     time.Duration
	DeadlockDelay time.Duration
}

func DefaultConfig() Config {
	return Config{
		SlowDelay:     5 * time.Second,
		DeadlockDelay: 60 * time.Second,
	}
}
