// Package infrastructure stores organizations and memberships in PostgreSQL,
// on the transaction carried by the context.
package infrastructure

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
)

var _ domain.Repository = (*PostgresRepository)(nil)

// PostgresRepository implements domain.Repository on PostgreSQL. Row level
// security scopes every query to the organization of the transaction, so an
// organization outside it is reported as not found.
type PostgresRepository struct {
	m *database.TxManager
}

// NewPostgresRepository returns a repository that runs on the transactions
// of m.
func NewPostgresRepository(m *database.TxManager) *PostgresRepository {
	return &PostgresRepository{m: m}
}

// Create implements domain.Repository.
func (r *PostgresRepository) Create(ctx context.Context, o domain.Organization) error {
	hours, err := encodeHours(o.Hours)
	if err != nil {
		return err
	}
	if _, err := r.m.Q(ctx).Exec(ctx, `
		insert into organizations (id, name, business_type, timezone, hours, created_at)
		values ($1, $2, $3, $4, $5, $6)`,
		o.ID, o.Name, string(o.BusinessType), o.Timezone, hours, o.CreatedAt); err != nil {
		return fmt.Errorf("guardar el negocio %s: %w", o.ID, err)
	}
	return nil
}

// Get implements domain.Repository.
func (r *PostgresRepository) Get(ctx context.Context, id uuid.UUID) (domain.Organization, error) {
	var o domain.Organization
	var bt string
	var hours []byte
	err := r.m.Q(ctx).QueryRow(ctx, `
		select id, name, business_type, timezone, hours, created_at
		from organizations where id = $1`, id).
		Scan(&o.ID, &o.Name, &bt, &o.Timezone, &hours, &o.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Organization{}, errNotFound()
	}
	if err != nil {
		return domain.Organization{}, fmt.Errorf("leer el negocio %s: %w", id, err)
	}
	o.BusinessType = domain.BusinessType(bt)
	if o.Hours, err = decodeHours(hours); err != nil {
		return domain.Organization{}, fmt.Errorf("leer el horario del negocio %s: %w", id, err)
	}
	return o, nil
}

// UpdateHours implements domain.Repository.
func (r *PostgresRepository) UpdateHours(ctx context.Context, id uuid.UUID, h domain.BusinessHours) error {
	hours, err := encodeHours(h)
	if err != nil {
		return err
	}
	tag, err := r.m.Q(ctx).Exec(ctx, `update organizations set hours = $2 where id = $1`, id, hours)
	if err != nil {
		return fmt.Errorf("guardar el horario del negocio %s: %w", id, err)
	}
	if tag.RowsAffected() == 0 {
		return errNotFound()
	}
	return nil
}

// AddMember implements domain.Repository.
func (r *PostgresRepository) AddMember(ctx context.Context, m domain.Membership) error {
	if _, err := r.m.Q(ctx).Exec(ctx, `
		insert into memberships (organization_id, user_id, role, available, in_rotation)
		values ($1, $2, $3, $4, $5)`,
		m.OrganizationID, m.UserID, string(m.Role), m.Available, m.InRotation); err != nil {
		return fmt.Errorf("agregar al usuario %s al negocio %s: %w", m.UserID, m.OrganizationID, err)
	}
	return nil
}

// MembershipsOfUser implements domain.Repository. It works without an
// organization set (at login) through app_user_memberships.
func (r *PostgresRepository) MembershipsOfUser(ctx context.Context, userID uuid.UUID) ([]domain.Membership, error) {
	rows, err := r.m.Q(ctx).Query(ctx,
		`select organization_id, role, available, in_rotation from app_user_memberships($1)`, userID)
	if err != nil {
		return nil, fmt.Errorf("leer los negocios del usuario %s: %w", userID, err)
	}
	ms, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Membership, error) {
		m := domain.Membership{UserID: userID}
		var role string
		err := row.Scan(&m.OrganizationID, &role, &m.Available, &m.InRotation)
		m.Role = domain.Role(role)
		return m, err
	})
	if err != nil {
		return nil, fmt.Errorf("leer los negocios del usuario %s: %w", userID, err)
	}
	return ms, nil
}

// OwnerIDs returns the users who own the business id, the first one
// first. It runs in a transaction scoped to that business: row level
// security limits it to the organization of the transaction.
func (r *PostgresRepository) OwnerIDs(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.m.Q(ctx).Query(ctx,
		`select user_id from memberships where organization_id = $1 and role = 'owner' order by created_at`, id)
	if err != nil {
		return nil, fmt.Errorf("leer los dueños del negocio %s: %w", id, err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("leer los dueños del negocio %s: %w", id, err)
	}
	return ids, nil
}

func errNotFound() error {
	return apperr.NotFound("organization.not_found", "No encontramos el negocio.")
}

// storedInterval is an interval as stored in organizations.hours: minutes
// since midnight, keyed by the lower-case English day name.
type storedInterval struct {
	Open  int `json:"open"`
	Close int `json:"close"`
}

var dayNames = [7]string{"sunday", "monday", "tuesday", "wednesday", "thursday", "friday", "saturday"}

func encodeHours(h domain.BusinessHours) ([]byte, error) {
	out := make(map[string][]storedInterval, len(h))
	for d, ivs := range h {
		if d < time.Sunday || d > time.Saturday {
			return nil, fmt.Errorf("día inválido en el horario: %d", d)
		}
		for _, iv := range ivs {
			out[dayNames[d]] = append(out[dayNames[d]], storedInterval{Open: int(iv.Open), Close: int(iv.Close)})
		}
	}
	return json.Marshal(out)
}

func decodeHours(data []byte) (domain.BusinessHours, error) {
	var in map[string][]storedInterval
	if err := json.Unmarshal(data, &in); err != nil {
		return nil, err
	}
	h := domain.BusinessHours{}
	for d, name := range dayNames {
		for _, iv := range in[name] {
			h[time.Weekday(d)] = append(h[time.Weekday(d)], domain.Interval{Open: domain.Clock(iv.Open), Close: domain.Clock(iv.Close)})
		}
	}
	return h, nil
}
