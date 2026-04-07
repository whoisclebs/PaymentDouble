package adiq

import (
	"encoding/json"

	"gateway-emulator/internal/core/simulator"
	"github.com/gofiber/fiber/v2"
)

type AdiqError struct {
	Is504       bool
	IsArrayHost bool       // Returns host array format
	Tag         string     // "05", "51"
	Description string     
	HttpStatus  int
}

func MapResult(simResult simulator.Result) AdiqError {
	switch simResult.Scenario {
	case simulator.ScenarioApproved:
		return AdiqError{false, false, "0", "Sucesso", fiber.StatusOK}
	case simulator.ScenarioTimeoutAuth, simulator.ScenarioTimeoutCapture:
		return AdiqError{true, false, "", "", fiber.StatusGatewayTimeout} // 504
	case simulator.ScenarioNotFound:
		return AdiqError{false, true, "05", "Transaction not found", fiber.StatusBadRequest}
	case simulator.ScenarioCancelFailed:
		return AdiqError{false, true, "12", "Falha do emissor ao tentar cancelar", fiber.StatusBadRequest}
	case simulator.ScenarioInsufficientFunds:
		return AdiqError{false, true, "51", "Saldo insuficiente", fiber.StatusBadRequest}
	case simulator.ScenarioExpiredCard:
		return AdiqError{false, true, "54", "Cartão Vencido", fiber.StatusBadRequest}
	case simulator.ScenarioNotPermitted:
		return AdiqError{false, true, "57", "Transação não permitida", fiber.StatusBadRequest}
	default:
		// Fallback para outros negados convertendo o cenário ou genérico
		return AdiqError{false, true, "U", "Não foi possível autenticar", fiber.StatusBadRequest}
	}
}

func stringify(t interface{}) string {
	b, _ := json.Marshal(t)
	return string(b)
}

func parsePayload(j string, t interface{}) error {
	return json.Unmarshal([]byte(j), t)
}
