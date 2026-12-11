package infrastructure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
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

// OwnersOfAccount implements domain.NumberOwners through
// channels_account_owners, which RLS does not limit (migration 00014).
func (r *PostgresNumbers) OwnersOfAccount(ctx context.Context, wabaID string) ([]uuid.UUID, error) {
	rows, err := r.m.Q(ctx).Query(ctx, `SELECT channels_account_owners($1)`, wabaID)
	if err != nil {
		return nil, fmt.Errorf("buscar los negocios de la cuenta: %w", err)
	}
	orgs, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, fmt.Errorf("buscar los negocios de la cuenta: %w", err)
	}
	return orgs, nil
}

// Constraints of channels_whatsapp_numbers (migration 00009).
const (
	numbersPkey          = "channels_whatsapp_numbers_pkey"
	numbersPhoneNumberID = "channels_whatsapp_numbers_phone_number_id_key"
)

// PostgresNumbers implements domain.NumberRepository on
// channels_whatsapp_numbers. Row level security scopes it to the business
// of the transaction. It announces the changes of the connection in the
// outbox of the same transaction.
type PostgresNumbers struct {
	m   *database.TxManager
	pub *eventbus.Publisher
}

// NewPostgresNumbers returns a repository that runs on the transactions of
// m.
func NewPostgresNumbers(m *database.TxManager) *PostgresNumbers {
	return &PostgresNumbers{m: m, pub: eventbus.NewPublisher(m)}
}

// Get implements domain.NumberRepository.
func (r *PostgresNumbers) Get(ctx context.Context, org uuid.UUID) (domain.Number, bool, error) {
	n, err := scanNumber(r.m.Q(ctx).QueryRow(ctx, `
		SELECT `+numberColumns+` FROM channels_whatsapp_numbers WHERE organization_id = $1`, org))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Number{}, false, nil
	}
	if err != nil {
		return domain.Number{}, false, fmt.Errorf("leer el número de WhatsApp: %w", err)
	}
	return n, true, nil
}

// numberColumns are the columns scanNumber reads, in its order.
const numberColumns = `organization_id, waba_id, phone_number_id, display_phone_number, verified_name, connected_at,
	disconnected_at, coalesce(disconnect_reason, ''), reconnected_at, last_echo_at`

func scanNumber(row pgx.Row) (domain.Number, error) {
	var n domain.Number
	var disconnectedAt, reconnectedAt, lastEchoAt *time.Time
	err := row.Scan(&n.OrganizationID, &n.WABAID, &n.PhoneNumberID, &n.DisplayPhoneNumber, &n.VerifiedName, &n.ConnectedAt,
		&disconnectedAt, &n.DisconnectReason, &reconnectedAt, &lastEchoAt)
	for _, t := range []struct {
		from *time.Time
		to   *time.Time
	}{{disconnectedAt, &n.DisconnectedAt}, {reconnectedAt, &n.ReconnectedAt}, {lastEchoAt, &n.LastEchoAt}} {
		if t.from != nil {
			*t.to = *t.from
		}
	}
	return n, err
}

// Add implements domain.NumberRepository. A report of Meta older than the
// connection is about an earlier one: state_reported_at keeps it out.
func (r *PostgresNumbers) Add(ctx context.Context, n domain.Number, sealedToken []byte) error {
	_, err := r.m.Q(ctx).Exec(ctx, `
		INSERT INTO channels_whatsapp_numbers
		  (organization_id, waba_id, phone_number_id, display_phone_number, verified_name, access_token, connected_at,
		   state_reported_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)`,
		n.OrganizationID, n.WABAID, n.PhoneNumberID, n.DisplayPhoneNumber, n.VerifiedName, sealedToken, n.ConnectedAt)
	return numberWriteError(err, "guardar el número de WhatsApp")
}

