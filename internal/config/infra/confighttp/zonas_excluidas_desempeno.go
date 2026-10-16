package confighttp

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/abdimuy/msp-api/internal/auth"
	configdomain "github.com/abdimuy/msp-api/internal/config/domain"
)

// ZonaExcluidaDesempenoDTO es una zona excluida de "Desempeño de cobradores".
type ZonaExcluidaDesempenoDTO struct {
	ZonaID     int    `json:"zona_id"     doc:"Id de la zona de cliente"`
	ZonaNombre string `json:"zona_nombre" doc:"Nombre de la zona"`
	CreatedAt  string `json:"created_at"  doc:"Cuándo se excluyó (RFC3339 UTC)"`
}

// ListZonasExcluidasDesempenoInput no tiene parámetros.
type ListZonasExcluidasDesempenoInput struct{}

// ListZonasExcluidasDesempenoOutput envuelve GET /config/desempeno/zonas-excluidas.
type ListZonasExcluidasDesempenoOutput struct {
	Body struct {
		Items []ZonaExcluidaDesempenoDTO `json:"items"`
	}
}

// ZonaExcluidaDesempenoPathInput lleva el id de zona (entero) en la ruta.
type ZonaExcluidaDesempenoPathInput struct {
	ZonaID string `path:"zonaId" doc:"Id (entero) de la zona de cliente"`
}

// ExcluirZonaDesempenoOutput envuelve el PUT; el cuerpo es el item.
type ExcluirZonaDesempenoOutput struct {
	Body ZonaExcluidaDesempenoDTO
}

// QuitarZonaDesempenoOutput es el 204 del DELETE.
type QuitarZonaDesempenoOutput struct{}

// ListarZonasExcluidasDesempeno handles GET /config/desempeno/zonas-excluidas.
// Requires auth.PermConfigLeer.
func (h *Handlers) ListarZonasExcluidasDesempeno(
	ctx context.Context, _ *ListZonasExcluidasDesempenoInput,
) (*ListZonasExcluidasDesempenoOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermConfigLeer); err != nil {
		return nil, err
	}
	zonas, err := h.svc.ListarZonasExcluidasDesempeno(ctx)
	if err != nil {
		return nil, mapAppError(err)
	}
	out := &ListZonasExcluidasDesempenoOutput{}
	out.Body.Items = make([]ZonaExcluidaDesempenoDTO, 0, len(zonas))
	for _, z := range zonas {
		out.Body.Items = append(out.Body.Items, toZonaExcluidaDesempenoDTO(z))
	}
	return out, nil
}

// ExcluirZonaDesempeno handles PUT /config/desempeno/zonas-excluidas/{zonaId}.
// Requires auth.PermConfigAdministrar. Idempotent.
func (h *Handlers) ExcluirZonaDesempeno(
	ctx context.Context, in *ZonaExcluidaDesempenoPathInput,
) (*ExcluirZonaDesempenoOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermConfigAdministrar); err != nil {
		return nil, err
	}
	zonaID, err := strconv.Atoi(in.ZonaID)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity("zona_id inválido")
	}
	excluida, err := h.svc.ExcluirZonaDesempeno(ctx, zonaID, cu.ID)
	if err != nil {
		return nil, mapAppError(err)
	}
	// Se relee para devolver lo persistido (la fila previa si ya estaba
	// excluida), con el nombre de la zona resuelto.
	zonas, err := h.svc.ListarZonasExcluidasDesempeno(ctx)
	if err != nil {
		return nil, mapAppError(err)
	}
	// Si la fila desapareció entre el insert y la relectura (DELETE
	// concurrente) se responde con lo que se acaba de excluir, nunca con un
	// cuerpo vacío.
	out := &ExcluirZonaDesempenoOutput{Body: toZonaExcluidaDesempenoDTO(excluida)}
	for _, z := range zonas {
		if z.ZonaID == zonaID {
			out.Body = toZonaExcluidaDesempenoDTO(z)
			break
		}
	}
	return out, nil
}

// QuitarZonaDesempeno handles DELETE /config/desempeno/zonas-excluidas/{zonaId}.
// Requires auth.PermConfigAdministrar. Idempotent.
func (h *Handlers) QuitarZonaDesempeno(
	ctx context.Context, in *ZonaExcluidaDesempenoPathInput,
) (*QuitarZonaDesempenoOutput, error) {
	cu, err := currentUserOrError(ctx)
	if err != nil {
		return nil, err
	}
	if err := requirePerm(cu, auth.PermConfigAdministrar); err != nil {
		return nil, err
	}
	zonaID, err := strconv.Atoi(in.ZonaID)
	if err != nil {
		return nil, huma.Error422UnprocessableEntity("zona_id inválido")
	}
	if err := h.svc.QuitarZonaExcluidaDesempeno(ctx, zonaID); err != nil {
		return nil, mapAppError(err)
	}
	return &QuitarZonaDesempenoOutput{}, nil
}

func toZonaExcluidaDesempenoDTO(z configdomain.ZonaExcluidaDesempeno) ZonaExcluidaDesempenoDTO {
	return ZonaExcluidaDesempenoDTO{
		ZonaID:     z.ZonaID,
		ZonaNombre: z.ZonaNombre,
		CreatedAt:  z.CreatedAt.UTC().Format(time.RFC3339),
	}
}

// registerZonasExcluidasDesempeno declara las tres operaciones (D20).
func registerZonasExcluidasDesempeno(api huma.API, h *Handlers, security []map[string][]string, tags []string) {
	huma.Register(api, huma.Operation{
		OperationID:   "listar-config-desempeno-zonas-excluidas",
		Method:        http.MethodGet,
		Path:          "/config/desempeno/zonas-excluidas",
		Summary:       "Listar zonas excluidas de desempeño",
		Description:   "Devuelve las zonas que no aparecen en Desempeño de cobradores.",
		Tags:          tags,
		Security:      security,
		DefaultStatus: http.StatusOK,
	}, h.ListarZonasExcluidasDesempeno)

	huma.Register(api, huma.Operation{
		OperationID:   "excluir-config-desempeno-zona",
		Method:        http.MethodPut,
		Path:          "/config/desempeno/zonas-excluidas/{zonaId}",
		Summary:       "Excluir una zona de desempeño",
		Description:   "Idempotente. 404 si la zona no existe en ZONAS_CLIENTES.",
		Tags:          tags,
		Security:      security,
		DefaultStatus: http.StatusOK,
	}, h.ExcluirZonaDesempeno)

	huma.Register(api, huma.Operation{
		OperationID:   "quitar-config-desempeno-zona",
		Method:        http.MethodDelete,
		Path:          "/config/desempeno/zonas-excluidas/{zonaId}",
		Summary:       "Volver a incluir una zona en desempeño",
		Description:   "Idempotente.",
		Tags:          tags,
		Security:      security,
		DefaultStatus: http.StatusNoContent,
	}, h.QuitarZonaDesempeno)
}
