//nolint:misspell // Spanish vocabulary by project convention.
package ventfb_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
	"github.com/abdimuy/msp-api/internal/ventas/infra/ventfb"
)

// Prueba de integración del lector del día acordado. Necesita FB_DATABASE; sin
// él se salta. Todo corre dentro de WithTestTransaction (rollback).
//
// Control positivo: la venta a crédito (día LUNES) APARECE; la de contado y el
// id sin venta NO aparecen. Si el lector devolviera siempre vacío, la primera
// aserción falla.
func TestDiasAcordadosReader_LigaPorMicrosipDoctoPVID(t *testing.T) {
	requireFBEnv(t)
	t.Parallel()
	pool := fbtestutil.NewTestFirebirdPool(t)
	repo := ventfb.NewVentaRepo(pool)
	reader := ventfb.NewDiasAcordadosReader(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		root := seedUsuarioRow(ctx, t, pool)
		credito := buildVenta(t, newVentaInput{createdBy: root, vendedor: root, tipoVenta: domain.TipoVentaCredito})
		contado := buildVenta(t, newVentaInput{createdBy: root, vendedor: root})
		require.NoError(t, repo.Save(ctx, credito))
		require.NoError(t, repo.Save(ctx, contado))

		// Ids de DOCTO_PV inventados y poco probables; solo importa el enlace.
		const pvCredito, pvContado, pvSinVenta = 987650001, 987650002, 987650003
		for id, pv := range map[string]int{credito.ID().String(): pvCredito, contado.ID().String(): pvContado} {
			// Por la tx de la prueba (GetQuerier), no por el pool: el pool es otra
			// conexión y no ve la fila sin commit (0 filas, sin error).
			res, err := firebird.GetQuerier(ctx, pool.DB).ExecContext(ctx,
				`UPDATE MSP_VENTAS SET MICROSIP_DOCTO_PV_ID = ? WHERE ID = ?`, pv, id)
			require.NoError(t, err)
			n, err := res.RowsAffected()
			require.NoError(t, err)
			require.Equal(t, int64(1), n, "el UPDATE debe alcanzar la venta sembrada")
		}

		got, err := reader.DiasAcordadosPorDoctoPV(ctx, []int{pvCredito, pvContado, pvSinVenta, pvCredito})
		require.NoError(t, err)

		require.Contains(t, got, pvCredito, "control positivo: el enlace encuentra la venta")
		assert.Equal(t, "LUNES", got[pvCredito].Semana)
		assert.Nil(t, got[pvCredito].Mes)
		assert.NotContains(t, got, pvContado, "contado: sin día acordado")
		assert.NotContains(t, got, pvSinVenta)
		assert.Len(t, got, 1)
	})
}
