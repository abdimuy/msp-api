package semanasfb_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

// raizDelRepo sube desde el directorio de la prueba hasta encontrar go.mod.
func raizDelRepo(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		require.NotEqual(t, dir, parent, "no se encontró go.mod subiendo desde el directorio de la prueba")
		dir = parent
	}
}
