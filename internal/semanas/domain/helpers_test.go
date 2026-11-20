package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
)

const uidPrueba = "uid-cobrador-001"

// t0 es un lunes a las 14:00 UTC (08:00 en CDMX); todas las fechas de las
// pruebas parten de aquí y se construyen en UTC (DATETIME_HANDLING).
var t0 = time.Date(2026, 10, 12, 14, 0, 0, 0, time.UTC)

func horas(h float64) time.Duration { return time.Duration(h * float64(time.Hour)) }

func nuevoCalendario(t *testing.T, ahora time.Time) *domain.CalendarioDeSemanas {
	t.Helper()
	c, err := domain.CrearCalendario(domain.CrearCalendarioParams{UID: uidPrueba, Ahora: ahora})
	require.NoError(t, err)
	return c
}

// migrado devuelve un calendario con la semana de migración en `inicio`.
func migrado(t *testing.T, inicio, ahora time.Time) *domain.CalendarioDeSemanas {
	t.Helper()
	c := nuevoCalendario(t, ahora)
	ev, err := c.IncorporarMigracion(domain.MigracionParams{Valor: inicio, Ahora: ahora})
	require.NoError(t, err)
	require.NotNil(t, ev)
	return c
}

func externo(valor, escritoEn, ahora time.Time) domain.ExternoParams {
	return domain.ExternoParams{
		EventoID: uuid.New(), Valor: valor, EscritoEn: escritoEn, Ahora: ahora,
		Huella: domain.HuellaDe("externo", valor.String()),
	}
}

func fin(s *domain.Semana) time.Time {
	f := s.Fin()
	if f == nil {
		return time.Time{}
	}
	return *f
}

// semanasValidas devuelve las semanas no anuladas por INICIO.
func semanasValidas(c *domain.CalendarioDeSemanas) []*domain.Semana {
	var out []*domain.Semana
	for s := range c.Semanas() {
		if s.EsValida() {
			out = append(out, s)
		}
	}
	return out
}
