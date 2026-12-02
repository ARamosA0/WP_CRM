package jobs_test

import (
	"context"
	"encoding/json"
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
	platformjobs "github.com/ARamosA0/WP_CRM/backend/internal/platform/jobs"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/jobs"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

const kind = "prueba.recordatorio"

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

// recorder counts the jobs a handler sees, by the "n" field of their payload.
type recorder struct {
	mu    sync.Mutex
	total int
	count map[string]int
	last  jobs.Job
}

func (r *recorder) add(j jobs.Job) {
	var p struct{ N string }
	_ = json.Unmarshal(j.Payload, &p)
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.count == nil {
		r.count = map[string]int{}
	}
	r.total++
	r.count[p.N]++
	r.last = j
}

func (r *recorder) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.total
}

func (r *recorder) of(n string) int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.count[n]
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

type env struct {
	db  *testkit.DB
	m   *database.TxManager
	sch *platformjobs.Scheduler
}

func setup(t *testing.T) env {
	t.Helper()
	db := testkit.NewPostgres(t)
	m := database.NewTxManager(db.App)
	return env{db: db, m: m, sch: platformjobs.NewScheduler(m)}
}

func job(n string, runAt time.Time, dedupeKey string) jobs.Job {
	return jobs.Job{
		Kind:      kind,
		RunAt:     runAt,
		Payload:   json.RawMessage(fmt.Sprintf(`{"n":%q}`, n)),
		DedupeKey: dedupeKey,
	}
}

func (e env) schedule(t *testing.T, j jobs.Job) {
	t.Helper()
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.sch.Schedule(ctx, j) }); err != nil {
		t.Fatalf("Schedule = %v, want nil", err)
	}
}

func (e env) cancel(t *testing.T, dedupeKey string) {
	t.Helper()
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.sch.Cancel(ctx, dedupeKey) }); err != nil {
		t.Fatalf("Cancel = %v, want nil", err)
	}
}

func (e env) runner(opts platformjobs.Options) *platformjobs.Runner {
	if opts.Logger == nil {
		opts.Logger = quiet()
	}
	return platformjobs.NewRunner(e.db.App, opts)
}

func mustRunDue(t *testing.T, r *platformjobs.Runner) int {
	t.Helper()
	n, err := r.RunDue(t.Context())
	if err != nil {
		t.Fatalf("RunDue = %v, want nil", err)
	}
	return n
}

// jobRow reads the newest job with dedupeKey.
func (e env) jobRow(t *testing.T, dedupeKey string) (status string, attempts int, lastErr string) {
	t.Helper()
	err := e.db.Owner.QueryRow(t.Context(), `
		select status, attempts, coalesce(last_error, '') from scheduled_jobs
		where dedupe_key = $1 order by id desc limit 1`, dedupeKey).Scan(&status, &attempts, &lastErr)
	if err != nil {
		t.Fatalf("leer la tarea %q: %v", dedupeKey, err)
	}
	return status, attempts, lastErr
}

func (e env) pending(t *testing.T, where string, args ...any) int {
	t.Helper()
	var n int
	if err := e.db.Owner.QueryRow(t.Context(),
		`select count(*) from scheduled_jobs where status = 'pending' and `+where, args...).Scan(&n); err != nil {
		t.Fatalf("contar tareas pendientes: %v", err)
	}
	return n
}

