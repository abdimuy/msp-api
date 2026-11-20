//nolint:misspell // vocabulario español por convención del proyecto.
package cobranzahttp_test

// E-COB-041 / E-COB-042 contra Firebird real, con la cadena de producción
// (txInjector → planter → CaptureMiddleware de MSP_FAILED_INTENTS → cobranza)
// y el corredor de SAVEPOINT del arnés a2 (un rollback interno sí revierte).
// Todo dentro de fbtestutil.WithTestTransaction; el censo de afuera prueba
// que nada se confirmó en dev.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cobranzaventfb "github.com/abdimuy/msp-api/internal/cobranza/infra/ventfb"
	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
)

func cap041Post(t *testing.T, root http.Handler, datos, key string) *httptest.ResponseRecorder {
	t.Helper()
	body, ct := buildCrearPagoMultipart(t, datos, nil)
	req := httptest.NewRequest(http.MethodPost, "/v2/cobranza/pagos", body)
	req.Header.Set("Content-Type", ct)
	req.Header.Set("Idempotency-Key", key)
	rec := httptest.NewRecorder()
	root.ServeHTTP(rec, req)
	return rec
}

func cap041Saldo(ctx context.Context, t *testing.T, pool *firebird.Pool, cargo int) decimal.Decimal {
	t.Helper()
	s, err := cobranzaventfb.NewSaldosRepo(pool).PorCargo(ctx, cargo)
	require.NoError(t, err)
	return s.Saldo()
}

// cap041Venta siembra con la cascada real de Microsip un cliente y una venta a
// crédito de 1500.
func cap041Venta(ctx context.Context, t *testing.T, q firebird.Querier, nombre string) microsipseed.Venta {
	t.Helper()
	cli := microsipseed.Cliente(t, q, nombre)
	v := microsipseed.VentaCredito(t, q, cli, microsipseed.OpcionesVenta{
		Fecha: time.Now(), Total: decimal.RequireFromString("1500.00"),
	})
	e2eRequireCargo(ctx, t, q, v.CargoCCID)
	return v
}

// cap041Abono aplica en Microsip un abono 87327 (16% IVA, como el cargo).
func cap041Abono(t *testing.T, q firebird.Querier, v microsipseed.Venta, bruto string) {
	t.Helper()
	b := decimal.RequireFromString(bruto)
	net := b.Div(decimal.NewFromFloat(1.16)).Round(2)
	microsipseed.AbonoAplicado(t, q, v, microsipseed.OpcionesAbono{ConceptoCCID: 87327, Importe: b, IVA: b.Sub(net)})
}

// cap041Detalles devuelve los errors[].message del problem+json.
func cap041Detalles(t *testing.T, rec *httptest.ResponseRecorder) []string {
	t.Helper()
	var e struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &e), rec.Body.String())
	out := make([]string, 0, len(e.Errors))
	for _, it := range e.Errors {
		out = append(out, it.Message)
	}
	return out
}

