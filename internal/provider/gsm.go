package provider

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
)

// GSMEntry defines a provider-specific mapping for a canonical scenario or exact amount code.
type GSMEntry struct {
	Code           string         `yaml:"code" json:"code"`
	Message        string         `yaml:"message" json:"message"`
	HTTPStatus     int            `yaml:"http_status" json:"httpStatus"`
	ProviderStatus string         `yaml:"provider_status" json:"providerStatus"`
	Extra          map[string]any `yaml:"extra,omitempty" json:"extra,omitempty"`
}

func (e GSMEntry) ExtraBool(key string) bool {
	if e.Extra == nil {
		return false
	}
	v, ok := e.Extra[key].(bool)
	return ok && v
}

func (e GSMEntry) ExtraInt(key string) (int, bool) {
	if e.Extra == nil {
		return 0, false
	}
	switch v := e.Extra[key].(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	default:
		return 0, false
	}
}

// GSMTable is a declarative Global Status Mapping table loaded from YAML (typically via go:embed).
type GSMTable struct {
	Provider       string             `yaml:"provider" json:"provider"`
	APIVersion     string             `yaml:"api_version" json:"apiVersion"`
	DefaultDecline GSMEntry           `yaml:"default_decline" json:"defaultDecline"`
	Success        GSMSuccess         `yaml:"success" json:"success"`
	Scenarios      map[string]GSMEntry `yaml:"scenarios" json:"scenarios"`
	ExactAmounts   map[int]GSMEntry   `yaml:"exact_amounts,omitempty" json:"exactAmounts,omitempty"`
}

type GSMSuccess struct {
	Authorized GSMEntry `yaml:"authorized" json:"authorized"`
	Captured   GSMEntry `yaml:"captured" json:"captured"`
}

// LoadGSM parses and validates a provider's declarative errors.yaml file.
func LoadGSM(data []byte) (*GSMTable, error) {
	var t GSMTable
	if err := yaml.Unmarshal(data, &t); err != nil {
		return nil, fmt.Errorf("parse GSM yaml: %w", err)
	}
	if strings.TrimSpace(t.Provider) == "" {
		return nil, fmt.Errorf("GSM yaml missing provider")
	}
	if t.DefaultDecline.HTTPStatus == 0 {
		t.DefaultDecline.HTTPStatus = 400
	}
	if t.Success.Authorized.HTTPStatus == 0 {
		t.Success.Authorized.HTTPStatus = 201
	}
	if t.Success.Captured.HTTPStatus == 0 {
		t.Success.Captured.HTTPStatus = t.Success.Authorized.HTTPStatus
	}
	return &t, nil
}

// Resolve maps (scenario, amount, cents, isCapture) to a provider-specific GSMEntry.
// Precedence:
//  1. exact_amounts[amount] (for provider-documented codes like Rede 3025, 373, etc.)
//  2. exact_amounts[cents] (only when non-zero and not chaos)
//  3. Approved/Slow/Inconclusive -> success.captured or success.authorized
//  4. scenarios[scenario]
//  5. default_decline (formatted with cents if message/code use %02d)
func (t *GSMTable) Resolve(scenario domain.Scenario, amount, cents int, isCapture bool) GSMEntry {
	if t == nil {
		return GSMEntry{Code: "99", Message: "Declined", HTTPStatus: 400, ProviderStatus: "DECLINED"}
	}

	if !domain.IsChaosScenario(scenario) && len(t.ExactAmounts) > 0 {
		if entry, ok := t.ExactAmounts[amount]; ok {
			return entry
		}
	}

	if scenario == domain.ScenarioApproved || scenario == domain.ChaosSlow || scenario == domain.ChaosInconclusive {
		if isCapture {
			return t.Success.Captured
		}
		return t.Success.Authorized
	}

	if entry, ok := t.Scenarios[string(scenario)]; ok {
		return entry
	}

	fallback := t.DefaultDecline
	if strings.Contains(fallback.Code, "%") {
		fallback.Code = fmt.Sprintf(fallback.Code, cents)
	}
	return fallback
}
