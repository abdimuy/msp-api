// Package garhttp contiene el transporte HTTP del módulo de garantías.
//
//nolint:misspell // vocabulario español (comando, justificación) por convención del proyecto.
package garhttp

// FiltrosBandejaParams son los filtros que comparten GET /garantias y
// GET /garantias/contadores: todos los de la bandeja excepto la vista y la
// paginación. Los dos handlers los traducen con buildFiltrosBandeja.
// Todos llegan como string porque Huma no maneja bien punteros en query params.
type FiltrosBandejaParams struct {
	Q         string `query:"q" required:"false" doc:"Busca por folio, nombre del cliente o descripción de un artículo, sin distinguir mayúsculas ni acentos; hasta 60 caracteres"`
	Estado    string `query:"estado" required:"false"`
	Origen    string `query:"origen" required:"false"`
	ClienteID string `query:"cliente_id" required:"false"`
	Etapa     string `query:"etapa" required:"false" doc:"Folios con al menos un artículo en esta etapa"`
	Ubicacion string `query:"ubicacion" required:"false" doc:"Folios con al menos un artículo en esta ubicación"`
	Desde     string `query:"desde" required:"false" doc:"Folios creados desde este instante (RFC3339, inclusive)"`
	Hasta     string `query:"hasta" required:"false" doc:"Folios creados antes de este instante (RFC3339, exclusivo)"`
	Mios      string `query:"mios" required:"false" doc:"true: sólo los folios que abrió el usuario autenticado"`
}

// ListarGarantiasRequest representa los filtros y la paginación de la bandeja.
type ListarGarantiasRequest struct {
	FiltrosBandejaParams

	Cursor string `query:"cursor" required:"false"`
	Limit  string `query:"limit" required:"false"`
	Vista  string `query:"vista" required:"false" doc:"Vista de pendientes: por_recibir, en_revision, proveedor_taller, por_entregar o por_cerrar"`
}

// ContadoresRequest representa los filtros de GET /garantias/contadores: los
// mismos de GET /garantias excepto vista y paginación.
type ContadoresRequest struct {
	FiltrosBandejaParams
}

// ContadorVistaDTO es el total de una vista de pendientes.
type ContadorVistaDTO struct {
	Codigo   string `json:"codigo"`
	Etiqueta string `json:"etiqueta"`
	Total    int    `json:"total"`
}

// ContadoresResponse son los totales de la bandeja por vista.
type ContadoresResponse struct {
	Body struct {
		Todas  int                `json:"todas" doc:"Todos los folios que cumplen los filtros, en cualquier estado"`
		Vistas []ContadorVistaDTO `json:"vistas" doc:"Las cinco vistas, siempre en el mismo orden y con 0 si no hay folios"`
	}
}

// SiguientePasoDTO es el botón principal que propone el servidor.
type SiguientePasoDTO struct {
	Accion       string  `json:"accion" doc:"Comando a ejecutar: agregar_articulo, vincular_venta, iniciar_proceso, avanzar_articulo, registrar_diagnostico, registrar_dictamen, respuesta_cliente, registrar_desenlace, marcar_listo_entrega, entregar o cerrar"`
	Etiqueta     string  `json:"etiqueta"`
	ArticuloID   *string `json:"articulo_id,omitempty" format:"uuid"`
	EtapaDestino *string `json:"etapa_destino,omitempty" doc:"Sólo con avanzar_articulo"`
}

// PasoDTO es un paso de la ruta de un artículo o un hito de la bitácora.
type PasoDTO struct {
	Codigo   string  `json:"codigo"`
	Etiqueta string  `json:"etiqueta"`
	Fecha    *string `json:"fecha,omitempty" format:"date-time"`
	Estado   string  `json:"estado" enum:"hecho,actual,pendiente"`
}

// RutaArticuloDTO es la Ruta del artículo del detalle.
type RutaArticuloDTO struct {
	Tipo         string    `json:"tipo" doc:"antes_del_diagnostico, proveedor, taller, sin_falla, cambio_fisico o reingreso"`
	TipoEtiqueta string    `json:"tipo_etiqueta"`
	Pasos        []PasoDTO `json:"pasos"`
}

// CodigoEtiquetaDTO es un código con su etiqueta.
type CodigoEtiquetaDTO struct {
	Codigo   string `json:"codigo"`
	Etiqueta string `json:"etiqueta"`
}

// PasoAppDTO es uno de los cinco pasos simples de la app.
type PasoAppDTO struct {
	Numero   int    `json:"numero"`
	Etiqueta string `json:"etiqueta"`
}

