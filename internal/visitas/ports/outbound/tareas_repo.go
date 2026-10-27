//nolint:misspell // vocabulario español por convención del proyecto.
package outbound

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// ErrTareaYaExiste is the internal signal of TareasRepo.Insertar when the id
// already exists in MSP_TAREAS_VISITA (unique violation). It never reaches
// the user: the service reads the stored tarea (Buscar) and answers 201 when
// MismoContenido, or domain.ErrTareaContenidoDistinto when not (spec §6.2).
var ErrTareaYaExiste = errors.New("visitas: la tarea ya existe")

// Digest is the inventory of the tareas download of one zona: every
// (ID, UPDATED_AT) under the mark upper, ordered by ID. The hash is computed
// by the app layer from these values with the same formatter the sync's
// items use, as for visitas.
type Digest struct {
	Entradas []EntradaInventario
}

// TareasRepo is the persistence of MSP_TAREAS_VISITA (plan P3 Tarea 4). The
// download by zona is TareasBajadaRepo; *visitasfb.Repo implements both.
type TareasRepo interface {
	// Insertar estampa CREATED_AT/UPDATED_AT en transacción; unique →
	// ErrTareaYaExiste (interno).
	Insertar(ctx context.Context, t *domain.Tarea) error
	Buscar(ctx context.Context, id uuid.UUID) (*domain.Tarea, error)
	// Cancelar: UPDATE … SET CANCELADA_AT=?, CANCELADA_BY=?, UPDATED_AT=?,
	// UPDATED_BY=? WHERE ID=? AND CANCELADA_AT IS NULL.
	Cancelar(ctx context.Context, id, por uuid.UUID) (bool, error)
	// VentaParaTarea: solo lectura; zona AL ASIGNAR (DA-9).
	VentaParaTarea(ctx context.Context, ventaID int) (clienteID, zonaID int, err error)
	ListarPorZona(ctx context.Context, zonaID int, desde time.Time) ([]*domain.Tarea, error)
}

// TareasBajadaRepo is the download of tareas by zona. Its four channels
// share ONE WHERE (the zona predicate plus UPDATED_AT <= upper), so for the
// same zona, desde and upper they deliver the same set (I4). upper is the
// safe mark, read by the caller BEFORE calling (E-VIS-061).
// SyncTareasPorZona returns up to limit rows ordered by (UPDATED_AT, ID);
// ask limit+1 to learn has_more.
type TareasBajadaRepo interface {
	SyncTareasPorZona(ctx context.Context, zonaID int, desde time.Time, cursor *time.Time, afterID *string, limit int, upper time.Time) ([]*domain.Tarea, error)
	DigestTareasZona(ctx context.Context, zonaID int, desde, upper time.Time) (Digest, error)
	IDsTareasZona(ctx context.Context, zonaID int, desde, upper time.Time, after string, limit int) ([]string, bool, error)
	ByIDsTareasZona(ctx context.Context, zonaID int, desde, upper time.Time, ids []string) ([]*domain.Tarea, error)
}
