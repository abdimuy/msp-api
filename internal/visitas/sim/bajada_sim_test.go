package sim

import (
	"encoding/json"
	"errors"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
)

// Pruebas del mundo de la bajada (P2 Tarea 12, E-VIS-070).

const nMs = int64(nBajada / time.Millisecond)

// planAleatorio sortea los tiempos de una escritura: casi siempre rápida; a
// veces inactiva (trabajo ≥ N/2: la autocomprobación revierte), con COMMIT
// lento (aterriza o regresa tarde: reestampa), ambiguo o bloqueada.
func planAleatorio(r *rand.Rand, a *AccionB) {
	for range 3 {
		t := r.Int64N(nMs / 10)
		if r.IntN(6) == 0 {
			t = nMs/2 + r.Int64N(nMs)
		}
		a.Trabajo = append(a.Trabajo, t)
	}
	if r.IntN(6) == 0 {
		a.Aterriza = r.Int64N(2 * nMs)
	}
	if r.IntN(6) == 0 {
		a.Regresa = r.Int64N(2 * nMs)
	}
	a.Ambiguo = r.IntN(10) == 0
	if r.IntN(4) == 0 {
		a.FallasReestampa = 1 + r.IntN(5) // la salva un reintento de fondo
		if r.IntN(2) == 0 {
			a.FallasReestampa = 1 + visitasfb.ReintentosReestampaMax // se abandona
		}
	}
	a.Reestampa = r.Int64N(nMs / 10)
	if r.IntN(12) == 0 {
		a.Reestampa = nMs/2 + r.Int64N(nMs/2) // su autocomprobación la revierte
	}
	if r.IntN(12) == 0 {
		a.Bloqueos = 1 + r.IntN(3)
	}
}

// accionAleatoria sortea un paso del guion. La misma función alimenta los
// guiones deterministas y la máquina de rapid (con su propio generador).
func accionAleatoria(r *rand.Rand) AccionB {
	a := AccionB{Cual: r.IntN(1000)}
	switch k := r.IntN(100); {
	case k < 12:
		a.Nombre, a.Promesa, a.Cita, a.Viejo = "capturar", r.IntN(2) == 0, r.IntN(3) == 0, r.IntN(4) == 0
	case k < 26:
		a.Nombre = "enviar"
		planAleatorio(r, &a)
	case k < 36:
		a.Nombre, a.Promesa, a.Cita = "ajena", r.IntN(2) == 0, r.IntN(3) == 0
		planAleatorio(r, &a)
	case k < 52:
		a.Nombre = "avanzar"
		a.D = []int64{nMs / 10, nMs / 3, nMs / 2, nMs, 2 * nMs}[r.IntN(5)]
	case k < 70:
		a.Nombre, a.Limite, a.Paginas, a.Matar = "bajar", 1+r.IntN(3), 1+r.IntN(4), r.IntN(8) == 0
	case k < 76:
		a.Nombre = "inventario"
	case k < 80:
		a.Nombre = "relleno"
		planAleatorio(r, &a)
	case k < 83:
		a.Nombre = "reenvio_viejo"
		planAleatorio(r, &a)
	case k < 86:
		a.Nombre = "reenvio_distinto"
		planAleatorio(r, &a)
	case k < 88:
		a.Nombre = "reinyectar"
	case k < 91:
		a.Nombre = "salto_reloj"
		a.D = []int64{-2 * nMs, -nMs / 2, nMs / 2, 2 * nMs}[r.IntN(4)]
	case k < 93:
		a.Nombre = "subir_epoch"
	case k < 95:
		a.Nombre = "cambiar_zona"
	case k < 98:
		a.Nombre = "fila_p1"
	default:
		a.Nombre = "relleno_t6"
	}
	return a
}

// pasosGuionB: largo de los guiones deterministas. Con la reestampa fiel
// (reintentos de fondo hasta 6 × N/4) una pérdida sin la regla 2 tarda más en
// asentarse; con 60 pasos el control de la regla 2 no la alcanzaba.
const pasosGuionB = 120

func guionAleatorioB(semilla uint64, pasos int) GuionB {
	r := rand.New(rand.NewPCG(semilla, 2012))
	g := GuionB{Nombre: "bajada-aleatorio-" + strconv.FormatUint(semilla, 10), Semilla: semilla}
	for range pasos {
		g.Acciones = append(g.Acciones, accionAleatoria(r))
	}
	return g
}

// correrGuionB ejecuta el guion verificando después de cada acción, drena y
// verifica el final.
func correrGuionB(g GuionB, op opcionesBajada) (*mundoB, error) {
	m := nuevoMundoB(g.Semilla, op)
	for _, a := range g.Acciones {
		m.aplicar(a)
		if err := m.verificar(); err != nil {
			return m, err
		}
	}
	m.drenar()
	return m, m.verificarFinal()
}

