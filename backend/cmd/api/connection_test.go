package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/tests/fakemeta"
)

// Story 7: the state of the connection through the API. What Meta reports
// arrives through the workers (internal/workers/connection_test.go); here
// the tests write it straight into the database. Every identifier of this
// file starts with cs so it cannot clash with the other files of the
// package.

type csConnection struct {
	Connected          bool   `json:"connected"`
	DisplayPhoneNumber string `json:"display_phone_number"`
	Disconnected       bool   `json:"disconnected"`
	PhoneIdle          bool   `json:"phone_idle"`
}

func (e *wtEnv) csStatus(t *testing.T, raw, what string) csConnection {
	t.Helper()
	rec := e.do(http.MethodGet, "/api/channels/whatsapp", "", wtWithCookie(raw))
	return csDecode(t, rec, what)
}

func csDecode(t *testing.T, rec *httptest.ResponseRecorder, what string) csConnection {
	t.Helper()
	if rec.Code != http.StatusOK {
		t.Fatalf("%s = %d (%s), want 200", what, rec.Code, rec.Body)
	}
	var c csConnection
	if err := json.Unmarshal(rec.Body.Bytes(), &c); err != nil {
		t.Fatalf("%s: body %q: %v", what, rec.Body, err)
	}
	return c
}

// csConnect connects n to the business of the session raw through Embedded
// Signup with code.
func (e *wtEnv) csConnect(t *testing.T, fake *fakemeta.Fake, raw, code string, n fakemeta.Number) *httptest.ResponseRecorder {
	t.Helper()
	fake.AddSignup(code, n)
	return e.do(http.MethodPost, "/api/channels/whatsapp/connect", chConnectBody(t, code, n), wtWithCookie(raw))
}

// csDisconnect does what the workers do when Meta disconnects org's number.
func (e *wtEnv) csDisconnect(t *testing.T, org string) {
	t.Helper()
	if _, err := e.db.Owner.Exec(t.Context(), `
		UPDATE channels_whatsapp_numbers
		SET disconnected_at = $2, disconnect_reason = 'PRIMARY_INACTIVITY', state_reported_at = $2
		WHERE organization_id = $1`, org, e.clock.Now()); err != nil {
		t.Fatalf("desconectar el número: %v", err)
	}
}

// Criterion 1: a number Meta disconnected shows as disconnected, so the
// app shows the notice with "Reconectar".
func TestConnectionState_ANumberMetaDisconnectedShowsAsDisconnected(t *testing.T) {
	e, fake := newChEnv(t)
	raw, org := e.signup(t, "ana@mail.com")
	e.csConnect(t, fake, raw, "codigo-lupita", chLupita)
	if got := e.csStatus(t, raw, "GET conectado"); got.Disconnected || got.PhoneIdle {
		t.Fatalf("recién conectado = %+v, want neither disconnected nor idle", got)
	}

	e.csDisconnect(t, org)

	got := e.csStatus(t, raw, "GET desconectado")
	want := csConnection{Connected: true, DisplayPhoneNumber: chLupita.DisplayPhoneNumber, Disconnected: true}
	if got != want {
		t.Fatalf("desconectado = %+v, want %+v", got, want)
	}
}

// Criterion 3: after 10 days without a message sent from the phone, the
// app warns; an echo makes the warning go away. The days count from the
// connection while the phone has sent nothing.
func TestConnectionState_TenDaysWithoutAMessageFromThePhoneWarns(t *testing.T) {
	e, fake := newChEnv(t)
	raw, org := e.signup(t, "ana@mail.com")
	e.csConnect(t, fake, raw, "codigo-lupita", chLupita)

	e.clock.Advance(10*24*time.Hour - time.Minute)
	if got := e.csStatus(t, raw, "GET a los 9 días"); got.PhoneIdle {
		t.Fatalf("antes de los 10 días = %+v, want no warning", got)
	}
	e.clock.Advance(time.Minute)
	if got := e.csStatus(t, raw, "GET a los 10 días"); !got.PhoneIdle || got.Disconnected {
		t.Fatalf("a los 10 días = %+v, want the warning", got)
	}

	if _, err := e.db.Owner.Exec(t.Context(),
		`UPDATE channels_whatsapp_numbers SET last_echo_at = $2 WHERE organization_id = $1`, org, e.clock.Now()); err != nil {
		t.Fatal(err)
	}
	if got := e.csStatus(t, raw, "GET tras un eco"); got.PhoneIdle {
		t.Fatalf("tras un mensaje desde el celular = %+v, want no warning", got)
	}
	e.clock.Advance(10 * 24 * time.Hour)
	if got := e.csStatus(t, raw, "GET 10 días después del eco"); !got.PhoneIdle {
		t.Fatalf("10 días después del eco = %+v, want the warning", got)
	}
}

