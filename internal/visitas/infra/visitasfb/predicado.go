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
// is a delay on WHEN a row is delivered, not on WHETHER it belongs, and
// whereBajada appends it for every channel.
func predicadoZona(alias string) string {
	return alias + ".ZONA_CLIENTE_ID = ? AND " +
		alias + ".UPDATED_AT IS NOT NULL AND " +
		alias + ".FECHA >= ?"
}

// whereBajada is THE WHERE of every channel of the download: the predicate
// of spec §5.4.2 plus the safe mark (UPDATED_AT <= upper, E-VIS-056). Sync,
// digest, ids and by-ids of the zona call it (TestPredicado_LoUsanLosTresCanales),
// and it is the only caller of predicadoZona, so no channel can derive its own
// condition or forget the mark (I4). The agenda of Tarea 11 uses it too.
// Its arguments, in order, come from argsBajada.
func whereBajada(alias string) string { //nolint:unparam // el alias es del llamador; la agenda (Tarea 11) arma su propia sentencia
	return predicadoZona(alias) + " AND " + alias + ".UPDATED_AT <= ?"
}

// argsBajada returns the bound arguments of whereBajada, in its order. The
// mark is bound through firebird.ToWallClock like every TIMESTAMP.
func argsBajada(zonaID int, desde time.Time, m MarcaSegura) []any {
	return append(argsPredicado(zonaID, desde), firebird.ToWallClock(m.Upper))
}

// argsPredicado returns the bound arguments of predicadoZona, in its order.
// desde is an instant (the start of the window); FECHA is a wall-clock
// TIMESTAMP, so it is bound through firebird.ToWallClock here, once, and every
// channel binds the same value (DATETIME_HANDLING.md).
func argsPredicado(zonaID int, desde time.Time) []any {
	return []any{zonaID, firebird.ToWallClock(desde)}
}

// predicadoTareasZona is THE fragment that decides which rows of
// MSP_TAREAS_VISITA belong to a zona's download of tareas (plan P3 Tarea 4,
// spec §6.2). Sync, digest, ids and by-ids take it through whereBajadaTareas;
// the desktop list (ListarPorZona) takes it without the mark. The window is
// the same V as visitas (desde = hoy − 92 días by default): the spec does not
// fix one for tareas, so symmetry was chosen and reported (gap of §6.2).
// Cancelled tareas DO belong: a cancellation is a change with a new
// UPDATED_AT, so there are no tombstones. UPDATED_AT is NOT NULL in this
// table, so there is no "IS NOT NULL" clause as for visitas.
func predicadoTareasZona(alias string) string {
	return alias + ".ZONA_CLIENTE_ID = ? AND " + alias + ".FECHA >= ?"
}

// whereBajadaTareas is THE WHERE of every channel of the tareas download:
// predicadoTareasZona plus the safe mark (UPDATED_AT <= upper). Its arguments,
// in order, come from argsBajadaTareas (E-VIS-093).
func whereBajadaTareas(alias string) string { //nolint:unparam // el alias es del llamador, como en whereBajada
	return predicadoTareasZona(alias) + " AND " + alias + ".UPDATED_AT <= ?"
}

// argsPredicadoTareas returns the bound arguments of predicadoTareasZona.
// FECHA is a DATE holding a CIVIL date, so desde (an instant) is bound as the
// business's civil day "YYYY-MM-DD" it falls on — never through ToWallClock
// as a TIMESTAMP (E-VIS-014): every channel binds the same text.
func argsPredicadoTareas(zonaID int, desde time.Time) []any {
	return []any{zonaID, domain.FechaCivilDe(desde, firebird.BusinessTZ()).String()}
}

// argsBajadaTareas returns the bound arguments of whereBajadaTareas.
func argsBajadaTareas(zonaID int, desde, upper time.Time) []any {
	return append(argsPredicadoTareas(zonaID, desde), firebird.ToWallClock(upper))
}
