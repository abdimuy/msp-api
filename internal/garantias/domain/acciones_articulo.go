package domain

import "slices"

// This file holds the per-article guards of every article command and the
// read model built from them (acciones_disponibles). Each command runs its
// guard; AccionesDisponibles asks the very same guards, so the menu the screen
// shows and the 422 the command returns can never disagree.

// The article actions that are not also folio-level next steps. They are named
// after their endpoint (…/cambio-fisico, …/no-devuelto, …/mover).
const (
	AccionCambioFisico  Accion = "cambio_fisico"
	AccionNoDevuelto    Accion = "no_devuelto"
	AccionMoverArticulo Accion = "mover_articulo"
)

// accionesDeArticulo is the vocabulary of acciones_disponibles, in the order
// AccionesDisponibles lists them: one action per article endpoint.
var accionesDeArticulo = []Accion{
	AccionAvanzarArticulo, AccionRegistrarDiagnostico, AccionRegistrarDictamen,
	AccionCambioFisico, AccionNoDevuelto, AccionRegistrarDesenlace, AccionMoverArticulo,
}

// AccionesDeArticulo returns the vocabulary of acciones_disponibles.
func AccionesDeArticulo() []Accion { return slices.Clone(accionesDeArticulo) }

// AccionDisponible is one command an article accepts in its current state.
// EtapaDestino is set only for avanzar_articulo: one entry per valid stage.
type AccionDisponible struct {
	Accion       Accion
	Etiqueta     string
	EtapaDestino *Etapa
}

// etiquetaAvanzarA is the button label of avanzar_articulo per destination
// stage. It matches the labels of siguiente_paso for the same destination.
var etiquetaAvanzarA = map[Etapa]string{ //nolint:exhaustive // only the stages AvanzarArticulo can reach (R2 reserves the rest)
	EtapaPendienteRecoleccion:  "Programar recolección",
	EtapaRecolectado:           "Recolectar",
	EtapaEnRevision:            "Recibir en revisión",
	EtapaEnviadoProveedor:      "Enviar a proveedor",
	EtapaDictamenRecibido:      "Recibir dictamen",
	EtapaReparadoTaller:        "Marcar reparado",
	EtapaListoEntrega:          "Marcar listo para entrega",
	EtapaReingresadoInventario: "Reingresar a inventario",
}

// EtiquetaAvanzarA returns the label of avanzar_articulo toward hasta; a stage
// without its own label falls back to the stage label.
func EtiquetaAvanzarA(hasta Etapa) string {
	if e, ok := etiquetaAvanzarA[hasta]; ok {
		return e
	}
	return hasta.Etiqueta()
}

// guardaAvanzar is the article rule of AvanzarArticulo (R1 + R2).
func (a *Articulo) guardaAvanzar(hasta Etapa, origen OrigenFolio) error {
	if !puedeAvanzar(a.etapa, hasta, origen) {
		return ErrTransicionEtapaNoPermitida
	}
	return nil
}

// puedeAvanzarArticulo is the whole state rule of AvanzarArticulo(a -> hasta),
// in the order the command applies it: recolectar en domicilio has its own
// composed rule, and every other move is R4 (folioAdmiteOperacion) plus the
// article rule (guardaAvanzar).
func (g *Garantia) puedeAvanzarArticulo(a *Articulo, hasta Etapa) error {
	if err := g.exigirEtapaSinVenta(hasta); err != nil {
		return err
	}
	if g.esRecoleccionEnDomicilio(a, hasta) {
		return g.puedeRecolectarEnDomicilio(a)
	}
	if err := g.exigirOperacion(opAvanzar, a.etapa); err != nil {
		return err
	}
	return a.guardaAvanzar(hasta, g.origen)
}

// guardaDiagnostico is the article rule of RegistrarDiagnostico: the route's
// landing stage must be an edge of the machine from the current stage.
func (a *Articulo) guardaDiagnostico(r RutaReparacion) error {
	if !a.etapa.CanTransitionTo(diagnosticoTarget(r)) {
		return ErrTransicionEtapaNoPermitida
	}
	return nil
}

// guardaDictamen is the article rule of RegistrarDictamen: supplier route only
// (cross-validation #1), only from dictamen_recibido, and onto an edge of the
// machine.
func (a *Articulo) guardaDictamen(d Dictamen) error {
	if a.ruta == nil || !a.ruta.EsProveedor() {
		return ErrArticuloDictamenSoloProveedor
	}
	if a.etapa != EtapaDictamenRecibido {
		return ErrTransicionEtapaNoPermitida
	}
	if !a.etapa.CanTransitionTo(dictamenTarget(d)) {
		return ErrTransicionEtapaNoPermitida
	}
	return nil
}

