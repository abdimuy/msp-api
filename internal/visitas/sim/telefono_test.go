package sim

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// ─── La decisión del teléfono, replicada de msp-app-kt ─────────────────────
//
// Fuente (solo lectura): msp-app-kt core/common/.../visitas/envio/
// DecisionDeEnvio.kt y ExistenciaCompleta.kt, y core/upload/.../UploadDecision.kt
// (classifyUpload). Trae la opción A aprobada por el dueño (2026-10-17): un
// 2xx de una visita con fotos pendientes solo confirma si el GET de existencia
// trae cada foto local en imagen_ids (E-VIS-022).
//
// Las funciones se escriben una vez aquí y se fijan con casosDecision, que
// repite UNO POR UNO los casos de DecisionDeEnvioTest y ExistenciaCompletaTest
// (los forEach de Kotlin se abren en un caso por valor). casosDecision se
// vuelca a testdata/casos-decision-envio.json para que la Tarea 17 lo cargue
// del lado Kotlin y corra sus funciones reales sobre los mismos casos.

// SalidaDeEnvio son las tres salidas del worker (spec §4.5, I1).
type SalidaDeEnvio string

const (
	Confirmada  SalidaDeEnvio = "CONFIRMADA"
	Resguardada SalidaDeEnvio = "RESGUARDADA"
	Reintenta   SalidaDeEnvio = "REINTENTA"
)

// Existencia es la respuesta del GET de existencia completa.
type Existencia string

const (
	Completa      Existencia = "COMPLETA"
	Incompleta    Existencia = "INCOMPLETA"
	NoExiste      Existencia = "NO_EXISTE"
	Indeterminada Existencia = "INDETERMINADA"
)

var existencias = []Existencia{Completa, Incompleta, NoExiste, Indeterminada}

// VisitaEnServidor es el cuerpo del GET. ImagenIDs nil = el campo no vino.
type VisitaEnServidor struct {
	ID        *string  `json:"id"`
	ImagenIDs []string `json:"imagen_ids"`
}

// ResultadoGet: Codigo nil = sin respuesta HTTP; Visita nil = sin cuerpo.
type ResultadoGet struct {
	Codigo *int              `json:"codigo"`
	Visita *VisitaEnServidor `json:"visita"`
}

func enBlanco(s string) bool { return strings.TrimSpace(s) == "" }

// existenciaCompleta replica ExistenciaCompleta.kt.
func existenciaCompleta(enviada string, resp *VisitaEnServidor, pendientes []string, codigoGet *int) Existencia {
	switch {
	case codigoGet != nil && *codigoGet == 404:
		return NoExiste
	case codigoGet == nil || *codigoGet != 200 || resp == nil:
		return Indeterminada
	case enBlanco(enviada) || resp.ID == nil || *resp.ID != enviada:
		return Indeterminada
	case len(pendientes) == 0:
		return Completa
	case resp.ImagenIDs == nil:
		return Incompleta
	case contieneTodas(resp.ImagenIDs, pendientes):
		return Completa
	default:
		return Incompleta
	}
}

func contieneTodas(hay, quiero []string) bool {
	for _, q := range quiero {
		if !slices.Contains(hay, q) {
			return false
		}
	}
	return true
}

// salidaTras2xx replica DecisionDeEnvio.kt (con la opción A).
func salidaTras2xx(enviada string, eco *string, pendientes []string, get *ResultadoGet) SalidaDeEnvio {
	switch {
	case enBlanco(enviada) || eco == nil || *eco != enviada:
		return Reintenta
	case len(pendientes) == 0:
		return Confirmada
	case get != nil && existenciaCompleta(enviada, get.Visita, pendientes, get.Codigo) == Completa:
		return Confirmada
	default:
		return Reintenta
	}
}

// classifyUpload replica UploadDecision.kt: true = RELEASE.
func classifyUpload(code int, captureConfirmed bool) bool {
	switch {
	case code >= 200 && code <= 299:
		return true
	case code == 401 || code == 408 || code == 409 || code == 425 || code == 429:
		return false
	case captureConfirmed && code >= 400 && code <= 599:
		return true
	default:
		return false
	}
}

