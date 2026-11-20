// La estampa de UPDATED_AT de las tareas (E-VIS-095): el reloj se lee DENTRO
// de la transacción, después de la lectura trivial (spec §5.4.4-2); tras un
// COMMIT tardío la fila se reestampa (regla 3, E-VIS-056); y la reestampa
// nunca mueve UPDATED_AT hacia atrás. Tres mutantes que sobrevivieron a la
// revisión de la Tarea 4 y que estas pruebas matan.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
)

// TestE2E_TareasEstampa_DentroDeLaTransaccion_EVIS095: cuando el repositorio
// lee el reloj para estampar una tarea, su transacción de escritura ya existe
// en el servidor Y ya ejecutó la lectura trivial (spec §5.4.4-2). El reloj
// espía mira MON$TRANSACTIONS y MON$RECORD_STATS en ese instante: la
// transacción nueva tiene que tener al menos una lectura de registro (la de
// RDB$DATABASE). Medido: el driver abre la transacción en el servidor ya en
// el BEGIN, así que mirar solo si existe NO distingue leer el reloj antes o
// después de la lectura trivial; las lecturas sí. La escritura falla en el
// servidor DESPUÉS del reloj (REEMPLAZA_A inexistente: la FK), así que se
// revierte y no confirma nada: corre también contra dev.
//
//nolint:paralleltest // serial: observa MON$TRANSACTIONS.
func TestE2E_TareasEstampa_DentroDeLaTransaccion_EVIS095(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	ctx := context.Background()
	requireTablaTareas(ctx, t, pool.DB)
	tarea := tareaPrueba{zona: 970095, fecha: "2026-10-20", reemplazaA: ptr(uuid.New())}.tarea(t)

	espia := &relojEspiaLecturas{t: t, pool: pool, antes: transaccionesRW(ctx, t, pool)}
	repo := visitasfb.New(pool, espia)
	err := repo.Insertar(ctx, tarea)
	require.ErrorIs(t, err, domain.ErrTareaReemplazaInexistente, "falla en el servidor, después del reloj")

	require.Equal(t, 1, espia.llamadas, "el reloj se leyó una vez")
	require.NotEmpty(t, espia.lecturas, "control: al leer el reloj la transacción de escritura ya existe")
	maximo := int64(0)
	for _, n := range espia.lecturas {
		maximo = max(maximo, n)
	}
	t.Logf("MEDICION E-VIS-095: lecturas de registro de las transacciones nuevas al leer el reloj = %v", espia.lecturas)
	assert.Positive(t, maximo,
		"E-VIS-095: al leer el reloj la transacción todavía no hizo la lectura trivial")
	_, err = repo.Buscar(ctx, tarea.ID())
	require.ErrorIs(t, err, domain.ErrTareaNoEncontrada, "revertida: no quedó fila")
}

// relojEspiaLecturas es relojEspia que además cuenta, por transacción nueva,
// sus lecturas de registro (secuenciales + por índice) en MON$RECORD_STATS.
type relojEspiaLecturas struct {
	t        *testing.T
	pool     *firebird.Pool
	antes    map[int64]time.Time
	llamadas int
	lecturas map[int64]int64
}

func (r *relojEspiaLecturas) Now() time.Time {
	r.llamadas++
	r.lecturas = map[int64]int64{}
	require.NoError(r.t, firebird.RunInReadTx(context.Background(), r.pool.DB, func(ctx context.Context) error {
		rows, err := firebird.GetQuerier(ctx, r.pool.DB).QueryContext(ctx, `
SELECT t.MON$TRANSACTION_ID, COALESCE(s.MON$RECORD_SEQ_READS, 0) + COALESCE(s.MON$RECORD_IDX_READS, 0)
FROM MON$TRANSACTIONS t LEFT JOIN MON$RECORD_STATS s ON s.MON$STAT_ID = t.MON$STAT_ID
WHERE t.MON$STATE IN (0, 1) AND t.MON$READ_ONLY = 0 AND t.MON$TRANSACTION_ID <> CURRENT_TRANSACTION`)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id, n int64
			if err := rows.Scan(&id, &n); err != nil {
				return err
			}
			if _, ya := r.antes[id]; !ya {
				r.lecturas[id] = n
			}
		}
		return rows.Err()
	}))
	return time.Now().UTC()
}

