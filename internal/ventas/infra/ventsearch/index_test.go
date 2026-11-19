package ventsearch_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	ventsearchmeili "github.com/abdimuy/msp-api/internal/ventas/infra/ventsearch"
	"github.com/abdimuy/msp-api/internal/ventas/ports/outbound"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	platformmeili "github.com/abdimuy/msp-api/internal/platform/meilisearch"
)

// recorder satisfies the narrower fakeClient interface exposed via
// NewMeilisearchVentaSearchIndexForTest. It records upsert/delete/ensure
// calls and returns a canned search result for assertions.
type recorder struct {
	upsertBatches [][]ventsearchmeili.VentaDocForTest
	deleteCalls   [][]string
	ensureCalls   []platformmeili.IndexConfig
	// calls logs the ORDER of method invocations ("ensure", "upsert",
	// "delete") across the whole recorder, so tests can assert that
	// EnsureIndex runs BEFORE UpsertDocs.
	calls    []string
	indexUID string

	upsertErr error
	deleteErr error
	ensureErr error

	searchResult platformmeili.SearchResult
	searchErr    error
	// Buscar runs the main and the count request concurrently, so Search
	// state is guarded by mu. searchParams holds the main request (no
	// facets), conteoParams the count request; searchCalls logs every call
	// in arrival order (nondeterministic between the two).
	mu           sync.Mutex
	searchParams platformmeili.SearchParams
	conteoParams platformmeili.SearchParams
	searchCalls  []platformmeili.SearchParams
	// searchFn, when set, answers each Search call instead of the canned
	// searchResult/searchErr.
	searchFn func(ctx context.Context, params platformmeili.SearchParams) (platformmeili.SearchResult, error)
}

func (r *recorder) EnsureIndex(_ context.Context, cfg platformmeili.IndexConfig) error {
	r.calls = append(r.calls, "ensure")
	r.ensureCalls = append(r.ensureCalls, cfg)
	if r.ensureErr != nil {
		return r.ensureErr
	}
	return nil
}

func (r *recorder) UpsertDocs(_ context.Context, indexUID string, docs any) error {
	r.calls = append(r.calls, "upsert")
	if r.upsertErr != nil {
		return r.upsertErr
	}
	r.indexUID = indexUID
	r.upsertBatches = append(r.upsertBatches, ventsearchmeili.ExtractBatch(docs))
	return nil
}

func (r *recorder) DeleteDocs(_ context.Context, indexUID string, ids []string) error {
	if r.deleteErr != nil {
		return r.deleteErr
	}
	r.indexUID = indexUID
	r.deleteCalls = append(r.deleteCalls, ids)
	return nil
}

func (r *recorder) Search(
	ctx context.Context,
	indexUID string,
	params platformmeili.SearchParams,
) (platformmeili.SearchResult, error) {
	r.mu.Lock()
	r.indexUID = indexUID
	if esConteo(params) {
		r.conteoParams = params
	} else {
		r.searchParams = params
	}
	r.searchCalls = append(r.searchCalls, params)
	fn, res, err := r.searchFn, r.searchResult, r.searchErr
	r.mu.Unlock()

	if fn != nil {
		return fn(ctx, params)
	}
	if err != nil {
		return platformmeili.SearchResult{}, err
	}
	return res, nil
}

// ── Reconciliar ───────────────────────────────────────────────────────────

func TestReconciliar_MapsFieldsAndSendsToCorrectIndex(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "my-ventas")

	id := uuid.New()
	doc := outbound.VentaSearchDoc{
		ID:            id,
		NombreCliente: "JUAN PEREZ",
		PrecioTotal:   decimal.RequireFromString("1500.50"),
	}

	err := idx.Reconciliar(context.Background(), []outbound.VentaSearchDoc{doc})
	require.NoError(t, err)
	require.Len(t, rec.upsertBatches, 1)
	require.Len(t, rec.upsertBatches[0], 1)

	got := rec.upsertBatches[0][0]
	assert.Equal(t, id.String(), got.ID)
	assert.Equal(t, "JUAN PEREZ", got.NombreCliente)
	assert.Equal(t, "1500.50", got.PrecioTotalStr)
	assert.Equal(t, "my-ventas", rec.indexUID)
}

