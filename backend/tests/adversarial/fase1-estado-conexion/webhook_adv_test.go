package adversarial_test

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Every time Meta could write in "time" of an account_update (a number, a
// string, negative, enormous, in the future, a float, null, missing, of
// another type) must still disconnect the number: an unreadable time counts
// as the time it was received, a readable one is kept as it is.
func TestAdvWebhook_HorasRarasNoPierdenLaDesconexion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	// The businesses connected one hour ago: t0 is after that.
	t0 := time.Now().Add(-30 * time.Minute).Truncate(time.Second).UTC()
	cases := []struct {
		name  string
		time  any
		exact bool // the disconnection keeps this time (t0)
	}{
		{"número", t0.Unix(), true},
		{"texto con número", strconv.FormatInt(t0.Unix(), 10), true},
		{"negativo", -5, false},
		{"cero", 0, false},
		{"texto vacío", "", false},
		{"texto", "ayer", false},
		{"float", json.RawMessage(strconv.FormatInt(t0.Unix(), 10) + ".0"), false},
		{"exponente", json.RawMessage("1.7e9"), false},
		{"enorme", json.RawMessage("100000000000000000000000"), false},
		{"año 5138", int64(99999999999), false},
		{"futuro cercano", time.Now().Add(time.Hour).Unix(), false},
		{"null", json.RawMessage("null"), false},
		{"booleano", true, false},
		{"objeto", map[string]any{"s": t0.Unix()}, false},
		{"lista", []any{t0.Unix()}, false},
		{"ausente", nil, false},
	}
	for i, c := range cases {
		waba := fmt.Sprintf("waba-hora-%d", i)
		org := e.business("Negocio "+c.name, waba, fmt.Sprintf("pn-hora-%d", i))
		u := removed(waba, t0, "PRIMARY_INACTIVITY")
		u.time = c.time
		before := time.Now()
		e.receive(accountUpdates(t, u))
		got := e.conn(org)
		if !got.disconnected() {
			t.Errorf("%s: el número sigue conectado; entregas: %q", c.name, e.notDone())
			continue
		}
		if c.exact && !got.DisconnectedAt.Equal(t0) {
			t.Errorf("%s: desconectado en %v, se esperaba %v", c.name, got.DisconnectedAt, t0)
		}
		if !c.exact && (got.DisconnectedAt.Before(before.Add(-time.Second)) || got.DisconnectedAt.After(time.Now().Add(time.Second))) {
			t.Errorf("%s: desconectado en %v, se esperaba la hora en que llegó (%v)", c.name, got.DisconnectedAt, before)
		}
	}
	if nd := e.notDone(); len(nd) != 0 {
		t.Errorf("entregas sin terminar: %q", nd)
	}
}

// Events that are not a disconnection or a reconnection (other events of
// account_update, the same names in lower case or with spaces, empty) change
// nothing, announce nothing and are not retried: neither on a connected
// number nor on a disconnected one.
func TestAdvWebhook_EventosDesconocidosNoCambianNada(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	on := e.business("Conectado", "waba-on", "pn-on")
	off := e.business("Desconectado", "waba-off", "pn-off")
	t0 := time.Now().Add(-30 * time.Minute)
	e.receive(accountUpdates(t, offboarded("waba-off", t0)))
	if !e.conn(off).disconnected() {
		t.Fatal("preparación: el número no quedó desconectado")
	}
	events := []string{
		"PARTNER_ADDED", "VERIFIED_ACCOUNT", "DISABLED_UPDATE", "ACCOUNT_VIOLATION", "ACCOUNT_DELETED",
		"partner_removed", "account_offboarded", "account_reconnected", " PARTNER_REMOVED", "ACCOUNT_RECONNECTED ",
		"", "PARTNER_REMOVED\x00", "ACCOUNT_RECONNECTED​",
	}
	for i, ev := range events {
		at := t0.Add(time.Duration(i+1) * time.Second)
		e.receive(accountUpdates(t,
			update{entryID: "waba-on", time: at.Unix(), value: map[string]any{"event": ev, "waba_info": map[string]any{"waba_id": "waba-on"}}},
			update{entryID: "waba-off", time: at.Unix(), value: map[string]any{"event": ev}},
		))
	}
	if e.conn(on).disconnected() {
		t.Errorf("un evento desconocido desconectó el número: %+v", e.conn(on))
	}
	if !e.conn(off).disconnected() {
		t.Errorf("un evento desconocido reconectó el número")
	}
	if n := e.announced("canal.desconectado", on) + e.announced("canal.conectado", off); n != 0 {
		t.Errorf("%d cambios anunciados por eventos desconocidos, se esperaban 0", n)
	}
	if nd := e.notDone(); len(nd) != 0 {
		t.Errorf("entregas sin terminar: %q", nd)
	}
}

