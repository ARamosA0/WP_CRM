package main

import (
	"encoding/base64"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/config"
	"github.com/ARamosA0/WP_CRM/backend/tests/fakemeta"
)

// The WhatsApp connection through the API, against a fake Graph API. Every
// identifier of this file starts with ch so it cannot clash with the other
// files of the package.

const (
	chAppID     = "1234567890"
	chConfigID  = "9876543210"
	chAppSecret = "secreto-de-la-app-de-prueba" //nolint:gosec // G101: fake secret of the tests.
)

// chKey is the token encryption key of the tests: 32 bytes in base64.
var chKey = base64.StdEncoding.EncodeToString([]byte("0123456789abcdef0123456789abcdef"))

// chLupita is the number of Zapatería Lupita as Meta knows it.
var chLupita = fakemeta.Number{
	WABAID:             "waba-lupita",
	PhoneNumberID:      "pn-lupita",
	DisplayPhoneNumber: "+51 987 654 321",
	VerifiedName:       "Zapatería Lupita",
}

// newChEnv builds the API with the Meta app of the tests pointed at a fake
// Graph API.
func newChEnv(t *testing.T) (*wtEnv, *fakemeta.Fake) {
	t.Helper()
	fake := fakemeta.New(chAppID, chAppSecret)
	graph := httptest.NewServer(fake.Handler())
	t.Cleanup(graph.Close)
	e := newWtEnv(t, func(cfg *config.Config) {
		cfg.MetaAppID = chAppID
		cfg.MetaConfigID = chConfigID
		cfg.MetaAppSecret = chAppSecret
		cfg.MetaGraphURL = graph.URL
		cfg.MetaGraphVersion = "v26.0"
		cfg.TokenEncryptionKey = chKey
	})
	return e, fake
}

type chConnection struct {
	Connected          bool   `json:"connected"`
	DisplayPhoneNumber string `json:"display_phone_number"`
	VerifiedName       string `json:"verified_name"`
}

func chDecodeConnection(t *testing.T, rec *httptest.ResponseRecorder, what string) chConnection {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%s = %d (%s), want 200", what, rec.Code, rec.Body)
	}
	var c chConnection
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatalf("%s: body %q: %v", what, rec.Body, err)
	}
	return c
}

func chConnectBody(t *testing.T, code string, n fakemeta.Number) string {
	t.Helper()
	return wtJSON(t, map[string]string{"code": code, "waba_id": n.WABAID, "phone_number_id": n.PhoneNumberID})
}

// The browser loads the Facebook SDK with the app id and opens Embedded
// Signup with the configuration id; the API hands them over, so one build
// of the app serves every environment.
func TestChannels_SetupGivesTheMetaAppOfTheEnvironment(t *testing.T) {
	e, _ := newChEnv(t)
	raw, _ := e.signup(t, "ana@mail.com")

	rec := e.do(http.MethodGet, "/api/channels/whatsapp/setup", "", wtWithCookie(raw))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/channels/whatsapp/setup = %d (%s), want 200", rec.Code, rec.Body)
	}
	var got map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("body %q: %v", rec.Body, err)
	}
	want := map[string]string{"app_id": chAppID, "config_id": chConfigID, "graph_version": "v26.0"}
	if len(got) != len(want) || got["app_id"] != want["app_id"] || got["config_id"] != want["config_id"] || got["graph_version"] != want["graph_version"] {
		t.Fatalf("setup = %v, want %v", got, want)
	}

	if rec := e.do(http.MethodGet, "/api/channels/whatsapp/setup", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("sin sesión = %d, want 401", rec.Code)
	}
}

// Criterion 1: the owner completes Embedded Signup and NIMBRA shows the
// number as connected. The API exchanges the code for the business token,
// keeps it encrypted, and subscribes the app to the number's webhooks.
func TestChannels_ConnectExchangesTheCodeSubscribesAndShowsTheNumber(t *testing.T) {
	e, fake := newChEnv(t)
	raw, _ := e.signup(t, "ana@mail.com")

	before := chDecodeConnection(t, e.do(http.MethodGet, "/api/channels/whatsapp", "", wtWithCookie(raw)), "GET antes de conectar")
	if before != (chConnection{}) {
		t.Fatalf("antes de conectar = %+v, want not connected", before)
	}

	fake.AddSignup("codigo-lupita", chLupita)
	got := chDecodeConnection(t, e.do(http.MethodPost, "/api/channels/whatsapp/connect",
		chConnectBody(t, "codigo-lupita", chLupita), wtWithCookie(raw)), "POST connect")
	want := chConnection{Connected: true, DisplayPhoneNumber: "+51 987 654 321", VerifiedName: "Zapatería Lupita"}
	if got != want {
		t.Fatalf("connect = %+v, want %+v", got, want)
	}
	if after := chDecodeConnection(t, e.do(http.MethodGet, "/api/channels/whatsapp", "", wtWithCookie(raw)), "GET después"); after != want {
		t.Fatalf("después de conectar = %+v, want %+v", after, want)
	}
	if !fake.Subscribed(chLupita.WABAID) {
		t.Fatal("la app no se suscribió a los webhooks de la cuenta de WhatsApp Business")
	}
	tokens := fake.IssuedTokens()
	if len(tokens) != 1 {
		t.Fatalf("Meta entregó %d tokens, want 1", len(tokens))
	}
	if n := e.count(t, `select count(*) from channels_whatsapp_numbers where position(convert_to($1, 'UTF8') in access_token) > 0`, tokens[0]); n != 0 {
		t.Fatal("el token de Meta quedó guardado en claro")
	}
}

