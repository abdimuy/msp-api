//nolint:misspell // Spanish vocabulary (pago, abono, condonación, saldo) by project convention.
package cobranzahttp_test

// Medición: ¿el servidor registra UNA sola vez la captura que el teléfono
// reenvía con el mismo UUID? (abono y condonación; los dos viajan por
// POST /v2/cobranza/pagos, sólo cambia forma_cobro_id).
//
// Todo corre dentro de fbtestutil.WithTestTransaction: nada se confirma en la
// base de dev. El escritor de Microsip es un doble que cuenta llamadas; cuando
// la prueba necesita que el saldo baje como en producción, el doble inserta el
// importe del abono en IMPORTES_DOCTOS_CC dentro de la misma transacción de
// prueba y el trigger de la migración 000010 recalcula MSP_SALDOS_VENTAS
// (control positivo: la prueba lee el saldo después del primer envío).
//
// Cada prueba trae su control positivo: dos UUID distintos SÍ crean dos filas
// y dos llamadas al escritor, así que un "1" no puede venir de una consulta
// que no ve la fila.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	cobranzaapp "github.com/abdimuy/msp-api/internal/cobranza/app"
	"github.com/abdimuy/msp-api/internal/cobranza/infra/cobranzahttp"
	cobranzaventfb "github.com/abdimuy/msp-api/internal/cobranza/infra/ventfb"
	cobranzaoutbound "github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/ventas/infra/storage"
)

const (
	medFormaAbono       = 87327  // the forma_cobro the phone sends for a cobro en ruta
	medFormaCondonacion = 137026 // FORMAS_COBRO_CC "Condonacion" → concepto 27969
)

// medWriter counts Aplicar calls. With bajaSaldo it also books the abono in
// IMPORTES_DOCTOS_CC inside the caller's transaction, so the 000010 trigger
// lowers MSP_SALDOS_VENTAS the way the real Microsip writer's insert does.
type medWriter struct {
	pool      *firebird.Pool
	bajaSaldo bool

	mu    sync.Mutex
	calls int
}

func (w *medWriter) Aplicar(
	ctx context.Context, in cobranzaoutbound.MicrosipPagoInput,
) (cobranzaoutbound.MicrosipPagoResult, error) {
	w.mu.Lock()
	w.calls++
	w.mu.Unlock()
	if w.bajaSaldo {
		q := firebird.GetQuerier(ctx, w.pool.DB)
		var impteID int
		if err := q.QueryRowContext(ctx, `SELECT GEN_ID(ID_DOCTOS, 1) FROM RDB$DATABASE`).Scan(&impteID); err != nil {
			return cobranzaoutbound.MicrosipPagoResult{}, err
		}
		if _, err := q.ExecContext(ctx, `
			INSERT INTO IMPORTES_DOCTOS_CC
			  (IMPTE_DOCTO_CC_ID, DOCTO_CC_ID, FECHA, TIPO_IMPTE, DOCTO_CC_ACR_ID,
			   IMPORTE, IMPUESTO, APLICADO, ESTATUS, CANCELADO)
			VALUES (?, ?, ?, 'R', ?, ?, 0, 'N', 'N', 'N')`,
			impteID, in.CargoDoctoCCID, time.Now(), in.CargoDoctoCCID, in.Importe,
		); err != nil {
			return cobranzaoutbound.MicrosipPagoResult{}, err
		}
	}
	return cobranzaoutbound.MicrosipPagoResult{DoctoCCID: 1, ImpteDoctoCCID: 2, Folio: "MED-DEDUPE"}, nil
}

func (w *medWriter) n() int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.calls
}

func medService(t *testing.T, pool *firebird.Pool, w cobranzaoutbound.MicrosipPagoWriter) (*cobranzaapp.Service, string) {
	t.Helper()
	dir := t.TempDir()
	fsProv, err := storage.NewFilesystemProvider(dir)
	require.NoError(t, err)
	repo := cobranzaventfb.NewPagosRecibidosRepo(pool)
	svc := cobranzaapp.NewService(
		cobranzaventfb.NewSaldosRepo(pool),
		cobranzaventfb.NewPagosRepo(pool),
		cobranzaventfb.NewVentasRepo(pool),
		cobranzaoutbound.ProductionClock{},
		repo, repo, w,
		&cobranzaStorageE2EAdapter{inner: fsProv},
		nil,
		firebird.NewTxManager(pool.DB),
	)
	return svc, dir
}