// ─── rapid: máquina de estados ─────────────────────────────────────────────

type maquinaB struct {
	m *mundoB
	r *rand.Rand
}

func (q *maquinaB) Paso(t *rapid.T) {
	// rapid elige la semilla del paso: así rapid encoge el guion por pasos y
	// el JSON congelado lo reproduce sin rapid.
	q.r = rand.New(rand.NewPCG(rapid.Uint64().Draw(t, "paso"), 2012))
	q.m.aplicar(accionAleatoria(q.r))
}

func (q *maquinaB) Check(t *rapid.T) {
	if err := q.m.verificar(); err != nil {
		congelarB(t, q.m, err)
		t.Fatal(err)
	}
}

// congelarB escribe el guion que falló en SIM_CONGELAR (si está definida)
// para copiarlo a testdata/semillas/bajada/.
func congelarB(t *rapid.T, m *mundoB, err error) {
	b, errJSON := json.MarshalIndent(m.guion, "", "  ")
	if errJSON != nil {
		t.Logf("no se pudo serializar el guion: %v", errJSON)
	}
	t.Logf("guion que falla:\n%s\nhistorial:\n%s", b, volcar(m.h))
	if ruta := os.Getenv("SIM_CONGELAR"); ruta != "" {
		g := m.guion
		g.Nombre, g.Por = "fallo", err.Error()
		if b, err := json.MarshalIndent(g, "", "  "); err == nil {
			_ = os.WriteFile(ruta, b, 0o600)
		}
	}
}

func propiedadB(op opcionesBajada) func(*rapid.T) {
	return func(t *rapid.T) {
		m := nuevoMundoB(rapid.Uint64().Draw(t, "semilla"), op)
		t.Repeat(rapid.StateMachineActions(&maquinaB{m: m}))
		m.drenar()
		if err := m.verificarFinal(); err != nil {
			congelarB(t, m, err)
			t.Fatal(err)
		}
	}
}

// TestSim_EVIS070_Bajada es la parte exploradora: rapid con
// StateMachineActions sobre escrituras con compromiso, fallas de COMMIT,
// bloqueos, saltos de reloj, bajada paginada, inventario, epoch, cambio de
// zona y relleno de T6, con el verificador después de cada acción.
//
// Run: go test ./internal/visitas/sim/ -run TestSim_EVIS070_Bajada -rapid.checks=2000.
func TestSim_EVIS070_Bajada(t *testing.T) {
	t.Parallel()
	rapid.Check(t, propiedadB(opcionesBajada{}))
}

// ─── Cobertura: el control positivo de la simulación misma ────────────────

// TestSim_EVIS070_Cobertura corre 400 guiones deterministas y exige que la
// simulación haya alcanzado cada falla y cada camino: una corrida verde que
// nunca reestampó ni rescató una declarada no prueba nada.
func TestSim_EVIS070_Cobertura(t *testing.T) {
	t.Parallel()
	cuenta := map[string]int{}
	compromisos := 0
	for semilla := uint64(1); semilla <= 400; semilla++ {
		g := guionAleatorioB(semilla, pasosGuionB)
		m, err := correrGuionB(g, opcionesBajada{})
		if err != nil {
			t.Fatalf("%s: %v\nhistorial:\n%s", g.Nombre, err, volcar(m.h))
		}
		compromisos += m.compromisosFinales
		for _, e := range m.h {
			for _, clave := range clavesCobertura {
				if strings.Contains(e.Tipo+" "+e.Detalle, clave) {
					cuenta[clave]++
				}
			}
		}
	}
	for _, clave := range clavesCobertura {
		if cuenta[clave] == 0 {
			t.Errorf("cobertura: la simulación nunca alcanzó %q", clave)
		}
	}
	if compromisos == 0 {
		t.Error("cobertura: la conciliación final nunca tuvo un compromiso que comparar")
	}
	t.Logf("cobertura: %v; compromisos conciliados: %d", cuenta, compromisos)
}

var clavesCobertura = []string{
	"motivo=estampa_vieja", "motivo=bloqueo_tiempo_agotado", "reintentos_agotados", "reestampa=",
	"commit=ambiguo", "resultado=503_reintentos_agotados", "resultado=422_compromiso_distinto",
	"resultado=commit_incierto", "relleno_bloques bloques=", "modo=reinyeccion resultado=ok",
	"reinicio_por_epoch", "cambiar_zona zona=", "binario_p1", "relleno_t6 filas=1",
	"proceso_muerto_entre_pagina_y_cursor", "salto_reloj d=-1m0s", "salto_reloj d=-15s",
	"digest=distinto rescatadas=", "rescatada_declarada=" + cubiertaCommitAmbiguo,
	"rescatada_declarada=" + cubiertaSaltoReloj, "rescatada_declarada=" + cubiertaReestampaAbandonada,
	"reestampa_fallida", "reestampa_abandonada", "reestampa intento=1 motivo=estampa_vieja", "has_more=1", "ajena zona=8",
}

