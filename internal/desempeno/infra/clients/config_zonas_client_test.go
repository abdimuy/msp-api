package clients_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desempenoclients "github.com/abdimuy/msp-api/internal/desempeno/infra/clients"
)

type fakeConfigZonas struct {
	ids []int
	err error
}

func (f fakeConfigZonas) ZonasExcluidasDesempeno(context.Context) ([]int, error) { return f.ids, f.err }

func TestConfigZonasClient_ConvierteAMapa(t *testing.T) {
	t.Parallel()
	got, err := desempenoclients.NewConfigZonasClient(fakeConfigZonas{ids: []int{23301, 5}}).ZonasExcluidas(context.Background())
	require.NoError(t, err)
	assert.Equal(t, map[int]bool{23301: true, 5: true}, got)
	assert.False(t, got[21563])
}

func TestConfigZonasClient_PropagaElError(t *testing.T) {
	t.Parallel()
	boom := errors.New("firebird caído")
	_, err := desempenoclients.NewConfigZonasClient(fakeConfigZonas{err: boom}).ZonasExcluidas(context.Background())
	require.ErrorIs(t, err, boom)
}
