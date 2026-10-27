//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Segunda ronda del adversario sobre E-VIS-030 (Tarea 19, paso 2) ────────
//
// Invariante atacado (I3-foto): ninguna fila nombra una clave sin archivo, y
// con error de COMMIT no se borra nada. Cada prueba documenta un camino de
// error de la transacción, la limpieza o la reparación que la primera ronda no
// cubría.

// filasNombranArchivos exige que cada fila de la visita nombre un archivo que
// está en el disco del falso.
func filasNombranArchivos(t *testing.T, f imagenesFixture, vid uuid.UUID) map[uuid.UUID]string {
	t.Helper()
	out := map[uuid.UUID]string{}
	for _, img := range f.imgRepo.porVisita[vid] {
		k := img.Storage().Key()
		out[img.ID()] = k
		_, ok := f.store.blobs[k]
		assert.True(t, ok, "I3-foto: la fila %s nombra %s sin archivo", img.ID(), k)
	}
	return out
}

func conCuerpo(s string) func(*app.ImagenUploadInput) {
	return func(in *app.ImagenUploadInput) {
		in.Body = strings.NewReader(s)
		in.SizeBytes = int64(len(s))
	}
}

// TestRegistrarVisitaConImagenes_T19R2_CommitAmbiguoYReplayConMenosYDistintasFotos:
// el COMMIT de A ({P1,P2}) quedó pero devolvió error; el reintento B trae P1
// con otros bytes y una P3 nueva, sin P2. Nada de A se borra, la fila de P1
// sigue con los bytes de A y la copia de B se barre.
func TestRegistrarVisitaConImagenes_T19R2_CommitAmbiguoYReplayConMenosYDistintasFotos(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	vid, p1, p2, p3 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	ka1, ka2 := claveDeIntento(vid, p1, "aaaaaaaaaaaaaaaa"), claveDeIntento(vid, p2, "aaaaaaaaaaaaaaaa")
	kb1, kb3 := claveDeIntento(vid, p1, "bbbbbbbbbbbbbbbb"), claveDeIntento(vid, p3, "bbbbbbbbbbbbbbbb")

	f.tx.failAfterFn, f.tx.ambiguo = errCommitAmbiguo, true
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid), []app.ImagenUploadInput{
		upload(vid, p1, "A1", conClave(ka1)), upload(vid, p2, "A2", conClave(ka2)),
	}, uuid.New())
	require.ErrorIs(t, err, errCommitAmbiguo)
	require.Equal(t, 0, f.store.deleteCalls, "E-VIS-030: con error de commit ningún Delete")

	f.tx.failAfterFn, f.tx.ambiguo = nil, false
	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid), []app.ImagenUploadInput{
		upload(vid, p1, "B1", conClave(kb1), conCuerpo("B1-otros-bytes")), upload(vid, p3, "B3", conClave(kb3)),
	}, uuid.New())
	require.NoError(t, err)

	got := filasNombranArchivos(t, f, vid)
	assert.Equal(t, map[uuid.UUID]string{p1: ka1, p2: ka2, p3: kb3}, got)
	assert.Equal(t, "A1", string(f.store.blobs[ka1]), "la fila de P1 no se corrompe con los bytes de B")
	_, sigueKB1 := f.store.blobs[kb1]
	assert.False(t, sigueKB1, "la copia de P1 de B, sin fila, se barre tras su commit")
}

// TestRegistrarVisitaConImagenes_T19R2_CommitPerdidoYReplayConMenosFotos: el
// COMMIT de A ({P1,P2}) NO quedó; B trae solo P1. La visita queda con la P1
// de B, y las dos claves de A se conservan como huérfanos (nada se borra).
func TestRegistrarVisitaConImagenes_T19R2_CommitPerdidoYReplayConMenosFotos(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	vid, p1, p2 := uuid.New(), uuid.New(), uuid.New()
	ka1, ka2 := claveDeIntento(vid, p1, "aaaaaaaaaaaaaaaa"), claveDeIntento(vid, p2, "aaaaaaaaaaaaaaaa")
	kb1 := claveDeIntento(vid, p1, "bbbbbbbbbbbbbbbb")

	f.tx.failAfterFn = errCommitAmbiguo // revertido de verdad
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid), []app.ImagenUploadInput{
		upload(vid, p1, "A1", conClave(ka1)), upload(vid, p2, "A2", conClave(ka2)),
	}, uuid.New())
	require.ErrorIs(t, err, errCommitAmbiguo)
	require.Equal(t, 0, f.imgRepo.count(vid), "control: el commit no quedó")

	f.tx.failAfterFn = nil
	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid),
		[]app.ImagenUploadInput{upload(vid, p1, "B1", conClave(kb1))}, uuid.New())
	require.NoError(t, err)

	assert.Equal(t, map[uuid.UUID]string{p1: kb1}, filasNombranArchivos(t, f, vid))
	assert.ElementsMatch(t, []string{ka1, ka2, kb1}, f.store.keys(), "las claves de A quedan como huérfanos")
	assert.Equal(t, 0, f.store.deleteCalls)
}

