// La carrera de dos POST con el mismo id y el reemplazo, contra Firebird y
// CONFIRMANDO (plan P3 Tarea 7, E-VIS-103). Son los dos huecos que dejó la
// adenda de E-VIS-100: solo se habían probado con fakes.
//
// Confirman filas en MSP_TAREAS_VISITA, así que se niegan salvo
// VISITAS_FB_DESECHABLE=1, con un puerto distinto de 3050 y una base que no
// sea MUEBLERA.FDB (la misma guarda que commit_tardio_integration_test.go).
// Borran sus filas por zona en t.Cleanup sin descartar el error.
//
// Lo único que no es producción: VentaParaTarea (solo lectura de
// MSP_SALDOS_VENTAS, ya medida en E-VIS-092) se sustituye por una venta fija
// para no sembrar ni confirmar filas de dinero. Insertar, Buscar, Cancelar y
// la transacción son las de *visitasfb.Repo, por HTTP fbRepo.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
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
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// motivoNoConfirmarTareas: por qué NO se pueden confirmar filas en la base de
// las variables, o "" si se puede (copia de motivoParaNoConfirmarFilas de
// visitasfb, que vive en otro paquete de pruebas).
func motivoNoConfirmarTareas(getenv func(string) string) string {
	if getenv("VISITAS_FB_DESECHABLE") != "1" {
		return "confirma filas: solo con VISITAS_FB_DESECHABLE=1 contra un Firebird desechable"
	}
	switch strings.TrimSpace(getenv("FB_PORT")) {
	case "":
		return "confirma filas: FB_PORT vacío cae en 3050, el puerto de dev"
	case "3050":
		return "confirma filas: FB_PORT=3050 es el puerto de dev"
	}
	if strings.Contains(strings.ToUpper(getenv("FB_DATABASE")), "MUEBLERA.FDB") {
		return "confirma filas: FB_DATABASE nombra MUEBLERA.FDB, la base de dev"
	}
	return ""
}

