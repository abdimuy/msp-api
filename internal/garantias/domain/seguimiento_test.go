package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// dia is the base instant of the seguimiento fixtures: 25 nov 2026, 12:10 UTC.
var dia = time.Date(2026, 11, 25, 12, 10, 0, 0, time.UTC)

func enDia(n int) time.Time { return dia.Add(time.Duration(n) * 24 * time.Hour) }

func actorEn(t time.Time) domain.ActorParams {
	return domain.ActorParams{Usuario: "Martha Elena Cisneros", ClaveIdempotencia: uuid.NewString(), DeviceCreatedAt: t}
}

func decisorEn(t time.Time) domain.ActorParams {
	a := actorEn(t)
	rol := domain.RolDecisorOficina
	a.RolDecisor = &rol
	return a
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

// folioProveedor walks a cliente folio the way GA-002781 of the design did:
// abierto día 0, recolectado día 2, en revisión día 3, orden y envío al
// proveedor días 3 y 4. It returns the folio, its article and the timeline.
func folioProveedor(t *testing.T) (*domain.Garantia, *domain.Articulo, []*domain.Evento) {
	t.Helper()
	p := clienteParams()
	p.Now = dia
	p.Actor = actorEn(dia)
	g, err := domain.AbrirGarantia(p)
	must(t, err)
	must(t, g.AgregarArticulo(domain.AgregarArticuloParams{Description: "Lavadora 19 kg"}, actorEn(dia), dia))
	a := g.ArticulosForRepo()[0]
	must(t, g.IniciarProceso(actorEn(enDia(1)), enDia(1)))
	must(t, g.AvanzarArticulo(a.ID(), domain.EtapaPendienteRecoleccion, actorEn(enDia(1)), enDia(1)))
	must(t, g.AvanzarArticulo(a.ID(), domain.EtapaRecolectado, actorEn(enDia(2)), enDia(2)))
	must(t, g.AvanzarArticulo(a.ID(), domain.EtapaEnRevision, actorEn(enDia(3)), enDia(3)))
	must(t, g.RegistrarDiagnostico(a.ID(), domain.RutaReparacionProveedor, decisorEn(enDia(3)), enDia(3)))
	must(t, g.AvanzarArticulo(a.ID(), domain.EtapaEnviadoProveedor, actorEn(enDia(4)), enDia(4)))
	return g, a, g.EventosPendientesForRepo()
}

func codigos(pasos []domain.PasoRuta) []string {
	out := make([]string, 0, len(pasos))
	for _, p := range pasos {
		out = append(out, p.Codigo)
	}
	return out
}

func igualesCodigos(t *testing.T, got []domain.PasoRuta, want ...string) {
	t.Helper()
	c := codigos(got)
	if len(c) != len(want) {
		t.Fatalf("pasos = %v, want %v", c, want)
	}
	for i := range want {
		if c[i] != want[i] {
			t.Fatalf("pasos = %v, want %v", c, want)
		}
	}
}

// TestSeguimiento_FolioDetenidoEnProveedor reproduces the design's GA-002781:
// en proceso since día 1, the bitácora follows the supplier route with dates on
// what was reached and the plan pending, and at día 11 the folio has been 10
// days in its phase, which is the en_proceso threshold.
func TestSeguimiento_FolioDetenidoEnProveedor(t *testing.T) {
	t.Parallel()
	g, a, eventos := folioProveedor(t)

	s := domain.CalcularSeguimiento(g, eventos, enDia(11))
	if s.Fase != 2 || !s.EnFaseDesde.Equal(enDia(1)) || s.DiasEnFase != 10 {
		t.Fatalf("fase/desde/dias = %d/%v/%d, want 2/día 1/10", s.Fase, s.EnFaseDesde, s.DiasEnFase)
	}
	if !s.Detenido || s.UmbralDias != domain.UmbralDetenidoEnProcesoDias {
		t.Errorf("detenido/umbral = %v/%d, want true/10", s.Detenido, s.UmbralDias)
	}
	if !s.UltimoMovimiento.Equal(enDia(4)) || s.DiasSinMovimiento != 7 {
		t.Errorf("ultimo movimiento = %v (%d d), want día 4 (7 d)", s.UltimoMovimiento, s.DiasSinMovimiento)
	}
	if s.Vista == nil || *s.Vista != domain.VistaProveedorTaller {
		t.Errorf("vista = %v, want proveedor_taller", s.Vista)
	}
	if s.GrupoApp != domain.GrupoAppEnOficina || s.PasoApp == nil || s.PasoApp.Numero != 3 {
		t.Errorf("grupo/paso app = %v/%v, want en_oficina/3", s.GrupoApp, s.PasoApp)
	}
	sp := s.SiguientePaso
	if sp == nil || sp.Accion != domain.AccionAvanzarArticulo || sp.EtapaDestino == nil ||
		*sp.EtapaDestino != domain.EtapaDictamenRecibido || *sp.ArticuloID != a.ID() || sp.Etiqueta != "Recibir dictamen" {
		t.Errorf("siguiente paso = %+v, want avanzar a dictamen_recibido", sp)
	}
	if s.ArticuloPrincipal == nil || s.ArticuloPrincipal.ID() != a.ID() {
		t.Errorf("artículo principal = %v", s.ArticuloPrincipal)
	}
	igualesCodigos(t, s.Hitos,
		"folio_abierto", "recolectado", "en_revision", "orden_generada", "enviado_proveedor",
		"dictamen_recibido", "reparado_proveedor", "listo_entrega", "entregado")
	if f := s.Hitos[1].Fecha; f == nil || !f.Equal(enDia(2)) {
		t.Errorf("recolectado = %v, want día 2", f)
	}
	if s.Hitos[4].Estado != domain.EstadoPasoActual || s.Hitos[5].Estado != domain.EstadoPasoPendiente || s.Hitos[5].Fecha != nil {
		t.Errorf("estados = %v/%v", s.Hitos[4].Estado, s.Hitos[5].Estado)
	}
}

// TestSeguimiento_NoDetenidoUnDiaAntes: the threshold is reached, not passed.
func TestSeguimiento_NoDetenidoUnDiaAntes(t *testing.T) {
	t.Parallel()
	g, _, eventos := folioProveedor(t)
	s := domain.CalcularSeguimiento(g, eventos, enDia(11).Add(-time.Minute))
	if s.Detenido || s.DiasEnFase != 9 {
		t.Errorf("detenido/dias = %v/%d, want false/9", s.Detenido, s.DiasEnFase)
	}
}

// TestSeguimiento_AntesDelDiagnostico: a folio just opened with its article
// waiting: the route says "Según el diagnóstico" and the next step is to start.
func TestSeguimiento_AntesDelDiagnostico(t *testing.T) {
	t.Parallel()
	p := clienteParams()
	p.Now, p.Actor = dia, actorEn(dia)
	g, err := domain.AbrirGarantia(p)
	must(t, err)

	s := domain.CalcularSeguimiento(g, g.EventosPendientesForRepo(), enDia(2))
	if s.SiguientePaso == nil || s.SiguientePaso.Accion != domain.AccionAgregarArticulo {
		t.Fatalf("sin artículos: siguiente = %+v, want agregar_articulo", s.SiguientePaso)
	}
	if !s.Detenido || s.DiasEnFase != 2 {
		t.Errorf("abierto 2 d: detenido/dias = %v/%d, want true/2", s.Detenido, s.DiasEnFase)
	}
	if s.Vista == nil || *s.Vista != domain.VistaPorRecibir || s.PasoApp.Numero != 1 {
		t.Errorf("vista/paso = %v/%v", s.Vista, s.PasoApp)
	}

	must(t, g.AgregarArticulo(domain.AgregarArticuloParams{Description: "Sala modular Toscana"}, actorEn(dia), dia))
	a := g.ArticulosForRepo()[0]
	s = domain.CalcularSeguimiento(g, g.EventosPendientesForRepo(), enDia(1))
	if s.SiguientePaso == nil || s.SiguientePaso.Accion != domain.AccionIniciarProceso {
		t.Errorf("siguiente = %+v, want iniciar_proceso", s.SiguientePaso)
	}
	if s.GrupoApp != domain.GrupoAppPorRecolectar {
		t.Errorf("grupo = %v, want por_recolectar", s.GrupoApp)
	}
	ruta := domain.CalcularRutaArticulo(g, a, g.EventosPendientesForRepo())
	if ruta.Tipo != domain.TipoRutaAntesDiagnostico {
		t.Errorf("tipo = %v", ruta.Tipo)
	}
	igualesCodigos(t, ruta.Pasos, "registrado", "pendiente_recoleccion", "recolectado", "en_revision",
		domain.PasoSegunDiagnostico, "listo_entrega", "entregado")
	if ruta.Pasos[0].Estado != domain.EstadoPasoActual {
		t.Errorf("registrado debe ser el paso actual: %v", ruta.Pasos[0].Estado)
	}
}

// TestRutaArticulo_Tipos covers every route kind from the stored article and
// the plan that follows its current stage.
func TestRutaArticulo_Tipos(t *testing.T) {
	t.Parallel()
	taller := domain.RutaReparacionTaller
	proveedor := domain.RutaReparacionProveedor
	sinFalla := domain.DictamenSinFalla
	casos := map[string]struct {
		origen domain.OrigenFolio
		art    articuloHidratado
		tipo   domain.TipoRuta
		plan   []string
	}{
		"taller": {
			domain.OrigenFolioCliente,
			articuloHidratado{etapa: domain.EtapaEnTaller, ruta: &taller},
			domain.TipoRutaTaller,
			[]string{"reparado_taller", "listo_entrega", "entregado"},
		},
		"proveedor_piso": {
			domain.OrigenFolioPiso,
			articuloHidratado{etapa: domain.EtapaOrdenGenerada, ruta: &proveedor},
			domain.TipoRutaProveedor,
			[]string{"enviado_proveedor", "dictamen_recibido", "reparado_proveedor", "listo_entrega", "reingresado_inventario"},
		},
		"sin_falla": {
			domain.OrigenFolioCliente,
			articuloHidratado{etapa: domain.EtapaEsperaRespuestaCliente, ruta: &proveedor, dictamen: &sinFalla},
			domain.TipoRutaSinFalla,
			[]string{"listo_entrega", "entregado"},
		},
		"reingreso": {
			domain.OrigenFolioPiso,
			articuloHidratado{etapa: domain.EtapaReingresadoInventario},
			domain.TipoRutaReingreso, nil,
		},
		"cambio_fisico": {
			domain.OrigenFolioCliente,
			articuloHidratado{etapa: domain.EtapaStandby, ruta: &taller},
			domain.TipoRutaCambioFisico,
			[]string{domain.PasoSegunDestino},
		},
		"reemplazo": {
			domain.OrigenFolioCliente,
			articuloHidratado{rol: domain.RolArticuloReemplazo, etapa: domain.EtapaListoEntrega},
			domain.TipoRutaCambioFisico,
			[]string{"entregado"},
		},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			g, arts := hidratarFolioCon(t, c.origen, domain.EstadoFolioEnProceso, c.art)
			if nombre == "cambio_fisico" {
				orig := arts[0].ID()
				g, arts = hidratarConReemplazo(t, c.art, orig)
			}
			ruta := domain.CalcularRutaArticulo(g, arts[0], nil)
			if ruta.Tipo != c.tipo {
				t.Errorf("tipo = %v, want %v", ruta.Tipo, c.tipo)
			}
			var plan []string
			for _, p := range ruta.Pasos {
				if p.Estado == domain.EstadoPasoPendiente {
					plan = append(plan, p.Codigo)
				}
			}
			if len(plan) != len(c.plan) {
				t.Fatalf("plan = %v, want %v", plan, c.plan)
			}
			for i := range plan {
				if plan[i] != c.plan[i] {
					t.Fatalf("plan = %v, want %v", plan, c.plan)
				}
			}
		})
	}
}

