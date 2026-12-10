package domain

import (
	"time"

	"github.com/google/uuid"
)

// TipoRuta is the kind of path an article is on, as the "Ruta del artículo"
// of the detail draws it: only the steps of its own route.
type TipoRuta string

// The route kinds.
const (
	// TipoRutaAntesDiagnostico: no repair route yet; what follows is drawn as
	// "Según el diagnóstico".
	TipoRutaAntesDiagnostico TipoRuta = "antes_del_diagnostico"
	TipoRutaProveedor        TipoRuta = "proveedor"
	TipoRutaTaller           TipoRuta = "taller"
	// TipoRutaSinFalla: supplier route whose verdict was sin_falla.
	TipoRutaSinFalla TipoRuta = "sin_falla"
	// TipoRutaCambioFisico: the original of a physical swap, or its
	// replacement.
	TipoRutaCambioFisico TipoRuta = "cambio_fisico"
	// TipoRutaReingreso: a piso article reinstated without a repair route.
	TipoRutaReingreso TipoRuta = "reingreso"
)

// Etiqueta returns the Spanish label of the route kind.
func (t TipoRuta) Etiqueta() string {
	switch t {
	case TipoRutaAntesDiagnostico:
		return "Según el diagnóstico"
	case TipoRutaProveedor:
		return "Proveedor"
	case TipoRutaTaller:
		return "Taller"
	case TipoRutaSinFalla:
		return "Sin falla"
	case TipoRutaCambioFisico:
		return "Cambio físico"
	case TipoRutaReingreso:
		return "Reingreso a inventario"
	}
	return string(t)
}

// String returns the wire form of t.
func (t TipoRuta) String() string { return string(t) }

// EstadoPaso says where a step of a route stands.
type EstadoPaso string

// The step states.
const (
	EstadoPasoHecho     EstadoPaso = "hecho"
	EstadoPasoActual    EstadoPaso = "actual"
	EstadoPasoPendiente EstadoPaso = "pendiente"
)

// Codes of the steps that are not a stage: placeholders for what the route
// will be once a decision is taken.
const (
	PasoSegunDiagnostico = "segun_diagnostico"
	PasoSegunDestino     = "segun_destino"
)

// PasoRuta is one step of a route or of the folio bitácora. Codigo is a stage
// code (or one of the Paso* placeholders, or a folio event type for the
// bitácora); Fecha is when it was reached, nil while pending.
type PasoRuta struct {
	Codigo   string
	Etiqueta string
	Fecha    *time.Time
	Estado   EstadoPaso
}

// RutaArticulo is the route of one article: its kind and its steps, the
// reached ones with their dates (from the recorded events) and the planned
// remainder as pending.
type RutaArticulo struct {
	ArticuloID uuid.UUID
	Tipo       TipoRuta
	Pasos      []PasoRuta
}

// CalcularRutaArticulo derives the route of a from the folio and its timeline.
// Nothing is stored: the reached steps are the stage events of the article in
// timeline order (eventos must come ordered as EventoRepo returns them), and
// the pending ones are the plan from the current stage on.
func CalcularRutaArticulo(g *Garantia, a *Articulo, eventos []*Evento) RutaArticulo {
	return RutaArticulo{
		ArticuloID: a.id,
		Tipo:       tipoRutaDe(g, a),
		Pasos:      pasosDeArticulo(g, a, eventos),
	}
}

func tipoRutaDe(g *Garantia, a *Articulo) TipoRuta {
	if a.rol == RolArticuloReemplazo || a.etapa == EtapaCambioAutorizado || g.tieneReemplazoDe(a.id) {
		return TipoRutaCambioFisico
	}
	if a.ruta == nil {
		if a.etapa == EtapaReingresadoInventario {
			return TipoRutaReingreso
		}
		return TipoRutaAntesDiagnostico
	}
	if a.ruta.EsTaller() {
		return TipoRutaTaller
	}
	if a.dictamen != nil && a.dictamen.EsSinFalla() {
		return TipoRutaSinFalla
	}
	return TipoRutaProveedor
}

func (g *Garantia) tieneReemplazoDe(id uuid.UUID) bool {
	for _, otro := range g.articulos {
		if otro.reemplazaA != nil && *otro.reemplazaA == id {
			return true
		}
	}
	return false
}

func pasoDeEtapa(e Etapa, fecha *time.Time, estado EstadoPaso) PasoRuta {
	return PasoRuta{Codigo: e.String(), Etiqueta: e.Etiqueta(), Fecha: fecha, Estado: estado}
}

