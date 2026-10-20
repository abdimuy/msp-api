//nolint:misspell // Spanish vocabulary (venta, reenvío, captura) by project convention.
package venthttp_test

// Medición: ¿el servidor registra UNA sola vez la venta local que el teléfono
// reenvía con el mismo LOCAL_SALE_ID? El teléfono manda POST /v2/ventas en
// multipart con `Idempotency-Key = LOCAL_SALE_ID` y `datos.id = LOCAL_SALE_ID`
// (PendingLocalSalesWorker.kt:387-447 en msp-app-kt), y arma un multipart
// NUEVO en cada intento.
//
// El router de prueba reproduce la cadena de producción relevante
// (cmd/api/server.go: idem → venthttp) con el almacén Firebird real de
// MSP_IDEMPOTENCY_KEYS. Todo corre dentro de fbtestutil.WithTestTransaction:
// nada se confirma en dev. Cada prueba trae su control positivo (otro id SÍ
// crea otra fila).

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/idempotency"
	idempotencyfb "github.com/abdimuy/msp-api/internal/platform/idempotency/firebird"
	"github.com/abdimuy/msp-api/internal/platform/imageprocessor"
	ventasapp "github.com/abdimuy/msp-api/internal/ventas/app"
	"github.com/abdimuy/msp-api/internal/ventas/infra/ventfb"
	"github.com/abdimuy/msp-api/internal/ventas/infra/venthttp"
)

func medVentaRouter(ctx context.Context, pool *firebird.Pool, usuarioID uuid.UUID) (http.Handler, *fakeStorage) {
	store := newFakeStorage()
	svc := ventasapp.NewService(ventfb.NewVentaRepo(pool), nil, nil, store,
		fixedClock{T: e2eFixedTime()}, noopOutbox{}, imageprocessor.NoOpProcessor{}, nil, nil, nil, nil)
	r := chi.NewRouter()
	r.Use(txInjector(ctx))
	r.Use(planter(e2eFullPermsUser(usuarioID)))
	r.Use(idempotency.Middleware(idempotency.Config{
		Store:      idempotencyfb.New(pool),
		TTL:        24 * time.Hour,
		Methods:    []string{http.MethodPost, http.MethodPatch},
		RequireKey: false,
	}))
	venthttp.MountRouter(r, svc)
	return r, store
}

func medVentaBody(usuarioID uuid.UUID) venthttp.CrearVentaBody {
	b := validCreateBody()
	b.Vendedores[0].UsuarioID = usuarioID.String()
	return b
}

// medVentaPost sends raw multipart bytes with the given key.
func medVentaPost(router http.Handler, raw []byte, ct, key string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/ventas", bytes.NewReader(raw))
	req.Header.Set("Content-Type", ct)
	if key != "" {
		req.Header.Set(idempotency.HeaderKey, key)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

// medVentaMultipart builds a NEW multipart (new boundary) for body, the way
// OkHttp's MultipartBody.Builder does on every attempt.
func medVentaMultipart(t *testing.T, body venthttp.CrearVentaBody) ([]byte, string) {
	t.Helper()
	return drainBody(t, crearVentaMultipartRequest(t, body))
}

func medFilasVenta(ctx context.Context, t *testing.T, q firebird.Querier, id string) (int, int) {
	t.Helper()
	var ventas, imagenes int
	require.NoError(t, q.QueryRowContext(ctx, `SELECT COUNT(*) FROM MSP_VENTAS WHERE ID = ?`, id).Scan(&ventas))
	require.NoError(t, q.QueryRowContext(ctx, `SELECT COUNT(*) FROM MSP_VENTAS_IMAGENES WHERE VENTA_ID = ?`, id).Scan(&imagenes))
	return ventas, imagenes
}

func medVentaCodigo(rec *httptest.ResponseRecorder) string {
	var e struct {
		Code   string `json:"code"`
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
	if e.Code != "" {
		return e.Code
	}
	var flat map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &flat)
	if c, ok := flat["error"].(map[string]any); ok {
		if s, ok := c["code"].(string); ok {
			return s
		}
	}
	return ""
}

// medVentaIDDeRespuesta lee el id de la venta del cuerpo de un 201.
func medVentaIDDeRespuesta(t *testing.T, rec *httptest.ResponseRecorder) string {
	t.Helper()
	var v struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &v), rec.Body.String())
	return v.ID
}