func TestReconciliar_EmptyInput_NoUpsertCall(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	err := idx.Reconciliar(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, rec.upsertBatches)
	assert.Empty(t, rec.ensureCalls, "empty input should not even ensure the index config")
}

func TestReconciliar_PropagatesUpsertError(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("boom")
	rec := &recorder{upsertErr: wantErr}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	err := idx.Reconciliar(context.Background(), []outbound.VentaSearchDoc{{ID: uuid.New()}})
	require.Error(t, err)
	assert.ErrorIs(t, err, wantErr)
}

// ── EnsureIndex-before-upsert (settings race fix) ──────────────────────────
//
// See .superpowers/sdd/fix-settings-race-brief.md: a UpsertDocs call that
// auto-creates the index leaves it with default (empty) filterable/sortable
// settings, breaking every filtered/sorted search. Reconciliar must ensure
// the index's full config BEFORE every upsert, unconditionally, every tick.

func TestReconciliar_EnsuresIndexConfigBeforeUpsert(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "my-ventas")

	err := idx.Reconciliar(context.Background(), []outbound.VentaSearchDoc{{ID: uuid.New()}})
	require.NoError(t, err)

	require.Len(t, rec.ensureCalls, 1)
	assert.Equal(t, "my-ventas", rec.ensureCalls[0].UID)
	assert.Equal(t, ventsearchmeili.DefaultIndexConfig("my-ventas"), rec.ensureCalls[0])
	assert.Equal(t, []string{"ensure", "upsert"}, rec.calls, "EnsureIndex must run before UpsertDocs")
}

func TestReconciliar_PropagatesEnsureIndexError_DoesNotUpsert(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("meili down")
	rec := &recorder{ensureErr: wantErr}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	err := idx.Reconciliar(context.Background(), []outbound.VentaSearchDoc{{ID: uuid.New()}})
	require.ErrorIs(t, err, wantErr)
	assert.Empty(t, rec.upsertBatches, "must not upsert when the index could not be configured")
}

func TestReconciliar_CallsEnsureIndexOnEveryTick(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	doc := outbound.VentaSearchDoc{ID: uuid.New()}
	require.NoError(t, idx.Reconciliar(context.Background(), []outbound.VentaSearchDoc{doc}))
	require.NoError(t, idx.Reconciliar(context.Background(), []outbound.VentaSearchDoc{doc}))

	assert.Len(t, rec.ensureCalls, 2,
		"Reconciliar must re-ensure the index config unconditionally on every tick (self-healing)")
}

// ── IndexarUno ────────────────────────────────────────────────────────────

func TestIndexarUno_UpsertsSingleDoc(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	id := uuid.New()
	doc := outbound.VentaSearchDoc{ID: id, NombreCliente: "ANA GOMEZ"}

	err := idx.IndexarUno(context.Background(), doc)
	require.NoError(t, err)
	require.Len(t, rec.upsertBatches, 1)
	require.Len(t, rec.upsertBatches[0], 1)
	assert.Equal(t, id.String(), rec.upsertBatches[0][0].ID)
	assert.Equal(t, "ANA GOMEZ", rec.upsertBatches[0][0].NombreCliente)
	assert.Equal(t, "ventas", rec.indexUID)
}

func TestIndexarUno_PropagatesUpsertError(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("upsert failed")
	rec := &recorder{upsertErr: wantErr}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	err := idx.IndexarUno(context.Background(), outbound.VentaSearchDoc{ID: uuid.New()})
	require.Error(t, err)
	assert.ErrorIs(t, err, wantErr)
}

// ── IndexarUno: ensure-index-once guard (settings race fix) ───────────────

