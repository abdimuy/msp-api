//nolint:misspell // Spanish vocabulary (pago, carrera, desechable) by project convention.
package cobranzahttp_test

// Medición de la carrera con el primer envío CONFIRMADO. Estas pruebas
// CONFIRMAN escrituras, así que sólo corren contra un Firebird desechable:
// exigen MSP_DESECHABLE_TOKEN y que la base tenga la tabla
// MSP_CENTINELA_DESECHABLE con ese token (la crea
// scripts/medicion/captura-carrera-desechable.sh up). Contra dev, sin la
// tabla, fallan antes de escribir; sin la variable, se saltan.

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/cobranza/infra/cobranzahttp"
	cobranzaoutbound "github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
)

// medDesechable devuelve el pool SÓLO si apunta al desechable.
func medDesechable(t *testing.T) *firebird.Pool {
	t.Helper()
	token := os.Getenv("MSP_DESECHABLE_TOKEN")
	if token == "" {
		t.Skip("MSP_DESECHABLE_TOKEN vacío: estas pruebas confirman escrituras y sólo corren en un desechable")
	}
	require.NotEqual(t, "3050", os.Getenv("FB_PORT"), "3050 es mueblera-firebird (dev): prohibido")
	pool := fbtestutil.NewTestFirebirdPool(t)
	var got string
	err := pool.DB.QueryRowContext(context.Background(),
		`SELECT TOKEN FROM MSP_CENTINELA_DESECHABLE`).Scan(&got)
	require.NoError(t, err, "la base no tiene el centinela: no es el desechable")
	require.Equal(t, token, strings.TrimSpace(got), "el centinela no coincide: no es ESTE desechable")
	t.Logf("destino verificado: FB_PORT=%s centinela=ok", os.Getenv("FB_PORT"))
	return pool
}

// medCargoConfirmado siembra (y CONFIRMA) un cliente y una venta a crédito en
// el desechable, por la cascada real de Microsip.
func medCargoConfirmado(t *testing.T, pool *firebird.Pool, nombre string) (int, int) {
	t.Helper()
	tx, err := pool.BeginTx(context.Background(), nil)
	require.NoError(t, err)
	clienteID := microsipseed.Cliente(t, tx, nombre)
	v := microsipseed.VentaCredito(t, tx, clienteID, microsipseed.OpcionesVenta{})
	require.NoError(t, tx.Commit())
	var n int
	require.NoError(t, pool.DB.QueryRowContext(context.Background(),
		`SELECT COUNT(*) FROM MSP_SALDOS_VENTAS WHERE DOCTO_CC_ID = ? AND SALDO > 1000`, v.CargoCCID).Scan(&n))
	require.Equal(t, 1, n, "control: el cargo confirmado tiene saldo en MSP_SALDOS_VENTAS")
	return v.CargoCCID, clienteID
}

// gateWriter detiene la PRIMERA llamada a Aplicar hasta que se abra la
// compuerta: A queda dentro de su transacción con la fila insertada y sin
// confirmar. Las demás llamadas pasan.
type gateWriter struct {
	mu      sync.Mutex
	calls   int
	entered chan struct{}
	gate    chan struct{}
}

func newGateWriter() *gateWriter {
	return &gateWriter{entered: make(chan struct{}), gate: make(chan struct{})}
}

func (w *gateWriter) Aplicar(
	_ context.Context, _ cobranzaoutbound.MicrosipPagoInput,
) (cobranzaoutbound.MicrosipPagoResult, error) {
	w.mu.Lock()
	w.calls++
	first := w.calls == 1
	w.mu.Unlock()
	if first {
		close(w.entered)
		<-w.gate
	}
	return cobranzaoutbound.MicrosipPagoResult{DoctoCCID: 1, ImpteDoctoCCID: 2, Folio: "MED-CARRERA"}, nil
}

func (w *gateWriter) n() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.calls
}

type medCarreraConfirmada struct {
	statusA, statusB int
	bodyA, bodyB     string
	bTerminoConA     bool
	escriturasConA   int
	escriturasFinal  int
	filasA, filasB   int
}

