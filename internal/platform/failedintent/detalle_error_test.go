//nolint:misspell // Spanish vocabulary by convention.
package failedintent_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/failedintent"
)

// E-INF-030: el handler puede entregar a la bandeja el código real y una
// descripción interna por el contexto (failedintent.SetErrorDetail), aunque el
// cuerpo HTTP sea genérico. Si nadie la llena, la fila sale del cuerpo como
// siempre (el golden de pagos y ventas lo fija byte por byte).

// cuerpoGenerico503 es lo que responde visitas a un apperror 5xx desde
// E-VIS-110: el mensaje genérico y el código dentro de errors[].
const cuerpoGenerico503 = `{"title":"Service Unavailable","status":503,` +
	`"detail":"ocurrió un error interno","errors":[{"message":"code=codigo_del_cuerpo"}]}`

// handlerConDetalle llena el portador (si code o message no son vacíos) y
// responde el cuerpo genérico con status.
func handlerConDetalle(status int, code, message string, llenado *bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if code != "" || message != "" {
			ok := failedintent.SetErrorDetail(r.Context(), code, message)
			if llenado != nil {
				*llenado = ok
			}
		}
		w.Header().Set("Content-Type", "application/problem+json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, cuerpoGenerico503)
	})
}

func capturarConDetalle(t *testing.T, cfg failedintent.Config, h http.Handler, multipart bool) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v2/ventas", strings.NewReader(`{"a":1}`))
	req.Header.Set("Content-Type", "application/json")
	if multipart {
		req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	}
	rec := httptest.NewRecorder()
	failedintent.CaptureMiddleware(cfg)(h).ServeHTTP(rec, req)
	return rec
}

func TestSetErrorDetail_EINF030_LaBandejaPrefiereElPortador(t *testing.T) {
	t.Parallel()
	for _, multipart := range []bool{false, true} {
		store := &fakeStore{}
		cfg := newTestConfig(store, 1024)
		if multipart {
			cfg.Blob = newFakeBlobStore()
		}
		var llenado bool
		rec := capturarConDetalle(t, cfg, handlerConDetalle(http.StatusServiceUnavailable,
			"visita_escritura_reintentos_agotados", "no se pudo guardar (causa: plazo agotado)", &llenado), multipart)

		require.True(t, llenado, "con el middleware delante el portador existe")
		require.Equal(t, 1, store.count())
		got := store.first()
		assert.Equal(t, "visita_escritura_reintentos_agotados", got.ErrorCode, "multipart=%t", multipart)
		assert.Equal(t, "no se pudo guardar (causa: plazo agotado)", got.ErrorMessage, "multipart=%t", multipart)
		// La respuesta no cambia: el portador sólo va a la bandeja.
		assert.JSONEq(t, cuerpoGenerico503, rec.Body.String())
	}
}

func TestSetErrorDetail_EINF030_SinLlenarSaleDelCuerpo(t *testing.T) {
	t.Parallel()
	store := &fakeStore{}
	capturarConDetalle(t, newTestConfig(store, 1024), handlerConDetalle(http.StatusServiceUnavailable, "", "", nil), false)
	require.Equal(t, 1, store.count())
	assert.Equal(t, "codigo_del_cuerpo", store.first().ErrorCode)
	assert.Equal(t, "ocurrió un error interno", store.first().ErrorMessage)
}

func TestSetErrorDetail_EINF030_CadaCampoCaeAlCuerpoPorSeparado(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre, code, message, wantCode, wantMessage string
	}{
		{"solo_mensaje", "", "detalle interno", "codigo_del_cuerpo", "detalle interno"},
		{"solo_codigo", "codigo_real", "", "codigo_real", "ocurrió un error interno"},
		// Un código que no es token (espacios, no ASCII) no es un código: la
		// columna es ASCII y Firebird rechazaría la fila entera.
		{"codigo_no_token", "no es código", "detalle", "codigo_del_cuerpo", "detalle"},
		{"codigo_no_ascii", "código_ñ", "detalle", "codigo_del_cuerpo", "detalle"},
	}
	for _, c := range casos {
		store := &fakeStore{}
		capturarConDetalle(t, newTestConfig(store, 1024),
			handlerConDetalle(http.StatusInternalServerError, c.code, c.message, nil), false)
		require.Equal(t, 1, store.count(), c.nombre)
		assert.Equal(t, c.wantCode, store.first().ErrorCode, c.nombre)
		assert.Equal(t, c.wantMessage, store.first().ErrorMessage, c.nombre)
	}
}

func TestSetErrorDetail_EINF030_RecortaLargos(t *testing.T) {
	t.Parallel()
	store := &fakeStore{}
	largo := strings.Repeat("ñ", 5000)
	capturarConDetalle(t, newTestConfig(store, 1024),
		handlerConDetalle(http.StatusInternalServerError, strings.Repeat("x", 95), largo, nil), false)
	require.Equal(t, 1, store.count())
	got := store.first()
	assert.Len(t, got.ErrorCode, 80, "ERROR_CODE es VARCHAR(80)")
	assert.True(t, utf8.ValidString(got.ErrorMessage), "el recorte no parte una runa")
	assert.LessOrEqual(t, len(got.ErrorMessage), failedintent.ErrorDetailMessageMaxBytes)
	assert.NotEmpty(t, got.ErrorMessage)
}

func TestSetErrorDetail_EINF030_SinMiddlewareNoHaceNada(t *testing.T) {
	t.Parallel()
	assert.False(t, failedintent.SetErrorDetail(context.Background(), "x", "y"))
}

// Dos instancias anidadas (OutsideAuth + InsideAuth, como en server.go)
// comparten un solo portador: lo que el handler llena lo ve la que persiste.
func TestSetErrorDetail_EINF030_InstanciasAnidadasCompartenPortador(t *testing.T) {
	t.Parallel()
	storeFuera, storeDentro := &fakeStore{}, &fakeStore{}
	fuera := newTestConfig(storeFuera, 1024)
	fuera.CaptureStatuses = []int{http.StatusForbidden}
	dentro := newTestConfig(storeDentro, 1024)
	// La de dentro también casa (planta su propio portador si no hay uno),
	// pero sólo persiste 401: el 403 lo guarda la de fuera, que debe ver lo que
	// el handler llenó.
	dentro.CaptureStatuses = []int{http.StatusUnauthorized}

	h := failedintent.CaptureMiddleware(fuera)(failedintent.CaptureMiddleware(dentro)(
		handlerConDetalle(http.StatusForbidden, "usuario_inactivo_real", "detalle 403", nil)))
	req := httptest.NewRequest(http.MethodPost, "/v2/ventas", strings.NewReader(`{}`))
	req.Header.Set("Content-Type", "application/json")
	h.ServeHTTP(httptest.NewRecorder(), req)

	require.Equal(t, 0, storeDentro.count())
	require.Equal(t, 1, storeFuera.count())
	assert.Equal(t, "usuario_inactivo_real", storeFuera.first().ErrorCode)
	assert.Equal(t, "detalle 403", storeFuera.first().ErrorMessage)
}
