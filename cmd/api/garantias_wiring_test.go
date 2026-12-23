package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/abdimuy/msp-api/internal/auth"
	authdomain "github.com/abdimuy/msp-api/internal/auth/domain"
	"github.com/abdimuy/msp-api/internal/garantias"
	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/infra/garhttp"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/idempotency"
)

func TestGarantiasWiring_ModuloEnGrafo(t *testing.T) {
	t.Parallel()

	opts := append(
		appOptions(),
		fx.Invoke(func(garhttp.Deps) {}),
	)

	require.NoError(t, fx.ValidateApp(opts...))
}

func TestGarantiasWiring_UsuarioDesdeAuth(t *testing.T) {
	t.Parallel()

	usuarioID := uuid.MustParse("00000000-0000-0000-0000-000000000123")
	ctx := auth.PlantCurrentUser(context.Background(), auth.CurrentUser{
		ID:       usuarioID,
		Nombre:   "Rubén",
		Permisos: []string{"garantias:leer"},
	})

	id, nombre, ok := provideGarantiasUsuarioFn()(ctx)

	require.True(t, ok)
	require.Equal(t, usuarioID.String(), id)
	require.Equal(t, "Rubén", nombre)
}

func TestGarantiasWiring_UsuarioAnonimo(t *testing.T) {
	t.Parallel()

	id, nombre, ok := provideGarantiasUsuarioFn()(context.Background())

	require.False(t, ok)
	require.Empty(t, id)
	require.Empty(t, nombre)
}

func TestGarantiasWiring_PermisosDesdeAuth(t *testing.T) {
	t.Parallel()

	ctx := auth.PlantCurrentUser(context.Background(), auth.CurrentUser{
		ID:       uuid.New(),
		Nombre:   "Rubén",
		Permisos: []string{"garantias:leer", "garantias:actualizar"},
	})

	permiso := provideGarantiasPermisoFn()

	tiene, err := permiso(ctx, "garantias:leer")
	require.NoError(t, err)
	require.True(t, tiene)

	tiene, err = permiso(ctx, "garantias:actualizar")
	require.NoError(t, err)
	require.True(t, tiene)

	tiene, err = permiso(ctx, "garantias:cerrar")
	require.NoError(t, err)
	require.False(t, tiene)
}

func TestGarantiasWiring_PermisoSinUsuario(t *testing.T) {
	t.Parallel()

	tiene, err := provideGarantiasPermisoFn()(
		context.Background(),
		"garantias:leer",
	)

	require.NoError(t, err)
	require.False(t, tiene)
}

func TestGarantiasWiring_PermisosCoincidenConCatalogoAuth(t *testing.T) {
	t.Parallel()

	esperados := garantias.Permisos()
	actuales := make(map[string]authdomain.PermissionMeta)

	for _, permiso := range authdomain.AllPermissions() {
		if permiso.Categoria == "garantias" {
			actuales[permiso.Code.String()] = permiso
		}
	}

	require.Len(t, actuales, len(esperados))

	for _, esperado := range esperados {
		actual, ok := actuales[esperado.Codigo]
		require.Truef(
			t,
			ok,
			"falta permiso de garantías %q en auth",
			esperado.Codigo,
		)
		require.Equal(t, esperado.Description, actual.Description)
		require.Equal(t, "garantias", actual.Categoria)
	}
}

type identidadRouterPrueba struct {
	permitido bool
}

func (identidadRouterPrueba) UsuarioActual(context.Context) (outbound.Usuario, error) {
	return outbound.Usuario{
		ID:     "usuario-prueba",
		Nombre: "Operador",
	}, nil
}

func (i identidadRouterPrueba) TienePermiso(context.Context, domain.Permiso) (bool, error) {
	return i.permitido, nil
}

type almacenIdemPrueba struct {
	mu        sync.Mutex
	registros map[string]idempotency.Record
	gets      int
	saves     int
}

func nuevoAlmacenIdemPrueba() *almacenIdemPrueba {
	return &almacenIdemPrueba{
		registros: make(map[string]idempotency.Record),
	}
}

func (a *almacenIdemPrueba) Get(
	_ context.Context,
	key string,
) (*idempotency.Record, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.gets++
	rec, ok := a.registros[key]
	if !ok {
		return nil, nil
	}
	copia := rec
	return &copia, nil
}

func (a *almacenIdemPrueba) Save(
	_ context.Context,
	rec idempotency.Record,
) error {
	a.mu.Lock()
	defer a.mu.Unlock()

	a.saves++
	a.registros[rec.Key] = rec
	return nil
}

type memoriaGarantiasRouterPrueba struct {
	mu        sync.Mutex
	garantias map[uuid.UUID]*domain.Garantia
	eventos   map[string]*domain.Evento
	ultimoSeq int
}