// ─── Controles positivos: un defecto por regla; el verificador lo caza ─────

// rojoEnB exige que alguno de 200 guiones deterministas rompa la invariante
// quiere (o una de las separadas por "|") con el defecto op (plan: ≤ 200
// semillas).
func rojoEnB(t *testing.T, op opcionesBajada, quiere string) {
	t.Helper()
	for semilla := uint64(1); semilla <= 200; semilla++ {
		g := guionAleatorioB(semilla, pasosGuionB)
		if _, err := correrGuionB(g, op); err != nil {
			var ei *InvarianteError
			if !errors.As(err, &ei) || !slices.Contains(strings.Split(quiere, "|"), ei.Inv) {
				t.Fatalf("control positivo: %s falló por otra razón (quería %s): %v", g.Nombre, quiere, err)
			}
			t.Logf("rojo como debe en %s: %v", g.Nombre, err)
			return
		}
	}
	t.Fatalf("control positivo: 200 guiones no encontraron %s", quiere)
}

func TestSim_EVIS070_ControlPositivo(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre string
		op     opcionesBajada
		quiere string
	}{
		{"sin_autocomprobacion", opcionesBajada{sinAutocomprobacion: true}, "I-bajada"},
		{"sin_reestampa", opcionesBajada{sinReestampa: true}, "I-bajada"},
		{"sin_marca", opcionesBajada{sinMarca: true}, "I-bajada"},
		{"after_id_cero", opcionesBajada{afterIDCero: true}, "I6"},
		{"cursor_solo_tiempo", opcionesBajada{cursorSoloTiempo: true}, "I4"},
		{"bajada_escribe_salida", opcionesBajada{bajadaEscribeSalida: true}, "I8"},
		// Pisar la fila rompe I10 con el APK viejo y 5.2.3 con el reenvío
		// distinto: cualquiera de los dos es el defecto cazado.
		{"reenvio_borra", opcionesBajada{reenvioBorra: true}, "I10|5.2.3"},
		{"relleno_t6_sin_epoch", opcionesBajada{rellenoSinEpoch: true}, "I-bajada"},
		{"inventario_sin_rescate", opcionesBajada{inventarioSinRescate: true}, "I-inventario"},
		{"cambio_zona_con_cursor", opcionesBajada{cambioZonaConCursor: true}, "I6"},
		{"epoch_ignorado", opcionesBajada{epochIgnorado: true}, "I-bajada"},
		{"agenda_otra_zona", opcionesBajada{agendaOtraZona: true}, "I5"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			rojoEnB(t, c.op, c.quiere)
		})
	}
}

// ─── Semillas congeladas ───────────────────────────────────────────────────

