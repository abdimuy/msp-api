// Package ventsearch — search_query.go implements the Buscar method of
// MeilisearchVentaSearchIndex, translating a VentasSearchQuery into a
// platform SearchParams and mapping the SearchResult back to a
// VentasSearchResultado (ordered IDs, hits with origen and coincidencias,
// per-origen counts and total).
//
//nolint:misspell // Spanish domain vocabulary (ventas, momento, etc.) by project convention.
package ventsearch

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/ventas/ports/outbound"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	platformmeili "github.com/abdimuy/msp-api/internal/platform/meilisearch"
)

// situacionCancelada is the domain.SituacionCancelada wire value. Duplicated
// here (as a plain string literal) because this package must not import
// internal/ventas/domain — see the package doc in document.go.
const situacionCancelada = "cancelada"

// sortMapping maps the canonical SortBy vocabulary (from ListarVentasInput)
// to the corresponding Meilisearch sortable attribute name.
var sortMapping = map[string]string{
	"fecha_venta":    "fecha_venta_ts",
	"precio_total":   "precio_total",
	"nombre_cliente": "nombre_cliente",
}

// Origen values of the shared index. Archivo documents are written by the
// archivo module under the document id archivoIDPrefix+<lowercase uuid>; app
// documents keep the bare uuid (ruling R14).
const (
	origenApp       = "app"
	origenArchivo   = "archivo"
	archivoIDPrefix = "archivo-"
	facetOrigen     = "origen"
	// cropLength is the number of words Meilisearch keeps around a match in
	// cropped attributes.
	cropLength = 8
)

// highlightAttributes are the attributes highlighted when Q is set, in
// searchableAttributes order (the order Coincidencias are reported in).
var highlightAttributes = []string{"nombre_cliente", "telefono", "folio", "direccion", "articulos"}

// cropAttributes are the long attributes Meilisearch crops around the match.
var cropAttributes = []string{"direccion", "articulos"}

// campoPublico maps an index attribute to the public Coincidencia.Campo name.
var campoPublico = map[string]string{"nombre_cliente": "cliente"}

