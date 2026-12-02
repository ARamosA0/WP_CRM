package adversarial_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	platformjobs "github.com/ARamosA0/WP_CRM/backend/internal/platform/jobs"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/jobs"
	"github.com/ARamosA0/WP_CRM/backend/internal/workers"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

// Plan, Tarea 8: Workers.Run "termina en ≤ 5 s al cancelar el contexto".
// Ataque: al cancelar, hay un manejador de evento, una tarea y una periódica
// (que retiene el bloqueo consultivo) esperando el contexto. Además, el
// intento interrumpido se devuelve: la entrega queda pendiente sin gastar
// intentos.
func TestAdv_Workers_StopWithBusyHandlersAndPeriodic(t *testing.T) {
	t.Parallel()
	e := setup(t)
	evID := e.publish(t, "conv-1")
	if err := e.schedule(t, jobs.Job{Kind: jobKind, RunAt: time.Now().Add(-time.Second), DedupeKey: "lenta"}); err != nil {
		t.Fatal(err)
	}
	var started, evStarted, jobStarted, perStarted atomic.Int32
	block := func(ctx context.Context, c *atomic.Int32) error {
		c.Add(1)
		started.Add(1)
		<-ctx.Done()
		return ctx.Err()
	}
	d := e.dispatcher(eventbus.Options{})
	d.Subscribe("h", evType, func(ctx context.Context, _ events.Event) error { return block(ctx, &evStarted) })
	r := e.runner(platformjobs.Options{})
	r.Register(jobKind, func(ctx context.Context, _ jobs.Job) error { return block(ctx, &jobStarted) })
	r.Periodic("lenta", time.Hour, func(ctx context.Context) error { return block(ctx, &perStarted) })
	w := workers.New(d, r, quiet())

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- w.Run(ctx) }()
	deadline := time.Now().Add(3 * time.Second)
	for started.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if evStarted.Load() == 0 || perStarted.Load() == 0 {
		cancel()
		if err := <-done; err != nil {
			t.Logf("Run = %v", err)
		}
		t.Fatalf("no arrancaron el manejador (%d) y la periódica (%d)", evStarted.Load(), perStarted.Load())
	}
	if jobStarted.Load() == 0 {
		t.Logf("DUDOSO: mientras la periódica corre, RunDue no toma ninguna tarea programada vencida (en 3 s): una periódica lenta deja sin servicio a las tareas de ese proceso")
	}
	start := time.Now()
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run = %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Workers.Run no terminó en 5 s tras cancelar")
	}
	t.Logf("se detuvo en %v", time.Since(start).Round(time.Millisecond))

	var status string
	var attempts int
	if err := e.db.Owner.QueryRow(t.Context(), `
		select d.status, d.attempts from event_deliveries d join outbox_events o on o.seq = d.event_seq where o.id = $1`, evID).Scan(&status, &attempts); err != nil {
		t.Fatal(err)
	}
	if status != "pending" || attempts != 0 {
		t.Fatalf("entrega interrumpida: status=%s attempts=%d, want pending/0", status, attempts)
	}
	jstatus, jattempts, _ := e.jobState(t, "lenta")
	if jstatus != "pending" || jattempts != 0 {
		t.Fatalf("tarea interrumpida: status=%s attempts=%d, want pending/0", jstatus, jattempts)
	}
}

// Dudoso (fuga entre negocios): DedupeKey y Cancel son globales, no por
// negocio. Una clave igual en otro negocio se ignora en silencio, y Cancel
// desde InOrgTx(b) cancela la tarea del negocio a.
func TestAdv_Job_DedupeAndCancelCrossOrg_Dudoso(t *testing.T) {
	t.Parallel()
	e := setup(t)
	a, b := uuid.New(), uuid.New()
	s := platformjobs.NewScheduler(e.m)
	key := "recordatorio:1"
	for _, org := range []uuid.UUID{a, b} {
		err := e.m.InOrgTx(t.Context(), org, func(ctx context.Context) error {
			return s.Schedule(ctx, jobs.Job{Kind: jobKind, OrganizationID: org, RunAt: time.Now().Add(time.Hour), DedupeKey: key})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	var n int
	if err := e.db.Owner.QueryRow(t.Context(), `select count(*) from scheduled_jobs where status = 'pending'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n == 1 {
		t.Logf("DUDOSO: la tarea del negocio b con la misma DedupeKey que la de a se ignoró sin error")
	}
	if err := e.m.InOrgTx(t.Context(), b, func(ctx context.Context) error { return s.Cancel(ctx, key) }); err != nil {
		t.Fatal(err)
	}
	var canceledA int
	if err := e.db.Owner.QueryRow(t.Context(), `select count(*) from scheduled_jobs where organization_id = $1 and status = 'canceled'`, a).Scan(&canceledA); err != nil {
		t.Fatal(err)
	}
	if canceledA > 0 {
		t.Logf("DUDOSO: Cancel dentro de InOrgTx(b) canceló la tarea del negocio a")
	}
}

// Fuga entre negocios por reutilización de conexiones: con un pool de UNA
// conexión, tras InOrgTx(a) (confirmada, deshecha o con pánico) una consulta
// fuera de transacción y un InTx no ven filas de a (§7.4: "La transacción
// fija app.organization_id").
func TestAdv_RLS_OrgDoesNotLeakToNextUserOfConnection(t *testing.T) {
	t.Parallel()
	db := testkit.NewPostgres(t)
	probe(t, db)
	sep := "?"
	if strings.Contains(db.AppURL, "?") {
		sep = "&"
	}
	pool, err := pgxpool.New(t.Context(), db.AppURL+sep+"pool_max_conns=1")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	m := database.NewTxManager(pool)
	a := uuid.New()
	seedOrgs(t, m, a)

	check := func(label string) {
		t.Helper()
		var n int
		if err := pool.QueryRow(t.Context(), `select count(*) from rls_probe`).Scan(&n); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		if n != 0 {
			t.Fatalf("%s: la siguiente consulta en la conexión ve %d filas de a", label, n)
		}
		if got := countIn(t, m, uuid.Nil); got != 0 {
			t.Fatalf("%s: InTx ve %d filas", label, got)
		}
	}
	_ = countIn(t, m, a)
	check("tras confirmar")
	_ = m.InOrgTx(t.Context(), a, func(context.Context) error { return context.Canceled })
	check("tras deshacer")
	func() {
		defer func() { _ = recover() }()
		_ = m.InOrgTx(t.Context(), a, func(context.Context) error { panic("boom") })
	}()
	check("tras pánico")
	ctx, cancel := context.WithCancel(t.Context())
	_ = m.InOrgTx(ctx, a, func(ctx context.Context) error {
		cancel()
		var n int
		return m.Q(ctx).QueryRow(ctx, `select count(*) from rls_probe`).Scan(&n)
	})
	check("tras cancelar el contexto a mitad")
}
