package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humachi"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	archivoapp "github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/infra/archivohttp"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/ventas/infra/venthttp"
)

type readerVacio struct{}

func (readerVacio) Obtener(context.Context, uuid.UUID) (outbound.Venta, bool, error) {
	return outbound.Venta{}, false, nil
}

func (readerVacio) Resumenes(context.Context, []uuid.UUID) (map[uuid.UUID]outbound.Venta, error) {
	return nil, nil //nolint:nilnil // fake
}

func (readerVacio) ListarParaIndice(context.Context, string, int) ([]outbound.Venta, error) {
	return nil, nil
}

func (readerVacio) Imagen(context.Context, uuid.UUID, string) (outbound.Imagen, bool, error) {
	return outbound.Imagen{}, false, nil
}

type storeVacio struct{}

func (storeVacio) Get(context.Context, string) (outbound.Objeto, error) {
	return outbound.Objeto{}, outbound.ErrObjetoNoEncontrado
}

// routerComoServer monta ventas y archivo en el mismo router /v2, en el orden
// y con la forma de server.go, con un usuario con ventas:ver plantado. Si
// ventasReal es false, ventas se sustituye por una operación Huma
// GET /ventas/{id} (uuid) que marca si fue llamada: lo que se prueba es el
// enrutamiento chi, no ventas (armar un ventasapp.Service real exige demasiados fakes).
func routerComoServer(ventasReal bool, llamada *bool) http.Handler {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			cu := auth.CurrentUser{Permisos: []string{string(auth.PermVentasVer)}}
			next.ServeHTTP(w, req.WithContext(auth.PlantCurrentUser(req.Context(), cu)))
		})
	})
	r.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			if ventasReal {
				venthttp.MountRouter(r, nil)
				return
			}
			api := humachi.New(r, huma.DefaultConfig("stub ventas", "v2"))
			huma.Register(api, huma.Operation{
				OperationID: "stub-obtener-venta", Method: http.MethodGet, Path: "/ventas/{id}",
			}, func(_ context.Context, in *struct {
				ID string `path:"id" format:"uuid"`
			},
			) (*struct{ Body string }, error) {
				*llamada = true
				return &struct{ Body string }{Body: "ventas:" + in.ID}, nil
			})
		})
		r.Group(func(r chi.Router) {
			archivohttp.MountRouter(r, archivoapp.NewService(readerVacio{}, storeVacio{}))
		})
	})
	return r
}

func peticion(h http.Handler, path string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestRutas_ArchivoNoLaCapturaObtenerVenta(t *testing.T) {
	t.Parallel()
	var ventasLlamada bool
	h := routerComoServer(false, &ventasLlamada)
	id := uuid.NewString()

	archivo := peticion(h, "/v2/ventas/archivo/"+id)
	if ventasLlamada || !strings.Contains(archivo.Body.String(), "venta_archivo_no_encontrada") {
		t.Fatalf("GET /v2/ventas/archivo/<uuid> no llegó a archivo (ventas=%v): %d %s", ventasLlamada, archivo.Code, archivo.Body.String())
	}
	img := peticion(h, "/v2/ventas/archivo/"+id+"/imagenes/x")
	if ventasLlamada || strings.Contains(img.Body.String(), "ventas:") || img.Code == http.StatusMethodNotAllowed {
		t.Fatalf("la imagen no llegó a archivo (ventas=%v): %d %s", ventasLlamada, img.Code, img.Body.String())
	}
	// Control positivo: la ruta de ventas sí llega a ventas.
	ventas := peticion(h, "/v2/ventas/"+id)
	if !ventasLlamada || !strings.Contains(ventas.Body.String(), "ventas:"+id) {
		t.Fatalf("GET /v2/ventas/<uuid> no llegó a ventas: %d %s", ventas.Code, ventas.Body.String())
	}
}

func TestRutas_DocsSiguenSiendoDeVentas(t *testing.T) {
	t.Parallel()
	h := routerComoServer(true, nil) // montar ambos no debe entrar en pánico por ruta duplicada
	rec := peticion(h, "/v2/openapi.yaml")
	if rec.Code != http.StatusOK {
		t.Fatalf("openapi.yaml = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "MSP API · Ventas") {
		t.Fatalf("el openapi no es el de ventas")
	}
}
