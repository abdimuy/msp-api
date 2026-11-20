//nolint:misspell // archivo vocabulary is Spanish per project convention.
package archivohttp

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

func currentUserOrError(ctx context.Context) (auth.CurrentUser, error) {
	cu, ok := auth.CurrentUserFromContext(ctx)
	if !ok {
		return auth.CurrentUser{}, huma.Error401Unauthorized("no autenticado")
	}
	return cu, nil
}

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

// mapAppError translates a typed apperror.Error into a huma.StatusError.
func mapAppError(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	var ae *apperror.Error
	if !errors.As(err, &ae) {
		slog.ErrorContext(ctx, "archivo.error_interno", "error", err)
		return huma.NewError(http.StatusInternalServerError, "ocurrió un error interno")
	}
	return huma.NewError(ae.Kind.HTTPStatus(), ae.Message,
		&huma.ErrorDetail{Message: "code=" + ae.Code})
}

// writePlainError emits a JSON error body shaped like Huma's.
func writePlainError(w http.ResponseWriter, status int, code, message string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	body, err := json.Marshal(plainError{
		Status: status,
		Title:  http.StatusText(status),
		Detail: message,
		Errors: []plainErrorDetail{{Message: "code=" + code}},
	})
	if err != nil {
		return
	}
	_, _ = w.Write(body)
}

func writeAppError(r *http.Request, w http.ResponseWriter, err error) {
	var ae *apperror.Error
	if errors.As(err, &ae) {
		writePlainError(w, ae.Kind.HTTPStatus(), ae.Code, ae.Message)
		return
	}
	slog.ErrorContext(r.Context(), "archivo.error_interno", "error", err, "path", r.URL.Path)
	writePlainError(w, http.StatusInternalServerError, "internal_error", "ocurrió un error interno")
}

type plainErrorDetail struct {
	Message string `json:"message"`
}

type plainError struct {
	Status int                `json:"status"`
	Title  string             `json:"title"`
	Detail string             `json:"detail"`
	Errors []plainErrorDetail `json:"errors"`
}
