package eventbus_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

const typ = "prueba.creada"

// clock is a fake clock safe for concurrent use.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func newClock() *clock { return &clock{t: time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)} }

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) Advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// recorder counts and orders the events a handler sees.
type recorder struct {
	mu    sync.Mutex
	seen  []uuid.UUID
	count map[uuid.UUID]int
}

func (r *recorder) add(id uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.count == nil {
		r.count = map[uuid.UUID]int{}
	}
	r.seen = append(r.seen, id)
	r.count[id]++
}

func (r *recorder) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.seen)
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type env struct {
	db  *testkit.DB
	m   *database.TxManager
	pub *eventbus.Publisher
}

func setup(t *testing.T) env {
	t.Helper()
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	return env{db: db, m: m, pub: eventbus.NewPublisher(m)}
}

func (e env) publish(t *testing.T, key string) uuid.UUID {
	t.Helper()
	ev, err := events.New(typ, uuid.Nil, key, map[string]string{"k": key})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.pub.Publish(ctx, ev) }); err != nil {
		t.Fatal(err)
	}
	return ev.ID
}

func (e env) dispatcher(opts eventbus.Options) *eventbus.Dispatcher {
	if opts.Logger == nil {
		opts.Logger = quiet()
	}
	return eventbus.NewDispatcher(e.db.App, opts)
}

func mustRun(t *testing.T, d *eventbus.Dispatcher) {
	t.Helper()
	if _, err := d.FanOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ProcessBatch(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func (e env) delivery(t *testing.T, id uuid.UUID) (status string, attempts int, lastErr string) {
	t.Helper()
	err := e.db.Owner.QueryRow(t.Context(), `
		select d.status, d.attempts, coalesce(d.last_error, '')
		from event_deliveries d join outbox_events e on e.seq = d.event_seq
		where e.id = $1`, id).Scan(&status, &attempts, &lastErr)
	if err != nil {
		t.Fatal(err)
	}
	return status, attempts, lastErr
}

func TestPublish_RequiresTransaction(t *testing.T) {
	e := setup(t)
	ev, err := events.New(typ, uuid.Nil, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.pub.Publish(t.Context(), ev); !errors.Is(err, eventbus.ErrNoTransaction) {
		t.Fatalf("Publish sin transacción = %v, want ErrNoTransaction", err)
	}
}

func TestPublish_RolledBackTxProducesNoDelivery(t *testing.T) {
	e := setup(t)
	var rec recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(_ context.Context, ev events.Event) error { rec.add(ev.ID); return nil })

	ev, _ := events.New(typ, uuid.Nil, "", nil)
	err := e.m.InTx(t.Context(), func(ctx context.Context) error {
		if err := e.pub.Publish(ctx, ev); err != nil {
			return err
		}
		return errors.New("x")
	})
	if err == nil {
		t.Fatal("InTx = nil, want el error de fn")
	}
	mustRun(t, d)
	if n := rec.calls(); n != 0 {
		t.Fatalf("el manejador se llamó %d veces, want 0", n)
	}
}

func TestDispatch_DeliversOncePerHandler(t *testing.T) {
	e := setup(t)
	var h1, h2 recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(_ context.Context, ev events.Event) error { h1.add(ev.ID); return nil })
	d.Subscribe("h2", typ, func(_ context.Context, ev events.Event) error { h2.add(ev.ID); return nil })

	e.publish(t, "")
	mustRun(t, d)
	mustRun(t, d)
	if h1.calls() != 1 || h2.calls() != 1 {
		t.Fatalf("llamadas h1 = %d, h2 = %d, want 1 y 1", h1.calls(), h2.calls())
	}
}

func TestDispatch_DeliversTheEventAsPublished(t *testing.T) {
	e := setup(t)
	org := uuid.New()
	want, err := events.New(typ, org, "conv-1 🐟", map[string]any{"monto": 12.5, "nombre": "Ñandú"})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.m.InOrgTx(t.Context(), org, func(ctx context.Context) error { return e.pub.Publish(ctx, want) }); err != nil {
		t.Fatal(err)
	}
	var got events.Event
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(_ context.Context, ev events.Event) error { got = ev; return nil })
	mustRun(t, d)

	if got.ID != want.ID || got.Type != want.Type || got.OrganizationID != org ||
		got.PartitionKey != want.PartitionKey || !got.OccurredAt.Equal(want.OccurredAt.Truncate(time.Microsecond)) {
		t.Fatalf("evento entregado = %+v, want %+v", got, want)
	}
	if !strings.Contains(string(got.Payload), `"Ñandú"`) {
		t.Fatalf("payload = %s, want que contenga Ñandú", got.Payload)
	}
}

