// Pruebas HTTP (con fakes) del contrato de visitas 3 (P2 Tarea 8, spec
// §5.2.1, §5.2.2, §5.2.4): los cinco campos de compromiso en la escritura y la
// lectura, los códigos de §5.2.2, GET /visitas/capacidades y
// GET /visitas/by-ids?detalle=1.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"bytes"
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
	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
)

// cuerpoConCompromiso agrega campos al cuerpo base de visitaBodyJSON.
func cuerpoConCompromiso(id, extra string) string {
	base := visitaBodyJSON(id, fixedNow.Add(-time.Hour).Format(time.RFC3339))
	if extra == "" {
		return base
	}
	return strings.TrimSuffix(base, "}") + "," + extra + "}"
}

func postVisita(t *testing.T, h http.Handler, id uuid.UUID, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/visitas", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", id.String())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const cincoCampos = `"promesa_venta_id":13914738,"promesa_fecha":"2026-10-20","promesa_monto_centavos":15000,` +
	`"cita_fecha":"2026-10-18","cita_hora":"16:30"`

// (a) Los cinco campos se aceptan (201), viajan en la respuesta del POST y en
// GET /visitas/{id}. Rojo al revertir: sin ellos en CrearVisitaBody,
// DisallowUnknownFields responde 422 visita_body_json_invalido.
func TestHTTP_ContratoV3_CincoCamposIdaYVuelta(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	h := mountWithUser(visitaUser(), f.svc)
	id := uuid.New()

	rec := postVisita(t, h, id, cuerpoConCompromiso(id.String(), cincoCampos))
	require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())
	var post map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &post))
	assertCincoCampos(t, post)

	code, top, body := getVisitaRaw(t, f.svc, id)
	require.Equal(t, http.StatusOK, code, "body=%s", body)
	var get map[string]any
	require.NoError(t, json.Unmarshal([]byte(body), &get))
	assertCincoCampos(t, get)
	assert.Contains(t, top, "imagen_ids")
	assert.Contains(t, top, "updated_at")
}

func assertCincoCampos(t *testing.T, m map[string]any) {
	t.Helper()
	assert.InDelta(t, 13914738, m["promesa_venta_id"], 0)
	assert.Equal(t, "2026-10-20", m["promesa_fecha"])
	assert.InDelta(t, 15000, m["promesa_monto_centavos"], 0)
	assert.Equal(t, "2026-10-18", m["cita_fecha"])
	assert.Equal(t, "16:30", m["cita_hora"])
}

// Sin compromiso, los cinco campos y updated_at viajan como null explícito
// (el teléfono distingue "servidor viejo" —clave ausente— de "sin bloque").
func TestHTTP_ContratoV3_SinCompromisoLosCamposSonNull(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	id := uuid.New()
	rec := postVisita(t, mountWithUser(visitaUser(), f.svc), id, cuerpoConCompromiso(id.String(), ""))
	require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())

	_, top, body := getVisitaRaw(t, f.svc, id)
	for _, k := range []string{"promesa_venta_id", "promesa_fecha", "promesa_monto_centavos", "cita_fecha", "cita_hora", "updated_at"} {
		raw, ok := top[k]
		require.True(t, ok, "%s debe venir siempre; body=%s", k, body)
		assert.Equal(t, "null", string(raw), k)
	}
}

// updated_at sale en RFC3339Nano UTC cuando la fila lo tiene.
func TestHTTP_ContratoV3_UpdatedAtRFC3339UTC(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	id := uuid.New()
	ua := time.Date(2026, 10, 18, 22, 15, 3, 123400000, time.FixedZone("CDMX", -6*3600))
	f.repo.byID[id] = domain.RehydrateVisita(domain.RehydrateVisitaParams{
		ID: id, Cobrador: "Ramírez García, Jorge", ClienteID: 11486, TipoVisita: "No se encontraba",
		Fecha: fixedNow, UpdatedAt: &ua,
	})
	_, top, body := getVisitaRaw(t, f.svc, id)
	assert.JSONEq(t, `"2026-10-19T04:15:03.1234Z"`, string(top["updated_at"]), "body=%s", body)
}

