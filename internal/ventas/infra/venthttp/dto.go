// Package venthttp hosts the ventas module's HTTP transport: handlers,
// DTOs, and the Huma-over-chi router mount point. It is the outermost
// adapter layer — nothing inside the ventas module imports it.
//
//nolint:misspell // ventas vocabulary is Spanish (combos, productos, etc.) per project convention.
package venthttp

import (
	"encoding/json"

	"github.com/danielgtaylor/huma/v2"
)

// ─── Sub-DTOs ───────────────────────────────────────────────────────────────

// ClienteSnapshotDTO mirrors the embedded cliente snapshot of a venta.
type ClienteSnapshotDTO struct {
	ClienteID  *int    `json:"cliente_id,omitempty"  doc:"ID opcional del cliente en Microsip CLIENTES"`
	Nombre     string  `json:"nombre"                doc:"Nombre del cliente"`
	Telefono   *string `json:"telefono,omitempty"    doc:"Teléfono opcional de México: 10 dígitos, con o sin prefijo +52. Se aceptan separadores (espacios, guiones); se normaliza a 10 dígitos."`
	Aval       *string `json:"aval,omitempty"        doc:"Aval o responsable opcional"`
	Referencia *string `json:"referencia,omitempty"  maxLength:"99" doc:"Referencia de ubicación opcional, máx 99 caracteres (p. ej. \"casa azul esquina\")"`
}

// DireccionDTO mirrors the postal-address snapshot.
type DireccionDTO struct {
	Calle          string  `json:"calle"`
	NumeroExterior *string `json:"numero_exterior,omitempty"`
	Colonia        string  `json:"colonia"`
	Poblacion      string  `json:"poblacion"`
	Ciudad         string  `json:"ciudad"`
	ZonaClienteID  *int    `json:"zona_cliente_id,omitempty"`
	// ZonaCliente is the display name of ZonaClienteID, resolved from
	// Microsip's ZONAS_CLIENTES. Best-effort: absent when the venta carries
	// no zona, when the id has no catalog row, or when the resolver is not
	// wired — never an empty string, so the client can tell "unknown" from
	// "named blank".
	ZonaCliente *string `json:"zona_cliente,omitempty"`
}

// GPSDTO captures latitud/longitud as floats.
type GPSDTO struct {
	Latitud  float64 `json:"latitud"  minimum:"-90"  maximum:"90"`
	Longitud float64 `json:"longitud" minimum:"-180" maximum:"180"`
}

// MontosDTO mirrors the three-price MontoSnapshot. Decimal values flow as
// strings so JSON parsing does not lose precision.
//
// These are venta TOTALS, not prices: the server derives each one as
// Σ(precio unitario × cantidad) over the lines. The old doc strings said
// "Precio", which is exactly the confusion that let venta Z00002678 be
// captured with a line total in the precio_* fields. In request bodies the
// block is ignored — see [CrearVentaBody].
type MontosDTO struct {
	Anual      string `json:"anual"       doc:"Total anual de la venta: suma de precio_anual × cantidad de cada línea. No es un precio unitario"`
	CortoPlazo string `json:"corto_plazo" doc:"Total a corto plazo de la venta: suma de precio_corto × cantidad de cada línea. No es un precio unitario"`
	Contado    string `json:"contado"     doc:"Total de contado de la venta: suma de precio_contado × cantidad de cada línea. No es un precio unitario"`
}

// PlanCreditoDTO mirrors the optional credit-plan VO.
type PlanCreditoDTO struct {
	// PlazoMeses es el plazo del crédito en meses. La app de campo no lo
	// captura (lo asigna la oficina); cuando llega en 0 la API aplica el
	// plazo por defecto y la oficina lo ajusta después si es necesario.
	PlazoMeses  int    `json:"plazo_meses"  minimum:"0" doc:"Plazo del crédito en meses; 0 = usar el valor por defecto (lo asigna la oficina)"`
	Enganche    string `json:"enganche"`
	Parcialidad string `json:"parcialidad"`
	FrecPago    string `json:"frec_pago"    enum:"SEMANAL,QUINCENAL,MENSUAL"`
}

// DiaCobranzaDTO mirrors the optional cobranza-day VO. Exactly one of
// semana/mes must be set when supplied.
type DiaCobranzaDTO struct {
	Semana *string `json:"semana,omitempty" enum:"LUNES,MARTES,MIERCOLES,JUEVES,VIERNES,SABADO,DOMINGO"`
	Mes    *int    `json:"mes,omitempty"    minimum:"1" maximum:"31"`
}

