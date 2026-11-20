package microsipfb_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/microsip/domain"
	"github.com/abdimuy/msp-api/internal/microsip/infra/microsipfb"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// legacyListSQL is the exact price expression the endpoint used before
// E-INF-017. It is the positive control: it proves the dev catalog really
// returns prices in a non-canonical order, so a green run of the test below
// means the Go ordering fixed something, not that the data was already sorted.
const legacyListSQL = `
SELECT PA.ARTICULO_ID,
       CAST(LIST(PE.NOMBRE || ':' || PA.PRECIO) AS VARCHAR(500))
FROM PRECIOS_ARTICULOS PA
JOIN PRECIOS_EMPRESA PE ON PE.PRECIO_EMPRESA_ID = PA.PRECIO_EMPRESA_ID
WHERE PA.PRECIO_EMPRESA_ID IN (42, 8437, 6925)
GROUP BY PA.ARTICULO_ID`

// truthSQL reads every configured price keyed by (ARTICULO_ID,
// PRECIO_EMPRESA_ID) — independent of LIST() — as the ground truth for values.
const truthSQL = `
SELECT PA.ARTICULO_ID, PA.PRECIO_EMPRESA_ID, PA.PRECIO
FROM PRECIOS_ARTICULOS PA
WHERE PA.PRECIO_EMPRESA_ID IN (42, 8437, 6925)`

var rangoTipo = map[domain.TipoPrecio]int{
	domain.TipoPrecioContado: 0, domain.TipoPrecioCortoPlazo: 1, domain.TipoPrecioLargoPlazo: 2,
	domain.TipoPrecioSinClasificar: -99, // never valid in the structured array; asserted below
}

