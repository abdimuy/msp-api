package visitasfb

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// Escenarios del adversario de la Tarea 9 sobre la marca de bajada
// (E-VIS-056) que no necesitan base: los límites de reloj y de N entre dos
// procesos (E-VIS-062) y la zona del negocio sin hora repetida (E-VIS-063).

// sePierdeEntreProcesos modela un escritor y un lector en procesos distintos
// con las funciones de producción. El escritor tiene su propio reloj
// (atrasado delta respecto al del lector) y su propio N; estampa en el
// instante verdadero T y su COMMIT regresa lag después. El lector corre
// justo antes de que el COMMIT aterrice y entrega otra fila estampada en su
// marca. Devuelve true si el cursor del lector pasa la estampa del escritor
// sin que ninguna regla del escritor (autocomprobación antes ni reestampa
// después) haya saltado: la visita queda por debajo de un cursor ya
// entregado y solo el inventario la ve.
func sePierdeEntreProcesos(t *testing.T, nEscritor, nLector, delta, lag time.Duration) bool {
	t.Helper()
	T := t0
	relojEscritor := func(verdadero time.Time) time.Time { return verdadero.Add(-delta) }
	t1 := relojEscritor(T)
	alCommit := relojEscritor(T.Add(lag))
	if estampaVieja(alCommit, t1, nEscritor) {
		return false // regla 2 (o 3): revierte o reestampa, no se pierde
	}
	lectura := T.Add(lag - time.Millisecond) // el COMMIT aún no aterriza
	m := MarcaSeguraEn(lectura, nLector)
	otra := &PosicionCursor{UpdatedAt: m.Upper, ID: "ffffffff-otra-fila"}
	cur, err := CursorTrasPagina(Cursor{}, otra, m)
	require.NoError(t, err)
	return cur.UpdatedAt.After(t1)
}

// TestEVIS062_DosProcesosConRelojDesfasadoONDistintoPierdenLaVisita fija el
// supuesto de E-VIS-056 que el diseño solo nombra de pasada ("a writer and a
// reader must run with one value — the same process does"): la marca es
// segura con un solo proceso (un reloj, un N). Con dos procesos, un reloj del
// escritor atrasado más de N − lag (≈ N/2 en el peor caso) o un N del
// escritor mayor que 2·N del lector pierden la visita sin que salte ninguna
// regla. La fila sí queda en el predicado, así que el inventario de T10/T18
// la recupera: no es pérdida definitiva, pero la bajada no la entrega.
func TestEVIS062_DosProcesosConRelojDesfasadoONDistintoPierdenLaVisita(t *testing.T) {
	t.Parallel()
	const n = RetrasoBajadaPorOmision
	lagMax := n/2 - 100*time.Millisecond // justo bajo el umbral: ninguna regla salta
	casos := []struct {
		nombre             string
		nEscritor, nLector time.Duration
		delta, lag         time.Duration
		sePierde           bool
	}{
		{"un proceso: mismo reloj y mismo N", n, n, 0, lagMax, false},
		{"reloj del escritor atrasado 14 s (< N − lag)", n, n, 14 * time.Second, lagMax, false},
		{"reloj del escritor atrasado 16 s (> N − lag)", n, n, 16 * time.Second, lagMax, true},
		{"reloj del escritor adelantado 16 s", n, n, -16 * time.Second, lagMax, false},
		{"N del escritor 90 s contra N del lector 30 s", 90 * time.Second, n, 0, 40 * time.Second, true},
		{"N del escritor 60 s contra N del lector 30 s", 60 * time.Second, n, 0, 29 * time.Second, false},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, c.sePierde, sePierdeEntreProcesos(t, c.nEscritor, c.nLector, c.delta, c.lag),
				"E-VIS-062: delta=%s lag=%s nEscritor=%s nLector=%s", c.delta, c.lag, c.nEscritor, c.nLector)
		})
	}
}

// idaYVueltaPorFirebird es lo que hace una estampa al cruzar la base:
// ToWallClock al escribir y FromWallClock (lo que hace ScanUTCTime) al leer.
func idaYVueltaPorFirebird(u time.Time) time.Time {
	return firebird.FromWallClock(firebird.ToWallClock(u))
}

// primeraHoraRepetida busca, en pasos de 15 minutos dentro de [desde, hasta),
// el primer instante cuya estampa no sobrevive la ida y vuelta por la base.
func primeraHoraRepetida(desde, hasta time.Time) (time.Time, bool) {
	for u := desde; u.Before(hasta); u = u.Add(15 * time.Minute) {
		if !idaYVueltaPorFirebird(u).Equal(u) {
			return u, true
		}
	}
	return time.Time{}, false
}

// TestEVIS063_LaZonaDelNegocioNoRepiteHorasEnLosProximosDiezAnios es el
// canario de un supuesto que nadie escribió: UPDATED_AT es un TIMESTAMP sin
// zona, en hora de pared de America/Mexico_City (firebird.ToWallClock). Si la
// zona volviera a tener horario de verano, la hora que se repite al atrasar
// el reloj leería una estampa una hora ANTES de lo escrito: por debajo de un
// cursor ya entregado, y el inventario tendría que rescatarla. Con la tzdata
// embebida de hoy (México quitó el horario de verano en 2022) no hay ninguna
// en diez años. Se pone roja si una actualización de Go trae tzdata con
// horario de verano para la zona.
//
// Control positivo: la misma búsqueda encuentra la hora repetida del
// 2021-10-31 (último cambio de horario de la zona) y la estampa vuelve una
// hora antes.
func TestEVIS063_LaZonaDelNegocioNoRepiteHorasEnLosProximosDiezAnios(t *testing.T) {
	t.Parallel()

	u, hay := primeraHoraRepetida(
		time.Date(2021, 10, 30, 0, 0, 0, 0, time.UTC), time.Date(2021, 11, 2, 0, 0, 0, 0, time.UTC))
	require.True(t, hay, "control positivo: la búsqueda encuentra la hora repetida de 2021")
	assert.Equal(t, -time.Hour, idaYVueltaPorFirebird(u).Sub(u),
		"control positivo: en la hora repetida la estampa vuelve una hora antes")

	desde := time.Date(2026, 10, 18, 0, 0, 0, 0, time.UTC)
	u, hay = primeraHoraRepetida(desde, desde.AddDate(10, 0, 0))
	assert.False(t, hay, "E-VIS-063: hora repetida en %s (%s): una estampa ahí bajaría una hora y quedaría "+
		"debajo del cursor", u, firebird.ToWallClock(u))
}
