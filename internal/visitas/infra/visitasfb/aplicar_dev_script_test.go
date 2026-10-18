package visitasfb_test

// Pruebas de scripts/visitas-p2-aplicar-dev.sh (E-VIS-039) contra un
// mueblera-firebird FALSO: `docker` y `make` de mentira al frente del PATH
// registran cada llamada en un archivo y devuelven salidas preparadas. Nada
// real se toca: el guion nunca ve el docker ni el make de verdad.
//
// Guardan: el orden de los pasos, que el snapshot va primero y su falla
// detiene todo, que un SQLSTATE o un código distinto de cero en las
// migraciones detienen y muestran la restauración, que un día con más de
// 10,000 filas detiene antes del relleno, que una tanda atorada detiene antes
// del catálogo, y que sin confirmación no corre nada.

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const scriptAplicarDev = "../../../../scripts/visitas-p2-aplicar-dev.sh"

const dockerFalso = `#!/usr/bin/env bash
echo "docker $*" >> "$FAKE_LOG"
if [[ "$1" == "exec" ]]; then
  case "$*" in
    *visitas-p2-conteo.sql*)   printf '%b' "${FAKE_CONTEO:-}" ;;
    *visitas-p2-relleno.sql*)  printf '%b' "${FAKE_RELLENO:-}" ;;
    *visitas-p2-catalogo.sql*) printf '%b' "${FAKE_CATALOGO:-}" ;;
  esac
fi
exit 0
`

const makeFalso = `#!/usr/bin/env bash
echo "make $*" >> "$FAKE_LOG"
case "$1" in
  fb-snapshot)
    [[ "${FAKE_SNAPSHOT_RC:-0}" == 0 ]] || exit "$FAKE_SNAPSHOT_RC"
    if [[ "${FAKE_SNAPSHOT_SIN_ARCHIVO:-0}" == 0 ]]; then
      mkdir -p "$FB_SNAPSHOTS_DIR" && echo fbk > "$FB_SNAPSHOTS_DIR/antes-000067.fbk"
    fi ;;
  fb-migrate-up)
    printf '%b' "${FAKE_MIGRATE:-}"
    exit "${FAKE_MIGRATE_RC:-0}" ;;
esac
exit 0
`

const (
	conteoBueno  = "\n        DIA                 FILAS \n=========== ===================== \n2026-10-16                   4300 \n2026-10-17                   9999 \n"
	conteoGrande = "\n        DIA                 FILAS \n=========== ===================== \n2026-10-16                  10001 \n"
	rellenoBueno = "Records affected: 12\nTANDA 2026-10-16 00:00:00 ATORADAS                     0 \nRecords affected: 1\n"
	rellenoAtora = "TANDA 2026-10-16 00:00:00 ATORADAS                     0 \nTANDA 2026-10-17 00:00:00 ATORADAS                     2 \n"
)

type corridaAplicar struct {
	salida  string
	codigo  int
	llamada []string
}

// correrAplicar corre el guion con docker y make falsos. env agrega o pisa
// variables FAKE_*; stdin es lo que recibe read.
func correrAplicar(t *testing.T, env map[string]string, stdin string, args ...string) corridaAplicar {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash no está disponible")
	}
	dir := t.TempDir()
	bin := filepath.Join(dir, "bin")
	require.NoError(t, os.MkdirAll(bin, 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(bin, "docker"), []byte(dockerFalso), 0o755)) //nolint:gosec // ejecutable de prueba
	require.NoError(t, os.WriteFile(filepath.Join(bin, "make"), []byte(makeFalso), 0o755))     //nolint:gosec // ejecutable de prueba
	log := filepath.Join(dir, "llamadas.log")

	cmd := exec.CommandContext(t.Context(), bash, append([]string{scriptAplicarDev}, args...)...)
	cmd.Env = []string{
		"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME=" + dir,
		"FAKE_LOG=" + log,
		"ENV_FILE=/dev/null",
		"FB_SNAPSHOTS_DIR=" + filepath.Join(dir, "snapshots"),
		"FB_CONTAINER=contenedor-falso",
		"FB_DATABASE=/falso/BASE.FDB",
		"FAKE_CONTEO=" + conteoBueno,
		"FAKE_RELLENO=" + rellenoBueno,
		"FAKE_CATALOGO=TRIGGERS_DE_USUARIO 0\n",
		"FAKE_MIGRATE=Applied so far: [65]\n",
	}
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	codigo := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		codigo = ee.ExitCode()
	} else {
		require.NoError(t, err)
	}
	var llamadas []string
	if b, err := os.ReadFile(log); err == nil {
		for l := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
			if l != "" {
				llamadas = append(llamadas, l)
			}
		}
	}
	return corridaAplicar{string(out), codigo, llamadas}
}

// pasos resume las llamadas en etiquetas cortas, en orden.
func pasos(llamadas []string) []string {
	var p []string
	for _, l := range llamadas {
		switch {
		case strings.HasPrefix(l, "make fb-snapshot"):
			p = append(p, "snapshot")
		case strings.HasPrefix(l, "make fb-migrate-up"):
			p = append(p, "migrate")
		default:
			for _, n := range []string{"conteo", "relleno", "catalogo"} {
				if strings.Contains(l, "visitas-p2-"+n+".sql") {
					tipo := "cp"
					if strings.HasPrefix(l, "docker exec") {
						tipo = "isql"
					}
					p = append(p, tipo+" "+n)
				}
			}
		}
	}
	return p
}

