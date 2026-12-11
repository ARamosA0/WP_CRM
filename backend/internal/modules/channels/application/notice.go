package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/notifications"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// EventDisconnectionNotice asks for the email that tells one owner that
// Meta disconnected the number. One event per owner: a failure with one
// address is retried, or given up, without touching the others. Its payload
// is a DisconnectionNoticeFor.
const EventDisconnectionNotice = "canal.aviso_desconexion"

// DisconnectionNoticeFor is the payload of EventDisconnectionNotice.
type DisconnectionNoticeFor struct {
	UserID uuid.UUID `json:"user_id"`
	domain.ConnectionChanged
}

// Owner is a person who owns a business: the one who reconnects its
// number.
type Owner struct {
	Name  string
	Email string
}

// OwnerDirectory finds the owners of a business.
type OwnerDirectory interface {
	// OwnerIDs returns the users who own org.
	OwnerIDs(ctx context.Context, org uuid.UUID) ([]uuid.UUID, error)
	// Owner returns the name and email of the user id.
	Owner(ctx context.Context, id uuid.UUID) (Owner, error)
}

// NoticeDeps are what DisconnectionNotice needs.
type NoticeDeps struct {
	Owners  OwnerDirectory
	Numbers domain.NumberRepository
	Tx      tx.Runner
	Pub     events.Publisher
	Mailer  notifications.Mailer
	// AppOrigin is the origin of the app, for the link to reconnect.
	AppOrigin string
}

// DisconnectionNotice tells the owners, by email, that Meta disconnected
// their number, and where to reconnect it.
type DisconnectionNotice struct {
	d NoticeDeps
}

// NewDisconnectionNotice returns a DisconnectionNotice over d.
func NewDisconnectionNotice(d NoticeDeps) *DisconnectionNotice {
	d.AppOrigin = strings.TrimRight(d.AppOrigin, "/")
	return &DisconnectionNotice{d: d}
}

// Fanout publishes EventDisconnectionNotice for each owner of org, about
// the disconnection c (domain.EventDisconnected).
func (n *DisconnectionNotice) Fanout(ctx context.Context, org uuid.UUID, c domain.ConnectionChanged) error {
	return n.d.Tx.InOrgTx(ctx, org, func(ctx context.Context) error {
		ids, err := n.d.Owners.OwnerIDs(ctx, org)
		if err != nil {
			return err
		}
		for _, id := range ids {
			ev, err := events.New(EventDisconnectionNotice, org, "aviso:"+org.String()+":"+id.String(),
				DisconnectionNoticeFor{UserID: id, ConnectionChanged: c})
			if err != nil {
				return fmt.Errorf("pedir el aviso de la desconexión: %w", err)
			}
			if err := n.d.Pub.Publish(ctx, ev); err != nil {
				return err
			}
		}
		return nil
	})
}

// Send emails one owner of org about a disconnection, unless the number is
// no longer in that disconnection: an email retried after the number was
// reconnected would send the owner to fix what is already fixed.
func (n *DisconnectionNotice) Send(ctx context.Context, org uuid.UUID, notice DisconnectionNoticeFor) error {
	var current domain.Number
	var ok bool
	if err := n.d.Tx.InOrgTx(ctx, org, func(ctx context.Context) error {
		var err error
		current, ok, err = n.d.Numbers.Get(ctx, org)
		return err
	}); err != nil {
		return err
	}
	if !ok || !sameInstant(current.DisconnectedAt, notice.DisconnectedAt) {
		return nil
	}
	o, err := n.d.Owners.Owner(ctx, notice.UserID)
	if err != nil {
		return err
	}
	body := "Hola " + o.Name + ":\n\n" +
		"Meta desconectó tu número " + notice.DisplayPhoneNumber + " de NIMBRA" + because(notice.Reason) + ". " +
		"Mientras siga desconectado, los mensajes de tus clientes no llegan a NIMBRA.\n\n" +
		"Para reconectarlo, entra a NIMBRA y toca \"Reconectar\":\n\n" +
		n.d.AppOrigin + "/mas/whatsapp\n\n" +
		"Tus clientes y tus chats siguen ahí.\n"
	if err := n.d.Mailer.Send(ctx, o.Email, "Tu WhatsApp se desconectó de NIMBRA", body); err != nil {
		return fmt.Errorf("avisar la desconexión a %s: %w", o.Email, err)
	}
	return nil
}

// sameInstant compares two times of the database, which keeps microseconds.
func sameInstant(a, b time.Time) bool {
	return !a.IsZero() && a.Truncate(time.Microsecond).Equal(b.Truncate(time.Microsecond))
}

// because says why Meta disconnected the number, for the reasons an owner
// can understand; nothing for the others.
func because(reason string) string {
	switch reason {
	case "PRIMARY_INACTIVITY":
		return ", porque WhatsApp Business pasó unos 14 días sin abrirse en tu celular"
	case "CHANGE_NUMBER":
		return ", porque cambiaste de número"
	case "USER_RE_REGISTERED", "ACCOUNT_OFFBOARDED":
		return ", porque WhatsApp Business se registró de nuevo en un celular"
	case "BUSINESS_DOWNGRADE":
		return ", porque el número pasó a WhatsApp normal"
	}
	return ""
}
