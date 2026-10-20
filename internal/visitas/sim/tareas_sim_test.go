package sim

import (
	"context"
	"errors"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"pgregory.net/rapid"
)

// Pruebas del mundo de las tareas (P3 Tarea 7, E-VIS-102). El mundo y sus
// invariantes están en tareas_mundo_test.go.

func accionAleatoriaT(r *rand.Rand) AccionT {
	a := AccionT{Cual: r.IntN(1000)}
	switch k := r.IntN(100); {
	case k < 25:
		a.Nombre, a.Modo, a.Dias, a.Hora = "asignar", r.IntN(5), r.IntN(4), r.IntN(2) == 0
	case k < 35:
		a.Nombre, a.Modo = "cancelar", r.IntN(2)
	case k < 45:
		a.Nombre, a.Falla, a.Dias, a.Hora = "reemplazar", r.IntN(3) == 0, r.IntN(4), r.IntN(2) == 0
	case k < 55:
		a.Nombre, a.Limite = "pull", 1+r.IntN(3)
	case k < 59:
		a.Nombre = "perder_push"
	case k < 67:
		a.Nombre, a.Hora = "pagar", r.IntN(2) == 0
	default:
		a.Nombre = "avanzar"
		a.D = int64([]time.Duration{
			time.Second, 10 * time.Second, nBajada, 2 * time.Minute, periodoTareas,
			time.Hour, 24 * time.Hour, 15 * 24 * time.Hour,
		}[r.IntN(8)] / time.Millisecond)
	}
	return a
}

func guionAleatorioT(semilla uint64, pasos int) []AccionT {
	r := rand.New(rand.NewPCG(semilla, 7070))
	out := make([]AccionT, 0, pasos)
	for range pasos {
		out = append(out, accionAleatoriaT(r))
	}
	return out
}

func correrGuionT(semilla uint64, g []AccionT, op opcionesTareas) (*mundoT, error) {
	m := nuevoMundoT(semilla, op)
	for _, a := range g {
		m.aplicar(a)
		if err := m.verificar(); err != nil {
			return m, err
		}
	}
	return m, m.drenar()
}

// ─── rapid ─────────────────────────────────────────────────────────────────

type maquinaT struct{ m *mundoT }

func (q *maquinaT) Paso(t *rapid.T) {
	r := rand.New(rand.NewPCG(rapid.Uint64().Draw(t, "paso"), 7070))
	q.m.aplicar(accionAleatoriaT(r))
}

func (q *maquinaT) Check(t *rapid.T) {
	if err := q.m.verificar(); err != nil {
		t.Fatalf("%v\nguion: %+v\nhistorial:\n%s", err, q.m.guion, volcar(q.m.h))
	}
}

func propiedadT(op opcionesTareas) func(*rapid.T) {
	return func(t *rapid.T) {
		m := nuevoMundoT(rapid.Uint64().Draw(t, "semilla"), op)
		t.Repeat(rapid.StateMachineActions(&maquinaT{m: m}))
		if err := m.drenar(); err != nil {
			t.Fatalf("%v\nguion: %+v\nhistorial:\n%s", err, m.guion, volcar(m.h))
		}
	}
}

// TestSim_Tareas_EVIS102 es la parte exploradora: rapid con
// StateMachineActions sobre asignar (con doble envío seguido, concurrente y
// con otro contenido), cancelar, reemplazar (con INSERT fallido), pull,
// perder el push, pagos con y sin hora y el paso del tiempo, verificando
// I2, I4, I9 e I-llegada después de cada acción.
//
// Run: go test ./internal/visitas/sim/ -run TestSim_Tareas_EVIS102 -rapid.checks=2000.
func TestSim_Tareas_EVIS102(t *testing.T) {
	t.Parallel()
	rapid.Check(t, propiedadT(opcionesTareas{}))
}

// TestSim_Tareas_TodosLosPushPerdidos_EVIS102: la garantía de la Tarea 7 —
// toda tarea llega en ≤ 1 periodo (+ N) aunque se pierdan TODOS los push.
func TestSim_Tareas_TodosLosPushPerdidos_EVIS102(t *testing.T) {
	t.Parallel()
	rapid.Check(t, propiedadT(opcionesTareas{pushPerdidos: true}))
}

// ─── Cobertura: el control positivo de la simulación misma ────────────────

var clavesCoberturaT = []string{
	"doble=una", "doble=seguido", "doble=concurrente", "doble=distinto", "choque_llave",
	"segunda resultado=tarea_contenido_distinto", "segunda resultado=ok",
	"reemplazo falla=1", "reemplazo falla=0", "resultado=sim_insert_falla",
	"push_perdido", "push_en_camino", "otro_tema", "llegada=periodico", "llegada=manual",
	"has_more=1", "estado=pendiente", "estado=cancelada", "estado=atendida", "estado=no_atendida",
	"sin_hora", "con_hora",
	"doble=concurrente_distinto", "otra resultado=ok", // E-VIS-107
}

