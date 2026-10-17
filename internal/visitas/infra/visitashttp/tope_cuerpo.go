//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"

	"github.com/abdimuy/msp-api/internal/platform/logger"
	"github.com/abdimuy/msp-api/internal/platform/response"
)

// Error codes for a POST /visitas body over the size limits (E-VIS-020).
const (
	// CodeBodyTooLarge: over the route limit, but the failed-intent desk holds
	// the whole body, so the response carries X-Intent-Captured.
	CodeBodyTooLarge = "visita_body_too_large"
	// CodeBodyTooLargeToCapture: so large the desk could not hold it whole.
	// Rejected before the capture, without a row, so the phone keeps it.
	CodeBodyTooLargeToCapture = "visita_body_too_large_to_capture"

	mensajeBodyTooLarge          = "la visita pesa más de lo permitido"
	mensajeBodyTooLargeToCapture = "la visita pesa más de lo que el servidor puede resguardar"
)

// WithMaxBodyBytes sets the body limit of POST /visitas (E-VIS-020).
//
// Over the limit the route answers 413 visita_body_too_large, but only AFTER
// reading the rest of the body. That order is the whole point: the
// failed-intent capture around this router copies to its blob exactly what the
// handler reads, so a handler that stopped at the limit would leave a row with
// a cut body that does not say it is cut — and X-Intent-Captured on it, which
// the phone takes as "stored". Reading to the end makes the row the complete
// request.
//
// The caller must make sure everything up to the capture's own size can reach
// this point (cmd/api raises the root BodyLimit for this route and rejects
// what the capture cannot hold with RejectUncapturableBody). n <= 0 leaves the
// route without a limit of its own, as before.
func WithMaxBodyBytes(n int64) MountOption {
	return func(c *mountConfig) { c.maxBodyBytes = n }
}

// RejectUncapturableBody answers 413 visita_body_too_large_to_capture, before
// the failed-intent capture runs, for a POST whose declared Content-Length the
// capture could not store whole: over jsonCap for a JSON body (the capture
// keeps at most that many bytes and hands the handler the rest cut) or over
// multipartCap for multipart/form-data (the blob limit). See E-VIS-020.
//
// No row and no X-Intent-Captured is the honest answer: a row with part of the
// visita and the header would let the phone release a visita the office cannot
// rebuild. Without the header the phone keeps it and retries.
//
// It decides on the declared length only. A body without Content-Length
// passes through untouched; that residue is measured in E-VIS-020.
func RejectUncapturableBody(jsonCap, multipartCap int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.ContentLength < 0 {
				next.ServeHTTP(w, r)
				return
			}
			capBytes := jsonCap
			if isMultipartRequest(r) {
				capBytes = multipartCap
			}
			if capBytes > 0 && r.ContentLength > capBytes {
				slog.WarnContext(r.Context(), "visitas: cuerpo mayor al que la bandeja puede resguardar",
					"content_length", r.ContentLength, "limite", capBytes)
				writeTooLarge(w, r, CodeBodyTooLargeToCapture, mensajeBodyTooLargeToCapture)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// isMultipartRequest mirrors how the failed-intent capture tells multipart
// from JSON, so both sides pick the same limit for the same request.
func isMultipartRequest(r *http.Request) bool {
	return strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data")
}

// limitBody is the route-level limit installed by WithMaxBodyBytes.
func limitBody(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != http.MethodPost || r.Body == nil || r.Body == http.NoBody {
				next.ServeHTTP(w, r)
				return
			}
			if r.ContentLength > maxBytes {
				rejectAfterDraining(w, r, maxBytes)
				return
			}
			if r.ContentLength > 0 {
				// net/http never yields more than the declared length.
				next.ServeHTTP(w, r)
				return
			}
			// Unknown length, read up to one byte past the limit to decide.
			// ContentLength 0 with a body counts as unknown: it is how a
			// request built in process arrives, notably the failed-intent
			// replay (failedintent/http/handlers.go:584), which would
			// otherwise skip this limit (E-VIS-020).
			head, err := io.ReadAll(io.LimitReader(r.Body, maxBytes+1))
			if err == nil && int64(len(head)) > maxBytes {
				rejectAfterDraining(w, r, maxBytes)
				return
			}
			var body io.Reader = bytes.NewReader(head)
			if err != nil {
				// Hand the handler what arrived and then the same error.
				body = io.MultiReader(body, errReader{err: err})
			}
			r.Body = readCloser{Reader: body, Closer: r.Body}
			next.ServeHTTP(w, r)
		})
	}
}

// rejectAfterDraining reads the rest of the body, so the capture's copy is the
// whole request, and answers 413 visita_body_too_large.
func rejectAfterDraining(w http.ResponseWriter, r *http.Request, maxBytes int64) {
	n, err := io.Copy(io.Discard, r.Body)
	if err != nil {
		// The body could not be read to the end: the client hung up or
		// half-closed, the server's ReadTimeout fired mid-upload (a slow
		// network is enough), or the root BodyLimit cut it. The capture's
		// copy is then SHORT, yet today it is stored as whole
		// (BodyTruncated=false) and confirmed with X-Intent-Captured, and the
		// client does receive that header: measured on a real connection
		// (E-VIS-024). Nothing in this package can prevent it; the fix
		// belongs to the failed-intent capture (pending PR). Logged so the
		// row can be found.
		slog.WarnContext(r.Context(), "visitas: cuerpo sobre el tope no se pudo leer completo",
			"error", err, "leidos", n, "limite", maxBytes)
	}
	writeTooLarge(w, r, CodeBodyTooLarge, mensajeBodyTooLarge)
}

// writeTooLarge renders a 413 Problem Details document in the same shape as
// response.Error, so the capture reads its code into ERROR_CODE.
func writeTooLarge(w http.ResponseWriter, r *http.Request, code, message string) {
	problem := response.Problem{
		Type:      "about:blank",
		Title:     http.StatusText(http.StatusRequestEntityTooLarge),
		Status:    http.StatusRequestEntityTooLarge,
		Detail:    message,
		Instance:  r.URL.Path,
		Code:      code,
		RequestID: logger.RequestIDFrom(r.Context()),
	}
	w.Header().Set("Content-Type", response.ContentTypeProblem)
	w.WriteHeader(http.StatusRequestEntityTooLarge)
	if err := json.NewEncoder(w).Encode(problem); err != nil {
		slog.ErrorContext(r.Context(), "visitas: no se pudo escribir el 413", "error", err)
	}
}

type readCloser struct {
	io.Reader
	io.Closer
}

type errReader struct{ err error }

func (e errReader) Read([]byte) (int, error) { return 0, e.err }
