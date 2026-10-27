//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb

import (
	"context"
	"database/sql"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// # The server agenda's reads (P2 Tarea 11, spec §5.5, E-VIS-069)
//
// READ ONLY. The agenda derives each venta's compromiso on the server with
// domain.DerivarCompromisos over three inputs, and this file reads them:
//
//   - visitas: the zona's download, with whereBajada — the same WHERE as
//     sync, digest, ids and by-ids, the mark read BEFORE the transaction
//     begins (E-VIS-061). The server derives over exactly what the phone can
//     download, so both derivations can agree (I5);
//   - cuentas: the zona's ventas (MSP_SALDOS_VENTAS) of the clientes and
//     ventas those visitas name;
//   - pagos: applied payments and the app's pending captures of those ventas.
//
// The money tables are only SELECTed (TestSinEscriturasDeDinero_EVIS056) and
// every enrichment is a LEFT JOIN (TestPredicado_SinInnerJoin). The payment
// reads are a deliberate copy of internal/desempeno/infra/desempenofb/
// actividades_repo.go — not an import (CLAUDE.md §2) — reduced to what the
// derivation needs: venta, instant or civil day, rejected or not.

// Compile-time assertion: Repo satisfies the agenda port.
var _ outbound.AgendaRepo = (*Repo)(nil)

// maxIDsAgendaPorTanda bounds each IN (...) of the agenda (plan P2 Tarea 11:
// "en tandas de ≤ 500 ventas por IN"). Firebird's own limit is 1,500 per list.
const maxIDsAgendaPorTanda = 500

// conceptosPagoAgenda are the payment concepts the phone receives
// (pagoConceptoFilter of cobranza: 87327 Cobranza en ruta, 27969
// Condonaciones — COBRANZA-SYNC.md §7.1-7.2), written here on purpose and not
// imported. A condonation closes a compromiso (spec §5.3.1).
const conceptosPagoAgenda = `87327, 27969`

// margenDesdePagos widens desde for payments by one day: a payment can only
// close a compromiso of a visita with FECHA ≥ desde, and the derivation
// compares the exact instant or civil day; the margin only keeps a payment
// whose cache FECHA lands a little before its real day from being dropped by
// the coarse SQL filter.
const margenDesdePagos = 24 * time.Hour

const visitasDeAgendaBaseSQL = `SELECT ` + selectVisitaZonaCols + ` FROM MSP_VISITAS v WHERE `

// VisitasDeAgenda returns every visita of the zona's download for desde,
// ordered by ID: the set the four channels deliver under one safe mark.
func (r *Repo) VisitasDeAgenda(ctx context.Context, zonaID int, desde time.Time) ([]outbound.VisitaBajada, error) {
	marca := r.marcaBajada() // E-VIS-061: ANTES del BEGIN
	q := visitasDeAgendaBaseSQL + whereBajada("v") + ` ORDER BY v.ID`
	return r.leerFilasBajada(ctx, q, argsBajada(zonaID, desde, marca))
}

// enTandasAgenda calls fn with the distinct ids, in batches of at most
// maxIDsAgendaPorTanda, each with its "?,?,…" placeholder list.
func enTandasAgenda(ids []int, fn func(marcadores string, args []any) error) error {
	unicos := make([]int, 0, len(ids))
	vistos := make(map[int]struct{}, len(ids))
	for _, id := range ids {
		if _, ya := vistos[id]; !ya {
			vistos[id] = struct{}{}
			unicos = append(unicos, id)
		}
	}
	for inicio := 0; inicio < len(unicos); inicio += maxIDsAgendaPorTanda {
		tanda := unicos[inicio:min(inicio+maxIDsAgendaPorTanda, len(unicos))]
		args := make([]any, 0, len(tanda))
		for _, id := range tanda {
			args = append(args, id)
		}
		if err := fn(strings.TrimSuffix(strings.Repeat("?,", len(tanda)), ","), args); err != nil {
			return err
		}
	}
	return nil
}

// cuentasAgendaSQL: the ventas, with or without saldo ("no solo con saldo",
// plan P2 Tarea 11: a promise kept by the payment that settled the venta must
// still derive as cumplida), not cancelled (the phone deletes a cancelled
// venta when its tombstone arrives). The zona is filtered in Go, from the
// selected ZONA_CLIENTE_ID: the zona's equality condition is written only in
// predicado.go (TestPredicado_LoUsanLosTresCanales), and the set read here is
// already small — the ventas of the clientes that have visitas.
const cuentasAgendaSQL = `SELECT s.DOCTO_CC_ID, s.CLIENTE_ID, s.ZONA_CLIENTE_ID
FROM MSP_SALDOS_VENTAS s
WHERE s.CARGO_CANCELADO <> 'S' AND s.`

// CuentasDeAgenda implements outbound.AgendaRepo. Ordered by VentaID.
func (r *Repo) CuentasDeAgenda(ctx context.Context, zonaID int, clientes, ventas []int) ([]domain.CuentaCompromiso, error) {
	porVenta := map[int]domain.CuentaCompromiso{}
	leer := func(ctx context.Context, columna string, ids []int) error {
		return enTandasAgenda(ids, func(marcadores string, args []any) error {
			rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx,
				cuentasAgendaSQL+columna+` IN (`+marcadores+`)`, args...)
			if err != nil {
				return firebird.MapError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var venta, cliente int
				var zona sql.NullInt64
				if err := rows.Scan(&venta, &cliente, &zona); err != nil {
					return firebird.MapError(err)
				}
				if zona.Valid && int(zona.Int64) == zonaID {
					porVenta[venta] = domain.CuentaCompromiso{VentaID: venta, ClienteID: cliente}
				}
			}
			return firebird.MapError(rows.Err())
		})
	}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		if err := leer(ctx, "CLIENTE_ID", clientes); err != nil {
			return err
		}
		return leer(ctx, "DOCTO_CC_ID", ventas)
	})
	if err != nil {
		return nil, err
	}
	out := make([]domain.CuentaCompromiso, 0, len(porVenta))
	for _, c := range porVenta {
		out = append(out, c)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].VentaID < out[j].VentaID })
	return out, nil
}

