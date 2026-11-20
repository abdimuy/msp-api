//nolint:misspell // Spanish domain vocabulary by project convention.
package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/cobranza/domain"
)

// cdmx es la zona de la oficina (America/Mexico_City, UTC-6 todo el año desde
// 2022). Se carga aquí para no depender de platform/firebird.
func cdmx(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	return loc
}

// fecha arma un instante UTC a partir de una hora de pared en CDMX.
func fechaCDMX(t *testing.T, y int, m time.Month, d, h, minuto int) time.Time {
	t.Helper()
	return time.Date(y, m, d, h, minuto, 0, 0, cdmx(t)).UTC()
}

// pagosEn devuelve n pagos a las 10:00 de CDMX en la fecha dada, un día de
// calendario por cada elemento de dias (ya con el día de la semana deseado).
// 2026-11-02 es lunes.
func pagosEnDias(t *testing.T, dias ...int) []time.Time {
	t.Helper()
	out := make([]time.Time, 0, len(dias))
	for i, d := range dias {
		// d = desplazamiento en días desde el lunes 2026-08-03 + 7*i semanas
		base := time.Date(2026, time.August, 3, 10, 0, 0, 0, cdmx(t))
		out = append(out, base.AddDate(0, 0, d+7*i).UTC())
	}
	return out
}

func TestEstimarDiaDeCobro_MinimoCuatroPagos(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)

	// 3 pagos: no hay estimación.
	assert.Nil(t, domain.EstimarDiaDeCobro(pagosEnDias(t, 5, 5, 5), false, loc))
	// 4 pagos: sí.
	est := domain.EstimarDiaDeCobro(pagosEnDias(t, 5, 5, 5, 5), false, loc)
	require.NotNil(t, est)
	assert.Equal(t, 4, est.PagosConsiderados)
}

func TestEstimarDiaDeCobro_SoloLosUltimosDiez(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)

	// 12 pagos: los 2 más viejos son MARTES (d=1); los 10 recientes son SABADO.
	dias := []int{1, 1, 5, 5, 5, 5, 5, 5, 5, 5, 5, 5}
	// Se desordenan a propósito: la ventana se decide por instante, no por orden de llegada.
	pagos := pagosEnDias(t, dias...)
	pagos[0], pagos[11] = pagos[11], pagos[0]

	est := domain.EstimarDiaDeCobro(pagos, false, loc)
	require.NotNil(t, est)
	assert.Equal(t, 10, est.PagosConsiderados)
	require.NotNil(t, est.Principal)
	assert.Equal(t, domain.DiaCobroSabado, *est.Principal)
	require.Len(t, est.Dias, 1, "los dos martes quedaron fuera de la ventana")
	assert.Equal(t, domain.DiaPagos{Dia: domain.DiaCobroSabado, Pagos: 10}, est.Dias[0])
}

func TestEstimarDiaDeCobro_GanadorYDiasDeMasAMenos(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)

	// 5 sábado (5), 3 martes (1), 2 jueves (3).
	est := domain.EstimarDiaDeCobro(pagosEnDias(t, 5, 1, 5, 3, 5, 1, 5, 3, 5, 1), false, loc)
	require.NotNil(t, est)
	require.NotNil(t, est.Principal)
	assert.Equal(t, domain.DiaCobroSabado, *est.Principal)
	assert.Equal(t, []domain.DiaPagos{
		{Dia: domain.DiaCobroSabado, Pagos: 5},
		{Dia: domain.DiaCobroMartes, Pagos: 3},
		{Dia: domain.DiaCobroJueves, Pagos: 2},
	}, est.Dias)
}

func TestEstimarDiaDeCobro_EmpateEnPrimerLugarNoHayPrincipal(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)

	// 2 sábado, 2 martes, 1 jueves, 1 lunes: empate arriba.
	est := domain.EstimarDiaDeCobro(pagosEnDias(t, 5, 1, 5, 1, 3, 0), false, loc)
	require.NotNil(t, est)
	assert.Nil(t, est.Principal, "empate en el primer lugar: principal nulo")
	assert.Equal(t, 6, est.PagosConsiderados)
	// Orden entre empates: LUNES..DOMINGO.
	assert.Equal(t, []domain.DiaPagos{
		{Dia: domain.DiaCobroMartes, Pagos: 2},
		{Dia: domain.DiaCobroSabado, Pagos: 2},
		{Dia: domain.DiaCobroLunes, Pagos: 1},
		{Dia: domain.DiaCobroJueves, Pagos: 1},
	}, est.Dias[:4], "empate entre días: 2 (martes, sábado) luego 1 (lunes, jueves)")
}

func TestEstimarDiaDeCobro_EmpateNoEsDeTodosLosDias(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)

	// 3 sábado, 1 martes, 1 jueves, 1 lunes: gana sábado aunque los demás empaten.
	est := domain.EstimarDiaDeCobro(pagosEnDias(t, 5, 5, 5, 1, 3, 0), false, loc)
	require.NotNil(t, est)
	require.NotNil(t, est.Principal)
	assert.Equal(t, domain.DiaCobroSabado, *est.Principal)
}

