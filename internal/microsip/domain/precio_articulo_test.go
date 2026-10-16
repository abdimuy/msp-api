package domain

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"
)

var tipos = TiposPrecio{Contado: 8437, CortoPlazo: 6925, LargoPlazo: 42}

var (
	lista   = PrecioLista{PrecioEmpresaID: 42, Nombre: "Precio de lista", Precio: "6150.000000"}
	cuatro  = PrecioLista{PrecioEmpresaID: 6925, Nombre: "Precio 4 Meses", Precio: "4100.000000"}
	unMes   = PrecioLista{PrecioEmpresaID: 8437, Nombre: "Precio 1 Meses", Precio: "3485.000000"}
	contado = PrecioLista{PrecioEmpresaID: 8941, Nombre: "Precio de Contado", Precio: "3000.000000"}
)

// legado is the legacy string order: largo → corto → contado (contado last,
// old APKs read lastOrNull() as contado).
const legado = "Precio de lista:6150.000000,Precio 4 Meses:4100.000000,Precio 1 Meses:3485.000000"

func tiposDe(ps []PrecioArticulo) []TipoPrecio {
	out := make([]TipoPrecio, 0, len(ps))
	for _, p := range ps {
		out = append(out, p.Tipo)
	}
	return out
}

// TestE_INF_017_OrdenarPrecios_TodasLasPermutaciones: the six arrival orders
// of the three lists (dev measured 42,6925,8437 for 5,685 articles) all yield
// contado → corto → largo, and the same legacy string.
func TestE_INF_017_OrdenarPrecios_TodasLasPermutaciones(t *testing.T) {
	t.Parallel()
	perms := [][]PrecioLista{
		{lista, cuatro, unMes},
		{lista, unMes, cuatro},
		{cuatro, lista, unMes},
		{cuatro, unMes, lista},
		{unMes, lista, cuatro},
		{unMes, cuatro, lista},
	}
	for i, in := range perms {
		a := NuevoArticuloAlmacen(1, "ROPERO", 2, 3, "MUEBLES", in, tipos)
		assert.Equal(t, legado, a.Precios, "perm %d", i)
		assert.Equal(t, []TipoPrecio{
			TipoPrecioContado, TipoPrecioCortoPlazo, TipoPrecioLargoPlazo,
		}, tiposDe(a.PreciosOrdenados), "perm %d", i)
		assert.Equal(t, 8437, a.PreciosOrdenados[0].PrecioEmpresaID)
		assert.Equal(t, "3485.000000", a.PreciosOrdenados[0].Precio)
	}
}

func TestE_INF_017_OrdenarPrecios_Casos(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name       string
		in         []PrecioLista
		wantLegado string
		wantTipos  []TipoPrecio
	}{
		{"sin precios", nil, "", []TipoPrecio{}},
		{
			"sólo lista",
			[]PrecioLista{lista},
			"Precio de lista:6150.000000",
			[]TipoPrecio{TipoPrecioLargoPlazo},
		},
		{
			"falta corto: se omite, no se inventa",
			[]PrecioLista{lista, unMes},
			"Precio de lista:6150.000000,Precio 1 Meses:3485.000000",
			[]TipoPrecio{TipoPrecioContado, TipoPrecioLargoPlazo},
		},
		{
			"lista no clasificada va al principio del legado y fuera del arreglo",
			[]PrecioLista{contado, lista, cuatro, unMes},
			"Precio de Contado:3000.000000," + legado,
			[]TipoPrecio{TipoPrecioContado, TipoPrecioCortoPlazo, TipoPrecioLargoPlazo},
		},
		{
			"dos listas no clasificadas: por id ascendente, sin importar la llegada",
			[]PrecioLista{{PrecioEmpresaID: 9000, Nombre: "Z", Precio: "1"}, contado, unMes},
			"Precio de Contado:3000.000000,Z:1,Precio 1 Meses:3485.000000",
			[]TipoPrecio{TipoPrecioContado},
		},
		{
			"clasifica por id, no por nombre: renombrar no cambia el tipo",
			[]PrecioLista{{PrecioEmpresaID: 42, Nombre: "CONTADO", Precio: "9"}, {PrecioEmpresaID: 8437, Nombre: "CREDITO", Precio: "1"}},
			"CONTADO:9,CREDITO:1",
			[]TipoPrecio{TipoPrecioContado, TipoPrecioLargoPlazo},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := NuevoArticuloAlmacen(1, "X", 1, 1, "L", tc.in, tipos)
			assert.Equal(t, tc.wantLegado, a.Precios)
			assert.Equal(t, tc.wantTipos, tiposDe(a.PreciosOrdenados))
			assert.NotNil(t, a.PreciosOrdenados)
		})
	}
}

func TestTiposPrecio_Tipo(t *testing.T) {
	t.Parallel()
	assert.Equal(t, TipoPrecioContado, tipos.Tipo(8437))
	assert.Equal(t, TipoPrecioCortoPlazo, tipos.Tipo(6925))
	assert.Equal(t, TipoPrecioLargoPlazo, tipos.Tipo(42))
	assert.Equal(t, TipoPrecioSinClasificar, tipos.Tipo(8941))
	assert.Equal(t, TipoPrecioSinClasificar, tipos.Tipo(0))
}

