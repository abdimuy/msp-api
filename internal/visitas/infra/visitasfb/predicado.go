package visitasfb

import (
	"time"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// predicadoZona builds THE fragment of spec §5.4.2 that decides which rows of
// MSP_VISITAS belong to a zona's download. The sync, the digest, the ids, the
// by-ids of the zona (P2 Tarea 10) and the server agenda (Tarea 11) all take
// their WHERE from here; nobody else writes this condition (I4: the three
// channels must deliver identical sets, so they must share one predicate).
//
// alias is the table alias of MSP_VISITAS in the caller's statement. The
// arguments, in order, come from argsPredicado.
//
// The safe mark (UPDATED_AT <= upper, marca_segura.go) is NOT part of it: it
// is a delay on WHEN a row is delivered, not on WHETHER it belongs, and it is
// appended by each channel with the same MarcaSegura.
func predicadoZona(alias string) string {
	return alias + ".ZONA_CLIENTE_ID = ? AND " +
		alias + ".UPDATED_AT IS NOT NULL AND " +
		alias + ".FECHA >= ?"
}

// argsPredicado returns the bound arguments of predicadoZona, in its order.
// desde is an instant (the start of the window); FECHA is a wall-clock
// TIMESTAMP, so it is bound through firebird.ToWallClock here, once, and every
// channel binds the same value (DATETIME_HANDLING.md).
func argsPredicado(zonaID int, desde time.Time) []any {
	return []any{zonaID, firebird.ToWallClock(desde)}
}

// desdePorOmision is the server default of `desde` (spec §5.4.2, DA-3): the
// 00:00 of (hoy − ventanaDias) in the business zone, returned in UTC.
// hoy is the civil day of the business, computed by the caller from its
// clock; this function reads no clock.
func desdePorOmision(hoy domain.FechaCivil, ventanaDias int, loc *time.Location) time.Time {
	inicio := hoy.InicioEn(loc).In(loc)
	return time.Date(inicio.Year(), inicio.Month(), inicio.Day()-ventanaDias, 0, 0, 0, 0, loc).UTC()
}
