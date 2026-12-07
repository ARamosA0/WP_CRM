// Package infrastructure stores the leads data in PostgreSQL, on the
// transaction carried by the context.
package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/leads/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
)

var _ domain.ClientRepository = (*PostgresClients)(nil)

// PostgresClients implements domain.ClientRepository on leads_clients.
type PostgresClients struct {
	m *database.TxManager
}

// NewPostgresClients returns a repository that runs on the transactions of
// m.
func NewPostgresClients(m *database.TxManager) *PostgresClients {
	return &PostgresClients{m: m}
}

// Upsert implements domain.ClientRepository.
func (r *PostgresClients) Upsert(ctx context.Context, c domain.Client) error {
	// A person who wrote without BSUID has the phone as id. When the BSUID
	// comes with that phone, the client takes it; a message with only the
	// phone joins the client that already has it.
	switch {
	case c.Phone == "":
	case c.WhatsAppID != c.Phone:
		if _, err := r.m.Q(ctx).Exec(ctx, `
			UPDATE leads_clients SET whatsapp_id = $3
			WHERE organization_id = $1 AND whatsapp_id = $2
			  AND NOT EXISTS (SELECT 1 FROM leads_clients WHERE organization_id = $1 AND whatsapp_id = $3)`,
			c.OrganizationID, c.Phone, c.WhatsAppID); err != nil {
			return fmt.Errorf("pasar el cliente al BSUID: %w", err)
		}
	default:
		err := r.m.Q(ctx).QueryRow(ctx, `
			SELECT whatsapp_id FROM leads_clients
			WHERE organization_id = $1 AND phone = $2
			ORDER BY whatsapp_id = $2, created_at LIMIT 1`,
			c.OrganizationID, c.Phone).Scan(&c.WhatsAppID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return fmt.Errorf("buscar el cliente por teléfono: %w", err)
		}
	}
	_, err := r.m.Q(ctx).Exec(ctx, `
		INSERT INTO leads_clients (id, organization_id, whatsapp_id, phone, profile_name, last_contact_at, created_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7)
		ON CONFLICT (organization_id, whatsapp_id) DO UPDATE SET
		  phone           = COALESCE(EXCLUDED.phone, leads_clients.phone),
		  profile_name    = CASE WHEN leads_clients.last_contact_at IS NULL
		                           OR EXCLUDED.last_contact_at >= leads_clients.last_contact_at
		                      THEN COALESCE(NULLIF(EXCLUDED.profile_name, ''), leads_clients.profile_name)
		                      ELSE COALESCE(NULLIF(leads_clients.profile_name, ''), EXCLUDED.profile_name) END,
		  last_contact_at = GREATEST(EXCLUDED.last_contact_at, leads_clients.last_contact_at)`,
		c.ID, c.OrganizationID, c.WhatsAppID, c.Phone, c.ProfileName, c.LastContactAt, c.CreatedAt)
	if err != nil {
		return fmt.Errorf("guardar el cliente: %w", err)
	}
	return nil
}
