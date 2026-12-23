package garhttp_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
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
			"estado_cuenta": {"codigo": "liquidada", "etiqueta": "Liquidada"},
			"vigencia_hasta": "2027-01-31",
			"garantia_vigente": true,
			"articulos": [{"articulo_id": 150, "clave": "SALA-001", "nombre": "Sala modular Toscana", "unidades": "1"}]
		}]
	}`, rec.Body.String())
}

// TestVentasDeCliente_SinMontos: ni el total ni el saldo salen en el JSON,
// aunque el puerto los tenga (el estado de cuenta se deriva de ellos).
func TestVentasDeCliente_SinMontos(t *testing.T) {
	t.Parallel()
	r := buildHTTPRouter(identidadHTTPLectora(), nil, &fakeHTTPBandejaRepo{}, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/clientes/25/ventas", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NotContains(t, rec.Body.String(), `"saldo"`)
	require.NotContains(t, rec.Body.String(), `"total"`)
	require.NotContains(t, rec.Body.String(), "8900")
}

// TestVentasDeCliente_SinPermisoDeClientes_403: con garantias:crear pero sin
// clientes:leer la consulta se niega.
func TestVentasDeCliente_SinPermisoDeClientes_403(t *testing.T) {
	t.Parallel()
	r := buildHTTPRouterConVentas(identidadHTTPLectora(), &fakeHTTPBandejaRepo{}, ventasSinPermiso{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/clientes/25/ventas", nil))
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	require.NotContains(t, rec.Body.String(), "Reforma")
}

// TestAbrirGarantia_ClienteSinPermisoDeClientes_403: abrir un folio de cliente
// devuelve domicilio, GPS y estado de cuenta; sin clientes:leer se niega.
func TestAbrirGarantia_ClienteSinPermisoDeClientes_403(t *testing.T) {
	t.Parallel()
	r := buildHTTPRouterConVentas(identidadHTTPLectora(), &fakeHTTPBandejaRepo{}, ventasSinPermiso{})
	req := httptest.NewRequest(http.MethodPost, "/garantias", strings.NewReader(`{
		"origen": "cliente", "cliente_id": 25, "venta_id": 80,
		"description": "Costura abierta en el respaldo",
		"device_created_at": "2026-12-09T17:40:00Z"
	}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "6b1d3c2a-7f4e-4d5b-9a8c-1e2f3a4b5c6d")
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	require.NotContains(t, rec.Body.String(), "Reforma")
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

// TestVentasDeCliente_PorFolio: con ?folio= la respuesta trae sólo esa venta
// (cero o una), con la misma forma; sin el parámetro no cambia; sin permiso de
// clientes se niega igual.
func TestVentasDeCliente_PorFolio(t *testing.T) {
	t.Parallel()
	pedir := func(t *testing.T, r http.Handler, query string) (int, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/clientes/25/ventas"+query, nil))
		return rec.Code, rec.Body.String()
	}
	r := buildHTTPRouter(identidadHTTPLectora(), nil, &fakeHTTPBandejaRepo{}, nil)

	code, body := pedir(t, r, "?folio=s00000080")
	require.Equal(t, http.StatusOK, code, body)
	require.Contains(t, body, `"folio":"S00000080"`)
	require.Contains(t, body, `"venta_id":80`)
	require.Contains(t, body, `"nombre":"Martha Elena Cisneros"`)

	code, body = pedir(t, r, "?folio=NO-EXISTE")
	require.Equal(t, http.StatusOK, code, body)
	require.Contains(t, body, `"ventas":[]`)
	require.Contains(t, body, `"cliente_id":25`)

	code, body = pedir(t, r, "?folio=S0000008099")
	require.Equal(t, http.StatusOK, code, body)
	require.Contains(t, body, `"ventas":[]`)

	_, sin := pedir(t, r, "")
	require.Contains(t, sin, `"venta_id":80`, "sin folio, la lista de siempre")

	denegado := buildHTTPRouterConVentas(identidadHTTPLectora(), &fakeHTTPBandejaRepo{}, ventasSinPermiso{})
	code, body = pedir(t, denegado, "?folio=S00000080")
	require.Equal(t, http.StatusForbidden, code, body)
	require.NotContains(t, body, "Reforma")
}