// hidratarConReemplazo rebuilds a cliente folio with the original in the given
// shape and a replacement that points at it.
func hidratarConReemplazo(t *testing.T, orig articuloHidratado, _ uuid.UUID) (*domain.Garantia, []*domain.Articulo) {
	t.Helper()
	gID := uuid.New()
	origID := uuid.New()
	original := domain.HydrateArticulo(domain.HydrateArticuloParams{
		ID: origID, GarantiaID: gID, Rol: domain.RolArticuloOriginal, Description: "Estufa 6 quemadores",
		Ruta: orig.ruta, Etapa: orig.etapa, Ubicacion: domain.UbicacionAlmacenRevision, CreatedAt: fixed, UpdatedAt: fixed,
	})
	reemplazo := domain.HydrateArticulo(domain.HydrateArticuloParams{
		ID: uuid.New(), GarantiaID: gID, Rol: domain.RolArticuloReemplazo, ReemplazaA: &origID, Description: "Estufa 6 quemadores",
		Etapa: domain.EtapaListoEntrega, Ubicacion: domain.UbicacionAlmacenRevision, CreatedAt: fixed, UpdatedAt: fixed,
	})
	g := domain.HydrateGarantia(domain.HydrateGarantiaParams{
		ID: gID, Folio: domain.Folio("GA-002750"), Origen: domain.OrigenFolioCliente, VentaID: ventaDeFixture(domain.OrigenFolioCliente), Estado: domain.EstadoFolioEnProceso,
		Description: "no prende", AbiertoPor: "Lucía Hernández Vega", CreatedAt: fixed, UpdatedAt: fixed,
		Articulos: []*domain.Articulo{original, reemplazo},
	})
	return g, []*domain.Articulo{original, reemplazo}
}

