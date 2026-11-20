//nolint:misspell // Spanish domain vocabulary by project convention.
package ventfb

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/abdimuy/msp-api/internal/cobranza/domain"
	"github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// Compile-time assertion.
var _ outbound.DiaCobroRepo = (*DiaCobroRepo)(nil)

// DiaCobroRepo implementa outbound.DiaCobroRepo. SOLO LECTURA: no escribe en
// ninguna tabla y no toca el sync (docs/COBRANZA-SYNC.md); reutiliza los
// predicados de ventana y de cliente del sync de ventas para que el conjunto
// sea el mismo que entrega /sync/ventas/zona.
type DiaCobroRepo struct {
	pool *firebird.Pool
}

// NewDiaCobroRepo arma el repo sobre el pool.
func NewDiaCobroRepo(pool *firebird.Pool) *DiaCobroRepo {
	return &DiaCobroRepo{pool: pool}
}

// conceptoCobranzaEnRutaDiaCobro es el único concepto que cuenta para "suele
// pagar": cobranza en ruta (CONCEPTOS_CC.87327). El sync entrega también el
// 27969, que en Microsip es CONDONACIONES (docs/COBRANZA-SYNC.md §7.2), y el
// diseño (§8) dice que condonaciones, descuentos y enganche NO cuentan. El
// enganche (24533) ya queda fuera por pagoConceptoFilter.
const conceptoCobranzaEnRutaDiaCobro = 87327

// ventasDiaCobroQuery: mismas ventas que queryVentaSyncPage sin cursor —misma
// ventana (ventaStatusFilterConVentana) y mismo filtro de cliente
// (ventaClienteFilter)— menos las lápidas (CARGO_CANCELADO = 'S').
//
// FREC_PAGO se resuelve igual que selectVentaCols: LIBRES_CARGOS_CC.FORMA_DE_PAGO
// → LISTAS_ATRIBUTOS.VALOR_DESPLEGADO en mayúsculas.
var ventasDiaCobroQuery = `
SELECT s.DOCTO_CC_ID, s.DOCTO_PV_ID, UPPER(lfp.VALOR_DESPLEGADO)
FROM MSP_SALDOS_VENTAS s
LEFT JOIN LIBRES_CARGOS_CC l   ON l.DOCTO_CC_ID      = s.DOCTO_CC_ID
LEFT JOIN LISTAS_ATRIBUTOS lfp ON lfp.LISTA_ATRIB_ID = l.FORMA_DE_PAGO
WHERE s.ZONA_CLIENTE_ID = ?
  AND s.CARGO_CANCELADO = 'N'
  AND ` + ventaStatusFilterConVentana + `
  AND ` + ventaClienteFilterFor("s") + `
ORDER BY s.DOCTO_CC_ID`

// VentasDeZona ver outbound.DiaCobroRepo.
func (r *DiaCobroRepo) VentasDeZona(ctx context.Context, zonaID int, desde time.Time) ([]domain.VentaBaseDiaCobro, error) {
	wall := firebird.ToWallClock(desde)
	var out []domain.VentaBaseDiaCobro
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		rows, qerr := q.QueryContext(ctx, ventasDiaCobroQuery, zonaID, wall, wall)
		if qerr != nil {
			return firebird.MapError(qerr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var (
				id   int
				pv   sql.NullInt64
				frec sql.NullString
			)
			if err := rows.Scan(&id, &pv, &frec); err != nil {
				return firebird.MapError(err)
			}
			v := domain.VentaBaseDiaCobro{DoctoCCID: id, Mensual: domain.EsFrecuenciaMensual(frec.String)}
			if pv.Valid {
				n := int(pv.Int64)
				v.DoctoPVID = &n
			}
			out = append(out, v)
		}
		return firebird.MapError(rows.Err())
	})
	return out, err
}

// capturaPorImpte / capturaPorDocto resuelven la hora REAL del cobro: la que
// la app capturó (MSP_PAGOS_RECIBIDOS.FECHA = FechaHoraPago del cliente). Es la
// misma fuente que alimenta MSP_PAGOS_VENTAS.FECHA y FECHA_ULT_PAGO
// (migraciones 000013/000023), y la que el sync entrega como `fecha`.
// DOCTOS_CC.FECHA es un DATE sin hora, y las capturas de oficina no tienen
// fila en MSP_PAGOS_RECIBIDOS, así que quedan fuera por construcción.
//
// Subconsultas escalares MIN(...): MSP_PAGOS_RECIBIDOS no garantiza 1:1 con el
// abono (no hay UNIQUE), y así no puede haber fan-out. Se liga primero por
// IMPTE_DOCTO_CC_ID (IDX_MSP_PAGOS_RECIB_IMPTE) y, si no hay, por el
// DOCTO_CC_ID del encabezado del abono (como el recompute del caché).
const (
	capturaPorImpte = `(SELECT MIN(pr.FECHA) FROM MSP_PAGOS_RECIBIDOS pr WHERE pr.IMPTE_DOCTO_CC_ID = p.IMPTE_DOCTO_CC_ID)`
	capturaPorDocto = `(SELECT MIN(pr2.FECHA) FROM MSP_PAGOS_RECIBIDOS pr2 WHERE pr2.DOCTO_CC_ID = p.DOCTO_CC_ID)`
)

