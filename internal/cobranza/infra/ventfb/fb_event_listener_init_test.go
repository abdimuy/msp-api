//nolint:misspell // cobranza vocabulary is Spanish per project convention.
package ventfb_test

// Tests for the background cursor initialization of FbEventListener
// (E-COB-066, E-COB-067): Start must not depend on MaxSeqID, nothing is
// delivered before the cursor exists, and Stop never hangs on the retry.

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/abdimuy/msp-api/internal/cobranza/infra/ventfb"
	"github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/eventbus"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// lockedBuffer is a bytes.Buffer safe for the listener goroutine to write
// while the test reads it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// blockingMaxSeq returns a MaxSeqID function that blocks until release is
// closed (then answers value) or ctx is cancelled. entered is closed on the
// first call.
func blockingMaxSeq(value int64, entered, release chan struct{}) func(context.Context, int64) (int64, error) {
	var once sync.Once
	return func(ctx context.Context, _ int64) (int64, error) {
		once.Do(func() { close(entered) })
		select {
		case <-release:
			return value, nil
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
}

// TestListener_E_COB_067_StartRegresaYaConMaxSeqIDLento: with MaxSeqID stuck
// (the production incident: >15 s cold, E-COB-066), Start returns at once
// and the listener stays uninitialized. While it is not initialized:
// it does not subscribe (the event loop has not started), an event delivered
// to handleEvent publishes nothing and does not query the changelog, and a
// manual watermark-probe tick does not even probe. Once MaxSeqID answers, the
// loop starts and the first event reads from the initialized cursor.
//
// Mutations this turns red: removing the guard in handleEvent (Since(0) gets
// called, ids get published, then the nil-map write panics); removing the
// guard in probeWatermarkOnce (the probe is called before init); starting
// the event loop before the initialization (Subscribe is called early).
//
//nolint:paralleltest
func TestListener_E_COB_067_StartRegresaYaConMaxSeqIDLento(t *testing.T) {
	defer goleak.VerifyNone(t, probeLeakIgnores()...)

	bus := eventbus.New()
	defer bus.Close()

	src := &mockSource{subscribeResponses: []subscribeResponse{
		{events: []outbound.FbEvent{{Name: "pagos_changed", Count: 1}}},
	}}
	entered, release := make(chan struct{}), make(chan struct{})
	const initMax = int64(22_388_138)
	pagos := &mockChangelogRepo{
		maxFn: blockingMaxSeq(initMax, entered, release),
		sinceFn: func(_ context.Context, sinceSeq, _ int64, _ int) ([]outbound.ChangelogEntry, error) {
			return []outbound.ChangelogEntry{{SeqID: sinceSeq + 1, PK: 77}}, nil
		},
	}
	saldos := &mockChangelogRepo{}
	var probeCalls atomic.Int64
	probe := ventfb.WatermarkProbe(func(_ context.Context) (int64, error) {
		probeCalls.Add(1)
		return ventfb.SentinelNoActiveTx, nil
	})
	l := ventfb.NewFbEventListener(src, bus, nil, pagos, saldos, nil,
		ventfb.WithWatermarkProbe(probe),
		ventfb.WithWatermarkProbeInterval(noProbeInterval))

	pagosCh, unsub := bus.Subscribe("pagos_changed")
	defer unsub()

	inicio := time.Now()
	require.NoError(t, l.Start(context.Background()))
	assert.Less(t, time.Since(inicio), 100*time.Millisecond, "Start no espera a MaxSeqID")

	<-entered // the background init is now inside MaxSeqID
	assert.False(t, l.Initialized())
	assert.Equal(t, int64(1), probeCalls.Load(), "sólo el probe del init")

	// Pre-init deliveries: nothing may come out of them.
	ctx := context.Background()
	l.HandleEventForTest(ctx, outbound.FbEvent{Name: "pagos_changed", Count: 1})
	l.ProbeWatermarkOnce(ctx)
	time.Sleep(20 * time.Millisecond)

	assert.Empty(t, pagos.getSinceCalls(), "antes del init no se consulta el changelog")
	assert.Equal(t, int64(1), probeCalls.Load(), "antes del init el sondeo no corre")
	assert.Equal(t, 0, src.subscribeCallCount(), "el bucle de eventos arranca después del init")
	select {
	case ids := <-pagosCh:
		t.Fatalf("se publicó %v antes de inicializar el cursor", ids)
	default:
	}

	close(release)
	requireInitialized(t, l)

	select {
	case ids := <-pagosCh:
		assert.Equal(t, []int{77}, ids)
	case <-time.After(2 * time.Second):
		t.Fatal("tras el init el evento debía entregarse")
	}
	calls := pagos.getSinceCalls()
	require.NotEmpty(t, calls)
	assert.Equal(t, initMax, calls[0].SinceSeq, "el primer Since parte del cursor inicializado, nunca de 0")

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, l.Stop(stopCtx))
}

// TestListener_E_COB_067_StopDuranteElReintentoNoCuelga: with MaxSeqID
// failing and the listener waiting on the backoff, Stop returns promptly and
// leaves no goroutine behind.
//
//nolint:paralleltest
func TestListener_E_COB_067_StopDuranteElReintentoNoCuelga(t *testing.T) {
	bus := eventbus.New()
	defer bus.Close()

	src := &mockSource{}
	pagos := &mockChangelogRepo{maxFn: func(context.Context, int64) (int64, error) {
		return 0, errors.New("firebird_timeout")
	}}
	fc := newFakeClock()
	l := ventfb.NewFbEventListener(src, bus, nil, pagos, &mockChangelogRepo{}, nil,
		ventfb.WithWatermarkProbe(func(context.Context) (int64, error) { return ventfb.SentinelNoActiveTx, nil }),
		ventfb.WithWatermarkProbeInterval(noProbeInterval),
		ventfb.WithClock(fc),
		ventfb.WithBackoffSchedule([]time.Duration{time.Hour}))

	require.NoError(t, l.Start(context.Background()))
	require.Eventually(t, func() bool { return len(fc.durations()) == 1 },
		2*time.Second, time.Millisecond, "debía quedar esperando el backoff")

	stopCtx, cancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	inicio := time.Now()
	require.NoError(t, l.Stop(stopCtx), "Stop no debe colgarse en el reintento")
	assert.Less(t, time.Since(inicio), 200*time.Millisecond)
	assert.Equal(t, 0, src.subscribeCallCount())

	fc.stop()
	time.Sleep(20 * time.Millisecond)
	goleak.VerifyNone(t, probeLeakIgnores()...)
}

// TestListener_E_COB_067_StopDuranteMaxSeqIDNoCuelga: Stop while MaxSeqID is
// in flight cancels its context and waits for the goroutine.
//
//nolint:paralleltest
func TestListener_E_COB_067_StopDuranteMaxSeqIDNoCuelga(t *testing.T) {
	defer goleak.VerifyNone(t, probeLeakIgnores()...)

	bus := eventbus.New()
	defer bus.Close()

	src := &mockSource{}
	entered := make(chan struct{})
	pagos := &mockChangelogRepo{maxFn: blockingMaxSeq(1, entered, make(chan struct{}))}
	l := ventfb.NewFbEventListener(src, bus, nil, pagos, &mockChangelogRepo{}, nil,
		ventfb.WithWatermarkProbe(func(context.Context) (int64, error) { return ventfb.SentinelNoActiveTx, nil }),
		ventfb.WithWatermarkProbeInterval(noProbeInterval))

	require.NoError(t, l.Start(context.Background()))
	<-entered

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, l.Stop(stopCtx))
	assert.False(t, l.Initialized())
	assert.Equal(t, 0, src.subscribeCallCount())
}

