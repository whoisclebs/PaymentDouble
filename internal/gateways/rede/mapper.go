package rede

import (
	"encoding/json"
	"fmt"

	"gateway-emulator/internal/core/simulator"
	"github.com/gofiber/fiber/v2"
)

type RedeError struct {
	ReturnCode    string
	ReturnMessage string
	HttpStatus    int
	Status        string
}

// RedeErrorMap holds exactly what Rede documentary says about cents mapping
var RedeErrorMap = map[int]RedeError{
	53:   {"53", "Transação não permitida para o emissor. Contate a Rede.", fiber.StatusBadRequest, "Denied"},
	56:   {"56", "Erro nos dados informados. Tente novamente.", fiber.StatusBadRequest, "Denied"},
	57:   {"57", "Affiliation: Estabelecimento inválido.", fiber.StatusBadRequest, "Denied"},
	58:   {"58", "Não autorizado. Contate o emissor.", fiber.StatusBadRequest, "Denied"},
	69:   {"69", "Transação não permitida para este produto ou serviço.", fiber.StatusBadRequest, "Denied"},
	72:   {"72", "Contate o emissor.", fiber.StatusBadRequest, "Denied"},
	74:   {"74", "Falha de comunicação. Tente novamente.", fiber.StatusBadRequest, "Denied"},
	79:   {"79", "Cartão vencido. Não pode ser enviada novamente. Contate o emissor.", fiber.StatusBadRequest, "Denied"},
	80:   {"80", "Não autorizado. Contate o emissor. (Saldo insuficiente).", fiber.StatusBadRequest, "Denied"},
	83:   {"83", "Não autorizado. Contate o emissor.", fiber.StatusBadRequest, "Denied"},
	84:   {"84", "Não autorizado. Não reaplicar. Contate o emissor.", fiber.StatusBadRequest, "Denied"},
	85:   {"85", "Por favor, contate o emissor.", fiber.StatusBadRequest, "Denied"},
	101:  {"101", "Não autorizado. Problemas no cartão, contate o emissor.", fiber.StatusBadRequest, "Denied"},
	102:  {"102", "Não autorizado. Verifique situação da loja com o emissor.", fiber.StatusBadRequest, "Denied"},
	103:  {"103", "Não autorizado. Favor tentar novamente.", fiber.StatusBadRequest, "Denied"},
	104:  {"104", "Não autorizado. Favor tentar novamente.", fiber.StatusBadRequest, "Denied"},
	105:  {"105", "Não autorizado. Cartão restrito.", fiber.StatusBadRequest, "Denied"},
	106:  {"106", "Erro no processamento do emissor. Favor tentar novamente.", fiber.StatusBadRequest, "Denied"},
	108:  {"108", "Não autorizado. Valor não permitido para este tipo de cartão.", fiber.StatusBadRequest, "Denied"},
	109:  {"109", "Não autorizado. Cartão inexistente.", fiber.StatusBadRequest, "Denied"},
	110:  {"110", "Não autorizado. Tipo de transação não permitido para este cartão.", fiber.StatusBadRequest, "Denied"},
	111:  {"111", "Não autorizado. Saldo insuficiente.", fiber.StatusBadRequest, "Denied"},
	112:  {"112", "Não autorizado. Data de validade expirada.", fiber.StatusBadRequest, "Denied"},
	113:  {"113", "Não autorizado. Identificado risco moderado pelo emissor.", fiber.StatusBadRequest, "Denied"},
	114:  {"114", "Não autorizado. O cartão não pertence à rede de pagamento.", fiber.StatusBadRequest, "Denied"},
	115:  {"115", "Não autorizado. Excedeu limite de transações no período.", fiber.StatusBadRequest, "Denied"},
	116:  {"116", "Não autorizado. Contate o emissor do cartão.", fiber.StatusBadRequest, "Denied"},
	117:  {"117", "Transação não encontrada.", fiber.StatusBadRequest, "Denied"},
	118:  {"118", "Não autorizado. Cartão bloqueado.", fiber.StatusBadRequest, "Denied"},
	119:  {"119", "Não autorizado. Código de segurança inválido.", fiber.StatusBadRequest, "Denied"},
	121:  {"121", "Erro no processamento. Favor tentar novamente.", fiber.StatusBadRequest, "Denied"},
	122:  {"122", "Transação enviada anteriormente.", fiber.StatusBadRequest, "Denied"},
	123:  {"123", "Não autorizado. Portador solicitou fim das recorrências no emissor.", fiber.StatusBadRequest, "Denied"},
	124:  {"124", "Não autorizado. Contate a Rede.", fiber.StatusBadRequest, "Denied"},
	204:  {"204", "Portador não registrado no programa de autenticação do emissor.", fiber.StatusBadRequest, "Denied"},
	373:  {"373", "Reembolso não permitido (limite excedido).", fiber.StatusBadRequest, "Denied"},
	374:  {"374", "Reembolso não permitido (Chargeback solicitado).", fiber.StatusBadRequest, "Denied"},
	899:  {"899", "Mal sucedido. Contate a Rede.", fiber.StatusBadRequest, "Denied"},
	3025: {"3025", "Deny Category 01: Cartão não deve ser usado.", fiber.StatusBadRequest, "Denied"},
	3026: {"3026", "Deny Category 02: Cartão não deve ser usado neste PV (Ponto de venda).", fiber.StatusBadRequest, "Denied"},
	3027: {"3027", "Deny Category 03: Nenhum cartão deve ser usado neste PV.", fiber.StatusBadRequest, "Denied"},
}

