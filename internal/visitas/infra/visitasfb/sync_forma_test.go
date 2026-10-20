//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// canalesDeBajada son las funciones que entregan filas de la bajada de visitas
// (spec §5.4.1, I4) y la lectura de visitas de la agenda del servidor (Tarea
// 11, spec §5.5, E-VIS-069): la agenda deriva sobre lo mismo que el teléfono
// puede bajar.
var canalesDeBajada = []string{"SyncPorZona", "DigestZona", "IDsZona", "ByIDsZona", "VisitasDeAgenda"}

// fuentesDelPaquete devuelve, por archivo, el texto de cada .go del paquete
// que no es de prueba.
func fuentesDelPaquete(t *testing.T) map[string][]byte {
	t.Helper()
	archivos, err := filepath.Glob("*.go")
	require.NoError(t, err)
	out := map[string][]byte{}
	for _, a := range archivos {
		if strings.HasSuffix(a, "_test.go") {
			continue
		}
		b, err := os.ReadFile(a)
		require.NoError(t, err)
		out[a] = b
	}
	require.NotEmpty(t, out)
	return out
}

// cuerposDeFunciones devuelve el texto del cuerpo de cada función (o método)
// nombrada en fuentes, por nombre.
func cuerposDeFunciones(t *testing.T, fuentes map[string][]byte) map[string]string {
	t.Helper()
	out := map[string]string{}
	for nombre, src := range fuentes {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, nombre, src, 0)
		require.NoError(t, err)
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ini, fin := fset.Position(fn.Body.Pos()).Offset, fset.Position(fn.Body.End()).Offset
			out[fn.Name.Name] += string(src[ini:fin])
		}
	}
	return out
}

// faltaElPredicado devuelve los canales cuyo cuerpo no arma su WHERE con
// whereBajada (el predicado único + la marca segura).
func faltaElPredicado(cuerpos map[string]string, canales []string) []string {
	var faltan []string
	for _, c := range canales {
		if !strings.Contains(cuerpos[c], "whereBajada(") {
			faltan = append(faltan, c)
		}
	}
	return faltan
}

// TestPredicado_LoUsanLosTresCanales (spec §5.4.6, I4): sync, digest, ids y
// by-ids arman su WHERE con whereBajada; whereBajada es el único que llama a
// predicadoZona y el único que agrega la marca; y `ZONA_CLIENTE_ID = ?` solo
// se escribe en predicado.go. Así ningún canal puede derivar.
func TestPredicado_LoUsanLosTresCanales(t *testing.T) {
	t.Parallel()
	fuentes := fuentesDelPaquete(t)
	cuerpos := cuerposDeFunciones(t, fuentes)

	for _, c := range canalesDeBajada {
		require.Contains(t, cuerpos, c, "el canal %s existe", c)
	}
	assert.Empty(t, faltaElPredicado(cuerpos, canalesDeBajada), "todo canal arma su WHERE con whereBajada")

	w := cuerpos["whereBajada"]
	assert.Contains(t, w, "predicadoZona(", "whereBajada usa el predicado único")
	assert.Contains(t, w, ".UPDATED_AT <= ?", "whereBajada agrega la marca segura")

	for nombre, cuerpo := range cuerpos {
		if nombre == "whereBajada" {
			continue
		}
		assert.NotContains(t, cuerpo, "predicadoZona(", "%s no arma el predicado por su cuenta", nombre)
	}
	for archivo, src := range fuentes {
		if archivo == "predicado.go" {
			assert.Contains(t, string(src), "ZONA_CLIENTE_ID = ?", "control positivo: la búsqueda sí lo encuentra en predicado.go")
			continue
		}
		assert.NotContains(t, string(src), "ZONA_CLIENTE_ID = ?", "%s no escribe el predicado", archivo)
	}

	// Control positivo del verificador: un canal sin whereBajada se detecta.
	assert.Equal(t, []string{"X"}, faltaElPredicado(map[string]string{"X": `q := "SELECT ID FROM MSP_VISITAS v WHERE v.ZONA_CLIENTE_ID = ?"`}, []string{"X"}))
}

// canalesDeTareas son las cuatro funciones que entregan la bajada de tareas
// (plan P3 Tarea 4, I4).
var canalesDeTareas = []string{"SyncTareasPorZona", "DigestTareasZona", "IDsTareasZona", "ByIDsTareasZona"}

