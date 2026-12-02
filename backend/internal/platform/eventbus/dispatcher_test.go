package eventbus_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
)

func TestDefaultBackoff_DoublesUpToOneHour(t *testing.T) {
	cases := map[int]time.Duration{
		1:  2 * time.Second,
		3:  8 * time.Second,
		11: 2048 * time.Second,
		12: time.Hour,
		64: time.Hour, // 1<<64 overflows
	}
	for attempt, want := range cases {
		if got := eventbus.DefaultBackoff(attempt); got != want {
			t.Errorf("DefaultBackoff(%d) = %v, want %v", attempt, got, want)
		}
	}
}

func TestSubscribe_SameHandlerTwiceForOneTypePanics(t *testing.T) {
	d := eventbus.NewDispatcher(nil, eventbus.Options{})
	h := func(context.Context, events.Event) error { return nil }
	d.Subscribe("h1", typ, h)
	defer func() {
		if recover() == nil {
			t.Fatal("Subscribe repetido no entró en pánico")
		}
	}()
	d.Subscribe("h1", typ, h)
}

// A caller that ignores Publish's error and commits must not leave half of
// the events in the outbox.
func TestPublish_InvalidEventWritesNone(t *testing.T) {
	e := setup(t)
	valid, _ := events.New(typ, uuid.Nil, "", nil)
	invalid := events.Event{ID: uuid.New(), Type: typ, OccurredAt: time.Now(), Payload: []byte("{")}
	var pubErr error
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error {
		pubErr = e.pub.Publish(ctx, valid, invalid)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if pubErr == nil {
		t.Fatal("Publish con un evento inválido = nil, want error")
	}
	var n int
	if err := e.db.Owner.QueryRow(t.Context(), `select count(*) from outbox_events`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("outbox con %d eventos, want 0", n)
	}
}

// A process with no handlers must not consume the events the others need.
func TestFanOut_WithoutHandlersLeavesEventsForOthers(t *testing.T) {
	e := setup(t)
	e.publish(t, "")
	if _, err := e.dispatcher(eventbus.Options{}).FanOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	var rec recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(_ context.Context, ev events.Event) error { rec.add(ev.ID); return nil })
	mustRun(t, d)
	if n := rec.calls(); n != 1 {
		t.Fatalf("llamadas = %d, want 1", n)
	}
}

// Fan-out must not skip events another fan-out holds: the later events of
// a partition would get their deliveries first and run out of order.
func TestFanOut_WaitsForEventsAnotherFanOutHolds(t *testing.T) {
	e := setup(t)
	e.publish(t, "conv-1")
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(context.Context, events.Event) error { return nil })

	holder, err := e.db.App.Begin(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = holder.Rollback(context.WithoutCancel(t.Context())) }()
	if _, err := holder.Exec(t.Context(), `select 1 from outbox_events for update`); err != nil {
		t.Fatal(err)
	}

	type result struct {
		n   int
		err error
	}
	done := make(chan result, 1)
	go func() {
		n, err := d.FanOut(t.Context())
		done <- result{n, err}
	}()
	select {
	case r := <-done:
		t.Fatalf("FanOut no esperó al otro reparto: devolvió (%d, %v)", r.n, r.err)
	case <-time.After(300 * time.Millisecond):
	}
	if err := holder.Rollback(t.Context()); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil || r.n != 1 {
		t.Fatalf("FanOut = (%d, %v), want (1, nil)", r.n, r.err)
	}
}

// Deliveries of one batch run at the same time: run one after another, the
// last ones would start late and could outlive their lease.
func TestProcessBatch_RunsTheBatchConcurrently(t *testing.T) {
	e := setup(t)
	e.publish(t, "a")
	e.publish(t, "b")
	var wg sync.WaitGroup
	wg.Add(2)
	both := make(chan struct{})
	go func() { wg.Wait(); close(both) }()
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(context.Context, events.Event) error {
		wg.Done()
		select {
		case <-both:
			return nil
		case <-time.After(3 * time.Second):
			return errors.New("el otro manejador del lote no corrió a la vez")
		}
	})
	mustRun(t, d)
	var done int
	if err := e.db.Owner.QueryRow(t.Context(), `select count(*) from event_deliveries where status = 'done'`).Scan(&done); err != nil {
		t.Fatal(err)
	}
	if done != 2 {
		t.Fatalf("entregas hechas = %d, want 2", done)
	}
}

