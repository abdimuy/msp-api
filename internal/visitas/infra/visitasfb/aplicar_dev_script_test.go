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
if [[ "$1" == "cp" ]]; then cp "$2" "$FAKE_CAPTURA/${3##*/}"; fi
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
	salida   string
	codigo   int
	llamada  []string
	captura  string // directorio con lo que se pasó a docker cp
	snapshot string // directorio de snapshots de la corrida
}

// sinVariable, como valor en env, quita la variable del entorno de la corrida.
const sinVariable = "\x00"

// correrAplicar corre el guion con docker y make falsos. env agrega o pisa
// variables (sinVariable la quita); stdin es lo que recibe read.
func correrAplicar(t *testing.T, env map[string]string, stdin string, args ...string) corridaAplicar {
	t.Helper()
	return correrAplicarCon(t, nil, env, stdin, args...)
}

// correrAplicarCon permite preparar el directorio de la corrida antes de
// correr (por ejemplo, dejar un snapshot viejo).
func correrAplicarCon(t *testing.T, preparar func(dir string), env map[string]string, stdin string, args ...string) corridaAplicar {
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
	captura := filepath.Join(dir, "captura")
	require.NoError(t, os.MkdirAll(captura, 0o755))
	snapshots := filepath.Join(dir, "snapshots")
	if preparar != nil {
		preparar(dir)
	}

	base := map[string]string{
		"PATH":             bin + string(os.PathListSeparator) + os.Getenv("PATH"),
		"HOME":             dir,
		"FAKE_LOG":         log,
		"FAKE_CAPTURA":     captura,
		"MSP_GUION_PRUEBA": "1",
		"ENV_FILE":         "/dev/null",
		"FB_SNAPSHOTS_DIR": snapshots,
		"FB_CONTAINER":     "contenedor-falso",
		"FB_DATABASE":      "/falso/BASE.FDB",
		"FAKE_CONTEO":      conteoBueno,
		"FAKE_RELLENO":     rellenoBueno,
		"FAKE_CATALOGO":    "TRIGGERS_DE_USUARIO 0\n",
		"FAKE_MIGRATE":     "Applied so far: [65]\n",
	}
	for k, v := range env {
		base[k] = v
	}
	cmd := exec.CommandContext(t.Context(), bash, append([]string{scriptAplicarDev}, args...)...)
	cmd.Env = nil
	for k, v := range base {
		if v != sinVariable {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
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
	return corridaAplicar{string(out), codigo, llamadas, captura, snapshots}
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
}

// Con --horas < 24 el tope de 10,000 se revisa por TANDA: el conteo agrupa
// por tanda y una tanda de más de 10,000 detiene antes del relleno.
func TestAplicarDev_EVIS039_ConHorasElTopeEsPorTanda(t *testing.T) {
	t.Parallel()
	tandasBuenas := "\n        DIA  TANDA                 FILAS \n2026-10-16      0                  6000 \n2026-10-16      1                  5000 \n"
	tandaGrande := "\n        DIA  TANDA                 FILAS \n2026-10-16      0                 10001 \n2026-10-16      1                     3 \n"

	c := correrAplicar(t, map[string]string{"FAKE_CONTEO": tandasBuenas}, "", "--ya-detuve-api", "--horas", "12")
	assert.Equal(t, 0, c.codigo, c.salida)
	assert.Equal(t, pasosCompletos, pasos(c.llamada))
	conteo, err := os.ReadFile(filepath.Join(c.captura, "visitas-p2-conteo.sql"))
	require.NoError(t, err)
	assert.Contains(t, string(conteo), "EXTRACT(HOUR FROM FECHA) / 12", "el conteo agrupa por tanda de 12 h")

	c = correrAplicar(t, map[string]string{"FAKE_CONTEO": tandaGrande}, "", "--ya-detuve-api", "--horas", "12")
	assert.NotEqual(t, 0, c.codigo)
	assert.Equal(t, []string{"snapshot", "migrate", "cp conteo", "isql conteo"}, pasos(c.llamada))
	assert.Contains(t, c.salida, "10001")
}

// Sin la bandera de prueba, ni el entorno ni un .env ajeno desvían el guion:
// contenedor y base quedan fijos. Medido por el revisor: con
// FB_DATABASE=servidor-prod:/x/BASE.FDB el guion corría isql contra esa base.
func TestAplicarDev_EVIS039_SinBanderaDePruebaNoSeDesvia(t *testing.T) {
	t.Parallel()
	envAjeno := filepath.Join(t.TempDir(), "ajeno.env")
	require.NoError(t, os.WriteFile(envAjeno, []byte("FB_USER=SYSDBA\n"), 0o600))
	// Cada caso cambia UNA sola cosa respecto de lo fijo (el resto sin
	// variable), para que el alto sea por esa cosa y no por otra.
	// Un .env ajeno, dentro de lo inofensivo, se rechaza por estar fuera del
	// repositorio; y el entorno se revisa antes de cargar el .env, así que el
	// .env del repositorio no tapa un desvío.
	casos := map[string]map[string]string{
		"base remota":         {"MSP_GUION_PRUEBA": sinVariable, "FB_DATABASE": "servidor-prod:/x/BASE.FDB", "ENV_FILE": sinVariable, "FB_CONTAINER": sinVariable},
		"otra base local":     {"MSP_GUION_PRUEBA": sinVariable, "FB_DATABASE": "/otra/BASE.FDB", "ENV_FILE": sinVariable, "FB_CONTAINER": sinVariable},
		"otro contenedor":     {"MSP_GUION_PRUEBA": sinVariable, "FB_CONTAINER": "otro", "FB_DATABASE": sinVariable, "ENV_FILE": sinVariable},
		"ENV_FILE fuera":      {"MSP_GUION_PRUEBA": sinVariable, "ENV_FILE": envAjeno, "FB_CONTAINER": sinVariable, "FB_DATABASE": sinVariable},
		"remota con bandera":  {"FB_DATABASE": "servidor-prod:/x/BASE.FDB"},
		"remota con bandera2": {"FB_DATABASE": "localhost:/firebird/data/MUEBLERA.FDB"},
	}
	for nombre, env := range casos {
		c := correrAplicar(t, env, "", "--ya-detuve-api")
		assert.NotEqual(t, 0, c.codigo, nombre)
		assert.Empty(t, c.llamada, "%s: ninguna llamada a docker ni make", nombre)
		assert.Contains(t, c.salida, "ALTO", nombre)
	}

	// Control positivo: sin bandera y sin desvío corre, y contra lo fijo.
	c := correrAplicar(t, map[string]string{
		"MSP_GUION_PRUEBA": sinVariable, "FB_CONTAINER": sinVariable,
		"FB_DATABASE": sinVariable, "ENV_FILE": sinVariable,
	}, "", "--ya-detuve-api")
	require.Equal(t, 0, c.codigo, c.salida)
	assert.Equal(t, pasosCompletos, pasos(c.llamada))
	for _, l := range c.llamada {
		if strings.HasPrefix(l, "docker exec") {
			assert.Contains(t, l, "mueblera-firebird /usr/local/firebird/bin/isql")
			assert.True(t, strings.HasSuffix(l, " /firebird/data/MUEBLERA.FDB"), l)
		}
		if strings.HasPrefix(l, "make ") {
			assert.Contains(t, l, "FB_CONTAINER=mueblera-firebird", "make recibe el contenedor fijo: %s", l)
			assert.Contains(t, l, "FB_DATABASE=/firebird/data/MUEBLERA.FDB", "make recibe la base fija: %s", l)
		}
	}
}

// Un snapshot con el mismo nombre ya existente se rechaza antes del paso 1:
// si gbak fallara, la comprobación de que el archivo existe aceptaría el viejo.
func TestAplicarDev_EVIS039_SnapshotViejoDetiene(t *testing.T) {
	t.Parallel()
	c := correrAplicarCon(t, func(dir string) {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "snapshots"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "snapshots", "antes-000067.fbk"), []byte("viejo"), 0o600))
	}, nil, "", "--ya-detuve-api")
	assert.NotEqual(t, 0, c.codigo)
	assert.Empty(t, c.llamada, "ni siquiera intenta el snapshot")
	assert.Contains(t, c.salida, "ya existe")

	// Control positivo: sin el archivo viejo, corre.
	c = correrAplicar(t, nil, "", "--ya-detuve-api")
	assert.Equal(t, 0, c.codigo, c.salida)
}

// La restauración que se imprime se puede pegar desde cualquier directorio.
func TestAplicarDev_EVIS039_RestauracionEmpiezaConCdALaRaiz(t *testing.T) {
	t.Parallel()
	raiz, err := filepath.Abs("../../../..")
	require.NoError(t, err)
	c := correrAplicar(t, map[string]string{"FAKE_MIGRATE_RC": "2"}, "", "--ya-detuve-api")
	assert.NotEqual(t, 0, c.codigo)
	assert.Contains(t, c.salida, "cd "+raiz+" && make fb-restore NAME=antes-000067")
}