// medExpirarLlave simula "la llave caducó" (24 h) o "el Save del caché falló"
// (idempotency.go:198-200 sólo lo registra en el log): en ambos casos el
// siguiente reenvío NO encuentra registro y llega al handler. Escribe sólo en
// MSP_IDEMPOTENCY_KEYS y dentro de la transacción de prueba.
func medExpirarLlave(ctx context.Context, t *testing.T, q firebird.Querier, key string) {
	t.Helper()
	res, err := q.ExecContext(ctx, `UPDATE MSP_IDEMPOTENCY_KEYS SET CREATED_AT = ?, EXPIRES_AT = ? WHERE IDEM_KEY = ?`,
		firebird.ToWallClock(time.Now().Add(-25*time.Hour)), firebird.ToWallClock(time.Now().Add(-time.Hour)), key)
	require.NoError(t, err)
	n, _ := res.RowsAffected()
	require.Equal(t, int64(1), n, "control: el primer envío sí guardó su llave en MSP_IDEMPOTENCY_KEYS")
}

// TestMedicionCaptura_Venta_ReenvioMismosBytes: un reintento a nivel
// transporte que reenvía los MISMOS bytes (mismo boundary).
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestMedicionCaptura_Venta_ReenvioMismosBytes(t *testing.T) {
	pool := e2eTestPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		usuarioID := seedE2EUsuario(ctx, t, pool)
		router, _ := medVentaRouter(ctx, pool, usuarioID)

		body := medVentaBody(usuarioID)
		raw, ct := medVentaMultipart(t, body)
		rec1 := medVentaPost(router, raw, ct, body.ID)
		require.Equal(t, http.StatusCreated, rec1.Code, rec1.Body.String())
		rec2 := medVentaPost(router, raw, ct, body.ID)
		t.Logf("mismos bytes: status=%d replay=%q", rec2.Code, rec2.Header().Get("Idempotent-Replay"))
		assert.Equal(t, http.StatusCreated, rec2.Code)
		assert.Equal(t, "true", rec2.Header().Get("Idempotent-Replay"))
		assert.Equal(t, rec1.Body.String(), rec2.Body.String())
		v, img := medFilasVenta(ctx, t, q, body.ID)
		assert.Equal(t, 1, v)
		assert.Equal(t, 1, img)

		// Control positivo: otro id SÍ crea otra fila.
		otro := medVentaBody(usuarioID)
		raw2, ct2 := medVentaMultipart(t, otro)
		rec3 := medVentaPost(router, raw2, ct2, otro.ID)
		require.Equal(t, http.StatusCreated, rec3.Code, rec3.Body.String())
		v2, _ := medFilasVenta(ctx, t, q, otro.ID)
		assert.Equal(t, 1, v2, "control: otro id → otra fila")
	})
}

