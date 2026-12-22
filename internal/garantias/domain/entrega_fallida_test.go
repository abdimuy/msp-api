package domain_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// TestMotivosNoEntrega_Catalogo pins the four reasons of the "No se pudo
// entregar" screen, their order and their labels: the app paints exactly these.
func TestMotivosNoEntrega_Catalogo(t *testing.T) {
	t.Parallel()
	want := []struct{ codigo, etiqueta string }{
		{"no_habia_nadie", "No había nadie"},
		{"no_lo_quiso_recibir", "No lo quiso recibir"},
		{"direccion_no_encontrada", "No encontré la dirección"},
		{"otro", "Otro motivo"},
	}
	got := domain.MotivosNoEntrega()
	if len(got) != len(want) {
		t.Fatalf("MotivosNoEntrega() = %v, want %d valores", got, len(want))
	}
	for i, w := range want {
		if got[i].String() != w.codigo || got[i].Etiqueta() != w.etiqueta {
			t.Errorf("[%d] = %q/%q, want %q/%q", i, got[i], got[i].Etiqueta(), w.codigo, w.etiqueta)
		}
		if len(w.codigo) > 28 {
			t.Errorf("%q no cabe en VARCHAR(28)", w.codigo)
		}
		parsed, err := domain.ParseMotivoNoEntrega(w.codigo)
		if err != nil || parsed != got[i] {
			t.Errorf("ParseMotivoNoEntrega(%q) = %q, %v", w.codigo, parsed, err)
		}
	}
	if _, err := domain.ParseMotivoNoEntrega("se_me_olvido"); !errors.Is(err, domain.ErrMotivoNoEntregaInvalido) {
		t.Errorf("motivo desconocido: want ErrMotivoNoEntregaInvalido, got %v", err)
	}
	if domain.MotivoNoEntrega("x").Etiqueta() != "x" {
		t.Errorf("un código desconocido debe devolverse como su propia etiqueta")
	}
	if domain.TipoEventoEntregaFallida.Etiqueta() != "No se pudo entregar" {
		t.Errorf("etiqueta del evento = %q", domain.TipoEventoEntregaFallida.Etiqueta())
	}
}

// TestRegistrarEntregaFallida_CaminoFeliz: the cobrador could not hand the
// article back. The folio stays in listo_entrega, the article does not move,
// and one folio-level event records the reason and the optional note.
func TestRegistrarEntregaFallida_CaminoFeliz(t *testing.T) {
	t.Parallel()
	g, a := folioListoParaEntregar(t)
	pendientes := g.EventosPendientesCount()

	err := g.RegistrarEntregaFallida(domain.MotivoNoEntregaNoHabiaNadie, "  la vecina dice que regresan el lunes ", actorEntrega("Ruben Ortiz"), fixed)
	if err != nil {
		t.Fatalf("RegistrarEntregaFallida: %v", err)
	}
	if g.Estado() != domain.EstadoFolioListoEntrega {
		t.Errorf("estado = %q, want listo_entrega (el folio sigue abierto)", g.Estado())
	}
	if a.Etapa() != domain.EtapaListoEntrega {
		t.Errorf("etapa = %q, want listo_entrega", a.Etapa())
	}
	if got := g.EventosPendientesCount() - pendientes; got != 1 {
		t.Fatalf("eventos = %d, want 1", got)
	}
	e := lastEvent(t, g)
	if e.Tipo() != domain.TipoEventoEntregaFallida {
		t.Errorf("tipo = %q, want entrega_fallida", e.Tipo())
	}
	if e.Motivo() == nil || *e.Motivo() != domain.MotivoNoEntregaNoHabiaNadie {
		t.Errorf("motivo = %v, want no_habia_nadie", e.Motivo())
	}
	if e.Description() != "la vecina dice que regresan el lunes" {
		t.Errorf("nota = %q, want normalizada", e.Description())
	}
	if e.ArticuloRef() != nil {
		t.Errorf("el evento es del folio, no de un artículo")
	}
	if !g.UpdatedAt().Equal(fixed) {
		t.Errorf("updated_at = %v, want %v", g.UpdatedAt(), fixed)
	}
}

