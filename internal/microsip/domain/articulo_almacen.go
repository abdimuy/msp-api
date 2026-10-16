package domain

// ArticuloAlmacen mirrors one row from the article-existence-by-almacen
// query: SALDOS_IN summed per articulo joined against ARTICULOS,
// LINEAS_ARTICULOS, and the configured PRECIOS_EMPRESA price lists.
//
// Precios is the legacy-shape concatenated string
// "<NOMBRE_LISTA>:<PRECIO>,<NOMBRE_LISTA>:<PRECIO>" that the current APKs
// split on (and keep in arrival order). It is built in Go by OrdenarPrecios +
// PreciosLegado, so it always comes in the canonical tier order
// contado → corto plazo → largo plazo, followed by any configured list that is
// none of the three (E-INF-017). Before E-INF-017 it was the raw Firebird
// LIST() output, whose order Firebird does not guarantee.
//
// PreciosOrdenados is the structured form of the three tiers only, classified
// by PRECIO_EMPRESA_ID (never by name), in the same canonical order. A tier
// the article has no price for is absent.
type ArticuloAlmacen struct {
	ArticuloID       int
	Articulo         string
	Existencias      int64
	LineaArticuloID  int
	LineaArticulo    string
	Precios          string
	PreciosOrdenados []PrecioArticulo
}

// NuevoArticuloAlmacen builds the row from the prices in database order,
// deriving both price fields from one ordering so they can never disagree.
func NuevoArticuloAlmacen(
	articuloID int, articulo string, existencias int64,
	lineaID int, linea string,
	precios []PrecioLista, tipos TiposPrecio,
) ArticuloAlmacen {
	ordenados := OrdenarPrecios(precios, tipos)
	return ArticuloAlmacen{
		ArticuloID:       articuloID,
		Articulo:         articulo,
		Existencias:      existencias,
		LineaArticuloID:  lineaID,
		LineaArticulo:    linea,
		Precios:          PreciosLegado(ordenados),
		PreciosOrdenados: PreciosClasificados(ordenados),
	}
}
