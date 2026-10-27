// Pruebas de integración del repositorio de tareas (plan P3 Tarea 4,
// E-VIS-092). Todas corren en fbtestutil.WithTestTransaction: se revierten y
// no confirman nada. VentaParaTarea SOLO lee MSP_SALDOS_VENTAS.
//
// Necesitan la migración 000069 aplicada: contra una base sin ella fallan en
// el control positivo de la tabla, a propósito (no se saltan en silencio).
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// relojTareas es un outbound.Clock que la prueba mueve a mano.
type relojTareas struct{ t time.Time }

func (r *relojTareas) Now() time.Time { return r.t }

func repoTareas(pool *firebird.Pool, reloj outbound.Clock) *visitasfb.Repo {
	return visitasfb.New(pool, reloj, visitasfb.WithRetrasoBajada(nIntegracion))
}

// tareaPrueba arma una tarea guardable con RehydrateTarea (la fecha puede ser
// pasada: el repositorio no valida, guarda lo que el dominio ya aceptó).
type tareaPrueba struct {
	zona, venta, cliente int
	fecha                string
	hora, nota           *string
	reemplazaA           *uuid.UUID
}

func (p tareaPrueba) tarea(t *testing.T) *domain.Tarea {
	t.Helper()
	f, err := domain.ParseFechaCivil(p.fecha)
	require.NoError(t, err)
	var h *domain.HoraCivil
	if p.hora != nil {
		hc, err := domain.ParseHoraCivil(*p.hora)
		require.NoError(t, err)
		h = &hc
	}
	venta, cliente := p.venta, p.cliente
	if venta == 0 {
		venta = 4401
	}
	if cliente == 0 {
		cliente = 11486
	}
	ahora := time.Now().UTC()
	por := uuid.New()
	return domain.RehydrateTarea(domain.RehydrateTareaParams{
		ID: uuid.New(), VentaID: venta, ClienteID: cliente, ZonaClienteID: p.zona,
		Fecha: f, Hora: h, Nota: p.nota, ReemplazaA: p.reemplazaA,
		CreatedAt: ahora, CreatedBy: por, UpdatedAt: ahora, UpdatedBy: por,
	})
}

func ptr[T any](v T) *T { return &v }

