// Package archivofs reads Archivo photos in place, read-only, from the folder
// the legacy Node backend wrote them to (ruling R13: nothing is copied).
package archivofs

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

const keyPrefix = "archivo/"

// Store implements outbound.ImagenStore over a local directory. It never
// writes. Every rejected key (bad prefix, traversal, directory, unconfigured
// root) is reported as outbound.ErrObjetoNoEncontrado so the caller shows the
// photo as "no disponible" and never learns which check failed.
type Store struct{ root string }

// NewStore returns a Store rooted at root. An empty root means "not
// configured": every Get returns ErrObjetoNoEncontrado.
func NewStore(root string) *Store { return &Store{root: root} }

// Get opens the file named by key ("archivo/<name>"). The name must be a bare
// file name; the key is never URL-decoded.
func (s *Store) Get(_ context.Context, key string) (outbound.Objeto, error) {
	if s.root == "" {
		return outbound.Objeto{}, outbound.ErrObjetoNoEncontrado
	}
	name, ok := strings.CutPrefix(key, keyPrefix)
	if !ok || !bareName(name) {
		return outbound.Objeto{}, outbound.ErrObjetoNoEncontrado
	}
	root := filepath.Clean(s.root)
	full := filepath.Join(root, name)
	// Defence in depth: the joined path must stay strictly inside root.
	rel, err := filepath.Rel(root, full)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return outbound.Objeto{}, outbound.ErrObjetoNoEncontrado
	}
	f, err := os.Open(full) //nolint:gosec // G304: full is confined to root by bareName + Rel above.
	if err != nil {
		if os.IsNotExist(err) {
			return outbound.Objeto{}, outbound.ErrObjetoNoEncontrado
		}
		return outbound.Objeto{}, fmt.Errorf("archivofs: abrir imagen: %w", err)
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return outbound.Objeto{}, fmt.Errorf("archivofs: stat imagen: %w", err)
	}
	if st.IsDir() {
		_ = f.Close()
		return outbound.Objeto{}, outbound.ErrObjetoNoEncontrado
	}
	return outbound.Objeto{Body: f, SizeBytes: st.Size()}, nil
}

// bareName accepts only a plain file name: non-empty, no separators of either
// OS, no drive colon, no NUL, not "." or "..".
func bareName(n string) bool {
	if n == "" || n == "." || n == ".." {
		return false
	}
	return !strings.ContainsAny(n, "/\\:\x00")
}
