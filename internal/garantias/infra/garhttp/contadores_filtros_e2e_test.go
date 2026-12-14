//nolint:paralleltest // Firebird integration test uses a shared rollback transaction.
package garhttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/infra/garfb"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
)

// folioContador describes one seeded folio of the contadores test: who opened
// it, whether the process started, and how far its single article goes.
type folioContador struct {
	abiertoPor  string
	descripcion string
	enProceso   bool
	// hasta walks the article with AvanzarArticulo; diagnostico then sends it
	// to the workshop.
	hasta       *domain.Etapa
	diagnostico bool
}

func seedFolioContador(
	ctx context.Context,
	t *testing.T,
	repo *garfb.GarantiaRepo,
	folios *garfb.FolioGenerator,
	now time.Time,
	f folioContador,
) *domain.Garantia {
	t.Helper()

	numero, err := folios.Siguiente(ctx)
	require.NoError(t, err)
	folio, err := domain.NewFolio(numero)
	require.NoError(t, err)

	actor := func(paso int) domain.ActorParams {
		return domain.ActorParams{
			Usuario:           f.abiertoPor,
			ClaveIdempotencia: uuid.NewString(),
			DeviceCreatedAt:   now.Add(time.Duration(paso) * time.Second),
		}
	}

	g, err := domain.AbrirGarantia(domain.AbrirGarantiaParams{
		Folio:       folio,
		Origen:      domain.OrigenFolioPiso,
		Description: "Garantía para contadores",
		AbiertoPor:  f.abiertoPor,
		Now:         now,
		Actor:       actor(0),
	})
	require.NoError(t, err)

	articuloID := 910000 + numero
	require.NoError(t, g.AgregarArticulo(domain.AgregarArticuloParams{
		ArticuloID: &articuloID, Clave: "CONT-01", Description: f.descripcion,
	}, actor(1), now.Add(time.Second)))

	if f.enProceso {
		require.NoError(t, g.IniciarProceso(actor(2), now.Add(2*time.Second)))
	}

	var articulo *domain.Articulo
	for a := range g.Articulos() {
		articulo = a
	}
	if f.hasta != nil {
		require.NoError(t, g.AvanzarArticulo(articulo.ID(), *f.hasta, actor(3), now.Add(3*time.Second)))
	}
	if f.diagnostico {
		decisor := actor(4)
		rol := domain.RolDecisorTecnica
		decisor.RolDecisor = &rol
		require.NoError(t, g.RegistrarDiagnostico(articulo.ID(), domain.RutaReparacionTaller, decisor, now.Add(4*time.Second)))
	}

	require.NoError(t, repo.Crear(ctx, g))
	return g
}

// leerJSON runs a GET through the router and decodes the 200 body into out.
func leerJSON(ctx context.Context, t *testing.T, router http.Handler, path string, out any) {
	t.Helper()
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(ctx))
	require.Equal(t, http.StatusOK, rec.Code, "%s: %s", path, rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), out))
}

// totalDeLista walks every page of GET /garantias with params and returns how
// many folios it listed.
func totalDeLista(ctx context.Context, t *testing.T, router http.Handler, params url.Values) int {
	t.Helper()
	total := 0
	cursor := ""
	for range 100 {
		p := url.Values{}
		for k, v := range params {
			p[k] = v
		}
		p.Set("limit", "2")
		if cursor != "" {
			p.Set("cursor", cursor)
		}
		var body struct {
			Items      []json.RawMessage `json:"items"`
			NextCursor string            `json:"next_cursor"`
			HasMore    bool              `json:"has_more"`
		}
		leerJSON(ctx, t, router, "/garantias?"+p.Encode(), &body)
		total += len(body.Items)
		if !body.HasMore {
			return total
		}
		cursor = body.NextCursor
	}
	t.Fatalf("GET /garantias?%s no terminó de paginar", params.Encode())
	return 0
}

type contadoresBody struct {
	Todas  int `json:"todas"`
	Vistas []struct {
		Codigo string `json:"codigo"`
		Total  int    `json:"total"`
	} `json:"vistas"`
}

func (c contadoresBody) porVista() map[string]int {
	out := make(map[string]int, len(c.Vistas))
	for _, v := range c.Vistas {
		out[v.Codigo] = v.Total
	}
	return out
}

