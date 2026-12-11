package adversarial_test

import (
	"testing"
	"time"
)

// Meta writes the time of an account_update in whole seconds. A
// disconnection and a reconnection of the same second may arrive in any
// order: the state NIMBRA ends in must not depend on the order of arrival
// (two businesses get the same two reports, each in one order).
func TestAdvOrden_MismoSegundoElResultadoNoDependeDelOrdenDeLlegada(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.business("A", "waba-a", "pn-a")
	b := e.business("B", "waba-b", "pn-b")
	t0 := time.Now().Add(-10 * time.Minute).Truncate(time.Second)

	e.receive(accountUpdates(t, removed("waba-a", t0, "PRIMARY_INACTIVITY")))
	e.receive(accountUpdates(t, reconnected("waba-a", t0)))

	e.receive(accountUpdates(t, reconnected("waba-b", t0)))
	e.receive(accountUpdates(t, removed("waba-b", t0, "PRIMARY_INACTIVITY")))

	if ca, cb := e.conn(a).disconnected(), e.conn(b).disconnected(); ca != cb {
		t.Errorf("mismos reportes, distinto orden: A desconectado=%v, B desconectado=%v", ca, cb)
	}
}

// A reconnection older than the disconnection already applied changes
// nothing and announces nothing.
func TestAdvOrden_UnaReconexionMasViejaQueLaDesconexionSeIgnora(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	org := e.business("Lupita", "waba-a", "pn-a")
	t0 := time.Now().Add(-10 * time.Minute)
	e.receive(accountUpdates(t, removed("waba-a", t0, "PRIMARY_INACTIVITY")))
	e.receive(accountUpdates(t, reconnected("waba-a", t0.Add(-5*time.Minute))))
	if !e.conn(org).disconnected() {
		t.Error("una reconexión vieja que llegó tarde reconectó el número")
	}
	if n := e.announced("canal.conectado", org); n != 0 {
		t.Errorf("canal.conectado anunciado %d veces, se esperaban 0", n)
	}
}

// A burst of reports, one notification each, in any order: NIMBRA ends in
// the state of the newest one, announces only the real changes and sends
// one email per disconnection it applies.
func TestAdvOrden_RafagaDesordenadaTerminaEnElUltimoEstado(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, org := e.signup("lupita@mail.pe", "Lupita")
	e.connectRaw(org, "waba-a", "pn-a", time.Now().Add(-time.Hour))
	t0 := time.Now().Add(-30 * time.Minute).Truncate(time.Second)
	for _, u := range []update{
		reconnected("waba-a", t0.Add(2*time.Minute)),
		removed("waba-a", t0.Add(3*time.Minute), "PRIMARY_INACTIVITY"),
		removed("waba-a", t0.Add(time.Minute), "PRIMARY_INACTIVITY"),
		offboarded("waba-a", t0),
		reconnected("waba-a", t0.Add(time.Minute)),
		offboarded("waba-a", t0.Add(3*time.Minute)),
	} {
		e.receive(accountUpdates(t, u))
	}
	got := e.conn(org)
	if !got.disconnected() || !got.DisconnectedAt.Equal(t0.Add(3*time.Minute)) {
		t.Errorf("estado final = desconectado en %v, se esperaba desconectado en %v", got.DisconnectedAt, t0.Add(3*time.Minute))
	}
	if d, c := e.announced("canal.desconectado", org), e.announced("canal.conectado", org); d != 1 || c != 0 {
		t.Errorf("anunciados: %d desconexiones y %d conexiones, se esperaba 1 y 0", d, c)
	}
	if n := len(e.mail.to("lupita@mail.pe")); n != 1 {
		t.Errorf("%d correos, se esperaba 1", n)
	}
}

