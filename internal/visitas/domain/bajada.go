//nolint:misspell // vocabulario español por convención del proyecto.
package domain

import "time"

// DesdeBajadaPorOmision is the server default of `desde` for the visitas
// download (spec §5.4.2, DA-3): the 00:00 of (hoy − ventanaDias) in the
// business zone, returned in UTC. hoy is the business's civil day, computed
// by the caller from its clock (FechaCivilDe(clock.Now(), loc)); this function
// reads no clock. The use case applies it — never a helper shared with other
// endpoints (COBRANZA-SYNC.md:218-221).
func DesdeBajadaPorOmision(hoy FechaCivil, ventanaDias int, loc *time.Location) time.Time {
	inicio := hoy.InicioEn(loc).In(loc)
	return time.Date(inicio.Year(), inicio.Month(), inicio.Day()-ventanaDias, 0, 0, 0, 0, loc).UTC()
}
