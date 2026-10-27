package visitasfb_test

// Prueba de forma de la migración 000069 (MSP_TAREAS_VISITA, spec visitas
// §6.1, plan P3 Tarea 2; E-VIS-090). No necesita base: lee los .sql.
//
// Lo que guarda:
//   - CLAUDE.md §1 sin excepciones (tabla greenfield): sin DEFAULT, trigger,
//     CHECK, procedimiento ni generador (lo cubre también
//     TestMigracionesDeVisitas_EVIS039_EVIS090_SinLogicaEnLaBase).
//   - El estado de la tarea NO tiene columna (spec §6.3): se deriva.
//   - FECHA es DATE, la decisión de E-VIS-014 para fechas civiles.
//   - Columnas, tipos, nulabilidad, PK, FK de REEMPLAZA_A e índices son
//     exactamente los de spec §6.1; el down quita exactamente lo del up.

import (
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const (
	upTareas   = "000069_create_msp_tareas_visita.up.sql"
	downTareas = "000069_create_msp_tareas_visita.down.sql"
)

var reCreateTableTareas = regexp.MustCompile(`^CREATE TABLE MSP_TAREAS_VISITA \((.*)\)$`)

// definicionesTareas es spec §6.1, en el orden del up. CREATED_*/UPDATED_*
// NOT NULL: Go los pone en cada INSERT; CANCELADA_* nulos hasta cancelar.
var definicionesTareas = []string{
	"ID CHAR(36) CHARACTER SET ASCII NOT NULL",
	"VENTA_ID INTEGER NOT NULL",
	"CLIENTE_ID INTEGER NOT NULL",
	"ZONA_CLIENTE_ID INTEGER NOT NULL",
	"FECHA DATE NOT NULL",
	"HORA CHAR(5) CHARACTER SET ASCII",
	"NOTA VARCHAR(500) CHARACTER SET UTF8",
	"REEMPLAZA_A CHAR(36) CHARACTER SET ASCII",
	"CREATED_AT TIMESTAMP NOT NULL",
	"CREATED_BY CHAR(36) CHARACTER SET ASCII NOT NULL",
	"UPDATED_AT TIMESTAMP NOT NULL",
	"UPDATED_BY CHAR(36) CHARACTER SET ASCII NOT NULL",
	"CANCELADA_AT TIMESTAMP",
	"CANCELADA_BY CHAR(36) CHARACTER SET ASCII",
	"CONSTRAINT PK_MSP_TAREAS_VISITA PRIMARY KEY (ID)",
	"CONSTRAINT FK_MSP_TAREAS_VISITA_REEMPLAZA FOREIGN KEY (REEMPLAZA_A) REFERENCES MSP_TAREAS_VISITA (ID)",
}

// partirDefiniciones parte el cuerpo de un CREATE TABLE por las comas de
// primer nivel (las de CHAR(36) o PRIMARY KEY (ID) no cuentan).
func partirDefiniciones(cuerpo string) []string {
	var out []string
	nivel, inicio := 0, 0
	for i, r := range cuerpo {
		switch r {
		case '(':
			nivel++
		case ')':
			nivel--
		case ',':
			if nivel == 0 {
				out = append(out, strings.TrimSpace(cuerpo[inicio:i]))
				inicio = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(cuerpo[inicio:]))
}

// formaUpTareas devuelve las definiciones de la tabla y las sentencias que no
// son ni el CREATE TABLE ni las permitidas.
func formaUpTareas(sents []string) ([]string, []string) {
	var definiciones, ajenas []string
	for _, s := range sents {
		if m := reCreateTableTareas.FindStringSubmatch(s); m != nil {
			definiciones = partirDefiniciones(m[1])
			continue
		}
		switch s {
		case "COMMIT",
			"CREATE INDEX IDX_MSP_TAREAS_ZONA_UPD ON MSP_TAREAS_VISITA (ZONA_CLIENTE_ID, UPDATED_AT, ID)",
			"CREATE INDEX IDX_MSP_TAREAS_VENTA ON MSP_TAREAS_VISITA (VENTA_ID)",
			"INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT) VALUES (69, '000069_CREATE_MSP_TAREAS_VISITA', CURRENT_TIMESTAMP)":
			continue
		}
		ajenas = append(ajenas, s)
	}
	return definiciones, ajenas
}

func TestMigracion000069_EVIS090_TablaIndicesYRegistroExactos(t *testing.T) {
	t.Parallel()
	sents := sentencias(t, upTareas)
	definiciones, ajenas := formaUpTareas(sents)
	assert.Empty(t, ajenas, "sentencias no permitidas en 000069 (solo la tabla, sus dos índices y el registro)")
	assert.Equal(t, definicionesTareas, definiciones)

	// Los dos índices y el registro están (no basta con que nada sobre).
	for _, s := range []string{
		"CREATE INDEX IDX_MSP_TAREAS_ZONA_UPD ON MSP_TAREAS_VISITA (ZONA_CLIENTE_ID, UPDATED_AT, ID)",
		"CREATE INDEX IDX_MSP_TAREAS_VENTA ON MSP_TAREAS_VISITA (VENTA_ID)",
		"INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT) VALUES (69, '000069_CREATE_MSP_TAREAS_VISITA', CURRENT_TIMESTAMP)",
	} {
		assert.Contains(t, sents, s)
	}

	// Control positivo: una columna de estado, una fecha TIMESTAMP o un
	// DEFAULT en la tabla cambian la forma y se detectan.
	for _, romper := range []func(string) string{
		func(s string) string {
			return strings.Replace(s, "NOTA VARCHAR(500) CHARACTER SET UTF8,", "NOTA VARCHAR(500) CHARACTER SET UTF8, ESTADO VARCHAR(20),", 1)
		},
		func(s string) string { return strings.Replace(s, "FECHA DATE NOT NULL", "FECHA TIMESTAMP NOT NULL", 1) },
		func(s string) string {
			return strings.Replace(s, "CREATED_AT TIMESTAMP NOT NULL", "CREATED_AT TIMESTAMP DEFAULT CURRENT_TIMESTAMP NOT NULL", 1)
		},
	} {
		var mutadas []string
		for _, s := range sents {
			mutadas = append(mutadas, romper(s))
		}
		require.NotEqual(t, sents, mutadas, "la mutación debe aplicar")
		defs, _ := formaUpTareas(mutadas)
		assert.NotEqual(t, definicionesTareas, defs, "control positivo")
	}
}

func TestMigracion000069_EVIS090_DownQuitaExactamenteLoDelUp(t *testing.T) {
	t.Parallel()
	assert.Equal(t, []string{
		"DROP TABLE MSP_TAREAS_VISITA",
		"COMMIT",
		"DELETE FROM MSP_MIGRATIONS WHERE ID = 69",
		"COMMIT",
	}, sentencias(t, downTareas))
}
