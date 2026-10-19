//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── E-VIS-013: el commit tardío contra los CANALES REALES de la bajada ──────
//
// Lo que la Tarea 9 midió con un lector en miniatura (E-VIS-056) se mide aquí
// con SyncPorZona, DigestZona, IDsZona y ByIDsZona tal como los sirve el API:
// dos conexiones, una transacción que estampa, escribe y se queda inactiva
// (MON$STATE = 0, E-VIS-043) y confirma tarde. CONFIRMA FILAS: misma guarda
// que E-VIS-056 (motivoParaNoConfirmarFilas) y limpieza por zona sin
// descartar el error (nuevoEscenarioMarca). N = 4 s.

// canalReal pagina la bajada con el repo de producción y guarda el cursor
// como el teléfono: solo avanza cuando la página trae after_id (una página
// vacía devuelve el cursor recibido y after_id nulo, COBRANZA-SYNC.md §2).
type canalReal struct {
	e      *escenarioMarca
	repo   *visitasfb.Repo
	limit  int
	desde  time.Time
	cursor outbound.CursorBajada
	mu     sync.Mutex
	vistos map[string]int
}

func nuevoCanalReal(e *escenarioMarca, repo *visitasfb.Repo, limit int) *canalReal {
	return &canalReal{e: e, repo: repo, limit: limit, desde: time.Now().UTC().Add(-48 * time.Hour), vistos: map[string]int{}}
}

func (c *canalReal) leer(t *testing.T) {
	t.Helper()
	require.NoError(t, c.leerErr())
}

// leerErr es leer sin require, para la goroutine del lector de la matriz.
func (c *canalReal) leerErr() error {
	for {
		p, err := c.repo.SyncPorZona(context.Background(), c.e.zona, c.desde, c.cursor, c.limit)
		if err != nil {
			return err
		}
		c.mu.Lock()
		for _, it := range p.Items {
			c.vistos[it.IDCrudo]++
		}
		c.mu.Unlock()
		if p.Cursor.AfterID != nil {
			c.cursor = p.Cursor
		} else if len(p.Items) > 0 {
			return errors.New("página con filas sin after_id")
		}
		if !p.HasMore {
			return nil
		}
	}
}

func (c *canalReal) vio(id uuid.UUID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.vistos[id.String()] > 0
}

func (c *canalReal) leerHasta(t *testing.T, plazo time.Duration, cond func() bool) bool {
	t.Helper()
	fin := time.Now().Add(plazo)
	for time.Now().Before(fin) {
		c.leer(t)
		if cond() {
			return true
		}
		time.Sleep(50 * time.Millisecond)
	}
	return false
}

// vistaInventario es lo que digest, ids y by-ids ven de la zona, por separado.
type vistaInventario struct{ digest, porIDs, byIDs map[string]bool }

// inventario devuelve lo que digest, ids y by-ids ven de la zona, por
// separado, para afirmar que los tres coinciden.
func (c *canalReal) inventario(t *testing.T, ids []uuid.UUID) vistaInventario {
	t.Helper()
	ctx := context.Background()
	inv, err := c.repo.DigestZona(ctx, c.e.zona, c.desde)
	require.NoError(t, err)
	digest := map[string]bool{}
	for _, en := range inv.Entradas {
		digest[en.IDCrudo] = true
	}
	porIDs := map[string]bool{}
	after := ""
	for {
		lote, mas, err := c.repo.IDsZona(ctx, c.e.zona, c.desde, after, 3)
		require.NoError(t, err)
		for _, id := range lote {
			porIDs[id] = true
			after = id
		}
		if !mas {
			break
		}
	}
	textos := make([]string, len(ids))
	for i, id := range ids {
		textos[i] = id.String()
	}
	filas, err := c.repo.ByIDsZona(ctx, c.e.zona, c.desde, textos)
	require.NoError(t, err)
	byIDs := map[string]bool{}
	for _, f := range filas {
		byIDs[f.IDCrudo] = true
	}
	return vistaInventario{digest: digest, porIDs: porIDs, byIDs: byIDs}
}

