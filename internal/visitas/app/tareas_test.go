//nolint:misspell // vocabulario español por convención del proyecto.
package app_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Tareas de oficina (plan P3 Tarea 5, spec §6.2–§6.5, E-VIS-100) ──────────

// bitacora records, in order, the transaction's COMMIT and the FCM alarms, so
// a test can assert the alarm comes AFTER the commit.
type bitacora struct {
	mu      sync.Mutex
	eventos []string
}

func (b *bitacora) anotar(e string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.eventos = append(b.eventos, e)
}

func (b *bitacora) todos() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]string(nil), b.eventos...)
}

// fakeTareasRepo is MSP_TAREAS_VISITA in memory. The fake transaction takes a
// snapshot before the closure and restores it when the closure fails: a
// rolled-back cancellation leaves the old tarea uncancelled, as Firebird does.
type fakeTareasRepo struct {
	mu        sync.Mutex
	filas     map[uuid.UUID]*domain.Tarea
	ventas    map[int][2]int // venta → (cliente, zona)
	inserts   int
	cancelar  int
	errInsert error
	reloj     func() time.Time

	// sync channels
	llamadasSync []llamadaSyncTareas
	sync         []*domain.Tarea
	digest       outbound.Digest
	upperVisto   []time.Time
}

type llamadaSyncTareas struct {
	zona     int
	desde    time.Time
	cursor   *time.Time
	afterID  *string
	limit    int
	upper    time.Time
	canal    string
	ids      []string
	afterIDs string
}

func newFakeTareasRepo(reloj func() time.Time) *fakeTareasRepo {
	return &fakeTareasRepo{
		filas:  map[uuid.UUID]*domain.Tarea{},
		ventas: map[int][2]int{7001: {501, 12}, 7002: {502, 12}},
		reloj:  reloj,
	}
}

func (f *fakeTareasRepo) copia() map[uuid.UUID]*domain.Tarea {
	out := make(map[uuid.UUID]*domain.Tarea, len(f.filas))
	for k, v := range f.filas {
		out[k] = rehidratar(v)
	}
	return out
}

func rehidratar(t *domain.Tarea) *domain.Tarea {
	return domain.RehydrateTarea(domain.RehydrateTareaParams{
		ID: t.ID(), VentaID: t.VentaID(), ClienteID: t.ClienteID(), ZonaClienteID: t.ZonaClienteID(),
		Fecha: t.Fecha(), Hora: t.Hora(), Nota: t.Nota(), ReemplazaA: t.ReemplazaA(),
		CreatedAt: t.CreatedAt(), CreatedBy: t.CreatedBy(), UpdatedAt: t.UpdatedAt(), UpdatedBy: t.UpdatedBy(),
		CanceladaAt: t.CanceladaAt(), CanceladaBy: t.CanceladaBy(),
	})
}

func (f *fakeTareasRepo) Insertar(_ context.Context, t *domain.Tarea) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.errInsert != nil {
		return f.errInsert
	}
	if _, ya := f.filas[t.ID()]; ya {
		return outbound.ErrTareaYaExiste
	}
	f.inserts++
	f.filas[t.ID()] = rehidratar(t)
	return nil
}

func (f *fakeTareasRepo) Buscar(_ context.Context, id uuid.UUID) (*domain.Tarea, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.filas[id]
	if !ok {
		return nil, domain.ErrTareaNoEncontrada
	}
	return rehidratar(t), nil
}

func (f *fakeTareasRepo) Cancelar(_ context.Context, id, por uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.filas[id]
	if !ok {
		return false, nil
	}
	cambio := t.Cancelar(por, f.reloj())
	if cambio {
		f.cancelar++
	}
	return cambio, nil
}

func (f *fakeTareasRepo) VentaParaTarea(_ context.Context, ventaID int) (int, int, error) {
	v, ok := f.ventas[ventaID]
	if !ok {
		return 0, 0, domain.ErrTareaVentaNoEncontrada
	}
	return v[0], v[1], nil
}

func (f *fakeTareasRepo) ListarPorZona(_ context.Context, zona int, desde time.Time) ([]*domain.Tarea, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*domain.Tarea
	for _, t := range f.filas {
		if t.ZonaClienteID() == zona && !t.Fecha().InicioEn(time.UTC).Before(desde.Add(-24*time.Hour)) {
			out = append(out, rehidratar(t))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID().String() < out[j].ID().String() })
	return out, nil
}

