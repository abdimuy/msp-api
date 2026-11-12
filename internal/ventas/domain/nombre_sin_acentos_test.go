//nolint:misspell // Spanish vocabulary per project convention.
package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/ventas/domain"
)

func TestNewNombreClienteSinAcentos(t *testing.T) {
	t.Parallel()
	cases := map[string]string{
		"José Pérez Muñoz": "JOSE PEREZ MUÑOZ",
		"MARÍA":            "MARIA",
		"Güero":            "GUERO",
		"ñandú":            "ÑANDU",
		"Ñ":                "Ñ",
		"ñ":                "Ñ",
		"  Àngel Ùrsula ":  "ANGEL URSULA",
		// decomposed input (NFD) must behave like precomposed
		"José Muñoz": "JOSE MUÑOZ",
	}
	for in, want := range cases {
		n, err := domain.NewNombreClienteSinAcentos(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, n.Value(), in)
	}
}

func TestNewNombreClienteSinAcentos_LengthAfterNormalizing(t *testing.T) {
	t.Parallel()
	// 200 decomposed é = 400 runes raw, 200 after normalizing: must be accepted.
	n, err := domain.NewNombreClienteSinAcentos(strings.Repeat("é", 200))
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("E", 200), n.Value())

	_, err = domain.NewNombreClienteSinAcentos(strings.Repeat("é", 201))
	require.ErrorIs(t, err, domain.ErrNombreClienteDemasiadoLargo)
}

func TestNewClienteSnapshot_NombreSinAcentosAvalConAcentos(t *testing.T) {
	t.Parallel()
	nombre, err := domain.NewNombreCliente("José Pérez Muñoz")
	require.NoError(t, err)
	aval, err := domain.NewNombreCliente("José")
	require.NoError(t, err)
	snap, err := domain.NewClienteSnapshot(domain.NewClienteSnapshotParams{Nombre: nombre, Aval: &aval})
	require.NoError(t, err)
	assert.Equal(t, "JOSE PEREZ MUÑOZ", snap.Nombre().Value())
	require.NotNil(t, snap.Aval())
	assert.Equal(t, "JOSÉ", snap.Aval().Value())
}
