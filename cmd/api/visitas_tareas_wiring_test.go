//nolint:misspell // vocabulario español por convención del proyecto.
package main

import (
	"testing"

	"github.com/stretchr/testify/assert"

	visitasfb "github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// TestWiring_TareasCableadas fija el estado PROVISIONAL de opcionTareasVisitas
// (E-VIS-100): mientras el repositorio de la Tarea 4 no esté fusionado,
// *visitasfb.Repo no implementa TareasRepo y las tareas quedan sin cablear.
// Se pone ROJA al fusionar la Tarea 4: es la señal para quitar la aserción en
// tiempo de ejecución, hacer la llamada directa y cambiar esta prueba por la
// aserción estática `var _ visitasoutbound.TareasRepo = (*visitasfb.Repo)(nil)`.
func TestWiring_TareasCableadas(t *testing.T) {
	t.Parallel()
	_, implementa := any(&visitasfb.Repo{}).(visitasoutbound.TareasRepo)
	assert.False(t, implementa,
		"el repositorio de tareas ya existe: cablea WithTareas directo en opcionTareasVisitas")
	assert.Nil(t, opcionTareasVisitas(&visitasfb.Repo{}, visitasoutbound.AvisadorNulo{}),
		"sin repositorio de tareas no se cablea nada")
}
