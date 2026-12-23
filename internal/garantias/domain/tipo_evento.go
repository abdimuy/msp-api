//nolint:misspell // domain vocabulary is Spanish (correccion, etc.) per project convention.
package domain

import "slices"

// TipoEvento identifies what a folio event records on the timeline: a stage
// change (the stage-bearing types) or a folio-level, manual or correction fact
// that never carries a stage change.
type TipoEvento string

// Event types this folio logs. The stage-bearing types mirror the folio method
// table plus the repair-branch facts; the rest record folio-level or manual
// facts and never carry a stage change.
const (
	TipoEventoFolioAbierto          TipoEvento = "folio_abierto"
	TipoEventoFolioEnProceso        TipoEvento = "folio_en_proceso"
	TipoEventoFolioListoEntrega     TipoEvento = "folio_listo_entrega"
	TipoEventoArticuloAgregado      TipoEvento = "articulo_agregado"
	TipoEventoArticuloMovido        TipoEvento = "articulo_movido"
	TipoEventoEtapaAvanzada         TipoEvento = "etapa_avanzada"
	TipoEventoDiagnosticoRegistrado TipoEvento = "diagnostico_registrado"
	TipoEventoDictamenRegistrado    TipoEvento = "dictamen_registrado"
	TipoEventoCambioAutorizado      TipoEvento = "cambio_autorizado"
	TipoEventoDesenlaceRegistrado   TipoEvento = "desenlace_registrado"
	TipoEventoDevolucionFallida     TipoEvento = "devolucion_fallida"
	TipoEventoFolioEntregado        TipoEvento = "folio_entregado"
	TipoEventoFolioCerrado          TipoEvento = "folio_cerrado"
	TipoEventoFolioCancelado        TipoEvento = "folio_cancelado"
	TipoEventoEvidenciaAdjuntada    TipoEvento = "evidencia_adjuntada"
	TipoEventoCorrection            TipoEvento = "correccion"
	TipoEventoNota                  TipoEvento = "nota"
	// TipoEventoEntregaFallida records a delivery visit that did not end in a
	// delivery ("No se pudo entregar"). It changes no state: the folio stays
	// in listo_entrega and the article goes back to the office.
	TipoEventoEntregaFallida TipoEvento = "entrega_fallida"
	// TipoEventoVentaVinculada records the link of a "venta por vincular" folio
	// to its sale. It changes the sale columns of the folio, never its state.
	TipoEventoVentaVinculada TipoEvento = "venta_vinculada"
)

// tiposEventoOrdenados lists every event type once, in the declaration order
// above. It is the single source of truth: IsValid accepts exactly these values
// and the catalog endpoint hands out exactly these, with their labels (R11).
var tiposEventoOrdenados = []TipoEvento{
	TipoEventoFolioAbierto,
	TipoEventoFolioEnProceso,
	TipoEventoFolioListoEntrega,
	TipoEventoArticuloAgregado,
	TipoEventoArticuloMovido,
	TipoEventoEtapaAvanzada,
	TipoEventoDiagnosticoRegistrado,
	TipoEventoDictamenRegistrado,
	TipoEventoCambioAutorizado,
	TipoEventoDesenlaceRegistrado,
	TipoEventoDevolucionFallida,
	TipoEventoFolioEntregado,
	TipoEventoFolioCerrado,
	TipoEventoFolioCancelado,
	TipoEventoEvidenciaAdjuntada,
	TipoEventoCorrection,
	TipoEventoNota,
	TipoEventoEntregaFallida,
	TipoEventoVentaVinculada,
}

// TiposEvento returns every event type in a stable order, as a fresh slice the
// caller may keep or reorder.
func TiposEvento() []TipoEvento { return slices.Clone(tiposEventoOrdenados) }

// ParseTipoEvento validates a TipoEvento in its wire form.
func ParseTipoEvento(s string) (TipoEvento, error) {
	t := TipoEvento(s)
	if !t.IsValid() {
		return "", ErrTipoEventoInvalido
	}
	return t, nil
}

// IsValid reports whether t is a known TipoEvento value: exactly the values of
// tiposEventoOrdenados, so the catalog and the validation cannot drift apart.
func (t TipoEvento) IsValid() bool {
	return slices.Contains(tiposEventoOrdenados, t)
}

// etiquetasTipoEvento holds the Spanish label of every TipoEvento. A value of the
// catalog list missing here fails the catalog tests.
var etiquetasTipoEvento = map[TipoEvento]string{
	TipoEventoFolioAbierto:          "Folio abierto",
	TipoEventoFolioEnProceso:        "Folio en proceso",
	TipoEventoFolioListoEntrega:     "Folio listo para entrega",
	TipoEventoArticuloAgregado:      "Artículo agregado",
	TipoEventoArticuloMovido:        "Artículo movido",
	TipoEventoEtapaAvanzada:         "Etapa avanzada",
	TipoEventoDiagnosticoRegistrado: "Diagnóstico registrado",
	TipoEventoDictamenRegistrado:    "Dictamen registrado",
	TipoEventoCambioAutorizado:      "Cambio autorizado",
	TipoEventoDesenlaceRegistrado:   "Desenlace registrado",
	TipoEventoDevolucionFallida:     "No se pudo devolver",
	TipoEventoFolioEntregado:        "Folio entregado",
	TipoEventoFolioCerrado:          "Folio cerrado",
	TipoEventoFolioCancelado:        "Folio cancelado",
	TipoEventoEvidenciaAdjuntada:    "Evidencia adjuntada",
	TipoEventoCorrection:            "Corrección",
	TipoEventoNota:                  "Nota",
	TipoEventoEntregaFallida:        "No se pudo entregar",
	TipoEventoVentaVinculada:        "Venta vinculada",
}

// Etiqueta returns the Spanish label the screens show for t. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (t TipoEvento) Etiqueta() string {
	if etiqueta, ok := etiquetasTipoEvento[t]; ok {
		return etiqueta
	}
	return string(t)
}

func (t TipoEvento) String() string { return string(t) }
