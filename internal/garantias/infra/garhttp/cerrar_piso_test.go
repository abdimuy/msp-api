package garhttp_test

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

// A piso folio is never delivered (owner's decision, 2026-12): its articles
// are already back in the inventory, so it closes straight from
// listo_entrega. These tests pin that over HTTP with the real router.

// folioPisoListoEntrega hydrates a piso folio in listo_entrega whose only
// article was reinstated, with the ids the command examples use.
func folioPisoListoEntrega() *domain.Garantia {
	gID := uuid.MustParse(idGarantiaEjemplo)
	creado := time.Date(2026, time.November, 25, 18, 0, 0, 0, time.UTC)
	articulo := domain.HydrateArticulo(domain.HydrateArticuloParams{
		ID: uuid.MustParse(idArticuloEjemplo), GarantiaID: gID, Rol: domain.RolArticuloOriginal,
		Clave: "SAL-EXH", Description: "Sala de exhibición", Etapa: domain.EtapaReingresadoInventario,
		Ubicacion: domain.UbicacionAlmacenRevision, CreatedAt: creado, UpdatedAt: creado,
	})
	return domain.HydrateGarantia(domain.HydrateGarantiaParams{
		ID: gID, Folio: domain.Folio("GA-000125"), Origen: domain.OrigenFolioPiso,
		Estado: domain.EstadoFolioListoEntrega, Description: "Sala de piso con costura abierta", AbiertoPor: "ruben",
		CreatedAt: creado, UpdatedAt: creado, Articulos: []*domain.Articulo{articulo},
	})
}

// TestDetalle_FolioPisoListoEntrega_ListaCerrar: the detail and the bandeja of
// a piso folio in listo_entrega offer cerrar ("Cerrar garantía") and never
// entregar, and siguiente_paso suggests cerrar.
func TestDetalle_FolioPisoListoEntrega_ListaCerrar(t *testing.T) {
	t.Parallel()
	g := folioPisoListoEntrega()

	detalle, bandeja := accionesFolioPorHTTP(t, g)
	const want = `[{"accion": "cerrar", "etiqueta": "Cerrar garantía"}]`
	require.JSONEq(t, want, detalle, "detalle")
	require.JSONEq(t, want, bandeja, "bandeja")

	identity := &fakeHTTPIdentity{usuario: outbound.Usuario{ID: "usuario-1", Nombre: "Ruben"}, permitido: true}
	r := buildHTTPRouter(identity, &fakeHTTPGarantiaRepo{garantia: g}, nil, &fakeHTTPEventoRepo{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/"+g.ID().String(), nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var det struct {
		Garantia struct {
			Seguimiento struct {
				SiguientePaso struct {
					Accion string `json:"accion"`
				} `json:"siguiente_paso"`
				Vista *struct {
					Codigo string `json:"codigo"`
				} `json:"vista"`
			} `json:"seguimiento"`
		} `json:"garantia"`
		Auditoria json.RawMessage `json:"auditoria_entrega"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &det))
	require.Equal(t, "cerrar", det.Garantia.Seguimiento.SiguientePaso.Accion)
	require.NotNil(t, det.Garantia.Seguimiento.Vista)
	require.Equal(t, "por_cerrar", det.Garantia.Seguimiento.Vista.Codigo)
	require.Empty(t, det.Auditoria, "sin entrega todavía no hay auditoría")
}

// TestCerrar_FolioPiso_SinJustificacion_200: POST cerrar on a piso folio in
// listo_entrega with only device_created_at — no justification, no GPS —
// answers 200 and stages a folio_cerrado with no_aplica and no distance.
func TestCerrar_FolioPiso_SinJustificacion_200(t *testing.T) {
	t.Parallel()
	fakes := nuevoRouterCompleto("cerrar-garantia")
	fakes.repositorio.paraActualizar = folioPisoListoEntrega()

	req := httptest.NewRequest(http.MethodPost, "/garantias/"+idGarantiaEjemplo+"/cerrar",
		strings.NewReader(`{"device_created_at": "`+deviceCreatedAtEjemplo+`"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", uuid.NewString())
	rec := httptest.NewRecorder()
	fakes.router.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.Equal(t, 1, fakes.repositorio.guardados)
	require.Equal(t, domain.EstadoFolioCerrado, fakes.repositorio.paraActualizar.Estado())
	require.NotNil(t, fakes.repositorio.paraActualizar.CerradoEn())
	require.Len(t, fakes.eventos.eventos, 1)
	cerrado := fakes.eventos.eventos[0]
	require.Equal(t, domain.TipoEventoFolioCerrado, cerrado.Tipo())
	require.NotNil(t, cerrado.AuditoriaGPS())
	require.Equal(t, domain.AuditoriaGPSNoAplica, *cerrado.AuditoriaGPS())
	require.Nil(t, cerrado.DistanciaEntregaM())
}

// TestEntregar_FolioPiso_422: entregar and no-entregado on a piso folio answer
// 422 with the clear code and save nothing.
func TestEntregar_FolioPiso_422(t *testing.T) {
	t.Parallel()

	t.Run("entregar", func(t *testing.T) {
		t.Parallel()
		fakes := nuevoRouterCompleto("entregar-garantia")
		fakes.repositorio.paraActualizar = folioPisoListoEntrega()

		var cuerpo bytes.Buffer
		w := multipart.NewWriter(&cuerpo)
		require.NoError(t, w.WriteField("device_created_at", deviceCreatedAtEjemplo))
		require.NoError(t, w.Close())
		req := httptest.NewRequest(http.MethodPost, "/garantias/"+idGarantiaEjemplo+"/entregar", &cuerpo)
		req.Header.Set("Content-Type", w.FormDataContentType())
		req.Header.Set("Idempotency-Key", uuid.NewString())
		rec := httptest.NewRecorder()
		fakes.router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), domain.ErrFolioPisoSinEntrega.Code)
		require.Zero(t, fakes.repositorio.guardados)
	})

	t.Run("no_entregado", func(t *testing.T) {
		t.Parallel()
		fakes := nuevoRouterCompleto("registrar-entrega-fallida")
		fakes.repositorio.paraActualizar = folioPisoListoEntrega()

		req := httptest.NewRequest(http.MethodPost, "/garantias/"+idGarantiaEjemplo+"/no-entregado",
			strings.NewReader(`{"motivo": "no_habia_nadie", "device_created_at": "`+deviceCreatedAtEjemplo+`"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", uuid.NewString())
		rec := httptest.NewRecorder()
		fakes.router.ServeHTTP(rec, req)

		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), domain.ErrFolioPisoSinEntrega.Code)
		require.Zero(t, fakes.repositorio.guardados)
	})
}
