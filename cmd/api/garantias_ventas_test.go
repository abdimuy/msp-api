//nolint:misspell // vocabulario español por convención del proyecto.
package main

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	clientesdomain "github.com/abdimuy/msp-api/internal/clientes/domain"
	clientesoutbound "github.com/abdimuy/msp-api/internal/clientes/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// clientesRepoVentas answers the three reads the adapter makes; any other
// method of the interface panics through the nil embedded value.
type clientesRepoVentas struct {
	clientesoutbound.ClientesRepo
	cliente  *clientesdomain.Cliente
	ventas   map[int]clientesoutbound.VentaDetalle
	listadas []int
}

func (f *clientesRepoVentas) ObtenerCliente(_ context.Context, id int) (*clientesdomain.Cliente, error) {
	if f.cliente == nil || f.cliente.ClienteID() != id {
		return nil, clientesdomain.ErrClienteNotFound
	}
	return f.cliente, nil
}

func (f *clientesRepoVentas) ListarVentas(_ context.Context, _ int, _ clientesoutbound.ListParams) (clientesoutbound.Page[*clientesdomain.VentaCliente], error) {
	var page clientesoutbound.Page[*clientesdomain.VentaCliente]
	for _, id := range f.listadas {
		page.Items = append(page.Items, f.ventas[id].Venta)
	}
	return page, nil
}

func (f *clientesRepoVentas) ObtenerVentaDetalle(_ context.Context, id int) (clientesoutbound.VentaDetalle, error) {
	d, ok := f.ventas[id]
	if !ok {
		return clientesoutbound.VentaDetalle{}, clientesdomain.ErrVentaNotFound
	}
	return d, nil
}

func ventaDetalle(id, clienteID int, fecha time.Time, saldo string) clientesoutbound.VentaDetalle {
	return clientesoutbound.VentaDetalle{
		Venta: clientesdomain.HydrateVentaCliente(clientesdomain.HydrateVentaClienteParams{
			DoctoPVID: id, ClienteID: clienteID, Fecha: fecha, Folio: " S00118233",
			Total: decimal.RequireFromString("24600"), SaldoVenta: decimal.RequireFromString(saldo),
		}),
		Productos: []*clientesdomain.ProductoVenta{clientesdomain.HydrateProductoVenta(clientesdomain.HydrateProductoVentaParams{
			ArticuloID: 501, Nombre: "Sala modular Toscana ", Unidades: decimal.NewFromInt(1),
		})},
	}
}

func TestGarantiasVentasAdapter(t *testing.T) {
	t.Parallel()
	// DOCTOS_PV.FECHA 14 mar 2026 leída como medianoche en la zona del negocio.
	fecha := firebird.FromWallClock(time.Date(2026, 3, 14, 0, 0, 0, 0, time.Local))
	repo := &clientesRepoVentas{
		cliente: clientesdomain.HydrateCliente(clientesdomain.HydrateClienteParams{
			ClienteID: 77, Nombre: "JOSÉ LUIS RAMÍREZ OCHOA",
			Direccion: clientesdomain.HydrateDireccion(clientesdomain.HydrateDireccionParams{
				Calle: "AV 15 DE MAYO OTE 106", Colonia: "SAN ISIDRO", Poblacion: "URUAPAN",
			}),
			Ubicacion: clientesdomain.Ubicacion{Lat: 19.41, Lng: -102.05, Disponible: true},
		}),
		ventas: map[int]clientesoutbound.VentaDetalle{
			9001: ventaDetalle(9001, 77, fecha, "1200"),
			9002: ventaDetalle(9002, 88, fecha, "0"),
		},
		listadas: []int{9001},
	}
	a := &garantiasVentasAdapter{repo: repo}

	got, ok, err := a.VentasDeCliente(context.Background(), 77, nil)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "JOSÉ LUIS RAMÍREZ OCHOA", got.Nombre)
	require.Equal(t, "AV 15 DE MAYO OTE 106", got.Domicilio.Calle)
	require.Equal(t, "URUAPAN", got.Domicilio.Ciudad)
	require.InDelta(t, 19.41, *got.Domicilio.GPSLat, 1e-9)
	require.Len(t, got.Ventas, 1)
	require.Equal(t, time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC), got.Ventas[0].Fecha)
	require.Equal(t, "S00118233", got.Ventas[0].Folio)
	require.Equal(t, "Sala modular Toscana", got.Ventas[0].Articulos[0].Nombre)
	require.True(t, got.Ventas[0].Saldo.Equal(decimal.NewFromInt(1200)))

	otra := 9002
	got, ok, err = a.VentasDeCliente(context.Background(), 77, &otra)
	require.NoError(t, err)
	require.True(t, ok)
	require.Empty(t, got.Ventas, "la venta de otro cliente no se entrega")

	inexistente := 1
	got, ok, err = a.VentasDeCliente(context.Background(), 77, &inexistente)
	require.NoError(t, err)
	require.True(t, ok)
	require.Empty(t, got.Ventas)

	_, ok, err = a.VentasDeCliente(context.Background(), 404, nil)
	require.NoError(t, err)
	require.False(t, ok)
}

// TestGarantiasVentasAdapter_PuedeVerClientes: sólo con clientes:leer.
func TestGarantiasVentasAdapter_PuedeVerClientes(t *testing.T) {
	t.Parallel()
	a := &garantiasVentasAdapter{}
	ok, err := a.PuedeVerClientes(context.Background())
	require.NoError(t, err)
	require.False(t, ok, "sin usuario")

	ctx := auth.PlantCurrentUser(context.Background(), auth.CurrentUser{Permisos: []string{"garantias:crear"}})
	ok, _ = a.PuedeVerClientes(ctx)
	require.False(t, ok, "garantias:crear no basta")

	ctx = auth.PlantCurrentUser(context.Background(), auth.CurrentUser{Permisos: []string{"garantias:crear", string(auth.PermClientesLeer)}})
	ok, _ = a.PuedeVerClientes(ctx)
	require.True(t, ok)
}