func TestDispatch_RetriesWithBackoffThenDead(t *testing.T) {
	e := setup(t)
	clk := newClock()
	opts := eventbus.Options{MaxAttempts: 3, Now: clk.Now}
	var rec recorder
	d := e.dispatcher(opts)
	d.Subscribe("h1", typ, func(_ context.Context, ev events.Event) error { rec.add(ev.ID); return errors.New("falla") })

	id := e.publish(t, "")
	for attempt := 1; attempt <= 3; attempt++ {
		mustRun(t, d)
		if n := rec.calls(); n != attempt {
			t.Fatalf("tras el intento %d: llamadas = %d", attempt, n)
		}
		// Not due before its backoff.
		mustRun(t, d)
		if n := rec.calls(); n != attempt {
			t.Fatalf("antes del backoff del intento %d: llamadas = %d, want %d", attempt, n, attempt)
		}
		clk.Advance(eventbus.DefaultBackoff(attempt) + time.Second)
	}
	status, attempts, lastErr := e.delivery(t, id)
	if status != "dead" || attempts != 3 || lastErr != "falla" {
		t.Fatalf("entrega = (%s, %d, %q), want (dead, 3, \"falla\")", status, attempts, lastErr)
	}
	mustRun(t, d)
	if n := rec.calls(); n != 3 {
		t.Fatalf("un cuarto ProcessBatch llamó al manejador: llamadas = %d, want 3", n)
	}
}

func TestDispatch_PanicIsRecordedAsFailure(t *testing.T) {
	e := setup(t)
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(context.Context, events.Event) error { panic("boom") })

	id := e.publish(t, "")
	if _, err := d.FanOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ProcessBatch(t.Context()); err != nil {
		t.Fatalf("ProcessBatch = %v, want nil", err)
	}
	status, attempts, lastErr := e.delivery(t, id)
	if status != "pending" || attempts != 1 || !strings.Contains(lastErr, "boom") {
		t.Fatalf("entrega = (%s, %d, %q), want (pending, 1, …boom…)", status, attempts, lastErr)
	}
}

func TestDispatch_PreservesOrderWithinPartition(t *testing.T) {
	e := setup(t)
	clk := newClock()
	d := e.dispatcher(eventbus.Options{Now: clk.Now})
	var rec recorder
	var mu sync.Mutex
	failed := false
	e1 := e.publish(t, "conv-1")
	e2 := e.publish(t, "conv-1")
	other := e.publish(t, "conv-2")
	d.Subscribe("h1", typ, func(_ context.Context, ev events.Event) error {
		mu.Lock()
		defer mu.Unlock()
		if ev.ID == e1 && !failed {
			failed = true
			return errors.New("primera vez")
		}
		rec.add(ev.ID)
		return nil
	})

	mustRun(t, d)
	if rec.count[e2] != 0 {
		t.Fatal("e2 se procesó mientras e1 seguía pendiente")
	}
	if rec.count[other] != 1 {
		t.Fatal("la partición conv-2 quedó bloqueada por conv-1")
	}
	clk.Advance(time.Hour)
	mustRun(t, d)
	mustRun(t, d)

	var conv1 []uuid.UUID
	for _, id := range rec.seen {
		if id != other {
			conv1 = append(conv1, id)
		}
	}
	if fmt.Sprint(conv1) != fmt.Sprint([]uuid.UUID{e1, e2}) {
		t.Fatalf("orden en conv-1 = %v, want [%v %v]", conv1, e1, e2)
	}
}

