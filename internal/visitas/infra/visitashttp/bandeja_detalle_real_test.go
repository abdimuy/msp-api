//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	failedintentblobfs "github.com/abdimuy/msp-api/internal/platform/failedintent/blobfs"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
)

// E-INF-030: desde E-VIS-110 la respuesta de un 5xx de visitas es genérica, y
// la bandeja MSP_FAILED_INTENTS —que lee el cuerpo— se quedaba con
// "ocurrió un error interno". errorPublico entrega ahora el código real y una
// descripción interna por failedintent.SetErrorDetail; el cuerpo sigue
// genérico y la descripción no lleva el texto crudo del error (puede traer
// valores de la fila: nombres, teléfonos).

type bandejaEnMemoria struct {
	failedintent.Store
	mu    sync.Mutex
	filas []failedintent.Intent
}

func (s *bandejaEnMemoria) Save(_ context.Context, i failedintent.Intent) (failedintent.SaveOutcome, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.filas = append(s.filas, i)
	return failedintent.SaveOutcome{}, nil
}

func (s *bandejaEnMemoria) MarkResolvedByKeys(context.Context, string, []string, time.Time) (int64, error) {
	return 0, nil
}

// cadenaConBandejaEINF030 arma POST /v2/visitas como server.go: el par de
// CaptureMiddleware con la Config de failedintent_wiring.go (prefijo
// /v2/visitas, POST, Blob) y MountRouter en un Group bajo /v2.
func cadenaConBandejaEINF030(t *testing.T, bandeja *bandejaEnMemoria, errRepo error) http.Handler {
	t.Helper()
	blobs, err := failedintentblobfs.New(t.TempDir())
	require.NoError(t, err)
	cfg := failedintent.Config{
		Store:        bandeja,
		Blob:         blobs,
		PathPrefixes: []string{"/v2/visitas"},
		Methods:      []string{http.MethodPost},
	}
	fuera := cfg
	fuera.CaptureStatuses = failedintent.StatusesOutsideAuth

	svc := app.NewService(repoQueFalla{err: errRepo}, &fakeClock{t: fixedNow})
	r := chi.NewRouter()
	r.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(failedintent.CaptureMiddleware(fuera), planter(visitaUser()), failedintent.CaptureMiddleware(cfg))
			visitashttp.MountRouter(r, svc)
		})
	})
	return r
}

// piiEINF030 imita un error del driver que arrastra valores de la fila.
const piiEINF030 = "María Guadalupe Hernández"

func TestHTTP_BandejaGuardaCodigoYDetalleReales_EINF030(t *testing.T) {
	t.Parallel()
	errCrudoConPII := fmt.Errorf("visitasfb: insertar: %w",
		errors.New(`violation of PRIMARY or UNIQUE KEY constraint on table MSP_VISITAS, NOMBRE = '`+piiEINF030+`'`)) //nolint:err113 // error crudo de prueba.

	casos := []struct {
		nombre      string
		err         error
		status      int
		wantCode    string
		wantMessage string
	}{
		{
			nombre:      "reintentos_agotados_por_plazo",
			err:         domain.ErrVisitaEscrituraReintentosAgotados.WithError(context.DeadlineExceeded),
			status:      http.StatusServiceUnavailable,
			wantCode:    "visita_escritura_reintentos_agotados",
			wantMessage: "no se pudo guardar la visita a tiempo, intente de nuevo (causa: plazo agotado)",
		},
		{
			nombre:      "reintentos_agotados_por_error_de_base",
			err:         domain.ErrVisitaEscrituraReintentosAgotados.WithError(errCrudoConPII),
			status:      http.StatusServiceUnavailable,
			wantCode:    "visita_escritura_reintentos_agotados",
			wantMessage: "no se pudo guardar la visita a tiempo, intente de nuevo (causa: *errors.errorString)",
		},
		{
			nombre:      "apperror_interno_sin_causa",
			err:         apperror.NewInternal("visita_fila_ilegible", "fila ilegible en MSP_VISITAS"),
			status:      http.StatusInternalServerError,
			wantCode:    "visita_fila_ilegible",
			wantMessage: "fila ilegible en MSP_VISITAS",
		},
		{
			nombre:      "error_crudo_no_apperror",
			err:         errCrudoConPII,
			status:      http.StatusInternalServerError,
			wantCode:    "internal_error",
			wantMessage: "error no tipificado (causa: *errors.errorString)",
		},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			bandeja := &bandejaEnMemoria{}
			h := cadenaConBandejaEINF030(t, bandeja, c.err)

			req := httptest.NewRequest(http.MethodPost, "/v2/visitas",
				strings.NewReader(visitaBodyJSON("6f1c2a8e-0000-4000-8000-0000000000e1", "2026-05-01T09:00:00Z")))
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)

			// El cuerpo HTTP sigue genérico (E-VIS-110).
			require.Equal(t, c.status, rec.Code, rec.Body.String())
			var cuerpo struct {
				Detail string `json:"detail"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &cuerpo))
			assert.Equal(t, "ocurrió un error interno", cuerpo.Detail)
			assert.NotContains(t, rec.Body.String(), piiEINF030)
			assert.NotContains(t, rec.Body.String(), "MSP_VISITAS")

			// La bandeja guarda el código y el detalle reales.
			require.Len(t, bandeja.filas, 1)
			fila := bandeja.filas[0]
			assert.Equal(t, c.status, fila.HTTPStatus)
			assert.Equal(t, c.wantCode, fila.ErrorCode)
			assert.Equal(t, c.wantMessage, fila.ErrorMessage)
			assert.NotContains(t, fila.ErrorMessage, piiEINF030, "la bandeja no guarda el texto crudo")
		})
	}
}

// Un 4xx no llena el portador: su cuerpo ya trae el código y el mensaje
// reales, y la fila debe salir igual que antes de E-INF-030.
func TestHTTP_Bandeja4xxSaleDelCuerpo_EINF030(t *testing.T) {
	t.Parallel()
	bandeja := &bandejaEnMemoria{}
	h := cadenaConBandejaEINF030(t, bandeja, nil)
	req := httptest.NewRequest(http.MethodPost, "/v2/visitas",
		strings.NewReader(visitaBodyJSON("no-es-uuid", "2026-05-01T09:00:00Z")))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	var cuerpo struct {
		Detail string `json:"detail"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &cuerpo))
	require.Len(t, bandeja.filas, 1)
	assert.Equal(t, cuerpo.Detail, bandeja.filas[0].ErrorMessage)
	assert.NotEmpty(t, bandeja.filas[0].ErrorCode)
}