func nuevaMemoriaGarantiasRouterPrueba() *memoriaGarantiasRouterPrueba {
	return &memoriaGarantiasRouterPrueba{
		garantias: make(map[uuid.UUID]*domain.Garantia),
		eventos:   make(map[string]*domain.Evento),
	}
}

func (m *memoriaGarantiasRouterPrueba) Crear(
	_ context.Context,
	g *domain.Garantia,
) error {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.garantias[g.ID()] = g
	for _, ev := range g.EventosPendientesForRepo() {
		m.eventos[ev.ClaveIdempotencia()] = ev
	}
	return nil
}

func (m *memoriaGarantiasRouterPrueba) Guardar(context.Context, *domain.Garantia) error {
	return nil
}

func (m *memoriaGarantiasRouterPrueba) ObtenerParaActualizar(
	_ context.Context,
	id uuid.UUID,
) (*domain.Garantia, error) {
	return m.Obtener(context.Background(), id)
}

func (m *memoriaGarantiasRouterPrueba) Obtener(
	_ context.Context,
	id uuid.UUID,
) (*domain.Garantia, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	g, ok := m.garantias[id]
	if !ok {
		return nil, domain.ErrGarantiaNoEncontrada
	}
	return g, nil
}

func (m *memoriaGarantiasRouterPrueba) ObtenerDetalle(
	_ context.Context,
	id uuid.UUID,
) (*domain.Garantia, []*domain.Evento, error) {
	g, err := m.Obtener(context.Background(), id)
	if err != nil {
		return nil, nil, err
	}
	return g, nil, nil
}

func (m *memoriaGarantiasRouterPrueba) ObtenerPorFolio(
	context.Context,
	domain.Folio,
) (*domain.Garantia, error) {
	return nil, domain.ErrGarantiaNoEncontrada
}

func (m *memoriaGarantiasRouterPrueba) ListarPorGarantia(
	context.Context,
	uuid.UUID,
) ([]*domain.Evento, error) {
	return nil, nil
}

func (m *memoriaGarantiasRouterPrueba) ObtenerPorClaveIdempotencia(
	_ context.Context,
	clave string,
) (*domain.Evento, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	ev, ok := m.eventos[clave]
	if !ok {
		return nil, nil
	}
	return ev, nil
}

func (m *memoriaGarantiasRouterPrueba) Siguiente(context.Context) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	m.ultimoSeq++
	return m.ultimoSeq, nil
}

type txRunnerRouterPrueba struct{}

func (txRunnerRouterPrueba) RunInTx(
	ctx context.Context,
	fn func(context.Context) error,
) error {
	return fn(ctx)
}

type relojRouterPrueba struct {
	now time.Time
}

func (r relojRouterPrueba) Now() time.Time { return r.now }

func nuevoRouterV2GarantiasPrueba() (chi.Router, huma.API, *almacenIdemPrueba) {
	r := chi.NewRouter()
	store := nuevoAlmacenIdemPrueba()
	mem := nuevaMemoriaGarantiasRouterPrueba()
	identidad := identidadRouterPrueba{permitido: true}

	deps := garhttp.Deps{
		Consultas: app.NewConsultas(app.ConsultasDeps{
			Identity: identidad,
		}),
		Comandos: app.NewService(app.Deps{
			GarantiaRepo:   mem,
			EventoRepo:     mem,
			FolioGenerator: mem,
			TxRunner:       txRunnerRouterPrueba{},
			Identity:       identidad,
			Clock: relojRouterPrueba{
				now: time.Date(2026, time.November, 13, 12, 0, 0, 0, time.UTC),
			},
		}),
	}

	garantiasAPI := mountV2Routes(r, v2RouterDeps{
		idemStore:     store,
		garantiasHTTP: deps,
	})

	return r, garantiasAPI, store
}

func TestGarantiasRouter_SinToken401(t *testing.T) {
	t.Parallel()
	router, _, _ := nuevoRouterV2GarantiasPrueba()

	req := httptest.NewRequest(
		http.MethodGet,
		"/v2/garantias",
		nil,
	)
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
}