// TestListener_E_COB_067_TrasReintentosEntregaNormal: MaxSeqID fails twice,
// then succeeds; the listener initializes from that value, subscribes, and
// delivers. Each failure is logged at WARN with the attempt count, and the
// success at INFO with the attempts it took.
//
//nolint:paralleltest
func TestListener_E_COB_067_TrasReintentosEntregaNormal(t *testing.T) {
	defer goleak.VerifyNone(t, probeLeakIgnores()...)

	bus := eventbus.New()
	defer bus.Close()

	src := &mockSource{subscribeResponses: []subscribeResponse{
		{events: []outbound.FbEvent{{Name: "saldos_changed", Count: 1}}},
	}}
	var intentos atomic.Int64
	saldos := &mockChangelogRepo{
		maxFn: func(context.Context, int64) (int64, error) {
			if intentos.Add(1) <= 2 {
				return 0, errors.New("firebird_timeout: la base de datos no respondió a tiempo")
			}
			return 1_799_807, nil
		},
		sinceFn: func(_ context.Context, sinceSeq, _ int64, _ int) ([]outbound.ChangelogEntry, error) {
			return []outbound.ChangelogEntry{{SeqID: sinceSeq + 1, PK: 5}}, nil
		},
	}
	logs := &lockedBuffer{}
	fc := newFakeClock()
	defer fc.stop()
	l := ventfb.NewFbEventListener(src, bus, nil, &mockChangelogRepo{}, saldos,
		slog.New(slog.NewTextHandler(logs, nil)),
		ventfb.WithWatermarkProbe(func(context.Context) (int64, error) { return ventfb.SentinelNoActiveTx, nil }),
		ventfb.WithWatermarkProbeInterval(noProbeInterval),
		ventfb.WithClock(fc),
		ventfb.WithBackoffSchedule([]time.Duration{time.Second, 2 * time.Second}))

	saldosCh, unsub := bus.Subscribe("saldos_changed")
	defer unsub()

	require.NoError(t, l.Start(context.Background()))
	for i := range 2 {
		require.Eventually(t, func() bool { return len(fc.durations()) == i+1 },
			2*time.Second, time.Millisecond, "backoff %d", i+1)
		assert.False(t, l.Initialized())
		fc.tick()
	}
	requireInitialized(t, l)

	select {
	case ids := <-saldosCh:
		assert.Equal(t, []int{5}, ids)
	case <-time.After(2 * time.Second):
		t.Fatal("tras el init el evento debía entregarse")
	}
	assert.Equal(t, int64(1_799_807), saldos.getSinceCalls()[0].SinceSeq)
	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second}, fc.durations())

	out := logs.String()
	assert.Equal(t, 2, strings.Count(out, "level=WARN msg=fb_event_listener.init_failed"), out)
	assert.Contains(t, out, "failed_attempts=2")
	assert.Contains(t, out, "saldos max_seq_id: firebird_timeout")
	assert.Contains(t, out, "level=INFO msg=fb_event_listener.initialized_cursor")
	assert.Contains(t, out, "attempts=3")
	assert.NotContains(t, out, "level=ERROR")

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, l.Stop(stopCtx))
}

