package lifecycle_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/abdimuy/msp-api/internal/platform/lifecycle"
)

// blockingHooks blocks Start until release is closed, ignoring ctx — the
// shape of a Firebird statement that does not honour cancellation.
type blockingHooks struct {
	entered chan struct{}
	release chan struct{}
}

func (b *blockingHooks) Start(_ context.Context) error {
	close(b.entered)
	<-b.release
	return nil
}

func (b *blockingHooks) Stop(_ context.Context) error { return nil }

func findInFlight(name string) (lifecycle.InFlightHook, bool) {
	for _, h := range lifecycle.InFlight() {
		if h.Component == name {
			return h, true
		}
	}
	return lifecycle.InFlightHook{}, false
}

func TestInFlight_ReportsComponentThatNeverFinishedStarting(t *testing.T) {
	t.Parallel()
	const name = "inflight-test-blocking"
	hooks := &blockingHooks{entered: make(chan struct{}), release: make(chan struct{})}

	app := fx.New(
		fx.Invoke(func(lc fx.Lifecycle) { lifecycle.Append(lc, name, hooks) }),
		fx.NopLogger,
	)
	startDone := make(chan error, 1)
	go func() { startDone <- app.Start(context.Background()) }()

	<-hooks.entered
	time.Sleep(20 * time.Millisecond)
	h, ok := findInFlight(name)
	require.True(t, ok, "a component blocked in Start must be reported as in flight")
	assert.Equal(t, lifecycle.PhaseStart, h.Phase)
	assert.GreaterOrEqual(t, h.Elapsed, 20*time.Millisecond)

	close(hooks.release)
	require.NoError(t, <-startDone)
	_, ok = findInFlight(name)
	assert.False(t, ok, "a component that finished starting is no longer in flight")
	require.NoError(t, app.Stop(context.Background()))
}

func TestInFlight_FailedStartIsNotLeftInFlight(t *testing.T) {
	t.Parallel()
	const name = "inflight-test-failing"
	app := fx.New(
		fx.Invoke(func(lc fx.Lifecycle) {
			lifecycle.Append(lc, name, &fakeHooks{startErr: assert.AnError})
		}),
		fx.NopLogger,
	)
	require.Error(t, app.Start(context.Background()))
	_, ok := findInFlight(name)
	assert.False(t, ok)
}
