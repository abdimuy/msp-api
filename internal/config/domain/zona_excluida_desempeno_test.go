package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	configdomain "github.com/abdimuy/msp-api/internal/config/domain"
)

func TestNuevaZonaExcluidaDesempeno(t *testing.T) {
	t.Parallel()
	por := uuid.New()
	ahora := time.Date(2026, 10, 16, 15, 0, 0, 0, time.UTC)
	z, err := configdomain.NuevaZonaExcluidaDesempeno(23301, por, ahora)
	require.NoError(t, err)
	assert.Equal(t, 23301, z.ZonaID)
	assert.Equal(t, por, z.CreatedBy)
	assert.Equal(t, ahora, z.CreatedAt)

	for _, malo := range []int{0, -1} {
		_, err := configdomain.NuevaZonaExcluidaDesempeno(malo, por, ahora)
		require.ErrorIs(t, err, configdomain.ErrZonaExcluidaInvalida, "%d", malo)
	}
	_, err = configdomain.NuevaZonaExcluidaDesempeno(23301, uuid.Nil, ahora)
	require.ErrorIs(t, err, configdomain.ErrZonaExcluidaInvalida)
	assert.Equal(t, "zona_excluida_invalida", configdomain.ErrZonaExcluidaInvalida.Code, "sin prefijo del módulo")
}
