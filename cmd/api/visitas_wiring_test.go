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

// TestVisitasStorageAdapter_EVIS004_SidecarFallidoBorraElBlobQueYaEstabaEnLaClave
// MIDE la variante de E-VIS-004 (docs/evidencia/visitas.md) que vive en el
// propio Store del proveedor que usa visitas en producción (este adaptador
// sobre el FilesystemProvider de ventas): si un segundo Store sobre una clave
// que YA tiene archivo —el de una fila confirmada por otro intento— reemplaza
// el blob y luego falla al escribir el .meta, el os.Remove(target) de
// internal/ventas/infra/storage/filesystem.go:122-126 borra el archivo de la
// clave sin pasar por cleanupBlobs. La prueba vive aquí y no en
// internal/ventas porque ese árbol está vedado por la guardia de aislamiento.
//
// La falla del .meta se provoca con un directorio en su ruta (EISDIR). En
// producción la causa sería otra (disco lleno, permisos). Con una clave por
// intento (nonce, E-VIS-004) el Remove solo alcanza la clave del intento.
// Control positivo en la misma prueba: sin la falla, el archivo queda.
func TestVisitasStorageAdapter_EVIS004_SidecarFallidoBorraElBlobQueYaEstabaEnLaClave(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		fallaElMeta   bool
		wantBlobSigue bool
	}{
		{"control: el segundo Store escribe su meta", false, true},
		{"el segundo Store falla al escribir el meta", true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a, dir := visitasExistsAdapter(t)
			ctx := context.Background()
			target := filepath.Join(dir, filepath.FromSlash(visitasExistsKey))

			// Intento B: guarda y su fila confirma apuntando a la clave.
			require.NoError(t, a.Store(ctx, visitasExistsKey, "image/jpeg", 6, strings.NewReader("FOTO-B")))
			_, err := os.Stat(target)
			require.NoError(t, err, "el archivo de la fila confirmada existe")

			if tc.fallaElMeta {
				require.NoError(t, os.Remove(target+".meta"))
				require.NoError(t, os.Mkdir(target+".meta", 0o700))
			}

			// Intento A (lectura previa anterior al commit de B): misma clave.
			errA := a.Store(ctx, visitasExistsKey, "image/jpeg", 6, strings.NewReader("FOTO-A"))
			if tc.fallaElMeta {
				require.Error(t, errA)
				assert.Contains(t, errA.Error(), "storage_meta_write_failed")
			} else {
				require.NoError(t, errA)
			}

			_, statErr := os.Stat(target)
			sigue := statErr == nil
			t.Logf("E-VIS-004 meta: fallaElMeta=%v errA=%v blobSigue=%v", tc.fallaElMeta, errA, sigue)
			assert.Equal(t, tc.wantBlobSigue, sigue,
				"E-VIS-004: ¿sigue el archivo al que apunta la fila confirmada?")
		})
	}
}
