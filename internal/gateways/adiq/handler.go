package adiq

import (
	"encoding/base64"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"gateway-emulator/internal/core/simulator"
	"gateway-emulator/internal/core/storage"
)

const GatewayID = "adiq"

type Handler struct {
	store *storage.DBStorage
}

func NewHandler(store *storage.DBStorage) *Handler {
	return &Handler{store: store}
}

// AuthMiddleware - Basic Auth -> Token
func (h *Handler) AuthMiddleware(c *fiber.Ctx) error {
	// For /tokens generating token we don't protect it
	if c.Path() == "/adiq/v1/oauth" || c.Path() == "/adiq/oauth2/token" {
		return c.Next()
	}

	authHeader := c.Get("Authorization")
	if authHeader == "" || !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Missing or invalid token"})
	}

	token := strings.TrimSpace(authHeader[7:])
	if !h.store.IsTokenValid(GatewayID, token) {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Invalid or expired token"})
	}
	return c.Next()
}

func (h *Handler) GenerateToken(c *fiber.Ctx) error {
	authHeader := c.Get("Authorization")
	if authHeader != "" && strings.HasPrefix(strings.ToLower(authHeader), "basic ") {
		payload, err := base64.StdEncoding.DecodeString(authHeader[6:])
		if err == nil {
			pair := strings.SplitN(string(payload), ":", 2)
			if len(pair) == 2 {
				h.store.AddCredential(GatewayID, pair[0], pair[1])
			}
		}
	}

	token := uuid.New().String()
	h.store.SaveToken(GatewayID, token, 36000)

	return c.JSON(fiber.Map{
		"accessToken": token,
		"tokenType":   "Bearer",
		"expiresIn":   "36000",
		"scope":       "GatewayEcommerce",
	})
}

// PostTokens POST /v1/tokens (Card Tokenization)
func (h *Handler) PostTokens(c *fiber.Ctx) error {
	req := new(TokenRequest)
	c.BodyParser(req)

	numberToken := uuid.New().String()
	return c.JSON(TokenResponse{NumberToken: numberToken})
}

// CreatePayment POST /v1/payments
func (h *Handler) CreatePayment(c *fiber.Ctx) error {
	req := new(PaymentRequest)
	c.BodyParser(req)

	simResult := simulator.GetScenario(req.CardInfo.CardNumber, req.Payment.Amount)
	
	if err := simulator.ExecutePreChaos(c, simResult); err != nil {
		return err
	}

	mappedError := MapResult(simResult)

	if mappedError.Is504 {
		return c.SendStatus(fiber.StatusGatewayTimeout) // Just drop connection essentially or return 504
	}

	paymentId := strings.ReplaceAll(uuid.New().String(), "-", "")
	authCode := "000000"

	if mappedError.IsArrayHost {
		// Retorna os recusas da ABECS em array (Host Response)
		res := []ErrorItem{
			{
				Tag:         mappedError.Tag,
				Description: mappedError.Description,
				Brand:       req.CardInfo.Brand,
			},
		}
		// Register generically as denied config inside sqlite
		h.store.SaveTransaction(GatewayID, paymentId, "", "3", stringify(res))
		return c.Status(mappedError.HttpStatus).JSON(res)
	}

	// Success Payment Authorization Array
	authCode = strings.ReplaceAll(uuid.New().String(), "-", "")[:6]
	
	resp := PaymentResponse{
		PaymentAuthorization: PaymentAuthorization{
			ReturnCode:        mappedError.Tag, // "0"
			Description:       mappedError.Description, // "Sucesso"
			PaymentId:         paymentId,
			AuthorizationCode: authCode,
			Amount:            req.Payment.Amount,
		},
	}
	h.store.SaveTransaction(GatewayID, paymentId, "", "1", stringify(resp))

	if err := simulator.ExecutePostChaos(c, simResult); err != nil {
		return err
	}

	return c.Status(mappedError.HttpStatus).JSON(resp)
}
