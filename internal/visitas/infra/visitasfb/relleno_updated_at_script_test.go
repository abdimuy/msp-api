package visitasfb_test

// Pruebas del generador scripts/visitas-relleno-updated-at.sh (E-VIS-039):
//   - el SQL del relleno solo escribe con UPDATE MSP_VISITAS SET UPDATED_AT = FECHA;
//   - --conteo solo lleva SELECT bajo una transacción READ ONLY;
//   - las tandas cubren [desde, hasta+1) sin huecos ni solapes;
//   - argumentos fuera de la regla (desde < hoy - 92, horas que no dividen 24)
//     se rechazan con código 2.
// No necesitan base: corren el script y leen su salida.

import (
	"errors"
	"os/exec"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const scriptRelleno = "../../../../scripts/visitas-relleno-updated-at.sh"

var (
	reTandaUpdate = regexp.MustCompile(`^UPDATE MSP_VISITAS SET UPDATED_AT = FECHA WHERE UPDATED_AT IS NULL AND FECHA >= TIMESTAMP '(\d{4}-\d{2}-\d{2} \d{2}:00:00)' AND FECHA < TIMESTAMP '(\d{4}-\d{2}-\d{2} \d{2}:00:00)'$`)
	reAtoradas    = regexp.MustCompile(`^SELECT 'TANDA \d{4}-\d{2}-\d{2} \d{2}:00:00 ATORADAS', COUNT\(\*\) FROM MON\$STATEMENTS WHERE MON\$STATE = 2$`)
	reEscritura   = regexp.MustCompile(`(^|[^A-Z0-9_])(INSERT|UPDATE|DELETE|MERGE|UPSERT|ALTER|CREATE|DROP|EXECUTE|GRANT|REVOKE|RECREATE)([^A-Z0-9_]|$)`)
)

const formatoTanda = "2006-01-02 15:04:05"

// correrRelleno corre el script y devuelve su salida estándar y su código.
func correrRelleno(t *testing.T, args ...string) (string, int) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash no está disponible")
	}
	cmd := exec.CommandContext(t.Context(), bash, append([]string{scriptRelleno}, args...)...)
	out, err := cmd.Output()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return string(out), ee.ExitCode()
	}
	require.NoError(t, err)
	return string(out), 0
}

