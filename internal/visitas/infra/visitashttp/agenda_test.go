// Pruebas HTTP (con fakes) de la agenda del servidor y la conciliación
// directa (P2 Tarea 11, spec §5.5, E-VIS-069).
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

type httpFakeAgenda struct {
	visitas []outbound.VisitaBajada
	cuentas []domain.CuentaCompromiso
	pagos   []domain.PagoCompromiso
}

func (f *httpFakeAgenda) VisitasDeAgenda(context.Context, int, time.Time) ([]outbound.VisitaBajada, error) {
	return f.visitas, nil
}

func (f *httpFakeAgenda) CuentasDeAgenda(context.Context, int, []int, []int) ([]domain.CuentaCompromiso, error) {
	return f.cuentas, nil
}

func (f *httpFakeAgenda) PagosDeVentas(context.Context, []int, time.Time) ([]domain.PagoCompromiso, error) {
	return f.pagos, nil
}

func cdmxHTTP(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	return loc
}

const (
	idPromesaHTTP = "00000000-0000-4000-8000-0000000000a1"
	idCitaHTTP    = "00000000-0000-4000-8000-0000000000a2"
)

// agendaHTTP: venta 501 con promesa de $150 al 25 de octubre (vigente_futura,
// no_paga); venta 502 con cita el 18 a las 16:30 (vigente_hoy, por_visitar).
func agendaHTTP(t *testing.T) *httpFakeAgenda {
	t.Helper()
	v501, v502 := 501, 502
	fecha, monto := "2026-10-25", int64(15000)
	prom, err := domain.NuevaPromesa(&v501, &fecha, &monto)
	require.NoError(t, err)
	cf, ch := "2026-10-18", "16:30"
	cita, err := domain.NuevaCita(&cf, &ch)
	require.NoError(t, err)
	instante := time.Date(2026, 10, 10, 17, 0, 0, 0, time.UTC)
	fila := func(id string, cliente int, venta *int, p *domain.Promesa, c *domain.Cita, tipo string) outbound.VisitaBajada {
		return outbound.VisitaBajada{
			Visita: domain.RehydrateVisita(domain.RehydrateVisitaParams{
				ID: uuid.MustParse(id), Fecha: instante, TipoVisita: tipo, ZonaClienteID: 7,
				ClienteID: cliente, ImpteDoctoCCID: venta, Promesa: p, Cita: c, UpdatedAt: &instante,
			}),
			IDCrudo: id, UpdatedAt: instante,
		}
	}
	return &httpFakeAgenda{
		visitas: []outbound.VisitaBajada{
			fila(idPromesaHTTP, 10, &v501, prom, nil, "Pidió que regrese otro día"),
			fila(idCitaHTTP, 20, &v502, nil, cita, "Pidió reagendar visita"),
		},
		cuentas: []domain.CuentaCompromiso{{VentaID: 501, ClienteID: 10}, {VentaID: 502, ClienteID: 20}},
	}
}

func servicioAgendaHTTP(t *testing.T, f *httpFakeAgenda) *app.Service {
	t.Helper()
	// 2026-10-19T05:30Z = 18 de octubre, 23:30 en CDMX.
	reloj := &fakeClock{t: time.Date(2026, 10, 19, 5, 30, 0, 0, time.UTC)}
	return app.NewService(newFakeVisitasRepo(), reloj, app.WithBajada(nil, nil, 92, cdmxHTTP(t)), app.WithAgenda(f))
}

