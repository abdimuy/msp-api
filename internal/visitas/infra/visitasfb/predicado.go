package visitasfb

import (
	"time"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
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
