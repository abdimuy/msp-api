package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/archivo"
	"github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

func TestResumenes_MapeaContratoYCapturadaPor(t *testing.T) {
	t.Parallel()
	id1, id2 := uuid.New(), uuid.New()
	r := &fakeReader{resumenes: map[uuid.UUID]outbound.Venta{
		id1: {ID: id1, Direccion: "Calle 1", CapturadoPorEmail: "a@x", Vendedores: []outbound.Vendedor{{Email: "v@x", Nombre: "Ana"}}},
		id2: {ID: id2, Direccion: "Calle 2", CapturadoPorEmail: "b@x"},
	}}
	s := app.NewService(r, &fakeStore{})
	got, err := s.Resumenes(context.Background(), []uuid.UUID{id1, id2})
	require.NoError(t, err)
	assert.Equal(t, "Calle 1", got[id1].Calle)
	assert.Equal(t, "Ana", got[id1].CapturadaPor)
	assert.Equal(t, "Calle 2", got[id2].Calle)
	assert.Equal(t, "b@x", got[id2].CapturadaPor)
	require.Len(t, got[id1].Vendedores, 1)
}

func TestResumenes_IdsVacios_NoLlamaAlReader(t *testing.T) {
	t.Parallel()
	r := &fakeReader{}
	got, err := app.NewService(r, &fakeStore{}).Resumenes(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Zero(t, r.resumCalls)
}

func TestResumenDe_CampoPorCampo(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	lat, lon := 19.4, -99.1
	tipo := "CREDITO"
	f := time.Date(2020, 5, 6, 7, 8, 9, 0, time.UTC)
	v := outbound.Venta{
		ID: id, NombreCliente: "Juan", Telefono: "555", Direccion: "Calle 9",
		NumeroExterior: "12", Colonia: "Centro", Poblacion: "Pob", Ciudad: "Puebla",
		CapturadoPorEmail: "c@x", ZonaClienteID: 7, Latitud: &lat, Longitud: &lon,
		FechaVenta: f, TipoVenta: &tipo, PrecioTotal: decimal.RequireFromString("1234"),
		Vendedores: []outbound.Vendedor{{Email: "v1@x", Nombre: "Ana"}, {Email: "v2@x", Nombre: "Luis"}},
	}
	got := archivo.ResumenDe(v, "Ana")
	assert.Equal(t, id, got.ID)
	assert.Equal(t, "Juan", got.NombreCliente)
	assert.Equal(t, "555", got.Telefono)
	assert.Equal(t, "Calle 9", got.Calle)
	assert.Equal(t, "12", got.NumeroExterior)
	assert.Equal(t, "Centro", got.Colonia)
	assert.Equal(t, "Pob", got.Poblacion)
	assert.Equal(t, "Puebla", got.Ciudad)
	assert.Equal(t, "Ana", got.CapturadaPor)
	assert.Equal(t, "c@x", got.CapturadoPorEmail)
	assert.Equal(t, 7, got.ZonaClienteID)
	assert.Equal(t, &lat, got.Latitud)
	assert.Equal(t, &lon, got.Longitud)
	assert.Equal(t, f, got.FechaVenta)
	assert.Equal(t, &tipo, got.TipoVenta)
	assert.True(t, decimal.RequireFromString("1234").Equal(got.PrecioTotal))
	assert.Equal(t, []archivo.VendedorResumen{{Email: "v1@x", Nombre: "Ana"}, {Email: "v2@x", Nombre: "Luis"}}, got.Vendedores)
}
