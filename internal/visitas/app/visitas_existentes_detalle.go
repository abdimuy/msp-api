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
// uno de los tres canales de I4 (sin zona, Ruling B).
//
// En lote (E-VIS-050): una lectura de visitas y una de fotos, cada una con
// IN (...) en tandas de hasta 100, en lugar de dos lecturas por id (201 para
// 100 ids, medido). Las fotos pasan por imagenIDsConArchivo, la misma regla
// que GET /visitas/{id}; la salida es la misma byte a byte
// (TestHTTP_ByIDs_ConDetalleIgualALaDeUnaConsultaPorID_EVIS050).
func (s *Service) VisitasExistentesConDetalle(ctx context.Context, ids []uuid.UUID) ([]VisitaExistente, error) {
	if s.imagenes == nil || s.storage == nil {
		return nil, errLecturaImagenesSinConfigurar
	}
	visitas, err := s.repo.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	slices.SortFunc(visitas, func(a, b *domain.Visita) int { return strings.Compare(a.ID().String(), b.ID().String()) })
	encontradas := make([]uuid.UUID, 0, len(visitas))
	for _, v := range visitas {
		encontradas = append(encontradas, v.ID())
	}
	fotos, err := s.imagenes.ListImagenesDeVisitas(ctx, encontradas)
	if err != nil {
		return nil, err
	}
	out := make([]VisitaExistente, 0, len(visitas))
	for _, v := range visitas {
		conArchivo, err := s.imagenIDsConArchivo(ctx, v.ID(), fotos[v.ID()])
		if err != nil {
			return nil, err
		}
		out = append(out, VisitaExistente{Visita: v, ImagenIDs: conArchivo})
	}
	return out, nil
}
