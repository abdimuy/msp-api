package outbound

import "context"

// CobradoresRepo reads the names of Microsip's cobradores catalog
// (COBRADORES.NOMBRE) to say who attended a tarea on the desktop (plan P3
// Tarea 5, E-VIS-101). READ ONLY. An id absent from the catalog is absent
// from the map.
type CobradoresRepo interface {
	NombresDeCobradores(ctx context.Context, ids []int) (map[int]string, error)
}