func (f *fakeTareasRepo) SyncTareasPorZona(_ context.Context, zona int, desde time.Time, cursor *time.Time, afterID *string, limit int, upper time.Time) ([]*domain.Tarea, error) {
	f.llamadasSync = append(f.llamadasSync, llamadaSyncTareas{canal: "sync", zona: zona, desde: desde, cursor: cursor, afterID: afterID, limit: limit, upper: upper})
	return f.sync, nil
}

func (f *fakeTareasRepo) DigestTareasZona(_ context.Context, zona int, desde, upper time.Time) (outbound.Digest, error) {
	f.llamadasSync = append(f.llamadasSync, llamadaSyncTareas{canal: "digest", zona: zona, desde: desde, upper: upper})
	return f.digest, nil
}

func (f *fakeTareasRepo) IDsTareasZona(_ context.Context, zona int, desde, upper time.Time, after string, limit int) ([]string, bool, error) {
	f.llamadasSync = append(f.llamadasSync, llamadaSyncTareas{canal: "ids", zona: zona, desde: desde, upper: upper, afterIDs: after, limit: limit})
	return nil, false, nil
}

func (f *fakeTareasRepo) ByIDsTareasZona(_ context.Context, zona int, desde, upper time.Time, ids []string) ([]*domain.Tarea, error) {
	f.llamadasSync = append(f.llamadasSync, llamadaSyncTareas{canal: "by-ids", zona: zona, desde: desde, upper: upper, ids: ids})
	return nil, nil
}

// fakeTxTareas runs the closure; on its error it restores the snapshot
// (rollback). failAfterFn makes the COMMIT fail after a successful closure.
type fakeTxTareas struct {
	repo        *fakeTareasRepo
	log         *bitacora
	llamadas    int
	failAfterFn error
}

func (tx *fakeTxTareas) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	tx.llamadas++
	tx.repo.mu.Lock()
	antes := tx.repo.copia()
	tx.repo.mu.Unlock()
	if err := fn(ctx); err != nil {
		tx.repo.mu.Lock()
		tx.repo.filas = antes
		tx.repo.mu.Unlock()
		return err
	}
	if tx.failAfterFn != nil {
		tx.repo.mu.Lock()
		tx.repo.filas = antes
		tx.repo.mu.Unlock()
		return tx.failAfterFn
	}
	tx.log.anotar("commit")
	return nil
}

type fakeAvisador struct {
	log   *bitacora
	zonas []int
	err   error
}

func (a *fakeAvisador) AvisarSync(_ context.Context, zona int) error {
	a.zonas = append(a.zonas, zona)
	a.log.anotar("aviso")
	return a.err
}

type fakeCobradores struct {
	nombres map[int]string
	pedidos []int
}

func (f *fakeCobradores) NombresDeCobradores(_ context.Context, ids []int) (map[int]string, error) {
	f.pedidos = append(f.pedidos, ids...)
	return f.nombres, nil
}

// 10:00 del 19 de octubre en CDMX.
var ahoraTareas = time.Date(2026, 10, 19, 16, 0, 0, 0, time.UTC)

type mundoTareas struct {
	repo   *fakeTareasRepo
	tx     *fakeTxTareas
	aviso  *fakeAvisador
	log    *bitacora
	agenda *fakeAgenda
	cobr   *fakeCobradores
	epoch  *fakeEpoch
	svc    *app.Service
	salida *bytes.Buffer
	upper  time.Time
}

func nuevoMundoTareas(t *testing.T) *mundoTareas {
	t.Helper()
	m := &mundoTareas{log: &bitacora{}, agenda: &fakeAgenda{}, cobr: &fakeCobradores{}, epoch: &fakeEpoch{valor: 3}, salida: &bytes.Buffer{}}
	m.repo = newFakeTareasRepo(func() time.Time { return ahoraTareas })
	m.tx = &fakeTxTareas{repo: m.repo, log: m.log}
	m.aviso = &fakeAvisador{log: m.log}
	m.upper = ahoraTareas.Add(-90 * time.Second)
	marca := func() (time.Time, time.Time) { return ahoraTareas, m.upper }
	m.svc = app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraTareas},
		app.WithBajada(&fakeBajada{}, m.epoch, 92, cdmxApp(t)),
		app.WithAgenda(m.agenda),
		app.WithTareas(m.repo, m.repo, m.tx, m.aviso, marca, m.cobr),
		app.WithLogger(slog.New(slog.NewTextHandler(m.salida, nil))),
	)
	return m
}

