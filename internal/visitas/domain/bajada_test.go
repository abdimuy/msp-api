package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// TestDesdeBajadaPorOmision: el default de servidor de `desde` (spec §5.4.2,
// DA-3) es hoy − V a las 00:00 de la zona del negocio, en UTC. Era
// desdePorOmision de visitasfb (Tarea 9); pasó al dominio para que el caso de
// uso lo aplique sin importar infra (plan P2, Tarea 10).
func TestDesdeBajadaPorOmision(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	hoy, err := domain.ParseFechaCivil("2026-10-18")
	require.NoError(t, err)
	got := domain.DesdeBajadaPorOmision(hoy, 92, loc)
	assert.Equal(t, time.Date(2026, 7, 18, 0, 0, 0, 0, loc).UTC(), got, "hoy − 92 días a las 00:00 local, en UTC")
	assert.Equal(t, time.UTC, got.Location())

	// Cruza fin de mes y de año.
	enero, err := domain.ParseFechaCivil("2026-01-05")
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 12, 31, 0, 0, 0, 0, loc).UTC(), domain.DesdeBajadaPorOmision(enero, 5, loc))

	// V = 0: la ventana empieza hoy a las 00:00 local.
	assert.Equal(t, time.Date(2026, 10, 18, 0, 0, 0, 0, loc).UTC(), domain.DesdeBajadaPorOmision(hoy, 0, loc))
}

// TestDesdeBajadaPorOmision_HoyEsElDiaDelNegocio (Review Focus 2): a las 23:30
// locales ya es el día siguiente en UTC; el "hoy" de la ventana es el día del
// negocio, no el de UTC.
func TestDesdeBajadaPorOmision_HoyEsElDiaDelNegocio(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	ahora := time.Date(2026, 10, 18, 23, 30, 0, 0, loc).UTC() // 2026-10-19 05:30 UTC
	hoy := domain.FechaCivilDe(ahora, loc)
	assert.Equal(t, "2026-10-18", hoy.String())
	assert.Equal(t, time.Date(2026, 10, 17, 0, 0, 0, 0, loc).UTC(), domain.DesdeBajadaPorOmision(hoy, 1, loc))
}
