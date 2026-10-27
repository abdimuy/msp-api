// Pruebas de la bajada de tareas que CONFIRMAN FILAS (plan P3 Tarea 4):
// paridad de los cuatro canales (E-VIS-093), la nota de 500 codepoints
// (E-VIS-093, decisión del dueño 2026-10-20) y el commit tardío (E-VIS-094).
// Misma guarda que E-VIS-013/E-VIS-056: solo con VISITAS_FB_DESECHABLE=1,
// puerto distinto de 3050 y una base que no sea MUEBLERA.FDB
// (motivoParaNoConfirmarFilas). Cada prueba borra sus filas por zona en
// t.Cleanup sin descartar el error (CLAUDE.md §7). N = 4 s.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"errors"
	"math/rand/v2"
	"os"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// escenarioTareas es un pool propio contra la desechable y dos zonas propias
// (la de la prueba y "otra"), borradas al final.
type escenarioTareas struct {
	directo    *firebird.Pool
	zona, otra int
}

func nuevoEscenarioTareas(t *testing.T) *escenarioTareas {
	t.Helper()
	if motivo := motivoParaNoConfirmarFilas(os.Getenv); motivo != "" {
		t.Skip(motivo)
	}
	cfg := fbtestutil.TestFirebirdConfig(t)
	cfg.PoolSize = 8
	directo, err := firebird.New(cfg)
	require.NoError(t, err)
	t.Cleanup(func() { _ = directo.Close() }) // corre DESPUÉS de la limpieza (LIFO)
	requireTablaTareas(context.Background(), t, directo.DB)
	z := 900000 + rand.IntN(90000)
	e := &escenarioTareas{directo: directo, zona: z, otra: z + 100000}
	t.Cleanup(func() {
		ctx := context.Background()
		// Primero las que reemplazan (FK REEMPLAZA_A a la misma tabla).
		for _, q := range []string{
			`DELETE FROM MSP_TAREAS_VISITA WHERE ZONA_CLIENTE_ID IN (?, ?) AND REEMPLAZA_A IS NOT NULL`,
			`DELETE FROM MSP_TAREAS_VISITA WHERE ZONA_CLIENTE_ID IN (?, ?)`,
		} {
			if _, err := directo.ExecContext(ctx, q, e.zona, e.otra); err != nil {
				t.Errorf("limpieza MSP_TAREAS_VISITA zonas %d/%d: %v", e.zona, e.otra, err)
			}
		}
	})
	return e
}

func (e *escenarioTareas) repo(reloj outbound.Clock) *visitasfb.Repo {
	return visitasfb.New(e.directo, reloj, visitasfb.WithRetrasoBajada(nIntegracion))
}

func (e *escenarioTareas) updatedAt(t *testing.T, id uuid.UUID) time.Time {
	t.Helper()
	var raw any
	require.NoError(t, e.directo.QueryRowContext(context.Background(),
		`SELECT UPDATED_AT FROM MSP_TAREAS_VISITA WHERE ID = ?`, id.String()).Scan(&raw))
	u, err := firebird.ScanUTCTime(raw)
	require.NoError(t, err)
	return u
}

// canalTareas pagina SyncTareasPorZona como lo hará el servicio (Tarea 5):
// marca leída ANTES de cada página, limit+1 para has_more y el cursor par de
// CursorTrasPagina; guarda el cursor como el teléfono (solo avanza cuando la
// página trae after_id). sinMarca usa Upper = ahora: el control positivo.
type canalTareas struct {
	e        *escenarioTareas
	repo     *visitasfb.Repo
	limit    int
	desde    time.Time
	sinMarca bool
	cursor   visitasfb.Cursor
	mu       sync.Mutex
	vistos   map[string]*domain.Tarea
	orden    []string
}

func nuevoCanalTareas(e *escenarioTareas, repo *visitasfb.Repo, limit int, sinMarca bool) *canalTareas {
	return &canalTareas{
		e: e, repo: repo, limit: limit, sinMarca: sinMarca,
		desde:  time.Date(2026, 1, 1, 6, 0, 0, 0, time.UTC),
		vistos: map[string]*domain.Tarea{},
	}
}

