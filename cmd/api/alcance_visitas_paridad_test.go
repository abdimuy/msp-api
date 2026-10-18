package main

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desempenodomain "github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// domain.AlcanceDe (visitas) es una copia de desempenodomain.AlcanceDeTipoVisita
// (depguard impide que un dominio importe otro). cmd/api es el único sitio que
// ve los dos: aquí se amarran literal por literal, con y sin cita, más la
// cadena vacía y un literal fuera del catálogo (E-VIS-036).
func TestAlcanceVisitas_IgualQueDesempeno_EVIS036(t *testing.T) {
	t.Parallel()
	catalogo := desempenodomain.CatalogoTiposVisita()
	require.Len(t, catalogo, len(domain.TiposVisitaValidos()), "los dos catálogos tienen los mismos 14")
	literales := make([]string, 0, len(catalogo)+2)
	for _, l := range catalogo {
		literales = append(literales, l.Literal)
	}
	literales = append(literales, "", "Pidió tiempo para pagar")
	clientes := 0
	for _, lit := range literales {
		for _, conCita := range []bool{false, true} {
			d := desempenodomain.AlcanceDeTipoVisita(lit, conCita) == desempenodomain.AlcanceCliente
			v := domain.AlcanceDe(lit, conCita) == domain.AlcanceCliente
			assert.Equal(t, d, v, "%q cita=%v", lit, conCita)
			if d && !conCita {
				clientes++
			}
		}
	}
	assert.Equal(t, 3, clientes, "control positivo: desempeño sí distingue alcance (3 literales de cliente sin cita)")
}
