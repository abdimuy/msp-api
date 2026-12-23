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

// accionPorRutaDeFolio maps each folio command endpoint (POST
// /garantias/{id}/…) to its action in the folio's acciones_disponibles.
// rutasDeFolioSinAccion are the ones deliberately left out, with the reason.
var (
	accionPorRutaDeFolio = map[string]domain.Accion{
		"articulos":       domain.AccionAgregarArticulo,
		"vincular-venta":  domain.AccionVincularVenta,
		"iniciar-proceso": domain.AccionIniciarProceso,
		"listo-entrega":   domain.AccionMarcarListoEntrega,
		"entregar":        domain.AccionEntregar,
		"cerrar":          domain.AccionCerrar,
		"cancelar":        domain.AccionCancelar,
	}
	rutasDeFolioSinAccion = map[string]string{
		// Registra un hecho sin cambiar el estado; fuera del vocabulario
		// pedido para esta entrega.
		"no-entregado": "registrar_entrega_fallida",
	}
)

// TestAccionesFolio_CubreCadaRutaDeFolio fails when the router gains a folio
// command this table does not name, or when the table and the domain
// vocabulary drift apart.
func TestAccionesFolio_CubreCadaRutaDeFolio(t *testing.T) {
	t.Parallel()

	var doc struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	require.NoError(t, json.Unmarshal(openAPIComandos(t), &doc))

	const prefijo = "/garantias/{id}/"
	vistas := 0
	for path, ops := range doc.Paths {
		resto, ok := strings.CutPrefix(path, prefijo)
		if !ok || strings.Contains(resto, "/") {
			continue
		}
		if _, post := ops["post"]; !post {
			continue
		}
		vistas++
		_, conAccion := accionPorRutaDeFolio[resto]
		_, excluida := rutasDeFolioSinAccion[resto]
		require.True(t, conAccion || excluida, "la ruta de folio %s no tiene acción en acciones_disponibles", path)
	}
	require.Equal(t, len(accionPorRutaDeFolio)+len(rutasDeFolioSinAccion), vistas, "control positivo: rutas de folio en el OpenAPI")

	acciones := make([]domain.Accion, 0, len(accionPorRutaDeFolio))
	for _, a := range accionPorRutaDeFolio {
		acciones = append(acciones, a)
	}
	vocabulario := domain.AccionesDeFolio()
	slices.Sort(acciones)
	slices.Sort(vocabulario)
	require.Equal(t, vocabulario, acciones)
}

func TestAccionesFolio_OpenAPI(t *testing.T) {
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

	accion, ok := doc.Components.Schemas["AccionFolioDTO"]
	require.True(t, ok, "falta el esquema AccionFolioDTO")
	require.Equal(t, cadenasDe(domain.AccionesDeFolio()), accion.Properties["accion"].Enum)
	require.ElementsMatch(t, []string{"accion", "etiqueta"}, accion.Required)

	garantia, ok := doc.Components.Schemas["GarantiaDTO"]
	require.True(t, ok, "falta el esquema GarantiaDTO")
	require.Contains(t, garantia.Required, "acciones_disponibles")
}

// folioConArticulos hydrates a cliente folio in estado with the given
// (etapa, ubicacion) articles; the first is the original, the rest replacements.
func folioConArticulos(estado domain.EstadoFolio, arts ...[2]string) (*domain.Garantia, uuid.UUID) {
	gID := uuid.New()
	creado := time.Date(2026, time.November, 25, 18, 0, 0, 0, time.UTC)
	clienteID, ventaID := 25, 80
	articulos := make([]*domain.Articulo, 0, len(arts))
	for i, a := range arts {
		rol := domain.RolArticuloOriginal
		if i > 0 {
			rol = domain.RolArticuloReemplazo
		}
		articulos = append(articulos, domain.HydrateArticulo(domain.HydrateArticuloParams{
			ID: uuid.New(), GarantiaID: gID, Rol: rol, Clave: "LAV-019",
			Description: "Lavadora 19 kg", Etapa: domain.Etapa(a[0]), Ubicacion: domain.Ubicacion(a[1]),
			CreatedAt: creado, UpdatedAt: creado,
		}))
	}
	return domain.HydrateGarantia(domain.HydrateGarantiaParams{
		ID: gID, Folio: domain.Folio("GA-000124"), Origen: domain.OrigenFolioCliente,
		ClienteID: &clienteID, ClienteNombre: "Martha Elena Cisneros", VentaID: &ventaID,
		Estado: estado, Description: "Garantía de lavadora", AbiertoPor: "ruben",
		CreatedAt: creado, UpdatedAt: creado, Articulos: articulos,
	}), gID
}

// accionesFolioPorHTTP returns the raw acciones_disponibles of the folio as
// served by GET /garantias/{id} and by GET /garantias (bandeja).
func accionesFolioPorHTTP(t *testing.T, g *domain.Garantia) (string, string) {
	t.Helper()
	identity := &fakeHTTPIdentity{usuario: outbound.Usuario{ID: "usuario-1", Nombre: "Ruben"}, permitido: true}

	r := buildHTTPRouter(identity, &fakeHTTPGarantiaRepo{garantia: g}, nil, &fakeHTTPEventoRepo{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/"+g.ID().String(), nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var det struct {
		Garantia map[string]json.RawMessage `json:"garantia"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &det))
	campo, ok := det.Garantia["acciones_disponibles"]
	require.True(t, ok, "detalle sin acciones_disponibles: %s", rec.Body.String())
	detalle := string(campo)

	lista := &fakeHTTPBandejaRepo{pagina: outbound.Pagina[*domain.Garantia]{Items: []*domain.Garantia{g}}}
	r = buildHTTPRouter(identity, nil, lista, nil)
	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var bdj struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &bdj))
	require.Len(t, bdj.Items, 1)
	campo, ok = bdj.Items[0]["acciones_disponibles"]
	require.True(t, ok, "bandeja sin acciones_disponibles: %s", rec.Body.String())
	return detalle, string(campo)
}

func TestAccionesFolio_SerializadasEnDetalleYBandeja(t *testing.T) {
	t.Parallel()

	casos := []struct {
		nombre string
		estado domain.EstadoFolio
		arts   [][2]string
		want   string
	}{
		{
			// El caso del escritorio: original en standby tras un no devuelto.
			nombre: "en_proceso_standby", estado: domain.EstadoFolioEnProceso,
			arts: [][2]string{{"standby", "almacen_revision"}},
			want: `[
				{"accion": "agregar_articulo", "etiqueta": "Agregar artículo"},
				{"accion": "marcar_listo_entrega", "etiqueta": "Marcar listo para entrega"},
				{"accion": "cancelar", "etiqueta": "Cancelar garantía"}
			]`,
		},
		{
			nombre: "en_proceso_articulo_en_proveedor", estado: domain.EstadoFolioEnProceso,
			arts: [][2]string{{"enviado_proveedor", "proveedor"}},
			want: `[{"accion": "agregar_articulo", "etiqueta": "Agregar artículo"}]`,
		},
		{
			nombre: "cerrado_lista_vacia", estado: domain.EstadoFolioCerrado,
			arts: [][2]string{{"entregado", "entregado"}},
			want: `[]`,
		},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			g, _ := folioConArticulos(tc.estado, tc.arts...)
			detalle, bandeja := accionesFolioPorHTTP(t, g)
			require.JSONEq(t, tc.want, detalle, "detalle")
			require.JSONEq(t, tc.want, bandeja, "bandeja")
		})
	}
}
