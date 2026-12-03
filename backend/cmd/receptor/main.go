// Command receptor will receive the webhooks of Meta and Mercado Pago and
// the clicks of the source links (design §7.1). For now it only answers
// GET /healthz on RECEPTOR_ADDR, so the process, its image and its
// deployment exist before the webhooks are designed.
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

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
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

// newServer returns the receptor's routes: only GET /healthz for now.
func newServer(logger *slog.Logger) *httpserver.Server {
	return httpserver.New(logger)
}

func run(logger *slog.Logger) error {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	defer stop()

	httpSrv := &http.Server{
		Handler:           newServer(logger).Handler(),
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