func TestDispatch_ConcurrentDispatchersDoNotDoubleProcess(t *testing.T) {
	e := setup(t)
	const total = 100
	ids := make([]uuid.UUID, total)
	for i := range ids {
		ids[i] = e.publish(t, fmt.Sprintf("p-%d", i))
	}
	var rec recorder
	h := func(_ context.Context, ev events.Event) error { rec.add(ev.ID); return nil }
	ds := []*eventbus.Dispatcher{e.dispatcher(eventbus.Options{BatchSize: 7}), e.dispatcher(eventbus.Options{BatchSize: 7})}
	for _, d := range ds {
		d.Subscribe("h1", typ, h)
	}

	var wg sync.WaitGroup
	errs := make([]error, len(ds))
	for i, d := range ds {
		wg.Go(func() {
			for idle := 0; idle < 3; {
				if _, err := d.FanOut(t.Context()); err != nil {
					errs[i] = err
					return
				}
				n, err := d.ProcessBatch(t.Context())
				if err != nil {
					errs[i] = err
					return
				}
				if n == 0 {
					idle++
				} else {
					idle = 0
				}
			}
		})
	}
	wg.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if n := rec.count[id]; n != 1 {
			t.Fatalf("el evento %s se procesó %d veces, want 1", id, n)
		}
	}
}

func TestDispatch_ExpiredLeaseIsReclaimed(t *testing.T) {
	e := setup(t)
	var rec recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(_ context.Context, ev events.Event) error { rec.add(ev.ID); return nil })

	id := e.publish(t, "")
	if _, err := d.FanOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Owner.Exec(t.Context(), `
		update event_deliveries set status = 'processing', locked_until = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ProcessBatch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := rec.calls(); n != 1 {
		t.Fatalf("llamadas = %d, want 1", n)
	}
	if status, _, _ := e.delivery(t, id); status != "done" {
		t.Fatalf("estado = %s, want done", status)
	}
}

func TestDispatch_LiveLeaseIsNotTaken(t *testing.T) {
	e := setup(t)
	var rec recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(_ context.Context, ev events.Event) error { rec.add(ev.ID); return nil })

	e.publish(t, "")
	if _, err := d.FanOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Owner.Exec(t.Context(), `
		update event_deliveries set status = 'processing', locked_until = now() + interval '1 hour'`); err != nil {
		t.Fatal(err)
	}
	if _, err := d.ProcessBatch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if n := rec.calls(); n != 0 {
		t.Fatalf("llamadas = %d, want 0: la entrega tiene dueño", n)
	}
}

func TestRun_StopsOnCancel(t *testing.T) {
	e := setup(t)
	var rec recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h1", typ, func(_ context.Context, ev events.Event) error { rec.add(ev.ID); return nil })
	e.publish(t, "")

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()
	deadline := time.Now().Add(10 * time.Second)
	for rec.calls() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if rec.calls() != 1 {
		t.Fatalf("Run no entregó el evento: llamadas = %d", rec.calls())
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

func TestNew_RejectsInvalidEvents(t *testing.T) {
	cases := map[string]struct {
		typ, key string
		payload  any
	}{
		"tipo vacío":      {"  ", "", nil},
		"NUL en la clave": {typ, "a\x00b", nil},
		"clave no UTF-8":  {typ, "\xff", nil},
		"payload no JSON": {typ, "", make(chan int)},
		"tipo con NUL":    {"a\x00", "", nil},
	}
	for name, c := range cases {
		if _, err := events.New(c.typ, uuid.Nil, c.key, c.payload); err == nil {
			t.Errorf("%s: New = nil, want error", name)
		}
	}
}
