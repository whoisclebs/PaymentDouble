package pagbank

import (
	"encoding/json"
	"github.com/gofiber/fiber/v2"

	"gateway-emulator/internal/core/simulator"
)

type PagbankError struct {
	Code       string
	Message    string
	Status     string // "DECLINED", "AUTHORIZED", "PAID"
	HttpStatus int
}

func MapResult(simResult simulator.Result, capture bool) PagbankError {
	successStatus := "AUTHORIZED"
	if capture {
		successStatus = "PAID"
	}

	switch simResult.Scenario {
	case simulator.ScenarioApproved:
		return PagbankError{"20000", "Transação autorizada", successStatus, fiber.StatusCreated}
	case simulator.ScenarioTimeoutAuth, simulator.ScenarioCommunicationError:
		return PagbankError{"40003", "Sistema indisponível", "DECLINED", fiber.StatusServiceUnavailable}
	case simulator.ScenarioNotFound:
		return PagbankError{"40004", "Transação não encontrada", "DECLINED", fiber.StatusNotFound}
	case simulator.ScenarioInsufficientFunds:
		return PagbankError{"20001", "Saldo insuficiente", "DECLINED", fiber.StatusPaymentRequired}
	case simulator.ScenarioExpiredCard:
		return PagbankError{"20003", "Cartão expirado", "DECLINED", fiber.StatusPaymentRequired}
	case simulator.ScenarioNotPermitted:
		return PagbankError{"20005", "Transação não permitida", "DECLINED", fiber.StatusPaymentRequired}
	case simulator.ScenarioInvalidMerchant:
		return PagbankError{"20004", "Comerciante inválido", "DECLINED", fiber.StatusPaymentRequired}
	case simulator.ScenarioDoNotHonor:
		return PagbankError{"20002", "Transação recusada", "DECLINED", fiber.StatusPaymentRequired}
	default:
		return PagbankError{"20000", "Transação Recusada Genericamente", "DECLINED", fiber.StatusBadRequest}
	}
}

func parsePayload(j string, t interface{}) error {
	return json.Unmarshal([]byte(j), t)
}

func stringify(t interface{}) string {
	b, _ := json.Marshal(t)
	return string(b)
}
