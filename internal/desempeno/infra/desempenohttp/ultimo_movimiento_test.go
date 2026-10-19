package desempenohttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

// Claves del lote de último movimiento (contrato §8, "`ultimo_movimiento`:
// tablero, ficha y lote", 2026-10-18), copiadas A MANO del documento y NO de
// los DTOs (E-INF-023).
var (
	clavesLoteMovimiento    = []string{"generado_at", "usuarios"}
	clavesUsuarioMovimiento = []string{"uid", "ultimo_movimiento"}
	clavesMovimiento        = []string{"id", "tipo", "hora"}
)

const rutaLote = "/desempeno/ultimo-movimiento"

// servicioConLejanos agrega a "lejana" (semana vencida, su último movimiento
// es una visita de hace 30 días) y a "callado" (configurado, nada en 92 días).
func servicioConLejanos(t *testing.T, zonas map[int]bool) *desempenoapp.Service {
	t.Helper()
	viejo := ahora.Add(-40 * 24 * time.Hour)
	us := append(usuariosEscenario(),
		domain.UsuarioCobranza{
			UID: "lejana", Nombre: "Graciela Núñez Ibarra", Email: "graciela.nunez@muebleriamsp.mx",
			CobradorID: 11507, ZonaID: 21566, ZonaNombre: "RUTA 24", InicioSemana: &viejo,
		},
		domain.UsuarioCobranza{
			UID: "callado", Nombre: "Rubén Castillo Mora", Email: "ruben.castillo@muebleriamsp.mx",
			CobradorID: 11508, ZonaID: 21567, ZonaNombre: "RUTA 25", InicioSemana: &viejo,
		},
	)
	acts := append(actividadesEscenario(), domain.Actividad{
		ID: "visita:5b1e0c2a-0000-4000-8000-000000000003", Tipo: domain.TipoVisita,
		Hora: ahora.Add(-30 * 24 * time.Hour), ClienteID: 1545001, ClienteNombre: "MARGARITA SOLÍS CRUZ",
		RegistradoPor: domain.RegistradoPor{CobradorID: 11507, Nombre: "GRACIELA", Origen: domain.OrigenApp},
		Visita:        &domain.DatosVisita{VisitaID: "5b1e0c2a-0000-4000-8000-000000000003", TipoVisita: "No se encontraba"},
	})
	loc, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	return desempenoapp.NewService(fakeUsuarios{us: us}, fakeActividades{acts}, fakeCuentas{cuentasEscenario()}, reloj{ahora}, loc,
		desempenoapp.ConZonasExcluidas(zonasExcluidasFake(zonas)))
}

func cuerpoDe(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
	return m
}

// E-INF-023: forma del lote y golden. El orden es el de uids sin duplicados;
// sinzona (no configurado) y nadie (no existe) no aparecen; callado sale con
// null (nada en 92 días) y lejana con su visita de hace 30 días.
func TestContratoV22_UltimoMovimientoLote_E_INF_023(t *testing.T) {
	t.Parallel()
	rec := pedir(t, servicioConLejanos(t, nil), rutaLote+"?contrato=2.2&uids=lejana,abc123,sinzona,nadie,abc123,callado")
	m := cuerpoDe(t, rec)
	fixture(t, "ultimo_movimiento_v22", rec.Body.Bytes())
	claves(t, m, clavesLoteMovimiento, "lote")
	assert.Equal(t, "2026-10-14T22:40:00Z", m["generado_at"])
	us, ok := m["usuarios"].([]any)
	require.True(t, ok)
	var uids []string
	for i, u := range us {
		f := claves(t, u, clavesUsuarioMovimiento, "lote.usuarios["+strconv.Itoa(i)+"]")
		uids = append(uids, f["uid"].(string))
		if f["ultimo_movimiento"] != nil {
			claves(t, f["ultimo_movimiento"], clavesMovimiento, "lote.usuarios[].ultimo_movimiento")
		}
	}
	assert.Equal(t, []string{"lejana", "abc123", "callado"}, uids)
	assert.Equal(t, map[string]any{"id": "visita:5b1e0c2a-0000-4000-8000-000000000003", "tipo": "visita", "hora": "2026-09-14T22:40:00Z"},
		us[0].(map[string]any)["ultimo_movimiento"])
	assert.Equal(t, "pago:15082369", us[1].(map[string]any)["ultimo_movimiento"].(map[string]any)["id"])
	assert.Nil(t, us[2].(map[string]any)["ultimo_movimiento"], "null = sin movimiento en 92 días")
}

