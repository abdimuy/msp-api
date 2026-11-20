package visitasfb

import (
	"fmt"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

// La cota de la bajada (E-VIS-056): solo UPDATED_AT ≤ ahora − N, y el cursor
// par nunca pasa de ahora − N.

var t0 = time.Date(2026, 10, 18, 17, 0, 0, 0, time.UTC)

func TestEVIS056_MarcaSeguraEsAhoraMenosN(t *testing.T) {
	t.Parallel()
	m := MarcaSeguraEn(t0, RetrasoBajadaPorOmision)
	assert.Equal(t, t0.Add(-30*time.Second), m.Upper)
	assert.Equal(t, t0, m.Ahora)

	// Monotónico fuera: la marca se compara contra relojes de pared.
	conMono := time.Now()
	m = MarcaSeguraEn(conMono, time.Second)
	assert.Equal(t, conMono.Round(0).UTC().Add(-time.Second), m.Upper)
	assert.NotContains(t, m.Upper.String(), "m=", "sin lectura monotónica")
}

func TestEVIS056_LeerMarcaSeguraUsaElRelojDeLaEstampa(t *testing.T) {
	t.Parallel()
	reloj := nuevoReloj()
	r := New(nil, reloj, WithRetrasoBajada(10*time.Second))
	assert.Equal(t, reloj.Now().Add(-10*time.Second), r.LeerMarcaSegura().Upper)
	reloj.avanzar(time.Minute)
	assert.Equal(t, reloj.Now().Add(-10*time.Second), r.LeerMarcaSegura().Upper)
}

func TestEVIS056_CursorTrasPagina(t *testing.T) {
	t.Parallel()
	m := MarcaSeguraEn(t0, 30*time.Second)
	recibido := t0.Add(-time.Hour)
	idR := "aaaa"

	// Página vacía: el cursor recibido y after_id nulo.
	c, err := CursorTrasPagina(Cursor{UpdatedAt: &recibido, AfterID: &idR}, nil, m)
	require.NoError(t, err)
	require.NotNil(t, c.UpdatedAt)
	assert.Equal(t, recibido, *c.UpdatedAt)
	assert.Nil(t, c.AfterID)

	c, err = CursorTrasPagina(Cursor{}, nil, m)
	require.NoError(t, err)
	assert.Nil(t, c.UpdatedAt)
	assert.Nil(t, c.AfterID)

	// Justo en la marca: vale.
	c, err = CursorTrasPagina(Cursor{}, &PosicionCursor{UpdatedAt: m.Upper, ID: "b"}, m)
	require.NoError(t, err)
	assert.Equal(t, m.Upper, *c.UpdatedAt)
	assert.Equal(t, "b", *c.AfterID)

	// Un nanosegundo después de la marca: error, nunca un cursor que salte.
	_, err = CursorTrasPagina(Cursor{}, &PosicionCursor{UpdatedAt: m.Upper.Add(time.Nanosecond), ID: "b"}, m)
	require.ErrorIs(t, err, errCursorSobreLaMarca)

	// Hacia atrás: error.
	_, err = CursorTrasPagina(Cursor{UpdatedAt: &recibido, AfterID: &idR}, &PosicionCursor{UpdatedAt: recibido, ID: "a"}, m)
	require.ErrorIs(t, err, errCursorRetrocede)
}

// Propiedad: para cualquier página, el cursor resultante no pasa la marca, no
// retrocede, y una página vacía nunca inventa posición.
func TestEVIS056_PropiedadCursorNuncaPasaLaMarca(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		n := time.Duration(rapid.Int64Range(1, int64(5*time.Minute)).Draw(rt, "n"))
		ahora := t0.Add(time.Duration(rapid.Int64Range(-int64(48*time.Hour), int64(48*time.Hour)).Draw(rt, "ahora")))
		m := MarcaSeguraEn(ahora, n)
		var recibido Cursor
		if rapid.Bool().Draw(rt, "con_cursor") {
			u := m.Upper.Add(-time.Duration(rapid.Int64Range(0, int64(time.Hour)).Draw(rt, "atras")))
			id := rapid.StringMatching(`[0-9a-f]{0,4}`).Draw(rt, "id_recibido")
			recibido = Cursor{UpdatedAt: &u, AfterID: &id}
		}
		var ultima *PosicionCursor
		if rapid.Bool().Draw(rt, "con_filas") {
			ultima = &PosicionCursor{
				UpdatedAt: m.Upper.Add(time.Duration(rapid.Int64Range(-int64(2*time.Hour), int64(time.Minute)).Draw(rt, "u"))),
				ID:        rapid.StringMatching(`[0-9a-f]{1,4}`).Draw(rt, "id"),
			}
		}
		c, err := CursorTrasPagina(recibido, ultima, m)
		if err != nil {
			// Solo se niega a lo que de verdad pasaría la marca o retrocedería.
			pasa := ultima != nil && ultima.UpdatedAt.After(m.Upper)
			atras := ultima != nil && recibido.UpdatedAt != nil &&
				antesDe(ultima.UpdatedAt, ultima.ID, *recibido.UpdatedAt, derefID(recibido.AfterID))
			if !pasa && !atras {
				rt.Fatalf("error sin causa: %v", err)
			}
			return
		}
		if c.UpdatedAt != nil && c.UpdatedAt.After(m.Upper) {
			rt.Fatalf("cursor %v pasa la marca %v", *c.UpdatedAt, m.Upper)
		}
		if (c.UpdatedAt == nil) && (c.AfterID != nil) {
			rt.Fatalf("after_id sin cursor")
		}
		if ultima == nil {
			if c.AfterID != nil {
				rt.Fatalf("página vacía con after_id")
			}
			if (recibido.UpdatedAt == nil) != (c.UpdatedAt == nil) ||
				(recibido.UpdatedAt != nil && !recibido.UpdatedAt.Equal(*c.UpdatedAt)) {
				rt.Fatalf("página vacía cambió el cursor")
			}
		}
	})
}