// TestMedicionCaptura_Venta_ReenvioMultipartNuevo: lo que hace el teléfono
// de verdad — mismo datos, mismo Idempotency-Key, multipart NUEVO. El
// middleware compara el SHA-256 del cuerpo crudo (idempotency.go:141,161),
// que incluye el boundary.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestMedicionCaptura_Venta_ReenvioMultipartNuevo(t *testing.T) {
	pool := e2eTestPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		usuarioID := seedE2EUsuario(ctx, t, pool)
		router, store := medVentaRouter(ctx, pool, usuarioID)

		body := medVentaBody(usuarioID)
		raw1, ct1 := medVentaMultipart(t, body)
		rec1 := medVentaPost(router, raw1, ct1, body.ID)
		require.Equal(t, http.StatusCreated, rec1.Code, rec1.Body.String())
		blobsTrasPrimero := len(store.blobs)

		// (a) Llave viva: segundo envío con boundary nuevo.
		raw2, ct2 := medVentaMultipart(t, body)
		require.NotEqual(t, ct1, ct2, "control: el boundary cambió")
		rec2 := medVentaPost(router, raw2, ct2, body.ID)
		t.Logf("multipart nuevo, llave viva: status=%d code=%q", rec2.Code, medVentaCodigo(rec2))
		assert.Equal(t, http.StatusUnprocessableEntity, rec2.Code)
		assert.Equal(t, "idempotency_key_mismatch", medVentaCodigo(rec2))
		v, img := medFilasVenta(ctx, t, q, body.ID)
		assert.Equal(t, 1, v)
		assert.Equal(t, 1, img)

		// (b) Llave caducada / Save perdido: el reenvío llega al handler.
		// Medido en fb633b5 (antes del arreglo): CrearVentaConImagenes no
		// consultaba FindByID y el duplicado lo paraba la PK de MSP_VENTAS
		// (409 firebird_unique_violation). E-VEN-011: ahora es réplica.
		medExpirarLlave(ctx, t, q, body.ID)
		raw3, ct3 := medVentaMultipart(t, body)
		rec3 := medVentaPost(router, raw3, ct3, body.ID)
		t.Logf("multipart nuevo, sin llave viva: status=%d code=%q body=%s",
			rec3.Code, medVentaCodigo(rec3), rec3.Body.String())
		assert.Equal(t, http.StatusCreated, rec3.Code, "E-VEN-011: réplica de la venta original")
		assert.Equal(t, body.ID, medVentaIDDeRespuesta(t, rec3))
		v, img = medFilasVenta(ctx, t, q, body.ID)
		assert.Equal(t, 1, v, "sigue una venta")
		assert.Equal(t, 1, img, "sigue una imagen")
		t.Logf("blobs: tras_primero=%d tras_reenvio=%d", blobsTrasPrimero, len(store.blobs))
		assert.Len(t, store.blobs, blobsTrasPrimero,
			"el reenvío no escribió blobs y el original sigue")

		// Lo que hace el teléfono ante 409/422: GET de existencia.
		get := httptest.NewRequest(http.MethodGet, "/ventas/"+body.ID, nil)
		getRec := httptest.NewRecorder()
		router.ServeHTTP(getRec, get)
		assert.Equal(t, http.StatusOK, getRec.Code, "el GET de existencia ve la venta")
	})
}

// TestMedicionCaptura_Venta_MismoIDCuerpoDistinto: mismo id y llave con otro
// cuerpo (p. ej. una corrección local antes de que suba).
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestMedicionCaptura_Venta_MismoIDCuerpoDistinto(t *testing.T) {
	pool := e2eTestPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		usuarioID := seedE2EUsuario(ctx, t, pool)
		router, _ := medVentaRouter(ctx, pool, usuarioID)

		body := medVentaBody(usuarioID)
		raw1, ct1 := medVentaMultipart(t, body)
		rec1 := medVentaPost(router, raw1, ct1, body.ID)
		require.Equal(t, http.StatusCreated, rec1.Code, rec1.Body.String())

		cambiado := body
		cambiado.Cliente.Nombre = "Cliente Corregido"
		raw2, ct2 := medVentaMultipart(t, cambiado)
		rec2 := medVentaPost(router, raw2, ct2, body.ID)
		t.Logf("cuerpo distinto, llave viva: status=%d code=%q", rec2.Code, medVentaCodigo(rec2))
		assert.Equal(t, http.StatusUnprocessableEntity, rec2.Code)
		assert.Equal(t, "idempotency_key_mismatch", medVentaCodigo(rec2))

		medExpirarLlave(ctx, t, q, body.ID)
		raw3, ct3 := medVentaMultipart(t, cambiado)
		rec3 := medVentaPost(router, raw3, ct3, body.ID)
		t.Logf("cuerpo distinto, sin llave viva: status=%d code=%q", rec3.Code, medVentaCodigo(rec3))
		// Medido en fb633b5: 409 por la PK. E-VEN-011: mismo id y mismo
		// cliente_id (aquí ninguno) es la misma captura → la original.
		assert.Equal(t, http.StatusCreated, rec3.Code)

		v, _ := medFilasVenta(ctx, t, q, body.ID)
		assert.Equal(t, 1, v)
		var nombre string
		require.NoError(t, q.QueryRowContext(ctx, `SELECT NOMBRE_CLIENTE FROM MSP_VENTAS WHERE ID = ?`, body.ID).Scan(&nombre))
		t.Logf("cliente guardado: %q", nombre)
		assert.Equal(t, strings.ToUpper(body.Cliente.Nombre), strings.TrimSpace(nombre), "se queda el cuerpo ORIGINAL")
	})
}