// ComboDTO is one combo line in the request/response.
//
// The three precio_* fields are UNIT prices — the price of ONE bundle. The
// server multiplies each by Cantidad to build the venta totals, so sending a
// line total here multiplies it again.
type ComboDTO struct {
	ID               string `json:"id"                 format:"uuid"`
	Nombre           string `json:"nombre"`
	PrecioAnual      string `json:"precio_anual"       doc:"Precio unitario del combo en el plan anual: lo que cuesta UN combo, no el total de la línea. El servidor lo multiplica por cantidad"`
	PrecioCorto      string `json:"precio_corto"       doc:"Precio unitario del combo a corto plazo: lo que cuesta UN combo, no el total de la línea. El servidor lo multiplica por cantidad"`
	PrecioContado    string `json:"precio_contado"     doc:"Precio unitario de contado del combo: lo que cuesta UN combo, no el total de la línea. Debe cumplir precio_contado ≤ precio_corto ≤ precio_anual"`
	Cantidad         string `json:"cantidad"           doc:"Cantidad decimal del combo como unidad física"`
	AlmacenOrigenID  int    `json:"almacen_origen_id"  doc:"Almacén de origen del combo"`
	AlmacenDestinoID int    `json:"almacen_destino_id" doc:"Almacén de destino del combo"`
}

// ProductoDTO is one producto line in the request/response. AlmacenOrigenID
// / AlmacenDestinoID are nil when ComboID is set (the producto inherits the
// almacenes of its combo).
//
// The three precio_* fields are UNIT prices — the price of ONE unit of the
// articulo. The server multiplies each by Cantidad to build the venta
// totals, so sending a line total here multiplies it again.
type ProductoDTO struct {
	ID               string  `json:"id"                           format:"uuid"`
	ArticuloID       int     `json:"articulo_id"`
	Articulo         string  `json:"articulo"`
	Cantidad         string  `json:"cantidad"                     doc:"Cantidad decimal, p. ej. \"1.5\""`
	PrecioAnual      string  `json:"precio_anual"                 doc:"Precio unitario en el plan anual: lo que cuesta UNA pieza, no el total de la línea. El servidor lo multiplica por cantidad"`
	PrecioCorto      string  `json:"precio_corto"                 doc:"Precio unitario a corto plazo: lo que cuesta UNA pieza, no el total de la línea. El servidor lo multiplica por cantidad"`
	PrecioContado    string  `json:"precio_contado"               doc:"Precio unitario de contado: lo que cuesta UNA pieza, no el total de la línea. Debe cumplir precio_contado ≤ precio_corto ≤ precio_anual"`
	ComboID          *string `json:"combo_id,omitempty"           format:"uuid"`
	AlmacenOrigenID  *int    `json:"almacen_origen_id,omitempty"  doc:"Almacén de origen — null cuando es parte de un combo"`
	AlmacenDestinoID *int    `json:"almacen_destino_id,omitempty" doc:"Almacén de destino — null cuando es parte de un combo"`
}

// VendedorDTO is one vendedor row in the request/response.
type VendedorDTO struct {
	ID        string `json:"id"         format:"uuid"`
	UsuarioID string `json:"usuario_id" format:"uuid"`
	Email     string `json:"email"      format:"email"`
	Nombre    string `json:"nombre"`
}

// ImagenDTO is one imagen child in the response.
type ImagenDTO struct {
	ID          string  `json:"id"                    format:"uuid"`
	StorageKind string  `json:"storage_kind"          enum:"FILESYSTEM"`
	StorageKey  string  `json:"storage_key"`
	Mime        string  `json:"mime"`
	SizeBytes   int64   `json:"size_bytes"`
	Descripcion *string `json:"descripcion,omitempty"`
	CreatedAt   string  `json:"created_at"`
	UpdatedAt   string  `json:"updated_at"`
	CreatedBy   string  `json:"created_by"            format:"uuid"`
	UpdatedBy   string  `json:"updated_by"            format:"uuid"`
}

// CancelacionDTO mirrors the cancellation record on a venta.
type CancelacionDTO struct {
	At       string `json:"at"`
	By       string `json:"by" format:"uuid"`
	ByNombre string `json:"by_nombre,omitempty" doc:"Nombre del usuario que canceló; ausente cuando no se pudo resolver"`
	Reason   string `json:"reason"`
}

