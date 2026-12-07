//nolint:dupl // OrigenFolio and RolArticulo are two-value enums with the same shape on purpose (list, Parse, IsValid, Etiqueta, predicates); an abstraction is not worth it.
package domain

import "slices"

// OrigenFolio represents the origin of a warranty folio.
type OrigenFolio string

// OrigenFolio values represent the origin of a warranty folio.
const (
	OrigenFolioPiso    OrigenFolio = "piso"
	OrigenFolioCliente OrigenFolio = "cliente"
)

// origenesFolioOrdenados lists both folio origins once, in the order the
// transition catalog uses. It is the single source of truth: IsValid accepts
// exactly these values and the catalog endpoint hands out exactly these, with
// their labels (R11).
var origenesFolioOrdenados = []OrigenFolio{
	OrigenFolioCliente, OrigenFolioPiso,
}

// OrigenesFolio returns both folio origins in a stable order, as a fresh slice
// the caller may keep or reorder.
func OrigenesFolio() []OrigenFolio { return slices.Clone(origenesFolioOrdenados) }

// ParseOrigenFolio validates and returns an OrigenFolio.
// Returns ErrOrigenFolioInvalido if s is not "piso" or "cliente".
func ParseOrigenFolio(s string) (OrigenFolio, error) {
	o := OrigenFolio(s)
	if !o.IsValid() {
		return "", ErrOrigenFolioInvalido
	}
	return o, nil
}

// IsValid reports whether o is a known OrigenFolio value: exactly the values of
// origenesFolioOrdenados, so the catalog and the validation cannot drift apart.
func (o OrigenFolio) IsValid() bool {
	return slices.Contains(origenesFolioOrdenados, o)
}

// etiquetasOrigenFolio holds the Spanish label of every OrigenFolio. A value of the
// catalog list missing here fails the catalog tests.
var etiquetasOrigenFolio = map[OrigenFolio]string{
	OrigenFolioCliente: "Cliente",
	OrigenFolioPiso:    "Piso",
}

// Etiqueta returns the Spanish label the screens show for o. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (o OrigenFolio) Etiqueta() string {
	if etiqueta, ok := etiquetasOrigenFolio[o]; ok {
		return etiqueta
	}
	return string(o)
}

// String returns the string representation of o.
func (o OrigenFolio) String() string { return string(o) }

// EsPiso reports whether the origin is floor stock.
func (o OrigenFolio) EsPiso() bool { return o == OrigenFolioPiso }

// EsCliente reports whether the origin is a client purchase.
func (o OrigenFolio) EsCliente() bool { return o == OrigenFolioCliente }