// requireTablaTareas es el control positivo: la base tiene la 000069.
func requireTablaTareas(ctx context.Context, t *testing.T, q firebird.Querier) {
	t.Helper()
	var n int
	require.NoError(t, q.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM RDB$RELATIONS WHERE RDB$RELATION_NAME = 'MSP_TAREAS_VISITA'`).Scan(&n))
	require.Equal(t, 1, n, "control positivo: MSP_TAREAS_VISITA existe (migración 000069)")
}

// TestE2E_TareasRepo_InsertarYBuscar_EVIS092: lo que se guarda se lee igual
// (venta, cliente, zona, fecha civil en los bordes de año, hora, nota con
// acentos, reemplaza_a); CREATED_AT y UPDATED_AT son los del reloj del
// repositorio leído DENTRO de la transacción, no los de la entidad; el mismo
// id otra vez es ErrTareaYaExiste; un reemplaza_a inexistente es
// ErrTareaReemplazaInexistente; un id que no existe es ErrTareaNoEncontrada.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_TareasRepo_InsertarYBuscar_EVIS092(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		requireTablaTareas(ctx, t, firebird.GetQuerier(ctx, pool.DB))
		reloj := &relojTareas{t: time.Date(2026, 10, 19, 18, 0, 0, 0, time.UTC)}
		repo := repoTareas(pool, reloj)

		vieja := tareaPrueba{zona: 970001, fecha: "2026-12-31", hora: ptr("23:59")}.tarea(t)
		require.NoError(t, repo.Insertar(ctx, vieja))
		nueva := tareaPrueba{
			zona: 970001, venta: 5502, cliente: 7788, fecha: "2027-01-01",
			nota: ptr("llevar el recibo de Íñigo Peña, pagó en efectivo"), reemplazaA: ptr(vieja.ID()),
		}.tarea(t)
		require.NoError(t, repo.Insertar(ctx, nueva))

		for _, esperada := range []*domain.Tarea{vieja, nueva} {
			got, err := repo.Buscar(ctx, esperada.ID())
			require.NoError(t, err)
			assert.True(t, esperada.MismoContenido(got), "mismo contenido")
			assert.Equal(t, esperada.Fecha().String(), got.Fecha().String(), "fecha civil sin corrimiento (E-VIS-014)")
			assert.Equal(t, esperada.ClienteID(), got.ClienteID())
			assert.Equal(t, esperada.ZonaClienteID(), got.ZonaClienteID())
			assert.Equal(t, esperada.CreatedBy(), got.CreatedBy())
			assert.Equal(t, esperada.UpdatedBy(), got.UpdatedBy())
			assert.True(t, got.CreatedAt().Equal(reloj.t), "CREATED_AT del reloj del repo: %v", got.CreatedAt())
			assert.True(t, got.UpdatedAt().Equal(reloj.t), "UPDATED_AT del reloj del repo: %v", got.UpdatedAt())
			assert.Nil(t, got.CanceladaAt())
			assert.Nil(t, got.CanceladaBy())
		}
		got, err := repo.Buscar(ctx, nueva.ID())
		require.NoError(t, err)
		assert.Nil(t, got.Hora(), "sin hora")
		hv, err := repo.Buscar(ctx, vieja.ID())
		require.NoError(t, err)
		require.NotNil(t, hv.Hora())
		assert.Equal(t, "23:59", hv.Hora().String())
		require.NotNil(t, got.ReemplazaA())
		assert.Equal(t, vieja.ID(), *got.ReemplazaA())

		require.ErrorIs(t, repo.Insertar(ctx, vieja), outbound.ErrTareaYaExiste)

		huerfana := tareaPrueba{zona: 970001, fecha: "2027-01-02", reemplazaA: ptr(uuid.New())}.tarea(t)
		require.ErrorIs(t, repo.Insertar(ctx, huerfana), domain.ErrTareaReemplazaInexistente)

		_, err = repo.Buscar(ctx, uuid.New())
		assert.ErrorIs(t, err, domain.ErrTareaNoEncontrada)
	})
}

// TestE2E_TareasRepo_CancelarDosVeces_EVIS092: la primera cancelación estampa
// CANCELADA_AT/BY y UPDATED_AT/BY con el reloj del repo y devuelve true; la
// segunda devuelve false y NO mueve nada (el UPDATE solo aplica mientras
// CANCELADA_AT IS NULL). Cancelar un id que no existe es ErrTareaNoEncontrada.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_TareasRepo_CancelarDosVeces_EVIS092(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		requireTablaTareas(ctx, t, firebird.GetQuerier(ctx, pool.DB))
		t0 := time.Date(2026, 10, 19, 18, 0, 0, 0, time.UTC)
		reloj := &relojTareas{t: t0}
		repo := repoTareas(pool, reloj)
		tarea := tareaPrueba{zona: 970002, fecha: "2026-10-20"}.tarea(t)
		require.NoError(t, repo.Insertar(ctx, tarea))

		quien, otro := uuid.New(), uuid.New()
		reloj.t = t0.Add(time.Minute)
		cambio, err := repo.Cancelar(ctx, tarea.ID(), quien)
		require.NoError(t, err)
		assert.True(t, cambio, "la primera cancela")
		got, err := repo.Buscar(ctx, tarea.ID())
		require.NoError(t, err)
		require.NotNil(t, got.CanceladaAt())
		assert.True(t, got.CanceladaAt().Equal(t0.Add(time.Minute)))
		assert.Equal(t, quien, *got.CanceladaBy())
		assert.True(t, got.UpdatedAt().Equal(t0.Add(time.Minute)), "la cancelación mueve UPDATED_AT: viaja por la bajada")
		assert.Equal(t, quien, got.UpdatedBy())

		reloj.t = t0.Add(time.Hour)
		cambio, err = repo.Cancelar(ctx, tarea.ID(), otro)
		require.NoError(t, err)
		assert.False(t, cambio, "E-VIS-092: la segunda no cambia nada")
		got2, err := repo.Buscar(ctx, tarea.ID())
		require.NoError(t, err)
		assert.True(t, got2.CanceladaAt().Equal(t0.Add(time.Minute)), "CANCELADA_AT no se mueve")
		assert.Equal(t, quien, *got2.CanceladaBy(), "CANCELADA_BY no se mueve")
		assert.True(t, got2.UpdatedAt().Equal(t0.Add(time.Minute)), "UPDATED_AT no se mueve")

		_, err = repo.Cancelar(ctx, uuid.New(), quien)
		assert.ErrorIs(t, err, domain.ErrTareaNoEncontrada)
	})
}

// TestE2E_TareasRepo_VentaParaTarea_EVIS092: cliente y zona salen de
// MSP_SALDOS_VENTAS (solo lectura) por DOCTO_CC_ID; una venta que no está es
// ErrTareaVentaNoEncontrada.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_TareasRepo_VentaParaTarea_EVIS092(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		zona := zonaNuevaAgenda(ctx, t, q)
		cliente := microsipseed.ClienteEnZona(t, q, "Ramírez Ortega, Lucía (tareas e2e)", zona)
		venta := microsipseed.VentaCredito(t, q, cliente, microsipseed.OpcionesVenta{Fecha: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC)})

		var n int
		require.NoError(t, q.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM MSP_SALDOS_VENTAS WHERE DOCTO_CC_ID = ?`, venta.CargoCCID).Scan(&n))
		require.Equal(t, 1, n, "control positivo: el trigger llenó MSP_SALDOS_VENTAS")

		repo := repoTareas(pool, outbound.ProductionClock{})
		c, z, err := repo.VentaParaTarea(ctx, venta.CargoCCID)
		require.NoError(t, err)
		assert.Equal(t, cliente, c)
		assert.Equal(t, zona, z)

		_, _, err = repo.VentaParaTarea(ctx, 2_000_000_000)
		assert.ErrorIs(t, err, domain.ErrTareaVentaNoEncontrada)
	})
}

