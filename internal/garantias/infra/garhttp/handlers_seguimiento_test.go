package garhttp_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

func identidadHTTPLectora() *fakeHTTPIdentity {
	return &fakeHTTPIdentity{usuario: outbound.Usuario{ID: "u-1", Nombre: "Kevin Arredondo"}, permitido: true}
}

func TestContadores_JSON(t *testing.T) {
	t.Parallel()
	bandeja := &fakeHTTPBandejaRepo{total: 3, resumen: []outbound.FolioResumido{
		{ID: uuid.New(), ResumenFolio: domain.ResumenFolio{Estado: domain.EstadoFolioListoEntrega}},
		{ID: uuid.New(), ResumenFolio: domain.ResumenFolio{Estado: domain.EstadoFolioEnProceso, Etapas: []domain.Etapa{domain.EtapaRecolectado}}},
	}}
	r := buildHTTPRouter(identidadHTTPLectora(), nil, bandeja, nil)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/contadores?mios=true&origen=cliente", nil))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.JSONEq(t, `{
		"$schema": "https://example.com/v2/schemas/ContadoresResponseBody.json",
		"todas": 3,
		"vistas": [
			{"codigo": "por_recibir", "etiqueta": "Por recibir", "total": 1},
			{"codigo": "en_revision", "etiqueta": "En revisión", "total": 0},
			{"codigo": "proveedor_taller", "etiqueta": "Proveedor y taller", "total": 0},
			{"codigo": "por_entregar", "etiqueta": "Por entregar", "total": 1},
			{"codigo": "por_cerrar", "etiqueta": "Por cerrar", "total": 0}
		]
	}`, rec.Body.String())
	require.Equal(t, "Kevin Arredondo", *bandeja.filtros.AbiertoPor)
	require.Equal(t, domain.OrigenFolioCliente, *bandeja.filtros.Origen)
}

func TestListarGarantias_MiosYVista(t *testing.T) {
	t.Parallel()
	enRevision := uuid.New()
	bandeja := &fakeHTTPBandejaRepo{resumen: []outbound.FolioResumido{
		{ID: enRevision, ResumenFolio: domain.ResumenFolio{Estado: domain.EstadoFolioEnProceso, Etapas: []domain.Etapa{domain.EtapaEnRevision}}},
	}}
	r := buildHTTPRouter(identidadHTTPLectora(), nil, bandeja, nil)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias?mios=true&vista=en_revision", nil))

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "Kevin Arredondo", *bandeja.filtros.AbiertoPor)
	require.Equal(t, []uuid.UUID{enRevision}, bandeja.filtros.IDs)
}

func TestListarGarantias_ParametrosInvalidos_422(t *testing.T) {
	t.Parallel()
	for _, url := range []string{
		"/garantias?mios=si",
		"/garantias?vista=todas",
		"/garantias/contadores?mios=1",
		"/garantias/contadores?origen=marte",
		"/garantias/contadores?cliente_id=-3",
		"/garantias/contadores?mios=true&mios=false",
	} {
		bandeja := &fakeHTTPBandejaRepo{}
		r := buildHTTPRouter(identidadHTTPLectora(), nil, bandeja, nil)
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, url)
		require.Zero(t, bandeja.calls+bandeja.resumirCalls, url)
	}
}

func TestListarGarantias_Busqueda(t *testing.T) {
	t.Parallel()
	bandeja := &fakeHTTPBandejaRepo{}
	r := buildHTTPRouter(identidadHTTPLectora(), nil, bandeja, nil)

	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias?q=Jos%C3%A9+P%C3%A9rez&vista=por_entregar&mios=true", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "José Pérez", *bandeja.filtros.Q)
	require.Equal(t, "Kevin Arredondo", *bandeja.filtros.AbiertoPor)

	rec = httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/contadores?q=toscana", nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, "toscana", *bandeja.contarFiltros.Q)

	for _, url := range []string{
		"/garantias?q=" + strings.Repeat("a", 61),
		"/garantias/contadores?q=" + strings.Repeat("a", 61),
		"/garantias?q=a&q=b",
	} {
		rec = httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, url, nil))
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, url)
	}
}
