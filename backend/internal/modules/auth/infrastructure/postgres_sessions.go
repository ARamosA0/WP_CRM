package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/auth/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
)

// PostgresSessions stores sessions by the hash of their token, on the
// transaction carried by the context.
type PostgresSessions struct {
	m *database.TxManager
}

// NewPostgresSessions returns a session store on the transactions of m.
func NewPostgresSessions(m *database.TxManager) *PostgresSessions {
	return &PostgresSessions{m: m}
}

// Create stores s.
func (r *PostgresSessions) Create(ctx context.Context, s domain.StoredSession) error {
	if _, err := r.m.Q(ctx).Exec(ctx, `
		insert into sessions (token_hash, user_id, organization_id, expires_at, created_at)
		values ($1, $2, $3, $4, $5)`,
		s.TokenHash, s.UserID, s.OrganizationID, s.ExpiresAt, s.CreatedAt); err != nil {
		return fmt.Errorf("guardar la sesión: %w", err)
	}
	return nil
}

// Get returns the session with tokenHash, expired or not, and false when
// there is none. Deciding expiry is the caller's job, with its own clock.
func (r *PostgresSessions) Get(ctx context.Context, tokenHash []byte) (domain.StoredSession, bool, error) {
	s := domain.StoredSession{TokenHash: tokenHash}
	err := r.m.Q(ctx).QueryRow(ctx, `
		select user_id, organization_id, expires_at, created_at from sessions where token_hash = $1`, tokenHash).
		Scan(&s.UserID, &s.OrganizationID, &s.ExpiresAt, &s.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.StoredSession{}, false, nil
	}
	if err != nil {
		return domain.StoredSession{}, false, fmt.Errorf("leer la sesión: %w", err)
	}
	return s, true, nil
}

// Delete removes the session with tokenHash, if any.
func (r *PostgresSessions) Delete(ctx context.Context, tokenHash []byte) error {
	if _, err := r.m.Q(ctx).Exec(ctx, `delete from sessions where token_hash = $1`, tokenHash); err != nil {
		return fmt.Errorf("cerrar la sesión: %w", err)
	}
	return nil
}

// DeleteAllOfUser removes every session of userID, in every business.
func (r *PostgresSessions) DeleteAllOfUser(ctx context.Context, userID uuid.UUID) error {
	if _, err := r.m.Q(ctx).Exec(ctx, `delete from sessions where user_id = $1`, userID); err != nil {
		return fmt.Errorf("cerrar las sesiones del usuario %s: %w", userID, err)
	}
	return nil
}
