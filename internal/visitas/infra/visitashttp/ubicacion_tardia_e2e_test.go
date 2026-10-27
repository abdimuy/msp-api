//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitashttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// E-VIS-113 (MEDIDO 2026-10-27, dev, FB real): reenviar el mismo UUID con otra
// ubicacion devuelve 201 con la fila ORIGINAL; no actualiza ni da 409/422.
// E-VIS-114: la ubicacion tardia entra por PATCH /visitas/{id}/ubicacion.

func ubicacionBody(t *testing.T, id uuid.UUID, clienteID int, fecha time.Time, lat, lng float64) []byte {
	t.Helper()
	var m map[string]any
	require.NoError(t, json.Unmarshal(visitasE2EBuildBody(t, id, clienteID,
		visitasE2EMarkerCobrador("José Luis Ramírez"), "cliente no estaba", "No se encontraba", fecha), &m))
	m["lat"], m["lng"] = lat, lng
	b, err := json.Marshal(m)
	require.NoError(t, err)
	return b
}

func patchUbicacion(t *testing.T, root http.Handler, id uuid.UUID, lat, lng float64) (int, string) {
	t.Helper()
	b, err := json.Marshal(map[string]any{"lat": lat, "lng": lng})
	require.NoError(t, err)
	rec := visitasE2EDoRequest(t, root, http.MethodPatch, "/v2/visitas/"+id.String()+"/ubicacion", b, "")
	return rec.Code, rec.Body.String()
}

//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_Visitas_EVIS113_ReenvioMismoUUIDNoCambiaLaUbicacion(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)
		root, _ := visitasE2EAssembleRouter(ctx, t, pool, visitasE2EFullUser())
		id, fecha := uuid.New(), time.Now().UTC().Add(-time.Hour)

		rec1 := visitasE2EDoRequest(t, root, http.MethodPost, "/v2/visitas", ubicacionBody(t, id, clienteID, fecha, 0, 0), id.String())
		require.Equal(t, http.StatusCreated, rec1.Code)
		rec2 := visitasE2EDoRequest(t, root, http.MethodPost, "/v2/visitas", ubicacionBody(t, id, clienteID, fecha, 19.432608, -99.133209), id.String())
		require.Equal(t, http.StatusCreated, rec2.Code, "el reenvio responde 201, no 409/422")

		got, err := visitasfb.New(pool, visitasoutbound.ProductionClock{}).FindByID(ctx, id)
		require.NoError(t, err)
		assert.Zero(t, got.Lat(), "el reenvio NO aplica la ubicacion nueva")
		assert.Zero(t, got.Lng())
		assert.Equal(t, 1, visitasE2ECountByID(ctx, t, q, id))
	})
}

//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_Visitas_EVIS114_UbicacionTardia(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)
		root, _ := visitasE2EAssembleRouter(ctx, t, pool, visitasE2EFullUser())
		repo := visitasfb.New(pool, visitasoutbound.ProductionClock{})
		id, fecha := uuid.New(), time.Now().UTC().Add(-time.Hour)

		rec := visitasE2EDoRequest(t, root, http.MethodPost, "/v2/visitas", ubicacionBody(t, id, clienteID, fecha, 0, 0), id.String())
		require.Equal(t, http.StatusCreated, rec.Code)
		antes, err := repo.FindByID(ctx, id)
		require.NoError(t, err)

		// 1. Se aplica sobre la fila en 0,0 y no cambia nada mas.
		code, body := patchUbicacion(t, root, id, 19.432608, -99.133209)
		require.Equal(t, http.StatusOK, code, body)
		des, err := repo.FindByID(ctx, id)
		require.NoError(t, err)
		assert.InDelta(t, 19.432608, des.Lat(), 1e-6)
		assert.InDelta(t, -99.133209, des.Lng(), 1e-6)
		assert.Equal(t, antes.Cobrador(), des.Cobrador())
		assert.Equal(t, antes.Nota(), des.Nota())
		assert.Equal(t, antes.TipoVisita(), des.TipoVisita())
		assert.Equal(t, antes.ClienteID(), des.ClienteID())
		assert.WithinDuration(t, antes.Fecha(), des.Fecha(), 0)
		assert.Equal(t, 1, visitasE2ECountByID(ctx, t, q, id), "nunca duplica la visita")

		// 2. Idempotente: el mismo fix otra vez es 200 y la misma fila.
		code, _ = patchUbicacion(t, root, id, 19.432608, -99.133209)
		assert.Equal(t, http.StatusOK, code)

		// 3. Otro fix distinto NO mueve una ubicacion ya puesta; devuelve la guardada.
		code, body = patchUbicacion(t, root, id, 20.5, -100.5)
		require.Equal(t, http.StatusOK, code)
		var dto struct{ Lat, Lng float64 }
		require.NoError(t, json.Unmarshal([]byte(body), &dto))
		assert.InDelta(t, 19.432608, dto.Lat, 1e-6)
		des, err = repo.FindByID(ctx, id)
		require.NoError(t, err)
		assert.InDelta(t, 19.432608, des.Lat(), 1e-6)

		// 4. El reenvio POST del mismo UUID tras la ubicacion tampoco la pisa con 0,0.
		rec = visitasE2EDoRequest(t, root, http.MethodPost, "/v2/visitas", ubicacionBody(t, id, clienteID, fecha, 0, 0), id.String())
		require.Equal(t, http.StatusCreated, rec.Code)
		des, err = repo.FindByID(ctx, id)
		require.NoError(t, err)
		assert.InDelta(t, 19.432608, des.Lat(), 1e-6)
	})
}

