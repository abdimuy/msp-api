//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp

import (
	"github.com/abdimuy/msp-api/internal/visitas"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
)

// ─── Agenda del servidor y conciliación directa (P2 Tarea 11, spec §5.5) ─────

// AgendaVisitasInput are the parameters of GET /visitas/agenda. zona_id and
// hoy are validated by the use case, so every bad value answers the module's
// own 422 code.
type AgendaVisitasInput struct {
	ZonaID int    `query:"zona_id" doc:"Zona del cliente (obligatoria, > 0)"`
	Hoy    string `query:"hoy"     doc:"Día civil AAAA-MM-DD con el que se deriva; si se omite, el día de hoy en America/Mexico_City"`
}

// CompromisoAgendaDTO is one venta of the agenda: its compromiso in force, the
// state the server DERIVED (never stored) and the column it asks for. No
// personal data: ids, days and the amount only.
type CompromisoAgendaDTO struct {
	VentaID       int     `json:"venta_id"       doc:"DOCTO_CC_ACR_ID de la venta"`
	VisitaID      string  `json:"visita_id"      doc:"Id de la visita que trae el compromiso vigente, como lo entrega la bajada"`
	Tipo          string  `json:"tipo"           enum:"promesa,cita"`
	Estado        string  `json:"estado"         enum:"cumplida,cita_cumplida,vigente_futura,vigente_hoy,incumplida,cerrada_sin_cumplir" doc:"Derivado en el servidor (tabla 5.3.2); cerrada_sin_cumplir no se muestra"`
	Dia           string  `json:"dia"            doc:"Día civil del compromiso, AAAA-MM-DD"`
	Hora          *string `json:"hora"           doc:"Hora civil de la cita, HH:MM; null en promesas y citas sin hora"`
	MontoCentavos *int64  `json:"monto_centavos" doc:"Monto prometido en centavos; null si no se dijo"`
	Columna       string  `json:"columna"        doc:"Columna que pide el compromiso: por_visitar, no_paga o vacío = sin opinión (decide la regla de dinero del tablero)"`
}

// AgendaVisitasBody is the agenda of one zona on one day.
type AgendaVisitasBody struct {
	ZonaID int                   `json:"zona_id"`
	Hoy    string                `json:"hoy"   doc:"Día civil con el que se derivó"`
	Items  []CompromisoAgendaDTO `json:"items" doc:"Una entrada por venta con compromiso, ordenadas por venta_id"`
}

// AgendaVisitasOutput wraps AgendaVisitasBody.
type AgendaVisitasOutput struct {
	Body AgendaVisitasBody
}

func toCompromisosAgendaDTO(items []visitas.CompromisoVigente) []CompromisoAgendaDTO {
	out := make([]CompromisoAgendaDTO, 0, len(items))
	for _, c := range items {
		out = append(out, CompromisoAgendaDTO{
			VentaID: c.VentaID, VisitaID: c.VisitaID, Tipo: c.Tipo, Estado: string(c.Estado),
			Dia: c.Dia, Hora: c.Hora, MontoCentavos: c.MontoCentavos, Columna: string(c.Columna),
		})
	}
	return out
}

// ItemConciliacionDTO is one venta of the phone's derivation.
type ItemConciliacionDTO struct {
	VentaID  int    `json:"venta_id"  required:"false"`
	VisitaID string `json:"visita_id" required:"false"`
	Estado   string `json:"estado"    required:"false" doc:"Uno de los seis estados de la tabla 5.3.2"`
}

// ConciliacionAgendaBody is what the phone sends: its derivation of the zona
// for its hoy, reduced to (venta, visita, estado). Its fields are optional for
// Huma so that a missing one answers the module's own 422 code from the use
// case, like every other bad value.
type ConciliacionAgendaBody struct {
	ZonaID int                   `json:"zona_id" required:"false" doc:"Zona del cliente (obligatoria, > 0; la valida el caso de uso)"`
	Hoy    string                `json:"hoy"     required:"false" doc:"Día civil AAAA-MM-DD con el que derivó el teléfono (obligatorio; lo valida el caso de uso)"`
	Items  []ItemConciliacionDTO `json:"items"   required:"false" doc:"Una entrada por venta con compromiso; máximo 5000"`
}

// ConciliacionAgendaInput wraps the body of POST /agenda-compromisos/conciliacion.
type ConciliacionAgendaInput struct {
	Body ConciliacionAgendaBody
}

// LadoConciliacionDTO is one side of a difference.
type LadoConciliacionDTO struct {
	VisitaID string `json:"visita_id"`
	Estado   string `json:"estado"`
}

// DiferenciaAgendaDTO is one venta where the phone and the server disagree.
type DiferenciaAgendaDTO struct {
	VentaID  int                  `json:"venta_id"`
	Telefono *LadoConciliacionDTO `json:"telefono" doc:"Lo que derivó el teléfono; null si no tiene compromiso para la venta"`
	Servidor *LadoConciliacionDTO `json:"servidor" doc:"Lo que deriva el servidor; null si no tiene compromiso para la venta"`
}

// ConciliacionAgendaRespBody lists the differences, ordered by venta.
type ConciliacionAgendaRespBody struct {
	Diferencias []DiferenciaAgendaDTO `json:"diferencias"`
}

// ConciliacionAgendaOutput wraps ConciliacionAgendaRespBody.
type ConciliacionAgendaOutput struct {
	Body ConciliacionAgendaRespBody
}

func ladoDTO(it *visitasapp.ItemConciliacion) *LadoConciliacionDTO {
	if it == nil {
		return nil
	}
	return &LadoConciliacionDTO{VisitaID: it.VisitaID, Estado: it.Estado}
}

func toDiferenciasDTO(difs []visitasapp.DiferenciaAgenda) []DiferenciaAgendaDTO {
	out := make([]DiferenciaAgendaDTO, 0, len(difs))
	for _, d := range difs {
		out = append(out, DiferenciaAgendaDTO{VentaID: d.VentaID, Telefono: ladoDTO(d.Telefono), Servidor: ladoDTO(d.Servidor)})
	}
	return out
}
