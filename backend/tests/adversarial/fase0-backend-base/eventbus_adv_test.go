package adversarial_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
)

// Ataque obligatorio: 10.000 eventos. Cada uno debe entregarse exactamente
// una vez usando el ciclo real (Run), con las opciones por defecto.
func TestAdv_TenThousandEvents_DeliveredExactlyOnceByRun(t *testing.T) {
	t.Parallel()
	e := setup(t)
	const total = 10_000
	ids := make([]uuid.UUID, 0, total)
	err := e.m.InTx(t.Context(), func(ctx context.Context) error {
		batch := make([]events.Event, 0, 1000)
		for i := range total {
			ev, err := events.New(evType, uuid.Nil, "", map[string]int{"i": i})
			if err != nil {
				return err
			}
			ids = append(ids, ev.ID)
			batch = append(batch, ev)
			if len(batch) == cap(batch) {
				if err := e.pub.Publish(ctx, batch...); err != nil {
					return err
				}
				batch = batch[:0]
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	var rec recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h", evType, func(_ context.Context, ev events.Event) error { rec.add(ev); return nil })

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- d.Run(ctx) }()
	deadline := time.After(45 * time.Second)
	for rec.calls() < total {
		select {
		case <-deadline:
			cancel()
			if err := <-done; err != nil {
				t.Logf("Run = %v", err)
			}
			t.Fatalf("en 45 s solo se entregaron %d de %d", rec.calls(), total)
		case <-time.After(50 * time.Millisecond):
		}
	}
	// Margen para ver duplicados tardíos.
	time.Sleep(600 * time.Millisecond)
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run = %v", err)
	}
	t.Logf("10.000 eventos entregados en %v", time.Since(start))
	if rec.calls() != total {
		t.Fatalf("llamadas = %d, want %d (duplicados)", rec.calls(), total)
	}
	for _, id := range ids {
		if rec.count[id] != 1 {
			t.Fatalf("evento %s visto %d veces", id, rec.count[id])
		}
	}
	var open int
	if err := e.db.Owner.QueryRow(t.Context(), `select count(*) from event_deliveries where status <> 'done'`).Scan(&open); err != nil {
		t.Fatal(err)
	}
	if open != 0 {
		t.Fatalf("%d entregas sin terminar", open)
	}
}

// Ataque obligatorio: PartitionKey con emojis (ZWJ, banderas, variantes).
// Cada clave se ordena por separado y una no bloquea a otra parecida.
func TestAdv_EmojiPartitionKeys_OrderAndIndependence(t *testing.T) {
	t.Parallel()
	e := setup(t)
	keys := []string{
		"conv-\U0001F600",                                 // 😀
		"conv-\U0001F600\u200d",                           // 😀 + ZWJ suelto: otra clave
		"conv-\U0001F468\u200d\U0001F469\u200d\U0001F467", // familia con ZWJ
		"conv-\U0001F1F5\U0001F1EA",                       // bandera de Perú (pares regionales)
		"conv-e\u0301",                                    // é en NFD
		"conv-\u00e9",                                     // é en NFC: otra clave (bytes distintos)
		"conv-\U0001F525",                                 // 🔥
		"conv-\u202eltr-override",                         // override bidi
	}
	const perKey = 15
	want := map[string][]uuid.UUID{}
	for range perKey {
		for _, k := range keys {
			want[k] = append(want[k], e.publish(t, k))
		}
	}
	clk := newClock()
	var rec recorder
	failedOnce := map[uuid.UUID]bool{}
	var mu sync.Mutex
	d := e.dispatcher(eventbus.Options{Now: clk.Now, BatchSize: 50})
	// El primer evento de "conv-😀" falla una vez: debe bloquear solo a esa
	// clave, no a "conv-😀" seguido de un ZWJ (U+200D).
	blocker := want["conv-\U0001F600"][0]
	d.Subscribe("h", evType, func(_ context.Context, ev events.Event) error {
		mu.Lock()
		if ev.ID == blocker && !failedOnce[ev.ID] {
			failedOnce[ev.ID] = true
			mu.Unlock()
			return errors.New("falla transitoria 💥")
		}
		mu.Unlock()
		rec.add(ev)
		return nil
	})
	drainAll(t, d, 200)
	if got := len(rec.byKey["conv-\U0001F600"]); got != 0 {
		t.Fatalf("la clave bloqueada avanzó %d eventos antes del primero", got)
	}
	if got := len(rec.byKey["conv-\U0001F600\u200d"]); got != perKey {
		t.Fatalf("la clave con ZWJ quedó bloqueada por la otra: %d de %d", got, perKey)
	}
	clk.Advance(time.Hour)
	drainAll(t, d, 200)
	for _, k := range keys {
		got := rec.byKey[k]
		if fmt.Sprint(got) != fmt.Sprint(want[k]) {
			t.Fatalf("clave %q: orden %v, want %v", k, got, want[k])
		}
	}
}

// Ataque obligatorio: MaxAttempts = 0 (y negativo) toma el valor por defecto
// 8: ni descarta al primer fallo ni reintenta para siempre.
func TestAdv_MaxAttemptsZeroOrNegative_UsesDefaultEight(t *testing.T) {
	t.Parallel()
	for _, maxAtt := range []int{0, -1} {
		t.Run(fmt.Sprint(maxAtt), func(t *testing.T) {
			t.Parallel()
			e := setup(t)
			clk := newClock()
			var calls atomic.Int32
			d := e.dispatcher(eventbus.Options{MaxAttempts: maxAtt, Now: clk.Now})
			d.Subscribe("h", evType, func(context.Context, events.Event) error {
				calls.Add(1)
				return errors.New("siempre falla")
			})
			id := e.publish(t, "k")
			for range 20 {
				if _, err := d.FanOut(t.Context()); err != nil {
					t.Fatal(err)
				}
				if _, err := d.ProcessBatch(t.Context()); err != nil {
					t.Fatal(err)
				}
				clk.Advance(2 * time.Hour)
			}
			var status string
			var attempts int
			if err := e.db.Owner.QueryRow(t.Context(), `
				select d.status, d.attempts from event_deliveries d join outbox_events o on o.seq = d.event_seq
				where o.id = $1`, id).Scan(&status, &attempts); err != nil {
				t.Fatal(err)
			}
			if status != "dead" || attempts != 8 || calls.Load() != 8 {
				t.Fatalf("status=%s attempts=%d llamadas=%d, want dead/8/8", status, attempts, calls.Load())
			}
		})
	}
}

// Ataque obligatorio: reloj que retrocede. Una entrega que falló no se
// reintenta antes de su espera aunque el reloj vuelva atrás, no se pierde y
// una entrega terminada nunca se repite.
func TestAdv_ClockGoesBack_RetryNotEarlyNotLostNotRepeated(t *testing.T) {
	t.Parallel()
	e := setup(t)
	clk := newClock()
	var calls atomic.Int32
	d := e.dispatcher(eventbus.Options{Now: clk.Now})
	d.Subscribe("h", evType, func(context.Context, events.Event) error {
		if calls.Add(1) == 1 {
			return errors.New("primer intento falla")
		}
		return nil
	})
	e.publish(t, "conv-1")
	drainAll(t, d, 5) // intento 1 falla, espera 2 s
	clk.Advance(-3 * time.Hour)
	drainAll(t, d, 5)
	if calls.Load() != 1 {
		t.Fatalf("con el reloj atrás se reintentó antes de tiempo: llamadas = %d", calls.Load())
	}
	clk.Advance(3*time.Hour + 3*time.Second)
	drainAll(t, d, 5)
	if calls.Load() != 2 {
		t.Fatalf("la entrega se perdió: llamadas = %d, want 2", calls.Load())
	}
	clk.Advance(-24 * time.Hour)
	drainAll(t, d, 5)
	clk.Advance(48 * time.Hour)
	drainAll(t, d, 5)
	if calls.Load() != 2 {
		t.Fatalf("una entrega terminada se repitió: llamadas = %d", calls.Load())
	}
}

// Reloj que retrocede, caso dudoso: una entrega recién repartida con el reloj
// en T queda retenida si el reloj vuelve a T-1h (next_attempt_at usa el reloj
// de la aplicación). No hay requisito escrito; se registra la observación.
func TestAdv_ClockGoesBack_FreshDeliveryDelayed_Dudoso(t *testing.T) {
	t.Parallel()
	e := setup(t)
	clk := newClock()
	var calls atomic.Int32
	d := e.dispatcher(eventbus.Options{Now: clk.Now})
	d.Subscribe("h", evType, func(context.Context, events.Event) error { calls.Add(1); return nil })
	e.publish(t, "")
	if _, err := d.FanOut(t.Context()); err != nil {
		t.Fatal(err)
	}
	clk.Advance(-time.Hour)
	if _, err := d.ProcessBatch(t.Context()); err != nil {
		t.Fatal(err)
	}
	if calls.Load() == 0 {
		t.Logf("DUDOSO: con el reloj 1 h atrás tras el reparto, la entrega nueva no se procesa hasta que el reloj alcance la hora del reparto (retraso = salto del reloj; en varias instancias, = desfase entre relojes)")
	}
}

// FALLA esperada (grave): una clave de partición de 3 KB (p. ej. derivada de
// texto de un usuario) pasa Validate y Publish, pero no cabe en el índice
// event_deliveries_open_partition. El lote de reparto entero falla y se
// reintenta para siempre: ningún evento posterior, de ningún negocio, vuelve
// a repartirse. §7.3 paso 2: "El despachador ... reparte cada evento creando
// una entrega por manejador suscrito".
func TestAdv_HugePartitionKey_DoesNotHaltTheBus(t *testing.T) {
	t.Parallel()
	e := setup(t)
	var rec recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h", evType, func(_ context.Context, ev events.Event) error { rec.add(ev); return nil })

	big, err := events.New(evType, uuid.Nil, randomText(3_000), nil)
	if err != nil {
		t.Skipf("events.New rechaza la clave de 3 KB (comportamiento aceptable): %v", err)
	}
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.pub.Publish(ctx, big) }); err != nil {
		t.Skipf("Publish rechaza la clave de 3 KB (comportamiento aceptable): %v", err)
	}
	normal := e.publish(t, "conv-normal")

	var fanErr error
	for range 3 {
		_, fanErr = d.FanOut(t.Context())
		if _, err := d.ProcessBatch(t.Context()); err != nil {
			t.Logf("ProcessBatch: %v", err)
		}
	}
	if rec.count[normal] != 1 {
		t.Fatalf("un evento con clave de 3 KB aceptado por Publish envenena el reparto: el evento normal publicado después nunca se entrega (FanOut = %v)", fanErr)
	}
}

