//nolint:misspell // ventas vocabulary is Spanish (imagenes, reenvío) per convention.
package app_test

// Reenvío de una venta local que YA está en MSP_VENTAS (el teléfono no
// recibió la respuesta, o la llave de MSP_IDEMPOTENCY_KEYS caducó a las 24 h,
// y reintenta con el mismo LOCAL_SALE_ID).
//
// E-VEN-011: el reenvío devuelve la venta original sin escribir ni borrar
// blobs. Las llaves son deterministas cuando el teléfono manda id_<n>
// (ventas/<venta>/<imagen>), así que el blob del reenvío ES el del original.
// E-VEN-012: el mismo id con OTRO cliente no se da por la misma venta: 409
// venta_id_en_uso, también sin tocar blobs, para que el teléfono haga su GET
// y compare el cliente (decisión 4 del dueño, 2026-10-20).

import (
	"bytes"
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/ventas/app"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
)

func evidenciaEstable(ventaID, imagenID uuid.UUID, payload []byte) app.ImagenUploadInput {
	return app.ImagenUploadInput{
		ImagenID:    imagenID,
		StorageKind: string(domain.StorageKindFilesystem),
		StorageKey:  "ventas/" + ventaID.String() + "/" + imagenID.String() + ".jpg",
		Mime:        domain.MimeJPEG,
		SizeBytes:   int64(len(payload)),
		Body:        bytes.NewReader(payload),
	}
}

func TestCrearVentaConImagenes_E_VEN_011_Reenvio_DevuelveLaOriginalSinTocarBlobs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	in := validContadoInput()
	imgID := uuid.New()
	key := "ventas/" + in.ID.String() + "/" + imgID.String() + ".jpg"

	first, err := h.svc.CrearVentaConImagenes(t.Context(), in,
		[]app.ImagenUploadInput{evidenciaEstable(in.ID, imgID, []byte("original"))}, uuid.New())
	require.NoError(t, err)
	require.True(t, h.storage.has(key), "control: el primer envío dejó la evidencia")
	eventos := len(h.outbox.eventTypes())

	second, err := h.svc.CrearVentaConImagenes(t.Context(), in,
		[]app.ImagenUploadInput{evidenciaEstable(in.ID, imgID, []byte("reenvio"))}, uuid.New())
	require.NoError(t, err, "un reenvío de la misma venta no es error")
	assert.Equal(t, first.ID(), second.ID())
	assert.Equal(t, 1, h.ventas.SaveCalls, "no se inserta otra vez")
	assert.Equal(t, 1, h.storage.StoreCalls, "el reenvío no escribe blobs")
	assert.Equal(t, 0, h.storage.DeleteCalls, "el reenvío no borra blobs")
	assert.Equal(t, []byte("original"), h.storage.blobs[key], "la evidencia original intacta")
	assert.Len(t, h.outbox.eventTypes(), eventos, "no se emite VentaCreada dos veces")
}

func TestCrearVentaConImagenes_E_VEN_012_MismoIDOtroCliente_ConflictoSinTocarBlobs(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	in := validContadoInput()
	imgID := uuid.New()
	key := "ventas/" + in.ID.String() + "/" + imgID.String() + ".jpg"
	_, err := h.svc.CrearVentaConImagenes(t.Context(), in,
		[]app.ImagenUploadInput{evidenciaEstable(in.ID, imgID, []byte("original"))}, uuid.New())
	require.NoError(t, err)

	otro := in
	clienteID := 7
	otro.ClienteID = &clienteID
	_, err = h.svc.CrearVentaConImagenes(t.Context(), otro,
		[]app.ImagenUploadInput{evidenciaEstable(in.ID, imgID, []byte("reenvio"))}, uuid.New())
	require.ErrorIs(t, err, domain.ErrVentaIDEnUso)
	assert.Equal(t, 1, h.storage.StoreCalls)
	assert.Equal(t, 0, h.storage.DeleteCalls)
	assert.Equal(t, []byte("original"), h.storage.blobs[key])
}

func TestCrearVentaConImagenes_E_VEN_011_LookupIndeterminado_NoEscribe(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	h.ventas.FindErr = errors.New("pool envenenado")
	in := validContadoInput()
	_, err := h.svc.CrearVentaConImagenes(t.Context(), in,
		[]app.ImagenUploadInput{evidenciaEstable(in.ID, uuid.New(), []byte("x"))}, uuid.New())
	require.Error(t, err)
	assert.Zero(t, h.ventas.SaveCalls)
	assert.Zero(t, h.storage.StoreCalls)
}

// carreraVentaRepo hides the venta from the first FindByID: the pre-check
// misses (the other request has not committed yet) and the duplicate is
// discovered by Save.
type carreraVentaRepo struct {
	*fakeVentaRepo

	ocultas int
}

