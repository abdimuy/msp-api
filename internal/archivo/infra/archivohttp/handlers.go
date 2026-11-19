//nolint:misspell // archivo vocabulary is Spanish per project convention.
package archivohttp

import (
	"context"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/auth"
)

// Handlers serves the archivo endpoints.
type Handlers struct {
	svc *app.Service
}

// ObtenerVentaInput is the path input of the detail endpoint.
type ObtenerVentaInput struct {
	ID string `path:"id" format:"uuid" doc:"ID de la venta de archivo"`
}

// ObtenerVentaOutput wraps the detail body.
type ObtenerVentaOutput struct {
	Body ArchivoDetalleDTO
}

// ObtenerVenta returns the detail of one archived sale.
func (h *Handlers) ObtenerVenta(ctx context.Context, in *ObtenerVentaInput) (*ObtenerVentaOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermVentasVer); err != nil {
		return nil, err
	}
	// format:"uuid" guarantees the parse; Huma answers 422 otherwise.
	id := uuid.MustParse(in.ID)
	v, err := h.svc.ObtenerVenta(ctx, id)
	if err != nil {
		return nil, mapAppError(ctx, err)
	}
	return &ObtenerVentaOutput{Body: toDetalleDTO(v)}, nil
}
