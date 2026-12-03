package adversarial_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	platformjobs "github.com/ARamosA0/WP_CRM/backend/internal/platform/jobs"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/jobs"
)

const jobKind = "adversarial.tarea"

func (e env) schedule(t *testing.T, j jobs.Job) error {
	t.Helper()
	s := platformjobs.NewScheduler(e.m)
	return e.m.InTx(t.Context(), func(ctx context.Context) error { return s.Schedule(ctx, j) })
}

func (e env) jobState(t *testing.T, dedupe string) (status string, attempts int, lastErr string) {
	t.Helper()
	if err := e.db.Owner.QueryRow(t.Context(), `
		select status, attempts, coalesce(last_error,'') from scheduled_jobs
		where dedupe_key = $1 order by id limit 1`, dedupe).Scan(&status, &attempts, &lastErr); err != nil {
		t.Fatal(err)
	}
	return status, attempts, lastErr
}

// Ataque obligatorio: tarea con RunAt en 1970. Debe correr ya, una sola vez,
// y el manejador recibe el instante original.
func TestAdv_Job_RunAt1970_RunsOnceImmediately(t *testing.T) {
	t.Parallel()
	e := setup(t)
	when := time.Unix(0, 0).UTC()
	if err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: when, DedupeKey: "epoch"}); err != nil {
		t.Fatalf("Schedule(1970) = %v", err)
	}
	var calls atomic.Int32
	var got time.Time
	r := e.runner(platformjobs.Options{})
	r.Register(jobKind, func(_ context.Context, j jobs.Job) error { calls.Add(1); got = j.RunAt; return nil })
	for range 3 {
		if _, err := r.RunDue(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if calls.Load() != 1 || !got.Equal(when) {
		t.Fatalf("llamadas = %d, RunAt = %v; want 1 y %v", calls.Load(), got, when)
	}
}

// Fechas extremas: año 1 (no cero) se acepta o se rechaza, pero sin pánico;
// año 300000 (fuera de PostgreSQL) es error.
func TestAdv_Job_ExtremeRunAt_NoPanic(t *testing.T) {
	t.Parallel()
	e := setup(t)
	if err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: time.Date(1, 1, 1, 0, 0, 0, 1000, time.UTC)}); err != nil {
		t.Logf("año 1: %v", err)
	}
	if err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: time.Date(300000, 1, 1, 0, 0, 0, 0, time.UTC)}); err == nil {
		t.Fatal("Schedule(año 300000) = nil, want error")
	}
}

// Zona horaria: un RunAt dado en hora de Lima (20:00 del 1/12 = 01:00 UTC
// del 2/12) corre al llegar ese instante, ni un segundo antes.
func TestAdv_Job_RunAtInLima_RunsAtTheRightInstant(t *testing.T) {
	t.Parallel()
	e := setup(t)
	lima, _ := time.LoadLocation("America/Lima")
	when := time.Date(2026, 12, 1, 20, 0, 0, 0, lima)
	if err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: when}); err != nil {
		t.Fatal(err)
	}
	clk := newClock()
	clk.Set(time.Date(2026, 12, 2, 0, 59, 59, 0, time.UTC))
	var calls atomic.Int32
	r := e.runner(platformjobs.Options{Now: clk.Now})
	r.Register(jobKind, func(context.Context, jobs.Job) error { calls.Add(1); return nil })
	if _, err := r.RunDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 0 {
		t.Fatal("corrió un segundo antes de las 20:00 de Lima")
	}
	clk.Advance(time.Second)
	if _, err := r.RunDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 {
		t.Fatalf("a las 20:00 de Lima: llamadas = %d, want 1", calls.Load())
	}
}

// Ataque obligatorio: MaxAttempts = 0 en tareas → 8 intentos y 'dead'.
func TestAdv_Job_MaxAttemptsZero_UsesDefaultEight(t *testing.T) {
	t.Parallel()
	e := setup(t)
	clk := newClock()
	if err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: clk.Now(), DedupeKey: "m0"}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	r := e.runner(platformjobs.Options{MaxAttempts: 0, Now: clk.Now})
	r.Register(jobKind, func(context.Context, jobs.Job) error { calls.Add(1); return errors.New("x") })
	for range 20 {
		if _, err := r.RunDue(t.Context()); err != nil {
			t.Fatal(err)
		}
		clk.Advance(2 * time.Hour)
	}
	status, attempts, _ := e.jobState(t, "m0")
	if status != "dead" || attempts != 8 || calls.Load() != 8 {
		t.Fatalf("status=%s attempts=%d llamadas=%d, want dead/8/8", status, attempts, calls.Load())
	}
}

