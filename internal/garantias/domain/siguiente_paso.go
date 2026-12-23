package domain

import "github.com/google/uuid"

// Accion names the command the "Siguiente paso" button runs (D5). The screens
// map each code to the endpoint of the same name; they never decide which one
// applies.
type Accion string

// The actions a next step can ask for.
const (
	AccionAgregarArticulo      Accion = "agregar_articulo"
	AccionIniciarProceso       Accion = "iniciar_proceso"
	AccionAvanzarArticulo      Accion = "avanzar_articulo"
	AccionRegistrarDiagnostico Accion = "registrar_diagnostico"
	AccionRegistrarDictamen    Accion = "registrar_dictamen"
	AccionRespuestaCliente     Accion = "respuesta_cliente"
	AccionRegistrarDesenlace   Accion = "registrar_desenlace"
	AccionMarcarListoEntrega   Accion = "marcar_listo_entrega"
	AccionEntregar             Accion = "entregar"
	AccionCerrar               Accion = "cerrar"
)

// String returns the wire form of a.
func (a Accion) String() string { return string(a) }

// SiguientePaso is the one main action the server proposes for a folio or an
// article. ArticuloID names the article when the action is article-scoped;
// EtapaDestino is set for avanzar_articulo (the stage to send).
//
// respuesta_cliente is the decision after a supplier "sin falla": its options
// (listo_entrega by avanzar, cambio físico, no devuelto) are the existing
// commands; the screen offers them under that one button.
type SiguientePaso struct {
	Accion       Accion
	Etiqueta     string
	ArticuloID   *uuid.UUID
	EtapaDestino *Etapa
}

// pasoArticulo is the per-stage table of article next steps. avanzar entries
// carry their destination; the origin-dependent ones (registrado,
// listo_entrega) are resolved in SiguientePasoArticulo.
var pasoArticulo = map[Etapa]struct { //nolint:exhaustive // terminal stages and the origin-dependent ones have no fixed entry
	accion   Accion
	etiqueta string
	destino  Etapa
}{
	EtapaPendienteRecoleccion:   {AccionAvanzarArticulo, "Recolectar", EtapaRecolectado},
	EtapaRecolectado:            {AccionAvanzarArticulo, "Recibir en revisión", EtapaEnRevision},
	EtapaEnRevision:             {AccionRegistrarDiagnostico, "Registrar diagnóstico", ""},
	EtapaOrdenGenerada:          {AccionAvanzarArticulo, "Enviar a proveedor", EtapaEnviadoProveedor},
	EtapaEnviadoProveedor:       {AccionAvanzarArticulo, "Recibir dictamen", EtapaDictamenRecibido},
	EtapaDictamenRecibido:       {AccionRegistrarDictamen, "Registrar dictamen", ""},
	EtapaReparadoProveedor:      {AccionAvanzarArticulo, "Marcar listo para entrega", EtapaListoEntrega},
	EtapaEsperaRespuestaCliente: {AccionRespuestaCliente, "Registrar respuesta del cliente", ""},
	EtapaEnTaller:               {AccionAvanzarArticulo, "Marcar reparado", EtapaReparadoTaller},
	EtapaReparadoTaller:         {AccionAvanzarArticulo, "Marcar listo para entrega", EtapaListoEntrega},
	EtapaStandby:                {AccionRegistrarDesenlace, "Registrar destino", ""},
}

// operacionDeAccion maps an article action to the R4 operation it runs, so the
// proposal is filtered by the same table the command obeys.
func operacionDeAccion(a Accion) operacionArticulo {
	switch a { //nolint:exhaustive // only article-scoped actions reach here
	case AccionRegistrarDiagnostico:
		return opRegistrarDiagnostico
	case AccionRegistrarDictamen:
		return opRegistrarDictamen
	case AccionRegistrarDesenlace:
		return opRegistrarDesenlace
	}
	return opAvanzar
}

