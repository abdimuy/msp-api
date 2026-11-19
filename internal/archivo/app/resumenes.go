package app

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/archivo"
)

// Resumenes returns contract summaries for the given sale IDs.
func (s *Service) Resumenes(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]archivo.Resumen, error) {
	if len(ids) == 0 {
		return map[uuid.UUID]archivo.Resumen{}, nil
	}
	ventas, err := s.reader.Resumenes(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("archivo: resumenes: %w", err)
	}
	out := make(map[uuid.UUID]archivo.Resumen, len(ventas))
	for id, v := range ventas {
		out[id] = archivo.ResumenDe(v, CapturadaPor(v))
	}
	return out, nil
}
