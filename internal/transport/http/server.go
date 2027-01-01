package httptransport

import (
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/go-golpher/golpher"
	"github.com/google/uuid"

	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
	"github.com/whoisclebs/PaymentDouble/internal/core/engine"
	"github.com/whoisclebs/PaymentDouble/internal/core/storage"
	"github.com/whoisclebs/PaymentDouble/internal/core/webhook"
	"github.com/whoisclebs/PaymentDouble/internal/provider"
)

type ServerConfig struct {
	Port          int
	DisableBanner bool
	DocsDir       string
	EnableLogs    bool
}

// NewServer constructs a Golpher application mounting /health, /_admin, and every
// registered provider's routes under /api/<providerID>.
func NewServer(cfg ServerConfig, eng *engine.Engine, reg *provider.Registry, store storage.Store, webhooks *webhook.Dispatcher) *golpher.App {
	port := cfg.Port
	if port == 0 {
		port = 8080
	}

	app := golpher.New(golpher.AppConfig{
		Port:                      port,
		ReadHeaderTimeout:         5 * time.Second,
		ReadTimeout:               15 * time.Second,
		WriteTimeout:              90 * time.Second, // accommodates ChaosDeadlock (60s)
		IdleTimeout:               120 * time.Second,
		DisableBanner:             cfg.DisableBanner,
		EnableResponseBodyCapture: true,
	})

	app.Use(golpher.Recover())
	app.Use(runContextAndAuditMiddleware(store, cfg.EnableLogs))

	app.GET("/health", func(req *golpher.Request, res *golpher.Response) error {
		return res.JSON(map[string]any{
			"status":    "ok",
			"providers": len(reg.List()),
		})
	})

	registerAdminRoutes(app, reg, store, webhooks)

	for _, p := range reg.List() {
		authMW := makeAuthMiddleware(p, eng)
		for _, route := range p.Routes() {
			fullPath := "/api/" + p.ID() + route.Pattern
			handler := makeOperationHandler(p, route, eng)
			if route.AuthRequired {
				app.Handle(route.Method, fullPath, handler, authMW)
			} else {
				app.Handle(route.Method, fullPath, handler)
			}
		}
	}

	if cfg.DocsDir != "" {
		if info, err := os.Stat(cfg.DocsDir); err == nil && info.IsDir() {
			fs := http.StripPrefix("/docs", http.FileServer(http.Dir(cfg.DocsDir)))
			app.GET("/docs/*filepath", golpher.FromHTTPHandler(fs))
		}
	}

	return app
}

func runContextAndAuditMiddleware(store storage.Store, logRequests bool) golpher.MiddlewareFunc {
	return func(next golpher.HandlerFunc) golpher.HandlerFunc {
		return func(req *golpher.Request, res *golpher.Response) error {
			raw := req.Raw()
			runID := domain.NormalizeRunID(raw.Header.Get("X-PaymentDouble-Run-Id"))
			ctx := withRunID(raw.Context(), runID)
			req.SetContext(ctx)

			start := time.Now()
			var reqBody string
			if strings.HasPrefix(raw.URL.Path, "/api/") {
				if b, err := req.Body(); err == nil {
					reqBody = string(b)
				}
			}

			err := next(req, res)
			dur := time.Since(start)
			status := res.Status()
			if status == 0 {
				status = http.StatusOK
			}

			if logRequests {
				log.Printf("[%s] %d - %s %s %s", time.Now().Format(time.RFC3339), status, dur.Round(time.Millisecond), raw.Method, raw.URL.Path)
			}

			if store != nil && strings.HasPrefix(raw.URL.Path, "/api/") {
				provID := ""
				parts := strings.Split(strings.Trim(raw.URL.Path, "/"), "/")
				if len(parts) >= 2 {
					provID = parts[1]
				}
				hdrs := make(map[string]string, len(raw.Header))
				for k, v := range raw.Header {
					if strings.EqualFold(k, "Authorization") {
						hdrs[k] = "[REDACTED]"
						continue
					}
					hdrs[k] = strings.Join(v, ", ")
				}
				_ = store.AppendRequestLog(ctx, &domain.RequestLog{
					ID:         "req_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:16],
					RunID:      runID,
					Provider:   provID,
					Method:     raw.Method,
					Path:       raw.URL.Path,
					Query:      raw.URL.RawQuery,
					StatusCode: status,
					DurationMs: dur.Milliseconds(),
					Headers:    hdrs,
					Body:       reqBody,
					Response:   res.BodyString(),
					CreatedAt:  start.UTC(),
				})
			}

			return err
		}
	}
}