var (
	oficina   = uuid.MustParse("6f2d1c1e-0000-4000-8000-000000000001")
	idTareaA  = uuid.MustParse("0a7e0c3b-0000-4000-8000-00000000000a")
	idTareaB  = uuid.MustParse("0a7e0c3b-0000-4000-8000-00000000000b")
	ptrT      = func(s string) *string { return &s }
	entradaA  = app.CrearTareaInput{ID: idTareaA, VentaID: 7001, Fecha: "2026-10-20", Hora: ptr("10:30"), Nota: ptr("toca el timbre azul")}
	mismaNFD  = app.CrearTareaInput{ID: idTareaA, VentaID: 7001, Fecha: "2026-10-20", Hora: ptr("10:30"), Nota: ptr("toca el timbre azul")}
	otraFecha = app.CrearTareaInput{ID: idTareaA, VentaID: 7001, Fecha: "2026-10-21", Hora: ptr("10:30"), Nota: ptr("toca el timbre azul")}
)

// TestCrearTarea_DobleClicMismaRespuesta_EVIS100: el mismo id con el mismo
// contenido (doble clic, reintento del escritorio) → una sola inserción, la
// misma tarea y un solo aviso (Review Focus 1).
func TestCrearTarea_DobleClicMismaRespuesta_EVIS100(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	ctx := context.Background()

	t1, err := m.svc.CrearTarea(ctx, entradaA, oficina)
	require.NoError(t, err)
	t2, err := m.svc.CrearTarea(ctx, mismaNFD, oficina)
	require.NoError(t, err)

	assert.Equal(t, 1, m.repo.inserts, "una sola fila")
	assert.Equal(t, t1.ID(), t2.ID())
	assert.Equal(t, t1.CreatedAt(), t2.CreatedAt(), "la repetición devuelve la tarea guardada")
	assert.Equal(t, 12, t1.ZonaClienteID(), "zona de la venta al asignar (DA-9)")
	assert.Equal(t, 501, t1.ClienteID())
	assert.Equal(t, []int{12}, m.aviso.zonas, "la repetición no cambió nada: no se avisa")
}

// TestCrearTarea_MismoIDOtroContenido_EVIS100: 422 tarea_contenido_distinto,
// nada se escribe.
func TestCrearTarea_MismoIDOtroContenido_EVIS100(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	ctx := context.Background()
	_, err := m.svc.CrearTarea(ctx, entradaA, oficina)
	require.NoError(t, err)

	_, err = m.svc.CrearTarea(ctx, otraFecha, oficina)
	require.Error(t, err)
	assert.Equal(t, "tarea_contenido_distinto", codigoDe(t, err))
	assert.Equal(t, 1, m.repo.inserts)
	assert.Equal(t, []int{12}, m.aviso.zonas)
}

// TestCrearTarea_CarreraMismoIDEsRepeticion_EVIS100: la otra petición con el
// mismo id confirmó primero (Insertar → ErrTareaYaExiste): se contesta como
// repetición, sin aviso nuestro.
func TestCrearTarea_CarreraMismoIDEsRepeticion_EVIS100(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	ctx := context.Background()
	previa, err := domain.NuevaTarea(domain.NuevaTareaParams{
		ID: idTareaA, VentaID: 7001, ClienteID: 501, ZonaClienteID: 12, Fecha: "2026-10-20",
		Hora: ptr("10:30"), Nota: ptr("toca el timbre azul"), Por: oficina,
		Hoy: domain.FechaCivilDe(ahoraTareas, cdmxApp(t)), Ahora: ahoraTareas,
	})
	require.NoError(t, err)
	carrera := &repoConCarrera{fakeTareasRepo: m.repo, previa: previa}
	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraTareas},
		app.WithBajada(&fakeBajada{}, nil, 92, cdmxApp(t)),
		app.WithTareas(carrera, carrera, &fakeTxTareas{repo: m.repo, log: m.log}, m.aviso,
			func() (time.Time, time.Time) { return ahoraTareas, ahoraTareas }, nil),
	)
	got, err := svc.CrearTarea(ctx, entradaA, oficina)
	require.NoError(t, err)
	assert.Equal(t, idTareaA, got.ID())
	assert.Empty(t, m.aviso.zonas)
}

