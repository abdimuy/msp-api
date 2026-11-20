//nolint:paralleltest // serial: cada prueba comparte una transacción que se revierte.
package semanasfb_test

import (
	"context"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

// Lee el catálogo de Firebird (solo lectura) y comprueba que la migración 72,
// tal como quedó aplicada, es estructural: sin triggers, sin DEFAULT, sin
// identity, con los charsets, UK, FK e índices descendentes del diseño §1.2.
// Si la migración no está aplicada la prueba falla con un mensaje claro.

func contar(ctx context.Context, t *testing.T, q firebird.Querier, sql string, args ...any) int {
	t.Helper()
	var n int
	require.NoError(t, q.QueryRowContext(ctx, sql, args...).Scan(&n))
	return n
}

func TestMigracion72_CatalogoDeLaBase(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)

		require.Equal(t, 3, contar(ctx, t, q,
			`SELECT COUNT(*) FROM RDB$RELATIONS WHERE RDB$RELATION_NAME IN
			 ('MSP_SEMANAS_CALENDARIO','MSP_SEMANAS_COBRO','MSP_SEMANAS_BITACORA')`),
			"la migración 000072 no está aplicada en esta base")

		columnas := contar(ctx, t, q, `SELECT COUNT(*) FROM RDB$RELATION_FIELDS WHERE RDB$RELATION_NAME LIKE 'MSP_SEMANAS%'`)
		assert.Greater(t, columnas, 60, "control positivo: el filtro por nombre sí ve las columnas")

		assert.Zero(t, contar(ctx, t, q, `SELECT COUNT(*) FROM RDB$TRIGGERS
			WHERE RDB$RELATION_NAME LIKE 'MSP_SEMANAS%' AND COALESCE(RDB$SYSTEM_FLAG,0) = 0`), "sin triggers")
		assert.Zero(t, contar(ctx, t, q, `SELECT COUNT(*) FROM RDB$RELATION_FIELDS
			WHERE RDB$RELATION_NAME LIKE 'MSP_SEMANAS%' AND RDB$DEFAULT_SOURCE IS NOT NULL`), "sin DEFAULT")
		assert.Zero(t, contar(ctx, t, q, `SELECT COUNT(*) FROM RDB$RELATION_FIELDS
			WHERE RDB$RELATION_NAME LIKE 'MSP_SEMANAS%' AND RDB$IDENTITY_TYPE IS NOT NULL`), "sin identity")
		assert.Zero(t, contar(ctx, t, q, `SELECT COUNT(*) FROM RDB$DEPENDENCIES d
			JOIN RDB$PROCEDURES p ON p.RDB$PROCEDURE_NAME = d.RDB$DEPENDENT_NAME
			WHERE d.RDB$DEPENDED_ON_NAME LIKE 'MSP_SEMANAS%'`), "sin procedimientos que las usen")

		// Restricciones por nombre y tipo.
		esperadas := map[string]string{
			"PK_MSP_SEMANAS_CALENDARIO": "PRIMARY KEY", "PK_MSP_SEMANAS_COBRO": "PRIMARY KEY", "PK_MSP_SEMANAS_BITACORA": "PRIMARY KEY",
			"UQ_MSP_SEMANAS_COBRO_EVENTO": "UNIQUE", "UQ_MSP_SEMANAS_BIT_UID_SEQ": "UNIQUE",
			"FK_MSP_SEMANAS_COBRO_CAL": "FOREIGN KEY", "FK_MSP_SEMANAS_BIT_CAL": "FOREIGN KEY", "FK_MSP_SEM_CAL_VIGENTE": "FOREIGN KEY",
			"CK_MSP_SEM_COBRO_FIN": "CHECK", "CK_MSP_SEM_BIT_RESULTADO": "CHECK", "CK_MSP_SEM_CAL_ESTADO_USR": "CHECK",
		}
		rows, err := q.QueryContext(ctx, `SELECT TRIM(RDB$CONSTRAINT_NAME), TRIM(RDB$CONSTRAINT_TYPE)
			FROM RDB$RELATION_CONSTRAINTS WHERE RDB$RELATION_NAME LIKE 'MSP_SEMANAS%'`)
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		hay := map[string]string{}
		for rows.Next() {
			var n, tp string
			require.NoError(t, rows.Scan(&n, &tp))
			hay[n] = tp
		}
		require.NoError(t, rows.Err())
		for nombre, tipo := range esperadas {
			assert.Equal(t, tipo, hay[nombre], nombre)
		}

		// Índices descendentes.
		for _, idx := range []string{"IDX_MSP_SEMANAS_COBRO_UID_INI_D", "IDX_MSP_SEMANAS_BIT_UID_SEQ_D"} {
			assert.Equal(t, 1, contar(ctx, t, q,
				`SELECT COUNT(*) FROM RDB$INDICES WHERE TRIM(RDB$INDEX_NAME) = ? AND RDB$INDEX_TYPE = 1`, idx), idx+" descendente")
		}
		for _, idx := range []string{"IDX_MSP_SEMANAS_COBRO_UID_INI", "IDX_MSP_SEMANAS_BIT_SEMANA", "IDX_MSP_SEMANAS_BIT_RECIBIDO"} {
			assert.Equal(t, 1, contar(ctx, t, q, `SELECT COUNT(*) FROM RDB$INDICES WHERE TRIM(RDB$INDEX_NAME) = ?`, idx), idx)
		}

		// Charsets: códigos en ASCII, texto libre y JSON en UTF8.
		cs := map[string]string{}
		cr, err := q.QueryContext(ctx, `
			SELECT TRIM(rf.RDB$RELATION_NAME) || '.' || TRIM(rf.RDB$FIELD_NAME), TRIM(c.RDB$CHARACTER_SET_NAME)
			FROM RDB$RELATION_FIELDS rf
			JOIN RDB$FIELDS f ON f.RDB$FIELD_NAME = rf.RDB$FIELD_SOURCE
			JOIN RDB$CHARACTER_SETS c ON c.RDB$CHARACTER_SET_ID = f.RDB$CHARACTER_SET_ID
			WHERE rf.RDB$RELATION_NAME LIKE 'MSP_SEMANAS%'`)
		require.NoError(t, err)
		defer func() { _ = cr.Close() }()
		for cr.Next() {
			var col, set string
			require.NoError(t, cr.Scan(&col, &set))
			cs[col] = set
		}
		require.NoError(t, cr.Err())
		for col, set := range map[string]string{
			"MSP_SEMANAS_CALENDARIO.FIREBASE_UID": "ASCII", "MSP_SEMANAS_COBRO.ID": "ASCII", "MSP_SEMANAS_COBRO.REVISION": "ASCII",
			"MSP_SEMANAS_COBRO.MOTIVO_ANULACION": "UTF8", "MSP_SEMANAS_BITACORA.MOTIVO": "UTF8", "MSP_SEMANAS_BITACORA.DATOS": "UTF8",
			"MSP_SEMANAS_BITACORA.TIPO": "ASCII", "MSP_SEMANAS_BITACORA.HUELLA": "ASCII",
		} {
			assert.Equal(t, set, cs[col], col)
		}
		for col, set := range cs {
			if !strings.HasSuffix(col, ".MOTIVO") && !strings.HasSuffix(col, ".MOTIVO_ANULACION") && !strings.HasSuffix(col, ".DATOS") {
				assert.Equal(t, "ASCII", set, "todo código es ASCII: "+col)
			}
		}
	})
}