// TestE2E_E_COB_041_ReintentoDelPagoQueSaldo_EsReplicaYNoDejaFilaEnLaBandeja:
// el pago que SALDÓ la venta ya se aplicó y el teléfono, sin respuesta,
// reintenta el mismo UUID. Antes: 422 pago_saldo_insuficiente + fila `new` en
// MSP_FAILED_INTENTS que nadie cierra (MEDIDO 2026-10-19, e-app-083 S1/S2).
// Ahora: réplica 200 del original, sin captura.
//
//nolint:paralleltest // serial: comparte la tx que revierte.
func TestE2E_E_COB_041_ReintentoDelPagoQueSaldo_EsReplicaYNoDejaFilaEnLaBandeja(t *testing.T) {
	e2eRequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	before := a2SnapshotCounts(t, pool.DB)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		e2eRequireMigration000010(t, q)
		cu := a2FullUser()
		h := a2AssembleRouter(ctx, t, pool, cu)
		fecha := time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)

		v := cap041Venta(ctx, t, q, "Captura Reintento Saldó")
		pago := uuid.New()
		datos := a2DatosJSON(pago.String(), v.CargoCCID, v.ClienteID, decimal.RequireFromString("1500.00"), fecha)
		rec1 := cap041Post(t, h.root, datos, pago.String())
		require.Equal(t, http.StatusOK, rec1.Code, rec1.Body.String())

		// El escritor real deja el saldo en cero en la misma tx; el doble no,
		// así que se simula con un abono de Microsip.
		cap041Abono(t, q, v, "1500.00")
		require.True(t, cap041Saldo(ctx, t, pool, v.CargoCCID).IsZero(), "control: la venta quedó saldada")

		rec2 := cap041Post(t, h.root, datos, pago.String())
		assert.Equal(t, http.StatusOK, rec2.Code, "réplica idempotente, no 422: %s", rec2.Body.String())
		assert.JSONEq(t, rec1.Body.String(), rec2.Body.String(), "devuelve el pago original")
		assert.Empty(t, rec2.Header().Get(failedintent.HeaderIntentCaptured))
		assert.Equal(t, 1, a2CountPagos(ctx, t, q, pago))
		assert.Equal(t, 1, h.writer.calls(), "Microsip sigue con una sola escritura")
		l, err := h.intents.List(ctx, failedintent.ListParams{UsuarioID: &cu.ID})
		require.NoError(t, err)
		assert.Empty(t, l.Items, "el reintento de un pago aplicado no deja fila en la bandeja")

		// Control positivo: OTRO pago sobre la misma venta saldada sí se
		// rechaza y sí se captura (la captura funciona en este arnés).
		otro := uuid.New()
		rec3 := cap041Post(t, h.root,
			a2DatosJSON(otro.String(), v.CargoCCID, v.ClienteID, decimal.RequireFromString("200.00"), fecha), otro.String())
		require.Equal(t, http.StatusUnprocessableEntity, rec3.Code, rec3.Body.String())
		assert.NotEmpty(t, rec3.Header().Get(failedintent.HeaderIntentCaptured))
		l, err = h.intents.List(ctx, failedintent.ListParams{UsuarioID: &cu.ID})
		require.NoError(t, err)
		require.Len(t, l.Items, 1)
		assert.Equal(t, otro.String(), l.Items[0].IdempotencyKey)
	})

	a2AssertCountsUnchanged(t, before, a2SnapshotCounts(t, pool.DB))
}

// TestE2E_E_COB_042_VentaSaldada_MismoCodigoYMotivo: el 422 sobre una venta
// saldada conserva code=pago_saldo_insuficiente en la PRIMERA entrada de
// errors[] (el teléfono y MSP_FAILED_INTENTS leen esa) y añade
// motivo=venta_saldada; un abono de más sobre una venta con saldo no lo trae.
//
//nolint:paralleltest // serial: comparte la tx que revierte.
func TestE2E_E_COB_042_VentaSaldada_MismoCodigoYMotivo(t *testing.T) {
	e2eRequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	before := a2SnapshotCounts(t, pool.DB)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		e2eRequireMigration000010(t, q)
		cu := a2FullUser()
		h := a2AssembleRouter(ctx, t, pool, cu)
		fecha := time.Now().UTC().Add(-1 * time.Hour).Format(time.RFC3339)

		saldada := cap041Venta(ctx, t, q, "Captura Motivo Saldada")
		cap041Abono(t, q, saldada, "1500.00")
		require.True(t, cap041Saldo(ctx, t, pool, saldada.CargoCCID).IsZero())
		p1 := uuid.New()
		rec := cap041Post(t, h.root,
			a2DatosJSON(p1.String(), saldada.CargoCCID, saldada.ClienteID, decimal.RequireFromString("200.00"), fecha), p1.String())
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		assert.Equal(t, []string{"code=pago_saldo_insuficiente", "motivo=venta_saldada"}, cap041Detalles(t, rec))
		assert.Contains(t, rec.Header().Get("Content-Type"), "problem+json")

		l, err := h.intents.List(ctx, failedintent.ListParams{UsuarioID: &cu.ID})
		require.NoError(t, err)
		require.Len(t, l.Items, 1)
		assert.Equal(t, "pago_saldo_insuficiente", l.Items[0].ErrorCode, "la bandeja sigue viendo el mismo código")

		// Control positivo: con saldo 1000, un abono de 1200 es "de más", no saldada.
		conSaldo := cap041Venta(ctx, t, q, "Captura Motivo Con Saldo")
		cap041Abono(t, q, conSaldo, "500.00")
		require.True(t, cap041Saldo(ctx, t, pool, conSaldo.CargoCCID).IsPositive())
		p2 := uuid.New()
		rec2 := cap041Post(t, h.root,
			a2DatosJSON(p2.String(), conSaldo.CargoCCID, conSaldo.ClienteID, decimal.RequireFromString("1200.00"), fecha), p2.String())
		require.Equal(t, http.StatusUnprocessableEntity, rec2.Code, rec2.Body.String())
		assert.Equal(t, []string{"code=pago_saldo_insuficiente"}, cap041Detalles(t, rec2))
	})

	a2AssertCountsUnchanged(t, before, a2SnapshotCounts(t, pool.DB))
}

