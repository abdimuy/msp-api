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
