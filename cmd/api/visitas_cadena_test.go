//nolint:misspell // vocabulario de visitas en español (imagen, visita) por convención del proyecto.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"mime"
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
	failedintentblobfs "github.com/abdimuy/msp-api/internal/platform/failedintent/blobfs"
	"github.com/abdimuy/msp-api/internal/platform/middleware"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// Mediciones de la cadena de POST /v2/visitas tal como la monta
// provideRootHandler (server.go:191-218 la raíz, :366-388 el grupo de visitas):
//
//	limiteDeCuerpoRaiz → MinAppVersion → RejectUncapturableBody →
//	visitasCapture.OutsideAuth → authn.Handler → visitasCapture.InsideAuth →
//	visitashttp.MountRouter(WithMaxBodyBytes)
//
// Lo real: la config de captura de visitas (provideFailedIntentCapturas), el
// par captureAroundAuth, authn.Handler, MinAppVersion, los topes de visitas
// (visitas_tope.go, las mismas funciones que llama server.go) y el router del
// módulo. Lo falso: el Store de la bandeja y los repos de visitas (en memoria);
// el Blob es el real (blobfs en un directorio temporal) donde la prueba
// necesita leer lo guardado. NO es provideRootHandler: ese constructor pide 25
// dependencias de todos los módulos; esta función replica su ORDEN de montaje
// para visitas, y si server.go cambia el orden esta réplica no se entera.

// tokenDePrueba es la cabecera Authorization que manda el teléfono en estas
// pruebas. authn respeta al usuario ya plantado y no la verifica.
const tokenDePrueba = "Bearer token-de-prueba"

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

