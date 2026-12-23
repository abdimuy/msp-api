package main

import (
	"context"
	"strings"
	"time"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/clientes"
	clientesfb "github.com/abdimuy/msp-api/internal/clientes/infra/clientesfb"
	garantiasoutbound "github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// ventasParaGarantiaLimite is how many of the client's most recent sales the
// "Abrir folio" screen offers.
const ventasParaGarantiaLimite = 20

// garantiasVentasAdapter implements the garantías port VentasClientes over the
// clientes contract VentasConArticulosReader. Garantías is sealed (ADR-0009)
// and cannot import clientes; the composition root is the only place that
// knows both. The reader costs a fixed number of queries whatever the number
// of sales: the client, its sales, and every article of those sales in one
// IN (...).
type garantiasVentasAdapter struct {
	reader clientes.VentasConArticulosReader
}

var _ garantiasoutbound.VentasClientes = (*garantiasVentasAdapter)(nil)

func provideClientesVentasConArticulos(pool *firebird.Pool) clientes.VentasConArticulosReader {
	return clientesfb.NewVentasConArticulosReader(pool)
}

func provideGarantiasVentas(reader clientes.VentasConArticulosReader) garantiasoutbound.VentasClientes {
	return &garantiasVentasAdapter{reader: reader}
}

// PuedeVerClientes implements the garantías port with auth's clientes:leer:
// the same permission that guards the clientes hub, so opening warranties is
// not a back door to a client's data.
func (a *garantiasVentasAdapter) PuedeVerClientes(ctx context.Context) (bool, error) {
	usuario, ok := auth.CurrentUserFromContext(ctx)
	if !ok {
		return false, nil
	}
	for _, p := range usuario.Permisos {
		if p == string(auth.PermClientesLeer) {
			return true, nil
		}
	}
	return false, nil
}

// VentasDeCliente implements the garantías port.
func (a *garantiasVentasAdapter) VentasDeCliente(
	ctx context.Context,
	clienteID int,
	ventaID *int,
) (garantiasoutbound.ClienteVentas, bool, error) {
	c, ok, err := a.reader.ClienteConVentas(ctx, clienteID, ventaID, ventasParaGarantiaLimite)
	return clienteVentasParaGarantia(c, ok, err)
}

// VentaDeClientePorFolio implements the garantías port: the sale is looked up
// among all of the client's sales, not only the most recent ones the opening
// screen lists.
func (a *garantiasVentasAdapter) VentaDeClientePorFolio(
	ctx context.Context,
	clienteID int,
	folio string,
) (garantiasoutbound.ClienteVentas, bool, error) {
	c, ok, err := a.reader.ClienteConVentaPorFolio(ctx, clienteID, folio)
	return clienteVentasParaGarantia(c, ok, err)
}

func clienteVentasParaGarantia(
	c clientes.ClienteConVentasContrato,
	ok bool,
	err error,
) (garantiasoutbound.ClienteVentas, bool, error) {
	if err != nil || !ok {
		return garantiasoutbound.ClienteVentas{}, ok, err
	}
	out := garantiasoutbound.ClienteVentas{
		ClienteID: c.ClienteID,
		Nombre:    c.Nombre,
		Domicilio: domicilioParaGarantia(c.Domicilio),
		Ventas:    make([]garantiasoutbound.VentaCliente, 0, len(c.Ventas)),
	}
	for _, v := range c.Ventas {
		out.Ventas = append(out.Ventas, ventaParaGarantia(v))
	}
	return out, true, nil
}

// domicilioParaGarantia maps the Microsip address. Localidad is the población;
// Ciudad is the city of the address, and only when Microsip has none it falls
// back to the población.
func domicilioParaGarantia(d clientes.DomicilioContrato) garantiasoutbound.DomicilioCliente {
	ciudad := strings.TrimSpace(d.Ciudad)
	if ciudad == "" {
		ciudad = d.Poblacion
	}
	return garantiasoutbound.DomicilioCliente{
		Calle:          d.Calle,
		NumeroExterior: d.NumeroExterior,
		Colonia:        d.Colonia,
		Localidad:      d.Poblacion,
		Ciudad:         ciudad,
		CodigoPostal:   d.CodigoPostal,
		GPSLat:         d.Lat,
		GPSLon:         d.Lng,
	}
}

func ventaParaGarantia(v clientes.VentaConArticulosContrato) garantiasoutbound.VentaCliente {
	out := garantiasoutbound.VentaCliente{
		VentaID:   v.DoctoPVID,
		Folio:     v.Folio,
		Fecha:     fechaDeNegocio(v.Fecha),
		Total:     v.Total,
		Saldo:     v.Saldo,
		Articulos: make([]garantiasoutbound.ArticuloVendido, 0, len(v.Articulos)),
	}
	for _, a := range v.Articulos {
		out.Articulos = append(out.Articulos, garantiasoutbound.ArticuloVendido{
			ArticuloID: a.ArticuloID,
			Clave:      a.Clave,
			Nombre:     a.Nombre,
			Unidades:   a.Unidades,
		})
	}
	return out
}

// fechaDeNegocio turns the instant the clientes reader returns for
// DOCTOS_PV.FECHA (a DATE read as midnight in the business zone) into the
// calendar date as midnight UTC, the convention of the garantías port.
func fechaDeNegocio(t time.Time) time.Time {
	l := firebird.ToWallClock(t)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}
