package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

func paramsVincular() domain.VincularVentaParams {
	return domain.VincularVentaParams{
		VentaID: 9001, VentaFolio: "S00118233",
		EstadoCuenta: domain.EstadoCuentaSaldoPendiente, VigenciaHasta: fixed.AddDate(1, 0, 0),
	}
}

func porVincularParams() domain.AbrirGarantiaParams {
	p := clienteParams()
	p.VentaID, p.EstadoCuenta, p.VigenciaHasta = nil, nil, nil
	return p
}

// TestAbrirGarantia_PorVincular: a cliente folio opens without a sale, account
// state or validity; the sale folio the phone typed travels in the folio_abierto
// description and comes back through VentaFolioDeDescripcion.
func TestAbrirGarantia_PorVincular(t *testing.T) {
	t.Parallel()
	p := porVincularParams()
	p.VentaFolioCapturado = "  x-404 "
	g, err := domain.AbrirGarantia(p)
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	if !g.PorVincular() || g.VentaID() != nil || g.EstadoCuenta() != nil || g.VigenciaHasta() != nil {
		t.Errorf("por_vincular=%v venta=%v estado=%v vigencia=%v", g.PorVincular(), g.VentaID(), g.EstadoCuenta(), g.VigenciaHasta())
	}
	if g.VentaFolioCapturado() != "x-404" {
		t.Errorf("capturado = %q, want x-404", g.VentaFolioCapturado())
	}
	ev := g.EventosPendientesForRepo()[0]
	if got := domain.VentaFolioDeDescripcion(ev.Description()); got != "x-404" {
		t.Errorf("VentaFolioDeDescripcion(%q) = %q, want x-404", ev.Description(), got)
	}
	if domain.VentaFolioDeDescripcion("otra cosa") != "" || domain.VentaFolioDeDescripcion("") != "" {
		t.Error("una descripción sin el prefijo no trae folio")
	}
}

// TestAbrirGarantia_ConVentaNoEsPorVincular is the control: the same params
// with a sale are not por vincular and carry no captured folio.
func TestAbrirGarantia_ConVentaNoEsPorVincular(t *testing.T) {
	t.Parallel()
	g, err := domain.AbrirGarantia(clienteParams())
	if err != nil {
		t.Fatalf("AbrirGarantia: %v", err)
	}
	if g.PorVincular() || g.VentaFolioCapturado() != "" {
		t.Errorf("por_vincular=%v capturado=%q, want false y vacío", g.PorVincular(), g.VentaFolioCapturado())
	}
	if d := g.EventosPendientesForRepo()[0].Description(); d != "" {
		t.Errorf("descripción = %q, want vacía", d)
	}
}

// TestVincularVenta_Domain: the sale columns change, the event is recorded and
// the folio keeps its state; every refusal leaves the folio untouched.
func TestVincularVenta_Domain(t *testing.T) {
	t.Parallel()
	g, _ := hidratarFolioConVenta(t, domain.OrigenFolioCliente, domain.EstadoFolioEnProceso, nil,
		articuloHidratado{etapa: domain.EtapaRecolectado})
	if err := g.VincularVenta(paramsVincular(), actor("juan"), fixed); err != nil {
		t.Fatalf("VincularVenta: %v", err)
	}
	if g.VentaID() == nil || *g.VentaID() != 9001 || g.PorVincular() {
		t.Errorf("venta = %v por_vincular = %v", g.VentaID(), g.PorVincular())
	}
	if g.EstadoCuenta() == nil || *g.EstadoCuenta() != domain.EstadoCuentaSaldoPendiente || g.VigenciaHasta() == nil {
		t.Errorf("estado = %v vigencia = %v", g.EstadoCuenta(), g.VigenciaHasta())
	}
	if g.Estado() != domain.EstadoFolioEnProceso {
		t.Errorf("estado del folio = %s, want en_proceso", g.Estado())
	}
	if n := countPending(g); n != 1 {
		t.Fatalf("eventos = %d, want 1", n)
	}
	ev := g.EventosPendientesForRepo()[0]
	if ev.Tipo() != domain.TipoEventoVentaVinculada || ev.Description() != "Venta S00118233" {
		t.Errorf("evento = %s %q", ev.Tipo(), ev.Description())
	}
	if !g.UpdatedAt().Equal(fixed) {
		t.Errorf("updated_at = %v, want %v", g.UpdatedAt(), fixed)
	}
}

