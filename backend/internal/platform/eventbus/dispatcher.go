package eventbus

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

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
)

const (
	// pollInterval is how often Run looks for work when idle.
	pollInterval = 500 * time.Millisecond
	// fanOutBatch is how many outbox events one fan-out transaction takes.
	fanOutBatch = 500
	// recordTimeout bounds writing a delivery's outcome, which runs even
	// after the caller's context is canceled so the outcome is not lost.
	recordTimeout = 5 * time.Second
	// maxErrorLen caps last_error.
	maxErrorLen = 4000
)

// Options tunes a Dispatcher. Zero or negative values take the defaults.
type Options struct {
	// BatchSize is how many deliveries ProcessBatch takes at once (20).
	BatchSize int
	// MaxAttempts is how many times a delivery runs before it is marked
	// dead (8).
	MaxAttempts int
	// Lease is how long a taken delivery stays reserved; after it, another
	// dispatcher may take it again. Each handler call is limited to it (5m).
	Lease time.Duration
	// Backoff is the wait after failed attempt number attempt (1, 2…)
	// before the next one (DefaultBackoff).
	Backoff func(attempt int) time.Duration
	// Now is the clock (time.Now).
	Now func() time.Time
	// Logger receives failures and dead deliveries (slog.Default()).
	Logger *slog.Logger
}

// DefaultBackoff waits 2^attempt seconds, up to one hour.
func DefaultBackoff(attempt int) time.Duration {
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
		o.Backoff = DefaultBackoff
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	return o
}

// Dispatcher delivers outbox events to the handlers subscribed to them.
// Several dispatchers, in one or more processes, may run over the same
// database: each delivery runs on one of them at a time.
//
// Delivery is at least once. For each handler, events of the same non-empty
// partition key run one at a time in outbox order, and one that keeps
// failing holds back the later ones until it succeeds or is marked dead.
// Outbox order is write order: two transactions that publish to the same
// key at once may commit in the other order, so publishers that need a
// strict order serialize themselves (for example, by locking the row the
// key refers to).
//
// Every process must subscribe the same handlers: fan-out creates
// deliveries only for the handlers known to the dispatcher that runs it.
type Dispatcher struct {
	pool *pgxpool.Pool
	opts Options

	mu sync.RWMutex
	// handlers maps event type → handler name → handler.
	handlers map[string]map[string]events.Handler
}

// NewDispatcher returns a Dispatcher over pool.
func NewDispatcher(pool *pgxpool.Pool, opts Options) *Dispatcher {
	return &Dispatcher{pool: pool, opts: opts.withDefaults(), handlers: map[string]map[string]events.Handler{}}
}

