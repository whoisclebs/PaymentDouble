package adiq

import (
	"github.com/gofiber/fiber/v2"
	"gateway-emulator/internal/core/storage"
)

func RegisterRoutes(router fiber.Router, db *storage.DBStorage) {
	handler := NewHandler(db)
	
	group := router.Group("/adiq")
	group.Post("/v1/oauth", handler.GenerateToken)
	group.Post("/oauth2/token", handler.GenerateToken)
	
	v1 := group.Group("/v1")
	v1.Use(handler.AuthMiddleware)
	v1.Post("/tokens", handler.PostTokens)
	v1.Post("/payments", handler.CreatePayment)
}
