package garfb

import (
	"context"
	"database/sql"
	"strings"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/pagination"
)

var _ outbound.BandejaRepo = (*BandejaRepo)(nil)

const (
	defaultBandejaLimit = 20
	maxBandejaLimit     = 100
)

func normalizarLimite(limite int) int {
	if limite <= 0 {
		return defaultBandejaLimit
	}

	if limite > maxBandejaLimit {
		return maxBandejaLimit
	}

	return limite
}

func decodificarCursor(raw string) (pagination.Cursor, error) {
	cursor, err := pagination.DecodeCursor(raw)
	if err != nil {
		return pagination.Cursor{}, apperror.NewValidation(
			"warranty_cursor_invalid",
			"el cursor de garantías no es válido",
		).WithError(err)
	}

	if raw != "" &&
		(cursor.Schema != 1 || cursor.ID == nil || cursor.UpdatedAt.IsZero()) {
		return pagination.Cursor{}, apperror.NewValidation(
			"warranty_cursor_invalid",
			"el cursor de garantías no es válido",
		)
	}

	// UpdatedAt guarda CREATED_AT porque la bandeja pagina por CREATED_AT e ID.
	return cursor, nil
}

// busquedaSQL is the q filter. UNICODE_CI_AI makes CONTAINING ignore case and
// accents (CONTAINING alone ignores case only); measured in dev, Firebird
// 4.0.2, 2026-12-10. The parameter is cast to a UTF8 text wider than the
// search cap, so its type does not come from the column: FOLIO is ASCII and
// 12 characters long, and a longer or accented q bound to that type would
// fail instead of matching nothing. A substring search cannot use an index;
// its cost was measured over the whole table (see the module contract).
const busquedaSQL = `(
	CAST(g.FOLIO AS VARCHAR(12) CHARACTER SET UTF8) COLLATE UNICODE_CI_AI CONTAINING CAST(? AS VARCHAR(80) CHARACTER SET UTF8)
	OR g.CLIENTE_NOMBRE COLLATE UNICODE_CI_AI CONTAINING CAST(? AS VARCHAR(80) CHARACTER SET UTF8)
	OR EXISTS (
		SELECT 1
		FROM MSP_GA_ARTICULO aq
		WHERE aq.GARANTIA_ID = g.ID
		  AND aq.DESCRIPCION COLLATE UNICODE_CI_AI CONTAINING CAST(? AS VARCHAR(80) CHARACTER SET UTF8)
	)
)`

// BandejaRepo implements the read side of the warranty list.
type BandejaRepo struct {
	pool            *firebird.Pool
	decorateQuerier func(firebird.Querier) firebird.Querier
}

// NewBandejaRepo creates a BandejaRepo backed by Firebird.
func NewBandejaRepo(pool *firebird.Pool) *BandejaRepo {
	return &BandejaRepo{
		pool: pool,
	}
}

func buildBandejaWhere(f outbound.ListarGarantiasFiltros) (string, []any) {
	var clauses []string
	var args []any

	if f.Estado != nil {
		clauses = append(clauses, "g.ESTADO = ?")
		args = append(args, string(*f.Estado))
	}

	if f.Origen != nil {
		clauses = append(clauses, "g.ORIGEN = ?")
		args = append(args, string(*f.Origen))
	}

	if f.ClienteID != nil {
		clauses = append(clauses, "g.CLIENTE_ID = ?")
		args = append(args, *f.ClienteID)
	}

	clauses, args = filtrosDeBusquedaEIDs(f, clauses, args)

	if f.AbiertoPor != nil {
		clauses = append(clauses, "g.ABIERTO_POR = ?")
		args = append(args, *f.AbiertoPor)
	}

	if f.Etapa != nil || f.Ubicacion != nil {
		articleClauses := []string{"a.GARANTIA_ID = g.ID"}

		if f.Etapa != nil {
			articleClauses = append(articleClauses, "a.ETAPA = ?")
			args = append(args, string(*f.Etapa))
		}

		if f.Ubicacion != nil {
			articleClauses = append(articleClauses, "a.UBICACION = ?")
			args = append(args, string(*f.Ubicacion))
		}

		clauses = append(
			clauses,
			`EXISTS (
	SELECT 1
	FROM MSP_GA_ARTICULO a
	WHERE `+strings.Join(articleClauses, `
	  AND `)+`
)`,
		)
	}

	if f.Desde != nil {
		clauses = append(clauses, "g.CREATED_AT >= ?")
		args = append(args, firebird.ToWallClock(*f.Desde))
	}

	if f.Hasta != nil {
		clauses = append(clauses, "g.CREATED_AT < ?")
		args = append(args, firebird.ToWallClock(*f.Hasta))
	}

	return strings.Join(clauses, " AND "), args
}