// RellenarCompromiso is the contract-3 fill (spec §5.2.3). This fake never
// receives compromiso blocks (the chain test sends contract-2 bodies only), so it fails
// loudly instead of pretending to have filled something.
func (*cadenaVisitas) RellenarCompromiso(context.Context, uuid.UUID, *domain.Promesa, *domain.Cita) (int64, error) {
	return 0, errors.New("RellenarCompromiso no se usa en esta prueba")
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

// opcionesCadena elige qué variante de la cadena se arma.
type opcionesCadena struct {
	minAppVersion string
	store         failedintent.Store
	// blob es la bandeja de archivos; nil usa cadenaBlob (descarta).
	blob failedintent.BlobStorage
	// sinTope arma la cadena como era ANTES de E-VIS-020: BodyLimit global
	// para todo y ningún tope propio de visitas. Sirve para reproducir las
	// mediciones de E-VIS-003 y como control de que el tope es lo que cambia.
	sinTope bool
	// maxMultipart reemplaza FAILEDINTENT_MAX_MULTIPART_BYTES (0 = 50 MiB).
	maxMultipart int64
	// imagenes reemplaza el repo de fotos (nil = cadenaImagenes, que acepta
	// todo).
	imagenes visitasoutbound.VisitasImagenesRepo
	// tx reemplaza el dueño de la transacción del camino con fotos (nil =
	// cadenaTx, que corre el closure tal cual).
	tx visitasapp.TxRunner
	// visitas reemplaza el repo de visitas (nil = cadenaVisitas en memoria).
	visitas visitasoutbound.VisitasRepo
}

func armarCadenaVisitas(minAppVersion string, store failedintent.Store) http.Handler {
	return armarCadenaVisitasCon(opcionesCadena{minAppVersion: minAppVersion, store: store})
}

func armarCadenaVisitasCon(o opcionesCadena) http.Handler {
	var imagenes visitasoutbound.VisitasImagenesRepo = cadenaImagenes{}
	if o.imagenes != nil {
		imagenes = o.imagenes
	}
	var tx visitasapp.TxRunner = cadenaTx{}
	if o.tx != nil {
		tx = o.tx
	}
	var visitas visitasoutbound.VisitasRepo = &cadenaVisitas{byID: map[uuid.UUID]*domain.Visita{}}
	if o.visitas != nil {
		visitas = o.visitas
	}
	svc := visitasapp.NewService(
		visitas,
		cadenaReloj{},
		visitasapp.WithImagenes(imagenes, cadenaStorage{}, tx),
	)
	cfg := &config.Config{}
	cfg.HTTP.MaxBodySizeMB = maxBodyMBPorOmision
	cfg.FailedIntent.MaxMultipartBytes = 52428800 // envDefault de FAILEDINTENT_MAX_MULTIPART_BYTES (config.go:191)
	if o.maxMultipart > 0 {
		cfg.FailedIntent.MaxMultipartBytes = o.maxMultipart
	}
	var blob failedintent.BlobStorage = cadenaBlob{}
	if o.blob != nil {
		blob = o.blob
	}
	capturas := provideFailedIntentCapturas(o.store, blob, nil, cfg)
	visitasCapture := captureAroundAuth(capturas.Visitas)
	authn := authhttp.NewAuthnMiddleware(nil, nil, nil)
	cobrador := auth.CurrentUser{
		ID:          uuid.New(),
		FirebaseUID: "fb-uid-cobrador",
		Email:       "jorge.ramirez@muebleriamsp.mx",
		Nombre:      "Jorge Ramírez García",
		Permisos:    []string{string(auth.PermCobranzaVerPagos)},
	}

	// Lo mismo que provideRootHandler: los topes salen de las mismas
	// funciones (visitas_tope.go), no de constantes copiadas aquí.
	topes := topesDeVisitas(cfg, capturas.Visitas)
	limiteRaiz := limiteDeCuerpoRaiz(cfg, topes)
	visitasAntes := []func(http.Handler) http.Handler{topes.fueraDeLaCaptura()}
	montaje := []visitashttp.MountOption{topes.opcionDeMontaje()}
	if o.sinTope {
		limiteRaiz = middleware.BodyLimit(int64(maxBodyMBPorOmision) * 1024 * 1024)
		visitasAntes = nil
		montaje = nil
	}

	r := chi.NewRouter()
	r.Use(
		limiteRaiz,
		middleware.MinAppVersion(o.minAppVersion),
	)
	r.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			// txInjectorFor (capture_401_test.go) planta al cobrador como lo
			// haría authn con un token válido; authn.Handler respeta al usuario
			// ya plantado.
			r.Use(txInjectorFor(context.Background(), &cobrador))
			r.Use(visitasAntes...)
			r.Use(visitasCapture.OutsideAuth, authn.Handler, visitasCapture.InsideAuth)
			visitashttp.MountRouter(r, svc, montaje...)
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
	// El teléfono manda su token; el límite raíz de 20 MiB de visitas solo
	// aplica con él (decisión B, E-VIS-024). El usuario lo planta la cadena.
	req.Header.Set("Authorization", tokenDePrueba)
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

// ─── E-VIS-003: lo que regía ANTES de E-VIS-020, por formato ─────────────────

// Estas dos pruebas arman la cadena SIN el tope de visitas (sinTope), tal como
// estaba server.go cuando se midió E-VIS-003. Se conservan como medición
// reproducible y como control de E-VIS-020: lo que cambia es el tope.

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
	debajo := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st, sinTope: true}), id, "application/json", pad(id, 200<<10), "")
	assert.Equal(t, http.StatusCreated, debajo.code, "control: 200 KiB de JSON entra")
	assert.Equal(t, 0, st.n())

	st2 := &cadenaStore{}
	id2 := uuid.NewString()
	encima := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st2, sinTope: true}), id2, "application/json", pad(id2, (256<<10)+64), "")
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
	debajo := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st, sinTope: true}), id, ct, b, "")
	assert.Equal(t, http.StatusCreated, debajo.code, "control: justo bajo 10 MiB entra")
	assert.Equal(t, 0, st.n())

	st2 := &cadenaStore{}
	blob2 := blobReal(t)
	id2 := uuid.NewString()
	b2, ct2 := conFoto(id2, (10<<20)+1024)
	encima := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st2, sinTope: true, blob: blob2}), id2, ct2, b2, "")
	assert.Equal(t, http.StatusInternalServerError, encima.code, "E-VIS-003: sobre 10 MiB es 500, no 413")
	require.Equal(t, 1, st2.n(), "el 500 deja fila")
	// Lo que guarda esa fila (E-VIS-024): el BodyLimit corta la lectura; la
	// captura conserva lo que llegó, marca la fila truncada y NO la confirma.
	// Antes del arreglo: blob corto, BodyTruncated=false y con cabecera.
	fila := st2.filas[0]
	guardado := leerBlob(t, blob2, fila.BodyBlobPath)
	t.Logf("MEDICION fila sin tope: enviado=%d B blob=%d B BodyTruncated=%v cabecera=%q",
		len(b2), len(guardado), fila.BodyTruncated, encima.capturada)
	assert.Less(t, len(guardado), len(b2), "el blob guarda lo que llegó")
	assert.True(t, fila.BodyTruncated, "E-VIS-024: la fila dice que está incompleta")
	assert.Empty(t, encima.capturada, "E-VIS-024: y no se confirma")
}

