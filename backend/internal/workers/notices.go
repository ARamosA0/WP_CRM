package workers

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	channelsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	channelsdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/delivery"
	channelsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/infrastructure"
	orgsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/infrastructure"
	usersapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/application"
	usersinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/notifications"
)

// SubscribeNotices subscribes on d the handlers that tell people outside
// the app, through mailer, with links to the app at appOrigin:
//
//	canal.desconectado      → channels asks for one email to each owner
//	canal.aviso_desconexion → channels emails that owner how to reconnect
func SubscribeNotices(d *eventbus.Dispatcher, pool *pgxpool.Pool, mailer notifications.Mailer, appOrigin string) {
	m := database.NewTxManager(pool)
	notice := channelsapp.NewDisconnectionNotice(channelsapp.NoticeDeps{
		Owners: ownerDirectory{
			orgs:  orgsinfra.NewPostgresRepository(m),
			users: usersapp.NewService(usersinfra.NewPostgresRepository(m), m, time.Now),
		},
		Numbers:   channelsinfra.NewPostgresNumbers(m),
		Tx:        m,
		Pub:       eventbus.NewPublisher(m),
		Mailer:    mailer,
		AppOrigin: appOrigin,
	})
	d.Subscribe("channels.pedir_avisos_desconexion", channelsapp.EventDisconnected, channelsdelivery.HandleDisconnected(notice))
	d.Subscribe("channels.avisar_desconexion", channelsapp.EventDisconnectionNotice,
		channelsdelivery.HandleDisconnectionNotice(notice))
}

// ownerDirectory finds the owners of a business in organizations and
// their names and emails in users.
type ownerDirectory struct {
	orgs  *orgsinfra.PostgresRepository
	users *usersapp.Service
}

// OwnerIDs runs in the transaction of the business that channels opens.
func (o ownerDirectory) OwnerIDs(ctx context.Context, org uuid.UUID) ([]uuid.UUID, error) {
	return o.orgs.OwnerIDs(ctx, org)
}

func (o ownerDirectory) Owner(ctx context.Context, id uuid.UUID) (channelsapp.Owner, error) {
	u, err := o.users.GetByID(ctx, id)
	if err != nil {
		return channelsapp.Owner{}, err
	}
	return channelsapp.Owner{Name: u.Name, Email: u.Email}, nil
}
