package app

import (
	"context"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// AplicarUbicacionTardia fills in the location of a visit that was stored at
// 0,0 because the phone had no fix when it captured it (E-VIS-113, E-VIS-114).
//
// Rules, all enforced by the repo's single conditional UPDATE:
//   - Only a visit still at 0,0 is changed. A visit that already has a
//     location is returned untouched, so a retry (or a second phone sending
//     a different fix) can never move a stored location.
//   - Nothing else about the visit changes and no row is created: an unknown
//     id answers visita_not_found, never an insert.
//   - Idempotent: the same call twice leaves the same row.
func (s *Service) AplicarUbicacionTardia(ctx context.Context, id uuid.UUID, lat, lng float64) (*domain.Visita, error) {
	if err := domain.ValidarUbicacionTardia(lat, lng); err != nil {
		return nil, err
	}
	if _, err := s.repo.AplicarUbicacion(ctx, id, lat, lng); err != nil {
		return nil, err
	}
	return s.repo.FindByID(ctx, id)
}