func TestVincularVenta_Rechazos_Domain(t *testing.T) {
	t.Parallel()
	venta := 80
	malEstado := paramsVincular()
	malEstado.EstadoCuenta = domain.EstadoCuenta("basura")
	casos := []struct {
		nombre string
		origen domain.OrigenFolio
		estado domain.EstadoFolio
		venta  *int
		params domain.VincularVentaParams
		want   error
	}{
		{"ya vinculada", domain.OrigenFolioCliente, domain.EstadoFolioAbierto, &venta, paramsVincular(), domain.ErrVentaYaVinculada},
		{"folio de piso", domain.OrigenFolioPiso, domain.EstadoFolioAbierto, nil, paramsVincular(), domain.ErrVentaIDNoPermitido},
		{"cancelado", domain.OrigenFolioCliente, domain.EstadoFolioCancelado, nil, paramsVincular(), domain.ErrTransicionEstadoNoPermitida},
		{"cerrado", domain.OrigenFolioCliente, domain.EstadoFolioCerrado, nil, paramsVincular(), domain.ErrTransicionEstadoNoPermitida},
		{"estado de cuenta inválido", domain.OrigenFolioCliente, domain.EstadoFolioAbierto, nil, malEstado, domain.ErrEstadoCuentaInvalido},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			g, _ := hidratarFolioConVenta(t, c.origen, c.estado, c.venta)
			antes := g.VentaID()
			err := g.VincularVenta(c.params, actor("juan"), fixed)
			if !errors.Is(err, c.want) {
				t.Fatalf("want %v, got %v", c.want, err)
			}
			if countPending(g) != 0 || g.VentaID() != antes {
				t.Errorf("el rechazo dejó cambios: eventos=%d venta=%v", countPending(g), g.VentaID())
			}
		})
	}
}

// TestPorVincular_Compuerta pins the gate: a cliente folio without a sale may
// add articles, collect, cancel and link; every step past recolectado is
// refused with ErrVentaSinVincular, and the same step passes once linked.
func TestPorVincular_Compuerta(t *testing.T) {
	t.Parallel()
	ruta := domain.RutaReparacionTaller
	dictamen := domain.DictamenAceptada
	desenlace := domain.DesenlaceSegundaMano
	casos := []struct {
		nombre string
		estado domain.EstadoFolio
		art    articuloHidratado
		run    func(g *domain.Garantia, a *domain.Articulo) error
	}{
		{
			"avanzar a en_revision", domain.EstadoFolioEnProceso,
			articuloHidratado{etapa: domain.EtapaRecolectado},
			func(g *domain.Garantia, a *domain.Articulo) error {
				return g.AvanzarArticulo(a.ID(), domain.EtapaEnRevision, actor("juan"), fixed)
			},
		},
		{
			"diagnóstico", domain.EstadoFolioEnProceso,
			articuloHidratado{etapa: domain.EtapaEnRevision},
			func(g *domain.Garantia, a *domain.Articulo) error {
				return g.RegistrarDiagnostico(a.ID(), domain.RutaReparacionTaller, actorDecisor("juan"), fixed)
			},
		},
		{
			"dictamen", domain.EstadoFolioEnProceso,
			articuloHidratado{etapa: domain.EtapaDictamenRecibido, ruta: &[]domain.RutaReparacion{domain.RutaReparacionProveedor}[0]},
			func(g *domain.Garantia, a *domain.Articulo) error {
				return g.RegistrarDictamen(a.ID(), dictamen, actor("juan"), fixed)
			},
		},
		{
			"cambio físico", domain.EstadoFolioEnProceso,
			articuloHidratado{etapa: domain.EtapaEnTaller, ruta: &ruta},
			func(g *domain.Garantia, a *domain.Articulo) error {
				return g.AutorizarCambioFisico(a.ID(), actorDecisor("juan"), fixed)
			},
		},
		{
			"no devuelto", domain.EstadoFolioEnProceso,
			articuloHidratado{etapa: domain.EtapaEsperaRespuestaCliente},
			func(g *domain.Garantia, a *domain.Articulo) error {
				return g.MarcarNoDevuelto(a.ID(), actorDecisor("juan"), fixed)
			},
		},
		{
			"desenlace", domain.EstadoFolioEnProceso,
			articuloHidratado{etapa: domain.EtapaStandby},
			func(g *domain.Garantia, a *domain.Articulo) error {
				return g.RegistrarDesenlace(a.ID(), desenlace, actorDecisor("juan"), fixed)
			},
		},
		{
			"listo para entrega", domain.EstadoFolioEnProceso,
			articuloHidratado{etapa: domain.EtapaListoEntrega},
			func(g *domain.Garantia, _ *domain.Articulo) error { return g.MarcarListoEntrega(actor("juan"), fixed) },
		},
		{
			"entregar", domain.EstadoFolioListoEntrega,
			articuloHidratado{etapa: domain.EtapaListoEntrega},
			func(g *domain.Garantia, _ *domain.Articulo) error {
				return g.Entregar("", actorEntrega("juan"), fixed)
			},
		},
		{
			"cerrar", domain.EstadoFolioEntregado,
			articuloHidratado{etapa: domain.EtapaEntregado},
			func(g *domain.Garantia, _ *domain.Articulo) error {
				return g.Cerrar(nil, nil, "", actor("juan"), fixed)
			},
		},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			g, arts := hidratarFolioConVenta(t, domain.OrigenFolioCliente, c.estado, nil, c.art)
			if err := c.run(g, arts[0]); !errors.Is(err, domain.ErrVentaSinVincular) {
				t.Fatalf("sin venta: want ErrVentaSinVincular, got %v", err)
			}
			if countPending(g) != 0 {
				t.Errorf("el rechazo dejó %d eventos", countPending(g))
			}
			// Control: with its sale the same step is not refused by the gate.
			venta := 80
			g, arts = hidratarFolioConVenta(t, domain.OrigenFolioCliente, c.estado, &venta, c.art)
			if err := c.run(g, arts[0]); errors.Is(err, domain.ErrVentaSinVincular) {
				t.Fatalf("con venta: la compuerta no debe actuar, got %v", err)
			}
		})
	}
}

