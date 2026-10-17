//nolint:misspell // vocabulario de visitas en español (imagen, visita) por convención del proyecto.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/auth/infra/authhttp"
	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	"github.com/abdimuy/msp-api/internal/platform/middleware"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// Mediciones de la cadena de POST /v2/visitas tal como la monta
// provideRootHandler (server.go:196-212 la raíz, :364-378 el grupo de visitas):
//
//	BodyLimit(10 MiB) → MinAppVersion → visitasCapture.OutsideAuth →
//	authn.Handler → visitasCapture.InsideAuth → visitashttp.MountRouter
//
// Lo real: la config de captura de visitas (provideFailedIntentCapturas), el
// par captureAroundAuth, authn.Handler, MinAppVersion, BodyLimit y el router
// del módulo. Lo falso: el Store y el Blob de la bandeja y los repos de
// visitas (en memoria). NO es provideRootHandler: ese constructor pide 25
// dependencias de todos los módulos; esta función replica su ORDEN de montaje
// para visitas, y si server.go cambia el orden esta réplica no se entera.

// maxBodyMBPorOmision es el envDefault de HTTP_MAX_BODY_SIZE_MB (config.go:428).
const maxBodyMBPorOmision = 10

var cadenaAhora = time.Date(2026, 7, 29, 12, 0, 0, 0, time.UTC)

// ─── bandeja falsa ───────────────────────────────────────────────────────────

type cadenaStore struct {
	failedintent.Store // solo Save y MarkResolvedByKeys se usan en esta cadena

	mu      sync.Mutex
	saveErr error
	llamado int
	filas   []failedintent.Intent
}

func (s *cadenaStore) Save(_ context.Context, i failedintent.Intent) (failedintent.SaveOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.llamado++
	if s.saveErr != nil {
		return failedintent.SaveOutcome{}, s.saveErr
	}
	s.filas = append(s.filas, i)
	return failedintent.SaveOutcome{}, nil
}

// MarkResolvedByKeys es lo que la captura llama tras un 2xx (cerrarPorExito).
func (s *cadenaStore) MarkResolvedByKeys(context.Context, string, []string, time.Time) (int64, error) {
	return 0, nil
}

func (s *cadenaStore) n() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.filas)
}

type cadenaBlob struct{}

func (cadenaBlob) Save(_ context.Context, id uuid.UUID, body io.Reader, _ int64) (string, error) {
	_, err := io.Copy(io.Discard, body)
	return "failed-intents/" + id.String(), err
}

func (cadenaBlob) Open(context.Context, string) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(nil)), nil
}
func (cadenaBlob) Delete(context.Context, string) error { return nil }

// ─── repos de visitas en memoria ─────────────────────────────────────────────

type cadenaVisitas struct {
	mu   sync.Mutex
	byID map[uuid.UUID]*domain.Visita
}

func (r *cadenaVisitas) Insert(_ context.Context, v *domain.Visita) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.byID[v.ID()]; ok {
		return domain.ErrVisitaYaExiste
	}
	r.byID[v.ID()] = v
	return nil
}

func (r *cadenaVisitas) FindByID(_ context.Context, id uuid.UUID) (*domain.Visita, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if v, ok := r.byID[id]; ok {
		return v, nil
	}
	return nil, domain.ErrVisitaNoEncontrada
}

func (r *cadenaVisitas) FindExistingIDs(_ context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []uuid.UUID{}
	for _, id := range ids {
		if _, ok := r.byID[id]; ok {
			out = append(out, id)
		}
	}
	return out, nil
}

type cadenaImagenes struct {
	visitasoutbound.VisitasImagenesRepo // solo Insert/FindImagenIDs se usan al registrar
}

func (cadenaImagenes) InsertImagen(context.Context, uuid.UUID, *domain.Imagen) error {
	return nil
}

func (cadenaImagenes) FindImagenIDs(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return nil, nil
}

type cadenaStorage struct {
	visitasoutbound.StorageProvider // solo Store/Delete se usan al registrar
}

func (cadenaStorage) Store(_ context.Context, _, _ string, _ int64, body io.Reader) error {
	_, err := io.Copy(io.Discard, body)
	return err
}
func (cadenaStorage) Delete(context.Context, string) error { return nil }

type cadenaTx struct{}

func (cadenaTx) RunInTx(ctx context.Context, fn func(context.Context) error) error { return fn(ctx) }

type cadenaReloj struct{}

func (cadenaReloj) Now() time.Time { return cadenaAhora }

// ─── la cadena ───────────────────────────────────────────────────────────────