func (c *canalTareas) marca() visitasfb.MarcaSegura {
	m := c.repo.LeerMarcaSegura()
	if c.sinMarca {
		return visitasfb.MarcaSeguraEn(m.Ahora, 0)
	}
	return m
}

func (c *canalTareas) leerErr() error {
	for {
		m := c.marca() // E-VIS-061: antes de abrir la lectura
		filas, err := c.repo.SyncTareasPorZona(context.Background(), c.e.zona, c.desde, c.cursor.UpdatedAt, c.cursor.AfterID, c.limit+1, m.Upper)
		if err != nil {
			return err
		}
		hayMas := len(filas) > c.limit
		if hayMas {
			filas = filas[:c.limit]
		}
		var ultima *visitasfb.PosicionCursor
		c.mu.Lock()
		for _, f := range filas {
			id := f.ID().String()
			c.vistos[id] = f
			c.orden = append(c.orden, id)
		}
		c.mu.Unlock()
		if n := len(filas); n > 0 {
			ultima = &visitasfb.PosicionCursor{UpdatedAt: filas[n-1].UpdatedAt(), ID: filas[n-1].ID().String()}
		}
		nuevo, err := visitasfb.CursorTrasPagina(c.cursor, ultima, m)
		if err != nil {
			return err
		}
		if nuevo.AfterID != nil {
			c.cursor = nuevo
		} else if len(filas) > 0 {
			return errors.New("página con filas sin after_id")
		}
		if !hayMas {
			return nil
		}
	}
}

func (c *canalTareas) leer(t *testing.T) {
	t.Helper()
	require.NoError(t, c.leerErr())
}

func (c *canalTareas) vio(id uuid.UUID) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, ok := c.vistos[id.String()]
	return ok
}

