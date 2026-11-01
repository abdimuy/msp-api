//nolint:misspell // vocabulario en español por convención del proyecto.
package app

import (
	"context"
	"errors"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/semanas/domain"
	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

// maxIntentosGuardar es cuántas veces se recarga y se reintenta una operación
// cuyo guardado perdió una carrera (versión optimista o alta simultánea).
const maxIntentosGuardar = 3

// precisionFirebird es la resolución de TIMESTAMP en Firebird (100 µs). Todo
// instante que viene de Firestore (nanosegundos) se trunca a ella ANTES de
// compararlo o de calcular IDs: si no, el valor guardado nunca sería igual al
// leído y cada barrido crearía un evento "corregida".
const precisionFirebird = 100 * time.Microsecond

// normalizar lleva un instante a UTC y a la resolución de la base.
func normalizar(t time.Time) time.Time { return t.UTC().Truncate(precisionFirebird) }

// operacion se aplica sobre el calendario cargado (o recién creado en memoria
// si el usuario no tenía). nil, nil significa "nada que registrar".
type operacion func(c *domain.CalendarioDeSemanas) (*domain.EventoDeSemana, error)

type resultadoAplicar struct {
	Evento *domain.EventoDeSemana
	// CalendarioNuevo: el usuario no tenía calendario y se creó (o se crearía
	// en --dry-run).
	CalendarioNuevo bool
	// Guardado: se escribió en la base.
	Guardado bool
}

// aplicar carga el calendario de uid, ejecuta op y lo guarda. Si dryRun, hace
// todo salvo el guardado. guardarVacio fuerza a persistir un calendario nuevo
// aunque op no genere evento (usuario sin fecha). Si el guardado pierde una
// carrera, recarga y reintenta: op debe ser idempotente.
func aplicar(
	ctx context.Context, repo outbound.CalendarioRepo, ahora time.Time, uid string,
	dryRun, guardarVacio bool, op operacion,
) (resultadoAplicar, error) {
	var ultimo error
	for range maxIntentosGuardar {
		if err := ctx.Err(); err != nil {
			return resultadoAplicar{}, err
		}
		cal, err := repo.Obtener(ctx, uid)
		nuevo := false
		if errors.Is(err, domain.ErrCalendarNotFound) {
			cal, err = domain.CrearCalendario(domain.CrearCalendarioParams{UID: uid, Ahora: ahora})
			nuevo = true
		}
		if err != nil {
			return resultadoAplicar{}, err
		}
		ev, err := op(cal)
		if err != nil {
			return resultadoAplicar{CalendarioNuevo: nuevo}, err
		}
		if ev == nil && (!nuevo || !guardarVacio) {
			return resultadoAplicar{}, nil
		}
		res := resultadoAplicar{Evento: ev, CalendarioNuevo: nuevo}
		if dryRun {
			return res, nil
		}
		err = repo.Guardar(ctx, cal)
		if err == nil {
			res.Guardado = true
			return res, nil
		}
		if !esCarrera(err) {
			return res, err
		}
		ultimo = err
	}
	return resultadoAplicar{}, ultimo
}

// esCarrera reconoce las dos formas de perder una carrera al guardar: la
// versión optimista (I13) y la clave primaria del calendario (otro proceso lo
// creó entre nuestra lectura y nuestro INSERT).
func esCarrera(err error) bool {
	if errors.Is(err, domain.ErrCalendarVersionConflict) {
		return true
	}
	ae, ok := apperror.As(err)
	return ok && ae.Code == "firebird_unique_violation"
}

// codigoDe devuelve el código de un apperror, o el texto del error si no lo es.
func codigoDe(err error) string {
	if ae, ok := apperror.As(err); ok {
		return ae.Code
	}
	return err.Error()
}
