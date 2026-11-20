// Package outbound declara lo que el módulo semanas necesita de afuera.
package outbound

import (
	"context"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
)

// CalendarioRepo persiste el agregado CalendarioDeSemanas y su bitácora.
type CalendarioRepo interface {
	// Obtener devuelve el calendario completo (con todas sus semanas) o
	// domain.ErrCalendarNotFound.
	Obtener(ctx context.Context, uid string) (*domain.CalendarioDeSemanas, error)
	// Guardar escribe, en una sola transacción, las semanas, los eventos
	// pendientes y la fila del calendario con control de versión optimista
	// (UPDATE ... WHERE VERSION = VersionBase). Devuelve
	// domain.ErrCalendarVersionConflict si otro escritor se adelantó.
	Guardar(ctx context.Context, c *domain.CalendarioDeSemanas) error
	// Eventos devuelve la bitácora del usuario ordenada por SECUENCIA.
	Eventos(ctx context.Context, uid string) ([]*domain.EventoDeSemana, error)
	// BuscarEvento devuelve el evento con ese ID (idempotencia, I12) o
	// domain.ErrEventNotFound. Cualquier otro error significa que no se pudo
	// averiguar y no debe tomarse como "no existe".
	BuscarEvento(ctx context.Context, id uuid.UUID) (*domain.EventoDeSemana, error)
}