// TestSeguimiento_CambioFisicoBitacora: the bitácora follows the original up to
// the swap and continues with the replacement, labelled as such.
func TestSeguimiento_CambioFisicoBitacora(t *testing.T) {
	t.Parallel()
	p := clienteParams()
	p.Now, p.Actor = dia, actorEn(dia)
	g, err := domain.AbrirGarantia(p)
	must(t, err)
	must(t, g.AgregarArticulo(domain.AgregarArticuloParams{Description: "Estufa 6 quemadores"}, actorEn(dia), dia))
	a := g.ArticulosForRepo()[0]
	must(t, g.IniciarProceso(actorEn(dia), dia))
	must(t, g.AvanzarArticulo(a.ID(), domain.EtapaPendienteRecoleccion, actorEn(dia), dia))
	must(t, g.AvanzarArticulo(a.ID(), domain.EtapaRecolectado, actorEn(enDia(1)), enDia(1)))
	must(t, g.AvanzarArticulo(a.ID(), domain.EtapaEnRevision, actorEn(enDia(2)), enDia(2)))
	must(t, g.RegistrarDiagnostico(a.ID(), domain.RutaReparacionTaller, decisorEn(enDia(2)), enDia(2)))
	must(t, g.AutorizarCambioFisico(a.ID(), decisorEn(enDia(5)), enDia(5)))

	s := domain.CalcularSeguimiento(g, g.EventosPendientesForRepo(), enDia(6))
	igualesCodigos(t, s.Hitos, "folio_abierto", "recolectado", "en_revision", "en_taller", "cambio_autorizado",
		"listo_entrega", "entregado")
	if s.Hitos[5].Etiqueta != "Reemplazo listo para entrega" {
		t.Errorf("etiqueta = %q", s.Hitos[5].Etiqueta)
	}
	// The folio is waiting for the standby destination of the original only;
	// the replacement is ready, so the next step is that destination.
	if s.SiguientePaso == nil || s.SiguientePaso.Accion != domain.AccionRegistrarDesenlace {
		t.Errorf("siguiente = %+v, want registrar_desenlace", s.SiguientePaso)
	}
}