func buildBandejaQuery(
	f outbound.ListarGarantiasFiltros,
	p outbound.Paginacion,
) (string, []any, int, error) {
	limite := normalizarLimite(p.Limite)

	cursor, err := decodificarCursor(p.Cursor)
	if err != nil {
		return "", nil, 0, err
	}

	where, args := buildBandejaWhere(f)

	if p.Cursor != "" {
		cursorWhere := `(g.CREATED_AT < ? OR (g.CREATED_AT = ? AND g.ID < ?))`

		if where == "" {
			where = cursorWhere
		} else {
			where += " AND " + cursorWhere
		}

		createdAt := firebird.ToWallClock(cursor.UpdatedAt)

		args = append(
			args,
			createdAt,
			createdAt,
			cursor.ID.String(),
		)
	}

	query := listarGarantiasBaseSQL

	if where != "" {
		query += "\nWHERE " + where
	}

	query += "\nORDER BY g.CREATED_AT DESC, g.ID DESC"
	query += "\nROWS ?"

	// Se pide una fila extra para saber si existe otra página.
	args = append(args, limite+1)

	return query, args, limite, nil
}

// Listar devuelve una página de garantías aplicando filtros y paginación.
func (r *BandejaRepo) Listar(
	ctx context.Context,
	f outbound.ListarGarantiasFiltros,
	p outbound.Paginacion,
) (outbound.Pagina[*domain.Garantia], error) {
	query, args, limite, err := buildBandejaQuery(f, p)
	if err != nil {
		return outbound.Pagina[*domain.Garantia]{}, err
	}

	var pagina outbound.Pagina[*domain.Garantia]

	err = firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		if r.decorateQuerier != nil {
			q = r.decorateQuerier(q)
		}

		pagina, err = listarBandejaEnTx(
			ctx,
			q,
			query,
			args,
			limite,
		)

		return err
	})
	if err != nil {
		return outbound.Pagina[*domain.Garantia]{}, err
	}

	return pagina, nil
}

func listarBandejaEnTx(
	ctx context.Context,
	q firebird.Querier,
	query string,
	args []any,
	limite int,
) (outbound.Pagina[*domain.Garantia], error) {
	filas, err := consultarGarantias(ctx, q, query, args...)
	if err != nil {
		return outbound.Pagina[*domain.Garantia]{}, err
	}

	hayMas := len(filas) > limite
	if hayMas {
		filas = filas[:limite]
	}

	ids := make([]string, 0, len(filas))
	for _, fila := range filas {
		ids = append(ids, fila.id)
	}

	articulos, err := listarArticulosPorGarantias(ctx, q, ids)
	if err != nil {
		return outbound.Pagina[*domain.Garantia]{}, err
	}

	items := make([]*domain.Garantia, 0, len(filas))

	for _, fila := range filas {
		g, err := hydrateGarantia(
			fila,
			articulos[fila.id],
		)
		if err != nil {
			return outbound.Pagina[*domain.Garantia]{}, err
		}

		items = append(items, g)
	}

	var siguienteCursor string

	if hayMas && len(items) > 0 {
		ultimo := items[len(items)-1]
		ultimoID := ultimo.ID()

		siguienteCursor, err = pagination.EncodeCursor(
			pagination.Cursor{
				// UpdatedAt contiene CREATED_AT para esta paginación.
				UpdatedAt: ultimo.CreatedAt(),
				ID:        &ultimoID,
			},
		)
		if err != nil {
			return outbound.Pagina[*domain.Garantia]{}, err
		}
	}

	return outbound.Pagina[*domain.Garantia]{
		Items:           items,
		SiguienteCursor: siguienteCursor,
	}, nil
}

func consultarGarantias(
	ctx context.Context,
	q firebird.Querier,
	query string,
	args ...any,
) ([]*garantiaRow, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() {
		_ = rows.Close()
	}()

	var resultado []*garantiaRow

	for rows.Next() {
		fila, err := scanGarantia(rows)
		if err != nil {
			return nil, err
		}

		resultado = append(resultado, fila)
	}

	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}

	return resultado, nil
}

