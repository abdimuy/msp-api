// Package microsip contains adapters that write directly to Microsip's
// proprietary Firebird tables (DOCTOS_PV, DOCTOS_CC, etc.). Nothing outside
// this package should import these adapters — they are wired at the
// composition root (cmd/api/ventas_wiring.go).
//
//nolint:misspell // Microsip column names are Spanish by convention.
package microsip

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/shopspring/decimal"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
	"github.com/abdimuy/msp-api/internal/ventas/ports/outbound"
)

// sentinel errors for the microsip adapter.
var (
	errFoliosConceptosMissing = apperror.NewInternal(
		"folios_conceptos_missing",
		"falta el registro de folios de conceptos para el enganche",
	)
	errClaveClienteNotFound = apperror.NewInternal(
		"clave_cliente_not_found",
		"no se encontró la clave de cliente en microsip",
	)
	errClaveArticuloNotFound = apperror.NewInternal(
		"clave_articulo_not_found",
		"no se encontró la clave del artículo en microsip",
	)
	errFoliosCajasMissing = apperror.NewInternal(
		"folios_cajas_missing",
		"falta el registro de folios de cajas para la caja",
	)
	errAlmacenIDMissing = apperror.NewInternal(
		"almacen_id_missing",
		"no se encontró el almacén de origen en los productos de la venta",
	)
	errCargoCCIDNotFound = apperror.NewInternal(
		"cargo_cc_id_not_found",
		"no se encontró el cargo en cuentas por cobrar generado por la cascada",
	)
)

// ─── Pricing assumptions (documented here and in the final report) ───────────
//
// IVA rate: 16% INCLUDED in the listed price (IMPUESTO_INCLUIDO='S').
//
//   CONTADO venta   → unit price  = producto.Precios().Contado()
//   CREDITO venta   → unit price  = producto.Precios().Anual()  (financed price)
//
//   PRECIO_UNITARIO_IMPTO = unit price  (tax-inclusive, as stored in Microsip)
//   PRECIO_UNITARIO (neto) = price / (1 + rate)  (rounded to 6 decimals), where
//   `rate` is the article's OWN configured IVA rate read from
//   IMPUESTOS_ARTICULOS → IMPUESTOS.PCTJE_IMPUESTO. Articles vary: some are 16%,
//   many are TASA 0%, a few 3/6/8%. An article with no tax row → rate 0 (the
//   net price equals the tax-inclusive price). We never assume a flat 16%.
//
// ALMACEN_ID selection:
//   Use the first producto (not in a combo) that has a non-nil AlmacenOrigen.
//   If all productos are inside combos, use the first combo's AlmacenOrigen.
//   Only single-warehouse sales are supported; if productos span warehouses
//   the first almacen is used and the discrepancy is noted in logs.
//
// ─────────────────────────────────────────────────────────────────────────────

// hundred is the percentage base used to turn PCTJE_IMPUESTO into a divisor.
var hundred = decimal.NewFromInt(100)

// pctjeImpuestoScale is the SQL scale of IMPUESTOS.PCTJE_IMPUESTO (NUMERIC(_,6)).
const pctjeImpuestoScale = 6

// ─── SQL constants ────────────────────────────────────────────────────────────

// selectNextID claims the next id from the shared Microsip generator used by
// DOCTOS_PV, DOCTOS_PV_DET, DOCTOS_PV_COBROS, DOCTOS_CC, and IMPORTES_DOCTOS_CC.
const selectNextID = `SELECT GEN_ID(ID_DOCTOS, 1) FROM RDB$DATABASE`

// selectClavesCliente looks up the first CLAVE_CLIENTE string for a given CLIENTE_ID.
const selectClavesCliente = `SELECT FIRST 1 CLAVE_CLIENTE FROM CLAVES_CLIENTES WHERE CLIENTE_ID = ? ORDER BY CLAVE_CLIENTE_ID`

// selectClavesArticulo looks up the first CLAVE_ARTICULO string for a given ARTICULO_ID.
const selectClavesArticulo = `SELECT FIRST 1 CLAVE_ARTICULO FROM CLAVES_ARTICULOS WHERE ARTICULO_ID = ? ORDER BY CLAVE_ARTICULO_ID`

// selectArticuloIVAPct reads the article's own IVA percentage from its tax
// configuration. An article has at most one tax row (verified in the dev DB);
// no row → no SQL row → treated as 0% (tax-exempt / not configured).
const selectArticuloIVAPct = `SELECT i.PCTJE_IMPUESTO
FROM IMPUESTOS_ARTICULOS ia
JOIN IMPUESTOS i ON i.IMPUESTO_ID = ia.IMPUESTO_ID
WHERE ia.ARTICULO_ID = ?`

// selectFoliosCajas reads the current folio counter row for a caja+tipo.
const selectFoliosCajas = `SELECT SERIE, CONSECUTIVO FROM FOLIOS_CAJAS WHERE CAJA_ID = ? AND TIPO_DOCTO = 'V'`

// updateFoliosCajas increments the folio counter.
const updateFoliosCajas = `UPDATE FOLIOS_CAJAS SET CONSECUTIVO = CONSECUTIVO + 1 WHERE CAJA_ID = ? AND TIPO_DOCTO = 'V'`

// insertDoctoPV inserts the DOCTOS_PV header with APLICADO='N'.
//
//nolint:gosec // SQL constant, not user input.
const insertDoctoPV = `INSERT INTO DOCTOS_PV
  (DOCTO_PV_ID, CAJA_ID, TIPO_DOCTO, SUCURSAL_ID, FOLIO,
   FECHA, HORA,
   CAJERO_ID,
   CLIENTE_ID, CLAVE_CLIENTE,
   ALMACEN_ID, MONEDA_ID,
   IMPUESTO_INCLUIDO, TIPO_CAMBIO,
   TIPO_DSCTO, DSCTO_PCTJE, DSCTO_IMPORTE,
   ESTATUS, APLICADO,
   IMPORTE_NETO, TOTAL_IMPUESTOS,
   SISTEMA_ORIGEN,
   CONTABILIZADO, TICKET_EMITIDO,
   CARGAR_SUN, UNID_COMPROM)
VALUES (?, ?, 'V', ?, ?,
        ?, ?,
        ?,
        ?, ?,
        ?, 1,
        'S', 1,
        'P', 0, 0,
        'N', 'N',
        0, 0,
        'PV',
        'N', 'N',
        'S', 'N')`

// insertDoctoPVDet inserts one priced DOCTOS_PV_DET line. ROL is bound as a
// parameter so the same statement serves standalone productos (ROL='N') and
// combo parents (ROL='J'). POSICION = -1 → the Microsip trigger assigns the
// next position. Component lines (ROL='C') use insertDoctoPVDetComponente.
//
//nolint:gosec // SQL constant, not user input.
const insertDoctoPVDet = `INSERT INTO DOCTOS_PV_DET
  (DOCTO_PV_DET_ID, DOCTO_PV_ID,
   ARTICULO_ID, CLAVE_ARTICULO,
   UNIDADES, UNIDADES_DEV,
   PRECIO_UNITARIO, PRECIO_UNITARIO_IMPTO,
   PCTJE_DSCTO, PRECIO_TOTAL_NETO,
   PRECIO_MODIFICADO,
   PCTJE_COMIS,
   ROL, POSICION,
   TIPO_CONTAB_UNID, ES_TRAN_ELECT, IMPUESTO_POR_UNIDAD)
VALUES (?, ?,
        ?, ?,
        ?, 0,
        ?, ?,
        0, 0,
        'N',
        0,
        ?, -1,
        '0', 'N', 0)`

