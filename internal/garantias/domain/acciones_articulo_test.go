package domain_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// comandoArticulo is one article command of the vocabulary, run against a
// fresh folio for each value it takes. valores returns every value the test
// tries; aceptables the subset that must succeed when the action is listed.
type comandoArticulo struct {
	accion     domain.Accion
	valores    func(a *domain.Articulo) []string
	aceptables func(a *domain.Articulo) []string
	llamar     func(g *domain.Garantia, a *domain.Articulo, valor string) error
}

func cadenas[T ~string](vs []T) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, string(v))
	}
	return out
}

func todos[T ~string](vs []T) func(*domain.Articulo) []string {
	return func(*domain.Articulo) []string { return cadenas(vs) }
}

var sinValor = func(*domain.Articulo) []string { return []string{""} }

// comandosArticulo is every article command the router exposes under
// /garantias/{id}/articulos/{aid}/… except avanzar, which the test drives per
// destination stage.
func comandosArticulo() []comandoArticulo {
	registrables := make([]domain.Desenlace, 0, 3)
	for _, d := range domain.Desenlaces() {
		if d.EsRegistrableDesdeStandby() {
			registrables = append(registrables, d)
		}
	}
	return []comandoArticulo{
		{
			accion: domain.AccionRegistrarDiagnostico, valores: todos(domain.RutasReparacion()), aceptables: todos(domain.RutasReparacion()),
			llamar: func(g *domain.Garantia, a *domain.Articulo, v string) error {
				return g.RegistrarDiagnostico(a.ID(), domain.RutaReparacion(v), actorDecisor("juan"), fixed)
			},
		},
		{
			accion: domain.AccionRegistrarDictamen, valores: todos(domain.Dictamenes()), aceptables: todos(domain.Dictamenes()),
			llamar: func(g *domain.Garantia, a *domain.Articulo, v string) error {
				return g.RegistrarDictamen(a.ID(), domain.Dictamen(v), actorDecisor("juan"), fixed)
			},
		},
		{
			accion: domain.AccionCambioFisico, valores: sinValor, aceptables: sinValor,
			llamar: func(g *domain.Garantia, a *domain.Articulo, _ string) error {
				return g.AutorizarCambioFisico(a.ID(), actorDecisor("juan"), fixed)
			},
		},
		{
			accion: domain.AccionNoDevuelto, valores: sinValor, aceptables: sinValor,
			llamar: func(g *domain.Garantia, a *domain.Articulo, _ string) error {
				return g.MarcarNoDevuelto(a.ID(), actorDecisor("juan"), fixed)
			},
		},
		{
			accion: domain.AccionRegistrarDesenlace, valores: todos(domain.Desenlaces()), aceptables: todos(registrables),
			llamar: func(g *domain.Garantia, a *domain.Articulo, v string) error {
				return g.RegistrarDesenlace(a.ID(), domain.Desenlace(v), actorDecisor("juan"), fixed)
			},
		},
		{
			accion: domain.AccionMoverArticulo, valores: todos(domain.Ubicaciones()),
			aceptables: func(a *domain.Articulo) []string {
				// Only the working locations a manual move may set, minus where
				// the article already is.
				manuales := []domain.Ubicacion{
					domain.UbicacionEnTransito, domain.UbicacionAlmacenRevision, domain.UbicacionTaller,
					domain.UbicacionProveedor, domain.UbicacionAlmacenSegundaMano,
				}
				out := make([]string, 0, len(manuales))
				for _, u := range manuales {
					if u != a.Ubicacion() {
						out = append(out, string(u))
					}
				}
				return out
			},
			llamar: func(g *domain.Garantia, a *domain.Articulo, v string) error {
				return g.MoverArticulo(a.ID(), domain.Ubicacion(v), actor("juan"), fixed)
			},
		},
	}
}

// accionesFolio are the folio-level actions that must never appear per article.
var accionesFolio = []domain.Accion{
	domain.AccionAgregarArticulo, domain.AccionIniciarProceso, domain.AccionRespuestaCliente,
	domain.AccionMarcarListoEntrega, domain.AccionEntregar, domain.AccionCerrar, domain.AccionCancelar,
}

