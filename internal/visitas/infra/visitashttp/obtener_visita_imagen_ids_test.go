// Contract tests for `imagen_ids` in GET /visitas/{id} — the server half of
// the phone's "existencia completa" proof (spec visitas §4.2-3, §4.3-4).
//
// They read the RAW JSON, not a decoded struct: the property under test is
// the wire shape. A decoded []string cannot tell `[]` from `null` from an
// absent key, and the phone must tell all three apart — an absent key is an
// old server, `[]` is "this visita has no photos".
//
//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// getVisitaRaw issues GET /visitas/{id} and returns the status plus the top
// level of the JSON body, keys mapped to their undecoded values.
func getVisitaRaw(t *testing.T, svc *app.Service, id uuid.UUID) (int, map[string]json.RawMessage, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	mountWithUser(visitaUser(), svc).ServeHTTP(rec, obtenerVisitaRequest(id.String()))
	if rec.Code != http.StatusOK {
		return rec.Code, nil, rec.Body.String()
	}
	var top map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &top), "body=%s", rec.Body.String())
	return rec.Code, top, rec.Body.String()
}

func imagenUpload(visitaID, imagenID uuid.UUID) app.ImagenUploadInput {
	const body = "jpeg-bytes"
	return app.ImagenUploadInput{
		ImagenID:    imagenID,
		StorageKind: domain.StorageKindFilesystem,
		StorageKey:  "visitas/" + visitaID.String() + "/" + imagenID.String() + ".jpg",
		Mime:        domain.MimeJPEG,
		SizeBytes:   int64(len(body)),
		Body:        strings.NewReader(body),
	}
}

func TestHTTP_ObtenerVisita_ImagenIDs_SinFotosEsArregloVacioNoNull(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	id := seedVisita(t, f.svc, f.repo)

	code, top, body := getVisitaRaw(t, f.svc, id)
	require.Equal(t, http.StatusOK, code, "body=%s", body)

	raw, ok := top["imagen_ids"]
	require.True(t, ok, "imagen_ids debe venir SIEMPRE: su ausencia significa servidor viejo; body=%s", body)
	assert.JSONEq(t, `[]`, string(raw), "sin fotos es [] — nunca null; body=%s", body)
	assert.NotEqual(t, "null", string(raw))
}

func TestHTTP_ObtenerVisita_ImagenIDs_ConFotosDevuelveLasConfirmadasOrdenadas(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	visitaID := uuid.New()
	a := uuid.MustParse("00000000-0000-4000-8000-00000000000b")
	b := uuid.MustParse("00000000-0000-4000-8000-00000000000a")
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), app.RegistrarVisitaInput{
		ID: visitaID, Cobrador: "Ramírez García, Jorge", CobradorID: 42, Fecha: fixedNow.Add(-time.Hour),
		FormaCobroID: 87327, Lat: 19.432608, Lng: -99.133209,
		TipoVisita: string(domain.TipoVisitaNoSeEncontraba), ZonaClienteID: 7, ClienteID: 11486,
	}, []app.ImagenUploadInput{imagenUpload(visitaID, a), imagenUpload(visitaID, b)}, uuid.New())
	require.NoError(t, err)

	code, top, body := getVisitaRaw(t, f.svc, visitaID)
	require.Equal(t, http.StatusOK, code, "body=%s", body)

	var ids []string
	require.NoError(t, json.Unmarshal(top["imagen_ids"], &ids))
	assert.Equal(t, []string{b.String(), a.String()}, ids)

	// Los campos de siempre siguen ahí, en el mismo nivel (aditivo).
	var gotID string
	require.NoError(t, json.Unmarshal(top["id"], &gotID))
	assert.Equal(t, visitaID.String(), gotID)
	for _, k := range []string{"cliente_id", "cobrador_id", "cobrador", "forma_cobro_id", "lat", "lng", "tipo_visita", "zona_cliente_id", "fecha", "created_at"} {
		assert.Contains(t, top, k, "campo de VisitaDTO perdido al agregar imagen_ids")
	}
}