// Reconnect implements domain.NumberRepository.
func (r *PostgresNumbers) Reconnect(ctx context.Context, n domain.Number, sealedToken []byte, connectedAt time.Time) error {
	var wasDisconnected bool
	err := r.m.Q(ctx).QueryRow(ctx, `
		WITH old AS (
		  SELECT organization_id, disconnected_at IS NOT NULL AS was_disconnected
		  FROM channels_whatsapp_numbers WHERE organization_id = $1 FOR UPDATE
		)
		UPDATE channels_whatsapp_numbers n SET
		  waba_id = $2, phone_number_id = $3, display_phone_number = $4, verified_name = $5, access_token = $6,
		  connected_at = $7, state_reported_at = $7, disconnected_at = NULL, disconnect_reason = NULL
		FROM old
		WHERE n.organization_id = old.organization_id AND n.connected_at = $8
		RETURNING old.was_disconnected`,
		n.OrganizationID, n.WABAID, n.PhoneNumberID, n.DisplayPhoneNumber, n.VerifiedName, sealedToken, n.ConnectedAt,
		connectedAt).Scan(&wasDisconnected)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrAlreadyConnected
	}
	if err := numberWriteError(err, "reconectar el número de WhatsApp"); err != nil {
		return err
	}
	if !wasDisconnected {
		return nil
	}
	return r.announce(ctx, n.OrganizationID, domain.EventConnected, domain.ConnectionChanged{DisplayPhoneNumber: n.DisplayPhoneNumber})
}

// ApplyReport implements domain.NumberRepository. A number already
// disconnected keeps the time and reason of its first disconnection.
func (r *PostgresNumbers) ApplyReport(ctx context.Context, org uuid.UUID, rep domain.StateReport) error {
	var wasDisconnected bool
	var changed domain.ConnectionChanged
	var disconnectedAt *time.Time
	err := r.m.Q(ctx).QueryRow(ctx, `
		WITH old AS (
		  SELECT organization_id, disconnected_at IS NOT NULL AS was_disconnected
		  FROM channels_whatsapp_numbers WHERE organization_id = $1 FOR UPDATE
		)
		UPDATE channels_whatsapp_numbers n SET
		  disconnected_at   = CASE WHEN $2 THEN NULL ELSE coalesce(n.disconnected_at, $4) END,
		  disconnect_reason = CASE WHEN $2 THEN NULL ELSE coalesce(n.disconnect_reason, $3) END,
		  reconnected_at    = CASE WHEN $2 AND old.was_disconnected THEN $4 ELSE n.reconnected_at END,
		  state_reported_at = greatest(n.state_reported_at, $4)
		FROM old
		WHERE n.organization_id = old.organization_id
		  AND (n.state_reported_at IS NULL
		       OR date_trunc('second', n.state_reported_at) < date_trunc('second', $4::timestamptz)
		       OR (date_trunc('second', n.state_reported_at) = date_trunc('second', $4::timestamptz) AND NOT $2))
		RETURNING old.was_disconnected, n.display_phone_number, coalesce(n.disconnect_reason, ''), n.disconnected_at`,
		org, rep.Connected, rep.Reason, rep.At).Scan(&wasDisconnected, &changed.DisplayPhoneNumber, &changed.Reason, &disconnectedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("aplicar el estado de la conexión: %w", err)
	}
	isDisconnected := disconnectedAt != nil
	if wasDisconnected == isDisconnected {
		return nil
	}
	eventType := domain.EventConnected
	if isDisconnected {
		eventType = domain.EventDisconnected
		changed.DisconnectedAt = *disconnectedAt
	}
	return r.announce(ctx, org, eventType, changed)
}

// announce publishes eventType about org's connection, in the transaction
// of ctx. The partition key keeps the events of one business in order.
func (r *PostgresNumbers) announce(ctx context.Context, org uuid.UUID, eventType string, c domain.ConnectionChanged) error {
	ev, err := events.New(eventType, org, "canal:"+org.String(), c)
	if err != nil {
		return fmt.Errorf("anunciar el cambio de la conexión: %w", err)
	}
	return r.pub.Publish(ctx, ev)
}

// RecordEcho implements domain.NumberRepository.
func (r *PostgresNumbers) RecordEcho(ctx context.Context, org uuid.UUID, at time.Time) error {
	if _, err := r.m.Q(ctx).Exec(ctx, `
		UPDATE channels_whatsapp_numbers SET last_echo_at = greatest(last_echo_at, $2)
		WHERE organization_id = $1`, org, at); err != nil {
		return fmt.Errorf("guardar el eco del celular: %w", err)
	}
	return nil
}

// numberWriteError turns the unique violations of channels_whatsapp_numbers
// into the errors of the domain.
func numberWriteError(err error, what string) error {
	if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && pgErr.Code == "23505" {
		switch pgErr.ConstraintName {
		case numbersPkey:
			return domain.ErrAlreadyConnected
		case numbersPhoneNumberID:
			return domain.ErrNumberTaken
		}
	}
	if err != nil {
		return fmt.Errorf("%s: %w", what, err)
	}
	return nil
}
