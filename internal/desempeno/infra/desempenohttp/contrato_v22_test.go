package desempenohttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

// Claves del contrato v2.2 (docs/superpowers/specs/2026-10-14-desempeno-contratos.md §8),
// copiadas A MANO del documento y NO de los DTOs (E-INF-018).
var (
	clavesTableroV22 = []string{"generado_at", "hoy", "periodo", "pausa_min", "eje", "usuarios"}
	clavesUsuarioV22 = []string{
		"uid", "nombre", "email", "zona_id", "zona_nombre", "configurado", "motivo_no_configurado", "inicio_semana",
		"ventas_universo", "estado_ahora", "estado_desde", "ultima", "primera_actividad", "ultima_actividad",
		"minutos_activos", "pausas", "pagos", "pagos_por_forma", "condonaciones", "no_aplicados", "visitas",
		"cobertura", "cobertura_por_columna", "cobro", "lineas",
		"semana_vencida", "ultimo_movimiento", "promedio_diario",
	}
	clavesColumnas = []string{"por_visitar", "no_paga", "pagados", "sin_nada"}
	clavesEje      = []string{"desde_hora", "hasta_hora"}
	clavesPromedio = []string{"dias", "minutos_activos", "pagos_importe", "visitas"}
)

func TestContratoV22_Tablero_E_INF_018(t *testing.T) {
	t.Parallel()
	m := get(t, "/desempeno/usuarios?periodo=semana&contrato=2.2")
	claves(t, m, clavesTableroV22, "tablero v2.2")
	claves(t, m["eje"], clavesEje, "eje")
	require.Len(t, m["usuarios"], 4)
	for _, v := range m["usuarios"].([]any) {
		u := claves(t, v, clavesUsuarioV22, "usuario v2.2")
		claves(t, u["cobertura_por_columna"], clavesColumnas, "cobertura_por_columna")
	}
	u := usuarioPorUID(t, m, "abc123")
	require.NotNil(t, u["promedio_diario"], "el usuario configurado trae promedio en semana")
	p := claves(t, u["promedio_diario"], clavesPromedio, "promedio_diario")
	_, esNumero := p["visitas"].(float64)
	assert.True(t, esNumero, "visitas del promedio es número JSON")
	_, esTexto := p["pagos_importe"].(string)
	assert.True(t, esTexto, "pagos_importe es dinero en string")
	um := claves(t, u["ultimo_movimiento"], []string{"hora", "id", "tipo"}, "ultimo_movimiento (E-INF-020)")
	assert.Equal(t, "pago", um["tipo"])
	assert.Equal(t, false, u["semana_vencida"])
	fixture(t, "tablero_semana_v22", getCrudo(t, "/desempeno/usuarios?periodo=semana&contrato=2.2"))
}

func TestContratoV22_PromedioNuloEnHoy(t *testing.T) {
	t.Parallel()
	m := get(t, "/desempeno/usuarios?periodo=hoy&contrato=2.2")
	assert.Nil(t, usuarioPorUID(t, m, "abc123")["promedio_diario"])
}

// v2.1 congelado: la misma petición sin contrato no trae ni una clave nueva.
func TestContratoV22_SinParametroNoTraeClavesNuevas(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/desempeno/usuarios?periodo=semana", "/desempeno/usuarios?periodo=semana&contrato=2.1"} {
		m := get(t, path)
		claves(t, m, clavesTablero, "tablero v2.1 "+path)
		claves(t, primero(t, m["usuarios"], "usuarios"), clavesUsuario, "usuario v2.1 "+path)
	}
}

func TestContratoV22_ContratoDesconocidoEs422(t *testing.T) {
	t.Parallel()
	cu := usuarioCon(auth.PermDesempenoVer)
	rec := httptest.NewRecorder()
	router(t, &cu).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/desempeno/usuarios?contrato=3", nil))
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "query.contrato")
	assert.Contains(t, rec.Body.String(), "desempeno_parametro_invalido")
}

// El 200 del tablero declara en OpenAPI las dos formas posibles (Body any no
// las deriva solo): v2.1 y v2.2 por $ref.
func TestContratoV22_OpenAPIDeclaraLasDosFormasDelTablero(t *testing.T) {
	t.Parallel()
	cu := usuarioCon(auth.PermDesempenoVer)
	rec := httptest.NewRecorder()
	router(t, &cu).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
	op := m["paths"].(map[string]any)["/desempeno/usuarios"].(map[string]any)["get"].(map[string]any)
	ok200 := op["responses"].(map[string]any)["200"].(map[string]any)
	schema := ok200["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
	refs := []string{}
	for _, o := range schema["oneOf"].([]any) {
		refs = append(refs, o.(map[string]any)["$ref"].(string))
	}
	assert.ElementsMatch(t, []string{"#/components/schemas/TableroDTO", "#/components/schemas/TableroV22DTO"}, refs)
}

// D20: la ficha de un usuario de zona excluida es 409 desempeno_zona_excluida
// con code= en el detalle, en v2.1 y v2.2; y el tablero no lo lista.
func TestContratoV22_ZonaExcluida409(t *testing.T) {
	t.Parallel()
	svc := nuevoServicioConZonas(t, map[int]bool{21563: true})
	cu := usuarioCon(auth.PermDesempenoVer)
	h := routerCon(&cu, svc)
	for _, q := range []string{"", "?contrato=2.2"} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/desempeno/usuarios/abc123/jornada"+q, nil))
		assert.Equal(t, http.StatusConflict, rec.Code, q)
		assert.Contains(t, rec.Body.String(), "code=desempeno_zona_excluida", q)

		rec = httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/desempeno/usuarios"+q, nil))
		require.Equal(t, http.StatusOK, rec.Code, q)
		assert.NotContains(t, rec.Body.String(), `"abc123"`, q)
	}
}