func pedir(t *testing.T, h http.Handler, method, ruta, body string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == "" {
		r = httptest.NewRequest(method, ruta, nil)
	} else {
		r = httptest.NewRequest(method, ruta, bytes.NewBufferString(body))
		r.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// TestHTTP_Agenda_Contrato_EVIS069 fija la forma JSON de GET /visitas/agenda:
// las claves exactas, hora y monto null cuando no hay, y la columna sugerida
// derivada en el servidor (el escritorio solo pinta).
func TestHTTP_Agenda_Contrato_EVIS069(t *testing.T) {
	t.Parallel()
	h := mountWithUser(visitaUser(), servicioAgendaHTTP(t, agendaHTTP(t)))
	rec := pedir(t, h, http.MethodGet, "/visitas/agenda?zona_id=7&hoy=2026-10-18", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{
		"zona_id": 7,
		"hoy": "2026-10-18",
		"items": [
			{"venta_id": 501, "visita_id": "`+idPromesaHTTP+`", "tipo": "promesa", "estado": "vigente_futura",
			 "dia": "2026-10-25", "hora": null, "monto_centavos": 15000, "columna": "no_paga"},
			{"venta_id": 502, "visita_id": "`+idCitaHTTP+`", "tipo": "cita", "estado": "vigente_hoy",
			 "dia": "2026-10-18", "hora": "16:30", "monto_centavos": null, "columna": "por_visitar"}
		]
	}`, sinSchema(t, rec.Body.Bytes()))
}

func TestHTTP_Agenda_HoyPorOmisionYListaVacia_EVIS069(t *testing.T) {
	t.Parallel()
	h := mountWithUser(visitaUser(), servicioAgendaHTTP(t, &httpFakeAgenda{}))
	rec := pedir(t, h, http.MethodGet, "/visitas/agenda?zona_id=7", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"zona_id": 7, "hoy": "2026-10-18", "items": []}`, sinSchema(t, rec.Body.Bytes()),
		"hoy = el día del negocio; sin compromisos, items vacío (nunca null)")
}

func TestHTTP_Agenda_Errores_EVIS069(t *testing.T) {
	t.Parallel()
	h := mountWithUser(visitaUser(), servicioAgendaHTTP(t, agendaHTTP(t)))
	for _, c := range []struct{ ruta, codigo string }{
		{"/visitas/agenda?zona_id=7&hoy=2026-02-30", "visitas_agenda_hoy_invalido"},
		{"/visitas/agenda", "visitas_agenda_zona_invalida"},
		{"/visitas/agenda?zona_id=0", "visitas_agenda_zona_invalida"},
	} {
		rec := pedir(t, h, http.MethodGet, c.ruta, "")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, c.ruta)
		assert.Contains(t, rec.Body.String(), "code="+c.codigo, c.ruta)
	}

	sinAgenda := mountWithUser(visitaUser(), app.NewService(newFakeVisitasRepo(), &fakeClock{t: fixedNow}))
	rec := pedir(t, sinAgenda, http.MethodGet, "/visitas/agenda?zona_id=7", "")
	assert.Equal(t, http.StatusInternalServerError, rec.Code, "sin repositorio: error, nunca una lista vacía")
	assert.Contains(t, rec.Body.String(), "code=visitas_agenda_no_configurada")
}

// TestHTTP_Agenda_Permisos_EVIS069: sin desempeno:ver ni cobranza:ver_pagos, 403; sin sesión, 401. La
// zona NO se valida contra el usuario: no hay de dónde (E-VIS-068).
func TestHTTP_Agenda_Permisos_EVIS069(t *testing.T) {
	t.Parallel()
	svc := servicioAgendaHTTP(t, agendaHTTP(t))
	body := `{"zona_id": 7, "hoy": "2026-10-18", "items": []}`
	assert.Equal(t, http.StatusForbidden, pedir(t, mountWithUser(noPermUser(), svc), http.MethodGet, "/visitas/agenda?zona_id=7", "").Code)
	assert.Equal(t, http.StatusForbidden, pedir(t, mountWithUser(noPermUser(), svc), http.MethodPost, visitashttp.RutaConciliacionAgenda, body).Code)

	r := chi.NewRouter()
	visitashttp.MountRouter(r, svc)
	assert.Equal(t, http.StatusUnauthorized, pedir(t, r, http.MethodGet, "/visitas/agenda?zona_id=7", "").Code)
	assert.Equal(t, http.StatusUnauthorized, pedir(t, r, http.MethodPost, visitashttp.RutaConciliacionAgenda, body).Code)
}

// TestHTTP_Agenda_NoLaTapaObtenerVisita_EVIS069: /visitas/agenda no cae en
// GET /visitas/{id} (que respondería 422 por id inválido).
func TestHTTP_Agenda_NoLaTapaObtenerVisita_EVIS069(t *testing.T) {
	t.Parallel()
	h := mountWithUser(visitaUser(), servicioAgendaHTTP(t, &httpFakeAgenda{}))
	rec := pedir(t, h, http.MethodGet, "/visitas/agenda?zona_id=7&hoy=2026-10-18", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"items"`)
}

// TestHTTP_Conciliacion_Contrato_EVIS069 fija la forma de la respuesta: una
// diferencia por venta, null del lado que no la tiene.
func TestHTTP_Conciliacion_Contrato_EVIS069(t *testing.T) {
	t.Parallel()
	h := mountWithUser(visitaUser(), servicioAgendaHTTP(t, agendaHTTP(t)))
	body := `{"zona_id": 7, "hoy": "2026-10-18", "items": [
		{"venta_id": 501, "visita_id": "` + idPromesaHTTP + `", "estado": "vigente_futura"},
		{"venta_id": 503, "visita_id": "00000000-0000-4000-8000-0000000000a3", "estado": "incumplida"}
	]}`
	rec := pedir(t, h, http.MethodPost, visitashttp.RutaConciliacionAgenda, body)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"diferencias": [
		{"venta_id": 502, "telefono": null, "servidor": {"visita_id": "`+idCitaHTTP+`", "estado": "vigente_hoy"}},
		{"venta_id": 503, "telefono": {"visita_id": "00000000-0000-4000-8000-0000000000a3", "estado": "incumplida"}, "servidor": null}
	]}`, sinSchema(t, rec.Body.Bytes()))

	rec = pedir(t, h, http.MethodPost, visitashttp.RutaConciliacionAgenda, `{"zona_id": 7, "hoy": "2026-10-18", "items": [
		{"venta_id": 501, "visita_id": "`+idPromesaHTTP+`", "estado": "vigente_futura"},
		{"venta_id": 502, "visita_id": "`+idCitaHTTP+`", "estado": "vigente_hoy"}]}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"diferencias": []}`, sinSchema(t, rec.Body.Bytes()), "sin diferencias: lista vacía, nunca null")
}

func TestHTTP_Conciliacion_Errores_EVIS069(t *testing.T) {
	t.Parallel()
	h := mountWithUser(visitaUser(), servicioAgendaHTTP(t, agendaHTTP(t)))
	item := `{"venta_id": 501, "visita_id": "` + idPromesaHTTP + `", "estado": "vigente_futura"}`
	for _, c := range []struct{ body, codigo string }{
		{`{"zona_id": 7, "items": [` + item + `]}`, "visitas_conciliacion_hoy_requerido"},
		{`{"zona_id": 7, "hoy": "18/10/2026", "items": [` + item + `]}`, "visitas_agenda_hoy_invalido"},
		{`{"hoy": "2026-10-18", "items": [` + item + `]}`, "visitas_agenda_zona_invalida"},
		{`{"zona_id": 7, "hoy": "2026-10-18", "items": [` + strings.Replace(item, "vigente_futura", "reemplazada", 1) + `]}`, "visitas_conciliacion_estado_invalido"},
		{`{"zona_id": 7, "hoy": "2026-10-18", "items": [` + item + `,` + item + `]}`, "visitas_conciliacion_venta_repetida"},
	} {
		rec := pedir(t, h, http.MethodPost, visitashttp.RutaConciliacionAgenda, c.body)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, c.body)
		assert.Contains(t, rec.Body.String(), "code="+c.codigo, c.body)
	}
}