// ─── E-VIS-020: por encima del tope, 413 con la visita entera en la bandeja ──

// limiteVisitas es lo que acepta POST /v2/visitas: el mismo HTTP_MAX_BODY_SIZE_MB
// de siempre (10 MiB), ahora como tope propio de la ruta.
const limiteVisitas = maxBodyMBPorOmision << 20

// boundaryFijo hace que el tamaño del sobre multipart sea determinista, para
// armar cuerpos de tamaño exacto.
const boundaryFijo = "visitas-e-vis-020-boundary-fijo-0123456789"

func blobReal(t *testing.T) *failedintentblobfs.Store {
	t.Helper()
	s, err := failedintentblobfs.New(t.TempDir())
	require.NoError(t, err)
	return s
}

func leerBlob(t *testing.T, s failedintent.BlobStorage, path string) []byte {
	t.Helper()
	require.NotEmpty(t, path, "la fila no tiene blob")
	rc, err := s.Open(context.Background(), path)
	require.NoError(t, err)
	defer func() { _ = rc.Close() }()
	b, err := io.ReadAll(rc)
	require.NoError(t, err)
	return b
}

// multipartDeTamano arma una visita con una foto cuyo cuerpo completo mide
// exactamente total bytes. Devuelve el cuerpo, el Content-Type y la foto.
func multipartDeTamano(t *testing.T, id, imagenID string, total int) ([]byte, string, []byte) {
	t.Helper()
	armar := func(foto []byte) ([]byte, string) {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		require.NoError(t, mw.SetBoundary(boundaryFijo))
		require.NoError(t, mw.WriteField("datos", visitaJSON(id)))
		h := make(textproto.MIMEHeader)
		h.Set("Content-Disposition", `form-data; name="imagen"; filename="foto.jpg"`)
		h.Set("Content-Type", "image/jpeg")
		part, err := mw.CreatePart(h)
		require.NoError(t, err)
		_, err = part.Write(foto)
		require.NoError(t, err)
		require.NoError(t, mw.WriteField("id_0", imagenID))
		require.NoError(t, mw.Close())
		return buf.Bytes(), mw.FormDataContentType()
	}
	sobre, _ := armar(nil)
	require.Greater(t, total, len(sobre))
	foto := bytes.Repeat([]byte{0xFF}, total-len(sobre))
	foto[0], foto[1] = 0xFF, 0xD8 // cabecera JPEG, para que no sea una foto vacía cualquiera
	b, ct := armar(foto)
	require.Len(t, b, total)
	return b, ct, foto
}

// postCadenaSinLargo manda el cuerpo sin Content-Length, como un envío por
// trozos (chunked): el servidor no sabe cuánto mide hasta leerlo.
func postCadenaSinLargo(t *testing.T, h http.Handler, id, contentType string, body []byte) respuestaCadena {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/v2/visitas", io.MultiReader(bytes.NewReader(body)))
	require.Equal(t, int64(-1), req.ContentLength, "la petición va sin Content-Length")
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Idempotency-Key", id)
	req.Header.Set("Authorization", tokenDePrueba)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out := respuestaCadena{
		code: rec.Code, capturada: rec.Header().Get(failedintent.HeaderIntentCaptured), cuerpo: rec.Body.String(),
	}
	t.Logf("MEDICION sin Content-Length cuerpo=%d B -> HTTP %d %s=%q %s",
		len(body), out.code, failedintent.HeaderIntentCaptured, out.capturada, out.cuerpo)
	return out
}

