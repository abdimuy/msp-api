// E2E de GET /v2/visitas/by-ids?detalle=1 contra un Firebird REAL con 100
// visitas sembradas (E-VIS-050). Todo en fbtestutil.WithTestTransaction: nada
// queda; las fotos van a t.TempDir().
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/ventas/infra/storage"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// repoContado envuelve el repo real y cuenta las llamadas a sus lecturas:
// cada una ejecuta exactamente una sentencia por tanda (leído en visitasfb).
type repoContado struct {
	*visitasfb.Repo
	porID, existentes, imagenesPorVisita, porIDs, imagenesDeVisitas atomic.Int64
}

func (r *repoContado) FindByID(ctx context.Context, id uuid.UUID) (*domain.Visita, error) {
	r.porID.Add(1)
	return r.Repo.FindByID(ctx, id)
}

func (r *repoContado) FindExistingIDs(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	r.existentes.Add(1)
	return r.Repo.FindExistingIDs(ctx, ids)
}

func (r *repoContado) ListImagenes(ctx context.Context, id uuid.UUID) ([]*domain.Imagen, error) {
	r.imagenesPorVisita.Add(1)
	return r.Repo.ListImagenes(ctx, id)
}

func (r *repoContado) FindByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Visita, error) {
	r.porIDs.Add(1)
	return r.Repo.FindByIDs(ctx, ids)
}

func (r *repoContado) ListImagenesDeVisitas(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]*domain.Imagen, error) {
	r.imagenesDeVisitas.Add(1)
	return r.Repo.ListImagenesDeVisitas(ctx, ids)
}

func (r *repoContado) llamadas() int64 {
	return r.porID.Load() + r.existentes.Load() + r.imagenesPorVisita.Load() + r.porIDs.Load() + r.imagenesDeVisitas.Load()
}

func (r *repoContado) reiniciar() {
	r.porID.Store(0)
	r.existentes.Store(0)
	r.imagenesPorVisita.Store(0)
	r.porIDs.Store(0)
	r.imagenesDeVisitas.Store(0)
}

type loteEnv struct {
	router http.Handler
	repo   *repoContado
	ids    []uuid.UUID
}

// sembrarCienVisitas registra 100 visitas por el servicio real: una de cada
// tres con promesa, una de cada cuatro con cita (la mitad con hora), una de
// cada cinco con una foto.
func sembrarCienVisitas(ctx context.Context, t *testing.T, pool *firebird.Pool) loteEnv {
	t.Helper()
	fsProvider, err := storage.NewFilesystemProvider(t.TempDir())
	require.NoError(t, err)
	repo := &repoContado{Repo: visitasfb.New(pool, visitasoutbound.ProductionClock{})}
	svc := app.NewService(repo, visitasoutbound.ProductionClock{},
		app.WithImagenes(repo, &visitasE2EStorageAdapter{inner: fsProvider}, firebird.NewTxManager(pool.DB)))

	p := func(s string) *string { return &s }
	ids := make([]uuid.UUID, 0, 100)
	for i := range 100 {
		id := uuid.New()
		in := app.RegistrarVisitaInput{
			ID: id, Cobrador: visitasE2EMarkerCobrador("Martínez Robles, Ana Lilia"), CobradorID: 42,
			Fecha: time.Now().UTC().Add(-time.Duration(i+1) * time.Minute), FormaCobroID: 87327,
			Lat: 19.432608, Lng: -99.133209, TipoVisita: string(domain.TipoVisitaNoSeEncontraba),
			ZonaClienteID: 7, ClienteID: visitasE2ETestClienteID,
		}
		if i%3 == 0 {
			venta, monto := 13914738+i, int64(10000+i)
			in.PromesaVentaID, in.PromesaFecha, in.PromesaMontoCentavos = &venta, p(fmt.Sprintf("2026-10-%02d", 10+i%20)), &monto
		}
		if i%4 == 0 {
			in.CitaFecha = p(fmt.Sprintf("2026-11-%02d", 1+i%28))
			if i%8 == 0 {
				in.CitaHora = p("16:30")
			}
		}
		var fotos []app.ImagenUploadInput
		if i%5 == 0 {
			fotos = []app.ImagenUploadInput{imagenUpload(id, uuid.New())}
		}
		_, err := svc.RegistrarVisitaConImagenes(ctx, in, fotos, uuid.New())
		require.NoError(t, err)
		ids = append(ids, id)
	}

	root := chi.NewRouter()
	root.Route("/v2", func(r chi.Router) {
		r.Use(visitasTxInjector(ctx), planter(visitasE2EFullUser()))
		visitashttp.MountRouter(r, svc)
	})
	return loteEnv{router: root, repo: repo, ids: ids}
}

