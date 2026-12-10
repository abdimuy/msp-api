package domain

import "slices"

// MotivoNoEntrega is why the cobrador could not hand the article back on the
// visit ("No se pudo entregar"). It is stored on the entrega_fallida event
// (MSP_GA_EVENTO.MOTIVO, migración 000074) and the screen picks it from the
// catalog, never from a list of its own.
type MotivoNoEntrega string

// The reasons the "No se pudo entregar" screen offers.
const (
	MotivoNoEntregaNoHabiaNadie          MotivoNoEntrega = "no_habia_nadie"
	MotivoNoEntregaNoLoQuisoRecibir      MotivoNoEntrega = "no_lo_quiso_recibir"
	MotivoNoEntregaDireccionNoEncontrada MotivoNoEntrega = "direccion_no_encontrada"
	MotivoNoEntregaOtro                  MotivoNoEntrega = "otro"
)

// motivosNoEntregaOrdenados lists every reason once, in the order the screen
// shows them. It is the single source of truth: IsValid accepts exactly these
// values and the catalog endpoint hands out exactly these, with their labels.
var motivosNoEntregaOrdenados = []MotivoNoEntrega{
	MotivoNoEntregaNoHabiaNadie,
	MotivoNoEntregaNoLoQuisoRecibir,
	MotivoNoEntregaDireccionNoEncontrada,
	MotivoNoEntregaOtro,
}

// MotivosNoEntrega returns every reason in a stable order, as a fresh slice.
func MotivosNoEntrega() []MotivoNoEntrega { return slices.Clone(motivosNoEntregaOrdenados) }

// ParseMotivoNoEntrega validates and returns a MotivoNoEntrega.
func ParseMotivoNoEntrega(s string) (MotivoNoEntrega, error) {
	m := MotivoNoEntrega(s)
	if !m.IsValid() {
		return "", ErrMotivoNoEntregaInvalido
	}
	return m, nil
}

// IsValid reports whether m is one of the catalog reasons.
func (m MotivoNoEntrega) IsValid() bool {
	return slices.Contains(motivosNoEntregaOrdenados, m)
}

// Etiqueta returns the Spanish label the screen shows for m. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (m MotivoNoEntrega) Etiqueta() string {
	switch m {
	case MotivoNoEntregaNoHabiaNadie:
		return "No había nadie"
	case MotivoNoEntregaNoLoQuisoRecibir:
		return "No lo quiso recibir"
	case MotivoNoEntregaDireccionNoEncontrada:
		return "No encontré la dirección"
	case MotivoNoEntregaOtro:
		return "Otro motivo"
	}
	return string(m)
}

// String returns the wire form of m.
func (m MotivoNoEntrega) String() string { return string(m) }