// insertDoctoPVDetComponente inserts a ROL='C' component line for a juego
// parent. It mirrors EXACTLY the column list that Microsip's ALTA_COMPONENTES_PV
// stored procedure writes when the desktop client explodes a juego at capture
// time (verified by reading RDB$PROCEDURE_SOURCE for ALTA_COMPONENTES_PV in
// MUEBLERA.FDB): only DOCTO_PV_DET_ID, DOCTO_PV_ID, CLAVE_ARTICULO, ARTICULO_ID,
// UNIDADES and ROL='C' are set; every other column takes its DB default. The
// component carries no price (PRECIO_* default to 0). GENERA_DOCTO_IN_PV later
// iterates SUB_MOVTOS_PV to discharge these components' inventory.
//
//nolint:gosec // SQL constant, not user input.
const insertDoctoPVDetComponente = `INSERT INTO DOCTOS_PV_DET
  (DOCTO_PV_DET_ID, DOCTO_PV_ID,
   CLAVE_ARTICULO, ARTICULO_ID, UNIDADES, ROL)
VALUES (?, ?, ?, ?, ?, 'C')`

// insertSubMovtoPV links a ROL='C' component line (child) to its ROL='J' juego
// line (parent). Mirrors ALTA_COMPONENTES_PV's SUB_MOVTOS_PV insert: the table
// has exactly two NOT NULL columns and DOCTO_PV_DET_ID holds the PARENT id while
// SUB_MOVTO_PV_ID holds the CHILD id (verified via RDB$RELATION_FIELDS).
//
//nolint:gosec // SQL constant, not user input.
const insertSubMovtoPV = `INSERT INTO SUB_MOVTOS_PV
  (DOCTO_PV_DET_ID, SUB_MOVTO_PV_ID)
VALUES (?, ?)`

// insertDoctoPVCobros inserts the DOCTOS_PV_COBROS row.
//
//nolint:gosec // SQL constant, not user input.
const insertDoctoPVCobros = `INSERT INTO DOCTOS_PV_COBROS
  (DOCTO_PV_COBRO_ID, DOCTO_PV_ID,
   TIPO, FORMA_COBRO_ID,
   IMPORTE, IMPORTE_MON_DOC,
   TIPO_CAMBIO)
VALUES (?, ?,
        'C', ?,
        ?, ?,
        1)`

// insertLibresVtaPV inserts the LIBRES_VTA_PV row.
const insertLibresVtaPV = `INSERT INTO LIBRES_VTA_PV (DOCTO_PV_ID) VALUES (?)`

// updateDoctoPVAplicar flips APLICADO N→S and sets the final totals + folio.
const updateDoctoPVAplicar = `UPDATE DOCTOS_PV
SET APLICADO = 'S',
    FOLIO = ?,
    IMPORTE_NETO = ?,
    TOTAL_IMPUESTOS = ?
WHERE DOCTO_PV_ID = ?`

// selectCargoCCID retrieves the DOCTO_CC_ID of the cargo generated by the
// N→S cascade for a given DOCTO_PV_ID.
const selectCargoCCID = `SELECT D.DOCTO_CC_ID
FROM DOCTOS_ENTRE_SIS E
JOIN DOCTOS_CC D ON D.DOCTO_CC_ID = E.DOCTO_DEST_ID
WHERE E.CLAVE_SIS_FTE = 'PV' AND E.CLAVE_SIS_DEST = 'CC' AND E.DOCTO_FTE_ID = ?`

// insertLibresCargosCC inserts the LIBRES_CARGOS_CC row for CREDITO ventas.
//
//nolint:gosec // SQL constant, not user input.
const insertLibresCargosCC = `INSERT INTO LIBRES_CARGOS_CC
  (DOCTO_CC_ID,
   FORMA_DE_PAGO, PARCIALIDAD, CREDITO_EN_MESES,
   TIEMPO_A_CORTO_PLAZOMESES, MONTO_A_CORTO_PLAZO,
   VENDEDOR_1, VENDEDOR_2, VENDEDOR_3,
   NUMERO_DE_VENDEDORES,
   ENGANCHE,
   PRECIO_DE_CONTADO,
   AVAL_O_RESPONSABLE,
   OBSERVACIONES)
VALUES (?,
        ?, ?, ?,
        ?, ?,
        ?, ?, ?,
        ?,
        ?,
        ?,
        ?,
        ?)`

// selectFoliosConceptos reads the enganche folio counter.
const selectFoliosConceptos = `SELECT SERIE, CONSECUTIVO FROM FOLIOS_CONCEPTOS WHERE FOLIO_CONCEPTO_ID = 475145`

// updateFoliosConceptos increments the enganche folio counter.
const updateFoliosConceptos = `UPDATE FOLIOS_CONCEPTOS SET CONSECUTIVO = CONSECUTIVO + 1 WHERE FOLIO_CONCEPTO_ID = 475145`

// insertDoctoCC inserts a DOCTOS_CC enganche document with APLICADO='N'.
//
//nolint:gosec // SQL constant, not user input.
const insertDoctoCC = `INSERT INTO DOCTOS_CC
  (DOCTO_CC_ID, CONCEPTO_CC_ID, FOLIO, NATURALEZA_CONCEPTO,
   SUCURSAL_ID, FECHA, CLIENTE_ID, CLAVE_CLIENTE, COBRADOR_ID,
   TIPO_CAMBIO, DESCRIPCION,
   SISTEMA_ORIGEN, APLICADO, ESTATUS, ESTATUS_ANT,
   CONTABILIZADO_GYP, ES_CFD, TIENE_ANTICIPO, CFDI_CERTIFICADO, ENVIADO,
   INTEG_BA, CONTABILIZADO_BA)
VALUES (?, 24533, ?, 'R',
        ?, ?, ?, ?, ?,
        1, 'Enganche',
        'CC', 'N', 'N', 'N',
        'N', 'N', 'N', 'N', 'N',
        'N', 'N')`

// nullableCobrador traduce "no hay cobrador" a SQL NULL.
//
// El umbral es **estrictamente positivo**, no `>= 0` como en cliente_writer, y
// la diferencia importa: los ids de Microsip siempre son positivos, así que el
// único valor que `>= 0` deja pasar de más es el CERO — que es justamente el
// valor por defecto de un `int` en Go. Con `>= 0`, un llamador que olvide
// poblar el campo escribe COBRADOR_ID = 0, y eso no falla silenciosamente:
// revienta la FK COBRADOR_A_DOCTOS_CC y **tumba la venta entera**. Lo
// descubrió una prueba que no pasaba el campo.
//
// Con `> 0`, olvidarlo degrada a lo que había antes (enganche sin dueño) en
// vez de impedir la venta. El centinela -1 de las zonas sin cobrador
// (MAYOREO) sigue funcionando igual.
func nullableCobrador(cobradorID int) any {
	if cobradorID <= 0 {
		return nil
	}
	return cobradorID
}

