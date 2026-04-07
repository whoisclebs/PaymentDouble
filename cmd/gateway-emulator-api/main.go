package main

import (
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/logger"
	"github.com/gofiber/fiber/v2/middleware/recover"

	"gateway-emulator/internal/core/storage"
	"gateway-emulator/internal/gateways/adiq"
	"gateway-emulator/internal/gateways/cielo"
	"gateway-emulator/internal/gateways/pagbank"
	"gateway-emulator/internal/gateways/rede"
)

func main() {
	app := fiber.New(fiber.Config{
		DisableStartupMessage: true,
		AppName:               "Gateway Emulator Sandbox",
	})

	app.Use(logger.New(logger.Config{
		Format: "[${time}] ${status} - ${latency} ${method} ${path}\n",
	}))
	app.Use(recover.New())

	db := storage.NewDBStorage("gateway_emu.db")

	apiGroup := app.Group("/api")

	rede.RegisterRoutes(apiGroup, db)
	adiq.RegisterRoutes(apiGroup, db)
	cielo.RegisterRoutes(apiGroup, db)
	pagbank.RegisterRoutes(apiGroup, db)

	// Serves Docusaurus statically
	app.Static("/docs", "./docs/build")

	log.Println("Gateway Emulator API is fully operational on port 8080")
	log.Fatal(app.Listen(":8080"))
}
