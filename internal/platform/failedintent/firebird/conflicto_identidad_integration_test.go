//nolint:misspell // vocabulario español por convención del proyecto.
package firebird_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	failedintentfb "github.com/abdimuy/msp-api/internal/platform/failedintent/firebird"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
)

// TestMarkResolvedByKeys_E_COB_044_NoCierraUnConflictoDeIdentidad: un intento
// rechazado con un código *_id_en_uso (pago_id_en_uso, venta_id_en_uso) dice
// que ESA clave ya la usa OTRO cuerpo. Que después entre con éxito el cuerpo
// original con la misma clave no resuelve el envío que no coincide: sólo una
// persona lo cierra. Control positivo: otro código con la misma ruta y otra
// clave sí se cierra.
//
//nolint:paralleltest // serial: comparte la tx con rollback.
func TestMarkResolvedByKeys_E_COB_044_NoCierraUnConflictoDeIdentidad(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	requireFailedIntentsTable(t, pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		s := failedintentfb.New(pool)
		sufijo := uuid.NewString()

		conflicto := capturaConClave("conflicto-"+sufijo, `{"n":1}`)
		conflicto.Path = "/v2/cobranza/pagos"
		conflicto.HTTPStatus = 409
		conflicto.ErrorCode = "pago_id_en_uso"
		require.NoError(t, saveOK(s.Save(ctx, conflicto)))

		ventaConflicto := capturaConClave("vconflicto-"+sufijo, `{"n":2}`)
		ventaConflicto.HTTPStatus = 409
		ventaConflicto.ErrorCode = "venta_id_en_uso"
		require.NoError(t, saveOK(s.Save(ctx, ventaConflicto)))

		normal := capturaConClave("normal-"+sufijo, `{"n":3}`)
		normal.Path = "/v2/cobranza/pagos"
		normal.ErrorCode = "pago_saldo_insuficiente"
		require.NoError(t, saveOK(s.Save(ctx, normal)))

		ahora := time.Now().UTC().Truncate(time.Millisecond)
		n, err := s.MarkResolvedByKeys(ctx, "/v2/cobranza/pagos",
			[]string{"conflicto-" + sufijo, "normal-" + sufijo}, ahora)
		require.NoError(t, err)
		assert.Equal(t, int64(1), n, "sólo se cierra el que no es conflicto de identidad")
		nv, err := s.MarkResolvedByKeys(ctx, "/v2/ventas", []string{"vconflicto-" + sufijo}, ahora)
		require.NoError(t, err)
		assert.Equal(t, int64(0), nv)

		for _, it := range []failedintent.Intent{conflicto, ventaConflicto} {
			got, err := s.Get(ctx, it.ID)
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, failedintent.StatusNew, got.Status, "%s sigue pendiente", it.ErrorCode)
		}
		got, err := s.Get(ctx, normal.ID)
		require.NoError(t, err)
		require.NotNil(t, got)
		assert.Equal(t, failedintent.StatusResolvedManual, got.Status, "control positivo")
	})
}
