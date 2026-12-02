package infrastructure_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func (e env) consume(t *testing.T, hash []byte, now time.Time) (uuid.UUID, bool) {
	t.Helper()
	user, ok, err := e.resets.Consume(t.Context(), hash, now)
	if err != nil {
		t.Fatalf("Consume(%x, %v): %v", hash, now, err)
	}
	return user, ok
}

func (e env) createReset(t *testing.T, hash []byte, user uuid.UUID, expiresAt time.Time) {
	t.Helper()
	if err := e.resets.Create(t.Context(), hash, user, expiresAt); err != nil {
		t.Fatalf("Create del token de recuperación: %v", err)
	}
}

// A reset token works once. Catches a Consume that does not mark the token
// as used (it could be replayed), returns another user, or reports an
// unknown token as an error instead of false.
func TestResets_ConsumeIsSingleUse(t *testing.T) {
	e := setup(t)
	user := e.seedUser(t, "ana@mail.com")
	h := hashOf("reset-1")
	e.createReset(t, h, user, t0.Add(time.Hour))

	got, ok := e.consume(t, h, t0)
	if !ok || got != user {
		t.Fatalf("primer Consume = %s, %v; se esperaba %s, true", got, ok, user)
	}
	if n := e.ownerCount(t, `select count(*) from password_resets where token_hash = $1 and used_at is not null`, h); n != 1 {
		t.Fatalf("el token consumido no quedó marcado con used_at (%d filas)", n)
	}
	if got, ok := e.consume(t, h, t0); ok {
		t.Fatalf("segundo Consume = %s, true; el token ya se usó", got)
	}
	if got, ok := e.consume(t, hashOf("desconocido"), t0); ok {
		t.Fatalf("Consume de un token desconocido = %s, true", got)
	}
}

// Valid while now < expiresAt; at expiresAt it is expired (as sessions:
// ExpiresAt <= Now() is expired). Catches an inclusive comparison, a check
// made with the database's now() instead of the given time, and an expired
// token that gets consumed anyway.
func TestResets_ExpiryUsesTheGivenTimeAndIsExclusive(t *testing.T) {
	e := setup(t)
	user := e.seedUser(t, "ana@mail.com")
	exp := t0.Add(time.Hour)

	atLimit := hashOf("en-el-limite")
	e.createReset(t, atLimit, user, exp)
	if got, ok := e.consume(t, atLimit, exp); ok {
		t.Fatalf("Consume justo al vencer = %s, true; se esperaba false", got)
	}
	if got, ok := e.consume(t, atLimit, exp.Add(time.Hour)); ok {
		t.Fatalf("Consume una hora después de vencer = %s, true", got)
	}

	justBefore := hashOf("justo-antes")
	e.createReset(t, justBefore, user, exp)
	if got, ok := e.consume(t, justBefore, exp.Add(-time.Microsecond)); !ok || got != user {
		t.Fatalf("Consume 1 µs antes de vencer = %s, %v; se esperaba %s, true", got, ok, user)
	}

	// Far in the past by the database's clock, but valid by the given one.
	old := hashOf("reloj-del-servicio")
	e.createReset(t, old, user, time.Date(2001, 1, 1, 1, 0, 0, 0, time.UTC))
	if got, ok := e.consume(t, old, time.Date(2001, 1, 1, 0, 30, 0, 0, time.UTC)); !ok || got != user {
		t.Fatalf("Consume con el reloj del servicio antes del vencimiento = %s, %v; se esperaba %s, true", got, ok, user)
	}
}

// Consume is atomic: of several concurrent calls with the same token,
// exactly one wins. Catches a select-then-update without a lock, which lets
// two requests use the same link.
func TestResets_ConcurrentConsume_OnlyOneWins(t *testing.T) {
	e := setup(t)
	user := e.seedUser(t, "ana@mail.com")
	for round := range 5 {
		h := hashOf("carrera-" + uuid.NewString())
		e.createReset(t, h, user, t0.Add(time.Hour))
		const n = 8
		var (
			wg    sync.WaitGroup
			start = make(chan struct{})
			mu    sync.Mutex
			wins  int
			errs  []error
		)
		for range n {
			wg.Go(func() {
				<-start
				err := e.m.InTx(t.Context(), func(ctx context.Context) error {
					_, ok, err := e.resets.Consume(ctx, h, t0)
					if ok {
						mu.Lock()
						wins++
						mu.Unlock()
					}
					return err
				})
				if err != nil {
					mu.Lock()
					errs = append(errs, err)
					mu.Unlock()
				}
			})
		}
		close(start)
		wg.Wait()
		if len(errs) != 0 {
			t.Fatalf("ronda %d: Consume concurrente falló: %v", round, errs)
		}
		if wins != 1 {
			t.Fatalf("ronda %d: %d de %d Consume concurrentes ganaron, se esperaba exactamente 1", round, wins, n)
		}
	}
}

// password_resets is global: the reset runs with no business set. Catches
// the table under row-level security, and the token stored in another form
// than the given hash.
func TestResets_StoresTheHashAsGiven(t *testing.T) {
	e := setup(t)
	user := e.seedUser(t, "ana@mail.com")
	h := hashOf("reset-guardado")
	e.createReset(t, h, user, t0.Add(time.Hour))
	n := e.ownerCount(t, `select count(*) from password_resets where token_hash = $1 and user_id = $2 and expires_at = $3 and used_at is null`,
		h, user, t0.Add(time.Hour))
	if n != 1 {
		t.Fatalf("password_resets no tiene la fila (token_hash, user_id, expires_at, used_at null) esperada: %d filas", n)
	}
}
