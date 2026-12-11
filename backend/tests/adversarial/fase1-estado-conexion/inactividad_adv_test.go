package adversarial_test

import (
	"testing"
	"time"

	"github.com/ARamosA0/WP_CRM/backend/internal/modules/channels/domain"
)

const tenDays = 10 * 24 * time.Hour

// The exact limit of the 10 days, through the API: a minute before there is
// no warning, a second after there is.
func TestAdvInactividad_ElLimiteExactoDeLosDiezDias(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c1", num("a"))

	e.exec(`UPDATE channels_whatsapp_numbers SET connected_at = now() - interval '10 days' + interval '1 minute' WHERE organization_id = $1`, org)
	if s := e.status(raw); s.PhoneIdle {
		t.Errorf("a los 10 días menos un minuto = %+v, no debía avisar", s)
	}
	e.exec(`UPDATE channels_whatsapp_numbers SET connected_at = now() - interval '10 days' - interval '1 second' WHERE organization_id = $1`, org)
	if s := e.status(raw); !s.PhoneIdle || s.Disconnected {
		t.Errorf("a los 10 días y un segundo = %+v, debía avisar", s)
	}
	// An echo of a minute ago takes the warning away at once.
	e.receive(echoes(t, "pn-a", echo{id: "e1", ts: unix(time.Now().Add(-time.Minute))}))
	if s := e.status(raw); s.PhoneIdle {
		t.Errorf("tras un mensaje desde el celular = %+v, el aviso debía irse", s)
	}
}

// An echo older than the connection (a message of before, delivered late)
// does not take the warning away: the days count from the connection.
func TestAdvInactividad_UnEcoDeAntesDeConectarNoQuitaElAviso(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c1", num("a"))
	e.exec(`UPDATE channels_whatsapp_numbers SET connected_at = now() - interval '11 days' WHERE organization_id = $1`, org)
	e.receive(echoes(t, "pn-a", echo{id: "viejo", ts: unix(time.Now().Add(-12 * 24 * time.Hour))}))
	if s := e.status(raw); !s.PhoneIdle {
		t.Errorf("con un eco de antes de conectar = %+v, debía seguir avisando", s)
	}
}

// An echo with a time in the future counts as the time it arrived: it takes
// the warning away now, but does not silence it for years.
func TestAdvInactividad_UnEcoConHoraFuturaNoSilenciaElAvisoParaSiempre(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	raw, org := e.signup("lupita@mail.pe", "Lupita")
	e.mustConnect(raw, "c1", num("a"))
	e.exec(`UPDATE channels_whatsapp_numbers SET connected_at = now() - interval '30 days' WHERE organization_id = $1`, org)
	e.receive(echoes(t, "pn-a", echo{id: "futuro", ts: unix(time.Date(2999, 1, 1, 0, 0, 0, 0, time.UTC))}))
	if s := e.status(raw); s.PhoneIdle {
		t.Errorf("tras el eco = %+v, el aviso debía irse", s)
	}
	last := e.conn(org).LastEchoAt
	if last == nil || last.After(time.Now().Add(time.Minute)) {
		t.Fatalf("último eco = %v, se esperaba la hora de llegada", last)
	}
	// Ten days later the warning is back.
	e.exec(`UPDATE channels_whatsapp_numbers SET last_echo_at = last_echo_at - interval '10 days' - interval '1 second' WHERE organization_id = $1`, org)
	if s := e.status(raw); !s.PhoneIdle {
		t.Errorf("10 días después del eco = %+v, debía avisar de nuevo", s)
	}
}

// Meta reconnects a number connected 20 days ago without echoes: the days
// count from the reconnection, so there is no warning right after it. A
// reconnection Meta reports while the number was connected does not reset
// them.
func TestAdvInactividad_LaReconexionDeMetaCuentaDesdeEseMomento(t *testing.T) {
	t.Parallel()
	e := newEnv(t)
	rawA, a := e.signup("ana@mail.pe", "Negocio A")
	rawB, b := e.signup("beto@mail.pe", "Negocio B")
	e.mustConnect(rawA, "ca", num("a"))
	e.mustConnect(rawB, "cb", num("b"))
	for _, org := range []any{a, b} {
		e.exec(`UPDATE channels_whatsapp_numbers SET connected_at = now() - interval '20 days', state_reported_at = now() - interval '20 days' WHERE organization_id = $1`, org)
	}
	t0 := time.Now().Add(-time.Hour)
	e.receive(accountUpdates(t, removed("waba-a", t0, "PRIMARY_INACTIVITY")))
	e.receive(accountUpdates(t, reconnected("waba-a", t0.Add(time.Minute))))
	e.receive(accountUpdates(t, reconnected("waba-b", t0.Add(time.Minute))))
	if s := e.status(rawA); s.PhoneIdle || s.Disconnected {
		t.Errorf("A recién reconectado por Meta = %+v, no debía avisar", s)
	}
	if s := e.status(rawB); !s.PhoneIdle {
		t.Errorf("B, que nunca se desconectó, = %+v: una reconexión sin desconexión borró sus 20 días", s)
	}
}

// Time zones: the 10 days are 240 hours whatever the zone of each time.
func TestAdvInactividad_ZonasHorarias(t *testing.T) {
	t.Parallel()
	lima, _ := time.LoadLocation("America/Lima")
	kiri, _ := time.LoadLocation("Pacific/Kiritimati")
	chatham, _ := time.LoadLocation("Pacific/Chatham")
	connected := time.Date(2026, 3, 1, 23, 30, 0, 0, lima)
	n := domain.Number{ConnectedAt: connected}
	for _, loc := range []*time.Location{time.UTC, lima, kiri, chatham} {
		at := connected.Add(tenDays).In(loc)
		if !n.PhoneIdle(at) {
			t.Errorf("%s: a los 240 h exactas no avisa", loc)
		}
		if n.PhoneIdle(at.Add(-time.Nanosecond)) {
			t.Errorf("%s: avisa antes de las 240 h", loc)
		}
	}
	// A New Zealand daylight-saving change in between (Chatham, April):
	// still 240 hours, not 10 calendar days.
	c := domain.Number{ConnectedAt: time.Date(2026, 3, 30, 12, 0, 0, 0, chatham)}
	if c.PhoneIdle(time.Date(2026, 4, 9, 12, 0, 0, 0, chatham)) != (time.Date(2026, 4, 9, 12, 0, 0, 0, chatham).Sub(c.ConnectedAt) >= tenDays) {
		t.Error("el cambio de horario altera la cuenta de los 10 días")
	}
}