func genPrecios(t *rapid.T) []PrecioLista {
	ids := []int{42, 6925, 8437, 8941, 1, 99999}
	n := rapid.IntRange(0, 8).Draw(t, "n")
	out := make([]PrecioLista, 0, n)
	for i := range n {
		id := rapid.SampledFrom(ids).Draw(t, "id"+strconv.Itoa(i))
		out = append(out, PrecioLista{
			PrecioEmpresaID: id,
			Nombre:          rapid.SampledFrom([]string{"A", "B:c", "d,e", ""}).Draw(t, "nombre"+strconv.Itoa(i)),
			Precio:          strconv.Itoa(rapid.IntRange(0, 100000).Draw(t, "precio"+strconv.Itoa(i))) + ".000000",
		})
	}
	return out
}

func rango(tp TipoPrecio) int {
	switch tp {
	case TipoPrecioContado:
		return 0
	case TipoPrecioCortoPlazo:
		return 1
	case TipoPrecioLargoPlazo:
		return 2
	case TipoPrecioSinClasificar:
		return 3
	default:
		return 3
	}
}

// TestE_INF_017_Propiedad_OrdenIndependienteDeLaLlegada: for any input, the
// output is a permutation of the input, sorted by tier rank, every element
// classified by its own id, and identical for every arrival order.
func TestE_INF_017_Propiedad_OrdenIndependienteDeLaLlegada(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		in := genPrecios(rt)
		out := OrdenarPrecios(in, tipos)

		// Permutation: same multiset.
		require.Len(rt, out, len(in))
		key := func(id int, n, p string) string { return strconv.Itoa(id) + "|" + n + "|" + p }
		a := make([]string, 0, len(in))
		for _, p := range in {
			a = append(a, key(p.PrecioEmpresaID, p.Nombre, p.Precio))
		}
		b := make([]string, 0, len(out))
		for _, p := range out {
			b = append(b, key(p.PrecioEmpresaID, p.Nombre, p.Precio))
			require.Equal(rt, tipos.Tipo(p.PrecioEmpresaID), p.Tipo)
		}
		slices.Sort(a)
		slices.Sort(b)
		require.Equal(rt, a, b)

		// Sorted by tier.
		for i := 1; i < len(out); i++ {
			require.LessOrEqual(rt, rango(out[i-1].Tipo), rango(out[i].Tipo))
		}

		// Independent of arrival order.
		shuffled := slices.Clone(in)
		for i := len(shuffled) - 1; i > 0; i-- {
			j := rapid.IntRange(0, i).Draw(rt, "j"+strconv.Itoa(i))
			shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
		}
		require.Equal(rt, out, OrdenarPrecios(shuffled, tipos))

		// The structured array is exactly the classified subsequence.
		cls := PreciosClasificados(out)
		for _, p := range cls {
			require.NotEqual(rt, TipoPrecioSinClasificar, p.Tipo)
		}
		sin := 0
		for _, p := range out {
			if p.Tipo == TipoPrecioSinClasificar {
				sin++
			}
		}
		require.Len(rt, cls, len(out)-sin)
	})
}

// TestE_INF_017_Propiedad_LegadoTerminaEnContado: the APKs in the field read
// the LAST entry of the legacy string as contado. For any LIST() arrival
// order, when the article has a contado price the last entry is exactly it;
// the string never depends on arrival order; and its entries are exactly the
// input's (same multiset, byte-identical "NOMBRE:PRECIO").
func TestE_INF_017_Propiedad_LegadoTerminaEnContado(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		in := genPrecios(rt)
		legadoStr := PreciosLegado(OrdenarPrecios(in, tipos))

		shuffled := slices.Clone(in)
		for i := len(shuffled) - 1; i > 0; i-- {
			j := rapid.IntRange(0, i).Draw(rt, "j"+strconv.Itoa(i))
			shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
		}
		require.Equal(rt, legadoStr, PreciosLegado(OrdenarPrecios(shuffled, tipos)))

		want := make([]string, 0, len(in))
		var contados []string
		for _, p := range in {
			want = append(want, p.Nombre+":"+p.Precio)
			if p.PrecioEmpresaID == tipos.Contado {
				contados = append(contados, p.Nombre+":"+p.Precio)
			}
		}
		if len(in) == 0 {
			require.Empty(rt, legadoStr)
			return
		}
		// Same entries as the input. Some generated names contain ',' (to
		// prove the parser does not care), which makes the string
		// unsplittable; the multiset check runs when none does.
		if !slices.ContainsFunc(in, func(p PrecioLista) bool { return strings.Contains(p.Nombre, ",") }) {
			got := strings.Split(legadoStr, ",")
			slices.Sort(want)
			slices.Sort(got)
			require.Equal(rt, want, got)
		}

		if len(contados) > 0 {
			// With duplicated contado rows any of them may be last; what
			// matters to the old APK is that the last entry is a contado.
			ok := false
			for _, c := range contados {
				if strings.HasSuffix(legadoStr, c) && (legadoStr == c || strings.HasSuffix(legadoStr, ","+c)) {
					ok = true
				}
			}
			require.Truef(rt, ok, "el legado %q no termina en contado %v", legadoStr, contados)
		}
	})
}

func TestE_INF_017_FueraDeLista(t *testing.T) {
	t.Parallel()
	assert.Empty(t, tipos.FueraDeLista([]int{42, 8437, 6925}))
	assert.Equal(t, []TipoPrecio{TipoPrecioCortoPlazo}, tipos.FueraDeLista([]int{42, 8437}))
	assert.Equal(t, []TipoPrecio{TipoPrecioContado, TipoPrecioCortoPlazo, TipoPrecioLargoPlazo},
		tipos.FueraDeLista(nil))
}
