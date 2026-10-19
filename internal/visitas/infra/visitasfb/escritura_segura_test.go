package visitasfb

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// Pruebas sin base de la regla de escritura de la marca segura (E-VIS-056):
// autocomprobación antes del COMMIT, reestampa después, tope de intentos,
// 503, y el tiempo máximo de bloqueo N/4 como statement timeout.

const nPrueba = 30 * time.Second

// relojManual es un outbound.Clock que solo avanza cuando la prueba lo pide.
type relojManual struct {
	mu sync.Mutex
	t  time.Time
}

func nuevoReloj() *relojManual {
	return &relojManual{t: time.Date(2026, 10, 18, 17, 0, 0, 0, time.UTC)}
}

func (r *relojManual) Now() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.t
}

func (r *relojManual) avanzar(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.t = r.t.Add(d)
}

// txFalsa hace de firebird.RunInTx: corre fn, revierte con su error o
// "confirma" tardando tardaCommit, y puede devolver un error de COMMIT.
type txFalsa struct {
	reloj       *relojManual
	tardaCommit func(intento int) time.Duration
	errCommit   error

	intentos, commits, rollbacks int
	timeouts                     []time.Duration
}

func (f *txFalsa) correr(ctx context.Context, fn func(ctx context.Context) error) error {
	f.intentos++
	d, _ := firebird.StatementTimeout(ctx)
	f.timeouts = append(f.timeouts, d)
	if err := fn(ctx); err != nil {
		f.rollbacks++
		return err
	}
	if f.tardaCommit != nil {
		f.reloj.avanzar(f.tardaCommit(f.intentos))
	}
	if f.errCommit != nil {
		return f.errCommit
	}
	f.commits++
	return nil
}

type escenarioGuardia struct {
	repo       *Repo
	reloj      *relojManual
	tx         *txFalsa
	reestampas [][]string
	log        *bytes.Buffer
}

func nuevoEscenarioGuardia(t *testing.T) *escenarioGuardia {
	t.Helper()
	reloj := nuevoReloj()
	var log bytes.Buffer
	e := &escenarioGuardia{reloj: reloj, tx: &txFalsa{reloj: reloj}, log: &log}
	e.repo = New(nil, reloj, WithRetrasoBajada(nPrueba), WithLogger(slog.New(slog.NewTextHandler(&log, nil))))
	e.repo.correrTx = e.tx.correr
	// El reintento de una reestampa fallida corre sin dormir en las pruebas.
	e.repo.esperarFn = func(context.Context, time.Duration) error { return nil }
	e.repo.reestamparFn = func(_ context.Context, ids []string) error {
		e.reestampas = append(e.reestampas, ids)
		return nil
	}
	return e
}

// escribir simula lo que hace enTxConEstampa dentro de la transacción: lee
// el reloj justo antes de escribir y anota la estampa.
func (e *escenarioGuardia) escribir(ctx context.Context, id string) time.Time {
	t1 := e.reloj.Now()
	anotarEstampa(ctx, t1, []string{id})
	return t1
}

func TestEVIS056_EstampaFrescaConfirmaSinReestampa(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	err := e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
		e.escribir(ctx, "v1")
		e.reloj.avanzar(nPrueba/2 - time.Nanosecond) // justo debajo del umbral
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, e.tx.commits)
	assert.Empty(t, e.reestampas)
}

// Regla 2: al FINAL de la transacción exterior (después de adjuntar fotos),
// una estampa de N/2 o más se revierte y se reintenta con estampa nueva.
func TestEVIS056_AutocomprobacionAntesDelCommitRevierteYReintenta(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	var estampas []time.Time
	err := e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
		estampas = append(estampas, e.escribir(ctx, "v1"))
		if len(estampas) == 1 {
			e.reloj.avanzar(nPrueba / 2) // las fotos tardaron N/2: exacto en el umbral
		}
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 2, e.tx.intentos, "un reintento")
	assert.Equal(t, 1, e.tx.rollbacks, "el primer intento se revirtió")
	assert.Equal(t, 1, e.tx.commits)
	require.Len(t, estampas, 2)
	assert.True(t, estampas[1].After(estampas[0]), "el reintento estampa de nuevo")
	assert.Contains(t, e.log.String(), "visitas.escritura.reintento")
	assert.Contains(t, e.log.String(), "motivo=estampa_vieja")
}

