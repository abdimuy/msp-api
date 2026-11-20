//nolint:misspell // ventas vocabulary is Spanish per project convention.
package outbound

import (
	"context"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// MaxTotalHitsVentas is the pagination cap shared between the Meilisearch
// index settings (PaginationMaxTotalHits) and the cursor-emission guard in
// the app layer. Both sites must use this constant so they stay in sync
// automatically.
const MaxTotalHitsVentas = 50_000

// VentaSearchDoc is the ports-level contract document for the Meilisearch
// ventas index. It is a plain struct with no JSON tags and no meilisearch
// import — infra maps it to the wire shape (ventsearch.VentaDoc).
//
// Fields mirror ventsearch.VentaDoc one-to-one so the mapping in the infra
// adapter is trivial. This package never imports internal/ventas/domain —
// the domain→VentaSearchDoc mapping is performed by the outbox reindex
// handler (Task 2), keeping this port free of domain dependencies.
type VentaSearchDoc struct {
	// ID is the venta's primary key. Serialized to string for the Meilisearch
	// document id.
	ID uuid.UUID

	// NombreCliente is the cliente snapshot name embedded in the venta.
	NombreCliente string
	// Telefono is the cliente snapshot phone number.
	Telefono string
	// Direccion is the combined address string (calle + colonia + poblacion +
	// ciudad) used for full-text search.
	Direccion string
	// Folio is the Microsip folio assigned once the venta is aplicada. Empty
	// when still pendiente.
	Folio string
	// Vendedor is the concatenated names of the venta's vendedores. No longer
	// searchable (filterable only through VendedorEmails).
	Vendedor string
	// Origen is "app" | "archivo". Empty is treated as "app" by the index.
	Origen string
	// Articulos is the searchable list of product and combo names joined by
	// " · ".
	Articulos string

	// TipoVenta is domain.TipoVenta.String() ("CONTADO" | "CREDITO").
	TipoVenta string
	// Situacion is domain.Situacion.String() ("borrador" | "revisada" |
	// "aprobada" | "cancelada").
	Situacion string
	// Sincronizacion is domain.Sincronizacion.String() ("pendiente" |
	// "aplicada").
	Sincronizacion string
	// ZonaClienteID is the Microsip zona identifier for the venta's cliente.
	ZonaClienteID int
	// VendedorEmails carries the email of EVERY vendedor on the venta (auth
	// identity, not the display vendedor snapshot). A venta routinely has
	// more than one; indexing only the first made the vendedor_emails filter
	// silently under-report. Never nil — an empty slice when the venta has
	// no vendedores — so the wire document always carries an array.
	VendedorEmails []string
	// ClienteID is the Microsip CLIENTE_ID once linked; 0 when unlinked.
	ClienteID int
	// Estado is domain.EstadoRegistro.String() ("active" | "deleted").
	Estado string

	// FechaVenta is the sale date.
	FechaVenta time.Time
	// PrecioTotal is the exact total sale amount.
	PrecioTotal decimal.Decimal
	// CreatedAt is the venta's audit creation timestamp.
	CreatedAt time.Time
}

// VentasSearchQuery carries all parameters for a single Meilisearch ventas
// search. The app layer builds this from ListarVentasInput and passes it to
// VentaSearchIndex.Buscar; the infra adapter translates it to SearchParams.
type VentasSearchQuery struct {
	// Q is the full-text query string. Empty means browse (no text search).
	Q string

	// TipoVenta restricts to an exact tipo_venta value. Nil = no filter.
	TipoVenta *string
	// Situacion restricts to an exact situacion value. Nil = no filter.
	Situacion *string
	// Sincronizacion restricts to an exact sincronizacion value. Nil = no filter.
	Sincronizacion *string
	// ZonaClienteID restricts to a specific zona. Nil = no filter.
	ZonaClienteID *int
	// VendedorEmail restricts to ventas carrying this vendedor email. The
	// document side is an array (VendedorEmails); Meilisearch's `=` on an
	// array attribute matches when ANY element equals the value, so a single
	// value here still finds ventas with several vendedores. Nil = no filter.
	VendedorEmail *string
	// ClienteID restricts to a specific Microsip cliente. Nil = no filter.
	ClienteID *int
	// Estado restricts to an exact estado value. Nil = no filter.
	Estado *string
	// IncluirCanceladas, when false (default), excludes ventas whose situacion
	// is "cancelada". When true, canceled ventas are included in results.
	IncluirCanceladas bool
	// FechaDesde restricts to ventas with FechaVenta >= this instant. Nil = no
	// lower bound.
	FechaDesde *time.Time
	// FechaHasta restricts to ventas with FechaVenta < this instant. Nil = no
	// upper bound.
	FechaHasta *time.Time
	// PrecioMin restricts to ventas with PrecioTotal >= this amount. Nil = no
	// lower bound.
	PrecioMin *decimal.Decimal
	// PrecioMax restricts to ventas with PrecioTotal < this amount. Nil = no
	// upper bound.
	PrecioMax *decimal.Decimal

	// SortBy is the sort column ("fecha_venta" | "precio_total" |
	// "nombre_cliente"). Empty means default order (fecha_venta:desc when Q
	// is empty, Meilisearch relevance when Q is set).
	SortBy string
	// SortOrder is "asc" or "desc" (default "asc" when SortBy is set).
	SortOrder string
	// Offset is the 0-based result index to start from (for offset pagination).
	Offset int
	// Limit is the maximum number of results to return. Default 50 if zero.
	Limit int

	// Origen restricts to one writer of the shared index: "app" | "archivo".
	// Empty means both. Archivo ventas carry none of Situacion,
	// Sincronizacion, Estado or ClienteID, so setting any of those excludes
	// them by contract.
	Origen string
}

// VentasSearchResultado is the result of a VentaSearchIndex.Buscar call. It
// carries ordered IDs — the read path hydrates each venta by ID from Firebird
// (app) or from the Archivo reader — plus the per-hit origen and highlighted
// matches, and the per-origen counts.
type VentasSearchResultado struct {
	// IDs is the page of matched venta IDs (both origenes), in Meilisearch
	// result order. Archivo ids are bare uuids (the "archivo-" document-id
	// prefix is stripped).
	IDs []uuid.UUID
	// Hits runs parallel to IDs: len(Hits) == len(IDs) and Hits[i].ID ==
	// IDs[i]. Implementations must keep this invariant: the app layer
	// hydrates the page by iterating Hits (it needs each hit's origen), so a
	// hit missing from Hits never reaches the listing, while the cursor still
	// advances by len(IDs). BuscarVentas logs a warning on a mismatch.
	Hits []VentaSearchHit
	// ConteoOrigen counts the matches per origen for the same query without
	// the origen restriction. Nil when the count request failed.
	ConteoOrigen *ConteoOrigen
	// Total is the estimated total number of hits for this query, clamped to
	// MaxTotalHitsVentas.
	Total int
}

// VentaSearchHit is one search hit: its id, origen and highlighted matches.
type VentaSearchHit struct {
	// ID is the venta id (bare uuid for both origenes).
	ID uuid.UUID
	// Origen is "app" | "archivo".
	Origen string
	// Coincidencias lists the fields that matched the query, in
	// searchable-attribute order. Never nil; empty when Q is empty.
	Coincidencias []Coincidencia
	// AproximadaDetalle describes the first approximate (typo) match, e.g.
	// Escribiste “garcia” · se encontró “Gracia”. Nil when every match is
	// exact.
	AproximadaDetalle *string
}

// Coincidencia is one field that matched the query.
type Coincidencia struct {
	// Campo is the public field name ("cliente", "telefono", "folio",
	// "direccion", "articulos").
	Campo string
	// Segmentos is the field text split into matching and non-matching runs.
	Segmentos []Segmento
	// Aproximada is true when some highlighted word is a typo match.
	Aproximada bool
	// Recortado is true when the text was cropped around the match.
	Recortado bool
}

// Segmento is a run of field text; Coincide marks the highlighted runs.
type Segmento struct {
	Texto    string
	Coincide bool
}

// ConteoOrigen is the number of matches per origen.
type ConteoOrigen struct {
	App     int
	Archivo int
}

// ArchivoResumen is the read-only summary of one Archivo venta, enough to
// render it as a row of the ventas listing. It lives here (not in
// internal/archivo) so the ventas module never imports another module: the
// composition root translates the Archivo module's own model into this shape.
type ArchivoResumen struct {
	ID             uuid.UUID
	NombreCliente  string
	Telefono       string
	Calle          string
	NumeroExterior string
	Colonia        string
	Poblacion      string
	Ciudad         string
	CapturadaPor   string
	ZonaClienteID  int
	Latitud        *float64
	Longitud       *float64
	FechaVenta     time.Time
	TipoVenta      *string
	PrecioTotal    decimal.Decimal
	Vendedores     []ArchivoVendedor
	Imagenes       []ArchivoImagen
}

// ArchivoImagen is the metadata of one photo of an Archivo venta (no bytes).
// ID is the value accepted by GET /v2/ventas/archivo/{id}/imagenes/{img_id}.
type ArchivoImagen struct {
	ID          string
	Descripcion *string
	Mime        string
	Fecha       time.Time
}

// ArchivoVendedor is one vendedor of an Archivo venta.
type ArchivoVendedor struct {
	Email  string
	Nombre string
}

// ArchivoResumenReader hydrates Archivo search hits by id.
type ArchivoResumenReader interface {
	// Resumenes returns the summaries of the requested ids. An id with no
	// Archivo venta is simply absent from the map (not an error).
	Resumenes(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ArchivoResumen, error)
}

// VentaSearchIndex is the outbound port for the Meilisearch ventas index. The
// implementation lives in infra/ventsearch.
type VentaSearchIndex interface {
	// Buscar executes a ventas search against the Meilisearch index and
	// returns the matched venta IDs in result order together with the
	// estimated total. Returns an apperror with KindServiceUnavailable when
	// Meilisearch is not configured or transiently unavailable — callers must
	// surface this as HTTP 503 or fall back to the Firebird keyset listing.
	Buscar(ctx context.Context, q VentasSearchQuery) (VentasSearchResultado, error)

	// Reconciliar bulk-upserts the full given venta set into the index. Used
	// by the periodic reconcile worker (warm-up + drift recovery).
	Reconciliar(ctx context.Context, docs []VentaSearchDoc) error

	// IndexarUno upserts a single venta document. Used by the incremental
	// outbox reindex handler after every venta mutation.
	IndexarUno(ctx context.Context, doc VentaSearchDoc) error

	// Eliminar removes a single venta document by ID. Cancellation is modeled
	// as a soft-delete upsert (situacion="cancelada"), NOT a call to Eliminar
	// — this method exists for the rare case a venta must be purged outright
	// (e.g. created by mistake and hard-deleted).
	Eliminar(ctx context.Context, id uuid.UUID) error
}
