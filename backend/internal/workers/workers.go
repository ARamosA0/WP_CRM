// Package workers runs the background loops of the workers process.
package workers

import (
	"context"
	"log/slog"
	"sync"

	"github.com/ARamosA0/WP_CRM/backend/internal/platform/eventbus"
	platformjobs "github.com/ARamosA0/WP_CRM/backend/internal/platform/jobs"
)

// Workers runs the event dispatcher and the job runner.
type Workers struct {
	d      *eventbus.Dispatcher
	r      *platformjobs.Runner
	logger *slog.Logger
}

// New returns Workers over d and r. Handlers and jobs must be registered on
// them before Run.
func New(d *eventbus.Dispatcher, r *platformjobs.Runner, logger *slog.Logger) *Workers {
	return &Workers{d: d, r: r, logger: logger}
}

// Run runs both loops until ctx is canceled and returns once both stopped:
// in progress work is recorded first, and handlers see the cancellation, so
// it returns within seconds.
func (w *Workers) Run(ctx context.Context) error {
	w.logger.Info("workers en marcha")
	var wg sync.WaitGroup
	var derr, rerr error
	wg.Go(func() { derr = w.d.Run(ctx) })
	wg.Go(func() { rerr = w.r.Run(ctx) })
	wg.Wait()
	w.logger.Info("workers detenidos")
	if derr != nil {
		return derr
	}
	return rerr
}