func listarArticulosPorGarantias(
	ctx context.Context,
	q firebird.Querier,
	garantiaIDs []string,
) (map[string][]*domain.Articulo, error) {
	query := listarArticulosPorGarantiasBaseSQL
	var args []any

	if len(garantiaIDs) == 0 {
		// La bandeja hace siempre dos consultas por página.
		query += "\nWHERE 1 = 0"
	} else {
		query += "\nWHERE GARANTIA_ID IN (" + marcadores(len(garantiaIDs)) + ")"

		args = make([]any, 0, len(garantiaIDs))
		for _, id := range garantiaIDs {
			args = append(args, id)
		}
	}

	query += "\nORDER BY CREATED_AT, ID"

	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() {
		_ = rows.Close()
	}()

	resultado := make(map[string][]*domain.Articulo)

	for rows.Next() {
		fila, err := scanArticulo(rows)
		if err != nil {
			return nil, err
		}

		articulo, err := hydrateArticulo(fila)
		if err != nil {
			return nil, err
		}

		resultado[fila.garantiaID] = append(
			resultado[fila.garantiaID],
			articulo,
		)
	}

	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}

	return resultado, nil
}

// filtrosDeBusquedaEIDs appends the q search and the IDs restriction (a view)
// to the bandeja WHERE.
func filtrosDeBusquedaEIDs(f outbound.ListarGarantiasFiltros, clauses []string, args []any) ([]string, []any) {
	if f.Q != nil && *f.Q != "" {
		clauses = append(clauses, busquedaSQL)
		args = append(args, *f.Q, *f.Q, *f.Q)
	}
	if f.IDs == nil {
		return clauses, args
	}
	if len(f.IDs) == 0 {
		return append(clauses, "1 = 0"), args
	}
	clauses = append(clauses, "g.ID IN ("+marcadores(len(f.IDs))+")")
	for _, id := range f.IDs {
		args = append(args, id.String())
	}
	return clauses, args
}

// marcadores returns n comma-separated placeholders.
func marcadores(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// resumirGarantiasBaseSQL is the light projection of Resumir: one row per
// article (one row with a NULL stage for a folio without articles).
const resumirGarantiasBaseSQL = `
SELECT g.ID, g.ESTADO, g.ORIGEN, a.ETAPA
FROM MSP_GA_GARANTIA g
LEFT JOIN MSP_GA_ARTICULO a ON a.GARANTIA_ID = g.ID`

// Resumir returns state, origin and article stages of every folio matching f
// that can be in a view. IDs is ignored on purpose: Resumir is what computes
// them. The terminal states come from the domain, so the exclusion cannot
// drift from VistaDeFolio.
func (r *BandejaRepo) Resumir(
	ctx context.Context,
	f outbound.ListarGarantiasFiltros,
) ([]outbound.FolioResumido, error) {
	f.IDs = nil
	where, args := buildBandejaWhere(f)
	finales := estadosTerminales()
	activos := "g.ESTADO NOT IN (" + marcadores(len(finales)) + ")"
	if where == "" {
		where = activos
	} else {
		where += " AND " + activos
	}
	args = append(args, finales...)
	query := resumirGarantiasBaseSQL + "\nWHERE " + where
	query += "\nORDER BY g.CREATED_AT DESC, g.ID DESC, a.CREATED_AT, a.ID"

	var out []outbound.FolioResumido
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = rows.Close() }()

		indice := map[uuid.UUID]int{}
		for rows.Next() {
			var id, estado, origen string
			var etapa sql.NullString
			if err := rows.Scan(&id, &estado, &origen, &etapa); err != nil {
				return firebird.MapError(err)
			}
			fila, err := resumenDeFila(id, estado, origen, etapa)
			if err != nil {
				return err
			}
			i, ok := indice[fila.ID]
			if !ok {
				indice[fila.ID] = len(out)
				out = append(out, fila)
				continue
			}
			out[i].Etapas = append(out[i].Etapas, fila.Etapas...)
		}
		return firebird.MapError(rows.Err())
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func resumenDeFila(id, estado, origen string, etapa sql.NullString) (outbound.FolioResumido, error) {
	gid, err := uuid.Parse(strings.TrimSpace(id))
	if err != nil {
		return outbound.FolioResumido{}, hydrationError("garantia", id, err)
	}
	e, err := domain.ParseEstadoFolio(strings.TrimSpace(estado))
	if err != nil {
		return outbound.FolioResumido{}, hydrationError("garantia", id, err)
	}
	o, err := domain.ParseOrigenFolio(strings.TrimSpace(origen))
	if err != nil {
		return outbound.FolioResumido{}, hydrationError("garantia", id, err)
	}
	fila := outbound.FolioResumido{ID: gid, ResumenFolio: domain.ResumenFolio{Estado: e, Origen: o}}
	if etapa.Valid {
		et, err := domain.ParseEtapa(strings.TrimSpace(etapa.String))
		if err != nil {
			return outbound.FolioResumido{}, hydrationError("garantia", id, err)
		}
		fila.Etapas = []domain.Etapa{et}
	}
	return fila, nil
}

// Contar counts every folio matching f, in any state. IDs is ignored.
func (r *BandejaRepo) Contar(ctx context.Context, f outbound.ListarGarantiasFiltros) (int, error) {
	f.IDs = nil
	where, args := buildBandejaWhere(f)
	query := "SELECT COUNT(*) FROM MSP_GA_GARANTIA g"
	if where != "" {
		query += "\nWHERE " + where
	}
	var total int
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		return firebird.MapError(q.QueryRowContext(ctx, query, args...).Scan(&total))
	})
	if err != nil {
		return 0, err
	}
	return total, nil
}