// SiguientePasoArticulo returns the next step of one article of g, or false
// when the article has nothing to do (terminal, waiting for delivery, or the
// folio state does not let it move — R4).
func SiguientePasoArticulo(g *Garantia, a *Articulo) (SiguientePaso, bool) {
	var (
		accion   Accion
		etiqueta string
		destino  Etapa
	)
	switch a.etapa { //nolint:exhaustive // the rest come from the table
	case EtapaRegistrado:
		accion, etiqueta, destino = AccionAvanzarArticulo, "Programar recolección", EtapaPendienteRecoleccion
		if g.origen.EsPiso() {
			etiqueta, destino = "Recibir en revisión", EtapaEnRevision
		}
	case EtapaListoEntrega:
		if !g.origen.EsPiso() {
			return SiguientePaso{}, false
		}
		accion, etiqueta, destino = AccionAvanzarArticulo, "Reingresar a inventario", EtapaReingresadoInventario
	default:
		p, ok := pasoArticulo[a.etapa]
		if !ok {
			return SiguientePaso{}, false
		}
		accion, etiqueta, destino = p.accion, p.etiqueta, p.destino
	}
	if !g.admiteOperacion(operacionDeAccion(accion), a.etapa) {
		return SiguientePaso{}, false
	}
	if accion == AccionAvanzarArticulo && g.exigirEtapaSinVenta(destino) != nil {
		return SiguientePaso{}, false
	}
	if accion == AccionAvanzarArticulo && !puedeAvanzar(a.etapa, destino, g.origen) {
		// The same oracle AvanzarArticulo obeys: a proposal the command would
		// refuse is never offered.
		return SiguientePaso{}, false
	}
	id := a.id
	paso := SiguientePaso{Accion: accion, Etiqueta: etiqueta, ArticuloID: &id}
	if destino != "" {
		d := destino
		paso.EtapaDestino = &d
	}
	return paso, true
}

// SiguientePasoFolio returns the one main action of the folio:
//
//   - cliente folio without a sale (venta por vincular), not terminal:
//     vincular_venta, whatever its state.
//   - abierto: agregar_articulo while it has none, then iniciar_proceso.
//   - en_proceso: the next step of the first article (in folio order) that
//     has one; when none has and every article is ready (regla 1),
//     marcar_listo_entrega.
//   - listo_entrega: entregar for a cliente folio; for a piso folio a piso
//     article still to reinstate first, else cerrar (a piso folio is never
//     delivered, it closes straight from listo_entrega).
//   - entregado: cerrar.
//   - cerrado/cancelado: registrar_desenlace for an article left in standby
//     (§3.2), else nothing.
func SiguientePasoFolio(g *Garantia) (SiguientePaso, bool) {
	if g.PorVincular() && !g.estado.IsTerminal() {
		if len(g.articulos) == 0 {
			return SiguientePaso{Accion: AccionAgregarArticulo, Etiqueta: "Agregar artículo"}, true
		}
		return SiguientePaso{Accion: AccionVincularVenta, Etiqueta: "Vincular venta"}, true
	}
	switch g.estado {
	case EstadoFolioAbierto:
		if len(g.articulos) == 0 {
			return SiguientePaso{Accion: AccionAgregarArticulo, Etiqueta: "Agregar artículo"}, true
		}
		return SiguientePaso{Accion: AccionIniciarProceso, Etiqueta: "Iniciar proceso"}, true
	case EstadoFolioEnProceso:
		if p, ok := g.primerPasoDeArticulo(); ok {
			return p, true
		}
		if g.verificarListosParaEntrega() == nil {
			return SiguientePaso{Accion: AccionMarcarListoEntrega, Etiqueta: "Marcar listo para entrega"}, true
		}
		return SiguientePaso{}, false
	case EstadoFolioListoEntrega:
		if !g.origen.EsPiso() {
			return SiguientePaso{Accion: AccionEntregar, Etiqueta: "Entregar"}, true
		}
		if p, ok := g.primerPasoDeArticulo(); ok {
			return p, true
		}
		return SiguientePaso{Accion: AccionCerrar, Etiqueta: "Cerrar garantía"}, true
	case EstadoFolioEntregado:
		return SiguientePaso{Accion: AccionCerrar, Etiqueta: "Cerrar garantía"}, true
	case EstadoFolioCerrado, EstadoFolioCancelado:
		return g.primerPasoDeArticulo()
	}
	return SiguientePaso{}, false
}

func (g *Garantia) primerPasoDeArticulo() (SiguientePaso, bool) {
	for _, a := range g.articulos {
		if p, ok := SiguientePasoArticulo(g, a); ok {
			return p, true
		}
	}
	return SiguientePaso{}, false
}
