package app_test

import (
	"context"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

// fakeVentas serves a fixed set of clients; ventaID narrows to one sale.
type fakeVentas struct {
	clientes   map[int]outbound.ClienteVentas
	err        error
	calls      int
	sinPermiso bool
	// foliosPedidos records the folios VentaDeClientePorFolio was asked for.
	foliosPedidos []string
}

func (f *fakeVentas) PuedeVerClientes(context.Context) (bool, error) { return !f.sinPermiso, nil }

func (f *fakeVentas) VentasDeCliente(_ context.Context, clienteID int, ventaID *int) (outbound.ClienteVentas, bool, error) {
	f.calls++
	if f.err != nil {
		return outbound.ClienteVentas{}, false, f.err
	}
	c, ok := f.clientes[clienteID]
	if !ok {
		return outbound.ClienteVentas{}, false, nil
	}
	if ventaID != nil {
		var una []outbound.VentaCliente
		for _, v := range c.Ventas {
			if v.VentaID == *ventaID {
				una = append(una, v)
			}
		}
		c.Ventas = una
	}
	return c, true, nil
}

// VentaDeClientePorFolio narrows the client to the sale with that folio
// (compared ignoring case); a blank folio matches none.
func (f *fakeVentas) VentaDeClientePorFolio(_ context.Context, clienteID int, folio string) (outbound.ClienteVentas, bool, error) {
	f.calls++
	f.foliosPedidos = append(f.foliosPedidos, folio)
	if f.err != nil {
		return outbound.ClienteVentas{}, false, f.err
	}
	c, ok := f.clientes[clienteID]
	if !ok {
		return outbound.ClienteVentas{}, false, nil
	}
	var una []outbound.VentaCliente
	for _, v := range c.Ventas {
		if folio != "" && strings.EqualFold(v.Folio, folio) {
			una = append(una, v)
			break
		}
	}
	c.Ventas = una
	return c, true, nil
}

// nuevasVentasFake is client 77, Mariana Quintero Salas, with sale 9001 of
// 14 mar 2026 still owing 1,200 and sale 8500 of 2 ago 2025 paid off.
func nuevasVentasFake() *fakeVentas {
	lat, lon := 20.6597, -103.3496
	return &fakeVentas{clientes: map[int]outbound.ClienteVentas{
		// 78 has no street in Microsip (the case of 34 clients in dev).
		78: {
			ClienteID: 78, Nombre: "Joaquín Saldaña Ríos",
			Domicilio: outbound.DomicilioCliente{Colonia: "Morelos", Localidad: "Uruapan"},
			Ventas: []outbound.VentaCliente{{
				VentaID: 9100, Folio: "S00120001", Fecha: time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC),
				Total: decimal.RequireFromString("5400"), Saldo: decimal.Zero,
			}},
		},
		77: {
			ClienteID: 77,
			Nombre:    "Mariana Quintero Salas",
			Domicilio: outbound.DomicilioCliente{
				Calle: "Av. Chapultepec", NumeroExterior: "412", Colonia: "Americana",
				Localidad: "Guadalajara", Ciudad: "Guadalajara", GPSLat: &lat, GPSLon: &lon,
			},
			Ventas: []outbound.VentaCliente{
				{
					VentaID: 9001, Folio: "S00118233", Fecha: time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC),
					Total: decimal.RequireFromString("24600"), Saldo: decimal.RequireFromString("1200"),
					Articulos: []outbound.ArticuloVendido{
						{ArticuloID: 501, Clave: "SALA-TOS", Nombre: "Sala modular Toscana", Unidades: decimal.NewFromInt(1)},
						{ArticuloID: 502, Clave: "MESA-TOS", Nombre: "Mesa de centro Toscana", Unidades: decimal.NewFromInt(1)},
					},
				},
				{
					VentaID: 8500, Folio: "S00109874", Fecha: time.Date(2025, 8, 2, 0, 0, 0, 0, time.UTC),
					Total: decimal.RequireFromString("8900"), Saldo: decimal.Zero,
					Articulos: []outbound.ArticuloVendido{{ArticuloID: 610, Nombre: "Lavadora 19 kg", Unidades: decimal.NewFromInt(1)}},
				},
			},
		},
	}}
}

// fakeAbiertos answers FoliosAbiertosDeCliente; the rest of BandejaRepo is
// not used by the commands. It records whether it was read inside the
// command transaction.
type fakeAbiertos struct {
	outbound.BandejaRepo
	abiertos []outbound.FolioDeVenta
	tx       *fakeTxRunner
	calls    int
	enTx     bool
}

func (f *fakeAbiertos) FoliosAbiertosDeCliente(_ context.Context, _ int) ([]outbound.FolioDeVenta, error) {
	f.calls++
	if f.tx != nil {
		f.tx.mu.Lock()
		f.enTx = f.tx.inTx
		f.tx.mu.Unlock()
	}
	return f.abiertos, nil
}