// pagosCobradosDiaCobroQuery trae un renglón por pago de las ventas de la
// zona: (venta, instante real de cobro). Va SOBRE LOS CACHÉS, sin recorrer
// DOCTOS_CC / IMPORTES_DOCTOS_CC: MSP_PAGOS_VENTAS entra por
// IDX_MSP_PAGOS_ZONA_FECHA (ZONA_CLIENTE_ID, FECHA) con la ventana de pagos, y
// se une por PK a MSP_SALDOS_VENTAS para aplicar el MISMO conjunto de ventas
// que /sync/ventas/zona. Columnas del caché: DOCTO_CC_ACR_ID (la venta),
// CANCELADO, CONCEPTO_CC_ID.
//
// p.FECHA se usa solo como cota del índice: la hora que cuenta sale de
// MSP_PAGOS_RECIBIDOS (capturaPorImpte / capturaPorDocto).
var pagosCobradosDiaCobroQuery = `
SELECT p.DOCTO_CC_ACR_ID,
       COALESCE(` + capturaPorImpte + `, ` + capturaPorDocto + `)
FROM MSP_PAGOS_VENTAS p
JOIN MSP_SALDOS_VENTAS s ON s.DOCTO_CC_ID = p.DOCTO_CC_ACR_ID
WHERE p.ZONA_CLIENTE_ID = ?
  AND p.FECHA >= ?
  AND p.CANCELADO = 'N'
  AND ` + pagoConceptoFilter + `
  AND p.CONCEPTO_CC_ID = ` + strconv.Itoa(conceptoCobranzaEnRutaDiaCobro) + `
  AND s.CARGO_CANCELADO = 'N'
  AND ` + ventaStatusFilterConVentana + `
  AND ` + ventaClienteFilterFor("s")

// AcumularPagoCapturado (exportada para probarla sin base de datos) agrega un renglón de pagosCobradosDiaCobroQuery al
// mapa por venta. Un pago SIN captura (fecha nula: capturado en oficina, sin
// fila en MSP_PAGOS_RECIBIDOS) se DESCARTA aquí, en Go, y no en el WHERE: así
// las subconsultas de captura se evalúan una sola vez por fila (en el SELECT).
func AcumularPagoCapturado(out map[int][]time.Time, venta sql.NullInt64, fechaRaw any) error {
	if !venta.Valid || fechaRaw == nil {
		return nil
	}
	fecha, err := firebird.ScanUTCTime(fechaRaw)
	if err != nil {
		return err
	}
	out[int(venta.Int64)] = append(out[int(venta.Int64)], fecha)
	return nil
}

// PagosCobradosSQL devuelve el SQL de la consulta de pagos cobrados, para que
// una prueba sin base de datos fije su forma (la captura se evalúa una vez).
func PagosCobradosSQL() string { return pagosCobradosDiaCobroQuery }

// PagosCobradosPorVenta ver outbound.DiaCobroRepo.
//
// HORA DE LA ÉPOCA NODE (MEDIDO por el dueño, dev, 2026-11-11): los pagos del
// Node en MSP_PAGOS_RECIBIDOS (348,042 filas) tienen su pico de 7 a 19 h
// (máximo entre 9 y 14 h): es hora local, no UTC. No hay corrección que hacer.
//
// VENTANA DE VENTAS (decisión, 2026-11-11): la de 7 días del sync, no la
// fechaCargaInicial de la app. La diferencia solo afecta ventas ya saldadas,
// que no se cobran.
//
// MSP_LOCAL_SALE (app vieja) NO está conectada como fuente del día acordado:
// no tiene columna de enlace con Microsip y en las mensuales DOMINGO sale 100
// de 180 (MEDIDO por el dueño), señal de valor por defecto. Ver
// scripts/medicion/dia-de-cobro/a- y b-.
func (r *DiaCobroRepo) PagosCobradosPorVenta(ctx context.Context, zonaID int, desde, pagosDesde time.Time) (map[int][]time.Time, error) {
	wall := firebird.ToWallClock(desde)
	pagosWall := firebird.ToWallClock(pagosDesde)
	out := make(map[int][]time.Time)
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		rows, qerr := q.QueryContext(ctx, pagosCobradosDiaCobroQuery, zonaID, pagosWall, wall, wall)
		if qerr != nil {
			return firebird.MapError(qerr)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var (
				venta    sql.NullInt64
				fechaRaw any
			)
			if err := rows.Scan(&venta, &fechaRaw); err != nil {
				return firebird.MapError(err)
			}
			if err := AcumularPagoCapturado(out, venta, fechaRaw); err != nil {
				return err
			}
		}
		return firebird.MapError(rows.Err())
	})
	return out, err
}
