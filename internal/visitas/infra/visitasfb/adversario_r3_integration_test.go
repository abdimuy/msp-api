//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package visitasfb_test

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Tercera ronda del adversario, acotada a E-VIS-051 (Tarea 19) ───────────
//
// El arreglo de E-VIS-051 relee la fila dentro de la transacción cuando
// InsertImagen choca con la PK (ID sola, migración 000063). Su comentario
// afirma: "READ COMMITTED: the colliding row is committed, or the INSERT would
// have waited for it". Estas pruebas lo ponen contra Firebird real con dos
// transacciones vivas a la vez: la primera queda abierta con la foto insertada
// y sin confirmar mientras la segunda intenta el mismo id.
//
// Invariantes: un 2xx implica cada foto adjunta a ESA visita con su archivo;
// ninguna fila nombra una clave sin archivo; un id de otra visita nunca es
// éxito.
//
// CONFIRMAN FILAS (lo que se prueba es la concurrencia entre transacciones
// confirmadas): mismas guardas que commit_tardio_integration_test.go.

// imagenesRetenidas detiene InsertImagen de la foto retenerEn ANTES de
// insertarla, con la transacción abierta y lo anterior ya insertado. soltar
// decide: nil sigue (y la transacción confirma), un error lo devuelve como
// error del closure (la transacción se revierte con certeza).
type imagenesRetenidas struct {
	*visitasfb.Repo

	retenerEn uuid.UUID
	listo     chan struct{}
	soltar    chan error
}

func (r *imagenesRetenidas) InsertImagen(ctx context.Context, vid uuid.UUID, img *domain.Imagen) error {
	if img.ID() == r.retenerEn {
		close(r.listo)
		if err := <-r.soltar; err != nil {
			return err
		}
	}
	return r.Repo.InsertImagen(ctx, vid, img)
}

type escenarioR3 struct {
	pool  *firebird.Pool
	disco *discoEnMemoria
}

func nuevoEscenarioR3(t *testing.T) escenarioR3 {
	t.Helper()
	if motivo := motivoParaNoConfirmarFilas(os.Getenv); motivo != "" {
		t.Skip(motivo) // antes de abrir cualquier pool
	}
	return escenarioR3{pool: fbtestutil.NewTestFirebirdPool(t), disco: &discoEnMemoria{blobs: map[string][]byte{}}}
}

func (e escenarioR3) servicio(img outbound.VisitasImagenesRepo) *app.Service {
	return app.NewService(visitasfb.New(e.pool, outbound.ProductionClock{}), outbound.ProductionClock{},
		app.WithImagenes(img, e.disco, firebird.NewTxManager(e.pool.DB)))
}

func (e escenarioR3) retenido(retenerEn uuid.UUID) (*app.Service, *imagenesRetenidas) {
	r := &imagenesRetenidas{
		Repo: visitasfb.New(e.pool, outbound.ProductionClock{}), retenerEn: retenerEn,
		listo: make(chan struct{}), soltar: make(chan error, 1),
	}
	return e.servicio(r), r
}

type resultadoR3 struct {
	err   error
	tardo time.Duration
}

func enParalelo(svc *app.Service, vid uuid.UUID, fotos ...app.ImagenUploadInput) <-chan resultadoR3 {
	out := make(chan resultadoR3, 1)
	inicio := time.Now()
	go func() {
		_, err := svc.RegistrarVisitaConImagenes(context.Background(), entradaVisita(vid), fotos, uuid.New())
		out <- resultadoR3{err: err, tardo: time.Since(inicio)}
	}()
	return out
}

func esperar[T any](t *testing.T, c <-chan T, que string) T {
	t.Helper()
	select {
	case v := <-c:
		return v
	case <-time.After(30 * time.Second):
		t.Fatalf("%s no terminó", que)
		var cero T
		return cero
	}
}

func esperarListo(t *testing.T, r *imagenesRetenidas) {
	t.Helper()
	select {
	case <-r.listo:
	case <-time.After(15 * time.Second):
		t.Fatal("la transacción retenida nunca llegó a su foto")
	}
}

