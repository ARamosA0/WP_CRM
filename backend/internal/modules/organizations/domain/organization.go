// Package domain holds the organizations model: the business (organization)
// with its business type, timezone and business hours, and the memberships
// that give users a role in it.
package domain

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

// BusinessType is the kind of business ("giro") chosen at sign-up.
type BusinessType string

// The accepted business types.
const (
	BusinessTypeZapateria BusinessType = "zapateria"
	BusinessTypeSastreria BusinessType = "sastreria"
	BusinessTypeBodega    BusinessType = "bodega"
	BusinessTypeTienda    BusinessType = "tienda"
	BusinessTypeOtro      BusinessType = "otro"
)

// ParseBusinessType returns the BusinessType named by s, or an
// organization.business_type_invalid error.
func ParseBusinessType(s string) (BusinessType, error) {
	switch bt := BusinessType(s); bt {
	case BusinessTypeZapateria, BusinessTypeSastreria, BusinessTypeBodega, BusinessTypeTienda, BusinessTypeOtro:
		return bt, nil
	}
	return "", apperr.Invalid("organization.business_type_invalid", "El giro del negocio no es válido.")
}

const (
	defaultTimezone = "America/Lima"
	minNameRunes    = 2
	maxNameRunes    = 80
)

// Organization is a business that uses the product.
type Organization struct {
	ID           uuid.UUID
	Name         string
	BusinessType BusinessType
	Timezone     string
	Hours        BusinessHours
	CreatedAt    time.Time
}

// NewOrganization builds a new Organization with the default business hours.
// The name is trimmed and must have 2 to 80 runes (organization.name_invalid).
// An empty tz means America/Lima; a tz that cannot be loaded is
// organization.timezone_invalid.
func NewOrganization(id uuid.UUID, name string, bt BusinessType, tz string, now time.Time) (Organization, error) {
	name = strings.TrimSpace(name)
	if n := utf8.RuneCountInString(name); n < minNameRunes || n > maxNameRunes {
		return Organization{}, apperr.Invalid("organization.name_invalid",
			"El nombre del negocio debe tener entre 2 y 80 caracteres.")
	}
	bt, err := ParseBusinessType(string(bt))
	if err != nil {
		return Organization{}, err
	}
	if tz == "" {
		tz = defaultTimezone
	}
	// "Local" loads, but it is whatever zone the server runs in.
	if _, err := time.LoadLocation(tz); err != nil || tz == "Local" {
		return Organization{}, apperr.Invalid("organization.timezone_invalid", "La zona horaria no es válida.")
	}
	return Organization{
		ID:           id,
		Name:         name,
		BusinessType: bt,
		Timezone:     tz,
		Hours:        DefaultHours(),
		CreatedAt:    now,
	}, nil
}

// Repository stores organizations and their memberships.
type Repository interface {
	Create(ctx context.Context, o Organization) error
	Get(ctx context.Context, id uuid.UUID) (Organization, error)
	UpdateHours(ctx context.Context, id uuid.UUID, h BusinessHours) error
	AddMember(ctx context.Context, m Membership) error
	MembershipsOfUser(ctx context.Context, userID uuid.UUID) ([]Membership, error)
}
