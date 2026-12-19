package domain

import "slices"

// This file holds the folio-level guards of every folio command and the read
// model built from them (the folio's acciones_disponibles). Each command runs
// its puedeX guard first; AccionesDisponiblesFolio asks the very same guards,
// so the buttons the screen paints and the 422 the command returns can never
// disagree. siguiente_paso is a different thing: the one action the server
// suggests, not every action it allows.

// AccionCancelar names POST /garantias/{id}/cancelar. It is never a next step,
// only an available action.
const AccionCancelar Accion = "cancelar"

// accionesDeFolio is the vocabulary of the folio's acciones_disponibles, in
// the order AccionesDisponiblesFolio lists them: one action per folio
// endpoint that changes the folio's state or its article list.
var accionesDeFolio = []Accion{
	AccionAgregarArticulo, AccionIniciarProceso, AccionMarcarListoEntrega,
	AccionEntregar, AccionCerrar, AccionCancelar,
}

// AccionesDeFolio returns the vocabulary of the folio's acciones_disponibles.
func AccionesDeFolio() []Accion { return slices.Clone(accionesDeFolio) }

// puedeAgregarArticulo is the state rule of AgregarArticulo (R4): only abierto
// and en_proceso folios take new articles.
func (g *Garantia) puedeAgregarArticulo() error {
	if !folioAdmiteOperacion(g.estado, opAgregarArticulo, "") {
		return ErrFolioNoAdmiteArticulos
	}
	return nil
}

// puedeIniciarProceso is the state rule of IniciarProceso: abierto, with at
// least one article.
func (g *Garantia) puedeIniciarProceso() error {
	if !g.estado.CanTransitionTo(EstadoFolioEnProceso) {
		return ErrTransicionEstadoNoPermitida
	}
	if len(g.articulos) == 0 {
		return ErrGarantiaSinArticulos
	}
	return nil
}

// puedeMarcarListoEntrega is the state rule of MarcarListoEntrega: en_proceso
// and every article ready (regla 1; standby counts as ready).
func (g *Garantia) puedeMarcarListoEntrega() error {
	if !g.estado.CanTransitionTo(EstadoFolioListoEntrega) {
		return ErrTransicionEstadoNoPermitida
	}
	return g.verificarListosParaEntrega()
}

// puedeEntregar is the state rule of Entregar: listo_entrega and regla 1 still
// holding (the defence against a hydrated inconsistent floor folio).
func (g *Garantia) puedeEntregar() error {
	if !g.estado.CanTransitionTo(EstadoFolioEntregado) {
		return ErrTransicionEstadoNoPermitida
	}
	return g.verificarListosParaEntrega()
}

// puedeCerrar is the state rule of Cerrar: only an entregado folio closes. The
// deviation justification is part of the request, not of the state.
func (g *Garantia) puedeCerrar() error {
	if !g.estado.CanTransitionTo(EstadoFolioCerrado) {
		return ErrTransicionEstadoNoPermitida
	}
	return nil
}

// puedeCancelar is the state rule of Cancelar: abierto or en_proceso, and no
// article at the supplier or in transit (R5). The reason is part of the
// request, not of the state.
func (g *Garantia) puedeCancelar() error {
	if !g.estado.CanTransitionTo(EstadoFolioCancelado) {
		return ErrTransicionEstadoNoPermitida
	}
	for _, a := range g.articulos {
		if ubicacionFueraDelTaller(a.ubicacion) {
			return ErrFolioConArticuloFuera
		}
	}
	return nil
}

// AccionesDisponiblesFolio lists the folio commands g accepts right now, by
// asking the guard each command runs before anything else. Like the article
// list it only covers state rules: permissions and the request body (motivo,
// justificación, GPS) are checked by the command as before. The result is
// never nil, so the wire shape is [].
func AccionesDisponiblesFolio(g *Garantia) []AccionDisponible {
	porComando := []struct {
		accion   Accion
		etiqueta string
		guarda   func() error
	}{
		{AccionAgregarArticulo, "Agregar artículo", g.puedeAgregarArticulo},
		{AccionIniciarProceso, "Iniciar proceso", g.puedeIniciarProceso},
		{AccionMarcarListoEntrega, "Marcar listo para entrega", g.puedeMarcarListoEntrega},
		{AccionEntregar, "Entregar", g.puedeEntregar},
		{AccionCerrar, "Cerrar garantía", g.puedeCerrar},
		{AccionCancelar, "Cancelar garantía", g.puedeCancelar},
	}
	out := make([]AccionDisponible, 0, 2)
	for _, c := range porComando {
		if c.guarda() == nil {
			out = append(out, AccionDisponible{Accion: c.accion, Etiqueta: c.etiqueta})
		}
	}
	return out
}
