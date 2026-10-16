package domain_test

import (
	"errors"
	"strconv"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
)

// oracleOrden is an independent restatement of the tier rule: the non-zero
// tiers, read contado → corto → anual, never decrease.
func oracleOrden(contado, corto, anual decimal.Decimal) bool {
	prev, seen := decimal.Zero, false
	for _, x := range []decimal.Decimal{contado, corto, anual} {
		if x.IsZero() {
			continue
		}
		if seen && prev.GreaterThan(x) {
			return false
		}
		prev, seen = x, true
	}
	return true
}

type lineaGen struct {
	combo                 bool
	cantidad              int64
	anual, corto, contado decimal.Decimal
}

func genCentavos(t *rapid.T, label string, cero bool) decimal.Decimal {
	if cero && rapid.IntRange(0, 3).Draw(t, label+"_cero") == 0 {
		return decimal.Zero
	}
	return decimal.New(rapid.Int64Range(1, 500000).Draw(t, label), -2) // 0.01 .. 5000.00
}

func genLineas(t *rapid.T, ceros bool) []lineaGen {
	n := rapid.IntRange(1, 5).Draw(t, "n")
	out := make([]lineaGen, 0, n)
	for i := range n {
		s := strconv.Itoa(i)
		out = append(out, lineaGen{
			combo:    rapid.Bool().Draw(t, "combo"+s),
			cantidad: rapid.Int64Range(1, 4).Draw(t, "cant"+s),
			anual:    genCentavos(t, "anual"+s, ceros),
			corto:    genCentavos(t, "corto"+s, ceros),
			contado:  genCentavos(t, "contado"+s, ceros),
		})
	}
	return out
}

func paramsDeGen(t *testing.T, tipo domain.TipoVenta, ls []lineaGen) domain.CrearVentaParams {
	t.Helper()
	var p domain.CrearVentaParams
	if tipo == domain.TipoVentaCredito {
		p = validCreditoParams(t)
	} else {
		p = validCrearVentaParams(t)
	}
	plantilla := p.Productos[0]
	p.Productos, p.Combos = nil, nil
	for i, l := range ls {
		m := domain.HydrateMontoSnapshot(l.anual, l.corto, l.contado)
		q := decimal.NewFromInt(l.cantidad)
		if l.combo {
			id := uuid.New()
			p.Combos = append(p.Combos, domain.CrearVentaComboInput{
				ID: id, Nombre: "Combo", Precios: m, Cantidad: q, AlmacenOrigen: 1, AlmacenDestino: 2,
			})
			hijo := plantilla
			hijo.ID, hijo.ArticuloID, hijo.ComboID = uuid.New(), 1000+i, &id
			hijo.AlmacenOrigen, hijo.AlmacenDestino = nil, nil
			hijo.Precios = domain.HydrateMontoSnapshot(decimal.Zero, decimal.Zero, decimal.Zero)
			p.Productos = append(p.Productos, hijo)
			continue
		}
		pr := plantilla
		pr.ID, pr.ArticuloID, pr.Precios, pr.Cantidad = uuid.New(), i+1, m, q
		p.Productos = append(p.Productos, pr)
	}
	return p
}

func codigoDe(err error) string {
	var ae *apperror.Error
	if errors.As(err, &ae) {
		return ae.Code
	}
	return ""
}

