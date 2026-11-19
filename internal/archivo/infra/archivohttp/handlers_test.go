//nolint:misspell // archivo vocabulary is Spanish per project convention.
package archivohttp_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/infra/archivohttp"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	"github.com/abdimuy/msp-api/internal/auth"
)

type fakeReader struct {
	venta    outbound.Venta
	found    bool
	imagen   outbound.Imagen
	imagenOK bool
}

func (f *fakeReader) Obtener(context.Context, uuid.UUID) (outbound.Venta, bool, error) {
	return f.venta, f.found, nil
}

func (*fakeReader) Resumenes(context.Context, []uuid.UUID) (map[uuid.UUID]outbound.Venta, error) {
	return nil, nil
}

func (*fakeReader) ListarParaIndice(context.Context, string, int) ([]outbound.Venta, error) {
	return nil, nil
}

func (f *fakeReader) Imagen(context.Context, uuid.UUID, string) (outbound.Imagen, bool, error) {
	return f.imagen, f.imagenOK, nil
}

type fakeStore struct {
	err   error
	calls int
}

func (f *fakeStore) Get(context.Context, string) (outbound.Objeto, error) {
	f.calls++
	if f.err != nil {
		return outbound.Objeto{}, f.err
	}
	return outbound.Objeto{Body: io.NopCloser(strings.NewReader("JPEGBYTES")), SizeBytes: 9}, nil
}

var ventaID = uuid.MustParse("11111111-2222-3333-4444-555555555555")

func credito() *string { s := "CREDITO"; return &s }

func ventaFull() outbound.Venta {
	lat, lon := 18.5, -97.2
	return outbound.Venta{
		ID: ventaID, NombreCliente: "JOSÉ LUIS GARCÍA", Telefono: "2441234567",
		Direccion: "CALLE 5", NumeroExterior: "12", Colonia: "CENTRO", Poblacion: "TEHUACÁN", Ciudad: "PUEBLA",
		Aval: "", Nota: "", FrecPago: "SEMANAL", DiaCobranza: "LUNES", CapturadoPorEmail: "x@y.com",
		Latitud: &lat, Longitud: &lon,
		FechaVenta: time.Date(2024, 3, 1, 12, 0, 0, 0, time.UTC), TipoVenta: credito(),
		PrecioTotal: decimal.RequireFromString("1234"), Enganche: decimal.Zero,
		Parcialidad: decimal.RequireFromString("150"), MontoCortoPlazo: decimal.Zero, PlazoCortoMeses: 3,
		Articulos:  []outbound.Articulo{{ArticuloID: 7, Nombre: "COMEDOR", Cantidad: decimal.NewFromInt(1), PrecioLista: decimal.RequireFromString("1000"), ComboID: "c1"}},
		Combos:     []outbound.Combo{{ComboID: "c1", Nombre: "COMBO"}},
		Vendedores: []outbound.Vendedor{{Email: "v@y.com", Nombre: "PEDRO"}},
		Imagenes:   []outbound.Imagen{{ID: "img-1", Mime: "image/jpeg", FechaSubida: time.Date(2024, 3, 2, 1, 2, 3, 0, time.UTC), Path: "/uploads/ventas-locales/a.jpg"}},
	}
}

func router(rd *fakeReader, st *fakeStore, cu *auth.CurrentUser) http.Handler {
	r := chi.NewRouter()
	if cu != nil {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				next.ServeHTTP(w, req.WithContext(auth.PlantCurrentUser(req.Context(), *cu)))
			})
		})
	}
	archivohttp.MountRouter(r, app.NewService(rd, st))
	return r
}

func withVer() *auth.CurrentUser {
	return &auth.CurrentUser{Permisos: []string{string(auth.PermVentasVer)}}
}

func get(h http.Handler, path string, hdr ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m), rec.Body.String())
	return m
}

