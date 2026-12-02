package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/jobs"
)

const (
	// pollInterval is how often Run looks for work when idle.
	pollInterval = 500 * time.Millisecond
	// recordTimeout bounds writing a job's outcome, which runs even after
	// the caller's context is canceled so the outcome is not lost.
	recordTimeout = 5 * time.Second
	// maxErrorLen caps last_error.
	maxErrorLen = 4000
	// backToPending is the status of a job that goes back to wait for its
	// next attempt. If the same dedupe key was scheduled again while it ran,
	// the new pending job replaces it, so it ends 'canceled' instead of
	// colliding with the one-pending-job-per-key index.
	backToPending = `case when dedupe_key is not null and exists (
		select 1 from scheduled_jobs o
		where o.dedupe_key = scheduled_jobs.dedupe_key and o.status = 'pending' and o.id <> scheduled_jobs.id)
		then 'canceled' else 'pending' end`
)

// Options tunes a Runner, like eventbus.Options tunes a Dispatcher. Zero or
// negative values take the defaults.
type Options struct {
	// BatchSize is how many jobs RunDue takes at once (20).
	BatchSize int
	// MaxAttempts is how many times a job runs before it is marked dead (8).
	MaxAttempts int
	// Lease is how long a taken job stays reserved; after it, another runner
	// may take it again. Each handler call is limited to it (5m).
	Lease time.Duration
	// Backoff is the wait after failed attempt number attempt (1, 2…)
	// before the next one (min(2^attempt s, 1h)).
	Backoff func(attempt int) time.Duration
	// Now is the clock (time.Now).
	Now func() time.Time
	// Logger receives failures and dead jobs (slog.Default()).
	Logger *slog.Logger
}

func defaultBackoff(attempt int) time.Duration {
	if attempt >= 12 { // 2^12 s > 1 h; also avoids overflowing the shift.
		return time.Hour
	}
	return time.Duration(1<<max(attempt, 0)) * time.Second
}

