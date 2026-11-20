package archivo

import "github.com/abdimuy/msp-api/internal/archivo/ports/outbound"

// ResumenDe maps a Venta to its contract Resumen. Called only from the app
// layer of this module.
func ResumenDe(v outbound.Venta, capturadaPor string) Resumen {
	vend := make([]VendedorResumen, 0, len(v.Vendedores))
	for _, x := range v.Vendedores {
		vend = append(vend, VendedorResumen{Email: x.Email, Nombre: x.Nombre})
	}
	// Same list and order as the detail (toDetalleDTO): the desktop opens the
	// detail at the index picked in the preview, so nothing is dropped here
	// (a bad path simply fails when the blob is opened, as in the detail).
	imgs := make([]ImagenResumen, 0, len(v.Imagenes))
	for _, im := range v.Imagenes {
		imgs = append(imgs, ImagenResumen{ID: im.ID, Descripcion: im.Descripcion, Mime: im.Mime, Fecha: im.FechaSubida})
	}
	return Resumen{
		ID: v.ID, NombreCliente: v.NombreCliente, Telefono: v.Telefono,
		Calle: v.Direccion, NumeroExterior: v.NumeroExterior, Colonia: v.Colonia,
		Poblacion: v.Poblacion, Ciudad: v.Ciudad, CapturadaPor: capturadaPor,
		CapturadoPorEmail: v.CapturadoPorEmail, ZonaClienteID: v.ZonaClienteID,
		Latitud: v.Latitud, Longitud: v.Longitud, FechaVenta: v.FechaVenta,
		TipoVenta: v.TipoVenta, PrecioTotal: v.PrecioTotal, Vendedores: vend, Imagenes: imgs,
	}
}
