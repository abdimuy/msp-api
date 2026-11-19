//nolint:misspell // archivo vocabulary is Spanish per project convention.
package archivohttp_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	"github.com/abdimuy/msp-api/internal/auth"
)

func imgReader() *fakeReader {
	v := ventaFull()
	return &fakeReader{venta: v, found: true, imagen: v.Imagenes[0], imagenOK: true}
}

const imgPath = "/ventas/archivo/11111111-2222-3333-4444-555555555555/imagenes/img-1"

func TestObtenerImagenArchivo_OK(t *testing.T) {
	t.Parallel()
	rec := get(router(imgReader(), &fakeStore{}, withVer()), imgPath)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "JPEGBYTES", rec.Body.String())
	assert.Equal(t, "image/jpeg", rec.Header().Get("Content-Type"))
	assert.Equal(t, "9", rec.Header().Get("Content-Length"))
	assert.Equal(t, `"img-1"`, rec.Header().Get("ETag"))
	assert.Equal(t, "private, max-age=31536000, immutable", rec.Header().Get("Cache-Control"))
}

func TestObtenerImagenArchivo_304ConIfNoneMatch(t *testing.T) {
	t.Parallel()
	rec := get(router(imgReader(), &fakeStore{}, withVer()), imgPath, "If-None-Match", `"img-1"`)
	assert.Equal(t, http.StatusNotModified, rec.Code)
	assert.Empty(t, rec.Body.String())
	assert.Equal(t, `"img-1"`, rec.Header().Get("ETag"))
}

func TestObtenerImagenArchivo_ArchivoFaltanteEnDisco_404ArchivoImagenNoEncontrada(t *testing.T) {
	t.Parallel()
	st := &fakeStore{err: outbound.ErrObjetoNoEncontrado}
	rec := get(router(imgReader(), st, withVer()), imgPath)
	require.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "code=archivo_imagen_no_encontrada")
}

func TestObtenerImagenArchivo_VentaNoExiste_404VentaArchivoNoEncontrada(t *testing.T) {
	t.Parallel()
	rec := get(router(&fakeReader{}, &fakeStore{}, withVer()), imgPath)
	require.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "code=venta_archivo_no_encontrada")
}

func TestObtenerImagenArchivo_ImagenDeOtraVenta_404(t *testing.T) {
	t.Parallel()
	rd := imgReader()
	rd.imagenOK = false
	st := &fakeStore{}
	rec := get(router(rd, st, withVer()), imgPath)
	require.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "code=archivo_imagen_no_encontrada")
	assert.Zero(t, st.calls)
}

func TestObtenerImagenArchivo_SinPermiso_403(t *testing.T) {
	t.Parallel()
	assert.Equal(t, http.StatusForbidden, get(router(imgReader(), &fakeStore{}, &auth.CurrentUser{}), imgPath).Code)
}

func TestObtenerImagenArchivo_NoAutenticado_401(t *testing.T) {
	t.Parallel()
	assert.Equal(t, http.StatusUnauthorized, get(router(imgReader(), &fakeStore{}, nil), imgPath).Code)
}

func TestObtenerImagenArchivo_ImgIdConTraversal_NoTocaStorage(t *testing.T) {
	t.Parallel()
	st := &fakeStore{}
	rec := get(router(imgReader(), st, withVer()),
		"/ventas/archivo/11111111-2222-3333-4444-555555555555/imagenes/..%2F..%2Fx")
	assert.Contains(t, []int{http.StatusBadRequest, http.StatusNotFound}, rec.Code)
	assert.Zero(t, st.calls)
}

func mimeServed(t *testing.T, mimeIn string) string {
	t.Helper()
	rd := imgReader()
	rd.imagen.Mime = mimeIn
	rec := get(router(rd, &fakeStore{}, withVer()), imgPath)
	require.Equal(t, http.StatusOK, rec.Code)
	return rec.Header().Get("Content-Type")
}

func TestObtenerImagenArchivo_ContentTypePermitido(t *testing.T) {
	t.Parallel()
	assert.Equal(t, "image/png", mimeServed(t, "image/png"))
	assert.Equal(t, "image/jpeg", mimeServed(t, "IMAGE/JPEG; charset=x"))
	assert.Equal(t, "application/octet-stream", mimeServed(t, "text/html"))
	assert.Equal(t, "application/octet-stream", mimeServed(t, ""))
}

func TestObtenerImagenArchivo_IfNoneMatch_WeakListaYComodin(t *testing.T) {
	t.Parallel()
	h := router(imgReader(), &fakeStore{}, withVer())
	for _, v := range []string{`W/"img-1"`, `"x", "img-1-no", "img-1"`, `"x", W/"img-1"`, `*`} {
		if v == `"x", "img-1-no", "img-1"` {
			v = `"x", "otro", "img-1"`
		}
		assert.Equal(t, http.StatusNotModified, get(h, imgPath, "If-None-Match", v).Code, v)
	}
	assert.Equal(t, http.StatusOK, get(h, imgPath, "If-None-Match", `"otro"`).Code)
}

func TestObtenerImagenArchivo_304NoSaltaAuth(t *testing.T) {
	t.Parallel()
	assert.Equal(t, http.StatusUnauthorized, get(router(imgReader(), &fakeStore{}, nil), imgPath, "If-None-Match", `"img-1"`).Code)
	assert.Equal(t, http.StatusForbidden, get(router(imgReader(), &fakeStore{}, &auth.CurrentUser{}), imgPath, "If-None-Match", `"img-1"`).Code)
}

func TestWritePlainError_MensajeConComillasEsJSONValido(t *testing.T) {
	t.Parallel()
	rd := imgReader()
	rd.imagenOK = false
	rec := get(router(rd, &fakeStore{}, withVer()), "/ventas/archivo/11111111-2222-3333-4444-555555555555/imagenes/a%22b")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.True(t, json.Valid(rec.Body.Bytes()))
}
