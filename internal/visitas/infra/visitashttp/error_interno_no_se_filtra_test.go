//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/eventbus"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// E-VIS-110: ninguna ruta de visitas devuelve al cliente texto interno — ni el
// error crudo de Go/Firebird, ni mensajes en inglés, ni nombres de tabla. El
// detalle va al log.

// Texto interno que NO debe salir en ningún cuerpo de respuesta. Imita lo que
// devuelve el driver de Firebird: inglés y nombre de tabla.
const (
	secretoCrudo     = "SQL error code = -913 deadlock update conflicts with concurrent update on table MSP_VISITAS_SECRETO"
	secretoTabla     = "MSP_VISITAS_SECRETO"
	secretoMensajeAE = "fila ilegible en MSP_VISITAS_SECRETO"
)

// fragmentosInternos son los pedazos que, si aparecen en el cuerpo, prueban la
// fuga: el nombre de tabla, la frase en inglés del driver y el mensaje interno
// de un apperror 5xx.
var fragmentosInternos = []string{secretoTabla, "deadlock", "concurrent update", "SQL error", secretoMensajeAE}

// repoQueFalla implementa todos los puertos de salida que tocan las rutas y
// todos devuelven err. Así cualquier camino de cualquier ruta que llegue a la
// base recibe el error interno.
type repoQueFalla struct{ err error }

// VisitasRepo.
func (r repoQueFalla) Insert(context.Context, *domain.Visita) error { return r.err }

func (r repoQueFalla) FindByID(context.Context, uuid.UUID) (*domain.Visita, error) {
	return nil, r.err
}

func (r repoQueFalla) RellenarCompromiso(context.Context, uuid.UUID, *domain.Promesa, *domain.Cita) (int64, error) {
	return 0, r.err
}

func (r repoQueFalla) FindExistingIDs(context.Context, []uuid.UUID) ([]uuid.UUID, error) {
	return nil, r.err
}

func (r repoQueFalla) FindByIDs(context.Context, []uuid.UUID) ([]*domain.Visita, error) {
	return nil, r.err
}

// VisitasImagenesRepo.
func (r repoQueFalla) AplicarUbicacion(context.Context, uuid.UUID, float64, float64) (bool, error) {
	return false, r.err
}

func (r repoQueFalla) InsertImagen(context.Context, uuid.UUID, *domain.Imagen) error { return r.err }

func (r repoQueFalla) FindImagenIDs(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return nil, r.err
}

func (r repoQueFalla) ReemplazarStorageImagen(context.Context, uuid.UUID, *domain.Imagen, string) error {
	return r.err
}

func (r repoQueFalla) ListImagenes(context.Context, uuid.UUID) ([]*domain.Imagen, error) {
	return nil, r.err
}

func (r repoQueFalla) ListImagenesDeVisitas(context.Context, []uuid.UUID) (map[uuid.UUID][]*domain.Imagen, error) {
	return nil, r.err
}

func (r repoQueFalla) FindImagenDeVisita(context.Context, uuid.UUID, uuid.UUID) (*domain.Imagen, error) {
	return nil, r.err
}

// StorageProvider.
func (r repoQueFalla) Store(context.Context, string, string, int64, io.Reader) error { return r.err }

func (r repoQueFalla) Get(context.Context, string) (outbound.StorageObject, error) {
	return outbound.StorageObject{}, r.err
}
func (r repoQueFalla) Delete(context.Context, string) error         { return r.err }
func (r repoQueFalla) Exists(context.Context, string) (bool, error) { return false, r.err }

// TxRunner: corre fn; el error interno sale de los repos de adentro.
func (repoQueFalla) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

// BajadaVisitasRepo.
func (r repoQueFalla) SyncPorZona(context.Context, int, time.Time, outbound.CursorBajada, int) (outbound.PaginaBajada, error) {
	return outbound.PaginaBajada{}, r.err
}

func (r repoQueFalla) DigestZona(context.Context, int, time.Time) (outbound.InventarioBajada, error) {
	return outbound.InventarioBajada{}, r.err
}

func (r repoQueFalla) IDsZona(context.Context, int, time.Time, string, int) ([]string, bool, error) {
	return nil, false, r.err
}

