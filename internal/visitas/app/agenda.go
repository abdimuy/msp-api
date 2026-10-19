//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas"
)

// ErrAgendaNoConfigurada indica que el servicio no tiene repositorio de agenda. Llega en
// P2 Tarea 11; hasta entonces AgendaDeZona responde esto y NUNCA una lista
// vacía, que el documento 1 leería como "ninguna cuenta tiene compromiso".
var ErrAgendaNoConfigurada = apperror.NewInternal(
	"visitas_agenda_no_configurada", "la agenda de visitas no está configurada",
)

// AgendaDeZona es la firma del acuerdo con el documento 1
// (visitas.AgendaReader). La implementación (DerivarCompromisos sobre el
// predicado de §5.4.2 y los pagos de la zona) es de la Tarea 11.
func (s *Service) AgendaDeZona(_ context.Context, _ int, _ string) ([]visitas.CompromisoVigente, error) {
	return nil, ErrAgendaNoConfigurada
}

var _ visitas.AgendaReader = (*Service)(nil)
