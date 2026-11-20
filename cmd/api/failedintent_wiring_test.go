//nolint:misspell // Spanish vocabulary by project convention.

package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// /v2/visitas tiene extractor desde P1 (spec visitas §4.3-2, H10): la fila
// rechazada de una visita sale con módulo y renglón legible, no como "otro".
func TestResumenExtractor_VisitasRegistrado(t *testing.T) {
	t.Parallel()
	r := provideFailedIntentResumenExtractor().Extraer("/v2/visitas",
		[]byte(`{"cliente_id":1,"tipo_visita":"No se encontraba","fecha":"2026-10-16T10:00:00Z"}`), "application/json")
	require.NotNil(t, r)
	assert.Equal(t, "visitas", r.Modulo, "el registro pone el módulo (resumen.go:31-53)")
	assert.Equal(t, "No se encontraba", r.Titulo, "el resumen lo pone el extractor de visitas")
}
