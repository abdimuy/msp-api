//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package app_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// txQueReintenta hace de Repo.RunInTx (visitasfb, E-VIS-056): corre el
// closure, revierte el primer intento como si la estampa hubiera envejecido
// y lo corre otra vez; con agotar, revierte todos y responde
// ErrVisitaEscrituraReintentosAgotados.
type txQueReintenta struct {
	inner    *fakeTxRunner
	intentos int
	agotar   bool
}

var errEstampaViejaPrueba = errors.New("estampa vieja")

func (r *txQueReintenta) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	for {
		r.intentos++
		err := r.inner.RunInTx(ctx, func(ctx context.Context) error {
			if err := fn(ctx); err != nil {
				return err
			}
			if r.agotar || r.intentos == 1 {
				return errEstampaViejaPrueba // rollback del dueño de la transacción
			}
			return nil
		})
		if !errors.Is(err, errEstampaViejaPrueba) {
			return err
		}
		if r.intentos >= 3 {
			return domain.ErrVisitaEscrituraReintentosAgotados
		}
	}
}

// TestEVIS056_ReintentoDeLaTransaccionNoDuplicaFotosNiSaltaElInsert: el
// reintento que hace el dueño de la transacción corre el closure desde cero:
// vuelve a insertar la visita (el primer intento se revirtió) y no deja la
// foto adjunta dos veces en el agregado que se responde.
func TestEVIS056_ReintentoDeLaTransaccionNoDuplicaFotosNiSaltaElInsert(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	tx := &txQueReintenta{inner: f.tx}
	svc := app.NewService(f.repo, &fakeClock{t: fixedNow}, app.WithImagenes(f.imgRepo, f.store, tx))
	id, imgID := uuid.New(), uuid.New()

	v, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO")}, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, 2, tx.intentos)
	assert.Equal(t, 2, f.repo.insertCalls, "el segundo intento vuelve a insertar")
	require.Len(t, v.Imagenes(), 1, "E-VIS-056: la foto una sola vez")
	_, enBase := f.repo.byID[id]
	assert.True(t, enBase)
	assert.Len(t, f.imgRepo.porVisita[id], 1)
}

// Con una visita que ya existía (se agrega una foto nueva), el reintento
// tampoco la adjunta dos veces.
func TestEVIS056_ReintentoSobreVisitaExistenteNoDuplicaFotos(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id := uuid.New()
	_, err := f.svc.RegistrarVisita(context.Background(), imagenesInput(id), uuid.New())
	require.NoError(t, err)

	tx := &txQueReintenta{inner: f.tx}
	svc := app.NewService(f.repo, &fakeClock{t: fixedNow}, app.WithImagenes(f.imgRepo, f.store, tx))
	v, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, uuid.New(), "FOTO")}, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, 2, tx.intentos)
	require.Len(t, v.Imagenes(), 1)
}

// TestEVIS056_ReintentosAgotadosBorraSoloLasClavesDeEstaPeticion: agotar los
// intentos es un rollback PROPIO y cierto (ningún COMMIT se mandó), no un
// commit incierto: se borran las claves de esta petición y nada queda
// "conservado por commit incierto" (E-VIS-030 solo conserva con error de
// COMMIT).
func TestEVIS056_ReintentosAgotadosBorraSoloLasClavesDeEstaPeticion(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	ajena := "visitas/otra/ajena.jpg"
	f.store.blobs[ajena] = []byte("de otra visita")
	tx := &txQueReintenta{inner: f.tx, agotar: true}
	svc := app.NewService(f.repo, &fakeClock{t: fixedNow}, app.WithImagenes(f.imgRepo, f.store, tx))
	id, imgID := uuid.New(), uuid.New()
	in := upload(id, imgID, "FOTO")

	_, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{in}, uuid.New())
	require.ErrorIs(t, err, domain.ErrVisitaEscrituraReintentosAgotados)
	assert.Equal(t, 3, tx.intentos)
	assert.NotContains(t, f.store.blobs, in.StorageKey, "la clave de esta petición se borra")
	assert.Equal(t, []string{in.StorageKey}, f.store.deletedKeys, "solo esa")
	assert.Contains(t, f.store.blobs, ajena)
	assert.Equal(t, 0, svc.BlobsConservadosPorCommitIncierto(), "no es commit incierto")
	_, enBase := f.repo.byID[id]
	assert.False(t, enBase, "nada se confirmó")
}
