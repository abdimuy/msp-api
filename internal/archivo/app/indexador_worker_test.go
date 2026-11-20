package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

func TestIndexadorArchivo_WarmUpYStopIdempotente(t *testing.T) {
	t.Parallel()
	r := &pagedReader{pages: [][]outbound.Venta{{venta(id1)}}}
	ix := &fakeIndice{}
	s := app.NewService(r, &fakeStore{}).WithIndice(ix)
	w := app.NewIndexadorArchivo(s, app.IndexadorConfig{Interval: time.Hour}, nil)

	ctx, cancel := context.WithCancel(context.Background())
	require.NoError(t, w.Start(ctx))
	require.NoError(t, w.Start(ctx)) // idempotent
	cancel()                         // fx cancels the start ctx; loop must survive

	assert.Eventually(t, func() bool { return len(ix.snapshot()) == 1 }, 2*time.Second, 5*time.Millisecond)

	require.NoError(t, w.Stop(context.Background()))
	require.NoError(t, w.Stop(context.Background()))
}

func TestIndexadorArchivo_ErrorNoMataElBucle(t *testing.T) {
	t.Parallel()
	r := &pagedReader{errAt: 1}
	s := app.NewService(r, &fakeStore{}).WithIndice(&fakeIndice{})
	w := app.NewIndexadorArchivo(s, app.IndexadorConfig{Interval: 10 * time.Millisecond}, nil)
	require.NoError(t, w.Start(context.Background()))
	assert.Eventually(t, func() bool { return r.callCount() >= 2 }, 2*time.Second, 5*time.Millisecond)
	require.NoError(t, w.Stop(context.Background()))
}
