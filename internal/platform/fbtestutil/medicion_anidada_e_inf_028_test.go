//go:build medicion_desechable

package fbtestutil_test

// MEDICIÓN DESECHABLE (E-INF-028; sólo con -tags medicion_desechable): ¿un firebird.TxManager.RunInTx anidado
// dentro de fbtestutil.WithTestTransaction puede dejar filas CONFIRMADAS?
// Corre SOLO contra el Firebird 5 desechable msp-captura-anidada-desechable
// (127.0.0.1:3092). Exige ZZ_TOKEN (centinela) y FB_PORT != 3050.

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	_ "github.com/nakagami/firebirdsql"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

func guardiaDestino(t *testing.T) {
	t.Helper()
	if os.Getenv("FB_PORT") == "" || os.Getenv("FB_PORT") == "3050" {
		t.Fatalf("FB_PORT=%q: prohibido (dev es 3050)", os.Getenv("FB_PORT"))
	}
	tok := os.Getenv("ZZ_TOKEN")
	require.NotEmpty(t, tok)
	db := conexionAparte(t)
	var got string
	require.NoError(t, db.QueryRowContext(context.Background(), "SELECT TOKEN FROM MSP_ZZ_CENTINELA").Scan(&got))
	if got != tok {
		t.Fatalf("centinela %q != ZZ_TOKEN %q: no es la base desechable", got, tok)
	}
	t.Logf("destino verificado: FB_PORT=%s centinela=%s", os.Getenv("FB_PORT"), got)
}