func TestEstimarDiaDeCobro_MensualNoEstima(t *testing.T) {
	t.Parallel()
	assert.Nil(t, domain.EstimarDiaDeCobro(pagosEnDias(t, 5, 5, 5, 5, 5, 5), true, cdmx(t)))
}

func TestEstimarDiaDeCobro_DiaEnHoraDeLaOficina(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)

	// Sábado 2026-11-07 23:30 en CDMX es domingo 2026-11-08 05:30 UTC.
	// Contado en UTC saldría DOMINGO; en la oficina es SABADO.
	tarde := fechaCDMX(t, 2026, time.November, 7, 23, 30)
	require.Equal(t, time.Sunday, tarde.Weekday(), "control: en UTC es domingo")
	pagos := []time.Time{tarde, tarde.AddDate(0, 0, -7), tarde.AddDate(0, 0, -14), tarde.AddDate(0, 0, -21)}

	est := domain.EstimarDiaDeCobro(pagos, false, loc)
	require.NotNil(t, est)
	require.NotNil(t, est.Principal)
	assert.Equal(t, domain.DiaCobroSabado, *est.Principal)

	// Y al otro lado de la medianoche: sábado 00:10 CDMX = 06:10 UTC, sigue siendo sábado.
	temprano := fechaCDMX(t, 2026, time.November, 7, 0, 10)
	est2 := domain.EstimarDiaDeCobro([]time.Time{temprano, temprano, temprano, temprano}, false, loc)
	require.NotNil(t, est2)
	assert.Equal(t, domain.DiaCobroSabado, *est2.Principal)
}

func TestEstimarDiaDeCobro_NoMutaLaEntrada(t *testing.T) {
	t.Parallel()
	pagos := pagosEnDias(t, 5, 1, 5, 3, 5)
	copia := append([]time.Time(nil), pagos...)
	_ = domain.EstimarDiaDeCobro(pagos, false, cdmx(t))
	assert.Equal(t, copia, pagos)
}

func TestAcordadoSemana_SoloLosSieteNombres(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"LUNES", "MARTES", "MIERCOLES", "JUEVES", "VIERNES", "SABADO", "DOMINGO"} {
		a, valido := domain.AcordadoSemana(ok)
		require.True(t, valido, ok)
		assert.Equal(t, domain.AcordadoTipoSemana, a.Tipo)
		assert.Equal(t, domain.DiaSemanaCobro(ok), a.Semana)
	}
	for _, mal := range []string{"", "lunes", "SÁBADO", "MIÉRCOLES", "HOY", " LUNES", "0", "LUNES,MARTES"} {
		_, valido := domain.AcordadoSemana(mal)
		assert.False(t, valido, mal)
	}
}

func TestAcordadoMes_UnoATreintaYUno(t *testing.T) {
	t.Parallel()
	for _, d := range []int{1, 15, 31} {
		a, valido := domain.AcordadoMes(d)
		require.True(t, valido)
		assert.Equal(t, domain.AcordadoTipoMes, a.Tipo)
		assert.Equal(t, d, a.Mes)
	}
	for _, d := range []int{-1, 0, 32} {
		_, valido := domain.AcordadoMes(d)
		assert.False(t, valido, d)
	}
}

func TestArmarVentaDiaCobro_SinNadaNoSeManda(t *testing.T) {
	t.Parallel()
	_, enviar := domain.ArmarVentaDiaCobro(1, nil, nil)
	assert.False(t, enviar)

	a, _ := domain.AcordadoSemana("SABADO")
	v, enviar := domain.ArmarVentaDiaCobro(2, &a, nil)
	require.True(t, enviar)
	assert.Equal(t, 2, v.DoctoCCID)

	est := domain.EstimarDiaDeCobro(pagosEnDias(t, 5, 5, 5, 5), false, cdmx(t))
	v, enviar = domain.ArmarVentaDiaCobro(3, nil, est)
	require.True(t, enviar)
	assert.NotNil(t, v.Estimacion)
}

func TestDiaSemanaCobroDe_CubreLosSieteDias(t *testing.T) {
	t.Parallel()
	want := map[time.Weekday]domain.DiaSemanaCobro{
		time.Monday: domain.DiaCobroLunes, time.Tuesday: domain.DiaCobroMartes,
		time.Wednesday: domain.DiaCobroMiercoles, time.Thursday: domain.DiaCobroJueves,
		time.Friday: domain.DiaCobroViernes, time.Saturday: domain.DiaCobroSabado,
		time.Sunday: domain.DiaCobroDomingo,
	}
	for wd, d := range want {
		assert.Equal(t, d, domain.DiaSemanaCobroDe(wd))
	}
}

func TestEsFrecuenciaMensual_TolerarEspaciosYMayusculas(t *testing.T) {
	t.Parallel()
	for _, ok := range []string{"MENSUAL", "MENSUAL ", " mensual", "Mensual\t"} {
		assert.True(t, domain.EsFrecuenciaMensual(ok), "%q", ok)
	}
	for _, no := range []string{"", "SEMANAL", "QUINCENAL", "MENSUALES", "MEN SUAL"} {
		assert.False(t, domain.EsFrecuenciaMensual(no), "%q", no)
	}
}