// guardaCambioFisico is the article rule of AutorizarCambioFisico: a swap path
// must exist from the current stage.
func (a *Articulo) guardaCambioFisico() error {
	_, err := a.swapPath()
	return err
}

// guardaNoDevuelto is the article rule of MarcarNoDevuelto (R8).
func (a *Articulo) guardaNoDevuelto() error {
	if a.etapa != EtapaEsperaRespuestaCliente {
		return ErrTransicionEtapaNoPermitida
	}
	return nil
}

// guardaDesenlace is the article rule of RegistrarDesenlace once the outcome
// resolved its terminal stage.
func (a *Articulo) guardaDesenlace(hasta Etapa) error {
	if !a.etapa.CanTransitionTo(hasta) {
		return ErrTransicionEtapaNoPermitida
	}
	return nil
}

// guardaMover is the article rule of MoverArticulo (R3): not terminal, a
// location a manual move may set, and an actual move.
func (a *Articulo) guardaMover(hasta Ubicacion) error {
	if a.etapa.EsTerminal() {
		return ErrArticuloTerminalNoSeMueve
	}
	if !ubicacionManualPermitida(hasta) {
		return ErrUbicacionManualNoPermitida
	}
	if hasta == a.ubicacion {
		return ErrUbicacionSinCambio
	}
	return nil
}

// algunoAdmite reports whether guarda accepts at least one of valores.
func algunoAdmite[T any](valores []T, guarda func(T) error) bool {
	for _, v := range valores {
		if guarda(v) == nil {
			return true
		}
	}
	return false
}

// desenlaceAdmitido composes the two halves RegistrarDesenlace runs: the
// outcome must resolve to a terminal stage and the article must reach it.
func (a *Articulo) desenlaceAdmitido(d Desenlace) error {
	hasta, err := desenlaceTarget(d)
	if err != nil {
		return err
	}
	return a.guardaDesenlace(hasta)
}

// AccionesDisponibles lists the article commands a accepts inside g right now,
// by asking the same rules the commands obey: the R4 table
// (folioAdmiteOperacion) and each command's article guard. A parametric
// command (diagnóstico, dictamen, desenlace, mover) is listed when at least one
// of its values would be accepted. Folio-level actions (entregar, cerrar, …)
// never appear here. The result is never nil, so the wire shape is [].
//
// It only covers state rules: the decider role and the request body are
// checked by the command as before.
func AccionesDisponibles(g *Garantia, a *Articulo) []AccionDisponible {
	out := make([]AccionDisponible, 0, 4)
	for _, hasta := range etapasOrdenadas {
		if g.puedeAvanzarArticulo(a, hasta) == nil {
			d := hasta
			out = append(out, AccionDisponible{Accion: AccionAvanzarArticulo, Etiqueta: EtiquetaAvanzarA(hasta), EtapaDestino: &d})
		}
	}
	porComando := []struct {
		op       operacionArticulo
		accion   Accion
		etiqueta string
		guarda   func() bool
	}{
		{opRegistrarDiagnostico, AccionRegistrarDiagnostico, "Registrar diagnóstico", func() bool {
			return algunoAdmite(rutasReparacionOrdenadas, a.guardaDiagnostico)
		}},
		{opRegistrarDictamen, AccionRegistrarDictamen, "Registrar dictamen", func() bool {
			return algunoAdmite(dictamenesOrdenados, a.guardaDictamen)
		}},
		{opAutorizarCambioFisico, AccionCambioFisico, "Autorizar cambio físico", func() bool {
			return a.guardaCambioFisico() == nil
		}},
		{opMarcarNoDevuelto, AccionNoDevuelto, "Marcar no devuelto", func() bool {
			return a.guardaNoDevuelto() == nil
		}},
		{opRegistrarDesenlace, AccionRegistrarDesenlace, "Registrar destino", func() bool {
			return algunoAdmite(desenlacesOrdenados, a.desenlaceAdmitido)
		}},
		{opMoverArticulo, AccionMoverArticulo, "Mover de ubicación", func() bool {
			return algunoAdmite(ubicacionesOrdenadas, a.guardaMover)
		}},
	}
	for _, c := range porComando {
		if g.admiteOperacion(c.op, a.etapa) && c.guarda() {
			out = append(out, AccionDisponible{Accion: c.accion, Etiqueta: c.etiqueta})
		}
	}
	return out
}
