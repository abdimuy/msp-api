//nolint:misspell // vocabulario español (venta, reenvío, evidencia) por convención.
package venthttp_test

// E-VEN-011 / E-VEN-012 contra Firebird real con la cadena de producción
// (idempotency → venthttp) y MSP_IDEMPOTENCY_KEYS real. Todo dentro de
// fbtestutil.WithTestTransaction: nada se confirma en dev.

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
	"github.com/abdimuy/msp-api/internal/ventas/infra/venthttp"
)

// capVentaMultipartConID arma un multipart NUEVO (boundary nuevo) con la
// evidencia y su id_0 estable, la forma que tendría el teléfono si manda ids
// de imagen fijos: la llave de almacenamiento queda ventas/<venta>/<id_0>.jpg.
func capVentaMultipartConID(t *testing.T, body venthttp.CrearVentaBody, imgID uuid.UUID, foto []byte) ([]byte, string) {
	t.Helper()
	datos, err := json.Marshal(body)
	require.NoError(t, err)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	require.NoError(t, mw.WriteField("datos", string(datos)))
	require.NoError(t, mw.WriteField("id_0", imgID.String()))
	hdr := make(textproto.MIMEHeader)
	hdr.Set("Content-Disposition", `form-data; name="imagen"; filename="evidencia.jpg"`)
	hdr.Set("Content-Type", "image/jpeg")
	fw, err := mw.CreatePart(hdr)
	require.NoError(t, err)
	_, err = fw.Write(foto)
	require.NoError(t, err)
	require.NoError(t, mw.Close())
	return buf.Bytes(), mw.FormDataContentType()
}

// TestCaptura_E_VEN_011_Venta_ReenvioConLaMismaEvidencia_ConservaElBlob: el
// reenvío llega al handler (llave de idempotencia caducada) con el mismo id_0.
// Sin E-VEN-011 la evidencia se escribía sobre la llave del original y el
// 409 de la PK la borraba con cleanupBlobs (INFERIDO en la compuerta ANTES
// ae84f8d Q1 "ventas con id_0 estable también, hoy no en campo").
//
//nolint:paralleltest // serial: comparte la tx que revierte.
func TestCaptura_E_VEN_011_Venta_ReenvioConLaMismaEvidencia_ConservaElBlob(t *testing.T) {
	pool := e2eTestPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		usuarioID := seedE2EUsuario(ctx, t, pool)
		router, store := medVentaRouter(ctx, pool, usuarioID)

		body := medVentaBody(usuarioID)
		imgID := uuid.New()
		foto := crearVentaStubJPEG(t)
		raw1, ct1 := capVentaMultipartConID(t, body, imgID, foto)
		rec1 := medVentaPost(router, raw1, ct1, body.ID)
		require.Equal(t, http.StatusCreated, rec1.Code, rec1.Body.String())
		key := "ventas/" + body.ID + "/" + imgID.String() + ".jpg"
		store.mu.Lock()
		original, ok := store.blobs[key]
		store.mu.Unlock()
		require.True(t, ok, "control: el primer envío dejó la evidencia en %s", key)

		medExpirarLlave(ctx, t, q, body.ID)
		raw2, ct2 := capVentaMultipartConID(t, body, imgID, append(bytes.Clone(foto), 0x00))
		rec2 := medVentaPost(router, raw2, ct2, body.ID)
		t.Logf("reenvío con id_0 estable: status=%d body=%s", rec2.Code, rec2.Body.String())
		assert.Equal(t, http.StatusCreated, rec2.Code, "réplica de la venta original")
		assert.Equal(t, body.ID, medVentaIDDeRespuesta(t, rec2))

		store.mu.Lock()
		despues, sigue := store.blobs[key]
		n := len(store.blobs)
		store.mu.Unlock()
		assert.True(t, sigue, "la evidencia original sigue")
		assert.Equal(t, original, despues, "sin sobrescribir")
		assert.Equal(t, 1, n)
		v, img := medFilasVenta(ctx, t, q, body.ID)
		assert.Equal(t, 1, v)
		assert.Equal(t, 1, img)
	})
}