func (o Options) withDefaults() Options {
	if o.BatchSize <= 0 {
		o.BatchSize = 20
	}
	if o.MaxAttempts <= 0 {
		o.MaxAttempts = 8
	}
	if o.Lease <= 0 {
		o.Lease = 5 * time.Minute
	}
	if o.Backoff == nil {
		o.Backoff = defaultBackoff
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return o
}

type periodic struct {
	name  string
	every time.Duration
	fn    func(ctx context.Context) error
}

// Runner runs due scheduled jobs and periodic functions. Several runners,
// in one or more processes, may run over the same database: each job runs
// on one of them at a time. Delivery is at least once, so handlers must be
// idempotent.
type Runner struct {
	pool *pgxpool.Pool
	opts Options

	mu        sync.RWMutex
	handlers  map[string]func(ctx context.Context, j jobs.Job) error
	periodics []periodic
}

// NewRunner returns a Runner over pool.
func NewRunner(pool *pgxpool.Pool, opts Options) *Runner {
	return &Runner{pool: pool, opts: opts.withDefaults(), handlers: map[string]func(context.Context, jobs.Job) error{}}
}

// Register makes h run the jobs of kind. A runner takes only the kinds
// registered on it. It panics on an empty kind, a nil handler or a kind
// already registered: those are programming errors.
func (r *Runner) Register(kind string, h func(ctx context.Context, j jobs.Job) error) {
	if strings.TrimSpace(kind) == "" || h == nil {
		panic("jobs: Register requiere tipo y manejador")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.handlers[kind]; dup {
		panic(fmt.Sprintf("jobs: el tipo %q ya está registrado", kind))
	}
	r.handlers[kind] = h
}

// Periodic runs fn at most once per every across all runners that share
// the database, starting with the first RunDue. A failing fn is logged and
// waits for the next interval like a successful one. It panics on an empty
// name, a non-positive interval or a nil fn.
func (r *Runner) Periodic(name string, every time.Duration, fn func(ctx context.Context) error) {
	if strings.TrimSpace(name) == "" || every <= 0 || fn == nil {
		panic("jobs: Periodic requiere nombre, intervalo positivo y función")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.periodics = append(r.periodics, periodic{name: name, every: every, fn: fn})
}

// RunDue runs the due periodic functions and then up to BatchSize due jobs
// of the registered kinds, concurrently and outside the statement that took
// them. It returns how many scheduled jobs it took. A handler error or
// panic is recorded on its job, not returned: the error is only for
// failures to reach the database.
//
// A job is due when it is pending and its next attempt has come, or
// processing with an expired lease.
func (r *Runner) RunDue(ctx context.Context) (int, error) {
	perr := r.runPeriodics(ctx)
	kinds := r.kinds()
	if len(kinds) == 0 {
		return 0, perr
	}
	taken, err := r.take(ctx, kinds)
	if err != nil {
		return 0, errors.Join(perr, err)
	}
	var wg sync.WaitGroup
	errs := make([]error, len(taken)+1)
	errs[len(taken)] = perr
	for i, j := range taken {
		wg.Go(func() { errs[i] = r.process(ctx, j) })
	}
	wg.Wait()
	return len(taken), errors.Join(errs...)
}

// takenJob is a job taken by RunDue.
type takenJob struct {
	id       int64
	attempts int
	job      jobs.Job
}

// take reserves the due jobs in one statement; FOR UPDATE SKIP LOCKED keeps
// two runners from taking the same row.
func (r *Runner) take(ctx context.Context, kinds []string) ([]takenJob, error) {
	now := r.opts.Now()
	rows, err := r.pool.Query(ctx, `
		with due as (
			select id from scheduled_jobs
			where kind = any($1)
			  and ((status = 'pending' and next_attempt_at <= $2)
			    or (status = 'processing' and locked_until < $2))
			order by next_attempt_at, id
			limit $3
			for update skip locked
		)
		update scheduled_jobs j
		set status = 'processing', locked_until = $4, attempts = j.attempts + 1
		from due
		where j.id = due.id
		returning j.id, j.attempts, j.kind,
		          coalesce(j.organization_id, '00000000-0000-0000-0000-000000000000'),
		          j.run_at, j.payload::text, coalesce(j.dedupe_key, '')`,
		kinds, now, r.opts.BatchSize, now.Add(r.opts.Lease))
	if err != nil {
		return nil, fmt.Errorf("tomar tareas: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (takenJob, error) {
		var t takenJob
		var payload string
		err := row.Scan(&t.id, &t.attempts, &t.job.Kind, &t.job.OrganizationID, &t.job.RunAt, &payload, &t.job.DedupeKey)
		t.job.Payload = []byte(payload)
		return t, err
	})
}

// process runs one taken job and records its outcome.
func (r *Runner) process(ctx context.Context, t takenJob) error {
	log := r.opts.Logger.With("tarea", t.id, "tipo", t.job.Kind, "intento", t.attempts)

	// Only a job taken again after an expired lease gets here past the
	// limit: the process running its last attempt died.
	if t.attempts > r.opts.MaxAttempts {
		log.Error("tarea descartada: venció el plazo de su último intento")
		return r.record(ctx, t, `status = 'dead', locked_until = null, last_error = $3`,
			"se agotaron los intentos: venció el plazo del último")
	}

	runErr := r.call(ctx, t)
	switch {
	case runErr == nil:
		return r.record(ctx, t, `status = 'done', locked_until = null, last_error = null`)
	case ctx.Err() != nil:
		// Shutting down is not the handler's fault: give the attempt back.
		return r.record(ctx, t,
			`status = `+backToPending+`, attempts = attempts - 1, locked_until = null, next_attempt_at = $3`,
			r.opts.Now())
	case t.attempts >= r.opts.MaxAttempts:
		log.Error("tarea descartada tras el último intento", "error", runErr)
		return r.record(ctx, t, `status = 'dead', locked_until = null, last_error = $3`, errorText(runErr))
	default:
		wait := max(r.opts.Backoff(t.attempts), 0)
		log.Warn("falló la tarea; se reintentará", "error", runErr, "espera", wait)
		return r.record(ctx, t,
			`status = `+backToPending+`, locked_until = null, next_attempt_at = $3, last_error = $4`,
			r.opts.Now().Add(wait), errorText(runErr))
	}
}

// call runs the handler within the lease, turning a panic into an error.
func (r *Runner) call(ctx context.Context, t takenJob) (err error) {
	r.mu.RLock()
	h := r.handlers[t.job.Kind]
	r.mu.RUnlock()
	if h == nil {
		return fmt.Errorf("el tipo %q no está registrado en este proceso", t.job.Kind)
	}
	hctx, cancel := context.WithTimeout(ctx, r.opts.Lease)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("pánico en la tarea: %v", p)
		}
	}()
	return h(hctx, t.job)
}

// record applies set (whose parameters start at $3) to t only while it is
// still the attempt this runner took: if its lease expired and another
// runner took it, that one owns the outcome.
func (r *Runner) record(ctx context.Context, t takenJob, set string, args ...any) error {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	tag, err := r.pool.Exec(rctx,
		`update scheduled_jobs set `+set+` where id = $1 and status = 'processing' and attempts = $2`,
		append([]any{t.id, t.attempts}, args...)...)
	if err != nil {
		return fmt.Errorf("registrar la tarea %d: %w", t.id, err)
	}
	if tag.RowsAffected() == 0 {
		r.opts.Logger.Warn("otro proceso tomó la tarea al vencer su plazo; no se registra este resultado", "tarea", t.id)
	}
	return nil
}

// runPeriodics runs each due periodic function. Its transaction holds an
// advisory lock on the name while fn runs, so two runners never run it at
// once, and periodic_runs records when it last ran.
func (r *Runner) runPeriodics(ctx context.Context) error {
	r.mu.RLock()
	ps := slices.Clone(r.periodics)
	r.mu.RUnlock()
	var errs []error
	for _, p := range ps {
		errs = append(errs, r.runPeriodic(ctx, p))
	}
	return errors.Join(errs...)
}

func (r *Runner) runPeriodic(ctx context.Context, p periodic) error {
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var locked bool
		if err := tx.QueryRow(ctx, `select pg_try_advisory_xact_lock(hashtext($1))`, p.name).Scan(&locked); err != nil {
			return err
		}
		if !locked {
			return nil // Another runner is running it now.
		}
		now := r.opts.Now()
		var last time.Time
		err := tx.QueryRow(ctx, `select last_run_at from periodic_runs where name = $1`, p.name).Scan(&last)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
		case err != nil:
			return err
		case now.Before(last.Add(p.every)):
			return nil
		}
		if _, err := tx.Exec(ctx, `
			insert into periodic_runs (name, last_run_at) values ($1, $2)
			on conflict (name) do update set last_run_at = excluded.last_run_at`, p.name, now); err != nil {
			return err
		}
		if err := r.callPeriodic(ctx, p); err != nil && ctx.Err() == nil {
			r.opts.Logger.Error("falló la tarea periódica; se reintentará en el siguiente intervalo",
				"periodica", p.name, "error", err)
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("tarea periódica %q: %w", p.name, err)
	}
	return nil
}

