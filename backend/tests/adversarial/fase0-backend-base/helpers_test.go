// Package adversarial_test holds the adversarial tests of the Hito A
// (feature/fase0-backend-base): they try to break the platform base
// (transactions with RLS, event bus, scheduled jobs, HTTP helpers, config).
// Integration tests skip under -short through testkit.
package adversarial_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/database"
	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	platformjobs "github.com/ARamosA0/WP_CRM/backend/internal/platform/jobs"
	"github.com/ARamosA0/WP_CRM/backend/internal/shared/events"
	"github.com/ARamosA0/WP_CRM/backend/tests/testkit"
)

const evType = "adversarial.probado"

// clock is a fake clock safe for concurrent use that can also go back.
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

func (c *clock) Set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = t
}

func quiet() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// recorder counts and orders what a handler sees.
type recorder struct {
	mu    sync.Mutex
	seen  []uuid.UUID
	count map[uuid.UUID]int
	byKey map[string][]uuid.UUID
}

func (r *recorder) add(ev events.Event) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.count == nil {
		r.count = map[uuid.UUID]int{}
		r.byKey = map[string][]uuid.UUID{}
	}
	r.seen = append(r.seen, ev.ID)
	r.count[ev.ID]++
	r.byKey[ev.PartitionKey] = append(r.byKey[ev.PartitionKey], ev.ID)
}

func (r *recorder) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.seen)
}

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

func (e env) dispatcher(opts eventbus.Options) *eventbus.Dispatcher {
	if opts.Logger == nil {
		opts.Logger = quiet()
	}
	return eventbus.NewDispatcher(e.db.App, opts)
}

func (e env) runner(opts platformjobs.Options) *platformjobs.Runner {
	if opts.Logger == nil {
		opts.Logger = quiet()
	}
	return platformjobs.NewRunner(e.db.App, opts)
}

func (e env) publish(t *testing.T, key string) uuid.UUID {
	t.Helper()
	ev, err := events.New(evType, uuid.Nil, key, map[string]string{"k": key})
	if err != nil {
		t.Fatal(err)
	}
	if err := e.m.InTx(t.Context(), func(ctx context.Context) error { return e.pub.Publish(ctx, ev) }); err != nil {
		t.Fatal(err)
	}
	return ev.ID
}

// drainAll fans out and processes until nothing is left, or fails after
// maxRounds rounds.
func drainAll(t *testing.T, d *eventbus.Dispatcher, maxRounds int) {
	t.Helper()
	for range maxRounds {
		f, err := d.FanOut(t.Context())
		if err != nil {
			t.Fatalf("FanOut: %v", err)
		}
		n, err := d.ProcessBatch(t.Context())
		if err != nil {
			t.Fatalf("ProcessBatch: %v", err)
		}
		if f == 0 && n == 0 {
			return
		}
	}
	t.Fatalf("no terminó en %d rondas", maxRounds)
}

// randomText returns n bytes of hard-to-compress ASCII.
func randomText(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return base64.RawStdEncoding.EncodeToString(b)[:n]
}