// TestPorVincular_LoQueSiPermite: the steps up to recolectado stay open.
func TestPorVincular_LoQueSiPermite(t *testing.T) {
	t.Parallel()
	nuevo := func() *domain.Garantia {
		g, err := domain.AbrirGarantia(porVincularParams())
		if err != nil {
			t.Fatalf("AbrirGarantia: %v", err)
		}
		return g
	}
	t.Run("agregar artículo y recolectar en domicilio", func(t *testing.T) {
		t.Parallel()
		g := nuevo()
		if err := g.AgregarArticulo(domain.AgregarArticuloParams{Description: "cómoda"}, actor("juan"), fixed); err != nil {
			t.Fatalf("AgregarArticulo: %v", err)
		}
		a := g.ArticulosForRepo()[0]
		if err := g.AvanzarArticulo(a.ID(), domain.EtapaRecolectado, actor("juan"), fixed); err != nil {
			t.Fatalf("recolectar: %v", err)
		}
		if a.Etapa() != domain.EtapaRecolectado || g.Estado() != domain.EstadoFolioEnProceso {
			t.Errorf("etapa = %s estado = %s", a.Etapa(), g.Estado())
		}
		if err := g.AgregarArticulo(domain.AgregarArticuloParams{Description: "mesa"}, actor("juan"), fixed); err != nil {
			t.Errorf("agregar con el folio en proceso: %v", err)
		}
	})
	t.Run("iniciar proceso y programar recolección", func(t *testing.T) {
		t.Parallel()
		g := nuevo()
		if err := g.AgregarArticulo(domain.AgregarArticuloParams{Description: "cómoda"}, actor("juan"), fixed); err != nil {
			t.Fatal(err)
		}
		a := g.ArticulosForRepo()[0]
		if err := g.IniciarProceso(actor("juan"), fixed); err != nil {
			t.Fatalf("IniciarProceso: %v", err)
		}
		if err := g.AvanzarArticulo(a.ID(), domain.EtapaPendienteRecoleccion, actor("juan"), fixed); err != nil {
			t.Fatalf("pendiente_recoleccion: %v", err)
		}
	})
	t.Run("cancelar", func(t *testing.T) {
		t.Parallel()
		g := nuevo()
		if err := g.Cancelar("el cliente desistió", actor("juan"), fixed); err != nil {
			t.Fatalf("Cancelar: %v", err)
		}
	})
}

