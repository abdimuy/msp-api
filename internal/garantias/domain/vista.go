package domain

import (
	"slices"
	"time"
)

// Thresholds that mark a folio as detenido (stopped): how many whole days it
// may stay in one folio phase before the bandeja flags it. They are a proposal
// of the design (diseño de garantías 2026-12, "sujeta a confirmación"); change
// the constants and run the tests. listo_entrega counts too because a folio
// ready for the cobrador that nobody picks up is the delay the client feels.
const (
	UmbralDetenidoAbiertoDias      = 2
	UmbralDetenidoEnProcesoDias    = 10
	UmbralDetenidoListoEntregaDias = 3
)

// UmbralDetenidoDias returns the threshold of e and whether e has one at all:
// entregado, cerrado and cancelado never stop (entregado waits on the office
// to close, which the "Por cerrar" view already lists).
func UmbralDetenidoDias(e EstadoFolio) (int, bool) {
	switch e {
	case EstadoFolioAbierto:
		return UmbralDetenidoAbiertoDias, true
	case EstadoFolioEnProceso:
		return UmbralDetenidoEnProcesoDias, true
	case EstadoFolioListoEntrega:
		return UmbralDetenidoListoEntregaDias, true
	case EstadoFolioEntregado, EstadoFolioCerrado, EstadoFolioCancelado:
		return 0, false
	}
	return 0, false
}

// DiasCompletos returns the whole days between desde and ahora (floor), never
// negative: a phone whose clock runs ahead must not produce "-1 d".
func DiasCompletos(desde, ahora time.Time) int {
	if !ahora.After(desde) {
		return 0
	}
	return int(ahora.Sub(desde) / (24 * time.Hour))
}

// Vista is one of the pending-work views of the desktop bandeja (D4). Each
// folio belongs to at most one view; cerrado and cancelado folios to none
// (they only appear under "Todas").
//
// The rule, in priority order, over the folio state and the stages of its
// active articles (not terminal and not standby):
//
//   - por_cerrar: the folio is entregado, or it is a piso folio in
//     listo_entrega (never delivered, it closes straight from there) — the
//     office has to close it.
//   - por_entregar: the folio is a cliente folio in listo_entrega, or it is
//     abierto/en_proceso
//     with at least one article and none of its active articles still in
//     pickup, revision or repair (every article is ready: the next step is
//     "Marcar listo para entrega").
//   - por_recibir: abierto/en_proceso with no articles yet, or with an active
//     article not yet received at the office: registrado,
//     pendiente_recoleccion or recolectado.
//   - en_revision: otherwise, an active article en_revision (waiting for the
//     diagnosis).
//   - proveedor_taller: otherwise, an active article on a repair route:
//     orden_generada, enviado_proveedor, dictamen_recibido,
//     reparado_proveedor, espera_respuesta_cliente, en_taller,
//     reparado_taller or cambio_autorizado.
//
// The least advanced article decides, so a folio is listed where it is held
// back.
type Vista string

// The five views of the bandeja.
const (
	VistaPorRecibir      Vista = "por_recibir"
	VistaEnRevision      Vista = "en_revision"
	VistaProveedorTaller Vista = "proveedor_taller"
	VistaPorEntregar     Vista = "por_entregar"
	VistaPorCerrar       Vista = "por_cerrar"
)

var vistasOrdenadas = []Vista{
	VistaPorRecibir, VistaEnRevision, VistaProveedorTaller, VistaPorEntregar, VistaPorCerrar,
}

// Vistas returns the five views in the order of the desktop menu.
func Vistas() []Vista { return slices.Clone(vistasOrdenadas) }

// ParseVista validates a view code.
func ParseVista(s string) (Vista, error) {
	v := Vista(s)
	if !slices.Contains(vistasOrdenadas, v) {
		return "", ErrVistaInvalida
	}
	return v, nil
}