func (r repoQueFalla) ByIDsZona(context.Context, int, time.Time, []string) ([]outbound.VisitaBajada, error) {
	return nil, r.err
}

// AgendaRepo.
func (r repoQueFalla) VisitasDeAgenda(context.Context, int, time.Time) ([]outbound.VisitaBajada, error) {
	return nil, r.err
}

func (r repoQueFalla) CuentasDeAgenda(context.Context, int, []int, []int) ([]domain.CuentaCompromiso, error) {
	return nil, r.err
}

func (r repoQueFalla) PagosDeVentas(context.Context, []int, time.Time) ([]domain.PagoCompromiso, error) {
	return nil, r.err
}

// TareasRepo.
func (r repoQueFalla) Insertar(context.Context, *domain.Tarea) error { return r.err }

func (r repoQueFalla) Buscar(context.Context, uuid.UUID) (*domain.Tarea, error) {
	return nil, r.err
}

func (r repoQueFalla) Cancelar(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, r.err
}

func (r repoQueFalla) VentaParaTarea(context.Context, int) (int, int, error) { return 0, 0, r.err }
func (r repoQueFalla) ListarPorZona(context.Context, int, time.Time) ([]*domain.Tarea, error) {
	return nil, r.err
}

// TareasBajadaRepo.
func (r repoQueFalla) SyncTareasPorZona(context.Context, int, time.Time, *time.Time, *string, int, time.Time) ([]*domain.Tarea, error) {
	return nil, r.err
}

func (r repoQueFalla) DigestTareasZona(context.Context, int, time.Time, time.Time) (outbound.Digest, error) {
	return outbound.Digest{}, r.err
}

func (r repoQueFalla) IDsTareasZona(context.Context, int, time.Time, time.Time, string, int) ([]string, bool, error) {
	return nil, false, r.err
}

func (r repoQueFalla) ByIDsTareasZona(context.Context, int, time.Time, time.Time, []string) ([]*domain.Tarea, error) {
	return nil, r.err
}

// CobradoresRepo.
func (r repoQueFalla) NombresDeCobradores(context.Context, []int) (map[int]string, error) {
	return nil, r.err
}

var errCrudoEVIS110 = errors.New(secretoCrudo) //nolint:err113 // el error crudo del driver es justo lo que se prueba.

// erroresInternosEVIS110 son las dos formas en que un error interno llega al
// transporte: crudo (no apperror) y apperror 5xx con nombre de tabla en su
// mensaje y el crudo encadenado.
func erroresInternosEVIS110() map[string]error {
	return map[string]error{
		"crudo":         errCrudoEVIS110,
		"apperror_5xx":  apperror.NewInternal("visita_fila_ilegible", secretoMensajeAE).WithError(errCrudoEVIS110),
		"envuelto_5xx":  errors.Join(errors.New("visitasfb: leer"), apperror.NewInternal("visita_fila_ilegible", secretoMensajeAE)), //nolint:err113 // envoltura de prueba.
		"no_disponible": apperror.NewServiceUnavailable("visitas_bd_no_disponible", secretoMensajeAE).WithError(errCrudoEVIS110),
	}
}

func usuarioTodoEVIS110() auth.CurrentUser {
	u := visitaUser()
	u.Permisos = []string{
		string(auth.PermCobranzaVerPagos),
		string(auth.PermVisitasAsignarTareas),
		string(auth.PermDesempenoVer),
	}
	return u
}

func routerQueFallaEVIS110(t *testing.T, err error) http.Handler {
	t.Helper()
	f := repoQueFalla{err: err}
	ahora := time.Date(2026, 10, 19, 16, 0, 0, 0, time.UTC)
	loc, lerr := time.LoadLocation("America/Mexico_City")
	require.NoError(t, lerr)
	svc := app.NewService(f, &fakeClock{t: ahora},
		app.WithImagenes(f, f, f),
		app.WithBajada(f, nil, 92, loc),
		app.WithAgenda(f),
		app.WithTareas(f, f, f, nil,
			func() (time.Time, time.Time) { return ahora, ahora.Add(-90 * time.Second) }, f),
	)
	r := chi.NewRouter()
	r.Use(planter(usuarioTodoEVIS110()))
	visitashttp.MountRouter(r, svc,
		visitashttp.WithSSE(eventbus.New(), config.Visitas{SSEEnabled: true, SSEPingEvery: time.Hour}, discardLogger()),
	)
	return r
}

