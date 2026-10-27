//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb

import (
	"context"
	"database/sql"
	"strings"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// maxIDsPorLote acota cada IN (...) de las lecturas por lote (E-VIS-050). El
// HTTP ya limita by-ids a 100 ids (maxIDsPorRequest); el tope aquí hace que el
// repositorio sea correcto por sí mismo con cualquier llamador.
const maxIDsPorLote = 100

// enLotes llama fn con tandas de hasta maxIDsPorLote ids, como texto. Quita
// antes los repetidos: un IN (...) devuelve cada fila una vez dentro de SU
// tanda, pero un id repetido en dos tandas volvería dos veces (medido en
// TestE2E_FindByIDsYListImagenesDeVisitas_EnTandas_EVIS050: 252 de 250).
func enLotes(ids []uuid.UUID, fn func(placeholders string, args []any) error) error {
	vistos := make(map[uuid.UUID]struct{}, len(ids))
	unicos := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if _, ya := vistos[id]; !ya {
			vistos[id] = struct{}{}
			unicos = append(unicos, id)
		}
	}
	ids = unicos
	for inicio := 0; inicio < len(ids); inicio += maxIDsPorLote {
		tanda := ids[inicio:min(inicio+maxIDsPorLote, len(ids))]
		args := make([]any, len(tanda))
		for i, id := range tanda {
			args[i] = id.String()
		}
		if err := fn(strings.TrimSuffix(strings.Repeat("?,", len(tanda)), ","), args); err != nil {
			return err
		}
	}
	return nil
}

// FindByIDs implementa outbound.VisitasRepo: las mismas columnas y la misma
// hidratación que FindByID (scanVisitaRaw), para muchas filas a la vez.
func (r *Repo) FindByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Visita, error) {
	out := []*domain.Visita{}
	if len(ids) == 0 {
		return out, nil
	}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		return enLotes(ids, func(placeholders string, args []any) error {
			rows, err := q.QueryContext(ctx, "SELECT "+selectVisitaCols+" FROM MSP_VISITAS WHERE ID IN ("+placeholders+")", args...)
			if err != nil {
				return firebird.MapError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var raw scanVisitaRaw
				if err := rows.Scan(raw.targets()...); err != nil {
					return firebird.MapError(err)
				}
				v, err := raw.hydrate()
				if err != nil {
					return err
				}
				out = append(out, v)
			}
			return firebird.MapError(rows.Err())
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// conVisitaID antepone VISITA_ID a los destinos de scanVisitaImagen, para
// reutilizar su escaneo tal cual.
type conVisitaID struct {
	rows      *sql.Rows
	visitaRaw *string
}

// Scan lee VISITA_ID y luego los destinos de scanVisitaImagen.
func (c conVisitaID) Scan(dest ...any) error {
	return c.rows.Scan(append([]any{c.visitaRaw}, dest...)...)
}

// ListImagenesDeVisitas implementa outbound.VisitasImagenesRepo.
func (r *Repo) ListImagenesDeVisitas(ctx context.Context, visitaIDs []uuid.UUID) (map[uuid.UUID][]*domain.Imagen, error) {
	out := map[uuid.UUID][]*domain.Imagen{}
	if len(visitaIDs) == 0 {
		return out, nil
	}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		return enLotes(visitaIDs, func(placeholders string, args []any) error {
			rows, err := q.QueryContext(ctx, "SELECT VISITA_ID, "+selectVisitaImagenCols+
				" FROM MSP_VISITAS_IMAGENES WHERE VISITA_ID IN ("+placeholders+") ORDER BY VISITA_ID, CREATED_AT ASC, ID ASC", args...)
			if err != nil {
				return firebird.MapError(err)
			}
			defer func() { _ = rows.Close() }()
			for rows.Next() {
				var visitaRaw string
				img, err := scanVisitaImagen(conVisitaID{rows: rows, visitaRaw: &visitaRaw})
				if err != nil {
					return firebird.MapError(err)
				}
				vid, err := uuid.Parse(strings.TrimSpace(visitaRaw))
				if err != nil {
					return apperror.NewInternal("visita_imagen_id_invalido", "id inválido en MSP_VISITAS_IMAGENES").WithError(err)
				}
				out[vid] = append(out[vid], img)
			}
			return firebird.MapError(rows.Err())
		})
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