// Buscar executes a ventas search against the Meilisearch index and returns
// the matched venta IDs in result order together with the estimated total,
// the per-hit origen and highlighted matches, and the per-origen counts.
//
// Filter construction: each set filter becomes an AND-joined filter clause.
// String values are quoted; numeric and boolean values are not. The origen
// clause comes from filtroPrincipal (explicit Origen, or the contract
// exclusion of Archivo when an app-only filter is set).
//
// Counts: always a separate request, run in parallel with the main one
// (Limit 0, Facets ["origen"]) with the same filter minus every origen clause;
// the main request never asks for facets. A
// failed count request leaves ConteoOrigen nil and the search goes on.
//
// Sort logic:
//   - When SortBy is set: use sortMapping[SortBy]:order.
//   - When SortBy is empty AND Q is empty: default to fecha_venta_ts:desc
//     (most recent sale first).
//   - When SortBy is empty AND Q is non-empty: no sort (use Meilisearch
//     relevance).
//
// On transient Meilisearch errors (ErrMeilisearchTransient,
// ErrMeilisearchNotConfigured), returns an apperror with
// KindServiceUnavailable.
func (idx *MeilisearchVentaSearchIndex) Buscar(
	ctx context.Context,
	q outbound.VentasSearchQuery,
) (outbound.VentasSearchResultado, error) {
	params := platformmeili.SearchParams{
		Query:  q.Q,
		Offset: int64(q.Offset),
		Limit:  int64(q.Limit),
		Filter: filtroPrincipal(q),
		Sort:   buildSort(q),
	}
	if q.Q != "" {
		params.AttributesToHighlight = slices.Clone(highlightAttributes)
		params.HighlightPreTag = platformmeili.HighlightPreTag
		params.HighlightPostTag = platformmeili.HighlightPostTag
		params.AttributesToCrop = slices.Clone(cropAttributes)
		params.CropLength = cropLength
		params.CropMarker = platformmeili.DefaultCropMarker
	}

	// The count request is independent of the main one, so it runs in
	// parallel. countCtx is cancelled on every return path (defer), which
	// stops an in-flight count when the main request or a hit fails; the
	// channel is buffered so the goroutine never blocks on send and cannot
	// leak even when nobody receives.
	countCtx, cancelCount := context.WithCancel(ctx)
	defer cancelCount()
	conteoCh := make(chan conteoResult, 1)
	go func() {
		conteo, err := idx.contarPorOrigen(countCtx, q)
		conteoCh <- conteoResult{conteo: conteo, err: err}
	}()

	result, err := idx.client.Search(ctx, idx.indexName, params)
	if err != nil {
		if errors.Is(err, platformmeili.ErrMeilisearchNotConfigured) ||
			errors.Is(err, platformmeili.ErrMeilisearchTransient) {
			return outbound.VentasSearchResultado{}, apperror.NewServiceUnavailable(
				"ventas_search_unavailable",
				"el buscador de ventas no está disponible en este momento",
			).WithError(err)
		}
		return outbound.VentasSearchResultado{}, apperror.NewInternal(
			"ventas_search_failed",
			"error al buscar en las ventas",
		).WithError(err)
	}

	ids := make([]uuid.UUID, 0, len(result.Hits))
	hits := make([]outbound.VentaSearchHit, 0, len(result.Hits))
	for i, raw := range result.Hits {
		hit, err := parseHit(ctx, i, raw, q.Q)
		if err != nil {
			return outbound.VentasSearchResultado{}, err
		}
		ids = append(ids, hit.ID)
		hits = append(hits, hit)
	}

	total := int(result.EstimatedTotalHits)
	if total > outbound.MaxTotalHitsVentas {
		total = outbound.MaxTotalHitsVentas
	}

	// A failed count never breaks the search: ConteoOrigen stays nil.
	conteo := <-conteoCh
	if conteo.err != nil {
		slog.WarnContext(ctx, "ventas.search_conteo_origen_failed",
			slog.String("index", idx.indexName),
			slog.String("error", conteo.err.Error()),
		)
	}

	return outbound.VentasSearchResultado{
		IDs:          ids,
		Hits:         hits,
		ConteoOrigen: conteo.conteo,
		Total:        total,
	}, nil
}

// conteoResult carries the outcome of the parallel count request.
type conteoResult struct {
	conteo *outbound.ConteoOrigen
	err    error
}

// contarPorOrigen runs the separate facet request: same query and filter
// minus every origen clause, Limit 0, Facets ["origen"].
func (idx *MeilisearchVentaSearchIndex) contarPorOrigen(
	ctx context.Context,
	q outbound.VentasSearchQuery,
) (*outbound.ConteoOrigen, error) {
	res, err := idx.client.Search(ctx, idx.indexName, platformmeili.SearchParams{
		Query:  q.Q,
		Filter: strings.Join(baseClauses(q), " AND "),
		Limit:  0,
		Facets: []string{facetOrigen},
	})
	if err != nil {
		return nil, err
	}
	dist := res.FacetDistribution[facetOrigen]
	return &outbound.ConteoOrigen{
		App:     int(dist[origenApp]),
		Archivo: int(dist[origenArchivo]),
	}, nil
}

// rawHitDoc is the subset of a hit Buscar reads.
type rawHitDoc struct {
	ID        string                     `json:"id"`
	Origen    string                     `json:"origen"`
	Formatted map[string]json.RawMessage `json:"_formatted"` //nolint:tagliatelle // Meilisearch reserved field name
}

