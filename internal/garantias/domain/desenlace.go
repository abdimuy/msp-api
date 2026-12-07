package domain

import "slices"

// Desenlace represents the final outcome for a warranty item.
type Desenlace string

// All 6 outcomes from the design.
const (
	DesenlaceReparado    Desenlace = "reparado"
	DesenlaceReemplazado Desenlace = "reemplazado"
	DesenlaceDevuelto    Desenlace = "devuelto"
	DesenlaceSegundaMano Desenlace = "segunda_mano"
	DesenlaceDesarmado   Desenlace = "desarmado"
	DesenlaceMerma       Desenlace = "merma"
)

// desenlacesOrdenados lists every outcome once, in the design order. It is the
// single source of truth: IsValid accepts exactly these values and the catalog
// endpoint hands out exactly these (R11). Which of them the desenlace command
// accepts is a separate question, answered by EsRegistrableDesdeStandby.
var desenlacesOrdenados = []Desenlace{
	DesenlaceReparado, DesenlaceReemplazado, DesenlaceDevuelto,
	DesenlaceSegundaMano, DesenlaceDesarmado, DesenlaceMerma,
}

// Desenlaces returns every outcome in a stable order, as a fresh slice the
// caller may keep or reorder.
func Desenlaces() []Desenlace { return slices.Clone(desenlacesOrdenados) }

// ParseDesenlace validates and returns a Desenlace.
// Returns ErrDesenlaceInvalido if s is not one of the 6 recognized outcomes.
func ParseDesenlace(s string) (Desenlace, error) {
	d := Desenlace(s)
	if !d.IsValid() {
		return "", ErrDesenlaceInvalido
	}
	return d, nil
}

// IsValid reports whether d is a known Desenlace value.
func (d Desenlace) IsValid() bool {
	return slices.Contains(desenlacesOrdenados, d)
}

// EsRegistrableDesdeStandby reports whether RegistrarDesenlace accepts d. It
// asks desenlaceTarget, the single validation site of that command, so the
// catalog cannot offer an outcome the command would reject: reparado,
// reemplazado and devuelto are reached by other flows, never recorded by hand.
func (d Desenlace) EsRegistrableDesdeStandby() bool {
	_, err := desenlaceTarget(d)
	return err == nil
}

// Etiqueta returns the Spanish label the screens show for d. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (d Desenlace) Etiqueta() string {
	switch d {
	case DesenlaceReparado:
		return "Reparado"
	case DesenlaceReemplazado:
		return "Reemplazado"
	case DesenlaceDevuelto:
		return "Devuelto"
	case DesenlaceSegundaMano:
		return "Segunda mano"
	case DesenlaceDesarmado:
		return "Desarmado"
	case DesenlaceMerma:
		return "Merma"
	}
	return string(d)
}

// String returns the string representation of d.
func (d Desenlace) String() string { return string(d) }