//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_Visitas_EVIS114_UbicacionTardiaRechazos(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)
		root, _ := visitasE2EAssembleRouter(ctx, t, pool, visitasE2EFullUser())
		repo := visitasfb.New(pool, visitasoutbound.ProductionClock{})

		// Id desconocido: 404 y NO crea la visita.
		ghost := uuid.New()
		code, _ := patchUbicacion(t, root, ghost, 19.4, -99.1)
		assert.Equal(t, http.StatusNotFound, code)
		assert.Equal(t, 0, visitasE2ECountByID(ctx, t, q, ghost))

		id := uuid.New()
		rec := visitasE2EDoRequest(t, root, http.MethodPost, "/v2/visitas",
			ubicacionBody(t, id, clienteID, time.Now().UTC().Add(-time.Hour), 0, 0), id.String())
		require.Equal(t, http.StatusCreated, rec.Code)

		for name, c := range map[string][2]float64{
			"0,0": {0, 0}, "lat fuera de rango": {91, -99}, "lng fuera de rango": {19, -181},
		} {
			code, _ = patchUbicacion(t, root, id, c[0], c[1])
			assert.Equal(t, http.StatusUnprocessableEntity, code, name)
		}
		// Falta un campo: 422, no un 0 silencioso.
		r := visitasE2EDoRequest(t, root, http.MethodPatch, "/v2/visitas/"+id.String()+"/ubicacion", []byte(`{"lat":19.4}`), "")
		assert.Equal(t, http.StatusUnprocessableEntity, r.Code)

		got, err := repo.FindByID(ctx, id)
		require.NoError(t, err)
		assert.Zero(t, got.Lat(), "los rechazos no tocan la fila")
		assert.Zero(t, got.Lng())
	})
}

// E-VIS-114: sin el permiso de escribir visitas (cobranza:ver_pagos) el PATCH
// contesta 403 y la fila no se toca.
//
//nolint:paralleltest // serial: shares the rollback-only tx.
func TestE2E_Visitas_EVIS114_UbicacionTardiaSinPermiso(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := visitasE2EClienteID(t, q)
		id := uuid.New()
		conPermiso, _ := visitasE2EAssembleRouter(ctx, t, pool, visitasE2EFullUser())
		rec := visitasE2EDoRequest(t, conPermiso, http.MethodPost, "/v2/visitas",
			ubicacionBody(t, id, clienteID, time.Now().UTC().Add(-time.Hour), 0, 0), id.String())
		require.Equal(t, http.StatusCreated, rec.Code)

		sinPermiso := visitasE2EFullUser()
		sinPermiso.Permisos = nil
		root, _ := visitasE2EAssembleRouter(ctx, t, pool, sinPermiso)
		code, _ := patchUbicacion(t, root, id, 19.4, -99.1)
		assert.Equal(t, http.StatusForbidden, code)

		got, err := visitasfb.New(pool, visitasoutbound.ProductionClock{}).FindByID(ctx, id)
		require.NoError(t, err)
		assert.Zero(t, got.Lat())
	})
}