// ─── Modelo del sistema: escritores con las tres reglas + lector paginado ───
//
// Cada escritor: abre su transacción en `inicio`, estampa t1 justo antes de
// escribir, tarda `trabajo` hasta el final del closure (fotos, pausas, un
// bloqueo), autocomprueba con estampaVieja (regla 2, a lo más 3 intentos),
// manda el COMMIT, que ATERRIZA `aterriza` después y REGRESA `regresa`
// después de aterrizar; con estampaVieja tras el COMMIT, reestampa (regla 3)
// con una transacción que aterriza `reestampa` después. El lector corre en
// instantes al azar con MarcaSeguraEn y CursorTrasPagina, páginas de
// `limite`. Fuera del modelo, a propósito: el COMMIT incierto y los saltos de
// reloj hacia atrás mayores que N (los cubre el inventario de T10/T18).

type versionFila struct {
	id      string
	estampa time.Time
	visible time.Time
}

type modelo struct {
	n          time.Duration
	versiones  []versionFila
	confirmada map[string]bool
}

type escritor struct {
	inicio    time.Duration
	trabajo   []time.Duration // por intento
	aterriza  time.Duration
	regresa   time.Duration
	reestampa time.Duration
}

func (m *modelo) correrEscritor(id string, e escritor, conRegla2, conRegla3 bool) {
	ahora := t0.Add(e.inicio)
	for intento := range IntentosEscrituraMax {
		t1 := ahora
		fin := t1.Add(e.trabajo[intento])
		if conRegla2 && estampaVieja(fin, t1, m.n) {
			ahora = fin // revertido; el siguiente intento estampa de nuevo
			continue
		}
		visible := fin.Add(e.aterriza)
		m.versiones = append(m.versiones, versionFila{id: id, estampa: t1, visible: visible})
		m.confirmada[id] = true
		regreso := visible.Add(e.regresa)
		if conRegla3 && estampaVieja(regreso, t1, m.n) {
			t2 := regreso
			m.versiones = append(m.versiones, versionFila{id: id, estampa: t2, visible: t2.Add(e.reestampa)})
		}
		return
	}
}