// Ataque obligatorio: reloj que retrocede, en tareas y en periódicas.
func TestAdv_Job_ClockGoesBack(t *testing.T) {
	t.Parallel()
	e := setup(t)
	clk := newClock()
	if err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: clk.Now(), DedupeKey: "back"}); err != nil {
		t.Fatal(err)
	}
	var calls, periodic atomic.Int32
	r := e.runner(platformjobs.Options{Now: clk.Now})
	r.Register(jobKind, func(context.Context, jobs.Job) error {
		if calls.Add(1) == 1 {
			return errors.New("falla una vez")
		}
		return nil
	})
	r.Periodic("vencimientos", time.Hour, func(context.Context) error { periodic.Add(1); return nil })
	run := func() {
		if _, err := r.RunDue(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	run() // tarea falla (espera 2 s); periódica corre (1)
	clk.Advance(-2 * time.Hour)
	run()
	if calls.Load() != 1 {
		t.Fatalf("tarea reintentada antes de su espera con el reloj atrás: %d", calls.Load())
	}
	if periodic.Load() != 1 {
		t.Fatalf("periódica corrió %d veces en el mismo intervalo al retroceder el reloj", periodic.Load())
	}
	clk.Advance(2*time.Hour + 3*time.Second)
	run()
	if calls.Load() != 2 {
		t.Fatalf("tarea perdida: llamadas = %d", calls.Load())
	}
	clk.Advance(time.Hour)
	run()
	if periodic.Load() != 2 {
		t.Fatalf("periódica no volvió a correr tras el intervalo: %d", periodic.Load())
	}
}

// Desfase de relojes entre instancias (dudoso): con un runner 2 h atrasado,
// la periódica puede correr dos veces dentro del mismo intervalo real.
func TestAdv_Periodic_ClockSkewBetweenRunners_Dudoso(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ahead, behind := newClock(), newClock()
	behind.Advance(-2 * time.Hour)
	var n atomic.Int32
	fn := func(context.Context) error { n.Add(1); return nil }
	rb := e.runner(platformjobs.Options{Now: behind.Now})
	rb.Periodic("skew", time.Hour, fn)
	ra := e.runner(platformjobs.Options{Now: ahead.Now})
	ra.Periodic("skew", time.Hour, fn)
	if _, err := rb.RunDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := ra.RunDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n.Load() > 1 {
		t.Logf("DUDOSO: con relojes desfasados 2 h, la periódica corrió %d veces en el mismo instante real: el intervalo usa el reloj de cada instancia, no el de la base", n.Load())
	}
}

// Concurrencia: 25 Schedule simultáneos con la misma DedupeKey (emoji) en
// transacciones distintas → una sola tarea pendiente y ningún error.
func TestAdv_Job_ConcurrentSameDedupeKey(t *testing.T) {
	t.Parallel()
	e := setup(t)
	key := "sin-respuesta:conv-\U0001F468\u200d\U0001F469\u200d\U0001F467"
	var wg sync.WaitGroup
	errs := make(chan error, 25)
	for i := range 25 {
		wg.Go(func() {
			errs <- e.schedule(t, jobs.Job{Kind: jobKind, RunAt: time.Now(), DedupeKey: key,
				Payload: json.RawMessage(fmt.Sprintf(`{"i":%d}`, i))})
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("Schedule concurrente: %v", err)
		}
	}
	var n int
	if err := e.db.Owner.QueryRow(t.Context(), `select count(*) from scheduled_jobs where dedupe_key = $1 and status = 'pending'`, key).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("pendientes con la misma clave = %d, want 1", n)
	}
}

// Duplicados y desorden: mientras una tarea corre, se vuelve a programar su
// misma DedupeKey (p. ej. llega otro mensaje del mismo chat) y la que corre
// falla. El fallo debe registrarse (reintento o descarte): RunDue no debe
// devolver un error de base de datos ni dejar la tarea en 'processing'.
// Requisito: §7.3 "Si falla, se reintenta con espera creciente" y plan,
// Tarea 8, TestRunDue_FailureRetriesThenDead ("igual que el despachador").
// Hoy volver a 'pending' choca con el índice único parcial de dedupe_key.
func TestAdv_Job_FailureWhileSameKeyRescheduled_IsRecorded(t *testing.T) {
	t.Parallel()
	e := setup(t)
	clk := newClock()
	key := "sin-respuesta:conv-1"
	if err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: clk.Now(), DedupeKey: key, Payload: json.RawMessage(`{"n":"1"}`)}); err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	r := e.runner(platformjobs.Options{Now: clk.Now})
	r.Register(jobKind, func(context.Context, jobs.Job) error {
		if calls.Add(1) == 1 {
			if err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: clk.Now().Add(time.Hour), DedupeKey: key, Payload: json.RawMessage(`{"n":"2"}`)}); err != nil {
				return fmt.Errorf("reprogramar: %w", err)
			}
			return errors.New("falla transitoria")
		}
		return nil
	})
	_, runErr := r.RunDue(t.Context())
	var status string
	if err := e.db.Owner.QueryRow(t.Context(), `select status from scheduled_jobs where payload->>'n' = '1'`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if runErr != nil || status == "processing" {
		t.Fatalf("RunDue = %v; la tarea fallida quedó en %q (su fallo no se registró)", runErr, status)
	}
}

