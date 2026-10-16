//nolint:misspell // ventas vocabulary is Spanish per project convention.
package venthttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/ventas/infra/venthttp"
)

// TestE_VEN_008_Crear422_NombraLaLinea: a price-rule rejection carries the
// offending line in errors[] so the phone and the escritorio can name it; the
// code detail stays first (the failed-intent store and clients read it there).
func TestE_VEN_008_Crear422_NombraLaLinea(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, tipo, code string
		mutate           func(*venthttp.CrearVentaBody)
		campo, valor     string
	}{
		{"contado con producto gratis", "CONTADO", "precio_contado_requerido", func(b *venthttp.CrearVentaBody) {
			b.Productos = append(b.Productos, venthttp.ProductoDTO{
				ID: uuid.NewString(), ArticuloID: 77, Articulo: "Silla plegable", Cantidad: "1",
				PrecioAnual: "0", PrecioCorto: "0", PrecioContado: "0",
				AlmacenOrigenID: intPtr(1), AlmacenDestinoID: intPtr(2),
			})
		}, "articulo", "Silla plegable"},
		{"contado con combo sin contado", "CONTADO", "precio_contado_requerido", func(b *venthttp.CrearVentaBody) {
			b.Combos = append(b.Combos, venthttp.ComboDTO{
				ID: uuid.NewString(), Nombre: "Combo sala", Cantidad: "1",
				PrecioAnual: "3000", PrecioCorto: "2500", PrecioContado: "0",
				AlmacenOrigenID: 1, AlmacenDestinoID: 2,
			})
		}, "combo", "Combo sala"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			svc, _, _ := testService()
			r := buildRouter(t, svc, fullPerms(uuid.New()))
			body := validCreateBody()
			body.TipoVenta = tc.tipo
			tc.mutate(&body)
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, crearVentaMultipartRequest(t, body))

			require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "body=%s", rec.Body.String())
			var out struct {
				Errors []struct {
					Message  string `json:"message"`
					Location string `json:"location"`
					Value    any    `json:"value"`
				} `json:"errors"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out))
			require.GreaterOrEqual(t, len(out.Errors), 2, "body=%s", rec.Body.String())
			assert.Equal(t, "code="+tc.code, out.Errors[0].Message)
			assert.Equal(t, "linea."+tc.campo, out.Errors[1].Location)
			assert.Equal(t, tc.campo+"="+tc.valor, out.Errors[1].Message)
			assert.Equal(t, tc.valor, out.Errors[1].Value)
		})
	}
}
