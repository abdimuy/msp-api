//nolint:misspell // Spanish vocabulary by project convention.
package ventfb_test

// Integration tests for the batched changelog purge (E-COB-064, E-COB-065).
//
// Everything runs inside fbtestutil.WithTestTransaction: the repo's RunInTx is
// re-entrant, so the SELECT and the DELETE of each batch run in the test's
// transaction and the rollback undoes them. No row of the shared dev database
// is deleted, not even the test's own. The E-COB-063 guard is applied inside
// the same transaction before every purge: if any row the test did not insert
// has COMMIT_AT before the cutoff, the test aborts without purging.

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cobranzaventfb "github.com/abdimuy/msp-api/internal/cobranza/infra/ventfb"
	"github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// changelogTabla names one changelog table and its PK column for the helpers
// below. Only these two values exist; the name is never user input.
type changelogTabla struct {
	nombre string
	gen    string
	pkCol  string
}

var (
	tablaPagos  = changelogTabla{"MSP_PAGOS_CHANGELOG", "GEN_MSP_PAGOS_CHANGELOG_SEQ", "IMPTE_DOCTO_CC_ID"}
	tablaSaldos = changelogTabla{"MSP_SALDOS_CHANGELOG", "GEN_MSP_SALDOS_CHANGELOG_SEQ", "DOCTO_CC_ID"}
)

// insertarEnTx inserts one changelog row inside the test transaction carried
// by ctx and returns its SEQ_ID. The rollback removes it.
func insertarEnTx(ctx context.Context, t *testing.T, pool *firebird.Pool, tabla changelogTabla, pk int, commitAt time.Time) int64 {
	t.Helper()
	q := firebird.GetQuerier(ctx, pool.DB)
	var seq int64
	require.NoError(t, q.QueryRowContext(ctx,
		`SELECT GEN_ID(`+tabla.gen+`, 1) FROM RDB$DATABASE`).Scan(&seq))
	_, err := q.ExecContext(ctx,
		`INSERT INTO `+tabla.nombre+` (SEQ_ID, `+tabla.pkCol+`, TX_ID, COMMIT_AT) VALUES (?, ?, ?, ?)`,
		seq, pk, int64(1), firebird.ToWallClock(commitAt))
	require.NoError(t, err)
	return seq
}

// requirePurgaSoloAlcanzaFilasDeLaPruebaEnTx is the E-COB-063 guard applied
// inside the test transaction and to either table: it aborts, without
// purging, when the rows with COMMIT_AT < cutoff are not exactly propias.
func requirePurgaSoloAlcanzaFilasDeLaPruebaEnTx(ctx context.Context, t *testing.T, pool *firebird.Pool, tabla changelogTabla, cutoff time.Time, propias int) {
	t.Helper()
	var alcanzadas int
	require.NoError(t, firebird.GetQuerier(ctx, pool.DB).QueryRowContext(ctx,
		`SELECT COUNT(*) FROM `+tabla.nombre+` WHERE COMMIT_AT < ?`,
		firebird.ToWallClock(cutoff)).Scan(&alcanzadas))
	if alcanzadas != propias {
		t.Fatalf("%s: la purga con cutoff=%s alcanzaría %d filas y la prueba sólo insertó %d: "+
			"hay filas ajenas con COMMIT_AT anterior al cutoff; no se purga (E-COB-063)",
			tabla.nombre, cutoff.Format(time.RFC3339), alcanzadas, propias)
	}
}

// existeEnTx reports whether SEQ_ID seq is still in the table, as the test
// transaction sees it.
func existeEnTx(ctx context.Context, t *testing.T, pool *firebird.Pool, tabla changelogTabla, seq int64) bool {
	t.Helper()
	var n int
	require.NoError(t, firebird.GetQuerier(ctx, pool.DB).QueryRowContext(ctx,
		`SELECT COUNT(*) FROM `+tabla.nombre+` WHERE SEQ_ID = ?`, seq).Scan(&n))
	return n == 1
}

type batchDeleter interface {
	DeleteBatchOlderThan(ctx context.Context, cutoff time.Time, afterSeq int64, batchSize int) (outbound.ChangelogPruneBatch, error)
}