func (r *Runner) callPeriodic(ctx context.Context, p periodic) (err error) {
	defer func() {
		if rec := recover(); rec != nil {
			err = fmt.Errorf("pánico en la tarea periódica: %v", rec)
		}
	}()
	return p.fn(ctx)
}

// Run calls RunDue until ctx is canceled, polling every 500 ms when there is
// nothing to do. It returns nil once ctx is canceled and the jobs in
// progress have been recorded.
func (r *Runner) Run(ctx context.Context) error {
	t := time.NewTicker(pollInterval)
	defer t.Stop()
	for {
		r.drain(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// drain runs batches while they come back full.
func (r *Runner) drain(ctx context.Context) {
	for ctx.Err() == nil {
		n, err := r.RunDue(ctx)
		if err != nil && ctx.Err() == nil {
			r.opts.Logger.Error("falló la ejecución de tareas", "error", err)
		}
		if err != nil || n < r.opts.BatchSize {
			return
		}
	}
}

func (r *Runner) kinds() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	return slices.Collect(maps.Keys(r.handlers))
}

// errorText makes err storable as text: valid UTF-8, no NUL bytes, capped.
func errorText(err error) string {
	s := strings.ReplaceAll(strings.ToValidUTF8(err.Error(), "�"), "\x00", "")
	if len(s) > maxErrorLen {
		s = strings.ToValidUTF8(s[:maxErrorLen], "") + "…"
	}
	return s
}

func storable(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
