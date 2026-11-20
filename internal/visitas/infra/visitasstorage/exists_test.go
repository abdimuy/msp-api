//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitasstorage_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasstorage"
)

// trackedBody records whether Close was called.
type trackedBody struct {
	io.Reader
	closed bool
}

func (b *trackedBody) Close() error { b.closed = true; return nil }

func TestExistsViaGet_E_VIS_022(t *testing.T) {
	t.Parallel()

	notFound := apperror.NewNotFound("storage_object_not_found", "objeto de almacenamiento no encontrado")
	otroNotFound := apperror.NewNotFound("otra_cosa_not_found", "otra cosa")
	interno := apperror.NewInternal("storage_open_failed", "no se pudo abrir el objeto de almacenamiento")
	plano := errors.New("permission denied")

	cases := []struct {
		name    string
		getErr  error
		want    bool
		wantErr error
	}{
		{"archivo presente", nil, true, nil},
		{"storage_object_not_found es false sin error", notFound, false, nil},
		{"envuelto sigue siendo not found", errors.Join(errors.New("ctx"), notFound), false, nil},
		{"otro NotFound NO es 'no existe'", otroNotFound, false, otroNotFound},
		{"error interno es error", interno, false, interno},
		{"error plano es error", plano, false, plano},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := &trackedBody{Reader: strings.NewReader("jpeg")}
			got, err := visitasstorage.ExistsViaGet(context.Background(), "visitas/a/b.jpg",
				func(_ context.Context, _ string) (io.ReadCloser, error) {
					if tc.getErr != nil {
						return nil, tc.getErr
					}
					return body, nil
				})
			assert.Equal(t, tc.want, got)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			if tc.getErr == nil {
				assert.True(t, body.closed, "el cuerpo se cierra de inmediato")
			}
		})
	}
}
