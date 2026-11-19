//nolint:misspell // archivo vocabulary is Spanish per project convention.
package archivohttp

import (
	"io"
	"log/slog"
	"net/http"
	"regexp"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/auth"
)

const imagenCacheControl = "private, max-age=31536000, immutable"

var imgIDPattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// obtenerImagenHandler streams a photo of an archived sale.
//
//	GET /v2/ventas/archivo/{id}/imagenes/{img_id}
func (h *Handlers) obtenerImagenHandler(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	cu, ok := auth.CurrentUserFromContext(ctx)
	if !ok {
		writePlainError(w, http.StatusUnauthorized, "no_autenticado", "no autenticado")
		return
	}
	if err := requirePerm(cu, auth.PermVentasVer); err != nil {
		writePlainError(w, http.StatusForbidden, "permiso_denegado", "permiso denegado")
		return
	}
	ventaID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		writePlainError(w, http.StatusBadRequest, "venta_id_invalida", "el id de la venta no es un UUID válido")
		return
	}
	imgID := chi.URLParam(r, "img_id")
	if !imgIDPattern.MatchString(imgID) {
		writePlainError(w, http.StatusBadRequest, "imagen_id_invalida", "el id de la imagen no es válido")
		return
	}

	img, obj, err := h.svc.ObtenerImagen(ctx, ventaID, imgID)
	if err != nil {
		writeAppError(w, err)
		return
	}
	defer func() { _ = obj.Body.Close() }()

	etag := `"` + imgID + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", imagenCacheControl)
	if match := r.Header.Get("If-None-Match"); match != "" && match == etag {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", img.Mime)
	w.Header().Set("Content-Length", strconv.FormatInt(obj.SizeBytes, 10))
	if _, copyErr := io.Copy(w, obj.Body); copyErr != nil {
		slog.WarnContext(ctx, "archivo.imagen_stream_failed",
			"venta_id", ventaID, "imagen_id", imgID, "error", copyErr)
	}
}
