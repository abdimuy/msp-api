//nolint:misspell // cobranza vocabulary is Spanish per project convention.
package app_test

// Reenvío de un pago que YA está en MSP_PAGOS_RECIBIDOS (el teléfono no
// recibió la respuesta y reintenta con el mismo UUID).
//
// E-COB-040: el reenvío no puede borrar ni sobrescribir el comprobante del
// pago original. La llave de almacenamiento es determinista
// (pagos/<pago>/<imagen>), así que el blob del reenvío y el del original son
// el MISMO archivo.
// E-COB-041: el reenvío devuelve el pago original aunque la venta ya no
// tenga saldo (el propio pago la saldó) o la fecha ya haya caducado: la
// réplica idempotente va ANTES de cualquier validación de negocio.
// E-COB-042: el 422 sobre una venta saldada se distingue del abono de más
// sin cambiar el código.

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/cobranza/app"
	"github.com/abdimuy/msp-api/internal/cobranza/domain"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// comprobanteEstable is the phone's shape: a stable id_<n> and therefore a
// deterministic key shared by every resend of the same pago.
func comprobanteEstable(pagoID, imagenID uuid.UUID, payload []byte) app.ImagenUploadInput {
	return app.ImagenUploadInput{
		ImagenID:    imagenID,
		StorageKind: domain.StorageKindFilesystem,
		StorageKey:  "pagos/" + pagoID.String() + "/" + imagenID.String() + ".pdf",
		Mime:        domain.MimePDF,
		SizeBytes:   int64(len(payload)),
		Body:        bytes.NewReader(payload),
	}
}

func TestCrearPagoConImagenes_E_COB_040_ReenvioConElMismoComprobante_NoTocaElBlobOriginal(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	saldos := seedCargoSaldo(t)
	pagos := newFakePagosRecibidosRepo()
	imagenes := newFakePagosImagenesRepo()
	store := newFakeStorageProvider()
	svc := newCrearConImagenesSvc(t, now, saldos, pagos, imagenes, store, nil, nil)

	in := baseCrearInput(now)
	imgID := uuid.New()
	original := []byte("%PDF-1.4 original")
	first, err := svc.CrearPagoConImagenes(context.Background(), in,
		[]app.ImagenUploadInput{comprobanteEstable(in.ID, imgID, original)}, uuid.New())
	require.NoError(t, err)
	key := "pagos/" + in.ID.String() + "/" + imgID.String() + ".pdf"
	require.Equal(t, original, store.objects[key], "control: el primer envío dejó el comprobante")

	second, err := svc.CrearPagoConImagenes(context.Background(), in,
		[]app.ImagenUploadInput{comprobanteEstable(in.ID, imgID, []byte("%PDF-1.4 reenvio"))}, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, first.ID(), second.ID(), "devuelve el pago original")
	assert.Equal(t, original, store.objects[key], "el archivo del original sigue, sin sobrescribir")
	assert.Equal(t, 1, store.storeCalls, "el reenvío no escribe ningún blob")
	assert.Equal(t, 0, store.deleteCalls, "el reenvío no borra ningún blob")
	assert.Len(t, imagenes.images, 1)
}

// carreraPagosRepo hides the pago from the first FindByID: the replay's
// pre-check misses (the other request has not committed yet) and the
// duplicate is discovered by the INSERT inside the transaction.
type carreraPagosRepo struct {
	*fakePagosRecibidosRepo

	ocultas int
}

func (r *carreraPagosRepo) FindByID(ctx context.Context, id uuid.UUID) (*domain.PagoRecibido, error) {
	if r.ocultas > 0 {
		r.ocultas--
		return nil, domain.ErrPagoNoEncontrado
	}
	return r.fakePagosRecibidosRepo.FindByID(ctx, id)
}

