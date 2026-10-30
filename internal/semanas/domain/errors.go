package domain

import "github.com/abdimuy/msp-api/internal/platform/apperror"

// Errores del dominio del historial de semanas. Códigos en inglés; mensajes en
// español, minúsculas y sin punto final (CLAUDE.md §3). Los códigos que
// aparecen en el catálogo §3.8 del diseño conservan su nombre.
var (
	// ErrUserOnLeave: el usuario no está activo.
	ErrUserOnLeave = apperror.NewConflict("user_on_leave", "el usuario está dado de baja")
	// ErrStartInFuture: el inicio queda después de la hora del servidor.
	ErrStartInFuture = apperror.NewValidation("start_in_future", "el inicio no puede estar en el futuro")
	// ErrCorrectionCrossesPreviousWeek: el nuevo inicio no respeta a la semana anterior.
	ErrCorrectionCrossesPreviousWeek = apperror.NewValidation("correction_crosses_previous_week",
		"el nuevo inicio no puede ser anterior al inicio de la semana anterior; anula esa semana primero")
	// ErrExternalValueInvalid: un valor externo imposible (antes de 2020).
	ErrExternalValueInvalid = apperror.NewValidation("external_value_invalid",
		"el valor escrito fuera del sistema no es una fecha creíble")
	// ErrLateWriteBeforeCurrentWeek: una escritura externa tardía quedó antes
	// del inicio de la semana vigente (4.48, lectura estricta).
	ErrLateWriteBeforeCurrentWeek = apperror.NewValidation("late_write_before_current_week",
		"la escritura externa quedó antes del inicio de la semana vigente")
	// ErrCalendarNotEmpty: se quiso migrar un calendario que ya tiene semanas.
	ErrCalendarNotEmpty = apperror.NewConflict("calendar_not_empty",
		"el calendario ya tiene semanas y no puede migrarse")
	// ErrCalendarUIDRequired: falta el uid del usuario.
	ErrCalendarUIDRequired = apperror.NewValidation("calendar_uid_required",
		"el identificador del usuario es obligatorio")
	// ErrCalendarUIDInvalid: el uid no es ASCII imprimible o excede 128 caracteres.
	ErrCalendarUIDInvalid = apperror.NewValidation("calendar_uid_invalid",
		"el identificador del usuario no es válido")
	// ErrEventIDRequired: el evento no trae identificador.
	ErrEventIDRequired = apperror.NewValidation("event_id_required",
		"el identificador del evento es obligatorio")
	// ErrEventInvalid: el evento tiene un tipo, resultado o canal fuera del catálogo.
	ErrEventInvalid = apperror.NewValidation("event_invalid", "el evento no es válido")
	// ErrWeekInvalid: la semana tiene un valor fuera del catálogo.
	ErrWeekInvalid = apperror.NewValidation("week_invalid", "la semana no es válida")
	// ErrCalendarNotFound: el usuario no tiene calendario.
	ErrCalendarNotFound = apperror.NewNotFound("calendar_not_found", "el calendario de semanas no existe")
	// ErrEventNotFound: no hay un evento con ese identificador en la bitácora.
	ErrEventNotFound = apperror.NewNotFound("event_not_found", "el evento no existe")
	// ErrCalendarVersionConflict: otro escritor cambió el calendario (I13).
	ErrCalendarVersionConflict = apperror.NewPreconditionFailed("calendar_version_conflict",
		"alguien más cambió las semanas de este usuario; recarga y vuelve a intentar")
	// ErrCalendarInvariantViolated: el calendario dejaría de cumplir una invariante.
	// El campo "invariant" del error dice cuál (I1..I20).
	ErrCalendarInvariantViolated = apperror.NewInternal("calendar_invariant_violated",
		"el calendario de semanas dejaría de ser consistente")
)

// invariante construye el error de una invariante rota, con su número y el detalle.
func invariante(id, detalle string) error {
	return ErrCalendarInvariantViolated.WithField("invariant", id).WithField("detail", detalle)
}

// InvarianteDe devuelve el identificador ("I1", "I6"...) de un error producido
// por Verificar, o "" si el error no es de esa clase.
func InvarianteDe(err error) string {
	e, ok := apperror.As(err)
	if !ok || e.Code != ErrCalendarInvariantViolated.Code {
		return ""
	}
	id, _ := e.Fields["invariant"].(string)
	return id
}
