package domain

import "slices"

// Ubicacion represents the physical location of a warranty item.
type Ubicacion string

// All 8 locations from the design.
const (
	UbicacionDomicilioCliente   Ubicacion = "domicilio_cliente"
	UbicacionEnTransito         Ubicacion = "en_transito"
	UbicacionAlmacenRevision    Ubicacion = "almacen_revision"
	UbicacionTaller             Ubicacion = "taller"
	UbicacionProveedor          Ubicacion = "proveedor"
	UbicacionAlmacenSegundaMano Ubicacion = "almacen_segunda_mano"
	UbicacionEntregado          Ubicacion = "entregado"
	UbicacionBaja               Ubicacion = "baja"
)

// ubicacionesOrdenadas lists every location once, in the order the design
// presents (the declaration order above). It is the stable order the screen
// catalog hand out; kept next to the constants so adding a location forces this
// list to be updated too (R11).
var ubicacionesOrdenadas = []Ubicacion{
	UbicacionDomicilioCliente, UbicacionEnTransito, UbicacionAlmacenRevision,
	UbicacionTaller, UbicacionProveedor, UbicacionAlmacenSegundaMano,
	UbicacionEntregado, UbicacionBaja,
}

// Ubicaciones returns every location in a stable order, as a fresh slice the
// caller may keep or reorder. It exposes the catalog without handing out the
// internal slice, so the frontend does not reimplement the set (R11).
func Ubicaciones() []Ubicacion { return slices.Clone(ubicacionesOrdenadas) }

// ParseUbicacion validates and returns an Ubicacion.
// Returns ErrUbicacionInvalida if s is not one of the 8 recognized locations.
func ParseUbicacion(s string) (Ubicacion, error) {
	u := Ubicacion(s)
	if !u.IsValid() {
		return "", ErrUbicacionInvalida
	}
	return u, nil
}

// IsValid reports whether u is a known Ubicacion value: exactly the values of
// ubicacionesOrdenadas, so the catalog and the validation cannot drift apart.
func (u Ubicacion) IsValid() bool {
	return slices.Contains(ubicacionesOrdenadas, u)
}

// Etiqueta returns the Spanish label the screens show for u. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (u Ubicacion) Etiqueta() string {
	switch u {
	case UbicacionDomicilioCliente:
		return "Domicilio del cliente"
	case UbicacionEnTransito:
		return "En tránsito"
	case UbicacionAlmacenRevision:
		return "Almacén de revisión"
	case UbicacionTaller:
		return "Taller"
	case UbicacionProveedor:
		return "Proveedor"
	case UbicacionAlmacenSegundaMano:
		return "Almacén de segunda mano"
	case UbicacionEntregado:
		return "Entregado al cliente"
	case UbicacionBaja:
		return "Dado de baja"
	}
	return string(u)
}

// String returns the string representation of u.
func (u Ubicacion) String() string { return string(u) }