// TestSeguimiento_Cancelado keeps only the reached milestones and ends with
// "Cancelado"; it has no phase number, view, threshold or next step.
func TestSeguimiento_Cancelado(t *testing.T) {
	t.Parallel()
	p := clienteParams()
	p.Now, p.Actor = dia, actorEn(dia)
	g, err := domain.AbrirGarantia(p)
	must(t, err)
	must(t, g.AgregarArticulo(domain.AgregarArticuloParams{Description: "Sofá cama Milán"}, actorEn(dia), dia))
	must(t, g.Cancelar("el cliente desistió", actorEn(enDia(1)), enDia(1)))

	s := domain.CalcularSeguimiento(g, g.EventosPendientesForRepo(), enDia(30))
	igualesCodigos(t, s.Hitos, "folio_abierto", "folio_cancelado")
	if f := s.Hitos[1].Fecha; f == nil || !f.Equal(enDia(1)) {
		t.Errorf("fecha de cancelado = %v", f)
	}
	if s.Fase != 0 || s.Vista != nil || s.Detenido || s.SiguientePaso != nil || s.PasoApp != nil {
		t.Errorf("cancelado: %+v", s)
	}
	if s.GrupoApp != domain.GrupoAppTerminado {
		t.Errorf("grupo = %v", s.GrupoApp)
	}
}