// exigirResguardoEntero comprueba que la respuesta es el 413 con custodia y que
// la fila permite reconstruir la visita: el blob es byte por byte lo enviado,
// y al abrirlo salen el JSON de la visita, la foto y su id.
func exigirResguardoEntero(
	t *testing.T, got respuestaCadena, st *cadenaStore, blob failedintent.BlobStorage,
	enviado []byte, id, imagenID string, foto []byte,
) {
	t.Helper()
	assert.Equal(t, http.StatusRequestEntityTooLarge, got.code)
	assert.Contains(t, got.cuerpo, `"code":"visita_body_too_large"`)
	require.Equal(t, 1, st.n(), "una fila en la bandeja")
	fila := st.filas[0]
	assert.Equal(t, fila.ID.String(), got.capturada, "X-Intent-Captured es el id de la fila")
	assert.Equal(t, http.StatusRequestEntityTooLarge, fila.HTTPStatus)
	assert.Equal(t, "visita_body_too_large", fila.ErrorCode)
	assert.Equal(t, id, fila.IdempotencyKey)
	assert.False(t, fila.BodyTruncated, "la fila no está truncada")

	guardado := leerBlob(t, blob, fila.BodyBlobPath)
	t.Logf("MEDICION fila: enviado=%d B blob=%d B BodyTruncated=%v ContentType=%q",
		len(enviado), len(guardado), fila.BodyTruncated, fila.BodyContentType)
	require.Len(t, guardado, len(enviado), "el blob mide lo enviado")
	assert.True(t, bytes.Equal(enviado, guardado), "el blob es byte por byte lo enviado")

	// Reconstrucción: lo que la oficina abriría para reprocesar.
	_, params, err := mime.ParseMediaType(fila.BodyContentType)
	require.NoError(t, err)
	mr := multipart.NewReader(bytes.NewReader(guardado), params["boundary"])
	partes := map[string][]byte{}
	for {
		p, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		require.NoError(t, err)
		b, err := io.ReadAll(p)
		require.NoError(t, err)
		partes[p.FormName()] = b
	}
	assert.JSONEq(t, visitaJSON(id), string(partes["datos"]), "el JSON de la visita sale entero")
	assert.True(t, bytes.Equal(foto, partes["imagen"]), "la foto sale entera")
	assert.Equal(t, imagenID, string(partes["id_0"]), "el id de la foto sale entero")
}

// E-VIS-020: multipart por encima del tope de la ruta (10 MiB) responde 413
// visita_body_too_large CON la visita entera en la bandeja y X-Intent-Captured.
// El tope de la ruta drena el cuerpo antes de responder: sin eso la captura
// solo copiaría lo leído y la fila quedaría corta (ver la medición sin tope).
func TestEVIS020_MultipartSobreElTopeDa413ConLaVisitaEnteraEnLaBandeja(t *testing.T) {
	t.Parallel()

	t.Run("control: exactamente el tope entra", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		b, ct, _ := multipartDeTamano(t, id, uuid.NewString(), limiteVisitas)
		got := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blobReal(t)}), id, ct, b, "")
		assert.Equal(t, http.StatusCreated, got.code)
		assert.Equal(t, 0, st.n())
	})

	for _, caso := range []struct {
		nombre string
		total  int
	}{
		{"un byte sobre el tope", limiteVisitas + 1},
		{"exactamente el techo (20 MiB)", 20 << 20},
	} {
		t.Run(caso.nombre, func(t *testing.T) {
			t.Parallel()
			st := &cadenaStore{}
			blob := blobReal(t)
			id, imagenID := uuid.NewString(), uuid.NewString()
			b, ct, foto := multipartDeTamano(t, id, imagenID, caso.total)
			got := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blob}), id, ct, b, "")
			exigirResguardoEntero(t, got, st, blob, b, id, imagenID, foto)
		})
	}

	t.Run("sin Content-Length tambien", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		blob := blobReal(t)
		id, imagenID := uuid.NewString(), uuid.NewString()
		b, ct, foto := multipartDeTamano(t, id, imagenID, limiteVisitas+1)
		got := postCadenaSinLargo(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blob}), id, ct, b)
		exigirResguardoEntero(t, got, st, blob, b, id, imagenID, foto)
	})

	t.Run("control sin Content-Length: el tope entra", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		b, ct, _ := multipartDeTamano(t, id, uuid.NewString(), limiteVisitas)
		got := postCadenaSinLargo(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blobReal(t)}), id, ct, b)
		assert.Equal(t, http.StatusCreated, got.code)
		assert.Equal(t, 0, st.n())
	})
}