// probarLotesPorRango is the shared body of the pagos and saldos tests: 7 old
// rows, 2 new ones and one exactly at the cutoff; batches of 3 must delete
// the old ones 3+3+1, each batch reporting its upper bound, and then answer
// Found=false. The new rows and the one at the cutoff survive.
func probarLotesPorRango(t *testing.T, tabla changelogTabla, repo func(*firebird.Pool) batchDeleter) {
	t.Helper()
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		viejas := make([]int64, 7)
		for i := range viejas {
			viejas[i] = insertarEnTx(ctx, t, pool, tabla, uniquePK(60+i), purgaFilaViejaAt)
		}
		nuevas := []int64{
			insertarEnTx(ctx, t, pool, tabla, uniquePK(70), purgaFilaNuevaAt),
			insertarEnTx(ctx, t, pool, tabla, uniquePK(71), purgaFilaNuevaAt),
		}
		borde := insertarEnTx(ctx, t, pool, tabla, uniquePK(72), purgaCutoff)

		requirePurgaSoloAlcanzaFilasDeLaPruebaEnTx(ctx, t, pool, tabla, purgaCutoff, len(viejas))

		r := repo(pool)
		b1, err := r.DeleteBatchOlderThan(ctx, purgaCutoff, 0, 3)
		require.NoError(t, err)
		assert.Equal(t, outbound.ChangelogPruneBatch{Found: true, UpperSeq: viejas[2], Deleted: 3}, b1)
		assert.False(t, existeEnTx(ctx, t, pool, tabla, viejas[2]))
		assert.True(t, existeEnTx(ctx, t, pool, tabla, viejas[3]), "el lote se detiene en su tope")

		b2, err := r.DeleteBatchOlderThan(ctx, purgaCutoff, b1.UpperSeq, 3)
		require.NoError(t, err)
		assert.Equal(t, outbound.ChangelogPruneBatch{Found: true, UpperSeq: viejas[5], Deleted: 3}, b2)

		b3, err := r.DeleteBatchOlderThan(ctx, purgaCutoff, b2.UpperSeq, 3)
		require.NoError(t, err)
		assert.Equal(t, outbound.ChangelogPruneBatch{Found: true, UpperSeq: viejas[6], Deleted: 1}, b3)

		b4, err := r.DeleteBatchOlderThan(ctx, purgaCutoff, b3.UpperSeq, 3)
		require.NoError(t, err)
		assert.Equal(t, outbound.ChangelogPruneBatch{}, b4, "sin candidatos: Found=false")

		for _, seq := range viejas {
			assert.False(t, existeEnTx(ctx, t, pool, tabla, seq), "fila vieja SEQ_ID=%d debía borrarse", seq)
		}
		for _, seq := range nuevas {
			assert.True(t, existeEnTx(ctx, t, pool, tabla, seq), "fila nueva SEQ_ID=%d no debía borrarse", seq)
		}
		assert.True(t, existeEnTx(ctx, t, pool, tabla, borde), "COMMIT_AT == cutoff sobrevive (comparación estricta)")
	})
}

// TestPagosChangelogRepo_E_COB_065_LotesPorRango: see probarLotesPorRango.
//
//nolint:paralleltest
func TestPagosChangelogRepo_E_COB_065_LotesPorRango(t *testing.T) {
	requireFBEnv(t)
	requireMigration000022(t)
	probarLotesPorRango(t, tablaPagos, func(p *firebird.Pool) batchDeleter { return cobranzaventfb.NewPagosChangelogRepo(p) })
}

// TestSaldosChangelogRepo_E_COB_065_LotesPorRango: see probarLotesPorRango.
// Before E-COB-065 the saldos purge had no integration test (E-COB-063).
//
//nolint:paralleltest
func TestSaldosChangelogRepo_E_COB_065_LotesPorRango(t *testing.T) {
	requireFBEnv(t)
	requireMigration000022(t)
	probarLotesPorRango(t, tablaSaldos, func(p *firebird.Pool) batchDeleter { return cobranzaventfb.NewSaldosChangelogRepo(p) })
}

