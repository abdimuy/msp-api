//nolint:misspell // vocabulario español por convención del proyecto.
package garhttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

func detalleJSON(t *testing.T, g *domain.Garantia) map[string]json.RawMessage {
	t.Helper()
	identity := &fakeHTTPIdentity{usuario: outbound.Usuario{ID: "usuario-1", Nombre: "Ruben"}, permitido: true}
	r := buildHTTPRouter(identity, &fakeHTTPGarantiaRepo{garantia: g}, nil, &fakeHTTPEventoRepo{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/"+g.ID().String(), nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var det struct {
		Garantia map[string]json.RawMessage `json:"garantia"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &det))
	return det.Garantia
}

// TestDetalle_VentaPorVincular: the folio without a sale says so, carries the
// text the phone sent, offers vincular_venta and, with no article yet, proposes
// agregar_articulo as next step (vincular_venta once it has one); its
// nullable fields are absent, not zero.
func TestDetalle_VentaPorVincular(t *testing.T) {
	t.Parallel()
	g := detalleJSON(t, folioPorVincularDeComando())

	require.JSONEq(t, `true`, string(g["venta_por_vincular"]))
	require.JSONEq(t, `"S-0099"`, string(g["venta_folio_capturado"]))
	for _, campo := range []string{"venta_id", "estado_cuenta", "vigencia_hasta"} {
		_, presente := g[campo]
		require.False(t, presente, "%s debe ir ausente sin venta", campo)
	}
	require.Contains(t, string(g["acciones_disponibles"]), `"vincular_venta"`)
	require.Contains(t, string(g["seguimiento"]), `"accion":"agregar_articulo"`)
}

// TestDetalle_ConVentaNoEsPorVincular is the control: a folio with its sale
// answers false and no captured folio.
func TestDetalle_ConVentaNoEsPorVincular(t *testing.T) {
	t.Parallel()
	g := detalleJSON(t, fixtureRespuestaComando())

	require.JSONEq(t, `false`, string(g["venta_por_vincular"]))
	_, presente := g["venta_folio_capturado"]
	require.False(t, presente)
	require.NotContains(t, string(g["acciones_disponibles"]), `"vincular_venta"`)
}

// TestVincularVenta_CuerpoInvalido_422: the sale id is required and positive.
func TestVincularVenta_CuerpoInvalido_422(t *testing.T) {
	t.Parallel()
	for nombre, cuerpo := range map[string]string{
		"sin venta_id": `{"device_created_at": "` + deviceCreatedAtEjemplo + `"}`,
		"venta_id 0":   `{"venta_id": 0, "device_created_at": "` + deviceCreatedAtEjemplo + `"}`,
		"sin sello":    `{"venta_id": 80}`,
	} {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			router, repositorio, _ := nuevoRouter("vincular-venta")
			rec := enviarEjemplo(router, ejemploOperacion{
				OperationID: "vincular-venta", Method: http.MethodPost,
				Path:        "/garantias/" + idGarantiaEjemplo + "/vincular-venta",
				ContentType: "application/json", Body: []byte(cuerpo),
			}, claveEjemplo)
			require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
			require.Zero(t, repositorio.guardados)
		})
	}
}

// TestVincularVenta_Rechazos_HTTP: the domain refusals keep their status and
// code on the wire.
func TestVincularVenta_Rechazos_HTTP(t *testing.T) {
	t.Parallel()
	vinculado := folioDeComando(domain.EstadoFolioAbierto, domain.EtapaRegistrado, domain.UbicacionAlmacenRevision, nil)
	casos := []struct {
		nombre string
		venta  int
		folio  *domain.Garantia
		status int
		codigo string
	}{
		{"ya vinculado a otra venta", 81, vinculado, http.StatusUnprocessableEntity, "warranty_sale_already_linked"},
		{"venta ajena", ventaAjena, folioPorVincularDeComando(), http.StatusUnprocessableEntity, "warranty_sale_not_of_client"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			fakes := nuevoRouterCompleto("vincular-venta")
			fakes.repositorio.preLectura, fakes.repositorio.paraActualizar = c.folio, c.folio
			cuerpo, err := json.Marshal(map[string]any{"venta_id": c.venta, "device_created_at": deviceCreatedAtEjemplo})
			require.NoError(t, err)
			rec := enviarEjemplo(fakes.router, ejemploOperacion{
				OperationID: "vincular-venta", Method: http.MethodPost,
				Path:        "/garantias/" + idGarantiaEjemplo + "/vincular-venta",
				ContentType: "application/json", Body: cuerpo,
			}, claveEjemplo)
			require.Equal(t, c.status, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), c.codigo)
			require.Zero(t, fakes.repositorio.guardados)
		})
	}
}

// TestAbrirGarantia_VentaIDYFolio_422_HTTP: both fields on the wire is a 422
// with its own code.
func TestAbrirGarantia_VentaIDYFolio_422_HTTP(t *testing.T) {
	t.Parallel()
	router, repositorio, _ := nuevoRouter("abrir-garantia")
	rec := enviarEjemplo(router, ejemploOperacion{
		OperationID: "abrir-garantia", Method: http.MethodPost, Path: "/garantias",
		ContentType: "application/json",
		Body: []byte(`{"origen":"cliente","cliente_id":25,"venta_id":80,"venta_folio":"S00000080",
			"description":"sala","device_created_at":"` + deviceCreatedAtEjemplo + `"}`),
	}, claveEjemplo)
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	require.Contains(t, rec.Body.String(), "warranty_sale_id_and_folio_exclusive")
	require.Empty(t, repositorio.creados)
}
