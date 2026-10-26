//nolint:misspell // vocabulario español por convención del proyecto.
package desempenohttp

import (
	"net/http"
	"reflect"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"

	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
)

const securitySchemeName = "bearerAuth"

// MountRouter registra las operaciones sobre r. r ya trae el
// middleware de autenticación (cmd/api/server.go); el permiso se revisa en
// cada handler. Rutas finales: /v2/desempeno/usuarios[/{uid}[/jornada|actividad|cuentas]],
// /v2/desempeno/catalogos y /v2/desempeno/ultimo-movimiento.
func MountRouter(r chi.Router, svc *desempenoapp.Service, opts ...Option) huma.API {
	cfg := huma.DefaultConfig("MSP API · Desempeño de cobradores", "v2")
	cfg.DocsRenderer = huma.DocsRendererScalar
	// Sin el "$schema" que Huma agrega a cada respuesta: el contrato fija las
	// claves byte a byte (contrato §0) y TestContrato_* lo vigila.
	cfg.CreateHooks = nil
	if cfg.Components == nil {
		cfg.Components = &huma.Components{}
	}
	if cfg.Components.SecuritySchemes == nil {
		cfg.Components.SecuritySchemes = map[string]*huma.SecurityScheme{}
	}
	cfg.Components.SecuritySchemes[securitySchemeName] = &huma.SecurityScheme{
		Type: "http", Scheme: "bearer", BearerFormat: "JWT",
		Description: "Token de Firebase ID propagado al backend como Bearer.",
	}
	if cfg.OpenAPI != nil {
		cfg.Servers = append(cfg.Servers, &huma.Server{URL: "/v2"})
	}
	api := humachi.New(r, cfg)
	h := &Handlers{svc: svc}
	for _, o := range opts {
		o(h)
	}
	security := []map[string][]string{{securitySchemeName: {}}}
	tags := []string{"desempeno"}

	// El cuerpo del tablero es del tipo que pida `contrato` (Body any): sin
	// declararlo, el 200 quedaría sin esquema. v2.1 por omisión, v2.2 con contrato=2.2.
	reg := api.OpenAPI().Components.Schemas
	huma.Register(api, huma.Operation{
		OperationID: "desempeno-tablero", Method: http.MethodGet, Path: "/desempeno/usuarios",
		Summary: "Tablero de desempeño por usuario", Tags: tags, Security: security, DefaultStatus: http.StatusOK,
		Responses: map[string]*huma.Response{"200": {
			Description: "Tablero v2.1 (por omisión) o v2.2 (contrato=2.2)",
			Content: map[string]*huma.MediaType{"application/json": {Schema: &huma.Schema{OneOf: []*huma.Schema{
				reg.Schema(reflect.TypeFor[TableroDTO](), true, "TableroDTO"),
				reg.Schema(reflect.TypeFor[TableroV22DTO](), true, "TableroV22DTO"),
			}}}},
		}},
	}, h.Tablero)
	huma.Register(api, huma.Operation{
		OperationID: "desempeno-catalogos", Method: http.MethodGet, Path: "/desempeno/catalogos",
		Summary: "Catálogos para los filtros", Tags: tags, Security: security, DefaultStatus: http.StatusOK,
	}, h.Catalogos)
	huma.Register(api, huma.Operation{
		OperationID: "desempeno-usuario", Method: http.MethodGet, Path: "/desempeno/usuarios/{uid}",
		Summary: "Fila del tablero de un usuario (contrato 2.2)", Tags: tags, Security: security, DefaultStatus: http.StatusOK,
	}, h.Usuario)
	// Estática y fuera de /usuarios/{uid} para no chocar con el parámetro
	// (contrato §8, E-INF-023).
	huma.Register(api, huma.Operation{
		OperationID: "desempeno-ultimo-movimiento", Method: http.MethodGet, Path: "/desempeno/ultimo-movimiento",
		Summary: "Último movimiento de 92 días de varios usuarios (contrato 2.2)", Tags: tags, Security: security,
		DefaultStatus: http.StatusOK,
	}, h.UltimosMovimientos)
	huma.Register(api, huma.Operation{
		OperationID: "desempeno-jornada", Method: http.MethodGet, Path: "/desempeno/usuarios/{uid}/jornada",
		Summary: "Jornada de un usuario", Tags: tags, Security: security, DefaultStatus: http.StatusOK,
		Responses: dosFormas(reg, "Jornada v2.1 (por omisión) o v2.2 (contrato=2.2)",
			reflect.TypeFor[JornadaDTO](), "JornadaDTO", reflect.TypeFor[JornadaV22DTO](), "JornadaV22DTO"),
	}, h.Jornada)
	huma.Register(api, huma.Operation{
		OperationID: "desempeno-actividad", Method: http.MethodGet, Path: "/desempeno/usuarios/{uid}/actividad",
		Summary: "Actividad de la zona del usuario", Tags: tags, Security: security, DefaultStatus: http.StatusOK,
	}, h.Actividad)
	huma.Register(api, huma.Operation{
		OperationID: "desempeno-cuentas", Method: http.MethodGet, Path: "/desempeno/usuarios/{uid}/cuentas",
		Summary: "Cuentas de la semana del usuario", Tags: tags, Security: security, DefaultStatus: http.StatusOK,
		Responses: dosFormas(reg, "Cuentas v2.1 (por omisión) o v2.2 (contrato=2.2)",
			reflect.TypeFor[CuentasDTO](), "CuentasDTO", reflect.TypeFor[CuentasV22DTO](), "CuentasV22DTO"),
	}, h.Cuentas)
	return api
}

// dosFormas declara el 200 de un cuerpo que depende de `contrato` (Body any):
// sin esto quedaría sin esquema.
func dosFormas(reg huma.Registry, desc string, t21 reflect.Type, n21 string, t22 reflect.Type, n22 string) map[string]*huma.Response {
	return map[string]*huma.Response{"200": {
		Description: desc,
		Content: map[string]*huma.MediaType{"application/json": {Schema: &huma.Schema{OneOf: []*huma.Schema{
			reg.Schema(t21, true, n21), reg.Schema(t22, true, n22),
		}}}},
	}}
}