// insertImportesDoctoCC inserts the IMPORTES_DOCTOS_CC link row.
//
//nolint:gosec // SQL constant, not user input.
const insertImportesDoctoCC = `INSERT INTO IMPORTES_DOCTOS_CC
  (IMPTE_DOCTO_CC_ID, DOCTO_CC_ID, FECHA,
   TIPO_IMPTE, DOCTO_CC_ACR_ID,
   IMPORTE, IMPUESTO,
   APLICADO, ESTATUS)
VALUES (?, ?, ?,
        'R', ?,
        ?, 0,
        'N', 'N')`

// updateDoctoCCAplicar flips the enganche document APLICADO N→S.
const updateDoctoCCAplicar = `UPDATE DOCTOS_CC SET APLICADO = 'S' WHERE DOCTO_CC_ID = ?`

// insertFormaCobroDocto links the enganche DOCTOS_CC document to its forma de
// cobro. DOCTOS_CC carries no FORMA_COBRO_ID column — the forma de cobro lives
// in FORMAS_COBRO_DOCTOS (NOM_TABLA_DOCTOS='DOCTOS_CC', DOCTO_ID=enganche).
// IMPORTE is 0 to mirror the production enganches (the amount lives on the
// IMPORTES_DOCTOS_CC link, not here).
//
//nolint:gosec // SQL constant, not user input.
const insertFormaCobroDocto = `INSERT INTO FORMAS_COBRO_DOCTOS
  (FORMA_COBRO_DOC_ID, NOM_TABLA_DOCTOS, DOCTO_ID,
   FORMA_COBRO_ID, CLAVE_SIS_FORMA_COB, IMPORTE)
VALUES (?, 'DOCTOS_CC', ?,
        ?, 'CC', 0)`

// ─── VentaWriter ──────────────────────────────────────────────────────────────

// VentaWriter implements outbound.MicrosipVentaWriter against the Microsip
// Firebird database.
type VentaWriter struct {
	pool *firebird.Pool
	// almacenDestinoVentas, when > 0, overrides the per-producto ALMACEN_ID
	// resolution so DOCTOS_PV writes against the inventario module's
	// reserved-stock pool (typically 11058). When 0, the writer keeps its
	// legacy behavior of using the first producto's AlmacenOrigen — the
	// expected default when the inventario module is not wired.
	almacenDestinoVentas int
	// tiempoCortoPlazoMeses is written to LIBRES_CARGOS_CC.TIEMPO_A_CORTO_PLAZOMESES.
	// Injected from config (MICROSIP_TIEMPO_CORTO_PLAZO_MESES, default 4).
	tiempoCortoPlazoMeses int
	// formaCobroEnganche is the FORMA_COBRO_ID linked to the enganche document
	// via FORMAS_COBRO_DOCTOS. Injected from config
	// (MICROSIP_FORMA_COBRO_ENGANCHE, default 157).
	formaCobroEnganche int
}

// NewVentaWriter builds a VentaWriter wired to the given Firebird pool.
func NewVentaWriter(pool *firebird.Pool) *VentaWriter {
	return &VentaWriter{pool: pool}
}

// WithAlmacenDestinoVentas configures the ALMACEN_ID that DOCTOS_PV / DOCTOS_PV_DET
// rows reference. Call this when the inventario module's automatic traspaso
// is wired so the stock has already moved to the configured destino almacén
// by the time Aplicar runs. Returns w for fluent wiring.
func (w *VentaWriter) WithAlmacenDestinoVentas(id int) *VentaWriter {
	w.almacenDestinoVentas = id
	return w
}

// WithTiempoCortoPlazoMeses configures the LIBRES_CARGOS_CC.TIEMPO_A_CORTO_PLAZOMESES
// value written for CREDITO ventas. Returns w for fluent wiring.
func (w *VentaWriter) WithTiempoCortoPlazoMeses(meses int) *VentaWriter {
	w.tiempoCortoPlazoMeses = meses
	return w
}

// WithFormaCobroEnganche configures the FORMA_COBRO_ID linked to the enganche
// document via FORMAS_COBRO_DOCTOS. Returns w for fluent wiring.
func (w *VentaWriter) WithFormaCobroEnganche(formaCobroID int) *VentaWriter {
	w.formaCobroEnganche = formaCobroID
	return w
}

// Compile-time check.
var _ outbound.MicrosipVentaWriter = (*VentaWriter)(nil)

// Aplicar materializes the venta into Microsip's DOCTOS_PV family within the
// caller's transaction. It runs phases 1-7 of the write recipe.
//
// Pricing assumptions:
//   - IVA 16% INCLUDED (IMPUESTO_INCLUIDO='S').
//   - CONTADO: unit price = Precios().Contado()
//   - CREDITO: unit price = Precios().Anual()
//
// ALMACEN_ID: first standalone producto's AlmacenOrigen, falling back to the
// first combo's AlmacenOrigen.
//
//nolint:funlen,cyclop // recipe has many phases; split into helpers below.
func (w *VentaWriter) Aplicar(ctx context.Context, in outbound.MicrosipVentaInput) (outbound.MicrosipVentaResult, error) {
	// Last line of defense before anything is read or written: no priced
	// line may go out at $0 (E-VEN-009).
	if err := validarPreciosDeLineas(in); err != nil {
		return outbound.MicrosipVentaResult{}, err
	}

	q := firebird.GetQuerier(ctx, w.pool.DB)
	v := in.Venta
	fechaVenta := v.FechaVenta()

	// ── Resolve CLAVE_CLIENTE ─────────────────────────────────────────────
	claveCliente, err := w.lookupClaveCliente(ctx, q, *v.ClienteID())
	if err != nil {
		return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: clave_cliente: %w", err)
	}

	// ── Resolve ALMACEN_ID ────────────────────────────────────────────────
	// When the inventario module is wired, the automatic traspaso has moved
	// the productos to almacenDestinoVentas — that is the almacén Microsip
	// must discharge from. Otherwise fall back to the legacy resolution that
	// picks the first producto's origen.
	var almacenID int
	if w.almacenDestinoVentas > 0 {
		almacenID = w.almacenDestinoVentas
	} else {
		almacenID, err = resolveAlmacenID(v)
		if err != nil {
			return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: almacen_id: %w", err)
		}
	}

	// ── Read folio BEFORE inserting (claim it; increment after flip) ──────
	serie, consecutivo, err := readFoliosCajas(ctx, q, in.CajaID)
	if err != nil {
		return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: folio: %w", err)
	}
	folio := buildFolio(serie, consecutivo)

	// ── Claim DOCTO_PV_ID from generator ─────────────────────────────────
	doctoPVID, err := nextID(ctx, q)
	if err != nil {
		return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: claim docto_pv_id: %w", err)
	}

	// ── Phase 1: INSERT DOCTOS_PV with APLICADO='N' ───────────────────────
	// Temp folio must fit CHAR(9). Use the low 8 digits of doctoPVID (same
	// pattern Microsip's GEN_FOLIO_TEMP procedure uses: "_" + 8 digits).
	tempFolio := fmt.Sprintf("_%08d", doctoPVID%100000000)
	wc := firebird.ToWallClock(fechaVenta)
	hora := firebird.ToWallClock(fechaVenta)
	if err := execInsertDoctoPV(ctx, q, doctoPVID, in, *v.ClienteID(), claveCliente, almacenID, tempFolio, wc, hora); err != nil {
		return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: insert doctos_pv: %w", err)
	}

	// ── Phase 2: INSERT DOCTOS_PV_DET (one per producto) ─────────────────
	totals, err := w.insertDetalles(ctx, q, in, doctoPVID)
	if err != nil {
		return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: insert detalles: %w", err)
	}

	// ── Phase 4: INSERT DOCTOS_PV_COBROS ─────────────────────────────────
	cobroID, err := nextID(ctx, q)
	if err != nil {
		return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: claim cobro_id: %w", err)
	}
	totalConIVA := totals.neto.Add(totals.impuestos)
	if err := execInsertCobros(ctx, q, cobroID, doctoPVID, in.FormaCobroID, totalConIVA); err != nil {
		return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: insert cobros: %w", err)
	}

	// ── Phase 5: INSERT LIBRES_VTA_PV ────────────────────────────────────
	if _, err := q.ExecContext(ctx, insertLibresVtaPV, doctoPVID); err != nil {
		return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: insert libres_vta_pv: %w", err)
	}

	// ── Phase 6: UPDATE DOCTOS_PV APLICADO='S' (triggers cascade) ────────
	if _, err := q.ExecContext(ctx, updateDoctoPVAplicar,
		folio,
		totals.neto.StringFixed(6),
		totals.impuestos.StringFixed(6),
		doctoPVID,
	); err != nil {
		return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: flip aplicado: %w", err)
	}

	// ── Phase 6b: UPDATE FOLIOS_CAJAS + 1 ────────────────────────────────
	if _, err := q.ExecContext(ctx, updateFoliosCajas, in.CajaID); err != nil {
		return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: update folios_cajas: %w", err)
	}

	// ── Phase 7: datos particulares + enganche (CREDITO only) ────────────
	if v.TipoVenta() == domain.TipoVentaCredito {
		if err := w.insertDatosCredito(ctx, q, in, v, doctoPVID, *v.ClienteID(), claveCliente, in.SucursalID, totalConIVA, fechaVenta); err != nil {
			return outbound.MicrosipVentaResult{}, fmt.Errorf("microsip aplicar: datos credito: %w", err)
		}
	}

	return outbound.MicrosipVentaResult{DoctoPVID: doctoPVID, Folio: folio}, nil
}