// probarCotaInferior: an old row at or below afterSeq is NOT deleted, even
// though its COMMIT_AT qualifies, and the upper bound is taken among the rows
// above the floor. The batch starts strictly above the floor in both
// statements — this is what keeps a batch from walking again what earlier
// batches already walked (E-COB-065). Mutation: dropping "SEQ_ID > ?" from
// either statement turns this red.
func probarCotaInferior(t *testing.T, tabla changelogTabla, repo func(*firebird.Pool) batchDeleter) {
	t.Helper()
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		debajo := insertarEnTx(ctx, t, pool, tabla, uniquePK(80), purgaFilaViejaAt)
		enLaCota := insertarEnTx(ctx, t, pool, tabla, uniquePK(81), purgaFilaViejaAt)
		arriba := insertarEnTx(ctx, t, pool, tabla, uniquePK(82), purgaFilaViejaAt)

		requirePurgaSoloAlcanzaFilasDeLaPruebaEnTx(ctx, t, pool, tabla, purgaCutoff, 3)

		// batchSize 1: the upper bound must be the first candidate ABOVE the
		// floor (arriba). Without the floor in the SELECT it would be debajo,
		// which is below the floor, and the batch would delete nothing.
		b, err := repo(pool).DeleteBatchOlderThan(ctx, purgaCutoff, enLaCota, 1)
		require.NoError(t, err)

		assert.Equal(t, outbound.ChangelogPruneBatch{Found: true, UpperSeq: arriba, Deleted: 1}, b)
		assert.True(t, existeEnTx(ctx, t, pool, tabla, debajo), "por debajo de la cota no se toca")
		assert.True(t, existeEnTx(ctx, t, pool, tabla, enLaCota), "la cota es exclusiva")
		assert.False(t, existeEnTx(ctx, t, pool, tabla, arriba))
	})
}

// TestPagosChangelogRepo_E_COB_065_CotaInferior: see probarCotaInferior.
//
//nolint:paralleltest
func TestPagosChangelogRepo_E_COB_065_CotaInferior(t *testing.T) {
	requireFBEnv(t)
	requireMigration000022(t)
	probarCotaInferior(t, tablaPagos, func(p *firebird.Pool) batchDeleter { return cobranzaventfb.NewPagosChangelogRepo(p) })
}

// TestSaldosChangelogRepo_E_COB_065_CotaInferior: see probarCotaInferior.
//
//nolint:paralleltest
func TestSaldosChangelogRepo_E_COB_065_CotaInferior(t *testing.T) {
	requireFBEnv(t)
	requireMigration000022(t)
	probarCotaInferior(t, tablaSaldos, func(p *firebird.Pool) batchDeleter { return cobranzaventfb.NewSaldosChangelogRepo(p) })
}

// filasVolumen is how many old rows the volume test inserts. MEDIDO en dev
// (2026-12-14, E-COB-065): the old single DELETE over a table this size takes
// far longer than volumenTecho, the batched purge a fraction of a second.
const (
	filasVolumen = 20_000
	volumenTecho = 10 * time.Second
)

// TestPagosChangelogRepo_E_COB_064_LaPurgaNoEsCuadratica purges filasVolumen
// old rows in batches of 5,000 and requires every batch to finish well within
// volumenTecho. It is the behavioural guard of E-COB-064: putting back the
// DELETE ... WHERE SEQ_ID IN (SELECT FIRST n ...) form (NATURAL scan outside,
// subquery re-run per row) makes the first batch alone exceed the ceiling.
//
// The rows are inserted by one EXECUTE BLOCK inside the test transaction and
// rolled back with it.
//
//nolint:paralleltest
func TestPagosChangelogRepo_E_COB_064_LaPurgaNoEsCuadratica(t *testing.T) {
	requireFBEnv(t)
	requireMigration000022(t)
	if testing.Short() {
		t.Skip("prueba de volumen; no corre con -short")
	}
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		base := uniquePK(0)
		_, err := q.ExecContext(ctx, `
EXECUTE BLOCK (n INTEGER = ?, base INTEGER = ?, en TIMESTAMP = ?) AS
DECLARE i INTEGER = 0;
BEGIN
  WHILE (i < n) DO
  BEGIN
    INSERT INTO MSP_PAGOS_CHANGELOG (SEQ_ID, IMPTE_DOCTO_CC_ID, TX_ID, COMMIT_AT)
    VALUES (GEN_ID(GEN_MSP_PAGOS_CHANGELOG_SEQ, 1), :base + :i, 1, :en);
    i = i + 1;
  END -- WHILE
END`, filasVolumen, base, firebird.ToWallClock(purgaFilaViejaAt))
		require.NoError(t, err)

		requirePurgaSoloAlcanzaFilasDeLaPruebaEnTx(ctx, t, pool, tablaPagos, purgaCutoff, filasVolumen)

		repo := cobranzaventfb.NewPagosChangelogRepo(pool)
		var floor int64
		total, lotes := 0, 0
		for {
			inicio := time.Now()
			b, berr := repo.DeleteBatchOlderThan(ctx, purgaCutoff, floor, 5_000)
			dur := time.Since(inicio)
			require.NoError(t, berr)
			require.Less(t, dur, volumenTecho,
				"el lote %d tardó %s: la purga volvió a ser cuadrática (E-COB-064)", lotes+1, dur)
			if !b.Found {
				break
			}
			t.Logf("lote %d: %d filas en %s", lotes+1, b.Deleted, dur)
			total += b.Deleted
			lotes++
			floor = b.UpperSeq
		}
		assert.Equal(t, filasVolumen, total)
		assert.Equal(t, filasVolumen/5_000, lotes)
	})
}