// (b) El decodificador estricto se conserva: un campo desconocido sigue
// siendo 422 visita_body_json_invalido.
func TestHTTP_ContratoV3_CampoDesconocidoSigueSiendo422(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	id := uuid.New()
	rec := postVisita(t, mountWithUser(visitaUser(), f.svc), id, cuerpoConCompromiso(id.String(), `"promesa_hora":"10:00"`))
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "body: %s", rec.Body.String())
	assert.Contains(t, rec.Body.String(), "code=visita_body_json_invalido")
	assert.Empty(t, f.repo.byID)
}

// (c) Cada regla de §5.2.2 llega como 422 con su código y su mensaje exactos.
func TestHTTP_ContratoV3_CodigosDe522(t *testing.T) {
	t.Parallel()

	cases := []struct {
		nombre, extra, codigo, mensaje string
	}{
		{"fecha de promesa mal formada", `"promesa_fecha":"20-10-2026"`, "visita_promesa_fecha_invalida", "la fecha de la promesa no es válida"},
		{"fecha de promesa inexistente", `"promesa_fecha":"2026-02-30"`, "visita_promesa_fecha_invalida", "la fecha de la promesa no es válida"},
		{"monto sin fecha", `"promesa_monto_centavos":15000`, "visita_promesa_incompleta", "la promesa necesita fecha"},
		{"venta sin fecha", `"promesa_venta_id":13914738`, "visita_promesa_incompleta", "la promesa necesita fecha"},
		{"monto cero", `"promesa_fecha":"2026-10-20","promesa_monto_centavos":0`, "visita_promesa_monto_invalido", "el monto prometido debe ser mayor a cero"},
		{"monto negativo", `"promesa_fecha":"2026-10-20","promesa_monto_centavos":-100`, "visita_promesa_monto_invalido", "el monto prometido debe ser mayor a cero"},
		{"venta cero", `"promesa_fecha":"2026-10-20","promesa_venta_id":0`, "visita_promesa_venta_invalida", "la venta de la promesa no es válida"},
		{"venta que no cabe en INTEGER", `"promesa_fecha":"2026-10-20","promesa_venta_id":2147483648`, "visita_promesa_venta_invalida", "la venta de la promesa no es válida"},
		{"hora de cita sin fecha", `"cita_hora":"16:30"`, "visita_cita_incompleta", "la hora de la cita necesita fecha"},
		{"fecha de cita mal formada", `"cita_fecha":"2026/10/18"`, "visita_cita_invalida", "la fecha u hora de la cita no es válida"},
		{"hora de cita mal formada", `"cita_fecha":"2026-10-18","cita_hora":"4:30pm"`, "visita_cita_invalida", "la fecha u hora de la cita no es válida"},
		{"hora de cita fuera de rango", `"cita_fecha":"2026-10-18","cita_hora":"24:00"`, "visita_cita_invalida", "la fecha u hora de la cita no es válida"},
	}
	for _, tc := range cases {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			f := newMultipartFixture(t)
			id := uuid.New()
			rec := postVisita(t, mountWithUser(visitaUser(), f.svc), id, cuerpoConCompromiso(id.String(), tc.extra))
			require.Equal(t, http.StatusUnprocessableEntity, rec.Code, "body: %s", rec.Body.String())
			var e struct {
				Title  string `json:"title"`
				Detail string `json:"detail"`
				Errors []struct {
					Message string `json:"message"`
				} `json:"errors"`
			}
			require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e))
			assert.Equal(t, tc.mensaje, e.Detail, "mensaje en español, minúsculas, sin punto")
			require.NotEmpty(t, e.Errors)
			assert.Equal(t, "code="+tc.codigo, e.Errors[0].Message)
			assert.Empty(t, f.repo.byID, "nada se escribe")
		})
	}
}

