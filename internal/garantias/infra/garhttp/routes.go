//nolint:misspell // vocabulario español (comando, Comandos) por convención del proyecto.
package garhttp

import (
	"net/http"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	"github.com/abdimuy/msp-api/internal/garantias/app"
)

const securitySchemeName = "bearerAuth"

// Deps contiene las dependencias HTTP del módulo de garantías.
//
// Consultas atiende las lecturas; Comandos, las rutas POST. Las dos son
// obligatorias: un módulo montado a medias respondería 404 a la mitad de su
// contrato sin que nada truene en el arranque.
type Deps struct {
	Consultas *app.Consultas
	Comandos  *app.Service
}

// MountRouter monta las rutas HTTP de garantías sobre el router recibido.
func MountRouter(r chi.Router, d Deps) huma.API {
	if d.Consultas == nil {
		panic("garhttp: Consultas es requerida")
	}

	if d.Comandos == nil {
		panic("garhttp: Comandos es requerido")
	}

	config := huma.DefaultConfig("MSP API · Garantías", "v2")
	config.DocsRenderer = huma.DocsRendererScalar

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
		Description:  "Token de autenticación Bearer.",
	}

	if config.OpenAPI != nil {
		config.Servers = append(
			config.Servers,
			&huma.Server{URL: "/v2"},
		)
	}

	api := humachi.New(r, config)
	handlers := NewHandlers(d.Consultas)

	api.UseMiddleware(func(ctx huma.Context, next func(huma.Context)) {
		if ctx.Operation() != nil &&
			(ctx.Operation().OperationID == "listar-garantias" ||
				ctx.Operation().OperationID == "contar-garantias") {
			u := ctx.URL()
			query := u.Query()

			for nombre, valores := range query {
				if len(valores) > 1 {
					_ = huma.WriteErr(
						api,
						ctx,
						http.StatusUnprocessableEntity,
						"el parámetro "+nombre+" no puede repetirse",
						&huma.ErrorDetail{
							Location: "query." + nombre,
							Message:  "code=duplicate_query_param",
						},
					)
					return
				}
			}
		}

		next(ctx)
	})

	registerOperations(api, handlers)
	registrarImagenes(api, d.Comandos)
	registrarComandos(api, d.Comandos)

	return api
}

func registrarImagenes(api huma.API, servicio *app.Service) {
	handlers := newImagenCommandHandlers(servicio)
	security := []map[string][]string{
		{securitySchemeName: {}},
	}

	huma.Register(api, huma.Operation{
		OperationID:   "adjuntar-imagen",
		Method:        http.MethodPost,
		Path:          "/garantias/{id}/eventos/{eid}/imagenes",
		Summary:       "Adjuntar imagen de garantía",
		Description:   "Adjunta evidencia JPEG o PNG a un evento de la garantía.",
		Tags:          []string{"garantias"},
		Security:      security,
		DefaultStatus: http.StatusOK,
		Errors: []int{
			http.StatusUnauthorized,
			http.StatusForbidden,
			http.StatusNotFound,
			http.StatusConflict,
			http.StatusUnprocessableEntity,
		},
	}, handlers.AdjuntarImagen)
}

//nolint:funlen // una entrada de huma.Register por ruta de lectura: el contrato se lee como una tabla.
func registerOperations(api huma.API, handlers *Handlers) {
	security := []map[string][]string{
		{securitySchemeName: {}},
	}

	huma.Register(api, huma.Operation{
		OperationID:   "listar-garantias",
		Method:        http.MethodGet,
		Path:          "/garantias",
		Summary:       "Listar garantías",
		Description:   "Devuelve la bandeja paginada de garantías con sus artículos y el seguimiento de cada folio.",
		Tags:          []string{"garantias"},
		Security:      security,
		DefaultStatus: http.StatusOK,
		Errors: []int{
			http.StatusUnauthorized,
			http.StatusForbidden,
			http.StatusUnprocessableEntity,
		},
	}, handlers.ListarGarantias)

	huma.Register(api, huma.Operation{
		OperationID:   "contar-garantias",
		Method:        http.MethodGet,
		Path:          "/garantias/contadores",
		Summary:       "Contadores por vista",
		Description:   "Devuelve cuántos folios hay en cada vista de pendientes de la bandeja y en total, con los mismos filtros de GET /garantias excepto vista y paginación.",
		Tags:          []string{"garantias"},
		Security:      security,
		DefaultStatus: http.StatusOK,
		Errors: []int{
			http.StatusUnauthorized,
			http.StatusForbidden,
			http.StatusUnprocessableEntity,
		},
	}, handlers.Contadores)

	huma.Register(api, huma.Operation{
		OperationID:   "ventas-de-cliente",
		Method:        http.MethodGet,
		Path:          "/garantias/clientes/{cliente_id}/ventas",
		Summary:       "Ventas del cliente para abrir garantía",
		Description:   "Devuelve las ventas del cliente con sus artículos, la vigencia de la garantía, el estado de cuenta y el folio abierto que ya tenga cada una.",
		Tags:          []string{"garantias"},
		Security:      security,
		DefaultStatus: http.StatusOK,
		Errors: []int{
			http.StatusUnauthorized,
			http.StatusForbidden,
			http.StatusUnprocessableEntity,
		},
	}, handlers.VentasDeCliente)

	huma.Register(api, huma.Operation{
		OperationID:   "obtener-catalogos",
		Method:        http.MethodGet,
		Path:          "/garantias/catalogos",
		Summary:       "Obtener catálogos de garantías",
		Description:   "Devuelve etapas, ubicaciones, estados, tipos de evento y transiciones.",
		Tags:          []string{"garantias"},
		Security:      security,
		DefaultStatus: http.StatusOK,
		Errors: []int{
			http.StatusUnauthorized,
			http.StatusForbidden,
		},
	}, handlers.ObtenerCatalogos)

	huma.Register(api, huma.Operation{
		OperationID:   "obtener-garantia",
		Method:        http.MethodGet,
		Path:          "/garantias/{id}",
		Summary:       "Obtener garantía",
		Description:   "Devuelve un folio de garantía con sus artículos y línea de tiempo.",
		Tags:          []string{"garantias"},
		Security:      security,
		DefaultStatus: http.StatusOK,
		Errors: []int{
			http.StatusUnauthorized,
			http.StatusForbidden,
			http.StatusNotFound,
			http.StatusUnprocessableEntity,
		},
	}, handlers.ObtenerGarantia)

	huma.Register(api, huma.Operation{
		OperationID:   "obtener-imagen",
		Method:        http.MethodGet,
		Path:          "/garantias/{id}/eventos/{eid}/imagenes/{iid}",
		Summary:       "Obtener imagen de garantía",
		Description:   "Devuelve el contenido binario de una imagen asociada a un evento.",
		Tags:          []string{"garantias"},
		Security:      security,
		DefaultStatus: http.StatusOK,
		Errors: []int{
			http.StatusUnauthorized,
			http.StatusForbidden,
			http.StatusNotFound,
			http.StatusUnprocessableEntity,
		},
	}, handlers.ObtenerImagen)
}
