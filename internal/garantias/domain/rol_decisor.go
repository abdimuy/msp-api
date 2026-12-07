package domain

import "slices"

// RolDecisor represents the role from which a decision event was recorded.
type RolDecisor string

// RolDecisor values represent the role from which a decision was recorded.
const (
	RolDecisorCarpinteria RolDecisor = "carpinteria"
	RolDecisorOficina     RolDecisor = "oficina"
	RolDecisorTecnica     RolDecisor = "tecnica"
)

// rolesDecisorOrdenados lists every decision role once, in the order the
// screen offers them (the order the office desktop already used). It is the
// single source of truth: IsValid accepts exactly these values and the
// catalog endpoint hands out exactly these (R11).
var rolesDecisorOrdenados = []RolDecisor{
	RolDecisorOficina, RolDecisorTecnica, RolDecisorCarpinteria,
}

// RolesDecisor returns every decision role in a stable order, as a fresh slice
// the caller may keep or reorder.
func RolesDecisor() []RolDecisor { return slices.Clone(rolesDecisorOrdenados) }

// ParseRolDecisor validates and returns a RolDecisor.
// Returns ErrRolDecisorInvalido if s is not one of the three recognized roles.
func ParseRolDecisor(s string) (RolDecisor, error) {
	r := RolDecisor(s)
	if !r.IsValid() {
		return "", ErrRolDecisorInvalido
	}
	return r, nil
}

// IsValid reports whether r is a known RolDecisor value.
func (r RolDecisor) IsValid() bool {
	return slices.Contains(rolesDecisorOrdenados, r)
}

// Etiqueta returns the Spanish label the screens show for r. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (r RolDecisor) Etiqueta() string {
	switch r {
	case RolDecisorOficina:
		return "Oficina"
	case RolDecisorTecnica:
		return "Técnica"
	case RolDecisorCarpinteria:
		return "Carpintería"
	}
	return string(r)
}

// String returns the string representation of r.
func (r RolDecisor) String() string { return string(r) }
