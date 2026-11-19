package outbound

import (
	"context"
	"errors"
	"io"
)

// ErrObjetoNoEncontrado is returned by ImagenStore.Get when the object does
// not exist. The cmd/api adapter translates the provider's not-found to it.
var ErrObjetoNoEncontrado = errors.New("archivo: objeto no encontrado")

// Objeto is a stored blob. The caller must close Body.
type Objeto struct {
	Body      io.ReadCloser
	SizeBytes int64
}

// ImagenStore reads image blobs by key (see ImagenKey).
type ImagenStore interface {
	Get(ctx context.Context, key string) (Objeto, error)
}
