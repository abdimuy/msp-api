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

// OpcionProyecto cambia la guardia de ValidarProyectoFirestore. Sin ninguna
// opción la guardia es la de la fase 1: sólo dev.
type OpcionProyecto func(*opcionesProyecto)

type opcionesProyecto struct{ permitirProduccion bool }

// PermitirProduccion es la opción EXPLÍCITA que abre la guardia al proyecto de
// producción (y sólo a ése: el vacío y cualquier otro siguen sin autorizar).
// Quien la pasa responde de que el camino sea de SOLO LECTURA de Firestore: el
// puerto UsuariosFirestore no tiene escrituras y una prueba lo fija.
func PermitirProduccion() OpcionProyecto {
	return func(o *opcionesProyecto) { o.permitirProduccion = true }
}

// EsProduccion dice si el proyecto es el de producción (sin importar
// mayúsculas ni espacios).
func EsProduccion(proyecto string) bool {
	return strings.ToLower(strings.TrimSpace(proyecto)) == ProyectoFirestoreProduccion
}

// ValidarProyectoFirestore es la guardia dura de la fase 1: sólo deja pasar el
// proyecto de dev, salvo que se pase PermitirProduccion(), que además deja
// pasar producción. Producción se nombra aparte para que el mensaje sea claro.
// Todo lo que lea o escuche Firestore para este módulo la llama ANTES de
// abrir cualquier conexión.
func ValidarProyectoFirestore(proyecto string, opciones ...OpcionProyecto) error {
	var o opcionesProyecto
	for _, op := range opciones {
		op(&o)
	}
	p := strings.ToLower(strings.TrimSpace(proyecto))
	switch p {
	case ProyectoFirestoreProduccion:
		if o.permitirProduccion {
			return nil
		}
		return ErrProyectoProduccionVedado
	case ProyectoFirestoreDev:
		return nil
	default:
		return ErrProyectoNoAutorizado
	}
}
