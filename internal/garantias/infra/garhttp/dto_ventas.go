package garhttp

// VentasDeClienteRequest es la entrada de GET /garantias/clientes/{cliente_id}/ventas.
type VentasDeClienteRequest struct {
	ClienteID string `path:"cliente_id"`
	// Folio es opcional: con él la respuesta trae sólo esa venta (cero o una),
	// de cualquier antigüedad. Sin él, las ventas recientes.
	Folio string `query:"folio" maxLength:"64" doc:"Folio de venta: devuelve sólo esa venta del cliente, de cualquier antigüedad"`
}

// DomicilioClienteDTO es el domicilio principal del cliente. Los campos que
// el sistema de ventas no tiene no viajan.
type DomicilioClienteDTO struct {
	Calle          string  `json:"calle"`
	NumeroExterior *string `json:"numero_exterior,omitempty"`
	Colonia        *string `json:"colonia,omitempty"`
	Localidad      *string `json:"localidad,omitempty"`
	Ciudad         *string `json:"ciudad,omitempty"`
	CodigoPostal   *string `json:"codigo_postal,omitempty"`
}

// ClienteVentasDTO es el cliente de la venta.
type ClienteVentasDTO struct {
	ClienteID int                 `json:"cliente_id"`
	Nombre    string              `json:"nombre"`
	Domicilio DomicilioClienteDTO `json:"domicilio"`
}

// ArticuloVendidoDTO es un artículo de la venta.
type ArticuloVendidoDTO struct {
	ArticuloID int     `json:"articulo_id"`
	Clave      *string `json:"clave,omitempty"`
	Nombre     string  `json:"nombre"`
	Unidades   string  `json:"unidades" doc:"Decimal como texto"`
}

// FolioRefDTO identifica un folio.
type FolioRefDTO struct {
	ID    string `json:"id" format:"uuid"`
	Folio string `json:"folio"`
}

// VentaParaGarantiaDTO es una venta para elegir al abrir un folio. Lleva sólo
// lo que la pantalla necesita para elegirla: folio, fecha, artículos, vigencia
// y el estado de cuenta como estado. Total y saldo no salen del servidor.
type VentaParaGarantiaDTO struct {
	VentaID         int                  `json:"venta_id"`
	Folio           string               `json:"folio"`
	Fecha           string               `json:"fecha" format:"date"`
	EstadoCuenta    CodigoEtiquetaDTO    `json:"estado_cuenta" doc:"liquidada o saldo_pendiente; los montos no viajan"`
	VigenciaHasta   string               `json:"vigencia_hasta" format:"date"`
	GarantiaVigente bool                 `json:"garantia_vigente"`
	Articulos       []ArticuloVendidoDTO `json:"articulos"`
	GarantiaAbierta *FolioRefDTO         `json:"garantia_abierta,omitempty" doc:"Folio no cerrado ni cancelado de esta venta, si ya existe"`
}

// VentasDeClienteResponse es la respuesta de GET /garantias/clientes/{cliente_id}/ventas.
type VentasDeClienteResponse struct {
	Body struct {
		Cliente ClienteVentasDTO       `json:"cliente"`
		Ventas  []VentaParaGarantiaDTO `json:"ventas"`
	}
}
