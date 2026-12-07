package adversarial_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	channelsapp "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/application"
	channelsinfra "github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/infrastructure"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/secrets"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/authctx"
	"github.com/ARamosA0/WP_CRM/backend/tests/fakemeta"
)

func number(id string) fakemeta.Number {
	return fakemeta.Number{WABAID: "waba-" + id, PhoneNumberID: "pn-" + id, DisplayPhoneNumber: "+51 900 000 " + id, VerifiedName: "Negocio " + id}
}

// Missing, blank or absurd input never reaches a 500, never leaks the app
// secret, and leaves the business without a number.
func TestAdvConnect_EntradasInvalidasOExtremas(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, _ := e.signup("lupita@mail.pe", "Lupita")
	huge := strings.Repeat("c", 900_000)
	cases := map[string]struct {
		body   string
		status int
		code   string
	}{
		"vacío":             {`{}`, 400, "channels.invalid_signup"},
		"code vacío":        {`{"code":"","waba_id":"w"}`, 400, "channels.invalid_signup"},
		"waba vacío":        {`{"code":"c","waba_id":""}`, 400, "channels.invalid_signup"},
		"code de espacios":  {`{"code":"  \t\n","waba_id":"w"}`, 400, "channels.invalid_signup"},
		"code con NUL":      {`{"code":"\u0000","waba_id":"w"}`, 400, "channels.connection_failed"},
		"code desconocido":  {`{"code":"no-existe","waba_id":"w"}`, 400, "channels.connection_failed"},
		"code enorme":       {`{"code":"` + huge + `","waba_id":"w"}`, 400, "channels.connection_failed"},
		"waba enorme":       {`{"code":"c","waba_id":"` + huge + `"}`, 400, "channels.connection_failed"},
		"tipos equivocados": {`{"code":123,"waba_id":["w"]}`, 400, "request.invalid_json"},
		"campo extra":       {`{"code":"c","waba_id":"w","organization_id":"` + uuid.NewString() + `"}`, 400, "request.invalid_json"},
		"dos objetos":       {`{"code":"c","waba_id":"w"}{"code":"d"}`, 400, "request.invalid_json"},
		"JSON roto":         {`{"code":`, 400, "request.invalid_json"},
		"más de 1 MiB":      {`{"code":"` + strings.Repeat("c", 1<<20) + `","waba_id":"w"}`, 400, "request.too_large"},
		"waba con ruta":     {`{"code":"c","waba_id":"../oauth/access_token"}`, 400, "channels.connection_failed"},
		"phone con query":   {`{"code":"c","waba_id":"w","phone_number_id":"pn?fields=access_token"}`, 400, "channels.connection_failed"},
	}
	for name, c := range cases {
		rec := e.call(http.MethodPost, "/api/channels/whatsapp/connect", c.body, raw)
		if rec.Code != c.status || errCode(rec) != c.code {
			t.Errorf("%s = %d %q (%.200s), se esperaba %d %q", name, rec.Code, errCode(rec), rec.Body, c.status, c.code)
		}
		if strings.Contains(rec.Body.String(), advSecret) {
			t.Errorf("%s: la respuesta trae el secreto de la app", name)
		}
	}
	if n := e.count(`SELECT count(*) FROM channels_whatsapp_numbers`); n != 0 {
		t.Errorf("números conectados = %d, se esperaba 0", n)
	}
	if strings.Contains(e.logs.String(), advSecret) {
		t.Errorf("los logs traen el secreto de la app")
	}
}

// The owner of business A sends A's code with the phone number id of a
// number of business B (B's WABA): the connection fails and A never ends up
// owning B's number.
func TestAdvConnect_CodigoPropioConNumeroAjeno(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, _ := e.signup("a@mail.pe", "Negocio A")
	a, b := number("a"), number("b")
	e.fake.AddSignup("code-a", a)
	rec := e.call(http.MethodPost, "/api/channels/whatsapp/connect",
		toJSON(t, map[string]string{"code": "code-a", "waba_id": a.WABAID, "phone_number_id": b.PhoneNumberID}), rawA)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("número ajeno = %d %s, se esperaba 400", rec.Code, rec.Body)
	}
	e.fake.AddSignup("code-a2", a)
	rec = e.call(http.MethodPost, "/api/channels/whatsapp/connect",
		toJSON(t, map[string]string{"code": "code-a2", "waba_id": b.WABAID, "phone_number_id": a.PhoneNumberID}), rawA)
	if rec.Code != http.StatusBadRequest {
		t.Errorf("WABA ajena = %d %s, se esperaba 400", rec.Code, rec.Body)
	}
	if n := e.count(`SELECT count(*) FROM channels_whatsapp_numbers`); n != 0 {
		t.Errorf("números conectados = %d, se esperaba 0", n)
	}
}

