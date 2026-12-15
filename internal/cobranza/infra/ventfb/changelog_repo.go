package ventfb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"time"

	"github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// Compile-time assertions: both concrete repos must satisfy their ports.
var (
	_ outbound.PagosChangelogRepo  = (*PagosChangelogRepo)(nil)
	_ outbound.SaldosChangelogRepo = (*SaldosChangelogRepo)(nil)
)

// ─── shared scan helper ───────────────────────────────────────────────────────

// scanChangelogRows scans an open *sql.Rows from either MSP_PAGOS_CHANGELOG or
// MSP_SALDOS_CHANGELOG. Column order must be SEQ_ID, PK, TX_ID, COMMIT_AT.
func scanChangelogRows(rows *sql.Rows) ([]outbound.ChangelogEntry, error) {
	defer func() { _ = rows.Close() }()

	var result []outbound.ChangelogEntry
	for rows.Next() {
		var (
			e         outbound.ChangelogEntry
			commitRaw any
		)
		if scanErr := rows.Scan(&e.SeqID, &e.PK, &e.TxID, &commitRaw); scanErr != nil {
			return nil, firebird.MapError(scanErr)
		}
		t, parseErr := firebird.ScanUTCTime(commitRaw)
		if parseErr != nil {
			return nil, parseErr
		}
		e.CommitAt = t
		result = append(result, e)
	}
	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}
	return result, nil
}

// ─── purga por lotes (E-COB-064, E-COB-065, E-COB-068) ───────────────────────

// changelogPruneDeleteTimeout es el techo del servidor para el DELETE de un
// lote, que corre en una transacción de ESCRITURA: mientras dura, esa
// transacción fija el watermark del listener y del sync por cursor. Un DELETE
// [min, tope] de 5,000 filas dura milisegundos (E-COB-065, E-COB-068); el
// techo existe para que un lote anómalo se corte en segundos y no sostenga
// el watermark hasta el FB_STATEMENT_TIMEOUT de 10 minutos, que es lo que
// hacía el DELETE anterior en cada pasada (E-COB-064).
const changelogPruneDeleteTimeout = 30 * time.Second

// changelogPruneRangeTimeout es el techo de la consulta que elige el rango
// del lote. Corre en una transacción de SÓLO LECTURA, que el watermark ignora
// (MON$READ_ONLY = 0 en MinActiveTransactionID), así que puede tardar sin
// frenar la entrega. Tras un reinicio la cota vuelve a 0 y, con el OST fijo,
// esta consulta recorre todos los registros borrados que no se han
// recolectado (E-COB-068: 1 M borrados → 0.8 s y 2 M fetches en dev).
const changelogPruneRangeTimeout = 5 * time.Minute

// Rango del lote: el menor y el mayor SEQ_ID entre los primeros ? con
// SEQ_ID > ? y COMMIT_AT < ?. Recorre la PK en orden desde la cota inferior y
// se detiene al juntar ? filas. MEDIDO en producción (2026-12-14, sólo MAX):
// 0.005 s, 242 lecturas con 5,000 filas (E-COB-065).
const (
	pagosPruneRangeSQL = `
SELECT MIN(LOTE.SEQ_ID), MAX(LOTE.SEQ_ID)
  FROM (SELECT FIRST ? SEQ_ID
          FROM MSP_PAGOS_CHANGELOG
         WHERE SEQ_ID > ? AND COMMIT_AT < ?
         ORDER BY SEQ_ID ASC) LOTE`
	saldosPruneRangeSQL = `
SELECT MIN(LOTE.SEQ_ID), MAX(LOTE.SEQ_ID)
  FROM (SELECT FIRST ? SEQ_ID
          FROM MSP_SALDOS_CHANGELOG
         WHERE SEQ_ID > ? AND COMMIT_AT < ?
         ORDER BY SEQ_ID ASC) LOTE`
)

// Borrado del lote: rango [min, tope] sobre la PK. Plan medido en producción:
// INDEX (PK_*). Nunca un IN (subconsulta), que Firebird ejecuta con el plan
// NATURAL afuera y la subconsulta reevaluada por fila (E-COB-064). Empieza en
// el primer candidato vivo y no en la cota: un rango (cota, tope] recorrería
// también la basura entre la cota y el primer candidato (E-COB-068: 1 M
// borrados → 0.58 s contra 0.013 s).
const (
	pagosPruneDeleteSQL = `
DELETE FROM MSP_PAGOS_CHANGELOG
 WHERE SEQ_ID >= ? AND SEQ_ID <= ? AND COMMIT_AT < ?`
	saldosPruneDeleteSQL = `
DELETE FROM MSP_SALDOS_CHANGELOG
 WHERE SEQ_ID >= ? AND SEQ_ID <= ? AND COMMIT_AT < ?`
)

