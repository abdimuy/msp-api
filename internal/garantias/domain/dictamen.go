package domain

import "slices"

// Dictamen represents the vendor's verdict on an artículo sent down the
// ruta proveedor.
type Dictamen string

// Dictamen values represent the vendor's verdict.
const (
	DictamenAceptada  Dictamen = "aceptada"
	DictamenRechazada Dictamen = "rechazada"
	DictamenSinFalla  Dictamen = "sin_falla"
)

// dictamenesOrdenados lists every vendor verdict once, in the order the screen
// offers them. It is the single source of truth: IsValid accepts exactly these
// values and the catalog endpoint hands out exactly these (R11).
var dictamenesOrdenados = []Dictamen{
	DictamenAceptada, DictamenRechazada, DictamenSinFalla,
}

// Dictamenes returns every vendor verdict in a stable order, as a fresh slice
// the caller may keep or reorder.
func Dictamenes() []Dictamen { return slices.Clone(dictamenesOrdenados) }

// ParseDictamen validates and returns a Dictamen.
// Returns ErrDictamenInvalido if s is not "aceptada", "rechazada", or "sin_falla".
func ParseDictamen(s string) (Dictamen, error) {
	d := Dictamen(s)
	if !d.IsValid() {
		return "", ErrDictamenInvalido
	}
	return d, nil
}

// IsValid reports whether d is a known Dictamen value.
func (d Dictamen) IsValid() bool {
	return slices.Contains(dictamenesOrdenados, d)
}

// Etiqueta returns the Spanish label the screens show for d. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (d Dictamen) Etiqueta() string {
	switch d {
	case DictamenAceptada:
		return "Aceptada"
	case DictamenRechazada:
		return "Rechazada"
	case DictamenSinFalla:
		return "Sin falla"
	}
	return string(d)
}

// String returns the string representation of d.
func (d Dictamen) String() string { return string(d) }

// EsAceptada reports whether the vendor confirmed and accepted the defect.
func (d Dictamen) EsAceptada() bool { return d == DictamenAceptada }

// EsRechazada reports whether the vendor rejected coverage of the defect.
func (d Dictamen) EsRechazada() bool { return d == DictamenRechazada }

// EsSinFalla reports whether the vendor found no defect.
func (d Dictamen) EsSinFalla() bool { return d == DictamenSinFalla }