// TestRegistrarEntregaFallida_SinNotaNiGPS: the note and the location are both
// optional on the screen.
func TestRegistrarEntregaFallida_SinNotaNiGPS(t *testing.T) {
	t.Parallel()
	g, _ := folioListoParaEntregar(t)
	if err := g.RegistrarEntregaFallida(domain.MotivoNoEntregaOtro, "", actor("Ruben Ortiz"), fixed); err != nil {
		t.Fatalf("RegistrarEntregaFallida: %v", err)
	}
	e := lastEvent(t, g)
	if e.Description() != "" || e.GPSLat() != nil {
		t.Errorf("nota/gps = %q/%v, want vacíos", e.Description(), e.GPSLat())
	}
}

// TestRegistrarEntregaFallida_Rechazos: only a cliente folio waiting to be
// delivered takes the fact; an unknown reason or an overlong note fails; every
// refusal leaves the aggregate untouched.
func TestRegistrarEntregaFallida_Rechazos(t *testing.T) {
	t.Parallel()
	casos := map[string]struct {
		origen domain.OrigenFolio
		estado domain.EstadoFolio
		etapa  domain.Etapa
		motivo domain.MotivoNoEntrega
		nota   string
		want   error
	}{
		"en_proceso": {
			domain.OrigenFolioCliente, domain.EstadoFolioEnProceso, domain.EtapaListoEntrega,
			domain.MotivoNoEntregaNoHabiaNadie, "", domain.ErrFolioNoAdmiteOperacion,
		},
		"entregado": {
			domain.OrigenFolioCliente, domain.EstadoFolioEntregado, domain.EtapaEntregado,
			domain.MotivoNoEntregaNoHabiaNadie, "", domain.ErrFolioNoAdmiteOperacion,
		},
		"piso": {
			// Un folio de piso no se entrega: se cierra desde listo_entrega.
			domain.OrigenFolioPiso, domain.EstadoFolioListoEntrega, domain.EtapaReingresadoInventario,
			domain.MotivoNoEntregaNoHabiaNadie, "", domain.ErrFolioPisoSinEntrega,
		},
		"motivo_desconocido": {
			domain.OrigenFolioCliente, domain.EstadoFolioListoEntrega, domain.EtapaListoEntrega,
			domain.MotivoNoEntrega("me_dio_flojera"), "", domain.ErrMotivoNoEntregaInvalido,
		},
		"nota_larga": {
			domain.OrigenFolioCliente, domain.EstadoFolioListoEntrega, domain.EtapaListoEntrega,
			domain.MotivoNoEntregaOtro, strings.Repeat("ñ", 501), domain.ErrNotaNoEntregaMuyLarga,
		},
	}
	for nombre, c := range casos {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			g, a := hidratarFolio(t, hidratarParams{origen: c.origen, estado: c.estado, etapa: c.etapa})
			pendientes := g.EventosPendientesCount()
			err := g.RegistrarEntregaFallida(c.motivo, c.nota, actor("Ruben Ortiz"), fixed)
			if !errors.Is(err, c.want) {
				t.Fatalf("want %v, got %v", c.want, err)
			}
			if g.Estado() != c.estado || a.Etapa() != c.etapa || g.EventosPendientesCount() != pendientes {
				t.Errorf("mutación pese al rechazo")
			}
		})
	}
}

// TestRegistrarEntregaFallida_NotaDe500: the boundary of the note fits.
func TestRegistrarEntregaFallida_NotaDe500(t *testing.T) {
	t.Parallel()
	g, _ := folioListoParaEntregar(t)
	if err := g.RegistrarEntregaFallida(domain.MotivoNoEntregaOtro, strings.Repeat("ñ", 500), actor("Ruben Ortiz"), fixed); err != nil {
		t.Fatalf("500 caracteres deben caber: %v", err)
	}
}