// TestRegistrarVisitaConImagenes_T19R2_CommitTardioYReplayAntesDeAterrizar: el
// COMMIT de A llega tarde y, ANTES de que aterrice, el reintento B confirma la
// misma foto con su propia clave. El falso es más hostil que Firebird (que
// haría esperar a B por el bloqueo, ver la prueba de integración
// TestIntegracion_T19R2_CommitTardioConReplayConMenosYDistintasFotos): aquí el
// aterrizaje de A pisa la fila de B. Aun así la fila nombra un archivo.
func TestRegistrarVisitaConImagenes_T19R2_CommitTardioYReplayAntesDeAterrizar(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	vid, p1 := uuid.New(), uuid.New()
	ka, kb := claveDeIntento(vid, p1, "aaaaaaaaaaaaaaaa"), claveDeIntento(vid, p1, "bbbbbbbbbbbbbbbb")

	f.tx.failAfterFn, f.tx.tardio = errCommitAmbiguo, true
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid),
		[]app.ImagenUploadInput{upload(vid, p1, "A", conClave(ka))}, uuid.New())
	require.ErrorIs(t, err, errCommitAmbiguo)
	aterrizar := f.tx.aterrizar
	require.NotNil(t, aterrizar)

	f.tx.failAfterFn, f.tx.tardio = nil, false
	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid),
		[]app.ImagenUploadInput{upload(vid, p1, "B", conClave(kb))}, uuid.New())
	require.NoError(t, err)
	require.Equal(t, kb, filasNombranArchivos(t, f, vid)[p1], "control: B confirmó con su clave")

	aterrizar()
	assert.Equal(t, ka, filasNombranArchivos(t, f, vid)[p1], "el aterrizaje tardío de A nombra su clave, que sigue en disco")
	assert.Equal(t, 0, f.store.deleteCalls)
}

// TestRegistrarVisitaConImagenes_T19R2_HuerfanosSinTopeTrasCommitsPerdidos:
// cada intento con COMMIT perdido deja sus archivos (clave con nonce). Diez
// fallos seguidos con dos fotos dejan veinte huérfanos y el contador lo dice.
// No es pérdida: es el residuo que E-VIS-030 declara ("sin tope y sin
// conserje"); la prueba lo fija para que nadie lo dé por acotado.
func TestRegistrarVisitaConImagenes_T19R2_HuerfanosSinTopeTrasCommitsPerdidos(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	repo, imgRepo, store := newFakeVisitasRepo(), newFakeImagenesRepo(), newFakeStorage()
	tx := &fakeTxRunner{repo: repo, imgRepo: imgRepo, failAfterFn: errCommitAmbiguo}
	svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgRepo, store, tx),
		app.WithLogger(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))))
	vid, p1, p2 := uuid.New(), uuid.New(), uuid.New()

	const fallos = 10
	for i := range fallos {
		n := fmt.Sprintf("%016x", i)
		_, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid), []app.ImagenUploadInput{
			upload(vid, p1, "1", conClave(claveDeIntento(vid, p1, n))), upload(vid, p2, "2", conClave(claveDeIntento(vid, p2, n))),
		}, uuid.New())
		require.ErrorIs(t, err, errCommitAmbiguo)
	}
	tx.failAfterFn = nil
	kf1, kf2 := claveDeIntento(vid, p1, "ffffffffffffffff"), claveDeIntento(vid, p2, "ffffffffffffffff")
	_, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid), []app.ImagenUploadInput{
		upload(vid, p1, "1", conClave(kf1)), upload(vid, p2, "2", conClave(kf2)),
	}, uuid.New())
	require.NoError(t, err)

	assert.Len(t, store.blobs, 2*fallos+2, "veinte huérfanos más las dos claves vivas")
	assert.Equal(t, 0, store.deleteCalls)
	assert.Equal(t, 2*fallos, svc.BlobsConservadosPorCommitIncierto())
	assert.Equal(t, 2*fallos, strings.Count(buf.String(), "visitas.blob_conservado_commit_incierto"))
}

