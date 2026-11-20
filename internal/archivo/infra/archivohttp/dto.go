//nolint:misspell // archivo vocabulary is Spanish per project convention.
package archivohttp

import (
	"time"

	"github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

// ArchivoDetalleDTO is the read-only detail of an archived sale.
type ArchivoDetalleDTO struct {
	ID              string        `json:"id"`
	NombreCliente   string        `json:"nombre_cliente"`
	Telefono        string        `json:"telefono"`
	Direccion       string        `json:"direccion"`
	NumeroExterior  string        `json:"numero_exterior"`
	Colonia         string        `json:"colonia"`
	Poblacion       string        `json:"poblacion"`
	Ciudad          string        `json:"ciudad"`
	Latitud         *float64      `json:"latitud"`
	Longitud        *float64      `json:"longitud"`
	Aval            string        `json:"aval"`
	Nota            string        `json:"nota"`
	FechaVenta      string        `json:"fecha_venta"`
	TipoVenta       *string       `json:"tipo_venta"`
	PlanTexto       string        `json:"plan_texto"`
	PrecioTotal     string        `json:"precio_total"`
	Enganche        string        `json:"enganche"`
	Parcialidad     string        `json:"parcialidad"`
	FrecPago        string        `json:"frec_pago"`
	DiaCobranza     string        `json:"dia_cobranza"`
	MontoCortoPlazo string        `json:"monto_corto_plazo"`
	PlazoCortoMeses int           `json:"plazo_corto_meses"`
	Articulos       []ArticuloDTO `json:"articulos"`
	Combos          []ComboDTO    `json:"combos"`
	Vendedores      []VendedorDTO `json:"vendedores"`
	CapturadaPor    string        `json:"capturada_por"`
	Imagenes        []ImagenDTO   `json:"imagenes"`
}

// ArticuloDTO is a line item.
type ArticuloDTO struct {
	ArticuloID       int    `json:"articulo_id"`
	Nombre           string `json:"nombre"`
	Cantidad         string `json:"cantidad"`
	PrecioLista      string `json:"precio_lista"`
	PrecioCortoPlazo string `json:"precio_corto_plazo"`
	PrecioContado    string `json:"precio_contado"`
	ComboID          string `json:"combo_id"`
}

// ComboDTO is a bundle.
type ComboDTO struct {
	ComboID          string `json:"combo_id"`
	Nombre           string `json:"nombre"`
	PrecioLista      string `json:"precio_lista"`
	PrecioCortoPlazo string `json:"precio_corto_plazo"`
	PrecioContado    string `json:"precio_contado"`
}

// VendedorDTO is a salesperson.
type VendedorDTO struct {
	Email  string `json:"email"`
	Nombre string `json:"nombre"`
}

// ImagenDTO is a photo reference; the raw path is never exposed.
type ImagenDTO struct {
	ID          string `json:"id"`
	Mime        string `json:"mime"`
	FechaSubida string `json:"fecha_subida"`
}

func toDetalleDTO(v outbound.Venta) ArchivoDetalleDTO {
	d := ArchivoDetalleDTO{
		ID: v.ID.String(), NombreCliente: v.NombreCliente, Telefono: v.Telefono,
		Direccion: v.Direccion, NumeroExterior: v.NumeroExterior, Colonia: v.Colonia,
		Poblacion: v.Poblacion, Ciudad: v.Ciudad, Latitud: v.Latitud, Longitud: v.Longitud,
		Aval: v.Aval, Nota: v.Nota,
		FechaVenta:      v.FechaVenta.UTC().Format(time.RFC3339),
		TipoVenta:       v.TipoVenta,
		PlanTexto:       app.PlanTexto(v.TipoVenta, v.Parcialidad, v.FrecPago, v.DiaCobranza),
		PrecioTotal:     v.PrecioTotal.StringFixed(2),
		Enganche:        v.Enganche.StringFixed(2),
		Parcialidad:     v.Parcialidad.StringFixed(2),
		FrecPago:        v.FrecPago,
		DiaCobranza:     v.DiaCobranza,
		MontoCortoPlazo: v.MontoCortoPlazo.StringFixed(2),
		PlazoCortoMeses: v.PlazoCortoMeses,
		CapturadaPor:    app.CapturadaPor(v),
		Articulos:       make([]ArticuloDTO, 0, len(v.Articulos)),
		Combos:          make([]ComboDTO, 0, len(v.Combos)),
		Vendedores:      make([]VendedorDTO, 0, len(v.Vendedores)),
		Imagenes:        make([]ImagenDTO, 0, len(v.Imagenes)),
	}
	for _, a := range v.Articulos {
		d.Articulos = append(d.Articulos, ArticuloDTO{
			ArticuloID: a.ArticuloID, Nombre: a.Nombre, Cantidad: a.Cantidad.String(),
			PrecioLista:      a.PrecioLista.StringFixed(2),
			PrecioCortoPlazo: a.PrecioCortoPlazo.StringFixed(2),
			PrecioContado:    a.PrecioContado.StringFixed(2),
			ComboID:          a.ComboID,
		})
	}
	for _, c := range v.Combos {
		d.Combos = append(d.Combos, ComboDTO{
			ComboID: c.ComboID, Nombre: c.Nombre,
			PrecioLista:      c.PrecioLista.StringFixed(2),
			PrecioCortoPlazo: c.PrecioCortoPlazo.StringFixed(2),
			PrecioContado:    c.PrecioContado.StringFixed(2),
		})
	}
	for _, x := range v.Vendedores {
		d.Vendedores = append(d.Vendedores, VendedorDTO{Email: x.Email, Nombre: x.Nombre})
	}
	for _, im := range v.Imagenes {
		d.Imagenes = append(d.Imagenes, ImagenDTO{
			ID: im.ID, Mime: im.Mime, FechaSubida: im.FechaSubida.UTC().Format(time.RFC3339),
		})
	}
	return d
}
