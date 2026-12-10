package domain

import "slices"

// AuditoriaGPS is the outcome of the delivery audit Cerrar runs (spec §4.1):
// the distance between where the item was picked up and where it was handed
// back. It is stored on the folio_cerrado event (MSP_GA_EVENTO.AUDITORIA_GPS,
// migración 000071) together with the distance in meters.
//
//   - sin_desvio: the distance is within the threshold.
//   - con_desvio: the distance exceeds the threshold; Cerrar demanded a
//     justification, which travels in the event description.
//   - no_aplica: the delivery has a point but there is nothing to compare it
//     against (a piso folio has no pickup, or no pickup event carries GPS).
//     The folio still closes, and the event says why there is no distance.
//   - sin_ubicacion: the delivery itself was saved without a location (D7:
//     the phone waits 30 s for a fix and then lets the cobrador save). The
//     office sees it as "Sin ubicación"; no justification is demanded.
type AuditoriaGPS string

// The three audit outcomes.
const (
	AuditoriaGPSSinDesvio AuditoriaGPS = "sin_desvio"
	AuditoriaGPSConDesvio AuditoriaGPS = "con_desvio"
	AuditoriaGPSNoAplica  AuditoriaGPS = "no_aplica"
	// AuditoriaGPSSinUbicacion: the delivery event has no GPS.
	AuditoriaGPSSinUbicacion AuditoriaGPS = "sin_ubicacion"
)

// auditoriasGPSOrdenadas lists every delivery-audit outcome once. It is the
// single source of truth: IsValid accepts exactly these values and the catalog
// endpoint hands out exactly these, with their labels (R11).
var auditoriasGPSOrdenadas = []AuditoriaGPS{
	AuditoriaGPSSinDesvio, AuditoriaGPSConDesvio, AuditoriaGPSNoAplica, AuditoriaGPSSinUbicacion,
}

// AuditoriasGPS returns every delivery-audit outcome in a stable order, as a
// fresh slice the caller may keep or reorder.
func AuditoriasGPS() []AuditoriaGPS { return slices.Clone(auditoriasGPSOrdenadas) }

// ParseAuditoriaGPS validates and returns an AuditoriaGPS.
// Returns ErrAuditoriaGPSInvalida if s is not one of the three outcomes.
func ParseAuditoriaGPS(s string) (AuditoriaGPS, error) {
	a := AuditoriaGPS(s)
	if !a.IsValid() {
		return "", ErrAuditoriaGPSInvalida
	}
	return a, nil
}

// IsValid reports whether a is a known AuditoriaGPS value: exactly the values of
// auditoriasGPSOrdenadas, so the catalog and the validation cannot drift apart.
func (a AuditoriaGPS) IsValid() bool {
	return slices.Contains(auditoriasGPSOrdenadas, a)
}

// Etiqueta returns the Spanish label the screens show for a. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (a AuditoriaGPS) Etiqueta() string {
	switch a {
	case AuditoriaGPSSinDesvio:
		return "Sin desvío"
	case AuditoriaGPSConDesvio:
		return "Con desvío"
	case AuditoriaGPSNoAplica:
		return "No aplica"
	case AuditoriaGPSSinUbicacion:
		return "Sin ubicación"
	}
	return string(a)
}

// String returns the string representation of a.
func (a AuditoriaGPS) String() string { return string(a) }