// ─── Phase helpers ────────────────────────────────────────────────────────────

type detalleTotals struct {
	neto      decimal.Decimal
	impuestos decimal.Decimal
}

// insertDetalles writes the DOCTOS_PV_DET lines for the venta and returns the
// aggregated IMPORTE_NETO / TOTAL_IMPUESTOS for the header UPDATE in phase 6.
//
// Three line kinds are emitted depending on in.JuegosPorCombo:
//
//   - Standalone productos (ComboID()==nil) → a priced ROL='N' line, exactly as
//     before.
//   - A combo present in JuegosPorCombo → a priced ROL='J' parent line for the
//     resolved juego ARTICULO_ID, followed by one ROL='C' component line per
//     recipe entry (precio 0, UNIDADES = combo.Cantidad() × receta.unidades),
//     each linked to the parent via SUB_MOVTOS_PV. The combo's child productos
//     are NOT emitted as priced lines — their value lives in the ROL='J' parent
//     and their stock discharges through the ROL='C' components.
//   - A combo absent from JuegosPorCombo (feature off → nil/empty map) → its
//     child productos fall through to the standalone ROL='N' path, preserving
//     the legacy flattened behavior.
//
// Only standalone ROL='N' and combo ROL='J' lines contribute to the header
// montos; ROL='C' lines carry no price. This mirrors domain.recomputarMontos.
func (w *VentaWriter) insertDetalles(
	ctx context.Context,
	q firebird.Querier,
	in outbound.MicrosipVentaInput,
	doctoPVID int,
) (detalleTotals, error) {
	v := in.Venta
	var totalNeto, totalImpuestos decimal.Decimal

	// Standalone productos and combo-children of combos NOT in JuegosPorCombo
	// both take the priced ROL='N' path.
	for _, p := range v.ProductosForRepo() {
		if comboID := p.ComboID(); comboID != nil {
			if _, mapped := in.JuegosPorCombo[*comboID]; mapped {
				continue // handled below as a ROL='J' + ROL='C' group
			}
		}
		lt, err := w.insertLineaPrecio(ctx, q, doctoPVID, p.ArticuloID(), unitPrice(v.TipoVenta(), p), p.Cantidad(), rolProductoNormal)
		if err != nil {
			return detalleTotals{}, err
		}
		totalNeto = totalNeto.Add(lt.neto)
		totalImpuestos = totalImpuestos.Add(lt.impuestos)
	}

	// Combo lines: one ROL='J' parent + the ROL='C' component cascade each.
	for _, c := range v.CombosForRepo() {
		juegoID, mapped := in.JuegosPorCombo[c.ID()]
		if !mapped {
			continue // feature off for this combo — children already flattened above
		}
		ct, err := w.insertComboJuego(ctx, q, v, doctoPVID, c, juegoID)
		if err != nil {
			return detalleTotals{}, err
		}
		totalNeto = totalNeto.Add(ct.neto)
		totalImpuestos = totalImpuestos.Add(ct.impuestos)
	}

	return detalleTotals{neto: totalNeto, impuestos: totalImpuestos}, nil
}

// rol values bound into insertDoctoPVDet.
const (
	rolProductoNormal = "N" // standalone producto / flattened combo child
	rolJuegoPadre     = "J" // combo parent (juego)
)

// insertLineaPrecio inserts one priced DOCTOS_PV_DET line (ROL='N' or ROL='J')
// and returns the line's neto and impuesto contributions for the header totals.
func (w *VentaWriter) insertLineaPrecio(
	ctx context.Context,
	q firebird.Querier,
	doctoPVID, articuloID int,
	precioConImpto, cantidad decimal.Decimal,
	rol string,
) (detalleTotals, error) {
	claveArticulo, err := w.lookupClaveArticulo(ctx, q, articuloID)
	if err != nil {
		return detalleTotals{}, fmt.Errorf("clave_articulo articulo_id=%d: %w", articuloID, err)
	}
	totals, _, err := w.execLineaPrecio(ctx, q, doctoPVID, articuloID, claveArticulo, precioConImpto, cantidad, rol)
	return totals, err
}

// execLineaPrecio computes the neto/impuesto split, claims a DOCTO_PV_DET_ID,
// inserts the priced line, and returns its totals plus the assigned id. The id
// is used by combo parents to link ROL='C' children via SUB_MOVTOS_PV.
func (w *VentaWriter) execLineaPrecio(
	ctx context.Context,
	q firebird.Querier,
	doctoPVID, articuloID int,
	claveArticulo any,
	precioConImpto, cantidad decimal.Decimal,
	rol string,
) (detalleTotals, int, error) {
	ivaPct, err := w.lookupIVAPct(ctx, q, articuloID)
	if err != nil {
		return detalleTotals{}, 0, fmt.Errorf("iva_pct articulo_id=%d: %w", articuloID, err)
	}
	// neto = precio_con_impto / (1 + pctje/100). pctje=0 → neto = precio.
	divisor := decimal.NewFromInt(1).Add(ivaPct.Div(hundred))
	precioNeto := precioConImpto.Div(divisor).Round(6)
	impuestoPorUnidad := precioConImpto.Sub(precioNeto)

	detID, err := nextID(ctx, q)
	if err != nil {
		return detalleTotals{}, 0, fmt.Errorf("claim det_id: %w", err)
	}
	if _, err := q.ExecContext(ctx, insertDoctoPVDet,
		detID, doctoPVID,
		articuloID, claveArticulo,
		cantidad.StringFixed(6),
		precioNeto.StringFixed(6),
		precioConImpto.StringFixed(6),
		rol,
	); err != nil {
		return detalleTotals{}, 0, fmt.Errorf("insert det articulo_id=%d rol=%s: %w", articuloID, rol, firebird.MapError(err))
	}
	return detalleTotals{neto: precioNeto.Mul(cantidad), impuestos: impuestoPorUnidad.Mul(cantidad)}, detID, nil
}

