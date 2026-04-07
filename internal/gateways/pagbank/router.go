package pagbank

import (
	"github.com/gofiber/fiber/v2"
	"gateway-emulator/internal/core/storage"
)

func RegisterRoutes(router fiber.Router, db *storage.DBStorage) {
	handler := NewHandler(db)

	group := router.Group("/pagbank")
	group.Use(handler.AuthMiddleware)

	group.Post("/orders", handler.CreateOrder)
	group.Get("/orders/:id", handler.GetOrder)
	
	group.Get("/charges/:id", handler.GetCharge)
	group.Post("/charges/:id/capture", handler.CaptureCharge)
	group.Post("/charges/:id/cancel", handler.CancelCharge)
}