// AprobacionDTO mirrors the optional approval record on a venta.
type AprobacionDTO struct {
	At       string `json:"at"`
	By       string `json:"by" format:"uuid"`
	ByNombre string `json:"by_nombre,omitempty" doc:"Nombre del usuario que aprobó; ausente cuando no se pudo resolver"`
}

// VentaDTO is the full projection of a domain.Venta.
type VentaDTO struct {
	ID                     string             `json:"id"                    format:"uuid"`
	Version                int                `json:"version"                doc:"contador de concurrencia optimista; mándalo de vuelta en el encabezado If-Match de la siguiente edición para exigir que la venta no haya cambiado desde que la leíste"`
	Cliente                ClienteSnapshotDTO `json:"cliente"`
	Direccion              DireccionDTO       `json:"direccion"`
	GPS                    GPSDTO             `json:"gps"`
	FechaVenta             string             `json:"fecha_venta"`
	TipoVenta              string             `json:"tipo_venta"            enum:"CONTADO,CREDITO"`
	Estado                 string             `json:"estado"                enum:"active,deleted"`
	Situacion              string             `json:"situacion"             enum:"borrador,revisada,aprobada,cancelada"`
	Sincronizacion         string             `json:"sincronizacion"        enum:"pendiente,aplicada"`
	MicrosipFolio          *string            `json:"microsip_folio,omitempty"       maxLength:"9"`
	MicrosipDoctoPVID      *int               `json:"microsip_docto_pv_id,omitempty"`
	MicrosipAplicadaAt     *string            `json:"microsip_aplicada_at,omitempty"`
	Montos                 MontosDTO          `json:"montos"`
	PlanCredito            *PlanCreditoDTO    `json:"plan_credito,omitempty"`
	DiaCobranza            *DiaCobranzaDTO    `json:"dia_cobranza,omitempty"`
	Nota                   *string            `json:"nota,omitempty"          maxLength:"500" doc:"Nota libre, máximo 500 caracteres"`
	Combos                 []ComboDTO         `json:"combos"`
	Productos              []ProductoDTO      `json:"productos"`
	Vendedores             []VendedorDTO      `json:"vendedores"`
	Imagenes               []ImagenDTO        `json:"imagenes"`
	Cancelacion            *CancelacionDTO    `json:"cancelacion,omitempty"`
	Aprobacion             *AprobacionDTO     `json:"aprobacion,omitempty"`
	CreatedAt              string             `json:"created_at"`
	UpdatedAt              string             `json:"updated_at"`
	CreatedBy              string             `json:"created_by"            format:"uuid"`
	CreatedByNombre        string             `json:"created_by_nombre,omitempty" doc:"Nombre del usuario que creó la venta; ausente cuando no se pudo resolver"`
	UpdatedBy              string             `json:"updated_by"            format:"uuid"`
	UpdatedByNombre        string             `json:"updated_by_nombre,omitempty" doc:"Nombre del usuario que actualizó la venta por última vez; ausente cuando no se pudo resolver"`
	ZonaMismatch           bool               `json:"zona_mismatch"                      doc:"true cuando la zona de la dirección de entrega difiere de la zona actual del cliente en Microsip"`
	ZonaClienteMicrosipID  *int               `json:"zona_cliente_microsip_id,omitempty" doc:"Zona actual del cliente en Microsip; ausente cuando no hay cliente vinculado, zona nula, o cliente no encontrado"`
	EstatusClienteMicrosip *string            `json:"estatus_cliente_microsip,omitempty" doc:"ESTATUS actual del cliente en Microsip (A/B/V/C); ausente cuando no hay cliente vinculado o no se encontró"`
	NombreClienteMicrosip  *string            `json:"nombre_cliente_microsip,omitempty"  doc:"nombre actual del cliente en Microsip; ausente cuando no hay cliente vinculado o no se pudo resolver"`
	FaseDesde              *string            `json:"fase_desde,omitempty"               doc:"Momento en que la venta entró a su fase actual (RFC3339 UTC). Se calcula con el evento de cambio de fase más reciente: creada, enviada a revisión, aprobada, regresada a borrador, aplicada o cancelada. Las ediciones NO lo mueven. Ausente cuando la venta no tiene ningún evento de fase registrado"`
	FaseAlcanzada          *int               `json:"fase_alcanzada,omitempty"           minimum:"1" maximum:"4" doc:"Fase más alta que la venta alcanzó alguna vez: 1 borrador, 2 revisada, 3 aprobada, 4 aplicada. Se conserva aunque la venta se cancele o regrese a borrador, para que el avance logrado siga siendo visible. Ausente cuando la venta no tiene ningún evento de fase registrado"`
}

