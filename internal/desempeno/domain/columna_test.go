package domain_test

import (
	"math/rand"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

// E-INF-018: la tabla de spec §3.1, estado por estado y fecha por fecha.
func TestColumnaDe_E_INF_018_TablaDelSpec(t *testing.T) {
	t.Parallel()
	hoy := *fecha(t, "2026-10-15")
	fechas := map[string]*domain.Fecha{
		"vencida": fecha(t, "2026-10-14"), "hoy": fecha(t, "2026-10-15"), "futura": fecha(t, "2026-10-16"), "nula": nil,
	}
	for nombreFecha, f := range fechas {
		for _, e := range domain.EstadosCuenta() {
			r := domain.ResultadoCuenta{Estado: e, FechaPromesa: f, FechaCita: f, HoraCita: hora(t, "10:00")}
			got := domain.ColumnaDe(r, hoy)
			var want domain.Columna
			switch {
			case e == domain.EstadoPago || e == domain.EstadoAbonoParcial:
				want = domain.ColumnaPagados
			case e == domain.EstadoPrometioProxima && nombreFecha == "futura":
				want = domain.ColumnaNoPaga
			default:
				want = domain.ColumnaPorVisitar
			}
			assert.Equal(t, want, got, "estado %s, fecha %s", e, nombreFecha)
		}
	}
}

// Las filas que cambian respecto de SegmentoDe (v2.1): se pinan una por una
// para que revertir a la regla de segmentos las ponga rojas.
func TestColumnaDe_E_INF_018_LoQueCambiaContraV21(t *testing.T) {
	t.Parallel()
	hoy := *fecha(t, "2026-10-15")
	casos := []struct {
		nombre string
		r      domain.ResultadoCuenta
		want   domain.Columna
	}{
		{"cita a futuro va a por visitar", domain.ResultadoCuenta{Estado: domain.EstadoCitaAUnaHora, FechaCita: fecha(t, "2026-10-20"), HoraCita: hora(t, "16:30")}, domain.ColumnaPorVisitar},
		{"cita con hora sin fecha va a por visitar", domain.ResultadoCuenta{Estado: domain.EstadoCitaAUnaHora, HoraCita: hora(t, "16:30")}, domain.ColumnaPorVisitar},
		{"se negó va a por visitar", domain.ResultadoCuenta{Estado: domain.EstadoSeNego}, domain.ColumnaPorVisitar},
		{"promesa a futuro no paga", domain.ResultadoCuenta{Estado: domain.EstadoPrometioProxima, FechaPromesa: fecha(t, "2026-10-16")}, domain.ColumnaNoPaga},
		{"promesa de hoy va a por visitar", domain.ResultadoCuenta{Estado: domain.EstadoPrometioProxima, FechaPromesa: fecha(t, "2026-10-15")}, domain.ColumnaPorVisitar},
		{"promesa sin fecha va a por visitar", domain.ResultadoCuenta{Estado: domain.EstadoPrometioProxima}, domain.ColumnaPorVisitar},
		{"abono parcial va a pagados", domain.ResultadoCuenta{Estado: domain.EstadoAbonoParcial}, domain.ColumnaPagados},
		{"no estaba va a por visitar", domain.ResultadoCuenta{Estado: domain.EstadoNoEstaba}, domain.ColumnaPorVisitar},
		{"estado desconocido va a por visitar", domain.ResultadoCuenta{Estado: "x"}, domain.ColumnaPorVisitar},
	}
	for _, c := range casos {
		assert.Equal(t, c.want, domain.ColumnaDe(c.r, hoy), c.nombre)
	}
}

// Invariante (spec §3.1): total y disjunta — toda cuenta cae en exactamente
// una de las tres, con estados y fechas al azar (semilla fija, 20 000 casos).
func TestColumnaDe_E_INF_018_TotalYDisjunta(t *testing.T) {
	t.Parallel()
	rng := rand.New(rand.NewSource(20261016)) //nolint:gosec // prueba determinista
	estados := append(domain.EstadosCuenta(), "desconocido")
	base := time.Date(2026, 10, 15, 0, 0, 0, 0, time.UTC)
	alAzar := func() *domain.Fecha {
		if rng.Intn(4) == 0 {
			return nil
		}
		f := domain.DiaDe(base.AddDate(0, 0, rng.Intn(21)-10), time.UTC)
		return &f
	}
	validas := map[domain.Columna]bool{}
	for _, c := range domain.Columnas() {
		validas[c] = true
	}
	for range 20000 {
		hoy := domain.DiaDe(base.AddDate(0, 0, rng.Intn(7)-3), time.UTC)
		r := domain.ResultadoCuenta{Estado: estados[rng.Intn(len(estados))], FechaPromesa: alAzar(), FechaCita: alAzar()}
		if rng.Intn(2) == 0 {
			r.HoraCita = hora(t, "09:30")
		}
		got := domain.ColumnaDe(r, hoy)
		require.True(t, validas[got], "columna fuera de las tres: %q", got)
		trato := domain.TratoDe(r)
		require.Equal(t, trato == domain.TratoPagado || trato == domain.TratoParcial, got == domain.ColumnaPagados, "%+v", r)
		require.Equal(t, trato == domain.TratoDiferido && r.FechaPromesa.Despues(hoy), got == domain.ColumnaNoPaga, "%+v", r)
	}
}

func TestParseColumna(t *testing.T) {
	t.Parallel()
	for _, c := range domain.Columnas() {
		got, err := domain.ParseColumna(string(c))
		require.NoError(t, err)
		assert.Equal(t, c, got)
	}
	for _, malo := range []string{"", "sin_nada", "POR_VISITAR", "volver"} {
		_, err := domain.ParseColumna(malo)
		require.Error(t, err, malo)
	}
	assert.Equal(t, []domain.Columna{domain.ColumnaPorVisitar, domain.ColumnaNoPaga, domain.ColumnaPagados}, domain.Columnas())
}
