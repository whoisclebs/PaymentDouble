package simulator

import (
	"errors"
	"strconv"
	"time"

	"github.com/gofiber/fiber/v2"
)

type Scenario string

const (
	ScenarioApproved              Scenario = "ScenarioApproved"
	ScenarioTimeoutAuth           Scenario = "ScenarioTimeoutAuth"
	ScenarioTimeoutCapture        Scenario = "ScenarioTimeoutCapture"
	ScenarioNotFound              Scenario = "ScenarioNotFound"
	ScenarioCancelFailed          Scenario = "ScenarioCancelFailed"
	ScenarioInsufficientFunds     Scenario = "ScenarioInsufficientFunds"
	ScenarioExpiredCard           Scenario = "ScenarioExpiredCard"
	ScenarioNotPermitted          Scenario = "ScenarioNotPermitted"
	ScenarioCommunicationError    Scenario = "ScenarioCommunicationError"
	ScenarioGenericDenied         Scenario = "ScenarioGenericDenied"
	ScenarioInvalidMerchant       Scenario = "ScenarioInvalidMerchant"
	ScenarioPickUpCard            Scenario = "ScenarioPickUpCard"
	ScenarioDoNotHonor            Scenario = "ScenarioDoNotHonor"

	// Chaos Scenarios
	ChaosInterrupted   Scenario = "ChaosInterrupted"
	ChaosDeadlock      Scenario = "ChaosDeadlock"
	ChaosSlow          Scenario = "ChaosSlow"
	Chaos500           Scenario = "Chaos500"
	Chaos502           Scenario = "Chaos502"
	Chaos503           Scenario = "Chaos503"
	Chaos429           Scenario = "Chaos429"
	ChaosInconclusive  Scenario = "ChaosInconclusive"
)

type Result struct {
	Scenario Scenario
	Cents    int
	IsChaos  bool
}

// GetScenario avalia o valor em centavos junto ao cartão validando fluxos de ABECS ou regras globais
func GetScenario(cardNumber string, amount int) Result {
	if cardNumber == "5555000055550000" {
		cents := amount % 100
		scenario := ChaosInterrupted
		switch {
		case cents >= 1 && cents <= 10:
			scenario = ChaosInterrupted
		case cents >= 11 && cents <= 20:
			scenario = ChaosDeadlock
		case cents >= 21 && cents <= 30:
			scenario = ChaosSlow
		case cents >= 31 && cents <= 33:
			scenario = Chaos500
		case cents >= 34 && cents <= 36:
			scenario = Chaos502
		case cents >= 37 && cents <= 40:
			scenario = Chaos503
		case cents >= 41 && cents <= 50:
			scenario = Chaos429
		case cents >= 51 && cents <= 60:
			scenario = ChaosInconclusive
		default:
			scenario = ScenarioApproved
		}
		return Result{Scenario: scenario, Cents: cents, IsChaos: true}
	}

	isTestCard := cardNumber == "4551870000000181" || cardNumber == "4024007197692931" || cardNumber == "1234123412341231"
	cents := amount % 100

	if !isTestCard {
		return Result{Scenario: ScenarioApproved, Cents: cents, IsChaos: false}
	}

	scenario := ScenarioApproved
	switch cents {
	case 1, 2:
		scenario = ScenarioGenericDenied
	case 3:
		scenario = ScenarioInvalidMerchant
	case 4:
		scenario = ScenarioPickUpCard
	case 5:
		scenario = ScenarioDoNotHonor
	case 12:
		scenario = ScenarioCancelFailed
	case 51:
		scenario = ScenarioInsufficientFunds
	case 54:
		scenario = ScenarioExpiredCard
	case 57:
		scenario = ScenarioNotPermitted
	case 74:
		scenario = ScenarioCommunicationError
	case 0:
		scenario = ScenarioApproved
	default:
		scenario = ScenarioGenericDenied
	}

	return Result{Scenario: scenario, Cents: cents, IsChaos: false}
}

// ExecutePreChaos avalia caos físico na fase inicial da requisição. Dispara erro se a requisição não deve alcançar os parsers felizes da operadora.
func ExecutePreChaos(c *fiber.Ctx, sim Result) error {
	if !sim.IsChaos {
		return nil
	}
	switch sim.Scenario {
	case ChaosInterrupted:
		// Queda abrupta no nivel socket impedindo resposta formal
		c.Context().Conn().Close()
		return errors.New("connection closed intentionally by chaos engineer")
	case ChaosDeadlock:
		// Tranca thread 60 segundos
		time.Sleep(60 * time.Second)
		return c.SendStatus(fiber.StatusGatewayTimeout)
	case ChaosSlow:
		time.Sleep(5 * time.Second)
		return nil // Permite fluir após lentidão
	case Chaos500:
		return c.SendStatus(fiber.StatusInternalServerError)
	case Chaos502:
		return c.SendStatus(fiber.StatusBadGateway)
	case Chaos503:
		return c.SendStatus(fiber.StatusServiceUnavailable)
	case Chaos429:
		c.Set("Retry-After", "30")
		return c.SendStatus(fiber.StatusTooManyRequests)
	}
	return nil
}

// ExecutePostChaos evalua cenários como Inconclusivo, que precisam fingir falha SÓ APÓS ter processado as operações lógicas do lado do provider.
func ExecutePostChaos(c *fiber.Ctx, sim Result) error {
	if sim.IsChaos && sim.Scenario == ChaosInconclusive {
		// Derruba a conexao de fato, logo após ter rodado o banco DB com sucesso.
		c.Context().Conn().Close()
		return errors.New("inconclusive connection drop scenario")
	}
	return nil
}

func Itoa(i int) string {
	return strconv.Itoa(i)
}