// A notification may carry several entries. One with a value of a type
// NIMBRA does not expect (a number where it expects text, text where it
// expects an object…) must not make NIMBRA lose the disconnection that
// another entry of the same notification reports.
func TestAdvWebhook_UnaEntradaConTiposRarosNoPierdeLaDesconexionDeOtra(t *testing.T) {
	t.Parallel()
	weird := map[string]map[string]any{
		"event numérico":           {"event": 123},
		"waba_info como texto":     {"event": "PARTNER_ADDED", "waba_info": "waba-z"},
		"disconnection_info lista": {"event": "PARTNER_REMOVED", "waba_info": map[string]any{"waba_id": "waba-z"}, "disconnection_info": []any{"x"}},
		"reason numérico":          {"event": "PARTNER_REMOVED", "waba_info": map[string]any{"waba_id": "waba-z"}, "disconnection_info": map[string]any{"reason": 7}},
	}
	for name, value := range weird {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			org := e.business("Lupita", "waba-a", "pn-a")
			e.receive(accountUpdates(t,
				removed("waba-a", time.Now().Add(-time.Minute), "PRIMARY_INACTIVITY"),
				update{entryID: "waba-z", time: time.Now().Unix(), value: value},
			))
			if !e.conn(org).disconnected() {
				t.Errorf("la desconexión de waba-a se perdió por otra entrada con %s; logs: %s", name, lastLines(e.logs.String(), 2))
			}
			if nd := e.notDone(); len(nd) != 0 {
				t.Errorf("entregas sin terminar: %q", nd)
			}
		})
	}
}

// An echo of the phone with a value of a type NIMBRA does not expect must
// not make NIMBRA lose the disconnection of the same notification either.
func TestAdvWebhook_UnEcoRaroNoPierdeLaDesconexionDeLaMismaNotificacion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "waba-a", "pn-a")
	bad := echoEntry("pn-a")
	bad["changes"].([]any)[0].(map[string]any)["value"].(map[string]any)["message_echoes"] = map[string]any{"id": "wamid.x"}
	body := mustJSON(t, map[string]any{"object": "whatsapp_business_account", "entry": []any{
		bad,
		map[string]any{"id": "negocio-en-meta", "time": time.Now().Unix(), "changes": []any{map[string]any{
			"field": "account_update", "value": removed("waba-a", time.Now(), "PRIMARY_INACTIVITY").value,
		}}},
	}})
	e.receive(body)
	if !e.conn(org).disconnected() {
		t.Errorf("la desconexión se perdió por un eco con message_echoes como objeto; logs: %s", lastLines(e.logs.String(), 2))
	}
}

// Without an account (waba_info and entry empty, blank, or a WABA that only
// looks like one connected), nothing changes and nothing is retried.
func TestAdvWebhook_CuentaVaciaOParecidaNoTocaANadie(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "waba-123", "pn-123")
	// A business stored with an empty account must not catch empty reports.
	empty := e.business("Sin cuenta", "", "pn-sin-cuenta")
	now := time.Now()
	for i, waba := range []string{"", " ", "WABA-123", "waba-123 ", " waba-123", "waba‑123", "waba-１２３", "waba-12", "waba-1234", "%", "waba-%"} {
		at := now.Add(time.Duration(i) * time.Second).Unix()
		e.receive(accountUpdates(t,
			update{entryID: waba, time: at, value: map[string]any{"event": "PARTNER_REMOVED", "waba_info": map[string]any{"waba_id": waba}}},
			update{entryID: waba, time: at, value: map[string]any{"event": "ACCOUNT_OFFBOARDED"}},
		))
	}
	if e.conn(org).disconnected() || e.conn(empty).disconnected() {
		t.Errorf("una cuenta vacía o parecida desconectó un número: %+v / %+v", e.conn(org), e.conn(empty))
	}
	if nd := e.notDone(); len(nd) != 0 {
		t.Errorf("entregas sin terminar: %q", nd)
	}
}

// The reason comes from Meta as text: with NUL, emoji, right-to-left
// override, HTML or 100 000 characters it is kept (without the NUL), and
// nothing is retried.
func TestAdvWebhook_RazonesRarasSeGuardanSinReintentos(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	reasons := []string{
		"PRIMARY\x00_INACTIVITY",
		"🔌📵",
		"‮YTIVITCANI‬",
		"<img src=x onerror=alert(1)>",
		strings.Repeat("R", 100_000),
	}
	for i, r := range reasons {
		waba := fmt.Sprintf("waba-r-%d", i)
		org := e.business("Negocio", waba, fmt.Sprintf("pn-r-%d", i))
		e.receive(accountUpdates(t, removed(waba, time.Now().Add(-time.Minute), r)))
		got := e.conn(org)
		if !got.disconnected() || got.Reason == nil || *got.Reason != strings.ReplaceAll(r, "\x00", "") {
			t.Errorf("razón %.40q: conexión %v / razón %v", r, got.DisconnectedAt, got.Reason)
		}
	}
	if nd := e.notDone(); len(nd) != 0 {
		t.Errorf("entregas sin terminar: %q", nd)
	}
}