// parseHit decodes one Meilisearch hit into a VentaSearchHit. Archivo ids
// carry the archivoIDPrefix, which is stripped (the prefix wins over a
// disagreeing origen field).
func parseHit(ctx context.Context, i int, raw json.RawMessage, query string) (outbound.VentaSearchHit, error) {
	var doc rawHitDoc
	if err := json.Unmarshal(raw, &doc); err != nil {
		return outbound.VentaSearchHit{}, apperror.NewInternal(
			"ventas_search_unmarshal_failed",
			"error al decodificar resultados de ventas",
		).WithError(fmt.Errorf("hit %d: %w", i, err))
	}

	rawID, origen := doc.ID, doc.Origen
	if bare, ok := strings.CutPrefix(rawID, archivoIDPrefix); ok {
		if origen != "" && origen != origenArchivo {
			slog.WarnContext(ctx, "ventas.search_origen_inconsistente",
				slog.String("id", rawID),
				slog.String("origen", origen),
			)
		}
		rawID, origen = bare, origenArchivo
	}
	if origen == "" {
		origen = origenApp
	}

	id, err := uuid.Parse(rawID)
	if err != nil {
		return outbound.VentaSearchHit{}, apperror.NewInternal(
			"ventas_search_invalid_id",
			"error al decodificar identificador de venta",
		).WithError(fmt.Errorf("hit %d: %w", i, err))
	}

	hit := outbound.VentaSearchHit{ID: id, Origen: origen, Coincidencias: []outbound.Coincidencia{}}
	if query == "" {
		return hit, nil
	}
	hit.Coincidencias, hit.AproximadaDetalle = coincidencias(doc.Formatted, query)
	return hit, nil
}

// coincidencias extracts the matched fields of a hit's _formatted object, in
// highlightAttributes order, and the description of the first approximate
// match.
func coincidencias(formatted map[string]json.RawMessage, query string) ([]outbound.Coincidencia, *string) {
	out := []outbound.Coincidencia{}
	var detalle *string
	for _, attr := range highlightAttributes {
		raw, ok := formatted[attr]
		if !ok {
			continue
		}
		var text string
		if json.Unmarshal(raw, &text) != nil {
			continue // non-string value: nothing to highlight
		}
		marker := ""
		if slices.Contains(cropAttributes, attr) {
			marker = platformmeili.DefaultCropMarker
		}
		segs, cropped := platformmeili.ParseHighlighted(text, marker)
		if !slices.ContainsFunc(segs, func(s platformmeili.Segment) bool { return s.Match }) {
			continue
		}
		approx, first := platformmeili.ClassifyApprox(query, segs)
		if approx && detalle == nil {
			d := fmt.Sprintf("Escribiste “%s” · se encontró “%s”", first.Typed, first.Found)
			detalle = &d
		}
		segmentos := make([]outbound.Segmento, 0, len(segs))
		for _, s := range segs {
			segmentos = append(segmentos, outbound.Segmento{Texto: s.Text, Coincide: s.Match})
		}
		campo := attr
		if pub, ok := campoPublico[attr]; ok {
			campo = pub
		}
		out = append(out, outbound.Coincidencia{
			Campo:      campo,
			Segmentos:  segmentos,
			Aproximada: approx,
			Recortado:  cropped,
		})
	}
	return out, detalle
}

// buildFilter constructs the Meilisearch filter expression from a
// VentasSearchQuery: every non-origen clause plus the explicit Origen
// restriction. Returns an empty string when no filters are set (Meilisearch
// accepts ""). Multiple clauses are joined with AND. The contract exclusion of
// Archivo for app-only filters is added by filtroPrincipal, the filter Buscar
// actually sends.
func buildFilter(q outbound.VentasSearchQuery) string {
	clauses := baseClauses(q)
	switch q.Origen {
	case origenArchivo:
		clauses = append(clauses, fmt.Sprintf("origen = %q", origenArchivo))
	case origenApp:
		clauses = append(clauses, fmt.Sprintf("origen != %q", origenArchivo))
	}
	return strings.Join(clauses, " AND ")
}

// filtroPrincipal is the filter of the main search. Archivo ventas carry none
// of Situacion, Sincronizacion, Estado or ClienteID, so when any of those is
// set and Origen is not "archivo" the Archivo documents are excluded by
// contract. With Origen "archivo" plus one of those filters the result is
// empty by construction (origen = "archivo" AND situacion = ...).
func filtroPrincipal(q outbound.VentasSearchQuery) string {
	if q.Origen == "" && tieneFiltroSoloApp(q) {
		clauses := append(baseClauses(q), fmt.Sprintf("origen != %q", origenArchivo))
		return strings.Join(clauses, " AND ")
	}
	return buildFilter(q)
}

