package garhttp_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestVentasDeCliente_JSON(t *testing.T) {
	t.Parallel()
	r := buildHTTPRouter(identidadHTTPLectora(), nil, &fakeHTTPBandejaRepo{}, nil)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/clientes/25/ventas", nil))

	// relojHTTPFijo es 20 oct 2026: la venta del 31 ene 2026 sigue vigente.
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{
		"$schema": "https://example.com/v2/schemas/VentasDeClienteResponseBody.json",
		"cliente": {
			"cliente_id": 25,
			"nombre": "Martha Elena Cisneros",
			"domicilio": {
				"calle": "Reforma", "numero_exterior": "123", "colonia": "Centro",
				"localidad": "Centro", "ciudad": "Ciudad de México", "codigo_postal": "06000"
			}
		},
		"ventas": [{
			"venta_id": 80,
			"folio": "S00000080",
			"fecha": "2026-01-31",
			"total": "8900.00",
			"saldo": "0.00",
			"estado_cuenta": {"codigo": "liquidada", "etiqueta": "Liquidada"},
			"vigencia_hasta": "2027-01-31",
			"garantia_vigente": true,
			"articulos": [{"articulo_id": 150, "clave": "SALA-001", "nombre": "Sala modular Toscana", "unidades": "1"}]
		}]
	}`, rec.Body.String())
}

func TestVentasDeCliente_Errores(t *testing.T) {
	t.Parallel()
	casos := map[string]int{
		"/garantias/clientes/abc/ventas":    http.StatusUnprocessableEntity,
		"/garantias/clientes/0/ventas":      http.StatusUnprocessableEntity,
		"/garantias/clientes/404404/ventas": http.StatusUnprocessableEntity,
	}
	for url, status := range casos {
		r := buildHTTPRouter(identidadHTTPLectora(), nil, &fakeHTTPBandejaRepo{}, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		require.Equal(t, status, rec.Code, url+": "+rec.Body.String())
	}
}