func TestIndexarUno_EnsuresIndexConfigBeforeFirstUpsert(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	err := idx.IndexarUno(context.Background(), outbound.VentaSearchDoc{ID: uuid.New()})
	require.NoError(t, err)
	require.Len(t, rec.ensureCalls, 1)
	assert.Equal(t, []string{"ensure", "upsert"}, rec.calls, "EnsureIndex must run before the first UpsertDocs")
}

func TestIndexarUno_SkipsEnsureIndexAfterFirstSuccess(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	require.NoError(t, idx.IndexarUno(context.Background(), outbound.VentaSearchDoc{ID: uuid.New()}))
	require.NoError(t, idx.IndexarUno(context.Background(), outbound.VentaSearchDoc{ID: uuid.New()}))
	require.NoError(t, idx.IndexarUno(context.Background(), outbound.VentaSearchDoc{ID: uuid.New()}))

	assert.Len(t, rec.ensureCalls, 1,
		"once configured, subsequent IndexarUno calls must not re-apply settings on every event")
	assert.Len(t, rec.upsertBatches, 3)
}

func TestIndexarUno_PropagatesEnsureIndexError_DoesNotUpsert(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("meili down")
	rec := &recorder{ensureErr: wantErr}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	err := idx.IndexarUno(context.Background(), outbound.VentaSearchDoc{ID: uuid.New()})
	require.ErrorIs(t, err, wantErr)
	assert.Empty(t, rec.upsertBatches)
}

func TestIndexarUno_RetriesEnsureIndexAfterFailure(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("meili down")
	rec := &recorder{ensureErr: wantErr}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	err := idx.IndexarUno(context.Background(), outbound.VentaSearchDoc{ID: uuid.New()})
	require.Error(t, err)

	// A transient failure must not permanently wedge the guard: the NEXT
	// call retries EnsureIndex instead of assuming the index is configured.
	rec.ensureErr = nil
	err = idx.IndexarUno(context.Background(), outbound.VentaSearchDoc{ID: uuid.New()})
	require.NoError(t, err)

	assert.Len(t, rec.ensureCalls, 2)
	assert.Len(t, rec.upsertBatches, 1)
}

func TestIndexarUno_SkipsEnsureIndexWhenReconciliarAlreadyConfigured(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	require.NoError(t, idx.Reconciliar(context.Background(), []outbound.VentaSearchDoc{{ID: uuid.New()}}))
	require.Len(t, rec.ensureCalls, 1, "sanity: Reconciliar configured the index")

	require.NoError(t, idx.IndexarUno(context.Background(), outbound.VentaSearchDoc{ID: uuid.New()}))

	assert.Len(t, rec.ensureCalls, 1,
		"IndexarUno must reuse the config already applied by Reconciliar (shared guard)")
}

// ── Eliminar ──────────────────────────────────────────────────────────────

func TestEliminar_DeletesByID(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	id := uuid.New()
	err := idx.Eliminar(context.Background(), id)
	require.NoError(t, err)
	require.Len(t, rec.deleteCalls, 1)
	assert.Equal(t, []string{id.String()}, rec.deleteCalls[0])
	assert.Equal(t, "ventas", rec.indexUID)
}

func TestEliminar_PropagatesDeleteError(t *testing.T) {
	t.Parallel()
	wantErr := errors.New("delete failed")
	rec := &recorder{deleteErr: wantErr}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	err := idx.Eliminar(context.Background(), uuid.New())
	require.Error(t, err)
	assert.ErrorIs(t, err, wantErr)
}

// ── Buscar ────────────────────────────────────────────────────────────────

func rawHit(t *testing.T, id string) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(map[string]string{"id": id})
	require.NoError(t, err)
	return b
}

