package sim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// ─── Agente adversario (plan visitas P1, Tarea 19; spec §8.7) ──────────────
//
// Los escenarios del adversario que el código RESISTE son semillas normales
// en testdata/semillas/ (las corre TestSim_SemillasCongeladas). Los que el
// código NO resiste —el escenario "pasa": la visita o su foto se pierde— viven
// aparte, en testdata/semillas-adversario-rojas/, y esta prueba exige que
// SIGAN rompiendo el invariante que dicen. Es una prueba ESPERADA-ROJA
// invertida a propósito para no dejar la suite en rojo: está verde mientras
// el defecto exista y se pone roja el día que alguien lo arregle. Ese día la
// semilla se mueve a testdata/semillas/ (donde tiene que quedar verde) y se
// borra de aquí. El coordinador decide el arreglo; el adversario no toca el
// código de producción.
//
// Estado al integrar (2026-10-18, rama feat/visitas-p1-e030):
//   - commit-ambiguo-con-replay-concurrente (E-VIS-030) se arregló con T4b
//     (E-VIS-027) más la regla de E-VIS-030 y vive en testdata/semillas/ como
//     adversario-commit-ambiguo-con-replay-concurrente.
//   - cancelacion-tras-commit-con-replay-concurrente quedó FUERA: la compuerta
//     antes de E-VIS-030 la REFUTÓ (una cancelación del contexto después de un
//     COMMIT que ya quedó no hace que la llamada de commit devuelva error; no
//     se reprodujo contra Firebird real). Modelaba un error que no existe, y
//     una semilla así no prueba nada. Si alguien lo mide, vuelve.
//   - proxy-refleja-la-peticion-sin-fotos (E-VIS-033a) sigue aquí: documentado
//     sin cambio.

const dirAdversarioRojas = "testdata/semillas-adversario-rojas"

// guionRojo es un guion de testdata/semillas-adversario-rojas: el formato de
// Guion más el invariante que hoy rompe.
type guionRojo struct {
	Guion

	Rompe string `json:"rompe"`
}

