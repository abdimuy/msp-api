package app_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// Pruebas que matan los mutantes vivos de gremlins en internal/visitas/app
// (P1 Tarea 17, E-APP-076). El código ya era correcto: faltaba la prueba.

// visitaConUnaFoto deja en los fakes una visita con una foto, para que el
// camino de lectura llegue hasta el storage.
func visitaConUnaFoto(t *testing.T) (*fakeVisitasRepo, *fakeImagenesRepo, uuid.UUID, *domain.Imagen) {
	t.Helper()
	repo := newFakeVisitasRepo()
	imgs := newFakeImagenesRepo()
	in := validInput()
	_, err := app.NewService(repo, &fakeClock{t: fixedNow}).RegistrarVisita(context.Background(), in, uuid.New())
	require.NoError(t, err)
	img := imagenDe(t, in.ID)
	imgs.porVisita[in.ID] = []*domain.Imagen{img}
	return repo, imgs, in.ID, img
}

func esErrorDeConfiguracion(t *testing.T, err error) {
	t.Helper()
	var ae *apperror.Error
	require.ErrorAs(t, err, &ae)
	assert.Equal(t, "visitas_imagenes_no_configuradas", ae.Code)
}

// Mata INVERT_LOGICAL en imagenes_visita.go:43: con imágenes y sin storage
// el `&&` dejaba pasar y s.storage.Get entraba en pánico.
func TestEAPP076_ObtenerImagenVisita_SinStorageEsErrorDeConfiguracion(t *testing.T) {
	t.Parallel()
	repo, imgs, id, img := visitaConUnaFoto(t)
	svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgs, nil, &fakeTxRunner{}))
	var err error
	require.NotPanics(t, func() { _, err = svc.ObtenerImagenVisita(context.Background(), id, img.ID()) })
	esErrorDeConfiguracion(t, err)
}

// Mata INVERT_LOGICAL en obtener_visita.go:80: sin storage no se puede
// probar el archivo de cada foto; nunca se lista ni se entra en pánico.
func TestEAPP076_ObtenerVisitaConImagenIDs_SinStorageEsErrorDeConfiguracion(t *testing.T) {
	t.Parallel()
	repo, imgs, id, _ := visitaConUnaFoto(t)
	svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgs, nil, &fakeTxRunner{}))
	var (
		ids []uuid.UUID
		err error
	)
	require.NotPanics(t, func() { _, ids, err = svc.ObtenerVisitaConImagenIDs(context.Background(), id) })
	esErrorDeConfiguracion(t, err)
	assert.Nil(t, ids)
}

// Cubre el camino de error del blob (imagenes_visita.go:52-56, sin cubrir):
// un error cualquiera se envuelve como interno; un apperror pasa tal cual.
func TestEAPP076_ObtenerImagenVisita_ErrorDelBlob(t *testing.T) {
	t.Parallel()
	repo, imgs, id, img := visitaConUnaFoto(t)
	store := newFakeStorage() // sin el blob: Get devuelve errNotFoundBlob (no es apperror)
	svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgs, store, &fakeTxRunner{}))
	_, err := svc.ObtenerImagenVisita(context.Background(), id, img.ID())
	var ae *apperror.Error
	require.ErrorAs(t, err, &ae)
	assert.Equal(t, "visita_imagen_blob_error", ae.Code)
	require.ErrorIs(t, err, errNotFoundBlob, "conserva la causa")

	propio := apperror.NewNotFound("blob_ausente", "no está")
	svc2 := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgs, &storageQueFalla{fakeStorage: store, err: propio}, &fakeTxRunner{}))
	_, err = svc2.ObtenerImagenVisita(context.Background(), id, img.ID())
	require.ErrorAs(t, err, &ae)
	assert.Equal(t, "blob_ausente", ae.Code, "un apperror del storage pasa sin envolver")
}

// storageQueFalla es fakeStorage con un Get que siempre devuelve err.
type storageQueFalla struct {
	*fakeStorage
	err error
}

func (s *storageQueFalla) Get(context.Context, string) (outbound.StorageObject, error) {
	return outbound.StorageObject{}, s.err
}
