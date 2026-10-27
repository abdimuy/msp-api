package outbound

import (
	"context"
	"time"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// CursorBajada is the cursor PAIR (UPDATED_AT, ID) of the visitas download
// (spec §5.4.3, COBRANZA-SYNC.md §2). Both nil on a first sync. After a page
// with rows both are set; after an empty page UpdatedAt is the cursor the
// phone sent and AfterID is nil, which means "no new position" — the phone
// keeps the after_id it already has. AfterID set with UpdatedAt nil is never
// produced and never accepted.
type CursorBajada struct {
	UpdatedAt *time.Time
	AfterID   *string
}

// VisitaBajada is one row of the download: the visita plus the two values the
// channels compare, taken from the row itself. IDCrudo is MSP_VISITAS.ID as
// the database holds it (trimmed of CHAR padding, NOT reformatted through
// uuid.UUID.String()): the cursor, the ids channel and by-ids all compare the
// database text, so the id the phone receives must be that same text.
type VisitaBajada struct {
	Visita    *domain.Visita
	IDCrudo   string
	UpdatedAt time.Time
}

// PaginaBajada is one page of GET /visitas/sync/zona/{zona_id}.
type PaginaBajada struct {
	Items   []VisitaBajada
	Cursor  CursorBajada
	HasMore bool
	// Ahora is "ahora" of the safe mark, from the repository's clock (the
	// same clock that stamps UPDATED_AT). It is the response's server_now.
	Ahora time.Time
	// Upper is the safe mark of this page: Ahora − N.
	Upper time.Time
}

// EntradaInventario is one (ID, UPDATED_AT) of the zona's inventory.
type EntradaInventario struct {
	IDCrudo   string
	UpdatedAt time.Time
}

// InventarioBajada is every row of the zona's download, as (ID, UPDATED_AT),
// under one safe mark. The digest is computed from it in the app layer, with
// the same formatter that writes updated_at on the sync's items.
type InventarioBajada struct {
	Entradas []EntradaInventario
	Ahora    time.Time
	Upper    time.Time
}

// BajadaVisitasRepo is the read side of the visitas download (P2 Tarea 10,
// spec §5.4). Its four channels share ONE WHERE — the predicate of §5.4.2 plus
// the safe mark — so for the same zona and the same desde they deliver the
// same set (I4). Each call reads the safe mark BEFORE it opens its READ
// COMMITTED transaction (E-VIS-061).
type BajadaVisitasRepo interface {
	// SyncPorZona returns up to limit rows after cursor, ordered by
	// (UPDATED_AT, ID).
	SyncPorZona(ctx context.Context, zonaID int, desde time.Time, cursor CursorBajada, limit int) (PaginaBajada, error)
	// DigestZona returns the whole inventory of the zona.
	DigestZona(ctx context.Context, zonaID int, desde time.Time) (InventarioBajada, error)
	// IDsZona returns up to limit ids greater than after (bytes), ordered by
	// ID, and whether more remain.
	IDsZona(ctx context.Context, zonaID int, desde time.Time, after string, limit int) ([]string, bool, error)
	// ByIDsZona returns the rows among ids that belong to the zona's
	// download, ordered by ID. An id outside it is simply absent.
	ByIDsZona(ctx context.Context, zonaID int, desde time.Time, ids []string) ([]VisitaBajada, error)
}

// SyncEpochRepo reads the effective generation of a download resource from
// MSP_CFG_SYNC_EPOCH (spec §5.4.5).
type SyncEpochRepo interface {
	Efectivo(ctx context.Context, recurso string, zonaID int) (int, error)
}