// Claves de la ficha v2.2 (contrato §8), copiadas A MANO del documento y NO de
// los DTOs (E-INF-018, E-INF-020).
var (
	clavesUsuarioFicha = []string{"generado_at", "hoy", "periodo", "pausa_min", "eje", "usuario", "inicio_semana_dia", "dias_navegables"}
	clavesJornadaV22   = []string{"uid", "fecha", "hoy", "pausa_min", "generado_at", "eje", "horario", "actividades", "linea", "senales", "resumen"}
	clavesHorario      = []string{"desde_hora", "hasta_hora"}
	clavesCuentasV22   = clavesCuentas
	clavesConteosV22   = []string{"por_visitar", "no_paga", "pagados", "sin_nada", "total"}
	clavesCuentaV22    = []string{"venta_id", "docto_pv_id", "folio", "cliente_id", "cliente_nombre", "producto", "estado", "trato", "etiqueta", "detalle", "columna", "con_algo", "determinado_por", "ultima_actividad", "saldo", "parcialidad", "abono_semana", "num_atrasos", "nueva"}
)

// pedir hace GET con desempeno:ver sobre el servicio dado.
func pedir(t *testing.T, svc *desempenoapp.Service, path string) *httptest.ResponseRecorder {
	t.Helper()
	cu := usuarioCon(auth.PermDesempenoVer)
	rec := httptest.NewRecorder()
	routerCon(&cu, svc).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	return rec
}

func TestContratoV22_FichaUsuario_E_INF_018(t *testing.T) {
	t.Parallel()
	cuerpo := getCrudo(t, "/desempeno/usuarios/abc123?contrato=2.2")
	fixture(t, "usuario_v22", cuerpo)
	var m map[string]any
	require.NoError(t, json.Unmarshal(cuerpo, &m))
	claves(t, m, clavesUsuarioFicha, "ficha v2.2")
	claves(t, m["eje"], clavesEje, "eje")
	u := claves(t, m["usuario"], clavesUsuarioV22, "ficha.usuario")
	claves(t, u["cobertura_por_columna"], clavesColumnas, "ficha.usuario.cobertura_por_columna")
	revisarLinea(t, primero(t, u["lineas"], "lineas"), "ficha.usuario.lineas[0]")
	assert.Equal(t, "2026-10-14", m["hoy"])
	assert.Equal(t, "hoy", m["periodo"])
	assert.Equal(t, "2026-10-09", m["inicio_semana_dia"])
	assert.Equal(t, []any{"2026-10-09", "2026-10-10", "2026-10-11", "2026-10-12", "2026-10-13", "2026-10-14"}, m["dias_navegables"])

	// La fila es la del tablero v2.2 salvo por_hora, que va al eje de la respuesta.
	tb := get(t, "/desempeno/usuarios?contrato=2.2")
	fila := usuarioPorUID(t, tb, "abc123")
	for _, k := range []string{"semana_vencida", "ultimo_movimiento", "cobertura_por_columna", "cobro", "pagos", "promedio_diario"} {
		assert.Equal(t, fila[k], u[k], k)
	}
}

func TestContratoV22_FichaUsuarioSinContratoEs422(t *testing.T) {
	t.Parallel()
	for _, q := range []string{"", "?contrato=2.1", "?contrato=9"} {
		rec := pedir(t, servicio(t), "/desempeno/usuarios/abc123"+q)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, q)
		assert.Contains(t, rec.Body.String(), "query.contrato", q)
		assert.Contains(t, rec.Body.String(), "desempeno_parametro_invalido", q)
	}
	rec := pedir(t, servicio(t), "/desempeno/usuarios/nadie?contrato=2.2")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), "code=desempeno_usuario_not_found")
}

