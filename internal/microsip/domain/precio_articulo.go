package domain

import (
	"slices"
	"strings"
)

// TipoPrecio is the commercial tier a Microsip price list plays in a sale.
type TipoPrecio string

// The three tiers, in the canonical order the clients paint them.
const (
	TipoPrecioContado    TipoPrecio = "contado"
	TipoPrecioCortoPlazo TipoPrecio = "corto_plazo"
	TipoPrecioLargoPlazo TipoPrecio = "largo_plazo"
	// TipoPrecioSinClasificar marks a configured price list that is none of
	// the three tiers. It is kept in the legacy string (after the three
	// tiers) but never in the structured array.
	TipoPrecioSinClasificar TipoPrecio = ""
)

// TiposPrecio maps each tier to its PRECIO_EMPRESA_ID. Classification is by
// ID because the IDs are stable while the NOMBRE of a list is free text that
// an operator can rename in Microsip (E-INF-017).
type TiposPrecio struct {
	Contado    int
	CortoPlazo int
	LargoPlazo int
}

// Tipo returns the tier of a PRECIO_EMPRESA_ID, or TipoPrecioSinClasificar.
func (t TiposPrecio) Tipo(precioEmpresaID int) TipoPrecio {
	switch precioEmpresaID {
	case t.Contado:
		return TipoPrecioContado
	case t.CortoPlazo:
		return TipoPrecioCortoPlazo
	case t.LargoPlazo:
		return TipoPrecioLargoPlazo
	default:
		return TipoPrecioSinClasificar
	}
}

// FueraDeLista returns the tiers whose PRECIO_EMPRESA_ID is not in the
// configured price lists, in canonical order. Such a tier can never reach the
// response, because the query only reads the configured lists.
func (t TiposPrecio) FueraDeLista(priceListIDs []int) []TipoPrecio {
	var out []TipoPrecio
	for _, par := range []struct {
		tipo TipoPrecio
		id   int
	}{
		{TipoPrecioContado, t.Contado},
		{TipoPrecioCortoPlazo, t.CortoPlazo},
		{TipoPrecioLargoPlazo, t.LargoPlazo},
	} {
		if !slices.Contains(priceListIDs, par.id) {
			out = append(out, par.tipo)
		}
	}
	return out
}

// PrecioLista is one price of an article as read from Microsip, in whatever
// order the database returned it. Precio is the exact decimal text Firebird
// rendered (e.g. "3485.000000"): it is passed through untouched so the legacy
// string stays byte-identical per entry and no rounding is ever introduced.
type PrecioLista struct {
	PrecioEmpresaID int
	Nombre          string
	Precio          string
}

// PrecioArticulo is a PrecioLista already classified into its tier.
type PrecioArticulo struct {
	Tipo            TipoPrecio
	PrecioEmpresaID int
	Nombre          string
	Precio          string
}

// rango is the sort key of a tier: lower paints first.
func (t TipoPrecio) rango() int {
	switch t {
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

// OrdenarPrecios classifies every price by PRECIO_EMPRESA_ID and returns them
// in canonical order: contado → corto plazo → largo plazo, then any
// unclassified list by ascending PRECIO_EMPRESA_ID. The output is a
// permutation of the input — nothing is dropped, nothing invented; a missing
// tier is simply absent (E-INF-017). The input order never affects the output
// order: ties are broken by PRECIO_EMPRESA_ID, then by Nombre and Precio, so
// even duplicated rows come out deterministically.
func OrdenarPrecios(precios []PrecioLista, tipos TiposPrecio) []PrecioArticulo {
	out := make([]PrecioArticulo, 0, len(precios))
	for _, p := range precios {
		out = append(out, PrecioArticulo{
			Tipo:            tipos.Tipo(p.PrecioEmpresaID),
			PrecioEmpresaID: p.PrecioEmpresaID,
			Nombre:          p.Nombre,
			Precio:          p.Precio,
		})
	}
	slices.SortStableFunc(out, func(a, b PrecioArticulo) int {
		if d := a.Tipo.rango() - b.Tipo.rango(); d != 0 {
			return d
		}
		if d := a.PrecioEmpresaID - b.PrecioEmpresaID; d != 0 {
			return d
		}
		if d := strings.Compare(a.Nombre, b.Nombre); d != 0 {
			return d
		}
		return strings.Compare(a.Precio, b.Precio)
	})
	return out
}

// PreciosLegado renders prices in the legacy wire format
// "<NOMBRE>:<PRECIO>,<NOMBRE>:<PRECIO>" that the APKs in the field (2.20.0 and
// older) parse. Its order is NOT the canonical one, on purpose: those APKs
// take priceMap.values.lastOrNull() as the CONTADO price
// (ModernProductSelector.kt:282, SimpleProductSelector.kt:223), so the legacy
// string keeps the order 5,685 of the dev articles already arrived in —
// unclassified lists (ascending PRECIO_EMPRESA_ID), then largo plazo → corto
// plazo → contado — and contado, when present, is ALWAYS last. That also fixes
// the articles LIST() used to return in another order (E-INF-017). The
// canonical order contado → corto → largo lives only in PreciosOrdenados,
// for the new APK.
//
// precios must be the output of OrdenarPrecios (canonical order). An empty
// slice yields "" — the same value the old query produced for an article
// without prices (LIST over NULLs is NULL).
func PreciosLegado(precios []PrecioArticulo) string {
	parts := make([]string, 0, len(precios))
	for _, p := range precios {
		if p.Tipo == TipoPrecioSinClasificar {
			parts = append(parts, p.Nombre+":"+p.Precio)
		}
	}
	for i := len(precios) - 1; i >= 0; i-- {
		if p := precios[i]; p.Tipo != TipoPrecioSinClasificar {
			parts = append(parts, p.Nombre+":"+p.Precio)
		}
	}
	return strings.Join(parts, ",")
}

// PreciosClasificados returns only the prices that belong to one of the three
// tiers, preserving order. It is the structured array the clients render.
func PreciosClasificados(precios []PrecioArticulo) []PrecioArticulo {
	out := make([]PrecioArticulo, 0, len(precios))
	for _, p := range precios {
		if p.Tipo != TipoPrecioSinClasificar {
			out = append(out, p)
		}
	}
	return out
}
