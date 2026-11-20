//nolint:misspell // Spanish vocabulary by convention.
package cobranzahttp_test

// E-INF-030 (docs/evidencia/infra.md): golden de lo que guarda
// MSP_FAILED_INTENTS. Medido en la compuerta "antes" (CLAUDE.md §8) sobre main
// 2fdc4b2, ANTES de que existiera failedintent.SetErrorDetail; nadie en este
// módulo la llena, así que con el portador nuevo el resultado debe seguir
// siendo idéntico byte por byte. Lo que mide: qué guarda
// MSP_FAILED_INTENTS cuando POST /v2/cobranza/pagos responde 4xx/5xx.
// Usa el handler real (MountReadRouter), el authn real y el par de
// CaptureMiddleware armado con la MISMA Config que cmd/api
// (failedintent_wiring.go: cobranza = prefijo /v2/cobranza/pagos, POST, Blob,
// Resumen) y el mismo orden que server.go:404
// (OutsideAuth, authn, InsideAuth). El Store es un grabador en memoria.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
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
	cobranzaapp "github.com/abdimuy/msp-api/internal/cobranza/app"
	"github.com/abdimuy/msp-api/internal/cobranza/infra/cobranzahttp"
	cobranzafailedintents "github.com/abdimuy/msp-api/internal/cobranza/infra/failedintents"
	"github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/eventbus"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	failedintentblobfs "github.com/abdimuy/msp-api/internal/platform/failedintent/blobfs"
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

func gateCobranzaChain(t *testing.T, store *gateRecStore, cu *auth.CurrentUser, svc *cobranzaapp.Service) http.Handler {
	t.Helper()
	blobs, err := failedintentblobfs.New(t.TempDir())
	require.NoError(t, err)
	resumen := failedintent.NewRegistroExtractores().
		Registrar("/v2/cobranza/pagos", "pagos", cobranzafailedintents.NewResumenExtractor())
	cfg := failedintent.Config{
		Store:        store,
		Blob:         blobs,
		Resumen:      resumen,
		PathPrefixes: []string{"/v2/cobranza/pagos"},
		Methods:      []string{http.MethodPost},
	}
	narrowed := cfg
	narrowed.CaptureStatuses = failedintent.StatusesOutsideAuth
	outside := failedintent.CaptureMiddleware(narrowed)
	inside := failedintent.CaptureMiddleware(cfg)
	authn := authhttp.NewAuthnMiddleware(nil, nil, nil)

	r := chi.NewRouter()
	r.Route("/v2", func(r chi.Router) {
		r.Route("/cobranza", func(r chi.Router) {
			r.Use(gatePlanter(cu), outside, authn.Handler, inside)
			cobranzahttp.MountReadRouter(r, svc, eventbus.New(), config.Cobranza{}, slog.Default(),
				nil, nil, outbound.ProductionClock{})
		})
	})
	return r
}

// gateLine renders the stored intent + what the client saw, without any
// value that changes run to run.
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

func TestFailedIntentGolden_EINF030_Pagos(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)
	fecha := now.Add(-30 * time.Minute).Format(time.RFC3339)
	cu := pagoUser()
	sinPermiso := noPermUser()

	type caso struct {
		name      string
		cu        *auth.CurrentUser
		datos     string
		insertErr error
		writerErr error
		replay    bool
		json      bool
	}
	casos := []caso{
		{name: "2xx_ok", cu: &cu, datos: crearPagoDatosJSON(uuid.NewString(), fecha)},
		{name: "401_sin_sesion", cu: nil, datos: crearPagoDatosJSON(uuid.NewString(), fecha)},
		{name: "403_sin_permiso", cu: &sinPermiso, datos: crearPagoDatosJSON(uuid.NewString(), fecha)},
		{name: "422_handler_validacion_id", cu: &cu, datos: crearPagoDatosJSON("no-es-uuid", fecha)},
		{name: "422_dominio_saldo_insuficiente", cu: &cu, datos: strings.Replace(
			crearPagoDatosJSON(uuid.NewString(), fecha), `"importe":"1500.00"`, `"importe":"9999.00"`, 1)},
		{
			name: "409_apperror_conflict", cu: &cu, datos: crearPagoDatosJSON(uuid.NewString(), fecha),
			insertErr: apperror.NewConflict("pago_conflicto_prueba", "conflicto de prueba"),
		},
		{
			name: "500_apperror_internal", cu: &cu, datos: crearPagoDatosJSON(uuid.NewString(), fecha),
			insertErr: apperror.NewInternal("pago_interno_prueba", "falla interna de prueba"),
		},
		{
			name: "503_apperror_unavailable", cu: &cu, datos: crearPagoDatosJSON(uuid.NewString(), fecha),
			insertErr: apperror.NewServiceUnavailable("pago_no_disponible_prueba", "servicio no disponible de prueba"),
		},
		{
			name: "500_error_no_apperror", cu: &cu, datos: crearPagoDatosJSON(uuid.NewString(), fecha),
			insertErr: errors.New("dial tcp 10.0.0.9:3050: connect: connection refused"),
		},
		{
			name: "500_error_envuelto_no_apperror", cu: &cu, datos: crearPagoDatosJSON(uuid.NewString(), fecha),
			insertErr: fmt.Errorf("ventfb: insertar pago: %w", errors.New("deadlock; update conflicts with concurrent update")),
		},
		{
			name: "microsip_writer_error_plano", cu: &cu, datos: crearPagoDatosJSON(uuid.NewString(), fecha),
			writerErr: errors.New("microsip: SALDOS_CC lock timeout"),
		},
		{name: "huma_content_type_json", cu: &cu, datos: crearPagoDatosJSON(uuid.NewString(), fecha), json: true},
		{name: "422_con_X-Internal-Replay", cu: &cu, datos: crearPagoDatosJSON("no-es-uuid", fecha), replay: true},
	}

	var lines []string
	for _, c := range casos {
		svc, pagosRepo, _, _ := buildPagoSvc(t, now, pagoSvcOpts{writerErr: c.writerErr})
		pagosRepo.insertErr = c.insertErr
		store := &gateRecStore{}
		h := gateCobranzaChain(t, store, c.cu, svc)

		body, ct := buildCrearPagoMultipart(t, c.datos, nil)
		req := httptest.NewRequest(http.MethodPost, "/v2/cobranza/pagos", body)
		req.Header.Set("Content-Type", ct)
		if c.json {
			req = httptest.NewRequest(http.MethodPost, "/v2/cobranza/pagos", strings.NewReader(c.datos))
			req.Header.Set("Content-Type", "application/json")
		}
		if c.replay {
			req.Header.Set(failedintent.HeaderInternalReplay, "1")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		lines = append(lines, gateLine("pagos", c.name, rec, store.saved))
	}
	for _, l := range lines {
		t.Log(l)
	}

	want := gatePagosWant
	require.Equal(t, want, lines)
}
