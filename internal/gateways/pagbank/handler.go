package pagbank

import (
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"gateway-emulator/internal/core/simulator"
	"gateway-emulator/internal/core/storage"
)

const GatewayID = "pagbank"

type Handler struct {
	store *storage.DBStorage
}

func NewHandler(store *storage.DBStorage) *Handler {
	return &Handler{store: store}
}

// AuthMiddleware - Pagbank uses Bearer token, we just check if it's there
func (h *Handler) AuthMiddleware(c *fiber.Ctx) error {
	authHeader := c.Get("Authorization")
	if authHeader == "" || !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Missing or invalid token"})
	}
	// For simulation we accept any token right now, or you could do h.store.IsTokenValid
	return c.Next()
}

func (h *Handler) CreateOrder(c *fiber.Ctx) error {
	req := new(OrderRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Invalid format"}}})
	}

	if len(req.Charges) == 0 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Charges missing"}}})
	}

	mainCharge := req.Charges[0]

	simResult := simulator.GetScenario(mainCharge.PaymentMethod.Card.Number, mainCharge.Amount.Value)

	if err := simulator.ExecutePreChaos(c, simResult); err != nil {
		return err
	}

	if req.ReferenceId != "" {
		if _, exists := h.store.GetTransactionByReference(GatewayID, req.ReferenceId); exists {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Duplicate Reference"}}})
		}
	}

	mappedError := MapResult(simResult, mainCharge.PaymentMethod.Capture)

	orderId := "ORDE_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:20]
	chargeId := "CHAR_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:20]

	respCharge := Charge{
		Id:          chargeId,
		ReferenceId: mainCharge.ReferenceId,
		Status:      mappedError.Status,
		CreatedAt:   time.Now().Format(time.RFC3339),
		Amount:      mainCharge.Amount,
		PaymentMethod: mainCharge.PaymentMethod,
		PaymentResponse: &PaymentResponse{
			Code:    mappedError.Code,
			Message: mappedError.Message,
		},
	}

	respOrder := OrderResponse{
		Id:          orderId,
		ReferenceId: req.ReferenceId,
		CreatedAt:   time.Now().Format(time.RFC3339),
		Charges:     []Charge{respCharge},
	}

	if mappedError.Status != "DECLINED" {
		h.store.SaveTransaction(GatewayID, orderId, req.ReferenceId, mappedError.Status, stringify(respOrder))
		// We'll also save the charge using ChargeID, using TID=ChargeID to enable the GET /charges endpoint. We'll use reference=orderId for mapping.
		h.store.SaveTransaction(GatewayID+"_charge", chargeId, orderId, mappedError.Status, stringify(respCharge))
	}

	if err := simulator.ExecutePostChaos(c, simResult); err != nil {
		return err
	}

	return c.Status(mappedError.HttpStatus).JSON(respOrder)
}

func (h *Handler) GetOrder(c *fiber.Ctx) error {
	id := c.Params("id")
	t, exists := h.store.GetTransactionByTid(GatewayID, id)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Order not found"}}})
	}
	var resp OrderResponse
	parsePayload(t.Payload, &resp)
	return c.JSON(resp)
}

func (h *Handler) CaptureCharge(c *fiber.Ctx) error {
	id := c.Params("id")
	t, exists := h.store.GetTransactionByTid(GatewayID+"_charge", id)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Charge not found"}}})
	}
	var req CaptureRequest
	c.BodyParser(&req)

	var charge Charge
	parsePayload(t.Payload, &charge)

	if charge.Status == "CANCELED" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Cannot capture canceled charge"}}})
	}
	if req.Amount.Value > 0 && req.Amount.Value > charge.Amount.Value {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Capture amount exceeds authorized value"}}})
	}

	charge.Status = "PAID"
	h.store.UpdateTransactionStatus(GatewayID+"_charge", id, "PAID", stringify(charge))
	return c.JSON(charge)
}

func (h *Handler) CancelCharge(c *fiber.Ctx) error {
	id := c.Params("id")
	t, exists := h.store.GetTransactionByTid(GatewayID+"_charge", id)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Charge not found"}}})
	}
	var req RefundRequest
	c.BodyParser(&req)

	var charge Charge
	parsePayload(t.Payload, &charge)

	if charge.Status == "CANCELED" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Charge already canceled"}}})
	}
	if req.Amount.Value > 0 && req.Amount.Value > charge.Amount.Value {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Cancel amount exceeds value"}}})
	}

	charge.Status = "CANCELED"
	h.store.UpdateTransactionStatus(GatewayID+"_charge", id, "CANCELED", stringify(charge))

	return c.Status(fiber.StatusOK).JSON(charge)
}

func (h *Handler) GetCharge(c *fiber.Ctx) error {
	id := c.Params("id")
	t, exists := h.store.GetTransactionByTid(GatewayID+"_charge", id)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error_messages": []fiber.Map{{"description": "Charge not found"}}})
	}
	var resp Charge
	parsePayload(t.Payload, &resp)
	return c.JSON(resp)
}
