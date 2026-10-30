package semanasfb_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// I9: la bitácora solo se agrega. Esta prueba busca, en TODO el repositorio,
// cualquier UPDATE o DELETE sobre MSP_SEMANAS_BITACORA y falla si aparece.
//
// El patrón tolera espacios, saltos de línea y mayúsculas/minúsculas (una
// sentencia SQL en una constante multilínea). Para no depender del texto
// literal de otra prueba, este archivo se excluye por nombre: contiene las
// muestras del control positivo.
var patronEscrituraBitacora = regexp.MustCompile(
	`(?is)\b(update\s+msp_semanas_bitacora\b|delete\s+from\s+msp_semanas_bitacora\b|truncate\s+table\s+msp_semanas_bitacora\b)`)

var patronInsertBitacora = regexp.MustCompile(`(?is)\binsert\s+into\s+msp_semanas_bitacora\b`)

const esteArchivo = "arquitectura_bitacora_test.go"

// archivosSQLyGo recorre el repo saltando directorios ocultos, vendor y
// node_modules, y devuelve las rutas de .go y .sql.
func archivosSQLyGo(t *testing.T, raiz string) []string {
	t.Helper()
	var out []string
	err := filepath.WalkDir(raiz, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if path != raiz && (strings.HasPrefix(n, ".") || n == "vendor" || n == "node_modules") {
				return fs.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") || strings.HasSuffix(path, ".sql") {
			out = append(out, path)
		}
		return nil
	})
	require.NoError(t, err)
	return out
}

func TestArquitectura_BitacoraSoloSeAgrega(t *testing.T) {
	t.Parallel()
	raiz := raizDelRepo(t)
	archivos := archivosSQLyGo(t, raiz)
	require.Greater(t, len(archivos), 100, "el recorrido debe ver el repositorio completo")

	var conInsert []string
	for _, f := range archivos {
		if filepath.Base(f) == esteArchivo {
			continue
		}
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		if loc := patronEscrituraBitacora.FindIndex(b); loc != nil {
			rel, _ := filepath.Rel(raiz, f)
			assert.Failf(t, "I9: escritura prohibida sobre MSP_SEMANAS_BITACORA",
				"%s contiene %q: la bitácora solo admite INSERT", rel, strings.TrimSpace(string(b[loc[0]:loc[1]])))
		}
		if patronInsertBitacora.Match(b) {
			rel, _ := filepath.Rel(raiz, f)
			conInsert = append(conInsert, rel)
		}
	}
	// Control positivo: la búsqueda SÍ ve la tabla (el INSERT legítimo está en
	// el repositorio y en la migración que la crea no hay INSERT).
	assert.Contains(t, conInsert, filepath.Join("internal", "semanas", "infra", "semanasfb", "bitacora_repo.go"),
		"el escaneo debe encontrar el INSERT legítimo: si no, la búsqueda no está viendo el repo")
}

// Control positivo del patrón: reconoce las formas que debe prohibir.
func TestArquitectura_PatronDetectaLasEscrituras(t *testing.T) {
	t.Parallel()
	for _, malo := range []string{
		"UPDATE MSP_SEMANAS_BITACORA SET MOTIVO = ?",
		"update   msp_semanas_bitacora set x=1",
		"UPDATE\n\tMSP_SEMANAS_BITACORA\nSET X = 1",
		"DELETE FROM MSP_SEMANAS_BITACORA WHERE ID = ?",
		"delete\nfrom msp_semanas_bitacora",
		"TRUNCATE TABLE MSP_SEMANAS_BITACORA",
		"const q = `UPDATE MSP_SEMANAS_BITACORA\n SET A = 1`",
	} {
		assert.True(t, patronEscrituraBitacora.MatchString(malo), malo)
	}
	for _, bueno := range []string{
		"INSERT INTO MSP_SEMANAS_BITACORA (ID) VALUES (?)",
		"SELECT * FROM MSP_SEMANAS_BITACORA",
		"UPDATE MSP_SEMANAS_COBRO SET X = 1",
		"DELETE FROM MSP_SEMANAS_COBRO",
		"DROP TABLE MSP_SEMANAS_BITACORA",
		"UPDATE MSP_SEMANAS_BITACORA_OTRA SET X = 1",
	} {
		assert.False(t, patronEscrituraBitacora.MatchString(bueno), bueno)
	}
}
