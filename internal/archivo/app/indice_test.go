package app_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

func TestDocumentoDe_CamposDeFiltroYBusqueda(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	fecha := time.Date(2020, 3, 4, 5, 6, 7, 0, time.UTC)
	v := outbound.Venta{
		ID: id, NombreCliente: "Juan Pérez", Telefono: "555",
		Direccion: "Calle 1", NumeroExterior: "22", Colonia: "Centro", Poblacion: "", Ciudad: "Puebla",
		CapturadoPorEmail: "Ana@MSP.com",
		ZonaClienteID:     7, FechaVenta: fecha, PrecioTotal: decimal.RequireFromString("1234.5"),
		Articulos:  []outbound.Articulo{{Nombre: "Sala"}, {Nombre: "Mesa"}},
		Combos:     []outbound.Combo{{Nombre: "Combo Hogar"}},
		Vendedores: []outbound.Vendedor{{Email: "ana@msp.com"}, {Email: ""}, {Email: "LUIS@msp.com"}},
	}
	d := app.DocumentoDe(v)
	assert.Equal(t, id, d.ID)
	assert.Equal(t, "Juan Pérez", d.NombreCliente)
	assert.Equal(t, "555", d.Telefono)
	assert.Equal(t, "Calle 1 22 Centro Puebla", d.Direccion)
	assert.Equal(t, "Sala · Mesa · Combo Hogar", d.Articulos)
	assert.Empty(t, d.TipoVenta)
	assert.Equal(t, []string{"ana@msp.com", "luis@msp.com"}, d.VendedorEmails)
	assert.Equal(t, 7, d.ZonaClienteID)
	assert.Equal(t, fecha, d.FechaVenta)
	assert.True(t, d.PrecioTotal.Equal(decimal.RequireFromString("1234.5")))

	tipo := "contado"
	v.TipoVenta = &tipo
	assert.Equal(t, "contado", app.DocumentoDe(v).TipoVenta)

	vacio := app.DocumentoDe(outbound.Venta{})
	require.NotNil(t, vacio.VendedorEmails)
	assert.Empty(t, vacio.VendedorEmails)
}

type pagedReader struct {
	fakeReader
	pages   [][]outbound.Venta
	cursors []string
	limites []int
	errAt   int // 1-based call that fails; 0 = never
	calls   int
	mu      sync.Mutex
}

func (p *pagedReader) callCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func (p *pagedReader) ListarParaIndice(_ context.Context, despues string, limite int) ([]outbound.Venta, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	p.cursors = append(p.cursors, despues)
	p.limites = append(p.limites, limite)
	if p.errAt == p.calls {
		return nil, errors.New("boom")
	}
	if p.calls > len(p.pages) {
		return nil, nil
	}
	return p.pages[p.calls-1], nil
}

type fakeIndice struct {
	mu    sync.Mutex
	docs  []outbound.DocumentoIndice
	calls int
}

func (f *fakeIndice) snapshot() []outbound.DocumentoIndice {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]outbound.DocumentoIndice(nil), f.docs...)
}

func (f *fakeIndice) Upsert(_ context.Context, docs []outbound.DocumentoIndice) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.docs = append(f.docs, docs...)
	return nil
}

func venta(id string) outbound.Venta {
	return outbound.Venta{ID: uuid.MustParse(id), NombreCliente: "x"}
}

const (
	id1 = "aaaaaaaa-0000-0000-0000-000000000001"
	id2 = "bbbbbbbb-0000-0000-0000-000000000002"
	id3 = "cccccccc-0000-0000-0000-000000000003"
)

func TestIndexarArchivo_PaginaYSubeTodo(t *testing.T) {
	t.Parallel()
	r := &pagedReader{pages: [][]outbound.Venta{{venta(id1), venta(id2)}, {venta(id3)}}}
	ix := &fakeIndice{}
	s := app.NewService(r, &fakeStore{}).WithIndice(ix)
	n, err := s.IndexarArchivo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 3, n)
	assert.Len(t, ix.docs, 3)
	assert.Equal(t, []string{"", strings.ToUpper(id2), strings.ToUpper(id3)}, r.cursors)
	assert.Equal(t, []int{500, 500, 500}, r.limites)
}

func TestIndexarArchivo_PaginaCortaNoEsElFinal(t *testing.T) {
	t.Parallel()
	r := &pagedReader{pages: [][]outbound.Venta{{venta(id1)}, {venta(id2), venta(id3)}, {}}}
	ix := &fakeIndice{}
	s := app.NewService(r, &fakeStore{}).WithIndice(ix)
	n, err := s.IndexarArchivo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 3, n)
	assert.Equal(t, 3, r.callCount())
}

func TestIndexarArchivo_SinIndice_NoOp(t *testing.T) {
	t.Parallel()
	r := &pagedReader{pages: [][]outbound.Venta{{venta(id1)}}}
	s := app.NewService(r, &fakeStore{})
	n, err := s.IndexarArchivo(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 0, n)
	assert.Equal(t, 0, r.callCount())
}

func TestIndexarArchivo_ErrorLeyendo_DevuelveTotalParcial(t *testing.T) {
	t.Parallel()
	r := &pagedReader{pages: [][]outbound.Venta{{venta(id1), venta(id2)}}, errAt: 2}
	ix := &fakeIndice{}
	s := app.NewService(r, &fakeStore{}).WithIndice(ix)
	n, err := s.IndexarArchivo(context.Background())
	require.Error(t, err)
	assert.Equal(t, 2, n)
	assert.Len(t, ix.docs, 2)
}

func TestIndexarArchivo_CursorNoAvanza_Error(t *testing.T) {
	t.Parallel()
	pg := []outbound.Venta{venta(id1)}
	r := &pagedReader{pages: [][]outbound.Venta{pg, pg, pg, pg}}
	ix := &fakeIndice{}
	s := app.NewService(r, &fakeStore{}).WithIndice(ix)
	n, err := s.IndexarArchivo(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "cursor no avanza")
	assert.Equal(t, 2, n)
	assert.Equal(t, 2, r.callCount())
}