func TestCrearPagoConImagenes_E_COB_040_ReplayEnCarrera_NoBorraLaClaveQueTieneFila(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	saldos := seedCargoSaldo(t)
	base := newFakePagosRecibidosRepo()
	imagenes := newFakePagosImagenesRepo()
	store := newFakeStorageProvider()
	svc := newCrearConImagenesSvc(t, now, saldos, base, imagenes, store, nil, nil)

	in := baseCrearInput(now)
	imgID := uuid.New()
	key := "pagos/" + in.ID.String() + "/" + imgID.String() + ".pdf"
	_, err := svc.CrearPagoConImagenes(context.Background(), in,
		[]app.ImagenUploadInput{comprobanteEstable(in.ID, imgID, []byte("%PDF-1.4 a"))}, uuid.New())
	require.NoError(t, err)

	carrera := &carreraPagosRepo{fakePagosRecibidosRepo: base, ocultas: 1}
	svc2 := app.NewService(saldos, newFakePagosRepo(), nil, fixedClock{T: now}, carrera, imagenes,
		&fakeMicrosipPagoWriter{result: validWriterResult()}, store, nil, fakeTxRunner{})

	otraImg := uuid.New()
	otraKey := "pagos/" + in.ID.String() + "/" + otraImg.String() + ".pdf"
	got, err := svc2.CrearPagoConImagenes(context.Background(), in, []app.ImagenUploadInput{
		comprobanteEstable(in.ID, imgID, []byte("%PDF-1.4 b")),
		comprobanteEstable(in.ID, otraImg, []byte("%PDF-1.4 c")),
	}, uuid.New())
	require.NoError(t, err)
	require.NotNil(t, got)
	_, sigue := store.objects[key]
	assert.True(t, sigue, "la clave que nombra una fila confirmada no se borra")
	_, huerfano := store.objects[otraKey]
	assert.False(t, huerfano, "control positivo: la clave sin fila sí se limpia")
}

func TestCrearPagoConImagenes_E_COB_040_FalloDeUnComprobanteEnElReenvio_NoBorraLosQueTienenFila(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	saldos := seedCargoSaldo(t)
	base := newFakePagosRecibidosRepo()
	imagenes := newFakePagosImagenesRepo()
	store := newFakeStorageProvider()
	svc := newCrearConImagenesSvc(t, now, saldos, base, imagenes, store, nil, nil)

	in := baseCrearInput(now)
	imgID := uuid.New()
	key := "pagos/" + in.ID.String() + "/" + imgID.String() + ".pdf"
	_, err := svc.CrearPagoConImagenes(context.Background(), in,
		[]app.ImagenUploadInput{comprobanteEstable(in.ID, imgID, []byte("%PDF-1.4 a"))}, uuid.New())
	require.NoError(t, err)

	// En carrera: el pre-check no ve el pago, el primer blob se escribe y el
	// segundo comprobante es inválido, así que la ruta es la de error.
	carrera := &carreraPagosRepo{fakePagosRecibidosRepo: base, ocultas: 1}
	svc2 := app.NewService(saldos, newFakePagosRepo(), nil, fixedClock{T: now}, carrera, imagenes,
		&fakeMicrosipPagoWriter{result: validWriterResult()}, store, nil, fakeTxRunner{})
	malo := comprobanteEstable(in.ID, uuid.New(), []byte("x"))
	malo.StorageKey = "../fuera"
	_, err = svc2.CrearPagoConImagenes(context.Background(), in, []app.ImagenUploadInput{
		comprobanteEstable(in.ID, imgID, []byte("%PDF-1.4 b")), malo,
	}, uuid.New())
	require.Error(t, err)
	_, sigue := store.objects[key]
	assert.True(t, sigue, "un error del reenvío no borra el comprobante que ya tiene fila")
}

func TestCrearPagoConImagenes_E_COB_041_ReintentoDelPagoQueSaldo_DevuelveElOriginal(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	saldos := seedCargoSaldo(t)
	pagos := newFakePagosRecibidosRepo()
	svc := newCrearConImagenesSvc(t, now, saldos, pagos, newFakePagosImagenesRepo(), newFakeStorageProvider(), nil, nil)

	in := baseCrearInput(now)
	in.Importe = decimal.NewFromInt(5000)
	first, err := svc.CrearPagoConImagenes(context.Background(), in, nil, uuid.New())
	require.NoError(t, err)

	// El pago saldó la venta: Microsip deja el saldo en cero.
	s := makeSaldoForCargo(5000, decimal.Zero, false)
	saldos.byCargo[5000] = &s

	second, err := svc.CrearPagoConImagenes(context.Background(), in, nil, uuid.New())
	require.NoError(t, err, "el reintento de un pago aplicado es réplica, no 422")
	assert.Equal(t, first.ID(), second.ID())
	assert.Len(t, pagos.rows, 1)

	// Control positivo: OTRO pago sobre la venta saldada sí se rechaza.
	otro := in
	otro.ID = uuid.New()
	_, err = svc.CrearPagoConImagenes(context.Background(), otro, nil, uuid.New())
	require.ErrorIs(t, err, domain.ErrPagoSaldoInsuficiente)
}