// repoConCarrera: Buscar no ve la tarea la primera vez; el Insertar choca
// porque la otra petición la acaba de confirmar.
type repoConCarrera struct {
	*fakeTareasRepo
	previa *domain.Tarea
	visto  bool
}

func (r *repoConCarrera) Buscar(_ context.Context, _ uuid.UUID) (*domain.Tarea, error) {
	if !r.visto {
		return nil, domain.ErrTareaNoEncontrada
	}
	return rehidratar(r.previa), nil // la confirmó la otra transacción
}

func (r *repoConCarrera) Insertar(_ context.Context, _ *domain.Tarea) error {
	r.visto = true
	return outbound.ErrTareaYaExiste
}

// TestCrearTarea_CarreraMismoIDOtroContenido_EVIS107: la carrera con el mismo
// id cae en la misma regla que el reenvío: con otro contenido es 422
// tarea_contenido_distinto (plan P3 Tarea 5), nunca 201 con la previa (M10).
func TestCrearTarea_CarreraMismoIDOtroContenido_EVIS107(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	previa, err := domain.NuevaTarea(domain.NuevaTareaParams{
		ID: idTareaA, VentaID: 7001, ClienteID: 501, ZonaClienteID: 12, Fecha: "2026-10-20",
		Hora: ptr("10:30"), Nota: ptr("otra nota de la otra petición"), Por: oficina,
		Hoy: domain.FechaCivilDe(ahoraTareas, cdmxApp(t)), Ahora: ahoraTareas,
	})
	require.NoError(t, err)
	carrera := &repoConCarrera{fakeTareasRepo: m.repo, previa: previa}
	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraTareas},
		app.WithBajada(&fakeBajada{}, nil, 92, cdmxApp(t)),
		app.WithTareas(carrera, carrera, &fakeTxTareas{repo: m.repo, log: m.log}, m.aviso,
			func() (time.Time, time.Time) { return ahoraTareas, ahoraTareas }, nil),
	)
	_, err = svc.CrearTarea(context.Background(), entradaA, oficina)
	require.Error(t, err)
	assert.Equal(t, "tarea_contenido_distinto", codigoDe(t, err))
	assert.Empty(t, m.aviso.zonas)
}

// TestCrearTarea_ChoqueSinFilaLegibleEs409_EVIS107: el Insertar choca con la
// PK (ErrTareaYaExiste) pero la fila no se puede leer para comparar. Antes el
// sentinel interno salía tal cual y el handler lo volvía 500 con el texto
// "visitas: la tarea ya existe" en el cuerpo. Ahora es 409
// tarea_already_exists, sin aviso y sin el texto interno.
func TestCrearTarea_ChoqueSinFilaLegibleEs409_EVIS107(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	invisible := &repoChoqueInvisible{fakeTareasRepo: m.repo}
	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraTareas},
		app.WithBajada(&fakeBajada{}, nil, 92, cdmxApp(t)),
		app.WithTareas(invisible, invisible, &fakeTxTareas{repo: m.repo, log: m.log}, m.aviso,
			func() (time.Time, time.Time) { return ahoraTareas, ahoraTareas }, nil),
	)
	_, err := svc.CrearTarea(context.Background(), entradaA, oficina)
	require.Error(t, err)
	require.NotErrorIs(t, err, outbound.ErrTareaYaExiste, "el sentinel interno no sale del servicio")
	assert.Equal(t, "tarea_already_exists", codigoDe(t, err))
	var ae *apperror.Error
	require.ErrorAs(t, err, &ae)
	assert.Equal(t, apperror.KindConflict, ae.Kind)
	assert.NotContains(t, err.Error(), "visitas: la tarea ya existe")
	assert.Empty(t, m.aviso.zonas)
}

// repoChoqueInvisible: Buscar nunca ve la tarea; el Insertar choca con la PK.
type repoChoqueInvisible struct {
	*fakeTareasRepo
}

func (r *repoChoqueInvisible) Buscar(_ context.Context, _ uuid.UUID) (*domain.Tarea, error) {
	return nil, domain.ErrTareaNoEncontrada
}