func TestContratoV22_Jornada(t *testing.T) {
	t.Parallel()
	cuerpo := getCrudo(t, "/desempeno/usuarios/abc123/jornada?fecha=2026-10-14&desde_hora=08:00&hasta_hora=18:00&contrato=2.2")
	fixture(t, "jornada_v22", cuerpo)
	var m map[string]any
	require.NoError(t, json.Unmarshal(cuerpo, &m))
	claves(t, m, clavesJornadaV22, "jornada v2.2")
	claves(t, m["eje"], clavesEje, "jornada.eje")
	h := claves(t, m["horario"], clavesHorario, "jornada.horario")
	assert.Equal(t, "08:00", h["desde_hora"])
	assert.Equal(t, "18:00", h["hasta_hora"])
	r := claves(t, m["resumen"], clavesResumen, "jornada.resumen")
	claves(t, r["condonaciones"], []string{"n", "importe"}, "resumen.condonaciones es {n, importe}")
	revisarLinea(t, m["linea"], "jornada.linea")
	eje := m["eje"].(map[string]any)
	n := int(eje["hasta_hora"].(float64) - eje["desde_hora"].(float64))
	assert.Len(t, m["linea"].(map[string]any)["por_hora"], n, "por_hora cubre el eje")
	assert.Equal(t, "2026-10-14", m["hoy"])

	sin := get(t, "/desempeno/usuarios/abc123/jornada?contrato=2.2")
	assert.Nil(t, sin["horario"], "sin horario en la consulta: null explícito")
	assert.Contains(t, sin, "horario")
}

func TestContratoV22_Cuentas(t *testing.T) {
	t.Parallel()
	cuerpo := getCrudo(t, "/desempeno/usuarios/abc123/cuentas?contrato=2.2")
	fixture(t, "cuentas_v22", cuerpo)
	var m map[string]any
	require.NoError(t, json.Unmarshal(cuerpo, &m))
	claves(t, m, clavesCuentasV22, "cuentas v2.2")
	k := claves(t, m["conteos"], clavesConteosV22, "conteos v2.2")
	c := claves(t, primero(t, m["cuentas"], "cuentas"), clavesCuentaV22, "cuentas[0] v2.2")
	assert.Equal(t, "pagados", c["columna"])
	assert.InDelta(t, k["total"], k["por_visitar"].(float64)+k["no_paga"].(float64)+k["pagados"].(float64), 0)

	filtrada := get(t, "/desempeno/usuarios/abc123/cuentas?contrato=2.2&columna=por_visitar")
	assert.Empty(t, filtrada["cuentas"])
	sinNada := get(t, "/desempeno/usuarios/abc123/cuentas?contrato=2.2&columna=sin_nada")
	assert.Empty(t, sinNada["cuentas"])
}

func TestContratoV22_CuentasRechazaSegmentoYColumnaDesconocida(t *testing.T) {
	t.Parallel()
	casos := map[string]string{
		"/desempeno/usuarios/abc123/cuentas?contrato=2.2&segmento=volver": "query.segmento",
		"/desempeno/usuarios/abc123/cuentas?contrato=2.2&columna=volver":  "query.columna",
		"/desempeno/usuarios/abc123/cuentas?contrato=7":                   "query.contrato",
		"/desempeno/usuarios/abc123/jornada?contrato=7":                   "query.contrato",
		"/desempeno/usuarios/abc123/actividad?contrato=7":                 "query.contrato",
	}
	for path, loc := range casos {
		rec := pedir(t, servicio(t), path)
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, path)
		assert.Contains(t, rec.Body.String(), loc, path)
	}
}

// D20: 409 desempeno_zona_excluida en los cuatro endpoints por usuario.
func TestContratoV22_ZonaExcluida409EnLosCuatroEndpoints(t *testing.T) {
	t.Parallel()
	svc := nuevoServicioConZonas(t, map[int]bool{21563: true})
	for _, path := range []string{
		"/desempeno/usuarios/abc123?contrato=2.2",
		"/desempeno/usuarios/abc123/jornada?contrato=2.2",
		"/desempeno/usuarios/abc123/actividad?contrato=2.2",
		"/desempeno/usuarios/abc123/cuentas?contrato=2.2",
		"/desempeno/usuarios/abc123/jornada",
		"/desempeno/usuarios/abc123/actividad",
		"/desempeno/usuarios/abc123/cuentas",
	} {
		rec := pedir(t, svc, path)
		assert.Equal(t, http.StatusConflict, rec.Code, path)
		assert.Contains(t, rec.Body.String(), "code=desempeno_zona_excluida", path)
		assert.Contains(t, rec.Body.String(), "la zona del usuario está excluida de desempeño", path)
	}
}

// servicioConVencido agrega "vencido": zona 21563 con inicio de hace 20 días.
func servicioConVencido(t *testing.T) *desempenoapp.Service {
	t.Helper()
	viejo := ahora.Add(-20 * 24 * time.Hour)
	us := append(usuariosEscenario(), domain.UsuarioCobranza{
		UID: "vencido", Nombre: "Martín Salazar Ortiz", Email: "martin.salazar@muebleriamsp.mx",
		CobradorID: 11506, ZonaID: 21563, ZonaNombre: "RUTA 21", InicioSemana: &viejo,
	})
	return nuevoServicio(t, fakeUsuarios{us: us})
}

