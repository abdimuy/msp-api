//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp

import (
	"time"

	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Bajada de visitas por zona (P2 Tarea 10, spec §5.4) ─────────────────────

// SyncVisitasZonaInput are the parameters of GET /visitas/sync/zona/{zona_id}.
// The limits are validated by the use case, so every bad value answers the
// module's own 422 code.
type SyncVisitasZonaInput struct {
	ZonaID  int    `path:"zona_id"   doc:"Zona del cliente"`
	Desde   string `query:"desde"    doc:"Inicio de la ventana, RFC3339 (instante). Si se omite, el servidor aplica hoy − V a las 00:00 de America/Mexico_City (V = VISITAS_BAJADA_VENTANA_DIAS, 92). Debe ser el MISMO en sync, digest, ids y by-ids"`
	Cursor  string `query:"cursor"   doc:"updated_at de la última fila recibida (RFC3339Nano UTC, tal como lo entregó el servidor). Vacío en el primer sync"`
	AfterID string `query:"after_id" doc:"id de la última fila recibida; exige cursor. Vacío = ninguna"`
	Limit   int    `query:"limit"    doc:"Filas por página, 1..2000. Default 500"`
}

// VisitaZonaDTO is one row of the download: the visita with its compromiso
// blocks plus updated_at. id is MSP_VISITAS.ID exactly as the database holds
// it: the phone returns it as after_id and in by-ids.
//
// There is NO nota: the free text of the visita does not travel in the
// download (gate "después" of T10, provisional, pending the owner; E-VIS-066).
// The struct lists its fields instead of embedding VisitaDTO so a nota can
// not slip back in through the embedded type
// (TestE2E_SyncVisitas_LaNotaNoViaja).
type VisitaZonaDTO struct {
	ID             string  `json:"id"`
	ClienteID      int     `json:"cliente_id"`
	CobradorID     int     `json:"cobrador_id"`
	Cobrador       string  `json:"cobrador"`
	FormaCobroID   int     `json:"forma_cobro_id"`
	Lat            float64 `json:"lat"`
	Lng            float64 `json:"lng"`
	TipoVisita     string  `json:"tipo_visita"`
	ZonaClienteID  int     `json:"zona_cliente_id"`
	ImpteDoctoCCID *int    `json:"impte_docto_cc_id,omitempty"`
	Fecha          string  `json:"fecha" doc:"RFC3339 UTC"`

	PromesaVentaID       *int    `json:"promesa_venta_id"       doc:"DOCTO_CC_ACR_ID de la venta prometida; null si la promesa es del cliente o no hay promesa"`
	PromesaFecha         *string `json:"promesa_fecha"          doc:"Día civil prometido, YYYY-MM-DD; null si no hay promesa"`
	PromesaMontoCentavos *int64  `json:"promesa_monto_centavos" doc:"Monto prometido en centavos; null si no se dijo"`
	CitaFecha            *string `json:"cita_fecha"             doc:"Día civil de la cita, YYYY-MM-DD; null si no hay cita"`
	CitaHora             *string `json:"cita_hora"              doc:"Hora civil de la cita, HH:MM; null si la cita es sin hora"`

	UpdatedAt string `json:"updated_at" doc:"MSP_VISITAS.UPDATED_AT, RFC3339Nano UTC; la mitad del cursor par y la del hash del digest"`
}

// SyncVisitasZonaBody is one page of the download.
type SyncVisitasZonaBody struct {
	Items     []VisitaZonaDTO `json:"items"      doc:"Filas ordenadas por (updated_at, id)"`
	Cursor    *string         `json:"cursor"     doc:"updated_at de la última fila; en página vacía, el cursor recibido; null si nunca hubo"`
	AfterID   *string         `json:"after_id"   doc:"id de la última fila; null en página vacía = sin posición nueva (conservar el after_id guardado)"`
	HasMore   bool            `json:"has_more"   doc:"true si hay más filas después de esta página"`
	SyncEpoch int             `json:"sync_epoch" doc:"Generación de la bajada (MSP_CFG_SYNC_EPOCH, recurso visitas); 0 = mecanismo apagado"`
	ServerNow string          `json:"server_now" doc:"Hora del servidor (reloj de Go), RFC3339Nano UTC"`
}

// SyncVisitasZonaOutput wraps SyncVisitasZonaBody.
type SyncVisitasZonaOutput struct {
	Body SyncVisitasZonaBody
}

// DigestVisitasZonaInput are the parameters of the digest.
type DigestVisitasZonaInput struct {
	ZonaID int    `path:"zona_id" doc:"Zona del cliente"`
	Desde  string `query:"desde"  doc:"El MISMO desde del sync (RFC3339); si se omite, el default del servidor"`
}

// DigestVisitasZonaBody summarizes the zona's whole download.
type DigestVisitasZonaBody struct {
	Count        int     `json:"count"          doc:"Filas que entrega la bajada"`
	Hash         string  `json:"hash"           doc:"SHA-256 hex de las líneas \"<id>|<updated_at>\" ordenadas por id en bytes y unidas con \\n; updated_at es el string exacto del sync"`
	MaxUpdatedAt *string `json:"max_updated_at" doc:"updated_at más alto, RFC3339Nano UTC; null sin filas"`
}

// DigestVisitasZonaOutput wraps DigestVisitasZonaBody.
type DigestVisitasZonaOutput struct {
	Body DigestVisitasZonaBody
}

// IDsVisitasZonaInput are the parameters of the ids channel.
type IDsVisitasZonaInput struct {
	ZonaID int    `path:"zona_id" doc:"Zona del cliente"`
	Desde  string `query:"desde"  doc:"El MISMO desde del sync (RFC3339); si se omite, el default del servidor"`
	After  string `query:"after"  doc:"Devuelve ids mayores que este (orden de bytes). Vacío = desde el inicio"`
	Limit  int    `query:"limit"  doc:"Ids por página, 1..10000. Default 5000"`
}

// IDsVisitasZonaBody is one page of ids.
type IDsVisitasZonaBody struct {
	IDs     []string `json:"ids"      doc:"Ids de la bajada, ordenados por id en bytes"`
	HasMore bool     `json:"has_more" doc:"true si hay más ids después de esta página"`
}

// IDsVisitasZonaOutput wraps IDsVisitasZonaBody.
type IDsVisitasZonaOutput struct {
	Body IDsVisitasZonaBody
}

// ByIDsVisitasZonaInput are the parameters of the rescue channel.
type ByIDsVisitasZonaInput struct {
	ZonaID int    `path:"zona_id" doc:"Zona del cliente"`
	Desde  string `query:"desde"  doc:"El MISMO desde del sync (RFC3339); si se omite, el default del servidor"`
	IDs    string `query:"ids"    doc:"Ids separados por coma, máximo 100 (≈ 3.7 KB de URL)"`
}

// ByIDsVisitasZonaBody are the rows among the ids that the download delivers.
type ByIDsVisitasZonaBody struct {
	Items []VisitaZonaDTO `json:"items" doc:"Las filas pedidas que cumplen el mismo filtro del sync, ordenadas por id; un id fuera de la bajada no aparece"`
}

// ByIDsVisitasZonaOutput wraps ByIDsVisitasZonaBody.
type ByIDsVisitasZonaOutput struct {
	Body ByIDsVisitasZonaBody
}

// toVisitaZonaDTO projects one row of the download. The id is the database
// text, and updated_at goes through the one formatter the digest hashes.
func toVisitaZonaDTO(f outbound.VisitaBajada) VisitaZonaDTO {
	v := f.Visita
	b := bloquesDe(v)
	return VisitaZonaDTO{
		ID:             f.IDCrudo,
		ClienteID:      v.ClienteID(),
		CobradorID:     v.CobradorID(),
		Cobrador:       v.Cobrador(),
		FormaCobroID:   v.FormaCobroID(),
		Lat:            v.Lat(),
		Lng:            v.Lng(),
		TipoVisita:     v.TipoVisita().String(),
		ZonaClienteID:  v.ZonaClienteID(),
		ImpteDoctoCCID: v.ImpteDoctoCCID(),
		Fecha:          v.Fecha().UTC().Format(time.RFC3339),

		PromesaVentaID:       b.PromesaVentaID,
		PromesaFecha:         b.PromesaFecha,
		PromesaMontoCentavos: b.PromesaMontoCentavos,
		CitaFecha:            b.CitaFecha,
		CitaHora:             b.CitaHora,

		UpdatedAt: visitasapp.FormatearUpdatedAt(f.UpdatedAt),
	}
}

func toVisitasZonaDTO(filas []outbound.VisitaBajada) []VisitaZonaDTO {
	out := make([]VisitaZonaDTO, 0, len(filas))
	for _, f := range filas {
		out = append(out, toVisitaZonaDTO(f))
	}
	return out
}