// Una fecha civil pasada o lejana NO se rechaza (spec §5.2.2).
func TestHTTP_ContratoV3_FechaLejanaNoSeRechaza(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	id := uuid.New()
	rec := postVisita(t, mountWithUser(visitaUser(), f.svc), id,
		cuerpoConCompromiso(id.String(), `"promesa_fecha":"2019-01-01","cita_fecha":"2031-12-31"`))
	require.Equal(t, http.StatusCreated, rec.Code, "body: %s", rec.Body.String())
}

// ─── (d) capacidades ──────────────────────────────────────────────────────

func getCapacidades(t *testing.T, cu auth.CurrentUser, svc *app.Service, opts ...visitashttp.MountOption) *httptest.ResponseRecorder {
	t.Helper()
	r := chi.NewRouter()
	r.Use(planter(cu))
	visitashttp.MountRouter(r, svc, opts...)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/visitas/capacidades", nil))
	return rec
}

func TestHTTP_Capacidades_SigueLaBandera(t *testing.T) {
	t.Parallel()

	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: fixedNow})
	for _, tc := range []struct {
		nombre string
		opts   []visitashttp.MountOption
		quiere bool
	}{
		{"sin configuración: apagado", nil, false},
		{"bandera apagada", []visitashttp.MountOption{visitashttp.WithCapacidades(config.Visitas{CompromisosEnabled: false})}, false},
		{"bandera encendida", []visitashttp.MountOption{visitashttp.WithCapacidades(config.Visitas{CompromisosEnabled: true})}, true},
	} {
		rec := getCapacidades(t, visitaUser(), svc, tc.opts...)
		require.Equal(t, http.StatusOK, rec.Code, "%s: %s", tc.nombre, rec.Body.String())
		var got map[string]any
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))
		assert.InDelta(t, 3, got["contrato"], 0, tc.nombre)
		assert.Equal(t, tc.quiere, got["compromisos"], tc.nombre)
	}
}

func TestHTTP_Capacidades_Permisos(t *testing.T) {
	t.Parallel()

	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: fixedNow})
	assert.Equal(t, http.StatusForbidden, getCapacidades(t, noPermUser(), svc).Code)

	r := chi.NewRouter()
	visitashttp.MountRouter(r, svc)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/visitas/capacidades", nil))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

// ─── (e) by-ids con detalle ───────────────────────────────────────────────

func TestHTTP_ByIDs_ConDetalleTraeBloquesEImagenes(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	conFotos, a, b := registrarDosFotosHTTP(t, f)
	conPromesa := uuid.New()
	rec := postVisita(t, mountWithUser(visitaUser(), f.svc), conPromesa, cuerpoConCompromiso(conPromesa.String(), cincoCampos))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())

	req := httptest.NewRequest(http.MethodGet,
		"/visitas/by-ids?detalle=1&ids="+conPromesa.String()+","+uuid.NewString()+","+conFotos.String(), nil)
	rec = httptest.NewRecorder()
	mountWithUser(visitaUser(), f.svc).ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, "body: %s", rec.Body.String())

	var got []map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got), rec.Body.String())
	require.Len(t, got, 2, "el id desconocido no aparece")
	porID := map[string]map[string]any{}
	for _, o := range got {
		porID[o["id"].(string)] = o
		for _, k := range []string{"id", "promesa_venta_id", "promesa_fecha", "promesa_monto_centavos", "cita_fecha", "cita_hora", "imagen_ids"} {
			assert.Contains(t, o, k)
		}
		assert.Len(t, o, 7, "solo las claves del contrato: %v", o)
	}
	assertCincoCampos(t, porID[conPromesa.String()])
	assert.Equal(t, []any{}, porID[conPromesa.String()]["imagen_ids"], "sin fotos es [], no null")

	sinPromesa := porID[conFotos.String()]
	assert.Nil(t, sinPromesa["promesa_fecha"])
	ids := []string{a.String(), b.String()}
	if ids[1] < ids[0] {
		ids[0], ids[1] = ids[1], ids[0]
	}
	assert.Equal(t, []any{ids[0], ids[1]}, sinPromesa["imagen_ids"])
}

