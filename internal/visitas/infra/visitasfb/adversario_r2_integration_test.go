//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package visitasfb_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Segunda ronda del adversario sobre E-VIS-030 (Tarea 19, paso 2) ────────
//
// Invariante que se ataca (I3-foto): ninguna fila de MSP_VISITAS_IMAGENES
// nombra una clave sin archivo, y un 2xx implica que cada foto enviada quedó
// adjunta a ESA visita con su archivo.
//
// Las dos primeras pruebas confirman filas y reutilizan el montaje del proxy
// de commit_tardio_integration_test.go (VISITAS_FB_DESECHABLE=1). La tercera
// corre dentro de WithTestTransaction y no confirma nada.

// servicioDirecto es un segundo servicio sobre el pool sin proxy y el MISMO
// disco: otro intento del teléfono que llega por otra conexión.
func servicioDirecto(e escenarioCommitTardio) *app.Service {
	repo := visitasfb.New(e.directo, outbound.ProductionClock{})
	return app.NewService(repo, outbound.ProductionClock{},
		app.WithImagenes(repo, e.disco, firebird.NewTxManager(e.directo.DB)),
		app.WithLogger(slog.New(slog.NewTextHandler(e.log, nil))))
}

func entradaVisita(id uuid.UUID) app.RegistrarVisitaInput {
	return app.RegistrarVisitaInput{
		ID: id, Cobrador: "Sánchez Pérez, Lucía (T19r2)", CobradorID: 42, Fecha: time.Now().UTC().Add(-time.Hour),
		FormaCobroID: 87327, Lat: 19.432608, Lng: -99.133209, TipoVisita: string(domain.TipoVisitaNoSeEncontraba),
		ZonaClienteID: 7, ClienteID: 11486,
	}
}

func foto(vid, iid uuid.UUID, nonce, cuerpo string) app.ImagenUploadInput {
	return app.ImagenUploadInput{
		ImagenID: iid, StorageKind: domain.StorageKindFilesystem,
		StorageKey: "visitas/" + vid.String() + "/" + iid.String() + "-" + nonce + ".jpg",
		Mime:       domain.MimeJPEG, SizeBytes: int64(len(cuerpo)), Body: bytes.NewReader([]byte(cuerpo)),
	}
}

// filasConArchivo lee de Firebird (conexión directa) cada foto de la visita y
// dice si su clave tiene archivo en el disco.
func filasConArchivo(t *testing.T, e escenarioCommitTardio, vid uuid.UUID) map[uuid.UUID]string {
	t.Helper()
	imgs, err := visitasfb.New(e.directo, outbound.ProductionClock{}).ListImagenes(context.Background(), vid)
	require.NoError(t, err)
	out := make(map[uuid.UUID]string, len(imgs))
	for _, img := range imgs {
		k := img.Storage().Key()
		out[img.ID()] = k
		assert.True(t, e.disco.tiene(k), "I3-foto: la fila %s nombra %s y su archivo debe existir", img.ID(), k)
	}
	return out
}

func esperarAterrizaje(t *testing.T, e escenarioCommitTardio) {
	t.Helper()
	select {
	case <-e.proxy.aterrizo:
	case <-time.After(15 * time.Second):
		t.Fatal("el COMMIT retenido nunca aterrizó")
	}
}