func TestGarantiasRouter_OpenAPI22Operaciones(t *testing.T) {
	t.Parallel()
	router, garantiasAPI, _ := nuevoRouterV2GarantiasPrueba()
	require.NotNil(t, garantiasAPI)

	spec := garantiasAPI.OpenAPI()
	require.NotNil(t, spec)

	ids := make(map[string]bool)

	for _, item := range spec.Paths {
		if item == nil {
			continue
		}
		ops := []*huma.Operation{item.Get, item.Post, item.Put, item.Patch, item.Delete}
		for _, op := range ops {
			if op == nil || op.OperationID == "" {
				continue
			}
			require.False(t, ids[op.OperationID],
				"operationId duplicado: %s", op.OperationID)
			ids[op.OperationID] = true
		}
	}

	esperadas := []string{
		"abrir-garantia",
		"adjuntar-imagen",
		"agregar-articulo",
		"autorizar-cambio-fisico",
		"avanzar-articulo",
		"cancelar-garantia",
		"cerrar-garantia",
		"contar-garantias",
		"entregar-garantia",
		"iniciar-proceso",
		"listar-garantias",
		"marcar-listo-entrega",
		"marcar-no-devuelto",
		"mover-articulo",
		"obtener-catalogos",
		"obtener-garantia",
		"obtener-imagen",
		"registrar-desenlace",
		"registrar-diagnostico",
		"registrar-dictamen",
		"registrar-entrega-fallida",
		"ventas-de-cliente",
		"vincular-venta",
	}

	require.Len(t, ids, len(esperadas))
	for _, id := range esperadas {
		require.True(t, ids[id], "falta operationId en el router montado: %s", id)
	}

	// Confirma que la ruta nueva de catálogos responde sobre el router /v2 real.
	req := httptest.NewRequest(http.MethodGet, "/v2/garantias/catalogos", nil)
	ctx := auth.PlantCurrentUser(req.Context(), auth.CurrentUser{
		ID:     uuid.New(),
		Nombre: "Operador",
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req.WithContext(ctx))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
}

// TestGarantiasRouter_PostRepetidoSinReplay comprueba sobre el router /v2 real
// que un POST 2xx repetido con la misma Idempotency-Key no activa el
// middleware HTTP idempotency ni guarda/reproduce respuestas desde idemStore.
func TestGarantiasRouter_PostRepetidoSinReplay(t *testing.T) {
	t.Parallel()
	router, _, store := nuevoRouterV2GarantiasPrueba()

	clave := "11111111-2222-4333-8444-555555555555"
	body := `{"origen":"piso","description":"prueba router real","device_created_at":"2026-11-13T12:00:00Z"}`

	var ids [2]string
	for intento := range 2 {
		req := httptest.NewRequest(
			http.MethodPost,
			"/v2/garantias",
			strings.NewReader(body),
		)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", clave)

		ctx := auth.PlantCurrentUser(req.Context(), auth.CurrentUser{
			ID:     uuid.New(),
			Nombre: "Operador",
		})
		req = req.WithContext(ctx)

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusOK, rec.Code,
			"intento %d: %s", intento+1, rec.Body.String())
		require.Empty(t, rec.Header().Get("Idempotent-Replay"))

		var resp struct {
			ID string `json:"id"`
		}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &resp))
		require.NotEmpty(t, resp.ID)
		ids[intento] = resp.ID
	}

	require.Equal(t, ids[0], ids[1], "la idempotencia de dominio debe devolver el mismo folio")
	require.Zero(t, store.gets, "el middleware HTTP idem no debe consultar idemStore en garantías")
	require.Zero(t, store.saves, "el middleware HTTP idem no debe guardar respuestas 2xx de garantías")
}

func TestGarantiasRouter_ControlPositivoMiddlewareReplay(t *testing.T) {
	t.Parallel()
	routerBase, _, store := nuevoRouterV2GarantiasPrueba()

	// Simula expresamente el middleware HTTP idem sobre el mismo router real.
	conMiddleware := idempotency.Middleware(idempotency.Config{
		Store:      store,
		TTL:        24 * time.Hour,
		Methods:    []string{http.MethodPost, http.MethodPatch},
		RequireKey: false,
	})(routerBase)

	body := []byte(`{"origen":"piso","description":"control positivo replay","device_created_at":"2026-11-13T12:00:00Z"}`)
	clave := "22222222-2222-4333-8444-555555555555"

	enviar := func(handler http.Handler) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/v2/garantias", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", clave)
		ctx := auth.PlantCurrentUser(req.Context(), auth.CurrentUser{
			ID:     uuid.New(),
			Nombre: "Operador",
		})
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req.WithContext(ctx))
		return rec
	}

	primero := enviar(conMiddleware)
	require.Equal(t, http.StatusOK, primero.Code, primero.Body.String())
	require.Empty(t, primero.Header().Get("Idempotent-Replay"))
	require.Equal(t, 1, store.saves)

	segundo := enviar(conMiddleware)
	require.Equal(t, http.StatusOK, segundo.Code, segundo.Body.String())
	require.Equal(t, "true", segundo.Header().Get("Idempotent-Replay"))
	require.Equal(t, 2, store.gets)
	require.JSONEq(t, primero.Body.String(), segundo.Body.String())
}
