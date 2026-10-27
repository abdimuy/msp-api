// TestE2E_CampoBaseFueraDeInt32Es422_EVIS046 lleva POST /v2/visitas contra un
// Firebird REAL con la captura de la bandeja montada como en producción.
// Todo dentro de fbtestutil.WithTestTransaction: nada queda.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// cuerpoVisitaE2E arma el documento JSON de POST /v2/visitas como mapa, para
// que cada prueba cambie el campo que le interesa. CLIENTE_ID no tiene llave
// foránea en MSP_VISITAS, así que no depende de que el padrón tenga al cliente.
func cuerpoVisitaE2E(id uuid.UUID, extra map[string]any) []byte {
	m := map[string]any{
		"id":              id.String(),
		"cliente_id":      visitasE2ETestClienteID,
		"cobrador_id":     42,
		"cobrador":        visitasE2EMarkerCobrador("Hernández Luna, Guadalupe"),
		"forma_cobro_id":  87327,
		"lat":             19.432608,
		"lng":             -99.133209,
		"nota":            "dijo que paga el viernes",
		"tipo_visita":     "No se encontraba",
		"zona_cliente_id": 7,
		"fecha":           time.Now().UTC().Add(-time.Hour).Format(time.RFC3339),
	}
	for k, v := range extra {
		m[k] = v
	}
	out, err := json.Marshal(m)
	if err != nil {
		panic(err)
	}
	return out
}

// TestE2E_CampoBaseFueraDeInt32Es422_EVIS046 — E-VIS-045 midió que cada uno de
// estos cinco campos con 2147483648 daba HTTP 500 firebird_error. Tras el
// arreglo (E-VIS-046) cada uno es 422 con su código, no deja fila en
// MSP_VISITAS y queda resguardado en la bandeja. Control positivo: la misma
// petición con valores que caben es 201 y no se captura.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_CampoBaseFueraDeInt32Es422_EVIS046(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	const fuera = int64(2147483648)
	casos := []struct{ campo, codigo string }{
		{"cliente_id", "visita_cliente_id_out_of_range"},
		{"cobrador_id", "visita_cobrador_id_out_of_range"},
		{"forma_cobro_id", "visita_forma_cobro_id_out_of_range"},
		{"zona_cliente_id", "visita_zona_cliente_id_out_of_range"},
		{"impte_docto_cc_id", "visita_impte_docto_cc_id_out_of_range"},
	}

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		cu := visitasE2EFullUser()
		root, fiStore := visitasE2EAssembleRouter(ctx, t, pool, cu)

		for i, c := range casos {
			id := uuid.New()
			rec := visitasE2EDoRequest(t, root, http.MethodPost, "/v2/visitas",
				cuerpoVisitaE2E(id, map[string]any{c.campo: fuera}), id.String())
			require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%s: body=%s", c.campo, rec.Body.String())
			assert.Contains(t, rec.Body.String(), "code="+c.codigo, c.campo)
			assert.NotEmpty(t, rec.Header().Get(failedintent.HeaderIntentCaptured), "%s: el 422 queda en la bandeja", c.campo)
			assert.Equal(t, 0, visitasE2ECountByID(ctx, t, q, id), c.campo)

			list, err := fiStore.List(ctx, failedintent.ListParams{UsuarioID: &cu.ID})
			require.NoError(t, err)
			assert.Len(t, list.Items, i+1, "una fila por rechazo ("+strconv.Itoa(i+1)+")")
		}

		// Control positivo: lo mismo con valores que caben.
		id := uuid.New()
		rec := visitasE2EDoRequest(t, root, http.MethodPost, "/v2/visitas",
			cuerpoVisitaE2E(id, map[string]any{"impte_docto_cc_id": 2147483647, "cobrador_id": 2147483647}), id.String())
		require.Equal(t, http.StatusCreated, rec.Code, "body=%s", rec.Body.String())
		assert.Empty(t, rec.Header().Get(failedintent.HeaderIntentCaptured))
		assert.Equal(t, 1, visitasE2ECountByID(ctx, t, q, id))
		list, err := fiStore.List(ctx, failedintent.ListParams{UsuarioID: &cu.ID})
		require.NoError(t, err)
		assert.Len(t, list.Items, len(casos), "un 201 nunca se captura")
	})
}
