//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// VisitaExistente es una fila de GET /visitas/by-ids?detalle=1 (spec §5.2.4):
// la visita con sus bloques y sus fotos confirmadas con archivo en disco
// (las mismas que GET /visitas/{id}, E-VIS-022).
type VisitaExistente struct {
	Visita    *domain.Visita
	ImagenIDs []uuid.UUID
}

// VisitasExistentesConDetalle responde "¿tienes lo que subí, y completo?":
// de los ids pedidos, solo los que existen, ordenados por id como texto. No es
// uno de los tres canales de I4 (sin zona, Ruling B). Una consulta por id
// existente (≤ maxIDsPorRequest = 100): es el reconciliador, no la bajada.
func (s *Service) VisitasExistentesConDetalle(ctx context.Context, ids []uuid.UUID) ([]VisitaExistente, error) {
	existentes, err := s.repo.FindExistingIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(existentes, func(a, b uuid.UUID) int { return strings.Compare(a.String(), b.String()) })
	out := make([]VisitaExistente, 0, len(existentes))
	for _, id := range existentes {
		v, imgs, err := s.ObtenerVisitaConImagenIDs(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, VisitaExistente{Visita: v, ImagenIDs: imgs})
	}
	return out, nil
}