// Dudoso (no hay requisito escrito): un payload JSON válido con \u0000 o un
// surrogate suelto pasa Validate, pero jsonb lo rechaza y Publish aborta la
// transacción del llamador. Aquí solo se exige que sea un error controlado
// (sin pánico) y que la transacción no deje nada en el outbox.
func TestAdv_PayloadWithNULEscape_IsAControlledError(t *testing.T) {
	t.Parallel()
	e := setup(t)
	cases := map[string]events.Event{}
	if ev, err := events.New(evType, uuid.Nil, "", map[string]string{"texto": "hola\x00mundo"}); err == nil {
		cases["NUL vía events.New"] = ev
	}
	ev2 := events.Event{ID: uuid.New(), Type: evType, OccurredAt: time.Now(), Payload: []byte(`{"a":"\ud800"}`)}
	if ev2.Validate() == nil {
		cases["surrogate suelto"] = ev2
	}
	rejected := 0
	for name, ev := range cases {
		err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.pub.Publish(ctx, ev) })
		if err != nil {
			rejected++
			t.Logf("DUDOSO %s: Validate = nil pero Publish = %v", name, err)
		}
	}
	var n int
	if err := e.db.Owner.QueryRow(t.Context(), `select count(*) from outbox_events`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != len(cases)-rejected {
		t.Fatalf("outbox con %d filas, want %d: un Publish fallido dejó datos", n, len(cases)-rejected)
	}
}

