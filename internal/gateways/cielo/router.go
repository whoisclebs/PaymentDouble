package cielo

import (
	"github.com/gofiber/fiber/v2"
	"gateway-emulator/internal/core/storage"
)

func RegisterRoutes(router fiber.Router, db *storage.DBStorage) {
	handler := NewHandler(db)

	group := router.Group("/cielo")
	v1 := group.Group("/1")
	v1.Use(handler.AuthMiddleware)
	
	v1.Post("/sales", handler.CreateSale)
	v1.Get("/sales/:paymentId", handler.GetSale)
	v1.Post("/zeroauth", handler.ZeroAuth)
	v1.Get("/cardBin/:bin", handler.GetCardBin)
}
