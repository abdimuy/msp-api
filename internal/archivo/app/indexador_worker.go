package app

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

// IndexadorConfig tunes the worker's cadence. Zero values fall
// back to sensible production defaults.
type IndexadorConfig struct {
	// Interval is how often the worker wakes to pass the Meilisearch
	// ventas index. Default 5 minutes.
	Interval time.Duration
}

func (c *IndexadorConfig) applyDefaults() {
	if c.Interval <= 0 {
		c.Interval = 5 * time.Minute
	}
}

// IndexadorArchivo periodically calls Service.IndexarArchivo to keep the
// archived sales in the search index. It only adds or refreshes documents,
// never deletes. Same lifecycle design as the ventas pass worker: an
// immediate warm-up, then a ticker; errors are logged as warnings and the
// loop continues. It satisfies lifecycle.Hooks (Start/Stop).
type IndexadorArchivo struct {
	svc    *Service
	cfg    IndexadorConfig
	logger *slog.Logger

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	done    chan struct{}
}

// NewIndexadorArchivo builds a worker. cfg zero values are replaced
// with defaults.
func NewIndexadorArchivo(
	svc *Service,
	cfg IndexadorConfig,
	logger *slog.Logger,
) *IndexadorArchivo {
	cfg.applyDefaults()
	if logger == nil {
		logger = slog.Default()
	}
	return &IndexadorArchivo{
		svc:    svc,
		cfg:    cfg,
		logger: logger,
	}
}

// Start launches the background loop goroutine. Idempotent: a second Start
// while already running is a no-op. Satisfies the lifecycle.Hooks interface.
func (w *IndexadorArchivo) Start(ctx context.Context) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.running {
		return nil
	}
	// fx cancels the OnStart ctx (and applies its StartTimeout deadline) once
	// the start phase completes, so the loop must NOT inherit either or its
	// first pass — a full-catalog query — dies with "context deadline
	// exceeded". Keep ctx's values (trace/log) but drop fx's
	// cancellation+deadline; Stop() cancels loopCtx explicitly for clean
	// shutdown.
	loopCtx, cancel := context.WithCancel(context.WithoutCancel(ctx))
	w.cancel = cancel
	w.done = make(chan struct{})
	w.running = true
	go w.loop(loopCtx)
	return nil
}

// Stop signals the background goroutine to exit and waits for it to drain.
// Idempotent. Satisfies the lifecycle.Hooks interface.
func (w *IndexadorArchivo) Stop(ctx context.Context) error {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return nil
	}
	w.cancel()
	done := w.done
	w.running = false
	w.mu.Unlock()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// loop runs until ctx is cancelled. It fires an immediate warm-up pass
// on first entry, then continues on a ticker (initial tick before waiting).
func (w *IndexadorArchivo) loop(ctx context.Context) {
	defer close(w.done)
	ticker := time.NewTicker(w.cfg.Interval)
	defer ticker.Stop()
	// Warm-up: populate the index immediately so search is available ASAP.
	w.tick(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			w.tick(ctx)
		}
	}
}

// tick executes one pass, measuring elapsed time. Errors are
// logged as warnings and the loop continues — a transient DB or
// Meilisearch failure should not kill the worker.
func (w *IndexadorArchivo) tick(ctx context.Context) {
	start := time.Now()
	n, err := w.svc.IndexarArchivo(ctx)
	if err != nil {
		w.logger.WarnContext(
			ctx, "indexador_archivo.tick_failed",
			slog.Int("docs", n),
			slog.String("error", err.Error()),
		)
		return
	}
	w.logger.InfoContext(
		ctx, "indexador_archivo.tick_done",
		slog.Int("docs", n),
		slog.Duration("elapsed", time.Since(start)),
	)
}