type casoRutaEVIS110 struct {
	method, path, body string
}

// rutasEVIS110 es una petición válida por ruta, la que llega hasta la base.
// La llave es "MÉTODO patrón chi", la misma que da chi.Walk.
func rutasEVIS110() map[string]casoRutaEVIS110 {
	const (
		idV = "6f1c2a8e-0000-4000-8000-000000000001"
		idI = "6f1c2a8e-0000-4000-8000-000000000002"
		idT = "6f1c2a8e-0000-4000-8000-000000000003"
	)
	return map[string]casoRutaEVIS110{
		"POST /visitas":                       {http.MethodPost, "/visitas", visitaBodyJSON(idV, "2026-10-19T15:00:00Z")},
		"GET /visitas/{id}":                   {http.MethodGet, "/visitas/" + idV, ""},
		"GET /visitas/{id}/imagenes":          {http.MethodGet, "/visitas/" + idV + "/imagenes", ""},
		"GET /visitas/{id}/imagenes/{img_id}": {http.MethodGet, "/visitas/" + idV + "/imagenes/" + idI, ""},
		"GET /visitas/by-ids":                 {http.MethodGet, "/visitas/by-ids?ids=" + idV + "&detalle=1", ""},
		"GET /visitas/sync/zona/{zona_id}":    {http.MethodGet, "/visitas/sync/zona/7", ""},
		"GET /visitas/sync/zona/{zona_id}/digest": {
			http.MethodGet, "/visitas/sync/zona/7/digest", "",
		},
		"GET /visitas/sync/zona/{zona_id}/ids": {http.MethodGet, "/visitas/sync/zona/7/ids", ""},
		"GET /visitas/sync/zona/{zona_id}/by-ids": {
			http.MethodGet, "/visitas/sync/zona/7/by-ids?ids=" + idV, "",
		},
		"GET /visitas/agenda": {http.MethodGet, "/visitas/agenda?zona_id=7&hoy=2026-10-19", ""},
		"PATCH /visitas/{id}/ubicacion": {
			http.MethodPatch, "/visitas/" + idV + "/ubicacion", `{"lat": 19.432608, "lng": -99.133209}`,
		},
		"POST /agenda-compromisos/conciliacion": {
			http.MethodPost, "/agenda-compromisos/conciliacion",
			`{"zona_id": 7, "hoy": "2026-10-19", "items": [{"venta_id": 501, "visita_id": "` + idV + `", "estado": "vigente_futura"}]}`,
		},
		"POST /visitas/tareas": {
			http.MethodPost, "/visitas/tareas",
			`{"id":"` + idT + `","venta_id":501,"fecha":"2026-10-20","hora":"10:30","nota":"toca el timbre azul"}`,
		},
		"POST /visitas/tareas/{id}/cancelar":      {http.MethodPost, "/visitas/tareas/" + idT + "/cancelar", ""},
		"GET /visitas/tareas":                     {http.MethodGet, "/visitas/tareas?zona_id=7", ""},
		"GET /visitas/sync/tareas/zona/{zona_id}": {http.MethodGet, "/visitas/sync/tareas/zona/7", ""},
		"GET /visitas/sync/tareas/zona/{zona_id}/digest": {
			http.MethodGet, "/visitas/sync/tareas/zona/7/digest", "",
		},
		"GET /visitas/sync/tareas/zona/{zona_id}/ids": {
			http.MethodGet, "/visitas/sync/tareas/zona/7/ids", "",
		},
		"GET /visitas/sync/tareas/zona/{zona_id}/by-ids": {
			http.MethodGet, "/visitas/sync/tareas/zona/7/by-ids?ids=" + idT, "",
		},
	}
}

