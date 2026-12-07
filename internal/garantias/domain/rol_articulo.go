//nolint:dupl // OrigenFolio and RolArticulo are two-value enums with the same shape on purpose (list, Parse, IsValid, Etiqueta, predicates); an abstraction is not worth it.
package domain

import "slices"

// RolArticulo represents the role of an artículo row within a warranty folio.
type RolArticulo string

// RolArticulo values represent the role of an artículo row.
const (
	RolArticuloOriginal  RolArticulo = "original"
	RolArticuloReemplazo RolArticulo = "reemplazo"
)

// rolesArticuloOrdenados lists both article roles once. It is the single source
// of truth: IsValid accepts exactly these values and the catalog endpoint hands
// out exactly these, with their labels (R11).
var rolesArticuloOrdenados = []RolArticulo{
	RolArticuloOriginal, RolArticuloReemplazo,
}

// RolesArticulo returns both article roles in a stable order, as a fresh slice
// the caller may keep or reorder.
func RolesArticulo() []RolArticulo { return slices.Clone(rolesArticuloOrdenados) }

// ParseRolArticulo validates and returns a RolArticulo.
// Returns ErrRolArticuloInvalido if s is not "original" or "reemplazo".
func ParseRolArticulo(s string) (RolArticulo, error) {
	r := RolArticulo(s)
	if !r.IsValid() {
		return "", ErrRolArticuloInvalido
	}
	return r, nil
}

// IsValid reports whether r is a known RolArticulo value: exactly the values of
// rolesArticuloOrdenados, so the catalog and the validation cannot drift apart.
func (r RolArticulo) IsValid() bool {
	return slices.Contains(rolesArticuloOrdenados, r)
}

// etiquetasRolArticulo holds the Spanish label of every RolArticulo. A value of the
// catalog list missing here fails the catalog tests.
var etiquetasRolArticulo = map[RolArticulo]string{
	RolArticuloOriginal:  "Original",
	RolArticuloReemplazo: "Reemplazo",
}

// Etiqueta returns the Spanish label the screens show for r. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (r RolArticulo) Etiqueta() string {
	if etiqueta, ok := etiquetasRolArticulo[r]; ok {
		return etiqueta
	}
	return string(r)
}

// String returns the string representation of r.
func (r RolArticulo) String() string { return string(r) }

// EsOriginal reports whether this row is the originally received item.
func (r RolArticulo) EsOriginal() bool { return r == RolArticuloOriginal }

// EsReemplazo reports whether this row is a replacement created by a cambio físico.
func (r RolArticulo) EsReemplazo() bool { return r == RolArticuloReemplazo }
