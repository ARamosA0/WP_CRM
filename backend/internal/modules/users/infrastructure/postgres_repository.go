// Package infrastructure stores users in PostgreSQL, on the transaction
// carried by the context.
package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

var _ domain.Repository = (*PostgresRepository)(nil)

// emailIndex is the unique index on lower(email).
const emailIndex = "users_email_unique"

// PostgresRepository implements domain.Repository on the global users table.
type PostgresRepository struct {
	m *database.TxManager
}

// NewPostgresRepository returns a repository that runs on the transactions
// of m.
func NewPostgresRepository(m *database.TxManager) *PostgresRepository {
	return &PostgresRepository{m: m}
}

// Create implements domain.Repository. An email already taken, in any case,
// is user.email_taken.
func (r *PostgresRepository) Create(ctx context.Context, u domain.User) error {
	_, err := r.m.Q(ctx).Exec(ctx, `
		insert into users (id, email, name, password_hash, created_at) values ($1, $2, $3, $4, $5)`,
		u.ID, u.Email, u.Name, u.PasswordHash, u.CreatedAt)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" && pgErr.ConstraintName == emailIndex {
		return apperr.Conflict("user.email_taken", "Ya existe una cuenta con ese correo.")
	}
	if err != nil {
		return fmt.Errorf("guardar el usuario %s: %w", u.ID, err)
	}
	return nil
}

// GetByEmail implements domain.Repository, ignoring case.
func (r *PostgresRepository) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	return r.get(ctx, `where lower(email) = lower($1)`, email)
}

// GetByID implements domain.Repository.
func (r *PostgresRepository) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return r.get(ctx, `where id = $1`, id)
}

func (r *PostgresRepository) get(ctx context.Context, where string, arg any) (domain.User, error) {
	var u domain.User
	err := r.m.Q(ctx).QueryRow(ctx,
		`select id, email, name, password_hash, created_at from users `+where, arg).
		Scan(&u.ID, &u.Email, &u.Name, &u.PasswordHash, &u.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, errNotFound()
	}
	if err != nil {
		return domain.User{}, fmt.Errorf("leer el usuario: %w", err)
	}
	return u, nil
}

// SetPasswordHash implements domain.Repository.
func (r *PostgresRepository) SetPasswordHash(ctx context.Context, id uuid.UUID, hash string) error {
	tag, err := r.m.Q(ctx).Exec(ctx, `update users set password_hash = $2 where id = $1`, id, hash)
	if err != nil {
		return fmt.Errorf("guardar la contraseña del usuario %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return errNotFound()
	}
	return nil
}

func errNotFound() error {
	return apperr.NotFound("user.not_found", "No encontramos al usuario.")
}
