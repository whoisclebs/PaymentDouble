package app

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/go-golpher/golpher"

	"github.com/whoisclebs/PaymentDouble/internal/core/chaos"
	"github.com/whoisclebs/PaymentDouble/internal/core/domain"
	"github.com/whoisclebs/PaymentDouble/internal/core/engine"
	"github.com/whoisclebs/PaymentDouble/internal/core/storage"
	"github.com/whoisclebs/PaymentDouble/internal/core/webhook"
	"github.com/whoisclebs/PaymentDouble/internal/provider"
	"github.com/whoisclebs/PaymentDouble/internal/providers/adiq"
	"github.com/whoisclebs/PaymentDouble/internal/providers/cielo"
	"github.com/whoisclebs/PaymentDouble/internal/providers/pagbank"
	"github.com/whoisclebs/PaymentDouble/internal/providers/rede"
	httptransport "github.com/whoisclebs/PaymentDouble/internal/transport/http"
)

type Config struct {
	Port          int
	Storage       string // "sqlite" (default) or "memory"
	DSN           string // SQLite path, default "paymentdouble.db"
	DocsDir       string // optional static docs dir
	ChaosConfig   chaos.Config
	DisableBanner bool
	EnableLogs    bool
}

type App struct {
	cfg      Config
	store    storage.Store
	registry *provider.Registry
	webhooks *webhook.Dispatcher
	engine   *engine.Engine
	httpApp  *golpher.App
}

// New composes storage, chaos engine, webhook dispatcher, provider registry, core engine, and Golpher HTTP server.
func New(cfg Config) (*App, error) {
	if cfg.Port == 0 {
		cfg.Port = 8080
	}
	if strings.TrimSpace(cfg.Storage) == "" {
		cfg.Storage = "sqlite"
	}
	if strings.TrimSpace(cfg.DSN) == "" {
		cfg.DSN = "paymentdouble.db"
	}

	var (
		store storage.Store
		err   error
	)
	switch strings.ToLower(cfg.Storage) {
	case "memory":
		store = storage.NewMemoryStore()
	case "sqlite":
		store, err = storage.NewSQLiteStore(cfg.DSN)
		if err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported storage backend %q (expected sqlite or memory)", cfg.Storage)
	}

	reg := provider.NewRegistry()
	for _, p := range []provider.Provider{
		rede.New(),
		cielo.New(),
		pagbank.New(),
		adiq.New(),
	} {
		if err := reg.Register(p); err != nil {
			_ = store.Close()
			return nil, err
		}
	}

	formatter := func(provID string, event *domain.WebhookEvent) ([]byte, string, error) {
		p, ok := reg.Get(provID)
		if !ok {
			return nil, "", nil
		}
		wf, ok := p.(provider.WebhookFormatter)
		if !ok {
			return nil, "", nil
		}
		return wf.FormatWebhook(event)
	}

	webhooks := webhook.NewDispatcher(store, formatter, nil)
	chaosEng := chaos.NewEngine(store, cfg.ChaosConfig)
	eng := engine.New(store, chaosEng, webhooks)

	httpApp := httptransport.NewServer(httptransport.ServerConfig{
		Port:          cfg.Port,
		DisableBanner: cfg.DisableBanner,
		DocsDir:       cfg.DocsDir,
		EnableLogs:    cfg.EnableLogs,
	}, eng, reg, store, webhooks)

	return &App{
		cfg:      cfg,
		store:    store,
		registry: reg,
		webhooks: webhooks,
		engine:   eng,
		httpApp:  httpApp,
	}, nil
}

func (a *App) HTTPHandler() http.Handler {
	return a.httpApp
}

func (a *App) Registry() *provider.Registry {
	return a.registry
}

func (a *App) Store() storage.Store {
	return a.store
}

func (a *App) Engine() *engine.Engine {
	return a.engine
}

func (a *App) StartBackground(ctx context.Context) {
	a.webhooks.Start(ctx)
}

func (a *App) Close() error {
	a.webhooks.Close()
	return a.store.Close()
}

func (a *App) ListenAndServe(ctx context.Context) error {
	a.StartBackground(ctx)
	defer func() { _ = a.Close() }()

	srv := a.httpApp.Server(fmt.Sprintf(":%d", a.cfg.Port))
	errCh := make(chan error, 1)
	go func() {
		log.Printf("PaymentDouble API is listening on :%d (storage=%s, providers=%d)",
			a.cfg.Port, a.cfg.Storage, len(a.registry.List()))
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errCh <- err
			return
		}
		errCh <- nil
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return a.httpApp.Shutdown(shutdownCtx, srv)
	case err := <-errCh:
		return err
	}
}