// Etiqueta returns the Spanish label of the view.
func (v Vista) Etiqueta() string {
	switch v {
	case VistaPorRecibir:
		return "Por recibir"
	case VistaEnRevision:
		return "En revisión"
	case VistaProveedorTaller:
		return "Proveedor y taller"
	case VistaPorEntregar:
		return "Por entregar"
	case VistaPorCerrar:
		return "Por cerrar"
	}
	return string(v)
}

// String returns the wire form of v.
func (v Vista) String() string { return string(v) }

// Stage groups the view rule reads. Kept next to the rule so the three sets
// and the priority are edited together.
var (
	etapasPorRecibir = []Etapa{EtapaRegistrado, EtapaPendienteRecoleccion, EtapaRecolectado}
	etapasReparacion = []Etapa{
		EtapaOrdenGenerada, EtapaEnviadoProveedor, EtapaDictamenRecibido, EtapaReparadoProveedor,
		EtapaEsperaRespuestaCliente, EtapaEnTaller, EtapaReparadoTaller, EtapaCambioAutorizado,
	}
)

// etapaActiva reports whether an article in e still needs work on the client
// path: not terminal and not waiting in standby for its final destination.
func etapaActiva(e Etapa) bool { return !e.EsTerminal() && e != EtapaStandby }

// VistaDeFolio applies the view rule documented on Vista. The bool is false
// for cerrado and cancelado folios, which belong to no view.
func VistaDeFolio(estado EstadoFolio, origen OrigenFolio, etapas []Etapa) (Vista, bool) {
	switch estado {
	case EstadoFolioEntregado:
		return VistaPorCerrar, true
	case EstadoFolioListoEntrega:
		if origen.EsPiso() {
			return VistaPorCerrar, true
		}
		return VistaPorEntregar, true
	case EstadoFolioCerrado, EstadoFolioCancelado:
		return "", false
	case EstadoFolioAbierto, EstadoFolioEnProceso:
	}
	if len(etapas) == 0 {
		return VistaPorRecibir, true
	}
	var recibir, revision, reparacion bool
	for _, e := range etapas {
		if !etapaActiva(e) {
			continue
		}
		recibir = recibir || slices.Contains(etapasPorRecibir, e)
		revision = revision || e == EtapaEnRevision
		reparacion = reparacion || slices.Contains(etapasReparacion, e)
	}
	switch {
	case recibir:
		return VistaPorRecibir, true
	case revision:
		return VistaEnRevision, true
	case reparacion:
		return VistaProveedorTaller, true
	}
	return VistaPorEntregar, true
}

// ContadoresVistas counts folios per view. Every view is present, with zero
// when no folio is in it, so the menu never misses an entry.
func ContadoresVistas(folios []ResumenFolio) map[Vista]int {
	out := make(map[Vista]int, len(vistasOrdenadas))
	for _, v := range vistasOrdenadas {
		out[v] = 0
	}
	for _, f := range folios {
		if v, ok := VistaDeFolio(f.Estado, f.Origen, f.Etapas); ok {
			out[v]++
		}
	}
	return out
}

// ResumenFolio is the minimum a view needs to classify a folio: its state, its
// origin and the stages of its articles.
type ResumenFolio struct {
	Estado EstadoFolio
	Origen OrigenFolio
	Etapas []Etapa
}

// GrupoApp is how the cobrador's app groups its folios (D1): by what the
// cobrador has to do next.
//
//   - por_entregar: the folio is a cliente folio in listo_entrega.
//   - por_recolectar: abierto/en_proceso cliente folio with an active article
//     still at the client (registrado or pendiente_recoleccion).
//   - en_oficina: any other abierto/en_proceso folio, and a piso folio in
//     listo_entrega: the cobrador never delivers it, the office closes it.
//   - terminado: entregado, cerrado or cancelado ("Ver entregados y cerrados").
//
// "Con problema" (D1, D6) is a phone-side state — a send that is pending or
// was rejected — and is not computed by the server.
type GrupoApp string

