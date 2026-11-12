//nolint:misspell // Spanish vocabulary by project convention.
package ventfb_test

// Integración del día de cobro (solo lectura). Necesita FB_DATABASE; sin él se
// salta. Todo se siembra con microsipseed dentro de WithTestTransaction
// (rollback): nunca se lee una fila de producción por ID.
//
// Qué fija:
//   - VentasDeZona devuelve el MISMO conjunto que SyncPorZona (sin lápidas).
//   - PagosCobradosPorVenta cuenta solo pagos con hora real de captura
//     (MSP_PAGOS_RECIBIDOS), concepto 87327, no cancelados y dentro de la
//     ventana de 6 meses; excluye capturas de oficina, condonaciones (27969),
//     cancelados y los más viejos que la ventana.

import (
	"context"
	"database/sql"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/cobranza/app"
	"github.com/abdimuy/msp-api/internal/cobranza/domain"
	cobranzaventfb "github.com/abdimuy/msp-api/internal/cobranza/infra/ventfb"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
)

const conceptoCondonacionDiaCobro = 27969

// sembrarCaptura inserta la fila de MSP_PAGOS_RECIBIDOS que deja la app al
// cobrar: es lo que da la hora real. Se liga por IMPTE_DOCTO_CC_ID.
func sembrarCaptura(ctx context.Context, t *testing.T, q firebird.Querier, a microsipseed.Abono, fecha time.Time) {
	t.Helper()
	var impte int
	require.NoError(t, q.QueryRowContext(ctx,
		`SELECT IMPTE_DOCTO_CC_ID FROM IMPORTES_DOCTOS_CC WHERE DOCTO_CC_ID = ?`, a.DoctoCCID).Scan(&impte))
	now := firebird.ToWallClock(time.Now().UTC())
	_, err := q.ExecContext(ctx,
		`INSERT INTO MSP_PAGOS_RECIBIDOS
		   (ID, FECHA, IMPTE_DOCTO_CC_ID, DOCTO_CC_ID, ESTADO, INTENTOS, RECEIVED_AT, UPDATED_AT)
		 VALUES (?, ?, ?, ?, 'A', 0, ?, ?)`,
		uuid.NewString(), firebird.ToWallClock(fecha), impte, a.DoctoCCID, now, now)
	require.NoError(t, err, "sembrar MSP_PAGOS_RECIBIDOS")
}

//nolint:paralleltest // serial: comparte la transacción con rollback.
func TestE2E_DiaCobroRepo_ConjuntoDeVentasIgualAlSync(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	ventas := cobranzaventfb.NewVentasRepo(pool)
	repo := cobranzaventfb.NewDiaCobroRepo(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		cliente := microsipseed.Cliente(t, q, "Rosa Elena Hernández Cruz")
		// La ruta exige domicilio principal (ventaClienteFilter): sin él la venta no viaja.
		microsipseed.DireccionPrincipal(t, q, cliente, microsipseed.OpcionesDireccion{})
		venta := microsipseed.VentaCredito(t, q, cliente, microsipseed.OpcionesVenta{})
		zona := microsipseed.PrimeraZona(t, q)

		time.Sleep(1500 * time.Millisecond) // margen de reloj del sync (1 s)
		desde := time.Now().UTC().AddDate(0, 0, -app.DefaultVentanaDias)

		got, err := repo.VentasDeZona(ctx, zona, desde)
		require.NoError(t, err)
		page, err := ventas.SyncPorZona(ctx, zona, time.Time{}, 0, 5000, desde)
		require.NoError(t, err)

		// Control positivo: la venta sembrada está en el sync y en el día de cobro.
		var esperado []int
		for _, v := range page.Items {
			if !v.CargoCancelado() {
				esperado = append(esperado, v.DoctoCCID())
			}
		}
		require.Contains(t, esperado, venta.CargoCCID, "control: el sync entrega la venta sembrada")

		var ids []int
		var propia *domain.VentaBaseDiaCobro
		for i, v := range got {
			ids = append(ids, v.DoctoCCID)
			if v.DoctoCCID == venta.CargoCCID {
				propia = &got[i]
			}
		}
		assert.ElementsMatch(t, esperado, ids, "mismo conjunto que /sync/ventas/zona, sin lápidas")
		require.NotNil(t, propia)
		require.NotNil(t, propia.DoctoPVID)
		assert.Equal(t, venta.DoctoPVID, *propia.DoctoPVID, "DOCTO_PV_ID del puente DOCTOS_ENTRE_SIS")
	})
}