// Criterion 1: if the connection fails the app says so and the owner can
// try again. The code of Embedded Signup expires in minutes and works once.
func TestChannels_ConnectWithACodeMetaRejectsFailsAndCanBeRetried(t *testing.T) {
	e, fake := newChEnv(t)
	raw, _ := e.signup(t, "ana@mail.com")

	wtAssertError(t, e.do(http.MethodPost, "/api/channels/whatsapp/connect",
		chConnectBody(t, "codigo-vencido", chLupita), wtWithCookie(raw)),
		http.StatusBadRequest, "channels.connection_failed", "POST connect con un código que Meta rechaza")
	if got := chDecodeConnection(t, e.do(http.MethodGet, "/api/channels/whatsapp", "", wtWithCookie(raw)), "GET tras el fallo"); got.Connected {
		t.Fatalf("tras el fallo = %+v, want not connected", got)
	}
	if fake.Subscribed(chLupita.WABAID) {
		t.Fatal("la app se suscribió aunque la conexión falló")
	}

	fake.AddSignup("codigo-nuevo", chLupita)
	if got := chDecodeConnection(t, e.do(http.MethodPost, "/api/channels/whatsapp/connect",
		chConnectBody(t, "codigo-nuevo", chLupita), wtWithCookie(raw)), "POST connect al reintentar"); !got.Connected {
		t.Fatalf("al reintentar = %+v, want connected", got)
	}
}

// Out of scope: more than one number per business. A second number is
// refused and the first one stays.
func TestChannels_ABusinessWithANumberCannotConnectAnother(t *testing.T) {
	e, fake := newChEnv(t)
	raw, _ := e.signup(t, "ana@mail.com")
	fake.AddSignup("codigo-lupita", chLupita)
	chDecodeConnection(t, e.do(http.MethodPost, "/api/channels/whatsapp/connect",
		chConnectBody(t, "codigo-lupita", chLupita), wtWithCookie(raw)), "primer POST connect")

	otro := fakemeta.Number{WABAID: "waba-otro", PhoneNumberID: "pn-otro", DisplayPhoneNumber: "+51 911 111 111", VerifiedName: "Otro"}
	fake.AddSignup("codigo-otro", otro)
	wtAssertError(t, e.do(http.MethodPost, "/api/channels/whatsapp/connect",
		chConnectBody(t, "codigo-otro", otro), wtWithCookie(raw)),
		http.StatusConflict, "channels.already_connected", "segundo POST connect")
	got := chDecodeConnection(t, e.do(http.MethodGet, "/api/channels/whatsapp", "", wtWithCookie(raw)), "GET")
	if got.DisplayPhoneNumber != chLupita.DisplayPhoneNumber {
		t.Fatalf("número conectado = %q, want the first one %q", got.DisplayPhoneNumber, chLupita.DisplayPhoneNumber)
	}
}

// Embedded Signup usually reports the phone_number_id, but not always: the
// API then finds the number of the WhatsApp Business Account.
func TestChannels_ConnectWithoutPhoneNumberIDFindsItInTheAccount(t *testing.T) {
	e, fake := newChEnv(t)
	raw, _ := e.signup(t, "ana@mail.com")
	fake.AddSignup("codigo-lupita", chLupita)

	body := wtJSON(t, map[string]string{"code": "codigo-lupita", "waba_id": chLupita.WABAID})
	got := chDecodeConnection(t, e.do(http.MethodPost, "/api/channels/whatsapp/connect", body, wtWithCookie(raw)), "POST connect sin phone_number_id")
	want := chConnection{Connected: true, DisplayPhoneNumber: "+51 987 654 321", VerifiedName: "Zapatería Lupita"}
	if got != want {
		t.Fatalf("connect = %+v, want %+v", got, want)
	}
	if n := e.count(t, `select count(*) from channels_whatsapp_numbers where phone_number_id = $1`, chLupita.PhoneNumberID); n != 1 {
		t.Fatalf("números con phone_number_id %q = %d, want 1", chLupita.PhoneNumberID, n)
	}
}

// The API refuses to start without the Meta app or the token key, before
// it opens the database or listens.
func TestRun_FailsWithoutMetaConnectVariables(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://app_login@127.0.0.1:1/wacrm?connect_timeout=1")
	t.Setenv("PUBLIC_ORIGIN", "http://localhost:8088")
	t.Setenv("HTTP_ADDR", "127.0.0.1:0")
	for _, name := range []string{"META_APP_ID", "META_CONFIG_ID", "META_APP_SECRET", "TOKEN_ENCRYPTION_KEY"} {
		t.Setenv(name, "")
	}
	err := run(slog.New(slog.DiscardHandler))
	if err == nil {
		t.Fatal("run() = nil without the Meta variables")
	}
	for _, name := range []string{"META_APP_ID", "META_CONFIG_ID", "META_APP_SECRET", "TOKEN_ENCRYPTION_KEY"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %s", err, name)
		}
	}
}

// A number connected to one business cannot be connected to another.
func TestChannels_ANumberConnectedToABusinessCannotJoinAnother(t *testing.T) {
	e, fake := newChEnv(t)
	ana, _ := e.signup(t, "ana@mail.com")
	beto, _ := e.signup(t, "beto@mail.com")
	fake.AddSignup("codigo-ana", chLupita)
	chDecodeConnection(t, e.do(http.MethodPost, "/api/channels/whatsapp/connect",
		chConnectBody(t, "codigo-ana", chLupita), wtWithCookie(ana)), "POST connect de Ana")

	fake.AddSignup("codigo-beto", chLupita)
	wtAssertError(t, e.do(http.MethodPost, "/api/channels/whatsapp/connect",
		chConnectBody(t, "codigo-beto", chLupita), wtWithCookie(beto)),
		http.StatusConflict, "channels.number_taken", "POST connect de Beto con el número de Ana")
}