// TestPredicadoTareas_LoUsanLosCuatroCanales_EVIS093 (I4 para tareas): los
// cuatro canales arman su WHERE con whereBajadaTareas; whereBajadaTareas usa
// predicadoTareasZona y agrega la marca; fuera de él, solo ListarPorZona (el
// listado del escritorio, sin marca) llama al predicado. Que
// `ZONA_CLIENTE_ID = ?` solo esté en predicado.go ya lo exige
// TestPredicado_LoUsanLosTresCanales para todo el paquete.
func TestPredicadoTareas_LoUsanLosCuatroCanales_EVIS093(t *testing.T) {
	t.Parallel()
	cuerpos := cuerposDeFunciones(t, fuentesDelPaquete(t))
	var faltan []string
	for _, c := range canalesDeTareas {
		require.Contains(t, cuerpos, c, "el canal %s existe", c)
		if !strings.Contains(cuerpos[c], "whereBajadaTareas(") {
			faltan = append(faltan, c)
		}
	}
	assert.Empty(t, faltan, "todo canal de tareas arma su WHERE con whereBajadaTareas")

	w := cuerpos["whereBajadaTareas"]
	assert.Contains(t, w, "predicadoTareasZona(", "whereBajadaTareas usa el predicado de tareas")
	assert.Contains(t, w, ".UPDATED_AT <= ?", "whereBajadaTareas agrega la marca segura")
	for nombre, cuerpo := range cuerpos {
		if nombre == "whereBajadaTareas" || nombre == "ListarPorZona" {
			continue
		}
		assert.NotContains(t, cuerpo, "predicadoTareasZona(", "%s no arma el predicado de tareas por su cuenta", nombre)
	}
}

// reJoinNoLeft encuentra un JOIN que no es LEFT JOIN (INNER, CROSS, a secas…).
var reJoinNoLeft = regexp.MustCompile(`(?i)(^|[^A-Z_])((INNER|CROSS|RIGHT|FULL|NATURAL)\s+(OUTER\s+)?JOIN|JOIN)\b`)

func joinsQueNoSonLeft(sql string) []string {
	var out []string
	limpio := regexp.MustCompile(`(?i)LEFT\s+(OUTER\s+)?JOIN`).ReplaceAllString(sql, "LEFT_JOIN_OK")
	for _, m := range reJoinNoLeft.FindAllString(limpio, -1) {
		out = append(out, strings.TrimSpace(m))
	}
	return out
}

// TestPredicado_SinInnerJoin (COBRANZA-SYNC.md:211-214): la entrega de una
// visita no puede depender de que exista su cliente, su zona o su venta.
// Ninguna sentencia de la bajada (sync_repo.go y las columnas que selecciona)
// ni de la agenda (agenda_repo.go, E-VIS-069) tiene un JOIN que no sea LEFT:
// un pago o una cuenta tampoco puede desaparecer de la agenda porque falte su
// cliente o su documento.
func TestPredicado_SinInnerJoin(t *testing.T) {
	t.Parallel()
	fuentes := fuentesDelPaquete(t)
	for _, archivo := range []string{"sync_repo.go", "agenda_repo.go", "tareas_repo.go"} {
		src, ok := fuentes[archivo]
		require.True(t, ok, "%s existe", archivo)
		assert.Empty(t, joinsQueNoSonLeft(string(src)), archivo)
	}
	assert.Empty(t, joinsQueNoSonLeft(selectVisitaZonaCols), "selectVisitaZonaCols")
	assert.Empty(t, joinsQueNoSonLeft(whereBajada("v")), "whereBajada")
	assert.Empty(t, joinsQueNoSonLeft(whereBajadaTareas("t")), "whereBajadaTareas")

	// Control positivo de la búsqueda.
	assert.NotEmpty(t, joinsQueNoSonLeft("FROM MSP_VISITAS v INNER JOIN CLIENTES c ON c.CLIENTE_ID = v.CLIENTE_ID"))
	assert.NotEmpty(t, joinsQueNoSonLeft("FROM MSP_VISITAS v JOIN CLIENTES c ON 1=1"))
	assert.Empty(t, joinsQueNoSonLeft("FROM MSP_VISITAS v LEFT JOIN CLIENTES c ON 1=1 LEFT OUTER JOIN X x ON 1=1"))
}

// TestWhereBajada_Fragmento fija el texto exacto y el orden de argsBajada:
// el predicado de spec §5.4.2 y la marca segura al final.
func TestWhereBajada_Fragmento(t *testing.T) {
	t.Parallel()
	assert.Equal(t,
		"v.ZONA_CLIENTE_ID = ? AND v.UPDATED_AT IS NOT NULL AND v.FECHA >= ? AND v.UPDATED_AT <= ?",
		whereBajada("v"))
}

// quitaPermitidoDeNota borra la única mención legítima de NOTA en la bajada
// (CAST(NULL ...) AS NOTA) y los comentarios //; lo que quede con NOTA, con
// `*` o con `.*` lee la columna de alguna forma.
func quitaPermitidoDeNota(sql string) string {
	sinComentarios := regexp.MustCompile(`(?m)//.*$`).ReplaceAllString(sql, "")
	permitido := regexp.MustCompile(`(?i)CAST\(\s*NULL\s+AS\s+[A-Z0-9_(), ]+?\)\s+AS\s+NOTA\b`)
	return permitido.ReplaceAllString(sinComentarios, "")
}

func mencionaNota(sql string) bool {
	resto := quitaPermitidoDeNota(sql)
	return regexp.MustCompile(`(?i)\bNOTA\b`).MatchString(resto) ||
		regexp.MustCompile(`(?i)SELECT\s+(FIRST\s+\?\s+)?\*|\w\.\*`).MatchString(resto)
}

