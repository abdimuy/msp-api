//nolint:misspell // vocabulario español por convención del proyecto.
package main

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/eventbus"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// TestWiring_TareasCableadas (E-VIS-100): el servicio que arma fx con el
// *visitasfb.Repo real tiene las tareas cableadas. Un POST con id nulo llega a
// la validación del dominio (ErrTareaIDRequerido) en vez de quedarse en
// ErrTareasNoConfiguradas, que es lo que respondería un servicio sin
// WithTareas (las rutas darían 500 visitas_tareas_no_configuradas). No toca la
// base: la guarda de configuración y la del id corren antes de cualquier
// lectura. Que *visitasfb.Repo implemente los dos puertos lo fija además la
// aserción estática de visitas_wiring.go.
func TestWiring_TareasCableadas(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	clock := provideVisitasClock()
	repo := provideVisitasRepoConcrete(nil, clock, cfg)
	svc := provideVisitasService(
		provideVisitasRepo(repo), provideVisitasImagenesRepo(repo), nil, repo, clock,
		eventbus.New(), nil, cfg, visitasoutbound.AvisadorNulo{},
	)

	_, err := svc.CrearTarea(context.Background(), visitasapp.CrearTareaInput{ID: uuid.Nil}, uuid.New())
	require.ErrorIs(t, err, domain.ErrTareaIDRequerido,
		"las tareas deben quedar cableadas en el servicio que arma fx")
	require.NotErrorIs(t, err, visitasapp.ErrTareasNoConfiguradas)
}
