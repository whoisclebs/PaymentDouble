package rede

import (
	"encoding/base64"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"gateway-emulator/internal/core/simulator"
	"gateway-emulator/internal/core/storage"
)

const GatewayID = "rede"

type Handler struct {
	store *storage.DBStorage
}

func NewHandler(store *storage.DBStorage) *Handler {
	return &Handler{store: store}
}

func (h *Handler) AuthMiddleware(c *fiber.Ctx) error {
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
	if authHeader == "" || !strings.HasPrefix(strings.ToLower(authHeader), "basic ") {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Missing Basic Auth"})
	}
	payload, err := base64.StdEncoding.DecodeString(authHeader[6:])
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid base64"})
	}
	pair := strings.SplitN(string(payload), ":", 2)
	if len(pair) != 2 || !h.store.ValidateCredential(GatewayID, pair[0], pair[1]) {
		h.store.AddCredential(GatewayID, pair[0], pair[1])
	}
	req := new(TokenRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	if req.GrantType != "client_credentials" {
		req.GrantType = c.FormValue("grant_type")
	}
	token := uuid.New().String()
	expiresIn := 3600
	h.store.SaveToken(GatewayID, token, expiresIn)
	return c.JSON(TokenResponse{AccessToken: token, TokenType: "Bearer", ExpiresIn: expiresIn, Scope: "transaction"})
}

func (h *Handler) CreateTransaction(c *fiber.Ctx) error {
	req := new(TransactionRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Invalid JSON mapping"})
	}

	simResult := simulator.GetScenario(req.CardNumber, req.Amount)

	// Pre-Chaos execution
	if err := simulator.ExecutePreChaos(c, simResult); err != nil {
		return err
	}

	// Duplicity check
	if req.Reference != "" {
		if _, exists := h.store.GetTransactionByReference(GatewayID, req.Reference); exists {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": "Duplicate Reference", "returnCode": "122", "returnMessage": "Transação enviada anteriormente."})
		}
	}

	if req.Amount > 100 && !simResult.IsChaos {
		simResult.Cents = req.Amount
	}

	mappedError := MapResult(simResult, req.Capture)
	tid := strings.ReplaceAll(uuid.New().String(), "-", "")[:20]
	nsu := strings.ReplaceAll(uuid.New().String(), "-", "")[:10]
	authCode := "000000"
	if mappedError.ReturnCode == "00" {
		authCode = strings.ReplaceAll(uuid.New().String(), "-", "")[:6]
	}
	dateTime := time.Now()

	resp := TransactionResponse{
		ReturnCode:        mappedError.ReturnCode,
		ReturnMessage:     mappedError.ReturnMessage,
		Tid:               tid,
		Nsu:               nsu,
		AuthorizationCode: authCode,
		DateTime:          dateTime.Format(time.RFC3339),
		Amount:            req.Amount,
		Installments:      req.Installments,
		Status:            mappedError.Status,
		Reference:         req.Reference,
	}

	if mappedError.ReturnCode == "00" {
		h.store.SaveTransaction(GatewayID, tid, req.Reference, "Authorized", stringify(resp))
	}

	// Post-Chaos execution (Inconclusive)
	if err := simulator.ExecutePostChaos(c, simResult); err != nil {
		return err
	}

	return c.Status(mappedError.HttpStatus).JSON(resp)
}

func (h *Handler) GetTransaction(c *fiber.Ctx) error {
	tid := c.Params("tid")
	if tid == "" {
		ref := c.Query("reference")
		if ref == "" {
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Missing tid or reference"})
		}
		t, exists := h.store.GetTransactionByReference(GatewayID, ref)
		if !exists {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Transaction not found"})
		}
		var resp TransactionResponse
		parsePayload(t.Payload, &resp)
		return c.JSON(resp)
	}

	t, exists := h.store.GetTransactionByTid(GatewayID, tid)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Transaction not found"})
	}
	var resp TransactionResponse
	parsePayload(t.Payload, &resp)
	return c.JSON(resp)
}

func (h *Handler) CaptureTransaction(c *fiber.Ctx) error {
	tid := c.Params("tid")
	ti, exists := h.store.GetTransactionByTid(GatewayID, tid)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Transaction not found"})
	}

	var req TransactionRequest
	c.BodyParser(&req)
	
	var t TransactionResponse
	parsePayload(ti.Payload, &t)
	
	if t.Status == "Canceled" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Cannot capture a canceled transaction"})
	}

	if req.Amount > 0 && req.Amount > t.Amount {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Capture amount exceeds authorized amount", "returnCode": "108"})
	}

	if t.Status == "Approved" {
		return c.JSON(t)
	}

	t.Status = "Approved"
	h.store.UpdateTransactionStatus(GatewayID, tid, "Approved", stringify(t))
	return c.JSON(t)
}

func (h *Handler) CancelTransaction(c *fiber.Ctx) error {
	tid := c.Params("tid")
	req := new(RefundRequest)
	c.BodyParser(req)

	ti, exists := h.store.GetTransactionByTid(GatewayID, tid)
	if !exists {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Transaction not found"})
	}

	var t TransactionResponse
	parsePayload(ti.Payload, &t)

	if t.Status == "Canceled" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Transaction already canceled"})
	}

	refundAmount := req.Amount
	if refundAmount == 0 {
		refundAmount = t.Amount
	}

	if refundAmount > t.Amount {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "Refund amount exceeds transaction amount", "returnCode": "373"})
	}

	r := RefundResponse{
		ReturnCode:    "00",
		ReturnMessage: "Cancelamento com sucesso",
		RefundId:      strings.ReplaceAll(uuid.New().String(), "-", "")[:20],
		Tid:           tid,
		Amount:        refundAmount,
		Date:          time.Now().Format(time.RFC3339),
		Status:        "Refunded",
	}

	h.store.SaveRefund(GatewayID, tid, r.RefundId, r.Amount, stringify(r))
	
	t.Status = "Canceled"
	h.store.UpdateTransactionStatus(GatewayID, tid, "Canceled", stringify(t))

	return c.Status(fiber.StatusCreated).JSON(r)
}

func (h *Handler) GetRefunds(c *fiber.Ctx) error {
	tid := c.Params("tid")
	records := h.store.GetRefunds(GatewayID, tid)
	if len(records) == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "No refunds found"})
	}
	var refunds []RefundResponse
	for _, r := range records {
		var rev RefundResponse
		parsePayload(r.Payload, &rev)
		refunds = append(refunds, rev)
	}
	return c.JSON(fiber.Map{"refunds": refunds})
}
