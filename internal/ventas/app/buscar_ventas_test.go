//nolint:misspell // domain vocabulary is Spanish (ventas) per project convention.
package app_test

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/ventas/app"
	"github.com/abdimuy/msp-api/internal/ventas/ports/outbound"
)

// ─── Validation ─────────────────────────────────────────────────────────────

func TestBuscarVentas_Validation(t *testing.T) {
	t.Parallel()

	t.Run("rejects_invalid_sort_by", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{SortBy: "no_existe"})
		require.ErrorIs(t, err, app.ErrVentaSortByInvalido)
	})

	t.Run("rejects_invalid_sort_order", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{SortOrder: "sideways"})
		require.ErrorIs(t, err, app.ErrVentaSortOrderInvalido)
	})

	t.Run("accepts_empty_sort_fields", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{})
		require.NoError(t, err)
	})

	t.Run("accepts_every_allowed_sort_by", func(t *testing.T) {
		t.Parallel()
		for _, sb := range []string{"fecha_venta", "precio_total", "nombre_cliente"} {
			h := newHarness(t)
			_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{SortBy: sb, SortOrder: "asc"})
			require.NoError(t, err, "sort_by=%s", sb)
		}
	})
}

// ─── Fallback path (no index wired) ────────────────────────────────────────

func TestBuscarVentas_Fallback(t *testing.T) {
	t.Parallel()

	t.Run("calls_List_with_mapped_filters_and_drops_meili_only_fields", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		h.seedVenta(t)

		desde := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
		hasta := time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC)
		vend := uuid.New()
		clienteID := 123
		zona := 55
		vendedorEmail := "vendedor@example.com"
		precioMin := decimal.NewFromInt(100)

		in := app.BuscarVentasInput{
			Q:                 "buscar algo", // Meili-only, must NOT leak
			Desde:             &desde,
			Hasta:             &hasta,
			VendedorUsuarioID: &vend,
			ClienteID:         &clienteID,
			TipoVenta:         "CONTADO",
			Situacion:         "aprobada",
			Sincronizacion:    "aplicada",
			IncluirCanceladas: true,
			ZonaClienteID:     &zona,          // Meili-only, must NOT leak
			VendedorEmail:     &vendedorEmail, // Meili-only, must NOT leak
			PrecioMin:         &precioMin,     // Meili-only, must NOT leak
			SortBy:            "precio_total", // Meili-only, must NOT leak
			SortOrder:         "desc",
			Cursor:            "some-cursor",
			Limit:             7,
		}

		page, err := h.svc.BuscarVentas(t.Context(), in)
		require.NoError(t, err)
		assert.NotNil(t, page.Items)

		require.Equal(t, 1, h.ventas.ListCalls)
		assert.Equal(t, outbound.ListParams{Cursor: "some-cursor", PageSize: 7}, h.ventas.LastListParams)
		assert.Equal(t, outbound.ListVentasFilters{
			Desde:             &desde,
			Hasta:             &hasta,
			VendedorUsuarioID: &vend,
			ClienteID:         &clienteID,
			TipoVenta:         "CONTADO",
			Situacion:         "aprobada",
			Sincronizacion:    "aplicada",
			IncluirCanceladas: true,
		}, h.ventas.LastListFilters)
	})

	t.Run("repo_error_propagates", func(t *testing.T) {
		t.Parallel()
		h := newHarness(t)
		boom := errors.New("list failed")
		h.ventas.ListErr = boom

		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{})
		require.ErrorIs(t, err, boom)
	})
}

// ─── Meilisearch path (index wired) ────────────────────────────────────────

// buscarHarness extends testHarness with a wired fakeVentaSearchIndex.
type buscarHarness struct {
	*testHarness
	index *fakeVentaSearchIndex
}

func newBuscarHarness(t *testing.T) *buscarHarness {
	t.Helper()
	h := newHarness(t)
	idx := &fakeVentaSearchIndex{}
	h.svc = h.svc.WithSearchIndex(idx)
	return &buscarHarness{testHarness: h, index: idx}
}

