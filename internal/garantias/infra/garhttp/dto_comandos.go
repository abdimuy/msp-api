//nolint:misspell // vocabulario español (comando, Comandos) por convención del proyecto.
package garhttp

import (
	"time"

	"github.com/danielgtaylor/huma/v2"
)

// ComandoBase carries the fields every command body shares: the device clock
// that stamps the event and the coordinates the agent captured. It is embedded
// so the JSON stays flat and Huma documents the fields once per operation.
type ComandoBase struct {
	DeviceCreatedAt time.Time `json:"device_created_at" format:"date-time" doc:"Momento en que el dispositivo registró la operación (RFC3339)"`
	GPSLat          *float64  `json:"gps_lat,omitempty"  minimum:"-90"  maximum:"90"  doc:"Latitud del agente; opcional"`
	GPSLon          *float64  `json:"gps_lon,omitempty"  minimum:"-180" maximum:"180" doc:"Longitud del agente; opcional"`
}

// AbrirGarantiaBody es el cuerpo de POST /garantias. Los datos de domicilio
// sólo aplican al origen cliente; el dominio los rechaza en un folio de piso.
type AbrirGarantiaBody struct {
	ComandoBase
	Origen         string     `json:"origen"                    enum:"piso,cliente"`
	ClienteID      *int       `json:"cliente_id,omitempty"      minimum:"1"`
	VentaID        *int       `json:"venta_id,omitempty"        minimum:"1" doc:"Venta del cliente. Mutuamente exclusivo con venta_folio; sin ninguno de los dos el folio queda por vincular"`
	VentaFolio     string     `json:"venta_folio,omitempty"     doc:"Folio de la venta que tiene el teléfono; el servidor lo busca entre las ventas del cliente y, si ninguna lo tiene, el folio queda por vincular y el texto se guarda (máx. 20 caracteres sin contar espacios de los extremos)"`
	EstadoCuenta   *string    `json:"estado_cuenta,omitempty"   enum:"liquidada,saldo_pendiente"`
	Description    string     `json:"description,omitempty"     maxLength:"500"`
	VigenciaHasta  *time.Time `json:"vigencia_hasta,omitempty"  format:"date-time"`
	Calle          string     `json:"calle,omitempty"           maxLength:"100"`
	NumeroExterior string     `json:"numero_exterior,omitempty" maxLength:"20"`
	Colonia        string     `json:"colonia,omitempty"         maxLength:"100"`
	Localidad      string     `json:"localidad,omitempty"       maxLength:"100"`
	Ciudad         string     `json:"ciudad,omitempty"          maxLength:"100"`
	CodigoPostal   string     `json:"codigo_postal,omitempty"   maxLength:"10"`
}

// VincularVentaBody es el cuerpo de POST /garantias/{id}/vincular-venta.
type VincularVentaBody struct {
	ComandoBase
	VentaID int `json:"venta_id" minimum:"1" doc:"Venta del cliente del folio (DOCTO_PV_ID)"`
}

// IniciarProcesoBody es el cuerpo de POST /garantias/{id}/iniciar-proceso.
type IniciarProcesoBody struct {
	ComandoBase
}

// MarcarListoEntregaBody es el cuerpo de POST /garantias/{id}/listo-entrega.
type MarcarListoEntregaBody struct {
	ComandoBase
}

// EntregarBody es el cuerpo multipart de POST /garantias/{id}/entregar.
//
// Huma no admite punteros en campos de formulario, así que las coordenadas
// viajan como texto y el handler las parsea. Las dos son opcionales: sin
// ninguna, la entrega se guarda "sin ubicación" (D7); con sólo una, se
// rechaza como gps inválido. La firma ya no se pide; si un teléfono viejo la
// manda, se guarda igual que antes.
type EntregarBody struct {
	DeviceCreatedAt time.Time     `form:"device_created_at" doc:"Momento en que el dispositivo registró la entrega (RFC3339)"`
	GPSLat          string        `form:"gps_lat" required:"false" doc:"Latitud del agente; opcional, va junto con gps_lon"`
	GPSLon          string        `form:"gps_lon" required:"false" doc:"Longitud del agente; opcional, va junto con gps_lat"`
	Firma           huma.FormFile `form:"firma"   required:"false" doc:"Ya no se pide. Si llega: JPEG o PNG, máximo 1 MB"`
}

