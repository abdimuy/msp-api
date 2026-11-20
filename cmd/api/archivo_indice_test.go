package main

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/archivo"
	"github.com/abdimuy/msp-api/internal/archivo/infra/archivosearch"
	archivooutbound "github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/config"
	platformmeili "github.com/abdimuy/msp-api/internal/platform/meilisearch"
	"github.com/abdimuy/msp-api/internal/ventas/infra/ventsearch"
	ventasoutbound "github.com/abdimuy/msp-api/internal/ventas/ports/outbound"
)

// ── ventasArchivoAdapter ──────────────────────────────────────────────────

type fakeResumenesReader struct {
	out map[uuid.UUID]archivo.Resumen
	err error
	got []uuid.UUID
}

func (f *fakeResumenesReader) Resumenes(_ context.Context, ids []uuid.UUID) (map[uuid.UUID]archivo.Resumen, error) {
	f.got = ids
	return f.out, f.err
}

func TestVentasArchivoAdapter_TraduceCadaCampo(t *testing.T) {
	t.Parallel()

	lleno := uuid.New()
	vacio := uuid.New()
	lat, lon := 18.46, -97.39
	tipo, desc := "CREDITO", "IMAGEN 1"
	fecha := time.Date(2024, 3, 9, 15, 4, 5, 0, time.UTC)
	inner := &fakeResumenesReader{out: map[uuid.UUID]archivo.Resumen{
		lleno: {
			ID: lleno, NombreCliente: "JOSÉ LUIS GARCÍA", Telefono: "2381112233",
			Calle: "AV. HIDALGO", NumeroExterior: "12", Colonia: "CENTRO",
			Poblacion: "AJALPAN", Ciudad: "TEHUACÁN", CapturadaPor: "Ana Ruiz",
			CapturadoPorEmail: "ana@example.com", ZonaClienteID: 21563,
			Latitud: &lat, Longitud: &lon, FechaVenta: fecha, TipoVenta: &tipo,
			PrecioTotal: decimal.RequireFromString("14400.50"),
			Vendedores: []archivo.VendedorResumen{
				{Email: "luis@example.com", Nombre: "Luis Pérez"},
				{Email: "rosa@example.com", Nombre: "Rosa Díaz"},
			},
			Imagenes: []archivo.ImagenResumen{
				{ID: "img-1", Descripcion: &desc, Mime: "image/jpeg", Fecha: fecha},
				{ID: "img-2", Mime: "image/png", Fecha: fecha},
			},
		},
		vacio: {ID: vacio},
	}}
	a := &ventasArchivoAdapter{inner: inner}

	got, err := a.Resumenes(context.Background(), []uuid.UUID{lleno, vacio})
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{lleno, vacio}, inner.got, "los ids pasan tal cual")
	require.Len(t, got, 2)

	want := ventasoutbound.ArchivoResumen{
		ID: lleno, NombreCliente: "JOSÉ LUIS GARCÍA", Telefono: "2381112233",
		Calle: "AV. HIDALGO", NumeroExterior: "12", Colonia: "CENTRO",
		Poblacion: "AJALPAN", Ciudad: "TEHUACÁN", CapturadaPor: "Ana Ruiz",
		ZonaClienteID: 21563, Latitud: &lat, Longitud: &lon, FechaVenta: fecha,
		TipoVenta: &tipo, PrecioTotal: decimal.RequireFromString("14400.50"),
		Vendedores: []ventasoutbound.ArchivoVendedor{
			{Email: "luis@example.com", Nombre: "Luis Pérez"},
			{Email: "rosa@example.com", Nombre: "Rosa Díaz"},
		},
		Imagenes: []ventasoutbound.ArchivoImagen{
			{ID: "img-1", Descripcion: &desc, Mime: "image/jpeg", Fecha: fecha},
			{ID: "img-2", Mime: "image/png", Fecha: fecha},
		},
	}
	assert.Equal(t, want, got[lleno])

	// Every field of the destination is filled in the full case: a field
	// added to ArchivoResumen without translation shows up here as zero.
	v := reflect.ValueOf(got[lleno])
	for i := range v.NumField() {
		assert.Falsef(t, v.Field(i).IsZero(), "campo %s sin traducir", v.Type().Field(i).Name)
	}

	assert.Nil(t, got[vacio].Latitud)
	assert.Nil(t, got[vacio].Longitud)
	assert.Nil(t, got[vacio].TipoVenta)
	assert.NotNil(t, got[vacio].Vendedores, "vendedores vacíos salen como slice vacío, no nil")
	assert.Empty(t, got[vacio].Vendedores)
	assert.NotNil(t, got[vacio].Imagenes, "fotos vacías salen como slice vacío, no nil")
	assert.Empty(t, got[vacio].Imagenes)
}