// Las fotos de OTRA visita no cuentan: un falso positivo aquí haría que el
// teléfono soltara una visita cuyas fotos nunca llegaron.
func TestHTTP_ObtenerVisita_ImagenIDs_NoMezclaFotosDeOtraVisita(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	conFotos := uuid.New()
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), app.RegistrarVisitaInput{
		ID: conFotos, Cobrador: "Ramírez García, Jorge", CobradorID: 42, Fecha: fixedNow.Add(-time.Hour),
		FormaCobroID: 87327, Lat: 19.432608, Lng: -99.133209,
		TipoVisita: string(domain.TipoVisitaNoSeEncontraba), ZonaClienteID: 7, ClienteID: 11486,
	}, []app.ImagenUploadInput{imagenUpload(conFotos, uuid.New())}, uuid.New())
	require.NoError(t, err)
	sinFotos := seedVisita(t, f.svc, f.repo)

	code, top, body := getVisitaRaw(t, f.svc, sinFotos)
	require.Equal(t, http.StatusOK, code, "body=%s", body)
	assert.JSONEq(t, `[]`, string(top["imagen_ids"]))
}

// 404 de visita inexistente no cambia con el campo nuevo.
func TestHTTP_ObtenerVisita_ImagenIDs_VisitaInexistenteSigue404(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	code, _, body := getVisitaRaw(t, f.svc, uuid.New())
	require.Equal(t, http.StatusNotFound, code, "body=%s", body)
	assert.Contains(t, body, "visita_not_found")
	assert.NotContains(t, body, "imagen_ids")
}

// Si leer las fotos falla, la respuesta es 5xx y NO trae imagen_ids: un 200
// con la visita y `[]` le diría al teléfono "el servidor no tiene fotos"
// cuando el servidor no lo sabe.
func TestHTTP_ObtenerVisita_ImagenIDs_ErrorAlLeerFotosEs5xxSinImagenIDs(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	id := seedVisita(t, f.svc, f.repo)
	f.imgRepo.listErr = errors.New("firebird connection reset")

	code, _, body := getVisitaRaw(t, f.svc, id)
	assert.GreaterOrEqual(t, code, 500, "body=%s", body)
	assert.Less(t, code, 600, "body=%s", body)
	assert.NotContains(t, body, "imagen_ids", "un error nunca lleva imagen_ids; body=%s", body)
}

// ─── Fila Y archivo (E-VIS-022) ───────────────────────────────────────────

func registrarDosFotosHTTP(t *testing.T, f multipartFixture) (uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	visitaID, a, b := uuid.New(), uuid.New(), uuid.New()
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), app.RegistrarVisitaInput{
		ID: visitaID, Cobrador: "Ramírez García, Jorge", CobradorID: 42, Fecha: fixedNow.Add(-time.Hour),
		FormaCobroID: 87327, Lat: 19.432608, Lng: -99.133209,
		TipoVisita: string(domain.TipoVisitaNoSeEncontraba), ZonaClienteID: 7, ClienteID: 11486,
	}, []app.ImagenUploadInput{imagenUpload(visitaID, a), imagenUpload(visitaID, b)}, uuid.New())
	require.NoError(t, err)
	return visitaID, a, b
}

func TestHTTP_ObtenerVisita_E_VIS_022_FilaSinArchivoNoSeLista(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	visitaID, a, b := registrarDosFotosHTTP(t, f)
	delete(f.store.blobs, "visitas/"+visitaID.String()+"/"+a.String()+".jpg")

	code, top, body := getVisitaRaw(t, f.svc, visitaID)
	require.Equal(t, http.StatusOK, code, "body=%s", body)
	var ids []string
	require.NoError(t, json.Unmarshal(top["imagen_ids"], &ids))
	assert.Equal(t, []string{b.String()}, ids, "la foto sin archivo no se lista; body=%s", body)
}

func TestHTTP_ObtenerVisita_E_VIS_022_ErrorDeDiscoEs5xxSinImagenIDs(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	visitaID, _, _ := registrarDosFotosHTTP(t, f)
	f.store.existsErr = errors.New("permission denied")

	code, _, body := getVisitaRaw(t, f.svc, visitaID)
	assert.GreaterOrEqual(t, code, 500, "body=%s", body)
	assert.Less(t, code, 600, "body=%s", body)
	assert.NotContains(t, body, "imagen_ids", "un error de disco nunca es una lista corta; body=%s", body)
}