// Meta may send, in one notification, a message of a client and an echo of
// the phone. An echo whose phone_number_id has a NUL (valid JSON, rejected
// by PostgreSQL text) must not make the client's message die with it.
func TestAdvWebhook_UnEcoConNULNoTumbaElMensajeDelCliente(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "waba-a", "pn-a")
	body := mustJSON(t, map[string]any{"object": "whatsapp_business_account", "entry": []any{
		messageEntry("pn-a", "wamid.cliente", "Hola, ¿tienen talla 38?", time.Now().Add(-time.Minute)),
		echoEntry("pn-\x00a", echo{id: "wamid.eco", ts: unix(time.Now())}),
	}})
	e.deliver(body)
	_ = e.pump()
	if got := e.texts(org); !slices.Equal(got, []string{"Hola, ¿tienen talla 38?"}) {
		t.Errorf("el mensaje del cliente se perdió por el eco con NUL: mensajes = %q; entregas: %q", got, e.notDone())
	}
}

// Echo timestamps: a valid one is kept; one that cannot be read, is in the
// future or is beyond any real date counts as the time it arrived; an older
// echo arriving late never moves the time back; an echo without a number
// or of a number nobody connected changes nothing and is not retried.
func TestAdvWebhook_EcosConHorasRaras(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "waba-a", "pn-a")
	other := e.business("Pepe", "waba-b", "pn-b")
	t0 := time.Now().Add(-3 * time.Hour).Truncate(time.Second).UTC()

	e.receive(echoes(t, "pn-a", echo{id: "e1", ts: unix(t0)}))
	if got := e.conn(org).LastEchoAt; got == nil || !got.Equal(t0) {
		t.Fatalf("último eco = %v, se esperaba %v", got, t0)
	}
	e.receive(echoes(t, "pn-a", echo{id: "e2", ts: unix(t0.Add(-time.Hour))}))
	if got := e.conn(org).LastEchoAt; got == nil || !got.Equal(t0) {
		t.Errorf("un eco más viejo movió la hora atrás: %v", got)
	}
	for i, ts := range []any{"abc", "-1", "0", "", "1.5e9", "99999999999999999999", "253402300800", int64(1) << 40, nil, true} {
		before := time.Now()
		e.receive(echoes(t, "pn-a", echo{id: fmt.Sprintf("raro-%d", i), ts: ts}))
		got := e.conn(org).LastEchoAt
		if got == nil || got.Before(before.Add(-time.Second)) || got.After(time.Now().Add(time.Second)) {
			t.Errorf("timestamp %v: último eco = %v, se esperaba la hora en que llegó (~%v)", ts, got, before)
		}
	}
	e.receive(echoes(t, "", echo{id: "sin-numero", ts: unix(time.Now())}))
	e.receive(echoes(t, "pn-nadie", echo{id: "de-nadie", ts: unix(time.Now())}))
	if got := e.conn(other).LastEchoAt; got != nil {
		t.Errorf("un eco llegó al negocio equivocado: %v", got)
	}
	if nd := e.notDone(); len(nd) != 0 {
		t.Errorf("entregas sin terminar: %q", nd)
	}
}

// A burst of messages sent from the phone in one notification (here 3 000,
// about 360 KiB, far below the 3 MiB the receptor takes): it must be
// processed in a reasonable time and leave the newest time. Each echo is an
// event of the same partition of the business, handled one at a time.
func TestAdvWebhook_RafagaDeEcosEnUnaNotificacion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "waba-a", "pn-a")
	const n = 3000
	t0 := time.Now().Add(-48 * time.Hour).Truncate(time.Second)
	es := make([]echo, 0, n)
	for i := range n {
		es = append(es, echo{id: fmt.Sprintf("wamid.%07d", i), ts: unix(t0.Add(time.Duration(i) * time.Second))})
	}
	body := echoes(t, "pn-a", es...)
	newest := t0.Add(time.Duration(n-1) * time.Second)
	start := time.Now()
	e.deliver(body)
	const budget = 30 * time.Second
	for time.Since(start) < budget {
		_ = e.pumpN(100)
		if e.count(`SELECT count(*) FROM event_deliveries WHERE status <> 'done'`) == 0 &&
			e.count(`SELECT count(*) FROM outbox_events WHERE fanned_out_at IS NULL`) == 0 {
			break
		}
	}
	took := time.Since(start)
	pending := e.count(`SELECT count(*) FROM event_deliveries WHERE status <> 'done'`)
	t.Logf("%d ecos en %d KiB: %v, %d entregas sin terminar", n, len(body)/1024, took, pending)
	if pending != 0 {
		t.Errorf("tras %v quedan %d de %d ecos sin procesar: se procesan de a uno por vuelta (misma partición)", took, pending, n)
	}
	if got := e.conn(org).LastEchoAt; got == nil || !got.Equal(newest) {
		t.Errorf("último eco = %v, se esperaba %v", got, newest)
	}
}

// lastLines returns the last n lines of s.
func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