// CerrarBody es el cuerpo de POST /garantias/{id}/cerrar.
type CerrarBody struct {
	ComandoBase
	JustificacionDesvio string `json:"justificacion_desvio,omitempty" maxLength:"500" doc:"Explicación obligatoria cuando la entrega se desvió del punto de recolección"`
}

// CancelarBody es el cuerpo de POST /garantias/{id}/cancelar.
type CancelarBody struct {
	ComandoBase
	Motivo string `json:"motivo" maxLength:"500" doc:"Razón de la cancelación"`
}

// RegistrarEntregaFallidaBody es el cuerpo de POST /garantias/{id}/no-entregado.
type RegistrarEntregaFallidaBody struct {
	ComandoBase
	Motivo string `json:"motivo" enum:"no_habia_nadie,no_lo_quiso_recibir,direccion_no_encontrada,otro" doc:"Código del catálogo motivos_no_entrega"`
	Nota   string `json:"nota,omitempty" maxLength:"500" doc:"Nota opcional del cobrador"`
}

// AgregarArticuloBody es el cuerpo de POST /garantias/{id}/articulos.
type AgregarArticuloBody struct {
	ComandoBase
	ArticuloID  *int   `json:"articulo_id,omitempty"  minimum:"1" doc:"ID del artículo en Microsip, si lo tiene"`
	Clave       string `json:"clave"                  maxLength:"50" doc:"Clave o identificador físico del artículo"`
	Description string `json:"description,omitempty"  maxLength:"500"`
}

// AvanzarArticuloBody es el cuerpo de POST /garantias/{id}/articulos/{aid}/avanzar.
type AvanzarArticuloBody struct {
	ComandoBase
	EtapaDestino string `json:"etapa_destino" enum:"registrado,pendiente_recoleccion,recolectado,en_revision,orden_generada,enviado_proveedor,dictamen_recibido,reparado_proveedor,espera_respuesta_cliente,en_taller,reparado_taller,cambio_autorizado,listo_entrega,entregado,reingresado_inventario,standby,segunda_mano,desarmado,merma"`
}

// RegistrarDiagnosticoBody es el cuerpo de POST /garantias/{id}/articulos/{aid}/diagnostico.
type RegistrarDiagnosticoBody struct {
	ComandoBase
	Ruta       string `json:"ruta"`
	RolDecisor string `json:"rol_decisor,omitempty"`
}

// RegistrarDictamenBody es el cuerpo de POST /garantias/{id}/articulos/{aid}/dictamen.
type RegistrarDictamenBody struct {
	ComandoBase
	Dictamen string `json:"dictamen"`
}

// MoverArticuloBody es el cuerpo de POST /garantias/{id}/articulos/{aid}/mover.
type MoverArticuloBody struct {
	ComandoBase
	Ubicacion string `json:"ubicacion" enum:"domicilio_cliente,en_transito,almacen_revision,taller,proveedor,almacen_segunda_mano,entregado,baja"`
}

// AutorizarCambioFisicoBody es el cuerpo de POST /garantias/{id}/articulos/{aid}/cambio-fisico.
type AutorizarCambioFisicoBody struct {
	ComandoBase
	RolDecisor string `json:"rol_decisor,omitempty"`
}

// MarcarNoDevueltoBody es el cuerpo de POST /garantias/{id}/articulos/{aid}/no-devuelto.
type MarcarNoDevueltoBody struct {
	ComandoBase
	RolDecisor string `json:"rol_decisor,omitempty"`
}

// RegistrarDesenlaceBody es el cuerpo de POST /garantias/{id}/articulos/{aid}/desenlace.
type RegistrarDesenlaceBody struct {
	ComandoBase
	Desenlace  string `json:"desenlace"`
	RolDecisor string `json:"rol_decisor,omitempty"`
}

// Las siguientes entradas embeben EncabezadoIdempotencia y el path, que es lo
// que Huma lee para validar antes de entrar al handler.

// AbrirGarantiaRequest es la entrada de POST /garantias.
type AbrirGarantiaRequest struct {
	EncabezadoIdempotencia
	Body AbrirGarantiaBody
}

// VincularVentaRequest es la entrada de POST /garantias/{id}/vincular-venta.
type VincularVentaRequest struct {
	EncabezadoIdempotencia
	ID   string `path:"id" format:"uuid"`
	Body VincularVentaBody
}