// escenarioEVIS013 corre la secuencia del spec §5.4.4-6 con dos conexiones:
// T1 estampa, inserta y queda inactiva `retencion`; T2 inserta y confirma;
// el canal lee; T1 confirma. Devuelve el canal, las dos visitas y cuántas
// veces corrió el cierre de T1 (2 = la autocomprobación reintentó).
func escenarioEVIS013(t *testing.T, e *escenarioMarca, escritor, lectorRepo *visitasfb.Repo, reloj *relojDeBarrera, retencion time.Duration,
	antesDeSoltar func(c *canalReal, v1, v2 *domain.Visita),
) (*canalReal, *domain.Visita, *domain.Visita, int32) {
	t.Helper()
	if escritor == nil {
		escritor = e.repo(e.directo)
	}
	c := nuevoCanalReal(e, lectorRepo, 50)
	v1, v2 := e.visita(t), e.visita(t)

	escrito, soltar := make(chan struct{}), make(chan struct{})
	var intentos atomic.Int32
	errT1 := make(chan error, 1)
	go func() {
		errT1 <- escritor.RunInTx(context.Background(), func(ctx context.Context) error {
			if err := escritor.Insert(ctx, v1); err != nil {
				return err
			}
			if intentos.Add(1) == 1 {
				close(escrito)
				<-soltar // T1 inactiva: fila escrita, sin confirmar
			}
			return nil
		})
	}()
	<-escrito
	estampadaEn := time.Now()
	if reloj != nil {
		reloj.avanzar(10 * time.Millisecond) // t2 > t1, sin depender del reloj de pared
	} else {
		time.Sleep(10 * time.Millisecond) // t2 > t1
	}
	require.NoError(t, escritor.Insert(context.Background(), v2), "T2 inserta y confirma")

	antesDeSoltar(c, v1, v2)
	if falta := retencion - time.Since(estampadaEn); falta > 0 {
		time.Sleep(falta)
	}
	close(soltar)
	require.NoError(t, <-errT1)
	return c, v1, v2, intentos.Load()
}

// TestE2E_EVIS013_CommitTardioSeEntrega: T1 queda inactiva menos de N/2 —
// no la reintenta nadie y confirma con su estampa original t1 < t2. Con la
// marca, el canal no entrega T2 hasta t2 + N, así que su cursor no puede
// pasar t1 antes de que T1 confirme: el sync entrega las dos, y digest, ids y
// by-ids coinciden con él.
//
// Barreras (re-revisión de T12): con el reloj de pared salió roja 1 de 10
// con carga (intentos = 2: entre la estampa de T1 y su COMMIT pasaban más de
// N/2). Escritor y lector comparten el reloj de barrera de
// ControlPositivo_SinMarcaSePierde: T1 queda inactiva N/4 de ESE reloj, y la
// marca solo deja pasar a T2 cuando la prueba avanza el reloj N + 1 s.
func TestE2E_EVIS013_CommitTardioSeEntrega(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioMarca(t)
	reloj := &relojDeBarrera{t: time.Now().UTC()}
	repo := e.repoConReloj(reloj)
	c, v1, v2, intentos := escenarioEVIS013(t, e, repo, repo, reloj, 0, func(c *canalReal, _, v2 *domain.Visita) {
		time.Sleep(retrasoAntesDeSoltarEVIS013)
		c.leer(t)
		require.False(t, c.vio(v2.ID()), "control: con la marca, T2 todavía no se entrega")
		reloj.avanzar(nIntegracion / 4) // T1 inactiva N/4 (< N/2)
	})
	assert.Equal(t, int32(1), intentos, "control: T1 confirmó a la primera, sin reintento")
	assert.True(t, e.updatedAt(t, v1.ID()).Before(e.updatedAt(t, v2.ID())), "control: T1 confirmó con t1 < t2")

	reloj.avanzar(nIntegracion + time.Second)
	require.True(t, c.leerHasta(t, 3*nIntegracion, func() bool { return c.vio(v1.ID()) && c.vio(v2.ID()) }),
		"E-VIS-013: el sync entrega la visita del commit tardío")
	inv := c.inventario(t, []uuid.UUID{v1.ID(), v2.ID()})
	esperado := map[string]bool{v1.ID().String(): true, v2.ID().String(): true}
	assert.Equal(t, esperado, inv.digest, "digest")
	assert.Equal(t, esperado, inv.porIDs, "ids")
	assert.Equal(t, esperado, inv.byIDs, "by-ids")
}

// TestE2E_EVIS013_InactivaMasDeNSeReintentaYSeEntrega: T1 queda inactiva más
// de N, el canal entrega T2 y su cursor pasa t1 mientras T1 sigue abierta. Al
// confirmar, la autocomprobación de la escritura (E-VIS-056) la revierte y la
// reintenta con estampa nueva, y el sync la entrega.
func TestE2E_EVIS013_InactivaMasDeNSeReintentaYSeEntrega(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioMarca(t)
	c, v1, v2, intentos := escenarioEVIS013(t, e, nil, e.repo(e.directo), nil, 0, func(c *canalReal, v1, v2 *domain.Visita) {
		require.True(t, c.leerHasta(t, 3*nIntegracion, func() bool { return c.vio(v2.ID()) }), "control: el sync entrega T2")
		require.False(t, c.cursor.UpdatedAt.Before(e.updatedAt(t, v2.ID())), "control: el cursor ya pasó la estampa de T1")
		require.False(t, c.vio(v1.ID()), "control: T1 sigue sin confirmar")
	})
	assert.Equal(t, int32(2), intentos, "la autocomprobación revirtió y reintentó")
	assert.True(t, e.updatedAt(t, v1.ID()).After(e.updatedAt(t, v2.ID())), "el reintento estampó después de T2")
	assert.True(t, c.leerHasta(t, 3*nIntegracion, func() bool { return c.vio(v1.ID()) }),
		"E-VIS-013: el sync entrega la visita del commit tardío")
}