func medDatos(id uuid.UUID, cargoID, clienteID int, importe string, forma int, cobrador string) string {
	return `{"id":"` + id.String() + `",` +
		`"cargo_docto_cc_id":` + itoa(cargoID) + `,` +
		`"cliente_id":` + itoa(clienteID) + `,` +
		`"cobrador_id":42,"cobrador":"` + cobrador + `",` +
		`"importe":"` + importe + `",` +
		`"forma_cobro_id":` + itoa(forma) + `,` +
		`"fecha_hora_pago":"` + medFecha + `"}`
}

// medFecha is fixed once so two "identical" sends are byte-identical in datos.
var medFecha = time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)

// medPost builds a FRESH multipart each call (new boundary), like the phone's
// worker does on every attempt, and sets Idempotency-Key the way the app does.
func medPost(t *testing.T, router http.Handler, datos, idemKey string, imgs []crearPagoImagen) *httptest.ResponseRecorder {
	t.Helper()
	body, ct := buildCrearPagoMultipart(t, datos, imgs)
	req := httptest.NewRequest(http.MethodPost, "/pagos", body)
	req.Header.Set("Content-Type", ct)
	if idemKey != "" {
		req.Header.Set("Idempotency-Key", idemKey)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func medFilasPago(ctx context.Context, t *testing.T, q firebird.Querier, id uuid.UUID) int {
	t.Helper()
	var n int
	require.NoError(t, q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM MSP_PAGOS_RECIBIDOS WHERE ID = ?`, id.String()).Scan(&n))
	return n
}

func medFilasCargo(ctx context.Context, t *testing.T, q firebird.Querier, cargoID int) int {
	t.Helper()
	var n int
	require.NoError(t, q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM MSP_PAGOS_RECIBIDOS WHERE CARGO_DOCTO_CC_ID = ?`, cargoID).Scan(&n))
	return n
}

func medSaldo(ctx context.Context, t *testing.T, q firebird.Querier, cargoID int) decimal.Decimal {
	t.Helper()
	var s decimal.Decimal
	require.NoError(t, q.QueryRowContext(ctx,
		`SELECT SALDO FROM MSP_SALDOS_VENTAS WHERE DOCTO_CC_ID = ?`, cargoID).Scan(&s))
	return s
}

func medCodigo(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	// Huma's ErrorModel carries the apperror code as errors[].message "code=<x>".
	var e struct {
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	for _, it := range e.Errors {
		if c, ok := strings.CutPrefix(it.Message, "code="); ok {
			return c
		}
	}
	return ""
}

var medFormas = []struct {
	nombre string
	forma  int
}{
	{"abono", medFormaAbono},
	{"condonacion", medFormaCondonacion},
}

// TestMedicionCaptura_Pago_LaLlaveEsLaPKDeMsPagosRecibidos lee del catálogo
// que el dedupe se apoya en una PRIMARY KEY real sobre ID (no en un SELECT).
//
//nolint:paralleltest // serial: shares the dev DB.
func TestMedicionCaptura_Pago_LaLlaveEsLaPKDeMsPagosRecibidos(t *testing.T) {
	e2eRequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		rows, err := q.QueryContext(ctx, `
			SELECT TRIM(rc.RDB$CONSTRAINT_TYPE), TRIM(s.RDB$FIELD_NAME)
			  FROM RDB$RELATION_CONSTRAINTS rc
			  JOIN RDB$INDEX_SEGMENTS s ON s.RDB$INDEX_NAME = rc.RDB$INDEX_NAME
			 WHERE rc.RDB$RELATION_NAME = 'MSP_PAGOS_RECIBIDOS'
			   AND rc.RDB$CONSTRAINT_TYPE IN ('PRIMARY KEY', 'UNIQUE')`)
		require.NoError(t, err)
		defer func() { _ = rows.Close() }()
		var got []string
		for rows.Next() {
			var tipo, campo string
			require.NoError(t, rows.Scan(&tipo, &campo))
			got = append(got, tipo+":"+campo)
		}
		require.NoError(t, rows.Err())
		t.Logf("MSP_PAGOS_RECIBIDOS constraints: %v", got)
		assert.Equal(t, []string{"PRIMARY KEY:ID"}, got)
	})
}