// ─── Request bodies ─────────────────────────────────────────────────────────

// CrearVentaBody is the JSON body for POST /v2/ventas.
type CrearVentaBody struct {
	ID          string             `json:"id"                    format:"uuid"`
	Cliente     ClienteSnapshotDTO `json:"cliente"`
	Direccion   DireccionDTO       `json:"direccion"`
	GPS         GPSDTO             `json:"gps"`
	FechaVenta  string             `json:"fecha_venta"           format:"date-time"`
	TipoVenta   string             `json:"tipo_venta"            enum:"CONTADO,CREDITO"`
	Montos      MontosDTO          `json:"montos"            doc:"Ignorado; los montos se derivan de los precios de línea. Se conserva por compatibilidad."`
	PlanCredito *PlanCreditoDTO    `json:"plan_credito,omitempty"`
	DiaCobranza *DiaCobranzaDTO    `json:"dia_cobranza,omitempty"`
	Nota        *string            `json:"nota,omitempty"        maxLength:"500" doc:"Nota libre, máximo 500 caracteres"`
	Combos      []ComboDTO         `json:"combos"`
	Productos   []ProductoDTO      `json:"productos"             minItems:"1"`
	Vendedores  []VendedorDTO      `json:"vendedores"            minItems:"1"`
}

// ActualizarHeaderBody is the JSON body for PATCH /v2/ventas/{id}.
// Montos is accepted but IGNORED — header totals are derived from line items
// (see [CrearVentaBody] which keeps the same field for the same reason). It is
// kept only so the field app, which serializes the whole venta header into the
// PATCH body, is not rejected by Huma's additionalProperties:false. To update
// pricing use the PUT /ventas/{id}/productos and /combos endpoints.
type ActualizarHeaderBody struct {
	Direccion   DireccionDTO    `json:"direccion"`
	GPS         GPSDTO          `json:"gps"`
	FechaVenta  string          `json:"fecha_venta"            format:"date-time"`
	Montos      *MontosDTO      `json:"montos,omitempty"       doc:"Ignorado; los montos se derivan de los precios de línea. Se conserva por compatibilidad con la app."`
	PlanCredito *PlanCreditoDTO `json:"plan_credito,omitempty"`
	DiaCobranza *DiaCobranzaDTO `json:"dia_cobranza,omitempty"`
	Nota        *string         `json:"nota,omitempty"         maxLength:"500" doc:"Nota libre, máximo 500 caracteres"`
}

// ActualizarClienteBody is the JSON body for PATCH /v2/ventas/{id}/cliente.
type ActualizarClienteBody struct {
	Cliente ClienteSnapshotDTO `json:"cliente"`
}

// ReemplazarProductosBody is the JSON body for PUT /v2/ventas/{id}/productos.
type ReemplazarProductosBody struct {
	Productos []ProductoDTO `json:"productos" minItems:"1"`
}

// ReemplazarCombosBody is the JSON body for PUT /v2/ventas/{id}/combos.
type ReemplazarCombosBody struct {
	Combos []ComboDTO `json:"combos"`
}

// ReemplazarLineasBody is the JSON body for PUT /v2/ventas/{id}/lineas. It
// carries BOTH line-item collections so they are replaced atomically and the
// producto → combo references are validated against the final state.
//
// Combos may be empty (the venta ends up with no combos); Productos may not —
// a venta always keeps at least one producto line.
type ReemplazarLineasBody struct {
	Combos    []ComboDTO    `json:"combos"`
	Productos []ProductoDTO `json:"productos" minItems:"1"`
}

// ReemplazarVendedoresBody is the JSON body for PUT /v2/ventas/{id}/vendedores.
type ReemplazarVendedoresBody struct {
	Vendedores []VendedorDTO `json:"vendedores" minItems:"1"`
}

// CancelarVentaBody is the JSON body for PATCH /v2/ventas/{id}/cancel.
type CancelarVentaBody struct {
	Reason string `json:"reason" minLength:"1" maxLength:"500"`
}

// ─── Input wrappers (Huma reads tags off these) ────────────────────────────

