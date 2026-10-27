//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"strconv"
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
)

// ─── Tareas de oficina de punta a punta por HTTP (P3 Tareas 4+5, E-VIS-100) ──
//
// El servicio se arma como en cmd/api (WithBajada + WithAgenda + WithTareas
// sobre el MISMO *visitasfb.Repo) y todo corre dentro de
// fbtestutil.WithTestTransaction: la zona, el cliente, la venta y la tarea se
// siembran y escriben en la transacción de la prueba y se revierten. Ninguna
// ruta de tareas necesita confirmar: Repo.RunInTx se anida en la transacción
// inyectada (escritura_segura.go, HasTx).

// relojMovil es un outbound.Clock que la prueba adelanta a mano.
type relojMovil struct{ t time.Time }

func (r *relojMovil) Now() time.Time { return r.t }

// avisadorContador cuenta los despertadores por zona.
type avisadorContador struct{ zonas []int }

func (a *avisadorContador) AvisarSync(_ context.Context, zonaID int) error {
	a.zonas = append(a.zonas, zonaID)
	return nil
}

type tareasE2E struct {
	t        *testing.T
	router   http.Handler
	reloj    *relojMovil
	avisador *avisadorContador
	zona     int
}

func nuevaTareasE2E(ctx context.Context, t *testing.T, pool *firebird.Pool) *tareasE2E {
	t.Helper()
	q := firebird.GetQuerier(ctx, pool.DB)
	zona := 950000 + rand.IntN(40000)
	_, err := q.ExecContext(ctx, `INSERT INTO ZONAS_CLIENTES (ZONA_CLIENTE_ID, NOMBRE, OCULTO) VALUES (?, ?, 'N')`,
		zona, "ZONA TAREAS HTTP "+uuid.NewString()[:8])
	require.NoError(t, err)
	reloj := &relojMovil{t: time.Now().UTC().Truncate(time.Second)}
	repo := visitasfb.New(pool, reloj, visitasfb.WithRetrasoBajada(retrasoBajadaE2E))
	avisador := &avisadorContador{}
	marca := func() (time.Time, time.Time) {
		m := repo.LeerMarcaSegura()
		return m.Ahora, m.Upper
	}
	svc := app.NewService(repo, reloj,
		app.WithBajada(repo, visitasfb.NewSyncEpochRepoWithTTL(pool, 0), 92, firebird.BusinessTZ()),
		app.WithAgenda(repo),
		app.WithTareas(repo, repo, repo, avisador, marca, repo),
	)
	cu := auth.CurrentUser{
		ID: uuid.New(), FirebaseUID: "fb-visitas-tareas-e2e", Email: "tareas-e2e@muebleriamsp.mx",
		Nombre: "Patricia Salinas Vega",
		Permisos: []string{
			string(authdomain.PermVisitasAsignarTareas), string(authdomain.PermCobranzaVerPagos),
		},
	}
	root := chi.NewRouter()
	root.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(visitasTxInjector(ctx), planter(cu))
			visitashttp.MountRouter(r, svc)
		})
	})
	return &tareasE2E{t: t, router: root, reloj: reloj, avisador: avisador, zona: zona}
}

func (e *tareasE2E) hacer(metodo, ruta string, cuerpo any) *httptest.ResponseRecorder {
	e.t.Helper()
	var body *bytes.Reader
	if cuerpo != nil {
		b, err := json.Marshal(cuerpo)
		require.NoError(e.t, err)
		body = bytes.NewReader(b)
	} else {
		body = bytes.NewReader(nil)
	}
	req := httptest.NewRequestWithContext(context.Background(), metodo, "/v2"+ruta, body)
	if cuerpo != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, req)
	return rec
}