// E-VIS-020: lo que la bandeja no puede guardar entero (multipart sobre
// FAILEDINTENT_MAX_MULTIPART_BYTES, JSON sobre el tope de 256 KiB de la
// captura) se rechaza ANTES de la captura: 413
// visita_body_too_large_to_capture, sin fila y sin X-Intent-Captured, para que
// el teléfono la conserve. Una fila corta con cabecera sería soltar la visita.
func TestEVIS020_LoQueLaBandejaNoGuardaEnteroDa413SinFila(t *testing.T) {
	t.Parallel()
	const techo = 12 << 20 // FAILEDINTENT_MAX_MULTIPART_BYTES reducido para la prueba

	t.Run("control multipart: exactamente el techo se resguarda entero", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		blob := blobReal(t)
		id, imagenID := uuid.NewString(), uuid.NewString()
		b, ct, foto := multipartDeTamano(t, id, imagenID, techo)
		got := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blob, maxMultipart: techo}), id, ct, b, "")
		exigirResguardoEntero(t, got, st, blob, b, id, imagenID, foto)
	})
	t.Run("multipart un byte sobre el techo", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		b, ct, _ := multipartDeTamano(t, id, uuid.NewString(), techo+1)
		got := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blobReal(t), maxMultipart: techo}), id, ct, b, "")
		assert.Equal(t, http.StatusRequestEntityTooLarge, got.code)
		assert.Contains(t, got.cuerpo, `"code":"visita_body_too_large_to_capture"`)
		assert.Equal(t, 0, st.llamado, "no pasa por la captura")
		assert.Empty(t, got.capturada, "sin X-Intent-Captured")
	})
	t.Run("multipart un byte sobre el techo por omision (20 MiB)", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		b, ct, _ := multipartDeTamano(t, id, uuid.NewString(), (20<<20)+1)
		got := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blobReal(t)}), id, ct, b, "")
		assert.Equal(t, http.StatusRequestEntityTooLarge, got.code)
		assert.Contains(t, got.cuerpo, `"code":"visita_body_too_large_to_capture"`)
		assert.Equal(t, 0, st.llamado)
		assert.Empty(t, got.capturada)
	})

	pad := func(id string, n int) []byte {
		js := visitaJSON(id)
		return []byte(strings.Repeat(" ", n-len(js)) + js)
	}
	// E-VIS-020: sin Content-Length el borde es el mismo que con él. Exactamente
	// el techo se resguarda entero; un byte más queda truncado y sin cabecera.
	t.Run("sin Content-Length: exactamente el techo por omision se resguarda entero", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		blob := blobReal(t)
		id, imagenID := uuid.NewString(), uuid.NewString()
		b, ct, foto := multipartDeTamano(t, id, imagenID, 20<<20)
		got := postCadenaSinLargo(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blob}), id, ct, b)
		exigirResguardoEntero(t, got, st, blob, b, id, imagenID, foto)
	})
	t.Run("sin Content-Length: un byte sobre el techo por omision no se confirma", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		b, ct, _ := multipartDeTamano(t, id, uuid.NewString(), (20<<20)+1)
		got := postCadenaSinLargo(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blobReal(t)}), id, ct, b)
		assert.Equal(t, http.StatusRequestEntityTooLarge, got.code)
		require.Equal(t, 1, st.n())
		assert.True(t, st.filas[0].BodyTruncated, "techo + 1 no cabe")
		assert.Empty(t, got.capturada, "sin custodia")
	})
	t.Run("control JSON: exactamente 256 KiB entra", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		got := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st}), id, "application/json", pad(id, 256<<10), "")
		assert.Equal(t, http.StatusCreated, got.code)
		assert.Equal(t, 0, st.n())
	})
	t.Run("JSON un byte sobre 256 KiB", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		got := postCadena(t, armarCadenaVisitasCon(opcionesCadena{store: st}), id, "application/json", pad(id, (256<<10)+1), "")
		assert.Equal(t, http.StatusRequestEntityTooLarge, got.code)
		assert.Contains(t, got.cuerpo, `"code":"visita_body_too_large_to_capture"`)
		assert.Equal(t, 0, st.llamado, "no pasa por la captura")
		assert.Empty(t, got.capturada, "sin X-Intent-Captured")
	})
}