// imagenesQueEntranEnPanico hace que InsertImagen entre en pánico dentro de la
// transacción: el defecto de programación que nadie espera.
type imagenesQueEntranEnPanico struct{ *fakeImagenesRepo }

func (imagenesQueEntranEnPanico) InsertImagen(context.Context, uuid.UUID, *domain.Imagen) error {
	panic("T19r2: pánico dentro de la transacción")
}

// TestRegistrarVisitaConImagenes_T19R2_PanicoEnLaTransaccionDejaHuerfanoSinAviso:
// un pánico dentro del closure revierte (defer Rollback) y sube; ni
// cleanupBlobs ni conservarTrasCommitIncierto corren. El archivo queda sin
// fila Y sin el WARN visitas.blob_conservado_commit_incierto, así que un
// conserje que tome sus claves SOLO de esos WARN (diseño que propone el
// comentario de conservarTrasCommitIncierto) nunca lo vería; el de
// cleanupBlobs (listar STORAGE_DIR/visitas/) sí. No hay pérdida.
func TestRegistrarVisitaConImagenes_T19R2_PanicoEnLaTransaccionDejaHuerfanoSinAviso(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	repo, store := newFakeVisitasRepo(), newFakeStorage()
	img := imagenesQueEntranEnPanico{newFakeImagenesRepo()}
	tx := &fakeTxRunner{repo: repo, imgRepo: img.fakeImagenesRepo}
	svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(img, store, tx),
		app.WithLogger(slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))))
	vid, p1 := uuid.New(), uuid.New()
	k := claveDeIntento(vid, p1, "aaaaaaaaaaaaaaaa")

	require.Panics(t, func() {
		_, _ = svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid),
			[]app.ImagenUploadInput{upload(vid, p1, "A", conClave(k))}, uuid.New())
	})
	assert.Equal(t, []string{k}, store.keys(), "el archivo queda en disco")
	assert.Equal(t, 0, store.deleteCalls)
	assert.Equal(t, 0, img.count(vid), "sin fila")
	assert.Empty(t, buf.String(), "ningún WARN delata este huérfano")
	assert.Equal(t, 0, svc.BlobsConservadosPorCommitIncierto())
}

// ─── Contador bajo concurrencia ────────────────────────────────────────────

// conCandado serializa los falsos para que el servicio se pueda llamar desde
// varias goroutines bajo -race.
type conCandado struct {
	mu    *sync.Mutex
	repo  *fakeVisitasRepo
	img   *fakeImagenesRepo
	store *fakeStorage
}

type repoConCandado struct{ c conCandado }

func (r repoConCandado) Insert(ctx context.Context, v *domain.Visita) error {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.repo.Insert(ctx, v)
}

func (r repoConCandado) FindByID(ctx context.Context, id uuid.UUID) (*domain.Visita, error) {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.repo.FindByID(ctx, id)
}

func (r repoConCandado) FindExistingIDs(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.repo.FindExistingIDs(ctx, ids)
}

func (r repoConCandado) AplicarUbicacion(ctx context.Context, id uuid.UUID, lat, lng float64) (bool, error) {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.repo.AplicarUbicacion(ctx, id, lat, lng)
}

type imgConCandado struct{ c conCandado }

func (r imgConCandado) InsertImagen(ctx context.Context, v uuid.UUID, img *domain.Imagen) error {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.img.InsertImagen(ctx, v, img)
}

func (r imgConCandado) FindImagenIDs(ctx context.Context, v uuid.UUID) ([]uuid.UUID, error) {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.img.FindImagenIDs(ctx, v)
}

func (r imgConCandado) ReemplazarStorageImagen(ctx context.Context, v uuid.UUID, img *domain.Imagen, k string) error {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.img.ReemplazarStorageImagen(ctx, v, img, k)
}

func (r imgConCandado) ListImagenes(ctx context.Context, v uuid.UUID) ([]*domain.Imagen, error) {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.img.ListImagenes(ctx, v)
}

func (r imgConCandado) FindImagenDeVisita(ctx context.Context, v, i uuid.UUID) (*domain.Imagen, error) {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.img.FindImagenDeVisita(ctx, v, i)
}

type storeConCandado struct{ c conCandado }

func (s storeConCandado) Store(ctx context.Context, k, ct string, n int64, b io.Reader) error {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	return s.c.store.Store(ctx, k, ct, n, b)
}