// SeguimientoDTO es lo que se deriva del folio para ubicarlo en pantalla.
type SeguimientoDTO struct {
	Fase              *int               `json:"fase,omitempty" doc:"1 abierto … 5 cerrado; ausente si está cancelado"`
	FaseEtiqueta      string             `json:"fase_etiqueta"`
	EnFaseDesde       string             `json:"en_fase_desde" format:"date-time"`
	DiasEnFase        int                `json:"dias_en_fase"`
	Detenido          bool               `json:"detenido"`
	UmbralDias        *int               `json:"umbral_dias,omitempty"`
	UltimoMovimiento  string             `json:"ultimo_movimiento" format:"date-time"`
	DiasSinMovimiento int                `json:"dias_sin_movimiento"`
	SiguientePaso     *SiguientePasoDTO  `json:"siguiente_paso,omitempty"`
	Vista             *CodigoEtiquetaDTO `json:"vista,omitempty"`
	GrupoApp          CodigoEtiquetaDTO  `json:"grupo_app"`
	PasoApp           *PasoAppDTO        `json:"paso_app,omitempty"`
	ArticuloPrincipal *string            `json:"articulo_principal,omitempty" doc:"Descripción del primer artículo original"`
	Hitos             []PasoDTO          `json:"hitos" doc:"Bitácora del folio con fechas"`
}

// AuditoriaEntregaDTO es la pestaña Auditoría del detalle.
type AuditoriaEntregaDTO struct {
	Resultado             string   `json:"resultado" doc:"sin_desvio, con_desvio, no_aplica o sin_ubicacion"`
	ResultadoEtiqueta     string   `json:"resultado_etiqueta"`
	DistanciaM            *float64 `json:"distancia_m,omitempty"`
	EntregadoEn           *string  `json:"entregado_en,omitempty" format:"date-time"`
	RequiereJustificacion bool     `json:"requiere_justificacion" doc:"true si al cerrar se pedirá justificación"`
}

// ObtenerGarantiaRequest representa el UUID recibido en la ruta.
type ObtenerGarantiaRequest struct {
	ID string `path:"id"`
}

// GarantiaDTO es la representación HTTP de un folio.
type GarantiaDTO struct {
	ID            string  `json:"id" format:"uuid"`
	Folio         string  `json:"folio"`
	Origen        string  `json:"origen"`
	ClienteID     *int    `json:"cliente_id,omitempty"`
	ClienteNombre *string `json:"cliente_nombre,omitempty" doc:"Nombre del cliente guardado al abrir el folio; no viaja en folios de piso"`
	VentaID       *int    `json:"venta_id,omitempty"`
	// VentaPorVincular viaja siempre: true cuando es un folio de cliente sin
	// venta. Mientras sea true el folio sólo avanza hasta recolectado.
	VentaPorVincular    bool          `json:"venta_por_vincular" doc:"true si es un folio de cliente sin venta; la acción vincular_venta lo resuelve"`
	VentaFolioCapturado *string       `json:"venta_folio_capturado,omitempty" doc:"Folio de venta que mandó el teléfono y que ninguna venta del cliente tenía; sólo mientras el folio sigue sin venta"`
	EstadoCuenta        *string       `json:"estado_cuenta,omitempty"`
	Estado              string        `json:"estado"`
	Description         string        `json:"description"`
	VigenciaHasta       *string       `json:"vigencia_hasta,omitempty" format:"date"`
	Calle               *string       `json:"calle,omitempty"`
	NumeroExterior      *string       `json:"numero_exterior,omitempty"`
	Colonia             *string       `json:"colonia,omitempty"`
	Localidad           *string       `json:"localidad,omitempty"`
	Ciudad              *string       `json:"ciudad,omitempty"`
	CodigoPostal        *string       `json:"codigo_postal,omitempty"`
	GPSLat              *float64      `json:"gps_lat,omitempty"`
	GPSLon              *float64      `json:"gps_lon,omitempty"`
	AbiertoPor          string        `json:"abierto_por"`
	CerradoEn           *string       `json:"cerrado_en,omitempty" format:"date-time"`
	CreatedAt           string        `json:"created_at" format:"date-time"`
	UpdatedAt           string        `json:"updated_at" format:"date-time"`
	Articulos           []ArticuloDTO `json:"articulos"`
	// AccionesDisponibles viaja siempre (bandeja, detalle y comandos), vacía
	// si el folio no acepta ningún comando de folio. Es lo permitido; el
	// botón sugerido es seguimiento.siguiente_paso.
	AccionesDisponibles []AccionFolioDTO `json:"acciones_disponibles" doc:"Comandos de folio que el API acepta ahora por el estado del folio y sus artículos; lista vacía si ninguno. No revisa permisos ni el cuerpo"`
	// Seguimiento viaja en la bandeja y en el detalle; las respuestas de los
	// comandos no lo traen.
	Seguimiento *SeguimientoDTO `json:"seguimiento,omitempty"`
}