// TestPorVincular_AccionesYSiguientePaso: the server is the source of truth for
// what the screens paint.
func TestPorVincular_AccionesYSiguientePaso(t *testing.T) {
	t.Parallel()
	g, arts := hidratarFolioConVenta(t, domain.OrigenFolioCliente, domain.EstadoFolioEnProceso, nil,
		articuloHidratado{etapa: domain.EtapaRecolectado})
	listadas := accionesFolioListadas(g)
	for _, want := range []domain.Accion{domain.AccionVincularVenta, domain.AccionAgregarArticulo, domain.AccionCancelar} {
		if !contiene(listadas, want) {
			t.Errorf("acciones = %v, falta %s", listadas, want)
		}
	}
	for _, no := range []domain.Accion{domain.AccionMarcarListoEntrega, domain.AccionEntregar, domain.AccionCerrar} {
		if contiene(listadas, no) {
			t.Errorf("acciones = %v, no debe traer %s sin venta", listadas, no)
		}
	}
	if paso, ok := domain.SiguientePasoFolio(g); !ok || paso.Accion != domain.AccionVincularVenta {
		t.Errorf("siguiente paso = %v %v, want vincular_venta", paso, ok)
	}
	if vacio, _ := hidratarFolioConVenta(t, domain.OrigenFolioCliente, domain.EstadoFolioAbierto, nil); true {
		if paso, ok := domain.SiguientePasoFolio(vacio); !ok || paso.Accion != domain.AccionAgregarArticulo {
			t.Errorf("sin artículos, siguiente paso = %v %v, want agregar_articulo", paso, ok)
		}
	}
	for _, a := range domain.AccionesDisponibles(g, arts[0]) {
		if a.Accion != domain.AccionAvanzarArticulo || a.EtapaDestino == nil {
			continue
		}
		t.Errorf("el artículo recolectado ofrece avanzar a %s sin venta", *a.EtapaDestino)
	}
	if p, ok := domain.SiguientePasoArticulo(g, arts[0]); ok {
		t.Errorf("siguiente paso del artículo = %v, want ninguno sin venta", p)
	}

	// An article still to collect keeps its next step and its two moves.
	g, arts = hidratarFolioConVenta(t, domain.OrigenFolioCliente, domain.EstadoFolioEnProceso, nil,
		articuloHidratado{etapa: domain.EtapaRegistrado})
	destinos := map[domain.Etapa]bool{}
	for _, a := range domain.AccionesDisponibles(g, arts[0]) {
		if a.EtapaDestino != nil {
			destinos[*a.EtapaDestino] = true
		}
	}
	if len(destinos) != 2 || !destinos[domain.EtapaPendienteRecoleccion] || !destinos[domain.EtapaRecolectado] {
		t.Errorf("destinos = %v, want pendiente_recoleccion y recolectado", destinos)
	}
	if p, ok := domain.SiguientePasoArticulo(g, arts[0]); !ok || p.Accion != domain.AccionAvanzarArticulo {
		t.Errorf("siguiente paso del artículo registrado = %v %v, want avanzar", p, ok)
	}

	// Once linked: no vincular_venta, and the usual next step.
	g, _ = hidratarFolioConVenta(t, domain.OrigenFolioCliente, domain.EstadoFolioEnProceso, nil,
		articuloHidratado{etapa: domain.EtapaRecolectado})
	if err := g.VincularVenta(paramsVincular(), actor("juan"), fixed); err != nil {
		t.Fatal(err)
	}
	if contiene(accionesFolioListadas(g), domain.AccionVincularVenta) {
		t.Error("un folio vinculado no ofrece vincular_venta")
	}
	if paso, ok := domain.SiguientePasoFolio(g); !ok || paso.Accion == domain.AccionVincularVenta {
		t.Errorf("siguiente paso vinculado = %v %v", paso, ok)
	}

	// A cancelled por-vincular folio offers neither.
	g, _ = hidratarFolioConVenta(t, domain.OrigenFolioCliente, domain.EstadoFolioCancelado, nil)
	if contiene(accionesFolioListadas(g), domain.AccionVincularVenta) {
		t.Error("un folio cancelado no ofrece vincular_venta")
	}
	if paso, ok := domain.SiguientePasoFolio(g); ok && paso.Accion == domain.AccionVincularVenta {
		t.Error("un folio cancelado no propone vincular_venta")
	}
}

