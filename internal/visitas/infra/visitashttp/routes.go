//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp

import (
	"log/slog"
	"net/http"
	"reflect"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/eventbus"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// securitySchemeName is the OpenAPI security-scheme identifier referenced
// by every operation that requires a Firebase bearer token.
const securitySchemeName = "bearerAuth"

// MountOption customizes what MountRouter mounts.
//
// Variadic rather than positional parameters so the eighteen existing call
// sites — almost all of them tests that have no interest in streaming — keep
// compiling untouched. It mirrors visitasapp.Option, the same shape the
// module already uses for its own optional dependencies.
type MountOption func(*mountConfig)

type mountConfig struct {
	bus    *eventbus.Bus
	sseCfg config.Visitas
	logger *slog.Logger
	// maxBodyBytes is the POST /visitas body limit (WithMaxBodyBytes); 0 = none.
	maxBodyBytes int64
	// compromisos is what GET /visitas/capacidades answers (WithCapacidades).
	compromisos bool
}

// WithCapacidades feeds GET /visitas/capacidades from the visitas config
// (VISITAS_COMPROMISOS_ENABLED, spec §5.2.1). Without it the route still
// answers contrato 3 with compromisos=false — the safe side: a phone never
// starts sending promesa/cita because a call site forgot the option.
func WithCapacidades(cfg config.Visitas) MountOption {
	return func(c *mountConfig) { c.compromisos = cfg.CompromisosEnabled }
}

// WithSSE mounts the visitas SSE stream at
// GET /visitas/sync/visitas/zona/{zona_id}/stream.
//
// Supplying a nil bus is treated as "no SSE" rather than mounting a route that
// would panic on the first connection: a half-wired stream must not be
// representable. The composition root always supplies it; see
// TestMountRouter_SSERouteEstaMontada for the test that keeps it that way.
func WithSSE(bus *eventbus.Bus, sseCfg config.Visitas, logger *slog.Logger) MountOption {
	return func(c *mountConfig) {
		c.bus = bus
		c.sseCfg = sseCfg
		c.logger = logger
	}
}

// MountRouter mounts the visitas module's HTTP routes onto r. The supplied
// chi router is expected to have ALREADY applied the authentication chi
// middleware so handlers can read auth.CurrentUser from the request context.
//
// registerOperations declares operations at the bare paths "/visitas",
// "/visitas/{id}", and "/visitas/by-ids" — mount this on a bare chi Group
// (like rutas/clientes/config), NOT via r.Route("/visitas"), which would
// double the prefix to /v2/visitas/visitas. Final paths: POST /v2/visitas,
// GET /v2/visitas/{id}, and GET /v2/visitas/by-ids.
//
// "by-ids" is a literal path segment sibling to the "{id}" parameter at the
// same level. chi's router matches static segments before parameterized
// ones regardless of registration order, so GET /visitas/by-ids always
// resolves to VisitasExistentesPorIDs, never to ObtenerVisita with id=
// "by-ids" — TestMountRouter_ByIDsDoesNotShadowObtenerVisita in routes_test.go
// pins this down explicitly.
func MountRouter(r chi.Router, svc *visitasapp.Service, opts ...MountOption) huma.API {
	var mc mountConfig
	for _, opt := range opts {
		opt(&mc)
	}
	humaCfg := huma.DefaultConfig("MSP API · Visitas", "v2")
	humaCfg.DocsRenderer = huma.DocsRendererScalar
	if humaCfg.Components == nil {
		humaCfg.Components = &huma.Components{}
	}
	if humaCfg.Components.SecuritySchemes == nil {
		humaCfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{}
	}
	humaCfg.Components.SecuritySchemes[securitySchemeName] = &huma.SecurityScheme{
		Type:         "http",
		Scheme:       "bearer",
		BearerFormat: "JWT",
		Description:  "Token de Firebase ID propagado al backend como Bearer.",
	}
	if humaCfg.OpenAPI != nil {
		humaCfg.Servers = append(humaCfg.Servers, &huma.Server{URL: "/v2"})
	}

	// The body limit wraps only the Huma operations (POST /visitas is the only
	// write among them; limitBody ignores the GETs). E-VIS-020.
	humaRouter := r
	if mc.maxBodyBytes > 0 {
		humaRouter = r.With(limitBody(mc.maxBodyBytes))
	}
	api := humachi.New(humaRouter, humaCfg)
	handlers := NewHandlers(svc)
	handlers.compromisos = mc.compromisos
	registerOperations(api, handlers)
	mountImagenesVisita(r, handlers)
	describeCrearVisitaBody(api)
	describeByIDsResponse(api)
	// SSE push endpoint — raw chi, because Huma has no streaming response
	// model. Registered unconditionally when a bus is wired: the feature flag
	// is checked INSIDE the handler so a disabled stream answers 503 rather
	// than 404, which is what lets the client latch "off" and stop retrying
	// instead of backing off against a route it thinks is missing.
	if mc.bus != nil {
		logger := mc.logger
		if logger == nil {
			logger = slog.Default()
		}
		mountVisitasSSE(r, newSSEHandler(mc.bus, mc.sseCfg, logger))
	}
	return api
}

// describeCrearVisitaBody rewrites POST /visitas' documented request body.
//
// The handler reads raw bytes so it can serve application/json and
// multipart/form-data on the same route (see CrearVisitaInput). Huma cannot
// infer that: a []byte RawBody makes it publish a single opaque
// application/octet-stream binary body, which would tell every reader of the
// spec the wrong thing about both formats.
//
// So the operation is patched after registration with the two media types it
// actually accepts — the JSON document generated from CrearVisitaBody, and
// the multipart envelope that wraps that same document in `datos` alongside
// the repeated `imagen` parts. Doing it here, rather than hand-maintaining a
// literal schema, keeps the JSON half generated from the Go struct: add a
// field to CrearVisitaBody and the published contract follows.
func describeCrearVisitaBody(api huma.API) {
	spec := api.OpenAPI()
	if spec == nil || spec.Paths == nil {
		return
	}
	item := spec.Paths["/visitas"]
	if item == nil || item.Post == nil {
		return
	}
	registry := spec.Components.Schemas
	jsonSchema := registry.Schema(reflect.TypeOf(CrearVisitaBody{}), true, "CrearVisitaBody")

	item.Post.RequestBody = &huma.RequestBody{
		Required: true,
		Description: "Dos formatos sobre la misma ruta. `application/json` es el contrato " +
			"legacy y sigue vigente sin cambios. `multipart/form-data` lleva ese mismo " +
			"documento JSON en el campo `datos`, más 0..N archivos `imagen` y, por cada " +
			"uno, los opcionales `id_<n>` (UUID estable, necesario para que un reintento " +
			"no duplique la foto) y `descripcion_<n>`.",
		Content: map[string]*huma.MediaType{
			mediaTypeJSON:      {Schema: jsonSchema},
			mediaTypeMultipart: {Schema: crearVisitaMultipartSchema()},
		},
	}
}

// describeByIDsResponse publishes the two shapes of GET /visitas/by-ids
// (spec §5.2.4). The output Body is `any` (see VisitasExistentesPorIDsOutput),
// for which Huma infers an empty schema; this replaces it with the anyOf the
// route actually answers: the bare array of ids without detalle, and the
// array of VisitaExistenteDTO with detalle=1, as an anyOf. The object schema is generated
// from the Go struct, so the contract follows the code.
func describeByIDsResponse(api huma.API) {
	spec := api.OpenAPI()
	if spec == nil || spec.Paths == nil {
		return
	}
	item := spec.Paths["/visitas/by-ids"]
	if item == nil || item.Get == nil || item.Get.Responses == nil {
		return
	}
	ok := item.Get.Responses[strconv.Itoa(http.StatusOK)]
	if ok == nil || ok.Content == nil || ok.Content[mediaTypeJSON] == nil {
		return
	}
	registry := spec.Components.Schemas
	conDetalle := registry.Schema(reflect.TypeOf([]VisitaExistenteDTO{}), true, "VisitaExistenteDTO")
	ok.Description = "Sin detalle: arreglo de los ids que el servidor tiene (contrato de siempre). " +
		"Con detalle=1: arreglo de objetos con los bloques de compromiso e imagen_ids."
	// anyOf, not oneOf: an empty array `[]` is valid for BOTH shapes, and
	// oneOf demands exactly one match, so it would declare the most common
	// answer of this route invalid (TestOpenAPI_ByIDs_RespuestasRealesValidanContraElEsquema).
	ok.Content[mediaTypeJSON].Schema = &huma.Schema{
		AnyOf: []*huma.Schema{
			{Type: "array", Items: &huma.Schema{Type: "string", Format: "uuid"}},
			conDetalle,
		},
	}
}

// crearVisitaMultipartSchema describes the multipart envelope: `datos` is the
// JSON document as a string, `imagen` is 0..N binary parts. The per-image
// `id_<n>` / `descripcion_<n>` fields cannot be expressed in JSON Schema —
// their names depend on position — so they live in the request body's
// description instead.
func crearVisitaMultipartSchema() *huma.Schema {
	return &huma.Schema{
		Type:     "object",
		Required: []string{"datos"},
		Properties: map[string]*huma.Schema{
			"datos": {
				Type: "string",
				Description: "El documento JSON de la visita — los mismos campos que el cuerpo " +
					"application/json de esta misma ruta, serializados como texto.",
			},
			"imagen": {
				Type: "array",
				Description: "0..N fotos. Cada parte DEBE declarar su propio Content-Type, y solo " +
					"se aceptan: " + strings.Join(mimesPermitidos(), ", ") + ".",
				Items: &huma.Schema{
					Type:   "string",
					Format: "binary",
				},
			},
		},
	}
}

// mimesPermitidos lists the accepted image MIME types, read from the domain
// so the published contract and the runtime check cannot drift.
func mimesPermitidos() []string {
	return []string{
		domain.MimeJPEG, domain.MimePNG, domain.MimeGIF, domain.MimeWebP, domain.MimePDF,
	}
}

// registerOperations declares every Huma operation the visitas module exposes.
func registerOperations(api huma.API, h *Handlers) {
	security := []map[string][]string{{securitySchemeName: {}}}
	tags := []string{"visitas"}

	huma.Register(api, huma.Operation{
		OperationID: "crear-visita",
		Method:      http.MethodPost,
		Path:        "/visitas",
		Summary:     "Registrar visita de cobranza",
		Description: "Registra que un cobrador visitó a un cliente en su ruta, haya generado pago o no. " +
			"Idempotente en el id enviado por el cliente, incluso cuando la request trae fotos. " +
			"Acepta application/json (contrato legacy, sin cambios) y multipart/form-data " +
			"(el mismo JSON en `datos` más 0..N `imagen`); visita e imágenes se persisten en " +
			"una sola transacción, de modo que nunca queda una foto huérfana ni una visita a medias.",
		Tags:          tags,
		Security:      security,
		DefaultStatus: http.StatusCreated,
	}, h.CrearVisita)

	huma.Register(api, huma.Operation{
		OperationID: "obtener-visita",
		Method:      http.MethodGet,
		Path:        "/visitas/{id}",
		Summary:     "Obtener visita por id",
		Description: "Devuelve una visita de MSP_VISITAS por UUID. Lee filas legacy tal cual: el tipo_visita devuelto puede quedar fuera del catálogo cerrado que valida la escritura.",
		Tags:        tags,
		Security:    security,
	}, h.ObtenerVisita)

	huma.Register(api, huma.Operation{
		OperationID: "aplicar-ubicacion-visita",
		Method:      http.MethodPatch,
		Path:        "/visitas/{id}/ubicacion",
		Summary:     "Aplicar la ubicación tardía de una visita",
		Description: "Para una visita ya subida en 0,0 porque el teléfono no tenía ubicación al capturarla. " +
			"Solo cambia una visita que sigue en 0,0; si ya tiene ubicación la devuelve sin tocarla. " +
			"No crea ni reabre visitas (id desconocido: 404). Rechaza 0,0 y valores fuera de rango (422).",
		Tags:     tags,
		Security: security,
	}, h.AplicarUbicacion)

	huma.Register(api, huma.Operation{
		OperationID: "listar-imagenes-visita",
		Method:      http.MethodGet,
		Path:        "/visitas/{id}/imagenes",
		Summary:     "Listar fotos de una visita",
		Description: "Devuelve las fotos de la visita (misma forma que las de pagos). El binario se pide en /visitas/{id}/imagenes/{img_id}.",
		Tags:        tags,
		Security:    security,
	}, h.ListarImagenesVisita)

	huma.Register(api, huma.Operation{
		OperationID: "capacidades-visitas",
		Method:      http.MethodGet,
		Path:        "/visitas/capacidades",
		Summary:     "Capacidades del contrato de visitas",
		Description: "Negociación de contrato del teléfono: contrato 3 acepta y devuelve promesa y cita; compromisos=true indica que el teléfono debe mandarlas. Un servidor sin esta ruta habla contrato 2.",
		Tags:        tags,
		Security:    security,
	}, h.Capacidades)

	huma.Register(api, huma.Operation{
		OperationID: "visitas-existentes-por-ids",
		Method:      http.MethodGet,
		Path:        "/visitas/by-ids",
		Summary:     "Confirmar visitas existentes por ids",
		Description: "Canal del reconciliador de visitas: de una lista de UUIDs generados y subidos por el propio teléfono, devuelve el subconjunto que el servidor ya tiene (con detalle=1, cada uno con sus bloques de compromiso e imagen_ids). No es un canal de descarga — un id desconocido simplemente no aparece en la respuesta, nunca es un error. Máximo " + strconv.Itoa(maxIDsPorRequest) + " ids por request.",
		Tags:        tags,
		Security:    security,
	}, h.VisitasExistentesPorIDs)

	registerBajadaOperations(api, h, security, tags)
	registerAgendaOperations(api, h, security, tags)
	registerTareasOperations(api, h, security, tags)
}

// RutaConciliacionAgenda is the path of POST (relative to /v2) of the direct
// reconciliation. DELIBERATELY outside the "/v2/visitas" prefix: the failed
// intents capture is by prefix, and a daily query that answers 4xx/5xx for
// reasons that have nothing to do with a capture (agenda not configured, more
// than 5000 ventas, an unknown estado) must not leave a row per phone per day
// in MSP_FAILED_INTENTS (E-VIS-116, decisión del dueño 2026-10-27). The name
// matters: the capture matches with HasPrefix, so "/v2/visitas-agenda/..."
// WOULD be captured (measured).
const RutaConciliacionAgenda = "/agenda-compromisos/conciliacion"

// registerAgendaOperations declares the server agenda and the direct
// reconciliation (P2 Tarea 11, spec §5.5).
func registerAgendaOperations(api huma.API, h *Handlers, security []map[string][]string, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "agenda-visitas-zona",
		Method:      http.MethodGet,
		Path:        "/visitas/agenda",
		Summary:     "Agenda de compromisos de la zona",
		Description: "Por venta, el compromiso vigente (promesa o cita), su estado derivado en el servidor con la misma regla que el teléfono y la columna que pide. " +
			"Deriva sobre las visitas de la bajada de la zona (fecha >= hoy − V) y los pagos de esas ventas; nada se guarda. Permiso: desempeno:ver o cobranza:ver_pagos.",
		Tags:     tags,
		Security: security,
	}, h.AgendaVisitas)

	huma.Register(api, huma.Operation{
		OperationID: "conciliar-agenda-visitas",
		Method:      http.MethodPost,
		Path:        RutaConciliacionAgenda,
		Summary:     "Conciliación de la agenda del teléfono con la del servidor",
		Description: "El teléfono manda su derivación (venta, visita, estado) para su hoy; el servidor deriva la suya con el mismo hoy y responde las ventas que difieren. Solo lee. Permiso: desempeno:ver o cobranza:ver_pagos.",
		Tags:        tags,
		Security:    security,
	}, h.ConciliarAgendaVisitas)
}