// salidaTrasError replica DecisionDeEnvio.kt.
func salidaTrasError(e Existencia, codigo int, captureConfirmed bool) SalidaDeEnvio {
	if e == Completa {
		return Confirmada
	}
	if classifyUpload(codigo, captureConfirmed) {
		if codigo >= 200 && codigo <= 299 {
			return Reintenta
		}
		return Resguardada
	}
	return Reintenta
}

// ─── Casos compartidos ─────────────────────────────────────────────────────

// CasoDecision es un caso de la tabla compartida. Funcion dice qué campos
// aplican: "salidaTras2xx" (enviada, eco, fotos_pendientes, get),
// "salidaTrasError" (existencia, codigo, cabecera) o "existenciaCompleta"
// (enviada, respuesta, fotos_pendientes, codigo_get).
type CasoDecision struct {
	Origen          string            `json:"origen"`
	Funcion         string            `json:"funcion"`
	Enviada         string            `json:"enviada"`
	Eco             *string           `json:"eco,omitempty"`
	FotosPendientes []string          `json:"fotos_pendientes,omitempty"`
	Get             *ResultadoGet     `json:"get,omitempty"`
	Existencia      Existencia        `json:"existencia,omitempty"`
	Codigo          int               `json:"codigo"`
	Cabecera        bool              `json:"cabecera"`
	Respuesta       *VisitaEnServidor `json:"respuesta,omitempty"`
	CodigoGet       *int              `json:"codigo_get,omitempty"`
	Esperado        string            `json:"esperado"`
}

func pstr(s string) *string { return &s }
func pint(i int) *int       { return &i }

const idCaso = "8f1c2b8e-1d3a-4e4b-9c55-0a1b2c3d4e5f"

var fotosCaso = []string{"f1", "f2"}

func get(codigo *int, v *VisitaEnServidor) *ResultadoGet {
	return &ResultadoGet{Codigo: codigo, Visita: v}
}

func vis(id *string, imgs []string) *VisitaEnServidor {
	return &VisitaEnServidor{ID: id, ImagenIDs: imgs}
}

func t2xx(origen, enviada string, eco *string, fotos []string, g *ResultadoGet, esp SalidaDeEnvio) CasoDecision {
	return CasoDecision{Origen: origen, Funcion: "salidaTras2xx", Enviada: enviada, Eco: eco, FotosPendientes: fotos, Get: g, Esperado: string(esp)}
}

func tErr(origen string, e Existencia, codigo int, cab bool, esp SalidaDeEnvio) CasoDecision {
	return CasoDecision{Origen: origen, Funcion: "salidaTrasError", Existencia: e, Codigo: codigo, Cabecera: cab, Esperado: string(esp)}
}

func tEx(origen, enviada string, r *VisitaEnServidor, fotos []string, codigo *int, esp Existencia) CasoDecision {
	return CasoDecision{Origen: origen, Funcion: "existenciaCompleta", Enviada: enviada, Respuesta: r, FotosPendientes: fotos, CodigoGet: codigo, Esperado: string(esp)}
}