// Catches: running jobs before RunAt, running a done job again, or handing
// the handler an empty Job.
func TestRunDue_RunsOnlyDueJobsOnce(t *testing.T) {
	e := setup(t)
	clk := newClock()
	var rec recorder
	r := e.runner(platformjobs.Options{Now: clk.Now})
	r.Register(kind, func(_ context.Context, j jobs.Job) error { rec.add(j); return nil })

	org := uuid.New()
	j1 := job("j1", clk.Now().Add(-time.Second), "j1")
	j1.OrganizationID = org
	e.schedule(t, j1)
	e.schedule(t, job("j2", clk.Now().Add(time.Hour), "j2"))
	if n := mustRunDue(t, r); n != 1 {
		t.Fatalf("primer RunDue tomó %d tareas, want 1", n)
	}
	mustRunDue(t, r)
	if rec.of("j1") != 1 || rec.of("j2") != 0 {
		t.Fatalf("llamadas j1 = %d, j2 = %d, want 1 y 0", rec.of("j1"), rec.of("j2"))
	}
	if rec.last.Kind != kind || rec.last.DedupeKey != "j1" || rec.last.OrganizationID != org || !strings.Contains(string(rec.last.Payload), `"j1"`) {
		t.Fatalf("tarea entregada = %+v, want la tarea j1 tal como se programó", rec.last)
	}
	if status, _, _ := e.jobRow(t, "j1"); status != "done" {
		t.Fatalf("estado de j1 = %s, want done", status)
	}
}

// Catches: a dedupe key that does not dedupe, or a duplicate reported as an
// error that would roll back the caller's transaction.
func TestSchedule_DedupeKeyIgnoresSecond(t *testing.T) {
	e := setup(t)
	at := time.Now().Add(time.Hour)
	e.schedule(t, job("a", at, "sin-respuesta:conv-1"))
	e.schedule(t, job("b", at, "sin-respuesta:conv-1"))
	if n := e.pending(t, "dedupe_key = $1", "sin-respuesta:conv-1"); n != 1 {
		t.Fatalf("tareas pendientes con la clave = %d, want 1", n)
	}
}

// Catches: storing a missing dedupe key as an empty string so that every job without a
// key collides with the first one and is silently dropped.
func TestSchedule_WithoutDedupeKeyKeepsAll(t *testing.T) {
	e := setup(t)
	at := time.Now().Add(time.Hour)
	e.schedule(t, job("a", at, ""))
	e.schedule(t, job("b", at, ""))
	if n := e.pending(t, "kind = $1", kind); n != 2 {
		t.Fatalf("tareas pendientes sin clave = %d, want 2", n)
	}
}

// Catches: a job written outside the caller's unit of work, which would run
// for changes that were rolled back.
func TestSchedule_RequiresTransaction(t *testing.T) {
	e := setup(t)
	err := e.sch.Schedule(t.Context(), job("a", time.Now(), "a"))
	if !errors.Is(err, platformjobs.ErrNoTransaction) {
		t.Fatalf("Schedule sin transacción = %v, want ErrNoTransaction", err)
	}
}

// Catches: Cancel not taking effect, so the job runs anyway.
func TestCancel_PreventsRun(t *testing.T) {
	e := setup(t)
	clk := newClock()
	var rec recorder
	r := e.runner(platformjobs.Options{Now: clk.Now})
	r.Register(kind, func(_ context.Context, j jobs.Job) error { rec.add(j); return nil })

	e.schedule(t, job("a", clk.Now().Add(-time.Second), "sin-respuesta:conv-1"))
	// The control job proves the runner works, so the test cannot pass on a
	// runner that runs nothing.
	e.schedule(t, job("control", clk.Now().Add(-time.Second), "sin-respuesta:conv-2"))
	e.cancel(t, "sin-respuesta:conv-1")
	mustRunDue(t, r)
	if rec.of("a") != 0 || rec.of("control") != 1 {
		t.Fatalf("llamadas cancelada = %d, control = %d, want 0 y 1", rec.of("a"), rec.of("control"))
	}
}

