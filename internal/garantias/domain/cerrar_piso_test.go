package domain_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// These tests pin the owner's decision (2026-12): a piso folio is never
// delivered — its articles are already back in the inventory — so it closes
// straight from listo_entrega, with no justification, no GPS and no delivery
// audit. A cliente folio keeps listo_entrega → entregado → cerrado.

// folioPisoListo rebuilds a piso folio in listo_entrega with its article
// reinstated, the shape MarcarListoEntrega leaves.
func folioPisoListo(t *testing.T) *domain.Garantia {
	t.Helper()
	g, _ := hidratarFolio(t, hidratarParams{
		origen: domain.OrigenFolioPiso, estado: domain.EstadoFolioListoEntrega,
		etapa: domain.EtapaReingresadoInventario, ubicacion: domain.UbicacionAlmacenRevision,
	})
	return g
}

// TestCerrar_PisoIgnoraLaAuditoria: even with points that would be a
// deviation on a cliente folio, a piso folio closes without a justification
// and its folio_cerrado records no_aplica with no distance.
func TestCerrar_PisoIgnoraLaAuditoria(t *testing.T) {
	t.Parallel()
	g := folioPisoListo(t)
	entrega := puntoGPS(0)
	if err := g.Cerrar(&entrega, []domain.PuntoGPS{puntoGPS(5000)}, "", actor("juan"), fixed); err != nil {
		t.Fatalf("Cerrar piso: %v", err)
	}
	if g.Estado() != domain.EstadoFolioCerrado || g.CerradoEn() == nil || !g.CerradoEn().Equal(fixed) {
		t.Fatalf("estado/cerradoEn = %q/%v, want cerrado/%v", g.Estado(), g.CerradoEn(), fixed)
	}
	e := lastEvent(t, g)
	if e.Tipo() != domain.TipoEventoFolioCerrado || e.AuditoriaGPS() == nil ||
		*e.AuditoriaGPS() != domain.AuditoriaGPSNoAplica || e.DistanciaEntregaM() != nil || e.Description() != "" {
		t.Fatalf("evento %q auditoría=%v distancia=%v desc=%q, want folio_cerrado no_aplica sin distancia",
			e.Tipo(), e.AuditoriaGPS(), e.DistanciaEntregaM(), e.Description())
	}
}

// TestCerrar_PisoGuardaLaJustificacionQueLlega: a justification sent anyway is
// kept, normalized, as on a cliente folio.
func TestCerrar_PisoGuardaLaJustificacionQueLlega(t *testing.T) {
	t.Parallel()
	g := folioPisoListo(t)
	if err := g.Cerrar(nil, nil, "  se revisó en tienda  ", actor("juan"), fixed); err != nil {
		t.Fatalf("Cerrar piso: %v", err)
	}
	if got := lastEvent(t, g).Description(); got != "se revisó en tienda" {
		t.Fatalf("description = %q", got)
	}
}

// TestCerrar_PisoRechazaArticuloSinReingresar: regla 1 as a defence, now on
// Cerrar. A hydrated inconsistent piso folio with an article still in
// listo_entrega is refused, or R4 would strand that article once cerrado.
func TestCerrar_PisoRechazaArticuloSinReingresar(t *testing.T) {
	t.Parallel()
	g, a := hidratarFolio(t, hidratarParams{
		origen: domain.OrigenFolioPiso, estado: domain.EstadoFolioListoEntrega,
		etapa: domain.EtapaListoEntrega, ubicacion: domain.UbicacionAlmacenRevision,
	})
	pendientes := countPending(g)
	if err := g.Cerrar(nil, nil, "", actor("juan"), fixed); !errors.Is(err, domain.ErrArticuloPisoSinReingresar) {
		t.Fatalf("want ErrArticuloPisoSinReingresar, got %v", err)
	}
	if g.Estado() != domain.EstadoFolioListoEntrega || g.CerradoEn() != nil || a.Etapa() != domain.EtapaListoEntrega ||
		countPending(g) != pendientes {
		t.Fatalf("mutación pese al rechazo")
	}
}