// Two connections of the same business at once (double tap, two tabs):
// one wins, the other gets 409, and there is one number.
func TestAdvConnect_DosVecesEnParaleloElMismoNegocio(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, _ := e.signup("lupita@mail.pe", "Lupita")
	e.fake.AddSignup("c1", number("1"))
	e.fake.AddSignup("c2", number("2"))
	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, 2)
	for i, c := range []struct{ code, id string }{{"c1", "1"}, {"c2", "2"}} {
		wg.Go(func() {
			n := number(c.id)
			recs[i] = e.call(http.MethodPost, "/api/channels/whatsapp/connect",
				toJSON(t, map[string]string{"code": c.code, "waba_id": n.WABAID, "phone_number_id": n.PhoneNumberID}), raw)
		})
	}
	wg.Wait()
	codes := []int{recs[0].Code, recs[1].Code}
	if (codes[0] != 200 || codes[1] != 409) && (codes[0] != 409 || codes[1] != 200) {
		t.Errorf("respuestas = %v (%s / %s), se esperaba un 200 y un 409", codes, recs[0].Body, recs[1].Body)
	}
	if n := e.count(`SELECT count(*) FROM channels_whatsapp_numbers`); n != 1 {
		t.Errorf("números = %d, se esperaba 1", n)
	}
}

// The same number from two businesses at once: one gets it, the other a
// clear 409, and the number belongs to one business only.
func TestAdvConnect_ElMismoNumeroDesdeDosNegociosALaVez(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, _ := e.signup("a@mail.pe", "Negocio A")
	rawB, _ := e.signup("b@mail.pe", "Negocio B")
	n := number("x")
	e.fake.AddSignup("ca", n)
	e.fake.AddSignup("cb", n)
	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, 2)
	for i, c := range []struct{ raw, code string }{{rawA, "ca"}, {rawB, "cb"}} {
		wg.Go(func() {
			recs[i] = e.call(http.MethodPost, "/api/channels/whatsapp/connect",
				toJSON(t, map[string]string{"code": c.code, "waba_id": n.WABAID, "phone_number_id": n.PhoneNumberID}), c.raw)
		})
	}
	wg.Wait()
	ok, taken := 0, 0
	for _, r := range recs {
		switch {
		case r.Code == 200:
			ok++
		case r.Code == 409 && errCode(r) == "channels.number_taken":
			taken++
		default:
			t.Errorf("respuesta inesperada %d %s", r.Code, r.Body)
		}
	}
	if ok != 1 || taken != 1 {
		t.Errorf("ok=%d tomado=%d, se esperaba 1 y 1", ok, taken)
	}
	if c := e.count(`SELECT count(*) FROM channels_whatsapp_numbers WHERE phone_number_id = $1`, n.PhoneNumberID); c != 1 {
		t.Errorf("filas del número = %d", c)
	}
}

// The access token of Meta never goes to the database in clear, nor in
// any response, nor in the logs; it opens only for its business.
func TestAdvConnect_ElTokenNuncaQuedaEnClaro(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	rec := e.connect(raw, "c1", number("1"))
	if rec.Code != http.StatusOK {
		t.Fatalf("connect = %d %s", rec.Code, rec.Body)
	}
	toks := e.fake.IssuedTokens()
	if len(toks) != 1 {
		t.Fatalf("tokens emitidos = %d", len(toks))
	}
	tok := toks[0]
	var sealed []byte
	var rowText string
	if err := e.db.Owner.QueryRow(t.Context(),
		`SELECT access_token, n::text FROM channels_whatsapp_numbers n WHERE organization_id = $1`, org).Scan(&sealed, &rowText); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte(tok)) || strings.Contains(rowText, tok) {
		t.Errorf("el token está en claro en la base")
	}
	c, _ := secrets.NewCipher(advKeyRaw)
	if got, err := c.Open(sealed, org); err != nil || string(got) != tok {
		t.Errorf("el token cifrado no abre para su negocio: %v", err)
	}
	if _, err := c.Open(sealed, uuid.New()); err == nil {
		t.Errorf("el token cifrado abre para otro negocio")
	}
	for _, p := range []string{"/api/channels/whatsapp", "/api/channels/whatsapp/setup"} {
		r := e.call(http.MethodGet, p, "", raw)
		if strings.Contains(r.Body.String(), tok) || strings.Contains(r.Body.String(), advSecret) {
			t.Errorf("GET %s filtra el token o el secreto: %s", p, r.Body)
		}
	}
	if strings.Contains(rec.Body.String(), tok) {
		t.Errorf("la respuesta del connect trae el token")
	}
	if strings.Contains(e.logs.String(), tok) {
		t.Errorf("los logs traen el token")
	}
	// The app role, in its business, sees only ciphertext; outside, nothing.
	var n int
	if err := e.db.App.QueryRow(t.Context(), `SELECT count(*) FROM channels_whatsapp_numbers`).Scan(&n); err != nil || n != 0 {
		t.Errorf("sin negocio el rol de la app ve %d números (%v)", n, err)
	}
}

