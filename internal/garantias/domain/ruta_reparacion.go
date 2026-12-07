package domain

import "slices"

// RutaReparacion represents the repair route an artículo follows after diagnosis.
type RutaReparacion string

// RutaReparacion values represent the repair route an artículo follows.
const (
	RutaReparacionProveedor RutaReparacion = "proveedor"
	RutaReparacionTaller    RutaReparacion = "taller"
)

// rutasReparacionOrdenadas lists every repair route once, in the order the
// screen offers them. It is the single source of truth: IsValid accepts
// exactly these values and the catalog endpoint hands out exactly these, so
// the two cannot drift apart (R11).
var rutasReparacionOrdenadas = []RutaReparacion{
	RutaReparacionProveedor, RutaReparacionTaller,
}

// RutasReparacion returns every repair route in a stable order, as a fresh
// slice the caller may keep or reorder.
func RutasReparacion() []RutaReparacion { return slices.Clone(rutasReparacionOrdenadas) }

// ParseRutaReparacion validates and returns a RutaReparacion.
// Returns ErrRutaReparacionInvalida if s is not "proveedor" or "taller".
func ParseRutaReparacion(s string) (RutaReparacion, error) {
	r := RutaReparacion(s)
	if !r.IsValid() {
		return "", ErrRutaReparacionInvalida
	}
	return r, nil
}

// IsValid reports whether r is a known RutaReparacion value.
func (r RutaReparacion) IsValid() bool {
	return slices.Contains(rutasReparacionOrdenadas, r)
}

// Etiqueta returns the Spanish label the screens show for r. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (r RutaReparacion) Etiqueta() string {
	switch r {
	case RutaReparacionProveedor:
		return "Proveedor"
	case RutaReparacionTaller:
		return "Taller"
	}
	return string(r)
}

// String returns the string representation of r.
func (r RutaReparacion) String() string { return string(r) }

// EsProveedor reports whether this is the external-vendor repair route.
func (r RutaReparacion) EsProveedor() bool { return r == RutaReparacionProveedor }

// EsTaller reports whether this is the in-house workshop repair route.
func (r RutaReparacion) EsTaller() bool { return r == RutaReparacionTaller }
