// E2E del contrato de visitas 3 contra un Firebird REAL, con la captura de la
// bandeja montada como en producción (visitasE2EAssembleRouter). Todo dentro
// de fbtestutil.WithTestTransaction: nada queda.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// TestE2E_Reenvio_CompromisoDistintoSeCapturaEnLaBandeja — tabla 5.2.3, fila
// "bloque distinto" (E-VIS-047): el reenvío del mismo id con OTRA promesa es
// 422 visita_compromiso_distinto, la petición queda en la bandeja y el
// servidor lo confirma con X-Intent-Captured; la fila no cambia. Control
// positivo: el primer envío (201) no se captura, y el reenvío IGUAL tampoco.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_Reenvio_CompromisoDistintoSeCapturaEnLaBandeja(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		cu := visitasE2EFullUser()
		root, fiStore := visitasE2EAssembleRouter(ctx, t, pool, cu)
		id := uuid.New()
		post := func(fecha string) *httpResult {
			rec := visitasE2EDoRequest(t, root, http.MethodPost, "/v2/visitas",
				cuerpoVisitaE2E(id, map[string]any{"promesa_fecha": fecha, "promesa_monto_centavos": 15000}), id.String())
			return &httpResult{code: rec.Code, body: rec.Body.String(), captured: rec.Header().Get(failedintent.HeaderIntentCaptured)}
		}
		capturas := func() int {
			list, err := fiStore.List(ctx, failedintent.ListParams{UsuarioID: &cu.ID})
			require.NoError(t, err)
			return len(list.Items)
		}

		primero := post("2026-10-20")
		require.Equal(t, http.StatusCreated, primero.code, primero.body)
		assert.Empty(t, primero.captured)

		igual := post("2026-10-20")
		require.Equal(t, http.StatusCreated, igual.code, igual.body)
		assert.Empty(t, igual.captured, "el reenvío igual es éxito y no se captura")
		assert.Equal(t, 0, capturas())

		distinto := post("2026-10-21")
		require.Equal(t, http.StatusUnprocessableEntity, distinto.code, distinto.body)
		assert.Contains(t, distinto.body, "code=visita_compromiso_distinto")
		assert.Contains(t, distinto.body, "esta visita ya tiene otro compromiso registrado")
		assert.NotEmpty(t, distinto.captured, "el 422 se confirma con X-Intent-Captured")
		assert.Equal(t, 1, capturas(), "la petición distinta queda en la bandeja")

		var fecha string
		require.NoError(t, q.QueryRowContext(ctx,
			`SELECT CAST(PROMESA_FECHA AS VARCHAR(10)) FROM MSP_VISITAS WHERE ID = ?`, id.String()).Scan(&fecha))
		assert.Equal(t, "2026-10-20", fecha, "la fila no cambia")
		assert.Equal(t, 1, visitasE2ECountByID(ctx, t, q, id))
	})
}

// routerConFotosE2E arma POST/GET /v2/visitas con el camino de fotos
// conectado (repo, almacenamiento en disco temporal y TxManager reales), que
// GET /visitas/{id} y by-ids?detalle=1 necesitan para responder imagen_ids.
func routerConFotosE2E(ctx context.Context, t *testing.T, pool *firebird.Pool, cu auth.CurrentUser) http.Handler {
	t.Helper()
	env := newMultipartE2EEnv(ctx, t, pool, cu)
	root := chi.NewRouter()
	root.Mount("/v2", env.router)
	return root
}

type httpResult struct {
	code     int
	body     string
	captured string
}

// TestE2E_ContratoV3_CincoCamposIdaYVueltaContraFirebird: los cinco campos por
// HTTP, guardados en MSP_VISITAS y leídos de vuelta por GET /v2/visitas/{id} y
// por by-ids?detalle=1, con updated_at estampado. Incluye un borde de
// E-VIS-014 (2026-11-01, día del cambio de horario de EE.UU.).
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_ContratoV3_CincoCamposIdaYVueltaContraFirebird(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		root := routerConFotosE2E(ctx, t, pool, visitasE2EFullUser())
		id := uuid.New()
		rec := visitasE2EDoRequest(t, root, http.MethodPost, "/v2/visitas", cuerpoVisitaE2E(id, map[string]any{
			"promesa_venta_id": 13914738, "promesa_fecha": "2026-11-01", "promesa_monto_centavos": 15000,
			"cita_fecha": "2026-10-25", "cita_hora": "16:30",
		}), id.String())
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

		rec = visitasE2EDoRequest(t, root, http.MethodGet, "/v2/visitas/"+id.String(), nil, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var got map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.InDelta(t, 13914738, got["promesa_venta_id"], 0)
		assert.Equal(t, "2026-11-01", got["promesa_fecha"])
		assert.InDelta(t, 15000, got["promesa_monto_centavos"], 0)
		assert.Equal(t, "2026-10-25", got["cita_fecha"])
		assert.Equal(t, "16:30", got["cita_hora"])
		assert.NotNil(t, got["updated_at"], "UPDATED_AT estampado en el INSERT")

		rec = visitasE2EDoRequest(t, root, http.MethodGet, "/v2/visitas/by-ids?detalle=1&ids="+id.String(), nil, "")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var lista []map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &lista))
		require.Len(t, lista, 1)
		assert.Equal(t, "2026-11-01", lista[0]["promesa_fecha"])
		assert.Equal(t, "16:30", lista[0]["cita_hora"])
	})
}
