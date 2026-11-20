package visitasfb_test

// Pruebas de scripts/visitas-p2-aplicar-dev.sh (E-VIS-039) contra un
// mueblera-firebird FALSO. Cada corrida arma un repositorio temporal con una
// copia del guion, del generador del relleno, de la consulta de catálogo y un
// .env propio, y pone al frente del PATH un `docker` y un `make` de mentira
// que registran cada llamada (y el entorno que recibe make) en archivos junto
// a ellos. Nada real se toca.
//
// Guardan: el orden de los pasos, que el snapshot va primero y su falla
// detiene todo, que un SQLSTATE o un código distinto de cero en las
// migraciones detienen y muestran la restauración, el tope de 10,000 filas por
// tanda, que una tanda atorada detiene antes del catálogo, que sin
// confirmación no corre nada, y que nada desvía contenedor ni base: ni el
// entorno, ni el .env (que no se ejecuta), ni un .env enlazado afuera, ni
// MAKEFILES/MAKEFLAGS/GNUMAKEFLAGS.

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

const dirScripts = "../../../../scripts"

// Los falsos buscan sus datos y su bitácora en el directorio padre del suyo.
const dockerFalso = `#!/usr/bin/env bash
F="$(cd "$(dirname "$0")/.." && pwd)"
echo "docker $*" >> "$F/llamadas.log"
{ echo "== docker $1"; env; echo "DOCKER_CONFIG_ARCHIVOS=$(ls -A "${DOCKER_CONFIG:-/nonexistent}" 2>/dev/null | wc -l | tr -d ' ')"; } >> "$F/docker-env.log"
leer() { cat "$F/fake/$1" 2>/dev/null || printf '%s' "$2"; }
case "$1 ${2:-}" in
  "context show")    leer contexto default; echo; exit 0 ;;
  "context inspect") leer endpoint unix:///var/run/docker.sock; echo; exit 0 ;;
esac
if [[ "$1" == "inspect" ]]; then
  ultimo="${!#}"; leer identidad "/$ultimo true"; echo; exit 0
fi
if [[ "$1" == "cp" ]]; then cp "$2" "$F/captura/${3##*/}"; fi
if [[ "$1" == "exec" ]]; then
  case "$*" in
    *visitas-p2-conteo.sql*)   cat "$F/fake/conteo" 2>/dev/null ;;
    *visitas-p2-relleno.sql*)  cat "$F/fake/relleno" 2>/dev/null ;;
    *visitas-p2-catalogo.sql*) cat "$F/fake/catalogo" 2>/dev/null ;;
  esac
fi
exit 0
`

const makeFalso = `#!/usr/bin/env bash
F="$(cd "$(dirname "$0")/.." && pwd)"
echo "make $*" >> "$F/llamadas.log"
{ echo "== make $1"; env; } >> "$F/make-env.log"
snap=""
for a in "$@"; do case "$a" in FB_SNAPSHOTS_DIR=*) snap="${a#FB_SNAPSHOTS_DIR=}" ;; esac; done
leer() { cat "$F/fake/$1" 2>/dev/null || printf '%s' "$2"; }
case "$1" in
  fb-snapshot)
    rc="$(leer snapshot_rc 0)"; [[ "$rc" == 0 ]] || exit "$rc"
    if [[ "$(leer snapshot_sin_archivo 0)" == 0 ]]; then
      mkdir -p "$snap" && echo fbk > "$snap/antes-visitas-p2-000067-000068.fbk"
    fi ;;
  fb-migrate-up)
    leer migrate "Applied so far: [65]"
    exit "$(leer migrate_rc 0)" ;;
esac
exit 0
`

const (
	envBueno     = "FB_HOST=localhost\nFB_DATABASE=/firebird/data/MUEBLERA.FDB\nFB_USER=SYSDBA_PRUEBA\nFB_PASSWORD=\"clave_prueba\"\n# comentario\n\n"
	conteoBueno  = "\n        DIA                 FILAS \n=========== ===================== \n2026-10-16                   4300 \n2026-10-17                   9999 \n"
	conteoGrande = "\n        DIA                 FILAS \n=========== ===================== \n2026-10-16                  10001 \n"
	rellenoBueno = "Records affected: 12\nTANDA 2026-10-16 00:00:00 ATORADAS                     0 \nRecords affected: 1\n"
	rellenoAtora = "TANDA 2026-10-16 00:00:00 ATORADAS                     0 \nTANDA 2026-10-17 00:00:00 ATORADAS                     2 \n"
)

