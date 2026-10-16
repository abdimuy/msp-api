//nolint:misspell // vocabulario español por convención del proyecto.
package domain_test

import (
	"fmt"
	"math/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

func parametrosHorario(t *testing.T, desde, hasta string, recortar bool) domain.ParametrosJornada {
	t.Helper()
	p := params(t, "45", desde, hasta)
	p.RecortarAlHorario = recortar
	return p
}

// Pruebas de D21 (spec §3.4 y §8.1): toda dentro, toda fuera, cruzando
// inicio, cruzando fin, pausa partida por el horario.
func TestHorasActivas_ConHorario(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	// ahora es de un día posterior: no hay pausa en curso.
	ahora := hl(t, "23:00:00").Add(24 * time.Hour)
	casos := []struct {
		nombre                    string
		horas                     []string
		desde, hasta              string
		activos, pausas, pausaMin int
	}{
		{"toda dentro", []string{"09:00", "09:30", "10:00", "12:00"}, "08:00", "18:00", 60, 1, 120},
		{"toda fuera, antes", []string{"05:00", "06:00"}, "08:00", "18:00", 0, 0, 0},
		{"toda fuera, después", []string{"19:00", "20:00"}, "08:00", "18:00", 0, 0, 0},
		{"cruza el inicio", []string{"07:00", "07:30", "09:00"}, "08:00", "18:00", 0, 1, 60},
		{"cruza el fin", []string{"17:00", "17:20", "19:00"}, "08:00", "18:00", 20, 1, 40},
		{"pausa partida por el inicio", []string{"07:00", "08:30", "09:00"}, "08:00", "18:00", 30, 1, 30},
	}
	for _, c := range casos {
		acts := pagosEn2(t, c.horas)
		j := domain.CalcularJornada(acts, parametrosHorario(t, c.desde, c.hasta, true), dia14, loc, ahora)
		assert.Equal(t, c.activos, j.Resumen.MinutosActivos, c.nombre+": minutos activos")
		assert.Equal(t, c.pausas, j.Resumen.Pausas.N, c.nombre+": pausas que tocan el horario")
		assert.Equal(t, c.pausaMin, j.Resumen.Pausas.Minutos, c.nombre+": minutos de pausa recortados")
		sin := domain.CalcularJornada(acts, parametrosHorario(t, c.desde, c.hasta, false), dia14, loc, ahora)
		assert.Equal(t, sin.Resumen.Pagos, j.Resumen.Pagos, c.nombre+": el dinero nunca se recorta")
		assert.Equal(t, sin.Linea.Pausas, j.Linea.Pausas, c.nombre+": la línea dibuja la pausa real completa")
		assert.Equal(t, sin.Senales, j.Senales, c.nombre+": las señales no cambian")
	}
}

func pagosEn2(t *testing.T, horas []string) []domain.Actividad {
	t.Helper()
	out := make([]domain.Actividad, 0, len(horas))
	for i, h := range horas {
		out = append(out, act("pago:"+h, domain.TipoPago, hl(t, h+":00"), 100+i))
	}
	return out
}

// v2.1 congelado: sin la bandera, con horario, nada cambia respecto de hoy.
func TestHorasActivas_SinBanderaEsLaReglaDeV21(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	acts := pagosEn2(t, []string{"07:00", "19:00"})
	j := domain.CalcularJornada(acts, parametrosHorario(t, "08:00", "18:00", false), dia14, loc, hl(t, "23:00:00"))
	assert.Equal(t, 0, j.Resumen.MinutosActivos, "pausa de 12 h entre las dos: 0 activos, como hoy")
	assert.Equal(t, 2, j.Resumen.Pausas.N, "la cerrada y la que sigue en curso")
	require.Len(t, j.Linea.PorHora, 13, "v2.1: 7..19")
	assert.Equal(t, 7, j.Linea.PorHora[0].Hora)
}

// La pausa en curso con horario: cuenta sólo lo que cae dentro y nunca resta activos.
func TestHorasActivas_PausaEnCursoCruzaElFin(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	acts := pagosEn2(t, []string{"16:30", "17:00"})
	j := domain.CalcularJornada(acts, parametrosHorario(t, "08:00", "18:00", true), dia14, loc, hl(t, "19:30:00"))
	assert.Equal(t, 30, j.Resumen.MinutosActivos)
	assert.Equal(t, 1, j.Resumen.Pausas.N)
	assert.Equal(t, 60, j.Resumen.Pausas.Minutos, "17:00–18:00 dentro; 18:00–19:30 fuera")
	assert.True(t, j.Resumen.Pausas.EnCurso)
}

func TestPorHora_DelDiaCompletoYEnEje(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	acts := pagosEn2(t, []string{"05:10", "21:40"})
	p := params(t, "", "", "")
	p.PorHoraDelDia = true
	j := domain.CalcularJornada(acts, p, dia14, loc, hl(t, "23:00:00"))
	require.Len(t, j.Linea.PorHora, 24)
	assert.Equal(t, 1, j.Linea.PorHora[5].Pagos, "la de las 05:10 ya no se pierde")
	e := domain.EjeDe(nil, domain.HorasDeLineas([]domain.LineaDelDia{j.Linea}), loc)
	assert.Equal(t, domain.Eje{DesdeHora: 5, HastaHora: 22}, e)
	l := j.Linea.EnEje(e)
	require.Len(t, l.PorHora, 17, "[5, 22)")
	assert.Equal(t, 5, l.PorHora[0].Hora)
	assert.Equal(t, 21, l.PorHora[16].Hora)
}

// Para cualquier día y horario al azar: 0 ≤ activos recortados ≤ activos sin
// recortar, y pagos/visitas/condonaciones idénticos (semilla fija, 3 000 días).
func TestHorasActivas_PropiedadRecorteNuncaCreaNiQuitaDinero(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	rng := rand.New(rand.NewSource(7)) //nolint:gosec // prueba determinista
	hhmm := func(m int) string { return fmt.Sprintf("%02d:%02d", m/60, m%60) }
	for i := range 3000 {
		n := rng.Intn(12)
		acts := make([]domain.Actividad, 0, n)
		for k := range n {
			m := rng.Intn(24 * 60)
			tipo := domain.TipoPago
			if rng.Intn(3) == 0 {
				tipo = domain.TipoVisita
			}
			a := act(fmt.Sprintf("a:%d-%d", i, k), tipo, hl(t, hhmm(m)+":00"), k)
			acts = append(acts, a)
		}
		d := rng.Intn(23 * 60)
		h := d + 1 + rng.Intn(24*60-1-d)
		desde, hasta := hhmm(d), hhmm(h)
		ahora := hl(t, "23:59:00")
		con := domain.CalcularJornada(acts, parametrosHorario(t, desde, hasta, true), dia14, loc, ahora)
		sin := domain.CalcularJornada(acts, parametrosHorario(t, desde, hasta, false), dia14, loc, ahora)
		require.GreaterOrEqual(t, con.Resumen.MinutosActivos, 0, "%s-%s", desde, hasta)
		require.LessOrEqual(t, con.Resumen.MinutosActivos, sin.Resumen.MinutosActivos+sin.Resumen.Pausas.Minutos)
		require.Equal(t, sin.Resumen.Pagos, con.Resumen.Pagos)
		require.Equal(t, sin.Resumen.Visitas, con.Resumen.Visitas)
		require.Equal(t, sin.Resumen.Condonaciones, con.Resumen.Condonaciones)
		require.Equal(t, sin.Resumen.NoAplicados, con.Resumen.NoAplicados)
		require.Equal(t, sin.Linea.Pausas, con.Linea.Pausas)
	}
}