func TestObtenerVentaArchivo_OK_ContratoCompleto(t *testing.T) {
	t.Parallel()
	h := router(&fakeReader{venta: ventaFull(), found: true}, &fakeStore{}, withVer())
	rec := get(h, "/ventas/archivo/"+ventaID.String())
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	m := decode(t, rec)
	for _, k := range []string{
		"id", "nombre_cliente", "telefono", "direccion", "numero_exterior", "colonia",
		"poblacion", "ciudad", "latitud", "longitud", "aval", "nota", "fecha_venta", "tipo_venta", "plan_texto",
		"precio_total", "enganche", "parcialidad", "frec_pago", "dia_cobranza", "monto_corto_plazo",
		"plazo_corto_meses", "articulos", "combos", "vendedores", "capturada_por", "imagenes",
	} {
		assert.Contains(t, m, k)
	}
	assert.Equal(t, "2024-03-01T12:00:00Z", m["fecha_venta"])
	assert.Equal(t, "1234.00", m["precio_total"])
	assert.Equal(t, "0.00", m["enganche"])
	assert.Equal(t, "Crédito · $150 SEMANAL · LUNES", m["plan_texto"])
	assert.Equal(t, "PEDRO", m["capturada_por"])
	assert.Empty(t, m["aval"])
	assert.InDelta(t, 18.5, m["latitud"], 1e-9)
	img := m["imagenes"].([]any)[0].(map[string]any)
	assert.Equal(t, map[string]any{"id": "img-1", "mime": "image/jpeg", "fecha_subida": "2024-03-02T01:02:03Z"}, img)
	art := m["articulos"].([]any)[0].(map[string]any)
	assert.Equal(t, "1000.00", art["precio_lista"])
	assert.NotContains(t, rec.Body.String(), "/uploads/")
}

func TestObtenerVentaArchivo_TipoVentaNull_ProduceNull(t *testing.T) {
	t.Parallel()
	v := ventaFull()
	v.TipoVenta, v.Latitud, v.Longitud = nil, nil, nil
	v.Articulos, v.Imagenes = nil, nil
	h := router(&fakeReader{venta: v, found: true}, &fakeStore{}, withVer())
	m := decode(t, get(h, "/ventas/archivo/"+ventaID.String()))
	assert.Nil(t, m["tipo_venta"])
	assert.Contains(t, m, "tipo_venta")
	assert.Nil(t, m["latitud"])
	assert.Equal(t, "—", m["plan_texto"])
	assert.Equal(t, []any{}, m["articulos"])
	assert.Equal(t, []any{}, m["imagenes"])
}

func TestObtenerVentaArchivo_NoExiste_404ConCodigo(t *testing.T) {
	t.Parallel()
	h := router(&fakeReader{}, &fakeStore{}, withVer())
	rec := get(h, "/ventas/archivo/"+ventaID.String())
	require.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "code=venta_archivo_no_encontrada")
}

func TestObtenerVentaArchivo_SinPermisoVer_403(t *testing.T) {
	t.Parallel()
	h := router(&fakeReader{venta: ventaFull(), found: true}, &fakeStore{}, &auth.CurrentUser{})
	assert.Equal(t, http.StatusForbidden, get(h, "/ventas/archivo/"+ventaID.String()).Code)
}

func TestObtenerVentaArchivo_NoAutenticado_401(t *testing.T) {
	t.Parallel()
	h := router(&fakeReader{venta: ventaFull(), found: true}, &fakeStore{}, nil)
	assert.Equal(t, http.StatusUnauthorized, get(h, "/ventas/archivo/"+ventaID.String()).Code)
}

func TestObtenerVentaArchivo_IdNoUuid_422(t *testing.T) {
	t.Parallel()
	h := router(&fakeReader{}, &fakeStore{}, withVer())
	assert.Equal(t, http.StatusUnprocessableEntity, get(h, "/ventas/archivo/no-es-uuid").Code)
}