func armarCadenaVisitas(minAppVersion string, store failedintent.Store) http.Handler {
	svc := visitasapp.NewService(
		&cadenaVisitas{byID: map[uuid.UUID]*domain.Visita{}},
		cadenaReloj{},
		visitasapp.WithImagenes(cadenaImagenes{}, cadenaStorage{}, cadenaTx{}),
	)
	cfg := &config.Config{}
	cfg.FailedIntent.MaxMultipartBytes = 52428800 // envDefault de FAILEDINTENT_MAX_MULTIPART_BYTES (config.go:191)
	capturas := provideFailedIntentCapturas(store, cadenaBlob{}, nil, cfg)
	visitasCapture := captureAroundAuth(capturas.Visitas)
	authn := authhttp.NewAuthnMiddleware(nil, nil, nil)
	cobrador := auth.CurrentUser{
		ID:          uuid.New(),
		FirebaseUID: "fb-uid-cobrador",
		Email:       "jorge.ramirez@muebleriamsp.mx",
		Nombre:      "Jorge Ramírez García",
		Permisos:    []string{string(auth.PermCobranzaVerPagos)},
	}

	r := chi.NewRouter()
	r.Use(
		middleware.BodyLimit(int64(maxBodyMBPorOmision)*1024*1024),
		middleware.MinAppVersion(minAppVersion),
	)
	r.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			// txInjectorFor (capture_401_test.go) planta al cobrador como lo
			// haría authn con un token válido; authn.Handler respeta al usuario
			// ya plantado.
			r.Use(txInjectorFor(context.Background(), &cobrador),
				visitasCapture.OutsideAuth, authn.Handler, visitasCapture.InsideAuth)
			visitashttp.MountRouter(r, svc)
		})
	})
	return r
}

func visitaJSON(id string) string {
	return `{"id":"` + id + `","cliente_id":11486,"cobrador_id":42,` +
		`"cobrador":"Ramírez García, Jorge","forma_cobro_id":87327,"lat":19.432608,` +
		`"lng":-99.133209,"nota":"María salió, vuelve mañana","tipo_visita":"No se encontraba",` +
		`"zona_cliente_id":7,"fecha":"2026-07-29T11:00:00Z"}`
}

type respuestaCadena struct {
	code      int
	capturada string
	cuerpo    string
}

func postCadena(t *testing.T, h http.Handler, id, contentType string, body []byte, appVersion string) respuestaCadena {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v2/visitas", bytes.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Idempotency-Key", id)
	if appVersion != "" {
		req.Header.Set(middleware.HeaderAppVersion, appVersion)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out := respuestaCadena{
		code: rec.Code, capturada: rec.Header().Get(failedintent.HeaderIntentCaptured), cuerpo: rec.Body.String(),
	}
	corto := out.cuerpo
	if len(corto) > 400 {
		corto = corto[:400]
	}
	t.Logf("MEDICION cuerpo=%d B app=%q -> HTTP %d %s=%q %s",
		len(body), appVersion, out.code, failedintent.HeaderIntentCaptured, out.capturada, corto)
	return out
}

// ─── E-VIS-001 (a): MinAppVersion responde 409 sin fila ──────────────────────

// MinAppVersion va en la cadena raíz, antes de la captura (server.go:210 contra
// :364), así que su 409 app_version_no_soportada no deja fila; y el worker de
// visitas de hoy marca enviada la visita ante un 409 en el intento 1 (E-VIS-001).
func TestEVIS001_MinAppVersionRechazaConConflictoSinFilaEnLaBandeja(t *testing.T) {
	t.Parallel()
	const telefono = "2.20.0"

	t.Run("medicion: version minima 9.0.0", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		got := postCadena(t, armarCadenaVisitas("9.0.0", st), id, "application/json", []byte(visitaJSON(id)), telefono)
		assert.Equal(t, http.StatusConflict, got.code)
		assert.Contains(t, got.cuerpo, "app_version_no_soportada")
		assert.Equal(t, 0, st.llamado, "E-VIS-001: el 409 de versión no pasa por la captura")
		assert.Empty(t, got.capturada)
	})
	t.Run("control: sin version minima la visita entra", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		got := postCadena(t, armarCadenaVisitas("", st), id, "application/json", []byte(visitaJSON(id)), telefono)
		assert.Equal(t, http.StatusCreated, got.code)
		assert.Equal(t, 0, st.n())
	})
	t.Run("control: la misma cadena si captura un 422", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		malo := strings.Replace(visitaJSON(id), `"tipo_visita":"No se encontraba"`, `"tipo_visita":"no-existe"`, 1)
		got := postCadena(t, armarCadenaVisitas("", st), id, "application/json", []byte(malo), telefono)
		assert.Equal(t, http.StatusUnprocessableEntity, got.code)
		assert.Equal(t, 1, st.n(), "la captura está viva en esta cadena")
		assert.NotEmpty(t, got.capturada, "X-Intent-Captured lleva el id de la fila")
	})
}

// ─── E-VIS-001 (b): Store.Save falla → 4xx sin fila ──────────────────────────