func (r *repoChoqueInvisible) Insertar(_ context.Context, _ *domain.Tarea) error {
	return outbound.ErrTareaYaExiste
}

// TestCrearTarea_ReemplazoEnLaMismaTransaccion_EVIS100: "editar = cancelar +
// asignar otra" va en UNA transacción; si el insert de la nueva falla, la
// vieja NO queda cancelada.
func TestCrearTarea_ReemplazoEnLaMismaTransaccion_EVIS100(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	t.Run("exito", func(t *testing.T) {
		t.Parallel()
		m := nuevoMundoTareas(t)
		_, err := m.svc.CrearTarea(ctx, entradaA, oficina)
		require.NoError(t, err)
		m.tx.llamadas = 0
		nueva := app.CrearTareaInput{ID: idTareaB, VentaID: 7001, Fecha: "2026-10-22", ReemplazaA: &idTareaA}
		got, err := m.svc.CrearTarea(ctx, nueva, oficina)
		require.NoError(t, err)
		assert.Equal(t, 1, m.tx.llamadas, "cancelar y asignar en una sola transacción")
		vieja, err := m.repo.Buscar(ctx, idTareaA)
		require.NoError(t, err)
		require.NotNil(t, vieja.CanceladaAt(), "la reemplazada queda cancelada")
		assert.Equal(t, idTareaA, *got.ReemplazaA())
		assert.Equal(t, []string{"commit", "aviso", "commit", "aviso"}, m.log.todos())
	})

	t.Run("insert_falla", func(t *testing.T) {
		t.Parallel()
		m := nuevoMundoTareas(t)
		_, err := m.svc.CrearTarea(ctx, entradaA, oficina)
		require.NoError(t, err)
		m.repo.errInsert = errors.New("firebird: lock conflict")
		nueva := app.CrearTareaInput{ID: idTareaB, VentaID: 7001, Fecha: "2026-10-22", ReemplazaA: &idTareaA}
		_, err = m.svc.CrearTarea(ctx, nueva, oficina)
		require.Error(t, err)
		vieja, err := m.repo.Buscar(ctx, idTareaA)
		require.NoError(t, err)
		assert.Nil(t, vieja.CanceladaAt(), "el rollback deshace la cancelación")
		assert.Equal(t, []int{12}, m.aviso.zonas, "sin commit no se avisa")
	})

	t.Run("reemplaza_inexistente", func(t *testing.T) {
		t.Parallel()
		m := nuevoMundoTareas(t)
		fantasma := uuid.MustParse("0a7e0c3b-0000-4000-8000-0000000000ff")
		_, err := m.svc.CrearTarea(ctx, app.CrearTareaInput{ID: idTareaB, VentaID: 7001, Fecha: "2026-10-22", ReemplazaA: &fantasma}, oficina)
		require.Error(t, err)
		assert.Equal(t, "tarea_reemplaza_inexistente", codigoDe(t, err))
		assert.Equal(t, 0, m.repo.inserts)
		assert.Empty(t, m.aviso.zonas)
	})
}

// TestCrearTarea_AvisoDespuesDelCommit_EVIS100: el aviso va tras el COMMIT;
// si el COMMIT falla, no se avisa (spec §6.4).
func TestCrearTarea_AvisoDespuesDelCommit_EVIS100(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	m := nuevoMundoTareas(t)
	_, err := m.svc.CrearTarea(ctx, entradaA, oficina)
	require.NoError(t, err)
	assert.Equal(t, []string{"commit", "aviso"}, m.log.todos())

	m2 := nuevoMundoTareas(t)
	m2.tx.failAfterFn = errors.New("firebird: commit")
	_, err = m2.svc.CrearTarea(ctx, entradaA, oficina)
	require.Error(t, err)
	assert.Empty(t, m2.aviso.zonas, "COMMIT fallido: no se avisa")
	assert.Empty(t, m2.log.todos())
}

// TestCrearTarea_FCMFallaNoAfectaLaRespuesta: FCM caído → la tarea se crea
// igual (Review Focus 5); el teléfono la trae con el periódico.
func TestCrearTarea_FCMFallaNoAfectaLaRespuesta(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	m.aviso.err = errors.New("fcm: unavailable")
	got, err := m.svc.CrearTarea(context.Background(), entradaA, oficina)
	require.NoError(t, err)
	assert.Equal(t, idTareaA, got.ID())
	assert.Equal(t, []int{12}, m.aviso.zonas, "se intentó una vez")

	_, err = m.svc.CancelarTarea(context.Background(), idTareaA, oficina)
	require.NoError(t, err, "cancelar tampoco depende de FCM")
}

