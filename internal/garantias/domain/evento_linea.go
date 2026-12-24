package domain

import "strings"

// etiquetasEventoLinea holds the short label of each event on the timeline of
// the cobrador's app. It is not the catalog label (TipoEvento.Etiqueta, which
// the desktop shows): the app never says "folio", so the folio-level events
// speak of the garantía. A type missing here fails the catalog test.
var etiquetasEventoLinea = map[TipoEvento]string{
	TipoEventoFolioAbierto:          "Garantía registrada",
	TipoEventoFolioEnProceso:        "Garantía en proceso",
	TipoEventoFolioListoEntrega:     "Lista para entregar",
	TipoEventoArticuloAgregado:      "Artículo agregado",
	TipoEventoArticuloMovido:        "Artículo movido",
	TipoEventoEtapaAvanzada:         "Etapa avanzada",
	TipoEventoDiagnosticoRegistrado: "Diagnóstico registrado",
	TipoEventoDictamenRegistrado:    "Dictamen registrado",
	TipoEventoCambioAutorizado:      "Cambio autorizado",
	TipoEventoDesenlaceRegistrado:   "Desenlace registrado",
	TipoEventoDevolucionFallida:     "No se pudo devolver",
	TipoEventoFolioEntregado:        "Entregada",
	TipoEventoFolioCerrado:          "Garantía cerrada",
	TipoEventoFolioCancelado:        "Garantía cancelada",
	TipoEventoEvidenciaAdjuntada:    "Evidencia adjuntada",
	TipoEventoCorrection:            "Corrección",
	TipoEventoNota:                  "Nota",
	TipoEventoEntregaFallida:        "No se pudo entregar",
	TipoEventoVentaVinculada:        "Venta vinculada",
}

// EtiquetaLinea returns the short label of t on the app's timeline. An unknown
// value falls back to the catalog label, so a row is never empty.
func (t TipoEvento) EtiquetaLinea() string {
	if etiqueta, ok := etiquetasEventoLinea[t]; ok {
		return etiqueta
	}
	return t.Etiqueta()
}

// EtiquetaLinea is the label of e on the app's timeline. A stage move
// (etapa_avanzada) is named by the stage it reached, with the same words as
// the stage catalog the desktop shows ("Recolectado", "En revisión").
func (e *Evento) EtiquetaLinea() string {
	if e.tipo == TipoEventoEtapaAvanzada && e.etapaHasta != nil {
		return e.etapaHasta.Etiqueta()
	}
	return e.tipo.EtiquetaLinea()
}

// DetalleLinea is the optional second line of e on the app's timeline, built
// only from what the event already carries, joined by " · ": the stage move
// ("Recolectado → En revisión"), the location move, who decides ("Decide:
// Carpintería"), the reason a delivery failed ("Motivo: …") and the article
// it is about. articulo may be nil. Nothing that repeats the free-text
// description; empty when there is nothing useful.
func (e *Evento) DetalleLinea(articulo *Articulo) string {
	var partes []string
	if e.etapaDesde != nil && e.etapaHasta != nil && *e.etapaDesde != *e.etapaHasta {
		partes = append(partes, e.etapaDesde.Etiqueta()+" → "+e.etapaHasta.Etiqueta())
	}
	if e.ubicacionDesde != nil && e.ubicacionHasta != nil && *e.ubicacionDesde != *e.ubicacionHasta {
		partes = append(partes, e.ubicacionDesde.Etiqueta()+" → "+e.ubicacionHasta.Etiqueta())
	}
	if e.rolDecisor != nil {
		partes = append(partes, "Decide: "+e.rolDecisor.Etiqueta())
	}
	if e.motivo != nil {
		partes = append(partes, "Motivo: "+e.motivo.Etiqueta())
	}
	if articulo != nil {
		nombre := strings.TrimSpace(articulo.Description())
		if nombre != "" && nombre != strings.TrimSpace(e.description) {
			partes = append(partes, "Artículo: "+nombre)
		}
	}
	return strings.Join(partes, " · ")
}
