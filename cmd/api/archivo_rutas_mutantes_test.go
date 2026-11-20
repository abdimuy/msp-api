package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	archivoapp "github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/infra/archivohttp"
	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/ventas/app"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
	"github.com/abdimuy/msp-api/internal/ventas/infra/venthttp"
	"github.com/abdimuy/msp-api/internal/ventas/ports/outbound"
)

// Money-isolation guards (compuerta R9, gaps 4 and 5): Archivo is GET-only,
// and a mutating ventas route handed an Archivo id never finds a venta.

func usuarioTodoPermitido(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		cu := auth.CurrentUser{ID: uuid.New(), Permisos: []string{
			string(auth.PermVentasVer), string(auth.PermVentasListar), string(auth.PermVentasCrear),
			string(auth.PermVentasCancelar), string(auth.PermVentasEditar),
			string(auth.PermVentasSubirImagenes), string(auth.PermVentasEliminarImagenes),
			string(auth.PermVentasRevisar), string(auth.PermVentasAprobar), string(auth.PermVentasAplicar),
		}}
		next.ServeHTTP(w, req.WithContext(auth.PlantCurrentUser(req.Context(), cu)))
	})
}

func TestArchivoRouter_SoloRegistraGET(t *testing.T) {
	t.Parallel()
	r := chi.NewRouter()
	r.Use(usuarioTodoPermitido)
	r.Route("/v2", func(r chi.Router) {
		archivohttp.MountRouter(r, archivoapp.NewService(readerVacio{}, storeVacio{}))
	})

	n := 0
	err := chi.Walk(r, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		n++
		if method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions {
			t.Errorf("archivo registra %s %s: debe ser solo lectura", method, route)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 2 {
		t.Fatalf("control positivo: chi.Walk vio %d rutas, se esperaban al menos 2", n)
	}

	id := uuid.NewString()
	for _, path := range []string{"/v2/ventas/archivo/" + id, "/v2/ventas/archivo/" + id + "/imagenes/x"} {
		for _, m := range []string{http.MethodPost, http.MethodPatch, http.MethodPut, http.MethodDelete} {
			rec := httptest.NewRecorder()
			r.ServeHTTP(rec, httptest.NewRequest(m, path, strings.NewReader("{}")))
			if rec.Code != http.StatusMethodNotAllowed && rec.Code != http.StatusNotFound {
				t.Errorf("%s %s = %d, se esperaba 405/404", m, path, rec.Code)
			}
		}
	}
	// Positive control: the same path with GET does reach archivo.
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v2/ventas/archivo/"+id, nil))
	if !strings.Contains(rec.Body.String(), "venta_archivo_no_encontrada") {
		t.Fatalf("control positivo: GET no llegó a archivo: %d %s", rec.Code, rec.Body.String())
	}
}

// repoSoloApp knows no venta at all (an Archivo id is never one of its
// sales). It records which ids were looked up. Any other VentaRepo method is
// the embedded nil interface and panics, i.e. a write attempt turns the test
// red instead of going unnoticed.
type repoSoloApp struct {
	outbound.VentaRepo
	mu     sync.Mutex
	vistos []uuid.UUID
}

func (r *repoSoloApp) visto(id uuid.UUID) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.vistos = append(r.vistos, id)
}

func (r *repoSoloApp) LockByID(_ context.Context, id uuid.UUID) error {
	r.visto(id)
	return domain.ErrVentaNotFound
}

func (r *repoSoloApp) FindByID(_ context.Context, id uuid.UUID) (*domain.Venta, error) {
	r.visto(id)
	return nil, domain.ErrVentaNotFound
}

func TestVentasMutantes_IdDeArchivoNoEncuentraVenta(t *testing.T) {
	t.Parallel()
	repo := &repoSoloApp{}
	svc := app.NewService(repo, nil, nil, nil, nil, nil, nil, nil, nil, nil, nil)

	r := chi.NewRouter()
	r.Use(usuarioTodoPermitido)
	r.Route("/v2", func(r chi.Router) {
		venthttp.MountRouter(r, svc)
		archivohttp.MountRouter(r, archivoapp.NewService(readerVacio{}, storeVacio{}))
	})

	archivoID := uuid.New()
	rutas := []struct{ metodo, ruta string }{
		{http.MethodPost, "/aplicar"},
		{http.MethodPost, "/aprobar"},
		{http.MethodPost, "/revisar"},
		{http.MethodPost, "/regresar-borrador"},
		{http.MethodDelete, "/imagenes/" + uuid.NewString()},
	}
	for _, c := range rutas {
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(c.metodo, "/v2/ventas/"+archivoID.String()+c.ruta, strings.NewReader("{}")))
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s con id de Archivo = %d (%s), se esperaba 404", c.metodo, c.ruta, rec.Code, rec.Body.String())
		}
	}

	// Positive control: the routes do reach the ventas repo with the id (so
	// the 404s above come from the lookup, not from a routing miss).
	repo.mu.Lock()
	defer repo.mu.Unlock()
	visto := 0
	for _, id := range repo.vistos {
		if id == archivoID {
			visto++
		}
	}
	if visto == 0 {
		t.Fatal("control positivo: ninguna ruta llegó a consultar el repo de ventas con el id")
	}
}
