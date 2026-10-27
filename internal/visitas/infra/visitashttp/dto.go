// Package visitashttp is the visitas module's HTTP transport: DTOs,
// handlers, and the Huma-over-chi router mount point.
//
//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp

import (
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// ─── VisitaDTO ────────────────────────────────────────────────────────────────

// VisitaDTO is the JSON projection of a domain.Visita.
type VisitaDTO struct {
	ID             string  `json:"id"`
	ClienteID      int     `json:"cliente_id"`
	CobradorID     int     `json:"cobrador_id"`
	Cobrador       string  `json:"cobrador"`
	FormaCobroID   int     `json:"forma_cobro_id"`
	Lat            float64 `json:"lat"`
	Lng            float64 `json:"lng"`
	Nota           string  `json:"nota,omitempty"`
	TipoVisita     string  `json:"tipo_visita"`
	ZonaClienteID  int     `json:"zona_cliente_id"`
	ImpteDoctoCCID *int    `json:"impte_docto_cc_id,omitempty"`
	Fecha          string  `json:"fecha"`      // RFC3339 UTC
	CreatedAt      string  `json:"created_at"` // RFC3339 UTC; in-memory only, see domain.Visita doc comment

	// Contrato de visitas 3 (spec §5.2.4): los cinco campos del compromiso.
	// Sin omitempty: null explícito cuando no hay, para que el teléfono
	// distinga "servidor viejo" (clave ausente) de "sin bloque". Van también
	// en la respuesta del POST (tabla 5.2.3: "201, fila completa"): la visita
	// nueva y la del reenvío traen los mismos bloques.
	PromesaVentaID       *int    `json:"promesa_venta_id"       doc:"DOCTO_CC_ACR_ID de la venta prometida; null si la promesa es del cliente o no hay promesa"`
	PromesaFecha         *string `json:"promesa_fecha"          doc:"Día civil prometido, YYYY-MM-DD; null si no hay promesa"`
	PromesaMontoCentavos *int64  `json:"promesa_monto_centavos" doc:"Monto prometido en centavos; null si no se dijo"`
	CitaFecha            *string `json:"cita_fecha"             doc:"Día civil de la cita, YYYY-MM-DD; null si no hay cita"`
	CitaHora             *string `json:"cita_hora"              doc:"Hora civil de la cita, HH:MM; null si la cita es sin hora"`
}

// bloquesDTO son los cinco campos del compromiso en su forma de cable.
type bloquesDTO struct {
	PromesaVentaID       *int
	PromesaFecha         *string
	PromesaMontoCentavos *int64
	CitaFecha            *string
	CitaHora             *string
}

// bloquesDe proyecta los bloques de la visita; nil donde no hay.
func bloquesDe(v *domain.Visita) bloquesDTO {
	var b bloquesDTO
	if p := v.Promesa(); p != nil {
		f := p.Fecha().String()
		b.PromesaFecha = &f
		b.PromesaVentaID = p.VentaID()
		b.PromesaMontoCentavos = p.MontoCentavos()
	}
	if c := v.Cita(); c != nil {
		f := c.Fecha().String()
		b.CitaFecha = &f
		if h := c.Hora(); h != nil {
			hs := h.String()
			b.CitaHora = &hs
		}
	}
	return b
}

// toVisitaDTO projects a domain.Visita into a VisitaDTO.
func toVisitaDTO(v *domain.Visita) VisitaDTO {
	aud := v.Audit()
	b := bloquesDe(v)
	return VisitaDTO{
		ID:             v.ID().String(),
		ClienteID:      v.ClienteID(),
		CobradorID:     v.CobradorID(),
		Cobrador:       v.Cobrador(),
		FormaCobroID:   v.FormaCobroID(),
		Lat:            v.Lat(),
		Lng:            v.Lng(),
		Nota:           v.Nota(),
		TipoVisita:     v.TipoVisita().String(),
		ZonaClienteID:  v.ZonaClienteID(),
		ImpteDoctoCCID: v.ImpteDoctoCCID(),
		Fecha:          v.Fecha().UTC().Format(time.RFC3339),
		CreatedAt:      aud.CreatedAt().UTC().Format(time.RFC3339),

		PromesaVentaID:       b.PromesaVentaID,
		PromesaFecha:         b.PromesaFecha,
		PromesaMontoCentavos: b.PromesaMontoCentavos,
		CitaFecha:            b.CitaFecha,
		CitaHora:             b.CitaHora,
	}
}

// ─── Input / Output DTOs ──────────────────────────────────────────────────────

// CrearVisitaBody is the JSON document for POST /visitas. The mobile app
// generates ID offline; it doubles as the idempotency key end-to-end (see
// app.Service.RegistrarVisita).
//
// Lat and Lng are POINTERS so their absence is distinguishable from a zero.
// Before this route read its own body, Huma required every field without an
// `omitempty` json tag, so omitting `lat` was a 422. Reading the body by hand
// lost that for free, and losing it here is not free: a missing `lat` would
// decode to 0.0 and the visit would be recorded at Null Island as data rather
// than rejected as an error.
//
// What is required is PRESENCE, not a range. A cobrador genuinely may have no
// GPS fix, and a deliberate 0 stays valid — see requireCoordenadas.
//
// Note on key matching: encoding/json matches object keys
// case-INSENSITIVELY, so `"Lat"` now decodes into this field where Huma's
// schema required the exact lower-case `lat`. That is a widening, examined
// and deliberately left alone: it accepts strictly more of what a client
// might send and rejects nothing that used to work.
type CrearVisitaBody struct {
	ID             string   `json:"id"               doc:"UUID generado por el cliente; clave de idempotencia"`
	ClienteID      int      `json:"cliente_id"       doc:"ID del cliente Microsip visitado"`
	CobradorID     int      `json:"cobrador_id"      doc:"ID del cobrador Microsip"`
	Cobrador       string   `json:"cobrador"         doc:"Nombre del cobrador"`
	FormaCobroID   int      `json:"forma_cobro_id"   doc:"ID de la forma de cobro Microsip; 0 si la visita no generó pago"`
	Lat            *float64 `json:"lat"             doc:"Latitud donde se capturó la visita. Obligatorio: debe venir presente y no nulo. El VALOR no se restringe — 0 es una coordenada legítima."`
	Lng            *float64 `json:"lng"             doc:"Longitud donde se capturó la visita. Obligatorio: debe venir presente y no nulo. El VALOR no se restringe — 0 es una coordenada legítima."`
	Nota           string   `json:"nota,omitempty"   doc:"Nota libre del cobrador"`
	TipoVisita     string   `json:"tipo_visita"      doc:"Tipo de visita (p.ej. cobro, no_encontrado)"`
	ZonaClienteID  int      `json:"zona_cliente_id"  doc:"Zona del cliente al momento de la visita"`
	ImpteDoctoCCID *int     `json:"impte_docto_cc_id,omitempty" doc:"IMPORTES_DOCTOS_CC.IMPTE_DOCTO_CC_ID vinculado al pago de esta visita; nulo si no aplica"`
	Fecha          string   `json:"fecha"            doc:"Fecha-hora de la visita, RFC3339 UTC"`

	// Contrato de visitas 3 (spec §5.2.2): cinco campos opcionales y planos,
	// con los mismos nombres que Room. Declararlos es lo que hace que el
	// decodificador estricto (DisallowUnknownFields) acepte a un APK nuevo;
	// un campo que no sea uno de estos sigue siendo 422
	// visita_body_json_invalido. La validación vive en el dominio
	// (NuevaPromesa, NuevaCita), con los códigos de §5.2.2.
	PromesaVentaID       *int    `json:"promesa_venta_id,omitempty"       doc:"Opcional. DOCTO_CC_ACR_ID de la venta prometida; > 0"`
	PromesaFecha         *string `json:"promesa_fecha,omitempty"          doc:"Día civil prometido, YYYY-MM-DD. Obligatorio si viene cualquier promesa_*"`
	PromesaMontoCentavos *int64  `json:"promesa_monto_centavos,omitempty" doc:"Opcional. Monto prometido en centavos enteros; > 0"`
	CitaFecha            *string `json:"cita_fecha,omitempty"             doc:"Opcional. Día civil de la cita, YYYY-MM-DD"`
	CitaHora             *string `json:"cita_hora,omitempty"              doc:"Opcional. Hora civil de la cita, HH:MM; exige cita_fecha"`
}

// CrearVisitaInput is the HTTP input for POST /visitas.
//
// # Why RawBody []byte and not a typed Body
//
// This route accepts TWO wire formats on the same path and method:
//
//   - application/json — the body IS a CrearVisitaBody. This is the format
//     the phones in the field already send and it must keep working
//     unchanged; a build that predates the photo feature has no idea
//     multipart exists.
//   - multipart/form-data — a `datos` field carrying that same JSON document
//     verbatim, plus 0..N repeated `imagen` file parts and their optional
//     positional `id_<n>` / `descripcion_<n>` companions.
//
// Huma cannot express that with a typed body. `Body CrearVisitaBody` parses
// JSON unconditionally and `huma.MultipartFormFiles[T]` parses multipart
// unconditionally — its decoder calls readForm without ever consulting
// Content-Type, so a JSON body against it is a 422 with no way to intervene.
// Declaring RawBody as []byte puts Huma in pass-through mode (rawBodyType
// "other"): it reads the bytes, bounded by the global BodyLimit, and hands
// them over undecoded. [Handlers.CrearVisita] then branches on ContentType.
//
// What that costs is Huma's automatic body validation, which this route never
// relied on: CrearVisitaBody declares no `required` and no `format`, and every
// field is parsed and validated by hand precisely so each failure gets its
// own apperror code. What it buys is that both formats reach the same
// handler, the same service call, and the same idempotency guarantee.
//
// The OpenAPI request body is rewritten after registration (see
// describeCrearVisitaBody in routes.go) so the published contract shows both
// media types instead of the opaque octet-stream Huma would infer.
type CrearVisitaInput struct {
	ContentType    string `header:"Content-Type"    doc:"application/json (contrato legacy) o multipart/form-data (con fotos)"`
	IdempotencyKey string `header:"Idempotency-Key" doc:"Opcional. Si presente, debe coincidir con el id del cuerpo"`
	RawBody        []byte
}

// CrearVisitaOutput wraps a 201 Created response.
type CrearVisitaOutput struct {
	Body VisitaDTO
}

// ObtenerVisitaInput is the path parameter for GET /visitas/{id}. Huma
// enforces format:"uuid" from the schema, so a non-UUID path segment is
// rejected with a 422 before the handler runs; the handler parses again
// anyway rather than trusting the transport (mirrors cobranza's
// ObtenerPagoInput).
type ObtenerVisitaInput struct {
	ID string `path:"id" format:"uuid"`
}

// VisitaDetalleDTO es la respuesta de GET /visitas/{id}: VisitaDTO + imagen_ids.
//
// imagen_ids es la mitad servidor de la prueba de EXISTENCIA COMPLETA (spec
// visitas §4.2-3, §4.3-4): los ids de las fotos confirmadas en
// MSP_VISITAS_IMAGENES cuyo archivo está en disco al momento del GET
// (E-VIS-022), ordenados como texto. Va SIEMPRE, `[]` cuando no hay
// fotos y nunca `null` (sin omitempty, y armado con idsComoTexto): el teléfono
// distingue así "servidor viejo, omite el campo" de "no hay fotos".
//
// Aditivo: VisitaDTO va embebido, sus campos quedan en el mismo nivel del
// JSON y un teléfono viejo ignora el campo extra (Gson, V2VisitsApi.kt).
//
// updated_at vive SOLO aquí, no en VisitaDTO: el repositorio estampa
// UPDATED_AT dentro de su transacción (spec §5.4.4-2) y no lo devuelve a la
// entidad, así que la respuesta del POST lo tendría nulo en el primer envío y
// con valor en el reenvío (medido: TestE2E_Visitas_IdempotentReplay_RowUnchanged).
// La lectura sí lo trae de la fila.
type VisitaDetalleDTO struct {
	VisitaDTO

	UpdatedAt *string `json:"updated_at" doc:"MSP_VISITAS.UPDATED_AT, RFC3339Nano UTC; null en filas viejas sin relleno"`

	ImagenIDs []string `json:"imagen_ids" doc:"IDs de las fotos confirmadas de la visita con archivo en disco, ordenados; [] si no tiene"`
}

// idsComoTexto convierte los ids a texto conservando el orden. Devuelve un
// slice vacío, nunca nil, para que el JSON diga `[]` y no `null`.
func idsComoTexto(ids []uuid.UUID) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		out = append(out, id.String())
	}
	return out
}