// Cuatro despachadores concurrentes sobre una sola partición: orden estricto
// y nunca dos entregas de la partición a la vez.
func TestAdv_ConcurrentDispatchers_SinglePartitionStrictOrder(t *testing.T) {
	t.Parallel()
	e := setup(t)
	const n = 150
	var want []uuid.UUID
	for range n {
		want = append(want, e.publish(t, "conv-🔥"))
	}
	var rec recorder
	var inFlight, maxInFlight atomic.Int32
	handler := func(_ context.Context, ev events.Event) error {
		cur := inFlight.Add(1)
		for {
			m := maxInFlight.Load()
			if cur <= m || maxInFlight.CompareAndSwap(m, cur) {
				break
			}
		}
		time.Sleep(time.Millisecond)
		rec.add(ev)
		inFlight.Add(-1)
		return nil
	}
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		d := e.dispatcher(eventbus.Options{BatchSize: 10})
		d.Subscribe("h", evType, handler)
		wg.Go(func() {
			deadline := time.Now().Add(30 * time.Second)
			for rec.calls() < n && time.Now().Before(deadline) {
				if _, err := d.FanOut(t.Context()); err != nil {
					errs <- err
					return
				}
				if _, err := d.ProcessBatch(t.Context()); err != nil {
					errs <- err
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("despachador: %v", err)
	}
	if maxInFlight.Load() != 1 {
		t.Fatalf("dos entregas de la misma partición corrieron a la vez (máx = %d)", maxInFlight.Load())
	}
	if fmt.Sprint(rec.seen) != fmt.Sprint(want) {
		t.Fatalf("orden roto o duplicados: vistos %d, want %d en orden", len(rec.seen), n)
	}
}

// Cuatro despachadores repartiendo a la vez 2.000 eventos: cada evento se
// entrega exactamente una vez por manejador. Los interbloqueos de FanOut
// (error transitorio que Run registra y reintenta) se cuentan como DUDOSO,
// no como falla: ningún documento exige ausencia de errores transitorios.
func TestAdv_ConcurrentFanOut_NoDuplicates(t *testing.T) {
	t.Parallel()
	e := setup(t)
	const n = 2000
	var ids []uuid.UUID
	err := e.m.InTx(t.Context(), func(ctx context.Context) error {
		for i := range n {
			ev, _ := events.New(evType, uuid.Nil, fmt.Sprintf("p-%d", i%37), nil)
			ids = append(ids, ev.ID)
			if err := e.pub.Publish(ctx, ev); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var h1, h2 recorder
	var deadlocks atomic.Int32
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for range 4 {
		d := e.dispatcher(eventbus.Options{BatchSize: 50})
		d.Subscribe("h1", evType, func(_ context.Context, ev events.Event) error { h1.add(ev); return nil })
		d.Subscribe("h2", evType, func(_ context.Context, ev events.Event) error { h2.add(ev); return nil })
		wg.Go(func() {
			deadline := time.Now().Add(40 * time.Second)
			for (h1.calls() < n || h2.calls() < n) && time.Now().Before(deadline) {
				if _, err := d.FanOut(t.Context()); err != nil {
					if strings.Contains(err.Error(), "40P01") {
						deadlocks.Add(1)
						continue
					}
					errs <- fmt.Errorf("FanOut: %w", err)
					return
				}
				if _, err := d.ProcessBatch(t.Context()); err != nil {
					errs <- fmt.Errorf("ProcessBatch: %w", err)
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("%v", err)
	}
	if k := deadlocks.Load(); k > 0 {
		t.Logf("DUDOSO: FanOut concurrente devolvió %d interbloqueos (SQLSTATE 40P01) de PostgreSQL", k)
	}
	for _, id := range ids {
		if h1.count[id] != 1 || h2.count[id] != 1 {
			t.Fatalf("evento %s: h1=%d h2=%d, want 1 y 1", id, h1.count[id], h2.count[id])
		}
	}
}

// Fechas extremas y zonas horarias: OccurredAt en 1970 y en hora de Lima
// llegan como el mismo instante.
func TestAdv_OccurredAt_1970AndLimaInstantPreserved(t *testing.T) {
	t.Parallel()
	e := setup(t)
	lima, err := time.LoadLocation("America/Lima")
	if err != nil {
		t.Fatal(err)
	}
	whens := []time.Time{
		time.Unix(0, 0).UTC(),
		time.Unix(-1, 0),
		time.Date(2026, 12, 1, 20, 0, 0, 0, lima),
	}
	byID := map[uuid.UUID]time.Time{}
	for _, w := range whens {
		ev, _ := events.New(evType, uuid.Nil, "", nil)
		ev.OccurredAt = w
		byID[ev.ID] = w
		if err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.pub.Publish(ctx, ev) }); err != nil {
			t.Fatalf("Publish(%v): %v", w, err)
		}
	}
	var mu sync.Mutex
	got := map[uuid.UUID]time.Time{}
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h", evType, func(_ context.Context, ev events.Event) error {
		mu.Lock()
		got[ev.ID] = ev.OccurredAt
		mu.Unlock()
		return nil
	})
	drainAll(t, d, 5)
	for id, w := range byID {
		if !got[id].Equal(w) {
			t.Fatalf("OccurredAt %v llegó como %v", w, got[id])
		}
	}
}

// Fecha fuera del rango de PostgreSQL: Publish devuelve error, no pánico.
func TestAdv_OccurredAt_OutOfRange_IsAnErrorNotAPanic(t *testing.T) {
	t.Parallel()
	e := setup(t)
	ev, _ := events.New(evType, uuid.Nil, "", nil)
	ev.OccurredAt = time.Date(300000, 1, 1, 0, 0, 0, 0, time.UTC)
	err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.pub.Publish(ctx, ev) })
	if err == nil {
		t.Fatal("Publish con año 300000 = nil, want error")
	}
}

// Un manejador que devuelve un error enorme, con NUL y UTF-8 inválido: se
// registra recortado y almacenable.
func TestAdv_HugeDirtyHandlerError_IsStoredCapped(t *testing.T) {
	t.Parallel()
	e := setup(t)
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h", evType, func(context.Context, events.Event) error {
		return errors.New("\x00\xff" + strings.Repeat("ñ😀", 300_000))
	})
	id := e.publish(t, "")
	drainAll(t, d, 3)
	var lastErr string
	if err := e.db.Owner.QueryRow(t.Context(), `
		select coalesce(d.last_error,'') from event_deliveries d join outbox_events o on o.seq = d.event_seq where o.id = $1`, id).Scan(&lastErr); err != nil {
		t.Fatal(err)
	}
	if len(lastErr) == 0 || len(lastErr) > 4010 || !utf8.ValidString(lastErr) || strings.ContainsRune(lastErr, 0) {
		t.Fatalf("last_error mal guardado: len=%d", len(lastErr))
	}
}

// Fuga entre negocios (dudoso): dentro de InOrgTx(a) se puede publicar un
// evento con OrganizationID de b. No hay requisito escrito que lo prohíba.
func TestAdv_PublishEventForOtherOrgInsideOrgTx_Dudoso(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a, b := uuid.New(), uuid.New()
	ev, _ := events.New(evType, b, "", nil)
	err := e.m.InOrgTx(t.Context(), a, func(ctx context.Context) error { return e.pub.Publish(ctx, ev) })
	if err == nil {
		t.Logf("DUDOSO: InOrgTx(%s) publicó un evento de la organización %s sin error; el outbox no tiene RLS y el manejador recibirá OrganizationID = b", a, b)
	}
}

// Rendimiento por partición (dudoso): Run solo repite ProcessBatch si el lote
// salió lleno; con una partición de N eventos cada lote trae 1, así que la
// partición avanza un evento por ciclo de 500 ms.
func TestAdv_Run_SinglePartitionBacklogThroughput_Dudoso(t *testing.T) {
	t.Parallel()
	e := setup(t)
	const n = 8
	for range n {
		e.publish(t, "conv-ráfaga")
	}
	var rec recorder
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h", evType, func(_ context.Context, ev events.Event) error { rec.add(ev); return nil })
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	start := time.Now()
	go func() { done <- d.Run(ctx) }()
	for rec.calls() < n && time.Since(start) < 20*time.Second {
		time.Sleep(20 * time.Millisecond)
	}
	elapsed := time.Since(start)
	cancel()
	if err := <-done; err != nil {
		t.Logf("Run = %v", err)
	}
	if rec.calls() != n {
		t.Fatalf("entregados %d de %d", rec.calls(), n)
	}
	if elapsed > 2*time.Second {
		t.Logf("DUDOSO: %d eventos de una misma partición tardaron %v con Run (~500 ms por evento): 10.000 mensajes de un chat tardarían ~83 min", n, elapsed.Round(time.Millisecond))
	}
}