// Catches: a cancelled job that keeps its dedupe key reserved (for example,
// left as 'pending' with a flag), so the next Schedule with that key is
// ignored and the reminder is lost.
func TestCancel_FreesTheDedupeKey(t *testing.T) {
	e := setup(t)
	clk := newClock()
	var rec recorder
	r := e.runner(platformjobs.Options{Now: clk.Now})
	r.Register(kind, func(_ context.Context, j jobs.Job) error { rec.add(j); return nil })

	e.schedule(t, job("viejo", clk.Now().Add(-time.Second), "sin-respuesta:conv-1"))
	e.cancel(t, "sin-respuesta:conv-1")
	e.schedule(t, job("nuevo", clk.Now().Add(-time.Second), "sin-respuesta:conv-1"))
	if n := e.pending(t, "dedupe_key = $1", "sin-respuesta:conv-1"); n != 1 {
		t.Fatalf("tareas pendientes con la clave tras Cancel y Schedule = %d, want 1", n)
	}
	mustRunDue(t, r)
	if rec.of("viejo") != 0 || rec.of("nuevo") != 1 {
		t.Fatalf("llamadas viejo = %d, nuevo = %d, want 0 y 1", rec.of("viejo"), rec.of("nuevo"))
	}
}

// Catches: retrying without backoff, retrying past MaxAttempts, or never
// marking the job dead.
func TestRunDue_FailureRetriesThenDead(t *testing.T) {
	e := setup(t)
	clk := newClock()
	const wait = time.Minute
	var rec recorder
	r := e.runner(platformjobs.Options{MaxAttempts: 3, Now: clk.Now, Backoff: func(int) time.Duration { return wait }})
	r.Register(kind, func(_ context.Context, j jobs.Job) error { rec.add(j); return errors.New("falla") })

	e.schedule(t, job("a", clk.Now().Add(-time.Second), "a"))
	for attempt := 1; attempt <= 3; attempt++ {
		mustRunDue(t, r)
		if n := rec.calls(); n != attempt {
			t.Fatalf("tras el intento %d: llamadas = %d", attempt, n)
		}
		// Not due before its backoff.
		mustRunDue(t, r)
		if n := rec.calls(); n != attempt {
			t.Fatalf("antes del backoff del intento %d: llamadas = %d, want %d", attempt, n, attempt)
		}
		clk.Advance(wait + time.Second)
	}
	status, attempts, lastErr := e.jobRow(t, "a")
	if status != "dead" || attempts != 3 || lastErr != "falla" {
		t.Fatalf("tarea = (%s, %d, %q), want (dead, 3, \"falla\")", status, attempts, lastErr)
	}
	mustRunDue(t, r)
	if n := rec.calls(); n != 3 {
		t.Fatalf("un cuarto RunDue llamó al manejador: llamadas = %d, want 3", n)
	}
}

// Catches: a panicking job that kills the workers process or is left
// 'processing' until its lease expires instead of being recorded as a failure.
func TestRunDue_PanicIsRecordedAsFailure(t *testing.T) {
	e := setup(t)
	clk := newClock()
	r := e.runner(platformjobs.Options{Now: clk.Now})
	r.Register(kind, func(context.Context, jobs.Job) error { panic("boom") })

	e.schedule(t, job("a", clk.Now().Add(-time.Second), "a"))
	if _, err := r.RunDue(t.Context()); err != nil {
		t.Fatalf("RunDue = %v, want nil", err)
	}
	status, attempts, lastErr := e.jobRow(t, "a")
	if status != "pending" || attempts != 1 || !strings.Contains(lastErr, "boom") {
		t.Fatalf("tarea = (%s, %d, %q), want (pending, 1, …boom…)", status, attempts, lastErr)
	}
}

// Catches: a job taken by a runner that died staying 'processing' forever.
func TestRunDue_ExpiredLeaseIsReclaimed(t *testing.T) {
	e := setup(t)
	var rec recorder
	r := e.runner(platformjobs.Options{})
	r.Register(kind, func(_ context.Context, j jobs.Job) error { rec.add(j); return nil })

	e.schedule(t, job("a", time.Now().Add(-time.Minute), "a"))
	if _, err := e.db.Owner.Exec(t.Context(), `
		update scheduled_jobs set status = 'processing', attempts = 1, locked_until = now() - interval '1 second'`); err != nil {
		t.Fatal(err)
	}
	mustRunDue(t, r)
	if n := rec.calls(); n != 1 {
		t.Fatalf("llamadas = %d, want 1", n)
	}
	if status, _, _ := e.jobRow(t, "a"); status != "done" {
		t.Fatalf("estado = %s, want done", status)
	}
}

