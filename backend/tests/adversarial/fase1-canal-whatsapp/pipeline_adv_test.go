package adversarial_test

import (
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"slices"
	"testing"
	"time"
)

// randomText returns n characters that do not compress (TOAST would
// otherwise shrink them inside an index).
func randomText(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawURLEncoding.EncodeToString(b)[:n]
}

// The same message (same wamid) in two different notifications, in any
// order and with a different envelope, is kept once.
func TestAdvPipeline_MismoWamidEnWebhooksDistintosSeGuardaUnaVez(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "pn-x")
	rosa := []contact{{waID: "51911", bsuid: "PE.1", name: "Rosa"}}
	m := textMsg("wamid.dup", "51911", "PE.1", "Hola", 1765112400)
	a := hook(t, "pn-x", rosa, m)
	m2 := textMsg("wamid.dup", "51911", "PE.1", "Hola", 1765112400)
	m2["context"] = map[string]any{"forwarded": true} // another body, same message
	b := hook(t, "pn-x", rosa, m2, textMsg("wamid.otro", "51911", "PE.1", "¿Abren hoy?", 1765112460))
	e.deliver(b)
	e.deliver(a)
	e.deliver(a) // resent byte for byte
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	if got := e.texts(org); !slices.Equal(got, []string{"Hola", "¿Abren hoy?"}) {
		t.Errorf("mensajes = %q", got)
	}
	if n := e.count(`SELECT count(*) FROM leads_clients`); n != 1 {
		t.Errorf("clientes = %d, se esperaba 1", n)
	}
}

