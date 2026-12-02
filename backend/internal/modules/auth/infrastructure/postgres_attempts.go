package infrastructure

import (
	"context"
	"fmt"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
)

// PostgresAttempts stores failed logins by email, for the rate limit.
type PostgresAttempts struct {
	m *database.TxManager
}

// NewPostgresAttempts returns an attempt store on the transactions of m.
func NewPostgresAttempts(m *database.TxManager) *PostgresAttempts {
	return &PostgresAttempts{m: m}
}

// Record stores a failed login for email at at.
func (r *PostgresAttempts) Record(ctx context.Context, email string, at time.Time) error {
	if _, err := r.m.Q(ctx).Exec(ctx,
		`insert into login_attempts (email, attempted_at) values ($1, $2)`, email, at); err != nil {
		return fmt.Errorf("registrar el intento de ingreso: %w", err)
	}
	return nil
}

// CountSince counts the failed logins for email strictly after since.
func (r *PostgresAttempts) CountSince(ctx context.Context, email string, since time.Time) (int, error) {
	var n int
	if err := r.m.Q(ctx).QueryRow(ctx,
		`select count(*) from login_attempts where email = $1 and attempted_at > $2`, email, since).Scan(&n); err != nil {
		return 0, fmt.Errorf("contar los intentos de ingreso: %w", err)
	}
	return n, nil
}

// Clear removes every failed login for email.
func (r *PostgresAttempts) Clear(ctx context.Context, email string) error {
	if _, err := r.m.Q(ctx).Exec(ctx, `delete from login_attempts where email = $1`, email); err != nil {
		return fmt.Errorf("borrar los intentos de ingreso: %w", err)
	}
	return nil
}
