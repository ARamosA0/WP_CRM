package workers_test

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/workers"
)

// Story 7: Meta tells, through its webhooks, when it disconnects a number
// (account_update) and when the owner writes from the phone
// (smb_message_echoes). Every identifier of this file starts with cn so it
// cannot clash with the other files of the package.

// cnAccountUpdate is the account_update notification of Meta: entryID is
// the id of the entry (the WhatsApp Business Account in the examples of
// ACCOUNT_OFFBOARDED), at its time and value what Meta reports.
func cnAccountUpdate(t *testing.T, entryID string, at time.Time, value map[string]any) []byte {
	t.Helper()
	body, err := json.Marshal(map[string]any{
		"object": "whatsapp_business_account",
		"entry": []any{map[string]any{
			"id":      entryID,
			"time":    at.Unix(),
			"changes": []any{map[string]any{"field": "account_update", "value": value}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

// cnPartnerRemoved is the account_update of a WhatsApp Business app that
// stopped sharing its account with NIMBRA, for reason.
func cnPartnerRemoved(wabaID, reason string) map[string]any {
	return map[string]any{
		"event":              "PARTNER_REMOVED",
		"waba_info":          map[string]any{"waba_id": wabaID, "owner_business_id": "negocio-en-meta"},
		"disconnection_info": map[string]any{"reason": reason, "initiated_by": "SYSTEM"},
	}
}

// cnEchoes is the smb_message_echoes notification of messages the business
// sent from the phone, one per time in ats, with the timestamp as Meta
// writes it (seconds in a string).
func cnEchoes(t *testing.T, phoneNumberID string, ats ...time.Time) []byte {
	t.Helper()
	var echoes []any
	for i, at := range ats {
		echoes = append(echoes, map[string]any{
			"from":       "51987654321",
			"to":         "51911222333",
			"to_user_id": "PE.13491208655302741918",
			"id":         "wamid.eco." + strconv.Itoa(i) + "." + strconv.FormatInt(at.UnixNano(), 10),
			"timestamp":  strconv.FormatInt(at.Unix(), 10),
			"type":       "text",
			"text":       map[string]any{"body": "Sí, tenemos talla 38."},
		})
	}
	body, err := json.Marshal(map[string]any{
		"object": "whatsapp_business_account",
		"entry": []any{map[string]any{
			"id": "waba-" + phoneNumberID,
			"changes": []any{map[string]any{
				"field": "smb_message_echoes",
				"value": map[string]any{
					"messaging_product": "whatsapp",
					"metadata":          map[string]any{"display_phone_number": "51987654321", "phone_number_id": phoneNumberID},
					"contacts":          []any{map[string]any{"wa_id": "51911222333", "user_id": "PE.13491208655302741918"}},
					"message_echoes":    echoes,
				},
			}},
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return body
}

type cnConnection struct {
	DisconnectedAt *time.Time
	Reason         *string
	LastEchoAt     *time.Time
}

// connection reads what NIMBRA keeps of the connection of org's number.
func (p *pipeline) connection(org uuid.UUID) cnConnection {
	p.t.Helper()
	var c cnConnection
	if err := p.db.Owner.QueryRow(p.t.Context(), `
		SELECT disconnected_at, disconnect_reason, last_echo_at
		FROM channels_whatsapp_numbers WHERE organization_id = $1`, org).
		Scan(&c.DisconnectedAt, &c.Reason, &c.LastEchoAt); err != nil {
		p.t.Fatalf("leer la conexión: %v", err)
	}
	return c
}

// announced counts the events of type eventType published for org.
func (p *pipeline) announced(eventType string, org uuid.UUID) int {
	p.t.Helper()
	var n int
	if err := p.db.Owner.QueryRow(p.t.Context(),
		`SELECT count(*) FROM outbox_events WHERE type = $1 AND organization_id = $2`, eventType, org).Scan(&n); err != nil {
		p.t.Fatalf("contar los eventos: %v", err)
	}
	return n
}

var cnT0 = time.Date(2026, 12, 1, 15, 0, 0, 0, time.UTC)

// Criterion 1: Meta disconnects the number when WhatsApp Business has not
// been opened in about 14 days (PARTNER_REMOVED, PRIMARY_INACTIVITY).
// NIMBRA keeps it disconnected, with the reason, and announces it.
func TestConnection_MetaRemovingThePartnerDisconnectsTheNumber(t *testing.T) {
	p := newPipeline(t)
	lupita := p.business("Zapatería Lupita", "pn-lupita")
	otro := p.business("Bodega Don Julio", "pn-julio")

	p.receive(cnAccountUpdate(t, "negocio-en-meta", cnT0, cnPartnerRemoved("waba-pn-lupita", "PRIMARY_INACTIVITY")))

	got := p.connection(lupita)
	if got.DisconnectedAt == nil || !got.DisconnectedAt.Equal(cnT0) {
		t.Fatalf("desconectado en %v, want %v", got.DisconnectedAt, cnT0)
	}
	if got.Reason == nil || *got.Reason != "PRIMARY_INACTIVITY" {
		t.Fatalf("razón = %v, want PRIMARY_INACTIVITY", got.Reason)
	}
	if n := p.announced("canal.desconectado", lupita); n != 1 {
		t.Fatalf("canal.desconectado anunciado %d veces, want 1", n)
	}
	if other := p.connection(otro); other.DisconnectedAt != nil {
		t.Fatalf("el número de otro negocio quedó desconectado: %+v", other)
	}
}

// Criterion 1: ACCOUNT_OFFBOARDED (a device change or a re-registration)
// carries only the event; the entry names the account.
func TestConnection_AnOffboardedAccountIsDisconnected(t *testing.T) {
	p := newPipeline(t)
	lupita := p.business("Zapatería Lupita", "pn-lupita")

	p.receive(cnAccountUpdate(t, "waba-pn-lupita", cnT0, map[string]any{"event": "ACCOUNT_OFFBOARDED"}))

	if got := p.connection(lupita); got.DisconnectedAt == nil || got.Reason == nil || *got.Reason != "ACCOUNT_OFFBOARDED" {
		t.Fatalf("conexión = %+v, want disconnected because ACCOUNT_OFFBOARDED", got)
	}
}

// Criterion 2: when the business connects again with Meta, the notice goes
// away (ACCOUNT_RECONNECTED), and it is announced once.
func TestConnection_AReconnectedAccountIsConnectedAgain(t *testing.T) {
	p := newPipeline(t)
	lupita := p.business("Zapatería Lupita", "pn-lupita")
	p.receive(cnAccountUpdate(t, "waba-pn-lupita", cnT0, map[string]any{"event": "ACCOUNT_OFFBOARDED"}))

	p.receive(cnAccountUpdate(t, "waba-pn-lupita", cnT0.Add(time.Hour), map[string]any{"event": "ACCOUNT_RECONNECTED"}))

	if got := p.connection(lupita); got.DisconnectedAt != nil || got.Reason != nil {
		t.Fatalf("conexión = %+v, want connected", got)
	}
	if n := p.announced("canal.conectado", lupita); n != 1 {
		t.Fatalf("canal.conectado anunciado %d veces, want 1", n)
	}
}

// Meta does not keep the order of its webhooks: a disconnection older than
// the reconnection already applied changes nothing.
func TestConnection_AnOlderDisconnectionArrivingLateIsIgnored(t *testing.T) {
	p := newPipeline(t)
	lupita := p.business("Zapatería Lupita", "pn-lupita")
	p.receive(cnAccountUpdate(t, "waba-pn-lupita", cnT0.Add(time.Hour), map[string]any{"event": "ACCOUNT_RECONNECTED"}))

	p.receive(cnAccountUpdate(t, "negocio-en-meta", cnT0, cnPartnerRemoved("waba-pn-lupita", "PRIMARY_INACTIVITY")))

	if got := p.connection(lupita); got.DisconnectedAt != nil {
		t.Fatalf("conexión = %+v, want still connected", got)
	}
	if n := p.announced("canal.desconectado", lupita); n != 0 {
		t.Fatalf("canal.desconectado anunciado %d veces, want 0", n)
	}
}

// A second disconnection of a number already disconnected is announced
// once and keeps the time of the first.
func TestConnection_ADisconnectionRepeatedIsAnnouncedOnce(t *testing.T) {
	p := newPipeline(t)
	lupita := p.business("Zapatería Lupita", "pn-lupita")
	p.receive(cnAccountUpdate(t, "negocio-en-meta", cnT0, cnPartnerRemoved("waba-pn-lupita", "PRIMARY_INACTIVITY")))

	p.receive(cnAccountUpdate(t, "waba-pn-lupita", cnT0.Add(time.Minute), map[string]any{"event": "ACCOUNT_OFFBOARDED"}))

	if got := p.connection(lupita); got.DisconnectedAt == nil || !got.DisconnectedAt.Equal(cnT0) {
		t.Fatalf("desconectado en %v, want the first time %v", got.DisconnectedAt, cnT0)
	}
	if n := p.announced("canal.desconectado", lupita); n != 1 {
		t.Fatalf("canal.desconectado anunciado %d veces, want 1", n)
	}
}

// Other account updates (a verified name, a partner added…) and accounts
// no business connected change nothing and are not retried.
func TestConnection_OtherAccountUpdatesAndUnknownAccountsChangeNothing(t *testing.T) {
	p := newPipeline(t)
	lupita := p.business("Zapatería Lupita", "pn-lupita")

	p.receive(cnAccountUpdate(t, "waba-pn-lupita", cnT0, map[string]any{"event": "VERIFIED_ACCOUNT"}))
	p.receive(cnAccountUpdate(t, "negocio-en-meta", cnT0, cnPartnerRemoved("waba-de-nadie", "PRIMARY_INACTIVITY")))
	p.receive(cnAccountUpdate(t, "waba-de-nadie", cnT0, map[string]any{"event": "ACCOUNT_OFFBOARDED"}))

	if got := p.connection(lupita); got.DisconnectedAt != nil {
		t.Fatalf("conexión = %+v, want connected", got)
	}
	if n := p.count(`SELECT count(*) FROM event_deliveries WHERE attempts > 1`); n != 0 {
		t.Fatalf("%d entregas se reintentaron, want 0", n)
	}
}

// Criterion 3: NIMBRA keeps when the phone last sent a message. An older
// echo arriving late does not move it back, and a time in the future
// counts as the time it arrived.
func TestConnection_EchoesFromThePhoneKeepTheLatestTime(t *testing.T) {
	p := newPipeline(t)
	lupita := p.business("Zapatería Lupita", "pn-lupita")
	otro := p.business("Bodega Don Julio", "pn-julio")

	p.receive(cnEchoes(t, "pn-lupita", cnT0, cnT0.Add(2*time.Hour)))
	p.receive(cnEchoes(t, "pn-lupita", cnT0.Add(time.Hour)))

	if got := p.connection(lupita); got.LastEchoAt == nil || !got.LastEchoAt.Equal(cnT0.Add(2*time.Hour)) {
		t.Fatalf("último eco = %v, want %v", got.LastEchoAt, cnT0.Add(2*time.Hour))
	}
	if got := p.connection(otro); got.LastEchoAt != nil {
		t.Fatalf("el eco llegó a otro negocio: %+v", got)
	}

	before := time.Now()
	p.receive(cnEchoes(t, "pn-lupita", time.Date(2999, 1, 1, 0, 0, 0, 0, time.UTC)))
	got := p.connection(lupita)
	if got.LastEchoAt == nil || got.LastEchoAt.Before(before.Add(-time.Second)) || got.LastEchoAt.After(time.Now()) {
		t.Fatalf("último eco con hora futura = %v, want the time it arrived", got.LastEchoAt)
	}
}

// An echo is not a message of a client: it creates no client and no
// conversation.
func TestConnection_AnEchoIsNotAMessageOfAClient(t *testing.T) {
	p := newPipeline(t)
	p.business("Zapatería Lupita", "pn-lupita")

	p.receive(cnEchoes(t, "pn-lupita", cnT0))

	if n := len(p.clients()); n != 0 {
		t.Fatalf("%d clientes, want 0", n)
	}
	if n := len(p.messages()); n != 0 {
		t.Fatalf("%d mensajes, want 0", n)
	}
}

type cnMail struct{ to, subject, body string }

// cnMailer keeps the emails instead of sending them.
type cnMailer struct {
	mu   sync.Mutex
	sent []cnMail
}

func (m *cnMailer) Send(_ context.Context, to, subject, body string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, cnMail{to, subject, body})
	return nil
}

func (m *cnMailer) mails() []cnMail {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]cnMail(nil), m.sent...)
}

const cnOrigin = "https://app.nimbra.pe"

// withMail subscribes the notices by email, sent through a cnMailer.
func (p *pipeline) withMail() *cnMailer {
	p.t.Helper()
	m := &cnMailer{}
	workers.SubscribeNotices(p.d, p.db.App, m, cnOrigin)
	return m
}

// member adds a person with role to the business org.
func (p *pipeline) member(org uuid.UUID, role, name, email string) {
	p.t.Helper()
	id := uuid.New()
	ctx := p.t.Context()
	if _, err := p.db.Owner.Exec(ctx, `
		INSERT INTO users (id, email, name, password_hash, created_at) VALUES ($1, $2, $3, 'x', now())`,
		id, email, name); err != nil {
		p.t.Fatalf("crear el usuario: %v", err)
	}
	if _, err := p.db.Owner.Exec(ctx, `
		INSERT INTO memberships (organization_id, user_id, role, available, in_rotation) VALUES ($1, $2, $3, true, true)`,
		org, id, role); err != nil {
		p.t.Fatalf("crear la membresía: %v", err)
	}
}

// Criterion 1: besides the notice in the app, the owner gets an email that
// says which number, why, and where to reconnect it. Only the owner
// reconnects, so a seller gets none.
func TestConnection_TheOwnerGetsAnEmailWhenMetaDisconnectsTheNumber(t *testing.T) {
	p := newPipeline(t)
	mail := p.withMail()
	lupita := p.business("Zapatería Lupita", "pn-lupita")
	p.member(lupita, "owner", "Lupita", "lupita@example.com")
	p.member(lupita, "seller", "Pepe", "pepe@example.com")

	p.receive(cnAccountUpdate(t, "negocio-en-meta", cnT0, cnPartnerRemoved("waba-pn-lupita", "PRIMARY_INACTIVITY")))

	got := mail.mails()
	if len(got) != 1 || got[0].to != "lupita@example.com" {
		t.Fatalf("correos = %+v, want one to lupita@example.com", got)
	}
	if !cnContains(got[0].subject, "WhatsApp", "desconect") {
		t.Errorf("asunto = %q, want it to say WhatsApp got disconnected", got[0].subject)
	}
	if !cnContains(got[0].body, "Hola Lupita", "+51 987 654 321", "14 días", "Reconectar", cnOrigin+"/mas/whatsapp") {
		t.Errorf("cuerpo = %q, want the greeting, the number, the reason and the way to reconnect", got[0].body)
	}

	p.receive(cnAccountUpdate(t, "waba-pn-lupita", cnT0.Add(time.Hour), map[string]any{"event": "ACCOUNT_RECONNECTED"}))
	if n := len(mail.mails()); n != 1 {
		t.Fatalf("%d correos tras reconectar, want still 1", n)
	}
}

// cnContains reports whether s has every part.
func cnContains(s string, parts ...string) bool {
	for _, p := range parts {
		if !strings.Contains(s, p) {
			return false
		}
	}
	return true
}