// sentenciasCrudas parte por «;» sin pasar a mayúsculas (los literales se
// comparan tal cual) y sin comentarios.
func sentenciasCrudas(sql string) []string {
	var out []string
	for s := range strings.SplitSeq(sinComentarios(sql), ";") {
		s = strings.TrimSpace(reEspacios.ReplaceAllString(s, " "))
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

type tanda struct{ ini, fin time.Time }

// analizarRelleno valida cada sentencia contra la lista permitida y devuelve
// las tandas en orden de aparición y las sentencias rechazadas.
func analizarRelleno(sql string) ([]tanda, []string) {
	var tandas []tanda
	var rechazadas []string
	for _, s := range sentenciasCrudas(sql) {
		if m := reTandaUpdate.FindStringSubmatch(s); m != nil {
			ini, err1 := time.Parse(formatoTanda, m[1])
			fin, err2 := time.Parse(formatoTanda, m[2])
			if err1 != nil || err2 != nil {
				rechazadas = append(rechazadas, s)
				continue
			}
			tandas = append(tandas, tanda{ini, fin})
			continue
		}
		if reAtoradas.MatchString(s) {
			continue
		}
		switch s {
		case "SET AUTODDL OFF", "SET HEADING OFF", "SET COUNT ON", "COMMIT",
			"SET TRANSACTION READ WRITE ISOLATION LEVEL READ COMMITTED":
			continue
		}
		rechazadas = append(rechazadas, s)
	}
	return tandas, rechazadas
}

// huecosOSolapes devuelve los problemas de cobertura de [desde, hasta+1).
func huecosOSolapes(tandas []tanda, desde, finExclusivo time.Time) []string {
	if len(tandas) == 0 {
		return []string{"sin tandas"}
	}
	var p []string
	if !tandas[0].ini.Equal(desde) {
		p = append(p, "la primera tanda no empieza en desde: "+tandas[0].ini.Format(formatoTanda))
	}
	for i, td := range tandas {
		if !td.fin.After(td.ini) {
			p = append(p, "tanda vacía o invertida: "+td.ini.Format(formatoTanda))
		}
		if i > 0 && !td.ini.Equal(tandas[i-1].fin) {
			p = append(p, "hueco o solape entre "+tandas[i-1].fin.Format(formatoTanda)+" y "+td.ini.Format(formatoTanda))
		}
	}
	if last := tandas[len(tandas)-1].fin; !last.Equal(finExclusivo) {
		p = append(p, "la última tanda no termina en hasta+1: "+last.Format(formatoTanda))
	}
	return p
}

func TestRellenoScript_EVIS039_SoloUpdateMSPVisitasYTandasSinHuecos(t *testing.T) {
	t.Parallel()
	hoy := time.Now()
	desdeT := time.Date(hoy.Year(), hoy.Month(), hoy.Day()-10, 0, 0, 0, 0, time.UTC)
	hastaT := desdeT.AddDate(0, 0, 3)
	desde, hasta := desdeT.Format(time.DateOnly), hastaT.Format(time.DateOnly)
	porDia := map[string]int{"24": 1, "12": 2, "8": 3, "6": 4, "1": 24}
	for _, horas := range []string{"24", "12", "8", "6", "1"} {
		out, code := correrRelleno(t, desde, hasta, horas)
		require.Equal(t, 0, code, "horas=%s", horas)
		tandas, rechazadas := analizarRelleno(out)
		assert.Empty(t, rechazadas, "horas=%s: solo UPDATE MSP_VISITAS y control de transacción", horas)
		assert.Empty(t, huecosOSolapes(tandas, desdeT, hastaT.AddDate(0, 0, 1)), "horas=%s", horas)
		assert.Len(t, tandas, 4*porDia[horas], "horas=%s: cuatro días de %d tandas", horas, porDia[horas])
		// Cada tanda va en su transacción: tantos COMMIT de UPDATE como tandas.
		assert.Equal(t, len(tandas), strings.Count(out, "SET TRANSACTION READ WRITE"), "horas=%s", horas)
	}

	// Control positivo: el análisis caza un hueco, un solape y una escritura
	// ajena.
	d := func(s string) time.Time { v, _ := time.Parse(formatoTanda, s); return v }
	assert.NotEmpty(t, huecosOSolapes([]tanda{
		{d("2026-10-01 00:00:00"), d("2026-10-01 12:00:00")},
		{d("2026-10-01 13:00:00"), d("2026-10-02 00:00:00")},
	}, d("2026-10-01 00:00:00"), d("2026-10-02 00:00:00")), "control positivo: hueco")
	assert.NotEmpty(t, huecosOSolapes([]tanda{
		{d("2026-10-01 00:00:00"), d("2026-10-01 12:00:00")},
		{d("2026-10-01 11:00:00"), d("2026-10-02 00:00:00")},
	}, d("2026-10-01 00:00:00"), d("2026-10-02 00:00:00")), "control positivo: solape")
	for _, ajena := range []string{
		"UPDATE MSP_PAGOS_RECIBIDOS SET X = 1;",
		"UPDATE MSP_VISITAS SET UPDATED_AT = CURRENT_TIMESTAMP WHERE UPDATED_AT IS NULL;",
		"DELETE FROM MSP_VISITAS;",
	} {
		_, rech := analizarRelleno(ajena)
		assert.NotEmpty(t, rech, "control positivo: se rechaza %s", ajena)
	}
}

func TestRellenoScript_EVIS039_ConteoSoloLecturaBajoReadOnly(t *testing.T) {
	t.Parallel()
	hoy := time.Now().Format(time.DateOnly)
	out, code := correrRelleno(t, "--conteo", hoy, hoy)
	require.Equal(t, 0, code)
	sents := sentenciasCrudas(out)
	require.NotEmpty(t, sents)
	assert.Equal(t, "SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED", sents[0],
		"la primera sentencia abre una transacción READ ONLY")
	for _, s := range sents[1:] {
		if s == "COMMIT" {
			continue
		}
		assert.True(t, strings.HasPrefix(s, "SELECT "), "solo SELECT en --conteo: %q", s)
		assert.False(t, reEscritura.MatchString(strings.ToUpper(s)), "sin escritura en --conteo: %q", s)
	}

	// Con horas por tanda, el conteo agrupa por tanda (para el tope de 10,000
	// por COMMIT) y sigue siendo de solo lectura.
	out, code = correrRelleno(t, "--conteo", hoy, hoy, "8")
	require.Equal(t, 0, code)
	assert.Contains(t, out, "EXTRACT(HOUR FROM FECHA) / 8")
	assert.Contains(t, out, "SET TRANSACTION READ ONLY")
	assert.NotContains(t, strings.ToUpper(out), "UPDATE ")

	// Control positivo del buscador de escrituras.
	assert.True(t, reEscritura.MatchString("SELECT 1 FROM X; UPDATE MSP_VISITAS SET A = 1"))
}

func TestRellenoScript_EVIS039_RechazaArgumentosFueraDeRegla(t *testing.T) {
	t.Parallel()
	hoy := time.Now()
	viejo := hoy.AddDate(0, 0, -200).Format(time.DateOnly)
	ayer := hoy.AddDate(0, 0, -1).Format(time.DateOnly)
	casos := map[string][]string{
		"desde anterior a hoy - 92": {viejo, ayer},
		"horas que no dividen 24":   {ayer, ayer, "5"},
		"fecha inexistente":         {"2026-02-30", ayer},
		"hasta antes que desde":     {ayer, hoy.AddDate(0, 0, -2).Format(time.DateOnly)},
		"sin argumentos":            {},
	}
	for nombre, args := range casos {
		out, code := correrRelleno(t, args...)
		assert.Equal(t, 2, code, nombre)
		assert.Empty(t, out, "%s: no genera SQL", nombre)
	}
	// Control positivo: el mismo rango válido sí genera.
	out, code := correrRelleno(t, ayer, ayer)
	assert.Equal(t, 0, code)
	assert.Contains(t, out, "UPDATE MSP_VISITAS")
}