func TestBuscarVentas_Meili_QueryBuilding(t *testing.T) {
	t.Parallel()

	t.Run("copies_every_field_pointer_filters_nil_when_unset", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)

		in := app.BuscarVentasInput{Q: "juan perez"}
		_, err := h.svc.BuscarVentas(t.Context(), in)
		require.NoError(t, err)

		got := h.index.LastQuery
		assert.Equal(t, "juan perez", got.Q)
		assert.Nil(t, got.TipoVenta)
		assert.Nil(t, got.Situacion)
		assert.Nil(t, got.Sincronizacion)
		assert.Nil(t, got.ZonaClienteID)
		assert.Nil(t, got.VendedorEmail)
		assert.Nil(t, got.ClienteID)
		assert.Nil(t, got.PrecioMin)
		assert.Nil(t, got.PrecioMax)
		assert.False(t, got.IncluirCanceladas)
		assert.Equal(t, 0, got.Offset)
		assert.Equal(t, 50, got.Limit) // default when Limit <= 0
	})

	t.Run("sets_every_pointer_filter_when_present", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)

		desde := time.Date(2025, 3, 1, 0, 0, 0, 0, time.UTC)
		hasta := time.Date(2025, 4, 1, 0, 0, 0, 0, time.UTC)
		clienteID := 77
		zona := 9
		vendedorEmail := "ana@example.com"
		precioMin := decimal.NewFromInt(500)
		precioMax := decimal.NewFromInt(5000)

		in := app.BuscarVentasInput{
			Desde:             &desde,
			Hasta:             &hasta,
			ClienteID:         &clienteID,
			TipoVenta:         "CREDITO",
			Situacion:         "revisada",
			Sincronizacion:    "pendiente",
			IncluirCanceladas: true,
			ZonaClienteID:     &zona,
			VendedorEmail:     &vendedorEmail,
			PrecioMin:         &precioMin,
			PrecioMax:         &precioMax,
			SortBy:            "nombre_cliente",
			SortOrder:         "asc",
			Cursor:            "o40",
			Limit:             10,
		}
		_, err := h.svc.BuscarVentas(t.Context(), in)
		require.NoError(t, err)

		got := h.index.LastQuery
		require.NotNil(t, got.TipoVenta)
		assert.Equal(t, "CREDITO", *got.TipoVenta)
		require.NotNil(t, got.Situacion)
		assert.Equal(t, "revisada", *got.Situacion)
		require.NotNil(t, got.Sincronizacion)
		assert.Equal(t, "pendiente", *got.Sincronizacion)
		require.NotNil(t, got.ZonaClienteID)
		assert.Equal(t, zona, *got.ZonaClienteID)
		require.NotNil(t, got.VendedorEmail)
		assert.Equal(t, vendedorEmail, *got.VendedorEmail)
		require.NotNil(t, got.ClienteID)
		assert.Equal(t, clienteID, *got.ClienteID)
		require.NotNil(t, got.PrecioMin)
		assert.True(t, precioMin.Equal(*got.PrecioMin))
		require.NotNil(t, got.PrecioMax)
		assert.True(t, precioMax.Equal(*got.PrecioMax))
		assert.True(t, got.IncluirCanceladas)
		assert.Equal(t, got.FechaDesde, &desde)
		assert.Equal(t, got.FechaHasta, &hasta)
		assert.Equal(t, "nombre_cliente", got.SortBy)
		assert.Equal(t, "asc", got.SortOrder)
		assert.Equal(t, 40, got.Offset)
		assert.Equal(t, 10, got.Limit)
	})

	t.Run("clamps_oversized_limit", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Limit: 10_000})
		require.NoError(t, err)
		assert.Equal(t, 500, h.index.LastQuery.Limit)
	})
}

