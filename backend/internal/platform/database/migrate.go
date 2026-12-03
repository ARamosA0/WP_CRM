package database

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"

	"github.com/ARamosA0/WP_CRM/backend/migrations"
)

// Migrate applies every pending migration of migrations.FS. ownerURL must
// connect as the role that owns the schema, never as the application role.
// Applying it again when nothing is pending does nothing.
//
// A PostgreSQL advisory lock serializes concurrent runs against the same
// database.
func Migrate(ctx context.Context, ownerURL string) (err error) {
	cfg, err := pgx.ParseConfig(ownerURL)
	if err != nil {
		return fmt.Errorf("URL de migraciones inválida: %w", err)
	}
	db := stdlib.OpenDB(*cfg)
	defer func() {
		if cerr := db.Close(); cerr != nil {
			err = errors.Join(err, fmt.Errorf("cerrar la conexión de migraciones: %w", cerr))
		}
	}()

	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("preparar el bloqueo de migraciones: %w", err)
	}
	provider, err := goose.NewProvider(goose.DialectPostgres, db, migrations.FS, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("preparar las migraciones: %w", err)
	}
	if _, err := provider.Up(ctx); err != nil {
		return fmt.Errorf("aplicar las migraciones: %w", err)
	}
	return nil
}
