package failedintent

import (
	"context"
	"net/http"
	"sync"
	"unicode/utf8"
)

// E-INF-030 (docs/evidencia/infra.md): the handler can hand the capture the
// real error code and an internal description through the request context.
//
// Why it exists: ERROR_CODE and ERROR_MESSAGE are read back from the response
// body (parseProblemJSON). A module that answers a 5xx with a generic message
// — visitas since E-VIS-110, so internal text never reaches the phone — would
// otherwise leave the inbox with "ocurrió un error interno" and nothing to act
// on. The response stays generic; only the inbox row learns more.
//
// It is OPTIONAL. When nobody fills it the row comes from the body exactly as
// before, byte for byte — the pagos and ventas goldens pin that.
//
// The context only travels down, so the middleware plants a mutable carrier
// before calling the handler and reads it back after.

// ErrorDetailMessageMaxBytes bounds the description a handler may store. The
// column is a BLOB, so this is not a width: it keeps one bad caller from
// writing a stack dump into a row an office screen lists.
const ErrorDetailMessageMaxBytes = 1000

// errorDetailKey is the context key for the carrier.
type errorDetailKey struct{}

// errorDetail is the carrier. A mutex because a handler may run work from a
// goroutine of its own.
type errorDetail struct {
	mu      sync.Mutex
	code    string
	message string
}

// SetErrorDetail records, for the failed-intent capture of this request, the
// real error code and an internal description that the response body does not
// carry. Either may be empty; an empty one leaves that field to the body.
//
// It never changes the response. Callers must not pass personal data: the
// description is shown on the office inbox and kept with the row.
//
// Reports whether a capture is listening — false when no CaptureMiddleware
// handles this request, in which case the call is a no-op.
func SetErrorDetail(ctx context.Context, code, message string) bool {
	d, ok := ctx.Value(errorDetailKey{}).(*errorDetail)
	if !ok {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.code = code
	d.message = message
	return true
}

// withErrorDetail returns r carrying a carrier. A request that already has
// one keeps it: the instances mounted outside and inside the auth chain must
// read the SAME carrier, or the one that persists could miss what the handler
// wrote into the one planted further in.
func withErrorDetail(r *http.Request) *http.Request {
	if _, ok := r.Context().Value(errorDetailKey{}).(*errorDetail); ok {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), errorDetailKey{}, &errorDetail{}))
}

// errorFields returns ERROR_CODE and ERROR_MESSAGE for the row: what the
// handler put in the carrier, field by field, falling back to the body.
//
// A carrier code that is not a code token (spaces, non-ASCII) is ignored for
// the same reason codeFromHumaDetails ignores one: ERROR_CODE is an ASCII
// column, and a value Firebird rejects loses the whole row.
func errorFields(ctx context.Context, body []byte) (string, string) {
	code, message := parseProblemJSON(body)
	d, ok := ctx.Value(errorDetailKey{}).(*errorDetail)
	if !ok {
		return code, message
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.code != "" && isCodeToken(d.code) {
		code = capErrorCode(d.code)
	}
	if d.message != "" {
		message = capUTF8(d.message, ErrorDetailMessageMaxBytes)
	}
	return code, message
}

// capUTF8 clips s to at most maxBytes without splitting a rune.
func capUTF8(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