func TestBuscarVentas_Meili_Hydration(t *testing.T) {
	t.Parallel()

	t.Run("findByIDs_called_with_buscar_ids_and_results_reordered", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		id0 := *h.seedVenta(t)
		id1 := *h.seedVenta(t)
		id2 := *h.seedVenta(t)

		// Meili result order deliberately different from insertion order.
		meiliOrder := []uuid.UUID{id2, id0, id1}
		h.index.Result = appResultado(meiliOrder, 3)

		page, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{})
		require.NoError(t, err)

		require.Len(t, h.ventas.FindByIDsCalls, 1)
		assert.ElementsMatch(t, meiliOrder, h.ventas.FindByIDsCalls[0])

		require.Len(t, page.Items, 3)
		gotOrder := make([]uuid.UUID, len(page.Items))
		for i, it := range page.Items {
			require.NotNil(t, it.Venta)
			gotOrder[i] = it.Venta.ID()
		}
		assert.Equal(t, meiliOrder, gotOrder, "hydrated ventas must be reordered to Meili's result order")
	})

	t.Run("indexed_but_missing_id_dropped_without_disordering", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		id0 := *h.seedVenta(t)
		id1 := *h.seedVenta(t)
		ghost := uuid.New() // never persisted — simulates indexed-but-deleted

		meiliOrder := []uuid.UUID{id1, ghost, id0}
		h.index.Result = appResultado(meiliOrder, 3)

		page, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{})
		require.NoError(t, err)

		require.Len(t, page.Items, 2)
		assert.Equal(t, id1, page.Items[0].Venta.ID())
		assert.Equal(t, id0, page.Items[1].Venta.ID())
	})

	t.Run("buscar_error_propagates", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		boom := errors.New("meilisearch down")
		h.index.Err = boom

		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{})
		require.ErrorIs(t, err, boom)
		assert.Empty(t, h.ventas.FindByIDsCalls, "FindByIDs must not be called when Buscar fails")
	})

	t.Run("findByIDs_error_propagates", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		h.index.Result = appResultado([]uuid.UUID{uuid.New()}, 1)
		boom := errors.New("firebird down")
		h.ventas.FindByIDsErr = boom

		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{})
		require.ErrorIs(t, err, boom)
	})
}

func TestBuscarVentas_Meili_NextCursor(t *testing.T) {
	t.Parallel()

	t.Run("more_pages_available", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		ids := []uuid.UUID{*h.seedVenta(t), *h.seedVenta(t)}
		h.index.Result = appResultado(ids, 100)

		page, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Limit: 2})
		require.NoError(t, err)
		assert.Equal(t, "o2", page.NextCursor)
	})

	t.Run("last_page_by_total", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		ids := []uuid.UUID{*h.seedVenta(t), *h.seedVenta(t)}
		h.index.Result = appResultado(ids, 2)

		page, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Limit: 2})
		require.NoError(t, err)
		assert.Empty(t, page.NextCursor)
	})

	t.Run("capped_by_max_total_hits", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		ids := []uuid.UUID{*h.seedVenta(t)}
		// Total is huge (beyond the index cap) but offset+limit already sits at
		// the MaxTotalHitsVentas boundary, so no further cursor should be
		// emitted even though "more" would otherwise exist.
		offset := outbound.MaxTotalHitsVentas - 1
		h.index.Result = appResultado(ids, outbound.MaxTotalHitsVentas+1000)

		page, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{
			Limit:  1,
			Cursor: "o" + strconv.Itoa(offset),
		})
		require.NoError(t, err)
		assert.Empty(t, page.NextCursor)
	})
}

func TestOffsetCursorCodec(t *testing.T) {
	t.Parallel()

	t.Run("round_trips", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		h.index.Result = outbound.VentasSearchResultado{IDs: nil, Total: 1000}
		page, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Limit: 50, Cursor: "o50"})
		require.NoError(t, err)
		assert.Equal(t, 50, h.index.LastQuery.Offset)
		assert.Equal(t, "o100", page.NextCursor)
	})

	t.Run("empty_cursor_is_offset_zero", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{})
		require.NoError(t, err)
		assert.Equal(t, 0, h.index.LastQuery.Offset)
	})

	t.Run("malformed_cursor_rejected", func(t *testing.T) {
		t.Parallel()
		h := newBuscarHarness(t)
		for _, bad := range []string{"garbage", "o", "o-5", "oxyz", "x5"} {
			_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Cursor: bad})
			require.ErrorIs(t, err, app.ErrVentaCursorInvalido, "cursor=%q", bad)
		}
	})
}

// ─── Origen app + archivo ───────────────────────────────────────────────────

// fakeArchivoResumenReader is an in-memory outbound.ArchivoResumenReader. It
// returns the configured resúmenes for the requested ids (ids it does not
// know are simply absent) and records every call.
type fakeArchivoResumenReader struct {
	mu    sync.Mutex
	Data  map[uuid.UUID]outbound.ArchivoResumen
	Err   error
	Calls [][]uuid.UUID
}

