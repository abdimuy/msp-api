//nolint:misspell // archivo vocabulary is Spanish per project convention.
package archivohttp

import (
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"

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
		writeAppError(r, w, err)
		return
	}
	defer func() { _ = obj.Body.Close() }()

	etag := `"` + imgID + `"`
	w.Header().Set("ETag", etag)
	w.Header().Set("Cache-Control", imagenCacheControl)
	if etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", safeContentType(img.Mime))
	w.Header().Set("Content-Length", strconv.FormatInt(obj.SizeBytes, 10))
	if _, copyErr := io.Copy(w, obj.Body); copyErr != nil {
		slog.WarnContext(ctx, "archivo.imagen_stream_failed",
			"venta_id", ventaID, "imagen_id", imgID, "error", copyErr)
	}
}

var allowedMimes = map[string]struct{}{
	"image/jpeg": {}, "image/png": {}, "image/webp": {}, "image/heic": {}, "image/gif": {},
}

// safeContentType returns the mime type only when it is an allowed image
// type; anything else is served as opaque bytes.
func safeContentType(raw string) string {
	mt, _, err := mime.ParseMediaType(strings.TrimSpace(raw))
	if err == nil {
		if _, ok := allowedMimes[strings.ToLower(mt)]; ok {
			return strings.ToLower(mt)
		}
	}
	return "application/octet-stream"
}

// etagMatches implements the weak comparison of If-None-Match (RFC 7232):
// "*", comma lists and W/ prefixes.
func etagMatches(header, etag string) bool {
	for _, part := range strings.Split(header, ",") {
		part = strings.TrimSpace(part)
		if part == "*" || strings.TrimPrefix(part, "W/") == etag {
			return true
		}
	}
	return false
}