// TestAccionesDisponibles_CoincidenConLosComandos is the property behind
// acciones_disponibles: for every folio state × origin × article stage × role ×
// repair route × location (a superset of the reachable combinations), each
// listed action is accepted by its command for every value it offers, and
// each action of the vocabulary that is not listed is rejected by its command
// for every value. Every command runs on a fresh folio, with a decider role
// and a valid idempotency key, so a rejection can only come from a state rule.
func TestAccionesDisponibles_CoincidenConLosComandos(t *testing.T) {
	t.Parallel()
	estados := []domain.EstadoFolio{
		domain.EstadoFolioAbierto, domain.EstadoFolioEnProceso, domain.EstadoFolioListoEntrega,
		domain.EstadoFolioEntregado, domain.EstadoFolioCerrado, domain.EstadoFolioCancelado,
	}
	proveedor, taller := domain.RutaReparacionProveedor, domain.RutaReparacionTaller
	rutas := []*domain.RutaReparacion{nil, &proveedor, &taller}
	roles := []domain.RolArticulo{domain.RolArticuloOriginal, domain.RolArticuloReemplazo}

	for _, estado := range estados {
		for _, origen := range []domain.OrigenFolio{domain.OrigenFolioCliente, domain.OrigenFolioPiso} {
			t.Run(estado.String()+"_"+origen.String(), func(t *testing.T) {
				t.Parallel()
				combos, recoleccionesEnDomicilio := 0, 0
				for _, etapa := range domain.Etapas() {
					for _, rol := range roles {
						for _, ruta := range rutas {
							for _, ubicacion := range domain.Ubicaciones() {
								p := hidratarParams{origen: origen, estado: estado, etapa: etapa, rol: rol, ruta: ruta, ubicacion: ubicacion}
								destinos := verificarCombinacion(t, p)
								if etapa == domain.EtapaRegistrado && destinos[domain.EtapaRecolectado] {
									recoleccionesEnDomicilio++
								}
								combos++
							}
						}
					}
				}
				if combos == 0 {
					t.Fatal("control positivo: no se generó ninguna combinación")
				}
				// Recolectar en domicilio (registrado -> recolectado in one
				// command) exists only for cliente folios, abierto or
				// en_proceso. Without this count the property would also pass
				// if neither the list nor the command offered it.
				quiere := origen == domain.OrigenFolioCliente &&
					(estado == domain.EstadoFolioAbierto || estado == domain.EstadoFolioEnProceso)
				if quiere && recoleccionesEnDomicilio == 0 {
					t.Error("control positivo: registrado -> recolectado nunca se listó")
				}
				if !quiere && recoleccionesEnDomicilio != 0 {
					t.Errorf("registrado -> recolectado listado %d veces fuera de cliente abierto/en_proceso", recoleccionesEnDomicilio)
				}
			})
		}
	}
}

// verificarCombinacion checks one combination and returns the avanzar
// destinations it listed.
func verificarCombinacion(t *testing.T, p hidratarParams) map[domain.Etapa]bool {
	t.Helper()
	nombre := fmt.Sprintf("%s/%s/%s/%s/ruta=%v/%s", p.estado, p.origen, p.etapa, p.rol, rutaTexto(p.ruta), p.ubicacion)
	g, a := hidratarFolio(t, p)
	acciones := domain.AccionesDisponibles(g, a)
	if acciones == nil {
		t.Fatalf("%s: AccionesDisponibles devolvió nil, want []", nombre)
	}

	listadas := map[domain.Accion]bool{}
	destinos := map[domain.Etapa]bool{}
	for _, ad := range acciones {
		if slices.Contains(accionesFolio, ad.Accion) {
			t.Errorf("%s: acción de folio %q listada en el artículo", nombre, ad.Accion)
		}
		if !slices.Contains(domain.AccionesDeArticulo(), ad.Accion) {
			t.Errorf("%s: %q fuera del vocabulario", nombre, ad.Accion)
		}
		if ad.Etiqueta == "" {
			t.Errorf("%s: %q sin etiqueta", nombre, ad.Accion)
		}
		if ad.Accion == domain.AccionAvanzarArticulo {
			if ad.EtapaDestino == nil {
				t.Errorf("%s: avanzar_articulo sin etapa_destino", nombre)
				continue
			}
			if destinos[*ad.EtapaDestino] {
				t.Errorf("%s: destino %q repetido", nombre, *ad.EtapaDestino)
			}
			destinos[*ad.EtapaDestino] = true
			continue
		}
		if ad.EtapaDestino != nil {
			t.Errorf("%s: %q trae etapa_destino", nombre, ad.Accion)
		}
		if listadas[ad.Accion] {
			t.Errorf("%s: %q repetida", nombre, ad.Accion)
		}
		listadas[ad.Accion] = true
	}

	for _, hasta := range domain.Etapas() {
		g, a := hidratarFolio(t, p)
		err := g.AvanzarArticulo(a.ID(), hasta, actorDecisor("juan"), fixed)
		switch {
		case destinos[hasta] && err != nil:
			t.Errorf("%s: avanzar a %q listado pero el comando lo rechaza: %v", nombre, hasta, err)
		case !destinos[hasta] && err == nil:
			t.Errorf("%s: avanzar a %q no listado pero el comando lo acepta", nombre, hasta)
		}
	}

	for _, c := range comandosArticulo() {
		if listadas[c.accion] {
			for _, v := range c.aceptables(a) {
				g, a := hidratarFolio(t, p)
				if err := c.llamar(g, a, v); err != nil {
					t.Errorf("%s: %q(%q) listada pero el comando la rechaza: %v", nombre, c.accion, v, err)
				}
			}
			continue
		}
		for _, v := range c.valores(a) {
			g, a := hidratarFolio(t, p)
			if err := c.llamar(g, a, v); err == nil {
				t.Errorf("%s: %q(%q) no listada pero el comando la acepta", nombre, c.accion, v)
			}
		}
	}
	return destinos
}

