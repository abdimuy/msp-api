package domain_test

import (
	"testing"
	"time"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// TestResumenCobradorDe_PorGrupo: each group of the app gives its tone and what
// the cobrador has to do; the step and its label are PasoApp's, out of five.
func TestResumenCobradorDe_PorGrupo(t *testing.T) {
	t.Parallel()
	desde := time.Date(2026, 12, 19, 16, 0, 0, 0, time.UTC)
	casos := []struct {
		nombre   string
		grupo    domain.GrupoApp
		paso     domain.PasoApp
		tono     domain.TonoCobrador
		teToca   string
		etiqueta string
	}{
		{
			"por recolectar", domain.GrupoAppPorRecolectar,
			domain.PasoApp{Numero: 1, Etiqueta: "Abierto"},
			domain.TonoCobradorTeToca, "Te toca recolectarlo", "Abierto",
		},
		{
			"recolectado", domain.GrupoAppEnOficina,
			domain.PasoApp{Numero: 2, Etiqueta: "Recolectado"},
			domain.TonoCobradorEnCurso, "", "Recolectado",
		},
		{
			"en la oficina", domain.GrupoAppEnOficina,
			domain.PasoApp{Numero: 3, Etiqueta: "En la oficina"},
			domain.TonoCobradorEnCurso, "", "En la oficina",
		},
		{
			"por entregar", domain.GrupoAppPorEntregar,
			domain.PasoApp{Numero: 4, Etiqueta: "Listo para entregar"},
			domain.TonoCobradorLista, "Te toca entregarla en tu visita", "Listo para entregar",
		},
		{
			"entregado", domain.GrupoAppTerminado,
			domain.PasoApp{Numero: 5, Etiqueta: "Entregado"},
			domain.TonoCobradorEnCurso, "", "Entregado",
		},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			paso := c.paso
			got := domain.ResumenCobradorDe(domain.Seguimiento{
				GrupoApp: c.grupo, PasoApp: &paso, EnFaseDesde: desde, DiasEnFase: 1,
			})
			want := domain.ResumenCobrador{
				Estado: c.grupo, Paso: c.paso.Numero, PasosTotal: 5, Etiqueta: c.etiqueta,
				Desde: desde, DiasEnFase: 1, Tono: c.tono, TeToca: c.teToca,
			}
			if got != want {
				t.Fatalf("ResumenCobradorDe = %+v, want %+v", got, want)
			}
		})
	}
}

// TestResumenCobradorDe_DetenidoManda: a stopped folio is atencion whatever
// its group, and still says what the cobrador has to do.
func TestResumenCobradorDe_DetenidoManda(t *testing.T) {
	t.Parallel()
	for _, grupo := range []domain.GrupoApp{
		domain.GrupoAppPorRecolectar, domain.GrupoAppEnOficina, domain.GrupoAppPorEntregar,
	} {
		got := domain.ResumenCobradorDe(domain.Seguimiento{GrupoApp: grupo, Detenido: true, DiasEnFase: 12})
		if got.Tono != domain.TonoCobradorAtencion || !got.Detenido || got.DiasEnFase != 12 {
			t.Fatalf("%s detenido: %+v, want tono atencion", grupo, got)
		}
	}
	if got := domain.ResumenCobradorDe(domain.Seguimiento{GrupoApp: domain.GrupoAppPorEntregar, Detenido: true}); got.TeToca != domain.TeTocaEntregar {
		t.Fatalf("te_toca = %q, want %q", got.TeToca, domain.TeTocaEntregar)
	}
}

// TestResumenCobradorDe_SinPaso: a folio with no step (cancelado) has paso 0
// and no label, never a made-up one.
func TestResumenCobradorDe_SinPaso(t *testing.T) {
	t.Parallel()
	got := domain.ResumenCobradorDe(domain.Seguimiento{GrupoApp: domain.GrupoAppTerminado})
	if got.Paso != 0 || got.Etiqueta != "" || got.PasosTotal != 5 || got.Tono != domain.TonoCobradorEnCurso {
		t.Fatalf("sin paso: %+v", got)
	}
}

// TestResumenCobradorDe_DesdeSeguimiento: over a real folio the band follows
// CalcularSeguimiento — GA-002781 at día 11 is en la oficina, paso 3, since
// it entered en_proceso on día 1, and detenido (the en_proceso threshold is
// 10 days).
func TestResumenCobradorDe_DesdeSeguimiento(t *testing.T) {
	t.Parallel()
	g, _, eventos := folioProveedor(t)
	got := domain.ResumenCobradorDe(domain.CalcularSeguimiento(g, eventos, enDia(11)))
	want := domain.ResumenCobrador{
		Estado: domain.GrupoAppEnOficina, Paso: 3, PasosTotal: 5, Etiqueta: "En la oficina",
		Desde: enDia(1), DiasEnFase: 10, Detenido: true, Tono: domain.TonoCobradorAtencion,
	}
	if got != want {
		t.Fatalf("ResumenCobradorDe = %+v, want %+v", got, want)
	}

	got = domain.ResumenCobradorDe(domain.CalcularSeguimiento(g, eventos, enDia(5)))
	if got.Tono != domain.TonoCobradorEnCurso || got.Detenido || got.DiasEnFase != 4 || got.TeToca != "" {
		t.Fatalf("día 5: %+v, want en_curso sin detener", got)
	}
}