func (f *fakeArchivoResumenReader) Resumenes(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]outbound.ArchivoResumen, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Calls = append(f.Calls, append([]uuid.UUID{}, ids...))
	if f.Err != nil {
		return nil, f.Err
	}
	out := make(map[uuid.UUID]outbound.ArchivoResumen, len(ids))
	for _, id := range ids {
		if r, ok := f.Data[id]; ok {
			out[id] = r
		}
	}
	return out, nil
}

// appResultado builds an index result whose every hit is origen "app", with
// Hits parallel to IDs as the port contract requires.
func appResultado(ids []uuid.UUID, total int) outbound.VentasSearchResultado {
	hits := make([]outbound.VentaSearchHit, len(ids))
	for i, id := range ids {
		hits[i] = outbound.VentaSearchHit{ID: id, Origen: app.OrigenApp, Coincidencias: []outbound.Coincidencia{}}
	}
	return outbound.VentasSearchResultado{IDs: ids, Hits: hits, Total: total}
}

// mixedResultado builds an index result from (id, origen) pairs.
func mixedResultado(total int, hits ...outbound.VentaSearchHit) outbound.VentasSearchResultado {
	ids := make([]uuid.UUID, len(hits))
	for i, h := range hits {
		ids[i] = h.ID
		if h.Coincidencias == nil {
			hits[i].Coincidencias = []outbound.Coincidencia{}
		}
	}
	return outbound.VentasSearchResultado{IDs: ids, Hits: hits, Total: total}
}

func TestBuscarVentas_OrigenInvalido(t *testing.T) {
	t.Parallel()
	for _, withIndex := range []bool{false, true} {
		h := newHarness(t)
		if withIndex {
			h.svc = h.svc.WithSearchIndex(&fakeVentaSearchIndex{})
		}
		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Origen: "x"})
		require.ErrorIs(t, err, app.ErrVentaOrigenInvalido, "withIndex=%v", withIndex)
	}
	for _, ok := range []string{"", "todas", "app", "archivo"} {
		h := newBuscarHarness(t)
		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Origen: ok})
		require.NoError(t, err, "origen=%q", ok)
	}
}

func TestBuscarVentas_Mezcla_PreservaOrdenDeRelevancia(t *testing.T) {
	t.Parallel()
	h := newBuscarHarness(t)
	a := *h.seedVenta(t)
	c := *h.seedVenta(t)
	b := uuid.New()
	reader := &fakeArchivoResumenReader{Data: map[uuid.UUID]outbound.ArchivoResumen{
		b: {ID: b, NombreCliente: "Rosa María Hernández", PrecioTotal: decimal.NewFromInt(4500)},
	}}
	h.svc = h.svc.WithArchivoResumenes(reader)

	detalle := "Escribiste “garcia” · se encontró “Gracia”"
	coinB := []outbound.Coincidencia{{Campo: "cliente", Segmentos: []outbound.Segmento{{Texto: "Rosa", Coincide: true}}}}
	h.index.Result = mixedResultado(3,
		outbound.VentaSearchHit{ID: a, Origen: "app"},
		outbound.VentaSearchHit{ID: b, Origen: "archivo", Coincidencias: coinB, AproximadaDetalle: &detalle},
		outbound.VentaSearchHit{ID: c, Origen: "app"},
	)

	res, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Q: "rosa"})
	require.NoError(t, err)
	require.Len(t, res.Items, 3)

	assert.Equal(t, "app", res.Items[0].Origen)
	require.NotNil(t, res.Items[0].Venta)
	assert.Equal(t, a, res.Items[0].Venta.ID())
	assert.Nil(t, res.Items[0].Archivo)
	assert.NotNil(t, res.Items[0].Coincidencias)

	assert.Equal(t, "archivo", res.Items[1].Origen)
	assert.Nil(t, res.Items[1].Venta)
	require.NotNil(t, res.Items[1].Archivo)
	assert.Equal(t, b, res.Items[1].Archivo.ID)
	assert.Equal(t, "Rosa María Hernández", res.Items[1].Archivo.NombreCliente)
	assert.Equal(t, coinB, res.Items[1].Coincidencias)
	require.NotNil(t, res.Items[1].AproximadaDetalle)
	assert.Equal(t, detalle, *res.Items[1].AproximadaDetalle)

	assert.Equal(t, "app", res.Items[2].Origen)
	require.NotNil(t, res.Items[2].Venta)
	assert.Equal(t, c, res.Items[2].Venta.ID())

	// Each origen is hydrated only with its own ids.
	require.Len(t, h.ventas.FindByIDsCalls, 1)
	assert.ElementsMatch(t, []uuid.UUID{a, c}, h.ventas.FindByIDsCalls[0])
	require.Len(t, reader.Calls, 1)
	assert.Equal(t, []uuid.UUID{b}, reader.Calls[0])
}