// insertComboJuego inserts the ROL='J' parent line for a combo and, replicating
// Microsip's ALTA_COMPONENTES_PV capture step, one ROL='C' component line per
// recipe entry (precio 0, UNIDADES = combo.Cantidad() × receta.unidades) linked
// to the parent via SUB_MOVTOS_PV. Returns the parent line's neto + impuesto
// contributions; the ROL='C' lines contribute nothing to the header montos.
func (w *VentaWriter) insertComboJuego(
	ctx context.Context,
	q firebird.Querier,
	v *domain.Venta,
	doctoPVID int,
	c *domain.Combo,
	juegoID int,
) (detalleTotals, error) {
	// Parent ROL='J' line: priced for the tipo de venta, against the juego.
	// A juego (kit) carries a CLAVE_ARTICULO only when one was assigned at
	// creation — it is optional by schema (see docs/microsip-crear-kit-paso-a-paso.md).
	// DOCTOS_PV_DET.CLAVE_ARTICULO is nullable, so a clave-less juego writes NULL
	// rather than failing the way a standalone producto (which always has a
	// clave) would.
	claveJuego, err := w.lookupClaveArticuloOpt(ctx, q, juegoID)
	if err != nil {
		return detalleTotals{}, fmt.Errorf("clave_articulo juego_id=%d: %w", juegoID, err)
	}
	totals, parentDetID, err := w.execLineaPrecio(ctx, q, doctoPVID, juegoID, claveJuego, comboUnitPrice(v.TipoVenta(), c), c.Cantidad(), rolJuegoPadre)
	if err != nil {
		return detalleTotals{}, err
	}

	// Component ROL='C' lines from the combo's recipe.
	receta, err := v.RecetaDeCombo(c.ID())
	if err != nil {
		return detalleTotals{}, fmt.Errorf("receta combo_id=%s: %w", c.ID(), err)
	}
	for _, comp := range receta.Componentes() {
		unidades := c.Cantidad().Mul(comp.Unidades())
		if err := w.insertComponente(ctx, q, doctoPVID, parentDetID, comp.ArticuloID(), unidades); err != nil {
			return detalleTotals{}, err
		}
	}
	return totals, nil
}

// insertComponente inserts one ROL='C' component line and its SUB_MOVTOS_PV
// link to the parent juego line. Precio is 0 (defaulted by the SQL constant).
func (w *VentaWriter) insertComponente(
	ctx context.Context,
	q firebird.Querier,
	doctoPVID, parentDetID, componenteID int,
	unidades decimal.Decimal,
) error {
	claveComponente, err := w.lookupClaveArticulo(ctx, q, componenteID)
	if err != nil {
		return fmt.Errorf("clave_articulo componente_id=%d: %w", componenteID, err)
	}
	childDetID, err := nextID(ctx, q)
	if err != nil {
		return fmt.Errorf("claim componente det_id: %w", err)
	}
	if _, err := q.ExecContext(ctx, insertDoctoPVDetComponente,
		childDetID, doctoPVID,
		claveComponente, componenteID,
		unidades.StringFixed(6),
	); err != nil {
		return fmt.Errorf("insert det componente_id=%d rol=C: %w", componenteID, firebird.MapError(err))
	}
	if _, err := q.ExecContext(ctx, insertSubMovtoPV, parentDetID, childDetID); err != nil {
		return fmt.Errorf("insert sub_movtos_pv padre=%d hijo=%d: %w", parentDetID, childDetID, firebird.MapError(err))
	}
	return nil
}

// ─── What LIBRES_CARGOS_CC can actually hold ────────────────────────────────
//
// Every value insertDatosCredito binds goes into a legacy Microsip column
// whose real ceiling is NOT the one the DDL suggests, and Firebird rejects the
// whole statement rather than truncating. Since phase 7 runs after phase 6 has
// already flipped APLICADO='S' and fired the trigger cascade, one over-long
// value takes the entire aplicar down with a driver error that names neither
// the column nor the value.
//
// Census of the eight columns the INSERT writes, measured against the catalog:
//
//	DOCTO_CC_ID                INTEGER            — an id, not user input
//	FORMA_DE_PAGO              INTEGER            — resolved id
//	PARCIALIDAD                SMALLINT           — 32,767   ← guarded
//	CREDITO_EN_MESES           INTEGER            — resolved id
//	TIEMPO_A_CORTO_PLAZOMESES  SMALLINT           — 32,767, fed by a config
//	                                                constant (w.tiempoCortoPlazoMeses),
//	                                                not by capture: low risk, unguarded
//	MONTO_A_CORTO_PLAZO        INTEGER            — 2,147,483,647: unreachable
//	                                                selling furniture, unguarded
//	VENDEDOR_1/2/3             INTEGER            — resolved ids
//	NUMERO_DE_VENDEDORES       INTEGER            — resolved id
//	ENGANCHE                   NUMERIC(6,-2)/LONG — 21,474,836.47, unguarded
//	PRECIO_DE_CONTADO          NUMERIC(17,-2)/INT64 — unreachable, unguarded
//	AVAL_O_RESPONSABLE         VARCHAR(50) NONE   — 50 bytes  ← guarded
//	OBSERVACIONES              VARCHAR(99) NONE   — 99 bytes  ← guarded
//
// The three guarded ones are the three fed straight from what a person typed.
//
// maxParcialidadMicrosip is the largest parcialidad LIBRES_CARGOS_CC can hold.
//
// The column is declared NUMERIC(4,0), but Firebird stores it in a SMALLINT and
// enforces the STORAGE range, not the declared precision — so the ceiling is
// 32,767, not 9,999. The declared precision misleads in BOTH directions: in the
// same row MONTO_A_CORTO_PLAZO is declared NUMERIC(5,0) and already holds
// 127,000, which is why this number was measured against the catalog instead of
// read off the DDL.
//
// And it is close. The largest parcialidad on record is 31,950, with five rows
// already above 30,000. One price increase and the INSERT starts failing.
const maxParcialidadMicrosip = 32767

// checkParcialidadFits rejects a parcialidad the column cannot hold, BEFORE the
// INSERT is attempted.
//
// It lives here, in the Microsip adapter, and not in the domain: the ceiling is
// a property of a legacy Microsip column, and the ventas aggregate has no
// business knowing that LIBRES_CARGOS_CC exists. Letting the INSERT fail instead
// is what makes this worth guarding — the rejection takes the whole aplicar down
// (the venta never lands in Microsip) with a driver error that names neither the
// column nor the value, and the operator reads it on the failed-intent screen
// with nothing to act on.
//
// The message therefore carries both numbers: what was sent and what fits.
func checkParcialidadFits(parcialidad decimal.Decimal) error {
	if parcialidad.LessThanOrEqual(decimal.NewFromInt(maxParcialidadMicrosip)) {
		return nil
	}
	return apperror.NewValidation(
		"parcialidad_exceeds_microsip_max",
		fmt.Sprintf(
			"la parcialidad de %s excede el máximo de %d que microsip puede guardar; "+
				"baje la parcialidad o alargue el plazo",
			parcialidad.StringFixed(2), maxParcialidadMicrosip,
		),
	)
}

