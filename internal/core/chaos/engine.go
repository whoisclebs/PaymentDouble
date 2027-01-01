package chaos

import (
	"context"
	"net/http"
	"strings"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

// RuleMatcher matches and optionally consumes dynamic chaos rules from storage.
type RuleMatcher interface {
	MatchAndConsumeRule(ctx context.Context, in EvalInput) (*Rule, bool, error)
}

// Engine resolves payment scenarios and chaos actions using deterministic precedence:
//  1. Dynamic rule registered for the RunID
//  2. Explicit HeaderScenario (X-PaymentDouble-Scenario)
//  3. Classic card-number + cents simulation rules
type Engine struct {
	rules RuleMatcher
	cfg   Config
}

func NewEngine(rules RuleMatcher, cfg Config) *Engine {
	if cfg.SlowDelay <= 0 {
		cfg.SlowDelay = DefaultConfig().SlowDelay
	}
	if cfg.DeadlockDelay <= 0 {
		cfg.DeadlockDelay = DefaultConfig().DeadlockDelay
	}
	return &Engine{
		rules: rules,
		cfg:   cfg,
	}
}

func (e *Engine) Evaluate(ctx context.Context, in EvalInput) Result {
	cents := in.Amount % 100
	if cents < 0 {
		cents = -cents
	}

	// 1. Dynamic rule override (highest precedence)
	if e.rules != nil {
		if rule, matched, err := e.rules.MatchAndConsumeRule(ctx, in); err == nil && matched && rule != nil {
			if domain.IsValidScenario(rule.Scenario) {
				pre, post := BuildActions(rule.Scenario, e.cfg)
				return Result{
					Scenario:   rule.Scenario,
					Amount:     in.Amount,
					Cents:      cents,
					IsChaos:    domain.IsChaosScenario(rule.Scenario),
					PreAction:  pre,
					PostAction: post,
					RuleID:     rule.ID,
				}
			}
		}
	}

	// 2. Explicit request header override (X-PaymentDouble-Scenario)
	if hdr := strings.TrimSpace(in.HeaderScenario); hdr != "" {
		sc := domain.Scenario(hdr)
		if domain.IsValidScenario(sc) {
			pre, post := BuildActions(sc, e.cfg)
			return Result{
				Scenario:   sc,
				Amount:     in.Amount,
				Cents:      cents,
				IsChaos:    domain.IsChaosScenario(sc),
				PreAction:  pre,
				PostAction: post,
			}
		}
	}

	// 3. Classic card + cents rules preserved from original simulator.go
	return evaluateClassic(in.CardNumber, in.Amount, cents, e.cfg)
}

func evaluateClassic(cardNumber string, amount, cents int, cfg Config) Result {
	if cardNumber == "5555000055550000" {
		scenario := domain.ScenarioApproved
		switch {
		case cents >= 1 && cents <= 10:
			scenario = domain.ChaosInterrupted
		case cents >= 11 && cents <= 20:
			scenario = domain.ChaosDeadlock
		case cents >= 21 && cents <= 30:
			scenario = domain.ChaosSlow
		case cents >= 31 && cents <= 33:
			scenario = domain.Chaos500
		case cents >= 34 && cents <= 36:
			scenario = domain.Chaos502
		case cents >= 37 && cents <= 40:
			scenario = domain.Chaos503
		case cents >= 41 && cents <= 50:
			scenario = domain.Chaos429
		case cents >= 51 && cents <= 60:
			scenario = domain.ChaosInconclusive
		default:
			scenario = domain.ScenarioApproved
		}
		pre, post := BuildActions(scenario, cfg)
		return Result{
			Scenario:   scenario,
			Amount:     amount,
			Cents:      cents,
			IsChaos:    true,
			PreAction:  pre,
			PostAction: post,
		}
	}

	isTestCard := cardNumber == "4551870000000181" ||
		cardNumber == "4024007197692931" ||
		cardNumber == "1234123412341231"
	if !isTestCard {
		return Result{Scenario: domain.ScenarioApproved, Amount: amount, Cents: cents, IsChaos: false}
	}

	scenario := domain.ScenarioGenericDenied
	switch cents {
	case 0:
		scenario = domain.ScenarioApproved
	case 1, 2:
		scenario = domain.ScenarioGenericDenied
	case 3:
		scenario = domain.ScenarioInvalidMerchant
	case 4:
		scenario = domain.ScenarioPickUpCard
	case 5:
		scenario = domain.ScenarioDoNotHonor
	case 12:
		scenario = domain.ScenarioCancelFailed
	case 51:
		scenario = domain.ScenarioInsufficientFunds
	case 54:
		scenario = domain.ScenarioExpiredCard
	case 57:
		scenario = domain.ScenarioNotPermitted
	case 74:
		scenario = domain.ScenarioCommunicationError
	default:
		scenario = domain.ScenarioGenericDenied
	}

	return Result{Scenario: scenario, Amount: amount, Cents: cents, IsChaos: false}
}

// BuildActions maps a chaos scenario to framework-agnostic pre/post transport actions.
func BuildActions(scenario domain.Scenario, cfg Config) (pre Action, post Action) {
	switch scenario {
	case domain.ChaosInterrupted:
		pre = Action{
			Type:   ActionDropConnection,
			Reason: "connection closed intentionally by chaos engine",
		}
	case domain.ChaosDeadlock:
		pre = Action{
			Type:       ActionDelayThenStatus,
			Delay:      cfg.DeadlockDelay,
			HTTPStatus: http.StatusGatewayTimeout,
			Reason:     "simulated gateway timeout deadlock",
		}
	case domain.ChaosSlow:
		pre = Action{
			Type:   ActionDelayThenContinue,
			Delay:  cfg.SlowDelay,
			Reason: "simulated slow provider latency",
		}
	case domain.Chaos500:
		pre = Action{Type: ActionHTTPStatus, HTTPStatus: http.StatusInternalServerError}
	case domain.Chaos502:
		pre = Action{Type: ActionHTTPStatus, HTTPStatus: http.StatusBadGateway}
	case domain.Chaos503:
		pre = Action{Type: ActionHTTPStatus, HTTPStatus: http.StatusServiceUnavailable}
	case domain.Chaos429:
		pre = Action{
			Type:       ActionHTTPStatus,
			HTTPStatus: http.StatusTooManyRequests,
			Headers:    map[string]string{"Retry-After": "30"},
		}
	case domain.ChaosInconclusive:
		post = Action{
			Type:   ActionPostDropConnection,
			Reason: "inconclusive connection drop after persistence",
		}
	}
	return pre, post
}

// RuleMatches reports whether rule matches in using exact filtering on non-empty/non-zero rule fields.
func RuleMatches(rule *Rule, in EvalInput) bool {
	if rule == nil {
		return false
	}
	if domain.NormalizeRunID(rule.RunID) != domain.NormalizeRunID(in.RunID) {
		return false
	}
	if rule.Provider != "" && !strings.EqualFold(rule.Provider, in.Provider) {
		return false
	}
	if rule.Operation != "" && !strings.EqualFold(rule.Operation, in.Operation) {
		return false
	}
	if rule.Reference != "" && rule.Reference != in.Reference {
		return false
	}
	if rule.CardNumber != "" && rule.CardNumber != in.CardNumber {
		return false
	}
	if rule.Amount > 0 && rule.Amount != in.Amount {
		return false
	}
	return true
}