// relojGuion devuelve antes en las primeras n lecturas y despues en las
// siguientes. Con n = 2, la estampa (1) y la autocomprobación antes del
// COMMIT (2) ven una estampa fresca, y la comprobación DESPUÉS del COMMIT (3)
// la ve vieja: un COMMIT que tardó N, sin depender de la máquina.
type relojGuion struct {
	mu             sync.Mutex
	n, llamadas    int
	antes, despues time.Time
}

func (r *relojGuion) Now() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.llamadas++
	if r.llamadas <= r.n {
		return r.antes
	}
	return r.despues
}

// TestE2E_TareasReestampa_TrasCommitTardio_EVIS095: la tarea se confirma con
// t0 y, como el COMMIT volvió con la estampa ya N vieja, UPDATED_AT se mueve
// a t0 + N en una transacción nueva (regla 3); CREATED_AT no se mueve. El
// control (la misma secuencia con la regla 3 apagada) deja t0: la prueba
// distingue. CONFIRMA FILAS: solo en la desechable.
func TestE2E_TareasReestampa_TrasCommitTardio_EVIS095(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioTareas(t)
	t0 := time.Now().UTC().Truncate(time.Millisecond)
	for _, c := range []struct {
		nombre   string
		opts     []visitasfb.Opcion
		esperado time.Time
	}{
		{"con la regla 3", nil, t0.Add(nIntegracion)},
		{"control: regla 3 apagada", []visitasfb.Opcion{visitasfb.WithSinReestampaParaPruebas()}, t0},
	} {
		reloj := &relojGuion{n: 2, antes: t0, despues: t0.Add(nIntegracion)}
		opts := append([]visitasfb.Opcion{visitasfb.WithRetrasoBajada(nIntegracion)}, c.opts...)
		repo := visitasfb.New(e.directo, reloj, opts...)
		x := tareaPrueba{zona: e.zona, fecha: "2026-10-20"}.tarea(t)
		require.NoError(t, repo.Insertar(context.Background(), x), c.nombre)
		got, err := repo.Buscar(context.Background(), x.ID())
		require.NoError(t, err)
		assert.True(t, got.CreatedAt().Equal(t0), "%s: CREATED_AT no se mueve: %v", c.nombre, got.CreatedAt())
		assert.True(t, got.UpdatedAt().Equal(c.esperado), "%s: UPDATED_AT %v, quiero %v (E-VIS-095)", c.nombre, got.UpdatedAt(), c.esperado)
	}
}

// TestE2E_TareasReestampa_NuncaRetrocede_EVIS095: la reestampa solo mueve
// UPDATED_AT hacia adelante. Una tarea estampada en t0 + 2N (otra escritura
// confirmó después) conserva su estampa cuando la reestampa llega con
// t0 + N; la de control, estampada en t0, sí pasa a t0 + N. Corre en una
// transacción de solo-reversión.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_TareasReestampa_NuncaRetrocede_EVIS095(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		requireTablaTareas(ctx, t, firebird.GetQuerier(ctx, pool.DB))
		t0 := time.Date(2026, 10, 20, 15, 0, 0, 0, time.UTC)
		reciente := tareaPrueba{zona: 970096, fecha: "2026-10-20"}.tarea(t)
		vieja := tareaPrueba{zona: 970096, fecha: "2026-10-20"}.tarea(t)
		require.NoError(t, repoTareas(pool, &relojTareas{t: t0.Add(2 * nIntegracion)}).Insertar(ctx, reciente))
		require.NoError(t, repoTareas(pool, &relojTareas{t: t0}).Insertar(ctx, vieja))

		tarde := repoTareas(pool, &relojTareas{t: t0.Add(nIntegracion)})
		require.NoError(t, visitasfb.ReestamparTareasParaPruebas(ctx, tarde, []string{reciente.ID().String(), vieja.ID().String()}))

		got, err := tarde.Buscar(ctx, reciente.ID())
		require.NoError(t, err)
		assert.True(t, got.UpdatedAt().Equal(t0.Add(2*nIntegracion)),
			"E-VIS-095: la reestampa no retrocede una estampa posterior: %v", got.UpdatedAt())
		got, err = tarde.Buscar(ctx, vieja.ID())
		require.NoError(t, err)
		assert.True(t, got.UpdatedAt().Equal(t0.Add(nIntegracion)), "control: la vieja sí se reestampa: %v", got.UpdatedAt())
	})
}