// TestIntegracion_T19R2_CommitTardioConReplayConMenosYDistintasFotos: A sube
// P1 y P2 y su COMMIT se retiene 2 s (el cliente ve EOF). En la ventana, B
// —el reintento por otra conexión— manda P1 con otros bytes y una P3 nueva,
// sin P2. Firebird real decide el orden con sus bloqueos.
//
// Esperado: P1 y P2 quedan con las claves de A y sus archivos; P3 con la de B;
// la copia de P1 que trajo B no reemplaza los bytes que la fila nombra; si B
// respondió 2xx, sus fotos están adjuntas.
func TestIntegracion_T19R2_CommitTardioConReplayConMenosYDistintasFotos(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioCommitTardio(t, false)
	b := servicioDirecto(e)
	vid, p1, p2, p3 := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	borrarAlTerminar(t, e.directo, vid)

	_, errA := e.svc.RegistrarVisitaConImagenes(context.Background(), entradaVisita(vid),
		[]app.ImagenUploadInput{foto(vid, p1, "aaaaaaaaaaaaaaaa", "P1-de-A"), foto(vid, p2, "aaaaaaaaaaaaaaaa", "P2-de-A")}, uuid.New())
	require.Error(t, errA)
	require.True(t, e.proxy.retenido.Load(), "control: el proxy retuvo el op_commit de A")

	inicio := time.Now()
	type res struct {
		v   *domain.Visita
		err error
	}
	hecho := make(chan res, 1)
	go func() {
		v, err := b.RegistrarVisitaConImagenes(context.Background(), entradaVisita(vid),
			[]app.ImagenUploadInput{foto(vid, p1, "bbbbbbbbbbbbbbbb", "P1-de-B"), foto(vid, p3, "bbbbbbbbbbbbbbbb", "P3-de-B")}, uuid.New())
		hecho <- res{v, err}
	}()
	e.proxy.soltarCommitTras(2 * time.Second) // la ventana de 2 s de antes
	esperarAterrizaje(t, e)
	r := <-hecho
	t.Logf("T19r2 B: err=%v tardó=%s", r.err, time.Since(inicio).Round(time.Millisecond))

	got := filasConArchivo(t, e, vid)
	kA1 := "visitas/" + vid.String() + "/" + p1.String() + "-aaaaaaaaaaaaaaaa.jpg"
	assert.Equal(t, kA1, got[p1], "P1 conserva la clave de A (A ganó la fila)")
	assert.Contains(t, got, p2, "P2, que B no traía, sigue adjunta")
	obj, err := e.disco.Get(context.Background(), got[p1])
	require.NoError(t, err)
	var buf bytes.Buffer
	_, _ = buf.ReadFrom(obj.Body)
	assert.Equal(t, "P1-de-A", buf.String(), "la fila de P1 sigue nombrando los bytes de A")
	if r.err == nil {
		assert.Contains(t, got, p3, "I3-foto: B respondió 2xx, P3 debe estar adjunta")
	}
	assert.False(t, e.disco.tiene("visitas/"+vid.String()+"/"+p1.String()+"-bbbbbbbbbbbbbbbb.jpg") && r.err == nil,
		"la copia de P1 de B, sin fila, se barre tras su commit")
}

// TestIntegracion_T19R2_ReparacionTardiaConReparacionConcurrente: la foto de
// una visita ya confirmada perdió su archivo. A la repara y su COMMIT se
// retiene 2 s; en la ventana B intenta la misma reparación por otra conexión.
// El UPDATE de B espera el bloqueo de A en Firebird real.
//
// Esperado: la fila nombra una clave con archivo, gane quien gane.
func TestIntegracion_T19R2_ReparacionTardiaConReparacionConcurrente(t *testing.T) {
	t.Parallel()
	e := nuevoEscenarioCommitTardio(t, false)
	b := servicioDirecto(e)
	vid, p1 := uuid.New(), uuid.New()
	borrarAlTerminar(t, e.directo, vid)

	k0 := "visitas/" + vid.String() + "/" + p1.String() + "-0000000000000000.jpg"
	_, err := b.RegistrarVisitaConImagenes(context.Background(), entradaVisita(vid),
		[]app.ImagenUploadInput{foto(vid, p1, "0000000000000000", "P1-original")}, uuid.New())
	require.NoError(t, err)
	require.NoError(t, e.disco.Delete(context.Background(), k0)) // el archivo se perdió
	require.False(t, e.disco.tiene(k0))

	_, errA := e.svc.RegistrarVisitaConImagenes(context.Background(), entradaVisita(vid),
		[]app.ImagenUploadInput{foto(vid, p1, "aaaaaaaaaaaaaaaa", "P1-reparada-A")}, uuid.New())
	require.Error(t, errA)
	require.True(t, e.proxy.retenido.Load(), "control: el proxy retuvo el op_commit de la reparación de A")

	inicio := time.Now()
	hecho := make(chan error, 1)
	go func() {
		_, err := b.RegistrarVisitaConImagenes(context.Background(), entradaVisita(vid),
			[]app.ImagenUploadInput{foto(vid, p1, "bbbbbbbbbbbbbbbb", "P1-reparada-B")}, uuid.New())
		hecho <- err
	}()
	e.proxy.soltarCommitTras(2 * time.Second) // la ventana de 2 s de antes
	esperarAterrizaje(t, e)
	errB := <-hecho
	t.Logf("T19r2 reparación B: err=%v tardó=%s", errB, time.Since(inicio).Round(time.Millisecond))

	got := filasConArchivo(t, e, vid)
	require.Contains(t, got, p1)
	t.Logf("T19r2 la fila nombra %s", got[p1])
	assert.NotEqual(t, k0, got[p1], "control: alguna reparación aterrizó")
}