func (r *carreraVentaRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Venta, error) {
	if r.ocultas > 0 {
		r.ocultas--
		return nil, domain.ErrVentaNotFound
	}
	return r.fakeVentaRepo.FindByID(ctx, id)
}

func TestCrearVentaConImagenes_E_VEN_011_ReenvioEnCarrera_NoBorraLaClaveQueTieneFila(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	in := validContadoInput()
	imgID := uuid.New()
	key := "ventas/" + in.ID.String() + "/" + imgID.String() + ".jpg"
	_, err := h.svc.CrearVentaConImagenes(t.Context(), in,
		[]app.ImagenUploadInput{evidenciaEstable(in.ID, imgID, []byte("original"))}, uuid.New())
	require.NoError(t, err)

	carrera := &carreraVentaRepo{fakeVentaRepo: h.ventas, ocultas: 1}
	svc := app.NewService(carrera, nil, nil, h.storage, h.clock, h.outbox, h.imageProc, nil, nil, nil, nil)
	otraImg := uuid.New()
	otraKey := "ventas/" + in.ID.String() + "/" + otraImg.String() + ".jpg"
	got, err := svc.CrearVentaConImagenes(t.Context(), in, []app.ImagenUploadInput{
		evidenciaEstable(in.ID, imgID, []byte("reenvio")),
		evidenciaEstable(in.ID, otraImg, []byte("nueva")),
	}, uuid.New())
	require.NoError(t, err, "el duplicado que descubre Save también es réplica")
	assert.Equal(t, in.ID, got.ID())
	assert.Equal(t, 2, h.ventas.SaveCalls, "control: sí llegó a Save (la carrera es real)")
	assert.True(t, h.storage.has(key), "la clave que nombra una fila confirmada no se borra")
	assert.False(t, h.storage.has(otraKey), "control positivo: la clave sin fila sí se limpia")
}

// fallaTrasPrimeraVentaRepo answers the pre-check with "not found" and fails
// every later FindByID: the cleanup cannot read the rows.
type fallaTrasPrimeraVentaRepo struct {
	*fakeVentaRepo

	llamadas int
}

func (r *fallaTrasPrimeraVentaRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.Venta, error) {
	r.llamadas++
	if r.llamadas == 1 {
		return nil, domain.ErrVentaNotFound
	}
	return nil, errors.New("pool envenenado")
}

// Guarda el mutante V6 de la compuerta DESPUÉS (2026-10-20).
func TestCrearVentaConImagenes_E_VEN_011_LecturaDeFilasFalla_NoBorraNingunBlob(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	repo := &fallaTrasPrimeraVentaRepo{fakeVentaRepo: h.ventas}
	svc := app.NewService(repo, nil, nil, h.storage, h.clock, h.outbox, h.imageProc, nil, nil, nil, nil)
	in := validContadoInput()
	malo := evidenciaEstable(in.ID, uuid.New(), []byte("x"))
	malo.StorageKey = "../fuera"
	_, err := svc.CrearVentaConImagenes(t.Context(), in, []app.ImagenUploadInput{
		evidenciaEstable(in.ID, uuid.New(), []byte("a")), malo,
	}, uuid.New())
	require.Error(t, err)
	require.Equal(t, 1, h.storage.StoreCalls, "control: sí se escribió un blob antes del fallo")
	assert.Zero(t, h.storage.DeleteCalls, "sin poder leer las filas no se borra ningún blob")
}

// E-VEN-013: el teléfono capturó la venta SIN cliente (cliente nuevo) y la
// oficina le asignó CLIENTE_ID al aplicarla. El reenvío del mismo cuerpo es
// llegada, no "otro cliente" (antes: 409 venta_id_en_uso falso, compuerta
// DESPUÉS 2026-10-20 punto 4).
func TestCrearVentaConImagenes_E_VEN_013_CapturaSinCliente_OficinaAsigno_EsLlegada(t *testing.T) {
	t.Parallel()
	h := newHarness(t)
	in := validContadoInput()
	first, err := h.svc.CrearVentaConImagenes(t.Context(), in,
		[]app.ImagenUploadInput{evidenciaEstable(in.ID, uuid.New(), []byte("a"))}, uuid.New())
	require.NoError(t, err)
	require.NoError(t, first.AsignarClienteMicrosip(9, uuid.New()), "la oficina aplica y asigna cliente")

	got, err := h.svc.CrearVentaConImagenes(t.Context(), in,
		[]app.ImagenUploadInput{evidenciaEstable(in.ID, uuid.New(), []byte("b"))}, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, in.ID, got.ID())

	// Control positivo: si el teléfono SÍ mandó cliente y es otro, sigue 409.
	otro := in
	siete := 7
	otro.ClienteID = &siete
	_, err = h.svc.CrearVentaConImagenes(t.Context(), otro,
		[]app.ImagenUploadInput{evidenciaEstable(in.ID, uuid.New(), []byte("c"))}, uuid.New())
	require.ErrorIs(t, err, domain.ErrVentaIDEnUso)
}
