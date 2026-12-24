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

// FolioRefDTO identifica un folio abierto y trae la banda de garantía que la
// app del cobrador pinta en el detalle de venta y de cliente. Todo lo decide
// el servidor; el teléfono sólo pinta.
type FolioRefDTO struct {
	ID         string `json:"id" format:"uuid"`
	Folio      string `json:"folio"`
	Estado     string `json:"estado" enum:"por_recolectar,en_oficina,por_entregar,terminado" doc:"Grupo de la app: lo mismo que la lista de garantías del cobrador"`
	Paso       int    `json:"paso" minimum:"0" maximum:"5" doc:"Paso simple de la app, 1 a 5 (Abierto, Recolectado, En la oficina, Listo para entregar, Entregado)"`
	PasosTotal int    `json:"pasos_total" doc:"Siempre 5: el «de 5» de «paso 3 de 5»"`
	Etiqueta   string `json:"etiqueta" doc:"Nombre del paso, igual que en la lista de garantías de la app"`
	Desde      string `json:"desde" format:"date-time" doc:"Cuándo entró el folio a su estado actual (RFC3339 UTC)"`
	DiasEnFase int    `json:"dias_en_fase" doc:"Días completos en su estado actual"`
	Detenido   bool   `json:"detenido" doc:"Lleva en su estado el umbral de días o más"`
	Tono       string `json:"tono" enum:"en_curso,te_toca,lista,atencion" doc:"Color de la banda: atencion si está detenido; si no, lista (por entregar), te_toca (por recolectar) o en_curso"`
	TeToca     string `json:"te_toca" doc:"Lo que le toca al cobrador; vacío cuando no le toca nada"`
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
		// GarantiasPorVincular son los folios de cliente abiertos que todavía
		// no tienen venta: no salen en ninguna venta de la lista.
		GarantiasPorVincular []FolioRefDTO `json:"garantias_por_vincular" doc:"Folios abiertos del cliente sin venta todavía (por vincular), con la misma forma que garantia_abierta"`
	}
}
