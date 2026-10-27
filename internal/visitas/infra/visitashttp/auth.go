//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp

import (
	"context"
	"errors"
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

// mapAppError translates a typed apperror.Error into a huma.StatusError. Non-
// apperror errors fall through as 500.
//
// An error that ALREADY carries an HTTP status passes through untouched. The
// transport layer produces a couple of those directly — a 415 for an
// unsupported Content-Type, for one — because apperror has no kind for them,
// and turning a deliberate 415 into a 500 on the way out would be worse than
// the gap it papers over.
func mapAppError(err error) error {
	if err == nil {
		return nil
	}
	var se huma.StatusError
	if errors.As(err, &se) {
		return err
	}
	var ae *apperror.Error
	if !errors.As(err, &ae) {
		return huma.NewError(http.StatusInternalServerError, "ocurrió un error interno",
			&huma.ErrorDetail{Message: err.Error()})
	}
	status := ae.Kind.HTTPStatus()
	detail := &huma.ErrorDetail{
		Message: "code=" + ae.Code,
	}
	return huma.NewError(status, ae.Message, detail)
}
