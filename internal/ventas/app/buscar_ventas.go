//nolint:misspell // domain vocabulary is Spanish (ventas) per project convention.
package app

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
	"github.com/abdimuy/msp-api/internal/ventas/ports/outbound"
)

// Sortable column identifiers accepted in BuscarVentasInput.SortBy. Empty
// means default order (fecha_venta:desc when Q is empty, Meilisearch
// relevance when Q is set) — see outbound.VentasSearchQuery.SortBy.
const (
	ventaSortByFechaVenta    = "fecha_venta"
	ventaSortByPrecioTotal   = "precio_total"
	ventaSortByNombreCliente = "nombre_cliente"
)

// ErrVentaSortByInvalido is returned when BuscarVentasInput.SortBy is not one
// of the allowed columns.
var ErrVentaSortByInvalido = apperror.NewValidation(
	"venta_sort_by_invalido",
	"columna de ordenamiento no válida",
)

// ErrVentaSortOrderInvalido is returned when BuscarVentasInput.SortOrder is
// not "asc" or "desc".
var ErrVentaSortOrderInvalido = apperror.NewValidation(
	"venta_sort_order_invalido",
	"orden de clasificación no válido",
)

// ErrVentaCursorInvalido is returned when BuscarVentasInput.Cursor is
// non-empty and does not decode to a valid offset. Cursors are opaque to
// callers — this fails fast instead of silently resetting to the first page.
var ErrVentaCursorInvalido = apperror.NewValidation(
	"venta_cursor_invalido",
	"el cursor de paginación no es válido",
)

// Origen values accepted in BuscarVentasInput.Origen and reported in
// ResultadoVenta.Origen. OrigenTodas (or empty) lists both origenes.
const (
	OrigenTodas   = "todas"
	OrigenApp     = "app"
	OrigenArchivo = "archivo"
)

// ErrVentaOrigenInvalido is returned when BuscarVentasInput.Origen is not
// empty and not one of OrigenTodas/OrigenApp/OrigenArchivo.
var ErrVentaOrigenInvalido = apperror.NewValidation("venta_origen_invalido", "origen no válido")

// defaultVentasSearchLimit and maxVentasSearchLimit bound
// BuscarVentasInput.Limit on the Meilisearch path, mirroring the [1,500]
// range the HTTP DTO already enforces (default:"50" maximum:"500"). Direct
// app-level callers (tests, future callers) get the same defaulting/clamping
// so the query sent to the index is never zero or unbounded.
const (
	defaultVentasSearchLimit = 50
	maxVentasSearchLimit     = 500
)

// offsetCursorPrefix tags the opaque offset cursor so it is trivially
// recognizable/debuggable and leaves room for future versioning, mirroring
// clientes' BuscarClientes cursor encoding.
const offsetCursorPrefix = "o"

// validVentaSortBy reports whether sortBy is empty (default) or one of the
// three columns exposed to the ventas search.
func validVentaSortBy(sortBy string) bool {
	switch sortBy {
	case "", ventaSortByFechaVenta, ventaSortByPrecioTotal, ventaSortByNombreCliente:
		return true
	default:
		return false
	}
}

// validVentaSortOrder reports whether sortOrder is empty (default) or one of
// "asc"/"desc".
func validVentaSortOrder(sortOrder string) bool {
	switch sortOrder {
	case "", "asc", "desc":
		return true
	default:
		return false
	}
}

// clampVentasSearchLimit defaults a non-positive limit to
// defaultVentasSearchLimit and caps an oversized one to maxVentasSearchLimit.
func clampVentasSearchLimit(limit int) int {
	if limit <= 0 {
		return defaultVentasSearchLimit
	}
	if limit > maxVentasSearchLimit {
		return maxVentasSearchLimit
	}
	return limit
}

// encodeOffsetCursor encodes an integer offset as an opaque cursor string.
func encodeOffsetCursor(offset int) string {
	return offsetCursorPrefix + strconv.Itoa(offset)
}