// pagosAplicadosAgendaSQL: payments and condonations in Microsip, with
// Microsip over the cache (COALESCE(i.*, dc.*, p.*), the rule of the pagos
// sync). The instant is the capture's FECHA in MSP_PAGOS_RECIBIDOS when the
// app captured it — the real hour of the payment lives only there
// (COBRANZA-SYNC.md §7.5) — linked as actividades_repo.go links it (by
// IMPTE_DOCTO_CC_ID, else by DOCTO_CC_ID with IMPTE_DOCTO_CC_ID null; MIN(ID)
// so there is no fan-out). Without a capture there is no hour: the civil day
// of DOCTOS_CC.FECHA (DA-7). Filtered by cargo on IDX_MSP_PAGOS_CARGO.
//
// The last three columns only say WHO attended a tarea (P3 Tarea 5,
// E-VIS-101) and were added without touching the FROM or the WHERE: the id
// is IMPTE_DOCTO_CC_ID, the same id the pagos sync gives the phone, and the
// cobrador is the capture's, else the Microsip document's.
const pagosAplicadosAgendaSQL = `SELECT
  COALESCE(i.DOCTO_CC_ACR_ID, p.DOCTO_CC_ACR_ID),
  COALESCE(dc.FECHA, CAST(p.FECHA AS DATE)),
  pr.FECHA,
  p.IMPTE_DOCTO_CC_ID,
  pr.COBRADOR_ID,
  dc.COBRADOR_ID
FROM MSP_PAGOS_VENTAS p
LEFT JOIN IMPORTES_DOCTOS_CC i ON i.IMPTE_DOCTO_CC_ID = p.IMPTE_DOCTO_CC_ID
LEFT JOIN DOCTOS_CC dc ON dc.DOCTO_CC_ID = p.DOCTO_CC_ID
LEFT JOIN MSP_PAGOS_RECIBIDOS pr ON pr.ID = COALESCE(
  (SELECT MIN(pr2.ID) FROM MSP_PAGOS_RECIBIDOS pr2 WHERE pr2.IMPTE_DOCTO_CC_ID = p.IMPTE_DOCTO_CC_ID),
  (SELECT MIN(pr3.ID) FROM MSP_PAGOS_RECIBIDOS pr3
    WHERE pr3.DOCTO_CC_ID = p.DOCTO_CC_ID AND pr3.IMPTE_DOCTO_CC_ID IS NULL))
WHERE p.FECHA >= ?
  AND COALESCE(i.CANCELADO, p.CANCELADO) = 'N'
  AND COALESCE(dc.CONCEPTO_CC_ID, p.CONCEPTO_CC_ID) IN (` + conceptosPagoAgenda + `)
  AND p.DOCTO_CC_ACR_ID IN (`