func (c *canalTareas) leerHasta(t *testing.T, plazo time.Duration, cond func() bool) bool {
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

// inventarioTareas es lo que digest, ids (paginado) y by-ids ven bajo upper.
type inventarioTareas struct {
	digest, porIDs, byIDs map[string]time.Time
	byIDsFilas            map[string]*domain.Tarea
}

func (c *canalTareas) inventario(t *testing.T, upper time.Time, candidatos []string) inventarioTareas {
	t.Helper()
	ctx := context.Background()
	inv := inventarioTareas{digest: map[string]time.Time{}, porIDs: map[string]time.Time{}, byIDs: map[string]time.Time{}, byIDsFilas: map[string]*domain.Tarea{}}
	d, err := c.repo.DigestTareasZona(ctx, c.e.zona, c.desde, upper)
	require.NoError(t, err)
	require.True(t, sort.SliceIsSorted(d.Entradas, func(i, j int) bool { return d.Entradas[i].IDCrudo < d.Entradas[j].IDCrudo }), "digest en orden de ID")
	for _, en := range d.Entradas {
		inv.digest[en.IDCrudo] = en.UpdatedAt
	}
	after := ""
	for {
		lote, mas, err := c.repo.IDsTareasZona(ctx, c.e.zona, c.desde, upper, after, 3)
		require.NoError(t, err)
		for _, id := range lote {
			require.Greater(t, id, after, "ids en orden y sin repetir")
			inv.porIDs[id] = time.Time{}
			after = id
		}
		if !mas {
			break
		}
	}
	filas, err := c.repo.ByIDsTareasZona(ctx, c.e.zona, c.desde, upper, candidatos)
	require.NoError(t, err)
	for _, f := range filas {
		inv.byIDs[f.ID().String()] = f.UpdatedAt()
		inv.byIDsFilas[f.ID().String()] = f
	}
	return inv
}

func llaves[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// TestE2E_ParidadCanales_Tareas_EVIS093 (I4 para tareas): 7 tareas de la
// zona dentro de la ventana con la MISMA estampa (empates que cruzan
// páginas de 2), 2 de ellas canceladas después; 2 con FECHA < desde; 2 de
// otra zona; 2 estampadas sobre la marca. Sync, ids y by-ids (pidiendo las
// 13) entregan exactamente las 7, y el digest da las mismas con el mismo
// UPDATED_AT que el sync. Las canceladas viajan (sin lápidas: la cancelación
// es un cambio con UPDATED_AT nuevo).
func TestE2E_ParidadCanales_Tareas_EVIS093(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioTareas(t)
	t0 := time.Now().UTC().Truncate(time.Second)
	reloj := &relojDeBarrera{t: t0}
	repo := e.repo(reloj)
	ctx := context.Background()

	var esperado, todos []string
	var canceladas []uuid.UUID
	for i := range 7 {
		x := tareaPrueba{zona: e.zona, fecha: "2026-10-20"}.tarea(t)
		require.NoError(t, repo.Insertar(ctx, x))
		esperado = append(esperado, x.ID().String())
		if i < 2 {
			canceladas = append(canceladas, x.ID())
		}
	}
	reloj.avanzar(time.Second)
	for _, id := range canceladas {
		cambio, err := repo.Cancelar(ctx, id, uuid.New())
		require.NoError(t, err)
		require.True(t, cambio)
	}
	for _, x := range []*domain.Tarea{
		tareaPrueba{zona: e.zona, fecha: "2025-12-31"}.tarea(t), // antes de desde
		tareaPrueba{zona: e.zona, fecha: "2025-06-01"}.tarea(t),
		tareaPrueba{zona: e.otra, fecha: "2026-10-20"}.tarea(t),
		tareaPrueba{zona: e.otra, fecha: "2026-10-21"}.tarea(t),
	} {
		require.NoError(t, repo.Insertar(ctx, x))
		todos = append(todos, x.ID().String())
	}
	upper := t0.Add(5 * time.Second)
	reloj.avanzar(10 * time.Second) // estas dos quedan sobre la marca
	for range 2 {
		x := tareaPrueba{zona: e.zona, fecha: "2026-10-20"}.tarea(t)
		require.NoError(t, repo.Insertar(ctx, x))
		todos = append(todos, x.ID().String())
	}
	todos = append(todos, esperado...)

	// El canal lee con la marca fija en upper: un reloj N por delante.
	lector := e.repo(&relojDeBarrera{t: upper.Add(nIntegracion)})
	c := nuevoCanalTareas(e, lector, 2, false)
	c.leer(t)
	sort.Strings(esperado)
	assert.Equal(t, esperado, llaves(c.vistos), "sync = el predicado bajo la marca")
	assert.Len(t, c.orden, len(esperado), "el sync no repite filas")

	inv := c.inventario(t, upper, todos)
	assert.Equal(t, esperado, llaves(inv.digest), "digest")
	assert.Equal(t, esperado, llaves(inv.porIDs), "ids")
	assert.Equal(t, esperado, llaves(inv.byIDs), "by-ids")
	for id, u := range inv.digest {
		assert.True(t, u.Equal(c.vistos[id].UpdatedAt()), "digest y sync dan el mismo UPDATED_AT de %s", id)
		assert.True(t, u.Equal(inv.byIDs[id]), "digest y by-ids dan el mismo UPDATED_AT de %s", id)
	}
	for _, id := range canceladas {
		require.NotNil(t, c.vistos[id.String()].CanceladaAt(), "la cancelada viaja con su cancelación")
	}
}

// TestE2E_NotaDeTarea500ViajaCompleta_EVIS093 (decisión del dueño 2026-10-20:
// la nota de la TAREA viaja a los teléfonos de la zona, hasta 500
// caracteres): una nota de 500 codepoints con multibyte de 2, 3 y 4 bytes,
// aceptada por el dominio, llega completa e igual por el sync y por by-ids, y
// su id por ids. La de 501 la rechaza el dominio
// (TestNuevaTarea_Rechazos/"nota 501").
func TestE2E_NotaDeTarea500ViajaCompleta_EVIS093(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioTareas(t)
	nota := notaDe500()
	require.Len(t, []rune(nota), 500)
	require.Greater(t, len(nota), 500, "control: hay multibyte")
	ahora := time.Now().UTC()
	x, err := domain.NuevaTarea(domain.NuevaTareaParams{
		ID: uuid.New(), VentaID: 4401, ClienteID: 11486, ZonaClienteID: e.zona, Fecha: "2026-10-20",
		Nota: &nota, Por: uuid.New(), Hoy: hoyTareas(t), Ahora: ahora,
	})
	require.NoError(t, err)
	require.Equal(t, nota, *x.Nota(), "control: el dominio la guarda tal cual")
	reloj := &relojDeBarrera{t: ahora}
	require.NoError(t, e.repo(reloj).Insertar(context.Background(), x))

	lector := e.repo(&relojDeBarrera{t: ahora.Add(nIntegracion + time.Second)})
	c := nuevoCanalTareas(e, lector, 50, false)
	c.leer(t)
	require.True(t, c.vio(x.ID()))
	assert.Equal(t, nota, *c.vistos[x.ID().String()].Nota(), "sync: completa e igual")
	inv := c.inventario(t, ahora.Add(time.Second), []string{x.ID().String()})
	assert.Contains(t, inv.porIDs, x.ID().String(), "ids")
	require.Contains(t, inv.byIDsFilas, x.ID().String())
	assert.Equal(t, nota, *inv.byIDsFilas[x.ID().String()].Nota(), "by-ids: completa e igual")
}

// escenarioCommitTardioTareas: T1 estampa, inserta una tarea y queda inactiva;
// T2 inserta otra y confirma; antesDeSoltar corre con T1 abierta; T1
// confirma. Devuelve las dos tareas y cuántas veces corrió el cierre de T1.
func escenarioCommitTardioTareas(t *testing.T, e *escenarioTareas, escritor *visitasfb.Repo, avanzar func(time.Duration),
	antesDeSoltar func(t1, t2 *domain.Tarea),
) (*domain.Tarea, *domain.Tarea, int32) {
	t.Helper()
	t1 := tareaPrueba{zona: e.zona, fecha: "2026-10-20"}.tarea(t)
	t2 := tareaPrueba{zona: e.zona, fecha: "2026-10-20"}.tarea(t)
	escrito, soltar := make(chan struct{}), make(chan struct{})
	var intentos atomic.Int32
	errT1 := make(chan error, 1)
	go func() {
		errT1 <- escritor.RunInTx(context.Background(), func(ctx context.Context) error {
			if err := escritor.Insertar(ctx, t1); err != nil {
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
	avanzar(10 * time.Millisecond) // t2 > t1
	require.NoError(t, escritor.Insertar(context.Background(), t2), "T2 inserta y confirma")
	antesDeSoltar(t1, t2)
	close(soltar)
	require.NoError(t, <-errT1)
	return t1, t2, intentos.Load()
}

// TestE2E_SyncTareas_CommitTardioSeEntrega_EVIS094 (spec §5.4.4-6 para la
// bajada de tareas): T1 queda inactiva N/4 (< N/2, sin reintento) y confirma
// con t1 < t2. Con la marca, el sync no entrega T2 hasta t2 + N, así que su
// cursor no pasa t1 antes de que T1 confirme: entrega las dos, y digest, ids
// y by-ids coinciden. Escritor y lector comparten un reloj que solo avanza
// cuando la prueba lo pide.
func TestE2E_SyncTareas_CommitTardioSeEntrega_EVIS094(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioTareas(t)
	reloj := &relojDeBarrera{t: time.Now().UTC()}
	repo := e.repo(reloj)
	c := nuevoCanalTareas(e, repo, 50, false)
	t1, t2, intentos := escenarioCommitTardioTareas(t, e, repo, reloj.avanzar, func(_, t2 *domain.Tarea) {
		c.leer(t)
		require.False(t, c.vio(t2.ID()), "control: con la marca, T2 todavía no se entrega")
		reloj.avanzar(nIntegracion / 4)
	})
	assert.Equal(t, int32(1), intentos, "control: T1 confirmó a la primera")
	require.True(t, e.updatedAt(t, t1.ID()).Before(e.updatedAt(t, t2.ID())), "control: t1 < t2")

	reloj.avanzar(nIntegracion + time.Second)
	require.True(t, c.leerHasta(t, 3*nIntegracion, func() bool { return c.vio(t1.ID()) && c.vio(t2.ID()) }),
		"E-VIS-094: el sync de tareas entrega la del commit tardío")
	ids := []string{t1.ID().String(), t2.ID().String()}
	sort.Strings(ids)
	inv := c.inventario(t, c.repo.LeerMarcaSegura().Upper, ids)
	assert.Equal(t, ids, llaves(inv.digest), "digest")
	assert.Equal(t, ids, llaves(inv.porIDs), "ids")
	assert.Equal(t, ids, llaves(inv.byIDs), "by-ids")
}

// TestE2E_SyncTareas_ControlPositivo_SinMarcaSePierde_EVIS094: la MISMA
// secuencia con Upper = ahora en el lector. El sync entrega T2 al instante,
// su cursor pasa t1, y T1 confirma por debajo del cursor: el sync no la
// entrega nunca. Su verde es el control positivo de la anterior (la búsqueda
// de la fila perdida sí la encontraría). El inventario sí la ve.
func TestE2E_SyncTareas_ControlPositivo_SinMarcaSePierde_EVIS094(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioTareas(t)
	reloj := &relojDeBarrera{t: time.Now().UTC()}
	repo := e.repo(reloj)
	c := nuevoCanalTareas(e, repo, 50, true)
	t1, t2, intentos := escenarioCommitTardioTareas(t, e, repo, reloj.avanzar, func(t1, t2 *domain.Tarea) {
		c.leer(t)
		require.True(t, c.vio(t2.ID()), "sin marca, T2 se entrega al instante")
		require.False(t, c.vio(t1.ID()))
	})
	require.Equal(t, int32(1), intentos, "T1 confirmó a la primera con t1 < t2")
	require.True(t, e.updatedAt(t, t1.ID()).Before(*c.cursor.UpdatedAt), "T1 quedó por debajo del cursor")

	assert.False(t, c.leerHasta(t, 2*nIntegracion, func() bool { return c.vio(t1.ID()) }),
		"control positivo: sin la marca el sync PIERDE el commit tardío")
	inv := c.inventario(t, reloj.Now(), []string{t1.ID().String(), t2.ID().String()})
	id1 := t1.ID().String()
	assert.Contains(t, inv.digest, id1, "el inventario sí ve la fila que el sync perdió")
	assert.Contains(t, inv.porIDs, id1)
	assert.Contains(t, inv.byIDs, id1)
}

// TestE2E_SyncTareas_InactivaMasDeNSeReintentaYSeEntrega_EVIS094: la regla 2
// de la escritura (E-VIS-056) también cubre MSP_TAREAS_VISITA. T1 queda
// inactiva más de N con el reloj real; el sync entrega T2 y su cursor pasa t1.
// Al confirmar, la autocomprobación ve la estampa de la TAREA vieja, revierte
// y reintenta con estampa nueva, y el sync la entrega.
func TestE2E_SyncTareas_InactivaMasDeNSeReintentaYSeEntrega_EVIS094(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioTareas(t)
	repo := e.repo(outbound.ProductionClock{})
	c := nuevoCanalTareas(e, repo, 50, false)
	t1, t2, intentos := escenarioCommitTardioTareas(t, e, repo, func(d time.Duration) { time.Sleep(d) }, func(t1, t2 *domain.Tarea) {
		require.True(t, c.leerHasta(t, 3*nIntegracion, func() bool { return c.vio(t2.ID()) }), "control: el sync entrega T2")
		require.False(t, c.cursor.UpdatedAt.Before(e.updatedAt(t, t2.ID())), "control: el cursor ya pasó la estampa de T1")
		require.False(t, c.vio(t1.ID()), "control: T1 sigue sin confirmar")
	})
	assert.Equal(t, int32(2), intentos, "la autocomprobación revirtió y reintentó la tarea")
	assert.True(t, e.updatedAt(t, t1.ID()).After(e.updatedAt(t, t2.ID())), "el reintento estampó después de T2")
	assert.True(t, c.leerHasta(t, 3*nIntegracion, func() bool { return c.vio(t1.ID()) }),
		"E-VIS-094: el sync entrega la tarea del commit tardío")
}

func hoyTareas(t *testing.T) domain.FechaCivil {
	t.Helper()
	f, err := domain.ParseFechaCivil("2026-10-01")
	require.NoError(t, err)
	return f
}