// Cancel mientras la tarea corre (dudoso): si falla, vuelve a 'pending' y se
// reintenta pese al Cancel.
func TestAdv_Job_CancelWhileRunning_Dudoso(t *testing.T) {
	t.Parallel()
	e := setup(t)
	clk := newClock()
	key := "cancel-en-curso"
	if err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: clk.Now(), DedupeKey: key}); err != nil {
		t.Fatal(err)
	}
	s := platformjobs.NewScheduler(e.m)
	var calls atomic.Int32
	r := e.runner(platformjobs.Options{Now: clk.Now})
	r.Register(jobKind, func(ctx context.Context, _ jobs.Job) error {
		if calls.Add(1) == 1 {
			if err := s.Cancel(context.WithoutCancel(ctx), key); err != nil {
				return err
			}
			return errors.New("falla")
		}
		return nil
	})
	_, _ = r.RunDue(t.Context())
	clk.Advance(time.Hour)
	_, _ = r.RunDue(t.Context())
	if calls.Load() > 1 {
		t.Logf("DUDOSO: una tarea cancelada mientras corría se volvió a ejecutar tras fallar (llamadas = %d)", calls.Load())
	}
}

// Payload con \u0000: json.Valid lo acepta pero jsonb no (dudoso: Schedule
// devuelve error y aborta la transacción del llamador).
func TestAdv_Job_PayloadNULEscape_Dudoso(t *testing.T) {
	t.Parallel()
	e := setup(t)
	err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: time.Now(), Payload: json.RawMessage(`{"t":"a\u0000b"}`)})
	if err != nil {
		t.Logf("DUDOSO: Schedule con payload JSON válido pero con \\u0000 falla en PostgreSQL: %v", err)
	}
}

// Tamaño: una DedupeKey de 20 KB (índice único) — error controlado, no pánico.
func TestAdv_Job_HugeDedupeKey_Dudoso(t *testing.T) {
	t.Parallel()
	e := setup(t)
	err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: time.Now(), DedupeKey: randomText(20_000)})
	if err != nil {
		t.Logf("DUDOSO: DedupeKey de 20 KB rechazada por el índice: %v", err)
	}
}

// Tareas de organización: el runner entrega el OrganizationID guardado.
func TestAdv_Job_OrganizationRoundTrip(t *testing.T) {
	t.Parallel()
	e := setup(t)
	org := uuid.New()
	if err := e.schedule(t, jobs.Job{Kind: jobKind, OrganizationID: org, RunAt: time.Now().Add(-time.Second)}); err != nil {
		t.Fatal(err)
	}
	var got uuid.UUID
	r := e.runner(platformjobs.Options{})
	r.Register(jobKind, func(_ context.Context, j jobs.Job) error { got = j.OrganizationID; return nil })
	if _, err := r.RunDue(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got != org {
		t.Fatalf("OrganizationID = %s, want %s", got, org)
	}
}