// Etapas que ve un pruneStmtHook.
const (
	pruneStageRange  = "range"
	pruneStageDelete = "delete"
)

// pruneStmtHook, si no es nil, se llama justo antes de cada sentencia de un
// lote con el contexto y el querier con los que va a correr y sus parámetros.
// Sólo lo usan las pruebas (export_listener_test.go); un error aborta el lote.
type pruneStmtHook func(ctx context.Context, stage string, q firebird.Querier, args []any) error

// changelogPruner holds what both changelog repos need to purge a batch.
type changelogPruner struct {
	pool      *firebird.Pool
	rangeSQL  string
	deleteSQL string
	hook      pruneStmtHook
}

// deleteBatch borra un lote: las filas con COMMIT_AT < cutoff y SEQ_ID en
// [min, tope], donde min y tope son el menor y el mayor SEQ_ID de los primeros
// batchSize candidatos por encima de afterSeq.
//
//  1. El rango se elige en una transacción de sólo lectura (no fija el
//     watermark) con techo de 5 min (E-COB-068).
//  2. El DELETE corre en su propia transacción de escritura corta, techo 30 s.
//
// El conjunto que se borra es el mismo de siempre (COMMIT_AT < cutoff).
// afterSeq es la cota inferior: el llamador le pasa el UpperSeq del lote
// anterior para no volver a recorrer lo ya recorrido —con el OST fijo los
// registros borrados no se recolectan (E-COB-065).
//
// Una fila que entre al rango entre las dos transacciones y ya tenga
// COMMIT_AT < cutoff (escrita hace más de 7 días y confirmada justo ahora)
// también se borra; es el mismo conjunto que definen las condiciones.
//
// Dentro de una transacción ya abierta (pruebas con WithTestTransaction) las
// dos sentencias corren en ella y nada se confirma.
func (p changelogPruner) deleteBatch(ctx context.Context, cutoff time.Time, afterSeq int64, batchSize int) (outbound.ChangelogPruneBatch, error) {
	if batchSize <= 0 {
		return outbound.ChangelogPruneBatch{}, nil
	}
	wallCutoff := firebird.ToWallClock(cutoff)

	lo, hi, err := p.batchRange(ctx, wallCutoff, afterSeq, batchSize)
	if err != nil || hi == nil {
		return outbound.ChangelogPruneBatch{}, err
	}

	var deleted int64
	delCtx := firebird.WithStatementTimeout(ctx, changelogPruneDeleteTimeout)
	err = firebird.RunInTx(delCtx, p.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, p.pool.DB)
		args := []any{*lo, *hi, wallCutoff}
		if p.hook != nil {
			if herr := p.hook(ctx, pruneStageDelete, q, args); herr != nil {
				return herr
			}
		}
		result, eerr := q.ExecContext(ctx, p.deleteSQL, args...)
		if eerr != nil {
			return firebird.MapError(eerr)
		}
		n, rerr := result.RowsAffected()
		if rerr != nil {
			return firebird.MapError(rerr)
		}
		deleted = n
		return nil
	})
	if err != nil {
		return outbound.ChangelogPruneBatch{}, err
	}
	return outbound.ChangelogPruneBatch{Found: true, UpperSeq: *hi, Deleted: int(deleted)}, nil
}

// batchRange elige [min, tope] del lote en una transacción de sólo lectura,
// o en la transacción que ya trae ctx. hi == nil: no hay candidatos.
func (p changelogPruner) batchRange(ctx context.Context, wallCutoff time.Time, afterSeq int64, batchSize int) (lo, hi *int64, err error) { //nolint:nonamedreturns // two nullable bounds read together
	ctx = firebird.WithStatementTimeout(ctx, changelogPruneRangeTimeout)
	query := func(ctx context.Context, q firebird.Querier) error {
		args := []any{batchSize, afterSeq, wallCutoff}
		if p.hook != nil {
			if herr := p.hook(ctx, pruneStageRange, q, args); herr != nil {
				return herr
			}
		}
		if serr := q.QueryRowContext(ctx, p.rangeSQL, args...).Scan(&lo, &hi); serr != nil {
			return firebird.MapError(serr)
		}
		return nil
	}

	if firebird.HasTx(ctx) {
		return lo, hi, query(ctx, firebird.GetQuerier(ctx, p.pool.DB))
	}
	conn, err := p.pool.Conn(ctx)
	if err != nil {
		return nil, nil, firebird.MapError(err)
	}
	defer func() { _ = conn.Close() }()
	if err := withReadOnlyTx(ctx, conn, query); err != nil {
		return nil, nil, err
	}
	return lo, hi, nil
}