// E-INF-023 (contrato §8): el mismo usuario con su último movimiento hace 30
// días sale con null en el tablero (sólo 7 días) y con fecha en la ficha y en
// el lote (92 días), con el mismo valor en las dos.
func TestContratoV22_TableroSieteDiasFichaYLote92_E_INF_023(t *testing.T) {
	t.Parallel()
	svc := servicioConLejanos(t, nil)
	for _, periodo := range []string{"hoy", "semana"} {
		tb := cuerpoDe(t, pedir(t, svc, "/desempeno/usuarios?contrato=2.2&periodo="+periodo))
		assert.Nil(t, usuarioPorUID(t, tb, "lejana")["ultimo_movimiento"], "tablero %s: null = nada en 7 días", periodo)
		assert.NotNil(t, usuarioPorUID(t, tb, "abc123")["ultimo_movimiento"], "control positivo, tablero "+periodo)
	}
	ficha := cuerpoDe(t, pedir(t, svc, "/desempeno/usuarios/lejana?contrato=2.2"))
	enFicha := ficha["usuario"].(map[string]any)["ultimo_movimiento"]
	require.NotNil(t, enFicha, "la ficha llega a 92 días")
	lote := cuerpoDe(t, pedir(t, svc, rutaLote+"?contrato=2.2&uids=lejana"))
	enLote := lote["usuarios"].([]any)[0].(map[string]any)["ultimo_movimiento"]
	assert.Equal(t, enFicha, enLote, "ficha y lote dicen lo mismo")
}

// E-INF-023: contrato=2.2 obligatorio (422 query.contrato).
func TestContratoV22_UltimoMovimientoSinContratoEs422_E_INF_023(t *testing.T) {
	t.Parallel()
	for _, q := range []string{"?uids=abc123", "?contrato=2.1&uids=abc123", "?contrato=9&uids=abc123"} {
		rec := pedir(t, servicio(t), rutaLote+q)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, q)
		assert.Contains(t, rec.Body.String(), "query.contrato", q)
		assert.Contains(t, rec.Body.String(), "desempeno_parametro_invalido", q)
	}
	rec := pedir(t, servicio(t), rutaLote+"?contrato=2.2&uids=abc123")
	assert.Equal(t, http.StatusOK, rec.Code, "control positivo: %s", rec.Body.String())
}

// E-INF-023: uids obligatorio, de 1 a 100 distintos (422 query.uids).
func TestContratoV22_UltimoMovimientoUIDsEs422_E_INF_023(t *testing.T) {
	t.Parallel()
	lista := func(n int) string {
		us := make([]string, n)
		for i := range us {
			us[i] = "u" + strconv.Itoa(i)
		}
		return strings.Join(us, ",")
	}
	for _, q := range []string{"?contrato=2.2", "?contrato=2.2&uids=", "?contrato=2.2&uids=,,", "?contrato=2.2&uids=" + lista(101)} {
		rec := pedir(t, servicio(t), rutaLote+q)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, "%.60s", q)
		assert.Contains(t, rec.Body.String(), "query.uids", "%.60s", q)
		assert.Contains(t, rec.Body.String(), "desempeno_parametro_invalido", "%.60s", q)
	}
	rec := pedir(t, servicio(t), rutaLote+"?contrato=2.2&uids="+lista(100))
	assert.Equal(t, http.StatusOK, rec.Code, "control positivo: 100 sí")
}

// E-INF-023 (D20): un uid de zona excluida no aparece en el lote y no es error.
func TestContratoV22_UltimoMovimientoZonaExcluidaAusente_E_INF_023(t *testing.T) {
	t.Parallel()
	q := rutaLote + "?contrato=2.2&uids=abc123,lejana"
	sin := cuerpoDe(t, pedir(t, servicioConLejanos(t, map[int]bool{21563: true}), q))
	require.Len(t, sin["usuarios"], 1)
	assert.Equal(t, "lejana", sin["usuarios"].([]any)[0].(map[string]any)["uid"])
	con := cuerpoDe(t, pedir(t, servicioConLejanos(t, nil), q))
	assert.Len(t, con["usuarios"], 2, "control positivo: sin exclusión abc123 sí sale")
}

// El lote está declarado en OpenAPI con su operationId y su cuerpo.
func TestContratoV22_OpenAPIDeclaraElLote_E_INF_023(t *testing.T) {
	t.Parallel()
	cu := usuarioCon(auth.PermDesempenoVer)
	rec := httptest.NewRecorder()
	router(t, &cu).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
	op, ok := m["paths"].(map[string]any)[rutaLote].(map[string]any)["get"].(map[string]any)
	require.True(t, ok, "la ruta del lote no está en OpenAPI")
	assert.Equal(t, "desempeno-ultimo-movimiento", op["operationId"])
	schema := op["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
	assert.Equal(t, "#/components/schemas/UltimosMovimientosDTO", schema["$ref"])
	var params []string
	for _, p := range op["parameters"].([]any) {
		params = append(params, p.(map[string]any)["name"].(string))
	}
	assert.ElementsMatch(t, []string{"contrato", "uids"}, params)
}
