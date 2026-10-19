package app

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

// Mutante M7 de la revisión de T13 (E-INF-018). Por Service.Cuentas no se
// puede armar un caso no_paga: el servidor no tiene la fecha de la promesa
// (domain/deriver.go:54-56, VisitaPeriodo.FechaPromesa siempre nil) y una
// promesa sin fecha va a por visitar (lo fija
// TestCuentas_V22_PromesaSinFechaVaAPorVisitar_E_INF_018). Por eso los conteos
// y el filtro por columna se prueban aquí, sobre las mismas funciones que usa
// Cuentas, con promesas a futuro de verdad.

func TestContarColumna_CadaColumnaEnSuLugar_E_INF_018(t *testing.T) {
	t.Parallel()
	var c ConteosColumnas
	contarColumna(&c, domain.ColumnaNoPaga)
	contarColumna(&c, domain.ColumnaNoPaga)
	contarColumna(&c, domain.ColumnaPorVisitar)
	contarColumna(&c, domain.ColumnaPagados)
	contarColumna(&c, domain.ColumnaPagados)
	contarColumna(&c, domain.ColumnaPagados)
	assert.Equal(t, ConteosColumnas{PorVisitar: 1, NoPaga: 2, Pagados: 3}, c)
}

// Propiedad: sobre cualquier universo de resultados (promesas a futuro,
// de hoy, vencidas o sin fecha), NoPaga cuenta exactamente las cuentas en
// no_paga y por_visitar + no_paga + pagados == total.
func TestContarColumna_SumaEsElTotal_E_INF_018(t *testing.T) {
	t.Parallel()
	hoy, err := domain.ParseFecha("2026-10-15")
	require.NoError(t, err)
	estados := []domain.EstadoCuenta{
		domain.EstadoPago, domain.EstadoAbonoParcial, domain.EstadoVisiteVuelvo, domain.EstadoPrometioProxima,
		domain.EstadoSeNego, domain.EstadoCitaAUnaHora, domain.EstadoNoEstaba, domain.EstadoSinTocar,
	}
	vistos := 0
	rapid.Check(t, func(rt *rapid.T) {
		n := rapid.IntRange(0, 40).Draw(rt, "n")
		var c ConteosColumnas
		noPaga := 0
		for range n {
			r := domain.ResultadoCuenta{Estado: estados[rapid.IntRange(0, len(estados)-1).Draw(rt, "estado")]}
			if d := rapid.IntRange(-3, 4).Draw(rt, "dias"); d != 4 {
				f := hoy.MasDias(d)
				r.FechaPromesa = &f
			}
			col := domain.ColumnaDe(r, hoy)
			if col == domain.ColumnaNoPaga {
				noPaga++
			}
			contarColumna(&c, col)
			c.Total++
		}
		vistos += noPaga
		if c.NoPaga != noPaga {
			rt.Fatalf("NoPaga = %d, esperado %d", c.NoPaga, noPaga)
		}
		if c.PorVisitar+c.NoPaga+c.Pagados != c.Total {
			rt.Fatalf("columnas %+v no suman el total", c)
		}
	})
	assert.Positive(t, vistos, "control positivo: el generador produjo cuentas en no_paga")
}

// El filtro columna=no_paga de 2.2 deja pasar sólo las cuentas en no_paga.
func TestFiltroCuentas_V22_ColumnaNoPaga_E_INF_018(t *testing.T) {
	t.Parallel()
	hoy, err := domain.ParseFecha("2026-10-15")
	require.NoError(t, err)
	manana := hoy.Siguiente()
	f, err := parseFiltroCuentas(CuentasInput{Columna: string(domain.ColumnaNoPaga)}, Contrato22)
	require.NoError(t, err)
	promesa := domain.ResultadoCuenta{Estado: domain.EstadoPrometioProxima, FechaPromesa: &manana, ConAlgo: true}
	require.Equal(t, domain.ColumnaNoPaga, domain.ColumnaDe(promesa, hoy))
	assert.True(t, f.acepta(CuentaVista{Resultado: promesa, Columna: domain.ColumnaDe(promesa, hoy)}))
	assert.False(t, f.acepta(CuentaVista{Resultado: domain.ResultadoCuenta{ConAlgo: true}, Columna: domain.ColumnaPorVisitar}))
	assert.False(t, f.acepta(CuentaVista{Resultado: domain.ResultadoCuenta{ConAlgo: true}, Columna: domain.ColumnaPagados}))
}