// TestCerrar_ClienteListoEntregaSigueRechazado: the shortcut is piso only. A
// cliente folio in listo_entrega still has to be delivered first.
func TestCerrar_ClienteListoEntregaSigueRechazado(t *testing.T) {
	t.Parallel()
	g, _ := hidratarFolio(t, hidratarParams{
		origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioListoEntrega,
		etapa: domain.EtapaListoEntrega, ubicacion: domain.UbicacionAlmacenRevision,
	})
	pendientes := countPending(g)
	if err := g.Cerrar(nil, nil, "", actor("juan"), fixed); !errors.Is(err, domain.ErrTransicionEstadoNoPermitida) {
		t.Fatalf("want ErrTransicionEstadoNoPermitida, got %v", err)
	}
	if g.Estado() != domain.EstadoFolioListoEntrega || countPending(g) != pendientes {
		t.Fatalf("mutación pese al rechazo")
	}
}

// TestCerrar_PisoFueraDeListoEntrega: a piso folio still in process closes
// neither.
func TestCerrar_PisoFueraDeListoEntrega(t *testing.T) {
	t.Parallel()
	for _, estado := range []domain.EstadoFolio{domain.EstadoFolioAbierto, domain.EstadoFolioEnProceso} {
		g, _ := hidratarFolio(t, hidratarParams{
			origen: domain.OrigenFolioPiso, estado: estado,
			etapa: domain.EtapaReingresadoInventario, ubicacion: domain.UbicacionAlmacenRevision,
		})
		if err := g.Cerrar(nil, nil, "", actor("juan"), fixed); !errors.Is(err, domain.ErrTransicionEstadoNoPermitida) {
			t.Errorf("%s: want ErrTransicionEstadoNoPermitida, got %v", estado, err)
		}
	}
}

// TestEntregar_PisoRechazadoEnCualquierEstado: the refusal is about the
// origin, so it is the same clear error whatever the state.
func TestEntregar_PisoRechazadoEnCualquierEstado(t *testing.T) {
	t.Parallel()
	for _, estado := range domain.EstadosFolio() {
		g, _ := hidratarFolio(t, hidratarParams{
			origen: domain.OrigenFolioPiso, estado: estado,
			etapa: domain.EtapaReingresadoInventario, ubicacion: domain.UbicacionAlmacenRevision,
		})
		if err := g.Entregar("", actorEntrega("juan"), fixed); !errors.Is(err, domain.ErrFolioPisoSinEntrega) {
			t.Errorf("%s: want ErrFolioPisoSinEntrega, got %v", estado, err)
		}
	}
}

// TestAccionesFolio_PisoVsCliente: in listo_entrega a piso folio offers cerrar
// and never entregar; a cliente folio offers entregar and never cerrar.
func TestAccionesFolio_PisoVsCliente(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre string
		origen domain.OrigenFolio
		arts   []articuloHidratado
		want   []domain.Accion
	}{
		{
			"piso_reingresado", domain.OrigenFolioPiso,
			[]articuloHidratado{{etapa: domain.EtapaReingresadoInventario, ubicacion: domain.UbicacionAlmacenRevision}},
			[]domain.Accion{domain.AccionCerrar},
		},
		{
			"piso_standby_y_reingresado", domain.OrigenFolioPiso,
			[]articuloHidratado{
				{etapa: domain.EtapaStandby, ubicacion: domain.UbicacionAlmacenRevision},
				{rol: domain.RolArticuloReemplazo, etapa: domain.EtapaReingresadoInventario, ubicacion: domain.UbicacionAlmacenRevision},
			},
			[]domain.Accion{domain.AccionCerrar},
		},
		{
			"cliente_listo", domain.OrigenFolioCliente,
			[]articuloHidratado{{etapa: domain.EtapaListoEntrega, ubicacion: domain.UbicacionAlmacenRevision}},
			[]domain.Accion{domain.AccionEntregar},
		},
	}
	for _, c := range casos {
		g, _ := hidratarFolioCon(t, c.origen, domain.EstadoFolioListoEntrega, c.arts...)
		if got := accionesFolioListadas(g); !slices.Equal(got, c.want) {
			t.Errorf("%s: got %v, want %v", c.nombre, got, c.want)
		}
		for _, a := range domain.AccionesDisponiblesFolio(g) {
			if a.Accion == domain.AccionCerrar && a.Etiqueta != "Cerrar garantía" {
				t.Errorf("%s: etiqueta de cerrar = %q", c.nombre, a.Etiqueta)
			}
		}
	}
}