// The app groups.
const (
	GrupoAppPorEntregar   GrupoApp = "por_entregar"
	GrupoAppPorRecolectar GrupoApp = "por_recolectar"
	GrupoAppEnOficina     GrupoApp = "en_oficina"
	GrupoAppTerminado     GrupoApp = "terminado"
)

// Etiqueta returns the Spanish label of the group.
func (g GrupoApp) Etiqueta() string {
	switch g {
	case GrupoAppPorEntregar:
		return "Por entregar"
	case GrupoAppPorRecolectar:
		return "Por recolectar"
	case GrupoAppEnOficina:
		return "En la oficina"
	case GrupoAppTerminado:
		return "Entregados y cerrados"
	}
	return string(g)
}

// String returns the wire form of g.
func (g GrupoApp) String() string { return string(g) }

// GrupoAppDeFolio applies the rule documented on GrupoApp.
func GrupoAppDeFolio(estado EstadoFolio, origen OrigenFolio, etapas []Etapa) GrupoApp {
	switch estado {
	case EstadoFolioListoEntrega:
		if origen.EsPiso() {
			return GrupoAppEnOficina
		}
		return GrupoAppPorEntregar
	case EstadoFolioEntregado, EstadoFolioCerrado, EstadoFolioCancelado:
		return GrupoAppTerminado
	case EstadoFolioAbierto, EstadoFolioEnProceso:
	}
	for _, e := range etapas {
		if e == EtapaRegistrado || e == EtapaPendienteRecoleccion {
			return GrupoAppPorRecolectar
		}
	}
	return GrupoAppEnOficina
}

// PasoApp is one of the five simple steps the app shows (D2): Abierto,
// Recolectado, En la oficina, Listo para entregar, Entregado. The internal
// stage stays in the detail only.
type PasoApp struct {
	Numero   int
	Etiqueta string
}

var etiquetasPasoApp = [...]string{"", "Abierto", "Recolectado", "En la oficina", "Listo para entregar", "Entregado"}

// PasoAppDeFolio maps a folio to its simple step. A cancelled folio has none.
// For an abierto/en_proceso folio the least advanced active article decides:
// still at the client is 1, picked up but not received is 2, received at the
// office (en_revision or later) is 3. A piso folio never leaves the office, so
// it starts at 3.
func PasoAppDeFolio(estado EstadoFolio, origen OrigenFolio, etapas []Etapa) (PasoApp, bool) {
	paso := func(n int) (PasoApp, bool) { return PasoApp{Numero: n, Etiqueta: etiquetasPasoApp[n]}, true }
	switch estado {
	case EstadoFolioCancelado:
		return PasoApp{}, false
	case EstadoFolioEntregado, EstadoFolioCerrado:
		return paso(5)
	case EstadoFolioListoEntrega:
		return paso(4)
	case EstadoFolioAbierto, EstadoFolioEnProceso:
	}
	if origen.EsPiso() {
		return paso(3)
	}
	if len(etapas) == 0 {
		return paso(1)
	}
	menor := 3
	for _, e := range etapas {
		switch e { //nolint:exhaustive // only the pickup stages lower the step
		case EtapaRegistrado, EtapaPendienteRecoleccion:
			menor = 1
		case EtapaRecolectado:
			menor = min(menor, 2)
		}
	}
	return paso(menor)
}

// NumeroFase is the position of the folio state on the five-step ring of the
// desktop (D10): abierto 1 … cerrado 5. cancelado has no position.
func NumeroFase(e EstadoFolio) (int, bool) {
	switch e {
	case EstadoFolioAbierto:
		return 1, true
	case EstadoFolioEnProceso:
		return 2, true
	case EstadoFolioListoEntrega:
		return 3, true
	case EstadoFolioEntregado:
		return 4, true
	case EstadoFolioCerrado:
		return 5, true
	case EstadoFolioCancelado:
		return 0, false
	}
	return 0, false
}
