package workers

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	channelsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	channelsdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/delivery"
	orgsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/organizations/infrastructure"
	usersapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/application"
	usersinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/users/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/notifications"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/tx"
)

// SubscribeNotices subscribes on d the handlers that tell people outside
// the app, through mailer, with links to the app at appOrigin:
//
//	canal.desconectado → channels emails the owners how to reconnect
func SubscribeNotices(d *eventbus.Dispatcher, pool *pgxpool.Pool, mailer notifications.Mailer, appOrigin string) {
	m := database.NewTxManager(pool)
	owners := ownerDirectory{
		txr:   m,
		orgs:  orgsinfra.NewPostgresRepository(m),
		users: usersapp.NewService(usersinfra.NewPostgresRepository(m), m, time.Now),
	}
	notice := channelsapp.NewDisconnectionNotice(owners, mailer, appOrigin)
	d.Subscribe("channels.avisar_desconexion", channelsapp.EventDisconnected, channelsdelivery.HandleDisconnected(notice))
}

// ownerDirectory finds the owners of a business in organizations and
// their names and emails in users.
type ownerDirectory struct {
	txr   tx.Runner
	orgs  *orgsinfra.PostgresRepository
	users *usersapp.Service
}

func (o ownerDirectory) Owners(ctx context.Context, org uuid.UUID) ([]channelsapp.Owner, error) {
	var ids []uuid.UUID
	err := o.txr.InOrgTx(ctx, org, func(ctx context.Context) error {
		var err error
		ids, err = o.orgs.OwnerIDs(ctx, org)
		return err
	})
	if err != nil {
		return nil, err
	}
	owners := make([]channelsapp.Owner, 0, len(ids))
	for _, id := range ids {
		u, err := o.users.GetByID(ctx, id)
		if err != nil {
			return nil, err
		}
		owners = append(owners, channelsapp.Owner{Name: u.Name, Email: u.Email})
	}
	return owners, nil
}
