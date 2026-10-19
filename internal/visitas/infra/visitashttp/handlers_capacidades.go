//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp

import (
	"context"

	"github.com/abdimuy/msp-api/internal/auth"
)

// ContratoVisitas es la versión del contrato de visitas que este servidor
// habla: 3 = el cuerpo acepta los cinco campos del compromiso y la lectura los
// devuelve (spec §5.2). Un servidor viejo no tiene esta ruta (404 = contrato 2).
const ContratoVisitas = 3

// Capacidades handles GET /visitas/capacidades (spec §5.2.1). El teléfono lo
// consulta al abrir sesión y cada 6 h, y SOLO si contrato >= 3 && compromisos
// manda los campos nuevos. Mismo permiso que escribir una visita.
func (h *Handlers) Capacidades(ctx context.Context, _ *CapacidadesInput) (*CapacidadesOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermCobranzaVerPagos); err != nil {
		return nil, err
	}
	return &CapacidadesOutput{Body: CapacidadesDTO{Contrato: ContratoVisitas, Compromisos: h.compromisos}}, nil
}

var _ func(context.Context, *CapacidadesInput) (*CapacidadesOutput, error) = (*Handlers)(nil).Capacidades
