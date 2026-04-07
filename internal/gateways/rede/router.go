package rede

import (
	"github.com/gofiber/fiber/v2"
	"gateway-emulator/internal/core/storage"
)

func RegisterRoutes(router fiber.Router, db *storage.DBStorage) {
	handler := NewHandler(db)
	
	group := router.Group("/rede")
	group.Post("/oauth2/token", handler.GenerateToken)
	
	v2 := group.Group("/v2")
	v2.Use(handler.AuthMiddleware)
	v2.Post("/transactions", handler.CreateTransaction)
	v2.Get("/transactions/:tid?", handler.GetTransaction)
	v2.Put("/transactions/:tid", handler.CaptureTransaction)
	v2.Post("/transactions/:tid/refunds", handler.CancelTransaction)
	v2.Get("/transactions/:tid/refunds", handler.GetRefunds)
}
