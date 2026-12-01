// Command migrate applies the pending database migrations and exits. It
// connects with MIGRATIONS_DATABASE_URL, the role that owns the schema.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, os.Interrupt)
	err := run(ctx, os.Getenv)
	stop()
	if err != nil {
		logger.Error("las migraciones fallaron", "error", err)
		os.Exit(1)
	}
	logger.Info("migraciones al día")
}

// run reads only MIGRATIONS_DATABASE_URL: the migration job does not need
// the rest of the configuration of the long-running processes.
func run(ctx context.Context, getenv func(string) string) error {
	url := getenv("MIGRATIONS_DATABASE_URL")
	if url == "" {
		return errors.New("falta la variable de entorno MIGRATIONS_DATABASE_URL (URL del rol dueño del esquema)")
	}
	return database.Migrate(ctx, url)
}