// registerBajadaOperations declares the four channels of the visitas
// download by zona (P2 Tarea 10, spec §5.4.1). They share one WHERE and one
// desde (I4); see visitasfb/sync_repo.go.
func registerBajadaOperations(api huma.API, h *Handlers, security []map[string][]string, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "sync-visitas-zona",
		Method:      http.MethodGet,
		Path:        "/visitas/sync/zona/{zona_id}",
		Summary:     "Bajada de visitas de la zona",
		Description: "Descarga incremental por cursor par (updated_at, id) de las visitas de la zona con fecha >= desde, con sus compromisos. " +
			"Solo entrega filas con updated_at <= ahora − N (marca segura). Página vacía: el cursor recibido y after_id null.",
		Tags:     tags,
		Security: security,
	}, h.SyncVisitasZona)

	huma.Register(api, huma.Operation{
		OperationID: "sync-visitas-zona-digest",
		Method:      http.MethodGet,
		Path:        "/visitas/sync/zona/{zona_id}/digest",
		Summary:     "Inventario de la bajada de visitas: resumen",
		Description: "count, hash y max_updated_at del MISMO conjunto que entrega el sync para la misma zona y el mismo desde.",
		Tags:        tags,
		Security:    security,
	}, h.DigestVisitasZona)

	huma.Register(api, huma.Operation{
		OperationID: "sync-visitas-zona-ids",
		Method:      http.MethodGet,
		Path:        "/visitas/sync/zona/{zona_id}/ids",
		Summary:     "Inventario de la bajada de visitas: ids",
		Description: "Ids del MISMO conjunto que entrega el sync, ordenados por id, paginados por after.",
		Tags:        tags,
		Security:    security,
	}, h.IDsVisitasZona)

	huma.Register(api, huma.Operation{
		OperationID: "sync-visitas-zona-by-ids",
		Method:      http.MethodGet,
		Path:        "/visitas/sync/zona/{zona_id}/by-ids",
		Summary:     "Rescate de visitas de la zona por ids",
		Description: "Las filas pedidas que cumplen el MISMO filtro del sync (zona, desde, marca segura). Un id fuera de la bajada no aparece. Máximo " +
			strconv.Itoa(visitasapp.MaxIDsByIDsBajada) + " ids.",
		Tags:     tags,
		Security: security,
	}, h.ByIDsVisitasZona)
}

