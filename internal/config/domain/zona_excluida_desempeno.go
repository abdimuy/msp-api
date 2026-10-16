package domain

import (
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// ZonaExcluidaDesempeno es una fila de MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS.
type ZonaExcluidaDesempeno struct {
	ZonaID     int
	ZonaNombre string // resuelto de ZONAS_CLIENTES al listar; vacío al crear
	CreatedAt  time.Time
	CreatedBy  uuid.UUID
}

// ErrZonaExcluidaInvalida se devuelve cuando la zona ≤ 0 o el administrador no es válido.
var ErrZonaExcluidaInvalida = apperror.NewValidation(
	"config_zona_excluida_invalida",
	"la zona o el usuario de la exclusión no son válidos",
)

// NuevaZonaExcluidaDesempeno valida y fija CreatedAt desde Go (CLAUDE.md §1).
func NuevaZonaExcluidaDesempeno(zonaID int, por uuid.UUID, ahora time.Time) (ZonaExcluidaDesempeno, error) {
	if zonaID <= 0 || por == uuid.Nil {
		return ZonaExcluidaDesempeno{}, ErrZonaExcluidaInvalida
	}
	return ZonaExcluidaDesempeno{ZonaID: zonaID, CreatedAt: ahora.UTC(), CreatedBy: por}, nil
}
