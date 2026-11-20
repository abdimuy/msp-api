//nolint:misspell // Spanish vocabulary by project convention.
package ventfb_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
	"github.com/abdimuy/msp-api/internal/ventas/infra/ventfb"
)

// Prueba de integración del lector del día acordado. Necesita FB_DATABASE; sin
// él se salta. Todo corre dentro de WithTestTransaction (rollback).
//
// Control positivo: la venta a crédito (día LUNES) APARECE; la de contado y el
// id sin venta NO aparecen. Si el lector devolviera siempre vacío, la primera
// aserción falla.
func TestDiasAcordadosReader_LigaPorMicrosipDoctoPVID(t *testing.T) {
	requireFBEnv(t)
	t.Parallel()
	pool := fbtestutil.NewTestFirebirdPool(t)
	repo := ventfb.NewVentaRepo(pool)
	reader := ventfb.NewDiasAcordadosReader(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		root := seedUsuarioRow(ctx, t, pool)
		credito := buildVenta(t, newVentaInput{createdBy: root, vendedor: root, tipoVenta: domain.TipoVentaCredito})
		contado := buildVenta(t, newVentaInput{createdBy: root, vendedor: root})
		require.NoError(t, repo.Save(ctx, credito))
		require.NoError(t, repo.Save(ctx, contado))

		// Ids de DOCTO_PV inventados y poco probables; solo importa el enlace.
		// La venta pasa por el camino real del dominio (revisar -> aprobar ->
		// MarcarAplicada -> Update): el CHECK CK_VTA_APLICADA_COHERENTE exige
		// SINCRONIZACION='aplicada' con docto y folio presentes.
		const pvCredito, pvContado, pvSinVenta = 987650001, 987650002, 987650003
		aplicar(ctx, t, repo, root, credito, pvCredito, "TDC00001")
		aplicar(ctx, t, repo, root, contado, pvContado, "TDC00002")

		got, err := reader.DiasAcordadosPorDoctoPV(ctx, []int{pvCredito, pvContado, pvSinVenta, pvCredito})
		require.NoError(t, err)

		require.Contains(t, got, pvCredito, "control positivo: el enlace encuentra la venta")
		assert.Equal(t, "LUNES", got[pvCredito].Semana)
		assert.Nil(t, got[pvCredito].Mes)
		assert.NotContains(t, got, pvContado, "contado: sin día acordado")
		assert.NotContains(t, got, pvSinVenta)
		assert.Len(t, got, 1)
	})
}

// Dos ventas con el mismo DOCTO_PV_ID: manda la de UPDATED_AT más reciente,
// y no la que "tiene día". Con la contado (sin día) más nueva no hay acordado;
// al invertir las fechas, sale el LUNES de la de crédito.
func TestDiasAcordadosReader_PVRepetido_GanaLaMasReciente(t *testing.T) {
	requireFBEnv(t)
	t.Parallel()
	pool := fbtestutil.NewTestFirebirdPool(t)
	repo := ventfb.NewVentaRepo(pool)
	reader := ventfb.NewDiasAcordadosReader(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		root := seedUsuarioRow(ctx, t, pool)
		credito := buildVenta(t, newVentaInput{createdBy: root, vendedor: root, tipoVenta: domain.TipoVentaCredito})
		contado := buildVenta(t, newVentaInput{createdBy: root, vendedor: root})
		require.NoError(t, repo.Save(ctx, credito))
		require.NoError(t, repo.Save(ctx, contado))

		const pv = 987650101
		q := firebird.GetQuerier(ctx, pool.DB)
		// Aplicadas por el dominio; después SOLO se mueve UPDATED_AT (ninguna
		// restricción lo toca) para controlar cuál es la más reciente.
		aplicar(ctx, t, repo, root, credito, pv, "TDC00003")
		aplicar(ctx, t, repo, root, contado, pv, "TDC00004")
		fijar := func(id string, updated time.Time) {
			res, err := q.ExecContext(ctx, `UPDATE MSP_VENTAS SET UPDATED_AT = ? WHERE ID = ?`,
				firebird.ToWallClock(updated), id)
			require.NoError(t, err)
			n, err := res.RowsAffected()
			require.NoError(t, err)
			require.Equal(t, int64(1), n)
		}
		t0 := testNow()

		fijar(credito.ID().String(), t0)
		fijar(contado.ID().String(), t0.Add(time.Hour))
		got, err := reader.DiasAcordadosPorDoctoPV(ctx, []int{pv})
		require.NoError(t, err)
		assert.NotContains(t, got, pv, "la más reciente (contado) no trae día")

		fijar(contado.ID().String(), t0.Add(-time.Hour))
		got, err = reader.DiasAcordadosPorDoctoPV(ctx, []int{pv})
		require.NoError(t, err)
		require.Contains(t, got, pv, "control positivo: invertidas las fechas, gana la de crédito")
		assert.Equal(t, "LUNES", got[pv].Semana)
	})
}

// Sin base de datos (no llama requireFBEnv): corre siempre, también con -short.
func TestMasReciente_EsDeterminista(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

	assert.True(t, ventfb.MasReciente(t0.Add(time.Second), "a", t0, "b"), "UPDATED_AT mayor gana aunque su ID sea menor")
	assert.False(t, ventfb.MasReciente(t0, "b", t0.Add(time.Second), "a"))
	assert.True(t, ventfb.MasReciente(t0, "b", t0, "a"), "empate: ID mayor")
	assert.False(t, ventfb.MasReciente(t0, "a", t0, "b"))
	assert.False(t, ventfb.MasReciente(t0, "a", t0, "a"), "irreflexivo")
}

// aplicar lleva una venta ya guardada a "aplicada" por el camino del dominio y
// la persiste con repo.Update (todas las columnas coherentes).
func aplicar(ctx context.Context, t *testing.T, repo *ventfb.VentaRepo, by uuid.UUID, v *domain.Venta, doctoPV int, folio string) {
	t.Helper()
	now := testNow()
	require.NoError(t, v.EnviarARevision(by, now))
	require.NoError(t, v.Aprobar(by, now))
	require.NoError(t, v.MarcarAplicada(doctoPV, folio, now, by))
	require.NoError(t, repo.Update(ctx, v))
}