// TestListener_E_COB_067_SiTardaMuchoLogDeError: every tenth consecutive
// failure is logged at ERROR so a listener that never initializes is visible
// to whoever reads api.log for errors.
//
//nolint:paralleltest
func TestListener_E_COB_067_SiTardaMuchoLogDeError(t *testing.T) {
	bus := eventbus.New()
	defer bus.Close()

	pagos := &mockChangelogRepo{maxFn: func(context.Context, int64) (int64, error) {
		return 0, errors.New("firebird_timeout")
	}}
	logs := &lockedBuffer{}
	fc := newFakeClock()
	l := ventfb.NewFbEventListener(&mockSource{}, bus, nil, pagos, &mockChangelogRepo{},
		slog.New(slog.NewTextHandler(logs, nil)),
		ventfb.WithWatermarkProbe(func(context.Context) (int64, error) { return ventfb.SentinelNoActiveTx, nil }),
		ventfb.WithWatermarkProbeInterval(noProbeInterval),
		ventfb.WithClock(fc),
		ventfb.WithBackoffSchedule([]time.Duration{time.Second}))

	require.NoError(t, l.Start(context.Background()))
	for i := range 10 {
		require.Eventually(t, func() bool { return len(fc.durations()) == i+1 },
			2*time.Second, time.Millisecond, "backoff %d", i+1)
		if i < 9 {
			fc.tick()
		}
	}

	out := logs.String()
	assert.Equal(t, 9, strings.Count(out, "level=WARN msg=fb_event_listener.init_failed"), out)
	assert.Equal(t, 1, strings.Count(out, "level=ERROR msg=fb_event_listener.init_still_failing"), out)
	assert.Contains(t, out, "failed_attempts=10")

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, l.Stop(stopCtx))
	fc.stop()
	time.Sleep(20 * time.Millisecond)
	goleak.VerifyNone(t, probeLeakIgnores()...)
}

// TestListener_E_COB_067_UnNuevoStartReiniciaElCursor: after Stop, a new
// Start leaves the listener uninitialized until its own MaxSeqID answers;
// the previous run's cursor is not reused.
//
//nolint:paralleltest
func TestListener_E_COB_067_UnNuevoStartReiniciaElCursor(t *testing.T) {
	defer goleak.VerifyNone(t, probeLeakIgnores()...)

	bus := eventbus.New()
	defer bus.Close()

	var corrida atomic.Int64
	entered, release := make(chan struct{}), make(chan struct{})
	segunda := blockingMaxSeq(200, entered, release)
	pagos := &mockChangelogRepo{maxFn: func(ctx context.Context, w int64) (int64, error) {
		if corrida.Load() == 1 {
			return 100, nil
		}
		return segunda(ctx, w)
	}}
	src := &mockSource{subscribeResponses: []subscribeResponse{{}, {}}}
	l := ventfb.NewFbEventListener(src, bus, nil, pagos, &mockChangelogRepo{}, nil,
		ventfb.WithWatermarkProbe(func(context.Context) (int64, error) { return ventfb.SentinelNoActiveTx, nil }),
		ventfb.WithWatermarkProbeInterval(noProbeInterval))

	stop := func() {
		stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		require.NoError(t, l.Stop(stopCtx))
	}

	corrida.Store(1)
	require.NoError(t, l.Start(context.Background()))
	requireInitialized(t, l)
	stop()

	corrida.Store(2)
	require.NoError(t, l.Start(context.Background()))
	<-entered
	assert.False(t, l.Initialized(), "el cursor de la corrida anterior no se reutiliza")
	close(release)
	requireInitialized(t, l)
	stop()
}

