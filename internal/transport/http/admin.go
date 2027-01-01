package httptransport

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-golpher/golpher"
	"github.com/google/uuid"

	"github.com/whoisclebs/PaymentDouble/internal/core/chaos"
	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
	"github.com/whoisclebs/PaymentDouble/internal/core/storage"
	"github.com/whoisclebs/PaymentDouble/internal/core/webhook"
	"github.com/whoisclebs/PaymentDouble/internal/provider"
)

func registerAdminRoutes(app *golpher.App, reg *provider.Registry, store storage.Store, webhooks *webhook.Dispatcher) {
	admin := app.Group("/_admin")

	admin.GET("/providers", func(req *golpher.Request, res *golpher.Response) error {
		return res.JSON(map[string]any{
			"providers": reg.Matrix(),
		})
	})

	admin.POST("/runs", func(req *golpher.Request, res *golpher.Response) error {
		var body struct {
			RunID string `json:"runId"`
		}
		if b, _ := req.Body(); len(b) > 0 {
			_ = req.BodyJSON(&body)
		}
		runID := strings.TrimSpace(body.RunID)
		if runID == "" {
			runID = "run_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:16]
		}
		return res.SetStatus(http.StatusCreated).JSON(map[string]string{
			"runId": runID,
		})
	})

	admin.DELETE("/runs/:runId", func(req *golpher.Request, res *golpher.Response) error {
		runID := req.Param("runId")
		if err := store.ResetRun(req.Context(), runID); err != nil {
			return res.SetStatus(http.StatusInternalServerError).JSON(map[string]string{"error": err.Error()})
		}
		return res.JSON(map[string]any{
			"runId":   runID,
			"cleared": true,
		})
	})

	admin.GET("/runs/:runId/payments", func(req *golpher.Request, res *golpher.Response) error {
		runID := req.Param("runId")
		provFilter := req.Query("provider")
		payments, err := store.ListPayments(req.Context(), runID, provFilter)
		if err != nil {
			return res.SetStatus(http.StatusInternalServerError).JSON(map[string]string{"error": err.Error()})
		}
		if payments == nil {
			payments = []*domain.Payment{}
		}
		return res.JSON(map[string]any{
			"runId":    runID,
			"payments": payments,
		})
	})

	admin.GET("/runs/:runId/requests", func(req *golpher.Request, res *golpher.Response) error {
		runID := req.Param("runId")
		limit := 100
		if l := req.Query("limit"); l != "" {
			if n, err := strconv.Atoi(l); err == nil && n > 0 {
				limit = n
			}
		}
		logs, err := store.ListRequestLogs(req.Context(), runID, limit)
		if err != nil {
			return res.SetStatus(http.StatusInternalServerError).JSON(map[string]string{"error": err.Error()})
		}
		if logs == nil {
			logs = []*domain.RequestLog{}
		}
		return res.JSON(map[string]any{
			"runId":    runID,
			"requests": logs,
		})
	})

	admin.POST("/runs/:runId/rules", func(req *golpher.Request, res *golpher.Response) error {
		runID := req.Param("runId")
		var rule chaos.Rule
		if err := req.BodyJSON(&rule); err != nil {
			return res.SetStatus(http.StatusBadRequest).JSON(map[string]string{"error": "invalid rule JSON"})
		}
		if !domain.IsValidScenario(rule.Scenario) {
			return res.SetStatus(http.StatusBadRequest).JSON(map[string]string{"error": "unknown scenario: " + string(rule.Scenario)})
		}
		if rule.ID == "" {
			rule.ID = "rule_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:16]
		}
		rule.RunID = runID
		rule.CreatedAt = time.Now().UTC()
		if err := store.AddRule(req.Context(), &rule); err != nil {
			return res.SetStatus(http.StatusInternalServerError).JSON(map[string]string{"error": err.Error()})
		}
		return res.SetStatus(http.StatusCreated).JSON(rule)
	})

	admin.GET("/runs/:runId/rules", func(req *golpher.Request, res *golpher.Response) error {
		runID := req.Param("runId")
		rules, err := store.ListRules(req.Context(), runID)
		if err != nil {
			return res.SetStatus(http.StatusInternalServerError).JSON(map[string]string{"error": err.Error()})
		}
		if rules == nil {
			rules = []*chaos.Rule{}
		}
		return res.JSON(map[string]any{
			"runId": runID,
			"rules": rules,
		})
	})

	admin.DELETE("/runs/:runId/rules", func(req *golpher.Request, res *golpher.Response) error {
		runID := req.Param("runId")
		if err := store.ClearRules(req.Context(), runID); err != nil {
			return res.SetStatus(http.StatusInternalServerError).JSON(map[string]string{"error": err.Error()})
		}
		return res.JSON(map[string]any{
			"runId":   runID,
			"cleared": true,
		})
	})

	admin.POST("/runs/:runId/webhooks/endpoints", func(req *golpher.Request, res *golpher.Response) error {
		runID := req.Param("runId")
		var ep domain.WebhookEndpoint
		if err := req.BodyJSON(&ep); err != nil {
			return res.SetStatus(http.StatusBadRequest).JSON(map[string]string{"error": "invalid webhook endpoint JSON"})
		}
		if strings.TrimSpace(ep.URL) == "" {
			return res.SetStatus(http.StatusBadRequest).JSON(map[string]string{"error": "url is required"})
		}
		if ep.ID == "" {
			ep.ID = "whep_" + strings.ReplaceAll(uuid.New().String(), "-", "")[:16]
		}
		ep.RunID = runID
		ep.CreatedAt = time.Now().UTC()
		if err := store.CreateWebhookEndpoint(req.Context(), &ep); err != nil {
			return res.SetStatus(http.StatusInternalServerError).JSON(map[string]string{"error": err.Error()})
		}
		return res.SetStatus(http.StatusCreated).JSON(ep)
	})

	admin.GET("/runs/:runId/webhooks", func(req *golpher.Request, res *golpher.Response) error {
		runID := req.Param("runId")
		deliveries, err := store.ListWebhookDeliveries(req.Context(), runID)
		if err != nil {
			return res.SetStatus(http.StatusInternalServerError).JSON(map[string]string{"error": err.Error()})
		}
		if deliveries == nil {
			deliveries = []*domain.WebhookDelivery{}
		}
		return res.JSON(map[string]any{
			"runId":      runID,
			"deliveries": deliveries,
		})
	})

	admin.POST("/runs/:runId/webhooks/:deliveryId/replay", func(req *golpher.Request, res *golpher.Response) error {
		runID := req.Param("runId")
		deliveryID := req.Param("deliveryId")
		if webhooks == nil {
			return res.SetStatus(http.StatusServiceUnavailable).JSON(map[string]string{"error": "webhook dispatcher unavailable"})
		}
		updated, err := webhooks.Replay(req.Context(), runID, deliveryID)
		if err != nil {
			return res.SetStatus(http.StatusNotFound).JSON(map[string]string{"error": err.Error()})
		}
		return res.JSON(updated)
	})
}
