package archivofb

import (
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestPartir(t *testing.T) {
	t.Parallel()
	mk := func(n int) []uuid.UUID {
		out := make([]uuid.UUID, n)
		for i := range out {
			out[i] = uuid.New()
		}
		return out
	}
	tests := []struct {
		n     int
		sizes []int
	}{{0, nil}, {1, []int{1}}, {500, []int{500}}, {501, []int{500, 1}}, {1000, []int{500, 500}}}
	for _, tc := range tests {
		got := partir(mk(tc.n), loteMax)
		var sizes []int
		for _, l := range got {
			sizes = append(sizes, len(l))
		}
		assert.Equal(t, tc.sizes, sizes, "n=%d", tc.n)
	}
}

func TestMarcadores(t *testing.T) {
	t.Parallel()
	assert.Empty(t, marcadores(0))
	assert.Equal(t, "?", marcadores(1))
	assert.Equal(t, "?,?,?", marcadores(3))
	m := marcadores(500)
	require.Equal(t, 500, strings.Count(m, "?"))
	assert.Equal(t, 499, strings.Count(m, ","))
	assert.Equal(t, 501, strings.Count(marcadores(501), "?"))
}
