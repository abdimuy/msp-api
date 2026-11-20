// Package visitas expone a otros módulos SOLO estos tipos (CLAUDE.md §2).
// Es el acuerdo con el documento 1 (desempeño, plan
// 2026-10-16-desempeno-pulido-2): la Tarea 8 del plan de visitas P2 lo fija y
// el documento 1 lo consume tal cual.
//
// Regla de precedencia que el documento 1 implementa en ColumnaDe (se entrega
// textual): si trato ∈ {pagado, parcial} → pagados; si no, si compromiso != nil
// && compromiso.Columna != "" → compromiso.Columna; si no → la tabla de tratos
// de doc 1 §3.1. Ningún cambio de visitas altera la regla de dinero del
// documento 1 (spec §5.6).
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitas

import "context"

// EstadoCompromiso — tabla 5.3.2 del spec de visitas. Derivado, nunca guardado.
type EstadoCompromiso string

// Los seis estados (mismos literales que internal/visitas/domain).
const (
	EstadoCumplida          EstadoCompromiso = "cumplida"
	EstadoCitaCumplida      EstadoCompromiso = "cita_cumplida"
	EstadoVigenteFutura     EstadoCompromiso = "vigente_futura"
	EstadoVigenteHoy        EstadoCompromiso = "vigente_hoy"
	EstadoIncumplida        EstadoCompromiso = "incumplida"
	EstadoCerradaSinCumplir EstadoCompromiso = "cerrada_sin_cumplir"
)

// ColumnaSugerida es lo que el compromiso pide para la lista de 3 columnas del
// documento 1. "" = sin opinión. El documento 1 aplica SIEMPRE primero su regla
// de dinero (pagado/parcial → pagados) y solo si no aplica consulta esta.
type ColumnaSugerida string

// Las sugerencias.
const (
	ColumnaPorVisitar ColumnaSugerida = "por_visitar"
	ColumnaNoPaga     ColumnaSugerida = "no_paga"
	ColumnaSinOpinion ColumnaSugerida = ""
)

// CompromisoVigente es uno por venta que lo tenga. Ventas sin compromiso no aparecen.
type CompromisoVigente struct {
	VentaID       int
	VisitaID      string
	Tipo          string // "promesa" | "cita"
	Estado        EstadoCompromiso
	Dia           string  // YYYY-MM-DD civil
	Hora          *string // HH:MM civil
	MontoCentavos *int64
	Columna       ColumnaSugerida
}

// AgendaReader lo satisface el app.Service de visitas.
type AgendaReader interface {
	AgendaDeZona(ctx context.Context, zonaID int, hoy string) ([]CompromisoVigente, error)
}
