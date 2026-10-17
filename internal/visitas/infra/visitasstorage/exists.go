// Package visitasstorage holds the one piece of storage logic both visitas
// StorageProvider adapters share: Exists built on top of Get.
//
// It exists so the production adapter (cmd/api/visitas_wiring.go) and the
// E2E test adapter (visitashttp) cannot diverge — they both call
// [ExistsViaGet] instead of each keeping its own copy (E-VIS-022). It imports
// nothing from ventas: the Get it wraps is passed in as a function.
//
//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitasstorage

import (
	"context"
	"errors"
	"io"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// StorageObjectNotFoundCode is the code the shared FilesystemProvider's Get
// returns when the blob is absent (internal/ventas/infra/storage/filesystem.go).
// cmd/api's TestVisitasStorageAdapter_E_VIS_022_ExistsSinArchivoEsFalseSinError
// pins it against the real provider.
const StorageObjectNotFoundCode = "storage_object_not_found"

// ExistsViaGet reports whether the blob at key is on disk right now, using a
// Get and closing the body at once (E-VIS-022).
//
// It is built on Get, not on a stat, because internal/ventas/** — where the
// only FilesystemProvider lives — is closed by the isolation guard
// (scripts/guardia-aislamiento.lista) and that provider has no Exists. The
// two costs, plainly:
//
//   - TWO file opens per photo (blob + .meta) instead of one stat. With one
//     to three photos per visita this is negligible.
//   - A malformed or unreadable .meta is an ERROR (5xx) even when the blob
//     itself is there. Stricter than a stat, and never a false positive.
//
// Only StorageObjectNotFoundCode maps to false. Every other failure —
// permissions, disk, an unsafe key, a different not-found — is returned as an
// error, so GET /v2/visitas/{id} answers 5xx instead of a short list.
func ExistsViaGet(
	ctx context.Context,
	key string,
	get func(ctx context.Context, key string) (io.ReadCloser, error),
) (bool, error) {
	body, err := get(ctx, key)
	if err != nil {
		var ae *apperror.Error
		if errors.As(err, &ae) && ae.Code == StorageObjectNotFoundCode {
			return false, nil
		}
		return false, err
	}
	// The blob was opened, so it exists; a failed Close on a read-only handle
	// does not change that.
	_ = body.Close()
	return true, nil
}