// decodeOffsetCursor decodes an opaque cursor string back to an integer
// offset. An empty cursor decodes to offset 0. A malformed cursor returns
// ErrVentaCursorInvalido rather than silently resetting to the first page —
// a client that mangles a cursor should see a fast, explicit failure.
func decodeOffsetCursor(cursor string) (int, error) {
	if cursor == "" {
		return 0, nil
	}
	if len(cursor) < 2 || cursor[0] != offsetCursorPrefix[0] {
		return 0, ErrVentaCursorInvalido
	}
	n, err := strconv.Atoi(cursor[1:])
	if err != nil || n < 0 {
		return 0, ErrVentaCursorInvalido
	}
	return n, nil
}

// BuscarVentasInput carries the ventas search parameters: the Meilisearch
// full-text query, every Firebird-keyset-supported filter (used verbatim on
// the fallback path), the Meili-only filters (zona, vendedor email, precio
// range), sort, and offset-cursor pagination.
type BuscarVentasInput struct {
	// Q is the full-text search query. Empty means browse (no text search);
	// ignored entirely on the Firebird fallback path.
	Q string

	// Desde/Hasta/VendedorUsuarioID/ClienteID/TipoVenta/Situacion/
	// Sincronizacion/IncluirCanceladas mirror outbound.ListVentasFilters —
	// these are the filters the Firebird fallback path understands. Only
	// TipoVenta/Situacion/Sincronizacion/ClienteID/FechaDesde-Hasta/
	// IncluirCanceladas carry over to the Meilisearch query; VendedorUsuarioID
	// has no Meili equivalent (the index filters by VendedorEmail instead —
	// see outbound.VentaSearchDoc) so it is fallback-only.
	Desde             *time.Time
	Hasta             *time.Time
	VendedorUsuarioID *uuid.UUID
	ClienteID         *int
	TipoVenta         string
	Situacion         string
	Sincronizacion    string
	IncluirCanceladas bool

	// ZonaClienteID/VendedorEmail/PrecioMin/PrecioMax are Meili-only filters
	// with no Firebird-fallback equivalent — ignored on the fallback path.
	ZonaClienteID *int
	VendedorEmail *string
	PrecioMin     *decimal.Decimal
	PrecioMax     *decimal.Decimal

	// SortBy/SortOrder are Meili-only — ignored on the fallback path (which
	// always orders by FECHA_VENTA DESC, ID).
	SortBy    string
	SortOrder string

	// Cursor/Limit drive pagination on both paths: on the fallback path they
	// are passed straight through as outbound.ListParams; on the Meili path
	// Cursor decodes to an integer offset via decodeOffsetCursor.
	Cursor string
	Limit  int

	// Origen restricts the listing to one origen: OrigenApp or OrigenArchivo.
	// Empty or OrigenTodas means both. Any other value is rejected with
	// ErrVentaOrigenInvalido.
	Origen string
}

// ResultadoVenta is one row of the ventas listing. Exactly one of Venta
// (Origen == OrigenApp) or Archivo (Origen == OrigenArchivo) is set.
type ResultadoVenta struct {
	Origen  string
	Venta   *domain.Venta
	Archivo *outbound.ArchivoResumen
	// Coincidencias lists the fields that matched the query. Never nil;
	// empty on the Firebird fallback path and when the query is empty.
	Coincidencias []outbound.Coincidencia
	// AproximadaDetalle describes the first typo match. Nil when every match
	// is exact (always nil on the fallback path).
	AproximadaDetalle *string
}

// BuscarVentasResultado is a page of the ventas listing.
type BuscarVentasResultado struct {
	Items      []ResultadoVenta
	NextCursor string
	// ConteoOrigen counts the matches per origen. Nil on the fallback path
	// and when the index could not count.
	ConteoOrigen *outbound.ConteoOrigen
}

// validVentaOrigen reports whether origen is empty or one of the three
// accepted values.
func validVentaOrigen(origen string) bool {
	switch origen {
	case "", OrigenTodas, OrigenApp, OrigenArchivo:
		return true
	default:
		return false
	}
}