// TestSeguimiento_PisoListoEntrega: the read model sends a piso folio in
// listo_entrega to the office's close: next step cerrar, view por_cerrar, app
// group en_oficina (the cobrador never delivers it) and Cerrado as the
// current milestone. A cliente folio is unchanged.
func TestSeguimiento_PisoListoEntrega(t *testing.T) {
	t.Parallel()
	ahora := fixed.Add(24 * time.Hour)

	s := domain.CalcularSeguimiento(folioPisoListo(t), nil, ahora)
	if s.SiguientePaso == nil || s.SiguientePaso.Accion != domain.AccionCerrar || s.SiguientePaso.Etiqueta != "Cerrar garantía" {
		t.Errorf("siguiente paso piso = %+v, want cerrar", s.SiguientePaso)
	}
	if s.Vista == nil || *s.Vista != domain.VistaPorCerrar {
		t.Errorf("vista piso = %v, want por_cerrar", s.Vista)
	}
	if s.GrupoApp != domain.GrupoAppEnOficina {
		t.Errorf("grupo app piso = %q, want en_oficina", s.GrupoApp)
	}
	if n := len(s.Hitos); n == 0 || s.Hitos[n-1].Codigo != domain.TipoEventoFolioCerrado.String() ||
		s.Hitos[n-1].Fecha != nil {
		t.Errorf("último hito piso = %+v, want Cerrado sin fecha", s.Hitos)
	}

	cliente, _ := hidratarFolio(t, hidratarParams{
		origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioListoEntrega,
		etapa: domain.EtapaListoEntrega, ubicacion: domain.UbicacionAlmacenRevision,
	})
	s = domain.CalcularSeguimiento(cliente, nil, ahora)
	if s.SiguientePaso == nil || s.SiguientePaso.Accion != domain.AccionEntregar {
		t.Errorf("siguiente paso cliente = %+v, want entregar", s.SiguientePaso)
	}
	if s.Vista == nil || *s.Vista != domain.VistaPorEntregar || s.GrupoApp != domain.GrupoAppPorEntregar {
		t.Errorf("vista/grupo cliente = %v/%q, want por_entregar/por_entregar", s.Vista, s.GrupoApp)
	}
	for _, h := range s.Hitos {
		if h.Codigo == domain.TipoEventoFolioCerrado.String() {
			t.Errorf("un folio de cliente listo para entrega todavía no muestra Cerrado: %+v", s.Hitos)
		}
	}
}

// TestSeguimiento_PisoCerradoSinEntrega: a piso folio closed straight from
// listo_entrega has no folio_entregado; the read model still places it in the
// terminado group, step 5, no view, and Cerrado done with its date.
func TestSeguimiento_PisoCerradoSinEntrega(t *testing.T) {
	t.Parallel()
	g := folioPisoListo(t)
	if err := g.Cerrar(nil, nil, "", actor("juan"), fixed); err != nil {
		t.Fatalf("Cerrar: %v", err)
	}
	s := domain.CalcularSeguimiento(g, g.EventosPendientesForRepo(), fixed.Add(time.Hour))
	if s.GrupoApp != domain.GrupoAppTerminado || s.Vista != nil || s.PasoApp == nil || s.PasoApp.Numero != 5 || s.Fase != 5 {
		t.Errorf("grupo/vista/paso/fase = %q/%v/%v/%d", s.GrupoApp, s.Vista, s.PasoApp, s.Fase)
	}
	n := len(s.Hitos)
	if n == 0 || s.Hitos[n-1].Codigo != domain.TipoEventoFolioCerrado.String() ||
		s.Hitos[n-1].Estado != domain.EstadoPasoHecho || s.Hitos[n-1].Fecha == nil {
		t.Errorf("último hito = %+v, want Cerrado hecho con fecha", s.Hitos)
	}
}
