package ventfb

import (
	"context"
	"database/sql"

	"github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// HandleEventForTest lets the black-box listener tests reach handleEvent
// directly, so they can deliver an event before the cursor is initialized
// (E-COB-067) without depending on goroutine timing.
func (l *FbEventListener) HandleEventForTest(ctx context.Context, ev outbound.FbEvent) {
	l.handleEvent(ctx, ev)
}

// Etapas de un lote de purga, tal como las ve el hook de pruebas.
const (
	PruneStageRange  = pruneStageRange
	PruneStageDelete = pruneStageDelete
)

// PruneHook is the test view of pruneStmtHook.
type PruneHook = func(ctx context.Context, stage string, q firebird.Querier, args []any) error

// SetPruneHookForTest installs a hook called before each statement of a purge
// batch (E-COB-068). A non-nil error from it aborts the batch.
func (r *PagosChangelogRepo) SetPruneHookForTest(h PruneHook) { r.pruneHook = h }

// SetPruneHookForTest installs a hook called before each statement of a purge
// batch (E-COB-068). A non-nil error from it aborts the batch.
func (r *SaldosChangelogRepo) SetPruneHookForTest(h PruneHook) { r.pruneHook = h }

// WithReadOnlyTxForTest exposes withReadOnlyTx (E-COB-068).
func WithReadOnlyTxForTest(ctx context.Context, conn *sql.Conn, fn func(ctx context.Context, q firebird.Querier) error) error {
	return withReadOnlyTx(ctx, conn, fn)
}