// TestCaptura_E_VEN_012_Venta_MismoIDOtroCliente_409SinTocarLaEvidencia.
//
//nolint:paralleltest // serial: comparte la tx que revierte.
func TestCaptura_E_VEN_012_Venta_MismoIDOtroCliente_409SinTocarLaEvidencia(t *testing.T) {
	pool := e2eTestPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		usuarioID := seedE2EUsuario(ctx, t, pool)
		router, store := medVentaRouter(ctx, pool, usuarioID)

		body := medVentaBody(usuarioID)
		imgID := uuid.New()
		raw1, ct1 := capVentaMultipartConID(t, body, imgID, crearVentaStubJPEG(t))
		require.Equal(t, http.StatusCreated, medVentaPost(router, raw1, ct1, body.ID).Code)
		key := "ventas/" + body.ID + "/" + imgID.String() + ".jpg"

		medExpirarLlave(ctx, t, q, body.ID)
		otro := body
		clienteID := 424242
		otro.Cliente.ClienteID = &clienteID
		raw2, ct2 := capVentaMultipartConID(t, otro, imgID, crearVentaStubJPEG(t))
		rec2 := medVentaPost(router, raw2, ct2, body.ID)
		t.Logf("mismo id otro cliente: status=%d code=%q", rec2.Code, medVentaCodigo(rec2))
		assert.Equal(t, http.StatusConflict, rec2.Code)
		assert.Equal(t, "venta_id_en_uso", medVentaCodigo(rec2))
		assert.True(t, store.has(key), "la evidencia original sigue")
	})
}

// TestCaptura_E_VEN_013_Venta_SinClienteQueLaOficinaAplico_ReenvioEsLlegada:
// el teléfono capturó la venta sin cliente_id; al aplicarla la oficina le
// asigna CLIENTE_ID (aplicar_venta.go, simulado aquí con UPDATE dentro de la
// tx, como la compuerta DESPUÉS). El reenvío del mismo cuerpo es 201, no el
// 409 venta_id_en_uso falso.
//
//nolint:paralleltest // serial: comparte la tx que revierte.
func TestCaptura_E_VEN_013_Venta_SinClienteQueLaOficinaAplico_ReenvioEsLlegada(t *testing.T) {
	pool := e2eTestPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		usuarioID := seedE2EUsuario(ctx, t, pool)
		router, _ := medVentaRouter(ctx, pool, usuarioID)

		body := medVentaBody(usuarioID)
		require.Nil(t, body.Cliente.ClienteID, "control: la captura no trae cliente")
		raw1, ct1 := capVentaMultipartConID(t, body, uuid.New(), crearVentaStubJPEG(t))
		require.Equal(t, http.StatusCreated, medVentaPost(router, raw1, ct1, body.ID).Code)

		clienteID := microsipseed.Cliente(t, q, "Captura Oficina Asigno")
		res, err := q.ExecContext(ctx, `UPDATE MSP_VENTAS SET CLIENTE_ID = ? WHERE ID = ?`, clienteID, body.ID)
		require.NoError(t, err)
		n, _ := res.RowsAffected()
		require.Equal(t, int64(1), n)

		medExpirarLlave(ctx, t, q, body.ID)
		raw2, ct2 := capVentaMultipartConID(t, body, uuid.New(), crearVentaStubJPEG(t))
		rec2 := medVentaPost(router, raw2, ct2, body.ID)
		t.Logf("reenvío tras asignar cliente: status=%d code=%q", rec2.Code, medVentaCodigo(rec2))
		assert.Equal(t, http.StatusCreated, rec2.Code)
		assert.Equal(t, body.ID, medVentaIDDeRespuesta(t, rec2))
	})
}
