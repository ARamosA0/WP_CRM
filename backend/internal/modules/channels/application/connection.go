package application

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/apperr"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// ConnectionDeps are what ConnectionService needs.
type ConnectionDeps struct {
	Numbers domain.NumberRepository
	Graph   domain.Graph
	Sealer  domain.TokenSealer
	Tx      tx.Runner
	Now     func() time.Time
}

// ConnectionService connects a business's WhatsApp number through
// Embedded Signup and tells whether it has one.
type ConnectionService struct {
	d ConnectionDeps
}

// NewConnectionService returns a ConnectionService over d.
func NewConnectionService(d ConnectionDeps) *ConnectionService {
	return &ConnectionService{d: d}
}

// ConnectInput is what the browser gets from Embedded Signup.
type ConnectInput struct {
	Code          string
	WABAID        string
	PhoneNumberID string
}

// Status returns the number of the caller's business; ok is false when it
// has none.
func (s *ConnectionService) Status(ctx context.Context, p authctx.Principal) (n domain.Number, ok bool, err error) {
	err = s.d.Tx.InOrgTx(ctx, p.OrganizationID, func(ctx context.Context) error {
		n, ok, err = s.d.Numbers.Get(ctx, p.OrganizationID)
		return err
	})
	return n, ok, err
}

// PhoneIdle reports whether the phone of n has gone too long without
// sending a message (domain.PhoneIdleAfter).
func (s *ConnectionService) PhoneIdle(n domain.Number) bool {
	return n.PhoneIdle(s.d.Now())
}

// Connect exchanges the code for the business token, reads the number,
// subscribes the app to its webhooks and keeps the token encrypted. Only
// the owner connects, and a business has one number. A business whose
// number Meta disconnected connects again this way, with that number or
// another one: its clients and chats stay.
func (s *ConnectionService) Connect(ctx context.Context, p authctx.Principal, in ConnectInput) (domain.Number, error) {
	if p.Role != "owner" {
		return domain.Number{}, apperr.Forbidden("channels.owner_only", "Solo el dueño del negocio puede conectar WhatsApp.")
	}
	if strings.TrimSpace(in.Code) == "" || strings.TrimSpace(in.WABAID) == "" {
		return domain.Number{}, apperr.Invalid("channels.invalid_signup", "Faltan datos de la conexión con WhatsApp. Intenta de nuevo.")
	}
	current, reconnecting, err := s.Status(ctx, p)
	if err != nil {
		return domain.Number{}, err
	}
	if reconnecting && !current.Disconnected() {
		return domain.Number{}, errAlreadyConnected()
	}

	token, err := s.d.Graph.ExchangeCode(ctx, in.Code)
	if err != nil {
		return domain.Number{}, metaError(err)
	}
	if strings.TrimSpace(in.PhoneNumberID) == "" {
		if in.PhoneNumberID, err = s.d.Graph.FirstPhoneNumber(ctx, in.WABAID, token); err != nil {
			return domain.Number{}, metaError(err)
		}
	}
	display, name, err := s.d.Graph.PhoneNumber(ctx, in.PhoneNumberID, token)
	if err != nil {
		return domain.Number{}, metaError(err)
	}
	if err := s.d.Graph.SubscribeApp(ctx, in.WABAID, token); err != nil {
		return domain.Number{}, metaError(err)
	}
	sealed, err := s.d.Sealer.Seal([]byte(token), p.OrganizationID)
	if err != nil {
		return domain.Number{}, err
	}

	n := domain.Number{
		OrganizationID:     p.OrganizationID,
		WABAID:             in.WABAID,
		PhoneNumberID:      in.PhoneNumberID,
		DisplayPhoneNumber: display,
		VerifiedName:       name,
		ConnectedAt:        s.d.Now().UTC(),
	}
	err = s.d.Tx.InOrgTx(ctx, p.OrganizationID, func(ctx context.Context) error {
		if reconnecting {
			return s.d.Numbers.Reconnect(ctx, n, sealed, current.ConnectedAt)
		}
		return s.d.Numbers.Add(ctx, n, sealed)
	})
	switch {
	case errors.Is(err, domain.ErrAlreadyConnected):
		return domain.Number{}, errAlreadyConnected()
	case errors.Is(err, domain.ErrNumberTaken):
		return domain.Number{}, apperr.Conflict("channels.number_taken", "Ese número ya está conectado a otro negocio en NIMBRA.")
	case err != nil:
		return domain.Number{}, err
	}
	return n, nil
}

func errAlreadyConnected() error {
	return apperr.Conflict("channels.already_connected", "Tu negocio ya tiene un número de WhatsApp conectado.")
}

// metaError turns a refusal of Meta into an error the owner can act on: the
// code of Embedded Signup expires in minutes, so trying again fixes it.
// Other failures stay internal.
func metaError(err error) error {
	if errors.Is(err, domain.ErrMetaRejected) {
		return apperr.Invalid("channels.connection_failed", "No pudimos conectar tu WhatsApp. Intenta de nuevo.")
	}
	return err
}