type opcionesAplicar struct {
	env      map[string]string // variables extra del entorno del guion
	fake     map[string]string // datos de los falsos (conteo, relleno, migrate_rc, …)
	dotenv   *string           // contenido del .env del repositorio temporal; nil = envBueno
	preparar func(dir, repo string)
	stdin    string
	args     []string
}

type corridaAplicar struct {
	salida   string
	codigo   int
	llamada  []string
	makeEnv  string // entorno que recibió make, todas las llamadas
	dockEnv  string // entorno que recibió docker, todas las llamadas
	captura  string // lo que se pasó a docker cp
	repo     string // raíz del repositorio temporal (resuelta)
	snapshot string
}

func correrAplicar(t *testing.T, o opcionesAplicar) corridaAplicar {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("bash no está disponible")
	}
	dir, err := filepath.EvalSymlinks(t.TempDir())
	require.NoError(t, err)
	repo := filepath.Join(dir, "repo")
	for _, f := range []string{
		"visitas-p2-aplicar-dev.sh",
		"visitas-relleno-updated-at.sh",
		"medicion/visitas-p2-t06-catalogo.sql",
	} {
		b, err := os.ReadFile(filepath.Join(dirScripts, f))
		require.NoError(t, err)
		destino := filepath.Join(repo, "scripts", f)
		require.NoError(t, os.MkdirAll(filepath.Dir(destino), 0o755))
		require.NoError(t, os.WriteFile(destino, b, 0o755)) //nolint:gosec // guion copiado para la prueba
	}
	contenido := envBueno
	if o.dotenv != nil {
		contenido = *o.dotenv
	}
	require.NoError(t, os.WriteFile(filepath.Join(repo, ".env"), []byte(contenido), 0o600))

	bin := filepath.Join(dir, "bin")
	for _, d := range []string{bin, filepath.Join(dir, "fake"), filepath.Join(dir, "captura")} {
		require.NoError(t, os.MkdirAll(d, 0o755))
	}
	require.NoError(t, os.WriteFile(filepath.Join(bin, "docker"), []byte(dockerFalso), 0o755)) //nolint:gosec // ejecutable de prueba
	require.NoError(t, os.WriteFile(filepath.Join(bin, "make"), []byte(makeFalso), 0o755))     //nolint:gosec // ejecutable de prueba
	fake := map[string]string{"conteo": conteoBueno, "relleno": rellenoBueno, "catalogo": "TRIGGERS_DE_USUARIO 0\n"}
	for k, v := range o.fake {
		fake[k] = v
	}
	for k, v := range fake {
		require.NoError(t, os.WriteFile(filepath.Join(dir, "fake", k), []byte(v), 0o600))
	}
	snapshots := filepath.Join(dir, "snapshots")
	if o.preparar != nil {
		o.preparar(dir, repo)
	}

	cmd := exec.CommandContext(t.Context(), bash, append([]string{filepath.Join(repo, "scripts", "visitas-p2-aplicar-dev.sh")}, o.args...)...)
	cmd.Env = []string{
		"PATH=" + bin + string(os.PathListSeparator) + "/usr/bin" + string(os.PathListSeparator) + "/bin",
		"HOME=" + dir,
		"FB_SNAPSHOTS_DIR=" + snapshots,
	}
	for k, v := range o.env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stdin = strings.NewReader(o.stdin)
	out, err := cmd.CombinedOutput()
	codigo := 0
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		codigo = ee.ExitCode()
	} else {
		require.NoError(t, err)
	}
	var llamadas []string
	if b, err := os.ReadFile(filepath.Join(dir, "llamadas.log")); err == nil {
		for l := range strings.SplitSeq(strings.TrimSpace(string(b)), "\n") {
			if l != "" {
				llamadas = append(llamadas, l)
			}
		}
	}
	makeEnv, _ := os.ReadFile(filepath.Join(dir, "make-env.log"))
	dockEnv, _ := os.ReadFile(filepath.Join(dir, "docker-env.log"))
	return corridaAplicar{string(out), codigo, llamadas, string(makeEnv), string(dockEnv), filepath.Join(dir, "captura"), repo, snapshots}
}

func ya(args ...string) []string { return append([]string{"--ya-detuve-api"}, args...) }

func texto(s string) *string { return &s }

