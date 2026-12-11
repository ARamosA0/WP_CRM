package adversarial_test

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// The account of another business disconnects only that business: mine
// stays connected, announces nothing and gets no email.
func TestAdvNegocios_LaCuentaDeOtroNegocioNoDesconectaLaMia(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, a := e.signup("ana@mail.pe", "Negocio A")
	_, b := e.signup("beto@mail.pe", "Negocio B")
	e.mustConnect(rawA, "ca", num("a"))
	e.connectRaw(b, "waba-b", "pn-b", time.Now().Add(-time.Hour))

	e.receive(accountUpdates(t, removed("waba-b", time.Now().Add(-time.Minute), "PRIMARY_INACTIVITY")))

	if e.conn(a).disconnected() || e.status(rawA).Disconnected {
		t.Error("la desconexión de B desconectó a A")
	}
	if !e.conn(b).disconnected() {
		t.Error("B no quedó desconectado")
	}
	if n := e.announced("canal.desconectado", a); n != 0 {
		t.Errorf("A anunció %d desconexiones", n)
	}
	if got := e.mail.to("ana@mail.pe"); len(got) != 0 {
		t.Errorf("Ana recibió %d correos por la desconexión de B", len(got))
	}
	if got := e.mail.to("beto@mail.pe"); len(got) != 1 {
		t.Errorf("Beto recibió %d correos, se esperaba 1", len(got))
	}
}

// Two businesses connected two numbers of the same WhatsApp Business
// Account: Meta disconnects the account, both are disconnected, each owner
// gets one email about their own number only, and a business with another
// account is not touched. The reconnection of the account reconnects both.
func TestAdvNegocios_DosNegociosConLaMismaCuenta(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, a := e.signup("ana@mail.pe", "Negocio A")
	rawB, b := e.signup("beto@mail.pe", "Negocio B")
	rawC, c := e.signup("caro@mail.pe", "Negocio C")
	na := num("a")
	na.WABAID = "waba-compartida"
	na.DisplayPhoneNumber = "+51 911 111 111"
	nb := num("b")
	nb.WABAID = "waba-compartida"
	nb.DisplayPhoneNumber = "+51 922 222 222"
	e.mustConnect(rawA, "ca", na)
	e.mustConnect(rawB, "cb", nb)
	e.mustConnect(rawC, "cc", num("c"))
	t0 := time.Now().Add(time.Second)

	e.receive(accountUpdates(t, removed("waba-compartida", t0, "PRIMARY_INACTIVITY")))

	if !e.status(rawA).Disconnected || !e.status(rawB).Disconnected {
		t.Errorf("A=%+v B=%+v, se esperaba que ambos queden desconectados", e.status(rawA), e.status(rawB))
	}
	if e.status(rawC).Disconnected || e.conn(c).disconnected() {
		t.Error("C, de otra cuenta, quedó desconectado")
	}
	ma, mb := e.mail.to("ana@mail.pe"), e.mail.to("beto@mail.pe")
	if len(ma) != 1 || len(mb) != 1 {
		t.Fatalf("correos: Ana %d, Beto %d; se esperaba 1 y 1", len(ma), len(mb))
	}
	if !strings.Contains(ma[0].body, na.DisplayPhoneNumber) || strings.Contains(ma[0].body, nb.DisplayPhoneNumber) {
		t.Errorf("el correo de Ana debe nombrar solo su número: %q", ma[0].body)
	}
	if !strings.Contains(mb[0].body, nb.DisplayPhoneNumber) || strings.Contains(mb[0].body, na.DisplayPhoneNumber) {
		t.Errorf("el correo de Beto debe nombrar solo su número: %q", mb[0].body)
	}
	if n := len(e.mail.to("caro@mail.pe")); n != 0 {
		t.Errorf("Caro recibió %d correos", n)
	}

	e.receive(accountUpdates(t, reconnected("waba-compartida", t0.Add(time.Second))))
	if e.conn(a).disconnected() || e.conn(b).disconnected() {
		t.Error("la reconexión de la cuenta no reconectó a los dos negocios")
	}
	_ = a
	_ = b
}

// An echo of the phone of business B counts only for B.
func TestAdvNegocios_ElEcoDeUnNumeroSoloCuentaParaSuNegocio(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.business("A", "waba-x", "pn-a")
	b := e.business("B", "waba-x", "pn-b")
	e.receive(echoes(t, "pn-b", echo{id: "e1", ts: unix(time.Now())}))
	if e.conn(a).LastEchoAt != nil {
		t.Error("el eco del celular de B contó para A, que comparte la cuenta")
	}
	if e.conn(b).LastEchoAt == nil {
		t.Error("el eco de B no se guardó")
	}
}

// channels_account_owners goes through RLS by design; it must return only
// the ids of the businesses, and the table must stay hidden to the
// application role without a business. A business sees only its own state.
func TestAdvNegocios_LaFuncionDeCuentasNoAbreLaTabla(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, a := e.signup("ana@mail.pe", "Negocio A")
	_, b := e.signup("beto@mail.pe", "Negocio B")
	e.mustConnect(rawA, "ca", num("a"))
	e.connectRaw(b, "waba-b", "pn-b", time.Now().Add(-time.Hour))
	e.receive(accountUpdates(t, removed("waba-b", time.Now().Add(-time.Minute), "PRIMARY_INACTIVITY")))

	ctx := context.Background()
	var ids []uuid.UUID
	rows, err := e.db.App.Query(ctx, `SELECT channels_account_owners($1)`, "waba-b")
	if err != nil {
		t.Fatal(err)
	}
	ids, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil || len(ids) != 1 || ids[0] != b {
		t.Errorf("channels_account_owners(waba-b) = %v (%v), se esperaba [%s]", ids, err, b)
	}
	var n int
	if err := e.db.App.QueryRow(ctx, `SELECT count(*) FROM channels_whatsapp_numbers`).Scan(&n); err != nil || n != 0 {
		t.Errorf("sin negocio, el rol de la app ve %d números (%v), se esperaba 0", n, err)
	}
	// Other ways a caller could try to read more through the function.
	for _, arg := range []string{"%", "waba-b' OR '1'='1", "", "*"} {
		rows, err := e.db.App.Query(ctx, `SELECT channels_account_owners($1)`, arg)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if len(got) != 0 {
			t.Errorf("channels_account_owners(%q) = %v, se esperaba vacío", arg, got)
		}
	}
	if s := e.status(rawA); s.Disconnected || !s.Connected {
		t.Errorf("A ve %+v: el estado de B se filtró", s)
	}
	_ = a
}

// GET /api/channels/whatsapp without a session is 401, and the state of
// the connection is never in it.
func TestAdvNegocios_SinSesionNoSeVeElEstado(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	for _, raw := range []string{"", "x", strings.Repeat("a", 4096)} {
		rec := e.call(http.MethodGet, "/api/channels/whatsapp", "", raw)
		if rec.Code != http.StatusUnauthorized || strings.Contains(rec.Body.String(), "disconnected") {
			t.Errorf("sin sesión (%.10q) = %d %s, se esperaba 401", raw, rec.Code, rec.Body)
		}
	}
}