// La comprobación usa la estampa MÁS VIEJA de la transacción.
func TestEVIS056_AutocomprobacionUsaLaEstampaMasVieja(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	n := 0
	err := e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
		n++
		e.escribir(ctx, "v1")
		if n == 1 {
			e.reloj.avanzar(nPrueba / 2)
		}
		e.escribir(ctx, "v2") // fresca; no tapa a la vieja
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 2, e.tx.intentos)
}

// Regla 3: un COMMIT que regresa cuando la estampa ya tiene N/2 se reestampa
// en una transacción nueva.
func TestEVIS056_AutocomprobacionDespuesDelCommitReestampa(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	e.tx.tardaCommit = func(int) time.Duration { return nPrueba / 2 }
	err := e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
		e.escribir(ctx, "v1")
		e.escribir(ctx, "v2")
		return nil
	})
	require.NoError(t, err)
	assert.Equal(t, 1, e.tx.commits, "el COMMIT tardío no se reintenta")
	assert.Equal(t, [][]string{{"v1", "v2"}}, e.reestampas)
	assert.Contains(t, e.log.String(), "visitas.escritura.reestampada")
}

func TestEVIS056_CommitRapidoNoReestampa(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	e.tx.tardaCommit = func(int) time.Duration { return nPrueba/2 - time.Nanosecond }
	require.NoError(t, e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
		e.escribir(ctx, "v1")
		return nil
	}))
	assert.Empty(t, e.reestampas)
}

// Sin estampa (solo fotos de una visita que ya existía) no hay nada que
// comprobar ni reestampar.
func TestEVIS056_SinEstampaNoComprueba(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	e.tx.tardaCommit = func(int) time.Duration { return nPrueba }
	require.NoError(t, e.repo.RunInTx(context.Background(), func(context.Context) error {
		e.reloj.avanzar(nPrueba)
		return nil
	}))
	assert.Equal(t, 1, e.tx.intentos)
	assert.Empty(t, e.reestampas)
}

func TestEVIS056_ReestampaFallidaSeAvisaYLaEscrituraNoFalla(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	e.tx.tardaCommit = func(int) time.Duration { return nPrueba }
	e.repo.reestamparFn = func(context.Context, []string) error { return errors.New("la base se cayó") }
	require.NoError(t, e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
		e.escribir(ctx, "v1")
		return nil
	}), "la visita está confirmada: no se responde error")
	// Los reintentos de fondo (E-VIS-070) también escriben en el log: se
	// esperan antes de leerlo (con -race, leer antes era una carrera).
	e.repo.segundoPlano.Wait()
	assert.Contains(t, e.log.String(), "visitas.escritura.reestampa_fallida")
}

// Tope: tres intentos, luego ErrVisitaEscrituraReintentosAgotados (503).
func TestEVIS056_TopeDeTresIntentosResponde503(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	err := e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
		e.escribir(ctx, "v1")
		e.reloj.avanzar(nPrueba) // siempre vieja
		return nil
	})
	require.ErrorIs(t, err, domain.ErrVisitaEscrituraReintentosAgotados)
	assert.Equal(t, IntentosEscrituraMax, e.tx.intentos)
	assert.Equal(t, 3, e.tx.intentos, "el tope es 3")
	assert.Equal(t, 0, e.tx.commits, "ningún intento se confirmó")
	ae, ok := apperror.As(err)
	require.True(t, ok)
	assert.Equal(t, "visita_escritura_reintentos_agotados", ae.Code)
	assert.Equal(t, http.StatusServiceUnavailable, ae.Kind.HTTPStatus())
	assert.Contains(t, e.log.String(), "visitas.escritura.reintentos_agotados")
}