// TestSeguimiento_EntregadoPorCerrar: an entregado folio goes to "Por cerrar",
// its next step is closing and the bitácora ends with Cerrado as current.
func TestSeguimiento_EntregadoPorCerrar(t *testing.T) {
	t.Parallel()
	g, a := hidratarFolio(t, hidratarParams{origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEntregado, etapa: domain.EtapaEntregado})
	_ = a
	s := domain.CalcularSeguimiento(g, nil, fixed.Add(72*time.Hour))
	if s.Vista == nil || *s.Vista != domain.VistaPorCerrar || s.SiguientePaso.Accion != domain.AccionCerrar {
		t.Errorf("vista/siguiente = %v/%+v", s.Vista, s.SiguientePaso)
	}
	if s.Detenido || s.UmbralDias != 0 {
		t.Errorf("entregado no tiene umbral: %v/%d", s.Detenido, s.UmbralDias)
	}
	ultimo := s.Hitos[len(s.Hitos)-1]
	if ultimo.Codigo != "folio_cerrado" || ultimo.Estado != domain.EstadoPasoActual {
		t.Errorf("último hito = %+v", ultimo)
	}
	if s.PasoApp.Numero != 5 || s.Fase != 4 {
		t.Errorf("paso app / fase = %v/%d", s.PasoApp, s.Fase)
	}
}

