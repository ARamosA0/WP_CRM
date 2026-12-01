package adversarial_test

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
)

// logCapture is a slog handler that counts records by level.
type logCapture struct {
	mu     sync.Mutex
	errors []string
}

func (c *logCapture) Enabled(context.Context, slog.Level) bool { return true }
func (c *logCapture) Handle(_ context.Context, r slog.Record) error {
	if r.Level >= slog.LevelError {
		c.mu.Lock()
		c.errors = append(c.errors, r.Message)
		c.mu.Unlock()
	}
	return nil
}
func (c *logCapture) WithAttrs([]slog.Attr) slog.Handler { return c }
func (c *logCapture) WithGroup(string) slog.Handler      { return c }

func (c *logCapture) errorCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.errors)
}

// §7.3: "Al agotar los intentos pasa a 'muerta' y genera una alerta" y plan
// Tarea 7: "Las entregas dead no bloquean". Un evento envenenado de un chat
// muere (con alerta) y los siguientes del mismo chat siguen en orden.
func TestAdv_DeadDeliveryAlertsAndUnblocksPartition(t *testing.T) {
	t.Parallel()
	e := setup(t)
	poison := e.publish(t, "conv-\U0001F480")
	next1 := e.publish(t, "conv-\U0001F480")
	next2 := e.publish(t, "conv-\U0001F480")
	clk := newClock()
	logs := &logCapture{}
	var rec recorder
	d := e.dispatcher(eventbus.Options{MaxAttempts: 2, Now: clk.Now, Logger: slog.New(logs)})
	d.Subscribe("h", evType, func(_ context.Context, ev events.Event) error {
		if ev.ID == poison {
			return errors.New("veneno")
		}
		rec.add(ev)
		return nil
	})
	for range 6 {
		drainAll(t, d, 10)
		clk.Advance(time.Hour)
	}
	var status string
	if err := e.db.Owner.QueryRow(t.Context(), `
		select d.status from event_deliveries d join outbox_events o on o.seq = d.event_seq where o.id = $1`, poison).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != "dead" {
		t.Fatalf("entrega envenenada en %q, want dead", status)
	}
	if logs.errorCount() == 0 {
		t.Fatal("la entrega murió sin registrar ninguna alerta (log de nivel Error)")
	}
	if fmt.Sprint(rec.seen) != fmt.Sprint([]uuid.UUID{next1, next2}) {
		t.Fatalf("tras la entrega muerta se vio %v, want [%s %s] en orden", rec.seen, next1, next2)
	}
}

// Orden por partición con un proceso caído: la cabeza de la partición quedó
// en 'processing' con el plazo vencido. Debe recuperarse ella primero; la
// siguiente no puede adelantarse en el mismo lote.
func TestAdv_ExpiredLeaseHeadStillBlocksPartition(t *testing.T) {
	t.Parallel()
	e := setup(t)
	head := e.publish(t, "conv-1")
	tail := e.publish(t, "conv-1")
	var rec recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h", evType, func(_ context.Context, ev events.Event) error { rec.add(ev); return nil })
	if _, err := d.FanOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := e.db.Owner.Exec(t.Context(), `
		update event_deliveries d set status = 'processing', attempts = 1, locked_until = now() - interval '1 second'
		from outbox_events o where o.seq = d.event_seq and o.id = $1`, head); err != nil {
		t.Fatal(err)
	}
	n, err := d.ProcessBatch(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 || fmt.Sprint(rec.seen) != fmt.Sprint([]uuid.UUID{head}) {
		t.Fatalf("primer lote tomó %d y vio %v, want solo la cabeza %s", n, rec.seen, head)
	}
	drainAll(t, d, 5)
	if fmt.Sprint(rec.seen) != fmt.Sprint([]uuid.UUID{head, tail}) {
		t.Fatalf("orden %v", rec.seen)
	}
}

// Dudoso: el orden del outbox es el orden de escritura, no el de commit. Si
// la transacción que publicó e1 confirma después de la que publicó e2 (misma
// clave), e2 puede entregarse antes que e1. El código lo documenta; §7.3 pide
// "que los mensajes de un chat se procesen en orden".
func TestAdv_OutOfOrderCommit_SamePartition_Dudoso(t *testing.T) {
	t.Parallel()
	e := setup(t)
	var rec recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h", evType, func(_ context.Context, ev events.Event) error { rec.add(ev); return nil })

	e1, _ := events.New(evType, uuid.Nil, "conv-1", nil)
	published := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- e.m.InTx(context.Background(), func(ctx context.Context) error {
			if err := e.pub.Publish(ctx, e1); err != nil {
				return err
			}
			close(published)
			<-release
			return nil
		})
	}()
	<-published
	e2 := e.publish(t, "conv-1")
	drainAll(t, d, 5)
	close(release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	drainAll(t, d, 5)
	if fmt.Sprint(rec.seen) != fmt.Sprint([]uuid.UUID{e1.ID, e2}) {
		t.Logf("DUDOSO: e1 (escrito primero, confirmado después) se entregó después de e2: %v", rec.seen)
	}
}

// Dudoso (rendimiento, sin requisito escrito): con un atraso de 2.000
// entregas en una sola partición (p. ej. importación de historial de un
// chat), cada toma recorre toda la partición. Se mide el costo de una toma y
// se exige solo que otra partición no quede bloqueada (plan, Tarea 7:
// "otra partición conv-2 no queda bloqueada por conv-1").
func TestAdv_SinglePartitionBacklog_CostAndOtherPartitionNotBlocked(t *testing.T) {
	t.Parallel()
	e := setup(t)
	const n = 2000
	err := e.m.InTx(t.Context(), func(ctx context.Context) error {
		for range n {
			ev, _ := events.New(evType, uuid.Nil, "conv-historial", nil)
			if err := e.pub.Publish(ctx, ev); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	other := e.publish(t, "conv-2")
	var rec recorder
	var calls atomic.Int32
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h", evType, func(_ context.Context, ev events.Event) error { calls.Add(1); rec.add(ev); return nil })
	if _, err := d.FanOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	var worst time.Duration
	for range 5 {
		start := time.Now()
		if _, err := d.ProcessBatch(t.Context()); err != nil {
			t.Fatal(err)
		}
		worst = max(worst, time.Since(start))
	}
	rec.mu.Lock()
	gotOther := rec.count[other]
	rec.mu.Unlock()
	if gotOther != 1 {
		t.Fatalf("la partición conv-2 quedó bloqueada por el atraso de conv-historial")
	}
	t.Logf("DUDOSO: con %d entregas pendientes en una partición, una toma tarda hasta %v y entrega 1 evento de esa partición; Run además espera 500 ms entre lotes no llenos (≈ %v solo de esperas para vaciarla)",
		n, worst.Round(time.Millisecond), time.Duration(n)*500*time.Millisecond)
}
