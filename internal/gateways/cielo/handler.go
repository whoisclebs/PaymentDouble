package cielo

import (
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"gateway-emulator/internal/core/simulator"
	"gateway-emulator/internal/core/storage"
)

const GatewayID = "cielo"

type Handler struct {
	store *storage.DBStorage
}

func NewHandler(store *storage.DBStorage) *Handler {
	return &Handler{store: store}
}

// Cielo autentica via header MerchantId e MerchantKey (Sem OAuth nativo no base manual)
func (h *Handler) AuthMiddleware(c *fiber.Ctx) error {
	merchantId := c.Get("MerchantId")
	merchantKey := c.Get("MerchantKey")
	
	if merchantId == "" || merchantKey == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"Message": "Não autorizado. Credenciais ausentes."})
	}
	
	// Simples auto-cadastro no sandbox via sqlite
	if !h.store.ValidateCredential(GatewayID, merchantId, merchantKey) {
		h.store.AddCredential(GatewayID, merchantId, merchantKey)
	}

	return c.Next()
}

// CreateSale POST /1/sales
func (h *Handler) CreateSale(c *fiber.Ctx) error {
	req := new(SaleRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"Message": "Invalid payload format"})
	}

	simResult := simulator.GetScenario(req.Payment.CreditCard.CardNumber, req.Payment.Amount)
	
	if err := simulator.ExecutePreChaos(c, simResult); err != nil {
		return err
	}

	if req.MerchantOrderId != "" {
		if _, exists := h.store.GetTransactionByReference(GatewayID, req.MerchantOrderId); exists {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"Message": "MerchantOrderId already exists in the system"})
		}
	}

	// Cielo mapeia o Status da transacao 1=Auth, 2=Capture, 3=Denied
	mappedError := MapResult(simResult, false) // Capture is handled diff in pure Auth vs AuthCapture, mappedError mostly handles Denied
	
	paymentId := uuid.New().String()
	tid := strings.ReplaceAll(uuid.New().String(), "-", "")[:20]
	authCode := ""
	
	if mappedError.ReturnCode == "00" || mappedError.ReturnCode == "4" { // 00 or 4 (Success for Cielo)
		authCode = strings.ReplaceAll(uuid.New().String(), "-", "")[:6]
	}

	resp := SaleResponse{
		MerchantOrderId: req.MerchantOrderId,
		Payment: PaymentResponse{
			PaymentId:         paymentId,
			Type:              req.Payment.Type,
			Amount:            req.Payment.Amount,
			Currency:          "BRL",
			Country:           "BRA",
			Provider:          "Simulado",
			ReturnCode:        mappedError.ReturnCode,
			ReturnMessage:     mappedError.ReturnMessage,
			Status:            mappedError.Status,
			Tid:               tid,
			ProofOfSale:       strings.ReplaceAll(uuid.New().String(), "-", "")[:10],
			AuthorizationCode: authCode,
			Links: []Link{
				{Method: "GET", Rel: "self", Href: "/cielo/1/sales/" + paymentId},
			},
		},
	}

	h.store.SaveTransaction(GatewayID, paymentId, req.MerchantOrderId, simulator.Itoa(mappedError.Status), stringify(resp))

	if err := simulator.ExecutePostChaos(c, simResult); err != nil {
		return err
	}

	return c.Status(mappedError.HttpStatus).JSON(resp)
}

// GetSale GET /1/sales/:paymentId
func (h *Handler) GetSale(c *fiber.Ctx) error {
	paymentId := c.Params("paymentId")
	
	t, exists := h.store.GetTransactionByTid(GatewayID, paymentId)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Transaction not found"})
	}
	var resp SaleResponse
	parsePayload(t.Payload, &resp)
	
	return c.JSON(resp)
}

// ZeroAuth POST /1/zeroauth
func (h *Handler) ZeroAuth(c *fiber.Ctx) error {
	req := new(ZeroAuthRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"Message": "Invalid payload format"})
	}

	// Zero auth just validates the card. Emulate by looking at test cards logic via simulator directly with 0 amount.
	simResult := simulator.GetScenario(req.CardNumber, 0)
	
	mappedError := MapResult(simResult, false)
	validCode := false
	if mappedError.ReturnCode == "00" {
		validCode = true
	}

	resp := ZeroAuthResponse{
		ValidCvc:            validCode,
		ReturnCode:          mappedError.ReturnCode,
		ReturnMessage:       mappedError.ReturnMessage,
		IssuerTransactionId: uuid.New().String(),
	}

	return c.Status(mappedError.HttpStatus).JSON(resp)
}

// GetCardBin GET /1/cardBin/:bin
func (h *Handler) GetCardBin(c *fiber.Ctx) error {
	bin := c.Params("bin")
	
	// Mock superficial
	provider := "Visa"
	if strings.HasPrefix(bin, "5") {
		provider = "Mastercard"
	} else if strings.HasPrefix(bin, "3") {
		provider = "Amex"
	}

	return c.JSON(CardBinResponse{
		Status:        "00",
		Provider:      provider,
		CardType:      "Credit",
		ForeignCard:   false,
		CorporateCard: false,
		Issuer:        "Banco Simulado",
		IssuerCode:    "001",
	})
}
