// Package infrastructure stores the channels data in PostgreSQL, on the
// transaction carried by the context.
package infrastructure

import (
	"context"
	"fmt"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
)

var _ domain.WebhookInbox = (*PostgresInbox)(nil)

// PostgresInbox implements domain.WebhookInbox on channels_meta_webhooks.
type PostgresInbox struct {
	m *database.TxManager
}

// NewPostgresInbox returns an inbox that runs on the transactions of m.
func NewPostgresInbox(m *database.TxManager) *PostgresInbox {
	return &PostgresInbox{m: m}
}

// Save implements domain.WebhookInbox.
func (i *PostgresInbox) Save(ctx context.Context, body []byte) error {
	if _, err := i.m.Q(ctx).Exec(ctx, `INSERT INTO channels_meta_webhooks (body) VALUES ($1)`, body); err != nil {
		return fmt.Errorf("guardar el webhook de Meta: %w", err)
	}
	return nil
}
