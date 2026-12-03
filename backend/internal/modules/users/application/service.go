// Package application holds the users use cases.
package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/users/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// Service runs the users use cases. Every method runs in a transaction, and
// joins the caller's when there is one.
type Service struct {
	repo domain.Repository
	txr  tx.Runner
	now  func() time.Time
}

// NewService returns a Service.
func NewService(repo domain.Repository, txr tx.Runner, now func() time.Time) *Service {
	return &Service{repo: repo, txr: txr, now: now}
}

// Create creates a user with a new ID. The email is normalized and the name
// trimmed (user.email_invalid, user.name_invalid); a taken email is
// user.email_taken.
func (s *Service) Create(ctx context.Context, email, name, passwordHash string) (domain.User, error) {
	u, err := domain.NewUser(uuid.New(), email, name, passwordHash, s.now())
	if err != nil {
		return domain.User{}, err
	}
	if err := s.txr.InTx(ctx, func(ctx context.Context) error { return s.repo.Create(ctx, u) }); err != nil {
		return domain.User{}, err
	}
	return u, nil
}

// GetByEmail returns the user with the given email, after normalizing it: a
// malformed email is user.email_invalid, an unknown one user.not_found.
func (s *Service) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	email, err := domain.NormalizeEmail(email)
	if err != nil {
		return domain.User{}, err
	}
	var u domain.User
	err = s.txr.InTx(ctx, func(ctx context.Context) error {
		var err error
		u, err = s.repo.GetByEmail(ctx, email)
		return err
	})
	return u, err
}

// GetByID returns the user id, or user.not_found.
func (s *Service) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	var u domain.User
	err := s.txr.InTx(ctx, func(ctx context.Context) error {
		var err error
		u, err = s.repo.GetByID(ctx, id)
		return err
	})
	return u, err
}

// SetPasswordHash replaces the password hash of the user id, or returns
// user.not_found.
func (s *Service) SetPasswordHash(ctx context.Context, id uuid.UUID, hash string) error {
	return s.txr.InTx(ctx, func(ctx context.Context) error { return s.repo.SetPasswordHash(ctx, id, hash) })
}