// etapaPurga is what the hook saw of one statement of a purge batch.
type etapaPurga struct {
	stage      string
	timeout    time.Duration
	conTimeout bool
	readOnly   int // MON$READ_ONLY of the statement's transaction; -1 = not read
	args       []any
}

// grabarEtapas installs a hook on repo that records every stage. Outside a
// test transaction it reads MON$READ_ONLY of the statement's own transaction
// and refuses to let a DELETE run.
type conHookDePurga interface {
	SetPruneHookForTest(h cobranzaventfb.PruneHook)
}

func grabarEtapas(t *testing.T, repo conHookDePurga) *[]etapaPurga {
	t.Helper()
	var etapas []etapaPurga
	repo.SetPruneHookForTest(func(ctx context.Context, stage string, q firebird.Querier, args []any) error {
		d, ok := firebird.StatementTimeout(ctx)
		e := etapaPurga{stage: stage, timeout: d, conTimeout: ok, readOnly: -1, args: args}
		if stage == cobranzaventfb.PruneStageDelete && !fbtestutilEnTx(ctx) {
			etapas = append(etapas, e)
			return errPurgaFueraDeTxDePrueba
		}
		if stage == cobranzaventfb.PruneStageRange && !fbtestutilEnTx(ctx) {
			require.NoError(t, q.QueryRowContext(ctx,
				`SELECT MON$READ_ONLY FROM MON$TRANSACTIONS WHERE MON$TRANSACTION_ID = CURRENT_TRANSACTION`,
			).Scan(&e.readOnly))
		}
		etapas = append(etapas, e)
		return nil
	})
	return &etapas
}

// enTxDePruebaKey marks contexts that come from WithTestTransaction in these
// tests, so the hook can tell the test transaction from the repo's own.
type enTxDePruebaKey struct{}

func fbtestutilEnTx(ctx context.Context) bool {
	v, _ := ctx.Value(enTxDePruebaKey{}).(bool)
	return v
}

// TestChangelogPurga_E_COB_068_TechosPorEtapa: the range query runs with a
// 5 min server ceiling and the DELETE with 30 s. Mutation: dropping either
// WithStatementTimeout (or changing its value) turns this red.
//
//nolint:paralleltest
func TestChangelogPurga_E_COB_068_TechosPorEtapa(t *testing.T) {
	requireFBEnv(t)
	requireMigration000022(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	repo := cobranzaventfb.NewPagosChangelogRepo(pool)
	etapas := grabarEtapas(t, repo)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		ctx = context.WithValue(ctx, enTxDePruebaKey{}, true)
		seq := insertarEnTx(ctx, t, pool, tablaPagos, uniquePK(90), purgaFilaViejaAt)
		requirePurgaSoloAlcanzaFilasDeLaPruebaEnTx(ctx, t, pool, tablaPagos, purgaCutoff, 1)

		b, err := repo.DeleteBatchOlderThan(ctx, purgaCutoff, seq-1, 10)
		require.NoError(t, err)
		require.Equal(t, outbound.ChangelogPruneBatch{Found: true, UpperSeq: seq, Deleted: 1}, b)
	})

	require.Len(t, *etapas, 2)
	assert.Equal(t, cobranzaventfb.PruneStageRange, (*etapas)[0].stage)
	assert.True(t, (*etapas)[0].conTimeout, "la consulta del rango debe llevar techo propio")
	assert.Equal(t, 5*time.Minute, (*etapas)[0].timeout)
	assert.Equal(t, cobranzaventfb.PruneStageDelete, (*etapas)[1].stage)
	assert.True(t, (*etapas)[1].conTimeout, "el DELETE debe llevar techo propio")
	assert.Equal(t, 30*time.Second, (*etapas)[1].timeout)
}

