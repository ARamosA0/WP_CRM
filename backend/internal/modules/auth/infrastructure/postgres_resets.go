package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
)

// PostgresResets stores password reset tokens by their hash.
type PostgresResets struct {
	m *database.TxManager
}

// NewPostgresResets returns a reset store on the transactions of m.
func NewPostgresResets(m *database.TxManager) *PostgresResets {
	return &PostgresResets{m: m}
}

// Create stores a reset token for userID, valid until expiresAt.
func (r *PostgresResets) Create(ctx context.Context, tokenHash []byte, userID uuid.UUID, expiresAt time.Time) error {
	if _, err := r.m.Q(ctx).Exec(ctx,
		`insert into password_resets (token_hash, user_id, expires_at) values ($1, $2, $3)`,
		tokenHash, userID, expiresAt); err != nil {
		return fmt.Errorf("guardar la recuperación de contraseña: %w", err)
	}
	return nil
}

// Consume marks the token used if it is unused and now is before its expiry,
// and returns its user; otherwise false. A single UPDATE does both, so two
// concurrent calls never both win.
func (r *PostgresResets) Consume(ctx context.Context, tokenHash []byte, now time.Time) (uuid.UUID, bool, error) {
	var userID uuid.UUID
	err := r.m.Q(ctx).QueryRow(ctx, `
		update password_resets set used_at = $2
		where token_hash = $1 and used_at is null and expires_at > $2
		returning user_id`, tokenHash, now).Scan(&userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, false, nil
	}
	if err != nil {
		return uuid.Nil, false, fmt.Errorf("usar la recuperación de contraseña: %w", err)
	}
	return userID, true, nil
}
