//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// currentUserOrError extracts the CurrentUser from the context planted by the
// authn middleware, or returns a 401 Huma error.
func currentUserOrError(ctx context.Context) (auth.CurrentUser, error) {
	cu, ok := auth.CurrentUserFromContext(ctx)
	if !ok {
		return auth.CurrentUser{}, huma.Error401Unauthorized("no autenticado")
	}
	return cu, nil
}

// requirePerm asserts the principal holds every permission in perms. Returns a
// 403 Huma error on the first missing code, otherwise nil.
func requirePerm(cu auth.CurrentUser, perms ...auth.Permission) error {
	held := make(map[string]struct{}, len(cu.Permisos))
	for _, p := range cu.Permisos {
		held[p] = struct{}{}
	}
	for _, required := range perms {
		if _, ok := held[string(required)]; !ok {
			return huma.NewError(http.StatusForbidden, "permiso denegado",
				&huma.ErrorDetail{
					Message:  "el principal no tiene el permiso requerido",
					Location: "header.authorization",
					Value:    string(required),
				})
		}
	}
	return nil
}

// requireAnyPerm asserts the principal holds AT LEAST ONE of perms. Returns a
// 403 Huma error naming all of them when it holds none. requirePerm is the
// all-of form; this is its explicit any-of counterpart, used only by the
// read-only agenda (P2 Tarea 11).
func requireAnyPerm(cu auth.CurrentUser, perms ...auth.Permission) error {
	held := make(map[string]struct{}, len(cu.Permisos))
	for _, p := range cu.Permisos {
		held[p] = struct{}{}
	}
	nombres := make([]string, 0, len(perms))
	for _, p := range perms {
		if _, ok := held[string(p)]; ok {
			return nil
		}
		nombres = append(nombres, string(p))
	}
	return huma.NewError(http.StatusForbidden, "permiso denegado",
		&huma.ErrorDetail{
			Message:  "el principal no tiene ninguno de los permisos requeridos",
			Location: "header.authorization",
			Value:    strings.Join(nombres, "|"),
		})
}

// mensajeErrorInterno is the only text a client ever sees for a 5xx
// (E-VIS-110). It reuses the message every Huma module already answers.
const mensajeErrorInterno = "ocurrió un error interno"

// codigoErrorInterno is the code for an error that is not an apperror.
const codigoErrorInterno = "internal_error"

// mapAppError translates an error into a huma.StatusError.
//
// An error that ALREADY carries an HTTP status passes through untouched. The
// transport layer produces a couple of those directly — a 415 for an
// unsupported Content-Type, for one — because apperror has no kind for them,
// and turning a deliberate 415 into a 500 on the way out would be worse than
// the gap it papers over.
//
// Everything else goes through errorPublico, which keeps internal text out
// of the response (E-VIS-110).
func mapAppError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	var se huma.StatusError
	if errors.As(err, &se) {
		return err
	}
	status, code, message := errorPublico(ctx, err)
	return huma.NewError(status, message, &huma.ErrorDetail{Message: "code=" + code})
}

// errorPublico decides what of err reaches the client, for the Huma routes
// and the raw chi ones alike (E-VIS-110).
//
// A 4xx apperror answers its own code and its Spanish message: that message
// is written for the user. Anything that ends in a 5xx — an error that is not
// an apperror (the raw Go or Firebird error, in English, with table names) or
// an apperror of a 5xx kind (whose message may name a table, e.g. "id inválido
// en MSP_VISITAS_IMAGENES") — answers the generic message, and the full error
// with its chained cause goes to the log. The apperror code still travels:
// it is a stable English identifier, not internal text, and it is what
// failedintent reads back.
func errorPublico(ctx context.Context, err error) (int, string, string) {
	var ae *apperror.Error
	if !errors.As(err, &ae) {
		slog.ErrorContext(ctx, "visitas.http.error_interno",
			"code", codigoErrorInterno, "status", http.StatusInternalServerError, "error", err)
		return http.StatusInternalServerError, codigoErrorInterno, mensajeErrorInterno
	}
	status := ae.Kind.HTTPStatus()
	if status >= http.StatusInternalServerError {
		slog.ErrorContext(ctx, "visitas.http.error_interno",
			"code", ae.Code, "status", status, "error", err)
		return status, ae.Code, mensajeErrorInterno
	}
	return status, ae.Code, ae.Message
}