// TestVistaDeFolio pins the view rule, including the priority (the least
// advanced active article decides) and the articles that no longer count.
func TestVistaDeFolio(t *testing.T) {
	t.Parallel()
	ep := domain.EstadoFolioEnProceso
	casos := []struct {
		nombre string
		estado domain.EstadoFolio
		origen domain.OrigenFolio
		etapas []domain.Etapa
		want   domain.Vista
		ok     bool
	}{
		{"sin articulos", domain.EstadoFolioAbierto, domain.OrigenFolioCliente, nil, domain.VistaPorRecibir, true},
		{"recolectado gana", ep, domain.OrigenFolioCliente, []domain.Etapa{domain.EtapaEnTaller, domain.EtapaRecolectado}, domain.VistaPorRecibir, true},
		{"revision gana a taller", ep, domain.OrigenFolioCliente, []domain.Etapa{domain.EtapaEnTaller, domain.EtapaEnRevision}, domain.VistaEnRevision, true},
		{"taller", ep, domain.OrigenFolioCliente, []domain.Etapa{domain.EtapaReparadoTaller, domain.EtapaListoEntrega}, domain.VistaProveedorTaller, true},
		{"standby no cuenta", ep, domain.OrigenFolioCliente, []domain.Etapa{domain.EtapaStandby, domain.EtapaListoEntrega}, domain.VistaPorEntregar, true},
		{"listo_entrega", domain.EstadoFolioListoEntrega, domain.OrigenFolioCliente, []domain.Etapa{domain.EtapaListoEntrega}, domain.VistaPorEntregar, true},
		// A piso folio is never delivered: in listo_entrega the office closes it.
		{"listo_entrega piso", domain.EstadoFolioListoEntrega, domain.OrigenFolioPiso, []domain.Etapa{domain.EtapaReingresadoInventario}, domain.VistaPorCerrar, true},
		{"entregado", domain.EstadoFolioEntregado, domain.OrigenFolioCliente, nil, domain.VistaPorCerrar, true},
		{"cerrado", domain.EstadoFolioCerrado, domain.OrigenFolioCliente, nil, "", false},
		{"cancelado", domain.EstadoFolioCancelado, domain.OrigenFolioCliente, []domain.Etapa{domain.EtapaRegistrado}, "", false},
	}
	for _, c := range casos {
		got, ok := domain.VistaDeFolio(c.estado, c.origen, c.etapas)
		if got != c.want || ok != c.ok {
			t.Errorf("%s: %q/%v, want %q/%v", c.nombre, got, ok, c.want, c.ok)
		}
	}

	conteo := domain.ContadoresVistas([]domain.ResumenFolio{
		{Estado: domain.EstadoFolioEntregado},
		{Estado: ep, Etapas: []domain.Etapa{domain.EtapaEnRevision}},
		{Estado: ep, Etapas: []domain.Etapa{domain.EtapaEnRevision}},
		{Estado: domain.EstadoFolioCerrado},
	})
	want := map[domain.Vista]int{domain.VistaPorCerrar: 1, domain.VistaEnRevision: 2, domain.VistaPorRecibir: 0, domain.VistaProveedorTaller: 0, domain.VistaPorEntregar: 0}
	for v, n := range want {
		if conteo[v] != n {
			t.Errorf("%s = %d, want %d", v, conteo[v], n)
		}
	}
	if len(conteo) != 5 {
		t.Errorf("contadores = %v, want las 5 vistas", conteo)
	}
	for _, v := range domain.Vistas() {
		if v.Etiqueta() == string(v) {
			t.Errorf("%s sin etiqueta", v)
		}
		if got, err := domain.ParseVista(v.String()); err != nil || got != v {
			t.Errorf("ParseVista(%s) = %v, %v", v, got, err)
		}
	}
	if _, err := domain.ParseVista("todas"); err == nil {
		t.Errorf("todas no es una vista: es la ausencia de filtro")
	}
}

// TestSiguientePasoArticulo_CoincideConLaMaquina: every avanzar_articulo the
// server proposes is a move AvanzarArticulo accepts. The proposal and the
// command read the same machine, so a screen button never leads to a 422.
func TestSiguientePasoArticulo_CoincideConLaMaquina(t *testing.T) {
	t.Parallel()
	taller := domain.RutaReparacionTaller
	for _, origen := range domain.OrigenesFolio() {
		for _, etapa := range domain.Etapas() {
			g, a := hidratarFolio(t, hidratarParams{origen: origen, estado: domain.EstadoFolioEnProceso, etapa: etapa, ruta: &taller})
			paso, ok := domain.SiguientePasoArticulo(g, a)
			if !ok || paso.Accion != domain.AccionAvanzarArticulo {
				continue
			}
			if err := g.AvanzarArticulo(a.ID(), *paso.EtapaDestino, actor("juan"), fixed); err != nil {
				t.Errorf("%s/%s → %s: el comando rechaza el paso propuesto: %v", origen, etapa, *paso.EtapaDestino, err)
			}
		}
	}
}