// Con detalle los errores de ids son los mismos códigos que sin detalle.
func TestHTTP_ByIDs_ConDetalleValidaLosIDsIgual(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	for _, tc := range []struct{ query, codigo string }{
		{"detalle=1", "ids_required"},
		{"detalle=1&ids=no-es-uuid", "ids_invalid"},
		{"detalle=1&ids=" + strings.Join(nIDs(101), ","), "ids_too_many"},
	} {
		rec := httptest.NewRecorder()
		mountWithUser(visitaUser(), f.svc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/visitas/by-ids?"+tc.query, nil))
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, tc.query)
		assert.Contains(t, rec.Body.String(), "code="+tc.codigo, tc.query)
	}
	rec := httptest.NewRecorder()
	mountWithUser(noPermUser(), f.svc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/visitas/by-ids?detalle=1&ids="+uuid.NewString(), nil))
	assert.Equal(t, http.StatusForbidden, rec.Code)
}

// detalle=0 (o ausente) es el arreglo de ids de siempre.
func TestHTTP_ByIDs_DetalleCeroEsElArregloDeIDs(t *testing.T) {
	t.Parallel()

	f := newMultipartFixture(t)
	id := seedVisita(t, f.svc, f.repo)
	rec := httptest.NewRecorder()
	mountWithUser(visitaUser(), f.svc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/visitas/by-ids?detalle=0&ids="+id.String(), nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `["`+id.String()+`"]`, rec.Body.String())
}

// ─── OpenAPI ──────────────────────────────────────────────────────────────

// La OpenAPI publicada describe el contrato 3: los cinco campos en el cuerpo
// del POST, la operación de capacidades, y en by-ids el parámetro detalle y
// las dos formas de respuesta.
func TestOpenAPI_ContratoV3(t *testing.T) {
	t.Parallel()

	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: fixedNow})
	r := chi.NewRouter()
	api := visitashttp.MountRouter(r, svc)
	spec := api.OpenAPI()

	body := spec.Components.Schemas.Map()["CrearVisitaBody"]
	require.NotNil(t, body)
	for _, k := range []string{"promesa_venta_id", "promesa_fecha", "promesa_monto_centavos", "cita_fecha", "cita_hora"} {
		assert.Contains(t, body.Properties, k)
		assert.NotContains(t, body.Required, k, "%s es opcional", k)
	}

	detalle := spec.Components.Schemas.Map()["VisitaDetalleDTO"]
	require.NotNil(t, detalle)
	for _, k := range []string{"promesa_venta_id", "promesa_fecha", "promesa_monto_centavos", "cita_fecha", "cita_hora", "updated_at", "imagen_ids"} {
		assert.Contains(t, detalle.Properties, k)
	}

	require.NotNil(t, spec.Paths["/visitas/capacidades"])
	require.NotNil(t, spec.Paths["/visitas/capacidades"].Get)

	byIDs := spec.Paths["/visitas/by-ids"].Get
	require.NotNil(t, byIDs)
	var tieneDetalle bool
	for _, p := range byIDs.Parameters {
		if p.Name == "detalle" && p.In == "query" {
			tieneDetalle = true
		}
	}
	assert.True(t, tieneDetalle, "by-ids documenta detalle")
	ok := byIDs.Responses["200"]
	require.NotNil(t, ok)
	s := ok.Content["application/json"].Schema
	require.NotNil(t, s)
	require.Len(t, s.AnyOf, 2, "dos formas: arreglo de ids y arreglo de objetos")
	assert.Equal(t, "array", s.AnyOf[0].Type)
	assert.Equal(t, "string", s.AnyOf[0].Items.Type)
	assert.Equal(t, "array", s.AnyOf[1].Type)
	assert.NotEmpty(t, s.AnyOf[1].Items.Ref)
	assert.NotNil(t, spec.Components.Schemas.Map()["VisitaExistenteDTO"])

	// Serializa sin error (lo que sirve /openapi.json).
	_, err := json.Marshal(spec)
	require.NoError(t, err)
}