// TestHTTP_Conciliacion_RespuestaSinDatosPersonales_EVIS069: la respuesta lleva
// venta, visita y estado; nada del cliente ni el texto de la visita.
func TestHTTP_Conciliacion_RespuestaSinDatosPersonales_EVIS069(t *testing.T) {
	t.Parallel()
	h := mountWithUser(visitaUser(), servicioAgendaHTTP(t, agendaHTTP(t)))
	rec := pedir(t, h, http.MethodPost, visitashttp.RutaConciliacionAgenda, `{"zona_id": 7, "hoy": "2026-10-18", "items": []}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var got map[string][]map[string]any
	require.NoError(t, json.Unmarshal([]byte(sinSchema(t, rec.Body.Bytes())), &got))
	require.Len(t, got["diferencias"], 2, "control positivo: hay diferencias que revisar")
	for _, d := range got["diferencias"] {
		assert.ElementsMatch(t, []string{"venta_id", "telefono", "servidor"}, llavesDe(d))
		srv, ok := d["servidor"].(map[string]any)
		require.True(t, ok)
		assert.ElementsMatch(t, []string{"visita_id", "estado"}, llavesDe(srv))
	}
}

// sinSchema quita el "$schema" que Huma agrega a toda respuesta.
func sinSchema(t *testing.T, body []byte) string {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(body, &m))
	delete(m, "$schema")
	b, err := json.Marshal(m)
	require.NoError(t, err)
	return string(b)
}

func llavesDe(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}

// usuarioCon arma un principal con exactamente esos permisos.
func usuarioCon(perms ...auth.Permission) auth.CurrentUser {
	cu := noPermUser()
	for _, p := range perms {
		cu.Permisos = append(cu.Permisos, string(p))
	}
	return cu
}

// La agenda y la conciliación solo leen: las abre desempeno:ver (escritorio,
// tablero de desempeño) O cobranza:ver_pagos (teléfono). Decisión del
// coordinador, 2026-10-19. Ninguna otra ruta de visitas cambia.
func TestHTTP_Agenda_PermisoDesempenoVer_EVIS069(t *testing.T) {
	t.Parallel()
	h := mountWithUser(usuarioCon(auth.PermDesempenoVer), servicioAgendaHTTP(t, agendaHTTP(t)))
	assert.Equal(t, http.StatusOK, pedir(t, h, http.MethodGet, "/visitas/agenda?zona_id=7&hoy=2026-10-18", "").Code)
	assert.Equal(t, http.StatusOK, pedir(t, h, http.MethodPost, visitashttp.RutaConciliacionAgenda, `{"zona_id": 7, "hoy": "2026-10-18", "items": []}`).Code)
}

func TestHTTP_Agenda_PermisoCobranzaVerPagos_EVIS069(t *testing.T) {
	t.Parallel()
	h := mountWithUser(usuarioCon(auth.PermCobranzaVerPagos), servicioAgendaHTTP(t, agendaHTTP(t)))
	assert.Equal(t, http.StatusOK, pedir(t, h, http.MethodGet, "/visitas/agenda?zona_id=7&hoy=2026-10-18", "").Code)
	assert.Equal(t, http.StatusOK, pedir(t, h, http.MethodPost, visitashttp.RutaConciliacionAgenda, `{"zona_id": 7, "hoy": "2026-10-18", "items": []}`).Code)
}

// TestHTTP_Agenda_SinNingunoDeLosDosEs403_EVIS069: con otro permiso cualquiera
// (control: el principal sí tiene permisos) sigue siendo 403.
func TestHTTP_Agenda_SinNingunoDeLosDosEs403_EVIS069(t *testing.T) {
	t.Parallel()
	cu := usuarioCon(auth.Permission("ventas:ver"))
	require.NotEmpty(t, cu.Permisos)
	h := mountWithUser(cu, servicioAgendaHTTP(t, agendaHTTP(t)))
	rec := pedir(t, h, http.MethodGet, "/visitas/agenda?zona_id=7&hoy=2026-10-18", "")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	rec = pedir(t, h, http.MethodPost, visitashttp.RutaConciliacionAgenda, `{"zona_id": 7, "hoy": "2026-10-18", "items": []}`)
	assert.Equal(t, http.StatusForbidden, rec.Code)
}
