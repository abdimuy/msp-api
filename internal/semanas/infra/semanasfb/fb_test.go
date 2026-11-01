package semanasfb_test

import (
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
)

// requireFBEnv salta la prueba si no hay base Firebird (CI corre sin
// FB_DATABASE; CLAUDE.md §7).
func requireFBEnv(t *testing.T) {
	t.Helper()
	if os.Getenv("FB_DATABASE") == "" {
		t.Skip("FB_DATABASE not set; skipping Firebird integration tests")
	}
}

// Las fechas llevan segundos enteros: el driver trunca el parámetro TIMESTAMP
// a 100 µs, y aquí se compara igualdad exacta.
var t0 = time.Date(2026, 10, 12, 14, 0, 0, 0, time.UTC)

// uidUnico evita chocar con filas de otras pruebas o corridas.
func uidUnico() string { return "test-" + uuid.NewString() }

func calendarioMigrado(t *testing.T, uid string, inicio, ahora time.Time) *domain.CalendarioDeSemanas {
	t.Helper()
	c, err := domain.CrearCalendario(domain.CrearCalendarioParams{UID: uid, Ahora: ahora})
	require.NoError(t, err)
	_, err = c.IncorporarMigracion(domain.MigracionParams{Valor: inicio, Ahora: ahora})
	require.NoError(t, err)
	return c
}

func externoParams(valor, escritoEn, ahora time.Time) domain.ExternoParams {
	return domain.ExternoParams{
		EventoID: uuid.New(), Valor: valor, EscritoEn: escritoEn, Ahora: ahora,
		Huella: domain.HuellaDe("externo", valor.String()),
	}
}
