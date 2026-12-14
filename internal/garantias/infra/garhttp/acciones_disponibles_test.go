package garhttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

// accionPorRutaDeArticulo maps each article endpoint to its action in
// acciones_disponibles. TestAccionesDisponibles_CubreCadaRutaDeArticulo fails
// when the router gains an article route this table does not name, or when the
// table and the domain vocabulary drift apart.
var accionPorRutaDeArticulo = map[string]domain.Accion{
	"avanzar":       domain.AccionAvanzarArticulo,
	"diagnostico":   domain.AccionRegistrarDiagnostico,
	"dictamen":      domain.AccionRegistrarDictamen,
	"cambio-fisico": domain.AccionCambioFisico,
	"no-devuelto":   domain.AccionNoDevuelto,
	"desenlace":     domain.AccionRegistrarDesenlace,
	"mover":         domain.AccionMoverArticulo,
}

func openAPIComandos(t *testing.T) []byte {
	t.Helper()
	router, _, _ := nuevoRouter("registrar-diagnostico")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return rec.Body.Bytes()
}

func TestAccionesDisponibles_CubreCadaRutaDeArticulo(t *testing.T) {
	t.Parallel()

	var doc struct {
		Paths map[string]json.RawMessage `json:"paths"`
	}
	require.NoError(t, json.Unmarshal(openAPIComandos(t), &doc))

	const prefijo = "/garantias/{id}/articulos/{aid}/"
	vistas := 0
	for path := range doc.Paths {
		if !strings.HasPrefix(path, prefijo) {
			continue
		}
		vistas++
		_, ok := accionPorRutaDeArticulo[strings.TrimPrefix(path, prefijo)]
		require.True(t, ok, "la ruta de artículo %s no tiene acción en acciones_disponibles", path)
	}
	require.Equal(t, len(accionPorRutaDeArticulo), vistas, "control positivo: rutas de artículo en el OpenAPI")

	acciones := make([]domain.Accion, 0, len(accionPorRutaDeArticulo))
	for _, a := range accionPorRutaDeArticulo {
		acciones = append(acciones, a)
	}
	vocabulario := domain.AccionesDeArticulo()
	slices.Sort(acciones)
	slices.Sort(vocabulario)
	require.Equal(t, vocabulario, acciones)
}

func TestAccionesDisponibles_OpenAPI(t *testing.T) {
	t.Parallel()

	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Required   []string `json:"required"`
				Properties map[string]struct {
					Enum []string `json:"enum"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	require.NoError(t, json.Unmarshal(openAPIComandos(t), &doc))

	accion, ok := doc.Components.Schemas["AccionDisponibleDTO"]
	require.True(t, ok, "falta el esquema AccionDisponibleDTO")
	require.Equal(t, cadenasDe(domain.AccionesDeArticulo()), accion.Properties["accion"].Enum)

	articulo, ok := doc.Components.Schemas["ArticuloDTO"]
	require.True(t, ok, "falta el esquema ArticuloDTO")
	require.Contains(t, articulo.Required, "acciones_disponibles")
}

// TestAccionesDisponibles_FolioCerradoArticuloEntregado_ListaVacia is the
// desktop case over HTTP: the field is present and empty, never absent or
// null.
func TestAccionesDisponibles_FolioCerradoArticuloEntregado_ListaVacia(t *testing.T) {
	t.Parallel()

	gID, aID := uuid.New(), uuid.New()
	creado := time.Date(2026, time.November, 25, 18, 0, 0, 0, time.UTC)
	clienteID, ventaID := 25, 80
	garantia := domain.HydrateGarantia(domain.HydrateGarantiaParams{
		ID: gID, Folio: domain.Folio("GA-000124"), Origen: domain.OrigenFolioCliente,
		ClienteID: &clienteID, ClienteNombre: "Martha Elena Cisneros", VentaID: &ventaID,
		Estado: domain.EstadoFolioCerrado, Description: "Garantía de lavadora", AbiertoPor: "ruben",
		CreatedAt: creado, UpdatedAt: creado,
		Articulos: []*domain.Articulo{domain.HydrateArticulo(domain.HydrateArticuloParams{
			ID: aID, GarantiaID: gID, Rol: domain.RolArticuloOriginal, Clave: "LAV-019",
			Description: "Lavadora 19 kg", Etapa: domain.EtapaEntregado, Ubicacion: domain.UbicacionEntregado,
			CreatedAt: creado, UpdatedAt: creado,
		})},
	})

	identity := &fakeHTTPIdentity{usuario: outbound.Usuario{ID: "usuario-1", Nombre: "Ruben"}, permitido: true}
	r := buildHTTPRouter(identity, &fakeHTTPGarantiaRepo{garantia: garantia}, nil, &fakeHTTPEventoRepo{})

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/"+gID.String(), nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var body struct {
		Garantia struct {
			Articulos []map[string]json.RawMessage `json:"articulos"`
		} `json:"garantia"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Len(t, body.Garantia.Articulos, 1)
	require.JSONEq(t, `[]`, string(body.Garantia.Articulos[0]["acciones_disponibles"]))
}

func cadenasDe[T ~string](vs []T) []string {
	out := make([]string, 0, len(vs))
	for _, v := range vs {
		out = append(out, string(v))
	}
	return out
}