func cargarGuionesB(t *testing.T) []GuionB {
	t.Helper()
	rutas, err := filepath.Glob(filepath.Join("testdata", "semillas", "bajada", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rutas) == 0 {
		t.Fatal("no hay semillas congeladas en testdata/semillas/bajada")
	}
	out := make([]GuionB, 0, len(rutas))
	for _, r := range rutas {
		b, err := os.ReadFile(filepath.Clean(r))
		if err != nil {
			t.Fatal(err)
		}
		var g GuionB
		if err := json.Unmarshal(b, &g); err != nil {
			t.Fatalf("%s: %v", r, err)
		}
		if g.Nombre == "" {
			g.Nombre = filepath.Base(r)
		}
		out = append(out, g)
	}
	return out
}

// TestSim_EVIS070_SemillasCongeladas re-ejecuta testdata/semillas/bajada: el
// catálogo de fallas a mano (una por falla) y lo que encontró rapid. Cada una
// exige haber ejercido su falla (Exige) y quedar verde.
func TestSim_EVIS070_SemillasCongeladas(t *testing.T) {
	t.Parallel()
	for _, g := range cargarGuionesB(t) {
		m, err := correrGuionB(g, opcionesBajada{})
		if err != nil {
			t.Errorf("%s: %v\nhistorial:\n%s", g.Nombre, err, volcar(m.h))
			continue
		}
		if falta := faltantes(m.h, g.Exige); len(falta) > 0 {
			t.Errorf("%s: la semilla no ejerció %q\nhistorial:\n%s", g.Nombre, falta, volcar(m.h))
		}
		if os.Getenv("SIM_VOLCAR") == "1" {
			t.Logf("%s:\n%s", g.Nombre, volcar(m.h))
		}
	}
}

// semillaB busca una semilla congelada por nombre.
func semillaB(t *testing.T, nombre string) GuionB {
	t.Helper()
	for _, g := range cargarGuionesB(t) {
		if g.Nombre == nombre {
			return g
		}
	}
	t.Fatalf("no está la semilla %s en testdata/semillas/bajada", nombre)
	return GuionB{}
}

// rojaCon exige que la semilla, verde sin defecto (lo comprueba
// SemillasCongeladas), rompa quiere con el defecto op.
func rojaCon(t *testing.T, nombre string, op opcionesBajada, quiere string) {
	t.Helper()
	m, err := correrGuionB(semillaB(t, nombre), op)
	var ei *InvarianteError
	if err == nil || !errors.As(err, &ei) || ei.Inv != quiere {
		t.Fatalf("%s con el defecto debía romper %s; salió %v\n%s", nombre, quiere, err, volcar(m.h))
	}
	t.Logf("rojo como debe: %v", err)
}

// Cada semilla del catálogo es también el control positivo de su regla.
func TestSim_EVIS070_SemillasRojasConSuDefecto(t *testing.T) {
	t.Parallel()
	casos := []struct {
		semilla string
		op      opcionesBajada
		quiere  string
	}{
		{"commit-tardio-transaccion-inactiva", opcionesBajada{sinAutocomprobacion: true}, "I-bajada"},
		{"marca-retiene-el-commit-en-vuelo", opcionesBajada{sinMarca: true}, "I-bajada"},
		{"commit-lento-se-reestampa", opcionesBajada{sinReestampa: true}, "I-bajada"},
		{"empate-cruza-la-pagina", opcionesBajada{cursorSoloTiempo: true}, "I4"},
		{"empate-cruza-la-pagina", opcionesBajada{afterIDCero: true}, "I6"},
		{"commit-ambiguo-lo-encuentra-el-inventario", opcionesBajada{inventarioSinRescate: true}, "I-inventario"},
		{"salto-de-reloj-atras-lo-encuentra-el-inventario", opcionesBajada{inventarioSinRescate: true}, "I-inventario"},
		{"reestampa-fallida-lo-encuentra-el-inventario", opcionesBajada{inventarioSinRescate: true}, "I-inventario"},
		{"reenvio-apk-viejo-no-borra-la-promesa", opcionesBajada{reenvioBorra: true}, "I10"},
		{"reenvio-distinto-responde-422", opcionesBajada{reenvioBorra: true}, "5.2.3"},
		{"relleno-t6-tras-paso-7-sube-epoch", opcionesBajada{rellenoSinEpoch: true}, "I-bajada"},
		{"relleno-t6-tras-paso-7-sube-epoch", opcionesBajada{epochIgnorado: true}, "I-bajada"},
		{"cambio-de-zona-no-toca-visit", opcionesBajada{bajadaEscribeSalida: true}, "I8"},
		{"cambio-de-zona-no-toca-visit", opcionesBajada{cambioZonaConCursor: true}, "I6"},
	}
	for _, c := range casos {
		t.Run(c.semilla+"/"+c.quiere, func(t *testing.T) {
			t.Parallel()
			rojaCon(t, c.semilla, c.op, c.quiere)
		})
	}
}

// TestSim_EVIS070_SaltoMenorQueNNoSeDeclara: un salto atrás menor que N no
// abre hueco (la marca lo absorbe) y por eso no se declara; uno de N o más sí.
func TestSim_EVIS070_SaltoMenorQueNNoSeDeclara(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		d        int64
		declarar bool
	}{{-nMs / 2, false}, {-nMs, true}, {-2 * nMs, true}} {
		m := nuevoMundoB(70, opcionesBajada{})
		m.aplicar(AccionB{Nombre: "ajena"})
		m.aplicar(AccionB{Nombre: "avanzar", D: 2 * nMs})
		m.aplicar(AccionB{Nombre: "bajar", Limite: 5, Paginas: 3})
		m.aplicar(AccionB{Nombre: "salto_reloj", D: c.d})
		m.aplicar(AccionB{Nombre: "ajena"})
		declaradas := 0
		for _, f := range m.repo.filas {
			for _, v := range f.versiones {
				if v.cubierta == cubiertaSaltoReloj {
					declaradas++
				}
			}
		}
		if (declaradas > 0) != c.declarar {
			t.Fatalf("salto %s: declaradas=%d, se esperaba declarar=%v", ms(c.d), declaradas, c.declarar)
		}
		m.drenar()
		if err := m.verificarFinal(); err != nil {
			t.Fatalf("salto %s: %v\n%s", ms(c.d), err, volcar(m.h))
		}
	}
}