// ArticuloDTO es la representación HTTP de un artículo de la garantía.
type ArticuloDTO struct {
	ID          string  `json:"id" format:"uuid"`
	GarantiaID  string  `json:"garantia_id" format:"uuid"`
	Rol         string  `json:"rol"`
	ReemplazaA  *string `json:"reemplaza_a,omitempty" format:"uuid"`
	ArticuloID  *int    `json:"articulo_id,omitempty"`
	Clave       string  `json:"clave"`
	Description string  `json:"description"`
	Ruta        *string `json:"ruta,omitempty"`
	Etapa       string  `json:"etapa"`
	Ubicacion   string  `json:"ubicacion"`
	Dictamen    *string `json:"dictamen,omitempty"`
	Desenlace   *string `json:"desenlace,omitempty"`
	CerradoEn   *string `json:"cerrado_en,omitempty" format:"date-time"`
	CreatedAt   string  `json:"created_at" format:"date-time"`
	UpdatedAt   string  `json:"updated_at" format:"date-time"`
	// AccionesDisponibles viaja siempre (bandeja, detalle y comandos), vacía
	// si el artículo no acepta nada.
	AccionesDisponibles []AccionDisponibleDTO `json:"acciones_disponibles" doc:"Comandos de este artículo que el API acepta ahora; lista vacía si ninguno"`
	// RutaArticulo y SiguientePaso sólo viajan en el detalle.
	RutaArticulo  *RutaArticuloDTO  `json:"ruta_articulo,omitempty"`
	SiguientePaso *SiguientePasoDTO `json:"siguiente_paso,omitempty"`
}

// AccionDisponibleDTO es un comando que el artículo acepta en su estado actual.
type AccionDisponibleDTO struct {
	Accion       string  `json:"accion" doc:"avanzar_articulo (…/avanzar), registrar_diagnostico (…/diagnostico), registrar_dictamen (…/dictamen), cambio_fisico (…/cambio-fisico), no_devuelto (…/no-devuelto), registrar_desenlace (…/desenlace) o mover_articulo (…/mover)"`
	Etiqueta     string  `json:"etiqueta"`
	EtapaDestino *string `json:"etapa_destino,omitempty" doc:"Sólo con avanzar_articulo: una entrada por etapa destino válida"`
}

// AccionFolioDTO es un comando de folio que el folio acepta en su estado actual.
type AccionFolioDTO struct {
	Accion   string `json:"accion" doc:"agregar_articulo (POST /garantias/{id}/articulos), vincular_venta (…/vincular-venta), iniciar_proceso (…/iniciar-proceso), marcar_listo_entrega (…/listo-entrega), entregar (…/entregar), cerrar (…/cerrar) o cancelar (…/cancelar)"`
	Etiqueta string `json:"etiqueta"`
}

// EventoDTO representa una entrada de la línea de tiempo.
type EventoDTO struct {
	ID                string      `json:"id" format:"uuid"`
	GarantiaID        string      `json:"garantia_id" format:"uuid"`
	ArticuloRef       *string     `json:"articulo_ref,omitempty" format:"uuid"`
	Tipo              string      `json:"tipo"`
	Etiqueta          string      `json:"etiqueta" doc:"Nombre corto del evento para la línea de tiempo de la app; nunca vacío"`
	Detalle           string      `json:"detalle" doc:"Segunda línea armada por el servidor (etapas, ubicación, quién decide, motivo, artículo); vacía si no hay nada útil. No repite description"`
	Description       string      `json:"description"`
	EtapaDesde        *string     `json:"etapa_desde,omitempty"`
	EtapaHasta        *string     `json:"etapa_hasta,omitempty"`
	Usuario           string      `json:"usuario"`
	RolDecisor        *string     `json:"rol_decisor,omitempty"`
	GPSLat            *float64    `json:"gps_lat,omitempty"`
	GPSLon            *float64    `json:"gps_lon,omitempty"`
	CreatedAt         string      `json:"created_at" format:"date-time"`
	DeviceCreatedAt   string      `json:"device_created_at" format:"date-time"`
	ClaveIdempotencia string      `json:"clave_idempotencia"`
	DistanciaEntregaM *float64    `json:"distancia_entrega_m,omitempty"`
	AuditoriaGPS      *string     `json:"auditoria_gps,omitempty"`
	Motivo            *string     `json:"motivo,omitempty" doc:"Sólo en entrega_fallida: código de motivos_no_entrega"`
	Imagenes          []ImagenDTO `json:"imagenes"`
}

// ListarGarantiasResponse es la respuesta paginada de la bandeja.
type ListarGarantiasResponse struct {
	Body struct {
		Items      []GarantiaDTO `json:"items"`
		NextCursor string        `json:"next_cursor"`
		HasMore    bool          `json:"has_more"`
	}
}

// ObtenerGarantiaResponse devuelve el folio y su línea de tiempo.
type ObtenerGarantiaResponse struct {
	Body struct {
		Garantia  GarantiaDTO          `json:"garantia"`
		Eventos   []EventoDTO          `json:"eventos"`
		Auditoria *AuditoriaEntregaDTO `json:"auditoria_entrega,omitempty" doc:"Sólo con el folio entregado o cerrado"`
	}
}