// TestListener_E_COB_068_ElInitLlevaTechoDeServidorDe60s: every statement of
// an initialization attempt (watermark probe and both MaxSeqID) runs with a
// 60 s server ceiling — the only thing that bounds an attempt, since the
// driver ignores cancellation. Mutation: dropping WithStatementTimeout (or
// changing its value) in initCursorOnce turns this red.
//
//nolint:paralleltest
func TestListener_E_COB_068_ElInitLlevaTechoDeServidorDe60s(t *testing.T) {
	defer goleak.VerifyNone(t, probeLeakIgnores()...)

	bus := eventbus.New()
	defer bus.Close()

	var mu sync.Mutex
	var vistos []time.Duration
	registrar := func(ctx context.Context) {
		d, ok := firebird.StatementTimeout(ctx)
		if !ok {
			d = -1
		}
		mu.Lock()
		vistos = append(vistos, d)
		mu.Unlock()
	}
	maxFn := func(ctx context.Context, _ int64) (int64, error) { registrar(ctx); return 1, nil }
	l := ventfb.NewFbEventListener(&mockSource{}, bus, nil,
		&mockChangelogRepo{maxFn: maxFn}, &mockChangelogRepo{maxFn: maxFn}, nil,
		ventfb.WithWatermarkProbe(func(ctx context.Context) (int64, error) {
			registrar(ctx)
			return ventfb.SentinelNoActiveTx, nil
		}),
		ventfb.WithWatermarkProbeInterval(noProbeInterval))

	require.NoError(t, l.Start(context.Background()))
	requireInitialized(t, l)

	mu.Lock()
	got := append([]time.Duration(nil), vistos...)
	mu.Unlock()
	assert.Equal(t, []time.Duration{time.Minute, time.Minute, time.Minute}, got,
		"probe del watermark, MaxSeqID de pagos y de saldos")

	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, l.Stop(stopCtx))
}

// TestListener_E_COB_068_UnStartAMitadDeUnEventoNoTruena: a handleEvent that
// passed the guard and is querying the changelog while the listener is
// stopped and started again (Start resets the cursor to nil) must not write
// into the nil map. Mutation: dropping the nil check before the cursor write
// panics here.
//
//nolint:paralleltest
func TestListener_E_COB_068_UnStartAMitadDeUnEventoNoTruena(t *testing.T) {
	defer goleak.VerifyNone(t, probeLeakIgnores()...)

	bus := eventbus.New()
	defer bus.Close()

	var corrida atomic.Int64
	corrida.Store(1)
	entered, release := make(chan struct{}), make(chan struct{})
	segunda := blockingMaxSeq(200, entered, release)
	var l *ventfb.FbEventListener
	pagos := &mockChangelogRepo{
		maxFn: func(ctx context.Context, w int64) (int64, error) {
			if corrida.Load() == 1 {
				return 100, nil
			}
			return segunda(ctx, w)
		},
		sinceFn: func(context.Context, int64, int64, int) ([]outbound.ChangelogEntry, error) {
			// While this event is in flight: Stop, then Start a run whose
			// MaxSeqID blocks, so the cursor is nil when handleEvent writes.
			stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			require.NoError(t, l.Stop(stopCtx))
			corrida.Store(2)
			require.NoError(t, l.Start(context.Background()))
			<-entered
			return []outbound.ChangelogEntry{{SeqID: 150, PK: 9}}, nil
		},
	}
	l = ventfb.NewFbEventListener(&mockSource{subscribeResponses: []subscribeResponse{{}, {}}}, bus, nil,
		pagos, &mockChangelogRepo{}, nil,
		ventfb.WithWatermarkProbe(func(context.Context) (int64, error) { return ventfb.SentinelNoActiveTx, nil }),
		ventfb.WithWatermarkProbeInterval(noProbeInterval))

	require.NoError(t, l.Start(context.Background()))
	requireInitialized(t, l)

	assert.NotPanics(t, func() {
		l.HandleEventForTest(context.Background(), outbound.FbEvent{Name: "pagos_changed", Count: 1})
	})
	assert.False(t, l.Initialized(), "la escritura no debe resucitar el cursor de la corrida anterior")

	close(release)
	requireInitialized(t, l)
	stopCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	require.NoError(t, l.Stop(stopCtx))
}
