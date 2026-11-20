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
	if !inside(root, full) {
		return outbound.Objeto{}, outbound.ErrObjetoNoEncontrado
	}
	return openRegularInside(root, full)
}

// openRegularInside opens full read-only and returns it only if it is a
// regular file that, after resolving symlinks/junctions, is inside root.
func openRegularInside(root, full string) (outbound.Objeto, error) {
	f, err := os.Open(full) //nolint:gosec // G304: full is confined to root by bareName + inside in Get.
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
	if !st.Mode().IsRegular() || !resolvesInside(root, full) {
		_ = f.Close()
		return outbound.Objeto{}, outbound.ErrObjetoNoEncontrado
	}
	return outbound.Objeto{Body: f, SizeBytes: st.Size()}, nil
}

// resolvesInside reports whether full, with symlinks resolved, stays inside
// the resolved root.
func resolvesInside(root, full string) bool {
	realFull, err1 := filepath.EvalSymlinks(full)
	realRoot, err2 := filepath.EvalSymlinks(root)
	return err1 == nil && err2 == nil && inside(realRoot, realFull)
}

// bareName accepts only a plain file name: non-empty, no separators of either
// OS, no drive colon, no NUL, not "." or "..".
func bareName(n string) bool {
	if n == "" || n == "." || n == ".." {
		return false
	}
	if strings.ContainsAny(n, "/\\:\x00") || strings.HasSuffix(n, ".") || strings.HasSuffix(n, " ") {
		return false
	}
	base, _, _ := strings.Cut(n, ".")
	return !reservedDevice[strings.ToUpper(strings.TrimRight(base, " "))]
}

// reservedDevice lists Windows device names, reserved even with an extension.
var reservedDevice = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true,
	"COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true,
	"COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true,
	"LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
}

func inside(root, p string) bool {
	rel, err := filepath.Rel(root, p)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}