// E-VIS-024: sin Content-Length el rechazo previo no puede saber el tamaño y
// la fila queda incompleta; la captura la guarda marcada truncada y SIN
// X-Intent-Captured, así que el teléfono conserva su copia. Antes del arreglo
// de failedintent la confirmaba (era el residuo de E-VIS-020).
func TestEVIS024_SinContentLengthLaFilaIncompletaNoSeConfirma(t *testing.T) {
	t.Parallel()
	pad := func(id string, n int) []byte {
		js := visitaJSON(id)
		return []byte(strings.Repeat(" ", n-len(js)) + js)
	}

	t.Run("JSON sin Content-Length sobre 256 KiB", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		got := postCadenaSinLargo(t, armarCadenaVisitasCon(opcionesCadena{store: st}), id, "application/json", pad(id, (256<<10)+1))
		assert.Equal(t, http.StatusUnprocessableEntity, got.code)
		require.Equal(t, 1, st.n())
		t.Logf("MEDICION E-VIS-024 JSON sin largo: BodyTruncated=%v cabecera=%q", st.filas[0].BodyTruncated, got.capturada)
		assert.True(t, st.filas[0].BodyTruncated)
		assert.Empty(t, got.capturada, "una fila truncada no se confirma")
	})
	t.Run("multipart sin Content-Length sobre el techo", func(t *testing.T) {
		t.Parallel()
		const techo = 12 << 20
		st := &cadenaStore{}
		id := uuid.NewString()
		b, ct, _ := multipartDeTamano(t, id, uuid.NewString(), techo+(1<<20))
		got := postCadenaSinLargo(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blobReal(t), maxMultipart: techo}), id, ct, b)
		assert.Equal(t, http.StatusRequestEntityTooLarge, got.code)
		require.Equal(t, 1, st.n())
		fila := st.filas[0]
		t.Logf("MEDICION E-VIS-024 multipart sobre el tope de blob: BodyTruncated=%v BodyBlobPath=%q cabecera=%q",
			fila.BodyTruncated, fila.BodyBlobPath, got.capturada)
		assert.True(t, fila.BodyTruncated, "la fila se marca truncada")
		// El límite raíz es el techo exacto: corta ahí y se conserva lo que llegó.
		assert.NotEmpty(t, fila.BodyBlobPath, "con lo que llegó")
		assert.Empty(t, got.capturada, "y no se confirma")
	})
	// E-VIS-024: con el techo de 20 MiB y la bandeja en 50 MiB, el límite raíz
	// corta en 20 MiB + 1 un cuerpo sin Content-Length; la captura conserva lo
	// que llegó, lo marca truncado y no lo confirma.
	t.Run("multipart sin Content-Length sobre el techo por omision (20 MiB)", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		blob := blobReal(t)
		id := uuid.NewString()
		b, ct, _ := multipartDeTamano(t, id, uuid.NewString(), 21<<20)
		got := postCadenaSinLargo(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blob}), id, ct, b)
		assert.Equal(t, http.StatusRequestEntityTooLarge, got.code)
		require.Equal(t, 1, st.n())
		fila := st.filas[0]
		guardado := leerBlob(t, blob, fila.BodyBlobPath)
		t.Logf("MEDICION E-VIS-024 20 MiB sin largo: enviado=%d B blob=%d B BodyTruncated=%v cabecera=%q",
			len(b), len(guardado), fila.BodyTruncated, got.capturada)
		assert.Len(t, guardado, 20<<20, "lo que llegó hasta el límite raíz (el techo)")
		assert.True(t, fila.BodyTruncated, "la fila dice que está incompleta")
		assert.Empty(t, got.capturada, "y no se confirma")
	})
}

// postComoReplay arma la petición como la arma el replay en proceso de la
// bandeja (failedintent/http/handlers.go:584): http.NewRequestWithContext con
// un io.Reader que no es bytes/strings, así que ContentLength queda en 0
// aunque el cuerpo no esté vacío.
func postComoReplay(t *testing.T, h http.Handler, id, contentType string, body []byte, authorization string) respuestaCadena {
	t.Helper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, "/v2/visitas",
		io.MultiReader(bytes.NewReader(body)))
	require.NoError(t, err)
	require.Equal(t, int64(0), req.ContentLength, "así sale la petición del replay")
	req.Header.Set("Content-Type", contentType)
	req.Header.Set("Idempotency-Key", id)
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	out := respuestaCadena{
		code: rec.Code, capturada: rec.Header().Get(failedintent.HeaderIntentCaptured), cuerpo: rec.Body.String(),
	}
	t.Logf("MEDICION replay ContentLength=0 cuerpo=%d B -> HTTP %d %s=%q", len(body), out.code,
		failedintent.HeaderIntentCaptured, out.capturada)
	return out
}