// maxNotaMicrosip and maxAvalMicrosip are the widths of the two text columns
// of LIBRES_CARGOS_CC, in BYTES.
//
// Bytes, not runes, and this is the trap: both columns are CHARACTER SET NONE
// (RDB$CHARACTER_SET_ID = 0) and the writer binds the Go string with no
// EncodeWin1252 in between, so what travels is UTF-8 and an accent costs two
// bytes. A 60-character nota of accented text is 120 bytes and does not fit.
//
// The domain allows far more than either — maxNotaLength is 500 and
// maxAvalLength is 200, and the DTO publishes maxLength:"500" — and nothing in
// between truncates. The margin is not theoretical: the development database
// already holds a CREDITO venta in borrador whose nota is 230 characters.
const (
	maxNotaMicrosip = 99
	maxAvalMicrosip = 50
)

// marcaDeCorte cierra un texto truncado para que quien lo lea en Microsip sepa
// que hay más. Un byte, para no gastar el presupuesto que ya escasea.
const marcaDeCorte = "\u2026" // …

// recortarACaben devuelve s recortado para que quepa en tope BYTES, cerrado con
// la marca de corte cuando hubo que cortar.
//
// CORTA EN FRONTERA DE CARÁCTER, y ésa es la razón de que exista en vez de un
// s[:max]. Las dos columnas son CHARACTER SET NONE y lo que viaja es UTF-8, así
// que cortar por byte parte una "ó" a la mitad y manda bytes que no son UTF-8
// válido. Ese es exactamente el defecto que en cobranza produce
// "-303 Malformed string" y deja la fila sin motivo: no lo reintroduzcamos aquí.
//
// El texto completo NO se pierde: vive en MSP_VENTAS.NOTA, que admite 500
// caracteres. Lo de LIBRES_CARGOS_CC es la copia que Microsip enseña en su
// pantalla, y para eso 99 bytes con marca de corte sirven; bloquear una venta
// de $27,000 por un comentario que sobra no.
func recortarACaben(s string, tope int) string {
	if len(s) <= tope {
		return s
	}
	presupuesto := tope - len(marcaDeCorte)
	if presupuesto <= 0 {
		// La marca no cabe: se devuelve el prefijo válido más largo, sin ella.
		return recortarEnFrontera(s, tope)
	}
	return recortarEnFrontera(s, presupuesto) + marcaDeCorte
}

// recortarEnFrontera devuelve el prefijo de s de a lo más tope bytes que termina
// en un carácter completo.
func recortarEnFrontera(s string, tope int) string {
	if len(s) <= tope {
		return s
	}
	corte := tope
	// utf8.RuneStart identifica el primer byte de un carácter; se retrocede
	// hasta uno, y desde ahí el prefijo es válido.
	for corte > 0 && !utf8.RuneStart(s[corte]) {
		corte--
	}
	return s[:corte]
}

// observacionesParaMicrosip devuelve lo que se bindea a OBSERVACIONES: la nota
// recortada, o nil cuando no hay nota.
//
// Existe como función aparte del sitio del bind para que el recorte sea
// comprobable. Medido: quitando el recorte del bind, ninguna prueba se ponía
// roja — las de recortarACaben lo ejercen en aislamiento y no dicen nada sobre
// si el escritor lo usa.
func observacionesParaMicrosip(nota *string) any {
	if nota == nil {
		return nil
	}
	return recortarACaben(*nota, maxNotaMicrosip)
}

// checkNotaFits rejects a nota that OBSERVACIONES cannot hold.
//
// SIGUE EXISTIENDO AUNQUE EL ESCRITOR YA TRUNCA, y no es redundante: es la red
// por si el truncado deja de aplicarse en algún camino. Lo que cambió es quién
// la llama — ValidarCabe ya no la usa para la nota, porque rechazar una venta
// entera por un comentario que sobra es desproporcionado.
func checkNotaFits(nota string) error {
	if len(nota) <= maxNotaMicrosip {
		return nil
	}
	return apperror.NewValidation(
		"nota_exceeds_microsip_max",
		fmt.Sprintf(
			"la nota ocupa %d bytes y microsip sólo guarda %d; acórtela "+
				"(cada acento cuenta doble)",
			len(nota), maxNotaMicrosip,
		),
	)
}

// checkAvalFits rejects an aval that AVAL_O_RESPONSABLE cannot hold.
func checkAvalFits(aval string) error {
	if len(aval) <= maxAvalMicrosip {
		return nil
	}
	return apperror.NewValidation(
		"aval_exceeds_microsip_max",
		fmt.Sprintf(
			"el aval ocupa %d bytes y microsip sólo guarda %d; acórtelo "+
				"(cada acento cuenta doble)",
			len(aval), maxAvalMicrosip,
		),
	)
}

// ValidarCabe rejects a venta whose captured values do not fit the Microsip
// columns this writer binds them into.
//
// It is a separate port method, and not a check inside Aplicar, because of
// WHERE the failure would otherwise land. Aplicar's phase 6 flips APLICADO='S'
// and fires Microsip's trigger cascade; phase 7 — the LIBRES_CARGOS_CC insert —
// comes after. And before Aplicar is even called, AplicarVenta may have
// auto-created the cliente in Microsip. A rejection at INSERT time therefore
// arrives once several generators have been burned that the rollback does not
// give back, and it arrives as a driver error naming neither the column nor the
// value. Running the same checks up front costs nothing and fails cleanly.
//
// Only CREDITO ventas reach LIBRES_CARGOS_CC, so a CONTADO venta has nothing to
// check here.
func (w *VentaWriter) ValidarCabe(v *domain.Venta) error {
	if v.TipoVenta() != domain.TipoVentaCredito {
		return nil
	}
	if plan := v.PlanCredito(); plan != nil {
		if err := checkParcialidadFits(plan.Parcialidad()); err != nil {
			return err
		}
	}
	// La nota NO se valida aquí: se trunca al escribir. Ver recortarACaben.
	if aval := v.Cliente().Aval(); aval != nil {
		if err := checkAvalFits(aval.Value()); err != nil {
			return err
		}
	}
	return nil
}