// TestIntegracion_EVIS051_ImagenIDDeOtraVisitaNoRespondeExito era la prueba
// INVERTIDA del adversario (TestIntegracion_T19R2_DefectoEVIS051_ImagenIDDeOtraVisitaResponde2xxSinAdjuntarla,
// que MIDIÓ err=<nil> fotos=0 en Firebird 5.0.3 desechable).
//
// MSP_VISITAS_IMAGENES tiene la PK en ID sola (migración 000063). Si una
// petición de la visita V2 trae un id_<n> que ya es foto de V1, InsertImagen
// choca con la PK y devuelve domain.ErrImagenYaExiste. Antes attachAllImagenes
// lo absorbía como "otro intento ganó" y el servicio respondía éxito con V2
// SIN la foto; el teléfono la soltaba con el 2xx (spec §4.2-2). Ahora se
// relee la fila en ESA visita dentro de la transacción y, si no está ahí, la
// petición falla con domain.ErrImagenIDDeOtraVisita (409, capturado en la
// bandeja).
//
// Precondición SUPUESTA, no medida: que un cliente reutilice el UUID de una
// imagen en otra visita (el teléfono lo genera por foto en VisitImageEntity.ID).
func TestIntegracion_EVIS051_ImagenIDDeOtraVisitaNoRespondeExito(t *testing.T) {
	t.Parallel()
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		disco := &discoEnMemoria{blobs: map[string][]byte{}}
		repo := visitasfb.New(pool, outbound.ProductionClock{})
		svc := app.NewService(repo, outbound.ProductionClock{},
			app.WithImagenes(repo, disco, firebird.NewTxManager(pool.DB)))
		v1, v2, p := uuid.New(), uuid.New(), uuid.New()

		_, err := svc.RegistrarVisitaConImagenes(ctx, entradaVisita(v1),
			[]app.ImagenUploadInput{foto(v1, p, "1111111111111111", "foto-de-V1")}, uuid.New())
		require.NoError(t, err)
		control, err := repo.ListImagenes(ctx, v1)
		require.NoError(t, err)
		require.Len(t, control, 1, "control positivo: la foto sí quedó en V1")

		_, err = svc.RegistrarVisitaConImagenes(ctx, entradaVisita(v2),
			[]app.ImagenUploadInput{foto(v2, p, "2222222222222222", "foto-de-V2")}, uuid.New())
		enV2, lerr := repo.ListImagenes(ctx, v2)
		require.NoError(t, lerr)
		t.Logf("E-VIS-051 V2: err=%v fotos=%d", err, len(enV2))

		require.ErrorIs(t, err, domain.ErrImagenIDDeOtraVisita, "E-VIS-051: un id de otra visita no es éxito")
		assert.Empty(t, enV2)
		enV1, lerr := repo.ListImagenes(ctx, v1)
		require.NoError(t, lerr)
		require.Len(t, enV1, 1, "la foto de V1 no se toca")
		assert.True(t, disco.tiene(enV1[0].Storage().Key()), "y conserva su archivo")
	})
}
