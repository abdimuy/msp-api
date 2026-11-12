//nolint:misspell // Spanish domain vocabulary by project convention.
package cobranzahttp

import (
	"context"

	"github.com/abdimuy/msp-api/internal/auth"
)

// DiaDeCobro maneja GET /cobranza/dia-de-cobro?zona=. Solo lectura, con el
// mismo permiso que /sync/ventas/zona.
func (h *Handlers) DiaDeCobro(ctx context.Context, in *DiaDeCobroInput) (*DiaDeCobroOutput, error) {
	if err := authorize(ctx, auth.PermCobranzaVerSaldos); err != nil {
		return nil, err
	}
	res, err := h.svc.DiaDeCobro(ctx, in.Zona)
	if err != nil {
		return nil, mapAppError(err)
	}
	return &DiaDeCobroOutput{Body: toDiaDeCobroBody(res)}, nil
}