// withReadOnlyTx runs fn in a read-only transaction (isc_tpb_read,
// MON$READ_ONLY = 1, which MinActiveTransactionID ignores) on conn, and then
// leaves conn as every other connection of the pool is: its next autocommit
// statement in a read-write READ COMMITTED transaction.
//
// The restore is not optional. firebirdsql v0.9.19 runs a connection's
// autocommit statements in that connection's LAST transaction
// (connection.go:45-47 keeps it in fc.tx; Commit only sets needBegin). After
// a read-only transaction, a plain pool.ExecContext that later borrowed this
// connection failed with "attempted update during read-only transaction"
// (MEDIDO en dev 2026-12-14, E-COB-068). If the restore fails, conn is
// discarded instead of going back to the pool.
//
// A panic in fn skips the restore, so the connection is discarded before the
// panic continues: it must never go back to the pool read-only (E-COB-068).
func withReadOnlyTx(ctx context.Context, conn *sql.Conn, fn func(ctx context.Context, q firebird.Querier) error) error {
	defer func() {
		if p := recover(); p != nil {
			discardConn(conn)
			panic(p)
		}
	}()

	runErr := func() error {
		tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: true})
		if err != nil {
			return firebird.MapError(err)
		}
		defer func() { _ = tx.Rollback() }()
		if err := fn(ctx, tx); err != nil {
			return err
		}
		return firebird.MapError(tx.Commit())
	}()

	if rerr := restoreReadWrite(ctx, conn); rerr != nil {
		discardConn(conn)
		if runErr == nil {
			runErr = rerr
		}
	}
	return runErr
}

// discardConn makes database/sql close conn instead of returning it to the
// pool.
func discardConn(conn *sql.Conn) {
	_ = conn.Raw(func(any) error { return driver.ErrBadConn })
}

// restoreReadWrite opens and commits an empty READ COMMITTED read-write
// transaction on conn, which becomes the one its autocommit statements reuse.
func restoreReadWrite(ctx context.Context, conn *sql.Conn) error {
	tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return firebird.MapError(err)
	}
	if err := tx.Commit(); err != nil {
		_ = tx.Rollback()
		return firebird.MapError(err)
	}
	return nil
}

// ─── PagosChangelogRepo ───────────────────────────────────────────────────────

// PagosChangelogRepo implements outbound.PagosChangelogRepo backed by
// MSP_PAGOS_CHANGELOG.
type PagosChangelogRepo struct {
	pool      *firebird.Pool
	pruneHook pruneStmtHook // sólo pruebas
}

// NewPagosChangelogRepo builds a PagosChangelogRepo wired to pool.
func NewPagosChangelogRepo(pool *firebird.Pool) *PagosChangelogRepo {
	return &PagosChangelogRepo{pool: pool}
}

// Since returns up to limit rows de MSP_PAGOS_CHANGELOG donde SEQ_ID > sinceSeq
// y TX_ID < watermark, ordenados por SEQ_ID ascendente.
func (r *PagosChangelogRepo) Since(ctx context.Context, sinceSeq, watermark int64, limit int) ([]outbound.ChangelogEntry, error) {
	var result []outbound.ChangelogEntry
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		rows, qerr := q.QueryContext(ctx, `
SELECT FIRST ? SEQ_ID, IMPTE_DOCTO_CC_ID, TX_ID, COMMIT_AT
  FROM MSP_PAGOS_CHANGELOG
 WHERE SEQ_ID > ? AND TX_ID < ?
 ORDER BY SEQ_ID ASC`,
			limit, sinceSeq, watermark)
		if qerr != nil {
			return firebird.MapError(qerr)
		}
		var serr error
		result, serr = scanChangelogRows(rows)
		return serr
	})
	return result, err
}

