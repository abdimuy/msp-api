package archivofb

import (
	"os"
	"strings"
	"testing"
)

var prohibidos = []string{
	"INSERT ", "UPDATE ", "DELETE ", "MERGE ", "MSP_VENTAS", "MSP_OUTBOX", "MONTO_CONTADO", "COALESCE(",
}

func hallazgos(fuente string) []string {
	var out []string
	for _, p := range prohibidos {
		if strings.Contains(fuente, p) {
			out = append(out, p)
		}
	}
	return out
}

// TestRepo_SoloLeeLocalSale guards the read-only, charset-safe contract of repo.go (R6).
func TestRepo_SoloLeeLocalSale(t *testing.T) {
	t.Parallel()
	// Positive control: the search must detect a prohibited token.
	if len(hallazgos("x := `DELETE FROM MSP_LOCAL_SALE`")) == 0 {
		t.Fatal("control positivo: la busqueda no detecto DELETE ")
	}
	src, err := os.ReadFile("repo.go")
	if err != nil {
		t.Fatal(err)
	}
	if h := hallazgos(string(src)); len(h) > 0 {
		t.Fatalf("repo.go contiene construcciones prohibidas: %q", h)
	}
}
