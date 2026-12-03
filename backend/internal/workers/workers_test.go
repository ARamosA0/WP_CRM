package workers_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	platformjobs "github.com/ARamosA0/WP_CRM/backend/internal/platform/jobs"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/jobs"
	"github.com/ARamosA0/WP_CRM/backend/internal/workers"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type env struct {
	m *database.TxManager
	d *eventbus.Dispatcher
	r *platformjobs.Runner
	w *workers.Workers
}

func setup(t *testing.T) env {
	t.Helper()
	db := testkit.NewPostgres(t)
	d := eventbus.NewDispatcher(db.App, eventbus.Options{Logger: quiet()})
	r := platformjobs.NewRunner(db.App, platformjobs.Options{Logger: quiet()})
	return env{m: database.NewTxManager(db.App), d: d, r: r, w: workers.New(d, r, quiet())}
}

// start runs w.Run in the background and returns its cancel and result.
func start(t *testing.T, w *workers.Workers) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	return cancel, done
}

// Catches: a Run that ignores cancellation (the process hangs on shutdown)
// and, by first checking that Run is still running, a Run that returns at
// once without running its loops.
func TestWorkers_StopsWithinFiveSecondsOnCancel(t *testing.T) {
	e := setup(t)
	cancel, done := start(t, e.w)
	select {
	case err := <-done:
		t.Fatalf("Run terminó antes de cancelar: %v", err)
	case <-time.After(300 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run no terminó 5 s después de cancelar")
	}
}

// Catches: Run running only one of the two loops (or running the first one
// to completion and never starting the second).
func TestWorkers_RunsDispatcherAndRunner(t *testing.T) {
	e := setup(t)
	var delivered, ran atomic.Int32
	e.d.Subscribe("h1", "prueba.creada", func(context.Context, events.Event) error { delivered.Add(1); return nil })
	e.r.Register("prueba.recordatorio", func(context.Context, jobs.Job) error { ran.Add(1); return nil })

	ev, err := events.New("prueba.creada", uuid.Nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	pub := eventbus.NewPublisher(e.m)
	sch := platformjobs.NewScheduler(e.m)
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error {
		if err := pub.Publish(ctx, ev); err != nil {
			return err
		}
		return sch.Schedule(ctx, jobs.Job{
			Kind:    "prueba.recordatorio",
			RunAt:   time.Now().Add(-time.Second),
			Payload: json.RawMessage(`{}`),
		})
	}); err != nil {
		t.Fatal(err)
	}

	cancel, done := start(t, e.w)
	deadline := time.Now().Add(10 * time.Second)
	for (delivered.Load() == 0 || ran.Load() == 0) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v, want nil", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Run no terminó 5 s después de cancelar")
	}
	if delivered.Load() != 1 || ran.Load() != 1 {
		t.Fatalf("evento entregado %d veces y tarea corrida %d veces, want 1 y 1", delivered.Load(), ran.Load())
	}
}