// casosDecision: TODOS los casos con nombre de DecisionDeEnvioTest.kt (22
// pruebas) y ExistenciaCompletaTest.kt (12 pruebas) de msp-app-kt, rama
// feat/visitas-p1 (worktree msp-app-kt-vis-p1, d34c09af). Origen es
// "<Clase>.<nombre exacto de la prueba>"; un forEach se abre en un caso por
// valor con " [valor]". Las cuatro propiedades aleatorias de Kotlin están como
// propiedades de rapid abajo (TestDecision_Propiedad*).
var casosDecision = func() []CasoDecision {
	id := idCaso
	d := "DecisionDeEnvioTest."
	x := "ExistenciaCompletaTest."
	c := []CasoDecision{
		t2xx(d+"2xx con el mismo id y sin fotos pendientes confirma con el eco", id, pstr(id), nil, nil, Confirmada),
		t2xx(d+"v3_200_con_id_distinto_no_suelta", id, pstr("otro"), nil, nil, Reintenta),
		t2xx(d+"v3_200_sin_cuerpo_no_suelta", id, nil, nil, nil, Reintenta),
		t2xx(d+"2xx con id en blanco no suelta [eco vacío]", id, pstr(""), nil, nil, Reintenta),
		t2xx(d+"2xx con id en blanco no suelta [enviada vacía]", "", pstr(""), nil, nil, Reintenta),
		t2xx(d+"E-VIS-022 2xx con fotos sin GET no suelta", id, pstr(id), fotosCaso, nil, Reintenta),
		t2xx(d+"E-VIS-022 2xx con una foto ausente de imagen_ids no suelta", id, pstr(id), fotosCaso, get(pint(200), vis(pstr(id), []string{"f1"})), Reintenta),
		t2xx(d+"E-VIS-022 2xx y el GET falla por red 5xx o 404 no suelta [red]", id, pstr(id), fotosCaso, get(nil, nil), Reintenta),
		t2xx(d+"E-VIS-022 2xx y el GET falla por red 5xx o 404 no suelta [500]", id, pstr(id), fotosCaso, get(pint(500), nil), Reintenta),
		t2xx(d+"E-VIS-022 2xx y el GET falla por red 5xx o 404 no suelta [503]", id, pstr(id), fotosCaso, get(pint(503), nil), Reintenta),
		t2xx(d+"E-VIS-022 2xx y el GET falla por red 5xx o 404 no suelta [404]", id, pstr(id), fotosCaso, get(pint(404), nil), Reintenta),
		t2xx(d+"E-VIS-022 2xx con imagen_ids ausente de servidor viejo no suelta", id, pstr(id), fotosCaso, get(pint(200), vis(pstr(id), nil)), Reintenta),
		t2xx(d+"E-VIS-022 2xx con GET de otra visita no suelta", id, pstr(id), fotosCaso, get(pint(200), vis(pstr("otro"), fotosCaso)), Reintenta),
		t2xx(d+"E-VIS-022 2xx y GET completo confirma", id, pstr(id), fotosCaso, get(pint(200), vis(pstr(id), fotosCaso)), Confirmada),
		t2xx(d+"E-VIS-022 GET completo no rescata un eco ajeno", id, pstr("otro"), fotosCaso, get(pint(200), vis(pstr(id), fotosCaso)), Reintenta),
	}
	for _, code := range []int{400, 409, 413, 422, 500, 503} {
		c = append(c, tErr(d+"existencia completa confirma ante cualquier error ["+itoa(code)+"]", Completa, code, false, Confirmada))
	}
	for _, e := range []Existencia{Incompleta, NoExiste, Indeterminada} {
		for _, cab := range []bool{true, false} {
			c = append(c, tErr(d+"409 nunca suelta sin existencia completa ["+string(e)+" cabecera="+btoa(cab)+"]", e, 409, cab, Reintenta))
		}
	}
	c = append(c,
		tErr(d+"existencia sin compromiso o sin foto no suelta por existencia", Incompleta, 500, false, Reintenta),
		tErr(d+"4xx con custodia confirmada se resguarda", NoExiste, 422, true, Resguardada),
		tErr(d+"4xx sin custodia reintenta", NoExiste, 422, false, Reintenta),
		tErr(d+"401 siempre reintenta [cabecera=1]", NoExiste, 401, true, Reintenta),
		tErr(d+"401 siempre reintenta [cabecera=0]", NoExiste, 401, false, Reintenta),
		tErr(d+"404 sin llegar al api reintenta", Indeterminada, 404, false, Reintenta),
		tErr(d+"500 sin custodia reintenta", NoExiste, 500, false, Reintenta),
		tErr(d+"413 con custodia se resguarda E-VIS-020", NoExiste, 413, true, Resguardada),
		tErr(d+"413 sin custodia reintenta E-VIS-020", Indeterminada, 413, false, Reintenta),
		tErr(d+"un 2xx que llegara al camino de error no suelta [cabecera=1]", NoExiste, 200, true, Reintenta),
		tErr(d+"un 2xx que llegara al camino de error no suelta [cabecera=0]", NoExiste, 200, false, Reintenta),

		tEx(x+"200 con el mismo id y sin fotos pendientes es completa", id, vis(pstr(id), []string{}), nil, pint(200), Completa),
		tEx(x+"404 no existe", id, nil, nil, pint(404), NoExiste),
		tEx(x+"500 o red es indeterminada [500]", id, nil, nil, pint(500), Indeterminada),
		tEx(x+"500 o red es indeterminada [red]", id, nil, nil, nil, Indeterminada),
		tEx(x+"200 con otro id es indeterminada", id, vis(pstr("otro"), []string{}), nil, pint(200), Indeterminada),
		tEx(x+"200 sin cuerpo es indeterminada [sin cuerpo]", id, nil, nil, pint(200), Indeterminada),
		tEx(x+"200 sin cuerpo es indeterminada [id nulo]", id, vis(nil, nil), nil, pint(200), Indeterminada),
		tEx(x+"otro 2xx distinto de 200 es indeterminada", id, vis(pstr(id), []string{}), nil, pint(204), Indeterminada),
		tEx(x+"id enviado en blanco nunca es completa", "", vis(pstr(""), []string{}), nil, pint(200), Indeterminada),
		tEx(x+"existenciaSinLaFotoPendienteEsIncompleta", id, vis(pstr(id), []string{"f1"}), fotosCaso, pint(200), Incompleta),
		tEx(x+"imagenIdsAusenteConFotosPendientesEsIncompleta", id, vis(pstr(id), nil), []string{"f1"}, pint(200), Incompleta),
		tEx(x+"imagen_ids vacio con fotos pendientes es incompleta", id, vis(pstr(id), []string{}), []string{"f1"}, pint(200), Incompleta),
		tEx(x+"imagen_ids ausente sin fotos pendientes es completa", id, vis(pstr(id), nil), nil, pint(200), Completa),
		tEx(x+"todas las fotos pendientes en imagen_ids es completa aunque haya de mas", id, vis(pstr(id), []string{"f0", "f1", "f2"}), fotosCaso, pint(200), Completa),
	)
	return c
}()