func rutaTexto(r *domain.RutaReparacion) string {
	if r == nil {
		return "nil"
	}
	return r.String()
}

// TestAccionesDisponibles_CasoDelEscritorio pins the case the desktop hit: a
// cerrado folio whose article is entregado offers nothing (it used to show
// diagnóstico, dictamen, cambio físico and destino, and each answered 422).
func TestAccionesDisponibles_CasoDelEscritorio(t *testing.T) {
	t.Parallel()
	g, a := hidratarFolio(t, hidratarParams{
		origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioCerrado,
		etapa: domain.EtapaEntregado, ubicacion: domain.UbicacionEntregado,
	})
	if got := domain.AccionesDisponibles(g, a); len(got) != 0 {
		t.Fatalf("want [], got %+v", got)
	}
	if err := g.RegistrarDesenlace(a.ID(), domain.DesenlaceSegundaMano, actorDecisor("juan"), fixed); err == nil {
		t.Fatal("control positivo: el comando debía rechazar el destino")
	}
}

// TestAccionesDisponibles_EsperaRespuestaCliente pins the three options of
// respuesta_cliente as separate entries, plus the manual move.
func TestAccionesDisponibles_EsperaRespuestaCliente(t *testing.T) {
	t.Parallel()
	proveedor := domain.RutaReparacionProveedor
	g, a := hidratarFolio(t, hidratarParams{
		origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEnProceso,
		etapa: domain.EtapaEsperaRespuestaCliente, ruta: &proveedor,
	})
	got := domain.AccionesDisponibles(g, a)
	want := []string{
		"avanzar_articulo:listo_entrega:Marcar listo para entrega",
		"cambio_fisico::Autorizar cambio físico",
		"no_devuelto::Marcar no devuelto",
		"mover_articulo::Mover de ubicación",
	}
	if gotS := accionesTexto(got); !slices.Equal(gotS, want) {
		t.Fatalf("got %v, want %v", gotS, want)
	}
}

func accionesTexto(as []domain.AccionDisponible) []string {
	out := make([]string, 0, len(as))
	for _, a := range as {
		d := ""
		if a.EtapaDestino != nil {
			d = a.EtapaDestino.String()
		}
		out = append(out, a.Accion.String()+":"+d+":"+a.Etiqueta)
	}
	return out
}

// TestAccionesDisponibles_EtiquetasComoSiguientePaso keeps one label per
// destination: whenever siguiente_paso proposes avanzar_articulo, the same
// destination in acciones_disponibles carries the same label.
func TestAccionesDisponibles_EtiquetasComoSiguientePaso(t *testing.T) {
	t.Parallel()
	comparados := 0
	for _, origen := range []domain.OrigenFolio{domain.OrigenFolioCliente, domain.OrigenFolioPiso} {
		for _, etapa := range domain.Etapas() {
			g, a := hidratarFolio(t, hidratarParams{origen: origen, estado: domain.EstadoFolioEnProceso, etapa: etapa})
			paso, ok := domain.SiguientePasoArticulo(g, a)
			if !ok || paso.Accion != domain.AccionAvanzarArticulo {
				continue
			}
			if got := domain.EtiquetaAvanzarA(*paso.EtapaDestino); got != paso.Etiqueta {
				t.Errorf("%s/%s: etiqueta %q, siguiente_paso %q", origen, etapa, got, paso.Etiqueta)
			}
			comparados++
		}
	}
	if comparados == 0 {
		t.Fatal("control positivo: no se comparó ninguna etiqueta")
	}
}

// TestAccionesDisponibles_DestinosConEtiquetaPropia: every stage AvanzarArticulo
// can reach has its own verb label, not the stage-name fallback.
func TestAccionesDisponibles_DestinosConEtiquetaPropia(t *testing.T) {
	t.Parallel()
	for _, origen := range []domain.OrigenFolio{domain.OrigenFolioCliente, domain.OrigenFolioPiso} {
		for _, etapa := range domain.Etapas() {
			for _, hasta := range domain.SiguientesPorAvanzar(etapa, origen) {
				if domain.EtiquetaAvanzarA(hasta) == hasta.Etiqueta() {
					t.Errorf("destino %q sin etiqueta de acción propia", hasta)
				}
			}
		}
	}
}

// TestAccionesDisponibles_VocabularioCubiertoPorLaPrueba: the property test
// drives avanzar plus comandosArticulo; together they must be exactly the
// vocabulary, or a new action would escape the property.
func TestAccionesDisponibles_VocabularioCubiertoPorLaPrueba(t *testing.T) {
	t.Parallel()
	cubiertas := []domain.Accion{domain.AccionAvanzarArticulo}
	for _, c := range comandosArticulo() {
		cubiertas = append(cubiertas, c.accion)
	}
	if !slices.Equal(cubiertas, domain.AccionesDeArticulo()) {
		t.Fatalf("la prueba cubre %v, el vocabulario es %v", cubiertas, domain.AccionesDeArticulo())
	}
}
