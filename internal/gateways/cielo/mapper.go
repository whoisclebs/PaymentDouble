package cielo

import (
	"encoding/json"

	"gateway-emulator/internal/core/simulator"
	"github.com/gofiber/fiber/v2"
)

type CieloError struct {
	ReturnCode    string
	ReturnMessage string
	HttpStatus    int
	Status        int
}

// MapResultTranslates translates the generic core scenario into a Cielo ABECS specific response
func MapResult(simResult simulator.Result, isCapture bool) CieloError {
	statusEnum := 1 // Authorized
	if isCapture {
		statusEnum = 2 // Captured
	}

	switch simResult.Scenario {
	case simulator.ScenarioApproved:
		return CieloError{"00", "Transação autorizada", fiber.StatusCreated, statusEnum}
	case simulator.ScenarioTimeoutAuth:
		return CieloError{"99", "System error or Timeout", fiber.StatusInternalServerError, 3}
	case simulator.ScenarioNotFound:
		return CieloError{"73", "Transação não encontrada", fiber.StatusBadRequest, 3}
	case simulator.ScenarioInsufficientFunds:
		return CieloError{"51", "Saldo insuficiente", fiber.StatusBadRequest, 3}
	case simulator.ScenarioExpiredCard:
		return CieloError{"54", "Cartão vencido", fiber.StatusBadRequest, 3}
	case simulator.ScenarioCommunicationError:
		return CieloError{"99", "Falha de comunicação", fiber.StatusInternalServerError, 3}
	case simulator.ScenarioNotPermitted:
		return CieloError{"57", "Transação não permitida", fiber.StatusBadRequest, 3}
	case simulator.ScenarioInvalidMerchant:
		return CieloError{"03", "Estabelecimento Inválido", fiber.StatusBadRequest, 3}
	case simulator.ScenarioPickUpCard:
		return CieloError{"04", "Reter Cartão", fiber.StatusBadRequest, 3}
	case simulator.ScenarioDoNotHonor:
		return CieloError{"05", "Transação Não Autorizada", fiber.StatusBadRequest, 3}
	case simulator.ScenarioCancelFailed:
		return CieloError{"12", "Transação Inválida ou Falha", fiber.StatusBadRequest, 3}
	case simulator.ScenarioGenericDenied:
		return CieloError{"05", "Não Autorizada", fiber.StatusBadRequest, 3}
	default:
		return CieloError{"05", "Transação recusada pelo banco emisor", fiber.StatusBadRequest, 3}
	}
}

func parsePayload(j string, t interface{}) error {
	return json.Unmarshal([]byte(j), t)
}

func stringify(t interface{}) string {
	b, _ := json.Marshal(t)
	return string(b)
}