// TestCrearTarea_Validaciones_EVIS100: los errores del dominio y de la venta
// llegan tal cual, sin escribir ni avisar.
func TestCrearTarea_Validaciones_EVIS100(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre string
		in     app.CrearTareaInput
		codigo string
	}{
		{"fecha_pasada", app.CrearTareaInput{ID: idTareaA, VentaID: 7001, Fecha: "2026-10-18"}, "tarea_fecha_pasada"},
		{"hora_invalida", app.CrearTareaInput{ID: idTareaA, VentaID: 7001, Fecha: "2026-10-20", Hora: ptr("25:00")}, "tarea_hora_invalida"},
		{"venta_inexistente", app.CrearTareaInput{ID: idTareaA, VentaID: 9999, Fecha: "2026-10-20"}, "tarea_venta_no_encontrada"},
		{"nota_501", app.CrearTareaInput{ID: idTareaA, VentaID: 7001, Fecha: "2026-10-20", Nota: ptr(strings.Repeat("ñ", 501))}, "tarea_nota_demasiado_larga"},
		{"sin_id", app.CrearTareaInput{VentaID: 7001, Fecha: "2026-10-20"}, "tarea_id_requerido"},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			m := nuevoMundoTareas(t)
			_, err := m.svc.CrearTarea(context.Background(), c.in, oficina)
			require.Error(t, err)
			assert.Equal(t, c.codigo, codigoDe(t, err))
			assert.Equal(t, 0, m.repo.inserts)
			assert.Empty(t, m.aviso.zonas)
		})
	}
}

// TestCancelarTarea_IdempotenteYAvisaUnaVez_EVIS100: la segunda cancelación
// devuelve la misma tarea y no avisa; inexistente → 404.
func TestCancelarTarea_IdempotenteYAvisaUnaVez_EVIS100(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	ctx := context.Background()
	_, err := m.svc.CrearTarea(ctx, entradaA, oficina)
	require.NoError(t, err)

	c1, err := m.svc.CancelarTarea(ctx, idTareaA, oficina)
	require.NoError(t, err)
	require.NotNil(t, c1.CanceladaAt())
	c2, err := m.svc.CancelarTarea(ctx, idTareaA, oficina)
	require.NoError(t, err)
	assert.Equal(t, *c1.CanceladaAt(), *c2.CanceladaAt())
	assert.Equal(t, []string{"commit", "aviso", "commit", "aviso", "commit"}, m.log.todos(),
		"crear avisa, la primera cancelación avisa tras su commit, la segunda no")

	_, err = m.svc.CancelarTarea(ctx, idTareaB, oficina)
	require.Error(t, err)
	assert.Equal(t, "tarea_no_encontrada", codigoDe(t, err))
}

// ─── GET /visitas/tareas ────────────────────────────────────────────────────

