package adversarial_test

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
)

// The signature X-Hub-Signature-256 is the only thing that tells a
// notification of Meta from a forged one: every variant that is not
// exactly "sha256=" + hex(HMAC-SHA256(body, app secret)) is refused and
// nothing is stored.
func TestAdvWebhook_FirmasInvalidasSeRechazanYNoGuardanNada(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	body := hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa"}}, textMsg("wamid.1", "", "PE.1", "Hola", 1765112400))
	good := sign(body)
	hexPart := strings.TrimPrefix(good, "sha256=")
	altered := append(bytes.Clone(body[:len(body)-1]), ' ', '}')

	cases := map[string]struct {
		body []byte
		sigs []string
	}{
		"sin cabecera":                    {body, nil},
		"cabecera vacía":                  {body, []string{""}},
		"solo el prefijo":                 {body, []string{"sha256="}},
		"prefijo en mayúsculas":           {body, []string{"SHA256=" + hexPart}},
		"sin prefijo":                     {body, []string{hexPart}},
		"prefijo sha1":                    {body, []string{"sha1=" + hexPart}},
		"hex truncado":                    {body, []string{good[:len(good)-2]}},
		"hex con espacio final":           {body, []string{good + " "}},
		"espacio tras el igual":           {body, []string{"sha256= " + hexPart}},
		"hex no hexadecimal":              {body, []string{"sha256=" + strings.Repeat("zz", 32)}},
		"firma de otro secreto":           {body, []string{"sha256=" + strings.Repeat("ab", 32)}},
		"cuerpo alterado un byte":         {altered, []string{good}},
		"primera inválida, segunda buena": {body, []string{"sha256=00", good}},
		"firma en base64":                 {body, []string{"sha256=" + b64([]byte(hexPart))}},
	}
	for name, c := range cases {
		if rec := e.post(c.body, c.sigs...); rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: %d, se esperaba 401", name, rec.Code)
		}
	}
	if n := e.count(`SELECT count(*) FROM channels_meta_webhooks`); n != 0 {
		t.Errorf("se guardaron %d webhooks sin firma válida", n)
	}
	if n := e.count(`SELECT count(*) FROM outbox_events`); n != 0 {
		t.Errorf("se publicaron %d eventos sin firma válida", n)
	}

	// The hex in upper case is the same HMAC: accepting it is harmless.
	if rec := e.post(body, "sha256="+strings.ToUpper(hexPart)); rec.Code != http.StatusOK {
		t.Logf("hex en mayúsculas = %d (Meta usa minúsculas)", rec.Code)
	}
}

// Meta sends up to 3 MB: exactly 3 MiB is accepted, one byte more is
// refused with 413 before anything is stored.
func TestAdvWebhook_LimiteDeTamano3MiBJustoYMasUno(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	const limit = 3 << 20
	base := hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa"}}, textMsg("wamid.big", "", "PE.1", "", 1765112400))
	// Pad the text body so the JSON is exactly limit bytes.
	pad := limit - len(base)
	exact := bytes.Replace(base, []byte(`"body":""`), []byte(`"body":"`+strings.Repeat("a", pad)+`"`), 1)
	if len(exact) != limit {
		t.Fatalf("cuerpo de %d bytes, se quería %d", len(exact), limit)
	}
	if rec := e.post(exact, sign(exact)); rec.Code != http.StatusOK {
		t.Errorf("3 MiB justos = %d, se esperaba 200", rec.Code)
	}
	plus := append(bytes.Clone(exact[:len(exact)-1]), ' ', '}')
	if rec := e.post(plus, sign(plus)); rec.Code != http.StatusRequestEntityTooLarge {
		t.Errorf("3 MiB + 1 = %d, se esperaba 413", rec.Code)
	}
	if n := e.count(`SELECT count(*) FROM channels_meta_webhooks`); n != 1 {
		t.Errorf("webhooks guardados = %d, se esperaba 1", n)
	}
}