func TestBuscar_MapsHitsToOrderedIDs(t *testing.T) {
	t.Parallel()
	id1, id2 := uuid.New(), uuid.New()
	rec := &recorder{
		searchResult: platformmeili.SearchResult{
			Hits:               []json.RawMessage{rawHit(t, id1.String()), rawHit(t, id2.String())},
			EstimatedTotalHits: 2,
		},
	}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	result, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{id1, id2}, result.IDs)
	assert.Equal(t, 2, result.Total)
	assert.Equal(t, "ventas", rec.indexUID)
}

func TestBuscar_ClampsTotalToMaxTotalHitsVentas(t *testing.T) {
	t.Parallel()
	rec := &recorder{
		searchResult: platformmeili.SearchResult{
			Hits:               nil,
			EstimatedTotalHits: outbound.MaxTotalHitsVentas + 1000,
		},
	}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	result, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.NoError(t, err)
	assert.Equal(t, outbound.MaxTotalHitsVentas, result.Total)
}

func TestBuscar_EmptyHits_ReturnsEmptyIDs(t *testing.T) {
	t.Parallel()
	rec := &recorder{
		searchResult: platformmeili.SearchResult{Hits: nil, EstimatedTotalHits: 0},
	}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	result, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.NoError(t, err)
	assert.Empty(t, result.IDs)
	assert.Equal(t, 0, result.Total)
}

func TestBuscar_NotConfigured_ReturnsServiceUnavailable(t *testing.T) {
	t.Parallel()
	rec := &recorder{searchErr: platformmeili.ErrMeilisearchNotConfigured}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	_, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.Error(t, err)
	var appErr *apperror.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.KindServiceUnavailable, appErr.Kind)
}

func TestBuscar_Transient_ReturnsServiceUnavailable(t *testing.T) {
	t.Parallel()
	rec := &recorder{searchErr: platformmeili.ErrMeilisearchTransient}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	_, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.Error(t, err)
	var appErr *apperror.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.KindServiceUnavailable, appErr.Kind)
}

func TestBuscar_OtherError_ReturnsInternal(t *testing.T) {
	t.Parallel()
	rec := &recorder{searchErr: errors.New("boom")}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	_, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.Error(t, err)
	var appErr *apperror.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.KindInternal, appErr.Kind)
}

func TestBuscar_MalformedHit_ReturnsInternal(t *testing.T) {
	t.Parallel()
	rec := &recorder{
		searchResult: platformmeili.SearchResult{
			Hits: []json.RawMessage{json.RawMessage(`{"id": "not-a-uuid"}`)},
		},
	}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	_, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.Error(t, err)
	var appErr *apperror.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.KindInternal, appErr.Kind)
}

func TestBuscar_PassesQueryOffsetLimit(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	_, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{
		Q:      "juan",
		Offset: 20,
		Limit:  10,
	})
	require.NoError(t, err)
	assert.Equal(t, "juan", rec.searchParams.Query)
	assert.Equal(t, int64(20), rec.searchParams.Offset)
	assert.Equal(t, int64(10), rec.searchParams.Limit)
}

// TestReconciliar_NuncaBorraDocsDeArchivo (spec 5.2) is a pinning test: the
// current code already never deletes during Reconciliar, so it passes from the
// start. Its red is demonstrated in Task 16 Step 4(e).
func TestReconciliar_NuncaBorraDocsDeArchivo(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	err := idx.Reconciliar(context.Background(), []outbound.VentaSearchDoc{
		{ID: uuid.New(), Origen: "app"},
	})
	require.NoError(t, err)
	assert.Empty(t, rec.deleteCalls, "Reconciliar must never delete documents")

	// Positive control: the recorder does register a delete when one happens.
	require.NoError(t, idx.Eliminar(context.Background(), uuid.New()))
	assert.Len(t, rec.deleteCalls, 1)
}

// ── Buscar: origen, coincidencias y conteos (Task 10) ─────────────────────

