//nolint:paralleltest // serial: cada prueba comparte una transacción que se revierte.
package desempenofb_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/desempeno/infra/desempenofb"
	"github.com/abdimuy/msp-api/internal/desempeno/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
)

// E-INF-020 / E-INF-023: el último movimiento de cada clave (uid, cobrador),
// dentro del rango, de más reciente a más antigua, atribuido como RegistradaPor.
func TestMovimientosRecientes_E_INF_023(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		microsipseed.RequiereConceptos(t, q, domain.ConceptoCobranzaEnRuta)
		zona := microsipseed.PrimeraZona(t, q)
		cliente := microsipseed.ClienteEnZona(t, q, "ROSARIO VILLA LÓPEZ", zona)
		venta := microsipseed.VentaCredito(t, q, cliente, microsipseed.OpcionesVenta{})
		abono := microsipseed.AbonoAplicado(t, q, venta, microsipseed.OpcionesAbono{
			ConceptoCCID: domain.ConceptoCobranzaEnRuta, Importe: decimal.NewFromInt(200), Fecha: diaAbono,
			ConFormaCobro: true, FormaCobroID: domain.FormaCobroEfectivo,
		})
		usuarioID, uid := usuarioSembrado(ctx, t, q)
		const cobA, cobB, cobC = 987001, 987002, 987003 // inexistentes en producción: sólo estas filas los llevan
		base := time.Date(2024, 3, 20, 16, 0, 0, 0, time.UTC)
		sembrar := func(id uuid.UUID, impte, docto, cobradorID int, h time.Time, conUID bool) {
			sembrarPagoRecibido(ctx, t, q, pagoRecibidoSembrado{
				id: id, impteID: impte, doctoCCID: docto, cargoID: venta.CargoCCID, clienteID: cliente, cobradorID: cobradorID,
				importe: decimal.NewFromInt(200), formaCobroID: domain.FormaCobroEfectivo,
				conceptoID: domain.ConceptoCobranzaEnRuta, fecha: h, recibido: h, estado: "P", createdBy: usuarioID,
			})
			if !conUID { // captura sin autor registrado: se atribuye por COBRADOR_ID
				_, err := q.ExecContext(ctx, `UPDATE MSP_PAGOS_RECIBIDOS SET CREATED_BY = NULL WHERE ID = ?`, id.String())
				require.NoError(t, err)
			}
		}
		aUltima, aVieja, aFuera := uuid.New(), uuid.New(), uuid.New()
		sembrar(aUltima, 0, 0, cobA, base.Add(2*time.Hour), false)
		sembrar(aVieja, 0, 0, cobA, base.Add(30*time.Minute), false) // no es la última de su clave
		sembrar(aFuera, 0, 0, cobA, base.Add(-48*time.Hour), false)  // antes del rango
		bAplicada := uuid.New()
		impte := impteDe(ctx, t, q, abono.DoctoCCID)
		sembrar(bAplicada, impte, abono.DoctoCCID, cobB, base, false)
		cConUID, cViejaConUID := uuid.New(), uuid.New()
		sembrar(cConUID, 0, 0, cobA, base.Add(150*time.Minute), true) // con uid: es del uid, NO de cobA
		sembrar(cViejaConUID, 0, 0, cobC, base.Add(10*time.Minute), true)
		visita, visitaVieja, visitaFuera := uuid.New(), uuid.New(), uuid.New()
		visitaDe := func(id uuid.UUID, h time.Time, cob int) {
			sembrarVisita(ctx, t, q, visitaSembrada{
				id: id, clienteID: cliente, zonaID: zona, cobradorID: cob,
				tipo: "No se encontraba", fecha: h, lat: 18.4617, lng: -97.3928,
			})
		}
		visitaDe(visita, base.Add(time.Hour), cobA)
		visitaDe(visitaVieja, base.Add(-30*time.Minute), cobA) // misma hora que la última de B: no debe colarse
		visitaB := uuid.New()
		visitaDe(visitaB, base.Add(-30*time.Minute), cobB)
		visitaDe(visitaFuera, base.Add(24*time.Hour), cobA) // después del rango

		c := outbound.ConsultaMovimientos{
			CobradorIDs: []int{cobA, cobB}, UIDs: []string{uid}, Desde: base.Add(-time.Hour), Hasta: base.Add(3 * time.Hour),
		}
		acts, err := desempenofb.NewActividadesRepo(pool).MovimientosRecientes(ctx, c)
		require.NoError(t, err)
		var ids []string
		for _, a := range acts {
			ids = append(ids, a.ID)
			assert.Equal(t, domain.OrigenApp, a.RegistradoPor.Origen)
		}
		// Más reciente primero: la del uid (+150 min), la última sin uid de A
		// (+120), la visita de A (+60), la aplicada de B (0) y la visita de B (-30). Nada más: la visita vieja de A, aunque
		// tenga la misma hora que la de B, no es su última.
		assert.Equal(t, []string{
			domain.IDPagoPendiente(cConUID.String()),
			domain.IDPagoPendiente(aUltima.String()),
			domain.IDVisita(visita.String()),
			domain.IDPagoAplicado(impte),
			domain.IDVisita(visitaB.String()),
		}, ids)
		assert.Equal(t, uid, acts[0].RegistradoPor.UsuarioUID, "CREATED_BY → FIREBASE_UID")
		assert.Empty(t, acts[1].RegistradoPor.UsuarioUID)
		assert.Equal(t, cobA, acts[1].RegistradoPor.CobradorID)
		assert.Equal(t, domain.TipoVisita, acts[2].Tipo)
		assert.Equal(t, base, acts[3].Hora)
		assert.NotContains(t, ids, domain.IDVisita(visitaVieja.String()))
		assert.NotContains(t, ids, domain.IDPagoPendiente(cViejaConUID.String()))
		assert.NotContains(t, ids, domain.IDVisita(visitaFuera.String()))

		// Sin identificadores no hay consulta ni filas.
		vacio, err := desempenofb.NewActividadesRepo(pool).MovimientosRecientes(ctx,
			outbound.ConsultaMovimientos{Desde: c.Desde, Hasta: c.Hasta})
		require.NoError(t, err)
		assert.Empty(t, vacio)
	})
}
