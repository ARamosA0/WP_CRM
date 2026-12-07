package infrastructure

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
)

var (
	_ domain.NumberRepository = (*PostgresNumbers)(nil)
	_ domain.NumberOwners     = (*PostgresNumbers)(nil)
)

// OwnerOf implements domain.NumberOwners through channels_number_owner,
// which RLS does not limit (migration 00009).
func (r *PostgresNumbers) OwnerOf(ctx context.Context, phoneNumberID string) (uuid.UUID, bool, error) {
	var org *uuid.UUID
	if err := r.m.Q(ctx).QueryRow(ctx, `SELECT channels_number_owner($1)`, phoneNumberID).Scan(&org); err != nil {
		return uuid.Nil, false, fmt.Errorf("buscar el negocio del número: %w", err)
	}
	if org == nil {
		return uuid.Nil, false, nil
	}
	return *org, true, nil
}

// Constraints of channels_whatsapp_numbers (migration 00009).
const (
	numbersPkey          = "channels_whatsapp_numbers_pkey"
	numbersPhoneNumberID = "channels_whatsapp_numbers_phone_number_id_key"
)

// PostgresNumbers implements domain.NumberRepository on
// channels_whatsapp_numbers. Row level security scopes it to the business
// of the transaction.
type PostgresNumbers struct {
	m *database.TxManager
}

// NewPostgresNumbers returns a repository that runs on the transactions of
// m.
func NewPostgresNumbers(m *database.TxManager) *PostgresNumbers {
	return &PostgresNumbers{m: m}
}

// Get implements domain.NumberRepository.
func (r *PostgresNumbers) Get(ctx context.Context, org uuid.UUID) (domain.Number, bool, error) {
	n := domain.Number{OrganizationID: org}
	err := r.m.Q(ctx).QueryRow(ctx, `
		SELECT waba_id, phone_number_id, display_phone_number, verified_name, connected_at
		FROM channels_whatsapp_numbers WHERE organization_id = $1`, org).
		Scan(&n.WABAID, &n.PhoneNumberID, &n.DisplayPhoneNumber, &n.VerifiedName, &n.ConnectedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Number{}, false, nil
	}
	if err != nil {
		return domain.Number{}, false, fmt.Errorf("leer el número de WhatsApp: %w", err)
	}
	return n, true, nil
}

// Add implements domain.NumberRepository.
func (r *PostgresNumbers) Add(ctx context.Context, n domain.Number, sealedToken []byte) error {
	_, err := r.m.Q(ctx).Exec(ctx, `
		INSERT INTO channels_whatsapp_numbers
		  (organization_id, waba_id, phone_number_id, display_phone_number, verified_name, access_token, connected_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		n.OrganizationID, n.WABAID, n.PhoneNumberID, n.DisplayPhoneNumber, n.VerifiedName, sealedToken, n.ConnectedAt)
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case numbersPkey:
			return domain.ErrAlreadyConnected
		case numbersPhoneNumberID:
			return domain.ErrNumberTaken
		}
	}
	if err != nil {
		return fmt.Errorf("guardar el número de WhatsApp: %w", err)
	}
	return nil
}
