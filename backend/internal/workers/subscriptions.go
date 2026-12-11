package workers

import (
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	channelsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	channelsdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/delivery"
	channelsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/infrastructure"
	convapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/application"
	convdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/delivery"
	convinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/conversations/infrastructure"
	leadsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/leads/application"
	leadsdelivery "github.com/ARamosA0/WP_CRM/backend/internal/modules/leads/delivery"
	leadsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/leads/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/messages"
)

// Subscribe subscribes the modules' event handlers on d, over the database
// of pool:
//
//	webhook.meta_recibido  → channels turns it into the messages of each business
//	canal.estado_informado → channels disconnects or reconnects the number
//	canal.actividad_celular → channels keeps when the phone last sent a message
//	mensaje.recibido      → leads makes the person a client
//	mensaje.recibido      → conversations keeps the message for Chats
func Subscribe(d *eventbus.Dispatcher, pool *pgxpool.Pool, logger *slog.Logger) {
	m := database.NewTxManager(pool)
	pub := eventbus.NewPublisher(m)

	numbers := channelsinfra.NewPostgresNumbers(m)
	processor := channelsapp.NewProcessor(channelsinfra.NewPostgresInbox(m), numbers, m, pub, time.Now, logger)
	d.Subscribe("channels.procesar_webhook_meta", channelsapp.EventMetaWebhookReceived,
		channelsdelivery.HandleMetaWebhookReceived(processor))
	state := channelsapp.NewStateService(numbers, m)
	d.Subscribe("channels.aplicar_estado", channelsapp.EventStateReported, channelsdelivery.HandleStateReported(state))
	d.Subscribe("channels.registrar_actividad", channelsapp.EventPhoneActivity, channelsdelivery.HandlePhoneActivity(state))

	leads := leadsapp.NewService(leadsinfra.NewPostgresClients(m), m, time.Now)
	d.Subscribe("leads.registrar_cliente", messages.EventReceived, leadsdelivery.HandleMessageReceived(leads))

	conversations := convapp.NewService(convinfra.NewPostgresRepository(m), m, time.Now)
	d.Subscribe("conversations.guardar_mensaje", messages.EventReceived, convdelivery.HandleMessageReceived(conversations))
}
