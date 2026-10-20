//nolint:misspell // vocabulario español por convención del proyecto.
package cobranzahttp

// E-COB-042 sin Firebird: mapAppError pone code= PRIMERO y motivo= después
// (failedintent.codeFromHumaDetails y el teléfono leen el primer code=). Lo
// pidió la compuerta DESPUÉS 2026-10-20: revertir auth.go sólo lo detectaba
// una prueba con FB.

import (
	"net/http"
	"testing"

	"github.com/danielgtaylor/huma/v2"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/cobranza/domain"
)

func detallesDe(t *testing.T, err error) (int, []string) {
	t.Helper()
	var em *huma.ErrorModel
	require.ErrorAs(t, err, &em, "mapAppError devuelve un huma.ErrorModel")
	out := make([]string, 0, len(em.Errors))
	for _, d := range em.Errors {
		out = append(out, d.Message)
	}
	return em.Status, out
}

func TestMapAppError_E_COB_042_VentaSaldada_CodePrimeroYMotivoDespues(t *testing.T) {
	t.Parallel()
	status, det := detallesDe(t, mapAppError(domain.ErrPagoVentaSaldada))
	assert.Equal(t, http.StatusUnprocessableEntity, status)
	assert.Equal(t, []string{"code=pago_saldo_insuficiente", "motivo=venta_saldada"}, det)
}

func TestMapAppError_E_COB_042_SinMotivo_UnSoloDetalle(t *testing.T) {
	t.Parallel()
	_, det := detallesDe(t, mapAppError(domain.ErrPagoSaldoInsuficiente))
	assert.Equal(t, []string{"code=pago_saldo_insuficiente"}, det)
}