// TestE2E_E_COB_043_MismoUUIDOtroCliente_409YLaFilaNoLaCierraElExito: abono y
// condonación comparten POST /v2/cobranza/pagos. Mismo UUID con otro
// cliente → 409 pago_id_en_uso capturado (antes 200 con el original, compuerta
// DESPUÉS 2026-10-20 punto 3). Si después llega con éxito el cuerpo original
// con la misma clave, cerrarPorExito NO cierra esa fila (E-COB-044).
//
//nolint:paralleltest // serial: comparte la tx que revierte.
func TestE2E_E_COB_043_MismoUUIDOtroCliente_409YLaFilaNoLaCierraElExito(t *testing.T) {
	e2eRequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	before := a2SnapshotCounts(t, pool.DB)

	for _, f := range medFormas {
		t.Run(f.nombre, func(t *testing.T) {
			fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
				q := firebird.GetQuerier(ctx, pool.DB)
				e2eRequireMigration000010(t, q)
				cu := a2FullUser()
				h := a2AssembleRouter(ctx, t, pool, cu)

				v := cap041Venta(ctx, t, q, "Captura Otro Cliente "+f.nombre)
				pago := uuid.New()
				original := medDatos(pago, v.CargoCCID, v.ClienteID, "200.00", f.forma, "Ramírez García, Jorge")
				rec1 := cap041Post(t, h.root, original, pago.String())
				require.Equal(t, http.StatusOK, rec1.Code, rec1.Body.String())

				otro := medDatos(pago, v.CargoCCID, v.ClienteID+1, "200.00", f.forma, "Ramírez García, Jorge")
				rec2 := cap041Post(t, h.root, otro, pago.String())
				require.Equal(t, http.StatusConflict, rec2.Code, rec2.Body.String())
				assert.Equal(t, []string{"code=pago_id_en_uso"}, cap041Detalles(t, rec2))
				assert.NotEmpty(t, rec2.Header().Get(failedintent.HeaderIntentCaptured))
				assert.Equal(t, 1, h.writer.calls(), "Microsip no se toca")

				// El cuerpo original vuelve (respuesta perdida): réplica 200.
				rec3 := cap041Post(t, h.root, original, pago.String())
				require.Equal(t, http.StatusOK, rec3.Code, rec3.Body.String())

				l, err := h.intents.List(ctx, failedintent.ListParams{UsuarioID: &cu.ID})
				require.NoError(t, err)
				require.Len(t, l.Items, 1)
				assert.Equal(t, "pago_id_en_uso", l.Items[0].ErrorCode)
				assert.Equal(t, failedintent.StatusNew, l.Items[0].Status,
					"el éxito del cuerpo original no cierra el envío que no coincide")
			})
		})
	}

	a2AssertCountsUnchanged(t, before, a2SnapshotCounts(t, pool.DB))
}
