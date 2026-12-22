package domain

import (
	"time"

	"github.com/google/uuid"
)

// Seguimiento is the read model every screen needs to place a folio without
// rebuilding the rules: its phase on the five-step ring, how long it has been
// there and whether it is stopped, the next step, its view in the bandeja,
// its group and simple step in the app, and the dated milestones of the
// bitácora. It is derived on each read from the folio and its timeline; none
// of it is stored (CLAUDE.md regla 1).
type Seguimiento struct {
	// Fase is the position on the ring (1 abierto … 5 cerrado); 0 when
	// cancelado, which has no position.
	Fase int
	// EnFaseDesde is when the folio entered its current state: the device
	// time of the event that moved it there (folio_abierto, folio_en_proceso,
	// …), or the folio creation when that event is missing.
	EnFaseDesde time.Time
	DiasEnFase  int
	// UmbralDias is the threshold of the current state, 0 when it has none.
	UmbralDias int
	// Detenido is DiasEnFase >= UmbralDias for a state with a threshold.
	Detenido bool
	// UltimoMovimiento is the date of the last reached milestone, and
	// DiasSinMovimiento the whole days since then (the "· N d" of the
	// bitácora).
	UltimoMovimiento  time.Time
	DiasSinMovimiento int
	SiguientePaso     *SiguientePaso
	Vista             *Vista
	GrupoApp          GrupoApp
	PasoApp           *PasoApp
	// ArticuloPrincipal is the first original article: the one the bandeja
	// shows in its Artículo column and whose route the bitácora follows.
	ArticuloPrincipal *Articulo
	Hitos             []PasoRuta
}

// eventoDeEstado is the event that moves a folio into each state.
var eventoDeEstado = map[EstadoFolio]TipoEvento{
	EstadoFolioAbierto:      TipoEventoFolioAbierto,
	EstadoFolioEnProceso:    TipoEventoFolioEnProceso,
	EstadoFolioListoEntrega: TipoEventoFolioListoEntrega,
	EstadoFolioEntregado:    TipoEventoFolioEntregado,
	EstadoFolioCerrado:      TipoEventoFolioCerrado,
	EstadoFolioCancelado:    TipoEventoFolioCancelado,
}

// CalcularSeguimiento derives the Seguimiento of g at ahora. eventos is the
// folio timeline as EventoRepo returns it (ordered); events of other folios
// are ignored.
func CalcularSeguimiento(g *Garantia, eventos []*Evento, ahora time.Time) Seguimiento {
	propios := make([]*Evento, 0, len(eventos))
	for _, e := range eventos {
		if e.garantiaID == g.id {
			propios = append(propios, e)
		}
	}
	etapas := make([]Etapa, 0, len(g.articulos))
	for _, a := range g.articulos {
		etapas = append(etapas, a.etapa)
	}

	s := Seguimiento{
		EnFaseDesde: inicioDeFase(g, propios),
		GrupoApp:    GrupoAppDeFolio(g.estado, g.origen, etapas),
	}
	s.Fase, _ = NumeroFase(g.estado)
	s.DiasEnFase = DiasCompletos(s.EnFaseDesde, ahora)
	if umbral, ok := UmbralDetenidoDias(g.estado); ok {
		s.UmbralDias = umbral
		s.Detenido = s.DiasEnFase >= umbral
	}
	if p, ok := SiguientePasoFolio(g); ok {
		s.SiguientePaso = &p
	}
	if v, ok := VistaDeFolio(g.estado, g.origen, etapas); ok {
		s.Vista = &v
	}
	if p, ok := PasoAppDeFolio(g.estado, g.origen, etapas); ok {
		s.PasoApp = &p
	}
	s.ArticuloPrincipal = g.articuloPrincipal()
	s.Hitos = hitosDeFolio(g, s.ArticuloPrincipal, propios)
	s.UltimoMovimiento = g.CreatedAt()
	for _, h := range s.Hitos {
		if h.Fecha != nil && h.Fecha.After(s.UltimoMovimiento) {
			s.UltimoMovimiento = *h.Fecha
		}
	}
	s.DiasSinMovimiento = DiasCompletos(s.UltimoMovimiento, ahora)
	return s
}

func inicioDeFase(g *Garantia, eventos []*Evento) time.Time {
	tipo := eventoDeEstado[g.estado]
	inicio := g.CreatedAt()
	for _, e := range eventos {
		if e.tipo == tipo {
			inicio = e.deviceCreatedAt
		}
	}
	return inicio
}

func (g *Garantia) articuloPrincipal() *Articulo {
	for _, a := range g.articulos {
		if a.rol == RolArticuloOriginal {
			return a
		}
	}
	return nil
}

