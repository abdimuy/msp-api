//nolint:misspell // Spanish vocabulary by convention.
package venthttp_test

// E-INF-030 (docs/evidencia/infra.md): golden de lo que guarda
// MSP_FAILED_INTENTS. Medido en la compuerta "antes" (CLAUDE.md §8) sobre main
// 2fdc4b2, ANTES de que existiera failedintent.SetErrorDetail; nadie en este
// módulo la llena, así que con el portador nuevo el resultado debe seguir
// siendo idéntico byte por byte. Lo que mide: qué guarda
// MSP_FAILED_INTENTS cuando POST /v2/ventas responde 4xx/5xx. Handler real
// (venthttp.MountRouter), authn real, par CaptureMiddleware con la misma Config
// que cmd/api (failedintent_wiring.go: ventas = prefijo /v2/ventas, métodos por
// defecto, Blob, Resumen) en el orden de server.go:254-258 SIN el middleware de
// idempotencia (las peticiones no llevan Idempotency-Key). Store en memoria.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/auth/infra/authhttp"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	failedintentblobfs "github.com/abdimuy/msp-api/internal/platform/failedintent/blobfs"
	"github.com/abdimuy/msp-api/internal/platform/imageprocessor"
	ventasapp "github.com/abdimuy/msp-api/internal/ventas/app"
	ventasdomain "github.com/abdimuy/msp-api/internal/ventas/domain"
	ventasfailedintents "github.com/abdimuy/msp-api/internal/ventas/infra/failedintents"
	"github.com/abdimuy/msp-api/internal/ventas/infra/venthttp"
)

type gateRecStore struct {
	failedintent.Store
	mu    sync.Mutex
	saved []failedintent.Intent
}

func (s *gateRecStore) Save(_ context.Context, i failedintent.Intent) (failedintent.SaveOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.saved = append(s.saved, i)
	return failedintent.SaveOutcome{}, nil
}

func (s *gateRecStore) MarkResolvedByKeys(context.Context, string, []string, time.Time) (int64, error) {
	return 0, nil
}

type gateErrRepo struct {
	*fakeRepo
	err error
}

func (r *gateErrRepo) Save(ctx context.Context, v *ventasdomain.Venta) error {
	if r.err != nil {
		return r.err
	}
	return r.fakeRepo.Save(ctx, v)
}

func gatePlanter(cu *auth.CurrentUser) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if cu != nil {
				r = r.WithContext(auth.PlantCurrentUser(r.Context(), *cu))
			}
			next.ServeHTTP(w, r)
		})
	}
}

func gateVentasChain(t *testing.T, store *gateRecStore, cu *auth.CurrentUser, svc *ventasapp.Service) http.Handler {
	t.Helper()
	blobs, err := failedintentblobfs.New(t.TempDir())
	require.NoError(t, err)
	resumen := failedintent.NewRegistroExtractores().
		Registrar("/v2/ventas", "ventas", ventasfailedintents.NewResumenExtractor())
	cfg := failedintent.Config{
		Store:        store,
		Blob:         blobs,
		Resumen:      resumen,
		PathPrefixes: []string{"/v2/ventas"},
	}
	narrowed := cfg
	narrowed.CaptureStatuses = failedintent.StatusesOutsideAuth
	outside := failedintent.CaptureMiddleware(narrowed)
	inside := failedintent.CaptureMiddleware(cfg)
	authn := authhttp.NewAuthnMiddleware(nil, nil, nil)

	r := chi.NewRouter()
	r.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(gatePlanter(cu), outside, authn.Handler, inside)
			venthttp.MountRouter(r, svc)
		})
	})
	return r
}