func TestCrearPagoConImagenes_E_COB_041_ReintentoTardio_DevuelveElOriginalAunqueLaFechaCaduco(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	saldos := seedCargoSaldo(t)
	pagos := newFakePagosRecibidosRepo()
	svc := newCrearConImagenesSvc(t, now, saldos, pagos, newFakePagosImagenesRepo(), newFakeStorageProvider(), nil, nil)
	in := baseCrearInput(now)
	first, err := svc.CrearPagoConImagenes(context.Background(), in, nil, uuid.New())
	require.NoError(t, err)

	tarde := newCrearConImagenesSvc(t, now.Add(400*24*time.Hour), saldos, pagos,
		newFakePagosImagenesRepo(), newFakeStorageProvider(), nil, nil)
	second, err := tarde.CrearPagoConImagenes(context.Background(), in, nil, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, first.ID(), second.ID())

	// Control positivo: un pago NUEVO con esa fecha sí se rechaza.
	otro := in
	otro.ID = uuid.New()
	_, err = tarde.CrearPagoConImagenes(context.Background(), otro, nil, uuid.New())
	require.ErrorIs(t, err, domain.ErrPagoFechaMuyAntigua)
}

func TestCrearPagoConImagenes_E_COB_041_LookupIndeterminado_NoEscribe(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	pagos := newFakePagosRecibidosRepo()
	pagos.findErr = errors.New("pool envenenado")
	store := newFakeStorageProvider()
	svc := newCrearConImagenesSvc(t, now, seedCargoSaldo(t), pagos, newFakePagosImagenesRepo(), store, nil, nil)
	in := baseCrearInput(now)

	_, err := svc.CrearPagoConImagenes(context.Background(), in,
		[]app.ImagenUploadInput{comprobanteEstable(in.ID, uuid.New(), []byte("%PDF"))}, uuid.New())
	require.Error(t, err)
	assert.Empty(t, pagos.rows, "una respuesta indeterminada no se lee como 'no existe'")
	assert.Equal(t, 0, store.storeCalls)
}

func motivo(err error) string {
	var ae *apperror.Error
	if !errors.As(err, &ae) {
		return ""
	}
	m, _ := ae.Fields[domain.CampoMotivo].(string)
	return m
}

func TestCrearPagoConImagenes_E_COB_042_VentaSaldada_MismoCodigoConMotivo(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)

	saldada := newFakeSaldosRepo()
	s0 := makeSaldoForCargo(5000, decimal.Zero, false)
	saldada.byCargo[5000] = &s0
	svc := newCrearConImagenesSvc(t, now, saldada, newFakePagosRecibidosRepo(), newFakePagosImagenesRepo(), newFakeStorageProvider(), nil, nil)
	_, err := svc.CrearPagoConImagenes(context.Background(), baseCrearInput(now), nil, uuid.New())
	require.ErrorIs(t, err, domain.ErrPagoSaldoInsuficiente, "el código no cambia: el teléfono lo reconoce")
	assert.Equal(t, domain.MotivoVentaSaldada, motivo(err))

	// Control positivo: con saldo, un abono de más NO dice venta saldada.
	poco := newFakeSaldosRepo()
	s1 := makeSaldoForCargo(5000, decimal.NewFromInt(100), false)
	poco.byCargo[5000] = &s1
	svc2 := newCrearConImagenesSvc(t, now, poco, newFakePagosRecibidosRepo(), newFakePagosImagenesRepo(), newFakeStorageProvider(), nil, nil)
	_, err = svc2.CrearPagoConImagenes(context.Background(), baseCrearInput(now), nil, uuid.New())
	require.ErrorIs(t, err, domain.ErrPagoSaldoInsuficiente)
	assert.Empty(t, motivo(err))
}