// TestChangelogPurga_E_COB_068_ElRangoSeEligeEnTxDeSoloLectura: outside any
// test transaction the range query runs in a transaction with
// MON$READ_ONLY = 1, which MinActiveTransactionID ignores, so it never pins
// the watermark. The cutoff (1990) matches no row, so no DELETE is issued;
// the hook would abort one anyway. Mutation: ReadOnly:false turns this red.
//
//nolint:paralleltest
func TestChangelogPurga_E_COB_068_ElRangoSeEligeEnTxDeSoloLectura(t *testing.T) {
	requireFBEnv(t)
	requireMigration000022(t)
	pool := fbtestutil.NewTestFirebirdPool(t)

	for _, repo := range []interface {
		batchDeleter
		SetPruneHookForTest(cobranzaventfb.PruneHook)
	}{cobranzaventfb.NewPagosChangelogRepo(pool), cobranzaventfb.NewSaldosChangelogRepo(pool)} {
		etapas := grabarEtapas(t, repo)
		b, err := repo.DeleteBatchOlderThan(context.Background(), time.Date(1990, 1, 1, 0, 0, 0, 0, time.UTC), 0, 10)
		require.NoError(t, err)
		assert.False(t, b.Found)
		require.Len(t, *etapas, 1, "sin candidatos no hay DELETE")
		assert.Equal(t, cobranzaventfb.PruneStageRange, (*etapas)[0].stage)
		assert.Equal(t, 1, (*etapas)[0].readOnly, "la transacción del rango debe ser de sólo lectura")
	}
}

// readOnlyActual reads MON$READ_ONLY of the transaction q's next statement
// runs in.
func readOnlyActual(ctx context.Context, t *testing.T, q firebird.Querier) int {
	t.Helper()
	var ro int
	require.NoError(t, q.QueryRowContext(ctx,
		`SELECT MON$READ_ONLY FROM MON$TRANSACTIONS WHERE MON$TRANSACTION_ID = CURRENT_TRANSACTION`).Scan(&ro))
	return ro
}

// TestChangelogPurga_E_COB_068_LaConexionVuelveDeLecturaEscritura: after
// withReadOnlyTx the connection's next autocommit statement runs read-write.
//
// Control positivo (same test, same connection kind): a bare read-only
// BeginTx + Commit leaves the next autocommit statement read-only — the
// driver trap that made plain pool.ExecContext inserts fail with "attempted
// update during read-only transaction" in dev. Mutation: dropping the
// restore in withReadOnlyTx turns this red.
//
//nolint:paralleltest
func TestChangelogPurga_E_COB_068_LaConexionVuelveDeLecturaEscritura(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	ctx := context.Background()

	t.Run("control: sin restaurar queda de sólo lectura", func(t *testing.T) {
		conn, err := pool.Conn(ctx)
		require.NoError(t, err)
		// The connection is left read-only on purpose; discard it.
		defer func() { _ = conn.Raw(func(any) error { return driver.ErrBadConn }); _ = conn.Close() }()

		tx, err := conn.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted, ReadOnly: true})
		require.NoError(t, err)
		require.Equal(t, 1, readOnlyActual(ctx, t, tx))
		require.NoError(t, tx.Commit())

		assert.Equal(t, 1, readOnlyActual(ctx, t, conn),
			"el driver reutiliza la última transacción para el autocommit")
	})

	t.Run("withReadOnlyTx deja la conexión de lectura-escritura", func(t *testing.T) {
		conn, err := pool.Conn(ctx)
		require.NoError(t, err)
		defer func() { _ = conn.Close() }()

		var dentro int
		require.NoError(t, cobranzaventfb.WithReadOnlyTxForTest(ctx, conn, func(ctx context.Context, q firebird.Querier) error {
			dentro = readOnlyActual(ctx, t, q)
			return nil
		}))
		assert.Equal(t, 1, dentro, "la consulta corre en una transacción de sólo lectura")
		assert.Equal(t, 0, readOnlyActual(ctx, t, conn), "el autocommit siguiente es de lectura-escritura")

		// Same after fn fails.
		boom := errors.New("boom")
		require.ErrorIs(t, cobranzaventfb.WithReadOnlyTxForTest(ctx, conn,
			func(context.Context, firebird.Querier) error { return boom }), boom)
		assert.Equal(t, 0, readOnlyActual(ctx, t, conn), "también cuando la consulta falla")
	})
}