// insertDatosCredito handles Phase 7 (LIBRES_CARGOS_CC + optional enganche).
//
//nolint:funlen // multi-step credit-only block; kept together for traceability.
func (w *VentaWriter) insertDatosCredito(
	ctx context.Context,
	q firebird.Querier,
	in outbound.MicrosipVentaInput,
	v *domain.Venta,
	doctoPVID int,
	clienteID int,
	claveCliente string,
	sucursalID int,
	totalConIVA decimal.Decimal,
	fechaVenta time.Time,
) error {
	// 7a — retrieve the cargo generated by the cascade.
	cargoCCID, err := readCargoCCID(ctx, q, doctoPVID)
	if err != nil {
		return fmt.Errorf("read cargo_cc_id: %w", err)
	}

	plan := v.PlanCredito()
	// 7b — INSERT LIBRES_CARGOS_CC.
	var aval any
	if v.Cliente().Aval() != nil {
		aval = v.Cliente().Aval().Value()
	}
	obs := observacionesParaMicrosip(v.Nota())

	// The width checks for parcialidad, nota and aval do NOT run here. By this
	// point phase 6 has already fired the cascade, so a rejection would burn
	// generators the rollback does not give back — see ValidarCabe, which the
	// application command calls before any write happens.
	if _, err := q.ExecContext(ctx, insertLibresCargosCC,
		cargoCCID,
		*in.FormaDePagoID, plan.Parcialidad().StringFixed(2), *in.CreditoEnMesesID,
		w.tiempoCortoPlazoMeses, v.Montos().CortoPlazo().StringFixed(2),
		in.VendedorListaIDs[0], in.VendedorListaIDs[1], in.VendedorListaIDs[2],
		in.NumeroDeVendedoresID,
		plan.Enganche().StringFixed(2),
		v.Montos().Contado().StringFixed(2),
		aval,
		obs,
	); err != nil {
		return fmt.Errorf("insert libres_cargos_cc: %w", firebird.MapError(err))
	}

	// 7c — enganche document (only when enganche > 0).
	if plan.Enganche().Sign() > 0 {
		if err := w.insertEnganche(ctx, q, cargoCCID, clienteID, claveCliente, sucursalID,
			in.CobradorID, plan.Enganche(), fechaVenta); err != nil {
			return fmt.Errorf("insert enganche: %w", err)
		}
	}

	_ = totalConIVA // consumed above for totals; kept for traceability.
	return nil
}

// insertEnganche executes Phase 7c: folio claim → INSERT DOCTOS_CC(enganche)
// → INSERT IMPORTES_DOCTOS_CC → UPDATE APLICADO='S' → UPDATE FOLIOS_CONCEPTOS.
func (w *VentaWriter) insertEnganche(
	ctx context.Context,
	q firebird.Querier,
	cargoCCID int,
	clienteID int,
	claveCliente string,
	sucursalID int,
	cobradorID int,
	enganche decimal.Decimal,
	fechaVenta time.Time,
) error {
	// Claim folio from FOLIOS_CONCEPTOS.
	var serie string
	var consecutivo int
	err := q.QueryRowContext(ctx, selectFoliosConceptos).Scan(&serie, &consecutivo)
	if errors.Is(err, sql.ErrNoRows) {
		return errFoliosConceptosMissing
	}
	if err != nil {
		return firebird.MapError(err)
	}
	engancheFolio := buildFolioConceptos(consecutivo)

	// Claim DOCTO_CC_ID for enganche.
	engancheDoctoID, err := nextID(ctx, q)
	if err != nil {
		return fmt.Errorf("claim enganche docto_cc_id: %w", err)
	}

	// Claim IMPTE_DOCTO_CC_ID.
	impteID, err := nextID(ctx, q)
	if err != nil {
		return fmt.Errorf("claim impte_docto_cc_id: %w", err)
	}

	wc := firebird.ToWallClock(fechaVenta)

	// INSERT DOCTOS_CC (enganche, APLICADO='N').
	if _, err := q.ExecContext(ctx, insertDoctoCC,
		engancheDoctoID, engancheFolio,
		sucursalID, wc, clienteID, claveCliente, nullableCobrador(cobradorID),
	); err != nil {
		return fmt.Errorf("insert doctos_cc enganche: %w", firebird.MapError(err))
	}

	// INSERT FORMAS_COBRO_DOCTOS (forma de cobro del enganche). Sin esta fila
	// el enganche queda sin forma de cobro en Microsip.
	formaCobroDocID, err := nextID(ctx, q)
	if err != nil {
		return fmt.Errorf("claim forma_cobro_doc_id: %w", err)
	}
	if _, err := q.ExecContext(ctx, insertFormaCobroDocto,
		formaCobroDocID, engancheDoctoID, w.formaCobroEnganche,
	); err != nil {
		return fmt.Errorf("insert formas_cobro_doctos: %w", firebird.MapError(err))
	}

	// INSERT IMPORTES_DOCTOS_CC (liga enganche → cargo).
	if _, err := q.ExecContext(ctx, insertImportesDoctoCC,
		impteID, engancheDoctoID, wc,
		cargoCCID,
		enganche.StringFixed(2),
	); err != nil {
		return fmt.Errorf("insert importes_doctos_cc: %w", firebird.MapError(err))
	}

	// UPDATE DOCTOS_CC APLICADO='S' (triggers AFECTA_SALDOS_CC).
	if _, err := q.ExecContext(ctx, updateDoctoCCAplicar, engancheDoctoID); err != nil {
		return fmt.Errorf("flip enganche aplicado: %w", firebird.MapError(err))
	}

	// UPDATE FOLIOS_CONCEPTOS + 1.
	if _, err := q.ExecContext(ctx, updateFoliosConceptos); err != nil {
		return fmt.Errorf("update folios_conceptos: %w", firebird.MapError(err))
	}

	return nil
}

// ─── Small lookup helpers ─────────────────────────────────────────────────────

// lookupClaveCliente queries CLAVES_CLIENTES for the first CLAVE_CLIENTE of
// the given CLIENTE_ID.
func (w *VentaWriter) lookupClaveCliente(ctx context.Context, q firebird.Querier, clienteID int) (string, error) {
	var clave string
	err := q.QueryRowContext(ctx, selectClavesCliente, clienteID).Scan(&clave)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errClaveClienteNotFound.WithField("cliente_id", clienteID)
	}
	if err != nil {
		return "", firebird.MapError(err)
	}
	return clave, nil
}

// lookupClaveArticulo queries CLAVES_ARTICULOS for the first CLAVE_ARTICULO.
func (w *VentaWriter) lookupClaveArticulo(ctx context.Context, q firebird.Querier, articuloID int) (string, error) {
	var clave string
	err := q.QueryRowContext(ctx, selectClavesArticulo, articuloID).Scan(&clave)
	if errors.Is(err, sql.ErrNoRows) {
		return "", errClaveArticuloNotFound.WithField("articulo_id", articuloID)
	}
	if err != nil {
		return "", firebird.MapError(err)
	}
	return clave, nil
}

// lookupClaveArticuloOpt is like lookupClaveArticulo but returns an invalid
// sql.NullString (→ NULL on bind) when no clave exists, instead of erroring.
// Used for juego (ROL='J') lines because a kit's CLAVE_ARTICULO is optional.
func (w *VentaWriter) lookupClaveArticuloOpt(ctx context.Context, q firebird.Querier, articuloID int) (sql.NullString, error) {
	var clave string
	err := q.QueryRowContext(ctx, selectClavesArticulo, articuloID).Scan(&clave)
	if errors.Is(err, sql.ErrNoRows) {
		return sql.NullString{}, nil
	}
	if err != nil {
		return sql.NullString{}, firebird.MapError(err)
	}
	return sql.NullString{String: clave, Valid: true}, nil
}

// lookupIVAPct returns the article's own IVA percentage (e.g. 16 or 0) from its
// Microsip tax configuration. An article with no configured tax row is treated
// as 0% (tax-exempt) rather than an error — many articles legitimately carry
// TASA 0%. The value is a percentage, not a fraction (16 means 16%).
func (w *VentaWriter) lookupIVAPct(ctx context.Context, q firebird.Querier, articuloID int) (decimal.Decimal, error) {
	var raw any
	err := q.QueryRowContext(ctx, selectArticuloIVAPct, articuloID).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return decimal.Zero, nil
	}
	if err != nil {
		return decimal.Zero, firebird.MapError(err)
	}
	// PCTJE_IMPUESTO is NUMERIC(_,6); the driver hands back an int64/[]byte that
	// must go through ScanDecimal rather than a direct decimal.Decimal scan.
	pct, err := firebird.ScanDecimal(raw, pctjeImpuestoScale)
	if err != nil {
		return decimal.Zero, err
	}
	return pct, nil
}

