package chaos

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

type fakeMatcher struct {
	rules []*Rule
}

func (f *fakeMatcher) MatchAndConsumeRule(_ context.Context, in EvalInput) (*Rule, bool, error) {
	for i, r := range f.rules {
		if RuleMatches(r, in) {
			cp := *r
			if r.RemainingUses > 0 {
				r.RemainingUses--
				if r.RemainingUses == 0 {
					f.rules = append(f.rules[:i], f.rules[i+1:]...)
				}
			}
			return &cp, true, nil
		}
	}
	return nil, false, nil
}

func TestEnginePrecedenceAndOneShotRule(t *testing.T) {
	matcher := &fakeMatcher{
		rules: []*Rule{
			{
				ID:            "rule-1",
				RunID:         "run-a",
				Provider:      "rede",
				Reference:     "ORDER-1",
				Scenario:      domain.ChaosInconclusive,
				RemainingUses: 1,
			},
		},
	}
	eng := NewEngine(matcher, Config{SlowDelay: 15 * time.Millisecond, DeadlockDelay: 20 * time.Millisecond})

	// 1. Dynamic rule wins over header and classic cents.
	res := eng.Evaluate(context.Background(), EvalInput{
		RunID:          "run-a",
		Provider:       "rede",
		Reference:      "ORDER-1",
		CardNumber:     "4551870000000181",
		Amount:         1051,
		HeaderScenario: string(domain.ScenarioApproved),
	})
	if res.Scenario != domain.ChaosInconclusive || res.RuleID != "rule-1" || !res.IsChaos {
		t.Fatalf("expected dynamic ChaosInconclusive rule-1, got %+v", res)
	}
	if res.PostAction.Type != ActionPostDropConnection {
		t.Fatalf("expected PostAction=ActionPostDropConnection, got %+v", res.PostAction)
	}

	// 2. One-shot rule is consumed; header wins over classic cents.
	res = eng.Evaluate(context.Background(), EvalInput{
		RunID:          "run-a",
		Provider:       "rede",
		Reference:      "ORDER-1",
		CardNumber:     "4551870000000181",
		Amount:         1051,
		HeaderScenario: string(domain.ScenarioExpiredCard),
	})
	if res.Scenario != domain.ScenarioExpiredCard || res.RuleID != "" {
		t.Fatalf("expected header ScenarioExpiredCard, got %+v", res)
	}

	// 3. Without rule or header, classic card+cents applies.
	res = eng.Evaluate(context.Background(), EvalInput{
		RunID:      "run-a",
		Provider:   "cielo",
		CardNumber: "4551870000000181",
		Amount:     1051,
	})
	if res.Scenario != domain.ScenarioInsufficientFunds || res.Cents != 51 || res.IsChaos {
		t.Fatalf("expected classic ScenarioInsufficientFunds, got %+v", res)
	}
}

func TestClassicChaosMappings(t *testing.T) {
	eng := NewEngine(nil, Config{SlowDelay: 10 * time.Millisecond, DeadlockDelay: 20 * time.Millisecond})

	cases := []struct {
		amount     int
		want       domain.Scenario
		wantPre    ActionType
		wantPost   ActionType
		wantStatus int
	}{
		{1005, domain.ChaosInterrupted, ActionDropConnection, ActionNone, 0},
		{1015, domain.ChaosDeadlock, ActionDelayThenStatus, ActionNone, http.StatusGatewayTimeout},
		{1025, domain.ChaosSlow, ActionDelayThenContinue, ActionNone, 0},
		{1032, domain.Chaos500, ActionHTTPStatus, ActionNone, http.StatusInternalServerError},
		{1035, domain.Chaos502, ActionHTTPStatus, ActionNone, http.StatusBadGateway},
		{1038, domain.Chaos503, ActionHTTPStatus, ActionNone, http.StatusServiceUnavailable},
		{1045, domain.Chaos429, ActionHTTPStatus, ActionNone, http.StatusTooManyRequests},
		{1055, domain.ChaosInconclusive, ActionNone, ActionPostDropConnection, 0},
		{1000, domain.ScenarioApproved, ActionNone, ActionNone, 0},
	}

	for _, tc := range cases {
		res := eng.Evaluate(context.Background(), EvalInput{
			CardNumber: "5555000055550000",
			Amount:     tc.amount,
		})
		if res.Scenario != tc.want {
			t.Fatalf("amount %d: want scenario %s, got %s", tc.amount, tc.want, res.Scenario)
		}
		if res.PreAction.Type != tc.wantPre {
			t.Fatalf("amount %d: want pre %s, got %s", tc.amount, tc.wantPre, res.PreAction.Type)
		}
		if res.PostAction.Type != tc.wantPost {
			t.Fatalf("amount %d: want post %s, got %s", tc.amount, tc.wantPost, res.PostAction.Type)
		}
		if tc.wantStatus != 0 && res.PreAction.HTTPStatus != tc.wantStatus {
			t.Fatalf("amount %d: want status %d, got %d", tc.amount, tc.wantStatus, res.PreAction.HTTPStatus)
		}
		if tc.want == domain.Chaos429 && res.PreAction.Headers["Retry-After"] != "30" {
			t.Fatalf("amount %d: expected Retry-After=30, got %+v", tc.amount, res.PreAction.Headers)
		}
	}
}
