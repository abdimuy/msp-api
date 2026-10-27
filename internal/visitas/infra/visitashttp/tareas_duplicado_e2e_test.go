// El choque con la llave primaria de MSP_TAREAS_VISITA, contra Firebird y
// dentro de fbtestutil.WithTestTransaction (nada se confirma), E-VIS-107.
//
// La carrera real (dos transacciones) necesita confirmar filas y vive en
// tareas_carrera_e2e_test.go, solo contra una base desechable. Aquí la
// carrera se simula con una costura en Buscar: la primera lectura del
// servicio no ve la tarea, así el INSERT de *visitasfb.Repo choca de verdad
// con la PK y el servicio tiene que resolver desde ErrTareaYaExiste.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"context"
	"errors"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	authdomain "github.com/abdimuy/msp-api/internal/auth/domain"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// repoBuscarCiego es el *visitasfb.Repo real con Buscar ciego: ocultas > 0
// oculta esa cantidad de lecturas; ocultas < 0 las oculta todas. Cuenta los
// choques reales con la PK.
type repoBuscarCiego struct {
	*visitasfb.Repo
	ocultas atomic.Int32
	choques atomic.Int32
}

func (r *repoBuscarCiego) Buscar(ctx context.Context, id uuid.UUID) (*domain.Tarea, error) {
	switch n := r.ocultas.Load(); {
	case n < 0:
		return nil, domain.ErrTareaNoEncontrada
	case n > 0:
		r.ocultas.Add(-1)
		return nil, domain.ErrTareaNoEncontrada
	}
	return r.Repo.Buscar(ctx, id)
}

func (r *repoBuscarCiego) Insertar(ctx context.Context, t *domain.Tarea) error {
	err := r.Repo.Insertar(ctx, t)
	if errors.Is(err, outbound.ErrTareaYaExiste) {
		r.choques.Add(1)
	}
	return err
}

// TestE2E_TareasHTTP_ChoqueDePKMismaRegla_EVIS107: con el choque real de la
// PK, mismo contenido → 201 con la tarea guardada y sin otro aviso; otro
// contenido → 422 tarea_contenido_distinto (plan P3 Tarea 5); si la fila no
// se puede leer para comparar → 409 tarea_already_exists, nunca 500 con el
// texto interno del sentinel. Control positivo: el INSERT chocó de verdad.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_TareasHTTP_ChoqueDePKMismaRegla_EVIS107(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		e := nuevaTareasE2E(ctx, t, pool)
		q := firebird.GetQuerier(ctx, pool.DB)
		cliente := microsipseed.ClienteEnZona(t, q, "Villalobos Ortega, José Luis (tareas pk)", e.zona)
		venta := microsipseed.VentaCredito(t, q, cliente, microsipseed.OpcionesVenta{Fecha: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)})

		hoy := domain.FechaCivilDe(e.reloj.Now(), firebird.BusinessTZ()).String()
		id := uuid.NewString()
		cuerpo := map[string]any{"id": id, "venta_id": venta.CargoCCID, "fecha": hoy, "hora": "09:45", "nota": "portón verde"}
		r1 := e.hacer(http.MethodPost, "/visitas/tareas", cuerpo)
		require.Equal(t, http.StatusCreated, r1.Code, r1.Body.String())
		require.Equal(t, []int{e.zona}, e.avisador.zonas)

		// El mismo servicio que nuevaTareasE2E, con el repositorio ciego.
		repo := &repoBuscarCiego{Repo: visitasfb.New(pool, e.reloj, visitasfb.WithRetrasoBajada(retrasoBajadaE2E))}
		marca := func() (time.Time, time.Time) {
			m := repo.LeerMarcaSegura()
			return m.Ahora, m.Upper
		}
		svc := app.NewService(repo.Repo, e.reloj,
			app.WithBajada(repo.Repo, visitasfb.NewSyncEpochRepoWithTTL(pool, 0), 92, firebird.BusinessTZ()),
			app.WithAgenda(repo.Repo),
			app.WithTareas(repo, repo.Repo, repo.Repo, e.avisador, marca, repo.Repo),
		)
		cu := auth.CurrentUser{
			ID: uuid.New(), FirebaseUID: "fb-visitas-tareas-pk-e2e", Email: "tareas-pk-e2e@muebleriamsp.mx",
			Nombre:   "Rocío Gallegos Treviño",
			Permisos: []string{string(authdomain.PermVisitasAsignarTareas)},
		}
		root := chi.NewRouter()
		root.Route("/v2", func(r chi.Router) {
			r.Group(func(r chi.Router) {
				r.Use(visitasTxInjector(ctx), planter(cu))
				visitashttp.MountRouter(r, svc)
			})
		})
		e.router = root

		e.reloj.t = e.reloj.t.Add(time.Second)
		repo.ocultas.Store(1)
		r2 := e.hacer(http.MethodPost, "/visitas/tareas", cuerpo)
		require.Equal(t, http.StatusCreated, r2.Code, r2.Body.String())
		assert.JSONEq(t, r1.Body.String(), r2.Body.String(), "choque con el mismo contenido → la tarea guardada")
		assert.Equal(t, int32(1), repo.choques.Load(), "control positivo: el INSERT chocó con la PK")

		repo.ocultas.Store(1)
		distinto := map[string]any{"id": id, "venta_id": venta.CargoCCID, "fecha": hoy, "hora": "09:45", "nota": "otra nota"}
		r3 := e.hacer(http.MethodPost, "/visitas/tareas", distinto)
		require.Equal(t, http.StatusUnprocessableEntity, r3.Code, r3.Body.String())
		assert.Contains(t, r3.Body.String(), "code=tarea_contenido_distinto")
		assert.Equal(t, int32(2), repo.choques.Load())

		repo.ocultas.Store(-1)
		r4 := e.hacer(http.MethodPost, "/visitas/tareas", cuerpo)
		require.Equal(t, http.StatusConflict, r4.Code, r4.Body.String())
		assert.Contains(t, r4.Body.String(), "code=tarea_already_exists")
		assert.NotContains(t, r4.Body.String(), outbound.ErrTareaYaExiste.Error(), "sin texto interno")
		assert.Equal(t, int32(3), repo.choques.Load())

		assert.Equal(t, []int{e.zona}, e.avisador.zonas, "ningún choque vuelve a avisar")
		var n int
		require.NoError(t, q.QueryRowContext(ctx, `SELECT COUNT(*) FROM MSP_TAREAS_VISITA WHERE ID = ?`, id).Scan(&n))
		assert.Equal(t, 1, n, "una sola fila")
	})
}
