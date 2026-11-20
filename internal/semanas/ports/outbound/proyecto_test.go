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

// Las 8 variantes de la guardia: sin la opción explícita, producción sigue
// vedada y todo lo que no sea dev sigue sin autorizar.
func TestValidarProyectoFirestore_SinOpcionSigueProhibido(t *testing.T) {
	t.Parallel()
	vedados := []string{"msp-db-1c2ce", " MSP-DB-1C2CE\n", "Msp-Db-1c2ce", "\tmsp-db-1c2ce "}
	for _, p := range vedados {
		require.ErrorIs(t, outbound.ValidarProyectoFirestore(p), outbound.ErrProyectoProduccionVedado, p)
	}
	noAutorizados := []string{"", "   ", "otro", "msp-db-1c2ce-2"}
	for _, p := range noAutorizados {
		require.ErrorIs(t, outbound.ValidarProyectoFirestore(p), outbound.ErrProyectoNoAutorizado, p)
	}
}

func TestValidarProyectoFirestore_ConOpcionPermiteSoloProduccion(t *testing.T) {
	t.Parallel()
	op := outbound.PermitirProduccion()
	for _, p := range []string{"msp-db-1c2ce", " MSP-DB-1C2CE\n", "Msp-Db-1c2ce", "\tmsp-db-1c2ce "} {
		require.NoError(t, outbound.ValidarProyectoFirestore(p, op), p)
	}
	require.NoError(t, outbound.ValidarProyectoFirestore("msp-dev-96ff5", op))
	for _, p := range []string{"", "   ", "otro", "msp-db-1c2ce-2"} {
		require.ErrorIs(t, outbound.ValidarProyectoFirestore(p, op), outbound.ErrProyectoNoAutorizado, p)
	}
}

func TestEsProduccion(t *testing.T) {
	t.Parallel()
	assert.True(t, outbound.EsProduccion(" MSP-DB-1C2CE "))
	assert.False(t, outbound.EsProduccion("msp-dev-96ff5"))
	assert.False(t, outbound.EsProduccion(""))
}