// ObtenerVisitaOutput wraps a single VisitaDetalleDTO for GET /visitas/{id}.
//
// The tipo_visita it carries is whatever the row holds — including a retired
// literal or the empty string on the oldest rows. The closed catalogue is a
// write-path rule; see domain.RehydrateVisita.
type ObtenerVisitaOutput struct {
	Body VisitaDetalleDTO
}

// VisitasExistentesPorIDsInput is the query parameter for
// GET /visitas/by-ids. ids is a required, comma-separated list of UUIDs; see
// parseIDsParam (handlers_visitas_existentes_por_ids.go) for the exact
// parsing/validation rules and maxIDsPorRequest for the cap.
//
// Declared as a plain string, not `query:"ids" required:"true"`: an absent
// or empty ids must answer the module's own ids_required apperror (422,
// distinguishable code), not Huma's generic required-field 422 — so
// required-ness is enforced by the handler, not by the Huma schema.
type VisitasExistentesPorIDsInput struct {
	IDs     string `query:"ids" doc:"UUIDs separados por coma; ids que el servidor no conoce simplemente no aparecen en la respuesta"`
	Detalle bool   `query:"detalle" doc:"Contrato de visitas 3. Con detalle=1 responde objetos con los bloques de compromiso e imagen_ids; sin él (o con 0), el arreglo de ids de siempre"`
}