func (s storeConCandado) Get(ctx context.Context, k string) (outbound.StorageObject, error) {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	return s.c.store.Get(ctx, k)
}

func (s storeConCandado) Delete(ctx context.Context, k string) error {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	return s.c.store.Delete(ctx, k)
}

func (s storeConCandado) Exists(ctx context.Context, k string) (bool, error) {
	s.c.mu.Lock()
	defer s.c.mu.Unlock()
	return s.c.store.Exists(ctx, k)
}

// txCommitQueda corre fn y siempre devuelve error de commit sin revertir: el
// COMMIT quedó y la respuesta se perdió.
type txCommitQueda struct{}

func (txCommitQueda) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	if err := fn(ctx); err != nil {
		return err
	}
	return errCommitAmbiguo
}

// bufferConCandado es un io.Writer seguro para el handler de slog bajo -race.
type bufferConCandado struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *bufferConCandado) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

// TestRegistrarVisitaConImagenes_T19R2_ContadorDeConservadosBajoConcurrencia:
// con peticiones simultáneas, cada clave conservada recibe un
// conservados_total distinto y el total final coincide. El contador es del
// proceso: no se reinicia mientras viva y vuelve a cero al reiniciar el
// servicio (no es "huérfanos en disco", es "claves conservadas desde el
// arranque").
func TestRegistrarVisitaConImagenes_T19R2_ContadorDeConservadosBajoConcurrencia(t *testing.T) {
	t.Parallel()
	c := conCandado{mu: &sync.Mutex{}, repo: newFakeVisitasRepo(), img: newFakeImagenesRepo(), store: newFakeStorage()}
	var log bufferConCandado
	svc := app.NewService(repoConCandado{c}, &fakeClock{t: fixedNow},
		app.WithImagenes(imgConCandado{c}, storeConCandado{c}, txCommitQueda{}),
		app.WithLogger(slog.New(slog.NewJSONHandler(&log, &slog.HandlerOptions{Level: slog.LevelWarn}))))

	const peticiones, fotos = 16, 3
	var wg sync.WaitGroup
	for range peticiones {
		wg.Go(func() {
			vid := uuid.New()
			imgs := make([]app.ImagenUploadInput, 0, fotos)
			for range fotos {
				iid := uuid.New()
				imgs = append(imgs, upload(vid, iid, "x", conClave(claveDeIntento(vid, iid, "aaaaaaaaaaaaaaaa"))))
			}
			_, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid), imgs, uuid.New())
			assert.ErrorIs(t, err, errCommitAmbiguo)
		})
	}
	wg.Wait()

	var totales []int
	for _, l := range strings.Split(strings.TrimSpace(log.buf.String()), "\n") {
		var x struct {
			Msg   string  `json:"msg"`
			Total float64 `json:"conservados_total"`
		}
		require.NoError(t, json.Unmarshal([]byte(l), &x), l)
		if x.Msg == "visitas.blob_conservado_commit_incierto" {
			totales = append(totales, int(x.Total))
		}
	}
	slices.Sort(totales)
	want := make([]int, 0, peticiones*fotos)
	for i := 1; i <= peticiones*fotos; i++ {
		want = append(want, i)
	}
	assert.Equal(t, want, totales, "cada clave conservada con su propio número, sin huecos ni repetidos")
	assert.Equal(t, peticiones*fotos, svc.BlobsConservadosPorCommitIncierto())
	assert.Equal(t, 0, c.store.deleteCalls)
	assert.Len(t, c.store.blobs, peticiones*fotos)

	reiniciado := app.NewService(repoConCandado{c}, &fakeClock{t: fixedNow},
		app.WithImagenes(imgConCandado{c}, storeConCandado{c}, txCommitQueda{}))
	assert.Equal(t, 0, reiniciado.BlobsConservadosPorCommitIncierto(), "el contador no sobrevive al reinicio")
}

func (r imgConCandado) ListImagenesDeVisitas(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]*domain.Imagen, error) {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.img.ListImagenesDeVisitas(ctx, ids)
}

func (r repoConCandado) RellenarCompromiso(ctx context.Context, id uuid.UUID, p *domain.Promesa, c *domain.Cita) (int64, error) {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.repo.RellenarCompromiso(ctx, id, p, c)
}

func (r repoConCandado) FindByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Visita, error) {
	r.c.mu.Lock()
	defer r.c.mu.Unlock()
	return r.c.repo.FindByIDs(ctx, ids)
}