// Catches: a runner taking jobs whose kind it has no handler for, which
// would burn their attempts (or mark them dead) in a process that cannot
// run them.
func TestRunDue_LeavesUnknownKindsForOthers(t *testing.T) {
	e := setup(t)
	clk := newClock()
	var rec recorder
	other := e.runner(platformjobs.Options{Now: clk.Now})
	other.Register("prueba.otra", func(context.Context, jobs.Job) error { return nil })

	e.schedule(t, job("a", clk.Now().Add(-time.Second), "a"))
	if n := mustRunDue(t, other); n != 0 {
		t.Fatalf("RunDue de otro tipo tomó %d tareas, want 0", n)
	}
	if status, attempts, _ := e.jobRow(t, "a"); status != "pending" || attempts != 0 {
		t.Fatalf("tarea = (%s, %d), want (pending, 0)", status, attempts)
	}

	owner := e.runner(platformjobs.Options{Now: clk.Now})
	owner.Register(kind, func(_ context.Context, j jobs.Job) error { rec.add(j); return nil })
	mustRunDue(t, owner)
	if n := rec.calls(); n != 1 {
		t.Fatalf("el runner del tipo no corrió la tarea: llamadas = %d, want 1", n)
	}
}

// Catches: missing FOR UPDATE SKIP LOCKED (or an equivalent guard), so two
// runners take the same job.
func TestRunDue_ConcurrentRunnersDoNotDoubleProcess(t *testing.T) {
	e := setup(t)
	const total = 100
	past := time.Now().Add(-time.Minute)
	for i := range total {
		e.schedule(t, job(fmt.Sprintf("j-%d", i), past, fmt.Sprintf("j-%d", i)))
	}
	var rec recorder
	h := func(_ context.Context, j jobs.Job) error { rec.add(j); return nil }
	rs := []*platformjobs.Runner{e.runner(platformjobs.Options{BatchSize: 7}), e.runner(platformjobs.Options{BatchSize: 7})}
	for _, r := range rs {
		r.Register(kind, h)
	}

	var wg sync.WaitGroup
	errs := make([]error, len(rs))
	for i, r := range rs {
		wg.Go(func() {
			for idle := 0; idle < 3; {
				n, err := r.RunDue(t.Context())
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
	for i := range total {
		if n := rec.of(fmt.Sprintf("j-%d", i)); n != 1 {
			t.Fatalf("la tarea j-%d se procesó %d veces, want 1", i, n)
		}
	}
}

// Catches: a periodic function that runs once per runner or once per
// RunDue instead of once per interval across every runner, or that never
// runs again after its interval.
func TestPeriodic_RunsOncePerIntervalAcrossRunners(t *testing.T) {
	e := setup(t)
	clk := newClock()
	var mu sync.Mutex
	calls := 0
	fn := func(context.Context) error {
		mu.Lock()
		defer mu.Unlock()
		calls++
		return nil
	}
	got := func() int {
		mu.Lock()
		defer mu.Unlock()
		return calls
	}
	r1 := e.runner(platformjobs.Options{Now: clk.Now})
	r2 := e.runner(platformjobs.Options{Now: clk.Now})
	r1.Periodic("vencimientos", time.Hour, fn)
	r2.Periodic("vencimientos", time.Hour, fn)

	mustRunDue(t, r1)
	mustRunDue(t, r2)
	mustRunDue(t, r1)
	if n := got(); n != 1 {
		t.Fatalf("llamadas en el primer intervalo = %d, want 1", n)
	}
	clk.Advance(59 * time.Minute)
	mustRunDue(t, r2)
	if n := got(); n != 1 {
		t.Fatalf("llamadas a los 59 min = %d, want 1", n)
	}
	clk.Advance(2 * time.Minute)
	mustRunDue(t, r1)
	mustRunDue(t, r2)
	if n := got(); n != 2 {
		t.Fatalf("llamadas a los 61 min = %d, want 2", n)
	}
}
