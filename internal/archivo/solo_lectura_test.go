package archivo_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// Guards for the money-isolation promise (compuerta R9): Archivo only reads
// the legacy MSP_LOCAL_SALE* tables and the photo folder. They scan every
// non-test .go file of the module, so a write added in ANY file, in any
// letter case or spacing, turns them red.

var (
	sqlEscritura = regexp.MustCompile(`(?i)\b(insert\s+into|update\s+\w+\s+set|delete\s+from|merge\s+into|execute\s+(procedure|block)|create\s|alter\s|drop\s)`)
	tablasDinero = regexp.MustCompile(`(?i)(MSP_VENTAS|MSP_OUTBOX|MONTO_CONTADO)`)
	comentarios  = regexp.MustCompile(`(?m)^\s*//.*$`)
	coalesce     = regexp.MustCompile(`(?i)coalesce\s*\(`)
	escrituraFS  = regexp.MustCompile(`\bos\.(Create|CreateTemp|WriteFile|Remove|RemoveAll|Rename|Mkdir|MkdirAll|MkdirTemp|Chmod|Chown|Chtimes|Truncate|Symlink|Link)\b|\bOpenFile\b|\bioutil\.WriteFile\b`)
)

func fuentesNoPrueba(t *testing.T, raiz string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(raiz, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		out[p] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func hallazgosSQL(src string) []string {
	src = comentarios.ReplaceAllString(src, "")
	var out []string
	out = append(out, sqlEscritura.FindAllString(src, -1)...)
	out = append(out, tablasDinero.FindAllString(src, -1)...)
	return out
}

func TestArchivo_NingunaFuenteEscribeNiTocaDinero(t *testing.T) {
	t.Parallel()
	// Positive controls: spacing and case variants must be detected.
	for _, x := range []string{
		"x := `delete from MSP_LOCAL_SALE`",
		"x := \"UPDATE\tMSP_LOCAL_SALE\n SET A=1\"",
		"x := `Insert   Into t`",
		"x := `merge into t`",
		"x := `execute procedure p`",
		"x := `SELECT 1 FROM msp_ventas`",
		"x := `SELECT MONTO_CONTADO`",
	} {
		if len(hallazgosSQL(x)) == 0 {
			t.Fatalf("control positivo: no detecto %q", x)
		}
	}
	srcs := fuentesNoPrueba(t, ".")
	if len(srcs) < 10 {
		t.Fatalf("control: solo %d fuentes escaneadas; la busqueda no ve el modulo", len(srcs))
	}
	for p, src := range srcs {
		if h := hallazgosSQL(src); len(h) > 0 {
			t.Errorf("%s contiene construcciones prohibidas: %q", p, h)
		}
	}
}

// TestRepo_SinCoalesce keeps the charset-safe contract of repo.go (R6).
func TestRepo_SinCoalesce(t *testing.T) {
	t.Parallel()
	if !coalesce.MatchString("x := `COALESCE (a, b)`") {
		t.Fatal("control positivo: no detecto COALESCE")
	}
	b, err := os.ReadFile(filepath.Join("infra", "archivofb", "repo.go"))
	if err != nil {
		t.Fatal(err)
	}
	if coalesce.Match(b) {
		t.Fatal("repo.go usa COALESCE")
	}
}

func TestArchivofs_NuncaEscribe(t *testing.T) {
	t.Parallel()
	if !escrituraFS.MatchString("os.WriteFile(p, b, 0o600)") || !escrituraFS.MatchString("f, _ := os.OpenFile(p, os.O_RDWR, 0)") {
		t.Fatal("control positivo: no detecto una escritura")
	}
	srcs := fuentesNoPrueba(t, filepath.Join("infra", "archivofs"))
	if len(srcs) == 0 {
		t.Fatal("control: no hay fuentes en archivofs")
	}
	for p, src := range srcs {
		if h := escrituraFS.FindAllString(src, -1); len(h) > 0 {
			t.Errorf("%s escribe en el sistema de archivos: %q", p, h)
		}
	}
}
