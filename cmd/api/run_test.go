package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"

	"github.com/abdimuy/msp-api/internal/platform/lifecycle"
)

type stuckHooks struct{ release chan struct{} }

func (s *stuckHooks) Start(_ context.Context) error { <-s.release; return nil }
func (s *stuckHooks) Stop(_ context.Context) error  { return nil }

type failingHooks struct{ err error }

func (f *failingHooks) Start(_ context.Context) error { return f.err }
func (f *failingHooks) Stop(_ context.Context) error  { return nil }

func newBootApp(log *slog.Logger, timeout time.Duration, register func(fx.Lifecycle)) *fx.App {
	return fx.New(
		fx.Invoke(register),
		fx.StartTimeout(timeout),
		fx.WithLogger(func() fxevent.Logger { return lifecycle.NewEventLogger(log) }),
	)
}

// Reproduces the production outage: a hook that ignores ctx outlives fx's
// StartTimeout. Before the fix the process exited 1 with nothing in api.log.
//
// Not parallel: lifecycle.InFlight is process-wide, and a parallel boot test
// would show up in the other's pending_components.
//
//nolint:paralleltest // shares the process-wide lifecycle.InFlight registry
func TestRunApp_StartTimeoutIsLoggedWithTheStuckComponent(t *testing.T) {
	const name = "runapp-test-fb-event-listener"
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(buf, nil))
	stuck := &stuckHooks{release: make(chan struct{})}
	t.Cleanup(func() {
		close(stuck.release)
		// fx abandoned the hook; wait until it returns so the next test
		// does not see it in flight.
		assert.Eventually(t, func() bool {
			return !strings.Contains(lifecycle.FormatInFlight(lifecycle.InFlight()), name)
		}, time.Second, 5*time.Millisecond)
	})

	app := newBootApp(log, 100*time.Millisecond, func(lc fx.Lifecycle) {
		lifecycle.Append(lc, name, stuck)
	})

	err := runApp(app, log)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	out := buf.String()
	t.Log(out)
	assert.Contains(t, out, `level=ERROR msg="el api no pudo arrancar"`)
	assert.Contains(t, out, "context deadline exceeded")
	assert.Contains(t, out, "runapp-test-fb-event-listener (start,")
	assert.Contains(t, out, "start_timeout=100ms")
	assert.Contains(t, out, "elapsed=")
}

//nolint:paralleltest // shares the process-wide lifecycle.InFlight registry
func TestRunApp_HookErrorIsLoggedWithTheComponent(t *testing.T) {
	buf := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(buf, nil))
	boom := errors.New("listener start: pagos max_seq_id: firebird_timeout")

	app := newBootApp(log, time.Second, func(lc fx.Lifecycle) {
		lifecycle.Append(lc, "runapp-test-failing", &failingHooks{err: boom})
	})

	err := runApp(app, log)

	require.ErrorIs(t, err, boom)
	out := buf.String()
	t.Log(out)
	assert.Contains(t, out, `msg="el api no pudo arrancar"`)
	assert.Contains(t, out, "pagos max_seq_id: firebird_timeout")
	assert.Contains(t, out, "lifecycle runapp-test-failing start: ")
}
