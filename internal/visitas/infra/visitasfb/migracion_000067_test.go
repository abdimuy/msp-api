package visitasfb_test

// Pruebas de forma de las migraciones 000067 (columnas de compromiso en
// MSP_VISITAS) y 000068 (generaciones de bajada de visitas y tareas).
// E-VIS-039. No necesitan base: leen los archivos .sql.
//
// Lo que guardan:
//   - CLAUDE.md §1: sin DEFAULT, trigger, CHECK, procedimiento ni generador.
//   - I9: el estado del compromiso no tiene columna.
//   - 000067 solo hace ADD nullable, el índice del cursor y su registro; el
//     down quita exactamente lo que el up agrega.
//   - 000068 solo toca las filas visitas/tareas, con UPDATED_AT literal.
//   - Spec §5.4.7: ninguna ruta de internal/ borra filas de MSP_VISITAS.
//
// Cada buscador tiene su control positivo: una entrada que sí debe
// encontrar, para que una ausencia sea hallazgo y no un buscador roto.

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const dirMigraciones = "../../../../migrations-firebird"

var (
	reComentarioBloque = regexp.MustCompile(`(?s)/\*.*?\*/`)
	reComentarioLinea  = regexp.MustCompile(`--[^\n]*`)
	reEspacios         = regexp.MustCompile(`\s+`)
	reAddColumna       = regexp.MustCompile(`^ALTER TABLE MSP_VISITAS ADD ([A-Z_]+) (INTEGER|BIGINT|DATE|TIMESTAMP|CHAR\(\d+\) CHARACTER SET ASCII)$`)
	reDropColumna      = regexp.MustCompile(`^ALTER TABLE MSP_VISITAS DROP ([A-Z_]+)$`)
	reInsertEpoch      = regexp.MustCompile(`^INSERT INTO MSP_CFG_SYNC_EPOCH \(RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT\) VALUES \('(VISITAS|TAREAS)', 0, 0, '[^']*', CAST\('\d{4}-\d{2}-\d{2} 00:00:00' AS TIMESTAMP\)\)$`)
	reBorraVisitas     = regexp.MustCompile(`(?i)DELETE\s+FROM\s+"?(MSP_VISITAS|MSP_TAREAS_VISITA)"?([^A-Za-z0-9_]|$)`)
)

// sinComentarios quita los comentarios «--» y «/* */» de un texto SQL.
func sinComentarios(sql string) string {
	return reComentarioLinea.ReplaceAllString(reComentarioBloque.ReplaceAllString(sql, " "), " ")
}

// sentencias devuelve las sentencias del archivo, sin comentarios, en
// mayúsculas, con los espacios colapsados y sin el «;» final.
func sentencias(t *testing.T, archivo string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dirMigraciones, archivo))
	require.NoError(t, err, archivo)
	return partirSentencias(string(b))
}