// Meta does not guarantee order: a newer message processed first, then an
// older one. Chats keeps the newest as last message and in order.
func TestAdvPipeline_MensajesFueraDeOrden(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.connectRaw(org, "pn-x")
	e.deliver(hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa"}}, textMsg("wamid.2", "", "PE.1", "segundo", 1765112500)))
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	e.deliver(hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa"}}, textMsg("wamid.1", "", "PE.1", "primero", 1765112400)))
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	if got := e.texts(org); !slices.Equal(got, []string{"primero", "segundo"}) {
		t.Errorf("orden = %q", got)
	}
	cs := e.conversationsOf(raw)
	if len(cs) != 1 || cs[0].LastMessage.Text != "segundo" {
		t.Errorf("lista = %+v, se esperaba último mensaje 'segundo'", cs)
	}
}

// The person changed the profile name: the newest message says
// "Rosa Quispe (nuevo)"; an older message arrives late with the old name.
// Chats must keep the newest name, not the one of the late message.
func TestAdvPipeline_UnMensajeViejoQueLlegaTardeNoRevierteElNombre(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.connectRaw(org, "pn-x")
	e.deliver(hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa Quispe (nuevo)"}}, textMsg("wamid.2", "", "PE.1", "nuevo", 1765112500)))
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	e.deliver(hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa"}}, textMsg("wamid.1", "", "PE.1", "viejo", 1765112400)))
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	cs := e.conversationsOf(raw)
	if len(cs) != 1 || cs[0].ContactName != "Rosa Quispe (nuevo)" {
		t.Errorf("nombre en Chats = %q, se esperaba el del mensaje más reciente %q", cs[0].ContactName, "Rosa Quispe (nuevo)")
	}
	var name string
	if err := e.db.Owner.QueryRow(t.Context(), `SELECT profile_name FROM leads_clients`).Scan(&name); err != nil || name != "Rosa Quispe (nuevo)" {
		t.Errorf("nombre del cliente = %q (%v), se esperaba el más reciente", name, err)
	}
}

// Timestamps that are not valid Unix seconds fall back to the time it was
// received; none of them may lose the message.
func TestAdvPipeline_TimestampsRarosNoPierdenElMensaje(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "pn-x")
	stamps := []any{"", "abc", "-5", "0", "1.7e9", " 1765112400", "1765112400.5", nil, "99999999999"}
	for i, ts := range stamps {
		m := textMsg("wamid.ts"+string(rune('a'+i)), "", "PE.1", "m"+string(rune('a'+i)), 0)
		m["timestamp"] = ts
		e.deliver(hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa"}}, m))
	}
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	got := e.texts(org)
	if len(got) != len(stamps) {
		t.Errorf("mensajes guardados = %d de %d (%q); no done: %q", len(got), len(stamps), got, e.notDone())
	}
}

// A timestamp beyond year 9999 (Meta-signed, but possible from a bug or a
// test) must not make the whole notification die after its retries: the
// other message of the same notification must still reach Chats.
func TestAdvPipeline_TimestampMasAllaDelAnio9999NoTumbaLaNotificacion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "pn-x")
	good := textMsg("wamid.bueno", "", "PE.1", "mensaje bueno", 1765112400)
	bad := textMsg("wamid.malo", "", "PE.1", "año 10000", 253402300800)
	e.deliver(hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa"}}, good, bad))
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	if got := e.texts(org); !slices.Contains(got, "mensaje bueno") {
		t.Errorf("el mensaje bueno se perdió: mensajes = %q; entregas: %q", got, e.notDone())
	}
}

// A NUL character (U+0000) in the text or the profile name is valid JSON
// but PostgreSQL jsonb and text reject it. It must not make the whole
// notification die: the other message must still reach Chats.
func TestAdvPipeline_CaracterNULNoTumbaLaNotificacion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "pn-x")
	good := textMsg("wamid.bueno", "", "PE.1", "mensaje bueno", 1765112400)
	bad := textMsg("wamid.nul", "", "PE.2", "hola\x00mundo", 1765112401)
	e.deliver(hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa"}, {bsuid: "PE.2", name: "Ma\x00rio"}}, good, bad))
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	got := e.texts(org)
	if !slices.Contains(got, "mensaje bueno") {
		t.Errorf("el mensaje bueno se perdió por el NUL de otro: mensajes = %q; entregas: %q", got, e.notDone())
	}
	if len(got) != 2 {
		t.Errorf("mensajes = %q, se esperaban los 2 (el NUL quitado o reemplazado)", got)
	}
}

// A sender id far larger than any real one (here 8 000 characters) must
// not stop the event bus: a later message to another business must still
// reach its Chats.
func TestAdvPipeline_UnIdDeRemitenteEnormeNoDetieneElBusDeEventos(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.business("Lupita", "pn-a")
	pepe := e.business("Pepe", "pn-b")
	huge := "PE." + randomText(8000)
	e.deliver(hook(t, "pn-a", []contact{{bsuid: huge, name: "X"}}, textMsg("wamid.enorme", "", huge, "hola", 1765112400)))
	errA := e.pump()
	e.deliver(hook(t, "pn-b", []contact{{bsuid: "PE.9", name: "Rosa"}}, textMsg("wamid.pepe", "", "PE.9", "para Pepe", 1765112400)))
	errB := e.pump()
	t.Logf("entregas: %q", e.notDone())
	if got := e.texts(pepe); !slices.Equal(got, []string{"para Pepe"}) {
		t.Errorf("Pepe no recibió su mensaje: %q; errores del dispatcher: %v / %v; eventos sin repartir: %d",
			got, errA, errB, e.count(`SELECT count(*) FROM outbox_events WHERE fanned_out_at IS NULL`))
	}
}

// The same phone (without BSUID) writes to two businesses. A delivery of
// business A that keeps failing must not hold back the messages of
// business B: their partition keys must not be shared across businesses.
func TestAdvPipeline_UnaEntregaQueFallaEnUnNegocioNoRetieneAOtro(t *testing.T) {
	t.Parallel()
	e := newEnvWith(t, envOpt{backoff: func(int) time.Duration { return time.Hour }})
	e.business("Lupita", "pn-a")
	pepe := e.business("Pepe", "pn-b")
	// The wamid is too large for the unique index of conversation_messages:
	// the conversations handler of A fails and waits one hour to retry.
	bad := textMsg("wamid."+randomText(8000), "51911222333", "", "a Lupita", 1765112400)
	e.deliver(hook(t, "pn-a", []contact{{waID: "51911222333", name: "Rosa"}}, bad))
	_ = e.pump()
	e.deliver(hook(t, "pn-b", []contact{{waID: "51911222333", name: "Rosa"}}, textMsg("wamid.b", "51911222333", "", "a Pepe", 1765112460)))
	_ = e.pump()
	t.Logf("entregas: %q", e.notDone())
	if got := e.texts(pepe); !slices.Equal(got, []string{"a Pepe"}) {
		t.Errorf("el mensaje de Pepe quedó retenido por la falla de otro negocio: %q; entregas: %d pendientes",
			got, e.count(`SELECT count(*) FROM event_deliveries WHERE status = 'pending'`))
	}
}

// A webhook to a number of business B never lands in business A, and one
// to a number nobody connected lands nowhere and is not retried.
func TestAdvPipeline_NumerosDeOtroNegocioYNoConectados(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, orgA := e.signup("a@mail.pe", "Negocio A")
	rawB, orgB := e.signup("b@mail.pe", "Negocio B")
	e.connectRaw(orgA, "pn-a")
	e.connectRaw(orgB, "pn-b")
	rosa := []contact{{bsuid: "PE.1", name: "Rosa"}}
	// One notification with two entries: one per number, plus one nobody has.
	body := mustJSON(t, map[string]any{"object": "whatsapp_business_account", "entry": []any{
		entry("pn-a", rosa, textMsg("wamid.a", "", "PE.1", "para A", 1765112400)),
		entry("pn-b", rosa, textMsg("wamid.b", "", "PE.1", "para B", 1765112400)),
		entry("pn-nadie", rosa, textMsg("wamid.n", "", "PE.1", "para nadie", 1765112400)),
		entry("", rosa, textMsg("wamid.vacio", "", "PE.1", "sin número", 1765112400)),
	}})
	e.deliver(body)
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	if got := e.texts(orgA); !slices.Equal(got, []string{"para A"}) {
		t.Errorf("A = %q", got)
	}
	if got := e.texts(orgB); !slices.Equal(got, []string{"para B"}) {
		t.Errorf("B = %q", got)
	}
	if n := e.count(`SELECT count(*) FROM conversation_messages`); n != 2 {
		t.Errorf("mensajes = %d, se esperaban 2", n)
	}
	if nd := e.notDone(); len(nd) != 0 {
		t.Errorf("entregas sin terminar: %q", nd)
	}
	// The same BSUID text in two businesses are two conversations, one each.
	ca, cb := e.conversationsOf(rawA), e.conversationsOf(rawB)
	if len(ca) != 1 || len(cb) != 1 || ca[0].ID == cb[0].ID {
		t.Fatalf("conversaciones A=%+v B=%+v", ca, cb)
	}
	// A asks for B's conversation by id: 404, never its messages.
	for _, path := range []string{
		"/api/conversations/" + cb[0].ID + "/messages",
		"/api/conversations/" + cb[0].ID + "/messages?organization_id=" + orgB.String(),
		"/api/conversations/" + cb[0].ID + "%2Fmessages",
		"/api/conversations/not-a-uuid/messages",
		"/api/conversations/00000000-0000-0000-0000-000000000000/messages",
		"/api/conversations/" + cb[0].ID[:35] + "/messages",
	} {
		rec := e.call(http.MethodGet, path, "", rawA)
		if rec.Code != http.StatusNotFound {
			t.Errorf("A GET %s = %d %s, se esperaba 404", path, rec.Code, rec.Body)
		}
	}
}

// Names with emojis, right-to-left text, HTML and zero-width joiners, and
// texts with every kind of Unicode, come back byte for byte.
func TestAdvPipeline_UnicodeEmojisRTLYHTMLVuelvenIntactos(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.connectRaw(org, "pn-x")
	names := []string{
		"👩🏽\u200d💻 Rosa 🇵🇪",
		"\u202eanuR\u202c",
		"مريم العربية",
		`<img src=x onerror=alert(1)>`,
		"Ñandú Ñuñoa ẞ",
		"é combinada",
	}
	var msgs []msg
	var cs []contact
	for i, n := range names {
		id := "PE.u" + string(rune('a'+i))
		cs = append(cs, contact{bsuid: id, name: n})
		msgs = append(msgs, textMsg("wamid.u"+string(rune('a'+i)), "", id, n+" dice 𝔥𝔬𝔩𝔞 😀", 1765112400+int64(i)))
	}
	e.deliver(hook(t, "pn-x", cs, msgs...))
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, c := range e.conversationsOf(raw) {
		got[c.ContactName] = c.LastMessage.Text
	}
	for _, n := range names {
		if txt, ok := got[n]; !ok || txt != n+" dice 𝔥𝔬𝔩𝔞 😀" {
			t.Errorf("nombre %q: texto %q (presente %v)", n, txt, ok)
		}
	}
}

// Without a session nothing of Chats or the connection answers; a
// session of another site (another Origin) cannot connect.
func TestAdvPipeline_SinSesionYOtroOrigen(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, _ := e.signup("lupita@mail.pe", "Lupita")
	for _, p := range []string{"/api/conversations", "/api/conversations/" + "00000000-0000-0000-0000-000000000001" + "/messages",
		"/api/channels/whatsapp", "/api/channels/whatsapp/setup"} {
		if rec := e.call(http.MethodGet, p, "", ""); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s sin sesión = %d", p, rec.Code)
		}
		if rec := e.call(http.MethodGet, p, "", "cookie-inventada"); rec.Code != http.StatusUnauthorized {
			t.Errorf("GET %s con cookie inventada = %d", p, rec.Code)
		}
	}
	if rec := e.call(http.MethodPost, "/api/channels/whatsapp/connect", `{"code":"c","waba_id":"w"}`, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("connect sin sesión = %d", rec.Code)
	}
	// Cross-site POST with the victim's cookie.
	for _, origin := range []string{"https://evil.example", "null", "", appOrigin + ".evil.pe", "http://app.example.pe"} {
		r := newReq(http.MethodPost, "/api/channels/whatsapp/connect", `{"code":"c","waba_id":"w"}`)
		r.Header.Set("Cookie", cookieName+"="+raw)
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		rec := serve(e.api, r)
		if rec.Code != http.StatusForbidden {
			t.Errorf("connect desde Origin %q = %d, se esperaba 403", origin, rec.Code)
		}
	}
	// A form post (no preflight) with the right origin but text/plain.
	r := newReq(http.MethodPost, "/api/channels/whatsapp/connect", `{"code":"c","waba_id":"w"}`)
	r.Header.Set("Cookie", cookieName+"="+raw)
	r.Header.Set("Origin", appOrigin)
	r.Header.Set("Content-Type", "text/plain")
	if rec := serve(e.api, r); rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("connect text/plain = %d, se esperaba 415", rec.Code)
	}
}
