//nolint:misspell // visitas vocabulary is Spanish per project convention.
package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/ventas/infra/storage"
)

// visitasExistsAdapter builds the PRODUCTION adapter over a real
// FilesystemProvider rooted in a temp dir.
func visitasExistsAdapter(t *testing.T) (*visitasStorageAdapter, string) {
	t.Helper()
	dir := t.TempDir()
	fs, err := storage.NewFilesystemProvider(dir)
	require.NoError(t, err)
	return &visitasStorageAdapter{inner: fs}, dir
}

const visitasExistsKey = "visitas/7f0c2a52-6a8e-4c1e-9f3a-1b2c3d4e5f60/0d9e8f7a-1b2c-4d3e-8f4a-5b6c7d8e9f01.jpg"

func storeVisitasBlob(t *testing.T, a *visitasStorageAdapter, key string) {
	t.Helper()
	require.NoError(t, a.Store(context.Background(), key, "image/jpeg", 4, strings.NewReader("jpeg")))
}

func TestVisitasStorageAdapter_E_VIS_022_ExistsConArchivoEsTrue(t *testing.T) {
	t.Parallel()
	a, _ := visitasExistsAdapter(t)
	storeVisitasBlob(t, a, visitasExistsKey)

	ok, err := a.Exists(context.Background(), visitasExistsKey)
	require.NoError(t, err)
	assert.True(t, ok)
}

func TestVisitasStorageAdapter_E_VIS_022_ExistsSinArchivoEsFalseSinError(t *testing.T) {
	t.Parallel()
	a, dir := visitasExistsAdapter(t)
	storeVisitasBlob(t, a, visitasExistsKey)
	require.NoError(t, os.Remove(filepath.Join(dir, filepath.FromSlash(visitasExistsKey))))

	ok, err := a.Exists(context.Background(), visitasExistsKey)
	require.NoError(t, err, "no existe es false, no un error")
	assert.False(t, ok)
}

// Un fallo de disco distinto de "no existe" es error, nunca false: si fuera
// false, GET diría "falta la foto" ante un problema de permisos.
func TestVisitasStorageAdapter_E_VIS_022_ExistsSinPermisoEsError(t *testing.T) {
	t.Parallel()
	if os.Geteuid() == 0 {
		t.Skip("root ignora los permisos del directorio")
	}
	a, dir := visitasExistsAdapter(t)
	storeVisitasBlob(t, a, visitasExistsKey)
	visitaDir := filepath.Dir(filepath.Join(dir, filepath.FromSlash(visitasExistsKey)))
	require.NoError(t, os.Chmod(visitaDir, 0o000))
	t.Cleanup(func() { _ = os.Chmod(visitaDir, 0o700) }) //nolint:gosec // test dir.

	ok, err := a.Exists(context.Background(), visitasExistsKey)
	require.Error(t, err)
	assert.False(t, ok)
}

// Costo documentado de construir Exists sobre Get: un .meta malformado es
// error (5xx) aunque el archivo esté — más estricto, nunca un falso positivo.
func TestVisitasStorageAdapter_E_VIS_022_ExistsConMetaMalformadoEsError(t *testing.T) {
	t.Parallel()
	a, dir := visitasExistsAdapter(t)
	storeVisitasBlob(t, a, visitasExistsKey)
	meta := filepath.Join(dir, filepath.FromSlash(visitasExistsKey)) + ".meta"
	require.NoError(t, os.WriteFile(meta, []byte("size_bytes=no-es-numero\n"), 0o600))

	ok, err := a.Exists(context.Background(), visitasExistsKey)
	require.Error(t, err)
	assert.False(t, ok)
}

func TestVisitasStorageAdapter_E_VIS_022_ExistsClaveInseguraEsError(t *testing.T) {
	t.Parallel()
	a, _ := visitasExistsAdapter(t)

	ok, err := a.Exists(context.Background(), "../../etc/passwd")
	require.Error(t, err)
	assert.False(t, ok)
}