// filaEn son las filas visibles en el instante r: por id, la última versión
// que ya aterrizó, en el orden de la consulta. A igual instante gana la
// escrita después (m.versiones está en orden de escritura): la reestampa
// confirma después de su original, como en producción
// (TestEVIS070_ModeloEmpateLaReestampaGanaComoEnProduccion).
func (m *modelo) filaEn(r time.Time) []versionFila {
	ultima := map[string]versionFila{}
	for _, v := range m.versiones {
		if v.visible.After(r) {
			continue
		}
		if u, ok := ultima[v.id]; !ok || !v.visible.Before(u.visible) {
			ultima[v.id] = v
		}
	}
	out := make([]versionFila, 0, len(ultima))
	for _, v := range ultima {
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		return antesDe(out[i].estampa, out[i].id, out[j].estampa, out[j].id)
	})
	return out
}

// leer corre el lector en r desde cur y devuelve el cursor nuevo y los ids
// entregados, con las funciones de producción.
func (m *modelo) leer(t interface{ Fatalf(string, ...any) }, r time.Time, cur Cursor, limite int) (Cursor, []string) {
	marca := MarcaSeguraEn(r, m.n)
	var entregados []string
	for {
		var pagina []versionFila
		for _, v := range m.filaEn(r) {
			if v.estampa.After(marca.Upper) {
				continue
			}
			if cur.UpdatedAt != nil && !antesDe(*cur.UpdatedAt, derefID(cur.AfterID), v.estampa, v.id) {
				continue
			}
			pagina = append(pagina, v)
			if len(pagina) == limite {
				break
			}
		}
		var ultima *PosicionCursor
		if len(pagina) > 0 {
			u := pagina[len(pagina)-1]
			ultima = &PosicionCursor{UpdatedAt: u.estampa, ID: u.id}
		}
		nuevo, err := CursorTrasPagina(cur, ultima, marca)
		if err != nil {
			t.Fatalf("cursor: %v", err)
		}
		if nuevo.AfterID != nil {
			cur = nuevo
		}
		for _, v := range pagina {
			entregados = append(entregados, v.id)
		}
		if len(pagina) < limite {
			return cur, entregados
		}
	}
}

func dibujarEscritor(t *rapid.T, i int, n time.Duration) escritor {
	d := func(nombre string, tope time.Duration) time.Duration {
		return time.Duration(rapid.Int64Range(0, int64(tope)).Draw(t, fmt.Sprintf("%s_%d", nombre, i)))
	}
	e := escritor{inicio: d("inicio", 20*n), aterriza: d("aterriza", 3*n), regresa: d("regresa", n), reestampa: d("reestampa", n/2-1)}
	for k := range IntentosEscrituraMax {
		e.trabajo = append(e.trabajo, d(fmt.Sprintf("trabajo%d", k), 3*n))
	}
	return e
}

func correrModelo(t *rapid.T, conRegla2, conRegla3 bool) []string {
	n := 2 * time.Second
	m := &modelo{n: n, confirmada: map[string]bool{}}
	escritores := rapid.IntRange(1, 12).Draw(t, "escritores")
	for i := range escritores {
		m.correrEscritor(fmt.Sprintf("%04d", i), dibujarEscritor(t, i, n), conRegla2, conRegla3)
	}
	lecturas := rapid.SliceOfN(rapid.Int64Range(0, int64(30*n)), 1, 40).Draw(t, "lecturas")
	sort.Slice(lecturas, func(i, j int) bool { return lecturas[i] < lecturas[j] })
	lecturas = append(lecturas, int64(60*n)) // una lectura final, con todo ya aterrizado
	limite := rapid.IntRange(1, 5).Draw(t, "limite")
	vistos := map[string]bool{}
	var cur Cursor
	for _, l := range lecturas {
		var ids []string
		cur, ids = m.leer(t, t0.Add(time.Duration(l)), cur, limite)
		for _, id := range ids {
			vistos[id] = true
		}
	}
	var faltan []string
	for id := range m.confirmada {
		if !vistos[id] {
			faltan = append(faltan, id)
		}
	}
	return faltan
}