//nolint:paralleltest // serial: comparte la transacción con rollback.
func TestE2E_DiaCobroRepo_SoloPagosConHoraRealDeCaptura(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	repo := cobranzaventfb.NewDiaCobroRepo(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		cliente := microsipseed.Cliente(t, q, "Juan Carlos Méndez Ortiz")
		// La ruta exige domicilio principal (ventaClienteFilter): sin él la venta no viaja.
		microsipseed.DireccionPrincipal(t, q, cliente, microsipseed.OpcionesDireccion{})
		venta := microsipseed.VentaCredito(t, q, cliente, microsipseed.OpcionesVenta{})
		zona := microsipseed.PrimeraZona(t, q)

		loc := firebird.BusinessTZ()
		hoy := time.Now().In(loc)
		dia := func(semanasAtras int) time.Time {
			return time.Date(hoy.Year(), hoy.Month(), hoy.Day(), 10, 30, 0, 0, loc).AddDate(0, 0, -7*semanasAtras)
		}
		abono := func(concepto int, fecha time.Time) microsipseed.Abono {
			return microsipseed.AbonoAplicado(t, q, venta, microsipseed.OpcionesAbono{
				ConceptoCCID: concepto, Importe: decimal.RequireFromString("200.00"), Fecha: fecha,
			})
		}

		// 3 válidos, con hora real de captura.
		var esperados []time.Time
		for _, sem := range []int{1, 2, 3} {
			f := dia(sem)
			sembrarCaptura(ctx, t, q, abono(87327, f), f)
			esperados = append(esperados, f.UTC())
		}
		// Excluidos: sin captura (oficina), condonación con captura, cancelado con
		// captura y uno con captura anterior a la ventana de 6 meses.
		abono(87327, dia(4))
		sembrarCaptura(ctx, t, q, abono(conceptoCondonacionDiaCobro, dia(5)), dia(5))
		cancelado := abono(87327, dia(6))
		sembrarCaptura(ctx, t, q, cancelado, dia(6))
		microsipseed.CancelarAbono(t, q, cancelado)
		vieja := time.Now().AddDate(0, -8, 0)
		sembrarCaptura(ctx, t, q, abono(87327, vieja), vieja)

		time.Sleep(1500 * time.Millisecond)
		ahora := time.Now().UTC()
		got, err := repo.PagosCobradosPorVenta(ctx, zona,
			ahora.AddDate(0, 0, -app.DefaultVentanaDias), ahora.AddDate(0, -domain.MesesHistorialDiaCobro, 0))
		require.NoError(t, err)

		require.Contains(t, got, venta.CargoCCID, "control positivo: la consulta encuentra los pagos")
		millis := func(ts []time.Time) []int64 {
			out := make([]int64, 0, len(ts))
			for _, x := range ts {
				out = append(out, x.UnixMilli())
			}
			return out
		}
		assert.ElementsMatch(t, millis(esperados), millis(got[venta.CargoCCID]),
			"solo captura real, concepto 87327, no cancelado, dentro de 6 meses")
	})
}

// La frecuencia MENSUAL se reconoce desde el catálogo real (LISTAS_ATRIBUTOS),
// no desde un id escrito a mano; la venta sin frecuencia no es mensual.
//
//nolint:paralleltest // serial: comparte la transacción con rollback.
func TestE2E_DiaCobroRepo_VentaMensualSeMarca(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	repo := cobranzaventfb.NewDiaCobroRepo(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		var atributo int
		err := q.QueryRowContext(ctx,
			`SELECT FIRST 1 LISTA_ATRIB_ID FROM LISTAS_ATRIBUTOS WHERE UPPER(TRIM(VALOR_DESPLEGADO)) = 'MENSUAL'`).Scan(&atributo)
		if err != nil {
			t.Skip("el catálogo LISTAS_ATRIBUTOS no tiene el valor MENSUAL")
		}
		zona := microsipseed.PrimeraZona(t, q)
		mensual := microsipseed.Cliente(t, q, "Guadalupe Ramírez Soto")
		microsipseed.DireccionPrincipal(t, q, mensual, microsipseed.OpcionesDireccion{})
		vm := microsipseed.VentaCredito(t, q, mensual, microsipseed.OpcionesVenta{})
		semanal := microsipseed.Cliente(t, q, "Pedro Hernández Lara")
		microsipseed.DireccionPrincipal(t, q, semanal, microsipseed.OpcionesDireccion{})
		vs := microsipseed.VentaCredito(t, q, semanal, microsipseed.OpcionesVenta{})

		res, err := q.ExecContext(ctx, `UPDATE LIBRES_CARGOS_CC SET FORMA_DE_PAGO = ? WHERE DOCTO_CC_ID = ?`, atributo, vm.CargoCCID)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(1), n)

		time.Sleep(1500 * time.Millisecond)
		got, err := repo.VentasDeZona(ctx, zona, time.Now().UTC().AddDate(0, 0, -app.DefaultVentanaDias))
		require.NoError(t, err)
		porID := map[int]domain.VentaBaseDiaCobro{}
		for _, v := range got {
			porID[v.DoctoCCID] = v
		}
		require.Contains(t, porID, vm.CargoCCID)
		require.Contains(t, porID, vs.CargoCCID)
		assert.True(t, porID[vm.CargoCCID].Mensual)
		assert.False(t, porID[vs.CargoCCID].Mensual)
	})
}

// Pruebas SIN base de datos (no llaman requireFBEnv): corren siempre, también
// con -short y sin FB_DATABASE.

func TestAcumularPagoCapturado_DescartaLosSinCaptura(t *testing.T) {
	t.Parallel()
	out := map[int][]time.Time{}

	require.NoError(t, cobranzaventfb.AcumularPagoCapturado(out, sql.NullInt64{Int64: 7, Valid: true}, nil),
		"sin captura (oficina): se descarta sin error")
	assert.Empty(t, out)

	require.NoError(t, cobranzaventfb.AcumularPagoCapturado(out, sql.NullInt64{}, time.Now()), "sin venta: se descarta")
	assert.Empty(t, out)

	fecha := time.Date(2026, 11, 7, 10, 30, 0, 0, time.UTC)
	require.NoError(t, cobranzaventfb.AcumularPagoCapturado(out, sql.NullInt64{Int64: 7, Valid: true}, fecha))
	require.Len(t, out[7], 1, "control positivo: uno con captura sí entra")
}

// La query ya no filtra la captura en el WHERE (se descarta en Go): cada
// subconsulta de captura aparece UNA vez.
func TestPagosCobradosQuery_CapturaSeEvaluaUnaVez(t *testing.T) {
	t.Parallel()
	q := cobranzaventfb.PagosCobradosSQL()
	assert.Equal(t, 1, strings.Count(q, "MSP_PAGOS_RECIBIDOS pr "))
	assert.Equal(t, 1, strings.Count(q, "MSP_PAGOS_RECIBIDOS pr2 "))
	assert.NotContains(t, q, "IS NOT NULL")
}
