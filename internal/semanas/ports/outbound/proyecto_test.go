package outbound_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

func TestValidarProyectoFirestore(t *testing.T) {
	t.Parallel()
	assert.NoError(t, outbound.ValidarProyectoFirestore("msp-dev-96ff5"))
	assert.NoError(t, outbound.ValidarProyectoFirestore("  MSP-DEV-96FF5 "))
	require.ErrorIs(t, outbound.ValidarProyectoFirestore("msp-db-1c2ce"), outbound.ErrProyectoProduccionVedado)
	require.ErrorIs(t, outbound.ValidarProyectoFirestore(" MSP-DB-1C2CE\n"), outbound.ErrProyectoProduccionVedado)
	require.ErrorIs(t, outbound.ValidarProyectoFirestore(""), outbound.ErrProyectoNoAutorizado)
	require.ErrorIs(t, outbound.ValidarProyectoFirestore("otro"), outbound.ErrProyectoNoAutorizado)
}