type tareaE2E struct {
	ID            string  `json:"id"`
	VentaID       int     `json:"venta_id"`
	ClienteID     int     `json:"cliente_id"`
	ZonaClienteID int     `json:"zona_cliente_id"`
	Fecha         string  `json:"fecha"`
	Hora          *string `json:"hora"`
	Nota          *string `json:"nota"`
	UpdatedAt     string  `json:"updated_at"`
	CanceladaAt   *string `json:"cancelada_at"`
	Estado        string  `json:"estado"`
}

func (e *tareasE2E) listar(estado string) []tareaE2E {
	e.t.Helper()
	ruta := "/visitas/tareas?zona_id=" + strconv.Itoa(e.zona)
	if estado != "" {
		ruta += "&estado=" + estado
	}
	rec := e.hacer(http.MethodGet, ruta, nil)
	require.Equal(e.t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Items []tareaE2E `json:"items"`
	}
	require.NoError(e.t, json.Unmarshal(rec.Body.Bytes(), &body))
	return body.Items
}

// TestE2E_TareasHTTP_CrearRepetirCancelarListarYBajar_EVIS100: contra
// Firebird, con la 000069: POST crear → 201; el mismo id y contenido → 201
// con el MISMO cuerpo y sin otro aviso; mismo id con otra nota → 422
// tarea_contenido_distinto; GET lista → pendiente; cancelar → 200 con
// cancelada_at y un aviso; cancelar otra vez → 200 con el mismo cuerpo y sin
// aviso; GET lista filtra por estado; la página de sync (pasada la marca
// segura) trae la tarea cancelada con su nota completa; cancelar una
// inexistente → 404.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_TareasHTTP_CrearRepetirCancelarListarYBajar_EVIS100(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		e := nuevaTareasE2E(ctx, t, pool)
		q := firebird.GetQuerier(ctx, pool.DB)
		var n int
		require.NoError(t, q.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM RDB$RELATIONS WHERE RDB$RELATION_NAME = 'MSP_TAREAS_VISITA'`).Scan(&n))
		require.Equal(t, 1, n, "control positivo: MSP_TAREAS_VISITA existe (migración 000069)")

		cliente := microsipseed.ClienteEnZona(t, q, "Hernández Robles, María Guadalupe (tareas http)", e.zona)
		venta := microsipseed.VentaCredito(t, q, cliente, microsipseed.OpcionesVenta{Fecha: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)})

		hoy := domain.FechaCivilDe(e.reloj.Now(), firebird.BusinessTZ()).String()
		id := uuid.NewString()
		nota := "tocar en la casa de junto; la señora Pérez guarda el pago"
		cuerpo := map[string]any{"id": id, "venta_id": venta.CargoCCID, "fecha": hoy, "hora": "16:30", "nota": nota}

		r1 := e.hacer(http.MethodPost, "/visitas/tareas", cuerpo)
		require.Equal(t, http.StatusCreated, r1.Code, r1.Body.String())
		var creada tareaE2E
		require.NoError(t, json.Unmarshal(r1.Body.Bytes(), &creada))
		assert.Equal(t, id, creada.ID)
		assert.Equal(t, cliente, creada.ClienteID)
		assert.Equal(t, e.zona, creada.ZonaClienteID, "zona de la venta al asignar (DA-9)")
		assert.Equal(t, hoy, creada.Fecha)
		require.NotNil(t, creada.Nota)
		assert.Equal(t, nota, *creada.Nota)
		assert.Nil(t, creada.CanceladaAt)
		assert.Equal(t, []int{e.zona}, e.avisador.zonas, "un aviso tras crear")

		e.reloj.t = e.reloj.t.Add(time.Second)
		r2 := e.hacer(http.MethodPost, "/visitas/tareas", cuerpo)
		require.Equal(t, http.StatusCreated, r2.Code, r2.Body.String())
		assert.JSONEq(t, r1.Body.String(), r2.Body.String(), "mismo id y contenido → 201 con el mismo cuerpo")
		assert.Len(t, e.avisador.zonas, 1, "la repetición no vuelve a avisar")

		distinto := map[string]any{"id": id, "venta_id": venta.CargoCCID, "fecha": hoy, "hora": "16:30", "nota": "otra nota"}
		r3 := e.hacer(http.MethodPost, "/visitas/tareas", distinto)
		require.Equal(t, http.StatusUnprocessableEntity, r3.Code, r3.Body.String())
		assert.Contains(t, r3.Body.String(), "tarea_contenido_distinto")

		lista := e.listar("")
		require.Len(t, lista, 1)
		assert.Equal(t, id, lista[0].ID)
		assert.Equal(t, "pendiente", lista[0].Estado)

		e.reloj.t = e.reloj.t.Add(time.Second)
		c1 := e.hacer(http.MethodPost, "/visitas/tareas/"+id+"/cancelar", nil)
		require.Equal(t, http.StatusOK, c1.Code, c1.Body.String())
		var cancelada tareaE2E
		require.NoError(t, json.Unmarshal(c1.Body.Bytes(), &cancelada))
		require.NotNil(t, cancelada.CanceladaAt)
		assert.NotEqual(t, creada.UpdatedAt, cancelada.UpdatedAt, "cancelar mueve UPDATED_AT")
		assert.Equal(t, []int{e.zona, e.zona}, e.avisador.zonas, "un aviso tras cancelar")

		e.reloj.t = e.reloj.t.Add(time.Second)
		c2 := e.hacer(http.MethodPost, "/visitas/tareas/"+id+"/cancelar", nil)
		require.Equal(t, http.StatusOK, c2.Code, c2.Body.String())
		assert.JSONEq(t, c1.Body.String(), c2.Body.String(), "cancelar dos veces → 200 con la misma tarea")
		assert.Len(t, e.avisador.zonas, 2, "la segunda cancelación no avisa")

		canceladas := e.listar("cancelada")
		require.Len(t, canceladas, 1)
		assert.Equal(t, "cancelada", canceladas[0].Estado)
		assert.Empty(t, e.listar("pendiente"), "el filtro de estado va después de derivar")

		// La marca segura es ahora − N: la página la trae una vez pasada.
		e.reloj.t = e.reloj.t.Add(2 * retrasoBajadaE2E)
		rs := e.hacer(http.MethodGet, "/visitas/sync/tareas/zona/"+strconv.Itoa(e.zona)+"?limit=50", nil)
		require.Equal(t, http.StatusOK, rs.Code, rs.Body.String())
		var pagina struct {
			Items   []tareaE2E `json:"items"`
			Cursor  *string    `json:"cursor"`
			AfterID *string    `json:"after_id"`
			HasMore bool       `json:"has_more"`
		}
		require.NoError(t, json.Unmarshal(rs.Body.Bytes(), &pagina))
		require.Len(t, pagina.Items, 1, rs.Body.String())
		it := pagina.Items[0]
		assert.Equal(t, id, it.ID)
		require.NotNil(t, it.Nota, "la nota de la tarea viaja al teléfono (decisión del dueño 2026-10-20)")
		assert.Equal(t, nota, *it.Nota)
		require.NotNil(t, it.CanceladaAt, "las canceladas viajan")
		assert.Equal(t, *cancelada.CanceladaAt, *it.CanceladaAt)
		assert.Equal(t, cancelada.UpdatedAt, it.UpdatedAt)
		require.NotNil(t, pagina.AfterID)
		assert.Equal(t, id, *pagina.AfterID)
		require.NotNil(t, pagina.Cursor)
		assert.Equal(t, it.UpdatedAt, *pagina.Cursor)
		assert.False(t, pagina.HasMore)

		r404 := e.hacer(http.MethodPost, "/visitas/tareas/"+uuid.NewString()+"/cancelar", nil)
		require.Equal(t, http.StatusNotFound, r404.Code, r404.Body.String())
		assert.Contains(t, r404.Body.String(), "tarea_no_encontrada")
	})
}
