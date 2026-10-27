//nolint:misspell // ventas vocabulary is Spanish per project convention.
package venthttp

import (
	"context"
	"errors"
	"fmt"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// currentUserOrError extracts the CurrentUser planted by the authn middleware
// or returns a 401 Huma error so the handler can simply propagate it.
func currentUserOrError(ctx context.Context) (auth.CurrentUser, error) {
	cu, ok := auth.CurrentUserFromContext(ctx)
	if !ok {
		return auth.CurrentUser{}, huma.Error401Unauthorized("no autenticado")
	}
	return cu, nil
}

// requirePerm asserts the principal holds every permission in perms. Returns
// a 403 Huma error on the first missing code, otherwise nil.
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

// mapAppError translates a typed apperror.Error into a huma.StatusError using
// the apperror Kind→HTTP map. Non-apperror errors fall through as 500.
func mapAppError(err error) error {
	if err == nil {
		return nil
	}
	var ae *apperror.Error
	if !errors.As(err, &ae) {
		return huma.NewError(http.StatusInternalServerError, "ocurrió un error interno",
			&huma.ErrorDetail{Message: err.Error()})
	}
	status := ae.Kind.HTTPStatus()
	// Compose the user message with the code so clients can branch on a stable
	// machine-readable token without parsing the prose.
	msg := ae.Message
	detail := &huma.ErrorDetail{
		Message: "code=" + ae.Code,
	}
	// The line a price rule rejected travels in the body so the app and the
	// escritorio can name it (E-VEN-008). Only these two keys: the rest of
	// Fields is logging context. The code detail stays first — clients and
	// the failed-intent store read errors[] for "code=".
	details := []error{detail}
	for _, campo := range []string{"articulo", "combo"} {
		if v, ok := ae.Fields[campo]; ok {
			details = append(details, &huma.ErrorDetail{
				Message:  campo + "=" + fmt.Sprint(v),
				Location: "linea." + campo,
				Value:    v,
			})
		}
	}
	return huma.NewError(status, msg, details...)
}