var pasosCompletos = []string{
	"snapshot", "migrate",
	"cp conteo", "isql conteo",
	"cp relleno", "isql relleno",
	"cp catalogo", "isql catalogo",
}

func TestAplicarDev_EVIS039_OrdenCompletoYSnapshotPrimero(t *testing.T) {
	t.Parallel()
	c := correrAplicar(t, nil, "", "--ya-detuve-api")
	require.Equal(t, 0, c.codigo, c.salida)
	assert.Equal(t, pasosCompletos, pasos(c.llamada))
	assert.Contains(t, c.llamada[0], "NAME=antes-000067", "el snapshot lleva el nombre de la restauración")
	assert.Contains(t, c.llamada[0], "FB_SNAPSHOTS_DIR=", "el snapshot va a la ruta de la variable")
	assert.Contains(t, c.salida, "detén msp-api-dev", "el aviso se imprime siempre")
	for _, l := range c.llamada {
		if strings.HasPrefix(l, "docker exec") {
			assert.Contains(t, l, "contenedor-falso /usr/local/firebird/bin/isql", "isql con ruta completa")
			assert.Contains(t, l, "/falso/BASE.FDB")
		}
	}
}

func TestAplicarDev_EVIS039_SinConfirmacionNoCorreNada(t *testing.T) {
	t.Parallel()
	for _, stdin := range []string{"", "si\n", "no\n"} {
		c := correrAplicar(t, nil, stdin)
		assert.NotEqual(t, 0, c.codigo, "stdin=%q", stdin)
		assert.Empty(t, c.llamada, "stdin=%q: ninguna llamada a docker ni make", stdin)
	}
	// Control positivo: la palabra exacta sí deja seguir.
	c := correrAplicar(t, nil, "detenido\n")
	assert.Equal(t, 0, c.codigo, c.salida)
	assert.Equal(t, pasosCompletos, pasos(c.llamada))
}

func TestAplicarDev_EVIS039_SeDetieneEnCadaFalla(t *testing.T) {
	t.Parallel()
	restaurar := "make fb-restore NAME=antes-000067"
	casos := []struct {
		nombre    string
		env       map[string]string
		hasta     []string
		debeDecir string
	}{
		{"snapshot falla", map[string]string{"FAKE_SNAPSHOT_RC": "1"}, []string{"snapshot"}, "snapshot falló"},
		{"snapshot sin archivo", map[string]string{"FAKE_SNAPSHOT_SIN_ARCHIVO": "1"}, []string{"snapshot"}, "no está el snapshot"},
		{
			"SQLSTATE con código 0",
			map[string]string{"FAKE_MIGRATE": "Statement failed, SQLSTATE = 42S02\nunknown\n"},
			[]string{"snapshot", "migrate"},
			restaurar,
		},
		{"migrate con código 2", map[string]string{"FAKE_MIGRATE_RC": "2"}, []string{"snapshot", "migrate"}, restaurar},
		{
			"un día de más de 10,000",
			map[string]string{"FAKE_CONTEO": conteoGrande},
			[]string{"snapshot", "migrate", "cp conteo", "isql conteo"},
			"--horas 12",
		},
		{
			"SQLSTATE en el conteo",
			map[string]string{"FAKE_CONTEO": "Statement failed, SQLSTATE = 42000\n"},
			[]string{"snapshot", "migrate", "cp conteo", "isql conteo"},
			"SQLSTATE en el conteo",
		},
		{
			"tanda atorada",
			map[string]string{"FAKE_RELLENO": rellenoAtora},
			[]string{"snapshot", "migrate", "cp conteo", "isql conteo", "cp relleno", "isql relleno"},
			"atoradas",
		},
		{
			"SQLSTATE en el relleno",
			map[string]string{"FAKE_RELLENO": rellenoBueno + "Statement failed, SQLSTATE = 40001\n"},
			[]string{"snapshot", "migrate", "cp conteo", "isql conteo", "cp relleno", "isql relleno"},
			"SQLSTATE en el relleno",
		},
		{
			"relleno sin tandas",
			map[string]string{"FAKE_RELLENO": "\n"},
			[]string{"snapshot", "migrate", "cp conteo", "isql conteo", "cp relleno", "isql relleno"},
			"ninguna tanda",
		},
	}
	for _, tc := range casos {
		c := correrAplicar(t, tc.env, "", "--ya-detuve-api")
		assert.NotEqual(t, 0, c.codigo, tc.nombre)
		assert.Equal(t, tc.hasta, pasos(c.llamada), "%s: se detiene ahí", tc.nombre)
		assert.Contains(t, c.salida, tc.debeDecir, tc.nombre)
	}

	// Con --horas 12, un día de más de 10,000 ya no detiene el conteo.
	c := correrAplicar(t, map[string]string{"FAKE_CONTEO": conteoGrande}, "", "--ya-detuve-api", "--horas", "12")
	assert.Equal(t, 0, c.codigo, c.salida)
	assert.Equal(t, pasosCompletos, pasos(c.llamada))
}
