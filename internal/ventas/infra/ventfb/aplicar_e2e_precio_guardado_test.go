//nolint:misspell // Spanish vocabulary (ventas, contado, etc.) by convention.
package ventfb_test

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
	"github.com/abdimuy/msp-api/internal/ventas/infra/ventfb"
)

// conLineaGratis rehydrates v adding a loose 0/0/0 line, bypassing every
// constructor rule — a venta stored before E-VEN-008 existed.
func conLineaGratis(v *domain.Venta, by uuid.UUID) *domain.Venta {
	almOrigen, almDestino := testAlmacenID, 11059
	productos := append(slices.Collect(v.Productos()), domain.HydrateProducto(domain.HydrateProductoParams{
		ID: uuid.New(), ArticuloID: testArticuloID, Articulo: "Silla plegable",
		Cantidad:      decimal.RequireFromString("1.0000"),
		Precios:       domain.HydrateMontoSnapshot(decimal.Zero, decimal.Zero, decimal.Zero),
		AlmacenOrigen: &almOrigen, AlmacenDestino: &almDestino,
		CreatedAt: testNow(), UpdatedAt: testNow(), CreatedBy: by, UpdatedBy: by,
	}))
	a := v.Audit()
	return domain.HydrateVenta(domain.HydrateVentaParams{
		ID: v.ID(), ClienteID: v.ClienteID(), Cliente: v.Cliente(), Direccion: v.Direccion(),
		GPS: v.GPS(), FechaVenta: v.FechaVenta(), TipoVenta: v.TipoVenta(), Montos: v.Montos(),
		PlanCredito: v.PlanCredito(), DiaCobranza: v.DiaCobranza(), Nota: v.Nota(),
		Estado: v.Estado(), Situacion: v.Situacion(), Sincronizacion: v.Sincronizacion(),
		Combos: slices.Collect(v.Combos()), Productos: productos,
		Vendedores: slices.Collect(v.Vendedores()), Imagenes: slices.Collect(v.Imagenes()),
		Aprobacion: v.Aprobacion(), Version: v.Version(),
		CreatedAt: a.CreatedAt(), UpdatedAt: a.UpdatedAt(), CreatedBy: a.CreatedBy(), UpdatedBy: a.UpdatedBy(),
	})
}

// TestE2E_E_VEN_008_AplicarVenta_GuardadaConLineaGratis_NoTocaMicrosip:
// against the real dev DB (rollback-only tx), an approved CONTADO venta whose
// stored lines include a 0/0/0 loose line — loaded through ventfb, i.e.
// HydrateVenta — is rejected by AplicarVenta with precio_contado_requerido,
// and nothing is written: no new DOCTOS_PV, no new DOCTOS_PV_DET for the
// article, and the venta stays unapplied. The same builder without the free
// line applies (TestE2E_AplicarVenta_Contado_SinZona_AplicaEnMicrosip), which
// is the positive control that this harness does reach Microsip.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_E_VEN_008_AplicarVenta_GuardadaConLineaGratis_NoTocaMicrosip(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		userID := seedUsuarioRow(ctx, t, pool)
		h := newAplicarE2EHarness(ctx, t, pool)
		q := firebird.GetQuerier(ctx, pool.DB)
		requireCatalog(t, q)

		v := conLineaGratis(buildAplicarContadoSinZona(t, userID), userID)
		ventaID := h.persistAprobada(ctx, t, v)

		contar := func(sqlText string, args ...any) int {
			var n int
			require.NoError(t, q.QueryRowContext(ctx, sqlText, args...).Scan(&n))
			return n
		}
		pvAntes := contar(`SELECT COUNT(*) FROM DOCTOS_PV`)
		detAntes := contar(`SELECT COUNT(*) FROM DOCTOS_PV_DET WHERE ARTICULO_ID = ?`, testArticuloID)

		_, err := h.svc.AplicarVenta(ctx, ventaID, userID)

		var ae *apperror.Error
		require.ErrorAs(t, err, &ae)
		assert.Equal(t, "precio_contado_requerido", ae.Code)
		assert.Equal(t, "Silla plegable", ae.Fields["articulo"])
		assert.Equal(t, pvAntes, contar(`SELECT COUNT(*) FROM DOCTOS_PV`), "no se escribió DOCTOS_PV")
		assert.Equal(t, detAntes, contar(`SELECT COUNT(*) FROM DOCTOS_PV_DET WHERE ARTICULO_ID = ?`, testArticuloID),
			"no se escribió DOCTOS_PV_DET")

		guardada, err := ventfb.NewVentaRepo(pool).FindByID(ctx, ventaID)
		require.NoError(t, err)
		assert.False(t, guardada.IsAplicada())
		assert.Nil(t, guardada.MicrosipDoctoPVID())
		assert.Equal(t, 2, guardada.ProductosCount(), "la línea gratis sí está guardada: se cargó sin validar")
	})
}