func TestMotivoNoConfirmarTareas_EVIS103(t *testing.T) {
	t.Parallel()
	des := "/var/lib/firebird/data/prueba.fdb"
	for _, c := range []struct {
		env  map[string]string
		pasa bool
	}{
		{map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_PORT": "3096", "FB_DATABASE": des}, true},
		{map[string]string{"FB_PORT": "3096", "FB_DATABASE": des}, false},
		{map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_DATABASE": des}, false},
		{map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_PORT": "3050", "FB_DATABASE": des}, false},
		{map[string]string{"VISITAS_FB_DESECHABLE": "1", "FB_PORT": "3096", "FB_DATABASE": "/firebird/data/mueblera.fdb"}, false},
	} {
		got := motivoNoConfirmarTareas(func(k string) string { return c.env[k] }) == ""
		assert.Equal(t, c.pasa, got, "%v", c.env)
	}
}

type relojReal struct{}

func (relojReal) Now() time.Time { return time.Now().UTC() }

// repoCarrera es el *visitasfb.Repo fbRepo con dos costuras: la venta fija y un
// gancho alrededor de Insertar (barrera de la carrera, falla del reemplazo).
type repoCarrera struct {
	*visitasfb.Repo
	cliente, zona   int
	antesDeInsertar func(ctx context.Context, t *domain.Tarea) (*domain.Tarea, error)
	choques         atomic.Int32
}

func (r *repoCarrera) VentaParaTarea(context.Context, int) (int, int, error) {
	return r.cliente, r.zona, nil
}

func (r *repoCarrera) Insertar(ctx context.Context, t *domain.Tarea) error {
	if f := r.antesDeInsertar; f != nil {
		otra, err := f(ctx, t)
		if err != nil {
			return err
		}
		t = otra
	}
	err := r.Repo.Insertar(ctx, t)
	if errors.Is(err, outbound.ErrTareaYaExiste) {
		r.choques.Add(1)
	}
	return err
}

type escenarioCarrera struct {
	t      *testing.T
	pool   *firebird.Pool
	repo   *repoCarrera
	router http.Handler
	zona   int
}

func nuevoEscenarioCarrera(t *testing.T) *escenarioCarrera {
	t.Helper()
	if motivo := motivoNoConfirmarTareas(os.Getenv); motivo != "" {
		t.Skip(motivo)
	}
	cfg := fbtestutil.TestFirebirdConfig(t)
	cfg.PoolSize = 8
	pool, err := firebird.New(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = pool.Close() }) // después de la limpieza (LIFO)

	var n int
	require.NoError(t, pool.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM RDB$RELATIONS WHERE RDB$RELATION_NAME = 'MSP_TAREAS_VISITA'`).Scan(&n))
	require.Equal(t, 1, n, "control positivo: MSP_TAREAS_VISITA existe (migración 000069)")
	var base string
	require.NoError(t, pool.QueryRowContext(context.Background(),
		`SELECT TRIM(MON$DATABASE_NAME) FROM MON$DATABASE`).Scan(&base))
	require.NotContains(t, strings.ToUpper(base), "MUEBLERA.FDB", "control positivo: la base es la desechable")

	zona := 900000 + rand.IntN(90000)
	t.Cleanup(func() {
		ctx := context.Background()
		for _, q := range []string{
			`DELETE FROM MSP_TAREAS_VISITA WHERE ZONA_CLIENTE_ID = ? AND REEMPLAZA_A IS NOT NULL`,
			`DELETE FROM MSP_TAREAS_VISITA WHERE ZONA_CLIENTE_ID = ?`,
		} {
			if _, err := pool.ExecContext(ctx, q, zona); err != nil {
				t.Errorf("limpieza MSP_TAREAS_VISITA zona %d: %v", zona, err)
			}
		}
	})

	fbRepo := visitasfb.New(pool, relojReal{}, visitasfb.WithRetrasoBajada(4*time.Second))
	repo := &repoCarrera{Repo: fbRepo, cliente: 11486, zona: zona}
	marca := func() (time.Time, time.Time) {
		m := fbRepo.LeerMarcaSegura()
		return m.Ahora, m.Upper
	}
	svc := app.NewService(fbRepo, relojReal{},
		app.WithBajada(fbRepo, nil, 92, firebird.BusinessTZ()),
		app.WithAgenda(fbRepo),
		app.WithTareas(repo, fbRepo, fbRepo, outbound.AvisadorNulo{}, marca, nil),
	)
	cu := auth.CurrentUser{
		ID: uuid.New(), FirebaseUID: "fb-visitas-carrera-e2e", Email: "carrera-e2e@muebleriamsp.mx",
		Nombre:   "Leticia Cárdenas Ibarra",
		Permisos: []string{string(authdomain.PermVisitasAsignarTareas)},
	}
	root := chi.NewRouter()
	root.Group(func(r chi.Router) {
		r.Use(planter(cu))
		visitashttp.MountRouter(r, svc)
	})
	return &escenarioCarrera{t: t, pool: pool, repo: repo, router: root, zona: zona}
}

func (e *escenarioCarrera) post(ruta string, cuerpo any) *httptest.ResponseRecorder {
	e.t.Helper()
	var body []byte
	if cuerpo != nil {
		var err error
		body, err = json.Marshal(cuerpo)
		require.NoError(e.t, err)
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodPost, ruta, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

type filaTareaCarrera struct {
	n           int
	canceladaAt sql.NullTime
	updatedAt   time.Time
	version     int64
}

// fila lee COUNT, CANCELADA_AT, UPDATED_AT y RDB$RECORD_VERSION (la
// transacción que escribió la versión vigente de la fila).
func (e *escenarioCarrera) fila(id string) filaTareaCarrera {
	e.t.Helper()
	var f filaTareaCarrera
	ctx := context.Background()
	require.NoError(e.t, e.pool.QueryRowContext(ctx, `SELECT COUNT(*) FROM MSP_TAREAS_VISITA WHERE ID = ?`, id).Scan(&f.n))
	if f.n != 1 {
		return f
	}
	var cancelada, actualizada any
	require.NoError(e.t, e.pool.QueryRowContext(ctx,
		`SELECT CANCELADA_AT, UPDATED_AT, RDB$RECORD_VERSION FROM MSP_TAREAS_VISITA WHERE ID = ?`, id).
		Scan(&cancelada, &actualizada, &f.version))
	u, err := firebird.ScanUTCTime(actualizada)
	require.NoError(e.t, err)
	f.updatedAt = u
	if cancelada != nil {
		c, err := firebird.ScanUTCTime(cancelada)
		require.NoError(e.t, err)
		f.canceladaAt = sql.NullTime{Time: c, Valid: true}
	}
	return f
}

func hoyCarrera() string {
	return domain.FechaCivilDe(time.Now(), firebird.BusinessTZ()).String()
}

// TestE2E_TareasCarrera_DosPostMismoIDUnaFila_EVIS103 (hueco a): dos POST
// concurrentes con el mismo id. Una barrera en Insertar hace que las dos
// peticiones estén DENTRO de su transacción antes de que cualquiera inserte,
// así la carrera ocurre siempre y no por suerte. Exige: una sola fila, las dos
// respuestas 201 con el mismo cuerpo, y (control positivo) que el choque de
// la llave primaria de verdad ocurrió en cada ronda.
//
//nolint:paralleltest // confirma filas: serial.
func TestE2E_TareasCarrera_DosPostMismoIDUnaFila_EVIS103(t *testing.T) {
	e := nuevoEscenarioCarrera(t)
	const rondas = 10
	for ronda := range rondas {
		var barrera sync.WaitGroup
		var llegadas atomic.Int32
		barrera.Add(2)
		e.repo.antesDeInsertar = func(_ context.Context, t *domain.Tarea) (*domain.Tarea, error) {
			if llegadas.Add(1) <= 2 { // un reintento de la escritura segura no vuelve a la barrera
				barrera.Done()
				barrera.Wait()
			}
			return t, nil
		}
		id := uuid.NewString()
		cuerpo := map[string]any{"id": id, "venta_id": 4401, "fecha": hoyCarrera(), "hora": "11:15", "nota": "carrera " + id[:8]}
		var wg sync.WaitGroup
		recs := make([]*httptest.ResponseRecorder, 2)
		for i := range recs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				recs[i] = e.post("/visitas/tareas", cuerpo)
			}()
		}
		wg.Wait()
		e.repo.antesDeInsertar = nil
		for i, rec := range recs {
			require.Equal(t, http.StatusCreated, rec.Code, "ronda %d petición %d: %s", ronda, i, rec.Body.String())
		}
		assert.JSONEq(t, recs[0].Body.String(), recs[1].Body.String(), "ronda %d: las dos respuestas son la misma tarea", ronda)
		require.Equal(t, 1, e.fila(id).n, "ronda %d: una sola fila", ronda)
	}
	assert.Equal(t, int32(rondas), e.repo.choques.Load(),
		"control positivo: en cada ronda el segundo INSERT chocó con la llave primaria")
}

// TestE2E_TareasReemplazo_MismaTransaccion_EVIS103 (hueco b): con
// reemplaza_a, la vieja cancelada y la nueva insertada quedan escritas por la
// MISMA transacción (RDB$RECORD_VERSION igual); control positivo: dos POST
// separados dan versiones distintas. Y si el INSERT de la nueva falla en
// Firebird después de cancelar la vieja dentro de la transacción, la vieja
// queda como estaba y la nueva no existe.
//
//nolint:paralleltest // confirma filas: serial.
func TestE2E_TareasReemplazo_MismaTransaccion_EVIS103(t *testing.T) {
	e := nuevoEscenarioCarrera(t)
	crear := func(id string, reemplaza *string) *httptest.ResponseRecorder {
		cuerpo := map[string]any{"id": id, "venta_id": 4401, "fecha": hoyCarrera(), "nota": "reemplazo " + id[:8]}
		if reemplaza != nil {
			cuerpo["reemplaza_a"] = *reemplaza
		}
		return e.post("/visitas/tareas", cuerpo)
	}

	// Control positivo: dos POST separados, dos transacciones.
	vieja, otra := uuid.NewString(), uuid.NewString()
	require.Equal(t, http.StatusCreated, crear(vieja, nil).Code)
	require.Equal(t, http.StatusCreated, crear(otra, nil).Code)
	fv, fo := e.fila(vieja), e.fila(otra)
	require.NotEqual(t, fv.version, fo.version, "control positivo: dos POST se escriben en dos transacciones")

	t.Run("exito_en_una_transaccion", func(t *testing.T) {
		nueva := uuid.NewString()
		rec := crear(nueva, &vieja)
		require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
		fv2, fn := e.fila(vieja), e.fila(nueva)
		require.Equal(t, 1, fn.n)
		require.True(t, fv2.canceladaAt.Valid, "la vieja quedó cancelada")
		assert.Equal(t, fn.version, fv2.version,
			"la cancelación de la vieja y el INSERT de la nueva los escribió la MISMA transacción")
	})

	t.Run("insert_fallido_no_cancela_la_vieja", func(t *testing.T) {
		antes := e.fila(otra)
		require.False(t, antes.canceladaAt.Valid)
		nueva := uuid.NewString()
		var vistaCancelada atomic.Bool
		// El INSERT de la nueva se hace con el id de una tarea que ya existe:
		// Firebird lo rechaza (llave primaria) DENTRO de la transacción que ya
		// ejecutó el UPDATE que cancela la vieja.
		e.repo.antesDeInsertar = func(ctx context.Context, t *domain.Tarea) (*domain.Tarea, error) {
			var c any
			if err := firebird.GetQuerier(ctx, e.pool.DB).QueryRowContext(ctx,
				`SELECT CANCELADA_AT FROM MSP_TAREAS_VISITA WHERE ID = ?`, otra).Scan(&c); err != nil {
				return nil, err
			}
			vistaCancelada.Store(c != nil) // control positivo: el UPDATE corrió en esta transacción
			p := domain.RehydrateTareaParams{
				ID: uuid.MustParse(vieja), VentaID: t.VentaID(), ClienteID: t.ClienteID(), ZonaClienteID: t.ZonaClienteID(),
				Fecha: t.Fecha(), CreatedAt: t.CreatedAt(), CreatedBy: t.CreatedBy(), UpdatedAt: t.UpdatedAt(), UpdatedBy: t.UpdatedBy(),
			}
			return domain.RehydrateTarea(p), nil
		}
		rec := crear(nueva, &otra)
		e.repo.antesDeInsertar = nil
		assert.GreaterOrEqual(t, rec.Code, 400, "el reemplazo fallido no responde 2xx: %s", rec.Body.String())
		require.True(t, vistaCancelada.Load(), "control positivo: dentro de la transacción la vieja ya estaba cancelada")
		despues := e.fila(otra)
		assert.False(t, despues.canceladaAt.Valid, "la vieja NO quedó cancelada")
		assert.True(t, despues.updatedAt.Equal(antes.updatedAt), "UPDATED_AT de la vieja no se movió")
		assert.Equal(t, antes.version, despues.version, "la vieja conserva la versión de su transacción original")
		assert.Equal(t, 0, e.fila(nueva).n, "la nueva no existe")
	})
}

// TestE2E_TareasCarrera_MismoIDOtroContenido_EVIS107: la carrera real de dos
// transacciones con el MISMO id y OTRO contenido (la nota), contra Firebird y
// confirmando, que E-VIS-107 dejó sin verificar. La barrera mete a las dos
// peticiones en su transacción antes de que cualquiera inserte; la segunda
// choca con la llave primaria y cae en la regla de reenvío: 201 para la que
// confirmó primero y 422 tarea_contenido_distinto para la otra, nunca 500 ni
// el texto interno, una sola fila y es la de la ganadora. 100 rondas; control
// positivo: el choque de la llave ocurrió en cada una.
//
//nolint:paralleltest // confirma filas: serial.
func TestE2E_TareasCarrera_MismoIDOtroContenido_EVIS107(t *testing.T) {
	e := nuevoEscenarioCarrera(t)
	const rondas = 100
	for ronda := range rondas {
		var barrera sync.WaitGroup
		var llegadas atomic.Int32
		barrera.Add(2)
		e.repo.antesDeInsertar = func(_ context.Context, t *domain.Tarea) (*domain.Tarea, error) {
			if llegadas.Add(1) <= 2 { // un reintento de la escritura segura no vuelve a la barrera
				barrera.Done()
				barrera.Wait()
			}
			return t, nil
		}
		id := uuid.NewString()
		cuerpos := []map[string]any{
			{"id": id, "venta_id": 4401, "fecha": hoyCarrera(), "hora": "11:15", "nota": "tocar en el portón verde " + id[:8]},
			{"id": id, "venta_id": 4401, "fecha": hoyCarrera(), "hora": "11:15", "nota": "preguntar por la señora Marisol " + id[:8]},
		}
		var wg sync.WaitGroup
		recs := make([]*httptest.ResponseRecorder, 2)
		for i := range recs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				recs[i] = e.post("/visitas/tareas", cuerpos[i])
			}()
		}
		wg.Wait()
		e.repo.antesDeInsertar = nil

		gana := -1
		for i, rec := range recs {
			switch rec.Code {
			case http.StatusCreated:
				gana = i
			case http.StatusUnprocessableEntity:
				assert.Contains(t, rec.Body.String(), "code=tarea_contenido_distinto", "ronda %d", ronda)
			default:
				t.Errorf("ronda %d petición %d: %d %s", ronda, i, rec.Code, rec.Body.String())
			}
			assert.NotContains(t, rec.Body.String(), "visitas: la tarea ya existe", "ronda %d: sin el texto interno", ronda)
		}
		require.ElementsMatch(t, []int{http.StatusCreated, http.StatusUnprocessableEntity}, []int{recs[0].Code, recs[1].Code},
			"ronda %d: %s | %s", ronda, recs[0].Body.String(), recs[1].Body.String())
		require.Equal(t, 1, e.fila(id).n, "ronda %d: una sola fila", ronda)
		var nota string
		require.NoError(t, e.pool.QueryRowContext(context.Background(),
			`SELECT NOTA FROM MSP_TAREAS_VISITA WHERE ID = ?`, id).Scan(&nota))
		assert.Equal(t, cuerpos[gana]["nota"], strings.TrimSpace(nota), "ronda %d: la fila es la de la que respondió 201", ronda)
	}
	assert.Equal(t, int32(rondas), e.repo.choques.Load(),
		"control positivo: en cada ronda el segundo INSERT chocó con la llave primaria")
}
