// Package app contains the use cases of the garantias module.
package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// CerrarCmd contains input to seal a folio: a delivered cliente folio, or a
// piso folio in listo_entrega.
//
// JustificacionDesvio is the explanation the operator writes when the delivery
// GPS is farther from the pickup than the threshold of spec §4.1. The domain
// only demands it when the audit found a deviation (never on a piso folio);
// when it does not, a provided one is stored anyway.
type CerrarCmd struct {
	GarantiaID          uuid.UUID
	JustificacionDesvio string
	ClaveIdempotencia   string
	DeviceCreatedAt     time.Time
	GPSLat              *float64
	GPSLon              *float64
}

// Cerrar seals a folio as cerrado. With the folio locked it reads the
// timeline and hands the domain the delivery point and the pickups; the
// distance, the outcome and the justification live in the domain (D3). The
// domain rejects a cliente folio that is not entregado, and a piso folio that
// is not listo_entrega, with ErrTransicionEstadoNoPermitida. A piso folio has
// no delivery: the domain ignores the points and records no_aplica, so this
// path needs no folio_entregado event.
func (s *Service) Cerrar(ctx context.Context, cmd CerrarCmd) (*domain.Garantia, error) {
	huella := huellaDe(cmd)
	return s.ejecutarFolio(ctx, cmd.GarantiaID, domain.PermisoCerrar,
		actorDe(cmd.ClaveIdempotencia, cmd.DeviceCreatedAt, cmd.GPSLat, cmd.GPSLon, huella),
		huella,
		func(ctx context.Context, g *domain.Garantia, actor domain.ActorParams) error {
			eventos, err := s.eventos.ListarPorGarantia(ctx, g.ID())
			if err != nil {
				return err
			}
			entrega, recolecciones := puntosDeAuditoria(eventos)
			return g.Cerrar(entrega, recolecciones, cmd.JustificacionDesvio, actor, s.clock.Now())
		})
}

// puntosDeAuditoria extracts the points the delivery audit needs from the
// timeline: the GPS of the last folio_entregado and the GPS of every
// etapa_avanzada that reached recolectado. An event without both coordinates
// contributes nothing — half a position is not a place.
func puntosDeAuditoria(eventos []*domain.Evento) (*domain.PuntoGPS, []domain.PuntoGPS) {
	var entrega *domain.PuntoGPS
	var recolecciones []domain.PuntoGPS
	for _, e := range eventos {
		lat, lon := e.GPSLat(), e.GPSLon()
		if lat == nil || lon == nil {
			continue
		}
		punto := domain.PuntoGPS{Lat: *lat, Lon: *lon}
		// if/else if y no switch: mismo motivo que revisarClave, la cobertura
		// de un `case` no cubre la condición para gremlins v0.6.0.
		if e.Tipo() == domain.TipoEventoFolioEntregado {
			entrega = &punto
		} else if e.Tipo() == domain.TipoEventoEtapaAvanzada &&
			e.EtapaHasta() != nil && *e.EtapaHasta() == domain.EtapaRecolectado {
			recolecciones = append(recolecciones, punto)
		}
	}
	return entrega, recolecciones
}