func getRaw(t *testing.T, h http.Handler, target string) []byte {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, target, nil))
	require.Equal(t, http.StatusOK, rec.Code, "%s: %s", target, rec.Body.String())
	return rec.Body.Bytes()
}

func idsComoQuery(ids []uuid.UUID) string {
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = id.String()
	}
	return strings.Join(s, ",")
}

// TestE2E_ByIDs_ConDetalleIgualAGetPorID_EVIS050: by-ids?detalle=1 con 100 ids
// hace dos lecturas del repositorio (antes 201), y para 100 visitas reales cada
// objeto de by-ids?detalle=1 trae los mismos bloques e imagen_ids que
// GET /v2/visitas/{id} (que conserva la lectura de una visita a la vez), y el
// arreglo va ordenado por id como texto.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_ByIDs_ConDetalleIgualAGetPorID_EVIS050(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		env := sembrarCienVisitas(ctx, t, pool)
		env.repo.reiniciar()
		var lista []map[string]json.RawMessage
		require.NoError(t, json.Unmarshal(getRaw(t, env.router, "/v2/visitas/by-ids?detalle=1&ids="+idsComoQuery(env.ids)), &lista))
		require.Len(t, lista, 100)
		assert.Equal(t, int64(1), env.repo.porIDs.Load(), "una lectura de visitas para los 100 ids")
		assert.Equal(t, int64(1), env.repo.imagenesDeVisitas.Load(), "una lectura de fotos para los 100 ids")
		assert.Equal(t, int64(0), env.repo.porID.Load()+env.repo.imagenesPorVisita.Load()+env.repo.existentes.Load(),
			"ninguna lectura por id (antes: 201)")

		vistos := make([]string, 0, 100)
		for _, o := range lista {
			var id string
			require.NoError(t, json.Unmarshal(o["id"], &id))
			vistos = append(vistos, id)
			var uno map[string]json.RawMessage
			require.NoError(t, json.Unmarshal(getRaw(t, env.router, "/v2/visitas/"+id), &uno))
			for _, k := range []string{"promesa_venta_id", "promesa_fecha", "promesa_monto_centavos", "cita_fecha", "cita_hora", "imagen_ids"} {
				assert.JSONEq(t, string(uno[k]), string(o[k]), "%s %s", id, k)
			}
		}
		assert.True(t, slices.IsSorted(vistos), "ordenado por id como texto")
	})
}

// TestE2E_ByIDs_ConDetalleMedicion_EVIS050 mide (no afirma) la latencia de
// by-ids?detalle=1 con 100 ids y cuántas lecturas del repositorio hace. Solo
// con MEDIR_BYIDS=1.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_ByIDs_ConDetalleMedicion_EVIS050(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	if os.Getenv("MEDIR_BYIDS") != "1" {
		t.Skip("medición: MEDIR_BYIDS=1")
	}
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		env := sembrarCienVisitas(ctx, t, pool)
		target := "/v2/visitas/by-ids?detalle=1&ids=" + idsComoQuery(env.ids)
		for range 3 {
			getRaw(t, env.router, target)
		}
		env.repo.reiniciar()
		getRaw(t, env.router, target)
		llamadas := env.repo.llamadas()
		desglose := fmt.Sprintf("porID=%d existentes=%d imagenesPorVisita=%d porIDs=%d imagenesDeVisitas=%d",
			env.repo.porID.Load(), env.repo.existentes.Load(), env.repo.imagenesPorVisita.Load(),
			env.repo.porIDs.Load(), env.repo.imagenesDeVisitas.Load())

		const n = 30
		dur := make([]time.Duration, 0, n)
		for range n {
			inicio := time.Now()
			getRaw(t, env.router, target)
			dur = append(dur, time.Since(inicio))
		}
		slices.Sort(dur)
		t.Logf("MEDICION by-ids detalle=1 ids=100 n=%d lecturas_del_repo=%d (%s) p50=%s p90=%s max=%s",
			n, llamadas, desglose,
			dur[n/2].Round(time.Millisecond), dur[n*9/10].Round(time.Millisecond), dur[n-1].Round(time.Millisecond))
	})
}