// VisitasExistentesPorIDsOutput wraps the flat JSON array of existing UUIDs
// (as strings) for GET /visitas/by-ids — no envelope. The reconciler this
// endpoint serves never downloads visits, only confirms which of the ids it
// uploaded already exist, so the response carries ids, not VisitaDTOs.
//
// A bare array as a Huma response body is a supported, native shape — Huma
// treats a GET operation whose Body is a slice as a "list" operation (see
// huma.GenerateOperationID) — so this endpoint stays inside Huma rather than
// dropping to a raw chi handler the way cobranza's by-ids channel does (see
// this handler's package doc comment for the full reasoning).
//
// Body is `any` since contract 3 (spec §5.2.4): without detalle it holds the
// same []string as before — serialized byte for byte as before, pinned by
// TestHTTP_ByIDs_SinDetalleIgualAHoy_EVIS048 — and with detalle=1 a
// []VisitaExistenteDTO. Huma cannot infer a schema for `any`, so
// describeByIDsResponse (routes.go) publishes the anyOf of the two shapes.
type VisitasExistentesPorIDsOutput struct {
	Body any
}

// VisitaExistenteDTO es un elemento de GET /visitas/by-ids?detalle=1: lo que
// el teléfono necesita para probar que su visita llegó COMPLETA (bloques de
// compromiso iguales y fotos confirmadas). Sin omitempty: null explícito.
type VisitaExistenteDTO struct {
	ID                   string   `json:"id"                     format:"uuid"`
	PromesaVentaID       *int     `json:"promesa_venta_id"`
	PromesaFecha         *string  `json:"promesa_fecha"`
	PromesaMontoCentavos *int64   `json:"promesa_monto_centavos"`
	CitaFecha            *string  `json:"cita_fecha"`
	CitaHora             *string  `json:"cita_hora"`
	ImagenIDs            []string `json:"imagen_ids" doc:"IDs de las fotos confirmadas con archivo en disco, ordenados; [] si no tiene"`
}