// A signed body that is not the expected JSON (malformed, another shape,
// fields of the wrong type, null) is stored, answered 200 so Meta does not
// retry, and dropped by the workers without retries.
func TestAdvWebhook_JSONMalformadoOInesperadoNoReintentaNiRompe(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	e.business("Lupita", "pn-x")
	bodies := []string{
		`{`,
		`null`,
		``,
		`[]`,
		`"texto"`,
		`{"object":"whatsapp_business_account","entry":"no-es-lista"}`,
		`{"entry":[{"changes":[{"field":"messages","value":{"metadata":{"phone_number_id":123},"messages":[{"id":"w"}]}}]}]}`,
		`{"entry":[{"changes":[{"field":"messages","value":{"metadata":{"phone_number_id":"pn-x"},"messages":[{"id":"w1","from":"519","type":"text","text":"no-objeto"}]}}]}]}`,
		`{"entry":[{"changes":[{"field":"messages","value":{"metadata":{"phone_number_id":"pn-x"},"statuses":[{"id":"wamid.s","status":"read"}]}}]}],"extra":{"a":[1,2,3]}}`,
		"\xff\xfe{}",
	}
	for _, b := range bodies {
		if rec := e.post([]byte(b), sign([]byte(b))); rec.Code != http.StatusOK {
			t.Errorf("cuerpo %q = %d, se esperaba 200", b, rec.Code)
		}
	}
	if err := e.pump(); err != nil {
		t.Fatalf("workers: %v", err)
	}
	if nd := e.notDone(); len(nd) != 0 {
		t.Errorf("entregas sin terminar (se reintentarían): %q", nd)
	}
	if n := e.count(`SELECT count(*) FROM conversation_messages`); n != 0 {
		t.Errorf("mensajes = %d, se esperaban 0", n)
	}
}

// Meta resends a notification many times, also at once: it is stored and
// announced once, and every copy gets 200.
func TestAdvWebhook_ElMismoCuerpoEnParaleloSeGuardaUnaVez(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "pn-x")
	body := hook(t, "pn-x", []contact{{bsuid: "PE.1", name: "Rosa"}}, textMsg("wamid.1", "", "PE.1", "Hola", 1765112400))
	sig := sign(body)
	var wg sync.WaitGroup
	codes := make([]int, 20)
	for i := range codes {
		wg.Go(func() { codes[i] = e.post(body, sig).Code })
	}
	wg.Wait()
	for i, c := range codes {
		if c != http.StatusOK {
			t.Errorf("copia %d = %d, se esperaba 200", i, c)
		}
	}
	if n := e.count(`SELECT count(*) FROM channels_meta_webhooks`); n != 1 {
		t.Errorf("webhooks guardados = %d, se esperaba 1", n)
	}
	if n := e.count(`SELECT count(*) FROM outbox_events WHERE type = 'webhook.meta_recibido'`); n != 1 {
		t.Errorf("eventos = %d, se esperaba 1", n)
	}
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	if got := e.texts(org); len(got) != 1 {
		t.Errorf("mensajes = %q, se esperaba 1", got)
	}
}

// The verification GET answers the challenge only with the exact verify
// token, as plain text that a browser will not run.
func TestAdvWebhook_VerificacionSoloConElTokenExacto(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	get := func(q url.Values) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodGet, "/webhooks/meta?"+q.Encode(), nil)
		rec := httptest.NewRecorder()
		e.receptor.ServeHTTP(rec, r)
		return rec
	}
	for name, tok := range map[string][]string{
		"sin token":         nil,
		"token vacío":       {""},
		"token con espacio": {advVerifyTok + " "},
		"token en mayúsc.":  {strings.ToUpper(advVerifyTok)},
		"prefijo del token": {advVerifyTok[:5]},
	} {
		q := url.Values{"hub.mode": {"subscribe"}, "hub.challenge": {"123"}}
		if tok != nil {
			q["hub.verify_token"] = tok
		}
		if rec := get(q); rec.Code != http.StatusForbidden || rec.Body.Len() != 0 {
			t.Errorf("%s = %d %q, se esperaba 403 sin cuerpo", name, rec.Code, rec.Body)
		}
	}
	xss := `<script>alert(1)</script>`
	rec := get(url.Values{"hub.mode": {"subscribe"}, "hub.verify_token": {advVerifyTok}, "hub.challenge": {xss}})
	if rec.Code != http.StatusOK || rec.Body.String() != xss {
		t.Errorf("verificación = %d %q", rec.Code, rec.Body)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") || rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("challenge servido como %q nosniff=%q", ct, rec.Header().Get("X-Content-Type-Options"))
	}
	// Other methods on the webhook path.
	for _, m := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch} {
		r := httptest.NewRequest(m, "/webhooks/meta", strings.NewReader("{}"))
		rec := httptest.NewRecorder()
		e.receptor.ServeHTTP(rec, r)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s /webhooks/meta = %d, se esperaba 405", m, rec.Code)
		}
	}
}