// DeleteBatchOlderThan borra un lote de MSP_PAGOS_CHANGELOG con
// COMMIT_AT < cutoff y SEQ_ID > afterSeq. Ver changelogPruner.deleteBatch, E-COB-065 y E-COB-068.
func (r *PagosChangelogRepo) DeleteBatchOlderThan(ctx context.Context, cutoff time.Time, afterSeq int64, batchSize int) (outbound.ChangelogPruneBatch, error) {
	return changelogPruner{pool: r.pool, rangeSQL: pagosPruneRangeSQL, deleteSQL: pagosPruneDeleteSQL, hook: r.pruneHook}.
		deleteBatch(ctx, cutoff, afterSeq, batchSize)
}

// MaxSeqID retorna el mayor SEQ_ID visible bajo el watermark en
// MSP_PAGOS_CHANGELOG, o 0 cuando la tabla está vacía o todas las filas
// están por encima del watermark.
func (r *PagosChangelogRepo) MaxSeqID(ctx context.Context, watermark int64) (int64, error) {
	var result int64
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		var maxSeq *int64
		serr := q.QueryRowContext(ctx, `
SELECT MAX(SEQ_ID) FROM MSP_PAGOS_CHANGELOG WHERE TX_ID < ?`,
			watermark).Scan(&maxSeq)
		if serr != nil {
			return firebird.MapError(serr)
		}
		if maxSeq != nil {
			result = *maxSeq
		}
		return nil
	})
	return result, err
}

// ─── SaldosChangelogRepo ──────────────────────────────────────────────────────

// SaldosChangelogRepo implements outbound.SaldosChangelogRepo backed by
// MSP_SALDOS_CHANGELOG.
type SaldosChangelogRepo struct {
	pool      *firebird.Pool
	pruneHook pruneStmtHook // sólo pruebas
}

// NewSaldosChangelogRepo builds a SaldosChangelogRepo wired to pool.
func NewSaldosChangelogRepo(pool *firebird.Pool) *SaldosChangelogRepo {
	return &SaldosChangelogRepo{pool: pool}
}

// Since returns up to limit rows de MSP_SALDOS_CHANGELOG donde SEQ_ID > sinceSeq
// y TX_ID < watermark, ordenados por SEQ_ID ascendente.
func (r *SaldosChangelogRepo) Since(ctx context.Context, sinceSeq, watermark int64, limit int) ([]outbound.ChangelogEntry, error) {
	var result []outbound.ChangelogEntry
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		rows, qerr := q.QueryContext(ctx, `
SELECT FIRST ? SEQ_ID, DOCTO_CC_ID, TX_ID, COMMIT_AT
  FROM MSP_SALDOS_CHANGELOG
 WHERE SEQ_ID > ? AND TX_ID < ?
 ORDER BY SEQ_ID ASC`,
			limit, sinceSeq, watermark)
		if qerr != nil {
			return firebird.MapError(qerr)
		}
		var serr error
		result, serr = scanChangelogRows(rows)
		return serr
	})
	return result, err
}

// DeleteBatchOlderThan borra un lote de MSP_SALDOS_CHANGELOG con
// COMMIT_AT < cutoff y SEQ_ID > afterSeq. Ver changelogPruner.deleteBatch, E-COB-065 y E-COB-068.
func (r *SaldosChangelogRepo) DeleteBatchOlderThan(ctx context.Context, cutoff time.Time, afterSeq int64, batchSize int) (outbound.ChangelogPruneBatch, error) {
	return changelogPruner{pool: r.pool, rangeSQL: saldosPruneRangeSQL, deleteSQL: saldosPruneDeleteSQL, hook: r.pruneHook}.
		deleteBatch(ctx, cutoff, afterSeq, batchSize)
}

// MaxSeqID retorna el mayor SEQ_ID visible bajo el watermark en
// MSP_SALDOS_CHANGELOG, o 0 cuando la tabla está vacía o todas las filas
// están por encima del watermark.
func (r *SaldosChangelogRepo) MaxSeqID(ctx context.Context, watermark int64) (int64, error) {
	var result int64
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		var maxSeq *int64
		serr := q.QueryRowContext(ctx, `
SELECT MAX(SEQ_ID) FROM MSP_SALDOS_CHANGELOG WHERE TX_ID < ?`,
			watermark).Scan(&maxSeq)
		if serr != nil {
			return firebird.MapError(serr)
		}
		if maxSeq != nil {
			result = *maxSeq
		}
		return nil
	})
	return result, err
}