// Propiedad del sistema: con las reglas 2 y 3, toda visita confirmada llega
// al lector, sin importar cuánto tarde el closure, el COMMIT en aterrizar o en
// regresar, ni cómo se intercalen las lecturas y el tamaño de página.
func TestEVIS056_PropiedadNingunaConfirmadaSePierde(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		if faltan := correrModelo(rt, true, true); len(faltan) > 0 {
			rt.Fatalf("confirmadas que el lector nunca vio: %v", faltan)
		}
	})
}

// Control positivo del modelo: sin las reglas, el mismo modelo SÍ pierde
// filas (el commit tardío por debajo del cursor), así que el verde de arriba
// no es porque el modelo no pueda perder nada.
func TestEVIS056_ControlPositivoSinReglasSePierde(t *testing.T) {
	t.Parallel()
	n := 2 * time.Second
	m := &modelo{n: n, confirmada: map[string]bool{}}
	// T1 estampa en 0 y su COMMIT aterriza en 3N; T2 estampa en N y confirma ya.
	tardio := escritor{inicio: 0, trabajo: []time.Duration{3 * n, 0, 0}}
	rapido := escritor{inicio: n, trabajo: []time.Duration{0, 0, 0}}
	m.correrEscritor("0001", tardio, false, false)
	m.correrEscritor("0002", rapido, false, false)
	var cur Cursor
	vistos := map[string]bool{}
	for _, r := range []time.Duration{2*n + n/2, 10 * n} {
		var ids []string
		cur, ids = m.leer(t, t0.Add(r), cur, 10)
		for _, id := range ids {
			vistos[id] = true
		}
	}
	assert.True(t, vistos["0002"])
	assert.False(t, vistos["0001"], "control positivo: sin reglas el commit tardío se pierde")

	// Y con solo la regla 2 (sin reestampa) también, si el COMMIT tarda en
	// aterrizar después de la autocomprobación: la regla 3 hace falta.
	m = &modelo{n: n, confirmada: map[string]bool{}}
	m.correrEscritor("0001", escritor{trabajo: []time.Duration{0, 0, 0}, aterriza: 3 * n}, true, false)
	m.correrEscritor("0002", rapido, true, false)
	cur, vistos = Cursor{}, map[string]bool{}
	for _, r := range []time.Duration{2*n + n/2, 10 * n} {
		var ids []string
		cur, ids = m.leer(t, t0.Add(r), cur, 10)
		for _, id := range ids {
			vistos[id] = true
		}
	}
	assert.False(t, vistos["0001"], "control positivo: sin la regla 3 el COMMIT lento se pierde")
}

// TestEVIS070_ModeloEmpateLaReestampaGanaComoEnProduccion congela el caso
// que rapid encontró (1 de ~20,000; ya fallaba desde 191b315, re-revisión de
// T12): con reestampa = 0 y regresa = 0, la versión original y la reestampa
// aterrizan en el MISMO instante. El modelo se quedaba con la original
// (estampa 0, bajo el cursor) y "perdía" la fila. En producción la
// reestampa es otra transacción que empieza después de que el COMMIT
// regresó, así que confirma después: la versión visible es la reestampada.
// Es un defecto del modelo, no de producción.
func TestEVIS070_ModeloEmpateLaReestampaGanaComoEnProduccion(t *testing.T) {
	t.Parallel()
	n := 2 * time.Second
	m := &modelo{n: n, confirmada: map[string]bool{}}
	for i := range 10 {
		e := escritor{trabajo: []time.Duration{0, 0, 0}}
		if i == 8 {
			e.aterriza = 3 * n
		}
		m.correrEscritor(fmt.Sprintf("%04d", i), e, true, true)
	}
	vistos := map[string]bool{}
	var cur Cursor
	for _, r := range []time.Duration{n, 60 * n} {
		var ids []string
		cur, ids = m.leer(t, t0.Add(r), cur, 1)
		for _, id := range ids {
			vistos[id] = true
		}
	}
	assert.True(t, vistos["0008"], "la reestampa que aterriza a la vez que su original es la versión visible")
	assert.Len(t, vistos, 10)
}