func TestBuscarVentas_IdHuerfanoDelIndiceSeDescarta(t *testing.T) {
	t.Parallel()
	h := newBuscarHarness(t)
	a := *h.seedVenta(t)
	b := uuid.New()
	ghostApp := uuid.New()
	ghostArchivo := uuid.New()
	h.svc = h.svc.WithArchivoResumenes(&fakeArchivoResumenReader{Data: map[uuid.UUID]outbound.ArchivoResumen{
		b: {ID: b},
	}})
	h.index.Result = mixedResultado(100,
		outbound.VentaSearchHit{ID: ghostApp, Origen: "app"},
		outbound.VentaSearchHit{ID: a, Origen: "app"},
		outbound.VentaSearchHit{ID: ghostArchivo, Origen: "archivo"},
		outbound.VentaSearchHit{ID: b, Origen: "archivo"},
	)

	res, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Limit: 4})
	require.NoError(t, err)
	require.Len(t, res.Items, 2)
	assert.Equal(t, a, res.Items[0].Venta.ID())
	assert.Equal(t, b, res.Items[1].Archivo.ID)
	// The cursor advances by the page the index returned (4), not by the 2
	// items that survived hydration — otherwise the next page would repeat
	// hits (P13).
	assert.Equal(t, "o4", res.NextCursor)

	// Last page by total: the index returned all 4 remaining hits, so no
	// cursor — counting the 2 survivors instead would wrongly emit one.
	h.index.Result.Total = 4
	res, err = h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Limit: 4})
	require.NoError(t, err)
	assert.Empty(t, res.NextCursor)
}

func TestBuscarVentas_SinLectorDeArchivo_HitsDeArchivoSeDescartan(t *testing.T) {
	t.Parallel()
	h := newBuscarHarness(t)
	a := *h.seedVenta(t)
	h.index.Result = mixedResultado(2,
		outbound.VentaSearchHit{ID: uuid.New(), Origen: "archivo"},
		outbound.VentaSearchHit{ID: a, Origen: "app"},
	)

	res, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{})
	require.NoError(t, err)
	require.Len(t, res.Items, 1)
	assert.Equal(t, "app", res.Items[0].Origen)
	assert.Equal(t, a, res.Items[0].Venta.ID())
}

func TestBuscarVentas_FalloDeArchivo_EnTodasDegradaAOrigenApp(t *testing.T) {
	t.Parallel()
	for _, origen := range []string{"", "todas"} {
		h := newBuscarHarness(t)
		a := *h.seedVenta(t)
		c := *h.seedVenta(t)
		h.svc = h.svc.WithArchivoResumenes(&fakeArchivoResumenReader{Err: errors.New("archivo down")})
		conteo := &outbound.ConteoOrigen{App: 2, Archivo: 1}
		h.index.Result = mixedResultado(100,
			outbound.VentaSearchHit{ID: a, Origen: "app"},
			outbound.VentaSearchHit{ID: uuid.New(), Origen: "archivo"},
			outbound.VentaSearchHit{ID: c, Origen: "app"},
		)
		h.index.Result.ConteoOrigen = conteo

		res, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Origen: origen, Limit: 3})
		require.NoError(t, err, "origen=%q: Archivo must never break the app list (R17)", origen)
		require.Len(t, res.Items, 2)
		assert.Equal(t, a, res.Items[0].Venta.ID())
		assert.Equal(t, c, res.Items[1].Venta.ID())
		assert.Equal(t, "o3", res.NextCursor)
		assert.Equal(t, conteo, res.ConteoOrigen)
	}
}

func TestBuscarVentas_FalloDeArchivo_EnOrigenArchivoDevuelveError(t *testing.T) {
	t.Parallel()
	h := newBuscarHarness(t)
	boom := errors.New("archivo down")
	h.svc = h.svc.WithArchivoResumenes(&fakeArchivoResumenReader{Err: boom})
	h.index.Result = mixedResultado(1, outbound.VentaSearchHit{ID: uuid.New(), Origen: "archivo"})

	_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Origen: "archivo"})
	require.ErrorIs(t, err, boom)
}