// CrearVentaMultipartFields is the typed projection of the multipart body
// Huma parses for [Handlers.CrearVenta]. Per-image `id_<n>` /
// `descripcion_<n>` metadata fields are read separately from the raw form
// via [parseImagenesFromMultipart] because Huma's struct decoder does not
// support dynamic field names.
//
// Imagen contentType whitelist matches the legacy POST /ventas/{id}/imagenes
// endpoint: JPEG, PNG, GIF, WebP. Ventas does NOT accept PDFs.
type CrearVentaMultipartFields struct {
	Datos  string          `form:"datos"  required:"true"  doc:"JSON con la venta (mismos campos que el legacy CrearVentaBody)"`
	Imagen []huma.FormFile `form:"imagen" contentType:"image/jpeg,image/png,image/gif,image/webp" required:"true" doc:"1..N evidencias (firma / ID / fotos); cada una opcionalmente pareada con id_<n> y descripcion_<n>"`
}

// CrearVentaInput is the multipart body for POST /v2/ventas.
//
// El nuevo contrato atómico: una sola request multipart carga la venta JSON
// (`datos`) más una o más evidencias (`imagen` repetido). El servidor
// persiste venta + comprobantes en una sola tx Firebird; cualquier fallo
// deja al sistema sin estado parcial. Ventas exige al menos una imagen —
// toda venta del showroom lleva firma o ID del cliente.
//
// La metadata por imagen (`id_<n>`, `descripcion_<n>`) se lee
// posicionalmente del raw form: `id_0` se pareja con la primera `imagen`,
// `id_1` con la segunda, etc. El cliente DEBE mandar un UUID estable por
// imagen para garantizar idempotencia en reintents.
type CrearVentaInput struct {
	IdempotencyKey string                                             `header:"Idempotency-Key" doc:"Idempotency key opcional"`
	RawBody        huma.MultipartFormFiles[CrearVentaMultipartFields] `doc:"multipart/form-data: datos (JSON) + N imagen (archivos) + opcionales id_<n>/descripcion_<n>"`
}

// CrearVentaOutput is the response wrapper.
type CrearVentaOutput struct {
	Body VentaDTO
}

// ObtenerVentaInput carries the path parameter.
type ObtenerVentaInput struct {
	ID string `path:"id" format:"uuid"`
}

// ObtenerVentaOutput is the response wrapper.
type ObtenerVentaOutput struct {
	Body VentaDTO
}

// VentaEventoDTO is one entry in the venta event timeline. Payload is the
// raw event JSON so the frontend can surface event-type-specific fields
// (folio, size, …) without the backend hard-coding a shape per event type.
// OccurredAt is RFC3339 UTC, matching the rest of the venta DTOs.
//
// ActorID / ActorNombre identify the usuario who triggered the event,
// resolved server-side from the payload's *_by field. Both are omitted
// when the event carries no actor (e.g. venta.imagen_adjuntada) or the
// usuario could not be resolved.
type VentaEventoDTO struct {
	ID          string          `json:"id"                     format:"uuid"`
	EventType   string          `json:"event_type"             example:"venta.aprobada"`
	Payload     json.RawMessage `json:"payload"`
	OccurredAt  string          `json:"occurred_at"            format:"date-time"`
	ActorID     string          `json:"actor_id,omitempty"     format:"uuid"`
	ActorNombre string          `json:"actor_nombre,omitempty"`
}

// ObtenerEventosVentaInput carries the venta id path parameter.
type ObtenerEventosVentaInput struct {
	ID string `path:"id" format:"uuid"`
}

// ObtenerEventosVentaOutput wraps the chronological timeline, oldest-first.
type ObtenerEventosVentaOutput struct {
	Body struct {
		Items []VentaEventoDTO `json:"items"`
	}
}

// CancelarVentaInput carries the path parameter and reason body.
type CancelarVentaInput struct {
	ID             string `path:"id"                format:"uuid"`
	IdempotencyKey string `header:"Idempotency-Key" doc:"Idempotency key opcional"`
	Body           CancelarVentaBody
}

// CancelarVentaOutput is the response wrapper.
type CancelarVentaOutput struct {
	Body VentaDTO
}

// RevisarVentaInput carries the path parameter for POST /v2/ventas/{id}/revisar.
// No request body — the transition is keyed by path id alone.
type RevisarVentaInput struct {
	ID             string `path:"id"                format:"uuid"`
	IdempotencyKey string `header:"Idempotency-Key" doc:"Idempotency key opcional"`
}

// RevisarVentaOutput is the response wrapper.
type RevisarVentaOutput struct {
	Body VentaDTO
}