// TestE2E_TareasRepo_ListarPorZona_EVIS092: el listado del escritorio es el
// predicado de la zona SIN la marca segura (la oficina ve lo que acaba de
// asignar), con canceladas, en orden de fecha e id.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_TareasRepo_ListarPorZona_EVIS092(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		requireTablaTareas(ctx, t, firebird.GetQuerier(ctx, pool.DB))
		repo := repoTareas(pool, outbound.ProductionClock{})
		desde := time.Date(2026, 10, 1, 6, 0, 0, 0, time.UTC) // 00:00 del 1 en CDMX
		a := tareaPrueba{zona: 970003, fecha: "2026-10-01"}.tarea(t)
		b := tareaPrueba{zona: 970003, fecha: "2026-10-05"}.tarea(t)
		antes := tareaPrueba{zona: 970003, fecha: "2026-09-30"}.tarea(t)
		otra := tareaPrueba{zona: 970004, fecha: "2026-10-05"}.tarea(t)
		for _, x := range []*domain.Tarea{b, a, antes, otra} {
			require.NoError(t, repo.Insertar(ctx, x))
		}
		_, err := repo.Cancelar(ctx, b.ID(), uuid.New())
		require.NoError(t, err)

		got, err := repo.ListarPorZona(ctx, 970003, desde)
		require.NoError(t, err)
		ids := make([]string, len(got))
		for i, x := range got {
			ids[i] = x.ID().String()
		}
		assert.Equal(t, []string{a.ID().String(), b.ID().String()}, ids, "desde es inclusivo; sin la de otra zona")
		assert.NotNil(t, got[1].CanceladaAt(), "la cancelada se lista")
	})
}

// idsDeTareas devuelve los ids como texto.
func idsDeTareas(ts []*domain.Tarea) []string {
	out := make([]string, len(ts))
	for i, x := range ts {
		out[i] = x.ID().String()
	}
	return out
}

// notaDe500 es una nota de exactamente 500 codepoints con multibyte (ñ, á, é,
// ☕ de 3 bytes y 🧾 de 4): el tope de MSP_TAREAS_VISITA.NOTA y del dominio.
// Termina en un carácter visible para que el recorte de espacios no la acorte.
func notaDe500() string {
	base := []rune("Señora Pérez pidió que pasen después de las 5; ñandú ☕ 🧾 ")
	out := make([]rune, 0, 500)
	for len(out) < 499 {
		out = append(out, base[len(out)%len(base)])
	}
	return string(append(out, 'ü'))
}