// E-VIS-020: una petición con ContentLength 0 y cuerpo no vacío (el replay en
// proceso de la bandeja) no se salta el tope de la ruta.
func TestEVIS020_ReplayConContentLengthCeroNoSeSaltaElTope(t *testing.T) {
	t.Parallel()

	t.Run("20 MiB con ContentLength 0 y token da 413", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		blob := blobReal(t)
		id, imagenID := uuid.NewString(), uuid.NewString()
		b, ct, foto := multipartDeTamano(t, id, imagenID, 20<<20)
		got := postComoReplay(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blob}), id, ct, b, tokenDePrueba)
		exigirResguardoEntero(t, got, st, blob, b, id, imagenID, foto)
	})
	// El replay real va sin Authorization (planta al usuario en proceso), así
	// que tiene el límite raíz global (decisión B): 20 MiB tampoco entran.
	t.Run("20 MiB por replay sin Authorization no entra", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		b, ct, _ := multipartDeTamano(t, id, uuid.NewString(), 20<<20)
		got := postComoReplay(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blobReal(t)}), id, ct, b, "")
		assert.NotEqual(t, http.StatusCreated, got.code)
		assert.Empty(t, got.capturada, "lo cortado no se confirma")
	})
	t.Run("control: el tope exacto por replay entra", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		b, ct, _ := multipartDeTamano(t, id, uuid.NewString(), limiteVisitas)
		got := postComoReplay(t, armarCadenaVisitasCon(opcionesCadena{store: st, blob: blobReal(t)}), id, ct, b, "")
		assert.Equal(t, http.StatusCreated, got.code)
		assert.Equal(t, 0, st.n())
	})
	t.Run("control: JSON chico por replay entra", func(t *testing.T) {
		t.Parallel()
		st := &cadenaStore{}
		id := uuid.NewString()
		got := postComoReplay(t, armarCadenaVisitasCon(opcionesCadena{store: st}), id, "application/json", []byte(visitaJSON(id)), "")
		assert.Equal(t, http.StatusCreated, got.code)
	})
}