// Tiempo máximo de bloqueo: cada intento corre con statement timeout N/4, y
// un bloqueo cortado o un conflicto se reintentan con estampa nueva.
func TestEVIS056_BloqueoAcotadoANCuartosYReintentado(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		nombre string
		err    error
		motivo string
	}{
		{"statement timeout", apperror.NewServiceUnavailable("firebird_timeout", "la base de datos no respondió a tiempo"), "bloqueo_tiempo_agotado"},
		{"lock conflict", apperror.NewConflict("firebird_lock_conflict", "operación bloqueada, intente de nuevo"), "bloqueo"},
	} {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			e := nuevoEscenarioGuardia(t)
			n := 0
			err := e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
				n++
				e.escribir(ctx, "v1")
				if n == 1 {
					return tc.err
				}
				return nil
			})
			require.NoError(t, err)
			assert.Equal(t, 2, e.tx.intentos)
			assert.Equal(t, []time.Duration{nPrueba / 4, nPrueba / 4}, e.tx.timeouts, "N/4 en cada intento")
			assert.Contains(t, e.log.String(), "motivo="+tc.motivo)
		})
	}
}

func TestEVIS056_OtroErrorNoSeReintenta(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	err := e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
		e.escribir(ctx, "v1")
		return domain.ErrVisitaYaExiste
	})
	require.ErrorIs(t, err, domain.ErrVisitaYaExiste)
	assert.Equal(t, 1, e.tx.intentos)
}

// Un error de COMMIT es commit incierto (E-VIS-030): no se reintenta, no se
// reestampa y no se convierte en 503. Lo cubre el inventario de T10/T18.
func TestEVIS056_ErrorDeCommitNoSeReintentaNiReestampa(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	errCommit := errors.New("firebird: commit: EOF")
	e.tx.errCommit = errCommit
	e.tx.tardaCommit = func(int) time.Duration { return nPrueba }
	err := e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
		e.escribir(ctx, "v1")
		return nil
	})
	require.ErrorIs(t, err, errCommit)
	require.NotErrorIs(t, err, domain.ErrVisitaEscrituraReintentosAgotados)
	assert.Equal(t, 1, e.tx.intentos)
	assert.Empty(t, e.reestampas)
}

// Dentro de una transacción ajena el closure corre tal cual: el dueño de
// esa transacción es quien comprueba.
func TestEVIS056_DentroDeOtraTransaccionNoAbreNiComprueba(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	ctx := firebird.InjectTx(context.Background(), &sql.Tx{})
	corrio := false
	require.NoError(t, e.repo.RunInTx(ctx, func(context.Context) error {
		corrio = true
		e.reloj.avanzar(nPrueba)
		return nil
	}))
	assert.True(t, corrio)
	assert.Equal(t, 0, e.tx.intentos)
}

func TestEVIS056_RetrasoConfigurable(t *testing.T) {
	t.Parallel()
	assert.Equal(t, RetrasoBajadaPorOmision, New(nil, nuevoReloj()).retraso)
	assert.Equal(t, 30*time.Second, RetrasoBajadaPorOmision)
	assert.Equal(t, 45*time.Second, New(nil, nuevoReloj(), WithRetrasoBajada(45*time.Second)).retraso)
	assert.Equal(t, RetrasoBajadaPorOmision, New(nil, nuevoReloj(), WithRetrasoBajada(0)).retraso)
	assert.Equal(t, 15*time.Second, umbralAutocomprobacion(RetrasoBajadaPorOmision))
	assert.Equal(t, 7500*time.Millisecond, tiempoMaximoDeBloqueo(RetrasoBajadaPorOmision))
}

