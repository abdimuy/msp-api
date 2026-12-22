package domain_test

import (
	"errors"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// TestEntregar covers R9: the delivery needs the agent GPS, only listo_entrega
// articles move (one event each, plus the folio one), and a standby article is
// left alone.
func TestEntregar(t *testing.T) {
	t.Parallel()

	t.Run("cliente_entrega_solo_listo_entrega", func(t *testing.T) {
		t.Parallel()
		// One article ready to deliver and one in standby: only the first
		// moves, so the folio closes with the original still in standby (§3.2).
		g, arts := hidratarFolioCon(t, domain.OrigenFolioCliente, domain.EstadoFolioListoEntrega,
			articuloHidratado{etapa: domain.EtapaListoEntrega, ubicacion: domain.UbicacionTaller},
			articuloHidratado{etapa: domain.EtapaStandby, ubicacion: domain.UbicacionTaller},
		)
		listo, standby := arts[0], arts[1]

		pendientes := g.EventosPendientesCount()
		if err := g.Entregar(firmaPrueba, actorEntrega("juan"), fixed); err != nil {
			t.Fatalf("Entregar: %v", err)
		}

		if g.Estado() != domain.EstadoFolioEntregado {
			t.Fatalf("estado = %q, want entregado", g.Estado())
		}
		if listo.Etapa() != domain.EtapaEntregado || listo.Ubicacion() != domain.UbicacionEntregado {
			t.Fatalf("artículo listo_entrega no se entregó: %q/%q", listo.Etapa(), listo.Ubicacion())
		}
		if standby.Etapa() != domain.EtapaStandby || standby.Ubicacion() != domain.UbicacionTaller {
			t.Fatalf("el artículo en standby se tocó: %q/%q", standby.Etapa(), standby.Ubicacion())
		}
		// Exactly two events: one per delivered article plus the folio one.
		if got := g.EventosPendientesCount() - pendientes; got != 2 {
			t.Fatalf("eventos encolados = %d, want 2", got)
		}
		if e := eventoDeArticulo(t, g, listo.ID()); e.Tipo() != domain.TipoEventoEtapaAvanzada {
			t.Fatalf("evento del artículo = %q, want etapa_avanzada", e.Tipo())
		}
		if e := lastEvent(t, g); e.Tipo() != domain.TipoEventoFolioEntregado {
			t.Fatalf("último evento = %q, want folio_entregado", e.Tipo())
		}
	})

	t.Run("piso_se_rechaza", func(t *testing.T) {
		t.Parallel()
		// A piso folio is never delivered (owner's decision, 2026-12): its
		// articles are already back in the inventory and it closes straight
		// from listo_entrega. Entregar is refused whatever its articles hold,
		// and nothing moves.
		for _, etapa := range []domain.Etapa{domain.EtapaReingresadoInventario, domain.EtapaListoEntrega} {
			g, a := hidratarFolio(t, hidratarParams{
				origen:    domain.OrigenFolioPiso,
				estado:    domain.EstadoFolioListoEntrega,
				etapa:     etapa,
				ubicacion: domain.UbicacionAlmacenRevision,
			})
			pendientes := g.EventosPendientesCount()
			err := g.Entregar(firmaPrueba, actorEntrega("juan"), fixed)
			if !errors.Is(err, domain.ErrFolioPisoSinEntrega) {
				t.Fatalf("%s: want ErrFolioPisoSinEntrega, got %v", etapa, err)
			}
			if g.Estado() != domain.EstadoFolioListoEntrega {
				t.Fatalf("%s: estado mutado: %q", etapa, g.Estado())
			}
			if a.Etapa() != etapa || a.Ubicacion() != domain.UbicacionAlmacenRevision {
				t.Fatalf("%s: artículo mutado: %q/%q", etapa, a.Etapa(), a.Ubicacion())
			}
			if g.EventosPendientesCount() != pendientes || len(g.ImagenesPendientesForRepo()) != 0 {
				t.Fatalf("%s: evento o firma encolados pese al rechazo", etapa)
			}
		}
	})

	t.Run("sin_gps", func(t *testing.T) {
		t.Parallel()
		// D7: la ubicación ya no es obligatoria. La entrega se guarda sin
		// coordenadas y el evento queda sin GPS, que es lo que la auditoría
		// del cierre lee como "sin ubicación".
		g, a := hidratarFolio(t, hidratarParams{
			origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioListoEntrega,
			etapa: domain.EtapaListoEntrega,
		})
		if err := g.Entregar(firmaPrueba, actor("juan"), fixed); err != nil {
			t.Fatalf("Entregar sin gps: %v", err)
		}
		if a.Etapa() != domain.EtapaEntregado || g.Estado() != domain.EstadoFolioEntregado {
			t.Fatalf("etapa/estado = %q/%q, want entregado/entregado", a.Etapa(), g.Estado())
		}
		e := lastEvent(t, g)
		if e.Tipo() != domain.TipoEventoFolioEntregado || e.GPSLat() != nil || e.GPSLon() != nil {
			t.Fatalf("evento %q con gps %v/%v, want folio_entregado sin gps", e.Tipo(), e.GPSLat(), e.GPSLon())
		}
	})

	t.Run("gps_a_medias", func(t *testing.T) {
		t.Parallel()
		// Media posición sigue sin ser una posición: se rechaza como gps
		// inválido, no se toma por "sin ubicación".
		g, a := hidratarFolio(t, hidratarParams{
			origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioListoEntrega,
			etapa: domain.EtapaListoEntrega,
		})
		lat := 19.4
		actor := domain.ActorParams{Usuario: "juan", ClaveIdempotencia: claveValida, DeviceCreatedAt: fixed, GPSLat: &lat}
		pendientes := g.EventosPendientesCount()
		if err := g.Entregar(firmaPrueba, actor, fixed); !errors.Is(err, domain.ErrEventoGPSInvalido) {
			t.Fatalf("want ErrEventoGPSInvalido, got %v", err)
		}
		if a.Etapa() != domain.EtapaListoEntrega || g.Estado() != domain.EstadoFolioListoEntrega || g.EventosPendientesCount() != pendientes {
			t.Fatalf("mutación/evento pese al rechazo")
		}
	})

	t.Run("estado_incorrecto", func(t *testing.T) {
		t.Parallel()
		g, _ := hidratarFolio(t, hidratarParams{
			origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEnProceso, etapa: domain.EtapaListoEntrega,
		})
		pendientes := g.EventosPendientesCount()
		err := g.Entregar(firmaPrueba, actorEntrega("juan"), fixed)
		if !errors.Is(err, domain.ErrTransicionEstadoNoPermitida) {
			t.Fatalf("want ErrTransicionEstadoNoPermitida, got %v", err)
		}
		if g.EventosPendientesCount() != pendientes {
			t.Fatalf("evento encolado pese al rechazo")
		}
	})

	t.Run("actor_invalido_con_listo_entrega", func(t *testing.T) {
		t.Parallel()
		// The per-article event validates the actor: a bad one fails before any
		// mutation.
		g, a := hidratarFolio(t, hidratarParams{
			origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioListoEntrega,
			etapa: domain.EtapaListoEntrega,
		})
		pendientes := g.EventosPendientesCount()
		malo := actorEntrega("")
		err := g.Entregar(firmaPrueba, malo, fixed)
		if !errors.Is(err, domain.ErrEventoUsuarioObligatorio) {
			t.Fatalf("want ErrEventoUsuarioObligatorio, got %v", err)
		}
		if a.Etapa() != domain.EtapaListoEntrega || g.Estado() != domain.EstadoFolioListoEntrega || g.EventosPendientesCount() != pendientes {
			t.Fatalf("mutación/evento pese al rechazo")
		}
	})

	t.Run("actor_invalido_sin_listo_entrega", func(t *testing.T) {
		t.Parallel()
		// With nothing to deliver (the only article waits in standby), the
		// folio event is the one that validates the actor.
		g, _ := hidratarFolio(t, hidratarParams{
			origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioListoEntrega,
			etapa: domain.EtapaStandby,
		})
		pendientes := g.EventosPendientesCount()
		err := g.Entregar(firmaPrueba, actorEntrega(""), fixed)
		if !errors.Is(err, domain.ErrEventoUsuarioObligatorio) {
			t.Fatalf("want ErrEventoUsuarioObligatorio, got %v", err)
		}
		if g.EventosPendientesCount() != pendientes {
			t.Fatalf("evento encolado pese al rechazo")
		}
	})
}