// FindByIDs (E-VIS-050) se arma sobre FindByID de este mismo fake: los que
// existen, una vez cada uno.
func (r *cadenaVisitas) FindByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Visita, error) {
	out := []*domain.Visita{}
	vistos := map[uuid.UUID]bool{}
	for _, id := range ids {
		if vistos[id] {
			continue
		}
		vistos[id] = true
		v, err := r.FindByID(ctx, id)
		if errors.Is(err, domain.ErrVisitaNoEncontrada) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

// ─── E-VIS-051: id de imagen de otra visita ─────────────────────────────────

// imagenesDeOtraVisita modela la PK de MSP_VISITAS_IMAGENES (ID sola) con el
// id ya ocupado por una foto de OTRA visita: el INSERT choca y la fila no
// está en esta visita.
type imagenesDeOtraVisita struct{ cadenaImagenes }

func (imagenesDeOtraVisita) InsertImagen(context.Context, uuid.UUID, *domain.Imagen) error {
	return domain.ErrImagenYaExiste
}

func (imagenesDeOtraVisita) FindImagenDeVisita(context.Context, uuid.UUID, uuid.UUID) (*domain.Imagen, error) {
	return nil, domain.ErrImagenNoEncontrada
}

// TestEVIS051_ImagenIDDeOtraVisitaResponde422ConLaVisitaEnLaBandeja: por la
// cadena real (captura, authn, router), un id de imagen que ya es foto de
// otra visita responde 422 visita_imagen_id_de_otra_visita, y la petición
// queda entera en la bandeja con X-Intent-Captured. Antes respondía 201. Es
// 422 y no 409 porque el teléfono v3 reintenta todo 409 sin mirar la custodia
// (msp-app-kt UploadDecision.kt:36,72); con 422 + X-Intent-Captured la
// resguarda (UploadDecision.kt:75, DecisionDeEnvio.kt:70).
func TestEVIS051_ImagenIDDeOtraVisitaResponde422ConLaVisitaEnLaBandeja(t *testing.T) {
	t.Parallel()
	st := &cadenaStore{}
	h := armarCadenaVisitasCon(opcionesCadena{store: st, imagenes: imagenesDeOtraVisita{}})
	id, imagenID := uuid.NewString(), uuid.NewString()
	body, ct, _ := multipartDeTamano(t, id, imagenID, 4096)

	got := postCadena(t, h, id, ct, body, "")

	assert.Equal(t, http.StatusUnprocessableEntity, got.code, "E-VIS-051: 422, no 2xx ni 409")
	assert.Contains(t, got.cuerpo, "code=visita_imagen_id_de_otra_visita")
	require.Equal(t, 1, st.n(), "una fila en la bandeja")
	fila := st.filas[0]
	assert.Equal(t, fila.ID.String(), got.capturada, "X-Intent-Captured es el id de la fila")
	assert.Equal(t, "visita_imagen_id_de_otra_visita", fila.ErrorCode)
	assert.Equal(t, http.StatusUnprocessableEntity, fila.HTTPStatus)
	assert.False(t, fila.BodyTruncated, "la visita va entera")
}

// ─── E-VIS-056: la escritura agota sus intentos ──────────────────────────────

// txAgotada corre el closure (el último intento termina bien) y responde lo
// que Repo.RunInTx responde cuando la autocomprobación de la estampa revirtió
// los tres intentos.
type txAgotada struct{}

func (txAgotada) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	if err := fn(ctx); err != nil {
		return err
	}
	return domain.ErrVisitaEscrituraReintentosAgotados
}

// visitasAgotadas es el repo cuyo Insert propio (camino sin fotos) agota los
// intentos.
type visitasAgotadas struct{ *cadenaVisitas }

func (visitasAgotadas) Insert(context.Context, *domain.Visita) error {
	return domain.ErrVisitaEscrituraReintentosAgotados
}

// TestEVIS056_ReintentosAgotadosResponde503CapturadoConSuCodigo: por la
// cadena real (captura, authn, router), con y sin fotos, agotar los intentos
// responde 503 con el código visita_escritura_reintentos_agotados, y —
// decisión (a) del coordinador, 2026-10-18— la petición queda entera en la
// bandeja con X-Intent-Captured: el teléfono v3 la resguarda
// (UploadDecision.kt:75 en 37db01f4) y la oficina la reinyecta. El código
// propio es el filtro del runbook del canario.
func TestEVIS056_ReintentosAgotadosResponde503CapturadoConSuCodigo(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		nombre string
		o      opcionesCadena
		multi  bool
	}{
		{"con fotos", opcionesCadena{tx: txAgotada{}}, true},
		{"sin fotos", opcionesCadena{visitas: visitasAgotadas{&cadenaVisitas{byID: map[uuid.UUID]*domain.Visita{}}}}, false},
	} {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			st := &cadenaStore{}
			tc.o.store = st
			h := armarCadenaVisitasCon(tc.o)
			id := uuid.NewString()
			var got respuestaCadena
			if tc.multi {
				body, ct, _ := multipartDeTamano(t, id, uuid.NewString(), 4096)
				got = postCadena(t, h, id, ct, body, "")
			} else {
				got = postCadena(t, h, id, "application/json", []byte(visitaJSON(id)), "")
			}
			assert.Equal(t, http.StatusServiceUnavailable, got.code, "E-VIS-056: 503")
			assert.Contains(t, got.cuerpo, "visita_escritura_reintentos_agotados")
			require.Equal(t, 1, st.n(), "una fila en la bandeja")
			fila := st.filas[0]
			assert.Equal(t, fila.ID.String(), got.capturada, "X-Intent-Captured es el id de la fila")
			assert.Equal(t, "visita_escritura_reintentos_agotados", fila.ErrorCode)
			assert.Equal(t, http.StatusServiceUnavailable, fila.HTTPStatus)
			assert.False(t, fila.BodyTruncated, "la visita va entera")
		})
	}
}

// AplicarUbicacion is not exercised through this fake.
func (r *cadenaVisitas) AplicarUbicacion(context.Context, uuid.UUID, float64, float64) (bool, error) {
	return false, nil
}