// TestListarTareas_EstadoDerivadoConQuienAtendio_EVIS100: el estado sale de
// domain.DerivarEstadoTarea sobre las visitas y pagos del cargador de la
// agenda; atendida_por trae el cobrador (id y nombre del catálogo); el filtro
// de estado va DESPUÉS de derivar.
func TestListarTareas_EstadoDerivadoConQuienAtendio_EVIS100(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	ctx := context.Background()
	_, err := m.svc.CrearTarea(ctx, entradaA, oficina)
	require.NoError(t, err)
	_, err = m.svc.CrearTarea(ctx, app.CrearTareaInput{ID: idTareaB, VentaID: 7002, Fecha: "2026-10-20"}, oficina)
	require.NoError(t, err)

	cobrador := 11502
	pagoInstante := ahoraTareas.Add(2 * time.Hour)
	m.agenda.pagos = []domain.PagoCompromiso{{
		ID: "88123", VentaID: 7001, Instante: &pagoInstante,
		Fecha: domain.FechaCivilDe(pagoInstante, cdmxApp(t)), CobradorID: &cobrador,
	}}
	m.cobr.nombres = map[int]string{11502: "Juan Carlos Méndez"}

	todas, err := m.svc.ListarTareas(ctx, app.FiltroTareas{ZonaID: 12})
	require.NoError(t, err)
	require.Len(t, todas, 2)
	porID := map[uuid.UUID]app.TareaConEstado{}
	for _, x := range todas {
		porID[x.Tarea.ID()] = x
	}
	a := porID[idTareaA]
	assert.Equal(t, domain.EstadoTareaAtendida, a.Estado)
	require.NotNil(t, a.Atendida)
	assert.Equal(t, domain.AtencionPago, a.Atendida.Tipo)
	assert.Equal(t, "88123", a.Atendida.ID)
	require.NotNil(t, a.Atendida.CobradorID)
	assert.Equal(t, 11502, *a.Atendida.CobradorID)
	require.NotNil(t, a.Atendida.CobradorNombre)
	assert.Equal(t, "Juan Carlos Méndez", *a.Atendida.CobradorNombre)
	assert.Equal(t, domain.EstadoTareaPendiente, porID[idTareaB].Estado)
	assert.Nil(t, porID[idTareaB].Atendida)

	pend, err := m.svc.ListarTareas(ctx, app.FiltroTareas{ZonaID: 12, Estado: "pendiente"})
	require.NoError(t, err)
	require.Len(t, pend, 1)
	assert.Equal(t, idTareaB, pend[0].Tarea.ID())

	_, err = m.svc.ListarTareas(ctx, app.FiltroTareas{ZonaID: 12, Estado: "otra"})
	require.Error(t, err)
	assert.Equal(t, "tareas_estado_invalido", codigoDe(t, err))
}

// TestListarTareas_SinNombreEnCatalogoUsaElDeLaVisita_EVIS100: una visita
// atiende; el catálogo no tiene el id → el nombre que trae la fila de la
// visita.
func TestListarTareas_SinNombreEnCatalogoUsaElDeLaVisita_EVIS100(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	ctx := context.Background()
	_, err := m.svc.CrearTarea(ctx, entradaA, oficina)
	require.NoError(t, err)
	m.agenda.visitas = []outbound.VisitaBajada{visitaDeCobrador(t, 7001, 501, 12, 4410, "Rosa Elena Pérez", ahoraTareas.Add(time.Hour))}

	got, err := m.svc.ListarTareas(ctx, app.FiltroTareas{ZonaID: 12})
	require.NoError(t, err)
	require.Len(t, got, 1)
	require.NotNil(t, got[0].Atendida)
	assert.Equal(t, domain.AtencionVisita, got[0].Atendida.Tipo)
	require.NotNil(t, got[0].Atendida.CobradorID)
	assert.Equal(t, 4410, *got[0].Atendida.CobradorID)
	require.NotNil(t, got[0].Atendida.CobradorNombre)
	assert.Equal(t, "Rosa Elena Pérez", *got[0].Atendida.CobradorNombre)
}

// ─── Bajada de tareas ───────────────────────────────────────────────────────

// TestSyncTareas_MarcaCursorYEpoch_EVIS100: upper es la marca leída ANTES; se
// piden limit+1 filas para has_more; el cursor es el par de la última fila;
// página vacía conserva el cursor con after_id nil; epoch del recurso tareas.
func TestSyncTareas_MarcaCursorYEpoch_EVIS100(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	ctx := context.Background()
	t1 := tareaFija(t, idTareaA, ahoraTareas.Add(-time.Hour))
	t2 := tareaFija(t, idTareaB, ahoraTareas.Add(-30*time.Minute))
	m.repo.sync = []*domain.Tarea{t1, t2}

	p, err := m.svc.SyncTareasZona(ctx, 12, nil, outbound.CursorBajada{}, 1)
	require.NoError(t, err)
	require.Len(t, m.repo.llamadasSync, 1)
	ll := m.repo.llamadasSync[0]
	assert.Equal(t, 2, ll.limit, "limit+1 para saber has_more")
	assert.Equal(t, m.upper, ll.upper)
	assert.True(t, p.HasMore)
	require.Len(t, p.Items, 1)
	require.NotNil(t, p.Cursor.UpdatedAt)
	assert.Equal(t, t1.UpdatedAt(), *p.Cursor.UpdatedAt)
	assert.Equal(t, idTareaA.String(), *p.Cursor.AfterID)
	assert.Equal(t, 3, p.SyncEpoch)
	assert.Equal(t, "tareas", m.epoch.recurso, "la fila de MSP_CFG_SYNC_EPOCH es 'tareas' (migración 000067), literal y no la constante (E-VIS-106)")
	assert.Equal(t, ahoraTareas, p.ServerNow)

	m.repo.sync = nil
	recibido := ahoraTareas.Add(-2 * time.Hour)
	after := idTareaA.String()
	p, err = m.svc.SyncTareasZona(ctx, 12, nil, outbound.CursorBajada{UpdatedAt: &recibido, AfterID: &after}, 0)
	require.NoError(t, err)
	assert.Empty(t, p.Items)
	assert.Equal(t, recibido, *p.Cursor.UpdatedAt)
	assert.Nil(t, p.Cursor.AfterID, "página vacía: sin posición nueva")

	_, err = m.svc.SyncTareasZona(ctx, 12, nil, outbound.CursorBajada{AfterID: &after}, 0)
	require.Error(t, err)
}

