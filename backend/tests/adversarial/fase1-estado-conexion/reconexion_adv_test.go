package adversarial_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// disconnect makes Meta disconnect the account wabaID, through the
// receptor and the workers. Its time is a little in the future, so it
// counts as the time it is processed: after any connection made before.
func (e *env) disconnect(wabaID string) {
	e.t.Helper()
	e.receive(accountUpdates(e.t, removed(wabaID, time.Now().Add(5*time.Second), "PRIMARY_INACTIVITY")))
}

// tokenOf opens the token NIMBRA keeps for org.
func (e *env) tokenOf(org uuid.UUID) string {
	e.t.Helper()
	tok, err := e.cipher.Open(e.conn(org).Token, org)
	if err != nil {
		e.t.Fatalf("abrir el token: %v", err)
	}
	return string(tok)
}

// tokenRecorder is a gate that records the token Meta gives for each code.
type tokenRecorder struct {
	mu     sync.Mutex
	byCode map[string]string
}

func (tr *tokenRecorder) gate(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if !strings.HasSuffix(r.URL.Path, "/oauth/access_token") {
		next.ServeHTTP(w, r)
		return
	}
	rec := httptest.NewRecorder()
	next.ServeHTTP(rec, r)
	var b struct {
		AccessToken string `json:"access_token"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &b)
	tr.mu.Lock()
	tr.byCode[r.URL.Query().Get("code")] = b.AccessToken
	tr.mu.Unlock()
	for k, v := range rec.Header() {
		w.Header()[k] = v
	}
	w.WriteHeader(rec.Code)
	_, _ = w.Write(rec.Body.Bytes())
}

// Only the owner reconnects: a seller of the business gets 403 and the
// number stays disconnected (the seller still sees that it is).
func TestAdvReconexion_UnVendedorNoReconecta(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c1", num("a"))
	e.disconnect("waba-a")
	// Lupita becomes a seller; another person owns the business.
	e.exec(`UPDATE memberships SET role = 'seller' WHERE organization_id = $1`, org)
	e.member(org, "owner", "Dueña Nueva", "duena@mail.pe")

	rec := e.connect(raw, "c2", num("a"))
	if rec.Code != http.StatusForbidden || errCode(rec) != "channels.owner_only" {
		t.Errorf("reconectar como vendedor = %d %s, se esperaba 403 channels.owner_only", rec.Code, rec.Body)
	}
	if s := e.status(raw); !s.Disconnected {
		t.Errorf("el vendedor ve %+v, se esperaba disconnected", s)
	}
	if !e.conn(org).disconnected() {
		t.Error("un vendedor reconectó el número")
	}
}

// A number that is not disconnected cannot be "reconnected": 409, and the
// number, the token and the time of the connection stay.
func TestAdvReconexion_SinDesconexionEs409YNoTocaNada(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c1", num("a"))
	before := e.conn(org)
	for i, n := range []string{"a", "b"} {
		rec := e.connect(raw, "otro-"+n, num(n))
		if rec.Code != http.StatusConflict || errCode(rec) != "channels.already_connected" {
			t.Errorf("intento %d = %d %s, se esperaba 409 channels.already_connected", i, rec.Code, rec.Body)
		}
	}
	after := e.conn(org)
	if after.PhoneNumberID != before.PhoneNumberID || string(after.Token) != string(before.Token) || !after.ConnectedAt.Equal(before.ConnectedAt) {
		t.Errorf("el número cambió sin estar desconectado: %+v → %+v", before.PhoneNumberID, after.PhoneNumberID)
	}
}

// Reconnecting needs a session and the app's origin.
func TestAdvReconexion_SinSesionUOtroOrigen(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c1", num("a"))
	e.disconnect("waba-a")
	e.fake.AddSignup("c2", num("a"))
	body := `{"code":"c2","waba_id":"waba-a","phone_number_id":"pn-a"}`

	if rec := e.call(http.MethodPost, "/api/channels/whatsapp/connect", body, ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("sin sesión = %d %s, se esperaba 401", rec.Code, rec.Body)
	}
	for _, origin := range []string{"", "https://evil.example", appOrigin + ".evil.example", "null", strings.ToUpper(appOrigin)} {
		r := httptest.NewRequest(http.MethodPost, "/api/channels/whatsapp/connect", strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		r.Header.Set("Cookie", cookieName+"="+raw)
		rec := httptest.NewRecorder()
		e.api.ServeHTTP(rec, r)
		if rec.Code != http.StatusForbidden {
			t.Errorf("Origin %q = %d %s, se esperaba 403", origin, rec.Code, rec.Body)
		}
	}
	if !e.conn(org).disconnected() {
		t.Error("una petición sin sesión o de otro origen reconectó el número")
	}
}

// The owner may reconnect with another number, but not with one another
// business connected, even if Meta disconnected that one too.
func TestAdvReconexion_ConElNumeroDeOtroNegocioAunqueEsteDesconectado(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, a := e.signup("ana@mail.pe", "Negocio A")
	rawB, b := e.signup("beto@mail.pe", "Negocio B")
	e.mustConnect(rawA, "ca", num("a"))
	e.mustConnect(rawB, "cb", num("b"))
	e.disconnect("waba-a")
	e.disconnect("waba-b")

	rec := e.connect(rawA, "ca2", num("b"))
	if rec.Code != http.StatusConflict || errCode(rec) != "channels.number_taken" {
		t.Errorf("A con el número de B = %d %s, se esperaba 409 channels.number_taken", rec.Code, rec.Body)
	}
	if got := e.conn(a); got.PhoneNumberID != "pn-a" || !got.disconnected() {
		t.Errorf("A = %+v, se esperaba su número, desconectado", got.PhoneNumberID)
	}
	if got := e.conn(b); got.PhoneNumberID != "pn-b" || !got.disconnected() {
		t.Errorf("B = %+v, se esperaba su número, desconectado", got.PhoneNumberID)
	}
}

// Reconnecting through the app is the change from disconnected to
// connected: like the reconnection Meta reports, it is announced
// (canal.conectado), once.
func TestAdvReconexion_PorLaAppSeAnunciaCanalConectado(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c1", num("a"))
	e.disconnect("waba-a")

	e.mustConnect(raw, "c2", num("a"))
	_ = e.pump()

	if s := e.status(raw); s.Disconnected || !s.Connected {
		t.Fatalf("tras reconectar = %+v", s)
	}
	if n := e.announced("canal.conectado", org); n != 1 {
		t.Errorf("canal.conectado anunciado %d veces al reconectar desde la app, se esperaba 1", n)
	}
}

// After reconnecting, a disconnection of before that Meta delivers late
// (again, or written as another event) does not disconnect the number.
func TestAdvReconexion_UnaDesconexionViejaQueLlegaDespuesNoDesconecta(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c1", num("a"))
	time.Sleep(1100 * time.Millisecond)
	t0 := time.Now()
	e.receive(accountUpdates(t, removed("waba-a", t0, "PRIMARY_INACTIVITY")))
	if !e.conn(org).disconnected() {
		t.Fatal("preparación: no quedó desconectado")
	}
	time.Sleep(1100 * time.Millisecond)
	e.mustConnect(raw, "c2", num("a"))

	e.receive(accountUpdates(t, offboarded("waba-a", t0), removed("waba-a", t0, "PRIMARY_INACTIVITY")))
	if e.conn(org).disconnected() {
		t.Error("una desconexión anterior a la reconexión volvió a desconectar el número")
	}
	if n := len(e.mail.to("lupita@mail.pe")); n != 1 {
		t.Errorf("%d correos, se esperaba 1", n)
	}
}

// Reconnecting with a number of another account: what Meta says of the old
// account or the old phone no longer touches the business, the chats of
// before stay, and the clients now write to the new number.
func TestAdvReconexion_ConOtroNumeroLaCuentaViejaYaNoCuenta(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c1", num("a"))
	e.receive(mustJSON(t, map[string]any{"object": "whatsapp_business_account", "entry": []any{
		messageEntry("pn-a", "wamid.antes", "Hola, antes", time.Now().Add(-time.Minute)),
	}}))
	e.disconnect("waba-a")
	time.Sleep(1100 * time.Millisecond)
	e.mustConnect(raw, "c2", num("nuevo"))

	later := time.Now().Add(time.Second)
	e.receive(accountUpdates(t, offboarded("waba-a", later), removed("waba-a", later, "PRIMARY_INACTIVITY")))
	e.receive(echoes(t, "pn-a", echo{id: "eco-viejo", ts: unix(time.Now())}))
	e.receive(mustJSON(t, map[string]any{"object": "whatsapp_business_account", "entry": []any{
		messageEntry("pn-nuevo", "wamid.despues", "Hola, después", time.Now()),
	}}))

	got := e.conn(org)
	if got.disconnected() || got.PhoneNumberID != "pn-nuevo" {
		t.Errorf("conexión = %s desconectada=%v; la cuenta vieja la tocó", got.PhoneNumberID, got.disconnected())
	}
	if got.LastEchoAt != nil {
		t.Errorf("el eco del celular viejo contó para el número nuevo: %v", got.LastEchoAt)
	}
	if texts := e.texts(org); len(texts) != 2 {
		t.Errorf("mensajes = %q, se esperaban el de antes y el de después", texts)
	}
}

// Two reconnections at once (two tabs): one wins, the other gets 409, and
// NIMBRA keeps the number and the token of the one that won.
func TestAdvReconexion_DosALaVez(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c0", num("a"))
	e.disconnect("waba-a")
	tr := &tokenRecorder{byCode: map[string]string{}}
	e.setGate(tr.gate)
	e.fake.AddSignup("c1", num("a"))
	e.fake.AddSignup("c2", num("b"))

	var wg sync.WaitGroup
	recs := make([]*httptest.ResponseRecorder, 2)
	reqs := []struct{ code, id string }{{"c1", "a"}, {"c2", "b"}}
	for i, c := range reqs {
		wg.Go(func() {
			n := num(c.id)
			recs[i] = e.call(http.MethodPost, "/api/channels/whatsapp/connect",
				toJSON(t, map[string]string{"code": c.code, "waba_id": n.WABAID, "phone_number_id": n.PhoneNumberID}), raw)
		})
	}
	wg.Wait()
	winner := -1
	for i, r := range recs {
		switch {
		case r.Code == http.StatusOK:
			if winner >= 0 {
				t.Errorf("las dos reconexiones dieron 200")
			}
			winner = i
		case r.Code == http.StatusConflict && errCode(r) == "channels.already_connected":
		default:
			t.Errorf("respuesta %d = %d %s", i, r.Code, r.Body)
		}
	}
	if winner < 0 {
		t.Fatalf("ninguna reconexión ganó: %s / %s", recs[0].Body, recs[1].Body)
	}
	got := e.conn(org)
	if got.PhoneNumberID != "pn-"+reqs[winner].id || got.disconnected() {
		t.Errorf("quedó %s (desconectado=%v), se esperaba el número de la que ganó (pn-%s)", got.PhoneNumberID, got.disconnected(), reqs[winner].id)
	}
	tr.mu.Lock()
	want := tr.byCode[reqs[winner].code]
	tr.mu.Unlock()
	if tok := e.tokenOf(org); tok != want {
		t.Errorf("token guardado %q, se esperaba el de la reconexión que ganó %q", tok, want)
	}
}

// The owner finishes Embedded Signup to reconnect while Meta's
// ACCOUNT_RECONNECTED of the same account arrives and is applied first. The
// owner did reconnect (Meta gave a new token, maybe for another number they
// chose): the app must not answer that the business already has a number,
// and NIMBRA must keep what the owner chose.
func TestAdvReconexion_MientrasLlegaLaReconexionDeMeta(t *testing.T) {
	for _, c := range []struct{ name, id string }{{"mismo número", "a"}, {"otro número", "b"}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			e := newEnv(t)
			raw, org := e.signup("lupita@mail.pe", "Lupita")
			e.mustConnect(raw, "c0", num("a"))
			e.disconnect("waba-a")
			time.Sleep(1100 * time.Millisecond)

			entered := make(chan struct{})
			release := make(chan struct{})
			tr := &tokenRecorder{byCode: map[string]string{}}
			var once sync.Once
			e.setGate(func(w http.ResponseWriter, r *http.Request, next http.Handler) {
				if strings.HasSuffix(r.URL.Path, "/oauth/access_token") {
					once.Do(func() { close(entered) })
					<-release
				}
				tr.gate(w, r, next)
			})
			e.fake.AddSignup("c1", num(c.id))
			done := make(chan *httptest.ResponseRecorder)
			go func() {
				n := num(c.id)
				done <- e.call(http.MethodPost, "/api/channels/whatsapp/connect",
					toJSON(t, map[string]string{"code": "c1", "waba_id": n.WABAID, "phone_number_id": n.PhoneNumberID}), raw)
			}()
			<-entered
			e.receive(accountUpdates(t, reconnected("waba-a", time.Now())))
			close(release)
			rec := <-done

			if rec.Code != http.StatusOK {
				t.Errorf("el dueño terminó de reconectar y recibió %d %s, se esperaba 200", rec.Code, rec.Body)
			}
			got := e.conn(org)
			if got.PhoneNumberID != "pn-"+c.id {
				t.Errorf("quedó %s, se esperaba el número que eligió el dueño (pn-%s)", got.PhoneNumberID, c.id)
			}
			tr.mu.Lock()
			want := tr.byCode["c1"]
			tr.mu.Unlock()
			if tok := e.tokenOf(org); tok != want {
				t.Errorf("NIMBRA se quedó con el token viejo, no con el que Meta acaba de dar")
			}
		})
	}
}

// The owner is reconnecting when Meta reports another disconnection of the
// same disconnected number: the reconnection still wins and the number
// ends connected, with one email in total.
func TestAdvReconexion_MientrasLlegaOtraDesconexion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c0", num("a"))
	e.disconnect("waba-a")
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	e.setGate(func(w http.ResponseWriter, r *http.Request, next http.Handler) {
		if strings.HasSuffix(r.URL.Path, "/oauth/access_token") {
			once.Do(func() { close(entered) })
			<-release
		}
		next.ServeHTTP(w, r)
	})
	e.fake.AddSignup("c1", num("a"))
	done := make(chan *httptest.ResponseRecorder)
	go func() {
		done <- e.call(http.MethodPost, "/api/channels/whatsapp/connect", `{"code":"c1","waba_id":"waba-a","phone_number_id":"pn-a"}`, raw)
	}()
	<-entered
	e.receive(accountUpdates(t, offboarded("waba-a", time.Now())))
	close(release)
	if rec := <-done; rec.Code != http.StatusOK {
		t.Fatalf("reconectar = %d %s", rec.Code, rec.Body)
	}
	if e.conn(org).disconnected() {
		t.Error("el número quedó desconectado tras reconectar")
	}
	if n := len(e.mail.to("lupita@mail.pe")); n != 1 {
		t.Errorf("%d correos, se esperaba 1", n)
	}
}
