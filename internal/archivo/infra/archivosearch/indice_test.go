package archivosearch_test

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

	"github.com/abdimuy/msp-api/internal/archivo/infra/archivosearch"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	platformmeili "github.com/abdimuy/msp-api/internal/platform/meilisearch"
)

type fakeClient struct {
	mu         sync.Mutex
	events     []string
	ensureErrs []error
	upserted   [][]byte
	deleteN    int
}

func (f *fakeClient) EnsureIndex(_ context.Context, _ platformmeili.IndexConfig) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, "ensure")
	if len(f.ensureErrs) > 0 {
		e := f.ensureErrs[0]
		f.ensureErrs = f.ensureErrs[1:]
		return e
	}
	return nil
}

func (f *fakeClient) UpsertDocs(_ context.Context, _ string, docs any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.events = append(f.events, "upsert")
	b, err := json.Marshal(docs)
	if err != nil {
		return err
	}
	f.upserted = append(f.upserted, b)
	return nil
}

func (f *fakeClient) DeleteDocs(context.Context, string, []string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.deleteN++
	return nil
}

func (*fakeClient) Search(context.Context, string, platformmeili.SearchParams) (platformmeili.SearchResult, error) {
	return platformmeili.SearchResult{}, nil
}
func (*fakeClient) Close() {}

func doc(nombre string) outbound.DocumentoIndice {
	return outbound.DocumentoIndice{
		ID: uuid.MustParse("aaaaaaaa-0000-0000-0000-000000000001"), NombreCliente: nombre,
		Telefono: "555", Direccion: "Calle 1", Articulos: "Sala · Mesa", TipoVenta: "contado",
		ZonaClienteID: 7, FechaVenta: time.Date(2020, 3, 4, 5, 6, 7, 0, time.UTC),
		PrecioTotal: decimal.RequireFromString("1234.5"),
	}
}

var cfg = platformmeili.IndexConfig{UID: "ventas", PrimaryKey: "id"}

func TestIndice_EnsureUnaVezYLuegoUpsert(t *testing.T) {
	t.Parallel()
	c := &fakeClient{}
	ix := archivosearch.NewIndice(c, cfg)
	require.NoError(t, ix.Upsert(context.Background(), []outbound.DocumentoIndice{doc("a")}))
	require.NoError(t, ix.Upsert(context.Background(), []outbound.DocumentoIndice{doc("b")}))
	assert.Equal(t, []string{"ensure", "upsert", "upsert"}, c.events)
}

func TestIndice_ReintentaEnsureTrasFallo(t *testing.T) {
	t.Parallel()
	c := &fakeClient{ensureErrs: []error{errors.New("down")}}
	ix := archivosearch.NewIndice(c, cfg)
	require.Error(t, ix.Upsert(context.Background(), []outbound.DocumentoIndice{doc("a")}))
	require.NoError(t, ix.Upsert(context.Background(), []outbound.DocumentoIndice{doc("a")}))
	assert.Equal(t, []string{"ensure", "ensure", "upsert"}, c.events)
}

func TestIndice_DocumentoWire(t *testing.T) {
	t.Parallel()
	c := &fakeClient{}
	ix := archivosearch.NewIndice(c, cfg)
	require.NoError(t, ix.Upsert(context.Background(), []outbound.DocumentoIndice{doc("Juan")}))
	require.Len(t, c.upserted, 1)
	want := `[{"id":"archivo-aaaaaaaa-0000-0000-0000-000000000001","nombre_cliente":"Juan","telefono":"555",` +
		`"direccion":"Calle 1","folio":"","vendedor":"","articulos":"Sala · Mesa","origen":"archivo",` +
		`"tipo_venta":"contado","situacion":"","sincronizacion":"","zona_cliente_id":7,` +
		`"vendedor_emails":[],"cliente_id":0,"estado":"","fecha_venta_ts":1583298367,` +
		`"precio_total":1234.5,"created_at_ts":1583298367,"precio_total_str":"1234.50",` +
		`"fecha_venta":"2020-03-04T05:06:07Z","created_at":"2020-03-04T05:06:07Z"}]`
	assert.JSONEq(t, want, string(c.upserted[0]))
	assert.Contains(t, string(c.upserted[0]), `"vendedor_emails":[]`)
}

func TestIndice_QuitaMarcadoresPrivados(t *testing.T) {
	t.Parallel()
	pre, post := platformmeili.HighlightPreTag, platformmeili.HighlightPostTag
	c := &fakeClient{}
	ix := archivosearch.NewIndice(c, cfg)
	d := doc("Ju" + pre + "an" + post)
	d.Direccion = pre + "Calle" + post + " 1"
	d.Articulos = "Sa" + pre + "la"
	d.Telefono = "5" + post + "55"
	d.TipoVenta = pre + "contado" + post
	d.VendedorEmails = []string{"a" + pre + "@x.com"}
	require.NoError(t, ix.Upsert(context.Background(), []outbound.DocumentoIndice{d}))
	raw := string(c.upserted[0])
	assert.NotContains(t, raw, pre)
	assert.NotContains(t, raw, post)
	assert.NotContains(t, raw, `\ue000`)
	assert.NotContains(t, raw, `\ue001`)
	var out []map[string]any
	require.NoError(t, json.Unmarshal(c.upserted[0], &out))
	assert.Equal(t, "Juan", out[0]["nombre_cliente"])
	assert.Equal(t, "Calle 1", out[0]["direccion"])
	assert.Equal(t, "Sala", out[0]["articulos"])
	assert.Equal(t, "555", out[0]["telefono"])
	assert.Equal(t, "contado", out[0]["tipo_venta"])
	assert.Equal(t, []any{"a@x.com"}, out[0]["vendedor_emails"])
}

func TestIndice_UpsertConcurrenteHaceUnSoloEnsure(t *testing.T) {
	t.Parallel()
	c := &fakeClient{}
	ix := archivosearch.NewIndice(c, cfg)
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			assert.NoError(t, ix.Upsert(context.Background(), []outbound.DocumentoIndice{doc("a")}))
		}()
	}
	wg.Wait()
	n := 0
	for _, e := range c.events {
		if e == "ensure" {
			n++
		}
	}
	assert.Equal(t, 1, n)
}

func TestIndice_NuncaBorra(t *testing.T) {
	t.Parallel()
	c := &fakeClient{}
	ix := archivosearch.NewIndice(c, cfg)
	for range 3 {
		require.NoError(t, ix.Upsert(context.Background(), []outbound.DocumentoIndice{doc("a")}))
	}
	assert.Equal(t, 0, c.deleteN)
	// Positive control: the counter does move when DeleteDocs is called.
	require.NoError(t, c.DeleteDocs(context.Background(), "ventas", []string{"x"}))
	assert.Equal(t, 1, c.deleteN)
}

func TestIndice_IdNuncaEsElUuidSinPrefijo(t *testing.T) {
	t.Parallel()
	c := &fakeClient{}
	ix := archivosearch.NewIndice(c, cfg)
	d := doc("a")
	require.NoError(t, ix.Upsert(context.Background(), []outbound.DocumentoIndice{d}))
	var out []map[string]any
	require.NoError(t, json.Unmarshal(c.upserted[0], &out))
	assert.NotEqual(t, d.ID.String(), out[0]["id"])
	assert.Equal(t, "archivo-"+d.ID.String(), out[0]["id"])
}