func contiene(l []domain.Accion, a domain.Accion) bool {
	for _, x := range l {
		if x == a {
			return true
		}
	}
	return false
}

// TestAbrirGarantia_VentaFolioMuyLargoYEspacios: 20 characters fit, the text is
// trimmed.
func TestAbrirGarantia_VentaFolioLimite(t *testing.T) {
	t.Parallel()
	p := porVincularParams()
	p.VentaFolioCapturado = strings.Repeat("A", 20)
	if _, err := domain.AbrirGarantia(p); err != nil {
		t.Fatalf("20 caracteres: %v", err)
	}
	p.VentaFolioCapturado = strings.Repeat("A", 21)
	if _, err := domain.AbrirGarantia(p); !errors.Is(err, domain.ErrVentaFolioMuyLargo) {
		t.Fatalf("21 caracteres: want ErrVentaFolioMuyLargo, got %v", err)
	}
}

// abrirPorVincularReal opens a cliente folio without a sale and walks it the
// way the phone does, with no hydration shortcut: add an article, start the
// process and collect it.
func abrirPorVincularReal(t *testing.T) (*domain.Garantia, *domain.Articulo) {
	t.Helper()
	g, err := domain.AbrirGarantia(porVincularParams())
	if err != nil {
		t.Fatal(err)
	}
	clave := domain.AgregarArticuloParams{Clave: "SALA", Description: "sala rota"}
	if err := g.AgregarArticulo(clave, actor("juan"), fixed); err != nil {
		t.Fatal(err)
	}
	art := g.ArticulosForRepo()[0]
	if err := g.IniciarProceso(actor("juan"), fixed); err != nil {
		t.Fatal(err)
	}
	if err := g.AvanzarArticulo(art.ID(), domain.EtapaRecolectado, actor("juan"), fixed); err != nil {
		t.Fatal(err)
	}
	return g, art
}

// TestPorVincular_RecolectarMoverCancelar_CaminoReal: collecting leaves the
// article en_transito, which blocks Cancelar (R5). Without a sale the office
// must still be able to move it back and void the folio, or a folio whose sale
// never turns up could never close.
func TestPorVincular_RecolectarMoverCancelar_CaminoReal(t *testing.T) {
	t.Parallel()
	g, art := abrirPorVincularReal(t)
	if art.Ubicacion() != domain.UbicacionEnTransito {
		t.Fatalf("ubicación tras recolectar = %s, want en_transito", art.Ubicacion())
	}
	if err := g.Cancelar("no apareció la venta", actor("juan"), fixed); !errors.Is(err, domain.ErrFolioConArticuloFuera) {
		t.Fatalf("Cancelar con el artículo en tránsito = %v, want R5", err)
	}
	ofrece := false
	for _, a := range domain.AccionesDisponibles(g, art) {
		ofrece = ofrece || a.Accion == domain.AccionMoverArticulo
	}
	if !ofrece {
		t.Error("el artículo no ofrece mover_articulo sin venta")
	}
	if err := g.MoverArticulo(art.ID(), domain.UbicacionAlmacenRevision, actor("juan"), fixed); err != nil {
		t.Fatalf("MoverArticulo sin venta: %v", err)
	}
	if err := g.Cancelar("no apareció la venta", actor("juan"), fixed); err != nil {
		t.Fatalf("Cancelar tras mover: %v", err)
	}
}

// TestVentaFolioCapturado_PrefijoFijo pins the stored prefix: the captured
// text of every folio already opened is read back by it, so changing it would
// silently erase the field on those folios.
func TestVentaFolioCapturado_PrefijoFijo(t *testing.T) {
	t.Parallel()
	const guardada = "Folio de venta capturado en el teléfono: S-0099"
	if got := domain.VentaFolioDeDescripcion(guardada); got != "S-0099" {
		t.Errorf("lee %q de una descripción ya guardada, want S-0099", got)
	}
	p := porVincularParams()
	p.VentaFolioCapturado = "S-0099"
	g, err := domain.AbrirGarantia(p)
	if err != nil {
		t.Fatal(err)
	}
	if d := g.EventosPendientesForRepo()[0].Description(); d != guardada {
		t.Errorf("descripción = %q, want %q", d, guardada)
	}
}
