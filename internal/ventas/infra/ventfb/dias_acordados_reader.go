//nolint:misspell // Spanish vocabulary by project convention.
package ventfb

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/ventas"
)

// diasAcordadosChunk acota los `?` por consulta. Firebird admite hasta 1,500
// elementos en un IN; se queda muy por debajo.
const diasAcordadosChunk = 500

// DiasAcordadosReader implementa ventas.DiasAcordadosReader sobre MSP_VENTAS.
// Solo lectura.
type DiasAcordadosReader struct {
	pool *firebird.Pool
}

// NewDiasAcordadosReader arma el lector sobre el pool.
func NewDiasAcordadosReader(pool *firebird.Pool) *DiasAcordadosReader {
	return &DiasAcordadosReader{pool: pool}
}

var _ ventas.DiasAcordadosReader = (*DiasAcordadosReader)(nil)

// DiasAcordadosPorDoctoPV ver ventas.DiasAcordadosReader.
//
// El enlace es MSP_VENTAS.MICROSIP_DOCTO_PV_ID = DOCTO_PV_ID del cargo:
// venta.MarcarAplicada guarda ahí el DOCTO_PV que creó la materialización, y
// el recompute de MSP_SALDOS_VENTAS saca DOCTO_PV_ID del mismo puente
// DOCTOS_ENTRE_SIS (PV→CC) que el writer usa para hallar el cargo.
func (r *DiasAcordadosReader) DiasAcordadosPorDoctoPV(
	ctx context.Context, doctoPVIDs []int,
) (map[int]ventas.DiaCobranzaAcordado, error) {
	out := make(map[int]ventas.DiaCobranzaAcordado)
	unicos := dedupInts(doctoPVIDs)
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		for start := 0; start < len(unicos); start += diasAcordadosChunk {
			end := min(start+diasAcordadosChunk, len(unicos))
			if err := leerDiasAcordados(ctx, q, unicos[start:end], out); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func leerDiasAcordados(ctx context.Context, q firebird.Querier, ids []int, out map[int]ventas.DiaCobranzaAcordado) error {
	ph := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		ph[i] = "?"
		args[i] = id
	}
	// Ventas CANCELADAS fuera (CANCELED_AT IS NULL). NO se filtra por día
	// acordado en SQL: si hay más de una fila por DOCTO_PV_ID se elige la de
	// UPDATED_AT más reciente (desempate por ID) entre TODAS, y solo después se
	// descarta la que no trae día; así la elección no depende de qué fila
	// tiene día.
	rows, err := q.QueryContext(ctx, `
SELECT MICROSIP_DOCTO_PV_ID, DIA_COBRANZA_SEMANA, DIA_COBRANZA_MES, UPDATED_AT, ID
FROM MSP_VENTAS
WHERE MICROSIP_DOCTO_PV_ID IN (`+strings.Join(ph, ",")+`)
  AND CANCELED_AT IS NULL`, args...)
	if err != nil {
		return firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()
	elegidas := make(map[int]candidatoDia)
	for rows.Next() {
		var (
			pvID       int
			semana     sql.NullString
			mes        sql.NullInt64
			updatedRaw any
			id         string
		)
		if err := rows.Scan(&pvID, &semana, &mes, &updatedRaw, &id); err != nil {
			return firebird.MapError(err)
		}
		updated, err := firebird.ScanUTCTime(updatedRaw)
		if err != nil {
			return err
		}
		c := candidatoDia{id: id, updatedAt: updated, dia: ventas.DiaCobranzaAcordado{Semana: strings.TrimSpace(semana.String)}}
		if mes.Valid {
			m := int(mes.Int64)
			c.dia.Mes = &m
		}
		if prev, ok := elegidas[pvID]; !ok || c.masRecienteQue(prev) {
			elegidas[pvID] = c
		}
	}
	if err := rows.Err(); err != nil {
		return firebird.MapError(err)
	}
	for pv, c := range elegidas {
		if c.dia.Semana != "" || c.dia.Mes != nil {
			out[pv] = c.dia
		}
	}
	return nil
}

// candidatoDia es una fila de MSP_VENTAS candidata para un DOCTO_PV_ID.
type candidatoDia struct {
	id        string
	updatedAt time.Time
	dia       ventas.DiaCobranzaAcordado
}

// masRecienteQue decide de forma determinista: UPDATED_AT mayor; si empatan,
// el ID mayor.
func (c candidatoDia) masRecienteQue(o candidatoDia) bool {
	if !c.updatedAt.Equal(o.updatedAt) {
		return c.updatedAt.After(o.updatedAt)
	}
	return c.id > o.id
}

func dedupInts(in []int) []int {
	seen := make(map[int]struct{}, len(in))
	out := make([]int, 0, len(in))
	for _, v := range in {
		if _, ok := seen[v]; ok {
			continue
		}
		seen[v] = struct{}{}
		out = append(out, v)
	}
	return out
}

// MasReciente (exportada para probarla sin base de datos) dice si la fila A
// (UPDATED_AT, ID) es más reciente que la B: UPDATED_AT mayor; si empatan, el
// ID mayor.
func MasReciente(updA time.Time, idA string, updB time.Time, idB string) bool {
	return candidatoDia{id: idA, updatedAt: updA}.masRecienteQue(candidatoDia{id: idB, updatedAt: updB})
}
