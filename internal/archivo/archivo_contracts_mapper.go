package archivo

import "github.com/abdimuy/msp-api/internal/archivo/ports/outbound"

// ResumenDe maps a Venta to its contract Resumen. Called only from the app
// layer of this module.
func ResumenDe(v outbound.Venta, capturadaPor string) Resumen {
	vend := make([]VendedorResumen, 0, len(v.Vendedores))
	for _, x := range v.Vendedores {
		vend = append(vend, VendedorResumen{Email: x.Email, Nombre: x.Nombre})
	}
	// Same rule as the image endpoint: a path that does not map to a storage
	// key can never be opened, so it is not listed either.
	imgs := make([]ImagenResumen, 0, len(v.Imagenes))
	for _, im := range v.Imagenes {
		if _, ok := outbound.ImagenKey(im.Path); !ok {
			continue
		}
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
