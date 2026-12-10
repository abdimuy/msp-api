package lifecycle_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"

	"github.com/abdimuy/msp-api/internal/platform/lifecycle"
)

func newBufLogger() (*bytes.Buffer, *slog.Logger) {
	buf := &bytes.Buffer{}
	return buf, slog.New(slog.NewTextHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

func TestEventLogger_SuccessfulStartAndStopWriteNothing(t *testing.T) {
	t.Parallel()
	buf, log := newBufLogger()
	app := fx.New(
		fx.Invoke(func(lc fx.Lifecycle) {
			lc.Append(fx.Hook{
				OnStart: func(context.Context) error { return nil },
				OnStop:  func(context.Context) error { return nil },
			})
		}),
		fx.WithLogger(func() fxevent.Logger { return lifecycle.NewEventLogger(log) }),
	)
	require.NoError(t, app.Start(context.Background()))
	require.NoError(t, app.Stop(context.Background()))
	assert.Empty(t, buf.String(), "the normal log must stay clean on a healthy boot")
}

func TestEventLogger_HookErrorIsLoggedWithCalleeAndRuntime(t *testing.T) {
	t.Parallel()
	buf, log := newBufLogger()
	app := fx.New(
		fx.Invoke(func(lc fx.Lifecycle) {
			lc.Append(fx.Hook{OnStart: func(context.Context) error {
				return errors.New("pagos max_seq_id: firebird_timeout")
			}})
		}),
		fx.WithLogger(func() fxevent.Logger { return lifecycle.NewEventLogger(log) }),
	)
	require.Error(t, app.Start(context.Background()))

	out := buf.String()
	assert.Contains(t, out, "level=ERROR")
	assert.Contains(t, out, "pagos max_seq_id: firebird_timeout")
	assert.Contains(t, out, "callee=")
	assert.Contains(t, out, "runtime=")
	assert.Contains(t, out, "fx: el arranque falló")
}

func TestEventLogger_TimeoutNamesTheHookStillRunning(t *testing.T) {
	t.Parallel()
	buf, log := newBufLogger()
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	app := fx.New(
		fx.Invoke(registerStuckHook(release)),
		fx.WithLogger(func() fxevent.Logger { return lifecycle.NewEventLogger(log) }),
	)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, app.Start(ctx), context.DeadlineExceeded)

	out := buf.String()
	assert.Contains(t, out, "fx: el arranque falló")
	assert.Contains(t, out, "registerStuckHook", "the hook fx was still waiting on must be named")
}

func registerStuckHook(release <-chan struct{}) func(fx.Lifecycle) {
	return func(lc fx.Lifecycle) {
		lc.Append(fx.Hook{OnStart: func(context.Context) error {
			<-release
			return nil
		}})
	}
}

func TestEventLogger_ConstructorErrorIsLogged(t *testing.T) {
	t.Parallel()
	buf, log := newBufLogger()
	app := fx.New(
		fx.Provide(func() (*bytes.Buffer, error) { return nil, errors.New("config invalida") }),
		fx.Invoke(func(*bytes.Buffer) {}),
		fx.WithLogger(func() fxevent.Logger { return lifecycle.NewEventLogger(log) }),
	)
	require.Error(t, app.Err())
	assert.Contains(t, buf.String(), "config invalida")
}