// TestSim_Tareas_CarreraOtroContenidoEs422_EVIS107: dos asignaciones
// concurrentes con el mismo id y distinto contenido; la que confirma primero
// gana (201) y la otra choca con la llave y responde 422
// tarea_contenido_distinto, nunca 201 con la tarea ajena (mutante M10).
func TestSim_Tareas_CarreraOtroContenidoEs422_EVIS107(t *testing.T) {
	t.Parallel()
	m, err := correrGuionT(1, []AccionT{{Nombre: "asignar", Modo: 4}, {Nombre: "asignar", Modo: 4, Cual: 1, Hora: true}}, opcionesTareas{})
	if err != nil {
		t.Fatalf("%v\n%s", err, volcar(m.h))
	}
	for _, clave := range []string{"doble=concurrente_distinto", "choque_llave", "resultado=tarea_contenido_distinto", "otra resultado=ok"} {
		if contar(m.h, clave) != 2 {
			t.Fatalf("se esperaban 2 eventos %q\n%s", clave, volcar(m.h))
		}
	}
}

// TestSim_Tareas_Cobertura_EVIS102 corre 400 guiones deterministas, sin
// defecto y con todos los push perdidos, y exige haber alcanzado cada camino.
func TestSim_Tareas_Cobertura_EVIS102(t *testing.T) {
	t.Parallel()
	cuenta := map[string]int{}
	for _, op := range []opcionesTareas{{}, {pushPerdidos: true}} {
		for semilla := uint64(1); semilla <= 200; semilla++ {
			m, err := correrGuionT(semilla, guionAleatorioT(semilla, pasosGuionT), op)
			if err != nil {
				t.Fatalf("semilla %d %+v: %v\nhistorial:\n%s", semilla, op, err, volcar(m.h))
			}
			for _, e := range m.h {
				for _, clave := range clavesCoberturaT {
					if strings.Contains(e.Tipo+" "+e.Detalle, clave) {
						cuenta[clave]++
					}
				}
			}
		}
	}
	for _, clave := range clavesCoberturaT {
		if cuenta[clave] == 0 {
			t.Errorf("cobertura: la simulación nunca alcanzó %q", clave)
		}
	}
	t.Logf("cobertura: %v", cuenta)
}

// ─── Controles positivos: un defecto por invariante ───────────────────────

func rojoEnT(t *testing.T, op opcionesTareas, quiere string) {
	t.Helper()
	for semilla := uint64(1); semilla <= 200; semilla++ {
		if _, err := correrGuionT(semilla, guionAleatorioT(semilla, pasosGuionT), op); err != nil {
			var ei *InvarianteError
			if !errors.As(err, &ei) || ei.Inv != quiere {
				t.Fatalf("control positivo: semilla %d falló por otra razón (quería %s): %v", semilla, quiere, err)
			}
			t.Logf("rojo como debe en la semilla %d: %v", semilla, err)
			return
		}
	}
	t.Fatalf("control positivo: 200 guiones no encontraron %s", quiere)
}

func TestSim_Tareas_ControlPositivo_EVIS102(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre string
		op     opcionesTareas
		quiere string
	}{
		{"sin_llave_unica", opcionesTareas{sinUnico: true}, "I2"},
		{"cursor_solo_tiempo", opcionesTareas{cursorSoloTiempo: true}, "I4"},
		{"ids_sin_marca", opcionesTareas{idsSinMarca: true}, "I4"},
		{"estado_guardado", opcionesTareas{estadoGuardado: true}, "I9"},
		{"sin_periodico_y_push_perdidos", opcionesTareas{sinPeriodico: true, pushPerdidos: true}, "I-llegada"},
		{"sin_periodico", opcionesTareas{sinPeriodico: true}, "I-llegada"},
		{"tx_no_atomica", opcionesTareas{txNoAtomica: true}, "I-reemplazo"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			rojoEnT(t, c.op, c.quiere)
		})
	}
}

// ─── Catálogo de fallas: un guion fijo por falla, verde sin defecto y rojo
// con el suyo ──────────────────────────────────────────────────────────────

func avanzarT(d time.Duration) AccionT {
	return AccionT{Nombre: "avanzar", D: int64(d / time.Millisecond)}
}