// tieneFiltroSoloApp reports whether q sets a filter only app ventas carry.
func tieneFiltroSoloApp(q outbound.VentasSearchQuery) bool {
	return q.Situacion != nil || q.Sincronizacion != nil || q.Estado != nil || q.ClienteID != nil
}

// baseClauses returns every filter clause except the origen ones.
func baseClauses(q outbound.VentasSearchQuery) []string {
	var clauses []string

	if q.TipoVenta != nil {
		clauses = append(clauses, fmt.Sprintf("tipo_venta = %q", *q.TipoVenta))
	}
	if q.Situacion != nil {
		clauses = append(clauses, fmt.Sprintf("situacion = %q", *q.Situacion))
	}
	if q.Sincronizacion != nil {
		clauses = append(clauses, fmt.Sprintf("sincronizacion = %q", *q.Sincronizacion))
	}
	if q.ZonaClienteID != nil {
		clauses = append(clauses, fmt.Sprintf("zona_cliente_id = %d", *q.ZonaClienteID))
	}
	if q.VendedorEmail != nil {
		// vendedor_emails is an array attribute: `=` matches when ANY element
		// equals the value, so the clause shape is unchanged from when the
		// document held a single email.
		clauses = append(clauses, fmt.Sprintf("vendedor_emails = %q", *q.VendedorEmail))
	}
	if q.ClienteID != nil {
		clauses = append(clauses, fmt.Sprintf("cliente_id = %d", *q.ClienteID))
	}
	if q.Estado != nil {
		clauses = append(clauses, fmt.Sprintf("estado = %q", *q.Estado))
	}
	// The canceladas guard is skipped when the caller explicitly filters by
	// Situacion == "cancelada": keeping it would build
	// `situacion = "cancelada" AND situacion != "cancelada"`, which matches
	// nothing and returns an empty list with no error. This mirrors
	// appendCanceladasFilter in the Firebird fallback (venta_repo.go) — both
	// paths must resolve the same query to the same set.
	if !q.IncluirCanceladas && !situacionEsCancelada(q.Situacion) {
		clauses = append(clauses, fmt.Sprintf("situacion != %q", situacionCancelada))
	}
	if q.FechaDesde != nil {
		clauses = append(clauses, fmt.Sprintf("fecha_venta_ts >= %d", q.FechaDesde.UTC().Unix()))
	}
	if q.FechaHasta != nil {
		clauses = append(clauses, fmt.Sprintf("fecha_venta_ts < %d", q.FechaHasta.UTC().Unix()))
	}
	if q.PrecioMin != nil {
		clauses = append(clauses, "precio_total >= "+q.PrecioMin.String())
	}
	if q.PrecioMax != nil {
		clauses = append(clauses, "precio_total < "+q.PrecioMax.String())
	}

	return clauses
}

// situacionEsCancelada reports whether the caller filtered by the cancelada
// situacion, in which case excluding canceladas would contradict the request.
func situacionEsCancelada(situacion *string) bool {
	return situacion != nil && *situacion == situacionCancelada
}

// buildSort returns the Meilisearch sort clause list for the given sort
// configuration. Returns nil (no sort) when relevance ranking should apply.
func buildSort(q outbound.VentasSearchQuery) []string {
	order := "asc"
	if q.SortOrder == "desc" {
		order = "desc"
	}

	if q.SortBy != "" {
		attr, ok := sortMapping[q.SortBy]
		if !ok {
			// Unknown sortBy — no sort; the app layer validates before calling.
			return nil
		}
		return []string{fmt.Sprintf("%s:%s", attr, order)}
	}

	// SortBy is empty: default to fecha_venta_ts:desc (most recent first)
	// when no text query; otherwise leave empty to use Meilisearch relevance
	// ranking.
	if q.Q == "" {
		return []string{"fecha_venta_ts:desc"}
	}
	return nil
}
