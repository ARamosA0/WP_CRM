// Package infrastructure stores the conversations in PostgreSQL, on the
// transaction carried by the context.
package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
)

var _ domain.Repository = (*PostgresRepository)(nil)

// PostgresRepository implements domain.Repository on conversations and
// conversation_messages. Row level security scopes it to the business of
// the transaction.
type PostgresRepository struct {
	m *database.TxManager
}

// NewPostgresRepository returns a repository that runs on the transactions
// of m.
func NewPostgresRepository(m *database.TxManager) *PostgresRepository {
	return &PostgresRepository{m: m}
}

// UpsertConversation implements domain.Repository.
func (r *PostgresRepository) UpsertConversation(ctx context.Context, c domain.Conversation) (uuid.UUID, error) {
	// A person who wrote without BSUID has the phone as id. When the BSUID
	// comes with that phone, the conversation takes it; a message with only
	// the phone joins the conversation that already has it.
	switch {
	case c.ContactPhone == "":
	case c.WhatsAppID != c.ContactPhone:
		if _, err := r.m.Q(ctx).Exec(ctx, `
			UPDATE conversations SET whatsapp_id = $3
			WHERE organization_id = $1 AND whatsapp_id = $2
			  AND NOT EXISTS (SELECT 1 FROM conversations WHERE organization_id = $1 AND whatsapp_id = $3)`,
			c.OrganizationID, c.ContactPhone, c.WhatsAppID); err != nil {
			return uuid.Nil, fmt.Errorf("pasar la conversación al BSUID: %w", err)
		}
	default:
		err := r.m.Q(ctx).QueryRow(ctx, `
			SELECT whatsapp_id FROM conversations
			WHERE organization_id = $1 AND contact_phone = $2
			ORDER BY whatsapp_id = $2, created_at LIMIT 1`,
			c.OrganizationID, c.ContactPhone).Scan(&c.WhatsAppID)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, fmt.Errorf("buscar la conversación por teléfono: %w", err)
		}
	}
	var id uuid.UUID
	err := r.m.Q(ctx).QueryRow(ctx, `
		INSERT INTO conversations (id, organization_id, whatsapp_id, contact_phone, contact_name, last_message_at, created_at)
		VALUES ($1, $2, $3, NULLIF($4, ''), $5, $6, $7)
		ON CONFLICT (organization_id, whatsapp_id) DO UPDATE SET
		  contact_phone   = COALESCE(EXCLUDED.contact_phone, conversations.contact_phone),
		  -- An old message delivered late does not bring back an old name.
		  contact_name    = CASE WHEN EXCLUDED.last_message_at >= conversations.last_message_at
		                      THEN COALESCE(NULLIF(EXCLUDED.contact_name, ''), conversations.contact_name)
		                      ELSE COALESCE(NULLIF(conversations.contact_name, ''), EXCLUDED.contact_name) END,
		  last_message_at = GREATEST(EXCLUDED.last_message_at, conversations.last_message_at)
		RETURNING id`,
		c.ID, c.OrganizationID, c.WhatsAppID, c.ContactPhone, c.ContactName, c.LastMessageAt, c.CreatedAt).Scan(&id)
	if err != nil {
		return uuid.Nil, fmt.Errorf("guardar la conversación: %w", err)
	}
	return id, nil
}

// AddMessage implements domain.Repository.
func (r *PostgresRepository) AddMessage(ctx context.Context, m domain.Message) error {
	_, err := r.m.Q(ctx).Exec(ctx, `
		INSERT INTO conversation_messages
		  (id, organization_id, conversation_id, wamid, direction, type, text, sent_at, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		ON CONFLICT (organization_id, wamid) DO NOTHING`,
		m.ID, m.OrganizationID, m.ConversationID, m.WAMID, string(m.Direction), m.Type, m.Text, m.SentAt, m.CreatedAt)
	if err != nil {
		return fmt.Errorf("guardar el mensaje %s: %w", m.WAMID, err)
	}
	return nil
}

// List implements domain.Repository.
func (r *PostgresRepository) List(ctx context.Context) ([]domain.Summary, error) {
	rows, err := r.m.Q(ctx).Query(ctx, `
		SELECT c.id, c.organization_id, c.whatsapp_id, COALESCE(c.contact_phone, ''), c.contact_name,
		       c.last_message_at, c.created_at,
		       m.id, m.wamid, m.direction, m.type, m.text, m.sent_at, m.created_at
		FROM conversations c
		CROSS JOIN LATERAL (
		  SELECT * FROM conversation_messages cm
		  WHERE cm.conversation_id = c.id
		  ORDER BY cm.sent_at DESC, cm.created_at DESC
		  LIMIT 1
		) m
		ORDER BY c.last_message_at DESC, c.id`)
	if err != nil {
		return nil, fmt.Errorf("listar las conversaciones: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Summary, error) {
		var s domain.Summary
		var dir string
		err := row.Scan(&s.ID, &s.OrganizationID, &s.WhatsAppID, &s.ContactPhone, &s.ContactName,
			&s.LastMessageAt, &s.CreatedAt,
			&s.LastMessage.ID, &s.LastMessage.WAMID, &dir, &s.LastMessage.Type, &s.LastMessage.Text,
			&s.LastMessage.SentAt, &s.LastMessage.CreatedAt)
		s.LastMessage.Direction = domain.Direction(dir)
		s.LastMessage.OrganizationID, s.LastMessage.ConversationID = s.OrganizationID, s.ID
		return s, err
	})
}

// Messages implements domain.Repository.
func (r *PostgresRepository) Messages(ctx context.Context, id uuid.UUID) ([]domain.Message, bool, error) {
	q := r.m.Q(ctx)
	var exists bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM conversations WHERE id = $1)`, id).Scan(&exists); err != nil {
		return nil, false, fmt.Errorf("buscar la conversación: %w", err)
	}
	if !exists {
		return nil, false, nil
	}
	rows, err := q.Query(ctx, `
		SELECT id, organization_id, conversation_id, wamid, direction, type, text, sent_at, created_at
		FROM conversation_messages WHERE conversation_id = $1
		ORDER BY sent_at, created_at`, id)
	if err != nil {
		return nil, false, fmt.Errorf("leer los mensajes: %w", err)
	}
	ms, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Message, error) {
		var m domain.Message
		var dir string
		err := row.Scan(&m.ID, &m.OrganizationID, &m.ConversationID, &m.WAMID, &dir, &m.Type, &m.Text, &m.SentAt, &m.CreatedAt)
		m.Direction = domain.Direction(dir)
		return m, err
	})
	if err != nil {
		return nil, false, fmt.Errorf("leer los mensajes: %w", err)
	}
	return ms, true, nil
}
