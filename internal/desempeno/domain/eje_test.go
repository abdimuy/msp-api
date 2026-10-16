//nolint:misspell // vocabulario español por convención del proyecto.
package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

// Spec §3.4 (D21): eje del día según horario y actividad visible.
func TestEjeDe(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	en := func(hhmm string) time.Time { return hl(t, hhmm+":00") }
	horario := func(d, h string) *domain.Horario {
		p, err := domain.NuevosParametrosJornada("", d, h)
		require.NoError(t, err)
		return p.Horario
	}
	casos := []struct {
		nombre string
		h      *domain.Horario
		horas  []time.Time
		want   domain.Eje
	}{
		{"sin nada: 7–20", nil, nil, domain.Eje{DesdeHora: 7, HastaHora: 20}},
		{"actividad dentro de 7–20 no lo cambia", nil, []time.Time{en("09:00"), en("18:59")}, domain.Eje{DesdeHora: 7, HastaHora: 20}},
		{"actividad a las 19:10 abre hasta 20", nil, []time.Time{en("19:10")}, domain.Eje{DesdeHora: 7, HastaHora: 20}},
		{"actividad a las 20:05 abre hasta 21", nil, []time.Time{en("20:05")}, domain.Eje{DesdeHora: 7, HastaHora: 21}},
		{"horario 05:30–22:30", horario("05:30", "22:30"), nil, domain.Eje{DesdeHora: 5, HastaHora: 23}},
		{"horario hasta 23:59 → 24", horario("00:00", "23:59"), nil, domain.Eje{DesdeHora: 0, HastaHora: 24}},
		{"actividad a las 23:30 → 24, nunca 25", nil, []time.Time{en("23:30")}, domain.Eje{DesdeHora: 7, HastaHora: 24}},
	}
	for _, c := range casos {
		assert.Equal(t, c.want, domain.EjeDe(c.h, c.horas, loc), c.nombre)
	}
	assert.Equal(t, domain.Eje{DesdeHora: 7, HastaHora: 20}, domain.EjePorOmision)
}