// Si el contexto se cancela cuando la estampa ya está vieja, el intento se
// revirtió con certeza (lo revirtió el dueño de la transacción): sale como
// ErrVisitaEscrituraReintentosAgotados (503, rollback cierto), nunca la señal
// interna errEstampaVieja, que el servicio confundiría con un commit incierto
// (500 y blobs conservados). Hallazgo de la compuerta después de T9.
func TestEVIS056_CancelacionConEstampaViejaEsRollbackCiertoNoIncierto(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioGuardia(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	err := e.repo.RunInTx(ctx, func(ctx context.Context) error {
		e.escribir(ctx, "v1")
		e.reloj.avanzar(nPrueba)
		cancel()
		return nil
	})
	require.NotErrorIs(t, err, errEstampaVieja, "la señal interna no sale de RunInTx")
	require.ErrorIs(t, err, domain.ErrVisitaEscrituraReintentosAgotados)
	require.ErrorIs(t, err, context.Canceled, "conserva la causa")
	assert.Equal(t, 1, e.tx.intentos, "cancelado: no se reintenta")
	assert.Equal(t, 0, e.tx.commits)
}

// ─── Reestampa fallida: reintento en segundo plano (revisión de T12, E-VIS-070) ──

// esperasFalsas registra cada espera del reintento sin dormir.
type esperasFalsas struct {
	mu sync.Mutex
	d  []time.Duration
}

func (f *esperasFalsas) esperar(_ context.Context, d time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.d = append(f.d, d)
	return nil
}

func (f *esperasFalsas) leer() []time.Duration {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]time.Duration(nil), f.d...)
}

// escenarioReestampa: COMMIT que regresa con la estampa vieja y una
// reestampa que falla las primeras `fallas` veces.
func escenarioReestampa(t *testing.T, fallas int) (*escenarioGuardia, *esperasFalsas, *int) {
	t.Helper()
	e := nuevoEscenarioGuardia(t)
	esp := &esperasFalsas{}
	e.repo.esperarFn = esp.esperar
	e.tx.tardaCommit = func(int) time.Duration { return nPrueba }
	var mu sync.Mutex
	llamadas := 0
	e.repo.reestamparFn = func(_ context.Context, ids []string) error {
		mu.Lock()
		defer mu.Unlock()
		llamadas++
		if llamadas <= fallas {
			return errors.New("la base se cayó")
		}
		e.reestampas = append(e.reestampas, ids)
		return nil
	}
	require.NoError(t, e.repo.RunInTx(context.Background(), func(ctx context.Context) error {
		e.escribir(ctx, "v1")
		return nil
	}), "la visita está confirmada: no se responde error")
	e.repo.segundoPlano.Wait()
	return e, esp, &llamadas
}

func TestEVIS070_ReestampaFallidaSeReintentaEnSegundoPlanoCadaNCuartos(t *testing.T) {
	t.Parallel()
	e, esp, llamadas := escenarioReestampa(t, 2)
	assert.Equal(t, 3, *llamadas, "la inicial y dos reintentos; el segundo entra")
	assert.Equal(t, []time.Duration{nPrueba / 4, nPrueba / 4}, esp.leer(), "cada reintento espera N/4")
	assert.Equal(t, [][]string{{"v1"}}, e.reestampas)
	log := e.log.String()
	assert.Equal(t, 2, strings.Count(log, "msg=visitas.escritura.reestampa_fallida"), "cada fallo se registra")
	assert.Contains(t, log, "fallos_total=1")
	assert.Contains(t, log, "fallos_total=2")
	assert.Contains(t, log, "visitas.escritura.reestampada")
	assert.NotContains(t, log, "reestampa_abandonada")
}

func TestEVIS070_ReestampaQueSiempreFallaSeAbandonaTrasCincoReintentos(t *testing.T) {
	t.Parallel()
	e, esp, llamadas := escenarioReestampa(t, 1000)
	assert.Equal(t, 1+ReintentosReestampaMax, *llamadas, "la inicial y cinco reintentos")
	assert.Equal(t, 5, ReintentosReestampaMax)
	assert.Len(t, esp.leer(), ReintentosReestampaMax)
	log := e.log.String()
	assert.Equal(t, 6, strings.Count(log, "msg=visitas.escritura.reestampa_fallida"))
	assert.Contains(t, log, "fallos_total=6")
	assert.Contains(t, log, "msg=visitas.escritura.reestampa_abandonada")
	assert.Contains(t, log, "inventario", "el abandono dice quién la rescata")
	assert.Empty(t, e.reestampas)
}

func TestEVIS070_ReestampaQueEntraALaPrimeraNoEspera(t *testing.T) {
	t.Parallel()
	e, esp, llamadas := escenarioReestampa(t, 0)
	assert.Equal(t, 1, *llamadas)
	assert.Empty(t, esp.leer())
	assert.NotContains(t, e.log.String(), "reestampa_fallida")
}