func TestBuildFilter_Origen(t *testing.T) {
	t.Parallel()
	build := ventsearchmeili.BuildFilterForTest

	assert.Contains(t, build(outbound.VentasSearchQuery{Origen: "archivo"}), `origen = "archivo"`)
	assert.Contains(t, build(outbound.VentasSearchQuery{Origen: "app"}), `origen != "archivo"`)

	conSituacion := build(outbound.VentasSearchQuery{Situacion: strp("revisada"), Origen: "archivo"})
	assert.NotContains(t, conSituacion, `origen != "archivo"`)
	assert.Contains(t, conSituacion, `situacion = "revisada"`)
	assert.Contains(t, conSituacion, `origen = "archivo"`,
		"the explicit origen clause plus situacion yields an empty result by construction")

	assert.NotContains(t, build(outbound.VentasSearchQuery{}), "origen")
	// Guard unchanged.
	assert.Contains(t, build(outbound.VentasSearchQuery{}), `situacion != "cancelada"`)
}

// The contract exclusion (Situacion/Sincronizacion/Estado/ClienteID ⇒ no
// Archivo) is applied to the filter Buscar sends; buildFilter alone keeps its
// historical shape so the pre-existing exact-filter tests stay valid.
func TestBuscar_FiltrosDeContratoExcluyenArchivo(t *testing.T) {
	t.Parallel()
	casos := map[string]outbound.VentasSearchQuery{
		"situacion":      {Situacion: strp("revisada")},
		"sincronizacion": {Sincronizacion: strp("aplicada")},
		"estado":         {Estado: strp("active")},
		"cliente_id":     {ClienteID: intp(5)},
		"origen_app":     {Origen: "app"},
	}
	for nombre, q := range casos {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			rec := &recorder{}
			idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")
			_, err := idx.Buscar(context.Background(), q)
			require.NoError(t, err)
			assert.Contains(t, rec.searchParams.Filter, `origen != "archivo"`)
			assert.NotContains(t, rec.searchParams.Filter, `origen = "archivo"`)
		})
	}

	t.Run("archivo_con_situacion_no_niega_origen", func(t *testing.T) {
		t.Parallel()
		rec := &recorder{}
		idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")
		_, err := idx.Buscar(context.Background(),
			outbound.VentasSearchQuery{Situacion: strp("revisada"), Origen: "archivo"})
		require.NoError(t, err)
		assert.Contains(t, rec.searchParams.Filter, `origen = "archivo"`)
		assert.Contains(t, rec.searchParams.Filter, `situacion = "revisada"`)
		assert.NotContains(t, rec.searchParams.Filter, `origen != "archivo"`)
	})

	t.Run("sin_filtros_sin_origen", func(t *testing.T) {
		t.Parallel()
		rec := &recorder{}
		idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")
		_, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{TipoVenta: strp("CREDITO")})
		require.NoError(t, err)
		assert.NotContains(t, rec.searchParams.Filter, "origen")
	})
}

// esConteo identifies the count request: the main request never asks facets.
func esConteo(p platformmeili.SearchParams) bool {
	return len(p.Facets) > 0
}

func TestBuscar_ConteosSiempreEnPeticionAparte(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	rec := &recorder{}
	rec.searchFn = func(_ context.Context, p platformmeili.SearchParams) (platformmeili.SearchResult, error) {
		if esConteo(p) {
			return platformmeili.SearchResult{
				FacetDistribution: map[string]map[string]int64{"origen": {"app": 7, "archivo": 3}},
			}, nil
		}
		return platformmeili.SearchResult{Hits: []json.RawMessage{rawHit(t, id.String())}, EstimatedTotalHits: 1}, nil
	}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	res, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{
		Q: "juan", TipoVenta: strp("CREDITO"), Origen: "archivo", Limit: 20,
	})
	require.NoError(t, err)
	require.Len(t, rec.searchCalls, 2)

	principal, conteo := rec.searchParams, rec.conteoParams
	assert.Nil(t, principal.Facets, "the main search never asks for facets")
	assert.Equal(t, int64(20), principal.Limit)
	assert.Contains(t, principal.Filter, `origen = "archivo"`)

	assert.Equal(t, int64(0), conteo.Limit)
	assert.Equal(t, []string{"origen"}, conteo.Facets)
	assert.Equal(t, "juan", conteo.Query)
	assert.NotContains(t, conteo.Filter, "origen")
	assert.Contains(t, conteo.Filter, `tipo_venta = "CREDITO"`)
	assert.Contains(t, conteo.Filter, `situacion != "cancelada"`)
	assert.Empty(t, conteo.AttributesToHighlight)

	require.NotNil(t, res.ConteoOrigen)
	assert.Equal(t, outbound.ConteoOrigen{App: 7, Archivo: 3}, *res.ConteoOrigen)
	assert.Equal(t, []uuid.UUID{id}, res.IDs)
}