// Guarda el mutante C8 de la compuerta DESPUÉS (2026-10-20): si las filas no
// se pueden leer, la limpieza no borra NADA — ni la llave con fila ni la otra.
func TestCrearPagoConImagenes_E_COB_040_LecturaDeFilasFalla_NoBorraNingunBlob(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	saldos := seedCargoSaldo(t)
	base := newFakePagosRecibidosRepo()
	imagenes := newFakePagosImagenesRepo()
	store := newFakeStorageProvider()
	svc := newCrearConImagenesSvc(t, now, saldos, base, imagenes, store, nil, nil)

	in := baseCrearInput(now)
	imgID := uuid.New()
	_, err := svc.CrearPagoConImagenes(context.Background(), in,
		[]app.ImagenUploadInput{comprobanteEstable(in.ID, imgID, []byte("%PDF-1.4 a"))}, uuid.New())
	require.NoError(t, err)

	imagenes.listErr = errors.New("pool envenenado")
	carrera := &carreraPagosRepo{fakePagosRecibidosRepo: base, ocultas: 1}
	svc2 := app.NewService(saldos, newFakePagosRepo(), nil, fixedClock{T: now}, carrera, imagenes,
		&fakeMicrosipPagoWriter{result: validWriterResult()}, store, nil, fakeTxRunner{})
	malo := comprobanteEstable(in.ID, uuid.New(), []byte("x"))
	malo.StorageKey = "../fuera"
	_, err = svc2.CrearPagoConImagenes(context.Background(), in, []app.ImagenUploadInput{
		comprobanteEstable(in.ID, imgID, []byte("%PDF-1.4 b")), malo,
	}, uuid.New())
	require.Error(t, err)
	assert.Equal(t, 0, store.deleteCalls, "sin poder leer las filas no se borra ningún blob")
}

// E-COB-043: mismo UUID con OTRO cliente no es la misma captura. Decisión 4
// del dueño (2026-10-20): sólo se compara el cliente. 409 pago_id_en_uso
// (no 422 de validación, no 200 con el original), sin tocar blobs ni Microsip.
func TestCrearPagoConImagenes_E_COB_043_MismoUUIDOtroCliente_PagoIDEnUso(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	saldos := seedCargoSaldo(t)
	pagos := newFakePagosRecibidosRepo()
	store := newFakeStorageProvider()
	writer := &fakeMicrosipPagoWriter{result: validWriterResult()}
	svc := newCrearConImagenesSvc(t, now, saldos, pagos, newFakePagosImagenesRepo(), store, nil, writer)

	in := baseCrearInput(now)
	_, err := svc.CrearPagoConImagenes(context.Background(), in, nil, uuid.New())
	require.NoError(t, err)

	otro := in
	otro.ClienteID = in.ClienteID + 1
	_, err = svc.CrearPagoConImagenes(context.Background(), otro,
		[]app.ImagenUploadInput{comprobanteEstable(in.ID, uuid.New(), []byte("%PDF"))}, uuid.New())
	require.ErrorIs(t, err, domain.ErrPagoIDEnUso)
	var ae *apperror.Error
	require.ErrorAs(t, err, &ae)
	assert.Equal(t, apperror.KindConflict, ae.Kind, "no es un 422 de validación")
	assert.Equal(t, 0, store.storeCalls)
	assert.Len(t, pagos.rows, 1)
	assert.Equal(t, 1, writer.callCount, "Microsip no se toca")

	// Control positivo: mismo cliente con otro importe sigue siendo réplica.
	mismo := in
	mismo.Importe = decimal.NewFromInt(999999)
	got, err := svc.CrearPagoConImagenes(context.Background(), mismo, nil, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, in.ID, got.ID())
}

// E-COB-043 en carrera: el pre-check no ve el pago y el duplicado lo descubre
// el INSERT; con otro cliente tampoco se devuelve el original.
func TestCrearPagoConImagenes_E_COB_043_EnCarreraOtroCliente_PagoIDEnUso(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 5, 15, 12, 0, 0, 0, time.UTC)
	saldos := seedCargoSaldo(t)
	base := newFakePagosRecibidosRepo()
	imagenes := newFakePagosImagenesRepo()
	store := newFakeStorageProvider()
	svc := newCrearConImagenesSvc(t, now, saldos, base, imagenes, store, nil, nil)
	in := baseCrearInput(now)
	_, err := svc.CrearPagoConImagenes(context.Background(), in, nil, uuid.New())
	require.NoError(t, err)

	carrera := &carreraPagosRepo{fakePagosRecibidosRepo: base, ocultas: 1}
	svc2 := app.NewService(saldos, newFakePagosRepo(), nil, fixedClock{T: now}, carrera, imagenes,
		&fakeMicrosipPagoWriter{result: validWriterResult()}, store, nil, fakeTxRunner{})
	otro := in
	otro.ClienteID = in.ClienteID + 1
	_, err = svc2.CrearPagoConImagenes(context.Background(), otro, nil, uuid.New())
	require.ErrorIs(t, err, domain.ErrPagoIDEnUso)

	// Control positivo: en la misma carrera, el mismo cliente es réplica.
	carrera.ocultas = 1
	got, err := svc2.CrearPagoConImagenes(context.Background(), in, nil, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, in.ID, got.ID())
}
