// Package infrastructure implements the billing ports on PostgreSQL.
package infrastructure

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/billing/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
)

// PostgresCatalog implements domain.Catalog on billing_plans.
type PostgresCatalog struct {
	m *database.TxManager
}

// NewPostgresCatalog returns a catalog that reads through m.
func NewPostgresCatalog(m *database.TxManager) *PostgresCatalog {
	return &PostgresCatalog{m: m}
}

// Plans implements domain.Catalog.
func (c *PostgresCatalog) Plans(ctx context.Context) ([]domain.Plan, error) {
	rows, err := c.m.Q(ctx).Query(ctx, `
		SELECT code, name, monthly_price, included_users, extra_user_price, adds
		FROM billing_plans ORDER BY position`)
	if err != nil {
		return nil, fmt.Errorf("leer los planes: %w", err)
	}
	plans, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Plan, error) {
		var p domain.Plan
		err := row.Scan(&p.Code, &p.Name, &p.MonthlyPrice, &p.IncludedUsers, &p.ExtraUserPrice, &p.Adds)
		return p, err
	})
	if err != nil {
		return nil, fmt.Errorf("leer los planes: %w", err)
	}
	return plans, nil
}