// TestE_VEN_006_Propiedad_ReglaDeOrden (and E-VEN-007): for any CONTADO or CREDITO venta with
// any mix of productos and combos (tiers possibly zero, quantities 1..4,
// centavos), CrearVenta accepts iff every line and the summed totals satisfy
// the independent oracle; the error code says which one failed; and an
// accepted venta's header tiers are exactly Σ line tier × cantidad.
func TestE_VEN_006_Propiedad_ReglaDeOrden(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		tipo := rapid.SampledFrom([]domain.TipoVenta{domain.TipoVentaContado, domain.TipoVentaCredito}).Draw(rt, "tipo")
		ls := genLineas(rt, true)

		lineasOK := true
		var sa, sc, sk decimal.Decimal
		for _, l := range ls {
			if !oracleOrden(l.contado, l.corto, l.anual) {
				lineasOK = false
			}
			q := decimal.NewFromInt(l.cantidad)
			sa, sc, sk = sa.Add(l.anual.Mul(q)), sc.Add(l.corto.Mul(q)), sk.Add(l.contado.Mul(q))
		}
		totalesOK := oracleOrden(sk, sc, sa)
		// E-VEN-007: in CREDITO every loose line (all generated lines are
		// loose; combo children are added at 0/0/0) needs anual > 0.
		anualOK, contadoOK := true, true
		for _, l := range ls {
			if tipo == domain.TipoVentaCredito && !l.anual.IsPositive() {
				anualOK = false
			}
			// E-VEN-008: in CONTADO every loose line needs contado > 0.
			if tipo == domain.TipoVentaContado && !l.contado.IsPositive() {
				contadoOK = false
			}
		}

		v, err := domain.CrearVenta(paramsDeGen(t, tipo, ls))
		switch {
		case !lineasOK:
			require.Equal(rt, "precio_tier_order_invalid", codigoDe(err), "%v", err)
		case !anualOK:
			require.Equal(rt, "precio_anual_credito_requerido", codigoDe(err), "%v", err)
		case !contadoOK:
			require.Equal(rt, "precio_contado_requerido", codigoDe(err), "%v", err)
		case !totalesOK:
			require.Equal(rt, "monto_tier_order_invalid", codigoDe(err), "%v", err)
		default:
			require.NoError(rt, err)
			m := v.Montos()
			require.True(rt, m.Anual().Equal(sa), "anual %s != %s", m.Anual(), sa)
			require.True(rt, m.CortoPlazo().Equal(sc), "corto %s != %s", m.CortoPlazo(), sc)
			require.True(rt, m.Contado().Equal(sk), "contado %s != %s", m.Contado(), sk)
			// No accepted venta carries a loose line or combo at 0 in the
			// tier it is applied at (anual for CREDITO, contado for CONTADO).
			if tipo == domain.TipoVentaContado {
				for p := range v.Productos() {
					if p.ComboID() == nil {
						require.True(rt, p.Precios().Contado().IsPositive(), "contado aceptado con producto contado 0")
					}
				}
				for c := range v.Combos() {
					require.True(rt, c.Precios().Contado().IsPositive(), "contado aceptado con combo contado 0")
				}
			}
			// No accepted CREDITO venta carries a loose line or combo at anual 0.
			if tipo == domain.TipoVentaCredito {
				for p := range v.Productos() {
					if p.ComboID() == nil {
						require.True(rt, p.Precios().Anual().IsPositive(), "crédito aceptado con producto anual 0")
					}
				}
				for c := range v.Combos() {
					require.True(rt, c.Precios().Anual().IsPositive(), "crédito aceptado con combo anual 0")
				}
			}
		}
	})
}

// TestE_VEN_006_Propiedad_SinCerosNuncaRompeTotales: when every line carries
// its three tiers (> 0) in order, the totals can never break the rule — the
// sum of ordered vectors is ordered. So a monto_tier_order_invalid at
// creation always needs a zero tier somewhere (E-VEN-005: the combo 0/0/C of a
// contado sale).
func TestE_VEN_006_Propiedad_SinCerosNuncaRompeTotales(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(rt *rapid.T) {
		tipo := rapid.SampledFrom([]domain.TipoVenta{domain.TipoVentaContado, domain.TipoVentaCredito}).Draw(rt, "tipo")
		ls := genLineas(rt, false)
		for i := range ls {
			// Sort the three draws so each line is valid: contado ≤ corto ≤ anual.
			xs := []decimal.Decimal{ls[i].contado, ls[i].corto, ls[i].anual}
			for a := range xs {
				for b := a + 1; b < len(xs); b++ {
					if xs[b].LessThan(xs[a]) {
						xs[a], xs[b] = xs[b], xs[a]
					}
				}
			}
			ls[i].contado, ls[i].corto, ls[i].anual = xs[0], xs[1], xs[2]
		}
		_, err := domain.CrearVenta(paramsDeGen(t, tipo, ls))
		require.NoError(rt, err)
	})
}
