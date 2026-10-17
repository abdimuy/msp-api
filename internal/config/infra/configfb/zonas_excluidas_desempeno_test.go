//nolint:paralleltest // serial: shares rollback-only tx.
package configfb_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	configdomain "github.com/abdimuy/msp-api/internal/config/domain"
	"github.com/abdimuy/msp-api/internal/config/infra/configfb"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// requireTablaZonasExcluidas salta la prueba, con un mensaje claro, mientras
// la migración 000066 no esté aplicada en la base de prueba. No se crea la
// tabla desde la prueba: en Firebird un objeto DDL no se puede usar dentro de
// la transacción que lo crea, y aplicar la migración en la base compartida
// exige autorización del dueño y `make fb-snapshot` (plan 2026-10-16, Tarea 7,
// paso 2).
func requireTablaZonasExcluidas(t *testing.T, pool *firebird.Pool) {
	t.Helper()
	var n int
	err := pool.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM RDB$RELATIONS WHERE RDB$RELATION_NAME = 'MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS'`).Scan(&n)
	require.NoError(t, err)
	if n == 0 {
		t.Skip("falta aplicar la migración 000066 (MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS) en la base de prueba; " +
			"requiere autorización del dueño y make fb-snapshot")
	}
}

func TestZonasExcluidasDesempeno_AgregarListarQuitar(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	requireTablaZonasExcluidas(t, pool)
	repo := configfb.NewConfigRepo(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		zonaID := existingZonaClienteID(ctx, t, q)
		var nombre firebird.Win1252
		require.NoError(t, q.QueryRowContext(ctx,
			`SELECT NOMBRE FROM ZONAS_CLIENTES WHERE ZONA_CLIENTE_ID = ?`, zonaID).Scan(&nombre))

		por := uuid.MustParse(existingUsuarioID(ctx, t, q)) // FK a MSP_USUARIOS
		z, err := configdomain.NuevaZonaExcluidaDesempeno(zonaID, por, time.Date(2026, 10, 16, 15, 0, 0, 0, time.UTC))
		require.NoError(t, err)
		require.NoError(t, repo.AgregarZonaExcluidaDesempeno(ctx, z))
		require.NoError(t, repo.AgregarZonaExcluidaDesempeno(ctx, z), "idempotente")

		lista, err := repo.ListarZonasExcluidasDesempeno(ctx)
		require.NoError(t, err)
		got := filtrarZonaExcluida(lista, zonaID)
		require.Len(t, got, 1)
		assert.Equal(t, string(nombre), got[0].ZonaNombre)
		assert.Equal(t, por, got[0].CreatedBy)
		assert.True(t, got[0].CreatedAt.Equal(z.CreatedAt), "CREATED_AT sale tal cual lo puso Go: %s vs %s", got[0].CreatedAt, z.CreatedAt)

		require.NoError(t, repo.QuitarZonaExcluidaDesempeno(ctx, zonaID))
		require.NoError(t, repo.QuitarZonaExcluidaDesempeno(ctx, zonaID), "idempotente")
		lista, err = repo.ListarZonasExcluidasDesempeno(ctx)
		require.NoError(t, err)
		assert.Empty(t, filtrarZonaExcluida(lista, zonaID))
	})
}

func filtrarZonaExcluida(zs []configdomain.ZonaExcluidaDesempeno, zonaID int) []configdomain.ZonaExcluidaDesempeno {
	var out []configdomain.ZonaExcluidaDesempeno
	for _, z := range zs {
		if z.ZonaID == zonaID {
			out = append(out, z)
		}
	}
	return out
}