func itoa(i int) string { return strconv.Itoa(i) }

func btoa(b bool) string {
	if b {
		return "1"
	}
	return "0"
}

func evaluarCaso(c CasoDecision) string {
	switch c.Funcion {
	case "salidaTras2xx":
		return string(salidaTras2xx(c.Enviada, c.Eco, c.FotosPendientes, c.Get))
	case "salidaTrasError":
		return string(salidaTrasError(c.Existencia, c.Codigo, c.Cabecera))
	case "existenciaCompleta":
		return string(existenciaCompleta(c.Enviada, c.Respuesta, c.FotosPendientes, c.CodigoGet))
	}
	return "funcion_desconocida"
}

// TestTablaDecision_IgualQueKotlin fija la decisión Go con los casos de Kotlin.
func TestTablaDecision_IgualQueKotlin(t *testing.T) {
	t.Parallel()
	nombres := map[string]bool{}
	for _, c := range casosDecision {
		if got := evaluarCaso(c); got != c.Esperado {
			t.Errorf("%s: got %s, want %s", c.Origen, got, c.Esperado)
		}
		base, _, _ := strings.Cut(c.Origen, " [")
		nombres[base] = true
	}
	// 22 pruebas con nombre en DecisionDeEnvioTest + 12 en ExistenciaCompletaTest
	// (sin contar las 4 propiedades). Si Kotlin agrega una, este número obliga
	// a agregarla aquí.
	if len(nombres) != 34 {
		t.Fatalf("la tabla cubre %d pruebas de Kotlin; se esperaban 34", len(nombres))
	}
}

const rutaCasos = "testdata/casos-decision-envio.json"

type archivoCasos struct {
	Version int            `json:"version"`
	Fuente  string         `json:"fuente"`
	Nota    string         `json:"nota"`
	Casos   []CasoDecision `json:"casos"`
}

