// Command receptor receives the webhooks of Meta (and, in later phases,
// Mercado Pago and the clicks of the source links, design §7.1) on
// RECEPTOR_ADDR, besides GET /healthz.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	channelsapplication "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	channelsdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/delivery"
	channelsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
)

const (
	readHeaderTimeout = 5 * time.Second
	readTimeout       = 30 * time.Second
	idleTimeout       = 120 * time.Second
	// shutdownTimeout stays below Docker's default 10s stop grace period.
	shutdownTimeout = 8 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("el receptor terminó con error", "error", err)
		os.Exit(1)
	}
}

// newServer returns the receptor's routes: GET /healthz and the Meta
// webhooks, which are kept in the database of pool.
func newServer(logger *slog.Logger, cfg config.Config, pool *pgxpool.Pool) *httpserver.Server {
	m := database.NewTxManager(pool)
	channels := channelsapplication.NewService(channelsinfra.NewPostgresInbox(m), m, eventbus.NewPublisher(m))
	srv := httpserver.New(logger)
	channelsdelivery.RegisterWebhooks(srv, logger, channels, cfg.MetaWebhookVerifyToken, cfg.MetaAppSecret)
	return srv
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	if err := cfg.RequireMetaWebhooks(); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	httpSrv := &http.Server{
		Handler:           newServer(logger, cfg, pool).Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ReadTimeout:       readTimeout,
		IdleTimeout:       idleTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	ln, err := net.Listen("tcp", cfg.ReceptorAddr)
	if err != nil {
		return fmt.Errorf("escuchar en %s: %w", cfg.ReceptorAddr, err)
	}
	logger.Info("receptor escuchando", "addr", ln.Addr().String())

	serveErr := make(chan error, 1)
	go func() { serveErr <- httpSrv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return fmt.Errorf("servidor http: %w", err)
	case <-ctx.Done():
	}
	// Restore default signal handling so a second signal kills the process.
	stop()

	logger.Info("apagando el receptor")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("apagado ordenado: %w", err)
	}
	logger.Info("receptor detenido")
	return nil
}