// TestE2E_EVIS013_ControlPositivo_SinMarcaSePierde: la MISMA secuencia que
// CommitTardioSeEntrega con la marca apagada en el lector (Upper = ahora):
// el sync entrega T2 al instante, su cursor pasa t1, y T1 confirma por debajo
// del cursor — el sync no la entrega nunca. Esta prueba pasa cuando la fila
// SE PIERDE: su verde es el control positivo de la otra. El inventario sí la
// ve (la red del reconciliador, spec §5.4.4-4).
//
// Barreras (revisión de T12): con el reloj de pared, una corrida con carga
// tardaba más de N/2 entre la estampa de T1 y su COMMIT, la autocomprobación
// la reintentaba (intentos = 2) y la prueba fallaba sin decir nada de la
// marca. Escritor y lector comparten un reloj que SOLO avanza cuando la
// prueba lo pide (10 ms entre t1 y t2): T1 nunca envejece, tarde lo que tarde
// la máquina. `retrasoAntesDeSoltarEVIS013` existe para medir eso.
func TestE2E_EVIS013_ControlPositivo_SinMarcaSePierde(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioMarca(t)
	reloj := &relojDeBarrera{t: time.Now().UTC()}
	escritor := e.repoConReloj(reloj)
	sinMarca := e.repoConReloj(reloj, visitasfb.WithMarcaApagadaParaPruebas())
	c, v1, v2, intentos := escenarioEVIS013(t, e, escritor, sinMarca, reloj, 0, func(c *canalReal, v1, v2 *domain.Visita) {
		time.Sleep(retrasoAntesDeSoltarEVIS013)
		c.leer(t)
		require.True(t, c.vio(v2.ID()), "sin marca, T2 se entrega al instante")
		require.False(t, c.vio(v1.ID()))
	})
	require.Equal(t, int32(1), intentos, "T1 confirmó a la primera con t1 < t2")
	require.True(t, e.updatedAt(t, v1.ID()).Before(*c.cursor.UpdatedAt), "T1 quedó por debajo del cursor")

	assert.False(t, c.leerHasta(t, 2*nIntegracion, func() bool { return c.vio(v1.ID()) }),
		"control positivo: sin la marca el sync PIERDE el commit tardío")
	inv := c.inventario(t, []uuid.UUID{v1.ID(), v2.ID()})
	id1 := v1.ID().String()
	assert.True(t, inv.digest[id1] && inv.porIDs[id1] && inv.byIDs[id1],
		"el inventario sí ve la fila que el sync perdió")
}

// relojDeBarrera es un outbound.Clock que solo avanza cuando la prueba lo pide.
type relojDeBarrera struct {
	mu sync.Mutex
	t  time.Time
}

func (r *relojDeBarrera) Now() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.t
}

func (r *relojDeBarrera) avanzar(d time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.t = r.t.Add(d)
}

// retrasoAntesDeSoltarEVIS013 simula carga entre la escritura de T2 y el
// COMMIT de T1 (0 en la suite; se sube a mano para medir la fragilidad).
var retrasoAntesDeSoltarEVIS013 = time.Duration(0)

func (e *escenarioMarca) repoConReloj(reloj outbound.Clock, opts ...visitasfb.Opcion) *visitasfb.Repo {
	opts = append([]visitasfb.Opcion{
		visitasfb.WithRetrasoBajada(nIntegracion),
		visitasfb.WithLogger(slog.New(slog.NewTextHandler(logSeguro{mu: e.logMu, buf: e.log}, nil))),
	}, opts...)
	return visitasfb.New(e.directo, reloj, opts...)
}

// ─── Matriz: el arnés de la compuerta T9 (t9g3) contra los canales reales ────
//
// Escritores concurrentes con la escritura de producción (Repo.RunInTx +
// Insert, autocomprobación y reestampa) que retienen su transacción inactiva
// un tiempo al azar de {0, 0.1, 0.3, 0.6, 1.2}·N; un lector que pagina
// SyncPorZona sin parar con páginas chicas (empates y fronteras); al final,
// una lectura tras N + 1 s. Toda visita confirmada debe haberse entregado, y
// digest, ids y by-ids deben dar exactamente el conjunto confirmado.