// TestMedicionCaptura_Pago_ReenvioIdentico_UnSoloRegistro: el teléfono manda
// el mismo pago (mismo UUID, mismo cuerpo, multipart nuevo) tres veces.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestMedicionCaptura_Pago_ReenvioIdentico_UnSoloRegistro(t *testing.T) {
	e2eRequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	for _, f := range medFormas {
		t.Run(f.nombre, func(t *testing.T) {
			fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
				q := firebird.GetQuerier(ctx, pool.DB)
				clienteID := e2eClienteID(t, q)
				e2eRequireMigration000010(t, q)
				cargoID := e2eInsertCargo(t, q, clienteID, "MED-DUP-1", decimal.RequireFromString("1500.00"))
				e2eRequireCargo(ctx, t, q, cargoID)

				w := &medWriter{pool: pool, bajaSaldo: true}
				svc, _ := medService(t, pool, w)
				router := buildReadRouter(ctx, svc, pagoUser())

				id := uuid.New()
				datos := medDatos(id, cargoID, clienteID, "300.00", f.forma, "Ramírez García, Jorge")
				var primero cobranzahttp.PagoRecibidoDTO
				for i := range 3 {
					rec := medPost(t, router, datos, id.String(), nil)
					require.Equal(t, http.StatusOK, rec.Code, "envío %d: %s", i+1, rec.Body.String())
					var dto cobranzahttp.PagoRecibidoDTO
					require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
					if i == 0 {
						primero = dto
					}
					assert.Equal(t, primero, dto, "envío %d devuelve el mismo pago", i+1)
				}
				assert.Equal(t, 1, medFilasPago(ctx, t, q, id), "una fila por UUID")
				assert.Equal(t, 1, w.n(), "Microsip se escribe una sola vez")
				assert.True(t, medSaldo(ctx, t, q, cargoID).Equal(decimal.RequireFromString("1200.00")),
					"el saldo bajó UNA vez (control de que el doble sí mueve el saldo)")

				// Control positivo: otro UUID, mismo cuerpo, SÍ crea otra fila.
				id2 := uuid.New()
				rec := medPost(t, router, medDatos(id2, cargoID, clienteID, "300.00", f.forma, "Ramírez García, Jorge"), id2.String(), nil)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				assert.Equal(t, 2, medFilasCargo(ctx, t, q, cargoID), "control: dos UUID → dos filas")
				assert.Equal(t, 2, w.n(), "control: dos UUID → dos escrituras")
				t.Logf("forma=%d filas_uuid=%d filas_cargo=%d escrituras=%d saldo=%s",
					f.forma, medFilasPago(ctx, t, q, id), medFilasCargo(ctx, t, q, cargoID), w.n(), medSaldo(ctx, t, q, cargoID))
			})
		})
	}
}

// TestCaptura_E_COB_041_Pago_ReenvioTrasSaldar_EsReplica: el pago (o la
// condonación) que SALDA la venta se reenvía. Medido en fb633b5 (antes del
// arreglo): validateCargo corría ANTES del atajo idempotente, así que el
// reenvío ya no veía saldo y recibía 422 pago_saldo_insuficiente. Con
// E-COB-041 la réplica va primero: 200 con el pago original, sin duplicar.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestCaptura_E_COB_041_Pago_ReenvioTrasSaldar_EsReplica(t *testing.T) {
	e2eRequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	for _, f := range medFormas {
		t.Run(f.nombre, func(t *testing.T) {
			fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
				q := firebird.GetQuerier(ctx, pool.DB)
				clienteID := e2eClienteID(t, q)
				e2eRequireMigration000010(t, q)
				cargoID := e2eInsertCargo(t, q, clienteID, "MED-DUP-2", decimal.RequireFromString("1500.00"))
				e2eRequireCargo(ctx, t, q, cargoID)

				w := &medWriter{pool: pool, bajaSaldo: true}
				svc, _ := medService(t, pool, w)
				router := buildReadRouter(ctx, svc, pagoUser())

				id := uuid.New()
				datos := medDatos(id, cargoID, clienteID, "1500.00", f.forma, "Ramírez García, Jorge")
				rec1 := medPost(t, router, datos, id.String(), nil)
				require.Equal(t, http.StatusOK, rec1.Code, rec1.Body.String())
				saldo := medSaldo(ctx, t, q, cargoID)
				require.True(t, saldo.IsZero(), "control: el primer envío saldó la venta (saldo=%s)", saldo)

				rec2 := medPost(t, router, datos, id.String(), nil)
				t.Logf("forma=%d reenvío tras saldar: status=%d code=%q body=%s",
					f.forma, rec2.Code, medCodigo(t, rec2), rec2.Body.String())

				assert.Equal(t, 1, medFilasPago(ctx, t, q, id), "sigue una fila")
				assert.Equal(t, 1, w.n(), "Microsip sigue con una escritura")

				// Lo que hace el teléfono ante un no-2xx: GET de existencia.
				get := httptest.NewRequest(http.MethodGet, "/pagos/"+id.String(), nil)
				getRec := httptest.NewRecorder()
				router.ServeHTTP(getRec, get)
				t.Logf("GET /pagos/{id} tras el rechazo: status=%d", getRec.Code)
				assert.Equal(t, http.StatusOK, getRec.Code, "el GET de existencia ve el pago")

				// E-COB-041: el reenvío idéntico es réplica (antes: 422).
				assert.Equal(t, http.StatusOK, rec2.Code, rec2.Body.String())
				assert.JSONEq(t, rec1.Body.String(), rec2.Body.String(), "el pago original")
			})
		})
	}
}