func cargarGuionesRojos(t *testing.T) []guionRojo {
	t.Helper()
	rutas, err := filepath.Glob(filepath.Join(dirAdversarioRojas, "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]guionRojo, 0, len(rutas))
	for _, r := range rutas {
		b, err := os.ReadFile(filepath.Clean(r))
		if err != nil {
			t.Fatal(err)
		}
		var g guionRojo
		if err := json.Unmarshal(b, &g); err != nil {
			t.Fatalf("%s: %v", r, err)
		}
		if g.Rompe == "" {
			t.Fatalf("%s: falta \"rompe\" (el invariante que la semilla rompe hoy)", r)
		}
		out = append(out, g)
	}
	return out
}

// TestSim_Adversario_EsperadasRojas corre cada semilla roja del adversario y
// exige que (1) ejerza lo que dice (Exige, el control positivo de que la falla
// ocurrió) y (2) rompa exactamente el invariante de "rompe". Si una deja de
// romperlo, el defecto se arregló (o la semilla dejó de ejercerlo): moverla a
// testdata/semillas/.
func TestSim_Adversario_EsperadasRojas(t *testing.T) {
	t.Parallel()
	gs := cargarGuionesRojos(t)
	if len(gs) == 0 {
		t.Skip("sin semillas rojas del adversario")
	}
	for _, g := range gs {
		m, err := correrGuion(g.Guion, opcionesMundo{}, nuevoMundo)
		var ei *InvarianteError
		if err == nil || !asInv(err, &ei) || ei.Inv != g.Rompe {
			t.Errorf("%s: se esperaba que rompiera %s y salió %v; si se arregló, mover la semilla a testdata/semillas/\n%s",
				g.Nombre, g.Rompe, err, volcar(m.finales()))
			continue
		}
		if falta := faltantes(m.finales(), g.Exige); len(falta) > 0 {
			t.Errorf("%s: rompe %s pero no ejerció %q (el rojo no prueba lo que dice)\n%s", g.Nombre, g.Rompe, falta, volcar(m.finales()))
			continue
		}
		t.Logf("%s: ROJO como se espera hoy: %v\n%s", g.Nombre, err, volcar(m.finales()))
	}
}

// TestSim_Adversario_ProxyReflejaLaInversaLaDevuelve: la semilla roja
// proxy-refleja-la-peticion-sin-fotos rompe I3 en la marca, pero la capa 5 la
// recupera: la reconciliación inversa no la encuentra en by-ids, la devuelve a
// pendiente y el reenvío la entrega. Fija que el daño es TRANSITORIO (I1 se
// recupera) y que depende de que la inversa corra (E-VIS-033).
func TestSim_Adversario_ProxyReflejaLaInversaLaDevuelve(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(3033, [numFallas]float64{})
	id := m.capturar(false, pesoNormal, 0, 0)
	m.reflejarProximo = true
	m.intentarUna(0, []string{"ninguna"})
	if fila, _ := m.srv.estadoDe(id); fila || m.tel.salida[id].estado() != "confirmada" {
		t.Fatalf("control: se esperaba confirmada en el teléfono y ausente en el servidor; fila=%v estado=%s", fila, m.tel.salida[id].estado())
	}
	m.reconciliacionInversa()
	if m.tel.salida[id].estado() != "pendiente" {
		t.Fatalf("la inversa debía devolverla a pendiente: %s", m.tel.salida[id].estado())
	}
	m.repararRedYDrenar()
	if fila, _ := m.srv.estadoDe(id); !fila || m.tel.salida[id].estado() != "confirmada" {
		t.Fatalf("tras drenar debía estar en el servidor y confirmada; fila=%v estado=%s", fila, m.tel.salida[id].estado())
	}
}

// TestSim_EVIS030_CommitAmbiguoConReplayConservaLaFoto era
// TestSim_Adversario_CommitAmbiguoConReplayNoLoRecuperaNadie: después de la
// semilla del adversario commit-ambiguo-con-replay-concurrente ninguna capa
// reparaba la foto (la inversa ve la visita en by-ids y el teléfono ya borró
// su archivo). Con T4b y la regla de E-VIS-030 el commit con error no borra
// nada: la fila confirmada conserva su archivo y el verificador final queda
// verde.
func TestSim_EVIS030_CommitAmbiguoConReplayConservaLaFoto(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(3030, [numFallas]float64{})
	id := m.capturar(false, pesoNormal, 1, 0)
	m.intentarUna(0, []string{"retener:tras_commit:sigue", CommitAmbiguo.String()})
	m.reintentarLaRetenida()
	m.liberarRetenida(true)
	m.reconciliacionInversa()
	m.repararRedYDrenar()
	v := m.tel.salida[id]
	fila, enDisco := m.srv.estadoDe(id)
	if v.estado() != "confirmada" || !fila || len(enDisco) != 1 {
		t.Fatalf("E-VIS-030: se esperaba confirmada con la foto en el servidor: estado=%s fila=%v disco=%v", v.estado(), fila, enDisco)
	}
	if err := m.verificarFinal(); err != nil {
		t.Fatalf("E-VIS-030: el verificador final debía quedar verde: %v", err)
	}
}

// TestSim_EVIS030_CommitTardioConservaElArchivo: el COMMIT devuelve error y
// las filas aterrizan después de que el servicio respondió (ventana MEDIDA
// por la compuerta antes de E-VIS-030). La fila tiene que quedar con su
// archivo y el teléfono confirmar por el GET. Con T4b sola la relectura ve la
// visita ausente y borra: fila sin archivo y la visita resguardada.
func TestSim_EVIS030_CommitTardioConservaElArchivo(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(3034, [numFallas]float64{})
	id := m.capturar(false, pesoNormal, 1, 0)
	m.intentarUna(0, []string{CommitAmbiguo.String() + ":tardio"})
	if err := m.verificar(); err != nil {
		t.Fatal(err)
	}
	fila, fotos := m.srv.estadoDe(id)
	v := m.tel.salida[id]
	t.Logf("E-VIS-030 commit tardío: fila=%v fotosEnDisco=%d estado=%s", fila, len(fotos), v.estado())
	if !fila || len(fotos) != 1 {
		t.Fatalf("E-VIS-030: se esperaba la fila tardía CON su archivo; fila=%v fotos=%v", fila, fotos)
	}
	if v.estado() != "confirmada" {
		t.Fatalf("E-VIS-030: se esperaba confirmada por el GET; estado=%s", v.estado())
	}
}