func TestDispatch_HandlerIsLimitedToTheLease(t *testing.T) {
	e := setup(t)
	id := e.publish(t, "")
	d := e.dispatcher(eventbus.Options{Lease: 100 * time.Millisecond})
	d.Subscribe("h1", typ, func(ctx context.Context, _ events.Event) error {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(5 * time.Second):
			return nil
		}
	})
	start := time.Now()
	mustRun(t, d)
	if took := time.Since(start); took > 2*time.Second {
		t.Fatalf("ProcessBatch tardó %v con un plazo de 100 ms", took)
	}
	if status, attempts, _ := e.delivery(t, id); status != "pending" || attempts != 1 {
		t.Fatalf("entrega = (%s, %d), want (pending, 1)", status, attempts)
	}
}

// A dispatcher whose lease expired while its handler ran must not overwrite
// what the dispatcher that took the delivery next is doing.
func TestProcessBatch_AfterLosingTheLeaseRecordsNothing(t *testing.T) {
	e := setup(t)
	id := e.publish(t, "")
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(ctx context.Context, _ events.Event) error {
		// Another dispatcher takes it again: one more attempt, a new lease.
		if _, err := e.db.Owner.Exec(ctx, `
			update event_deliveries set attempts = attempts + 1, locked_until = now() + interval '1 hour'`); err != nil {
			return err
		}
		return errors.New("tarde")
	})
	mustRun(t, d)
	if status, attempts, lastErr := e.delivery(t, id); status != "processing" || attempts != 2 || lastErr != "" {
		t.Fatalf("entrega = (%s, %d, %q), want (processing, 2, \"\")", status, attempts, lastErr)
	}
}

// A delivery whose last attempt was cut short by a crash is not run again.
func TestDispatch_ReclaimAfterTheLastAttemptMarksDead(t *testing.T) {
	e := setup(t)
	var rec recorder
	id := e.publish(t, "")
	d := e.dispatcher(eventbus.Options{MaxAttempts: 3})
	d.Subscribe("h1", typ, func(_ context.Context, ev events.Event) error { rec.add(ev.ID); return nil })
	if _, err := d.FanOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Owner.Exec(t.Context(), `
		update event_deliveries set status = 'processing', attempts = 3, locked_until = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ProcessBatch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := rec.calls(); n != 0 {
		t.Fatalf("llamadas = %d, want 0", n)
	}
	if status, _, _ := e.delivery(t, id); status != "dead" {
		t.Fatalf("estado = %s, want dead", status)
	}
}

// PostgreSQL text rejects NUL bytes and invalid UTF-8; such an error must
// still be recorded instead of leaving the delivery stuck in processing.
func TestDispatch_ErrorWithBytesTextRejectsIsRecorded(t *testing.T) {
	e := setup(t)
	id := e.publish(t, "")
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(context.Context, events.Event) error { return errors.New("mal\x00\xff") })
	mustRun(t, d)
	if status, attempts, lastErr := e.delivery(t, id); status != "pending" || attempts != 1 || lastErr == "" {
		t.Fatalf("entrega = (%s, %d, %q), want (pending, 1, no vacío)", status, attempts, lastErr)
	}
}

// Stopping the process is not the handler's fault: the attempt is given
// back.
func TestRun_CancelGivesTheAttemptBack(t *testing.T) {
	e := setup(t)
	id := e.publish(t, "")
	started := make(chan struct{})
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(ctx context.Context, _ events.Event) error {
		close(started)
		<-ctx.Done()
		return ctx.Err()
	})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	select {
	case <-started:
	case <-time.After(10 * time.Second):
		t.Fatal("Run no llamó al manejador")
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run = %v, want nil", err)
	}
	if status, attempts, _ := e.delivery(t, id); status != "pending" || attempts != 0 {
		t.Fatalf("entrega = (%s, %d), want (pending, 0)", status, attempts)
	}
}