// TestMedicionCaptura_Pago_MismoUUIDCuerpoDistinto: mismo UUID con otro
// importe/cobrador, y cabecera Idempotency-Key distinta de datos.id.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestMedicionCaptura_Pago_MismoUUIDCuerpoDistinto(t *testing.T) {
	e2eRequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := e2eClienteID(t, q)
		e2eRequireMigration000010(t, q)
		cargoID := e2eInsertCargo(t, q, clienteID, "MED-DUP-3", decimal.RequireFromString("1500.00"))
		e2eRequireCargo(ctx, t, q, cargoID)

		w := &medWriter{pool: pool, bajaSaldo: true}
		svc, _ := medService(t, pool, w)
		router := buildReadRouter(ctx, svc, pagoUser())

		id := uuid.New()
		rec1 := medPost(t, router, medDatos(id, cargoID, clienteID, "300.00", medFormaAbono, "Ramírez García, Jorge"), id.String(), nil)
		require.Equal(t, http.StatusOK, rec1.Code, rec1.Body.String())
		var dto1 cobranzahttp.PagoRecibidoDTO
		require.NoError(t, json.Unmarshal(rec1.Body.Bytes(), &dto1))

		// Mismo UUID, otro importe y otro cobrador (cabe en el saldo restante).
		rec2 := medPost(t, router, medDatos(id, cargoID, clienteID, "700.00", medFormaAbono, "Pérez López, Ana"), id.String(), nil)
		var dto2 cobranzahttp.PagoRecibidoDTO
		_ = json.Unmarshal(rec2.Body.Bytes(), &dto2)
		t.Logf("mismo UUID cuerpo distinto: status=%d code=%q importe_respuesta=%s cobrador_respuesta=%q",
			rec2.Code, medCodigo(t, rec2), dto2.Importe, dto2.Cobrador)
		assert.Equal(t, http.StatusOK, rec2.Code, "se contesta 200, sin idempotency_key_mismatch")
		assert.Equal(t, dto1, dto2, "devuelve el pago ORIGINAL, no el cuerpo nuevo")
		assert.Equal(t, 1, medFilasPago(ctx, t, q, id))
		assert.Equal(t, 1, w.n())

		// Cabecera distinta de datos.id → el único "mismatch" que existe aquí.
		otro := uuid.New()
		rec3 := medPost(t, router, medDatos(otro, cargoID, clienteID, "100.00", medFormaAbono, "Ramírez García, Jorge"), uuid.NewString(), nil)
		t.Logf("Idempotency-Key != datos.id: status=%d code=%q", rec3.Code, medCodigo(t, rec3))
		assert.Equal(t, http.StatusUnprocessableEntity, rec3.Code)
		assert.Equal(t, "idempotency_key_mismatch", medCodigo(t, rec3))
		assert.Equal(t, 0, medFilasPago(ctx, t, q, otro), "rechazado antes de escribir")
		assert.Equal(t, 1, w.n())

		// Control positivo: el mismo cuerpo con cabecera = datos.id sí entra.
		rec4 := medPost(t, router, medDatos(otro, cargoID, clienteID, "100.00", medFormaAbono, "Ramírez García, Jorge"), otro.String(), nil)
		require.Equal(t, http.StatusOK, rec4.Code, rec4.Body.String())
		assert.Equal(t, 1, medFilasPago(ctx, t, q, otro))
		assert.Equal(t, 2, w.n())
	})
}

