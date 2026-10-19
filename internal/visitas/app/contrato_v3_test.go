//nolint:misspell // vocabulario español por convención del proyecto.
package app_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas"
	"github.com/abdimuy/msp-api/internal/visitas/app"
)

// VisitasExistentesConDetalle (GET /visitas/by-ids?detalle=1, spec §5.2.4):
// solo los ids que existen, ordenados como texto, cada uno con sus bloques y
// sus fotos confirmadas.
func TestVisitasExistentesConDetalle_ConBloquesYFotos(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	ctx := context.Background()
	conPromesa := uuid.MustParse("ffffffff-0000-4000-8000-000000000001")
	conFoto := uuid.MustParse("00000000-0000-4000-8000-000000000002")
	foto := uuid.New()

	_, err := f.svc.RegistrarVisita(ctx, inputConPromesa(conPromesa, "2026-10-20"), uuid.New())
	require.NoError(t, err)
	_, err = f.svc.RegistrarVisitaConImagenes(ctx, imagenesInput(conFoto),
		[]app.ImagenUploadInput{upload(conFoto, foto, "jpeg")}, uuid.New())
	require.NoError(t, err)

	got, err := f.svc.VisitasExistentesConDetalle(ctx, []uuid.UUID{conPromesa, uuid.New(), conFoto})
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, conFoto, got[0].Visita.ID(), "orden por id como texto")
	assert.Equal(t, []uuid.UUID{foto}, got[0].ImagenIDs)
	assert.Nil(t, got[0].Visita.Promesa())
	assert.Equal(t, conPromesa, got[1].Visita.ID())
	require.NotNil(t, got[1].Visita.Promesa())
	assert.Equal(t, "2026-10-20", got[1].Visita.Promesa().Fecha().String())
	assert.Empty(t, got[1].ImagenIDs)
}

func TestVisitasExistentesConDetalle_SinIDsEsVacio(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	got, err := f.svc.VisitasExistentesConDetalle(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, got)
}

// AgendaDeZona: la firma del acuerdo con el documento 1 existe desde la Tarea
// 8; un servicio sin el repositorio de la agenda (Tarea 11, WithAgenda)
// responde un error de configuración (nunca una lista vacía, que se leería
// como "sin compromisos").
func TestAgendaDeZona_SinRepositorioEsErrorDeConfiguracion(t *testing.T) {
	t.Parallel()

	var r visitas.AgendaReader = app.NewService(newFakeVisitasRepo(), &fakeClock{t: fixedNow})
	got, err := r.AgendaDeZona(context.Background(), 7, "2026-10-18")
	require.ErrorIs(t, err, app.ErrAgendaNoConfigurada)
	assert.Nil(t, got)
}