var catalogoT = []struct {
	nombre string
	guion  []AccionT
	exige  string
	op     opcionesTareas
	quiere string
}{
	{
		nombre: "doble-envio-concurrente-una-fila",
		guion:  []AccionT{{Nombre: "asignar", Modo: 2}, {Nombre: "asignar", Modo: 2, Cual: 1, Hora: true}},
		exige:  "choque_llave",
		op:     opcionesTareas{sinUnico: true}, quiere: "I2",
	},
	{
		nombre: "reemplazo-con-insert-fallido-no-cancela-la-vieja",
		guion:  []AccionT{{Nombre: "asignar"}, avanzarT(time.Minute), {Nombre: "reemplazar", Falla: true}},
		exige:  "resultado=sim_insert_falla",
		op:     opcionesTareas{txNoAtomica: true}, quiere: "I-reemplazo",
	},
	{
		nombre: "push-perdido-llega-por-el-periodico",
		guion: []AccionT{
			{Nombre: "perder_push"}, {Nombre: "asignar"}, avanzarT(periodoTareas + nBajada),
		},
		exige: "llegada=periodico",
		op:    opcionesTareas{sinPeriodico: true}, quiere: "I-llegada",
	},
	{
		nombre: "empate-de-estampa-cruza-la-pagina",
		guion: []AccionT{
			{Nombre: "asignar"},
			{Nombre: "asignar", Cual: 1},
			{Nombre: "asignar", Cual: 2},
			avanzarT(time.Minute),
			{Nombre: "pull", Limite: 1},
		},
		exige: "has_more=1",
		op:    opcionesTareas{cursorSoloTiempo: true}, quiere: "I4",
	},
	{
		nombre: "pago-sin-hora-atiende-y-el-estado-se-recalcula",
		guion: []AccionT{
			{Nombre: "asignar"}, avanzarT(time.Hour), {Nombre: "pagar"},
		},
		exige: "estado=atendida",
		op:    opcionesTareas{estadoGuardado: true}, quiere: "I9",
	},
	{
		nombre: "quince-dias-sin-atender-cierra",
		guion:  []AccionT{{Nombre: "asignar"}, avanzarT(15 * 24 * time.Hour)},
		exige:  "estado=no_atendida",
		op:     opcionesTareas{estadoGuardado: true}, quiere: "I9",
	},
}

func TestSim_Tareas_Catalogo_EVIS102(t *testing.T) {
	t.Parallel()
	for _, c := range catalogoT {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			m, err := correrGuionT(1, c.guion, opcionesTareas{})
			if err != nil {
				t.Fatalf("sin defecto: %v\n%s", err, volcar(m.h))
			}
			if !slices.ContainsFunc(m.h, func(e Evento) bool { return strings.Contains(e.Tipo+" "+e.Detalle, c.exige) }) {
				t.Fatalf("el guion no ejerció %q\n%s", c.exige, volcar(m.h))
			}
			m, err = correrGuionT(1, c.guion, c.op)
			var ei *InvarianteError
			if !errors.As(err, &ei) || ei.Inv != c.quiere {
				t.Fatalf("con el defecto debía romper %s; salió %v\n%s", c.quiere, err, volcar(m.h))
			}
		})
	}
}

// TestSim_Tareas_PushAntesDeLaMarcaNoTraeLaTarea_EVIS105 fija un hecho del
// contrato que el teléfono (P3 Tareas 11 y 14) tiene que respetar: el push
// sale tras el COMMIT y llega en segundos, pero la marca segura retiene la
// tarea N (30 s) en los cuatro canales. Un pull disparado por el push ANTES
// de N no la trae; uno después de N sí. Si el teléfono baja una sola vez al
// recibir el push, la tarea espera al periódico (≤ 15 min): el "aviso
// inmediato" no es inmediato salvo que el teléfono vuelva a bajar pasada N.
func TestSim_Tareas_PushAntesDeLaMarcaNoTraeLaTarea_EVIS105(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		tras time.Duration
		trae bool
	}{{time.Second, false}, {10 * time.Second, false}, {nBajada - time.Millisecond, false}, {nBajada, true}} {
		m := nuevoMundoT(105, opcionesTareas{sinPeriodico: true})
		m.aplicar(AccionT{Nombre: "asignar"})
		id := m.filas[0].ID().String()
		m.entregas = nil // el push llega cuando la prueba dice
		m.ahora = m.ahora.Add(c.tras)
		m.pull(ctx, "push", 2)
		if _, trae := m.tel.tareas[id]; trae != c.trae {
			t.Fatalf("pull %s tras el commit: trae=%v, se esperaba %v", c.tras, trae, c.trae)
		}
		page, _, err := m.svc.IDsTareasZona(ctx, zonaA, nil, "", 10)
		if err != nil {
			t.Fatal(err)
		}
		if slices.Contains(page, id) != c.trae {
			t.Fatalf("ids %s tras el commit: el inventario y el sync deben retenerla igual", c.tras)
		}
	}
	// Con la latencia sorteada del mundo (0.5–10 s) un pull disparado por un
	// push solo trae tareas escritas hace más de N (las de pushes anteriores):
	// nunca la que lo disparó. Se informa cuántas llegaron por cada camino.
	porPush, porPeriodico := 0, 0
	for semilla := uint64(1); semilla <= 200; semilla++ {
		m, err := correrGuionT(semilla, guionAleatorioT(semilla, pasosGuionT), opcionesTareas{})
		if err != nil {
			t.Fatal(err)
		}
		porPush += contar(m.h, "llegada=push")
		porPeriodico += contar(m.h, "llegada=periodico")
	}
	t.Logf("versiones que llegaron en 200 guiones: por el pull del push %d, por el periódico %d", porPush, porPeriodico)
}

func contar(h []Evento, clave string) int {
	n := 0
	for _, e := range h {
		if strings.Contains(e.Tipo+" "+e.Detalle, clave) {
			n++
		}
	}
	return n
}