// TestCaptura_E_COB_040_Pago_ReenvioConElMismoComprobante_ConservaElBlob: el
// reenvío trae el mismo id_<n> de comprobante (el teléfono los manda
// estables). La llave de almacenamiento es determinista
// (pagos/<pago>/<imagen>.<ext>). Medido en fb633b5 (antes del arreglo, bajo
// el nombre ..._HoyBorraElBlob): storeAllBlobs la sobrescribía ANTES de que
// el INSERT descubriera el duplicado y la rama errIdempotentReplay llamaba
// cleanupBlobs sobre esa misma llave: la fila quedaba y el archivo
// desaparecía. Con E-COB-040 el reenvío se resuelve antes de escribir blobs.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestCaptura_E_COB_040_Pago_ReenvioConElMismoComprobante_ConservaElBlob(t *testing.T) {
	e2eRequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := e2eClienteID(t, q)
		e2eRequireMigration000010(t, q)
		cargoID := e2eInsertCargo(t, q, clienteID, "MED-DUP-4", decimal.RequireFromString("1500.00"))
		e2eRequireCargo(ctx, t, q, cargoID)

		w := &medWriter{pool: pool}
		svc, dir := medService(t, pool, w)
		router := buildReadRouter(ctx, svc, pagoUser())

		id := uuid.New()
		imgID := uuid.New()
		imgs := []crearPagoImagen{{Filename: "c.pdf", Mime: "application/pdf", Body: []byte("%PDF-1.4 comprobante"), ID: imgID.String()}}
		datos := medDatos(id, cargoID, clienteID, "300.00", medFormaAbono, "Ramírez García, Jorge")
		blob := filepath.Join(dir, "pagos", id.String(), imgID.String()+".pdf")

		rec1 := medPost(t, router, datos, id.String(), imgs)
		require.Equal(t, http.StatusOK, rec1.Code, rec1.Body.String())
		_, err := os.Stat(blob)
		require.NoError(t, err, "control: el primer envío dejó el comprobante en disco")

		original, err := os.ReadFile(blob)
		require.NoError(t, err)
		reenvio := []crearPagoImagen{{Filename: "c.pdf", Mime: "application/pdf", Body: []byte("%PDF-1.4 otro contenido"), ID: imgID.String()}}
		rec2 := medPost(t, router, datos, id.String(), reenvio)
		require.Equal(t, http.StatusOK, rec2.Code, rec2.Body.String())
		var nImg int
		require.NoError(t, q.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM MSP_PAGOS_IMAGENES WHERE PAGO_ID = ?`, id.String()).Scan(&nImg))
		_, statErr := os.Stat(blob)
		t.Logf("reenvío con el mismo id_0: filas_imagen=%d blob_existe=%v (stat=%v)", nImg, statErr == nil, statErr)
		assert.Equal(t, 1, nImg, "una fila de comprobante")
		assert.Equal(t, 1, w.n())
		require.NoError(t, statErr, "E-COB-040: el comprobante original sigue en disco")
		despues, err := os.ReadFile(blob)
		require.NoError(t, err)
		assert.Equal(t, original, despues, "y sin sobrescribir con los bytes del reenvío")
	})
}

// medCargoComprometido busca un cargo YA confirmado en dev con saldo, porque
// una transacción no ve el cargo que otra insertó sin confirmar. Sólo lee.
func medCargoComprometido(t *testing.T, pool *firebird.Pool) (int, int) {
	t.Helper()
	var cargoID, clienteID int
	err := pool.DB.QueryRowContext(context.Background(), `
		SELECT FIRST 1 DOCTO_CC_ID, CLIENTE_ID FROM MSP_SALDOS_VENTAS
		 WHERE SALDO >= 1000 AND CARGO_CANCELADO = 'N' AND CLIENTE_ID IS NOT NULL
		 ORDER BY DOCTO_CC_ID DESC`).Scan(&cargoID, &clienteID)
	if err != nil {
		t.Skipf("no hay cargo confirmado con saldo en dev: %v", err)
	}
	return cargoID, clienteID
}

type medResultado struct {
	pagoID uuid.UUID
	err    error
}

// medCarreraOut es lo que mide medCarrera.
type medCarreraOut struct {
	bTerminoConAAbierta   bool
	escriturasConAAbierta int
	resB                  medResultado
	escriturasFinal       int
}

// medCarrera abre la transacción A, crea el pago idA en ella y la deja
// abierta; en otra goroutine abre B y crea idB. Devuelve si B terminó
// mientras A seguía abierta, las escrituras vistas en ese momento, y el
// resultado final de B (que llega después de que A revierte).
func medCarrera(t *testing.T, pool *firebird.Pool, idA, idB uuid.UUID) medCarreraOut {
	t.Helper()
	var (
		bTerminoConAAbierta   bool
		escriturasConAAbierta int
		resB                  medResultado
	)
	cargoID, clienteID := medCargoComprometido(t, pool)
	w := &medWriter{pool: pool}
	svc, _ := medService(t, pool, w)
	in := func(id uuid.UUID) cobranzaapp.CrearPagoInput {
		return cobranzaapp.CrearPagoInput{
			ID: id, CargoDoctoCCID: cargoID, ClienteID: clienteID, CobradorID: 42,
			Cobrador: "Ramírez García, Jorge", Importe: decimal.RequireFromString("100.00"),
			FormaCobroID: medFormaAbono, FechaHoraPago: time.Now().UTC().Add(-time.Hour),
		}
	}
	by := uuid.New()
	done := make(chan medResultado, 1)

	fbtestutil.WithTestTransaction(t, pool, func(ctxA context.Context) {
		_, err := svc.CrearPagoConImagenes(ctxA, in(idA), nil, by)
		require.NoError(t, err, "A crea el pago dentro de su transacción")
		require.Equal(t, 1, w.n())

		go fbtestutil.WithTestTransaction(t, pool, func(ctxB context.Context) {
			p, errB := svc.CrearPagoConImagenes(ctxB, in(idB), nil, by)
			r := medResultado{err: errB}
			if p != nil {
				r.pagoID = p.ID()
			}
			done <- r
		})

		select {
		case resB = <-done:
			bTerminoConAAbierta = true
		case <-time.After(4 * time.Second):
		}
		escriturasConAAbierta = w.n()
	}) // A revierte aquí.

	if !bTerminoConAAbierta {
		select {
		case resB = <-done:
		case <-time.After(60 * time.Second):
			t.Fatal("B no terminó 60 s después de revertir A")
		}
	}
	return medCarreraOut{bTerminoConAAbierta, escriturasConAAbierta, resB, w.n()}
}

// TestMedicionCaptura_Pago_Concurrente_MismoUUID_ElSegundoEsperaAlPrimero:
// dos envíos simultáneos del mismo UUID en transacciones distintas. Mide que
// B NO pasa del INSERT (no llega al escritor de Microsip) mientras A está
// abierta. A revierte (no se confirma nada en dev), y entonces B sí entra:
// el caso "A confirma" exige commit y NO se mide aquí.
//
//nolint:paralleltest // serial: two transactions against the dev DB.
func TestMedicionCaptura_Pago_Concurrente_MismoUUID_ElSegundoEsperaAlPrimero(t *testing.T) {
	e2eRequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	id := uuid.New()
	out := medCarrera(t, pool, id, id)
	termino, escrituras, resB, final := out.bTerminoConAAbierta, out.escriturasConAAbierta, out.resB, out.escriturasFinal
	t.Logf("mismo UUID: B_termino_con_A_abierta=%v escrituras_con_A_abierta=%d B_err=%v escrituras_final=%d",
		termino, escrituras, resB.err, final)
	assert.False(t, termino, "B queda esperando el candado de la PK mientras A está abierta")
	assert.Equal(t, 1, escrituras, "B no llegó al escritor de Microsip")
	require.NoError(t, resB.err, "con A revertida, el UUID no quedó quemado")
	assert.Equal(t, 2, final, "B escribe después de que A revierte")
}

// Control positivo de la carrera: con UUID distintos B no espera, así que la
// espera de arriba es por la llave, no por el pool ni por el cargo.
//
//nolint:paralleltest // serial: two transactions against the dev DB.
func TestMedicionCaptura_Pago_Concurrente_UUIDDistinto_NoEspera(t *testing.T) {
	e2eRequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	out := medCarrera(t, pool, uuid.New(), uuid.New())
	termino, escrituras, resB, final := out.bTerminoConAAbierta, out.escriturasConAAbierta, out.resB, out.escriturasFinal
	t.Logf("UUID distinto: B_termino_con_A_abierta=%v escrituras_con_A_abierta=%d B_err=%v escrituras_final=%d",
		termino, escrituras, resB.err, final)
	assert.True(t, termino, "control: B no espera a A con otra llave")
	require.NoError(t, resB.err)
	assert.Equal(t, 2, escrituras)
	assert.Equal(t, 2, final)
}