// AprobarVentaInput carries the path parameter for POST /v2/ventas/{id}/aprobar.
// No request body — the transition is keyed by path id alone.
type AprobarVentaInput struct {
	ID             string `path:"id"                format:"uuid"`
	IdempotencyKey string `header:"Idempotency-Key" doc:"Idempotency key opcional"`
}

// AprobarVentaOutput is the response wrapper.
type AprobarVentaOutput struct {
	Body VentaDTO
}

// RegresarBorradorVentaInput carries the path parameter for
// POST /v2/ventas/{id}/regresar-borrador.
// No request body — the transition is keyed by path id alone.
type RegresarBorradorVentaInput struct {
	ID             string `path:"id"                format:"uuid"`
	IdempotencyKey string `header:"Idempotency-Key" doc:"Idempotency key opcional"`
}

// RegresarBorradorVentaOutput is the response wrapper.
type RegresarBorradorVentaOutput struct {
	Body VentaDTO
}

// ListarVentasInput collects the cursor-pagination + filter query params.
// Optional filters use plain string values that are treated as "absent" when
// empty — Huma does not support pointer-typed query parameters.
type ListarVentasInput struct {
	Cursor            string `query:"cursor"                                                       doc:"Cursor opaco devuelto por la página anterior"`
	Limit             int    `query:"limit"               default:"50" minimum:"1" maximum:"500"`
	Desde             string `query:"desde"               format:"date-time"                       doc:"Filtra FECHA_VENTA >= desde"`
	Hasta             string `query:"hasta"               format:"date-time"                       doc:"Filtra FECHA_VENTA < hasta"`
	VendedorUsuarioID string `query:"vendedor_usuario_id" format:"uuid"                            doc:"Restringe a ventas con este vendedor"`
	ClienteID         string `query:"cliente_id"                                                   doc:"Restringe a ventas con este cliente_id de Microsip (entero positivo)"`
	TipoVenta         string `query:"tipo_venta"          enum:"CONTADO,CREDITO"                                    doc:"Filtra por tipo de venta"`
	Situacion         string `query:"situacion"           enum:"borrador,revisada,aprobada,cancelada"               doc:"Filtra por situación exacta"`
	Sincronizacion    string `query:"sincronizacion"      enum:"pendiente,aplicada"                                 doc:"Filtra por sincronización exacta"`
	IncluirCanceladas bool   `query:"incluir_canceladas"                                                            doc:"Incluye ventas canceladas en el resultado"`

	// Q/ZonaClienteID/VendedorEmail/PrecioMin/PrecioMax/SortBy/SortOrder are
	// only honored when a Meilisearch search index is wired to the Service
	// (see ventasapp.Service.BuscarVentas); on the Firebird-fallback path
	// (no index configured) they are silently ignored so the endpoint keeps
	// behaving exactly as it does today.
	Q             string `query:"search"        doc:"Búsqueda de texto libre (nombre, teléfono, folio, dirección, artículos); requiere el índice de búsqueda"`
	ZonaClienteID string `query:"zona_cliente_id"                                                  doc:"Restringe a ventas de esta zona de Microsip (entero positivo); requiere el índice de búsqueda"`
	VendedorEmail string `query:"vendedor_email"                                                   doc:"Restringe a ventas de este vendedor por email; requiere el índice de búsqueda"`
	PrecioMin     string `query:"precio_min"                                                       doc:"Filtra precio_total >= precio_min; requiere el índice de búsqueda"`
	PrecioMax     string `query:"precio_max"                                                       doc:"Filtra precio_total < precio_max; requiere el índice de búsqueda"`
	SortBy        string `query:"sort_by"       enum:"fecha_venta,precio_total,nombre_cliente"     doc:"Columna de ordenamiento; requiere el índice de búsqueda"`
	SortOrder     string `query:"sort_order"    enum:"asc,desc"                                     doc:"Orden de clasificación; requiere el índice de búsqueda"`

	// Origen restricts the listing to the app ventas or to the read-only
	// Archivo ventas; "todas" lists both. Without the search index only app
	// ventas exist, so "archivo" yields an empty page there.
	Origen string `query:"origen" enum:"todas,app,archivo" default:"app" doc:"Origen de las ventas: app (capturadas en la app; es el valor si se omite, por compatibilidad con el escritorio 1.27), todas o archivo (ventas anteriores, solo consulta)"`
}

// ─── Edit input wrappers ───────────────────────────────────────────────────

