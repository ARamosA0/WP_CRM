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

// Reserve records an attempt for email at at, but only if fewer than limit
// attempts for email are after since; it returns the attempt's id and
// whether it was recorded. Counting and recording run under a transaction
// lock on the email, held for milliseconds, so concurrent calls decide one
// after the other: never more than limit succeed within a window.
func (r *PostgresAttempts) Reserve(ctx context.Context, email string, at, since time.Time, limit int) (int64, bool, error) {
	var id int64
	var reserved bool
	err := r.m.InTx(ctx, func(ctx context.Context) error {
		q := r.m.Q(ctx)
		if _, err := q.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('login_attempts:' || $1, 0))`, email); err != nil {
			return err
		}
		n, err := r.CountSince(ctx, email, since)
		if err != nil || n >= limit {
			return err
		}
		reserved = true
		return q.QueryRow(ctx,
			`insert into login_attempts (email, attempted_at) values ($1, $2) returning id`, email, at).Scan(&id)
	})
	if err != nil {
		return 0, false, fmt.Errorf("reservar el intento de ingreso: %w", err)
	}
	return id, reserved, nil
}

// Release removes the attempt id, reserved by a login that did not check
// the password after all.
func (r *PostgresAttempts) Release(ctx context.Context, id int64) error {
	if _, err := r.m.Q(ctx).Exec(ctx, `delete from login_attempts where id = $1`, id); err != nil {
		return fmt.Errorf("liberar el intento de ingreso: %w", err)
	}
	return nil
}

// Clear removes every failed login for email.
func (r *PostgresAttempts) Clear(ctx context.Context, email string) error {
	if _, err := r.m.Q(ctx).Exec(ctx, `delete from login_attempts where email = $1`, email); err != nil {
		return fmt.Errorf("borrar los intentos de ingreso: %w", err)
	}
	return nil
}