// TestBajadaNuncaLeeNota_EVIS066 guarda en el origen la decisión del dueño
// (2026-10-19, E-VIS-066 adenda): ninguna consulta de la bajada por zona
// (sync, digest, ids, by-ids) referencia la columna NOTA salvo como
// CAST(NULL ...) AS NOTA. Ni lectura directa, ni LENGTH(v.NOTA) metido en otra
// columna, ni `*`. Revisa las constantes SQL y todos los .go no-test del paquete
// (menos repo.go) sin comentarios. NO cubre una cadena partida ("v.NO"+"TA").
func TestBajadaNuncaLeeNota_EVIS066(t *testing.T) {
	t.Parallel()
	consultas := map[string]string{
		"selectVisitaZonaCols": selectVisitaZonaCols,
		"syncPorZonaBaseSQL":   syncPorZonaBaseSQL,
		"digestZonaBaseSQL":    digestZonaBaseSQL,
		"idsZonaBaseSQL":       idsZonaBaseSQL,
		"byIDsZonaBaseSQL":     byIDsZonaBaseSQL,
		"whereBajada":          whereBajada("v"),
	}
	for nombre, sql := range consultas {
		assert.False(t, mencionaNota(sql), "%s referencia NOTA o *", nombre)
	}
	// Todos los .go no-test del paquete, salvo repo.go: ahí vive la escritura
	// y la lectura de UNA visita (INSERT/SELECT por id), que sí usan NOTA y no
	// son la bajada. Un archivo nuevo entra al escaneo solo.
	//
	// Alcance (P3 Tarea 4, E-VIS-093): la guarda es de la nota de VISITA.
	// tareas_repo.go queda fuera porque la nota de la TAREA sí viaja
	// (decisión del dueño, 2026-10-20) y ese archivo lee MSP_TAREAS_VISITA.NOTA;
	// a cambio, tareas_repo.go no puede nombrar MSP_VISITAS, así que ninguna
	// consulta de visitas se esconde en la excepción.
	fuentes := fuentesDelPaquete(t)
	require.Contains(t, fuentes, "sync_repo.go")
	require.Contains(t, fuentes, "repo.go", "la excepción apunta a un archivo que existe")
	require.Contains(t, fuentes, "tareas_repo.go", "la excepción apunta a un archivo que existe")
	for archivo, src := range fuentes {
		switch archivo {
		case "repo.go":
			continue
		case "tareas_repo.go":
			assert.False(t, nombraMSPVisitas(string(src)), "tareas_repo.go no lee MSP_VISITAS")
			continue
		}
		assert.False(t, mencionaNota(string(src)), "%s referencia NOTA o * fuera de CAST(NULL) AS NOTA", archivo)
	}
	assert.True(t, nombraMSPVisitas("SELECT v.NOTA FROM MSP_VISITAS v"), "control positivo: encuentra MSP_VISITAS")
	assert.False(t, nombraMSPVisitas("SELECT t.NOTA FROM MSP_TAREAS_VISITA t; MSP_VISITAS_IMAGENES"), "no confunde MSP_TAREAS_VISITA ni MSP_VISITAS_IMAGENES")
	assert.False(t, nombraMSPVisitas("// nunca lee MSP_VISITAS\nconst q = 1"), "un comentario no cuenta")

	// Control positivo: la búsqueda sí encuentra cada forma prohibida y deja
	// pasar la permitida; y la constante real sí contiene la forma permitida.
	assert.True(t, mencionaNota(`SELECT COALESCE(v.nota, '') AS NOTA FROM MSP_VISITAS v`))
	assert.True(t, mencionaNota(`SELECT v."NOTA" AS OBS FROM MSP_VISITAS v`))
	assert.True(t, mencionaNota("SELECT v.NOTA FROM MSP_VISITAS v"))
	assert.True(t, mencionaNota("SELECT LENGTH(v.NOTA) AS COBRADOR FROM MSP_VISITAS v"))
	assert.True(t, mencionaNota("SELECT v.* FROM MSP_VISITAS v"))
	assert.True(t, mencionaNota("SELECT * FROM MSP_VISITAS"))
	assert.False(t, mencionaNota("SELECT CAST(NULL AS VARCHAR(1)) AS NOTA FROM MSP_VISITAS v"))
	assert.Contains(t, selectVisitaZonaCols, "AS NOTA", "la forma permitida existe en la constante real")
}

// nombraMSPVisitas dice si el código (sin comentarios //) nombra la tabla
// MSP_VISITAS (no MSP_VISITAS_IMAGENES ni MSP_TAREAS_VISITA).
func nombraMSPVisitas(src string) bool {
	sinComentarios := regexp.MustCompile(`(?m)//.*$`).ReplaceAllString(src, "")
	return regexp.MustCompile(`(?i)\bMSP_VISITAS\b`).MatchString(sinComentarios)
}