// TestE_INF_017_ListarArticulos_PreciosEnOrdenCanonico runs the real query
// against the dev catalog and checks, for every article of the almacén with
// the most stock: (1) precios_ordenados is contado → corto → largo, classified
// by PRECIO_EMPRESA_ID; (2) each value equals PRECIOS_ARTICULOS for that
// (articulo, lista) — nothing dropped, nothing invented; (3) the legacy string
// lists the same entries in the same order. Red on revert: with the ordering
// removed, the articles that LIST() returns as 42,6925,8437 fail (1) and (3).
func TestE_INF_017_ListarArticulos_PreciosEnOrdenCanonico(t *testing.T) {
	requireFBEnv(t)
	t.Parallel()
	pool := fbtestutil.NewTestFirebirdPool(t)
	repo := microsipfb.NewAlmacenRepo(pool, []int{42, 8437, 6925}, tiposDev)
	ctx := context.Background()
	q := firebird.GetQuerier(ctx, pool.DB)

	// Ground truth by ID.
	type clave struct{ art, lista int }
	verdad := map[clave]decimal.Decimal{}
	rows, err := q.QueryContext(ctx, truthSQL)
	require.NoError(t, err)
	for rows.Next() {
		var art, lista int
		var precio decimal.Decimal
		require.NoError(t, rows.Scan(&art, &lista, &precio))
		verdad[clave{art, lista}] = precio
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())
	require.NotEmpty(t, verdad)

	// Positive control: how many articles the old LIST() returns out of order.
	desordenadosLegado := map[int]bool{}
	// Articles whose old LIST() did NOT end in contado: the old APKs showed a
	// non-contado price as contado for them.
	ultimoLegadoNoContado := map[int]bool{}
	entradasLegado := map[int][]string{}
	rows, err = q.QueryContext(ctx, legacyListSQL)
	require.NoError(t, err)
	for rows.Next() {
		var art int
		var raw string
		require.NoError(t, rows.Scan(&art, &raw))
		e := strings.Split(raw, ",")
		slices.Sort(e)
		entradasLegado[art] = e
		if strings.Contains(raw, "Precio 1 Meses:") &&
			!strings.HasPrefix(raw[strings.LastIndex(raw, ",")+1:], "Precio 1 Meses:") {
			ultimoLegadoNoContado[art] = true
		}
		if !strings.HasPrefix(raw, "Precio 1 Meses:") && strings.Contains(raw, "Precio 1 Meses:") {
			desordenadosLegado[art] = true
		}
	}
	require.NoError(t, rows.Err())
	require.NoError(t, rows.Close())

	almacenes, err := repo.Listar(ctx)
	require.NoError(t, err)
	require.NotEmpty(t, almacenes)
	picked := almacenes[0]
	for _, a := range almacenes {
		if a.Existencias > picked.Existencias {
			picked = a
		}
	}
	arts, err := repo.ListarArticulos(ctx, picked.ID, "")
	require.NoError(t, err)
	require.NotEmpty(t, arts)

	conTres, cubiertosPorControl, conContado, arregladosParaAPKViejo := 0, 0, 0, 0
	for _, a := range arts {
		ultimo := -1
		for _, p := range a.PreciosOrdenados {
			r, ok := rangoTipo[p.Tipo]
			require.Truef(t, ok && r >= 0, "articulo %d: tipo %q fuera de los tres", a.ArticuloID, p.Tipo)
			assert.Greaterf(t, r, ultimo, "articulo %d: %v no está en orden canónico", a.ArticuloID, a.PreciosOrdenados)
			ultimo = r
			assert.Equalf(t, tiposDev.Tipo(p.PrecioEmpresaID), p.Tipo, "articulo %d: clasificado por id", a.ArticuloID)
			want, ok := verdad[clave{a.ArticuloID, p.PrecioEmpresaID}]
			require.Truef(t, ok, "articulo %d lista %d: precio inventado", a.ArticuloID, p.PrecioEmpresaID)
			got, perr := decimal.NewFromString(p.Precio)
			require.NoError(t, perr)
			assert.Truef(t, want.Equal(got), "articulo %d lista %d: %s != %s", a.ArticuloID, p.PrecioEmpresaID, got, want)
		}
		// Nothing dropped: every truth row of this article is present.
		n := 0
		for _, lista := range []int{8437, 6925, 42} {
			if _, ok := verdad[clave{a.ArticuloID, lista}]; ok {
				n++
			}
		}
		assert.Lenf(t, a.PreciosOrdenados, n, "articulo %d: faltan precios", a.ArticuloID)

		// Legacy string: the same entries in REVERSE canonical order
		// (largo → corto → contado), so the old APKs' lastOrNull() is contado.
		partes := make([]string, 0, len(a.PreciosOrdenados))
		for i := len(a.PreciosOrdenados) - 1; i >= 0; i-- {
			p := a.PreciosOrdenados[i]
			partes = append(partes, p.Nombre+":"+p.Precio)
		}
		assert.Equal(t, strings.Join(partes, ","), a.Precios)
		if c, ok := verdad[clave{a.ArticuloID, 8437}]; ok {
			ultimo := a.Precios[strings.LastIndex(a.Precios, ",")+1:]
			nombre, precio, _ := strings.Cut(ultimo, ":")
			got, perr := decimal.NewFromString(precio)
			require.NoError(t, perr)
			assert.Truef(t, nombre == "Precio 1 Meses" && c.Equal(got),
				"articulo %d: el último del legado (%q) no es el contado %s", a.ArticuloID, ultimo, c)
			conContado++
		}
		if ultimoLegadoNoContado[a.ArticuloID] {
			arregladosParaAPKViejo++
		}
		// Per entry, byte-identical to what the old LIST() produced: only the
		// order changes (old APKs parse these exact "NOMBRE:PRECIO" texts).
		slices.Sort(partes)
		if len(partes) > 0 {
			assert.Equalf(t, entradasLegado[a.ArticuloID], partes, "articulo %d: entradas legado", a.ArticuloID)
		}

		if n == 3 {
			conTres++
		}
		if desordenadosLegado[a.ArticuloID] {
			cubiertosPorControl++
		}
	}
	require.Positivef(t, cubiertosPorControl,
		"ninguno de los %d artículos llega desordenado por LIST(); sin eso la prueba no prueba el orden", len(arts))
	require.Positive(t, conContado, "ningún artículo con contado: la aserción del último no probó nada")
	t.Logf("almacén %d: %d artículos, %d con tres precios, %d que LIST() entrega desordenados, "+
		"%d con contado (último del legado verificado), %d que el LIST() viejo no terminaba en contado "+
		"(en todo el catálogo: %d)",
		picked.ID, len(arts), conTres, cubiertosPorControl, conContado, arregladosParaAPKViejo, len(ultimoLegadoNoContado))
}