// graphStub answers every Graph API call with status and body, or hangs
// until the request is canceled when hang is true.
func graphStub(t *testing.T, status int, body string, hang bool) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hang {
			<-r.Context().Done()
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

// Errors of the Graph API (4xx, 5xx, garbage, timeouts, redirects) answer
// the owner with something actionable, never a stack or the app secret,
// and the server logs never carry the app secret either.
//
// Not parallel: it reads the default logger, which WriteError uses.
func TestAdvConnect_ErroresDeLaGraphAPINoFiltranElSecreto(t *testing.T) {
	logs := &syncBuffer{}
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	cases := []struct {
		name   string
		status int
		body   string
		hang   bool
		want   int
	}{
		{"400 de Meta", 400, `{"error":{"message":"Invalid verification code format.","type":"OAuthException"}}`, false, 400},
		{"401 sin cuerpo", 401, ``, false, 400},
		{"500 de Meta", 500, `{"error":{"message":"An unknown error occurred"}}`, false, 500},
		{"503 HTML", 503, `<html>down</html>`, false, 500},
		{"200 basura", 200, `no es json`, false, 500},
		{"200 sin token", 200, `{"token_type":"bearer"}`, false, 500},
		{"302 a otro lado", 302, ``, false, 500},
		{"se cuelga", 0, ``, true, 500},
	}
	for _, c := range cases {
		e := newEnvWith(t, envOpt{graphURL: graphStub(t, c.status, c.body, c.hang)})
		raw, _ := e.signup(strings.ReplaceAll(c.name, " ", "")+"@mail.pe", "Lupita")
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		rec := e.callCtx(ctx, http.MethodPost, "/api/channels/whatsapp/connect", `{"code":"c","waba_id":"w","phone_number_id":"p"}`, raw)
		cancel()
		if rec.Code != c.want {
			t.Errorf("%s = %d %s, se esperaba %d", c.name, rec.Code, rec.Body, c.want)
		}
		if strings.Contains(rec.Body.String(), advSecret) || strings.Contains(rec.Body.String(), "graph") {
			t.Errorf("%s: la respuesta filtra detalles: %s", c.name, rec.Body)
		}
	}
	all := logs.String() + "\n"
	if strings.Contains(all, advSecret) {
		t.Errorf("los logs traen el client_secret:\n%s", all)
	}
	if strings.Contains(all, "client_secret") {
		t.Errorf("los logs traen la URL con client_secret:\n%s", all)
	}
}

// Only the owner connects WhatsApp.
func TestAdvConnect_SoloElDuenoConecta(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, org := e.signup("lupita@mail.pe", "Lupita")
	c, _ := secrets.NewCipher(advKeyRaw)
	conn := channelsapp.NewConnectionService(channelsapp.ConnectionDeps{
		Numbers: channelsinfra.NewPostgresNumbers(e.m),
		Graph:   channelsinfra.NewMetaGraph("http://127.0.0.1:1", "v26.0", advAppID, advSecret),
		Sealer:  c, Tx: e.m, Now: time.Now,
	})
	for _, role := range []string{"seller", "", "Owner", "owner "} {
		_, err := conn.Connect(t.Context(), authctx.Principal{OrganizationID: org, UserID: uuid.New(), Role: role},
			channelsapp.ConnectInput{Code: "c", WABAID: "w"})
		if err == nil || !strings.Contains(err.Error(), "owner_only") {
			t.Errorf("rol %q: %v, se esperaba prohibido", role, err)
		}
	}
}