// DA-2: cuentas v2.2 de semana vencida → 409 desempeno_semana_vencida; v2.1,
// jornada y actividad no lo emiten (E-INF-020). El cuerpo real del 409 queda en
// testdata/cuentas_v22_semana_vencida_409.json para la prueba de punta a punta.
func TestContratoV22_CuentasSemanaVencida409_E_INF_020(t *testing.T) {
	t.Parallel()
	svc := servicioConVencido(t)
	rec := pedir(t, svc, "/desempeno/usuarios/vencido/cuentas?contrato=2.2")
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
	assert.Contains(t, rec.Body.String(), "code=desempeno_semana_vencida")
	assert.Equal(t, "el inicio de semana del usuario tiene más de 14 días", m["detail"])
	fixture(t, "cuentas_v22_semana_vencida_409", rec.Body.Bytes())

	for _, path := range []string{
		"/desempeno/usuarios/vencido/cuentas",
		"/desempeno/usuarios/vencido/jornada?contrato=2.2",
		"/desempeno/usuarios/vencido/actividad?contrato=2.2",
		"/desempeno/usuarios/vencido?contrato=2.2",
	} {
		r := pedir(t, svc, path)
		assert.Equal(t, http.StatusOK, r.Code, "%s: %s", path, r.Body.String())
		assert.NotContains(t, r.Body.String(), "desempeno_semana_vencida", path)
	}
	f := pedir(t, svc, "/desempeno/usuarios/vencido?contrato=2.2")
	var ficha map[string]any
	require.NoError(t, json.Unmarshal(f.Body.Bytes(), &ficha))
	assert.Equal(t, true, ficha["usuario"].(map[string]any)["semana_vencida"])
	assert.Equal(t, []any{}, ficha["dias_navegables"], "decisión del dueño 2026-10-19")
}