// conexionAparte abre un *sql.DB NUEVO (otro sql.Open, driver crudo) para contar.
func conexionAparte(t *testing.T) *sql.DB {
	t.Helper()
	cfg := fbtestutil.TestFirebirdConfig(t)
	db, err := sql.Open("firebirdsql", cfg.DSN())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// contarConfirmadas cuenta desde una conexión nueva, en tx propia confirmada.
func contarConfirmadas(t *testing.T, caso string) int {
	t.Helper()
	db := conexionAparte(t)
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	require.NoError(t, err)
	var n int
	require.NoError(t, tx.QueryRowContext(context.Background(),
		"SELECT COUNT(*) FROM MSP_ZZ_ANIDADA WHERE CASO = ?", caso).Scan(&n))
	require.NoError(t, tx.Commit())
	return n
}

func insertar(ctx context.Context, q firebird.Querier, caso string) error {
	_, err := q.ExecContext(ctx, "INSERT INTO MSP_ZZ_ANIDADA (ID, CASO) VALUES (?, ?)", uuid.NewString(), caso)
	return err
}

func contarEnTx(ctx context.Context, t *testing.T, pool *firebird.Pool, caso string) int {
	t.Helper()
	var n int
	require.NoError(t, firebird.GetQuerier(ctx, pool.DB).QueryRowContext(ctx,
		"SELECT COUNT(*) FROM MSP_ZZ_ANIDADA WHERE CASO = ?", caso).Scan(&n))
	return n
}

var errAnidado = errors.New("anidado_falla")

func TestMedicionAnidada(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	guardiaDestino(t)
	txm := firebird.NewTxManager(pool.DB) // mismo tipo que cobranza/ventas service.runInTx
	run := func(name string, f func(t *testing.T, caso string) int) {
		t.Run(name, func(t *testing.T) {
			caso := name + "-" + uuid.NewString()[:8]
			want := f(t, caso)
			got := contarConfirmadas(t, caso)
			t.Logf("RESULTADO caso=%s confirmadas_desde_otra_conexion=%d (esperado_control=%d)", name, got, want)
			if want >= 0 {
				require.Equal(t, want, got)
			}
		})
	}

	// Control positivo: commit explícito por conexión aparte DEBE verse (1).
	run("control_commit_aparte", func(t *testing.T, caso string) int {
		db := conexionAparte(t)
		tx, err := db.BeginTx(context.Background(), nil)
		require.NoError(t, err)
		require.NoError(t, insertar(context.Background(), tx, caso))
		require.NoError(t, tx.Commit())
		return 1
	})

	// Control: sin anidación DEBE dar 0.
	run("control_sin_anidacion", func(t *testing.T, caso string) int {
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			require.NoError(t, insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso))
			require.Equal(t, 1, contarEnTx(ctx, t, pool, caso))
		})
		return -1 // medido, sin expectativa impuesta
	})

	run("anidado_ok", func(t *testing.T, caso string) int {
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			err := txm.RunInTx(ctx, func(ctx context.Context) error {
				return insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso)
			})
			require.NoError(t, err)
			t.Logf("dentro tras anidado_ok: filas visibles en tx externa=%d", contarEnTx(ctx, t, pool, caso))
		})
		return -1
	})

	run("anidado_error", func(t *testing.T, caso string) int {
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			err := txm.RunInTx(ctx, func(ctx context.Context) error {
				require.NoError(t, insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso))
				return errAnidado
			})
			require.ErrorIs(t, err, errAnidado)
			t.Logf("dentro tras anidado_error: filas visibles en tx externa=%d (en producción serían 0 tras rollback)", contarEnTx(ctx, t, pool, caso))
		})
		return -1
	})

	run("anidado_panic_recuperado", func(t *testing.T, caso string) int {
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			func() {
				defer func() { t.Logf("panic recuperado: %v", recover()) }()
				_ = txm.RunInTx(ctx, func(ctx context.Context) error {
					require.NoError(t, insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso))
					panic("anidado_panic")
				})
			}()
			t.Logf("dentro tras panic: filas visibles en tx externa=%d", contarEnTx(ctx, t, pool, caso))
		})
		return -1
	})

	run("anidado_ctx_cancelado_durante", func(t *testing.T, caso string) int {
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			cctx, cancel := context.WithCancel(ctx)
			err := txm.RunInTx(cctx, func(ctx context.Context) error {
				ierr := insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso)
				cancel()
				ierr2 := insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso)
				t.Logf("insert antes de cancel err=%v; insert tras cancel err=%v", ierr, ierr2)
				return ctx.Err()
			})
			t.Logf("RunInTx devolvió err=%v", err)
			t.Logf("dentro tras ctx cancelado: filas visibles en tx externa=%d", contarEnTx(ctx, t, pool, caso))
		})
		return -1
	})

	run("anidado_ctx_cancelado_antes", func(t *testing.T, caso string) int {
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			cctx, cancel := context.WithCancel(ctx)
			cancel()
			err := txm.RunInTx(cctx, func(ctx context.Context) error {
				return insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso)
			})
			t.Logf("RunInTx con ctx ya cancelado devolvió err=%v", err)
		})
		return -1
	})

	run("anidado_doble_y_variantes", func(t *testing.T, caso string) int {
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			require.NoError(t, txm.RunInTx(ctx, func(ctx context.Context) error {
				return txm.RunInTx(ctx, func(ctx context.Context) error {
					return insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso)
				})
			}))
			require.NoError(t, txm.RunInTxNoWait(ctx, func(ctx context.Context) error {
				return insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso)
			}))
			require.NoError(t, firebird.RunInReadTx(ctx, pool.DB, func(ctx context.Context) error {
				return insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso)
			}))
			require.NoError(t, firebird.RunInSnapshotTx(ctx, pool.DB, func(ctx context.Context) error {
				return insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso)
			}))
			t.Logf("dentro tras variantes: filas visibles en tx externa=%d", contarEnTx(ctx, t, pool, caso))
		})
		return -1
	})

	run("id_tx_externa_vs_anidada", func(t *testing.T, caso string) int {
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			var ext, ani int64
			require.NoError(t, firebird.GetQuerier(ctx, pool.DB).QueryRowContext(ctx,
				"SELECT CURRENT_TRANSACTION FROM RDB$DATABASE").Scan(&ext))
			require.NoError(t, txm.RunInTx(ctx, func(ctx context.Context) error {
				return firebird.GetQuerier(ctx, pool.DB).QueryRowContext(ctx,
					"SELECT CURRENT_TRANSACTION FROM RDB$DATABASE").Scan(&ani)
			}))
			var esc int64
			require.NoError(t, txm.RunInTx(context.Background(), func(ctx context.Context) error {
				return firebird.GetQuerier(ctx, pool.DB).QueryRowContext(ctx,
					"SELECT CURRENT_TRANSACTION FROM RDB$DATABASE").Scan(&esc)
			}))
			t.Logf("CURRENT_TRANSACTION externa=%d anidada=%d escape_ctx_sin_tx=%d", ext, ani, esc)
			require.Equal(t, ext, ani)
			require.NotEqual(t, ext, esc)
		})
		return 0
	})

	// Fuga conocida por diseño (no es anidación): un contexto que PIERDE la tx
	// (context.Background()) hace que RunInTx abra tx nueva y confirme.
	// Se mide para saber si el conteo distingue el camino que sí confirma.
	run("escape_ctx_sin_tx", func(t *testing.T, caso string) int {
		fbtestutil.WithTestTransaction(t, pool, func(_ context.Context) {
			require.NoError(t, txm.RunInTx(context.Background(), func(ctx context.Context) error {
				return insertar(ctx, firebird.GetQuerier(ctx, pool.DB), caso)
			}))
		})
		return -1
	})

	// Escape 2: escribir por pool.DB sin GetQuerier dentro de WithTestTransaction.
	run("escape_pool_directo", func(t *testing.T, caso string) int {
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			require.NoError(t, insertar(ctx, pool.DB, caso))
		})
		return -1
	})
}
