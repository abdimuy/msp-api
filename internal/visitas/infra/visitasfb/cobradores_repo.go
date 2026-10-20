//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb

import (
	"context"
	"strings"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// Compile-time assertion: Repo reads the cobradores catalog.
var _ outbound.CobradoresRepo = (*Repo)(nil)

// nombresCobradoresSQL reads Microsip's cobradores catalog. READ ONLY.
// COBRADORES.NOMBRE is CHARACTER SET ISO8859_1: Firebird transliterates it to
// UTF-8 on the wire, so it is scanned as a plain string (fbcharset registry).
const nombresCobradoresSQL = `SELECT COBRADOR_ID, NOMBRE FROM COBRADORES WHERE COBRADOR_ID IN (`

// NombresDeCobradores implements outbound.CobradoresRepo: the name of each
// id found in COBRADORES (E-VIS-101, who attended a tarea). Batches of
// maxIDsAgendaPorTanda ids per IN.
func (r *Repo) NombresDeCobradores(ctx context.Context, ids []int) (map[int]string, error) {
	out := make(map[int]string, len(ids))
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		return enTandasAgenda(ids, func(marcadores string, args []any) error {
			rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx, nombresCobradoresSQL+marcadores+`)`, args...)
			if err != nil {
				return firebird.MapError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var id int
				var nombre string
				if err := rows.Scan(&id, &nombre); err != nil {
					return firebird.MapError(err)
				}
				out[id] = strings.TrimSpace(nombre)
			}
			return firebird.MapError(rows.Err())
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