// TestSyncTareas_CuatroCanalesMismoDesdeYMarca_EVIS100: sin desde, los cuatro
// canales reciben el mismo desde por omisión (hoy − V) y la marca.
func TestSyncTareas_CuatroCanalesMismoDesdeYMarca_EVIS100(t *testing.T) {
	t.Parallel()
	m := nuevoMundoTareas(t)
	ctx := context.Background()
	_, err := m.svc.SyncTareasZona(ctx, 12, nil, outbound.CursorBajada{}, 0)
	require.NoError(t, err)
	_, err = m.svc.DigestTareasZona(ctx, 12, nil)
	require.NoError(t, err)
	_, _, err = m.svc.IDsTareasZona(ctx, 12, nil, "", 0)
	require.NoError(t, err)
	_, err = m.svc.ByIDsTareasZona(ctx, 12, nil, []string{idTareaA.String()})
	require.NoError(t, err)
	require.Len(t, m.repo.llamadasSync, 4)
	d0 := m.repo.llamadasSync[0].desde
	assert.Equal(t, time.Date(2026, 7, 19, 6, 0, 0, 0, time.UTC), d0, "hoy − 92 a las 00:00 CDMX")
	for _, ll := range m.repo.llamadasSync {
		assert.Equal(t, d0, ll.desde, ll.canal)
		assert.Equal(t, m.upper, ll.upper, ll.canal)
	}
}

// TestTareas_SinConfigurarEsError: sin WithTareas nada contesta vacío.
func TestTareas_SinConfigurarEsError(t *testing.T) {
	t.Parallel()
	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraTareas})
	_, err := svc.CrearTarea(context.Background(), entradaA, oficina)
	require.ErrorIs(t, err, app.ErrTareasNoConfiguradas)
	_, err = svc.SyncTareasZona(context.Background(), 12, nil, outbound.CursorBajada{}, 0)
	require.ErrorIs(t, err, app.ErrTareasNoConfiguradas)
}

func tareaFija(t *testing.T, id uuid.UUID, updated time.Time) *domain.Tarea {
	t.Helper()
	f, err := domain.ParseFechaCivil("2026-10-20")
	require.NoError(t, err)
	return domain.RehydrateTarea(domain.RehydrateTareaParams{
		ID: id, VentaID: 7001, ClienteID: 501, ZonaClienteID: 12, Fecha: f,
		CreatedAt: updated, CreatedBy: oficina, UpdatedAt: updated, UpdatedBy: oficina,
	})
}

func visitaDeCobrador(t *testing.T, venta, cliente, zona, cobradorID int, cobrador string, instante time.Time) outbound.VisitaBajada {
	t.Helper()
	id := uuid.MustParse("5b1f0c3b-0000-4000-8000-000000000001")
	return outbound.VisitaBajada{
		Visita: domain.RehydrateVisita(domain.RehydrateVisitaParams{
			ID: id, Fecha: instante, TipoVisita: string(domain.TipoVisitaPideTiempo),
			ZonaClienteID: zona, ClienteID: cliente, ImpteDoctoCCID: &venta, UpdatedAt: &instante,
			CobradorID: cobradorID, Cobrador: cobrador,
		}),
		IDCrudo:   strings.ToUpper(id.String()),
		UpdatedAt: instante,
	}
}