// Subscribe makes h receive the events of eventType under handlerName,
// which identifies its deliveries in the database and must not change
// between versions. One name may be subscribed to several types. It panics
// on an empty name or type, a nil handler, or a name already subscribed to
// eventType: those are programming errors.
func (d *Dispatcher) Subscribe(handlerName, eventType string, h events.Handler) {
	if strings.TrimSpace(handlerName) == "" || strings.TrimSpace(eventType) == "" || h == nil {
		panic("eventbus: Subscribe requiere nombre, tipo de evento y manejador")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	byName := d.handlers[eventType]
	if byName == nil {
		byName = map[string]events.Handler{}
		d.handlers[eventType] = byName
	}
	if _, dup := byName[handlerName]; dup {
		panic(fmt.Sprintf("eventbus: el manejador %q ya está suscrito a %q", handlerName, eventType))
	}
	byName[handlerName] = h
}

// FanOut creates one pending delivery per outbox event not yet fanned out
// and handler subscribed to its type, and marks those events as fanned out.
// It returns how many events it fanned out; none when no handler is
// subscribed here. A concurrent fan-out of the same events waits for this
// one instead of skipping ahead, so deliveries are created in outbox order.
func (d *Dispatcher) FanOut(ctx context.Context) (int, error) {
	subs := d.subscriptions()
	if len(subs) == 0 {
		// A process without handlers must not mark events as fanned out:
		// the processes that do have them would never see those events.
		return 0, nil
	}
	total := 0
	for {
		n, err := d.fanOutBatch(ctx, subs)
		total += n
		if err != nil || n < fanOutBatch {
			return total, err
		}
	}
}

func (d *Dispatcher) fanOutBatch(ctx context.Context, subs map[string][]string) (int, error) {
	n := 0
	err := pgx.BeginFunc(ctx, d.pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			select seq, type, partition_key from outbox_events
			where fanned_out_at is null order by seq limit $1`, fanOutBatch)
		if err != nil {
			return fmt.Errorf("leer eventos por repartir: %w", err)
		}
		var seqs, delSeqs []int64
		var delHandlers, delKeys []string
		for rows.Next() {
			var seq int64
			var typ, key string
			if err := rows.Scan(&seq, &typ, &key); err != nil {
				rows.Close()
				return fmt.Errorf("leer eventos por repartir: %w", err)
			}
			seqs = append(seqs, seq)
			for _, h := range subs[typ] {
				delSeqs, delHandlers, delKeys = append(delSeqs, seq), append(delHandlers, h), append(delKeys, key)
			}
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("leer eventos por repartir: %w", err)
		}
		if len(seqs) == 0 {
			return nil
		}
		now := d.opts.Now()
		if _, err := tx.Exec(ctx, `
			insert into event_deliveries (event_seq, handler, partition_key, status, next_attempt_at)
			select s, h, k, 'pending', $4 from unnest($1::bigint[], $2::text[], $3::text[]) as u(s, h, k)
			order by s
			on conflict (event_seq, handler) do nothing`,
			delSeqs, delHandlers, delKeys, now); err != nil {
			return fmt.Errorf("crear entregas: %w", err)
		}
		if _, err := tx.Exec(ctx, `update outbox_events set fanned_out_at = $2 where seq = any($1)`, seqs, now); err != nil {
			return fmt.Errorf("marcar eventos repartidos: %w", err)
		}
		n = len(seqs)
		return nil
	})
	if err != nil {
		return 0, err
	}
	return n, nil
}

// delivery is a delivery taken by ProcessBatch, with its event.
type delivery struct {
	id       int64
	handler  string
	attempts int
	ev       events.Event
}

// ProcessBatch takes up to BatchSize ready deliveries of the handlers
// subscribed here and runs them concurrently, outside the statement that
// took them, so each one starts within its lease. It returns how many it
// took. A handler error or panic is recorded on its delivery, not
// returned: the error is only for failures to reach the database.
//
// A delivery is ready when it is pending and due, or processing with an
// expired lease, and no earlier delivery of the same handler and non-empty
// partition key is pending or processing. Dead deliveries do not hold back
// the later ones.
func (d *Dispatcher) ProcessBatch(ctx context.Context) (int, error) {
	names := d.handlerNames()
	if len(names) == 0 {
		return 0, nil
	}
	taken, err := d.take(ctx, names)
	if err != nil {
		return 0, err
	}
	var wg sync.WaitGroup
	errs := make([]error, len(taken))
	for i, del := range taken {
		wg.Go(func() { errs[i] = d.process(ctx, del) })
	}
	wg.Wait()
	return len(taken), errors.Join(errs...)
}

// take reserves the ready deliveries in one statement. FOR UPDATE SKIP
// LOCKED keeps two dispatchers from taking the same row; a row another
// dispatcher took after this statement's snapshot is re-checked against
// its new status and left out.
func (d *Dispatcher) take(ctx context.Context, names []string) ([]delivery, error) {
	now := d.opts.Now()
	rows, err := d.pool.Query(ctx, `
		with ready as (
			select del.id from event_deliveries del
			where del.handler = any($1)
			  and ((del.status = 'pending' and del.next_attempt_at <= $2)
			    or (del.status = 'processing' and del.locked_until < $2))
			  and (del.partition_key = '' or not exists (
			    select 1 from event_deliveries prev
			    where prev.handler = del.handler
			      and prev.partition_key = del.partition_key
			      and prev.event_seq < del.event_seq
			      and prev.status in ('pending', 'processing')))
			order by del.event_seq
			limit $3
			for update skip locked
		)
		update event_deliveries del
		set status = 'processing', locked_until = $4, attempts = del.attempts + 1
		from ready, outbox_events ev
		where del.id = ready.id and ev.seq = del.event_seq
		returning del.id, del.handler, del.attempts,
		          ev.id, ev.type, coalesce(ev.organization_id, '00000000-0000-0000-0000-000000000000'),
		          ev.partition_key, ev.occurred_at, ev.payload::text`,
		names, now, d.opts.BatchSize, now.Add(d.opts.Lease))
	if err != nil {
		return nil, fmt.Errorf("tomar entregas: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (delivery, error) {
		var del delivery
		var payload string
		err := row.Scan(&del.id, &del.handler, &del.attempts,
			&del.ev.ID, &del.ev.Type, &del.ev.OrganizationID, &del.ev.PartitionKey, &del.ev.OccurredAt, &payload)
		del.ev.Payload = []byte(payload)
		return del, err
	})
}

// process runs one taken delivery and records its outcome.
func (d *Dispatcher) process(ctx context.Context, del delivery) error {
	log := d.opts.Logger.With("entrega", del.id, "manejador", del.handler, "evento", del.ev.ID,
		"tipo", del.ev.Type, "intento", del.attempts)

	// Only a delivery taken again after an expired lease gets here past the
	// limit: the process running its last attempt died.
	if del.attempts > d.opts.MaxAttempts {
		log.Error("entrega descartada: venció el plazo de su último intento")
		return d.record(ctx, del, `status = 'dead', locked_until = null, last_error = $3`,
			"se agotaron los intentos: venció el plazo del último")
	}

	runErr := d.call(ctx, del)
	switch {
	case runErr == nil:
		return d.record(ctx, del, `status = 'done', locked_until = null, last_error = null`)
	case ctx.Err() != nil:
		// Shutting down is not the handler's fault: give the attempt back.
		return d.record(ctx, del,
			`status = 'pending', attempts = attempts - 1, locked_until = null, next_attempt_at = $3`,
			d.opts.Now())
	case del.attempts >= d.opts.MaxAttempts:
		log.Error("entrega descartada tras el último intento", "error", runErr)
		return d.record(ctx, del, `status = 'dead', locked_until = null, last_error = $3`, errorText(runErr))
	default:
		wait := max(d.opts.Backoff(del.attempts), 0)
		log.Warn("falló la entrega; se reintentará", "error", runErr, "espera", wait)
		return d.record(ctx, del,
			`status = 'pending', locked_until = null, next_attempt_at = $3, last_error = $4`,
			d.opts.Now().Add(wait), errorText(runErr))
	}
}

// call runs the handler within the lease, turning a panic into an error.
func (d *Dispatcher) call(ctx context.Context, del delivery) (err error) {
	h := d.handler(del.ev.Type, del.handler)
	if h == nil {
		return fmt.Errorf("el manejador %q no está suscrito a %q en este proceso", del.handler, del.ev.Type)
	}
	hctx, cancel := context.WithTimeout(ctx, d.opts.Lease)
	defer cancel()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("pánico en el manejador: %v", r)
		}
	}()
	return h(hctx, del.ev)
}

// record applies set (whose parameters start at $3) to del only while it
// is still the attempt this dispatcher took: if its lease expired and
// another dispatcher took it, that one owns the outcome.
func (d *Dispatcher) record(ctx context.Context, del delivery, set string, args ...any) error {
	rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), recordTimeout)
	defer cancel()
	tag, err := d.pool.Exec(rctx,
		`update event_deliveries set `+set+` where id = $1 and status = 'processing' and attempts = $2`,
		append([]any{del.id, del.attempts}, args...)...)
	if err != nil {
		return fmt.Errorf("registrar la entrega %d: %w", del.id, err)
	}
	if tag.RowsAffected() == 0 {
		d.opts.Logger.Warn("otro despachador tomó la entrega al vencer su plazo; no se registra este resultado",
			"entrega", del.id, "manejador", del.handler)
	}
	return nil
}

// errorText makes err storable as text: valid UTF-8, no NUL bytes, capped.
func errorText(err error) string {
	s := strings.ReplaceAll(strings.ToValidUTF8(err.Error(), "�"), "\x00", "")
	if len(s) > maxErrorLen {
		s = strings.ToValidUTF8(s[:maxErrorLen], "") + "…"
	}
	return s
}

func (d *Dispatcher) handler(eventType, name string) events.Handler {
	d.mu.RLock()
	defer d.mu.RUnlock()
	return d.handlers[eventType][name]
}

// subscriptions returns event type → handler names, sorted.
func (d *Dispatcher) subscriptions() map[string][]string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	subs := make(map[string][]string, len(d.handlers))
	for typ, byName := range d.handlers {
		subs[typ] = slices.Sorted(maps.Keys(byName))
	}
	return subs
}

// handlerNames returns the names of every handler subscribed here.
func (d *Dispatcher) handlerNames() []string {
	d.mu.RLock()
	defer d.mu.RUnlock()
	var names []string
	for _, byName := range d.handlers {
		for name := range byName {
			if !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// Run fans out and processes deliveries until ctx is canceled, polling
// every 500 ms when there is nothing to do. It returns nil once ctx is
// canceled and the deliveries in progress have been recorded.
func (d *Dispatcher) Run(ctx context.Context) error {
	t := time.NewTicker(pollInterval)
	defer t.Stop()
	for {
		d.drain(ctx)
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
	}
}

// drain fans out and processes batches while there is work. A batch takes
// one delivery per partition, and finishing it readies the next one of
// that partition (and handlers publish new events): stopping at a batch
// that is not full would make a burst of one person's messages wait one
// poll interval per message.
func (d *Dispatcher) drain(ctx context.Context) {
	for ctx.Err() == nil {
		fanned, err := d.FanOut(ctx)
		if err != nil && ctx.Err() == nil {
			d.opts.Logger.Error("falló el reparto de eventos", "error", err)
		}
		n, err := d.ProcessBatch(ctx)
		if err != nil && ctx.Err() == nil {
			d.opts.Logger.Error("falló el procesamiento de entregas", "error", err)
		}
		if err != nil || (n == 0 && fanned == 0) {
			return
		}
	}
}