// TestChangelogPurga_E_COB_068_PanicoEnLaConsultaDescartaLaConexion: a panic
// inside the read-only transaction is re-raised, and the connection is
// discarded instead of going back to the pool read-only. Mutation: dropping
// the recover in withReadOnlyTx leaves the connection open (and read-only).
//
//nolint:paralleltest
func TestChangelogPurga_E_COB_068_PanicoEnLaConsultaDescartaLaConexion(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	ctx := context.Background()

	conn, err := pool.Conn(ctx)
	require.NoError(t, err)
	defer func() { _ = conn.Close() }()

	assert.PanicsWithValue(t, "boom", func() {
		_ = cobranzaventfb.WithReadOnlyTxForTest(ctx, conn, func(context.Context, firebird.Querier) error {
			panic("boom")
		})
	}, "el pánico debe seguir su curso")

	var ro int
	err = conn.QueryRowContext(ctx,
		`SELECT MON$READ_ONLY FROM MON$TRANSACTIONS WHERE MON$TRANSACTION_ID = CURRENT_TRANSACTION`).Scan(&ro)
	require.ErrorIs(t, err, sql.ErrConnDone,
		"tras el pánico la conexión debe quedar descartada (MON$READ_ONLY leído=%d)", ro)
}

// repoSoloEnTxDePrueba installs on repo a hook that aborts every purge stage
// whose ctx does not carry the test transaction, so nothing the purge does in
// these tests — mutants included — can ever be committed.
func repoSoloEnTxDePrueba(t *testing.T, repo conHookDePurga) {
	t.Helper()
	repo.SetPruneHookForTest(func(ctx context.Context, stage string, _ firebird.Querier, _ []any) error {
		if !firebird.HasTx(ctx) || !fbtestutilEnTx(ctx) {
			t.Errorf("la etapa %q de la purga corrió fuera de la transacción de prueba", stage)
			return errPurgaFueraDeTxDePrueba
		}
		return nil
	})
}

// probarNuevaEntreViejas: rows inserted old, NEW, old get consecutive SEQ_IDs,
// so the batch range [first old, second old] contains the new row. Only the
// DELETE's COMMIT_AT < ? keeps it. Mutation: "(COMMIT_AT < ? OR 1=1)" in the
// DELETE turns this red. Runs only inside the test transaction.
func probarNuevaEntreViejas(t *testing.T, tabla changelogTabla, repo interface {
	batchDeleter
	conHookDePurga
},
) {
	t.Helper()
	pool := fbtestutil.NewTestFirebirdPool(t)
	repoSoloEnTxDePrueba(t, repo)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		ctx = context.WithValue(ctx, enTxDePruebaKey{}, true)
		vieja1 := insertarEnTx(ctx, t, pool, tabla, uniquePK(100), purgaFilaViejaAt)
		nueva := insertarEnTx(ctx, t, pool, tabla, uniquePK(101), purgaFilaNuevaAt)
		vieja2 := insertarEnTx(ctx, t, pool, tabla, uniquePK(102), purgaFilaViejaAt)
		require.Less(t, vieja1, nueva)
		require.Less(t, nueva, vieja2)
		requirePurgaSoloAlcanzaFilasDeLaPruebaEnTx(ctx, t, pool, tabla, purgaCutoff, 2)

		b, err := repo.DeleteBatchOlderThan(ctx, purgaCutoff, vieja1-1, 10)
		require.NoError(t, err)
		assert.Equal(t, outbound.ChangelogPruneBatch{Found: true, UpperSeq: vieja2, Deleted: 2}, b)
		assert.True(t, existeEnTx(ctx, t, pool, tabla, nueva), "la fila nueva entre dos viejas sobrevive")
		assert.False(t, existeEnTx(ctx, t, pool, tabla, vieja1))
		assert.False(t, existeEnTx(ctx, t, pool, tabla, vieja2))
	})
}

// TestPagosChangelogRepo_E_COB_068_NuevaEntreViejasSobrevive: see probarNuevaEntreViejas.
//
//nolint:paralleltest
func TestPagosChangelogRepo_E_COB_068_NuevaEntreViejasSobrevive(t *testing.T) {
	requireFBEnv(t)
	requireMigration000022(t)
	probarNuevaEntreViejas(t, tablaPagos, cobranzaventfb.NewPagosChangelogRepo(fbtestutil.NewTestFirebirdPool(t)))
}

// TestSaldosChangelogRepo_E_COB_068_NuevaEntreViejasSobrevive: see probarNuevaEntreViejas.
//
//nolint:paralleltest
func TestSaldosChangelogRepo_E_COB_068_NuevaEntreViejasSobrevive(t *testing.T) {
	requireFBEnv(t)
	requireMigration000022(t)
	probarNuevaEntreViejas(t, tablaSaldos, cobranzaventfb.NewSaldosChangelogRepo(fbtestutil.NewTestFirebirdPool(t)))
}