// Si Store.Save falla, saveIntent devuelve false (failedintent.go:1092-1106) y
// la respuesta sale igual, sin fila y sin X-Intent-Captured. El teléfono de
// hoy suelta ese 4xx en el intento 1 (E-VIS-001).
func TestEVIS001_StoreQueFallaDejaElRechazoSinFila(t *testing.T) {
	t.Parallel()
	id := uuid.NewString()
	malo := []byte(strings.Replace(visitaJSON(id), `"tipo_visita":"No se encontraba"`, `"tipo_visita":"no-existe"`, 1))

	roto := &cadenaStore{saveErr: errors.New("pool de firebird trabado")}
	got := postCadena(t, armarCadenaVisitas("", roto), id, "application/json", malo, "2.20.0")
	assert.Equal(t, http.StatusUnprocessableEntity, got.code)
	assert.Positive(t, roto.llamado, "la captura sí intentó guardar")
	assert.Equal(t, 0, roto.n(), "E-VIS-001: sin fila")
	assert.Empty(t, got.capturada, "E-VIS-001: sin X-Intent-Captured")

	sano := &cadenaStore{}
	ctrl := postCadena(t, armarCadenaVisitas("", sano), id, "application/json", malo, "2.20.0")
	assert.Equal(t, http.StatusUnprocessableEntity, ctrl.code)
	assert.Equal(t, 1, sano.n(), "control: con Store sano queda 1 fila")
	assert.NotEmpty(t, ctrl.capturada, "X-Intent-Captured lleva el id de la fila")
}

// ─── E-VIS-003: lo que sí rige, por formato ──────────────────────────────────

// JSON: la captura lee el cuerpo con tope de 256 KiB (DefaultBodyCapBytes,
// failedintent.go:79) y le pasa al handler el cuerpo YA TRUNCADO
// (failedintent.go:664-676, :1220-1235). Arriba de 256 KiB la visita JSON es
// un 422 con fila truncada.
func TestEVIS003_CadenaJSONSeRompeEnLos256KiBDeLaCaptura(t *testing.T) {
	t.Parallel()
	pad := func(id string, n int) []byte {
		js := visitaJSON(id)
		return []byte(strings.Repeat(" ", n-len(js)) + js)
	}

	st := &cadenaStore{}
	id := uuid.NewString()
	debajo := postCadena(t, armarCadenaVisitas("", st), id, "application/json", pad(id, 200<<10), "")
	assert.Equal(t, http.StatusCreated, debajo.code, "control: 200 KiB de JSON entra")
	assert.Equal(t, 0, st.n())

	st2 := &cadenaStore{}
	id2 := uuid.NewString()
	encima := postCadena(t, armarCadenaVisitas("", st2), id2, "application/json", pad(id2, (256<<10)+64), "")
	assert.Equal(t, http.StatusUnprocessableEntity, encima.code, "E-VIS-003: 256 KiB + 64 B de JSON es 422")
	require.Equal(t, 1, st2.n())
	t.Logf("MEDICION fila: BodyTruncated=%v len(Body)=%d ErrorCode=%q",
		st2.filas[0].BodyTruncated, len(st2.filas[0].Body), st2.filas[0].ErrorCode)
	assert.True(t, st2.filas[0].BodyTruncated, "la fila guarda el cuerpo truncado")
	// El cuerpo truncado ya no es JSON válido y se guarda como cadena JSON
	// (normaliseBody, failedintent.go:1382-1397): lo que queda son 256 KiB.
	var guardado string
	require.NoError(t, json.Unmarshal(st2.filas[0].Body, &guardado))
	assert.Len(t, guardado, 256<<10)
}

// Multipart: la captura no trunca (va a blob, tope 50 MiB); manda el
// BodyLimit de 10 MiB y al pasarlo la respuesta es 500 con fila.
func TestEVIS003_CadenaMultipartSeRompeEnLos10MiBDelBodyLimit(t *testing.T) {
	t.Parallel()
	conFoto := func(id string, n int) ([]byte, string) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		require.NoError(t, mw.WriteField("datos", visitaJSON(id)))
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="imagen"; filename="foto.jpg"`)
		h.Set("Content-Type", "image/jpeg")
		part, err := mw.CreatePart(h)
		require.NoError(t, err)
		_, err = part.Write(bytes.Repeat([]byte{0xFF}, n))
		require.NoError(t, err)
		require.NoError(t, mw.WriteField("id_0", uuid.NewString()))
		require.NoError(t, mw.Close())
		return buf.Bytes(), mw.FormDataContentType()
	}

	st := &cadenaStore{}
	id := uuid.NewString()
	b, ct := conFoto(id, (10<<20)-4096)
	debajo := postCadena(t, armarCadenaVisitas("", st), id, ct, b, "")
	assert.Equal(t, http.StatusCreated, debajo.code, "control: justo bajo 10 MiB entra")
	assert.Equal(t, 0, st.n())

	st2 := &cadenaStore{}
	id2 := uuid.NewString()
	b2, ct2 := conFoto(id2, (10<<20)+1024)
	encima := postCadena(t, armarCadenaVisitas("", st2), id2, ct2, b2, "")
	assert.Equal(t, http.StatusInternalServerError, encima.code, "E-VIS-003: sobre 10 MiB es 500, no 413")
	assert.Equal(t, 1, st2.n(), "el 500 deja fila")
}