// EventosDeFolios returns the timeline of every folio in ids in one query,
// each list in the order of listarEventosPorGarantiaSQL.
func (r *BandejaRepo) EventosDeFolios(
	ctx context.Context,
	ids []uuid.UUID,
) (map[uuid.UUID][]*domain.Evento, error) {
	out := make(map[uuid.UUID][]*domain.Evento, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	args := make([]any, 0, len(ids))
	for _, id := range ids {
		args = append(args, id.String())
	}
	query := listarEventosPorGarantiasBaseSQL + "\nWHERE GARANTIA_ID IN (" + marcadores(len(ids)) + ")" +
		"\nORDER BY GARANTIA_ID, DEVICE_CREATED_AT, CREATED_AT, ORDEN_EVENTO NULLS FIRST, ID"

	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			er, err := scanEvento(rows)
			if err != nil {
				return err
			}
			e, err := hydrateEvento(er)
			if err != nil {
				return err
			}
			out[e.GarantiaID()] = append(out[e.GarantiaID()], e)
		}
		return firebird.MapError(rows.Err())
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// estadosTerminales lists, from the domain, the folio states that never belong
// to a view and never count as an open folio.
func estadosTerminales() []any {
	out := []any{}
	for _, e := range domain.EstadosFolio() {
		if e.IsTerminal() {
			out = append(out, string(e))
		}
	}
	return out
}

// FoliosAbiertosDeCliente returns the client's open folios with their sale.
func (r *BandejaRepo) FoliosAbiertosDeCliente(ctx context.Context, clienteID int) ([]outbound.FolioDeVenta, error) {
	finales := estadosTerminales()
	query := `SELECT g.ID, g.FOLIO, g.VENTA_ID FROM MSP_GA_GARANTIA g
WHERE g.CLIENTE_ID = ? AND g.VENTA_ID IS NOT NULL AND g.ESTADO NOT IN (` + marcadores(len(finales)) + `)
ORDER BY g.CREATED_AT, g.ID`
	args := append([]any{clienteID}, finales...)

	out := []outbound.FolioDeVenta{}
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		rows, err := q.QueryContext(ctx, query, args...)
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id, folio string
			var ventaID int
			if err := rows.Scan(&id, &folio, &ventaID); err != nil {
				return firebird.MapError(err)
			}
			gid, err := uuid.Parse(strings.TrimSpace(id))
			if err != nil {
				return hydrationError("garantia", id, err)
			}
			out = append(out, outbound.FolioDeVenta{ID: gid, Folio: domain.Folio(strings.TrimSpace(folio)), VentaID: ventaID})
		}
		return firebird.MapError(rows.Err())
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// GarantiasAbiertasDeCliente returns the client's open folios, with or without
// a sale, each with its articles, oldest first.
func (r *BandejaRepo) GarantiasAbiertasDeCliente(ctx context.Context, clienteID int) ([]*domain.Garantia, error) {
	finales := estadosTerminales()
	query := listarGarantiasBaseSQL + `
WHERE g.CLIENTE_ID = ? AND g.ESTADO NOT IN (` + marcadores(len(finales)) + `)
ORDER BY g.CREATED_AT, g.ID`
	args := append([]any{clienteID}, finales...)

	var out []*domain.Garantia
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		if r.decorateQuerier != nil {
			q = r.decorateQuerier(q)
		}
		filas, err := consultarGarantias(ctx, q, query, args...)
		if err != nil || len(filas) == 0 {
			return err
		}
		ids := make([]string, 0, len(filas))
		for _, fila := range filas {
			ids = append(ids, fila.id)
		}
		articulos, err := listarArticulosPorGarantias(ctx, q, ids)
		if err != nil {
			return err
		}
		out = make([]*domain.Garantia, 0, len(filas))
		for _, fila := range filas {
			g, err := hydrateGarantia(fila, articulos[fila.id])
			if err != nil {
				return err
			}
			out = append(out, g)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}
