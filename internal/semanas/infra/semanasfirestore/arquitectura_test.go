package semanasfirestore

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// escrituraDelSDK reconoce cualquier llamada que escribe en Firestore.
var escrituraDelSDK = regexp.MustCompile(
	`\.(Set|Create|Update|Delete|BulkWriter|Batch|WriteBatch|RunTransaction|Transaction)\(|Collection\([^)]*\)\.Add\(`)

// fuentes devuelve el texto de los .go de producción del paquete, sin comentarios.
func fuentes(t *testing.T) map[string]string {
	t.Helper()
	archivos, err := filepath.Glob("*.go")
	require.NoError(t, err)
	out := map[string]string{}
	for _, a := range archivos {
		if strings.HasSuffix(a, "_test.go") {
			continue
		}
		b, err := os.ReadFile(a)
		require.NoError(t, err)
		lineas := strings.Split(string(b), "\n")
		for i, l := range lineas {
			if j := strings.Index(l, "//"); j >= 0 {
				lineas[i] = l[:j]
			}
		}
		out[a] = strings.Join(lineas, "\n")
	}
	return out
}

// Fase 1 es SOLO LECTURA: ninguna escritura a Firestore, jamás.
func TestAdaptador_NoEscribeEnFirestore(t *testing.T) {
	t.Parallel()
	src := fuentes(t)
	require.NotEmpty(t, src)
	todo := strings.Join(mapValues(src), "\n")

	// Control positivo: el patrón SÍ detecta una escritura, y las lecturas que
	// el adaptador hace SÍ están en el código que se escanea.
	assert.True(t, escrituraDelSDK.MatchString(`c.fs.Collection("users").Doc(uid).Set(ctx, x)`))
	assert.True(t, escrituraDelSDK.MatchString(`ref.Update(ctx, ups)`))
	assert.True(t, escrituraDelSDK.MatchString(`fs.Collection("users").Add(ctx, x)`))
	assert.Contains(t, todo, ".Documents(")
	assert.Contains(t, todo, ".Snapshots(")

	assert.False(t, escrituraDelSDK.MatchString(todo),
		"el adaptador de semanas no puede escribir en Firestore: %q", escrituraDelSDK.FindString(todo))
}

func mapValues(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for _, v := range m {
		out = append(out, v)
	}
	return out
}
