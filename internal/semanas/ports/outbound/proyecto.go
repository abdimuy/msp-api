//nolint:misspell // vocabulario en español por convención del proyecto.
package outbound

import (
	"strings"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

const (
	// ProyectoFirestoreProduccion es el proyecto de producción. La fase 1 del
	// historial de semanas no puede tocarlo.
	ProyectoFirestoreProduccion = "msp-db-1c2ce"
	// ProyectoFirestoreDev es el único proyecto contra el que la fase 1 corre.
	ProyectoFirestoreDev = "msp-dev-96ff5"
)

// ErrProyectoProduccionVedado se devuelve cuando se pretende correr contra
// producción.
var ErrProyectoProduccionVedado = apperror.NewForbidden("semanas_proyecto_produccion_vedado",
	"el proyecto de firestore "+ProyectoFirestoreProduccion+
		" es producción: en esta fase el historial de semanas sólo corre contra "+ProyectoFirestoreDev)

// ErrProyectoNoAutorizado se devuelve para cualquier proyecto distinto del de
// dev (incluido el vacío).
var ErrProyectoNoAutorizado = apperror.NewForbidden("semanas_proyecto_no_autorizado",
	"en esta fase el historial de semanas sólo corre contra el proyecto de firestore "+ProyectoFirestoreDev)

// ValidarProyectoFirestore es la guardia dura de la fase 1: sólo deja pasar el
// proyecto de dev. Producción se nombra aparte para que el mensaje sea claro.
// Todo lo que lea o escuche Firestore para este módulo la llama ANTES de
// abrir cualquier conexión.
func ValidarProyectoFirestore(proyecto string) error {
	p := strings.ToLower(strings.TrimSpace(proyecto))
	switch p {
	case ProyectoFirestoreProduccion:
		return ErrProyectoProduccionVedado
	case ProyectoFirestoreDev:
		return nil
	default:
		return ErrProyectoNoAutorizado
	}
}
