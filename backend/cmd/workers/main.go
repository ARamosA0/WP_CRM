// Command workers runs the background process: the event dispatcher and the
// scheduled and periodic jobs. It exposes GET /healthz on WORKERS_ADDR.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/httpserver"
	platformjobs "github.com/ARamosA0/WP_CRM/backend/internal/platform/jobs"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/notifications"
	"github.com/ARamosA0/WP_CRM/backend/internal/workers"
)

const (
	readHeaderTimeout = 5 * time.Second
	// shutdownTimeout stays below Docker's default 10s stop grace period.
	shutdownTimeout = 8 * time.Second
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger); err != nil {
		logger.Error("workers terminó con error", "error", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	pool, err := database.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	d := eventbus.NewDispatcher(pool, eventbus.Options{Logger: logger})
	r := platformjobs.NewRunner(pool, platformjobs.Options{Logger: logger})
	// Modules subscribe their handlers and register their jobs here.
	workers.Subscribe(d, pool, logger)
	workers.SubscribeNotices(d, pool, notifications.NewSMTPMailer(cfg.SMTPAddr, cfg.MailFrom), cfg.PublicOrigin)
	w := workers.New(d, r, logger)

	ln, err := net.Listen("tcp", cfg.WorkersAddr)
	if err != nil {
		return fmt.Errorf("escuchar en %s: %w", cfg.WorkersAddr, err)
	}
	httpSrv := &http.Server{
		Handler:           httpserver.New(logger).Handler(),
		ReadHeaderTimeout: readHeaderTimeout,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelError),
	}
	logger.Info("workers escuchando", "addr", ln.Addr().String())
	serveErr := make(chan error, 1)
	go func() { serveErr <- httpSrv.Serve(ln) }()

	workCtx, cancelWork := context.WithCancel(ctx)
	defer cancelWork()
	workDone := make(chan error, 1)
	go func() { workDone <- w.Run(workCtx) }()

	var runErr error
	select {
	case err := <-serveErr:
		runErr = fmt.Errorf("servidor http: %w", err)
	case <-ctx.Done():
	}
	// Restore default signal handling so a second signal kills the process.
	stop()
	cancelWork()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		runErr = errors.Join(runErr, fmt.Errorf("apagado ordenado: %w", err))
	}
	select {
	case err := <-workDone:
		runErr = errors.Join(runErr, err)
	case <-shutdownCtx.Done():
		runErr = errors.Join(runErr, errors.New("los workers no terminaron a tiempo"))
	}
	logger.Info("workers detenido")
	return runErr
}