// TestSiguientePasoFolio_Estados covers the folio-level actions that do not
// come from an article.
func TestSiguientePasoFolio_Estados(t *testing.T) {
	t.Parallel()
	g, _ := hidratarFolio(t, hidratarParams{origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEnProceso, etapa: domain.EtapaListoEntrega})
	if p, ok := domain.SiguientePasoFolio(g); !ok || p.Accion != domain.AccionMarcarListoEntrega {
		t.Errorf("todo listo: %+v", p)
	}
	g, _ = hidratarFolio(t, hidratarParams{origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioListoEntrega, etapa: domain.EtapaListoEntrega})
	if p, ok := domain.SiguientePasoFolio(g); !ok || p.Accion != domain.AccionEntregar {
		t.Errorf("listo_entrega: %+v", p)
	}
	g, _ = hidratarFolio(t, hidratarParams{origen: domain.OrigenFolioPiso, estado: domain.EstadoFolioEnProceso, etapa: domain.EtapaListoEntrega})
	if p, ok := domain.SiguientePasoFolio(g); !ok || p.Accion != domain.AccionAvanzarArticulo || *p.EtapaDestino != domain.EtapaReingresadoInventario {
		t.Errorf("piso listo: %+v", p)
	}
	g, _ = hidratarFolio(t, hidratarParams{origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioCerrado, etapa: domain.EtapaEntregado})
	if p, ok := domain.SiguientePasoFolio(g); ok {
		t.Errorf("cerrado sin standby no tiene paso: %+v", p)
	}
	g, _ = hidratarFolio(t, hidratarParams{origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioCerrado, etapa: domain.EtapaStandby})
	if p, ok := domain.SiguientePasoFolio(g); !ok || p.Accion != domain.AccionRegistrarDesenlace {
		t.Errorf("cerrado con standby: %+v", p)
	}
	g, _ = hidratarFolio(t, hidratarParams{origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioAbierto, etapa: domain.EtapaRegistrado})
	if p, ok := domain.SiguientePasoArticulo(g, g.ArticulosForRepo()[0]); ok {
		t.Errorf("abierto: el artículo no se mueve (R4): %+v", p)
	}
}

// TestPasoApp covers the five simple steps of the app.
func TestPasoApp(t *testing.T) {
	t.Parallel()
	cl, ps := domain.OrigenFolioCliente, domain.OrigenFolioPiso
	ep := domain.EstadoFolioEnProceso
	casos := []struct {
		estado domain.EstadoFolio
		origen domain.OrigenFolio
		etapas []domain.Etapa
		want   int
	}{
		{ep, cl, []domain.Etapa{domain.EtapaPendienteRecoleccion, domain.EtapaEnTaller}, 1},
		{ep, cl, []domain.Etapa{domain.EtapaRecolectado, domain.EtapaEnTaller}, 2},
		{ep, cl, []domain.Etapa{domain.EtapaEnTaller}, 3},
		{ep, ps, []domain.Etapa{domain.EtapaRegistrado}, 3},
		{domain.EstadoFolioListoEntrega, cl, nil, 4},
		{domain.EstadoFolioCerrado, cl, nil, 5},
	}
	for _, c := range casos {
		p, ok := domain.PasoAppDeFolio(c.estado, c.origen, c.etapas)
		if !ok || p.Numero != c.want || p.Etiqueta == "" {
			t.Errorf("%s/%s/%v = %+v, want %d", c.estado, c.origen, c.etapas, p, c.want)
		}
	}
}

