//nolint:misspell // vocabulario español (Productos) por convención del proyecto.
package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/abdimuy/msp-api/internal/auth"
	clientesdomain "github.com/abdimuy/msp-api/internal/clientes/domain"
	clientesoutbound "github.com/abdimuy/msp-api/internal/clientes/ports/outbound"
	garantiasoutbound "github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// ventasParaGarantiaLimite is how many of the client's most recent sales the
// "Abrir folio" screen offers. Each one costs a detail read (its articles), so
// the list is bounded.
const ventasParaGarantiaLimite = 20

// garantiasVentasAdapter implements the garantías port VentasClientes over the
// clientes read repository. Garantías is sealed (ADR-0009) and cannot import
// clientes; the composition root is the only place that knows both.
//
// It reads what the clientes repository already exposes. The main address
// there carries street, colonia and población only, so the street number, the
// postal code and the city travel empty (Localidad and Ciudad both take the
// población), and the article clave is not available. The full contract
// (clientes.VentasConArticulosReader, with those fields) needs a change in
// internal/clientes, which the money guard reserves for the owner.
type garantiasVentasAdapter struct {
	repo clientesoutbound.ClientesRepo
}

var _ garantiasoutbound.VentasClientes = (*garantiasVentasAdapter)(nil)

func provideGarantiasVentas(repo clientesoutbound.ClientesRepo) garantiasoutbound.VentasClientes {
	return &garantiasVentasAdapter{repo: repo}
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
	cliente, err := a.repo.ObtenerCliente(ctx, clienteID)
	if errors.Is(err, clientesdomain.ErrClienteNotFound) {
		return garantiasoutbound.ClienteVentas{}, false, nil
	}
	if err != nil {
		return garantiasoutbound.ClienteVentas{}, false, err
	}
	out := garantiasoutbound.ClienteVentas{
		ClienteID: clienteID,
		Nombre:    strings.TrimSpace(cliente.Nombre()),
		Domicilio: domicilioParaGarantia(cliente),
		Ventas:    []garantiasoutbound.VentaCliente{},
	}

	ids, err := a.idsDeVentas(ctx, clienteID, ventaID)
	if err != nil {
		return garantiasoutbound.ClienteVentas{}, false, err
	}
	for _, id := range ids {
		detalle, err := a.repo.ObtenerVentaDetalle(ctx, id)
		if errors.Is(err, clientesdomain.ErrVentaNotFound) {
			continue
		}
		if err != nil {
			return garantiasoutbound.ClienteVentas{}, false, err
		}
		if detalle.Venta == nil || detalle.Venta.ClienteID() != clienteID {
			// A sale of another client never reaches the folio.
			continue
		}
		out.Ventas = append(out.Ventas, ventaParaGarantia(detalle))
	}
	return out, true, nil
}

// idsDeVentas returns the one sale asked for, or the client's most recent ones.
func (a *garantiasVentasAdapter) idsDeVentas(ctx context.Context, clienteID int, ventaID *int) ([]int, error) {
	if ventaID != nil {
		return []int{*ventaID}, nil
	}
	pagina, err := a.repo.ListarVentas(ctx, clienteID, clientesoutbound.ListParams{PageSize: ventasParaGarantiaLimite})
	if err != nil {
		return nil, err
	}
	ids := make([]int, 0, len(pagina.Items))
	for _, v := range pagina.Items {
		ids = append(ids, v.DoctoPVID())
	}
	return ids, nil
}

func domicilioParaGarantia(c *clientesdomain.Cliente) garantiasoutbound.DomicilioCliente {
	dir := c.Direccion()
	poblacion := strings.TrimSpace(dir.Poblacion())
	d := garantiasoutbound.DomicilioCliente{
		Calle:     strings.TrimSpace(dir.Calle()),
		Colonia:   strings.TrimSpace(dir.Colonia()),
		Localidad: poblacion,
		Ciudad:    poblacion,
	}
	if u := c.Ubicacion(); u.Disponible {
		lat, lng := u.Lat, u.Lng
		d.GPSLat, d.GPSLon = &lat, &lng
	}
	return d
}

func ventaParaGarantia(d clientesoutbound.VentaDetalle) garantiasoutbound.VentaCliente {
	v := d.Venta
	out := garantiasoutbound.VentaCliente{
		VentaID:   v.DoctoPVID(),
		Folio:     strings.TrimSpace(v.Folio()),
		Fecha:     fechaDeNegocio(v.Fecha()),
		Total:     v.Total(),
		Saldo:     v.SaldoVenta(),
		Articulos: make([]garantiasoutbound.ArticuloVendido, 0, len(d.Productos)),
	}
	for _, p := range d.Productos {
		out.Articulos = append(out.Articulos, garantiasoutbound.ArticuloVendido{
			ArticuloID: p.ArticuloID(),
			Nombre:     strings.TrimSpace(p.Nombre()),
			Unidades:   p.Unidades(),
		})
	}
	return out
}

// fechaDeNegocio turns the instant the clientes repository returns for
// DOCTOS_PV.FECHA (a DATE read as midnight in the business zone) into the
// calendar date as midnight UTC, the convention of the garantías port.
func fechaDeNegocio(t time.Time) time.Time {
	l := firebird.ToWallClock(t)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}
