//nolint:misspell // archivo vocabulary is Spanish per project convention.
package archivohttp

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/abdimuy/msp-api/internal/archivo/app"
)

const securitySchemeName = "bearerAuth"

// MountRouter mounts the read-only archivo endpoints onto r. The router is
// expected to have the authentication middleware applied already.
func MountRouter(r chi.Router, svc *app.Service) huma.API {
	config := huma.DefaultConfig("MSP API · Archivo", "v2")
	// The ventas Huma API already owns /v2/docs, /v2/openapi.* and
	// /v2/schemas/* on this same chi router.
	config.DocsPath = ""
	config.OpenAPIPath = ""
	config.SchemasPath = ""
	if config.Components == nil {
		config.Components = &huma.Components{}
	}
	if config.Components.SecuritySchemes == nil {
		config.Components.SecuritySchemes = map[string]*huma.SecurityScheme{}
	}
	config.Components.SecuritySchemes[securitySchemeName] = &huma.SecurityScheme{
		Type:         "http",
		Scheme:       "bearer",
		BearerFormat: "JWT",
		Description:  "Token de Firebase ID propagado al backend como Bearer.",
	}
	if config.OpenAPI != nil {
		config.Servers = append(config.Servers, &huma.Server{URL: "/v2"})
	}

	api := humachi.New(r, config)
	h := &Handlers{svc: svc}
	huma.Register(api, huma.Operation{
		OperationID:   "obtener-venta-archivo",
		Method:        http.MethodGet,
		Path:          "/ventas/archivo/{id}",
		Summary:       "Obtener venta de Archivo",
		Description:   "Detalle de solo lectura de una venta del archivo histórico (ventas locales).",
		Tags:          []string{"archivo"},
		Security:      []map[string][]string{{securitySchemeName: {}}},
		DefaultStatus: http.StatusOK,
	}, h.ObtenerVenta)
	r.Get("/ventas/archivo/{id}/imagenes/{img_id}", h.obtenerImagenHandler)
	return api
}
