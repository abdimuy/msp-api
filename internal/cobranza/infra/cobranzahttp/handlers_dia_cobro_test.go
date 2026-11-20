//nolint:misspell // Spanish domain vocabulary by project convention.
package cobranzahttp_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	authdomain "github.com/abdimuy/msp-api/internal/auth/domain"
	cobranzaapp "github.com/abdimuy/msp-api/internal/cobranza/app"
	"github.com/abdimuy/msp-api/internal/cobranza/domain"
	"github.com/abdimuy/msp-api/internal/cobranza/infra/cobranzahttp"
	"github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/eventbus"
)

type diaCobroRepoFalso struct {
	ventas []domain.VentaBaseDiaCobro
	pagos  map[int][]time.Time
}

func (f diaCobroRepoFalso) VentasDeZona(context.Context, int, time.Time) ([]domain.VentaBaseDiaCobro, error) {
	return f.ventas, nil
}

func (f diaCobroRepoFalso) PagosCobradosPorVenta(context.Context, int, time.Time, time.Time) (map[int][]time.Time, error) {
	return f.pagos, nil
}

type acordadosFalso map[int]domain.DiaAcordado

func (f acordadosFalso) DiasAcordados(context.Context, []int) (map[int]domain.DiaAcordado, error) {
	return f, nil
}

type relojFijo struct{ t time.Time }

func (r relojFijo) Now() time.Time { return r.t }

func routerDiaCobro(t *testing.T, repo diaCobroRepoFalso, ac acordadosFalso, soloPagos bool) http.Handler {
	t.Helper()
	loc, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	svc := cobranzaapp.NewService(nil, nil, nil, relojFijo{time.Date(2026, 11, 11, 18, 40, 0, 0, time.UTC)}, nil, nil, nil, nil, nil, nil)
	svc.WithDiaCobro(repo, ac, loc)

	bus := eventbus.New()
	t.Cleanup(bus.Close)
	r := chi.NewRouter()
	if soloPagos {
		r.Use(planter(byIDsPagosOnlyUser()))
	} else {
		r.Use(planter(byIDsUser()))
	}
	cobranzahttp.MountReadRouter(r, svc, bus, config.Cobranza{}, slog.Default(), &fakePagosByIDsRepo{}, &fakeVentasByIDsRepo{}, outbound.ProductionClock{})
	return r
}

func TestDiaDeCobro_FormaDelContratoFijo(t *testing.T) {
	t.Parallel()
	loc, _ := time.LoadLocation("America/Mexico_City")
	var sabados []time.Time
	for i := range 5 {
		sabados = append(sabados, time.Date(2026, time.August, 8, 10, 0, 0, 0, loc).AddDate(0, 0, 7*i).UTC())
	}
	pv := 9
	sab, _ := domain.AcordadoSemana("SABADO")
	mes, _ := domain.AcordadoMes(15)
	h := routerDiaCobro(t, diaCobroRepoFalso{
		ventas: []domain.VentaBaseDiaCobro{
			{DoctoCCID: 1, DoctoPVID: &pv},
			{DoctoCCID: 2, DoctoPVID: ptr(10)},
		},
		pagos: map[int][]time.Time{1: sabados},
	}, acordadosFalso{9: sab, 10: mes}, false)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dia-de-cobro?zona=77", http.NoBody))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{
	  "calculado_en": "2026-11-11T18:40:00Z",
	  "ventas": [
	    {"docto_cc_id": 1,
	     "acordado": {"tipo": "semana", "dia": "SABADO"},
	     "estimacion": {"pagos_considerados": 5, "principal": "SABADO", "dias": [{"dia": "SABADO", "pagos": 5}]}},
	    {"docto_cc_id": 2,
	     "acordado": {"tipo": "mes", "dia": 15},
	     "estimacion": null}
	  ]}`, sinSchema(t, rec.Body.Bytes()))
}

func TestDiaDeCobro_SinVentasEsListaVacia(t *testing.T) {
	t.Parallel()
	h := routerDiaCobro(t, diaCobroRepoFalso{}, acordadosFalso{}, false)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dia-de-cobro?zona=77", http.NoBody))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"calculado_en":"2026-11-11T18:40:00Z","ventas":[]}`, sinSchema(t, rec.Body.Bytes()))
}

func TestDiaDeCobro_ExigeElPermisoDeVerSaldos(t *testing.T) {
	t.Parallel()
	h := routerDiaCobro(t, diaCobroRepoFalso{}, acordadosFalso{}, true)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dia-de-cobro?zona=77", http.NoBody))
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

func TestDiaDeCobro_ZonaObligatoria(t *testing.T) {
	t.Parallel()
	h := routerDiaCobro(t, diaCobroRepoFalso{}, acordadosFalso{}, false)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/dia-de-cobro", http.NoBody))
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
}

func ptr(i int) *int { return &i }

// byIDsPagosOnlyUser tiene solo el permiso de pagos: sin ver_saldos.
func byIDsPagosOnlyUser() auth.CurrentUser {
	return auth.CurrentUser{
		ID:          uuid.New(),
		FirebaseUID: "fb-test-solo-pagos",
		Email:       "pagos@muebleriamsp.mx",
		Nombre:      "Solo Pagos",
		Permisos:    []string{string(authdomain.PermCobranzaVerPagos)},
	}
}

// sinSchema quita el "$schema" que Huma agrega a toda respuesta; no es parte
// del contrato de datos.
func sinSchema(t *testing.T, raw []byte) string {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(raw, &m))
	delete(m, "$schema")
	out, err := json.Marshal(m)
	require.NoError(t, err)
	return string(out)
}