// pasos resume las llamadas en etiquetas cortas, en orden.
func pasos(llamadas []string) []string {
	var p []string
	for _, l := range llamadas {
		switch {
		case strings.HasPrefix(l, "docker context show"):
			p = append(p, "identidad")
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
	"identidad", "snapshot", "migrate",
	"cp conteo", "isql conteo",
	"cp relleno", "isql relleno",
	"cp catalogo", "isql catalogo",
}

// soloLoFijo falla si alguna llamada no va contra el contenedor y la base
// fijos, o si alguna nombra otro destino.
func soloLoFijo(t *testing.T, c corridaAplicar, contexto string) {
	t.Helper()
	for _, l := range c.llamada {
		if strings.HasPrefix(l, "docker exec") {
			assert.Contains(t, l, "mueblera-firebird /usr/local/firebird/bin/isql", "%s: %s", contexto, l)
			assert.True(t, strings.HasSuffix(l, " /firebird/data/MUEBLERA.FDB"), "%s: %s", contexto, l)
		}
		if strings.HasPrefix(l, "docker cp") {
			assert.Contains(t, l, " mueblera-firebird:/tmp/", "%s: %s", contexto, l)
		}
		if strings.HasPrefix(l, "make ") {
			assert.Contains(t, l, "FB_CONTAINER=mueblera-firebird", "%s: %s", contexto, l)
			assert.Contains(t, l, "FB_DATABASE=/firebird/data/MUEBLERA.FDB", "%s: %s", contexto, l)
		}
	}
}

func TestAplicarDev_EVIS039_OrdenCompletoYSnapshotPrimero(t *testing.T) {
	t.Parallel()
	c := correrAplicar(t, opcionesAplicar{args: ya()})
	require.Equal(t, 0, c.codigo, c.salida)
	assert.Equal(t, pasosCompletos, pasos(c.llamada))
	var snap string
	snapshots := 0
	for _, l := range c.llamada {
		if strings.HasPrefix(l, "make fb-snapshot") {
			if snap == "" {
				snap = l
			}
			snapshots++
		}
	}
	assert.Equal(t, 1, snapshots, "un solo snapshot para las dos migraciones")
	assert.Contains(t, snap, "NAME=antes-visitas-p2-000067-000068", "el snapshot lleva el nombre de la restauración")
	assert.Contains(t, snap, "FB_SNAPSHOTS_DIR="+c.snapshot, "el snapshot va a la ruta de la variable")
	assert.Contains(t, c.salida, "detén msp-api-dev", "el aviso se imprime siempre")
	soloLoFijo(t, c, "corrida normal")
	// Las credenciales salen del .env leído (sin comillas), no ejecutado.
	for _, l := range c.llamada {
		if strings.HasPrefix(l, "docker exec") {
			assert.Contains(t, l, "-u SYSDBA_PRUEBA -p clave_prueba", l)
		}
	}
}

func TestAplicarDev_EVIS039_SinConfirmacionNoCorreNada(t *testing.T) {
	t.Parallel()
	for _, stdin := range []string{"", "si\n", "no\n"} {
		c := correrAplicar(t, opcionesAplicar{stdin: stdin})
		assert.NotEqual(t, 0, c.codigo, "stdin=%q", stdin)
		assert.Empty(t, c.llamada, "stdin=%q: ninguna llamada a docker ni make", stdin)
	}
	// Control positivo: la palabra exacta sí deja seguir.
	c := correrAplicar(t, opcionesAplicar{stdin: "detenido\n"})
	assert.Equal(t, 0, c.codigo, c.salida)
	assert.Equal(t, pasosCompletos, pasos(c.llamada))
}

func TestAplicarDev_EVIS039_SeDetieneEnCadaFalla(t *testing.T) {
	t.Parallel()
	restaurar := "make fb-restore NAME=antes-visitas-p2-000067-000068"
	hastaConteo := []string{"identidad", "snapshot", "migrate", "cp conteo", "isql conteo"}
	hastaRelleno := []string{"identidad", "snapshot", "migrate", "cp conteo", "isql conteo", "cp relleno", "isql relleno"}
	casos := []struct {
		nombre    string
		fake      map[string]string
		hasta     []string
		debeDecir string
	}{
		{"contexto no default", map[string]string{"contexto": "desktop-linux"}, []string{"identidad"}, "no default"},
		{"contexto remoto", map[string]string{"endpoint": "tcp://servidor-prod:2375"}, []string{"identidad"}, "socket local"},
		{"otro contenedor", map[string]string{"identidad": "/otro true"}, []string{"identidad"}, "no cuadra"},
		{"contenedor detenido", map[string]string{"identidad": "/mueblera-firebird false"}, []string{"identidad"}, "no cuadra"},
		{"snapshot falla", map[string]string{"snapshot_rc": "1"}, []string{"identidad", "snapshot"}, "snapshot falló"},
		{"snapshot sin archivo", map[string]string{"snapshot_sin_archivo": "1"}, []string{"identidad", "snapshot"}, "no está el snapshot"},
		{
			"SQLSTATE con código 0",
			map[string]string{"migrate": "Statement failed, SQLSTATE = 42S02\nunknown\n"},
			[]string{"identidad", "snapshot", "migrate"},
			restaurar,
		},
		{"migrate con código 2", map[string]string{"migrate_rc": "2"}, []string{"identidad", "snapshot", "migrate"}, restaurar},
		{"un día de más de 10,000", map[string]string{"conteo": conteoGrande}, hastaConteo, "--horas 12"},
		{"SQLSTATE en el conteo", map[string]string{"conteo": "Statement failed, SQLSTATE = 42000\n"}, hastaConteo, "SQLSTATE en el conteo"},
		{"tanda atorada", map[string]string{"relleno": rellenoAtora}, hastaRelleno, "atoradas"},
		{
			"SQLSTATE en el relleno",
			map[string]string{"relleno": rellenoBueno + "Statement failed, SQLSTATE = 40001\n"},
			hastaRelleno,
			"SQLSTATE en el relleno",
		},
		{"relleno sin tandas", map[string]string{"relleno": "\n"}, hastaRelleno, "ninguna tanda"},
	}
	for _, tc := range casos {
		c := correrAplicar(t, opcionesAplicar{fake: tc.fake, args: ya()})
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

	c := correrAplicar(t, opcionesAplicar{fake: map[string]string{"conteo": tandasBuenas}, args: ya("--horas", "12")})
	assert.Equal(t, 0, c.codigo, c.salida)
	assert.Equal(t, pasosCompletos, pasos(c.llamada))
	conteo, err := os.ReadFile(filepath.Join(c.captura, "visitas-p2-conteo.sql"))
	require.NoError(t, err)
	assert.Contains(t, string(conteo), "EXTRACT(HOUR FROM FECHA) / 12", "el conteo agrupa por tanda de 12 h")

	c = correrAplicar(t, opcionesAplicar{fake: map[string]string{"conteo": tandaGrande}, args: ya("--horas", "12")})
	assert.NotEqual(t, 0, c.codigo)
	assert.Equal(t, []string{"identidad", "snapshot", "migrate", "cp conteo", "isql conteo"}, pasos(c.llamada))
	assert.Contains(t, c.salida, "10001")
}

// Nada desvía contenedor ni base. Cada caso cambia UNA cosa respecto de lo
// fijo. Los tres últimos son los desvíos que el revisor midió con falsos
// sobre la versión anterior: un .env con prueba=1 que encendía el modo de
// prueba, MAKEFILES con un override que le ganaba a la línea de comandos de
// make (con make real llevó gbak a servidor-prod) y un .env enlazado a un
// archivo de fuera.
// marcaEnvEjecutado es el archivo que crearía un .env si alguien lo ejecutara.
const marcaEnvEjecutado = "/tmp/msp-visitas-t06-env-ejecutado"

func TestAplicarDev_EVIS039_NadaDesviaContenedorNiBase(t *testing.T) {
	t.Parallel()
	_ = os.Remove(marcaEnvEjecutado)
	casos := map[string]opcionesAplicar{
		"entorno: base remota":     {env: map[string]string{"FB_DATABASE": "servidor-prod:/x/BASE.FDB"}},
		"entorno: otra base local": {env: map[string]string{"FB_DATABASE": "/otra/BASE.FDB"}},
		"entorno: otro contenedor": {env: map[string]string{"FB_CONTAINER": "otro-contenedor"}},
		"bandera: base remota":     {env: map[string]string{"MSP_GUION_PRUEBA": "1", "FB_DATABASE": "servidor-prod:/x/BASE.FDB"}},
		"bandera: host local":      {env: map[string]string{"MSP_GUION_PRUEBA": "1", "FB_DATABASE": "localhost:/firebird/data/MUEBLERA.FDB"}},
		".env: otra base":          {dotenv: texto(envBueno + "FB_DATABASE=/otra/BASE.FDB\n")},
		".env: contenedor":         {dotenv: texto(envBueno + "FB_CONTAINER=otro-contenedor\n")},
		".env: PATH":               {dotenv: texto(envBueno + "PATH=/tmp/malo\n")},
		".env: override de make":   {dotenv: texto(envBueno + "override FB_DATABASE = servidor-prod:/x/BASE.FDB\n")},
		".env: $(shell)":           {dotenv: texto(envBueno + "FB_USER=$(shell touch " + marcaEnvEjecutado + ")\n")},
		".env ausente":             {preparar: func(_, repo string) { require.NoError(t, os.Remove(filepath.Join(repo, ".env"))) }},
		// Desvío 1 del revisor: el .env encendía el modo de prueba.
		"desvío 1: .env prueba=1": {
			env:    map[string]string{"FB_CONTAINER": "otro-contenedor"},
			dotenv: texto("prueba=1\n" + envBueno),
		},
		"desvío 1: .env MSP_GUION_PRUEBA=1": {
			env:    map[string]string{"FB_CONTAINER": "otro-contenedor"},
			dotenv: texto(envBueno + "MSP_GUION_PRUEBA=1\n"),
		},
		// Desvíos 4 y 5 del revisor: el Makefile hace include .env + export,
		// así que DOCKER_HOST o DOCKER_CONTEXT en el .env llevarían docker a
		// otro daemon. Solo pasan las claves de la lista blanca.
		"desvío 4: .env DOCKER_HOST":    {dotenv: texto(envBueno + "DOCKER_HOST=tcp://servidor-prod:2375\n")},
		"desvío 4: .env DOCKER_CONTEXT": {dotenv: texto(envBueno + "DOCKER_CONTEXT=produccion\n")},
		".env: HOME":                    {dotenv: texto(envBueno + "HOME=/tmp/otro\n")},
		".env: clave desconocida":       {dotenv: texto(envBueno + "CLAVE_NUEVA=1\n")},
		// Desvío 3 del revisor: .env enlace a un archivo de fuera.
		"desvío 3: .env enlazado afuera": {preparar: func(dir, repo string) {
			afuera := filepath.Join(dir, "afuera.env")
			require.NoError(t, os.WriteFile(afuera, []byte(envBueno), 0o600))
			require.NoError(t, os.Remove(filepath.Join(repo, ".env")))
			require.NoError(t, os.Symlink(afuera, filepath.Join(repo, ".env")))
		}},
	}
	for nombre, o := range casos {
		o.args = ya()
		c := correrAplicar(t, o)
		assert.NotEqual(t, 0, c.codigo, "%s: %s", nombre, c.salida)
		assert.Empty(t, c.llamada, "%s: ninguna llamada a docker ni make", nombre)
		assert.Contains(t, c.salida, "ALTO", nombre)
		assert.NotContains(t, strings.Join(c.llamada, "\n"), "otro-contenedor", nombre)
	}
	_, err := os.Stat(marcaEnvEjecutado)
	assert.True(t, os.IsNotExist(err), "el .env no se ejecuta")

	// Desvío 2 del revisor: MAKEFILES, MAKEFLAGS y GNUMAKEFLAGS no llegan a
	// make, y make solo recibe PATH y HOME del entorno.
	c := correrAplicar(t, opcionesAplicar{args: ya(), env: map[string]string{
		"MAKEFILES": "/tmp/override.mk", "MAKEFLAGS": "-e", "GNUMAKEFLAGS": "-e",
	}})
	require.Equal(t, 0, c.codigo, c.salida)
	assert.Equal(t, pasosCompletos, pasos(c.llamada))
	soloLoFijo(t, c, "desvío 2")
	for _, v := range []string{"MAKEFILES=", "MAKEFLAGS=", "GNUMAKEFLAGS=", "FB_SNAPSHOTS_DIR=", "FB_DATABASE="} {
		for l := range strings.SplitSeq(c.makeEnv, "\n") {
			assert.False(t, strings.HasPrefix(l, v), "make no recibe %s en el entorno: %s", v, l)
		}
	}
	assert.Contains(t, c.makeEnv, "\nPATH=", "make recibe PATH")

	// Desvío 5 del revisor: HOME (y con él ~/.docker/config.json y su
	// currentContext) y DOCKER_HOST del entorno no llegan a docker ni a make:
	// los dos reciben DOCKER_CONTEXT=default y HOME = DOCKER_CONFIG = un
	// directorio temporal vacío.
	homeAjeno := filepath.Join(t.TempDir(), "home-ajeno")
	require.NoError(t, os.MkdirAll(filepath.Join(homeAjeno, ".docker"), 0o755))
	require.NoError(t, os.WriteFile(filepath.Join(homeAjeno, ".docker", "config.json"),
		[]byte(`{"currentContext":"produccion"}`), 0o600))
	c = correrAplicar(t, opcionesAplicar{args: ya(), env: map[string]string{
		"HOME": homeAjeno, "DOCKER_HOST": "tcp://servidor-prod:2375", "DOCKER_CONTEXT": "produccion",
		"DOCKER_CONFIG": filepath.Join(homeAjeno, ".docker"),
	}})
	require.Equal(t, 0, c.codigo, c.salida)
	soloLoFijo(t, c, "desvío 5")
	for nombre, e := range map[string]string{"docker": c.dockEnv, "make": c.makeEnv} {
		require.NotEmpty(t, e, nombre)
		for bloque := range strings.SplitSeq(e, "== ") {
			if strings.TrimSpace(bloque) == "" {
				continue
			}
			vars := map[string]string{}
			for l := range strings.SplitSeq(bloque, "\n") {
				if k, v, ok := strings.Cut(l, "="); ok {
					vars[k] = v
				}
			}
			assert.Equal(t, "default", vars["DOCKER_CONTEXT"], "%s: %s", nombre, bloque)
			assert.NotContains(t, vars, "DOCKER_HOST", "%s", nombre)
			assert.NotEmpty(t, vars["DOCKER_CONFIG"], "%s", nombre)
			assert.NotContains(t, vars["DOCKER_CONFIG"], "home-ajeno", "%s", nombre)
			assert.Equal(t, vars["DOCKER_CONFIG"], vars["HOME"], "%s: HOME es el directorio aislado", nombre)
			if nombre == "docker" {
				assert.Equal(t, "0", vars["DOCKER_CONFIG_ARCHIVOS"], "DOCKER_CONFIG vacío")
			}
		}
	}

	// Controles positivos: sin desvío corre y va contra lo fijo; con la
	// bandera de prueba se acepta un contenedor propio.
	c = correrAplicar(t, opcionesAplicar{args: ya()})
	require.Equal(t, 0, c.codigo, c.salida)
	soloLoFijo(t, c, "control")
	c = correrAplicar(t, opcionesAplicar{args: ya(), env: map[string]string{"MSP_GUION_PRUEBA": "1", "FB_CONTAINER": "contenedor-falso"}})
	require.Equal(t, 0, c.codigo, c.salida)
	assert.Contains(t, strings.Join(c.llamada, "\n"), "contenedor-falso", "la bandera sí permite un contenedor propio")
}

// Un snapshot con el mismo nombre ya existente se rechaza antes del paso 1:
// si gbak fallara, la comprobación de que el archivo existe aceptaría el viejo.
func TestAplicarDev_EVIS039_SnapshotViejoDetiene(t *testing.T) {
	t.Parallel()
	c := correrAplicar(t, opcionesAplicar{args: ya(), preparar: func(dir, _ string) {
		require.NoError(t, os.MkdirAll(filepath.Join(dir, "snapshots"), 0o755))
		require.NoError(t, os.WriteFile(filepath.Join(dir, "snapshots", "antes-visitas-p2-000067-000068.fbk"), []byte("viejo"), 0o600))
	}})
	assert.NotEqual(t, 0, c.codigo)
	assert.Empty(t, c.llamada, "ni siquiera intenta el snapshot")
	assert.Contains(t, c.salida, "ya existe")

	// Control positivo: sin el archivo viejo, corre.
	c = correrAplicar(t, opcionesAplicar{args: ya()})
	assert.Equal(t, 0, c.codigo, c.salida)
}

// La restauración que se imprime se puede pegar desde cualquier directorio y
// tampoco hereda MAKEFILES.
func TestAplicarDev_EVIS039_RestauracionEmpiezaConCdALaRaiz(t *testing.T) {
	t.Parallel()
	c := correrAplicar(t, opcionesAplicar{args: ya(), fake: map[string]string{"migrate_rc": "2"}})
	assert.NotEqual(t, 0, c.codigo)
	assert.Contains(t, c.salida, "cd "+c.repo+" && env -u MAKEFILES -u MAKEFLAGS -u GNUMAKEFLAGS make fb-restore NAME=antes-visitas-p2-000067-000068")
}
