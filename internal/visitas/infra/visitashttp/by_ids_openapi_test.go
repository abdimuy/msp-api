//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
)

// TestOpenAPI_ByIDs_RespuestasRealesValidanContraElEsquema valida respuestas
// REALES de GET /visitas/by-ids (sin y con detalle, con elementos y vacías)
// contra el esquema 200 que publica la OpenAPI generada, con el validador de
// Huma. El caso que importa es `[]`: vale para las dos formas, así que con
// `oneOf` (exactamente una) es inválido; el esquema tiene que ser `anyOf`.
func TestOpenAPI_ByIDs_RespuestasRealesValidanContraElEsquema(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	r := chi.NewRouter()
	r.Use(planter(visitaUser()))
	api := visitashttp.MountRouter(r, f.svc)
	spec := api.OpenAPI()

	ok := spec.Paths["/visitas/by-ids"].Get.Responses["200"]
	require.NotNil(t, ok)
	schema := ok.Content["application/json"].Schema
	require.NotNil(t, schema)
	assert.Empty(t, schema.OneOf, "oneOf invalida el []")
	require.Len(t, schema.AnyOf, 2)

	conFotos, _, _ := registrarDosFotosHTTP(t, f)
	desconocido := uuid.NewString()
	consultas := map[string]string{
		"sin detalle, con ids": "ids=" + conFotos.String(),
		"sin detalle, vacía":   "ids=" + desconocido,
		"con detalle, con ids": "detalle=1&ids=" + conFotos.String(),
		"con detalle, vacía":   "detalle=1&ids=" + desconocido,
	}
	for nombre, q := range consultas {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/visitas/by-ids?"+q, nil))
		require.Equal(t, http.StatusOK, rec.Code, "%s: %s", nombre, rec.Body.String())
		var v any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v))

		res := &huma.ValidateResult{}
		huma.Validate(spec.Components.Schemas, schema, huma.NewPathBuffer([]byte{}, 0), huma.ModeReadFromServer, v, res)
		assert.Empty(t, res.Errors, "%s: %s no valida contra el esquema publicado", nombre, rec.Body.String())
	}

	// Control positivo: el validador sí rechaza lo que no es ninguna forma.
	res := &huma.ValidateResult{}
	huma.Validate(spec.Components.Schemas, schema, huma.NewPathBuffer([]byte{}, 0), huma.ModeReadFromServer,
		map[string]any{"ids": []any{}}, res)
	assert.NotEmpty(t, res.Errors, "un objeto no es ninguna de las dos formas")

	// La OpenAPI completa sigue serializando (lo que sirve /openapi.json).
	_, err := json.Marshal(spec)
	require.NoError(t, err)
}