// BuscarVentas returns a page of ventas matching in, mixing both origenes
// (app ventas from Firebird and Archivo ventas) in the order the index ranks
// them. When no VentaSearchIndex is wired (s.searchIndex == nil) it falls
// back to the Firebird keyset listing (ListarVentas), mapping only the
// filters the fallback understands — Firebird holds no Archivo ventas, so
// origen "archivo" yields an empty page there. When an index is wired, it
// queries Meilisearch for the matching hits, hydrates the app ones via
// FindByIDs and the Archivo ones via the ArchivoResumenReader, and re-emits
// them in the index's order — neither source preserves id order.
func (s *Service) BuscarVentas(ctx context.Context, in BuscarVentasInput) (BuscarVentasResultado, error) {
	if !validVentaSortBy(in.SortBy) {
		return BuscarVentasResultado{}, ErrVentaSortByInvalido
	}
	if !validVentaSortOrder(in.SortOrder) {
		return BuscarVentasResultado{}, ErrVentaSortOrderInvalido
	}
	if !validVentaOrigen(in.Origen) {
		return BuscarVentasResultado{}, ErrVentaOrigenInvalido
	}

	if s.searchIndex == nil {
		return s.buscarVentasFallback(ctx, in)
	}

	offset, err := decodeOffsetCursor(in.Cursor)
	if err != nil {
		return BuscarVentasResultado{}, err
	}
	limit := clampVentasSearchLimit(in.Limit)

	res, err := s.searchIndex.Buscar(ctx, buildVentasSearchQuery(in, offset, limit))
	if err != nil {
		return BuscarVentasResultado{}, err
	}

	if len(res.Hits) != len(res.IDs) {
		// Port contract: Hits runs parallel to IDs. Hydration follows Hits, so
		// a mismatch silently changes what the page shows — make it visible.
		slog.WarnContext(ctx, "ventas.busqueda_hits_ids_desparejos",
			"hits", len(res.Hits),
			"ids", len(res.IDs),
		)
	}

	items, err := s.hidratarHits(ctx, res.Hits, in.Origen)
	if err != nil {
		return BuscarVentasResultado{}, err
	}

	// The cursor advances by the page the INDEX returned (len(res.IDs)), not
	// by the items that survived hydration: dropping an orphan must not make
	// the next page repeat hits (P13).
	var nextCursor string
	nextOffset := offset + limit
	if offset+len(res.IDs) < res.Total && nextOffset < outbound.MaxTotalHitsVentas {
		nextCursor = encodeOffsetCursor(nextOffset)
	}

	return BuscarVentasResultado{Items: items, NextCursor: nextCursor, ConteoOrigen: res.ConteoOrigen}, nil
}

// buscarVentasFallback serves BuscarVentas from the Firebird keyset listing
// when no index is wired. Every item is an app venta with no coincidencias.
func (s *Service) buscarVentasFallback(ctx context.Context, in BuscarVentasInput) (BuscarVentasResultado, error) {
	if in.Origen == OrigenArchivo {
		return BuscarVentasResultado{Items: []ResultadoVenta{}}, nil
	}
	page, err := s.ListarVentas(ctx, ListarVentasInput{
		Pagination: outbound.ListParams{Cursor: in.Cursor, PageSize: in.Limit},
		Filters: outbound.ListVentasFilters{
			Desde:             in.Desde,
			Hasta:             in.Hasta,
			VendedorUsuarioID: in.VendedorUsuarioID,
			ClienteID:         in.ClienteID,
			TipoVenta:         in.TipoVenta,
			Situacion:         in.Situacion,
			Sincronizacion:    in.Sincronizacion,
			IncluirCanceladas: in.IncluirCanceladas,
		},
	})
	if err != nil {
		return BuscarVentasResultado{}, err
	}
	items := make([]ResultadoVenta, 0, len(page.Items))
	for _, v := range page.Items {
		items = append(items, ResultadoVenta{
			Origen:        OrigenApp,
			Venta:         v,
			Coincidencias: []outbound.Coincidencia{},
		})
	}
	return BuscarVentasResultado{Items: items, NextCursor: page.NextCursor}, nil
}