// ActualizarHeaderInput wraps the path param + body. IfMatch is the
// optional optimistic-concurrency precondition: an entity-tag ("<version>",
// quoted, RFC 7232) matching the version last read via GET. Absent ⇒ no
// precondition, the write is unconditional — required for the desktop app,
// which does not send it.
type ActualizarHeaderInput struct {
	ID      string `path:"id" format:"uuid"`
	IfMatch string `header:"If-Match" doc:"version esperada de la venta, entre comillas (p. ej. \"3\"); si no coincide con la versión actual responde 412"`
	Body    ActualizarHeaderBody
}

// ActualizarHeaderOutput wraps the response.
type ActualizarHeaderOutput struct{ Body VentaDTO }

// ActualizarClienteInput wraps the path param + body. IfMatch: see
// ActualizarHeaderInput.
type ActualizarClienteInput struct {
	ID      string `path:"id" format:"uuid"`
	IfMatch string `header:"If-Match" doc:"version esperada de la venta, entre comillas (p. ej. \"3\"); si no coincide con la versión actual responde 412"`
	Body    ActualizarClienteBody
}

// ActualizarClienteOutput wraps the response.
type ActualizarClienteOutput struct{ Body VentaDTO }

// ReemplazarProductosInput wraps the path param + body.
type ReemplazarProductosInput struct {
	ID   string `path:"id" format:"uuid"`
	Body ReemplazarProductosBody
}

// ReemplazarProductosOutput wraps the response.
type ReemplazarProductosOutput struct{ Body VentaDTO }

// ReemplazarCombosInput wraps the path param + body.
type ReemplazarCombosInput struct {
	ID   string `path:"id" format:"uuid"`
	Body ReemplazarCombosBody
}

// ReemplazarCombosOutput wraps the response.
type ReemplazarCombosOutput struct{ Body VentaDTO }

// ReemplazarLineasInput wraps the path param + body. IfMatch: see
// ActualizarHeaderInput.
type ReemplazarLineasInput struct {
	ID      string `path:"id" format:"uuid"`
	IfMatch string `header:"If-Match" doc:"version esperada de la venta, entre comillas (p. ej. \"3\"); si no coincide con la versión actual responde 412"`
	Body    ReemplazarLineasBody
}

// ReemplazarLineasOutput wraps the response.
type ReemplazarLineasOutput struct{ Body VentaDTO }

// ReemplazarVendedoresInput wraps the path param + body. IfMatch: see
// ActualizarHeaderInput.
type ReemplazarVendedoresInput struct {
	ID      string `path:"id" format:"uuid"`
	IfMatch string `header:"If-Match" doc:"version esperada de la venta, entre comillas (p. ej. \"3\"); si no coincide con la versión actual responde 412"`
	Body    ReemplazarVendedoresBody
}

// ReemplazarVendedoresOutput wraps the response.
type ReemplazarVendedoresOutput struct{ Body VentaDTO }

// SegmentoDTO is a run of a matched field's text; Coincide marks the runs
// that matched the query.
type SegmentoDTO struct {
	Texto    string `json:"texto"`
	Coincide bool   `json:"coincide"`
}

// CoincidenciaDTO is one field of a listing row that matched the search.
type CoincidenciaDTO struct {
	Campo      string        `json:"campo"      doc:"Campo que coincidió: cliente, telefono, folio, direccion o articulos"`
	Segmentos  []SegmentoDTO `json:"segmentos"  doc:"Texto del campo partido en tramos; coincide marca los tramos que coinciden con la búsqueda"`
	Aproximada bool          `json:"aproximada" doc:"true cuando la coincidencia es por error de tecleo, no exacta"`
	Recortado  bool          `json:"recortado"  doc:"true cuando el texto se recortó alrededor de la coincidencia"`
}

// ConteoOrigenDTO counts the matches per origen. Both counts are null when
// the search index is not wired or could not count.
type ConteoOrigenDTO struct {
	App     *int `json:"app"     doc:"Ventas de la app que coinciden; null sin índice de búsqueda"`
	Archivo *int `json:"archivo" doc:"Ventas de Archivo que coinciden; null sin índice de búsqueda"`
}

