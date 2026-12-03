package infrastructure_test

import (
	"context"
	"testing"
	"time"
)

func (e env) count(t *testing.T, email string, since time.Time) int {
	t.Helper()
	n, err := e.attempts.CountSince(t.Context(), email, since)
	if err != nil {
		t.Fatalf("CountSince(%q, %v): %v", email, since, err)
	}
	return n
}

func (e env) record(t *testing.T, email string, at time.Time) {
	t.Helper()
	if err := e.attempts.Record(t.Context(), email, at); err != nil {
		t.Fatalf("Record(%q, %v): %v", email, at, err)
	}
}

// CountSince counts the attempts made strictly after since: the service
// asks for Now()-15min, and an attempt exactly 15 minutes old no longer
// counts (the plan: five failures, then "reloj +15 min → OK"). Catches an
// inclusive comparison, a window measured with the database's now() instead
// of the given time, and times stored with less than microsecond precision.
func TestAttempts_CountSinceIsStrictlyAfter(t *testing.T) {
	e := setup(t)
	const email = "ana@mail.com"
	for _, d := range []time.Duration{0, time.Microsecond, time.Minute, 10 * time.Minute} {
		e.record(t, email, t0.Add(d))
	}
	cases := []struct {
		since time.Time
		want  int
	}{
		{t0.Add(-time.Microsecond), 4},
		{t0, 3},
		{t0.Add(time.Microsecond), 2},
		{t0.Add(10*time.Minute - time.Microsecond), 1},
		{t0.Add(10 * time.Minute), 0},
	}
	for _, c := range cases {
		if got := e.count(t, email, c.since); got != c.want {
			t.Errorf("CountSince(t0%+v) = %d, se esperaba %d", c.since.Sub(t0), got, c.want)
		}
	}
}

// Catches a count that mixes emails (one person's failures would block
// another) and a Clear that removes the attempts of everybody.
func TestAttempts_AreCountedAndClearedPerEmail(t *testing.T) {
	e := setup(t)
	for i := range 3 {
		e.record(t, "ana@mail.com", t0.Add(time.Duration(i)*time.Second))
	}
	e.record(t, "beto@mail.com", t0)
	since := t0.Add(-time.Hour)
	if got := e.count(t, "ana@mail.com", since); got != 3 {
		t.Fatalf("CountSince(ana) = %d, se esperaba 3", got)
	}
	if got := e.count(t, "beto@mail.com", since); got != 1 {
		t.Fatalf("CountSince(beto) = %d, se esperaba 1", got)
	}
	if got := e.count(t, "nadie@mail.com", since); got != 0 {
		t.Fatalf("CountSince(nadie) = %d, se esperaba 0", got)
	}
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.attempts.Clear(ctx, "ana@mail.com") }); err != nil {
		t.Fatalf("Clear(ana): %v", err)
	}
	if got := e.count(t, "ana@mail.com", since); got != 0 {
		t.Fatalf("tras Clear, CountSince(ana) = %d, se esperaba 0", got)
	}
	if got := e.count(t, "beto@mail.com", since); got != 1 {
		t.Fatalf("Clear(ana) borró los intentos de beto: CountSince(beto) = %d", got)
	}
	if err := e.attempts.Clear(t.Context(), "nadie@mail.com"); err != nil {
		t.Fatalf("Clear de un correo sin intentos = %v, se esperaba nil", err)
	}
}

// login_attempts is global: attempts are recorded before any business is
// known, and inside the reset transaction. Catches the table under
// row-level security or without grants for the application role.
func TestAttempts_WorkWithAndWithoutABusinessTransaction(t *testing.T) {
	e := setup(t)
	org := e.seedOrg(t)
	if err := e.m.InOrgTx(t.Context(), org, func(ctx context.Context) error {
		return e.attempts.Record(ctx, "ana@mail.com", t0)
	}); err != nil {
		t.Fatalf("Record dentro de InOrgTx: %v", err)
	}
	e.record(t, "ana@mail.com", t0.Add(time.Second))
	if got := e.count(t, "ana@mail.com", t0.Add(-time.Second)); got != 2 {
		t.Fatalf("CountSince = %d, se esperaba 2", got)
	}
	if n := e.ownerCount(t, `select count(*) from login_attempts where email = 'ana@mail.com'`); n != 2 {
		t.Fatalf("login_attempts tiene %d filas de ana, se esperaba 2", n)
	}
}