// registerTareasOperations declares the office tareas and their download by
// zona (plan P3 Tarea 5, spec §6.2–§6.5, E-VIS-100). "tareas" is a static
// segment: chi matches it before the {id} of GET /visitas/{id}.
func registerTareasOperations(api huma.API, h *Handlers, security []map[string][]string, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID: "crear-tarea-visita",
		Method:      http.MethodPost,
		Path:        "/visitas/tareas",
		Summary:     "Asignar visita a la zona",
		Description: "La oficina asigna \"visitar esta venta\". Idempotente por id (lo genera el escritorio al abrir el formulario): mismo id y mismo contenido → 201 igual; " +
			"otro contenido → 422 tarea_contenido_distinto. Con reemplaza_a, la vieja se cancela en la misma transacción. Tras el commit se despierta a los teléfonos de la zona (FCM); " +
			"si FCM falla la respuesta no cambia. Permiso: visitas:asignar_tareas.",
		Tags:          tags,
		Security:      security,
		DefaultStatus: http.StatusCreated,
	}, h.CrearTarea)

	huma.Register(api, huma.Operation{
		OperationID: "cancelar-tarea-visita",
		Method:      http.MethodPost,
		Path:        "/visitas/tareas/{id}/cancelar",
		Summary:     "Cancelar visita asignada",
		Description: "Idempotente: repetida responde 200 con la misma tarea y no vuelve a avisar. Inexistente → 404 tarea_no_encontrada. Permiso: visitas:asignar_tareas.",
		Tags:        tags,
		Security:    security,
	}, h.CancelarTarea)

	huma.Register(api, huma.Operation{
		OperationID: "listar-tareas-visita",
		Method:      http.MethodGet,
		Path:        "/visitas/tareas",
		Summary:     "Visitas asignadas de la zona con su estado",
		Description: "Estado derivado en el servidor (cancelada, atendida, no_atendida, pendiente) con la misma regla que el teléfono, sobre las visitas y pagos que lee la agenda; " +
			"atendida_por dice quién (tipo, id, cobrador_id, cobrador_nombre, instante, fecha). estado filtra después de derivar. Permiso: visitas:asignar_tareas o cobranza:ver_pagos.",
		Tags:     tags,
		Security: security,
	}, h.ListarTareas)

	huma.Register(api, huma.Operation{
		OperationID: "sync-tareas-zona",
		Method:      http.MethodGet,
		Path:        "/visitas/sync/tareas/zona/{zona_id}",
		Summary:     "Bajada de visitas asignadas de la zona",
		Description: "Cursor par (updated_at, id), marca segura y desde como la bajada de visitas. Las canceladas también viajan; la nota viaja completa.",
		Tags:        tags,
		Security:    security,
	}, h.SyncTareasZona)

	huma.Register(api, huma.Operation{
		OperationID: "sync-tareas-zona-digest",
		Method:      http.MethodGet,
		Path:        "/visitas/sync/tareas/zona/{zona_id}/digest",
		Summary:     "Inventario de la bajada de tareas: resumen",
		Description: "count, hash y max_updated_at del MISMO conjunto que entrega el sync de tareas.",
		Tags:        tags,
		Security:    security,
	}, h.DigestTareasZona)

	huma.Register(api, huma.Operation{
		OperationID: "sync-tareas-zona-ids",
		Method:      http.MethodGet,
		Path:        "/visitas/sync/tareas/zona/{zona_id}/ids",
		Summary:     "Inventario de la bajada de tareas: ids",
		Description: "Ids del MISMO conjunto que entrega el sync de tareas, ordenados por id, paginados por after.",
		Tags:        tags,
		Security:    security,
	}, h.IDsTareasZona)

	huma.Register(api, huma.Operation{
		OperationID: "sync-tareas-zona-by-ids",
		Method:      http.MethodGet,
		Path:        "/visitas/sync/tareas/zona/{zona_id}/by-ids",
		Summary:     "Rescate de tareas de la zona por ids",
		Description: "Las tareas pedidas que cumplen el MISMO filtro del sync de tareas. Máximo " +
			strconv.Itoa(visitasapp.MaxIDsByIDsBajada) + " ids.",
		Tags:     tags,
		Security: security,
	}, h.ByIDsTareasZona)
}