func TestBuscar_ConteosSinFiltroDeContratoNiOrigen(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")
	_, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{Situacion: strp("revisada")})
	require.NoError(t, err)
	require.Len(t, rec.searchCalls, 2)
	assert.NotContains(t, rec.conteoParams.Filter, "origen")
	assert.Contains(t, rec.conteoParams.Filter, `situacion = "revisada"`)
}

func TestBuscar_PeticionDeConteosFalla_NoRompeLaBusqueda(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	rec := &recorder{}
	rec.searchFn = func(_ context.Context, p platformmeili.SearchParams) (platformmeili.SearchResult, error) {
		if esConteo(p) {
			return platformmeili.SearchResult{}, errors.New("facet boom")
		}
		return platformmeili.SearchResult{Hits: []json.RawMessage{rawHit(t, id.String())}, EstimatedTotalHits: 1}, nil
	}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	res, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{Q: "juan"})
	require.NoError(t, err)
	assert.Nil(t, res.ConteoOrigen)
	assert.Equal(t, []uuid.UUID{id}, res.IDs)
	require.Len(t, res.Hits, 1)
	assert.Equal(t, 1, res.Total)
}

func formattedHit(t *testing.T, id, origen string, formatted map[string]any) json.RawMessage {
	t.Helper()
	m := map[string]any{"id": id, "_formatted": formatted}
	if origen != "" {
		m["origen"] = origen
	}
	b, err := json.Marshal(m)
	require.NoError(t, err)
	return b
}

const (
	pre  = platformmeili.HighlightPreTag
	post = platformmeili.HighlightPostTag
)

func TestBuscar_HitsLlevanOrigenYCoincidencias(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	rec := &recorder{searchResult: platformmeili.SearchResult{
		Hits: []json.RawMessage{formattedHit(t, id.String(), "app", map[string]any{
			"id":             id.String(),
			"nombre_cliente": pre + "JUAN" + post + " PEREZ",
			"telefono":       "5551234567",
			"direccion":      "CALLE 5",
			"precio_total":   1500.5,
		})},
		EstimatedTotalHits: 1,
	}}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	res, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{Q: "juan"})
	require.NoError(t, err)
	require.Len(t, res.Hits, 1)
	h := res.Hits[0]
	assert.Equal(t, id, h.ID)
	assert.Equal(t, "app", h.Origen)
	require.Len(t, h.Coincidencias, 1, "only fields with a matching segment")
	c := h.Coincidencias[0]
	assert.Equal(t, "cliente", c.Campo)
	assert.Equal(t, []outbound.Segmento{{Texto: "JUAN", Coincide: true}, {Texto: " PEREZ"}}, c.Segmentos)
	assert.False(t, c.Aproximada)
	assert.False(t, c.Recortado)
	assert.Nil(t, h.AproximadaDetalle)
}

