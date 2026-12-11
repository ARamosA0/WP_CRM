package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/notifications"
)

// Owner is a person who owns a business: the one who reconnects its
// number.
type Owner struct {
	Name  string
	Email string
}

// OwnerDirectory finds the owners of a business.
type OwnerDirectory interface {
	Owners(ctx context.Context, org uuid.UUID) ([]Owner, error)
}

// DisconnectionNotice tells the owners, by email, that Meta disconnected
// their number (EventDisconnected), and where to reconnect it.
type DisconnectionNotice struct {
	owners OwnerDirectory
	mailer notifications.Mailer
	// appOrigin is the origin of the app, for the link to reconnect.
	appOrigin string
}

// NewDisconnectionNotice returns a DisconnectionNotice that links to the
// app at appOrigin.
func NewDisconnectionNotice(owners OwnerDirectory, mailer notifications.Mailer, appOrigin string) *DisconnectionNotice {
	return &DisconnectionNotice{owners: owners, mailer: mailer, appOrigin: strings.TrimRight(appOrigin, "/")}
}

// Send emails each owner of org about the disconnection c.
func (d *DisconnectionNotice) Send(ctx context.Context, org uuid.UUID, c ConnectionChanged) error {
	owners, err := d.owners.Owners(ctx, org)
	if err != nil {
		return err
	}
	for _, o := range owners {
		body := "Hola " + o.Name + ":\n\n" +
			"Meta desconectó tu número " + c.DisplayPhoneNumber + " de NIMBRA" + because(c.Reason) + ". " +
			"Mientras siga desconectado, los mensajes de tus clientes no llegan a NIMBRA.\n\n" +
			"Para reconectarlo, entra a NIMBRA y toca \"Reconectar\":\n\n" +
			d.appOrigin + "/mas/whatsapp\n\n" +
			"Tus clientes y tus chats siguen ahí.\n"
		if err := d.mailer.Send(ctx, o.Email, "Tu WhatsApp se desconectó de NIMBRA", body); err != nil {
			return fmt.Errorf("avisar la desconexión a %s: %w", o.Email, err)
		}
	}
	return nil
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