func TestBuscarVentas_Meili_CoincidenciasNilSeVuelvenVacias(t *testing.T) {
	t.Parallel()
	h := newBuscarHarness(t)
	a := *h.seedVenta(t)
	h.index.Result = outbound.VentasSearchResultado{
		IDs:   []uuid.UUID{a},
		Hits:  []outbound.VentaSearchHit{{ID: a, Origen: "app", Coincidencias: nil}},
		Total: 1,
	}

	res, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{})
	require.NoError(t, err)
	require.Len(t, res.Items, 1)
	assert.NotNil(t, res.Items[0].Coincidencias)
	assert.Empty(t, res.Items[0].Coincidencias)
}

func TestBuscarVentas_PasaOrigenYFiltrosAlIndice(t *testing.T) {
	t.Parallel()
	h := newBuscarHarness(t)
	_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Origen: "archivo", Situacion: "aprobada"})
	require.NoError(t, err)
	assert.Equal(t, "archivo", h.index.LastQuery.Origen)
	require.NotNil(t, h.index.LastQuery.Situacion)
	assert.Equal(t, "aprobada", *h.index.LastQuery.Situacion)

	for in, want := range map[string]string{"": "", "todas": "", "app": "app"} {
		h := newBuscarHarness(t)
		_, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Origen: in})
		require.NoError(t, err)
		assert.Equal(t, want, h.index.LastQuery.Origen, "origen=%q", in)
	}
}

func TestBuscarVentas_Fallback_OrigenArchivoDevuelveVacioSinConteo(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.seedVenta(t)

	res, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Origen: "archivo"})
	require.NoError(t, err)
	assert.Empty(t, res.Items)
	assert.Empty(t, res.NextCursor)
	assert.Nil(t, res.ConteoOrigen)
	assert.Equal(t, 0, h.ventas.ListCalls, "Firebird holds no archivo ventas — no listing")

	for _, o := range []string{"", "todas", "app"} {
		h := newHarness(t)
		id := *h.seedVenta(t)
		res, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Origen: o})
		require.NoError(t, err)
		require.Len(t, res.Items, 1, "origen=%q", o)
		assert.Equal(t, "app", res.Items[0].Origen)
		assert.Equal(t, id, res.Items[0].Venta.ID())
		assert.NotNil(t, res.Items[0].Coincidencias)
		assert.Empty(t, res.Items[0].Coincidencias)
		assert.Nil(t, res.ConteoOrigen)
	}
}

func TestBuscarVentas_ConteoOrigenSePropaga(t *testing.T) {
	t.Parallel()
	h := newBuscarHarness(t)
	h.index.Result = outbound.VentasSearchResultado{ConteoOrigen: &outbound.ConteoOrigen{App: 7, Archivo: 3}}
	res, err := h.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Q: "x"})
	require.NoError(t, err)
	require.NotNil(t, res.ConteoOrigen)
	assert.Equal(t, outbound.ConteoOrigen{App: 7, Archivo: 3}, *res.ConteoOrigen)

	h2 := newBuscarHarness(t)
	res2, err := h2.svc.BuscarVentas(t.Context(), app.BuscarVentasInput{Q: "x"})
	require.NoError(t, err)
	assert.Nil(t, res2.ConteoOrigen)
}

// ─── VentaToSearchDoc: articulos y origen ───────────────────────────────────

func TestVentaToSearchDoc_IncluyeArticulosYOrigenApp(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	in, _ := validContadoInputConCombos(t)
	v, err := h.svc.CrearVenta(t.Context(), in, uuid.New())
	require.NoError(t, err)

	doc := app.VentaToSearchDoc(v)
	assert.Equal(t, "app", doc.Origen)
	partes := strings.Split(doc.Articulos, " · ")
	assert.Contains(t, partes, "Sillon Izquierdo")
	assert.Contains(t, partes, "Sillon Derecho")
	assert.Contains(t, partes, "Combo Sala")
	assert.Equal(t, "Combo Sala", partes[len(partes)-1], "combos go after productos")
}

func TestTotalVaEnContado(t *testing.T) {
	t.Parallel()
	assert.True(t, app.TotalVaEnContado("CONTADO"))
	assert.False(t, app.TotalVaEnContado("CREDITO"))
	assert.False(t, app.TotalVaEnContado(""))
}
