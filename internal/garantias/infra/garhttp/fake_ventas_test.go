package garhttp_test

import (
	"context"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

// ventasEco answers any client with the sale it is asked for: Reforma 123,
// Centro, Ciudad de México 06000, sold on 31 ene 2026 (warranty through 31 ene
// 2027) and paid off. It stands for the sales system in the tests that open
// cliente folios; clienteNoExiste is the one client it does not know.
type ventasEco struct{}

const clienteNoExiste = 404404

// ventaAjena is a sale id that belongs to no client ventasEco knows.
const ventaAjena = 7777777

// folioDeVentaEco is the folio of the one sale ventasEco knows; any other
// non-blank folio matches no sale.
const folioDeVentaEco = "S00000080"

// ventasSinPermiso is ventasEco for a user without clientes:leer.
type ventasSinPermiso struct{ ventasEco }

func (ventasSinPermiso) PuedeVerClientes(context.Context) (bool, error) { return false, nil }

func (ventasEco) PuedeVerClientes(context.Context) (bool, error) { return true, nil }

func (ventasEco) VentasDeCliente(_ context.Context, clienteID int, ventaID *int) (outbound.ClienteVentas, bool, error) {
	if clienteID == clienteNoExiste {
		return outbound.ClienteVentas{}, false, nil
	}
	c := outbound.ClienteVentas{
		ClienteID: clienteID,
		Nombre:    "Martha Elena Cisneros",
		Domicilio: outbound.DomicilioCliente{
			Calle: "Reforma", NumeroExterior: "123", Colonia: "Centro",
			Localidad: "Centro", Ciudad: "Ciudad de México", CodigoPostal: "06000",
		},
	}
	venta := 80
	if ventaID != nil {
		venta = *ventaID
	}
	if venta == ventaAjena {
		return c, true, nil
	}
	{
		c.Ventas = []outbound.VentaCliente{{
			VentaID: venta, Folio: "S00000080", Fecha: time.Date(2026, 1, 31, 0, 0, 0, 0, time.UTC),
			Total: decimal.RequireFromString("8900"), Saldo: decimal.Zero,
			Articulos: []outbound.ArticuloVendido{{ArticuloID: 150, Clave: "SALA-001", Nombre: "Sala modular Toscana", Unidades: decimal.NewFromInt(1)}},
		}}
	}
	return c, true, nil
}

// VentaDeClientePorFolio resolves folioDeVentaEco (any case) to the same sale
// VentasDeCliente answers; a blank or unknown folio matches no sale.
func (e ventasEco) VentaDeClientePorFolio(ctx context.Context, clienteID int, folio string) (outbound.ClienteVentas, bool, error) {
	if !strings.EqualFold(strings.TrimSpace(folio), folioDeVentaEco) {
		sinVenta := ventaAjena
		return e.VentasDeCliente(ctx, clienteID, &sinVenta)
	}
	return e.VentasDeCliente(ctx, clienteID, nil)
}