// VentaListadoItemDTO is one row of the ventas listing. It keeps the full
// VentaDTO shape and SHADOWS the fields an Archivo venta does not have —
// situacion, sincronizacion, microsip_folio, estado, tipo_venta and gps — so
// they serialize as null on Archivo rows. encoding/json and Huma both let the
// shallower field win, so each name appears once in the JSON and the schema.
type VentaListadoItemDTO struct {
	VentaDTO

	TipoVenta         *string           `json:"tipo_venta"         enum:"CONTADO,CREDITO"                      doc:"Tipo de venta; null en ventas de Archivo sin tipo capturado"`
	Estado            *string           `json:"estado"             enum:"active,deleted"                       doc:"Estado de la venta; null en ventas de Archivo"`
	Situacion         *string           `json:"situacion"          enum:"borrador,revisada,aprobada,cancelada" doc:"Situación de la venta; null en ventas de Archivo"`
	Sincronizacion    *string           `json:"sincronizacion"     enum:"pendiente,aplicada"                   doc:"Sincronización con Microsip; null en ventas de Archivo"`
	MicrosipFolio     *string           `json:"microsip_folio"     maxLength:"9"                               doc:"Folio de Microsip; null cuando no hay folio y en ventas de Archivo"`
	GPS               *GPSDTO           `json:"gps"                                                            doc:"Coordenadas de la venta; null en ventas de Archivo sin latitud/longitud"`
	Origen            string            `json:"origen"             enum:"app,archivo"                          doc:"app = capturada en la app; archivo = venta anterior, solo consulta"`
	Coincidencias     []CoincidenciaDTO `json:"coincidencias"                                                  doc:"Campos que coinciden con la búsqueda; vacío sin búsqueda o sin índice"`
	AproximadaDetalle *string           `json:"aproximada_detalle"                                             doc:"Detalle de la primera coincidencia por error de tecleo; null cuando todas son exactas"`
	PrecioTotal       string            `json:"precio_total"                                                   doc:"Total de la venta: contado en ventas de contado, anual en las demás"`
}

// ListarVentasResponse is the listing page: rows of both origenes plus the
// per-origen counts.
type ListarVentasResponse struct {
	Items        []VentaListadoItemDTO `json:"items"`
	NextCursor   string                `json:"next_cursor,omitempty"`
	ConteoOrigen ConteoOrigenDTO       `json:"conteo_origen"`
}

// ListarVentasOutput is the cursor-paginated response.
type ListarVentasOutput struct {
	Body ListarVentasResponse
}

// ListResponse is the generic cursor-paginated envelope.
type ListResponse[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
}

// ─── Endpoint: POST /ventas/_search/refresh ────────────────────────────────

// RefrescarBusquedaInput is the request for POST /ventas/_search/refresh.
// No body needed — the operation is idempotent and parameterless.
type RefrescarBusquedaInput struct{}

// RefrescarBusquedaOutput is the response for POST /ventas/_search/refresh.
type RefrescarBusquedaOutput struct {
	Body struct {
		Reindexado bool `json:"reindexado" doc:"Siempre true cuando la operación completa sin error"`
		Documentos int  `json:"documentos" doc:"Número de documentos indexados en esta ejecución"`
	}
}

// ─── Imagenes — multipart upload ───────────────────────────────────────────

// ImagenUploadFields is the set of typed multipart fields accepted by
// POST /v2/ventas/{id}/imagenes. Huma populates this from the request via
// MultipartFormFiles[T].
type ImagenUploadFields struct {
	File        huma.FormFile `form:"file"        contentType:"image/jpeg,image/png,image/gif,image/webp"`
	Descripcion string        `form:"descripcion" required:"false" doc:"Descripción opcional"`
}

// AdjuntarImagenInput carries the venta id path param and the multipart body.
type AdjuntarImagenInput struct {
	ID      string `path:"id" format:"uuid"`
	RawBody huma.MultipartFormFiles[ImagenUploadFields]
}

// AdjuntarImagenOutput is the response wrapper for an upload.
type AdjuntarImagenOutput struct {
	Body ImagenDTO
}

// EliminarImagenInput carries the venta and imagen path params.
type EliminarImagenInput struct {
	ID      string `path:"id"     format:"uuid"`
	ImageID string `path:"img_id" format:"uuid"`
}

// AplicarVentaInput carries the venta id path param for POST /v2/ventas/{id}/aplicar.
// No request body — the operation is keyed by path id alone.
type AplicarVentaInput struct {
	ID             string `path:"id"                format:"uuid"`
	IdempotencyKey string `header:"Idempotency-Key" doc:"Idempotency key opcional"`
}

// AplicarVentaOutput is the response wrapper.
type AplicarVentaOutput struct {
	Body VentaDTO
}
