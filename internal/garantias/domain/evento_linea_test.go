package domain_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// TestEtiquetaLinea_CubreTodoElCatalogo: every TipoEvento of the catalog has
// a non-empty timeline label of its own, none repeated and none saying
// "folio" (the app never does). Map coverage itself is pinned by
// TestEtiquetasEventoLinea_UnaPorTipo; an unknown type falls back to its
// catalog label.
func TestEtiquetaLinea_CubreTodoElCatalogo(t *testing.T) {
	t.Parallel()
	tipos := domain.TiposEvento()
	if len(tipos) < 19 {
		t.Fatalf("el catálogo trae %d tipos; la prueba no estaría recorriendo nada", len(tipos))
	}
	vistas := map[string]domain.TipoEvento{}
	for _, tipo := range tipos {
		got := tipo.EtiquetaLinea()
		if got == "" || got == tipo.String() {
			t.Errorf("%s sin etiqueta de línea (%q)", tipo, got)
		}
		if otro, ya := vistas[got]; ya {
			t.Errorf("%s y %s comparten la etiqueta %q", tipo, otro, got)
		}
		vistas[got] = tipo
		if strings.Contains(strings.ToLower(got), "folio") {
			t.Errorf("%s dice %q", tipo, got)
		}
	}
	desconocido := domain.TipoEvento("inventado")
	if desconocido.EtiquetaLinea() != desconocido.Etiqueta() {
		t.Fatalf("control: un tipo sin entrada debe caer en la etiqueta del catálogo")
	}
}

func eventoLinea(p domain.HydrateEventoParams) *domain.Evento {
	p.ID, p.GarantiaID = uuid.New(), uuid.New()
	p.CreatedAt, p.DeviceCreatedAt = dia, dia
	p.Usuario, p.ClaveIdempotencia = "Rubén Ortiz Medina", uuid.NewString()
	return domain.HydrateEvento(p)
}

// TestEtiquetaLinea_EtapaAvanzadaPorEtapa: a stage move is named by the stage
// it reached, in the words of the stage catalog.
func TestEtiquetaLinea_EtapaAvanzadaPorEtapa(t *testing.T) {
	t.Parallel()
	desde, hasta := domain.EtapaRecolectado, domain.EtapaEnRevision
	e := eventoLinea(domain.HydrateEventoParams{Tipo: domain.TipoEventoEtapaAvanzada, EtapaDesde: &desde, EtapaHasta: &hasta})
	if got := e.EtiquetaLinea(); got != "En revisión" {
		t.Fatalf("etiqueta = %q, want En revisión", got)
	}
	if got := e.DetalleLinea(nil); got != "Recolectado → En revisión" {
		t.Fatalf("detalle = %q", got)
	}
	sinEtapa := eventoLinea(domain.HydrateEventoParams{Tipo: domain.TipoEventoEtapaAvanzada})
	if got := sinEtapa.EtiquetaLinea(); got != "Etapa avanzada" {
		t.Fatalf("sin etapa = %q, want Etapa avanzada", got)
	}
}

// TestDetalleLinea: each piece the event carries, joined; nothing that repeats
// the description; empty when there is nothing useful.
func TestDetalleLinea(t *testing.T) {
	t.Parallel()
	motivo := domain.MotivoNoEntregaNoHabiaNadie
	rol := domain.RolDecisorCarpinteria
	uDesde, uHasta := domain.UbicacionAlmacenRevision, domain.UbicacionTaller
	misma := domain.EtapaEnRevision
	art := domain.HydrateArticulo(domain.HydrateArticuloParams{
		ID: uuid.New(), Rol: domain.RolArticuloOriginal, Description: "Sala modular Toscana",
		Etapa: domain.EtapaEnRevision, Ubicacion: domain.UbicacionAlmacenRevision,
	})
	casos := []struct {
		nombre string
		p      domain.HydrateEventoParams
		art    *domain.Articulo
		want   string
	}{
		{"no entregado", domain.HydrateEventoParams{Tipo: domain.TipoEventoEntregaFallida, Motivo: &motivo}, nil, "Motivo: No había nadie"},
		{"movido con quién decide", domain.HydrateEventoParams{
			Tipo: domain.TipoEventoArticuloMovido, UbicacionDesde: &uDesde, UbicacionHasta: &uHasta, RolDecisor: &rol,
		}, art, "Almacén de revisión → Taller · Decide: Carpintería · Artículo: Sala modular Toscana"},
		{"artículo igual a la descripción", domain.HydrateEventoParams{
			Tipo: domain.TipoEventoArticuloAgregado, Description: "Sala modular Toscana",
		}, art, ""},
		{"misma etapa no es movimiento", domain.HydrateEventoParams{
			Tipo: domain.TipoEventoNota, EtapaDesde: &misma, EtapaHasta: &misma,
		}, nil, ""},
		{"nada", domain.HydrateEventoParams{Tipo: domain.TipoEventoFolioAbierto}, nil, ""},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			if got := eventoLinea(c.p).DetalleLinea(c.art); got != c.want {
				t.Fatalf("detalle = %q, want %q", got, c.want)
			}
		})
	}
}
