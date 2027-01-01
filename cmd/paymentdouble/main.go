package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"strconv"
	"syscall"

	"github.com/whoisclebs/PaymentDouble/internal/app"
)

func main() {
	portDefault := envInt("PORT", 8080)
	storageDefault := envString("STORAGE", "sqlite")
	dsnDefault := envString("DB_DSN", "paymentdouble.db")

	port := flag.Int("port", portDefault, "HTTP server port")
	storageBackend := flag.String("storage", storageDefault, "Storage backend: sqlite or memory")
	dsn := flag.String("dsn", dsnDefault, "SQLite database path")
	docsDir := flag.String("docs", "./docs/build", "Optional static documentation directory")
	flag.Parse()

	application, err := app.New(app.Config{
		Port:          *port,
		Storage:       *storageBackend,
		DSN:           *dsn,
		DocsDir:       *docsDir,
		DisableBanner: true,
		EnableLogs:    true,
	})
	if err != nil {
		log.Fatalf("failed to initialize PaymentDouble: %v", err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := application.ListenAndServe(ctx); err != nil {
		log.Fatalf("server exited with error: %v", err)
	}
}

func envString(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
