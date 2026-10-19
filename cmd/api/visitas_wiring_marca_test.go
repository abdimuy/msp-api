package main

import (
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/abdimuy/msp-api/internal/platform/config"
	visitasfb "github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
)

type relojFijoWiring struct{ t time.Time }

func (r relojFijoWiring) Now() time.Time { return r.t }

// TestVisitasWiring_EVIS056_ElRepoEsElDuenoDeLaTransaccion: el TxRunner del
// servicio de visitas es el repo (Repo.RunInTx, que autocomprueba la estampa
// y reestampa), no el *firebird.TxManager compartido. Con el TxManager el
// camino con fotos escribiría sin ninguna de las reglas de E-VIS-056.
func TestVisitasWiring_EVIS056_ElRepoEsElDuenoDeLaTransaccion(t *testing.T) {
	t.Parallel()
	tipo := reflect.TypeOf(provideVisitasService)
	recibeRepo := false
	for i := range tipo.NumIn() {
		recibeRepo = recibeRepo || tipo.In(i) == reflect.TypeOf(&visitasfb.Repo{})
		assert.NotEqual(t, "*firebird.TxManager", tipo.In(i).String(), "parámetro %d", i)
	}
	assert.True(t, recibeRepo, "provideVisitasService recibe el *visitasfb.Repo como TxRunner")
}

// TestVisitasWiring_EVIS056_RetrasoDeLaConfiguracion: N sale de
// VISITAS_BAJADA_RETRASO y llega al repo (la marca y los umbrales).
func TestVisitasWiring_EVIS056_RetrasoDeLaConfiguracion(t *testing.T) {
	t.Parallel()
	ahora := time.Date(2026, 10, 18, 17, 0, 0, 0, time.UTC)
	cfg := &config.Config{}
	cfg.Visitas.RetrasoBajada = 45 * time.Second
	r := provideVisitasRepoConcrete(nil, relojFijoWiring{t: ahora}, cfg)
	assert.Equal(t, ahora.Add(-45*time.Second), r.LeerMarcaSegura().Upper)
}