// Several reports in one notification, newest first: the older ones are
// ignored.
func TestAdvOrden_VariosReportesEnUnaNotificacion(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.business("A", "waba-a", "pn-a")
	b := e.business("B", "waba-b", "pn-b")
	t0 := time.Now().Add(-30 * time.Minute).Truncate(time.Second)
	e.receive(accountUpdates(t,
		removed("waba-a", t0.Add(2*time.Minute), "PRIMARY_INACTIVITY"),
		reconnected("waba-a", t0.Add(time.Minute)),
		offboarded("waba-a", t0),
		reconnected("waba-b", t0.Add(2*time.Minute)),
		removed("waba-b", t0.Add(time.Minute), "PRIMARY_INACTIVITY"),
	))
	if got := e.conn(a); !got.disconnected() || !got.DisconnectedAt.Equal(t0.Add(2*time.Minute)) {
		t.Errorf("A = desconectado en %v, se esperaba %v", got.DisconnectedAt, t0.Add(2*time.Minute))
	}
	if e.conn(b).disconnected() {
		t.Error("B quedó desconectado por un reporte más viejo que su reconexión")
	}
}

// Meta delivers the same disconnection again (same body, or the same
// report written another way): one change, one announcement, one email.
func TestAdvOrden_LaMismaDesconexionRepetidaAvisaUnaVez(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	_, org := e.signup("lupita@mail.pe", "Lupita")
	e.connectRaw(org, "waba-a", "pn-a", time.Now().Add(-time.Hour))
	t0 := time.Now().Add(-10 * time.Minute)
	body := accountUpdates(t, removed("waba-a", t0, "PRIMARY_INACTIVITY"))
	e.receive(body)
	e.receive(body)
	for _, owner := range []string{"otro-1", "otro-2", "otro-3"} {
		u := removed("waba-a", t0, "PRIMARY_INACTIVITY")
		u.value["waba_info"].(map[string]any)["owner_business_id"] = owner
		e.receive(accountUpdates(t, u))
	}
	e.receive(accountUpdates(t, offboarded("waba-a", t0)))
	if n := e.announced("canal.desconectado", org); n != 1 {
		t.Errorf("canal.desconectado anunciado %d veces, se esperaba 1", n)
	}
	if n := len(e.mail.to("lupita@mail.pe")); n != 1 {
		t.Errorf("%d correos, se esperaba 1", n)
	}
}

// Two notifications processed by the workers in the same batch (in
// parallel): a disconnection and a later reconnection end connected,
// whichever is taken first.
func TestAdvOrden_DosNotificacionesEnElMismoLote(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	a := e.business("A", "waba-a", "pn-a")
	b := e.business("B", "waba-b", "pn-b")
	t0 := time.Now().Add(-10 * time.Minute).Truncate(time.Second)
	e.deliver(accountUpdates(t, removed("waba-a", t0, "PRIMARY_INACTIVITY")))
	e.deliver(accountUpdates(t, reconnected("waba-a", t0.Add(time.Second))))
	e.deliver(accountUpdates(t, reconnected("waba-b", t0.Add(time.Second))))
	e.deliver(accountUpdates(t, removed("waba-b", t0, "PRIMARY_INACTIVITY")))
	if err := e.pump(); err != nil {
		t.Fatal(err)
	}
	if e.conn(a).disconnected() || e.conn(b).disconnected() {
		t.Errorf("A desconectado=%v, B desconectado=%v; se esperaba que ambos terminen conectados",
			e.conn(a).disconnected(), e.conn(b).disconnected())
	}
}

// Meta writes whole seconds and NIMBRA keeps the connection with
// microseconds. A disconnection Meta makes a moment after the owner
// (re)connects, in the same second, carries that second, which is before
// the connection: NIMBRA must not lose it (warning wrongly is fixed by
// reconnecting; not warning leaves the business without messages).
func TestAdvOrden_UnaDesconexionEnElMismoSegundoDeLaConexionNoSePierde(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	// Connect late in a second, so the disconnection fits in the same one.
	for time.Now().Nanosecond() < 300_000_000 || time.Now().Nanosecond() > 600_000_000 {
		time.Sleep(10 * time.Millisecond)
	}
	e.mustConnect(raw, "c1", num("a"))
	connected := e.conn(org).ConnectedAt
	at := time.Now()
	if at.Unix() != connected.Unix() {
		t.Skipf("la conexión cruzó el segundo (%v → %v)", connected, at)
	}
	e.receive(accountUpdates(t, removed("waba-a", at, "PRIMARY_INACTIVITY")))
	if !e.conn(org).disconnected() {
		t.Errorf("conectado en %v y desconectado por Meta en el segundo %v: la desconexión se ignoró",
			connected.Format("15:04:05.000"), time.Unix(at.Unix(), 0).Format("15:04:05"))
	}
}