// IniciarProcesoRequest es la entrada de POST /garantias/{id}/iniciar-proceso.
type IniciarProcesoRequest struct {
	EncabezadoIdempotencia
	ID   string `path:"id" format:"uuid"`
	Body IniciarProcesoBody
}

// MarcarListoEntregaRequest es la entrada de POST /garantias/{id}/listo-entrega.
type MarcarListoEntregaRequest struct {
	EncabezadoIdempotencia
	ID   string `path:"id" format:"uuid"`
	Body MarcarListoEntregaBody
}

// EntregarRequest es la entrada de POST /garantias/{id}/entregar.
type EntregarRequest struct {
	EncabezadoIdempotencia
	ID      string `path:"id" format:"uuid"`
	RawBody huma.MultipartFormFiles[EntregarBody]
}

// CerrarRequest es la entrada de POST /garantias/{id}/cerrar.
type CerrarRequest struct {
	EncabezadoIdempotencia
	ID   string `path:"id" format:"uuid"`
	Body CerrarBody
}

// CancelarRequest es la entrada de POST /garantias/{id}/cancelar.
type CancelarRequest struct {
	EncabezadoIdempotencia
	ID   string `path:"id" format:"uuid"`
	Body CancelarBody
}

// RegistrarEntregaFallidaRequest es la entrada de POST /garantias/{id}/no-entregado.
type RegistrarEntregaFallidaRequest struct {
	EncabezadoIdempotencia
	ID   string `path:"id" format:"uuid"`
	Body RegistrarEntregaFallidaBody
}

// AgregarArticuloRequest es la entrada de POST /garantias/{id}/articulos.
type AgregarArticuloRequest struct {
	EncabezadoIdempotencia
	ID   string `path:"id" format:"uuid"`
	Body AgregarArticuloBody
}

// AvanzarArticuloRequest es la entrada de POST /garantias/{id}/articulos/{aid}/avanzar.
type AvanzarArticuloRequest struct {
	EncabezadoIdempotencia
	ID         string `path:"id"  format:"uuid"`
	ArticuloID string `path:"aid" format:"uuid"`
	Body       AvanzarArticuloBody
}

// RegistrarDiagnosticoRequest es la entrada de POST /garantias/{id}/articulos/{aid}/diagnostico.
type RegistrarDiagnosticoRequest struct {
	EncabezadoIdempotencia
	ID         string `path:"id"  format:"uuid"`
	ArticuloID string `path:"aid" format:"uuid"`
	Body       RegistrarDiagnosticoBody
}

// RegistrarDictamenRequest es la entrada de POST /garantias/{id}/articulos/{aid}/dictamen.
type RegistrarDictamenRequest struct {
	EncabezadoIdempotencia
	ID         string `path:"id"  format:"uuid"`
	ArticuloID string `path:"aid" format:"uuid"`
	Body       RegistrarDictamenBody
}

// MoverArticuloRequest es la entrada de POST /garantias/{id}/articulos/{aid}/mover.
type MoverArticuloRequest struct {
	EncabezadoIdempotencia
	ID         string `path:"id"  format:"uuid"`
	ArticuloID string `path:"aid" format:"uuid"`
	Body       MoverArticuloBody
}

// AutorizarCambioFisicoRequest es la entrada de POST /garantias/{id}/articulos/{aid}/cambio-fisico.
type AutorizarCambioFisicoRequest struct {
	EncabezadoIdempotencia
	ID         string `path:"id"  format:"uuid"`
	ArticuloID string `path:"aid" format:"uuid"`
	Body       AutorizarCambioFisicoBody
}

// MarcarNoDevueltoRequest es la entrada de POST /garantias/{id}/articulos/{aid}/no-devuelto.
type MarcarNoDevueltoRequest struct {
	EncabezadoIdempotencia
	ID         string `path:"id"  format:"uuid"`
	ArticuloID string `path:"aid" format:"uuid"`
	Body       MarcarNoDevueltoBody
}

// RegistrarDesenlaceRequest es la entrada de POST /garantias/{id}/articulos/{aid}/desenlace.
type RegistrarDesenlaceRequest struct {
	EncabezadoIdempotencia
	ID         string `path:"id"  format:"uuid"`
	ArticuloID string `path:"aid" format:"uuid"`
	Body       RegistrarDesenlaceBody
}

// GarantiaRespuesta es la respuesta común de las rutas de comandos: el folio
// completo, sin la línea de tiempo.
type GarantiaRespuesta struct {
	Body GarantiaDTO
}