func TestVentasArchivoAdapter_PropagaElError(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	a := &ventasArchivoAdapter{inner: &fakeResumenesReader{err: boom}}
	_, err := a.Resumenes(context.Background(), []uuid.UUID{uuid.New()})
	require.ErrorIs(t, err, boom)
}

// ── Documento JSON keys == VentaDoc JSON keys ────────────────────────────

// jsonTags returns the sorted full `json` tag values (name plus options such
// as omitempty) of a struct type.
func jsonTags(t reflect.Type) []string {
	out := make([]string, 0, t.NumField())
	for i := range t.NumField() {
		if tag, ok := t.Field(i).Tag.Lookup("json"); ok {
			out = append(out, tag)
		}
	}
	sort.Strings(out)
	return out
}

// diffTags returns the tags present in only one of a or b.
func diffTags(a, b []string) []string {
	var out []string
	for _, x := range a {
		if !slices.Contains(b, x) {
			out = append(out, "solo izquierda: "+x)
		}
	}
	for _, x := range b {
		if !slices.Contains(a, x) {
			out = append(out, "solo derecha: "+x)
		}
	}
	return out
}

func TestDocumentoArchivo_MismasClavesQueVentaDoc(t *testing.T) {
	t.Parallel()

	archivoTags := jsonTags(reflect.TypeFor[archivosearch.Documento]())
	ventaTags := jsonTags(reflect.TypeFor[ventsearch.VentaDoc]())
	assert.Empty(t, diffTags(archivoTags, ventaTags),
		"archivosearch.Documento y ventsearch.VentaDoc deben serializar exactamente las mismas claves")
	assert.Contains(t, archivoTags, "origen")
	assert.Contains(t, archivoTags, "articulos")

	// Positive control: the same comparison does report a struct with one
	// extra key.
	type conClaveDeMas struct {
		archivosearch.Documento
		Extra string `json:"extra"`
	}
	extraTags := append(slices.Clone(archivoTags), jsonTags(reflect.TypeFor[conClaveDeMas]())...)
	assert.Equal(t, []string{"solo izquierda: extra"}, diffTags(extraTags, ventaTags),
		"control positivo: una clave de más debe aparecer en la diferencia")
}

// ── provideArchivoIndice ─────────────────────────────────────────────────

type fakeMeiliClient struct {
	mu      sync.Mutex
	ensured []platformmeili.IndexConfig
	upserts []string
}

func (f *fakeMeiliClient) EnsureIndex(_ context.Context, cfg platformmeili.IndexConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ensured = append(f.ensured, cfg)
	return nil
}

func (f *fakeMeiliClient) UpsertDocs(_ context.Context, uid string, _ any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.upserts = append(f.upserts, uid)
	return nil
}

func (*fakeMeiliClient) DeleteDocs(context.Context, string, []string) error {
	return errors.New("el Archivo nunca borra")
}

func (*fakeMeiliClient) Search(context.Context, string, platformmeili.SearchParams) (platformmeili.SearchResult, error) {
	return platformmeili.SearchResult{}, nil
}

func (*fakeMeiliClient) Close() {}

func meiliCfg(url, ventasIndex string) *config.Config {
	return &config.Config{Meilisearch: config.Meilisearch{URL: url, VentasIndexName: ventasIndex}}
}

func TestIndiceArchivo_UsaLaConfigDeVentas(t *testing.T) {
	t.Parallel()

	fake := &fakeMeiliClient{}
	idx := provideArchivoIndice(fake, meiliCfg("http://meili:7700", "ventas-prueba"))
	require.NotNil(t, idx)

	require.NoError(t, idx.Upsert(context.Background(), []archivooutbound.DocumentoIndice{{ID: uuid.New()}}))

	require.Len(t, fake.ensured, 1)
	assert.Equal(t, ventsearch.DefaultIndexConfig("ventas-prueba"), fake.ensured[0],
		"el Archivo configura el índice compartido con la misma config que ventas")
	assert.Contains(t, fake.ensured[0].FilterableAttributes, "origen")
	assert.Equal(t, []string{"ventas-prueba"}, fake.upserts)
}

func TestProvideArchivoIndice_SinMeili_EsNil(t *testing.T) {
	t.Parallel()
	idx := provideArchivoIndice(&fakeMeiliClient{}, meiliCfg("", "ventas"))
	assert.True(t, idx == nil, "sin Meilisearch el índice debe ser nil literal, no un puntero nil tipado") //nolint:testifylint // literal-nil check is the point
}
