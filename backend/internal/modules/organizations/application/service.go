// Package application holds the organizations use cases: creating a
// business with its owner, reading it and changing its business hours.
package application

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// EventOrganizationCreated is published when a business is created.
const EventOrganizationCreated = "organizacion.creada"

// Service runs the organizations use cases.
type Service struct {
	repo domain.Repository
	txr  tx.Runner
	pub  events.Publisher
	now  func() time.Time
}

// CreateInput is what CreateOrganization needs to create a business.
type CreateInput struct {
	ID                           uuid.UUID
	Name, BusinessType, Timezone string
	OwnerUserID                  uuid.UUID
}

// NewService returns a Service.
func NewService(repo domain.Repository, txr tx.Runner, pub events.Publisher, now func() time.Time) *Service {
	return &Service{repo: repo, txr: txr, pub: pub, now: now}
}

// CreateOrganization creates the business in.ID with in.OwnerUserID as its
// owner (available and in the rotation) and publishes organizacion.creada.
// It must be called inside the caller's InOrgTx(in.ID), so that the
// business, its owner and the event commit with the rest of the sign-up.
func (s *Service) CreateOrganization(ctx context.Context, in CreateInput) (domain.Organization, error) {
	o, err := domain.NewOrganization(in.ID, in.Name, domain.BusinessType(in.BusinessType), in.Timezone, s.now())
	if err != nil {
		return domain.Organization{}, err
	}
	ev, err := events.New(EventOrganizationCreated, o.ID, "", map[string]string{
		"organization_id": o.ID.String(),
		"name":            o.Name,
		"business_type":   string(o.BusinessType),
	})
	if err != nil {
		return domain.Organization{}, err
	}
	err = s.txr.InOrgTx(ctx, o.ID, func(ctx context.Context) error {
		if err := s.repo.Create(ctx, o); err != nil {
			return err
		}
		if err := s.repo.AddMember(ctx, domain.Membership{
			OrganizationID: o.ID,
			UserID:         in.OwnerUserID,
			Role:           domain.RoleOwner,
			Available:      true,
			InRotation:     true,
		}); err != nil {
			return err
		}
		return s.pub.Publish(ctx, ev)
	})
	if err != nil {
		return domain.Organization{}, err
	}
	return o, nil
}

// Get returns the business orgID, in a transaction scoped to it.
func (s *Service) Get(ctx context.Context, orgID uuid.UUID) (domain.Organization, error) {
	var o domain.Organization
	err := s.txr.InOrgTx(ctx, orgID, func(ctx context.Context) error {
		var err error
		o, err = s.repo.Get(ctx, orgID)
		return err
	})
	return o, err
}

// UpdateHours replaces the business hours of p's organization. Only an owner
// may do it (organization.owner_only); h must pass Validate.
func (s *Service) UpdateHours(ctx context.Context, p authctx.Principal, h domain.BusinessHours) error {
	if p.Role != string(domain.RoleOwner) {
		return apperr.Forbidden("organization.owner_only", "Solo el dueño del negocio puede cambiar el horario.")
	}
	if err := h.Validate(); err != nil {
		return err
	}
	return s.txr.InOrgTx(ctx, p.OrganizationID, func(ctx context.Context) error {
		return s.repo.UpdateHours(ctx, p.OrganizationID, h)
	})
}

// MembershipsOfUser returns the memberships of userID in every business. It
// needs no organization, so it serves the login.
func (s *Service) MembershipsOfUser(ctx context.Context, userID uuid.UUID) ([]domain.Membership, error) {
	var ms []domain.Membership
	err := s.txr.InTx(ctx, func(ctx context.Context) error {
		var err error
		ms, err = s.repo.MembershipsOfUser(ctx, userID)
		return err
	})
	return ms, err
}