// TestGarHTTP_E2E_ContadoresConLosFiltrosDeLaLista: for several filter sets,
// each view's counter equals the folios GET /garantias?vista=X lists with the
// same filters, and todas equals the unfiltered-by-view list. The desde/hasta
// window bounds the comparison to the seeded folios, so the expected totals
// are also pinned (positive control: the filters reach the counters).
func TestGarHTTP_E2E_ContadoresConLosFiltrosDeLaLista(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	garantias := garfb.NewGarantiaRepo(pool)
	bandeja := garfb.NewBandejaRepo(pool)
	eventos := garfb.NewEventoRepo(pool)
	folios := garfb.NewFolioGenerator(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		base := time.Date(2099, time.April, 5, 10, 0, 0, 0, time.UTC)
		enRevision := domain.EtapaEnRevision

		semillas := []folioContador{
			// abierto, registrado → por_recibir.
			{abiertoPor: "Rubén Ortega", descripcion: "Colchón matrimonial"},
			// en_proceso, registrado → por_recibir.
			{abiertoPor: "Joao Medina", descripcion: "Sala esquinera", enProceso: true},
			// en_proceso, en_revision → en_revision.
			{abiertoPor: "Rubén Ortega", descripcion: "Comedor Toscana", enProceso: true, hasta: &enRevision},
			// en_proceso, en_taller → proveedor_taller.
			{abiertoPor: "Rubén Ortega", descripcion: "Ropero Toscana", enProceso: true, hasta: &enRevision, diagnostico: true},
		}
		for i, s := range semillas {
			seedFolioContador(ctx, t, garantias, folios, base.Add(time.Duration(i)*time.Minute), s)
		}

		identity := &fakeHTTPIdentity{
			usuario:   outbound.Usuario{ID: "usuario-1", Nombre: "Rubén Ortega"},
			permitido: true,
		}
		router := buildHTTPRouter(identity, garantias, bandeja, eventos)

		casos := []struct {
			nombre  string
			filtros url.Values
			// esperado pins the totals of the seeded window: todas, then the
			// five views in order.
			esperado [6]int
		}{
			{"sin_filtros", url.Values{}, [6]int{4, 2, 1, 1, 0, 0}},
			{"estado", url.Values{"estado": {"en_proceso"}}, [6]int{3, 1, 1, 1, 0, 0}},
			{"etapa", url.Values{"etapa": {"en_revision"}}, [6]int{1, 0, 1, 0, 0, 0}},
			{"ubicacion", url.Values{"ubicacion": {"taller"}}, [6]int{1, 0, 0, 1, 0, 0}},
			{"q", url.Values{"q": {"toscana"}}, [6]int{2, 0, 1, 1, 0, 0}},
			{"mios", url.Values{"mios": {"true"}}, [6]int{3, 1, 1, 1, 0, 0}},
			{"origen_piso", url.Values{"origen": {"piso"}}, [6]int{4, 2, 1, 1, 0, 0}},
			{"origen_cliente", url.Values{"origen": {"cliente"}}, [6]int{0, 0, 0, 0, 0, 0}},
			{"estado_y_etapa", url.Values{"estado": {"abierto"}, "etapa": {"registrado"}}, [6]int{1, 1, 0, 0, 0, 0}},
			{"ventana_corta", url.Values{"hasta": {base.Add(2 * time.Minute).Format(time.RFC3339)}}, [6]int{2, 2, 0, 0, 0, 0}},
		}

		for _, c := range casos {
			params := url.Values{
				"desde": {base.Format(time.RFC3339)},
				"hasta": {base.Add(time.Hour).Format(time.RFC3339)},
			}
			for k, v := range c.filtros {
				params[k] = v
			}

			var contadores contadoresBody
			leerJSON(ctx, t, router, "/garantias/contadores?"+params.Encode(), &contadores)
			porVista := contadores.porVista()

			got := [6]int{contadores.Todas}
			require.Equal(t, contadores.Todas, totalDeLista(ctx, t, router, params), "%s: todas", c.nombre)
			for i, v := range domain.Vistas() {
				conVista := url.Values{"vista": {v.String()}}
				for k, vs := range params {
					conVista[k] = vs
				}
				require.Equal(t, porVista[v.String()], totalDeLista(ctx, t, router, conVista),
					"%s: vista %s", c.nombre, v)
				got[i+1] = porVista[v.String()]
			}
			require.Equal(t, c.esperado, got, "%s: totales [todas, %v]", c.nombre, domain.Vistas())
		}
	})
}