// CapacidadesInput — GET /visitas/capacidades no recibe nada.
type CapacidadesInput struct{}

// CapacidadesDTO es la negociación de contrato del teléfono (spec §5.2.1).
type CapacidadesDTO struct {
	Contrato    int  `json:"contrato"    doc:"Versión del contrato de visitas que este servidor habla"`
	Compromisos bool `json:"compromisos" doc:"true si el teléfono debe mandar promesa y cita (bandera VISITAS_COMPROMISOS_ENABLED)"`
}

// CapacidadesOutput envuelve la respuesta.
type CapacidadesOutput struct {
	Body CapacidadesDTO
}

// updatedAtDe formatea UPDATED_AT en RFC3339Nano UTC, o nil si la fila no lo tiene.
func updatedAtDe(v *domain.Visita) *string {
	ua := v.UpdatedAt()
	if ua == nil {
		return nil
	}
	u := ua.UTC().Format(time.RFC3339Nano)
	return &u
}

// AplicarUbicacionInput is PATCH /visitas/{id}/ubicacion.
type AplicarUbicacionInput struct {
	ID   string `path:"id" format:"uuid"`
	Body AplicarUbicacionBody
}

// AplicarUbicacionBody carries the late location. Both fields are pointers so
// an absent one is a 422, not a silent 0.
type AplicarUbicacionBody struct {
	Lat *float64 `json:"lat" doc:"Latitud obtenida por el teléfono después de enviar la visita. Obligatoria; 0,0 se rechaza"`
	Lng *float64 `json:"lng" doc:"Longitud obtenida por el teléfono después de enviar la visita. Obligatoria; 0,0 se rechaza"`
}

// AplicarUbicacionOutput returns the visita as stored after the call.
type AplicarUbicacionOutput struct {
	Body VisitaDTO
}