func TestBuscar_CoincidenciaAproximadaYOrdenDeCampos(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	rec := &recorder{searchResult: platformmeili.SearchResult{
		Hits: []json.RawMessage{formattedHit(t, id.String(), "archivo", map[string]any{
			"articulos":      "… ROPERO " + pre + "Gracia" + post + " · BASE …",
			"nombre_cliente": "ANA " + pre + "Gracia" + post,
			"folio":          "ABC-1",
		})},
	}}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	res, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{Q: "garcia"})
	require.NoError(t, err)
	require.Len(t, res.Hits, 1)
	h := res.Hits[0]
	assert.Equal(t, "archivo", h.Origen)
	require.Len(t, h.Coincidencias, 2)
	assert.Equal(t, "cliente", h.Coincidencias[0].Campo, "searchableAttributes order")
	assert.Equal(t, "articulos", h.Coincidencias[1].Campo)
	assert.True(t, h.Coincidencias[0].Aproximada)
	assert.False(t, h.Coincidencias[0].Recortado)
	assert.True(t, h.Coincidencias[1].Recortado)
	require.NotNil(t, h.AproximadaDetalle)
	assert.Equal(t, "Escribiste “garcia” · se encontró “Gracia”", *h.AproximadaDetalle)
}

func TestBuscar_HitsParalelosAIDs(t *testing.T) {
	t.Parallel()
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	hits := make([]json.RawMessage, 0, len(ids))
	for _, id := range ids {
		hits = append(hits, rawHit(t, id.String()))
	}
	rec := &recorder{searchResult: platformmeili.SearchResult{Hits: hits}}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	res, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.NoError(t, err)
	require.Len(t, res.Hits, len(res.IDs))
	for i := range res.IDs {
		assert.Equal(t, res.IDs[i], res.Hits[i].ID)
	}
	assert.Equal(t, ids, res.IDs)
}

func TestBuscar_SinQ_CoincidenciasVaciasNoNil(t *testing.T) {
	t.Parallel()
	rec := &recorder{searchResult: platformmeili.SearchResult{
		Hits: []json.RawMessage{rawHit(t, uuid.NewString())},
	}}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	res, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.NoError(t, err)
	require.Len(t, res.Hits, 1)
	assert.NotNil(t, res.Hits[0].Coincidencias)
	assert.Empty(t, res.Hits[0].Coincidencias)
	assert.Empty(t, rec.searchParams.AttributesToHighlight, "no highlight without a query")
	assert.Empty(t, rec.searchParams.AttributesToCrop)
}

func TestBuscar_PeticionConQ_PideHighlightConMarcadoresPrivados(t *testing.T) {
	t.Parallel()
	rec := &recorder{}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	_, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{Q: "juan"})
	require.NoError(t, err)
	p := rec.searchParams
	assert.Equal(t, []string{"nombre_cliente", "telefono", "folio", "direccion", "articulos"}, p.AttributesToHighlight)
	assert.Equal(t, platformmeili.HighlightPreTag, p.HighlightPreTag)
	assert.Equal(t, platformmeili.HighlightPostTag, p.HighlightPostTag)
	assert.Equal(t, "\ue000", p.HighlightPreTag)
	assert.Equal(t, "\ue001", p.HighlightPostTag)
	assert.Equal(t, []string{"direccion", "articulos"}, p.AttributesToCrop)
	assert.Equal(t, int64(8), p.CropLength)
	assert.Equal(t, platformmeili.DefaultCropMarker, p.CropMarker)
	assert.Nil(t, p.Facets)
}

func TestBuscar_DocSinOrigenEsApp(t *testing.T) {
	t.Parallel()
	rec := &recorder{searchResult: platformmeili.SearchResult{
		Hits: []json.RawMessage{rawHit(t, uuid.NewString())},
	}}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	res, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.NoError(t, err)
	require.Len(t, res.Hits, 1)
	assert.Equal(t, "app", res.Hits[0].Origen)
}