func (g *Garantia) reemplazoDe(id uuid.UUID) *Articulo {
	for _, a := range g.articulos {
		if a.reemplazaA != nil && *a.reemplazaA == id {
			return a
		}
	}
	return nil
}

func fechaDeEvento(eventos []*Evento, tipo TipoEvento) *time.Time {
	var fecha *time.Time
	for _, e := range eventos {
		if e.tipo == tipo {
			t := e.deviceCreatedAt
			fecha = &t
		}
	}
	return fecha
}

// hitosDeFolio builds the bitácora the desktop opens over the Fase column:
// "Folio abierto", then the route of the main article without its first
// internal steps (registrado, pendiente_recoleccion), then the folio tail
// (Cerrado, or Cancelado; a piso folio in listo_entrega already shows Cerrado
// as its next milestone, since it closes straight from there). For a physical
// swap the original's steps stop at cambio_autorizado and the replacement's
// follow, labelled as such. A cancelled folio keeps only what was reached.
func hitosDeFolio(g *Garantia, principal *Articulo, eventos []*Evento) []PasoRuta {
	abierto := fechaDeEvento(eventos, TipoEventoFolioAbierto)
	if abierto == nil {
		c := g.CreatedAt()
		abierto = &c
	}
	hitos := []PasoRuta{{
		Codigo: TipoEventoFolioAbierto.String(), Etiqueta: "Folio abierto", Fecha: abierto, Estado: EstadoPasoHecho,
	}}
	if principal != nil {
		hitos = append(hitos, pasosDeHito(g, principal, eventos)...)
	}
	switch g.estado {
	case EstadoFolioCancelado:
		alcanzados := hitos[:0]
		for _, h := range hitos {
			if h.Fecha != nil {
				h.Estado = EstadoPasoHecho
				alcanzados = append(alcanzados, h)
			}
		}
		return append(alcanzados, PasoRuta{
			Codigo: TipoEventoFolioCancelado.String(), Etiqueta: "Cancelado",
			Fecha: fechaDeEvento(eventos, TipoEventoFolioCancelado), Estado: EstadoPasoHecho,
		})
	case EstadoFolioListoEntrega:
		// A piso folio closes straight from here, so its next milestone is
		// Cerrado, as for a delivered cliente folio.
		if !g.origen.EsPiso() {
			return hitos
		}
		return append(hitos, hitoCierrePendiente(hitos))
	case EstadoFolioEntregado, EstadoFolioCerrado:
		if g.estado == EstadoFolioCerrado {
			return append(hitos, PasoRuta{
				Codigo: TipoEventoFolioCerrado.String(), Etiqueta: "Cerrado",
				Fecha: fechaDeEvento(eventos, TipoEventoFolioCerrado), Estado: EstadoPasoHecho,
			})
		}
		return append(hitos, hitoCierrePendiente(hitos))
	case EstadoFolioAbierto, EstadoFolioEnProceso:
	}
	return hitos
}

// hitoCierrePendiente is the Cerrado milestone of a folio that can close next:
// actual when the milestone before it is done, pendiente otherwise.
func hitoCierrePendiente(hitos []PasoRuta) PasoRuta {
	cierre := PasoRuta{Codigo: TipoEventoFolioCerrado.String(), Etiqueta: "Cerrado", Estado: EstadoPasoPendiente}
	if n := len(hitos); n > 0 && hitos[n-1].Estado == EstadoPasoHecho {
		cierre.Estado = EstadoPasoActual
	}
	return cierre
}

func pasosDeHito(g *Garantia, a *Articulo, eventos []*Evento) []PasoRuta {
	pasos := pasosDeArticulo(g, a, eventos)
	reemplazo := g.reemplazoDe(a.id)
	var out []PasoRuta
	for _, p := range pasos {
		if p.Codigo == EtapaRegistrado.String() || p.Codigo == EtapaPendienteRecoleccion.String() {
			continue
		}
		if reemplazo != nil && (p.Codigo == EtapaStandby.String() || p.Codigo == PasoSegunDestino ||
			p.Codigo == EtapaSegundaMano.String() || p.Codigo == EtapaDesarmado.String() || p.Codigo == EtapaMerma.String()) {
			continue
		}
		if reemplazo != nil && p.Estado == EstadoPasoActual {
			p.Estado = EstadoPasoHecho
		}
		out = append(out, p)
	}
	if reemplazo == nil {
		return out
	}
	for _, p := range pasosDeArticulo(g, reemplazo, eventos) {
		if p.Codigo == EtapaListoEntrega.String() {
			p.Etiqueta = "Reemplazo listo para entrega"
		}
		out = append(out, p)
	}
	return out
}