type resultadoMatriz struct {
	confirmadas, perdidas, reintentadas int
	inventarioIgual                     bool
}

func correrMatrizEVIS013(t *testing.T, e *escenarioMarca, lectorRepo *visitasfb.Repo, casos int) resultadoMatriz {
	t.Helper()
	escritor := e.repo(e.directo)
	c := nuevoCanalReal(e, lectorRepo, 7)
	retenciones := []float64{0, 0.1, 0.3, 0.6, 1.2}

	var (
		mu          sync.Mutex
		confirmadas []uuid.UUID
		reintentos  int
		wg          sync.WaitGroup
		parar       atomic.Bool
		lectorListo = make(chan struct{})
	)
	go func() {
		defer close(lectorListo)
		for !parar.Load() {
			if err := c.leerErr(); err != nil {
				t.Errorf("lector: %v", err)
				return
			}
			time.Sleep(5 * time.Millisecond)
		}
	}()
	visitas := make([]*domain.Visita, casos)
	for i := range visitas {
		visitas[i] = e.visita(t)
	}
	sem := make(chan struct{}, 5) // el pool directo tiene 8: deja conexiones al lector y a la reestampa
	for i := range casos {
		wg.Add(1)
		sem <- struct{}{}
		go func(i int) {
			defer wg.Done()
			defer func() { <-sem }()
			v := visitas[i]
			ret := time.Duration(retenciones[i%len(retenciones)] * float64(nIntegracion))
			var intentos atomic.Int32
			err := escritor.RunInTx(context.Background(), func(ctx context.Context) error {
				if err := escritor.Insert(ctx, v); err != nil {
					return err
				}
				if intentos.Add(1) == 1 && ret > 0 {
					time.Sleep(ret + time.Duration(rand.Int64N(int64(50*time.Millisecond))))
				}
				return nil
			})
			if err != nil {
				t.Errorf("escritura %d: %v", i, err)
				return
			}
			mu.Lock()
			confirmadas = append(confirmadas, v.ID())
			if intentos.Load() > 1 {
				reintentos++
			}
			mu.Unlock()
		}(i)
		time.Sleep(time.Duration(rand.Int64N(int64(80 * time.Millisecond))))
	}
	wg.Wait()
	time.Sleep(nIntegracion + time.Second)
	parar.Store(true)
	<-lectorListo
	c.leer(t)

	r := resultadoMatriz{confirmadas: len(confirmadas), reintentadas: reintentos}
	esperado := map[string]bool{}
	for _, id := range confirmadas {
		esperado[id.String()] = true
		if !c.vio(id) {
			r.perdidas++
		}
	}
	inv := c.inventario(t, confirmadas)
	r.inventarioIgual = assert.ObjectsAreEqual(esperado, inv.digest) && assert.ObjectsAreEqual(esperado, inv.porIDs) &&
		assert.ObjectsAreEqual(esperado, inv.byIDs)
	t.Logf("E-VIS-013 matriz: confirmadas=%d perdidas=%d reintentadas=%d inventario_igual=%v",
		r.confirmadas, r.perdidas, r.reintentadas, r.inventarioIgual)
	return r
}

func casosMatriz(t *testing.T) int {
	t.Helper()
	if v := os.Getenv("VISITAS_EVIS013_CASOS"); v != "" {
		n, err := strconv.Atoi(v)
		require.NoError(t, err)
		return n
	}
	return 40
}

// TestE2E_EVIS013_Matriz_NingunaConfirmadaSePierde: con la marca, 0 pérdidas.
func TestE2E_EVIS013_Matriz_NingunaConfirmadaSePierde(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioMarca(t)
	r := correrMatrizEVIS013(t, e, e.repo(e.directo), casosMatriz(t))
	assert.Equal(t, casosMatriz(t), r.confirmadas)
	assert.Zero(t, r.perdidas, "E-VIS-013: ninguna visita confirmada se pierde en el sync")
	assert.True(t, r.inventarioIgual, "digest, ids y by-ids = conjunto confirmado")
}

// TestE2E_EVIS013_Matriz_ControlPositivo_SinMarcaPierde: la misma matriz con
// la marca apagada en el lector pierde visitas (la búsqueda de pérdidas
// funciona); el inventario sigue completo.
func TestE2E_EVIS013_Matriz_ControlPositivo_SinMarcaPierde(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioMarca(t)
	r := correrMatrizEVIS013(t, e, e.repo(e.directo, visitasfb.WithMarcaApagadaParaPruebas()), casosMatriz(t))
	assert.Positive(t, r.perdidas, "control positivo: sin la marca, el sync pierde commits tardíos")
	assert.True(t, r.inventarioIgual, "el inventario los ve")
}