// R14: Archivo documents live in the shared index under the id
// "archivo-<lowercase uuid>"; app documents keep the bare uuid.
func TestBuscar_IDConPrefijoArchivo_SeQuitaYOrigenArchivo(t *testing.T) {
	t.Parallel()
	archivoID, appID := uuid.New(), uuid.New()
	rec := &recorder{searchResult: platformmeili.SearchResult{
		Hits: []json.RawMessage{
			formattedHit(t, "archivo-"+archivoID.String(), "archivo", nil),
			formattedHit(t, appID.String(), "app", nil),
		},
	}}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	res, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{archivoID, appID}, res.IDs)
	require.Len(t, res.Hits, 2)
	assert.Equal(t, archivoID, res.Hits[0].ID)
	assert.Equal(t, "archivo", res.Hits[0].Origen)
	assert.Equal(t, appID, res.Hits[1].ID)
	assert.Equal(t, "app", res.Hits[1].Origen)
}

func TestBuscar_IDConPrefijoArchivo_GanaAlCampoOrigen(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	rec := &recorder{searchResult: platformmeili.SearchResult{
		Hits: []json.RawMessage{formattedHit(t, "archivo-"+id.String(), "app", nil)},
	}}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	res, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	require.NoError(t, err)
	require.Len(t, res.Hits, 1)
	assert.Equal(t, id, res.Hits[0].ID)
	assert.Equal(t, "archivo", res.Hits[0].Origen, "the id prefix wins over a disagreeing origen field")
}

func TestBuscar_IDArchivoMalformado_ReturnsInternal(t *testing.T) {
	t.Parallel()
	rec := &recorder{searchResult: platformmeili.SearchResult{
		Hits: []json.RawMessage{json.RawMessage(`{"id": "archivo-not-a-uuid"}`)},
	}}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	_, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{})
	var appErr *apperror.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.KindInternal, appErr.Kind)
}

// The count request runs in parallel with the main one: the main request
// waits until the count has started. A sequential implementation never
// starts the count before the main returns, so it would time out here.
func TestBuscar_ConteoCorreEnParaleloConLaPrincipal(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	conteoEmpezo := make(chan struct{})
	rec := &recorder{}
	rec.searchFn = func(_ context.Context, p platformmeili.SearchParams) (platformmeili.SearchResult, error) {
		if esConteo(p) {
			close(conteoEmpezo)
			return platformmeili.SearchResult{
				FacetDistribution: map[string]map[string]int64{"origen": {"app": 1}},
			}, nil
		}
		select {
		case <-conteoEmpezo:
		case <-time.After(5 * time.Second):
			return platformmeili.SearchResult{}, errors.New("count request did not run in parallel")
		}
		return platformmeili.SearchResult{Hits: []json.RawMessage{rawHit(t, id.String())}}, nil
	}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	res, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{Q: "juan"})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{id}, res.IDs)
	require.NotNil(t, res.ConteoOrigen)
	assert.Equal(t, 1, res.ConteoOrigen.App)
}

// When the main request fails Buscar returns its error without waiting for
// the count, and the in-flight count is cancelled (no leaked goroutine).
func TestBuscar_PrincipalFalla_CancelaElConteo(t *testing.T) {
	t.Parallel()
	conteoCancelado := make(chan struct{})
	rec := &recorder{}
	rec.searchFn = func(ctx context.Context, p platformmeili.SearchParams) (platformmeili.SearchResult, error) {
		if esConteo(p) {
			<-ctx.Done()
			close(conteoCancelado)
			return platformmeili.SearchResult{}, ctx.Err()
		}
		return platformmeili.SearchResult{}, platformmeili.ErrMeilisearchTransient
	}
	idx := ventsearchmeili.NewMeilisearchVentaSearchIndexForTest(rec, "ventas")

	_, err := idx.Buscar(context.Background(), outbound.VentasSearchQuery{Q: "juan"})
	var appErr *apperror.Error
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, apperror.KindServiceUnavailable, appErr.Kind)

	select {
	case <-conteoCancelado:
	case <-time.After(5 * time.Second):
		t.Fatal("the count request was not cancelled after the main request failed")
	}
}