var gateUUIDRe = regexp.MustCompile(`[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)

func gateLine(modulo, caso string, rec *httptest.ResponseRecorder, saved []failedintent.Intent) string {
	return gateUUIDRe.ReplaceAllString(gateLineRaw(modulo, caso, rec, saved), "<uuid>")
}

func gateLineRaw(modulo, caso string, rec *httptest.ResponseRecorder, saved []failedintent.Intent) string {
	var resp struct {
		Title  string `json:"title"`
		Detail string `json:"detail"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	var respErrs []string
	for _, e := range resp.Errors {
		respErrs = append(respErrs, e.Message)
	}
	cliente := fmt.Sprintf("resp_status=%d | resp_title=%q | resp_detail=%q | resp_errors=%q | x_intent_captured=%t",
		rec.Code, resp.Title, resp.Detail, respErrs, rec.Header().Get(failedintent.HeaderIntentCaptured) != "")
	if len(saved) == 0 {
		return fmt.Sprintf("%s | %s | filas=0 | %s", modulo, caso, cliente)
	}
	if len(saved) > 1 {
		return fmt.Sprintf("%s | %s | filas=%d (INESPERADO) | %s", modulo, caso, len(saved), cliente)
	}
	i := saved[0]
	ct := i.BodyContentType
	if idx := strings.Index(ct, ";"); idx >= 0 {
		ct = ct[:idx]
	}
	resumen := "nil"
	if i.Resumen != nil {
		resumen = "set"
	}
	return fmt.Sprintf("%s | %s | filas=1 | HTTP_STATUS=%d | ERROR_CODE=%q | ERROR_MESSAGE=%q | METHOD=%s | PATH=%s | "+
		"USUARIO_ID=%t | FIREBASE_UID=%q | BODY_TRUNCATED=%t | BODY_BLOB_PATH=%t | BODY_CONTENT_TYPE=%q | BODY=%s | "+
		"STATUS=%s | RETRY_COUNT=%d | MODULO=%q | RESUMEN=%s | %s",
		modulo, caso, i.HTTPStatus, i.ErrorCode, i.ErrorMessage, i.Method, i.Path,
		i.UsuarioID != nil, i.FirebaseUID, i.BodyTruncated, i.BodyBlobPath != "", ct, string(i.Body),
		i.Status, i.RetryCount, i.Modulo, resumen, cliente)
}

func TestFailedIntentGolden_EINF030_Ventas(t *testing.T) {
	t.Parallel()
	cu := fullPerms(uuid.New())
	sinPermiso := auth.CurrentUser{ID: uuid.New(), FirebaseUID: "fb-sin-permiso", Permisos: []string{}}

	type caso struct {
		name    string
		cu      *auth.CurrentUser
		mutate  func(b *venthttp.CrearVentaBody)
		saveErr error
		replay  bool
		json    bool
	}
	casos := []caso{
		{name: "2xx_ok", cu: &cu},
		{name: "401_sin_sesion", cu: nil},
		{name: "403_sin_permiso", cu: &sinPermiso},
		{name: "422_productos_vacios", cu: &cu, mutate: func(b *venthttp.CrearVentaBody) { b.Productos = nil }},
		{name: "422_fecha_venta_invalida", cu: &cu, mutate: func(b *venthttp.CrearVentaBody) { b.FechaVenta = "no-es-fecha" }},
		{name: "422_id_no_uuid", cu: &cu, mutate: func(b *venthttp.CrearVentaBody) { b.ID = "no-es-uuid" }},
		{
			name: "409_apperror_conflict", cu: &cu,
			saveErr: apperror.NewConflict("venta_conflicto_prueba", "conflicto de prueba"),
		},
		{
			name: "500_apperror_internal", cu: &cu,
			saveErr: apperror.NewInternal("venta_interno_prueba", "falla interna de prueba"),
		},
		{
			name: "503_apperror_unavailable", cu: &cu,
			saveErr: apperror.NewServiceUnavailable("venta_no_disponible_prueba", "servicio no disponible de prueba"),
		},
		{
			name: "500_error_no_apperror", cu: &cu,
			saveErr: errors.New("dial tcp 10.0.0.9:3050: connect: connection refused"),
		},
		{
			name: "500_error_envuelto_no_apperror", cu: &cu,
			saveErr: fmt.Errorf("ventfb: insertar venta: %w", errors.New("deadlock; update conflicts with concurrent update")),
		},
		{name: "huma_content_type_json", cu: &cu, json: true},
		{name: "422_con_X-Internal-Replay", cu: &cu, mutate: func(b *venthttp.CrearVentaBody) { b.Productos = nil }, replay: true},
	}

	var lines []string
	for _, c := range casos {
		repo := &gateErrRepo{fakeRepo: newFakeRepo(), err: c.saveErr}
		clock := fixedClock{T: time.Date(2026, 5, 1, 10, 0, 0, 0, time.UTC)}
		svc := ventasapp.NewService(repo, nil, nil, newFakeStorage(), clock, noopOutbox{},
			imageprocessor.NoOpProcessor{}, nil, nil, nil, nil)
		store := &gateRecStore{}
		h := gateVentasChain(t, store, c.cu, svc)

		body := validCreateBody()
		if c.mutate != nil {
			c.mutate(&body)
		}
		var req *http.Request
		if c.json {
			req = jsonRequest(t, http.MethodPost, "/v2/ventas", body)
		} else {
			req = crearVentaMultipartRequest(t, body)
			req.URL.Path = "/v2/ventas"
			req.RequestURI = ""
		}
		if c.replay {
			req.Header.Set(failedintent.HeaderInternalReplay, "1")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		lines = append(lines, gateLine("ventas", c.name, rec, store.saved))
	}
	for _, l := range lines {
		t.Log(l)
	}
	require.Equal(t, gateVentasWant, lines)
}