func medCorrerCarreraPago(t *testing.T, mismoUUID bool) medCarreraConfirmada {
	t.Helper()
	pool := medDesechable(t)
	nombre := "Lucía Hernández Ortiz"
	if !mismoUUID {
		nombre = "Tomás Gutiérrez Salas"
	}
	cargoID, clienteID := medCargoConfirmado(t, pool, nombre)

	w := newGateWriter()
	svc, _ := medService(t, pool, w)
	router := buildReadRouter(context.Background(), svc, pagoUser()) // sin tx inyectada: el servicio confirma

	idA := uuid.New()
	idB := idA
	if !mismoUUID {
		idB = uuid.New()
	}
	datosA := medDatos(idA, cargoID, clienteID, "100.00", medFormaAbono, "Ramírez García, Jorge")
	datosB := medDatos(idB, cargoID, clienteID, "100.00", medFormaAbono, "Ramírez García, Jorge")

	type res struct {
		code int
		body string
	}
	chA := make(chan res, 1)
	chB := make(chan res, 1)
	bodyA, ctA := buildCrearPagoMultipart(t, datosA, nil)
	bodyB, ctB := buildCrearPagoMultipart(t, datosB, nil)
	post := func(b *bytes.Buffer, ct, key string) res {
		req := httptest.NewRequest(http.MethodPost, "/pagos", b)
		req.Header.Set("Content-Type", ct)
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return res{rec.Code, rec.Body.String()}
	}
	go func() { chA <- post(bodyA, ctA, idA.String()) }()
	select {
	case <-w.entered:
	case <-time.After(30 * time.Second):
		t.Fatal("A nunca llegó al escritor")
	}
	go func() { chB <- post(bodyB, ctB, idB.String()) }()

	var out medCarreraConfirmada
	var rb res
	select {
	case rb = <-chB:
		out.bTerminoConA = true
	case <-time.After(4 * time.Second):
	}
	out.escriturasConA = w.n()
	close(w.gate) // A confirma.
	ra := <-chA
	if !out.bTerminoConA {
		select {
		case rb = <-chB:
		case <-time.After(60 * time.Second):
			t.Fatal("B no terminó 60 s después de confirmar A")
		}
	}
	out.statusA, out.bodyA, out.statusB, out.bodyB = ra.code, ra.body, rb.code, rb.body
	out.escriturasFinal = w.n()
	ctx := context.Background()
	require.NoError(t, pool.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM MSP_PAGOS_RECIBIDOS WHERE ID = ?`, idA.String()).Scan(&out.filasA))
	require.NoError(t, pool.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM MSP_PAGOS_RECIBIDOS WHERE ID = ?`, idB.String()).Scan(&out.filasB))
	return out
}

// TestMedicionCarreraConfirmada_Pago_MismoUUID: A inserta y queda detenido
// en el escritor de Microsip; B (mismo UUID) llega; A confirma. ¿Qué recibe B?
//
//nolint:paralleltest // serial: commits against the disposable DB.
func TestMedicionCarreraConfirmada_Pago_MismoUUID(t *testing.T) {
	out := medCorrerCarreraPago(t, true)
	t.Logf("pago mismo UUID: A=%d B=%d B_termino_con_A_abierta=%v escrituras_con_A=%d escrituras_final=%d filas=%d",
		out.statusA, out.statusB, out.bTerminoConA, out.escriturasConA, out.escriturasFinal, out.filasA)
	t.Logf("cuerpo B: %s", out.bodyB)
	assert.Equal(t, http.StatusOK, out.statusA)
	assert.False(t, out.bTerminoConA, "B espera a A")
	assert.Equal(t, 1, out.escriturasConA)
	assert.Equal(t, http.StatusOK, out.statusB, "B recibe el pago existente")
	assert.Equal(t, 1, out.escriturasFinal, "Microsip se escribió una sola vez")
	assert.Equal(t, 1, out.filasA, "una fila confirmada")
	var a, b cobranzahttp.PagoRecibidoDTO
	require.NoError(t, json.Unmarshal([]byte(out.bodyA), &a))
	require.NoError(t, json.Unmarshal([]byte(out.bodyB), &b))
	assert.Equal(t, a.ID, b.ID)
	assert.Equal(t, a.DoctoCCID, b.DoctoCCID, "B devuelve el mismo DOCTO_CC_ID que A")
}

// Control positivo: con UUID distinto B no espera y ambos confirman.
//
//nolint:paralleltest // serial: commits against the disposable DB.
func TestMedicionCarreraConfirmada_Pago_UUIDDistinto(t *testing.T) {
	out := medCorrerCarreraPago(t, false)
	t.Logf("pago UUID distinto: A=%d B=%d B_termino_con_A_abierta=%v escrituras_final=%d filasA=%d filasB=%d",
		out.statusA, out.statusB, out.bTerminoConA, out.escriturasFinal, out.filasA, out.filasB)
	assert.True(t, out.bTerminoConA)
	assert.Equal(t, http.StatusOK, out.statusA)
	assert.Equal(t, http.StatusOK, out.statusB)
	assert.Equal(t, 2, out.escriturasFinal)
	assert.Equal(t, 1, out.filasA)
	assert.Equal(t, 1, out.filasB)
}