// pagosPendientesAgendaSQL: the app's captures not yet in Microsip (ESTADO
// 'P'). Rejected = INTENTOS > 0, the server's side of DA-8 (the phone uses
// DOCTO_CC_ID = -1; E-COB-032 still has to measure that both agree). A
// pending capture whose abono is already applied also comes out above; the
// derivation only asks whether SOME payment closes, so the duplicate changes
// nothing and the NOT EXISTS of actividades_repo.go is not needed here.
// pr.ID (CHARACTER SET NONE, ASCII UUID; scanned plain as
// actividades_repo.go does) and pr.COBRADOR_ID say who attended a tarea
// (E-VIS-101); added as columns only.
const pagosPendientesAgendaSQL = `SELECT pr.CARGO_DOCTO_CC_ID, pr.FECHA, COALESCE(pr.INTENTOS, 0),
  pr.ID, pr.COBRADOR_ID
FROM MSP_PAGOS_RECIBIDOS pr
WHERE pr.ESTADO = 'P'
  AND pr.FECHA >= ?
  AND pr.CARGO_DOCTO_CC_ID IN (`

// PagosDeVentas implements outbound.AgendaRepo.
func (r *Repo) PagosDeVentas(ctx context.Context, ventas []int, desde time.Time) ([]domain.PagoCompromiso, error) {
	loc := firebird.BusinessTZ()
	desdeSQL := firebird.ToWallClock(desde.Add(-margenDesdePagos))
	out := []domain.PagoCompromiso{}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		return enTandasAgenda(ventas, func(marcadores string, args []any) error {
			args = append([]any{desdeSQL}, args...)
			aplicados, err := r.leerPagosAplicados(ctx, pagosAplicadosAgendaSQL+marcadores+`)`, args, loc)
			if err != nil {
				return err
			}
			out = append(out, aplicados...)
			pendientes, err := r.leerPagosPendientes(ctx, pagosPendientesAgendaSQL+marcadores+`)`, args, loc)
			if err != nil {
				return err
			}
			out = append(out, pendientes...)
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (r *Repo) leerPagosAplicados(ctx context.Context, q string, args []any, loc *time.Location) ([]domain.PagoCompromiso, error) {
	rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.PagoCompromiso
	for rows.Next() {
		var venta, impte int
		var dia, capturado any
		var cobradorPR, cobradorDC sql.NullInt64
		if err := rows.Scan(&venta, &dia, &capturado, &impte, &cobradorPR, &cobradorDC); err != nil {
			return nil, firebird.MapError(err)
		}
		p, err := pagoAplicadoDeFila(venta, dia, capturado, loc)
		if err != nil {
			return nil, err
		}
		p.ID = strconv.Itoa(impte)
		p.CobradorID = primerCobrador(cobradorPR, cobradorDC)
		out = append(out, p)
	}
	return out, firebird.MapError(rows.Err())
}

// pagoAplicadoDeFila is the server's reading of an applied payment (DA-7):
// with a MSP_PAGOS_RECIBIDOS row (capturado != nil) it has an instant; without
// one it is an office payment with only its civil day. The phone cannot see
// MSP_PAGOS_RECIBIDOS and reads the same fact from the sync wire format; the
// shared cases in testdata/fecha-pago-sync tie both readings (E-APP-112).
func pagoAplicadoDeFila(venta int, dia, capturado any, loc *time.Location) (domain.PagoCompromiso, error) {
	p := domain.PagoCompromiso{VentaID: venta}
	if capturado != nil {
		instante, err := firebird.ScanUTCTime(capturado)
		if err != nil {
			return domain.PagoCompromiso{}, err
		}
		p.Instante = &instante
		p.Fecha = domain.FechaCivilDe(instante, loc)
		return p, nil
	}
	d, err := firebird.ScanUTCTime(dia)
	if err != nil {
		return domain.PagoCompromiso{}, err
	}
	p.Fecha = domain.FechaCivilDe(d, loc)
	return p, nil
}

func (r *Repo) leerPagosPendientes(ctx context.Context, q string, args []any, loc *time.Location) ([]domain.PagoCompromiso, error) {
	rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx, q, args...)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.PagoCompromiso
	for rows.Next() {
		var venta, intentos int
		var fecha any
		var id sql.NullString
		var cobrador sql.NullInt64
		if err := rows.Scan(&venta, &fecha, &intentos, &id, &cobrador); err != nil {
			return nil, firebird.MapError(err)
		}
		instante, err := firebird.ScanUTCTime(fecha)
		if err != nil {
			return nil, err
		}
		out = append(out, domain.PagoCompromiso{
			ID:         strings.TrimSpace(id.String),
			CobradorID: primerCobrador(cobrador),
			VentaID:    venta,
			Instante:   &instante,
			Fecha:      domain.FechaCivilDe(instante, loc),
			Rechazado:  intentos > 0,
		})
	}
	return out, firebird.MapError(rows.Err())
}

// primerCobrador is the first valid, positive cobrador id, or nil.
func primerCobrador(ids ...sql.NullInt64) *int {
	for _, c := range ids {
		if c.Valid && c.Int64 > 0 {
			v := int(c.Int64)
			return &v
		}
	}
	return nil
}
