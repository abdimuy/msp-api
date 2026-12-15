package outbound

import (
	"context"
	"time"
)

// ChangelogEntry is one row from MSP_PAGOS_CHANGELOG or MSP_SALDOS_CHANGELOG.
// PK refers to IMPTE_DOCTO_CC_ID (pagos) or DOCTO_CC_ID (saldos).
type ChangelogEntry struct {
	SeqID    int64
	PK       int
	TxID     int64
	CommitAt time.Time
}

// ChangelogPruneBatch is the outcome of one DeleteBatchOlderThan call.
//
// The batch is the first batchSize rows with SEQ_ID > afterSeq and
// COMMIT_AT < cutoff, in SEQ_ID order; UpperSeq is the highest SEQ_ID among
// them. The range is chosen in a read-only transaction and the DELETE runs in
// its own short write transaction (E-COB-068). Every statement is a range on the
// primary key, so its cost does not grow with the table (E-COB-064: the old
// single DELETE ... WHERE SEQ_ID IN (SELECT FIRST n ...) ran a NATURAL scan
// with the subquery re-evaluated per row and never finished in production).
type ChangelogPruneBatch struct {
	// Found is false when no row with SEQ_ID > afterSeq and COMMIT_AT < cutoff
	// exists: the purge has caught up. Deleted and UpperSeq are zero then.
	Found bool
	// UpperSeq is the batch's inclusive upper bound. The caller passes it as
	// afterSeq of the next batch, so rows already walked (including deleted
	// versions Firebird has not garbage-collected yet) are not walked again.
	UpperSeq int64
	// Deleted is how many rows the batch deleted.
	Deleted int
}

// PagosChangelogRepo reads / prunes MSP_PAGOS_CHANGELOG.
//
// Cursor protocol: callers pass sinceSeq (exclusive lower bound on SEQ_ID)
// and watermark (exclusive upper bound on TX_ID). The returned entries are
// strictly ordered by SEQ_ID ascending and capped at limit.
//
// The watermark excludes rows written by in-flight transactions, which lets
// callers safely advance their lastSeenSeq without losing rows from
// long-running Microsip GUI transactions that haven't committed yet.
type PagosChangelogRepo interface {
	// Since returns up to limit rows where SEQ_ID > sinceSeq AND TX_ID < watermark,
	// ordered by SEQ_ID ascending. limit must be > 0.
	Since(ctx context.Context, sinceSeq, watermark int64, limit int) ([]ChangelogEntry, error)

	// DeleteBatchOlderThan deletes one bounded batch of rows where
	// COMMIT_AT < cutoff and SEQ_ID > afterSeq. See ChangelogPruneBatch,
	// E-COB-065 and E-COB-068.
	DeleteBatchOlderThan(ctx context.Context, cutoff time.Time, afterSeq int64, batchSize int) (ChangelogPruneBatch, error)

	// MaxSeqID returns the highest SEQ_ID where TX_ID < watermark, or 0 if the
	// table is empty / all rows are above watermark. Used at listener startup
	// to position the cursor at "everything visible right now".
	MaxSeqID(ctx context.Context, watermark int64) (int64, error)
}

// SaldosChangelogRepo is the analogous port for MSP_SALDOS_CHANGELOG.
type SaldosChangelogRepo interface {
	Since(ctx context.Context, sinceSeq, watermark int64, limit int) ([]ChangelogEntry, error)
	DeleteBatchOlderThan(ctx context.Context, cutoff time.Time, afterSeq int64, batchSize int) (ChangelogPruneBatch, error)
	MaxSeqID(ctx context.Context, watermark int64) (int64, error)
}
