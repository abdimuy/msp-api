package main

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/clientes"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// lectorVentas is a VentasConArticulosReader that answers one client.
type lectorVentas struct {
	cliente clientes.ClienteConVentasContrato
	limite  int
	ventaID *int
	folio   string
}

func (f *lectorVentas) ClienteConVentas(_ context.Context, clienteID int, ventaID *int, limite int) (clientes.ClienteConVentasContrato, bool, error) {
	f.limite, f.ventaID = limite, ventaID
	if clienteID != f.cliente.ClienteID {
		return clientes.ClienteConVentasContrato{}, false, nil
	}
	return f.cliente, true, nil
}

func (f *lectorVentas) ClienteConVentaPorFolio(_ context.Context, clienteID int, folio string) (clientes.ClienteConVentasContrato, bool, error) {
	f.folio = folio
	if clienteID != f.cliente.ClienteID {
		return clientes.ClienteConVentasContrato{}, false, nil
	}
	return f.cliente, true, nil
}

func TestGarantiasVentasAdapter(t *testing.T) {
	t.Parallel()
	lat, lng := 19.41, -102.05
	fecha := firebird.FromWallClock(time.Date(2026, 3, 14, 0, 0, 0, 0, time.Local))
	lector := &lectorVentas{cliente: clientes.ClienteConVentasContrato{
		ClienteID: 77, Nombre: "JOSÉ LUIS RAMÍREZ OCHOA",
		Domicilio: clientes.DomicilioContrato{
			Calle: "AV 15 DE MAYO OTE", NumeroExterior: "106", Colonia: "SAN ISIDRO",
			Poblacion: "SANTIAGO MIAHUATLÁN", Ciudad: "TEHUACÁN", CodigoPostal: "75820", Lat: &lat, Lng: &lng,
		},
		Ventas: []clientes.VentaConArticulosContrato{{
			DoctoPVID: 9001, Folio: "S00118233", Fecha: fecha,
			Total: decimal.RequireFromString("24600"), Saldo: decimal.RequireFromString("1200"),
			Articulos: []clientes.ArticuloVendidoContrato{{ArticuloID: 501, Clave: "SALA-TOS", Nombre: "SALA MODULAR TOSCANA", Unidades: decimal.NewFromInt(1)}},
		}},
	}}
	a := &garantiasVentasAdapter{reader: lector}

	got, ok, err := a.VentasDeCliente(context.Background(), 77, nil)
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, ventasParaGarantiaLimite, lector.limite)
	d := got.Domicilio
	require.Equal(t, "106", d.NumeroExterior)
	require.Equal(t, "75820", d.CodigoPostal)
	require.Equal(t, "SANTIAGO MIAHUATLÁN", d.Localidad)
	require.Equal(t, "TEHUACÁN", d.Ciudad, "la ciudad propia no copia la localidad")
	require.InDelta(t, 19.41, *d.GPSLat, 1e-9)
	require.Equal(t, time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC), got.Ventas[0].Fecha)
	require.Equal(t, "SALA-TOS", got.Ventas[0].Articulos[0].Clave)
	require.True(t, got.Ventas[0].Saldo.Equal(decimal.NewFromInt(1200)))

	lector.cliente.Domicilio.Ciudad = ""
	venta := 9001
	got, _, _ = a.VentasDeCliente(context.Background(), 77, &venta)
	require.Equal(t, "SANTIAGO MIAHUATLÁN", got.Domicilio.Ciudad, "sin ciudad, la población")
	require.Equal(t, &venta, lector.ventaID)

	_, ok, err = a.VentasDeCliente(context.Background(), 404, nil)
	require.NoError(t, err)
	require.False(t, ok)
}

// TestGarantiasVentasAdapter_PorFolio: the folio goes to the reader as it came
// and the answer is mapped like the one of VentasDeCliente (sale, address).
func TestGarantiasVentasAdapter_PorFolio(t *testing.T) {
	t.Parallel()
	fecha := firebird.FromWallClock(time.Date(2026, 3, 14, 0, 0, 0, 0, time.Local))
	lector := &lectorVentas{cliente: clientes.ClienteConVentasContrato{
		ClienteID: 77, Nombre: "JOSÉ LUIS RAMÍREZ OCHOA",
		Domicilio: clientes.DomicilioContrato{Calle: "AV 15 DE MAYO OTE", Poblacion: "TEHUACÁN"},
		Ventas: []clientes.VentaConArticulosContrato{{
			DoctoPVID: 9001, Folio: "S00118233", Fecha: fecha,
			Total: decimal.RequireFromString("24600"), Saldo: decimal.Zero,
		}},
	}}
	a := &garantiasVentasAdapter{reader: lector}

	got, ok, err := a.VentaDeClientePorFolio(context.Background(), 77, "s00118233")
	require.NoError(t, err)
	require.True(t, ok)
	require.Equal(t, "s00118233", lector.folio)
	require.Equal(t, 9001, got.Ventas[0].VentaID)
	require.Equal(t, "TEHUACÁN", got.Domicilio.Ciudad, "sin ciudad, la población")
	require.Equal(t, time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC), got.Ventas[0].Fecha)

	_, ok, err = a.VentaDeClientePorFolio(context.Background(), 404, "S1")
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