// rutasSinCaminoInternoEVIS110 no llaman al servicio: no hay error interno que
// inyectar. Capacidades responde de la configuración; el stream SSE solo
// escribe errores fijos (503/401/403/400/500 sin flusher) antes de suscribirse
// al bus, y después ya no hay respuesta de error posible.
var rutasSinCaminoInternoEVIS110 = map[string]bool{
	"GET /visitas/capacidades":                        true,
	"GET /visitas/sync/visitas/zona/{zona_id}/stream": true,
	"GET /openapi.json":                               true,
	"GET /openapi.yaml":                               true,
	"GET /openapi-3.0.json":                           true,
	"GET /openapi-3.0.yaml":                           true,
	"GET /docs":                                       true,
	"GET /schemas/{schema}":                           true,
}

// TestHTTP_ErrorInterno_NoSeFiltraEnNingunaRuta_EVIS110 recorre TODAS las rutas
// que monta MountRouter (enumeradas con chi.Walk, no a mano) con cada forma de
// error interno, y exige: 5xx, ningún fragmento interno en el cuerpo, mensaje
// genérico en español, y el detalle en el log.
//
// No es paralela: cambia slog.Default para leer el log. Las pruebas paralelas
// del paquete esperan a que terminen las secuenciales.
//
//nolint:paralleltest // cambia slog.Default.
func TestHTTP_ErrorInterno_NoSeFiltraEnNingunaRuta_EVIS110(t *testing.T) {
	var logBuf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logBuf, nil)))
	t.Cleanup(func() { slog.SetDefault(prev) })

	casos := rutasEVIS110()
	for nombreErr, errInterno := range erroresInternosEVIS110() {
		h := routerQueFallaEVIS110(t, errInterno)

		// Enumeración con control positivo: toda ruta montada está en la tabla o
		// en la lista explícita de rutas sin camino interno, y viceversa.
		montadas := map[string]bool{}
		require.NoError(t, chi.Walk(h.(chi.Routes), func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
			montadas[method+" "+route] = true
			return nil
		}))
		var faltan []string
		for k := range montadas {
			if _, ok := casos[k]; !ok && !rutasSinCaminoInternoEVIS110[k] {
				faltan = append(faltan, k)
			}
		}
		sort.Strings(faltan)
		require.Empty(t, faltan, "rutas montadas sin caso en la tabla")
		for k := range casos {
			require.True(t, montadas[k], "la tabla tiene %q pero MountRouter no la monta", k)
		}
		for k := range rutasSinCaminoInternoEVIS110 {
			require.True(t, montadas[k], "la lista sin camino interno tiene %q pero MountRouter no la monta", k)
		}
		require.Len(t, casos, 19, "rutas con camino de error interno")

		for ruta, c := range casos {
			t.Run(nombreErr+"/"+ruta, func(t *testing.T) {
				logBuf.Reset()
				var cuerpo io.Reader
				if c.body != "" {
					cuerpo = strings.NewReader(c.body)
				}
				req := httptest.NewRequest(c.method, c.path, cuerpo)
				if c.body != "" {
					req.Header.Set("Content-Type", "application/json")
				}
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)

				got := rec.Body.String()
				require.GreaterOrEqual(t, rec.Code, http.StatusInternalServerError, "la ruta no llegó al error inyectado: %s", got)
				for _, frag := range fragmentosInternos {
					assert.NotContains(t, got, frag, "texto interno en la respuesta")
				}
				assert.Contains(t, got, "ocurrió un error interno")
				// El detalle no se pierde: va al log.
				assert.Contains(t, logBuf.String(), secretoTabla, "el detalle debe ir al log")
			})
		}
	}
}

// TestHTTP_ErrorInterno_ControlPositivo_EVIS110: el fake sí hace fallar la ruta
// y el fragmento sí se detectaría si saliera — sin esto, un cuerpo que nunca
// mencionara el secreto pasaría la prueba por no haber llegado a la base.
func TestHTTP_ErrorInterno_ControlPositivo_EVIS110(t *testing.T) {
	t.Parallel()
	h := routerQueFallaEVIS110(t, errCrudoEVIS110)
	rec := pedir(t, h, http.MethodGet, "/visitas/sync/zona/7", "")
	require.Equal(t, http.StatusInternalServerError, rec.Code, rec.Body.String())
	assert.Contains(t, errCrudoEVIS110.Error(), secretoTabla)
	assert.Contains(t, secretoMensajeAE, secretoTabla)
}
