// Package infrastructure stores the channels data in PostgreSQL, on the
// transaction carried by the context.
package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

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
func (i *PostgresInbox) Save(ctx context.Context, body []byte) (int64, bool, error) {
	var id int64
	err := i.m.Q(ctx).QueryRow(ctx, `
		INSERT INTO channels_meta_webhooks (body) VALUES ($1)
		ON CONFLICT (body_sha256) DO NOTHING
		RETURNING id`, body).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("guardar el webhook de Meta: %w", err)
	}
	return id, true, nil
}

// Load implements domain.WebhookInbox.
func (i *PostgresInbox) Load(ctx context.Context, id int64) ([]byte, error) {
	var body []byte
	if err := i.m.Q(ctx).QueryRow(ctx, `SELECT body FROM channels_meta_webhooks WHERE id = $1`, id).Scan(&body); err != nil {
		return nil, fmt.Errorf("leer el webhook de Meta %d: %w", id, err)
	}
	return body, nil
}