// medUsuarioComprometido lee un usuario ya confirmado en dev: dos
// transacciones no ven el usuario que la otra sembró sin confirmar.
func medUsuarioComprometido(t *testing.T, pool *firebird.Pool) uuid.UUID {
	t.Helper()
	var raw string
	if err := pool.DB.QueryRowContext(context.Background(),
		`SELECT FIRST 1 ID FROM MSP_USUARIOS ORDER BY CREATED_AT`).Scan(&raw); err != nil {
		t.Skipf("no hay usuario confirmado en dev: %v", err)
	}
	id, err := uuid.Parse(strings.TrimSpace(raw))
	require.NoError(t, err)
	return id
}

// medVentaCarrera: A crea la venta en su transacción y la deja abierta; B
// manda la venta bodyB en otra transacción. Devuelve si B terminó con A
// abierta, cuántas filas de B se veían entonces (desde B) y el status final.
func medVentaCarrera(t *testing.T, pool *firebird.Pool, mismoID bool) (bool, int) {
	t.Helper()
	var (
		bTermino bool
		statusB  int
	)
	usuarioID := medUsuarioComprometido(t, pool)
	bodyA := medVentaBody(usuarioID)
	bodyB := bodyA
	if !mismoID {
		bodyB = medVentaBody(usuarioID)
	}
	done := make(chan int, 1)

	fbtestutil.WithTestTransaction(t, pool, func(ctxA context.Context) {
		routerA, _ := medVentaRouter(ctxA, pool, usuarioID)
		rawA, ctA := medVentaMultipart(t, bodyA)
		recA := medVentaPost(routerA, rawA, ctA, bodyA.ID)
		require.Equal(t, http.StatusCreated, recA.Code, recA.Body.String())

		rawB, ctB := medVentaMultipart(t, bodyB)
		go fbtestutil.WithTestTransaction(t, pool, func(ctxB context.Context) {
			routerB, _ := medVentaRouter(ctxB, pool, usuarioID)
			done <- medVentaPost(routerB, rawB, ctB, bodyB.ID).Code
		})
		select {
		case statusB = <-done:
			bTermino = true
		case <-time.After(4 * time.Second):
		}
	}) // A revierte aquí.

	if !bTermino {
		select {
		case statusB = <-done:
		case <-time.After(60 * time.Second):
			t.Fatal("B no terminó 60 s después de revertir A")
		}
	}
	return bTermino, statusB
}

// TestMedicionCaptura_Venta_Concurrente_MismoID_ElSegundoEsperaAlPrimero:
// dos envíos simultáneos con el mismo id. El caché de idempotencia es
// leer-luego-guardar (idempotency.go:143-147, Save tras el handler): B no ve
// la llave de A y llega al handler. Mide que B queda esperando en la PK de
// MSP_VENTAS mientras A está abierta. A revierte; el caso "A confirma" exige
// commit y NO se mide aquí.
//
//nolint:paralleltest // serial: two transactions against the dev DB.
func TestMedicionCaptura_Venta_Concurrente_MismoID_ElSegundoEsperaAlPrimero(t *testing.T) {
	pool := e2eTestPool(t)
	termino, status := medVentaCarrera(t, pool, true)
	t.Logf("mismo id: B_termino_con_A_abierta=%v status_B_final=%d", termino, status)
	assert.False(t, termino, "B espera el candado de la PK mientras A está abierta")
	assert.Equal(t, http.StatusCreated, status, "con A revertida, B entra")
}

// Control positivo de la carrera: con ids distintos B no espera.
//
//nolint:paralleltest // serial: two transactions against the dev DB.
func TestMedicionCaptura_Venta_Concurrente_IDDistinto_NoEspera(t *testing.T) {
	pool := e2eTestPool(t)
	termino, status := medVentaCarrera(t, pool, false)
	t.Logf("id distinto: B_termino_con_A_abierta=%v status_B=%d", termino, status)
	assert.True(t, termino, "control: B no espera a A con otro id")
	assert.Equal(t, http.StatusCreated, status)
}