// A disconnected number gets the notice of the disconnection, not the one
// of the 10 days.
func TestConnectionState_ADisconnectedNumberIsNotAlsoIdle(t *testing.T) {
	e, fake := newChEnv(t)
	raw, org := e.signup(t, "ana@mail.com")
	e.csConnect(t, fake, raw, "codigo-lupita", chLupita)
	e.clock.Advance(15 * 24 * time.Hour)
	e.csDisconnect(t, org)

	if got := e.csStatus(t, raw, "GET"); !got.Disconnected || got.PhoneIdle {
		t.Fatalf("desconectado = %+v, want only disconnected", got)
	}
}

// Criterion 2: the owner taps "Reconectar" and completes Embedded Signup
// again: the number is connected, and the clients and chats of the
// business stay.
func TestConnectionState_ReconnectingADisconnectedNumberKeepsTheBusinessData(t *testing.T) {
	e, fake := newChEnv(t)
	raw, org := e.signup(t, "ana@mail.com")
	e.csConnect(t, fake, raw, "codigo-lupita", chLupita)
	if _, err := e.db.Owner.Exec(t.Context(), `
		INSERT INTO leads_clients (id, organization_id, whatsapp_id, profile_name, created_at, last_contact_at)
		VALUES (gen_random_uuid(), $1, 'PE.1349', 'Rosa Quispe', now(), now())`, org); err != nil {
		t.Fatalf("crear un cliente: %v", err)
	}
	e.clock.Advance(15 * 24 * time.Hour)
	e.csDisconnect(t, org)

	got := csDecode(t, e.csConnect(t, fake, raw, "codigo-reconectar", chLupita), "POST connect para reconectar")
	want := csConnection{Connected: true, DisplayPhoneNumber: chLupita.DisplayPhoneNumber}
	if got != want {
		t.Fatalf("al reconectar = %+v, want %+v", got, want)
	}
	if after := e.csStatus(t, raw, "GET tras reconectar"); after != want {
		t.Fatalf("tras reconectar = %+v, want %+v", after, want)
	}
	if n := e.count(t, `SELECT count(*) FROM leads_clients WHERE organization_id = $1`, org); n != 1 {
		t.Fatalf("clientes tras reconectar = %d, want 1", n)
	}
	if tokens := fake.IssuedTokens(); len(tokens) != 2 {
		t.Fatalf("Meta entregó %d tokens, want 2 (uno por conexión)", len(tokens))
	} else if n := e.count(t, `SELECT count(*) FROM channels_whatsapp_numbers
		WHERE position(convert_to($1, 'UTF8') in access_token) > 0`, tokens[1]); n != 0 {
		t.Fatal("el token nuevo de Meta quedó guardado en claro")
	}
}

// The owner may reconnect with another number (Meta disconnects a number
// that changed), but not with one another business connected.
func TestConnectionState_ReconnectingWithANumberOfAnotherBusinessIsRefused(t *testing.T) {
	e, fake := newChEnv(t)
	ana, org := e.signup(t, "ana@mail.com")
	beto, _ := e.signup(t, "beto@mail.com")
	e.csConnect(t, fake, ana, "codigo-ana", chLupita)
	julio := fakemeta.Number{WABAID: "waba-julio", PhoneNumberID: "pn-julio", DisplayPhoneNumber: "+51 922 222 222", VerifiedName: "Bodega Don Julio"}
	e.csConnect(t, fake, beto, "codigo-beto", julio)
	e.csDisconnect(t, org)

	wtAssertError(t, e.csConnect(t, fake, ana, "codigo-ana-2", julio),
		http.StatusConflict, "channels.number_taken", "POST connect de Ana con el número de Beto")
	if got := e.csStatus(t, ana, "GET de Ana"); !got.Disconnected || got.DisplayPhoneNumber != chLupita.DisplayPhoneNumber {
		t.Fatalf("Ana = %+v, want her number still disconnected", got)
	}

	nuevo := fakemeta.Number{WABAID: "waba-lupita-2", PhoneNumberID: "pn-lupita-2", DisplayPhoneNumber: "+51 933 333 333", VerifiedName: "Zapatería Lupita"}
	if got := csDecode(t, e.csConnect(t, fake, ana, "codigo-ana-3", nuevo), "POST connect de Ana con otro número"); got.Disconnected || got.DisplayPhoneNumber != nuevo.DisplayPhoneNumber {
		t.Fatalf("Ana con su número nuevo = %+v, want connected with %s", got, nuevo.DisplayPhoneNumber)
	}
}