// pasosDeArticulo builds the reached steps and appends the plan.
func pasosDeArticulo(g *Garantia, a *Articulo, eventos []*Evento) []PasoRuta {
	inicio := EtapaRegistrado
	if a.rol == RolArticuloReemplazo {
		inicio = EtapaListoEntrega
	}
	creado := a.CreatedAt()
	pasos := []PasoRuta{pasoDeEtapa(inicio, &creado, EstadoPasoHecho)}
	ultima := inicio
	for _, e := range eventos {
		if e.articuloRef == nil || *e.articuloRef != a.id || e.etapaHasta == nil {
			continue
		}
		if *e.etapaHasta == ultima {
			continue
		}
		fecha := e.deviceCreatedAt
		pasos = append(pasos, pasoDeEtapa(*e.etapaHasta, &fecha, EstadoPasoHecho))
		ultima = *e.etapaHasta
	}
	if ultima != a.etapa {
		// A timeline without every stage event (rows from before an event
		// existed): the stored stage is the truth, its date is the row's.
		fecha := a.UpdatedAt()
		pasos = append(pasos, pasoDeEtapa(a.etapa, &fecha, EstadoPasoHecho))
	}
	if !a.etapa.EsTerminal() {
		pasos[len(pasos)-1].Estado = EstadoPasoActual
	}
	return append(pasos, planDesde(a.etapa, g.origen, a.ruta, a.dictamen)...)
}

// sucesorFijo is the planned next stage of the stages whose continuation does
// not depend on the origin or on a decision.
var sucesorFijo = map[Etapa]Etapa{ //nolint:exhaustive // the rest depend on origin, route or verdict, or end the plan
	EtapaPendienteRecoleccion:   EtapaRecolectado,
	EtapaRecolectado:            EtapaEnRevision,
	EtapaOrdenGenerada:          EtapaEnviadoProveedor,
	EtapaEnviadoProveedor:       EtapaDictamenRecibido,
	EtapaEnTaller:               EtapaReparadoTaller,
	EtapaReparadoProveedor:      EtapaListoEntrega,
	EtapaReparadoTaller:         EtapaListoEntrega,
	EtapaEsperaRespuestaCliente: EtapaListoEntrega,
	EtapaCambioAutorizado:       EtapaStandby,
}

// sucesorPlaneado returns the planned next stage of actual, or "" when the
// plan cannot name one: a terminal stage, standby (its destination is a
// decision) or en_revision before the diagnosis.
func sucesorPlaneado(actual Etapa, origen OrigenFolio, ruta *RutaReparacion, dictamen *Dictamen) Etapa {
	if s, ok := sucesorFijo[actual]; ok {
		return s
	}
	switch actual { //nolint:exhaustive // the fixed ones are in sucesorFijo; the rest end the plan
	case EtapaRegistrado:
		if origen.EsPiso() {
			return EtapaEnRevision
		}
		return EtapaPendienteRecoleccion
	case EtapaEnRevision:
		if ruta == nil {
			return ""
		}
		return diagnosticoTarget(*ruta)
	case EtapaDictamenRecibido:
		if dictamen == nil {
			return EtapaReparadoProveedor
		}
		return dictamenTarget(*dictamen)
	case EtapaListoEntrega:
		if origen.EsPiso() {
			return EtapaReingresadoInventario
		}
		return EtapaEntregado
	}
	return ""
}

// planDesde returns the pending steps after etapa, following the route the
// article is on. Before a decision exists the plan shows a placeholder
// ("Según el diagnóstico", "Según el destino") instead of guessing a branch.
func planDesde(etapa Etapa, origen OrigenFolio, ruta *RutaReparacion, dictamen *Dictamen) []PasoRuta {
	var plan []PasoRuta
	actual := etapa
	for range etapasOrdenadas {
		siguiente := sucesorPlaneado(actual, origen, ruta, dictamen)
		if siguiente == "" {
			break
		}
		plan = append(plan, pasoDeEtapa(siguiente, nil, EstadoPasoPendiente))
		actual = siguiente
	}
	switch {
	case actual == EtapaStandby:
		plan = append(plan, PasoRuta{Codigo: PasoSegunDestino, Etiqueta: "Según el destino", Estado: EstadoPasoPendiente})
	case actual == EtapaEnRevision && ruta == nil:
		plan = append(plan, PasoRuta{Codigo: PasoSegunDiagnostico, Etiqueta: "Según el diagnóstico", Estado: EstadoPasoPendiente})
		if origen.EsPiso() {
			plan = append(plan, pasoDeEtapa(EtapaReingresadoInventario, nil, EstadoPasoPendiente))
		} else {
			plan = append(plan, pasoDeEtapa(EtapaListoEntrega, nil, EstadoPasoPendiente),
				pasoDeEtapa(EtapaEntregado, nil, EstadoPasoPendiente))
		}
	}
	return plan
}
