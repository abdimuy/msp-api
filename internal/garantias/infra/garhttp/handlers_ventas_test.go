package garhttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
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
		}],
		"garantias_por_vincular": []
	}`, rec.Body.String())
}

// TestVentasDeCliente_BandaDeGarantia: the open folio of the sale and the
// client's folio without a sale come with the band the cobrador's app paints —
// step, since when, tone and what the cobrador has to do — computed by the
// server.
func TestVentasDeCliente_BandaDeGarantia(t *testing.T) {
	t.Parallel()
	cliente, venta := 25, 80
	// relojHTTPFijo es 20 oct 2026 15:00 UTC.
	enOficina := folioHTTPDeCliente(cliente, &venta, domain.EstadoFolioEnProceso, domain.EtapaEnRevision,
		time.Date(2026, 10, 8, 15, 0, 0, 0, time.UTC))
	sinVenta := folioHTTPDeCliente(cliente, nil, domain.EstadoFolioAbierto, domain.EtapaRegistrado,
		time.Date(2026, 10, 19, 9, 30, 0, 0, time.UTC))
	enProceso := time.Date(2026, 10, 9, 17, 0, 0, 0, time.UTC)
	bandeja := &fakeHTTPBandejaRepo{
		abiertas: []*domain.Garantia{enOficina, sinVenta},
		eventos: map[uuid.UUID][]*domain.Evento{enOficina.ID(): {domain.HydrateEvento(domain.HydrateEventoParams{
			ID: uuid.New(), GarantiaID: enOficina.ID(), Tipo: domain.TipoEventoFolioEnProceso, Usuario: "Rubén Ortiz Medina",
			CreatedAt: enProceso, DeviceCreatedAt: enProceso, ClaveIdempotencia: uuid.NewString(),
		})}},
	}
	r := buildHTTPRouter(identidadHTTPLectora(), nil, bandeja, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/clientes/25/ventas", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var body struct {
		Ventas []struct {
			GarantiaAbierta json.RawMessage `json:"garantia_abierta"`
		} `json:"ventas"`
		PorVincular json.RawMessage `json:"garantias_por_vincular"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Len(t, body.Ventas, 1)
	// 10 días completos en proceso: llegó al umbral, la banda va en atención.
	require.JSONEq(t, `{
		"id": "`+enOficina.ID().String()+`", "folio": "GA-000123",
		"estado": "en_oficina", "paso": 3, "pasos_total": 5, "etiqueta": "En la oficina",
		"desde": "2026-10-09T17:00:00Z", "dias_en_fase": 10, "detenido": true,
		"tono": "atencion", "te_toca": ""
	}`, string(body.Ventas[0].GarantiaAbierta))
	require.JSONEq(t, `[{
		"id": "`+sinVenta.ID().String()+`", "folio": "GA-000123",
		"estado": "por_recolectar", "paso": 1, "pasos_total": 5, "etiqueta": "Abierto",
		"desde": "2026-10-19T09:30:00Z", "dias_en_fase": 1, "detenido": false,
		"tono": "te_toca", "te_toca": "Te toca recolectarlo"
	}]`, string(body.PorVincular))
}

// folioHTTPDeCliente is a cliente folio of clienteID (sale optional) with one
// original article in etapa, created at creado.
func folioHTTPDeCliente(clienteID int, ventaID *int, estado domain.EstadoFolio, etapa domain.Etapa, creado time.Time) *domain.Garantia {
	id := uuid.New()
	return domain.HydrateGarantia(domain.HydrateGarantiaParams{
		ID: id, Folio: domain.Folio("GA-000123"), Origen: domain.OrigenFolioCliente,
		ClienteID: &clienteID, VentaID: ventaID, Estado: estado, Description: "no centrifuga",
		AbiertoPor: "Rubén Ortiz Medina", CreatedAt: creado, UpdatedAt: creado,
		Articulos: []*domain.Articulo{domain.HydrateArticulo(domain.HydrateArticuloParams{
			ID: uuid.New(), GarantiaID: id, Rol: domain.RolArticuloOriginal, Description: "Lavadora 19 kg",
			Etapa: etapa, Ubicacion: domain.UbicacionDomicilioCliente, CreatedAt: creado, UpdatedAt: creado,
		})},
	})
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

// TestVentasDeCliente_OpenAPI_Banda: the generated contract documents the band
// fields and their fixed codes, so the app can be built from it.
func TestVentasDeCliente_OpenAPI_Banda(t *testing.T) {
	t.Parallel()
	r := buildHTTPRouter(identidadHTTPLectora(), nil, nil, nil)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Enum []string `json:"enum"`
				} `json:"properties"`
				Required []string `json:"required"`
			} `json:"schemas"`
		} `json:"components"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc))
	ref, ok := doc.Components.Schemas["FolioRefDTO"]
	require.True(t, ok, "FolioRefDTO en el contrato")
	require.Equal(t, []string{"en_curso", "te_toca", "lista", "atencion"}, ref.Properties["tono"].Enum)
	require.Equal(t, []string{"por_recolectar", "en_oficina", "por_entregar", "terminado"}, ref.Properties["estado"].Enum)
	for _, campo := range []string{"paso", "pasos_total", "etiqueta", "desde", "dias_en_fase", "detenido", "te_toca"} {
		require.Contains(t, ref.Required, campo)
	}
	body, ok := doc.Components.Schemas["VentasDeClienteResponseBody"]
	require.True(t, ok)
	require.Contains(t, body.Required, "garantias_por_vincular")
}