// TestTablaDecision_ArchivoCompartidoAlDia: el archivo que cargará la Tarea
// 17 es exactamente casosDecision. SIM_ACTUALIZAR_CASOS=1 lo reescribe.
func TestTablaDecision_ArchivoCompartidoAlDia(t *testing.T) {
	t.Parallel()
	want, err := json.MarshalIndent(archivoCasos{
		Version: 1,
		Fuente:  "msp-api internal/visitas/sim/telefono_test.go casosDecision (DecisionDeEnvioTest.kt + ExistenciaCompletaTest.kt)",
		Nota: "enviada, codigo y cabecera vienen SIEMPRE (\"\", 0, false si no aplican a la funcion); " +
			"eco, fotos_pendientes, get, existencia, respuesta y codigo_get se omiten cuando son nulos o no aplican: " +
			"ausente = null en eco/get/respuesta/codigo_get y lista vacia en fotos_pendientes",
		Casos: casosDecision,
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	want = append(want, '\n')
	if os.Getenv("SIM_ACTUALIZAR_CASOS") == "1" {
		if err := os.WriteFile(rutaCasos, want, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	got, err := os.ReadFile(filepath.Clean(rutaCasos))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(want) {
		t.Fatalf("%s no coincide con casosDecision; correr con SIM_ACTUALIZAR_CASOS=1", rutaCasos)
	}
	sum := sha256.Sum256(got)
	t.Logf("casos=%d sha256=%s", len(casosDecision), hex.EncodeToString(sum[:]))
}

// ─── Propiedades de Kotlin, en rapid ───────────────────────────────────────

var (
	idsProp     = []string{idCaso, strings.ToUpper(idCaso), "0b6d9a2c-7e41-4f0a-8d3e-5c2b1a0f9e8d", "", " "}
	codigosProp = []int{200, 201, 204, 400, 401, 403, 404, 408, 409, 413, 422, 425, 429, 500, 502, 503, 504}
	fotosProp   = []string{"f1", "f2", "f3"}
)

func genStrPtr(t *rapid.T, label string) *string {
	if rapid.IntRange(0, 4).Draw(t, label+"_nil") == 0 {
		return nil
	}
	return pstr(rapid.SampledFrom(idsProp).Draw(t, label))
}

func genFotos(t *rapid.T, label string) []string {
	if rapid.IntRange(0, 3).Draw(t, label+"_nil") == 0 {
		return nil
	}
	var out []string
	for _, f := range fotosProp {
		if rapid.Bool().Draw(t, label+"_"+f) {
			out = append(out, f)
		}
	}
	if out == nil {
		out = []string{}
	}
	return out
}

func genGet(t *rapid.T) *ResultadoGet {
	switch rapid.IntRange(0, 5).Draw(t, "get_forma") {
	case 0:
		return nil
	case 1:
		return get(rapid.SampledFrom([]*int{nil, pint(404), pint(500), pint(503), pint(401)}).Draw(t, "get_codigo_err"), nil)
	}
	var v *VisitaEnServidor
	if rapid.IntRange(0, 5).Draw(t, "get_sin_cuerpo") != 0 {
		v = vis(genStrPtr(t, "get_id"), genFotos(t, "get_imgs"))
	}
	return get(pint(rapid.SampledFrom([]int{200, 200, 200, 204, 500}).Draw(t, "get_codigo")), v)
}

// TestDecision_PropiedadNuncaSueltaSinPrueba replica "propiedad nunca suelta
// sin prueba del servidor" y la de E-VIS-022: CONFIRMADA tras un 2xx si y
// solo si hay eco del mismo id y (sin fotos o GET con todas); RESGUARDADA
// solo con cabecera y un 4xx/5xx fuera de ALWAYS_RETRY.
func TestDecision_PropiedadNuncaSueltaSinPrueba(t *testing.T) {
	t.Parallel()
	vistos := map[SalidaDeEnvio]bool{}
	rapid.Check(t, func(t *rapid.T) {
		enviada := rapid.SampledFrom(idsProp).Draw(t, "enviada")
		eco := genStrPtr(t, "eco")
		pend := genFotos(t, "pendientes")
		g := genGet(t)
		s := salidaTras2xx(enviada, eco, pend, g)
		vistos[s] = true
		if s == Resguardada {
			t.Fatal("un 2xx resguardó")
		}
		ecoValido := !enBlanco(enviada) && eco != nil && *eco == enviada
		probadas := len(pend) == 0 || (g != nil && g.Codigo != nil && *g.Codigo == 200 && g.Visita != nil &&
			g.Visita.ID != nil && *g.Visita.ID == enviada && g.Visita.ImagenIDs != nil && contieneTodas(g.Visita.ImagenIDs, pend))
		if (s == Confirmada) != (ecoValido && probadas) {
			t.Fatalf("2xx: enviada=%q eco=%v pend=%v get=%+v -> %s", enviada, eco, pend, g, s)
		}

		e := rapid.SampledFrom(existencias).Draw(t, "existencia")
		codigo := rapid.OneOf(rapid.SampledFrom(codigosProp), rapid.IntRange(-10, 999)).Draw(t, "codigo")
		cab := rapid.Bool().Draw(t, "cabecera")
		s2 := salidaTrasError(e, codigo, cab)
		vistos[s2] = true
		if (s2 == Confirmada) != (e == Completa) {
			t.Fatalf("error: %s %d %v -> %s", e, codigo, cab, s2)
		}
		if s2 == Resguardada && (!cab || codigo < 400 || codigo > 599 || slices.Contains([]int{401, 408, 409, 425, 429}, codigo)) {
			t.Fatalf("resguardó sin custodia válida: %s %d %v", e, codigo, cab)
		}
	})
	if testing.Short() {
		return // con -short rapid corre 20 casos; el control del generador lo hace TestDecision_Exhaustiva
	}
	for _, s := range []SalidaDeEnvio{Confirmada, Resguardada, Reintenta} {
		if !vistos[s] {
			t.Fatalf("control positivo: el generador nunca produjo %s", s)
		}
	}
}

type entradaExistencia struct {
	enviada string
	r       *VisitaEnServidor
	pend    []string
	codigo  *int
}

var genEntradaExistencia = rapid.Custom(func(t *rapid.T) entradaExistencia {
	enviada := rapid.SampledFrom(idsProp).Draw(t, "enviada")
	var r *VisitaEnServidor
	if rapid.IntRange(0, 4).Draw(t, "sin_cuerpo") != 0 {
		r = vis(pstr(rapid.SampledFrom(idsProp).Draw(t, "id")), genFotos(t, "imgs"))
	}
	pend := genFotos(t, "pend")
	codigo := rapid.SampledFrom([]*int{nil, pint(200), pint(200), pint(201), pint(204), pint(301), pint(401), pint(404), pint(409), pint(413), pint(500), pint(503), pint(-1), pint(0)}).Draw(t, "codigo")
	return entradaExistencia{enviada, r, pend, codigo}
})

// TestDecision_PropiedadExistenciaSiYSoloSi replica la propiedad de
// ExistenciaCompletaTest y la de la cadena GET + error.
//
// El control del generador (que produzca las cuatro existencias) se hace con
// Example sobre 2000 semillas fijas y no con lo que rapid.Check alcanzó a
// sortear: con 100 casos (sin -rapid.checks) INCOMPLETA no salía en la mitad
// de las corridas y la prueba fallaba al azar (medido 2026-10-17 con -count=1:
// 15 de 30 en 3234652, 16 de 30 en 9aac4ad).
func TestDecision_PropiedadExistenciaSiYSoloSi(t *testing.T) {
	t.Parallel()
	vistos := map[Existencia]bool{}
	for semilla := range 2000 {
		in := genEntradaExistencia.Example(semilla)
		vistos[existenciaCompleta(in.enviada, in.r, in.pend, in.codigo)] = true
	}
	for _, e := range existencias {
		if !vistos[e] {
			t.Fatalf("control positivo: el generador nunca produjo %s en 2000 ejemplos fijos", e)
		}
	}
	rapid.Check(t, func(t *rapid.T) {
		in := genEntradaExistencia.Draw(t, "entrada")
		enviada, r, pend, codigo := in.enviada, in.r, in.pend, in.codigo
		e := existenciaCompleta(enviada, r, pend, codigo)
		probada := codigo != nil && *codigo == 200 && r != nil && !enBlanco(enviada) && r.ID != nil && *r.ID == enviada &&
			(len(pend) == 0 || (r.ImagenIDs != nil && contieneTodas(r.ImagenIDs, pend)))
		if probada != (e == Completa) {
			t.Fatalf("enviada=%q r=%+v pend=%v codigo=%v -> %s", enviada, r, pend, codigo, e)
		}
		if codigo != nil && *codigo == 404 && e != NoExiste {
			t.Fatal("404 debe ser NO_EXISTE")
		}
		if e == Incompleta && len(pend) == 0 {
			t.Fatal("INCOMPLETA sin fotos pendientes")
		}
		if s := salidaTrasError(e, rapid.SampledFrom(codigosProp).Draw(t, "c"), rapid.Bool().Draw(t, "cab")); s == Confirmada && !probada {
			t.Fatal("la cadena GET + error confirmó sin la visita completa")
		}
	})
}

// TestDecision_Exhaustiva recorre TODO el dominio pequeño (ids, ecos,
// subconjuntos de fotos, respuestas del GET, códigos de -10 a 999) con las
// mismas condiciones si-y-solo-si de las propiedades de Kotlin. Es
// determinista y no depende de -short.
func TestDecision_Exhaustiva(t *testing.T) {
	t.Parallel()
	ecos := []*string{nil}
	for _, id := range idsProp {
		ecos = append(ecos, pstr(id))
	}
	subconjuntos := [][]string{nil}
	for mask := range 8 {
		var sub []string
		for i, f := range fotosProp {
			if mask&(1<<i) != 0 {
				sub = append(sub, f)
			}
		}
		if sub == nil {
			sub = []string{}
		}
		subconjuntos = append(subconjuntos, sub)
	}
	visitas := []*VisitaEnServidor{nil}
	for _, id := range ecos {
		for _, imgs := range subconjuntos {
			visitas = append(visitas, vis(id, imgs))
		}
	}
	codigosGet := []*int{nil, pint(200), pint(204), pint(404), pint(500), pint(503), pint(401)}
	gets := []*ResultadoGet{nil}
	for _, c := range codigosGet {
		for _, v := range visitas {
			gets = append(gets, get(c, v))
		}
	}
	vistos := map[string]int{}
	for _, enviada := range idsProp {
		for _, pend := range subconjuntos {
			for _, g := range gets {
				e := Indeterminada
				var codigo *int
				var resp *VisitaEnServidor
				if g != nil {
					codigo, resp = g.Codigo, g.Visita
					e = existenciaCompleta(enviada, resp, pend, codigo)
				}
				probada := codigo != nil && *codigo == 200 && resp != nil && !enBlanco(enviada) && resp.ID != nil &&
					*resp.ID == enviada && (len(pend) == 0 || (resp.ImagenIDs != nil && contieneTodas(resp.ImagenIDs, pend)))
				if g != nil && probada != (e == Completa) {
					t.Fatalf("existencia: %q %+v %v %v -> %s", enviada, resp, pend, codigo, e)
				}
				vistos[string(e)]++
				for _, eco := range ecos {
					s := salidaTras2xx(enviada, eco, pend, g)
					vistos["2xx:"+string(s)]++
					ecoValido := !enBlanco(enviada) && eco != nil && *eco == enviada
					if (s == Confirmada) != (ecoValido && (len(pend) == 0 || probada)) {
						t.Fatalf("2xx: %q eco=%v pend=%v get=%+v -> %s", enviada, eco, pend, g, s)
					}
				}
			}
		}
	}
	for _, e := range existencias {
		for codigo := -10; codigo < 1000; codigo++ {
			for _, cab := range []bool{false, true} {
				s := salidaTrasError(e, codigo, cab)
				vistos["err:"+string(s)]++
				if (s == Confirmada) != (e == Completa) {
					t.Fatalf("error: %s %d %v -> %s", e, codigo, cab, s)
				}
				custodia := cab && codigo >= 400 && codigo <= 599 && !slices.Contains([]int{401, 408, 409, 425, 429}, codigo)
				if (s == Resguardada) != (e != Completa && custodia) {
					t.Fatalf("resguardo: %s %d %v -> %s", e, codigo, cab, s)
				}
			}
		}
	}
	for _, k := range []string{"COMPLETA", "INCOMPLETA", "NO_EXISTE", "INDETERMINADA", "2xx:CONFIRMADA", "2xx:REINTENTA", "err:CONFIRMADA", "err:RESGUARDADA", "err:REINTENTA"} {
		if vistos[k] == 0 {
			t.Fatalf("control positivo: el recorrido nunca produjo %s", k)
		}
	}
	t.Logf("combinaciones: %v", vistos)
}

// ─── Teléfono modelo ───────────────────────────────────────────────────────

// VisitaLocal es una fila de Visit con sus fotos.
type VisitaLocal struct {
	ID            string
	Guardado      bool
	ConfirmadaEn  *time.Time
	ResguardadaEn *time.Time
	Fotos         map[string]*FotoLocal
	Rechazable    bool // tipo de visita que el servidor rechaza (422)
	Peso          peso
	Intentos      int
}

func (v *VisitaLocal) estado() string {
	switch {
	case v.ConfirmadaEn != nil:
		return "confirmada"
	case v.ResguardadaEn != nil:
		return "resguardada"
	}
	return "pendiente"
}

// FotoLocal es una fila de visita_imagenes. Archivo = el archivo local existe
// (una foto sin archivo se OMITE del multipart y se queda pendiente:
// partesDeComprobantesDeVisita en el worker real).
type FotoLocal struct {
	Subida  bool // SUBIDA_EN no nulo
	Archivo bool
}

// pendientes son las filas sin SUBIDA_EN (getPendientesDe), con o sin archivo.
func (v *VisitaLocal) pendientes() []string {
	var out []string
	for id, f := range v.Fotos {
		if !f.Subida {
			out = append(out, id)
		}
	}
	slices.Sort(out)
	return out
}

// viajan son las pendientes con archivo: las que van en el multipart
// (comprobantes.enviadas).
func (v *VisitaLocal) viajan(pendientes []string) []string {
	var out []string
	for _, id := range pendientes {
		if v.Fotos[id].Archivo {
			out = append(out, id)
		}
	}
	return out
}

// Telefono es el modelo del teléfono (Tarea 11 + opción A). Las banderas de
// defecto existen solo para los controles positivos: con ellas la simulación
// DEBE ponerse roja.
type Telefono struct {
	salida map[string]*VisitaLocal
	orden  []string

	// defectoH1 reproduce VisitUploadClassifier de hoy (E-VIS-001): 409 y
	// 4xx marcan en el intento 1, 5xx en el 10, sin mirar la cabecera.
	defectoH1 bool
	// sinOpcionA confirma con el eco del 2xx aunque haya fotos pendientes
	// (el plan antes de la desviación aprobada, E-VIS-022).
	sinOpcionA bool
	// releerAntesDeConfirmar vuelve a leer las pendientes justo antes de
	// confirmar y reintenta si apareció una que no estaba en la lectura del
	// envío. Es el worker real desde msp-app-kt 52625e4d (apareceFotoNueva,
	// LEÍDO 2026-10-17): true por omisión; false solo en controles positivos.
	releerAntesDeConfirmar bool
	// marcaCondicional: la marca de confirmación es un UPDATE ... WHERE NOT
	// EXISTS (foto pendiente de la visita fuera de las conocidas al empezar);
	// con 0 filas el worker reintenta. Modela el worker real, LEÍDO en
	// msp-app-kt fd582172: VisitDao.confirmarTrasSubidaSiNoHayFotosNuevas
	// (VisitDao.kt:305) y PendingVisitsWorker.confirmarConFotos
	// (PendingVisitsWorker.kt:321), que estampa solo si filas > 0 (:337).
	// True por omisión.
	marcaCondicional bool
	// estamparAntesDeLaMarca: solo para un control positivo. Estampa y borra
	// las fotos que viajaron aunque el UPDATE condicional dé 0 filas.
	estamparAntesDeLaMarca bool
	// fotoTardiaProxima inserta una foto con archivo en la visita del próximo
	// intento después de que el worker leyó sus pendientes y antes de la
	// relectura (la carrera de la foto tardía).
	fotoTardiaProxima bool
	// fotoTardiaTrasRelectura inserta la foto del próximo intento DESPUÉS de
	// la relectura y antes del UPDATE de la marca: la ventana que solo cierra
	// la marca condicional.
	fotoTardiaTrasRelectura bool
	// matarAntesDeMarcar mata el proceso entre la respuesta y la marca en el
	// próximo intento (la visita sigue pendiente).
	matarAntesDeMarcar bool
}

func nuevoTelefono() *Telefono {
	return &Telefono{salida: map[string]*VisitaLocal{}, releerAntesDeConfirmar: true, marcaCondicional: true}
}

// fotoFuera dice si la visita tiene una foto pendiente que no está en
// conocidas (las pendientes leídas al empezar el intento).
func (v *VisitaLocal) fotoFuera(conocidas []string) bool {
	for _, f := range v.pendientes() {
		if !slices.Contains(conocidas, f) {
			return true
		}
	}
	return false
}

func (t *Telefono) pendientes() []string {
	var out []string
	for _, id := range t.orden {
		if t.salida[id].estado() == "pendiente" {
			out = append(out, id)
		}
	}
	return out
}
