package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/config"
	"github.com/abdimuy/msp-api/internal/config/app"
	configdomain "github.com/abdimuy/msp-api/internal/config/domain"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// El servicio satisface el contrato que consume desempeno.
var _ config.ZonasExcluidasDesempenoReader = (*app.Service)(nil)

func servicioZonasExcluidas(ahora time.Time) (*app.Service, *fakeZonasExcluidas, *fakeCatalogoReader) {
	catalogo := newFakeCatalogoReader()
	zonas := newFakeZonasExcluidas()
	svc := app.NewService(newFakeConfigRepo(), catalogo, &fakeUsuariosReader{}, catalogo, catalogo,
		zonas, func() time.Time { return ahora })
	return svc, zonas, catalogo
}

func TestExcluirZonaDesempeno_ZonaInexistente(t *testing.T) {
	t.Parallel()
	svc, zonas, _ := servicioZonasExcluidas(time.Now())
	_, err := svc.ExcluirZonaDesempeno(context.Background(), 23301, uuid.New())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "zona_no_existe")
	assert.Empty(t, zonas.agregarCalls, "no se escribe una zona que no existe")
}

func TestExcluirZonaDesempeno_UsaElRelojYElAdministrador(t *testing.T) {
	t.Parallel()
	ahora := time.Date(2026, 10, 16, 15, 0, 0, 0, time.UTC)
	svc, zonas, catalogo := servicioZonasExcluidas(ahora)
	catalogo.zonasExistentes[23301] = true
	por := uuid.New()

	z, err := svc.ExcluirZonaDesempeno(context.Background(), 23301, por)
	require.NoError(t, err)
	require.Len(t, zonas.agregarCalls, 1)
	assert.Equal(t, 23301, zonas.agregarCalls[0].ZonaID)
	assert.Equal(t, ahora, zonas.agregarCalls[0].CreatedAt)
	assert.Equal(t, por, zonas.agregarCalls[0].CreatedBy)
	assert.Equal(t, 23301, z.ZonaID)
}

// Dos PUT simultáneos pueden leer COUNT=0 los dos; el segundo insert choca con
// la PK. Eso es éxito idempotente, no un 409.
func TestExcluirZonaDesempeno_ViolacionDePKEsExitoIdempotente(t *testing.T) {
	t.Parallel()
	svc, zonas, catalogo := servicioZonasExcluidas(time.Now())
	catalogo.zonasExistentes[23301] = true
	zonas.agregarErr = apperror.NewConflict("firebird_unique_violation", "ya existe")

	z, err := svc.ExcluirZonaDesempeno(context.Background(), 23301, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, 23301, z.ZonaID)
}

func TestExcluirZonaDesempeno_OtroErrorDelRepoSePropaga(t *testing.T) {
	t.Parallel()
	svc, zonas, catalogo := servicioZonasExcluidas(time.Now())
	catalogo.zonasExistentes[23301] = true
	zonas.agregarErr = apperror.NewConflict("otro_conflicto", "no es la PK")

	_, err := svc.ExcluirZonaDesempeno(context.Background(), 23301, uuid.New())
	require.Error(t, err)
}

func TestZonasExcluidasDesempeno_AscendenteAunqueElRepoDesordene(t *testing.T) {
	t.Parallel()
	svc, zonas, _ := servicioZonasExcluidas(time.Now())
	zonas.filas = []configdomain.ZonaExcluidaDesempeno{{ZonaID: 30}, {ZonaID: 5}, {ZonaID: 23301}}
	got, err := svc.ZonasExcluidasDesempeno(context.Background())
	require.NoError(t, err)
	assert.Equal(t, []int{5, 30, 23301}, got)
}

func TestZonasExcluidasDesempeno_SinFilasEsListaVacia(t *testing.T) {
	t.Parallel()
	svc, _, _ := servicioZonasExcluidas(time.Now())
	got, err := svc.ZonasExcluidasDesempeno(context.Background())
	require.NoError(t, err)
	assert.NotNil(t, got)
	assert.Empty(t, got)
}

func TestQuitarZonaExcluidaDesempeno_Delega(t *testing.T) {
	t.Parallel()
	svc, zonas, _ := servicioZonasExcluidas(time.Now())
	require.NoError(t, svc.QuitarZonaExcluidaDesempeno(context.Background(), 23301))
	assert.Equal(t, []int{23301}, zonas.quitarCalls)
}

func TestListarZonasExcluidasDesempeno_Delega(t *testing.T) {
	t.Parallel()
	svc, zonas, _ := servicioZonasExcluidas(time.Now())
	zonas.filas = []configdomain.ZonaExcluidaDesempeno{{ZonaID: 23301, ZonaNombre: "MAYOREO"}}
	got, err := svc.ListarZonasExcluidasDesempeno(context.Background())
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, "MAYOREO", got[0].ZonaNombre)
}