func (e escenarioR3) visitaExiste(t *testing.T, vid uuid.UUID) bool {
	t.Helper()
	var n int
	require.NoError(t, e.pool.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM MSP_VISITAS WHERE ID = ?`, vid.String()).Scan(&n))
	return n == 1
}

// fotosDe lee de Firebird las fotos de la visita y exige que cada clave tenga
// archivo (I3-foto).
func (e escenarioR3) fotosDe(t *testing.T, vid uuid.UUID) map[uuid.UUID]string {
	t.Helper()
	return filasConArchivo(t, escenarioCommitTardio{directo: e.pool, disco: e.disco}, vid)
}

const retencionR3 = 700 * time.Millisecond

// TestIntegracion_T19R3_EVIS051_ConcurrenteOtraVisitaConfirmaPrimero: A
// registra V1 con {P, Z} y queda con P insertada SIN confirmar. B registra V2
// con P por otra conexión. B tiene que esperar el bloqueo de A; A confirma; B
// recibe la violación de PK, relee V2 y responde ErrImagenIDDeOtraVisita.
func TestIntegracion_T19R3_EVIS051_ConcurrenteOtraVisitaConfirmaPrimero(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioR3(t)
	v1, v2, p, z := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	borrarAlTerminar(t, e.pool, v1)
	borrarAlTerminar(t, e.pool, v2)

	a, ra := e.retenido(z)
	resA := enParalelo(a, v1, foto(v1, p, "aaaaaaaaaaaaaaaa", "P-de-V1"), foto(v1, z, "aaaaaaaaaaaaaaaa", "Z-de-V1"))
	esperarListo(t, ra)

	resB := enParalelo(e.servicio(visitasfb.New(e.pool, outbound.ProductionClock{})), v2, foto(v2, p, "bbbbbbbbbbbbbbbb", "P-de-V2"))
	select {
	case r := <-resB:
		t.Fatalf("control: B tenía que esperar el bloqueo de A y terminó antes: err=%v", r.err)
	case <-time.After(retencionR3):
	}
	ra.soltar <- nil
	rA := esperar(t, resA, "A")
	rB := esperar(t, resB, "B")
	t.Logf("T19R3 concurrente-confirma: A err=%v; B err=%v tardó=%s", rA.err, rB.err, rB.tardo.Round(time.Millisecond))

	require.NoError(t, rA.err)
	require.ErrorIs(t, rB.err, domain.ErrImagenIDDeOtraVisita, "E-VIS-051 con dos transacciones vivas")
	assert.GreaterOrEqual(t, rB.tardo, retencionR3, "control: B sí esperó a A")
	assert.False(t, e.visitaExiste(t, v2), "V2 se revirtió entera")
	assert.False(t, e.disco.tiene("visitas/"+v2.String()+"/"+p.String()+"-bbbbbbbbbbbbbbbb.jpg"), "el blob de B se borra")
	got := e.fotosDe(t, v1)
	assert.Len(t, got, 2, "V1 conserva P y Z")
}

// TestIntegracion_T19R3_EVIS051_ConcurrenteOtraVisitaSeRevierte: igual, pero
// la transacción de A se revierte (error del closure en Z). B, que esperaba,
// inserta P en V2 y responde éxito con la foto. El reintento de A (el
// teléfono de V1) choca entonces con V2 y recibe ErrImagenIDDeOtraVisita: la
// foto queda de quien confirmó primero y nadie responde 2xx sin su foto.
func TestIntegracion_T19R3_EVIS051_ConcurrenteOtraVisitaSeRevierte(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioR3(t)
	v1, v2, p, z := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	borrarAlTerminar(t, e.pool, v1)
	borrarAlTerminar(t, e.pool, v2)

	a, ra := e.retenido(z)
	resA := enParalelo(a, v1, foto(v1, p, "aaaaaaaaaaaaaaaa", "P-de-V1"), foto(v1, z, "aaaaaaaaaaaaaaaa", "Z-de-V1"))
	esperarListo(t, ra)
	resB := enParalelo(e.servicio(visitasfb.New(e.pool, outbound.ProductionClock{})), v2, foto(v2, p, "bbbbbbbbbbbbbbbb", "P-de-V2"))
	select {
	case r := <-resB:
		t.Fatalf("control: B tenía que esperar el bloqueo de A y terminó antes: err=%v", r.err)
	case <-time.After(retencionR3):
	}
	errA := errors.New("falla del closure de A (T19R3)")
	ra.soltar <- errA
	rA := esperar(t, resA, "A")
	rB := esperar(t, resB, "B")
	t.Logf("T19R3 concurrente-revierte: A err=%v; B err=%v tardó=%s", rA.err, rB.err, rB.tardo.Round(time.Millisecond))

	require.ErrorIs(t, rA.err, errA)
	require.NoError(t, rB.err, "A se revirtió: P es de V2")
	assert.Equal(t, map[uuid.UUID]string{p: "visitas/" + v2.String() + "/" + p.String() + "-bbbbbbbbbbbbbbbb.jpg"}, e.fotosDe(t, v2))
	assert.False(t, e.visitaExiste(t, v1), "V1 se revirtió")
	assert.False(t, e.disco.tiene("visitas/"+v1.String()+"/"+p.String()+"-aaaaaaaaaaaaaaaa.jpg"), "error de fn: el blob de A se borra")

	// El teléfono de V1 reintenta.
	_, err := e.servicio(visitasfb.New(e.pool, outbound.ProductionClock{})).RegistrarVisitaConImagenes(context.Background(), entradaVisita(v1),
		[]app.ImagenUploadInput{foto(v1, p, "cccccccccccccccc", "P-de-V1"), foto(v1, z, "cccccccccccccccc", "Z-de-V1")}, uuid.New())
	require.ErrorIs(t, err, domain.ErrImagenIDDeOtraVisita, "el reintento de V1 no es éxito sin P")
	assert.False(t, e.visitaExiste(t, v1))
	assert.Len(t, e.fotosDe(t, v2), 1, "la foto de V2 no se toca")
}

// TestIntegracion_T19R3_EVIS051_OrdenCruzadoLaVictimaRecibe422SinFilaConfirmada:
// V1 con {P, Q} y V2 con {Q, P}, cada una retenida después de su primera foto.
// Al soltarlas, cada una espera a la otra y Firebird resuelve el interbloqueo
// (~10 s, DeadlockTimeout) haciendo fallar el INSERT de una con VIOLACIÓN DE
// PK —no con "deadlock"— contra una fila que la otra NO ha confirmado
// (MEDIDO, ver …InterbloqueoSeReportaComoViolacionDePK). Esa víctima pasa por
// la relectura, no ve la fila en su visita y responde ErrImagenIDDeOtraVisita.
// La otra confirma con sus dos fotos. Nadie responde 2xx sin su foto; sin el
// arreglo de E-VIS-051 las DOS responden 2xx (MEDIDO al revertir).
func TestIntegracion_T19R3_EVIS051_OrdenCruzadoLaVictimaRecibe422SinFilaConfirmada(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioR3(t)
	v1, v2, p, q := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	borrarAlTerminar(t, e.pool, v1)
	borrarAlTerminar(t, e.pool, v2)

	a, ra := e.retenido(q)
	b, rb := e.retenido(p)
	resA := enParalelo(a, v1, foto(v1, p, "aaaaaaaaaaaaaaaa", "P-de-V1"), foto(v1, q, "aaaaaaaaaaaaaaaa", "Q-de-V1"))
	esperarListo(t, ra)
	resB := enParalelo(b, v2, foto(v2, q, "bbbbbbbbbbbbbbbb", "Q-de-V2"), foto(v2, p, "bbbbbbbbbbbbbbbb", "P-de-V2"))
	esperarListo(t, rb)
	ra.soltar <- nil
	rb.soltar <- nil
	rA := esperar(t, resA, "A")
	rB := esperar(t, resB, "B")
	codigo := func(err error) string {
		var ae *apperror.Error
		if errors.As(err, &ae) {
			return ae.Code
		}
		return "-"
	}
	t.Logf("T19R3 orden-cruzado: A err=%v (%s); B err=%v (%s)", rA.err, codigo(rA.err), rB.err, codigo(rB.err))

	require.NotEqual(t, rA.err == nil, rB.err == nil, "exactamente una gana: A=%v B=%v", rA.err, rB.err)
	gano, perdio, errPerdio := v1, v2, rB.err
	if rA.err != nil {
		gano, perdio, errPerdio = v2, v1, rA.err
	}
	require.ErrorIs(t, errPerdio, domain.ErrImagenIDDeOtraVisita, "la víctima del interbloqueo responde 422")
	assert.Len(t, e.fotosDe(t, gano), 2, "la ganadora confirma sus dos fotos")
	assert.False(t, e.visitaExiste(t, perdio), "la perdedora se revierte entera")
	for _, k := range e.disco.keys() {
		assert.Contains(t, k, gano.String(), "error de fn: solo quedan los blobs de la ganadora (%s)", k)
	}
}

func (d *discoEnMemoria) keys() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	out := make([]string, 0, len(d.blobs))
	for k := range d.blobs {
		out = append(out, k)
	}
	return out
}

const insertImagenCrudoR3 = `
INSERT INTO MSP_VISITAS_IMAGENES (
	ID, VISITA_ID, STORAGE_KIND, STORAGE_KEY, MIME, SIZE_BYTES,
	DESCRIPCION, CREATED_AT, UPDATED_AT, CREATED_BY, UPDATED_BY
) VALUES (?, ?, 'filesystem', ?, 'image/jpeg', 1, NULL, ?, ?, ?, ?)`

// TestIntegracion_T19R3_EVIS051_InterbloqueoSeReportaComoViolacionDePK mide,
// con SQL crudo y dos transacciones, qué error recibe la víctima de un
// interbloqueo entre dos INSERT de la misma PK. Es lo que hizo que la prueba
// de orden cruzado viera ErrImagenIDDeOtraVisita mientras la fila de la otra
// transacción aún NO estaba confirmada: el comentario de
// exigirImagenDeEstaVisita dice "the colliding row is committed, or the
// INSERT would have waited for it", y aquí la fila no está confirmada.
func TestIntegracion_T19R3_EVIS051_InterbloqueoSeReportaComoViolacionDePK(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioR3(t)
	ctx := context.Background()
	v1, v2, p, q := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	borrarAlTerminar(t, e.pool, v1)
	borrarAlTerminar(t, e.pool, v2)
	svc := e.servicio(visitasfb.New(e.pool, outbound.ProductionClock{}))
	for _, v := range []uuid.UUID{v1, v2} {
		_, err := svc.RegistrarVisita(ctx, entradaVisita(v), uuid.New())
		require.NoError(t, err)
	}
	ins := func(tx *sql.Tx, iid, vid uuid.UUID) error {
		now := firebird.ToWallClock(time.Now().UTC())
		by := uuid.NewString()
		_, err := tx.ExecContext(ctx, insertImagenCrudoR3, iid.String(), vid.String(),
			"visitas/"+vid.String()+"/"+iid.String()+".jpg", now, now, by, by)
		return err
	}
	tx1, err := e.pool.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	require.NoError(t, err)
	defer func() { _ = tx1.Rollback() }()
	tx2, err := e.pool.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	require.NoError(t, err)
	defer func() { _ = tx2.Rollback() }()
	require.NoError(t, ins(tx1, p, v1))
	require.NoError(t, ins(tx2, q, v2))

	inicio := time.Now()
	e1, e2 := make(chan error, 1), make(chan error, 1)
	go func() { e1 <- ins(tx1, q, v1) }()
	time.Sleep(200 * time.Millisecond)
	go func() { e2 <- ins(tx2, p, v2) }()
	var victima error
	var sigue chan error
	select {
	case victima = <-e1:
		sigue = e2
		require.NoError(t, tx1.Rollback())
	case victima = <-e2:
		sigue = e1
		require.NoError(t, tx2.Rollback())
	case <-time.After(30 * time.Second):
		t.Fatal("ningún INSERT volvió: no hubo detección de interbloqueo")
	}
	t.Logf("T19R3 víctima tras %s: %v", time.Since(inicio).Round(time.Millisecond), victima)
	var ae *apperror.Error
	require.ErrorAs(t, firebird.MapError(victima), &ae)
	t.Logf("T19R3 MapError → %s", ae.Code)
	assert.Equal(t, "firebird_unique_violation", ae.Code,
		"MEDIDO: la víctima del interbloqueo recibe violación de PK contra una fila SIN confirmar")
	require.NoError(t, esperar(t, sigue, "la sobreviviente"), "control: la otra transacción sigue")
}
