package domain

import (
	"math"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// ErrVisitaUbicacionInvalida is returned when a late location is not a real
// fix: a non-finite number, outside the WGS84 range, or exactly 0,0.
//
// 0,0 is how a visit is stored when the phone had no fix at capture time
// (E-VIS-113), so accepting it here would "apply" the very absence the late
// update exists to repair. The phone sends nothing when it has no location.
var ErrVisitaUbicacionInvalida = apperror.NewValidation(
	"visita_ubicacion_invalida",
	"la ubicación de la visita no es válida",
)

// ValidarUbicacionTardia reports whether (lat, lng) can be applied to a visit
// that was stored without location (E-VIS-114).
func ValidarUbicacionTardia(lat, lng float64) error {
	if math.IsNaN(lat) || math.IsInf(lat, 0) || math.IsNaN(lng) || math.IsInf(lng, 0) {
		return ErrVisitaUbicacionInvalida
	}
	if lat < -90 || lat > 90 || lng < -180 || lng > 180 {
		return ErrVisitaUbicacionInvalida
	}
	if lat == 0 && lng == 0 {
		return ErrVisitaUbicacionInvalida
	}
	return nil
}