// Decisión del dueño 2026-10-19 (E-INF-020): la ficha de un vencido no trae
// días navegables — `[]`, nunca null — y el golden lo fija para el escritorio.
func TestContratoV22_FichaSemanaVencidaSinDiasNavegables_E_INF_020(t *testing.T) {
	t.Parallel()
	rec := pedir(t, servicioConVencido(t), "/desempeno/usuarios/vencido?contrato=2.2")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"dias_navegables":[]`)
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
	claves(t, m, clavesUsuarioFicha, "ficha v2.2 vencida")
	assert.Equal(t, true, m["usuario"].(map[string]any)["semana_vencida"])
	assert.Equal(t, []any{}, m["dias_navegables"])
	assert.NotNil(t, m["inicio_semana_dia"], "el inicio sigue saliendo: el aviso lo usa")
	fixture(t, "usuario_v22_semana_vencida", rec.Body.Bytes())
	verificarTS(t, goldenJSON(t, "usuario_v22_semana_vencida"), tsFichaUsuarioDTO, "usuario_v22_semana_vencida", tsVisto{})
}

// El 200 de jornada y cuentas declara en OpenAPI las dos formas (Body any).
func TestContratoV22_OpenAPIDeclaraLasDosFormasDeLaFicha(t *testing.T) {
	t.Parallel()
	cu := usuarioCon(auth.PermDesempenoVer)
	rec := httptest.NewRecorder()
	router(t, &cu).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
	paths := m["paths"].(map[string]any)
	casos := map[string][]string{
		"/desempeno/usuarios/{uid}/jornada": {"#/components/schemas/JornadaDTO", "#/components/schemas/JornadaV22DTO"},
		"/desempeno/usuarios/{uid}/cuentas": {"#/components/schemas/CuentasDTO", "#/components/schemas/CuentasV22DTO"},
	}
	for p, want := range casos {
		op := paths[p].(map[string]any)["get"].(map[string]any)
		schema := op["responses"].(map[string]any)["200"].(map[string]any)["content"].(map[string]any)["application/json"].(map[string]any)["schema"].(map[string]any)
		refs := []string{}
		for _, o := range schema["oneOf"].([]any) {
			refs = append(refs, o.(map[string]any)["$ref"].(string))
		}
		assert.ElementsMatch(t, want, refs, p)
	}
	usr := paths["/desempeno/usuarios/{uid}"].(map[string]any)["get"].(map[string]any)
	assert.Equal(t, "desempeno-usuario", usr["operationId"])
}

// ─── Contrato del escritorio ─────────────────────────────────────────────────
//
// Transcripción A MANO de los tipos del escritorio que consume v2.2
// (sistema-cobro-web, src/modules/desempeno/infrastructure/http/dtos.ts, rama
// feat/desempeno-pulido-2 @ c27d795), leída el 2026-10-18. Su mapeador
// (mappers/dtoADominio.ts) rechaza un campo faltante o de otro tipo, así que
// cada golden v2.2 tiene que traer EXACTAMENTE estas claves con estos tipos
// (string, number, boolean, null). Si esta prueba se pone roja, el API y el
// escritorio ya no hablan el mismo contrato (E-INF-018).

type campoTS struct {
	tipo string // "string" | "number" | "boolean" | "object" | "array"
	nulo bool
	obj  map[string]campoTS
	elem *campoTS
}

var (
	tsTexto    = campoTS{tipo: "string"}
	tsNumero   = campoTS{tipo: "number"}
	tsBooleano = campoTS{tipo: "boolean"}
)

func tsNulo(c campoTS) campoTS               { c.nulo = true; return c }
func tsObj(m map[string]campoTS) campoTS     { return campoTS{tipo: "object", obj: m} }
func tsLista(e campoTS) campoTS              { return campoTS{tipo: "array", elem: &e} }
func tsTextoNulo() campoTS                   { return tsNulo(tsTexto) }
func tsNumeroNulo() campoTS                  { return tsNulo(tsNumero) }
func tsObjNulo(m map[string]campoTS) campoTS { return tsNulo(tsObj(m)) }

var (
	tsConteo          = tsObj(map[string]campoTS{"n": tsNumero, "importe": tsTexto})
	tsResumenPausas   = tsObj(map[string]campoTS{"n": tsNumero, "minutos": tsNumero, "en_curso": tsBooleano})
	tsEje             = tsObj(map[string]campoTS{"desde_hora": tsNumero, "hasta_hora": tsNumero})
	tsRegistradoPor   = tsObj(map[string]campoTS{"usuario_uid": tsTextoNulo(), "cobrador_id": tsNumeroNulo(), "nombre": tsTexto, "origen": tsTexto})
	tsPagoActividad   = map[string]campoTS{"importe": tsTexto, "forma_cobro": tsTexto, "forma_cobro_id": tsNumero, "aplicado": tsBooleano, "rechazado": tsBooleano, "docto_cc_id": tsNumeroNulo(), "pago_recibido_id": tsTextoNulo()}
	tsVisitaActividad = map[string]campoTS{"visita_id": tsTexto, "tipo_visita": tsTexto, "nota": tsTextoNulo(), "estado": tsTexto, "trato": tsTexto, "etiqueta": tsTexto}
	tsActividad       = tsObj(map[string]campoTS{
		"id": tsTexto, "tipo": tsTexto, "hora": tsTexto, "recibido_at": tsTextoNulo(), "cliente_id": tsNumero,
		"cliente_nombre": tsTexto, "venta_id": tsNumeroNulo(), "folio": tsTextoNulo(), "registrado_por": tsRegistradoPor,
		"lat": tsNumeroNulo(), "lng": tsNumeroNulo(), "con_gps": tsBooleano, "num_fotos": tsNumero,
		"docto_pv_id": tsNumeroNulo(), "captura_tardia": tsBooleano,
		"pago": tsObjNulo(tsPagoActividad), "visita": tsObjNulo(tsVisitaActividad),
	})
	tsPausa = tsObj(map[string]campoTS{"desde": tsTexto, "hasta": tsTexto, "minutos": tsNumero, "anterior_id": tsTextoNulo(), "siguiente_id": tsTextoNulo(), "en_curso": tsBooleano})
	tsTramo = tsObj(map[string]campoTS{"desde": tsTexto, "hasta": tsTexto, "pagos": tsConteo, "visitas": tsNumero, "condonaciones": tsNumero, "clientes": tsNumero})
	tsHora  = tsObj(map[string]campoTS{"hora": tsNumero, "pagos": tsNumero, "visitas": tsNumero, "condonaciones": tsNumero, "importe": tsTexto})
	tsPunto = tsObj(map[string]campoTS{"id": tsTexto, "tipo": tsTexto, "hora": tsTexto, "cliente_nombre": tsTexto, "importe": tsTextoNulo(), "resultado": tsTextoNulo(), "num_fotos": tsNumero})
	tsLinea = tsObj(map[string]campoTS{"dia": tsTexto, "puntos": tsLista(tsPunto), "tramos": tsLista(tsTramo), "por_hora": tsLista(tsHora), "pausas": tsLista(tsPausa)})
	tsSenal = tsObj(map[string]campoTS{"tipo": tsTexto, "actividad_ids": tsLista(tsTexto), "desde": tsTextoNulo(), "hasta": tsTextoNulo(), "detalle": tsTexto, "regla": tsTexto})

	tsUsuarioTablero = tsObj(map[string]campoTS{
		"uid": tsTexto, "nombre": tsTexto, "email": tsTexto, "zona_id": tsNumeroNulo(), "zona_nombre": tsTextoNulo(),
		"configurado": tsBooleano, "motivo_no_configurado": tsTextoNulo(), "inicio_semana": tsTextoNulo(),
		"ventas_universo": tsNumero, "estado_ahora": tsTexto, "estado_desde": tsTextoNulo(),
		"ultima":            tsObjNulo(map[string]campoTS{"id": tsTexto, "tipo": tsTexto, "hora": tsTexto, "cliente_nombre": tsTexto}),
		"primera_actividad": tsTextoNulo(), "ultima_actividad": tsTextoNulo(), "minutos_activos": tsNumero,
		"pausas": tsResumenPausas, "pagos": tsConteo,
		"pagos_por_forma": tsObj(map[string]campoTS{"efectivo": tsConteo, "transferencia": tsConteo, "cheque": tsConteo}),
		"condonaciones":   tsConteo, "no_aplicados": tsConteo, "visitas": tsNumero,
		"cobertura":             tsObj(map[string]campoTS{"con_algo": tsNumero, "total": tsNumero}),
		"semana_vencida":        tsBooleano,
		"ultimo_movimiento":     tsObjNulo(map[string]campoTS{"id": tsTexto, "tipo": tsTexto, "hora": tsTexto}),
		"cobertura_por_columna": tsObj(map[string]campoTS{"por_visitar": tsNumero, "no_paga": tsNumero, "pagados": tsNumero, "sin_nada": tsNumero}),
		"promedio_diario":       tsObjNulo(map[string]campoTS{"dias": tsNumero, "minutos_activos": tsNumero, "pagos_importe": tsTexto, "visitas": tsNumero}),
		"cobro":                 tsObj(map[string]campoTS{"cobrado": tsTexto, "esperado": tsTexto, "falta": tsTexto, "pct": tsTextoNulo()}),
		"lineas":                tsLista(tsLinea),
	})
	tsTableroDTO = tsObj(map[string]campoTS{
		"generado_at": tsTexto, "hoy": tsTexto, "eje": tsEje, "periodo": tsTexto, "pausa_min": tsNumero,
		"usuarios": tsLista(tsUsuarioTablero),
	})
	tsFichaUsuarioDTO = tsObj(map[string]campoTS{
		"generado_at": tsTexto, "hoy": tsTexto, "periodo": tsTexto, "pausa_min": tsNumero, "eje": tsEje,
		"usuario": tsUsuarioTablero, "inicio_semana_dia": tsTextoNulo(), "dias_navegables": tsLista(tsTexto),
	})
	tsJornadaDTO = tsObj(map[string]campoTS{
		"uid": tsTexto, "fecha": tsTexto, "pausa_min": tsNumero, "generado_at": tsTexto, "hoy": tsTexto, "eje": tsEje,
		"horario":     tsObjNulo(map[string]campoTS{"desde_hora": tsTexto, "hasta_hora": tsTexto}),
		"actividades": tsLista(tsActividad), "linea": tsLinea, "senales": tsLista(tsSenal),
		"resumen": tsObj(map[string]campoTS{
			"primera_actividad": tsTextoNulo(), "ultima_actividad": tsTextoNulo(), "minutos_activos": tsNumero,
			"pausas": tsResumenPausas, "pagos": tsConteo, "visitas": tsNumero, "condonaciones": tsConteo, "clientes": tsNumero,
		}),
	})
	tsPaginaActividadDTO = tsObj(map[string]campoTS{
		"items": tsLista(tsActividad), "siguiente_cursor": tsTextoNulo(),
		"totales": tsObj(map[string]campoTS{
			"n": tsNumero, "importe": tsTexto,
			"por_tipo": tsObj(map[string]campoTS{"pago": tsNumero, "visita": tsNumero, "condonacion": tsNumero}),
		}),
	})
	tsCuentasDTO = tsObj(map[string]campoTS{
		"inicio_semana": tsTexto,
		"conteos":       tsObj(map[string]campoTS{"por_visitar": tsNumero, "no_paga": tsNumero, "pagados": tsNumero, "sin_nada": tsNumero, "total": tsNumero}),
		"cuentas": tsLista(tsObj(map[string]campoTS{
			"venta_id": tsNumero, "docto_pv_id": tsNumeroNulo(), "folio": tsTextoNulo(), "cliente_id": tsNumero,
			"cliente_nombre": tsTexto, "producto": tsTextoNulo(), "estado": tsTexto, "trato": tsTexto, "etiqueta": tsTexto,
			"detalle": tsTexto, "columna": tsTexto, "con_algo": tsBooleano, "determinado_por": tsTextoNulo(),
			"ultima_actividad": tsObjNulo(map[string]campoTS{"id": tsTexto, "tipo": tsTexto, "hora": tsTexto}),
			"saldo":            tsTexto, "parcialidad": tsTexto, "abono_semana": tsTexto, "num_atrasos": tsNumero, "nueva": tsBooleano,
		})),
	})
)

// tsVisto cuenta qué rutas del esquema tocó al menos un valor no nulo: una
// lista vacía o un objeto siempre null no prueba nada (control positivo).
type tsVisto map[string]bool

func verificarTS(t assert.TestingT, v any, c campoTS, donde string, visto tsVisto) {
	if h, ok := t.(interface{ Helper() }); ok {
		h.Helper()
	}
	if v == nil {
		assert.True(t, c.nulo, "%s: null donde el escritorio exige %s", donde, c.tipo)
		return
	}
	visto[donde] = true
	switch c.tipo {
	case "string":
		_, ok := v.(string)
		assert.True(t, ok, "%s: el escritorio exige string, llegó %T", donde, v)
	case "number":
		_, ok := v.(float64)
		assert.True(t, ok, "%s: el escritorio exige number, llegó %T", donde, v)
	case "boolean":
		_, ok := v.(bool)
		assert.True(t, ok, "%s: el escritorio exige boolean, llegó %T", donde, v)
	case "array":
		l, ok := v.([]any)
		if !assert.True(t, ok, "%s: el escritorio exige lista, llegó %T", donde, v) {
			return
		}
		for _, e := range l {
			verificarTS(t, e, *c.elem, donde+"[]", visto)
		}
	case "object":
		m, ok := v.(map[string]any)
		if !assert.True(t, ok, "%s: el escritorio exige objeto, llegó %T", donde, v) {
			return
		}
		want := make([]string, 0, len(c.obj))
		for k := range c.obj {
			want = append(want, k)
		}
		got := make([]string, 0, len(m))
		for k := range m {
			got = append(got, k)
		}
		assert.ElementsMatch(t, want, got, "%s: claves distintas de dtos.ts", donde)
		for k, sub := range c.obj {
			if val, ok := m[k]; ok {
				verificarTS(t, val, sub, donde+"."+k, visto)
			}
		}
	default:
		assert.Fail(t, "tipo de esquema desconocido", c.tipo)
	}
}

func goldenJSON(t *testing.T, nombre string) any {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", nombre+".json")) //nolint:gosec // ruta fija de testdata.
	require.NoError(t, err)
	var v any
	require.NoError(t, json.Unmarshal(b, &v))
	return v
}

// Los golden v2.2 contra los tipos del escritorio. Además del tipo de cada
// hoja, exige que las rutas anidadas que importan se hayan visto con valor
// (si no, un golden con listas vacías pasaría sin probar nada).
func TestContratoV22_GoldenCoincidenConElEscritorio_E_INF_018(t *testing.T) {
	t.Parallel()
	casos := []struct {
		golden    string
		esquema   campoTS
		debeVerse []string
	}{
		{"usuario_v22", tsFichaUsuarioDTO, []string{
			"usuario_v22.usuario.lineas[].puntos[].importe", "usuario_v22.usuario.lineas[].tramos[].pagos.importe",
			"usuario_v22.usuario.lineas[].pausas[].anterior_id", "usuario_v22.usuario.ultimo_movimiento.hora",
			"usuario_v22.usuario.ultima.cliente_nombre", "usuario_v22.usuario.cobro.pct", "usuario_v22.inicio_semana_dia",
			"usuario_v22.dias_navegables[]", "usuario_v22.usuario.lineas[].por_hora[].importe",
		}},
		{"jornada_v22", tsJornadaDTO, []string{
			"jornada_v22.horario.desde_hora", "jornada_v22.actividades[].pago.forma_cobro_id",
			"jornada_v22.actividades[].visita.nota", "jornada_v22.senales[].actividad_ids[]",
			"jornada_v22.resumen.condonaciones.importe", "jornada_v22.linea.pausas[].minutos",
		}},
		{"cuentas_v22", tsCuentasDTO, []string{
			"cuentas_v22.cuentas[].columna", "cuentas_v22.cuentas[].ultima_actividad.hora", "cuentas_v22.cuentas[].producto",
		}},
		{"tablero_semana_v22", tsTableroDTO, []string{
			"tablero_semana_v22.usuarios[].promedio_diario.visitas", "tablero_semana_v22.usuarios[].ultimo_movimiento.id",
		}},
	}
	for _, c := range casos {
		visto := tsVisto{}
		verificarTS(t, goldenJSON(t, c.golden), c.esquema, c.golden, visto)
		for _, r := range c.debeVerse {
			assert.True(t, visto[r], "%s: el golden no ejercita %s", c.golden, r)
		}
	}
}

// Actividad v2.2 no tiene golden propio (misma forma que v2.1): se verifica la
// respuesta viva, con pago y visita, contra PaginaActividadDTO.
func TestContratoV22_ActividadCoincideConElEscritorio_E_INF_018(t *testing.T) {
	t.Parallel()
	var v any
	require.NoError(t, json.Unmarshal(getCrudo(t, "/desempeno/usuarios/abc123/actividad?contrato=2.2"), &v))
	visto := tsVisto{}
	verificarTS(t, v, tsPaginaActividadDTO, "actividad", visto)
	for _, r := range []string{"actividad.items[].pago.importe", "actividad.items[].visita.etiqueta", "actividad.items[].lat"} {
		assert.True(t, visto[r], "la respuesta no ejercita %s", r)
	}
}

// Control positivo del verificador: un campo de más, uno de menos, un number
// donde va string y un null donde no se admite tienen que fallar.
func TestContratoV22_VerificadorTSDetectaDiferencias(t *testing.T) {
	t.Parallel()
	esquema := tsObj(map[string]campoTS{"a": tsTexto, "b": tsNumeroNulo()})
	for nombre, v := range map[string]any{
		"de más":     map[string]any{"a": "x", "b": nil, "c": 1.0},
		"de menos":   map[string]any{"a": "x"},
		"tipo":       map[string]any{"a": 1.0, "b": nil},
		"null ajeno": map[string]any{"a": nil, "b": 2.0},
	} {
		r := &registroFallas{}
		verificarTS(r, v, esquema, nombre, tsVisto{})
		assert.Positive(t, r.n, "el verificador no detecta %q", nombre)
	}
}

// registroFallas cuenta las fallas del verificador sin tumbar la prueba.
type registroFallas struct{ n int }

func (r *registroFallas) Errorf(string, ...any) { r.n++ }

func clavesDe(c campoTS) []string {
	out := make([]string, 0, len(c.obj))
	for k := range c.obj {
		out = append(out, k)
	}
	return out
}

// El contrato (claves copiadas del documento) y dtos.ts del escritorio dicen lo
// mismo: si difieren, se detiene y lo decide el dueño (E-INF-018).
func TestContratoV22_ContratoYEscritorioTienenLasMismasClaves_E_INF_018(t *testing.T) {
	t.Parallel()
	cuentas := tsCuentasDTO.obj
	jornada := tsJornadaDTO.obj
	casos := []struct {
		nombre   string
		contrato []string
		ts       campoTS
	}{
		{"ficha", clavesUsuarioFicha, tsFichaUsuarioDTO},
		{"usuario", clavesUsuarioV22, tsUsuarioTablero},
		{"tablero", clavesTableroV22, tsTableroDTO},
		{"eje", clavesEje, tsEje},
		{"cobertura_por_columna", clavesColumnas, tsUsuarioTablero.obj["cobertura_por_columna"]},
		{"promedio_diario", clavesPromedio, tsUsuarioTablero.obj["promedio_diario"]},
		{"jornada", clavesJornadaV22, tsJornadaDTO},
		{"horario", clavesHorario, jornada["horario"]},
		{"resumen", clavesResumen, jornada["resumen"]},
		{"cuentas", clavesCuentasV22, tsCuentasDTO},
		{"conteos", clavesConteosV22, cuentas["conteos"]},
		{"cuenta", clavesCuentaV22, *cuentas["cuentas"].elem},
		{"pagina", clavesPagina, tsPaginaActividadDTO},
		{"actividad", clavesActividad, tsActividad},
		{"linea", clavesLinea, tsLinea},
	}
	for _, c := range casos {
		assert.ElementsMatch(t, c.contrato, clavesDe(c.ts), c.nombre)
	}
}

// Mutante M6 de la revisión de T13: resumen.condonaciones de la jornada v2.2
// lleva el importe real (contrato §8, spec §3.5), no sólo el conteo. Una
// condonación de 75.00 de abc123 a las 11:00 CDMX (E-INF-018).
func TestContratoV22_JornadaCondonacionConImporte_E_INF_018(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	cond := domain.Actividad{
		ID: "pago:15082400", Tipo: domain.ClasificarTipoPago(domain.FormaCobroCondonacion, 0),
		Hora: time.Date(2026, 10, 14, 17, 0, 0, 0, time.UTC), ClienteID: 1544855, ClienteNombre: "JUANA ANDRADE LECHUGA",
		VentaID: 13785217, Folio: "Z1677035",
		RegistradoPor: domain.RegistradoPor{UsuarioUID: "abc123", CobradorID: 11502, Origen: domain.OrigenApp},
		Pago: &domain.DatosPago{
			Importe: decimal.RequireFromString("75.00"), FormaCobroID: domain.FormaCobroCondonacion, Aplicado: true, DoctoCCID: 15082401,
		},
	}
	require.Equal(t, domain.TipoCondonacion, cond.Tipo)
	svc := desempenoapp.NewService(fakeUsuarios{us: usuariosEscenario()},
		fakeActividades{append(actividadesEscenario(), cond)}, fakeCuentas{cuentasEscenario()}, reloj{ahora}, loc)
	rec := pedir(t, svc, "/desempeno/usuarios/abc123/jornada?fecha=2026-10-14&contrato=2.2")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var m map[string]any
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &m))
	r := m["resumen"].(map[string]any)
	assert.Equal(t, map[string]any{"n": 1.0, "importe": "75.00"}, r["condonaciones"])
	assert.Equal(t, "150.00", r["pagos"].(map[string]any)["importe"], "la condonación nunca suma a pagos")

	// v2.1 congelado: el mismo día sólo expone el conteo.
	rec21 := pedir(t, svc, "/desempeno/usuarios/abc123/jornada?fecha=2026-10-14")
	require.Equal(t, http.StatusOK, rec21.Code)
	var m21 map[string]any
	require.NoError(t, json.Unmarshal(rec21.Body.Bytes(), &m21))
	assert.InDelta(t, 1, m21["resumen"].(map[string]any)["condonaciones"], 0)
}
