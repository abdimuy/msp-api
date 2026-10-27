// Quién atendió una tarea (plan P3 Tarea 5, E-VIS-101): el cargador de pagos
// de la agenda entrega el id del pago y su cobrador, y el catálogo de
// cobradores da el nombre. Todo en fbtestutil.WithTestTransaction: se revierte.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
)

// TestE2E_AgendaRepo_PagosTraenIDYCobrador_EVIS101: aplicado sin captura →
// id = IMPTE_DOCTO_CC_ID y cobrador del documento de Microsip; aplicado con
// captura → cobrador de la captura; pendiente → id = MSP_PAGOS_RECIBIDOS.ID.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_AgendaRepo_PagosTraenIDYCobrador_EVIS101(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		m := sembrarMundoAgenda(ctx, t, q)
		dia := time.Date(2026, 10, 12, 0, 0, 0, 0, time.UTC)
		sinCaptura := microsipseed.AbonoAplicado(t, q, m.va1, microsipseed.OpcionesAbono{
			ConceptoCCID: conceptoCobranzaEnRutaAgenda, Importe: decimal.NewFromInt(150), Fecha: dia, ConCobrador: true,
		})
		require.Positive(t, sinCaptura.CobradorID, "control positivo: el documento trae cobrador")
		conCaptura := microsipseed.AbonoAplicado(t, q, m.vb, microsipseed.OpcionesAbono{
			ConceptoCCID: conceptoCobranzaEnRutaAgenda, Importe: decimal.NewFromInt(150), Fecha: dia, ConCobrador: true,
		})
		// E-VIS-106: el documento y la captura traen cobradores DISTINTOS, para
		// que la prueba distinga COALESCE(captura, documento) de su inverso.
		require.Positive(t, conCaptura.CobradorID, "control positivo: el documento con captura trae cobrador")
		require.NotEqual(t, 11502, conCaptura.CobradorID, "control positivo: captura y documento difieren")
		capturado := time.Date(2026, 10, 12, 22, 15, 0, 0, time.UTC)
		capturaAplicada := sembrarCapturaConCobrador(ctx, t, q, m.usuario, impteAgenda(ctx, t, q, conCaptura.DoctoCCID),
			conCaptura.DoctoCCID, m.vb.CargoCCID, m.clienteB, capturado, "A", 11502)
		pendiente := time.Date(2026, 10, 14, 17, 0, 0, 0, time.UTC)
		idPendiente := sembrarCapturaConCobrador(ctx, t, q, m.usuario, 0, 0, m.vb.CargoCCID, m.clienteB, pendiente, "P", 11503)

		ps, err := repoAgenda(pool).PagosDeVentas(ctx, []int{m.va1.CargoCCID, m.vb.CargoCCID}, desdeAgenda())
		require.NoError(t, err)
		porID := map[string]*int{}
		for _, p := range ps {
			require.NotEmpty(t, p.ID, "todo pago trae id")
			porID[p.ID] = p.CobradorID
		}
		impteSin := strconv.Itoa(impteAgenda(ctx, t, q, sinCaptura.DoctoCCID))
		impteCon := strconv.Itoa(impteAgenda(ctx, t, q, conCaptura.DoctoCCID))
		require.Contains(t, porID, impteSin)
		require.Contains(t, porID, impteCon)
		require.Contains(t, porID, idPendiente)
		require.NotNil(t, porID[impteSin])
		assert.Equal(t, sinCaptura.CobradorID, *porID[impteSin], "sin captura: el cobrador del documento")
		require.NotNil(t, porID[impteCon])
		assert.Equal(t, 11502, *porID[impteCon], "con captura: el cobrador de la captura")
		require.NotNil(t, porID[idPendiente])
		assert.Equal(t, 11503, *porID[idPendiente])
		assert.NotContains(t, porID, capturaAplicada, "la captura aplicada sale con el id del importe, no el suyo")
	})
}

// TestE2E_NombresDeCobradores_EVIS101: el nombre sale del catálogo, con
// acentos intactos (ISO8859_1 se lee en plano: control positivo con eñe y
// acento). Un id que no existe no aparece.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_NombresDeCobradores_EVIS101(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		id := microsipseed.CobradorConNombre(t, q, "JOSÉ ÁNGEL MUÑOZ")
		nombres, err := repoAgenda(pool).NombresDeCobradores(ctx, []int{id, 999999999})
		require.NoError(t, err)
		assert.Equal(t, map[int]string{id: "JOSÉ ÁNGEL MUÑOZ"}, nombres)
	})
}

func sembrarCapturaConCobrador(ctx context.Context, t *testing.T, q firebird.Querier, usuario uuid.UUID,
	impteID, doctoCCID, cargoID, clienteID int, fecha time.Time, estado string, cobrador int,
) string {
	t.Helper()
	var impte, docto any
	if impteID != 0 {
		impte, docto = impteID, doctoCCID
	}
	id := uuid.NewString()
	_, err := q.ExecContext(ctx,
		`INSERT INTO MSP_PAGOS_RECIBIDOS
		 (ID, FECHA, IMPTE_DOCTO_CC_ID, DOCTO_CC_ID, CARGO_DOCTO_CC_ID, CLIENTE_ID, COBRADOR_ID, COBRADOR,
		  IMPORTE, FORMA_COBRO_ID, CONCEPTO_CC_ID, LAT, LON, ESTADO, INTENTOS, RECEIVED_AT, UPDATED_AT, CREATED_BY)
		 VALUES (?, ?, ?, ?, ?, ?, ?, 'JUAN CARLOS MENDEZ', 150, 157, 87327, '18.4617', '-97.3928', ?, 0, ?, ?, ?)`,
		id, firebird.ToWallClock(fecha), impte, docto, cargoID, clienteID, cobrador,
		estado, firebird.ToWallClock(fecha), firebird.ToWallClock(fecha), usuario.String())
	require.NoError(t, err, "sembrar MSP_PAGOS_RECIBIDOS")
	return id
}
