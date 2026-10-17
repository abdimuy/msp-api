package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

type fakeZonasExcluidas struct {
	zonas map[int]bool
	err   error
}

func (f fakeZonasExcluidas) ZonasExcluidas(context.Context) (map[int]bool, error) {
	return f.zonas, f.err
}

func servicioV22(t *testing.T, m mundo, opts ...desempenoapp.Opcion) *desempenoapp.Service {
	t.Helper()
	return desempenoapp.NewService(m.usuarios, m.actividades, m.cuentas, relojFijo{m.ahora}, cdmx(t), opts...)
}

// Spec §6.1: sin contrato y con contrato=2.1 el tablero es idéntico.
func TestTablero_SinContratoEsV21(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	svc := servicioV22(t, m)
	for _, periodo := range []string{"hoy", "semana"} {
		a, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: periodo})
		require.NoError(t, err)
		b, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: periodo, Contrato: "2.1"})
		require.NoError(t, err)
		assert.Equal(t, a, b, periodo)
		assert.Equal(t, desempenoapp.Contrato21, a.Contrato)
		assert.Equal(t, domain.EjePorOmision, a.Eje)
		for _, f := range a.Filas {
			assert.Nil(t, f.PromedioDiario, "v2.1 no calcula promedio")
			for _, l := range f.Lineas {
				assert.Len(t, l.PorHora, 13, "v2.1: por_hora 7..19")
			}
		}
	}
}

// E-INF-018 en el tablero: cobertura por columna, total y consistente.
func TestTablero_V22_CoberturaPorColumna_E_INF_018(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	// Una negativa en la venta 8: v2.1 la manda a "después"; v2.2 (D18) a por visitar.
	m.actividades.porZona[zonaRuta21] = append(m.actividades.porZona[zonaRuta21],
		visitaDe("visita:v-neg", m.juan, local(t, 14, "11:00"), 8, 18, domain.TipoVisitaNoVaADarPago))
	tb, err := servicioV22(t, m).Tablero(context.Background(), desempenoapp.TableroInput{Contrato: "2.2"})
	require.NoError(t, err)
	f := filaDe(t, tb, "uid-juan")
	assert.Equal(t, desempenoapp.CoberturaPorColumna{PorVisitar: 2, NoPaga: 0, Pagados: 6, SinNada: 0}, f.PorColumna)
	assert.Equal(t, f.CoberturaTotal, f.PorColumna.PorVisitar+f.PorColumna.NoPaga+f.PorColumna.Pagados)
	assert.Equal(t, f.CoberturaTotal-f.CoberturaConAlgo, f.PorColumna.SinNada)
	assert.Equal(t, 1, f.PorSegmento.Despues, "v2.1 sigue contando la negativa como después")
	assert.Equal(t, "2026-10-14", tb.Hoy.String(), "hoy de negocio del mismo ahora")
}

// D26-3: promedio diario de la semana = totales / días transcurridos (inicio a hoy, inclusive).
func TestTablero_V22_PromedioDiarioEnSemana(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	svc := servicioV22(t, m)
	v21, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: "semana"})
	require.NoError(t, err)
	v22, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: "semana", Contrato: "2.2"})
	require.NoError(t, err)
	f21, f22 := filaDe(t, v21, "uid-juan"), filaDe(t, v22, "uid-juan")
	require.NotNil(t, f22.PromedioDiario)
	p := f22.PromedioDiario
	assert.Equal(t, 6, p.Dias, "jueves 9 a martes 14")
	seis := decimal.NewFromInt(6)
	assert.Equal(t, int(decimal.NewFromInt(int64(f22.MinutosActivos)).Div(seis).Round(0).IntPart()), p.MinutosActivos)
	assert.Equal(t, f21.Pagos.Importe.Div(seis).Round(2).StringFixed(2), p.PagosImporte.StringFixed(2))
	assert.Equal(t, decimal.NewFromInt(int64(f21.Visitas)).Div(seis).Round(2).StringFixed(2), p.Visitas.StringFixed(2))
	assert.Equal(t, f21.Pagos, f22.Pagos, "las cifras visibles siguen siendo totales")

	hoy, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: "hoy", Contrato: "2.2"})
	require.NoError(t, err)
	assert.Nil(t, filaDe(t, hoy, "uid-juan").PromedioDiario, "en hoy es null")
}

// D21: un solo eje para todas las filas, y por_hora recortado a él.
func TestTablero_V22_EjeComunYPorHoraEnEje(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	m.actividades.porZona[zonaRuta21] = append(m.actividades.porZona[zonaRuta21],
		pagoDe("pago:madrugada", m.juan, local(t, 14, "05:40"), 2, 11, "100.00", domain.FormaCobroEfectivo))
	tb, err := servicioV22(t, m).Tablero(context.Background(),
		desempenoapp.TableroInput{Contrato: "2.2", DesdeHora: "08:00", HastaHora: "21:30"})
	require.NoError(t, err)
	assert.Equal(t, domain.Eje{DesdeHora: 5, HastaHora: 22}, tb.Eje)
	for _, f := range tb.Filas {
		for _, l := range f.Lineas {
			require.Len(t, l.PorHora, 17, f.Usuario.UID)
			assert.Equal(t, 5, l.PorHora[0].Hora)
		}
	}
}

// D20: la zona excluida no aparece, en v2.1 ni en v2.2; la ficha responde 409.
func TestTablero_ZonaExcluidaNoSeLista(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	svc := servicioV22(t, m, desempenoapp.ConZonasExcluidas(fakeZonasExcluidas{zonas: map[int]bool{zonaRuta21: true}}))
	for _, c := range []string{"", "2.2"} {
		tb, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Contrato: c})
		require.NoError(t, err)
		require.Len(t, tb.Filas, 1, "sólo Lupe, que no tiene zona")
		assert.Equal(t, "uid-lupe", tb.Filas[0].Usuario.UID)
	}
	_, err := svc.Jornada(context.Background(), "uid-juan", desempenoapp.JornadaInput{})
	require.ErrorIs(t, err, domain.ErrZonaExcluida)
	_, err = svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{})
	require.ErrorIs(t, err, domain.ErrZonaExcluida)
	_, err = svc.Actividad(context.Background(), "uid-juan", desempenoapp.FiltroActividadInput{})
	require.ErrorIs(t, err, domain.ErrZonaExcluida)
}

// Sin la lista de zonas el tablero no inventa: falla completo.
func TestTablero_FallaSiNoSeLeenLasZonasExcluidas(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	boom := errors.New("firebird caído")
	svc := servicioV22(t, m, desempenoapp.ConZonasExcluidas(fakeZonasExcluidas{err: boom}))
	_, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{})
	require.ErrorIs(t, err, boom)
}