// MapResultTranslates translates the core scenario and cents into a Rede specific response
func MapResult(simResult simulator.Result, isCapture bool) RedeError {
	if exact, exists := RedeErrorMap[simResult.Cents]; exists {
		return exact
	}

	status := "Authorized"
	if isCapture {
		status = "Approved"
	}

	switch simResult.Scenario {
	case simulator.ScenarioApproved:
		return RedeError{"00", "Transação autorizada com sucesso", fiber.StatusCreated, status}
	case simulator.ScenarioTimeoutAuth:
		return RedeError{"56", "Erro nos dados informados. Tente novamente.", fiber.StatusBadRequest, "Denied"}
	case simulator.ScenarioNotFound:
		return RedeError{"117", "Transação não encontrada.", fiber.StatusBadRequest, "Denied"}
	case simulator.ScenarioInsufficientFunds:
		return RedeError{"51", "Saldo insuficiente", fiber.StatusBadRequest, "Denied"}
	case simulator.ScenarioExpiredCard:
		return RedeError{"54", "Cartão vencido.", fiber.StatusBadRequest, "Denied"}
	case simulator.ScenarioCommunicationError:
		return RedeError{"74", "Falha de comunicação", fiber.StatusBadRequest, "Denied"}
	case simulator.ScenarioNotPermitted:
		return RedeError{"57", "Transação não permitida", fiber.StatusBadRequest, "Denied"}
	case simulator.ScenarioInvalidMerchant:
		return RedeError{"03", "Estabelecimento Inválido", fiber.StatusBadRequest, "Denied"}
	case simulator.ScenarioPickUpCard:
		return RedeError{"04", "Reter Cartão", fiber.StatusBadRequest, "Denied"}
	case simulator.ScenarioDoNotHonor:
		return RedeError{"05", "Transação Não Autorizada", fiber.StatusBadRequest, "Denied"}
	case simulator.ScenarioCancelFailed:
		return RedeError{"12", "Falha ao Cancelar", fiber.StatusBadRequest, "Denied"}
	default:
		return RedeError{
			ReturnCode:    fmt.Sprintf("%02d", simResult.Cents),
			ReturnMessage: "Transação Negada",
			HttpStatus:    fiber.StatusBadRequest,
			Status:        "Denied",
		}
	}
}

func parsePayload(j string, t interface{}) error {
	return json.Unmarshal([]byte(j), t)
}

func stringify(t interface{}) string {
	b, _ := json.Marshal(t)
	return string(b)
}