// buildVentasSearchQuery maps the input to the index query. "todas" is sent
// as the empty origen (no restriction).
func buildVentasSearchQuery(in BuscarVentasInput, offset, limit int) outbound.VentasSearchQuery {
	q := outbound.VentasSearchQuery{
		Q:                 in.Q,
		ZonaClienteID:     in.ZonaClienteID,
		VendedorEmail:     in.VendedorEmail,
		ClienteID:         in.ClienteID,
		IncluirCanceladas: in.IncluirCanceladas,
		FechaDesde:        in.Desde,
		FechaHasta:        in.Hasta,
		PrecioMin:         in.PrecioMin,
		PrecioMax:         in.PrecioMax,
		SortBy:            in.SortBy,
		SortOrder:         in.SortOrder,
		Offset:            offset,
		Limit:             limit,
	}
	if in.Origen != OrigenTodas {
		q.Origen = in.Origen
	}
	if in.TipoVenta != "" {
		tipoVenta := in.TipoVenta
		q.TipoVenta = &tipoVenta
	}
	if in.Situacion != "" {
		situacion := in.Situacion
		q.Situacion = &situacion
	}
	if in.Sincronizacion != "" {
		sincronizacion := in.Sincronizacion
		q.Sincronizacion = &sincronizacion
	}
	return q
}

// hidratarHits hydrates each hit from its own source and re-emits them in
// the hits' order. A hit with no row — indexed but since deleted, or an
// Archivo hit with no reader wired — is dropped without disordering the
// rest. FindByIDs errors always propagate; Archivo reader errors propagate
// only when the caller asked for origen "archivo" (see archivoResumenes).
func (s *Service) hidratarHits(ctx context.Context, hits []outbound.VentaSearchHit, origen string) ([]ResultadoVenta, error) {
	var appIDs, archivoIDs []uuid.UUID
	for _, h := range hits {
		if h.Origen == OrigenArchivo {
			archivoIDs = append(archivoIDs, h.ID)
		} else {
			appIDs = append(appIDs, h.ID)
		}
	}

	ventasByID := make(map[uuid.UUID]*domain.Venta, len(appIDs))
	if len(appIDs) > 0 {
		ventas, err := s.ventas.FindByIDs(ctx, appIDs)
		if err != nil {
			return nil, err
		}
		for _, v := range ventas {
			ventasByID[v.ID()] = v
		}
	}

	resumenes, err := s.archivoResumenes(ctx, archivoIDs, origen)
	if err != nil {
		return nil, err
	}

	items := make([]ResultadoVenta, 0, len(hits))
	for _, h := range hits {
		item := ResultadoVenta{Coincidencias: h.Coincidencias, AproximadaDetalle: h.AproximadaDetalle}
		if item.Coincidencias == nil {
			item.Coincidencias = []outbound.Coincidencia{}
		}
		if h.Origen == OrigenArchivo {
			r, ok := resumenes[h.ID]
			if !ok {
				continue
			}
			item.Origen = OrigenArchivo
			item.Archivo = &r
		} else {
			v, ok := ventasByID[h.ID]
			if !ok {
				continue
			}
			item.Origen = OrigenApp
			item.Venta = v
		}
		items = append(items, item)
	}
	return items, nil
}

// archivoResumenes hydrates the Archivo hits. Archivo must never break the
// app sales list (R17): when the caller lists every origen ("" / "todas")
// a reader failure is logged and the Archivo hits are treated as orphans
// (dropped), so the app items, the cursor and the counts are unaffected. Only
// an explicit origen "archivo" request surfaces the error, since nothing else
// could be shown. A nil reader or no Archivo ids yields an empty map.
func (s *Service) archivoResumenes(ctx context.Context, ids []uuid.UUID, origen string) (map[uuid.UUID]outbound.ArchivoResumen, error) {
	if len(ids) == 0 || s.archivo == nil {
		return map[uuid.UUID]outbound.ArchivoResumen{}, nil
	}
	resumenes, err := s.archivo.Resumenes(ctx, ids)
	if err == nil {
		return resumenes, nil
	}
	if origen == OrigenArchivo {
		return nil, err
	}
	slog.WarnContext(ctx, "ventas.archivo_resumenes_fallo",
		"ids", len(ids),
		"error", err,
	)
	return map[uuid.UUID]outbound.ArchivoResumen{}, nil
}
