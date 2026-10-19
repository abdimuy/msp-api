package visitasfb

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

func TestPredicadoZona_Fragmento(t *testing.T) {
	t.Parallel()
	assert.Equal(t,
		"v.ZONA_CLIENTE_ID = ? AND v.UPDATED_AT IS NOT NULL AND v.FECHA >= ?",
		predicadoZona("v"))
	desde := time.Date(2026, 7, 18, 6, 0, 0, 0, time.UTC)
	args := argsPredicado(7, desde)
	require.Len(t, args, strings.Count(predicadoZona("v"), "?"), "un argumento por marcador")
	assert.Equal(t, 7, args[0])
	assert.Equal(t, firebird.ToWallClock(desde), args[1], "FECHA es TIMESTAMP de reloj de pared")
}

func TestDesdePorOmision(t *testing.T) {
	t.Parallel()
	loc := firebird.BusinessTZ()
	hoy, err := domain.ParseFechaCivil("2026-10-18")
	require.NoError(t, err)
	got := desdePorOmision(hoy, 92, loc)
	assert.Equal(t, time.Date(2026, 7, 18, 0, 0, 0, 0, loc).UTC(), got, "hoy − 92 días a las 00:00 local, en UTC")
	assert.Equal(t, time.UTC, got.Location())

	// Cruza fin de mes y de año.
	enero, err := domain.ParseFechaCivil("2026-01-05")
	require.NoError(t, err)
	assert.Equal(t, time.Date(2025, 12, 31, 0, 0, 0, 0, loc).UTC(), desdePorOmision(enero, 5, loc))
}

// reEscribeDinero: SQL de escritura sobre las tablas de dinero del brief.
var reEscribeDinero = regexp.MustCompile(`(?i)(INSERT\s+INTO|UPDATE|DELETE\s+FROM|MERGE\s+INTO|UPDATE\s+OR\s+INSERT\s+INTO)\s+"?(MSP_PAGOS\w*|MSP_VENTAS\w*|MSP_SALDOS\w*|DOCTOS_CC\w*|IMPORTES_DOCTOS_CC\w*|DOCTOS_PV\w*|DOCTOS_ENTRE_SIS\w*|SALDOS_CC\w*|FORMAS_COBRO\w*|CONCEPTOS_CC\w*|LIBRES_CARGOS_CC\w*|CARGOS_CXC\w*)\b`)

// TestSinEscriturasDeDinero_EVIS056 (I7): el módulo de visitas no escribe en
// ninguna tabla de dinero.
func TestSinEscriturasDeDinero_EVIS056(t *testing.T) {
	t.Parallel()
	var hallados []string
	err := filepath.WalkDir("../..", func(p string, d fs.DirEntry, err error) error {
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
		if reEscribeDinero.Match(b) {
			hallados = append(hallados, p)
		}
		return nil
	})
	require.NoError(t, err)
	assert.Empty(t, hallados, "visitas no escribe tablas de dinero")

	// Control positivo de la regex.
	for _, s := range []string{
		"INSERT INTO DOCTOS_CC (X) VALUES (1)",
		"update  MSP_PAGOS_RECIBIDOS set X = 1",
		"DELETE FROM IMPORTES_DOCTOS_CC WHERE X = 1",
		"UPDATE OR INSERT INTO MSP_SALDOS_CLIENTE (X) VALUES (1)",
	} {
		assert.True(t, reEscribeDinero.MatchString(s), "control positivo: %s", s)
	}
	assert.False(t, reEscribeDinero.MatchString("UPDATE MSP_VISITAS SET UPDATED_AT = ?"), "MSP_VISITAS no es dinero")
}
