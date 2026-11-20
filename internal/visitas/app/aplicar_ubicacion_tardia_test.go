//nolint:misspell // visitas vocabulary is Spanish per project convention.
package app_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

func TestAplicarUbicacionTardia_E_VIS_114(t *testing.T) {
	t.Parallel()
	ctx := context.Background()

	nueva := func(t *testing.T, lat, lng float64) (*app.Service, *fakeVisitasRepo, uuid.UUID) {
		t.Helper()
		repo := newFakeVisitasRepo()
		svc := app.NewService(repo, outbound.ProductionClock{})
		id := uuid.New()
		_, err := svc.RegistrarVisita(ctx, app.RegistrarVisitaInput{
			ID: id, Cobrador: "Juan Pérez", CobradorID: 3, Fecha: time.Now().UTC().Add(-time.Hour),
			FormaCobroID: 1, Lat: lat, Lng: lng, TipoVisita: "No se encontraba", ZonaClienteID: 7, ClienteID: 11486,
		}, uuid.New())
		require.NoError(t, err)
		return svc, repo, id
	}

	t.Run("aplica sobre 0,0", func(t *testing.T) {
		t.Parallel()
		svc, repo, id := nueva(t, 0, 0)
		v, err := svc.AplicarUbicacionTardia(ctx, id, 19.43, -99.13)
		require.NoError(t, err)
		assert.InDelta(t, 19.43, v.Lat(), 1e-9)
		assert.Len(t, repo.byID, 1)
	})
	t.Run("no mueve una ubicacion ya puesta", func(t *testing.T) {
		t.Parallel()
		svc, _, id := nueva(t, 19.43, -99.13)
		v, err := svc.AplicarUbicacionTardia(ctx, id, 20, -100)
		require.NoError(t, err)
		assert.InDelta(t, 19.43, v.Lat(), 1e-9)
	})
	t.Run("id desconocido no crea nada", func(t *testing.T) {
		t.Parallel()
		svc, repo, _ := nueva(t, 0, 0)
		_, err := svc.AplicarUbicacionTardia(ctx, uuid.New(), 19.43, -99.13)
		require.ErrorIs(t, err, domain.ErrVisitaNoEncontrada)
		assert.Len(t, repo.byID, 1)
	})
	t.Run("rechaza ubicaciones que no son un fix", func(t *testing.T) {
		t.Parallel()
		svc, repo, id := nueva(t, 0, 0)
		for _, c := range [][2]float64{{0, 0}, {91, 0}, {-91, 1}, {1, 181}, {1, -181}, {math.NaN(), 1}, {1, math.Inf(1)}} {
			_, err := svc.AplicarUbicacionTardia(ctx, id, c[0], c[1])
			require.ErrorIs(t, err, domain.ErrVisitaUbicacionInvalida, "%v", c)
		}
		assert.Zero(t, repo.aplicarUbicacionCalls)
	})
}
