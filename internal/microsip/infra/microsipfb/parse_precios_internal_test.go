package microsipfb

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/microsip/domain"
)

func TestParsePreciosLista(t *testing.T) {
	t.Parallel()
	got, err := parsePreciosLista("42\x1fPrecio de lista\x1f6150.000000\x1e8437\x1fA:b,c\x1f3485.000000")
	require.NoError(t, err)
	assert.Equal(t, []domain.PrecioLista{
		{PrecioEmpresaID: 42, Nombre: "Precio de lista", Precio: "6150.000000"},
		// ':' and ',' inside a NOMBRE do not break the machine format.
		{PrecioEmpresaID: 8437, Nombre: "A:b,c", Precio: "3485.000000"},
	}, got)

	got, err = parsePreciosLista("")
	require.NoError(t, err)
	assert.Empty(t, got)

	for _, bad := range []string{"42\x1fsolo dos", "x\x1fN\x1f1", "42\x1fN\x1f1\x1f9", "42:N:1"} {
		_, err := parsePreciosLista(bad)
		require.ErrorIs(t, err, errPreciosMalformados, "%q", bad)
	}
}
