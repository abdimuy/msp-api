package visitasfb

import (
	"errors"
	"time"

	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// # The safe mark of the visitas download (spec §5.4.4, E-VIS-056)
//
// A row of MSP_VISITAS is delivered only when UPDATED_AT ≤ ahora − N, and the
// cursor pair (UPDATED_AT, ID) never moves past ahora − N. "ahora" is the
// Go clock — the SAME source the writer stamps UPDATED_AT from
// (Repo.clock). There is no MON$ in it.
//
// Why a fixed delay and not MIN(MON$TIMESTAMP) of the open transactions (the
// SQL of the plan, Tarea 9): that SQL filtered MON$STATE = 1, and a
// read-write transaction idle between statements reads MON$STATE = 0
// (E-VIS-043, MEDIDO on FB 4.0.2 and 5.0.3; same cause as E-COB-033 in the
// pagos watermark). It never saw the transactions that commit late. Three
// gates "antes" (2026-10-18) chose this design instead and measured it with
// the harness of the third gate (scratchpad t9g3, matriz-fb4/fb5).
//
// The delay is safe because of the writer's rules (escritura_segura.go):
//
//  1. UPDATED_AT = t1 is read from the clock inside the transaction, right
//     before the write;
//  2. at the END of the outer transaction, if ahora − t1 ≥ N/2 (wall clock),
//     it rolls back and retries with a new stamp (at most 3 attempts, then
//     503);
//  3. AFTER the commit, if ahora − t1 ≥ N/2, UPDATED_AT is stamped again in a
//     new transaction.
//
// So a row becomes visible before ahora − N reaches its stamp, or it gets a
// new stamp after it became visible. What this does NOT cover, said out loud:
// a COMMIT whose outcome is unknown (an error on COMMIT that still lands,
// E-VIS-030 — no restamp runs) and a wall-clock jump backwards larger than N.
// Both are covered by the inventory of T10/T18 (digest/ids/by-ids and the
// phone's daily direct reconciliation), not by the mark.

// RetrasoBajadaPorOmision is N, the delay of the visitas download. It is
// configurable (VISITAS_BAJADA_RETRASO). Changing it does not change WHICH
// rows a zona gets, only WHEN, so it does not by itself oblige a sync_epoch
// bump; but the writer's thresholds (N/2, N/4) derive from the same N, so a
// writer and a reader must run with one value — the same process does.
const RetrasoBajadaPorOmision = 30 * time.Second

// IntentosEscrituraMax is the cap of attempts of one write on MSP_VISITAS
// before answering ErrVisitaEscrituraReintentosAgotados (503).
const IntentosEscrituraMax = 3

// MarcaSegura is the upper bound of one page of the download: Upper =
// Ahora − Retraso.
type MarcaSegura struct {
	Ahora   time.Time
	Upper   time.Time
	Retraso time.Duration
}

// MarcaSeguraEn computes the mark for the instant ahora. The monotonic
// reading is dropped (Round(0)): the mark is compared against stamps written
// to the database, which only carry the wall clock.
func MarcaSeguraEn(ahora time.Time, retraso time.Duration) MarcaSegura {
	a := ahora.Round(0).UTC()
	return MarcaSegura{Ahora: a, Upper: a.Add(-retraso), Retraso: retraso}
}

// LeerMarcaSegura is the mark for now, from the repository's clock — the
// same clock that stamps UPDATED_AT.
func (r *Repo) LeerMarcaSegura() MarcaSegura {
	return MarcaSeguraEn(r.clock.Now(), r.retraso)
}

// umbralAutocomprobacion is N/2: a write whose stamp is this old (wall clock)
// at the end of its transaction rolls back and retries; after its commit, it
// is stamped again.
func umbralAutocomprobacion(retraso time.Duration) time.Duration { return retraso / 2 }

// tiempoMaximoDeBloqueo is N/4: how long one statement of a write on
// MSP_VISITAS may wait on a lock. The driver (nakagami/firebirdsql v0.9.19)
// exposes no isc_tpb_lock_timeout — only WAIT or NO WAIT
// (transaction.go:36-90) — so the bound is applied as the server's statement
// timeout (firebird.WithStatementTimeout), which Firebird counts in whole
// seconds, rounded up.
func tiempoMaximoDeBloqueo(retraso time.Duration) time.Duration { return retraso / 4 }

// transcurridoPared is a − b on the WALL clock, never the monotonic one: the
// stamp is a wall-clock value in the database and the download compares wall
// clocks, so the self-check must measure the same thing (a monotonic
// difference hides a wall jump that the reader does see).
func transcurridoPared(a, b time.Time) time.Duration {
	return a.Round(0).Sub(b.Round(0))
}

// estampaVieja reports whether a stamp t1 is too old at ahora: ahora − t1 ≥
// N/2 on the wall clock. One rule for the check before the commit and the
// one after it.
func estampaVieja(ahora, t1 time.Time, retraso time.Duration) bool {
	return transcurridoPared(ahora, t1) >= umbralAutocomprobacion(retraso)
}

// PosicionCursor is the (UPDATED_AT, ID) of one delivered row.
type PosicionCursor struct {
	UpdatedAt time.Time
	ID        string
}

// Cursor is the pair the download hands back to the phone. Both nil, or both
// set when a page moved it; AfterID nil with UpdatedAt set means "no new
// position" (COBRANZA-SYNC.md §2: an empty page returns the received cursor
// and after_id = null). It is the port's type, so the repo hands it to the
// use case as is.
type Cursor = outbound.CursorBajada

var (
	errCursorSobreLaMarca = errors.New("visitasfb: la última fila de la página pasa la marca segura")
	errCursorRetrocede    = errors.New("visitasfb: la última fila de la página está antes del cursor recibido")
)

// CursorTrasPagina is the cursor after a page whose last delivered row is
// ultima (nil for an empty page). It never moves past m.Upper and never
// moves backwards: a page that violates either is a bug in the query, and
// answering it would make the phone skip rows forever, so it is an error.
func CursorTrasPagina(recibido Cursor, ultima *PosicionCursor, m MarcaSegura) (Cursor, error) {
	if ultima == nil {
		return Cursor{UpdatedAt: copiarTiempo(recibido.UpdatedAt)}, nil
	}
	u := ultima.UpdatedAt.Round(0).UTC()
	if u.After(m.Upper) {
		return Cursor{}, errCursorSobreLaMarca
	}
	if recibido.UpdatedAt != nil && antesDe(u, ultima.ID, *recibido.UpdatedAt, derefID(recibido.AfterID)) {
		return Cursor{}, errCursorRetrocede
	}
	id := ultima.ID
	return Cursor{UpdatedAt: &u, AfterID: &id}, nil
}

// antesDe orders positions the way the query does: ORDER BY UPDATED_AT, ID,
// comparing ID as bytes.
func antesDe(au time.Time, aid string, bu time.Time, bid string) bool {
	if !au.Equal(bu) {
		return au.Before(bu)
	}
	return aid < bid
}

func derefID(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func copiarTiempo(p *time.Time) *time.Time {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}