// TestUmbralesYDias pins the thresholds and the floor of whole days.
func TestUmbralesYDias(t *testing.T) {
	t.Parallel()
	//nolint:exhaustive // sólo los estados con umbral; los demás se prueban abajo
	for estado, want := range map[domain.EstadoFolio]int{
		domain.EstadoFolioAbierto: 2, domain.EstadoFolioEnProceso: 10, domain.EstadoFolioListoEntrega: 3,
	} {
		if got, ok := domain.UmbralDetenidoDias(estado); !ok || got != want {
			t.Errorf("%s = %d/%v, want %d", estado, got, ok, want)
		}
	}
	if _, ok := domain.UmbralDetenidoDias(domain.EstadoFolioEntregado); ok {
		t.Errorf("entregado no tiene umbral")
	}
	if domain.DiasCompletos(dia, dia.Add(47*time.Hour)) != 1 || domain.DiasCompletos(dia, dia.Add(-time.Hour)) != 0 {
		t.Errorf("DiasCompletos no trunca o no cuida el reloj adelantado")
	}
}

// TestSeguimiento_EtiquetasYCodigos: every code the read model emits has a
// label of its own and a stable wire form.
func TestSeguimiento_EtiquetasYCodigos(t *testing.T) {
	t.Parallel()
	tipos := map[domain.TipoRuta]string{
		domain.TipoRutaAntesDiagnostico: "Según el diagnóstico", domain.TipoRutaProveedor: "Proveedor",
		domain.TipoRutaTaller: "Taller", domain.TipoRutaSinFalla: "Sin falla",
		domain.TipoRutaCambioFisico: "Cambio físico", domain.TipoRutaReingreso: "Reingreso a inventario",
	}
	for tipo, etiqueta := range tipos {
		if tipo.Etiqueta() != etiqueta || tipo.String() != string(tipo) {
			t.Errorf("%s: %q", tipo, tipo.Etiqueta())
		}
	}
	grupos := map[domain.GrupoApp]string{
		domain.GrupoAppPorEntregar: "Por entregar", domain.GrupoAppPorRecolectar: "Por recolectar",
		domain.GrupoAppEnOficina: "En la oficina", domain.GrupoAppTerminado: "Entregados y cerrados",
	}
	for g, etiqueta := range grupos {
		if g.Etiqueta() != etiqueta || g.String() != string(g) {
			t.Errorf("%s: %q", g, g.Etiqueta())
		}
	}
	if domain.TipoRuta("x").Etiqueta() != "x" || domain.GrupoApp("x").Etiqueta() != "x" || domain.Vista("x").Etiqueta() != "x" {
		t.Errorf("un código desconocido se devuelve como su etiqueta")
	}
	if domain.AccionEntregar.String() != "entregar" {
		t.Errorf("accion = %q", domain.AccionEntregar.String())
	}
	//nolint:exhaustive // cancelado no tiene fase; se prueba abajo
	for estado, want := range map[domain.EstadoFolio]int{
		domain.EstadoFolioAbierto: 1, domain.EstadoFolioEnProceso: 2, domain.EstadoFolioListoEntrega: 3,
		domain.EstadoFolioEntregado: 4, domain.EstadoFolioCerrado: 5,
	} {
		if n, ok := domain.NumeroFase(estado); !ok || n != want {
			t.Errorf("fase %s = %d", estado, n)
		}
	}
	if _, ok := domain.NumeroFase(domain.EstadoFolioCancelado); ok {
		t.Errorf("cancelado no tiene fase")
	}
	if _, ok := domain.UmbralDetenidoDias(domain.EstadoFolioCancelado); ok {
		t.Errorf("cancelado no tiene umbral")
	}
	if domain.GrupoAppDeFolio(domain.EstadoFolioListoEntrega, domain.OrigenFolioCliente, nil) != domain.GrupoAppPorEntregar ||
		domain.GrupoAppDeFolio(domain.EstadoFolioListoEntrega, domain.OrigenFolioPiso, nil) != domain.GrupoAppEnOficina ||
		domain.GrupoAppDeFolio(domain.EstadoFolioEnProceso, domain.OrigenFolioCliente, []domain.Etapa{domain.EtapaEnTaller}) != domain.GrupoAppEnOficina {
		t.Errorf("grupos de app")
	}
}
