package workers_test

import (
	"encoding/json"
	"log/slog"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	channelsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	channelsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/workers"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// Story 2, criterion 3: a message someone writes to a connected number
// reaches the business's Chats once, and the person becomes a client. The
// tests drive the real path: the receptor's use case stores the webhook,
// and the workers' handlers, subscribed by workers.Subscribe, process it.

// pipeline is a database with the receptor's use case and the workers'
// dispatcher.
type pipeline struct {
	t  *testing.T
	db *testkit.DB
	rx *channelsapp.Service
	d  *eventbus.Dispatcher
}

func newPipeline(t *testing.T) *pipeline {
	t.Helper()
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	logger := slog.New(slog.DiscardHandler)
	d := eventbus.NewDispatcher(db.App, eventbus.Options{Logger: logger, Backoff: func(int) time.Duration { return 0 }})
	workers.Subscribe(d, db.App, logger)
	return &pipeline{
		t:  t,
		db: db,
		rx: channelsapp.NewService(channelsinfra.NewPostgresInbox(m), m, eventbus.NewPublisher(m)),
		d:  d,
	}
}

// receive hands body to the receptor's use case, as a signed POST does,
// and runs the workers until nothing is left to do.
func (p *pipeline) receive(body []byte) {
	p.t.Helper()
	if err := p.rx.ReceiveMetaWebhook(p.t.Context(), body); err != nil {
		p.t.Fatalf("ReceiveMetaWebhook: %v", err)
	}
	for range 20 {
		fanned, err := p.d.FanOut(p.t.Context())
		if err != nil {
			p.t.Fatalf("FanOut: %v", err)
		}
		processed, err := p.d.ProcessBatch(p.t.Context())
		if err != nil {
			p.t.Fatalf("ProcessBatch: %v", err)
		}
		if fanned == 0 && processed == 0 {
			return
		}
	}
	p.t.Fatal("los workers no terminaron en 20 vueltas")
}

// business creates a business, connected to phoneNumberID when it is not
// empty, and returns its id.
func (p *pipeline) business(name, phoneNumberID string) uuid.UUID {
	p.t.Helper()
	id := uuid.New()
	ctx := p.t.Context()
	if _, err := p.db.Owner.Exec(ctx, `
		INSERT INTO organizations (id, name, business_type, timezone, hours, created_at)
		VALUES ($1, $2, 'zapateria', 'America/Lima', '{}', now())`, id, name); err != nil {
		p.t.Fatalf("crear el negocio: %v", err)
	}
	if phoneNumberID != "" {
		if _, err := p.db.Owner.Exec(ctx, `
			INSERT INTO channels_whatsapp_numbers
			  (organization_id, waba_id, phone_number_id, display_phone_number, verified_name, access_token, connected_at)
			VALUES ($1, 'waba-'||$2, $2, '+51 987 654 321', $3, '\x00', now())`, id, phoneNumberID, name); err != nil {
			p.t.Fatalf("conectar el número: %v", err)
		}
	}
	return id
}

// person is who writes: phone is empty when WhatsApp does not share it.
type person struct {
	bsuid, phone, name string
}

var rosa = person{bsuid: "PE.13491208655302741918", phone: "51911222333", name: "Rosa Quispe"}

// message is one message of a webhook, as Meta's Cloud API sends it.
type message struct {
	wamid   string
	at      time.Time
	typ     string
	content map[string]any // the object under the type key
}

func text(wamid, body string) message {
	return message{wamid: wamid, at: time.Unix(1765112400, 0), typ: "text", content: map[string]any{"body": body}}
}

// webhook builds the body Meta sends for messages from p to phoneNumberID.
func webhook(t *testing.T, phoneNumberID string, p person, msgs ...message) []byte {
	t.Helper()
	contact := map[string]any{"profile": map[string]any{"name": p.name}, "user_id": p.bsuid}
	if p.phone != "" {
		contact["wa_id"] = p.phone
	}
	var ms []map[string]any
	for _, m := range msgs {
		msg := map[string]any{
			"from_user_id": p.bsuid,
			"id":           m.wamid,
			"timestamp":    strconv.FormatInt(m.at.Unix(), 10), // seconds in a string, like Meta
			"type":         m.typ,
			m.typ:          m.content,
		}
		if p.phone != "" {
			msg["from"] = p.phone
		}
		ms = append(ms, msg)
	}
	body, err := json.Marshal(map[string]any{
		"object": "whatsapp_business_account",
		"entry": []any{map[string]any{
			"id": "waba-" + phoneNumberID,
			"changes": []any{map[string]any{
				"field": "messages",
				"value": map[string]any{
					"messaging_product": "whatsapp",
					"metadata":          map[string]any{"display_phone_number": "51987654321", "phone_number_id": phoneNumberID},
					"contacts":          []any{contact},
					"messages":          ms,
				},
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

type storedMessage struct {
	Org       uuid.UUID
	Direction string
	Type      string
	Text      string
	SentAt    time.Time
}

func (p *pipeline) messages() []storedMessage {
	p.t.Helper()
	rows, err := p.db.Owner.Query(p.t.Context(), `
		SELECT organization_id, direction, type, text, sent_at FROM conversation_messages ORDER BY sent_at, wamid`)
	if err != nil {
		p.t.Fatalf("leer los mensajes: %v", err)
	}
	ms, err := pgx.CollectRows(rows, pgx.RowToStructByPos[storedMessage])
	if err != nil {
		p.t.Fatalf("leer los mensajes: %v", err)
	}
	return ms
}

type storedClient struct {
	Org         uuid.UUID
	WhatsAppID  string
	Phone       *string
	ProfileName string
}

func (p *pipeline) clients() []storedClient {
	p.t.Helper()
	rows, err := p.db.Owner.Query(p.t.Context(), `
		SELECT organization_id, whatsapp_id, phone, profile_name FROM leads_clients ORDER BY created_at`)
	if err != nil {
		p.t.Fatalf("leer los clientes: %v", err)
	}
	cs, err := pgx.CollectRows(rows, pgx.RowToStructByPos[storedClient])
	if err != nil {
		p.t.Fatalf("leer los clientes: %v", err)
	}
	return cs
}

func (p *pipeline) count(sql string) int {
	p.t.Helper()
	var n int
	if err := p.db.Owner.QueryRow(p.t.Context(), sql).Scan(&n); err != nil {
		p.t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func TestMessages_ATextToAConnectedNumberLandsInThatBusinessConversation(t *testing.T) {
	p := newPipeline(t)
	lupita := p.business("Zapatería Lupita", "pn-lupita")
	p.business("Bodega Don Pepe", "pn-pepe")

	p.receive(webhook(t, "pn-lupita", rosa, text("wamid.1", "Hola, ¿tienen zapatillas talla 38?")))

	got := p.messages()
	want := []storedMessage{{Org: lupita, Direction: "in", Type: "text", Text: "Hola, ¿tienen zapatillas talla 38?", SentAt: time.Unix(1765112400, 0).UTC()}}
	if len(got) != 1 || got[0].Org != want[0].Org || got[0].Direction != want[0].Direction || got[0].Type != want[0].Type ||
		got[0].Text != want[0].Text || !got[0].SentAt.Equal(want[0].SentAt) {
		t.Fatalf("mensajes = %+v, want %+v", got, want)
	}
	if n := p.count(`SELECT count(*) FROM conversations`); n != 1 {
		t.Fatalf("conversaciones = %d, want 1", n)
	}
}

func TestMessages_WhoWritesFirstBecomesAClientWithPhoneAndProfileName(t *testing.T) {
	p := newPipeline(t)
	lupita := p.business("Zapatería Lupita", "pn-lupita")

	p.receive(webhook(t, "pn-lupita", rosa, text("wamid.1", "Hola")))

	got := p.clients()
	if len(got) != 1 {
		t.Fatalf("clientes = %+v, want 1", got)
	}
	c := got[0]
	if c.Org != lupita || c.WhatsAppID != rosa.bsuid || c.Phone == nil || *c.Phone != "51911222333" || c.ProfileName != "Rosa Quispe" {
		t.Fatalf("cliente = %+v (phone %v), want Rosa Quispe of Lupita with phone 51911222333", c, c.Phone)
	}
}

func TestMessages_ASecondMessageFromTheSamePersonAddsNoClientNorConversation(t *testing.T) {
	p := newPipeline(t)
	p.business("Zapatería Lupita", "pn-lupita")

	p.receive(webhook(t, "pn-lupita", rosa, text("wamid.1", "Hola")))
	later := text("wamid.2", "¿Hacen envíos a Comas?")
	later.at = later.at.Add(time.Minute)
	p.receive(webhook(t, "pn-lupita", rosa, later))

	if n := p.count(`SELECT count(*) FROM leads_clients`); n != 1 {
		t.Fatalf("clientes = %d, want 1", n)
	}
	if n := p.count(`SELECT count(*) FROM conversations`); n != 1 {
		t.Fatalf("conversaciones = %d, want 1", n)
	}
	if n := p.count(`SELECT count(*) FROM conversation_messages`); n != 2 {
		t.Fatalf("mensajes = %d, want 2", n)
	}
}

// Meta may deliver the same message (same wamid) in two different
// notifications; Chats shows it once.
func TestMessages_TheSameMessageDeliveredTwiceIsKeptOnce(t *testing.T) {
	p := newPipeline(t)
	p.business("Zapatería Lupita", "pn-lupita")

	hola := text("wamid.1", "Hola")
	p.receive(webhook(t, "pn-lupita", rosa, hola))
	// Another notification carrying the same message and a new one.
	otro := text("wamid.2", "¿Siguen abiertos?")
	otro.at = otro.at.Add(time.Minute)
	p.receive(webhook(t, "pn-lupita", rosa, hola, otro))

	if n := p.count(`SELECT count(*) FROM conversation_messages`); n != 2 {
		t.Fatalf("mensajes = %d, want 2 (wamid.1 once and wamid.2)", n)
	}
}

// Since 2026 WhatsApp may hide the phone and send only the business-scoped
// user id (BSUID): the message still arrives and the client has no phone.
func TestMessages_AMessageWithoutPhoneStillArrivesAndCreatesTheClient(t *testing.T) {
	p := newPipeline(t)
	lupita := p.business("Zapatería Lupita", "pn-lupita")
	sinTelefono := person{bsuid: "PE.99900011122233344455", name: "Mario"}

	p.receive(webhook(t, "pn-lupita", sinTelefono, text("wamid.1", "Buenas")))

	if ms := p.messages(); len(ms) != 1 || ms[0].Org != lupita || ms[0].Text != "Buenas" {
		t.Fatalf("mensajes = %+v, want Buenas in Lupita", ms)
	}
	cs := p.clients()
	if len(cs) != 1 || cs[0].WhatsAppID != sinTelefono.bsuid || cs[0].Phone != nil || cs[0].ProfileName != "Mario" {
		t.Fatalf("clientes = %+v, want Mario without phone", cs)
	}
}

// A message that is not text says what it is; a photo keeps its caption.
func TestMessages_APhotoIsKeptAsAPhotoWithItsCaption(t *testing.T) {
	p := newPipeline(t)
	p.business("Zapatería Lupita", "pn-lupita")
	foto := message{wamid: "wamid.foto", at: time.Unix(1765112400, 0), typ: "image",
		content: map[string]any{"id": "media-1", "mime_type": "image/jpeg", "caption": "¿Lo tienen en negro?"}}

	p.receive(webhook(t, "pn-lupita", rosa, foto))

	if ms := p.messages(); len(ms) != 1 || ms[0].Type != "image" || ms[0].Text != "¿Lo tienen en negro?" {
		t.Fatalf("mensajes = %+v, want one image with its caption", ms)
	}
}

// A notification about a number no business connected (one disconnected,
// or a test of Meta) is dropped: nothing is stored and it is not retried.
func TestMessages_ANotificationForANumberNotConnectedIsDroppedWithoutRetries(t *testing.T) {
	p := newPipeline(t)
	p.business("Zapatería Lupita", "pn-lupita")

	p.receive(webhook(t, "pn-de-nadie", rosa, text("wamid.1", "Hola")))

	if n := p.count(`SELECT count(*) FROM conversation_messages`); n != 0 {
		t.Fatalf("mensajes = %d, want 0", n)
	}
	if n := p.count(`SELECT count(*) FROM leads_clients`); n != 0 {
		t.Fatalf("clientes = %d, want 0", n)
	}
	if n := p.count(`SELECT count(*) FROM event_deliveries WHERE status <> 'done'`); n != 0 {
		t.Fatalf("entregas sin terminar = %d, want 0: the notification must not be retried", n)
	}
}
