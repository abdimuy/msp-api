//nolint:misspell // vocabulario español por convención del proyecto.
package desempenofb

import (
	"context"
	"database/sql"
	"sort"
	"strings"
	"time"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/desempeno/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

var _ outbound.MovimientosRepo = (*ActividadesRepo)(nil)

// tandaMovimientos es cuántas claves lleva un IN: Firebird acepta 1,500
// elementos por lista; 500 deja margen.
const tandaMovimientos = 500

// MovimientosRecientes implementa outbound.MovimientosRepo (D19, E-INF-020,
// E-INF-023).
//
// Traer todas las filas de 92 días para quedarse con la última de cada usuario
// costó 1.5 s en dev (57 mil filas de 39 cobradores, MEDIDO, E-INF-023; la
// sentencia en sí cuesta 0.1–0.3 s: el resto es acarreo). Por eso cada fuente
// se lee en dos pasos: (1) MAX(FECHA) por clave, que devuelve una fila por
// clave; (2) las filas que tienen exactamente esa fecha. Sin tablas derivadas
// (firebirdsql v0.9.19 no enlaza ? dentro de ellas, ver arriba) y con las
// listas IN armadas con un ? por elemento, en tandas.
//
// Las claves siguen la regla de domain.RegistradaPor: una captura con
// FIREBASE_UID sólo cuenta para ese uid; una sin uid, para su COBRADOR_ID; las
// visitas, por COBRADOR_ID. El desempate de una fecha repetida (ID mayor) y el
// orden descendente se hacen en Go, no dependen del plan.
func (r *ActividadesRepo) MovimientosRecientes(
	ctx context.Context, c outbound.ConsultaMovimientos,
) ([]domain.Actividad, error) {
	var out []domain.Actividad
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		desde, hasta := firebird.ToWallClock(c.Desde), firebird.ToWallClock(c.Hasta)
		vistos := map[string]bool{}
		for _, f := range []fuenteMovimientos{
			fuentePagosPorCobrador(), fuentePagosPorUID(), fuenteVisitas(),
		} {
			var claves []any
			if f.porUID {
				claves = aAny(c.UIDs)
			} else {
				claves = aAny(c.CobradorIDs)
			}
			for _, tanda := range tandas(claves) {
				acts, err := f.leer(ctx, q, desde, hasta, tanda)
				if err != nil {
					return err
				}
				for _, a := range acts {
					if !vistos[a.ID] {
						vistos[a.ID] = true
						out = append(out, a)
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Hora.Equal(out[j].Hora) {
			return out[i].Hora.After(out[j].Hora)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

// fuenteMovimientos describe una fuente: de qué columna sale la clave, qué
// filtro extra lleva y cómo se convierte una fila en actividad.
type fuenteMovimientos struct {
	porUID  bool
	tabla   string // FROM … (con sus JOIN)
	fecha   string // columna de la fecha
	clave   string // columna de la clave
	extra   string // condición adicional (vacía o "AND …")
	columns string // columnas del paso 2
	scan    func(*sql.Rows) (domain.Actividad, error)
	// claveDe lee la clave de una actividad leída (para descartar las filas
	// que coinciden en fecha con la última de OTRA clave).
	claveDe func(domain.Actividad) any
}

const sinUID = `AND (u.FIREBASE_UID IS NULL OR u.FIREBASE_UID = '')`

func fuentePagosPorCobrador() fuenteMovimientos {
	return fuenteMovimientos{
		tabla: `MSP_PAGOS_RECIBIDOS pr LEFT JOIN MSP_USUARIOS u ON u.ID = pr.CREATED_BY`,
		fecha: `pr.FECHA`, clave: `pr.COBRADOR_ID`, extra: sinUID,
		columns: `pr.ID, pr.IMPTE_DOCTO_CC_ID, pr.FORMA_COBRO_ID, pr.CONCEPTO_CC_ID, pr.FECHA, pr.COBRADOR_ID, u.FIREBASE_UID`,
		scan:    scanMovimientoPago,
		claveDe: func(a domain.Actividad) any { return a.RegistradoPor.CobradorID },
	}
}

func fuentePagosPorUID() fuenteMovimientos {
	return fuenteMovimientos{
		porUID: true,
		tabla:  `MSP_PAGOS_RECIBIDOS pr JOIN MSP_USUARIOS u ON u.ID = pr.CREATED_BY`,
		fecha:  `pr.FECHA`, clave: `u.FIREBASE_UID`,
		columns: `pr.ID, pr.IMPTE_DOCTO_CC_ID, pr.FORMA_COBRO_ID, pr.CONCEPTO_CC_ID, pr.FECHA, pr.COBRADOR_ID, u.FIREBASE_UID`,
		scan:    scanMovimientoPago,
		claveDe: func(a domain.Actividad) any { return a.RegistradoPor.UsuarioUID },
	}
}

func fuenteVisitas() fuenteMovimientos {
	return fuenteMovimientos{
		tabla: `MSP_VISITAS v`, fecha: `v.FECHA`, clave: `v.COBRADOR_ID`,
		columns: `v.ID, v.FECHA, v.COBRADOR_ID`,
		scan:    scanMovimientoVisita,
		claveDe: func(a domain.Actividad) any { return a.RegistradoPor.CobradorID },
	}
}

// leer corre los dos pasos para una tanda de claves.
func (f fuenteMovimientos) leer(
	ctx context.Context, q firebird.Querier, desde, hasta time.Time, claves []any,
) ([]domain.Actividad, error) {
	rango := f.fecha + ` >= ? AND ` + f.fecha + ` <= ? AND ` + f.clave + ` IN (` + marcas(len(claves)) + `) ` + f.extra
	args := append([]any{desde, hasta}, claves...)

	// Paso 1: la fecha más reciente de cada clave (una fila por clave).
	maximas, fechas, err := f.maximas(ctx, q, rango, args)
	if err != nil {
		return nil, err
	}
	if len(maximas) == 0 {
		return nil, nil
	}

	// Paso 2: las filas con esas fechas exactas; se descartan las que
	// coinciden en fecha con la última de otra clave.
	var out []domain.Actividad
	for _, tanda := range tandas(fechas) {
		args2 := append(append([]any{desde, hasta}, claves...), tanda...)
		sentencia := `SELECT ` + f.columns + ` FROM ` + f.tabla + ` WHERE ` + rango +
			` AND ` + f.fecha + ` IN (` + marcas(len(tanda)) + `)`
		acts, err := leerMovimientos(ctx, q, sentencia, args2, f.scan)
		if err != nil {
			return nil, err
		}
		for _, a := range acts {
			if m, ok := maximas[normalizarClave(f.claveDe(a))]; ok && m.Equal(a.Hora) {
				out = append(out, a)
			}
		}
	}
	return out, nil
}

// maximas es el paso 1: MAX(fecha) por clave y las fechas distintas, listas
// para enlazar como parámetros.
func (f fuenteMovimientos) maximas(
	ctx context.Context, q firebird.Querier, rango string, args []any,
) (map[any]time.Time, []any, error) {
	rows, err := q.QueryContext(ctx,
		`SELECT `+f.clave+`, MAX(`+f.fecha+`) FROM `+f.tabla+` WHERE `+rango+` GROUP BY `+f.clave, args...)
	if err != nil {
		return nil, nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()
	maximas := map[any]time.Time{}
	var fechas []any
	vistas := map[time.Time]bool{}
	for rows.Next() {
		var clave, raw any
		if err := rows.Scan(&clave, &raw); err != nil {
			return nil, nil, firebird.MapError(err)
		}
		t, err := firebird.ScanUTCTime(raw)
		if err != nil {
			return nil, nil, err
		}
		maximas[normalizarClave(clave)] = t
		if !vistas[t] {
			vistas[t] = true
			fechas = append(fechas, firebird.ToWallClock(t))
		}
	}
	if err := rows.Err(); err != nil {
		return nil, nil, firebird.MapError(err)
	}
	return maximas, fechas, nil
}

// normalizarClave unifica los tipos con que el driver entrega la clave
// (INTEGER → int/int64/int32, VARCHAR → string con relleno).
func normalizarClave(k any) any {
	switch v := k.(type) {
	case int:
		return int64(v)
	case int32:
		return int64(v)
	case int64:
		return v
	case string:
		return strings.TrimSpace(v)
	case []byte:
		return strings.TrimSpace(string(v))
	}
	return k
}

func aAny[T any](xs []T) []any {
	out := make([]any, len(xs))
	for i, x := range xs {
		out[i] = x
	}
	return out
}

func tandas(xs []any) [][]any {
	var out [][]any
	for len(xs) > 0 {
		n := min(tandaMovimientos, len(xs))
		out, xs = append(out, xs[:n]), xs[n:]
	}
	return out
}

func marcas(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }

func leerMovimientos(ctx context.Context, q firebird.Querier, query string, args []any,
	scan func(*sql.Rows) (domain.Actividad, error),
) ([]domain.Actividad, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()
	var out []domain.Actividad
	for rows.Next() {
		a, err := scan(rows)
		if err != nil {
			return nil, firebird.MapError(err)
		}
		out = append(out, a)
	}
	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}
	return out, nil
}

func scanMovimientoPago(rows *sql.Rows) (domain.Actividad, error) {
	var (
		id                               string
		impte, forma, concepto, cobrador sql.NullInt64
		fechaRaw                         any
		uid                              sql.NullString
	)
	if err := rows.Scan(&id, &impte, &forma, &concepto, &fechaRaw, &cobrador, &uid); err != nil {
		return domain.Actividad{}, err
	}
	hora, err := firebird.ScanUTCTime(fechaRaw)
	if err != nil {
		return domain.Actividad{}, err
	}
	actID := domain.IDPagoPendiente(strings.TrimSpace(id))
	if impte.Valid {
		actID = domain.IDPagoAplicado(int(impte.Int64))
	}
	return domain.Actividad{
		ID: actID, Tipo: domain.ClasificarTipoPago(int(forma.Int64), int(concepto.Int64)), Hora: hora,
		RegistradoPor: domain.RegistradoPor{
			UsuarioUID: strings.TrimSpace(uid.String), CobradorID: int(cobrador.Int64), Origen: domain.OrigenApp,
		},
	}, nil
}

func scanMovimientoVisita(rows *sql.Rows) (domain.Actividad, error) {
	var (
		id       string
		fechaRaw any
		cobrador int
	)
	if err := rows.Scan(&id, &fechaRaw, &cobrador); err != nil {
		return domain.Actividad{}, err
	}
	hora, err := firebird.ScanUTCTime(fechaRaw)
	if err != nil {
		return domain.Actividad{}, err
	}
	return domain.Actividad{
		ID: domain.IDVisita(strings.TrimSpace(id)), Tipo: domain.TipoVisita, Hora: hora,
		RegistradoPor: domain.RegistradoPor{CobradorID: cobrador, Origen: domain.OrigenApp},
	}, nil
}