// ─── Pure helpers ─────────────────────────────────────────────────────────────

// nextID claims the next value from the shared Microsip generator.
func nextID(ctx context.Context, q firebird.Querier) (int, error) {
	var id int
	if err := q.QueryRowContext(ctx, selectNextID).Scan(&id); err != nil {
		return 0, fmt.Errorf("GEN_ID(ID_DOCTOS): %w", firebird.MapError(err))
	}
	return id, nil
}

// readFoliosCajas reads the current SERIE + CONSECUTIVO for a caja's venta
// folio sequence without yet incrementing it.
//
//nolint:nonamedreturns // multi-arity tuple is clearer when named for doc purposes.
func readFoliosCajas(ctx context.Context, q firebird.Querier, cajaID int) (serie string, consecutivo int, err error) {
	row := q.QueryRowContext(ctx, selectFoliosCajas, cajaID)
	if scanErr := row.Scan(&serie, &consecutivo); scanErr != nil {
		if errors.Is(scanErr, sql.ErrNoRows) {
			return "", 0, errFoliosCajasMissing.WithField("caja_id", cajaID)
		}
		return "", 0, firebird.MapError(scanErr)
	}
	return serie, consecutivo, nil
}

// folioMaxLen is the width of Microsip's DOCTOS_PV.FOLIO column (CHAR(9)).
const folioMaxLen = 9

// buildFolio constructs the FOLIO string to fit DOCTOS_PV.FOLIO CHAR(9):
// SERIE + the consecutivo zero-padded to (9 - len(serie)) digits, so the
// total is always 9 — matching Microsip's own folio scheme.
// e.g. "Y"+2262 → "Y00002262", "AI"+2412 → "AI0002412", "ABC"+1 → "ABC000001".
//
// Series wider than the column (≥9 chars) are not expected for ventas; the
// padding floors at 1 digit to avoid a negative width.
func buildFolio(serie string, consecutivo int) string {
	serie = strings.TrimSpace(serie)
	width := folioMaxLen - len(serie)
	if width < 1 {
		width = 1
	}
	return fmt.Sprintf("%s%0*d", serie, width, consecutivo)
}

// buildFolioConceptos constructs the enganche folio: LPAD(CONSECUTIVO, 9, '0').
func buildFolioConceptos(consecutivo int) string {
	return fmt.Sprintf("%09d", consecutivo)
}

// resolveAlmacenID picks the ALMACEN_ID for the DOCTOS_PV header.
// Priority: first standalone producto's AlmacenOrigen, then first combo's.
func resolveAlmacenID(v *domain.Venta) (int, error) {
	// First check standalone productos.
	for _, p := range v.ProductosForRepo() {
		if p.ComboID() == nil && p.AlmacenOrigen() != nil {
			return *p.AlmacenOrigen(), nil
		}
	}
	// Fall back to first combo.
	for _, c := range v.CombosForRepo() {
		return c.AlmacenOrigen(), nil
	}
	return 0, errAlmacenIDMissing
}

// validarPreciosDeLineas walks the exact set of priced lines insertDetalles
// will write — standalone productos and the combo children of combos NOT in
// JuegosPorCombo as ROL='N', mapped combos as ROL='J' — and rejects the
// application if any of them would carry price 0 at the venta's tier (anual
// in CREDITO, contado in CONTADO). The domain rules (E-VEN-007/E-VEN-008)
// only see loose lines and combos; with MICROSIP_VENTA_JUEGOS_ENABLED=false a
// combo child is flattened to ROL='N' with its OWN price and the combo price
// is never written, so a child at 0 would ship for free (E-VEN-009).
func validarPreciosDeLineas(in outbound.MicrosipVentaInput) error {
	v := in.Venta
	tipo := v.TipoVenta()
	for _, p := range v.ProductosForRepo() {
		if comboID := p.ComboID(); comboID != nil {
			if _, mapped := in.JuegosPorCombo[*comboID]; mapped {
				continue // written as ROL='C' at price 0 by design
			}
		}
		if !unitPrice(tipo, p).IsPositive() {
			return domain.ErrLineaPrecioCeroAlAplicar.
				WithField("articulo", p.Articulo()).
				WithField("articulo_id", p.ArticuloID()).
				WithField("rol", rolProductoNormal)
		}
	}
	for _, c := range v.CombosForRepo() {
		if _, mapped := in.JuegosPorCombo[c.ID()]; !mapped {
			continue // flattened: its children were checked above
		}
		if !comboUnitPrice(tipo, c).IsPositive() {
			return domain.ErrLineaPrecioCeroAlAplicar.
				WithField("combo", c.Nombre()).
				WithField("rol", rolJuegoPadre)
		}
	}
	return nil
}

// unitPrice returns the per-product unit price (con IVA) based on tipo_venta.
func unitPrice(tipo domain.TipoVenta, p *domain.Producto) decimal.Decimal {
	if tipo == domain.TipoVentaContado {
		return p.Precios().Contado()
	}
	// CREDITO → use the annual (financed) price tier.
	return p.Precios().Anual()
}

// comboUnitPrice returns the per-combo unit price (con IVA) for the ROL='J'
// parent line based on tipo_venta, mirroring unitPrice for standalone productos.
func comboUnitPrice(tipo domain.TipoVenta, c *domain.Combo) decimal.Decimal {
	if tipo == domain.TipoVentaContado {
		return c.Precios().Contado()
	}
	return c.Precios().Anual()
}

// readCargoCCID reads the DOCTO_CC_ID of the cargo document generated by the
// cascade after flipping APLICADO N→S.
func readCargoCCID(ctx context.Context, q firebird.Querier, doctoPVID int) (int, error) {
	var id int
	err := q.QueryRowContext(ctx, selectCargoCCID, doctoPVID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errCargoCCIDNotFound.WithField("docto_pv_id", doctoPVID)
	}
	if err != nil {
		return 0, firebird.MapError(err)
	}
	return id, nil
}

// execInsertDoctoPV executes the DOCTOS_PV header INSERT.
func execInsertDoctoPV(
	ctx context.Context,
	q firebird.Querier,
	doctoPVID int,
	in outbound.MicrosipVentaInput,
	clienteID int,
	claveCliente string,
	almacenID int,
	tempFolio string,
	fecha, hora interface{},
) error {
	_, err := q.ExecContext(ctx, insertDoctoPV,
		doctoPVID, in.CajaID, in.SucursalID, tempFolio,
		fecha, hora,
		in.CajeroID,
		clienteID, claveCliente,
		almacenID,
	)
	if err != nil {
		return firebird.MapError(err)
	}
	return nil
}

// execInsertCobros executes the DOCTOS_PV_COBROS INSERT.
func execInsertCobros(
	ctx context.Context,
	q firebird.Querier,
	cobroID, doctoPVID, formaCobroID int,
	total decimal.Decimal,
) error {
	_, err := q.ExecContext(ctx, insertDoctoPVCobros,
		cobroID, doctoPVID,
		formaCobroID,
		total.StringFixed(2),
		total.StringFixed(2),
	)
	if err != nil {
		return firebird.MapError(err)
	}
	return nil
}