func partirSentencias(sql string) []string {
	var out []string
	for s := range strings.SplitSeq(strings.ToUpper(sinComentarios(sql)), ";") {
		s = strings.TrimSpace(reEspacios.ReplaceAllString(s, " "))
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

// Prohibidos de CLAUDE.md §1, buscados como palabra completa, y de I9: ningún
// identificador que contenga ESTADO (el estado del compromiso se deriva).
var (
	reProhibido = regexp.MustCompile(`(^|[^A-Z0-9_])(DEFAULT|TRIGGER|PROCEDURE|CHECK|GENERATOR|SEQUENCE|IDENTITY|GEN_ID)([^A-Z0-9_]|$)`)
	reEstado    = regexp.MustCompile(`[A-Z0-9_]*ESTADO[A-Z0-9_]*`)
)

func prohibidosEn(sents []string) []string {
	var hallados []string
	for _, s := range sents {
		if m := reProhibido.FindStringSubmatch(s); m != nil {
			hallados = append(hallados, m[2])
		}
		if m := reEstado.FindString(s); m != "" {
			hallados = append(hallados, m)
		}
	}
	return hallados
}

// TestMigracionesDeVisitas_EVIS039_EVIS090_SinLogicaEnLaBase cubre todas las
// migraciones de visitas: 000067 y 000068 (P2, E-VIS-039) y 000069
// (MSP_TAREAS_VISITA, P3, E-VIS-090).
func TestMigracionesDeVisitas_EVIS039_EVIS090_SinLogicaEnLaBase(t *testing.T) {
	t.Parallel()
	for _, f := range []string{
		"000067_msp_visitas_compromisos.up.sql",
		"000067_msp_visitas_compromisos.down.sql",
		"000068_msp_cfg_sync_epoch_visitas_tareas.up.sql",
		"000068_msp_cfg_sync_epoch_visitas_tareas.down.sql",
		"000069_create_msp_tareas_visita.up.sql",
		"000069_create_msp_tareas_visita.down.sql",
	} {
		assert.Empty(t, prohibidosEn(sentencias(t, f)), f)
	}

	// Control positivo del buscador: cada forma prohibida se encuentra, y un
	// comentario no cuenta.
	for _, sql := range []string{
		"ALTER TABLE MSP_VISITAS ADD X INTEGER DEFAULT 0;",
		"CREATE TRIGGER T FOR MSP_VISITAS BEFORE INSERT AS BEGIN END;",
		"CREATE PROCEDURE P AS BEGIN END;",
		"ALTER TABLE MSP_VISITAS ADD CONSTRAINT C CHECK (X > 0);",
		"CREATE SEQUENCE S;",
		"ALTER TABLE MSP_VISITAS ADD PROMESA_ESTADO VARCHAR(10);",
		"ALTER TABLE MSP_VISITAS ADD ESTADO VARCHAR(10);",
	} {
		assert.NotEmpty(t, prohibidosEn(partirSentencias(sql)), "control positivo: %s", sql)
	}
	assert.Empty(t, prohibidosEn(partirSentencias("-- el estado no tiene DEFAULT\nCOMMIT;")),
		"control positivo: un comentario no cuenta")
}

// columnasEsperadas es la tabla de spec §5.1, en el orden del up.
var columnasEsperadas = []string{
	"PROMESA_VENTA_ID", "PROMESA_FECHA", "PROMESA_MONTO_CENTAVOS",
	"CITA_FECHA", "CITA_HORA", "UPDATED_AT", "CREATED_BY",
}

func TestMigracion000067_EVIS039_SoloAddNullableIndiceYRegistro(t *testing.T) {
	t.Parallel()
	var agregadas []string
	tipos := map[string]string{}
	for _, s := range sentencias(t, "000067_msp_visitas_compromisos.up.sql") {
		if m := reAddColumna.FindStringSubmatch(s); m != nil {
			agregadas = append(agregadas, m[1])
			tipos[m[1]] = m[2]
			continue
		}
		switch s {
		case "COMMIT",
			"CREATE INDEX IDX_MSP_VISITAS_ZONA_UPD ON MSP_VISITAS (ZONA_CLIENTE_ID, UPDATED_AT, ID)",
			"SET STATISTICS INDEX IDX_MSP_VISITAS_ZONA_UPD",
			"INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT) VALUES (67, '000067_MSP_VISITAS_COMPROMISOS', CURRENT_TIMESTAMP)":
			continue
		}
		t.Errorf("sentencia no permitida en 000067 (solo ADD nullable, índice y registro): %q", s)
	}
	assert.Equal(t, columnasEsperadas, agregadas)
	// E-VIS-014: las fechas civiles son DATE, nunca TIMESTAMP.
	assert.Equal(t, map[string]string{
		"PROMESA_VENTA_ID":       "INTEGER",
		"PROMESA_FECHA":          "DATE",
		"PROMESA_MONTO_CENTAVOS": "BIGINT",
		"CITA_FECHA":             "DATE",
		"CITA_HORA":              "CHAR(5) CHARACTER SET ASCII",
		"UPDATED_AT":             "TIMESTAMP",
		"CREATED_BY":             "CHAR(36) CHARACTER SET ASCII",
	}, tipos)

	// Control positivo: el patrón de ADD rechaza NOT NULL y un tipo flotante.
	for _, s := range []string{
		"ALTER TABLE MSP_VISITAS ADD UPDATED_AT TIMESTAMP NOT NULL",
		"ALTER TABLE MSP_VISITAS ADD PROMESA_MONTO DOUBLE PRECISION",
	} {
		assert.False(t, reAddColumna.MatchString(s), "control positivo: %s", s)
	}
}

func TestMigracion000067_EVIS039_DownQuitaExactamenteLoDelUp(t *testing.T) {
	t.Parallel()
	var quitadas []string
	indiceQuitado, registroQuitado := false, false
	for _, s := range sentencias(t, "000067_msp_visitas_compromisos.down.sql") {
		if m := reDropColumna.FindStringSubmatch(s); m != nil {
			quitadas = append(quitadas, m[1])
			continue
		}
		switch s {
		case "COMMIT":
		case "DROP INDEX IDX_MSP_VISITAS_ZONA_UPD":
			indiceQuitado = true
		case "DELETE FROM MSP_MIGRATIONS WHERE ID = 67":
			registroQuitado = true
		default:
			t.Errorf("sentencia no permitida en el down de 000067: %q", s)
		}
	}
	esperado := slices.Clone(columnasEsperadas)
	slices.Reverse(esperado)
	assert.Equal(t, esperado, quitadas, "el down quita las siete columnas en orden inverso")
	assert.True(t, indiceQuitado, "el down quita IDX_MSP_VISITAS_ZONA_UPD")
	assert.True(t, registroQuitado, "el down borra el registro 67 de MSP_MIGRATIONS")
}

func TestMigracion000068_EVIS039_SoloFilasVisitasYTareas(t *testing.T) {
	t.Parallel()
	var recursos []string
	for _, s := range sentencias(t, "000068_msp_cfg_sync_epoch_visitas_tareas.up.sql") {
		if m := reInsertEpoch.FindStringSubmatch(s); m != nil {
			recursos = append(recursos, m[1])
			continue
		}
		switch s {
		case "COMMIT",
			"INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT) VALUES (68, '000068_MSP_CFG_SYNC_EPOCH_VISITAS_TAREAS', CURRENT_TIMESTAMP)":
			continue
		}
		t.Errorf("sentencia no permitida en 000068: %q", s)
	}
	assert.Equal(t, []string{"VISITAS", "TAREAS"}, recursos)

	down := sentencias(t, "000068_msp_cfg_sync_epoch_visitas_tareas.down.sql")
	assert.Equal(t, []string{
		"DELETE FROM MSP_CFG_SYNC_EPOCH WHERE RECURSO IN ('VISITAS', 'TAREAS')",
		"COMMIT",
		"DELETE FROM MSP_MIGRATIONS WHERE ID = 68",
		"COMMIT",
	}, down)

	// Control positivo: una fila de pagos, un UPDATED_AT calculado por la base
	// o un UPDATE no pasan el patrón.
	for _, s := range []string{
		"INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT) VALUES ('PAGOS', 0, 0, 'X', CAST('2026-10-18 00:00:00' AS TIMESTAMP))",
		"INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT) VALUES ('VISITAS', 0, 0, 'X', CURRENT_TIMESTAMP)",
		"UPDATE MSP_CFG_SYNC_EPOCH SET EPOCH = 1 WHERE RECURSO = 'VISITAS'",
	} {
		assert.False(t, reInsertEpoch.MatchString(s), "control positivo: %s", s)
	}
}

// TestNingunaRutaBorraVisitas_EVIS039: spec §5.4.7 e invariante global del
// plan P2. Fuera de las pruebas, nada en internal/ ni en cmd/ borra filas de
// MSP_VISITAS ni de MSP_TAREAS_VISITA; por eso el canal de bajada no tiene
// tombstones.
func TestNingunaRutaBorraVisitas_EVIS039(t *testing.T) {
	t.Parallel()
	hallados := buscarBorrados(t, "../../../../internal", "../../../../cmd")
	assert.Empty(t, hallados, "ninguna ruta borra MSP_VISITAS ni MSP_TAREAS_VISITA (spec §5.4.7)")

	// Control positivo: en un árbol hecho por la prueba, el buscador encuentra
	// el borrado en un .go que no es de prueba, ignora el _test.go y no
	// confunde MSP_VISITAS_IMAGENES con MSP_VISITAS.
	dir := t.TempDir()
	escribir := func(nombre, cuerpo string) {
		require.NoError(t, os.WriteFile(filepath.Join(dir, nombre), []byte(cuerpo), 0o600))
	}
	escribir("repo.go", "package x\nconst q = `delete  from MSP_VISITAS where ID = ?`\n")
	escribir("tareas.go", "package x\nconst q = \"DELETE FROM MSP_TAREAS_VISITA\"\n")
	escribir("imagenes.go", "package x\nconst q = \"DELETE FROM MSP_VISITAS_IMAGENES WHERE ID = ?\"\n")
	escribir("repo_test.go", "package x\nconst q = \"DELETE FROM MSP_VISITAS\"\n")
	assert.ElementsMatch(t,
		[]string{filepath.Join(dir, "repo.go"), filepath.Join(dir, "tareas.go")},
		buscarBorrados(t, dir), "control positivo del buscador")
}

func buscarBorrados(t *testing.T, raices ...string) []string {
	t.Helper()
	var hallados []string
	for _, raiz := range raices {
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
			if reBorraVisitas.Match(b) {
				hallados = append(hallados, p)
			}
			return nil
		})
		require.NoError(t, err, raiz)
	}
	return hallados
}
