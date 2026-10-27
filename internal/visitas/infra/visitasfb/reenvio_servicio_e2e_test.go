// Pruebas de integración del reenvío del mismo id (spec §5.2.3, cierra H6,
// I10) con el servicio y el repositorio REALES, en
// fbtestutil.WithTestTransaction (se revierten).
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"math"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
)

// TestReenvio_BloqueAusenteNoBorra_RepoYServicio — Review Focus 3 con el repo
// real: una visita con promesa y cita, reenviada por un APK viejo sin los
// campos, conserva los dos bloques y su UPDATED_AT. Y el repo mismo no tiene
// forma de borrar: un relleno con bloques nil no escribe.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestReenvio_BloqueAusenteNoBorra_RepoYServicio(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := visitasfb.New(pool, reloj(t1, t2))
		svc := app.NewService(repo, reloj(t1))
		in := inputDeServicio(uuid.New())
		in.PromesaVentaID, in.PromesaFecha, in.PromesaMontoCentavos = p(13914738), p("2026-10-20"), p(int64(15000))
		in.CitaFecha, in.CitaHora = p("2026-10-18"), p("16:30")
		_, err := svc.RegistrarVisita(ctx, in, uuid.New())
		require.NoError(t, err)

		viejo := inputDeServicio(in.ID) // sin compromiso
		v, err := svc.RegistrarVisita(ctx, viejo, uuid.New())
		require.NoError(t, err)
		require.NotNil(t, v.Promesa())
		require.NotNil(t, v.Cita())

		got, err := repo.FindByID(ctx, in.ID)
		require.NoError(t, err)
		assert.Equal(t, "2026-10-20", got.Promesa().Fecha().String())
		assert.Equal(t, "16:30", got.Cita().Hora().String())
		assert.True(t, t1.Equal(*got.UpdatedAt()), "nada se escribió: UPDATED_AT sigue en el del insert")

		n, err := repo.RellenarCompromiso(ctx, in.ID, nil, nil)
		require.NoError(t, err)
		assert.Equal(t, int64(0), n)
		got, err = repo.FindByID(ctx, in.ID)
		require.NoError(t, err)
		assert.NotNil(t, got.Promesa())
		assert.NotNil(t, got.Cita())
	})
}

// TestE2E_Reenvio_CompromisoDistintoNoEscribeNada — fila 5 con el repo real:
// 422 visita_compromiso_distinto y la fila (bloques y UPDATED_AT) intacta.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_Reenvio_CompromisoDistintoNoEscribeNada(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := visitasfb.New(pool, reloj(t1, t2))
		svc := app.NewService(repo, reloj(t1))
		in := inputDeServicio(uuid.New())
		in.PromesaFecha = p("2026-10-20")
		_, err := svc.RegistrarVisita(ctx, in, uuid.New())
		require.NoError(t, err)

		otro := inputDeServicio(in.ID)
		otro.PromesaFecha = p("2026-10-21")
		otro.CitaFecha = p("2026-10-19") // bloque nulo en el servidor: tampoco se rellena
		v, err := svc.RegistrarVisita(ctx, otro, uuid.New())
		require.ErrorIs(t, err, domain.ErrVisitaCompromisoDistinto)
		assert.Nil(t, v)

		got, err := repo.FindByID(ctx, in.ID)
		require.NoError(t, err)
		assert.Equal(t, "2026-10-20", got.Promesa().Fecha().String())
		assert.Nil(t, got.Cita(), "el 422 no rellena a medias")
		assert.True(t, t1.Equal(*got.UpdatedAt()))
	})
}

// TestE2E_Reenvio_RellenoConRepoReal — fila 2 con el repo real: el servicio
// rellena y devuelve la fila releída, con el UPDATED_AT del relleno.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_Reenvio_RellenoConRepoReal(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := visitasfb.New(pool, reloj(t1, t2))
		svc := app.NewService(repo, reloj(t1))
		in := inputDeServicio(uuid.New())
		_, err := svc.RegistrarVisita(ctx, in, uuid.New())
		require.NoError(t, err)

		con := inputDeServicio(in.ID)
		con.CitaFecha, con.CitaHora = p("2026-10-18"), p("16:30")
		v, err := svc.RegistrarVisita(ctx, con, uuid.New())
		require.NoError(t, err)
		require.NotNil(t, v.Cita())
		assert.Equal(t, "16:30", v.Cita().Hora().String())
		require.NotNil(t, v.UpdatedAt())
		assert.True(t, t2.Equal(*v.UpdatedAt()), "la respuesta es la fila releída")
	})
}

func inputDeServicio(id uuid.UUID) app.RegistrarVisitaInput {
	return app.RegistrarVisitaInput{
		ID:            id,
		Cobrador:      markedCobrador("Gutiérrez Ortega, Rosa"),
		CobradorID:    42,
		Fecha:         t1.Add(-time.Hour),
		FormaCobroID:  87327,
		Lat:           19.432608,
		Lng:           -99.133209,
		TipoVisita:    string(testTipoVisita),
		ZonaClienteID: 7,
		ClienteID:     11486,
	}
}

// TestE2E_PromesaVentaQueNoCabeEnInteger_Es422 — PROMESA_VENTA_ID es INTEGER.
// Un promesa_venta_id mayor que MaxInt32 llegaba al INSERT y el driver lo
// rechazaba: 500. Es un dato inválido del cliente: 422
// visita_promesa_venta_invalida (§5.2.2), antes de tocar la base.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_PromesaVentaQueNoCabeEnInteger_Es422(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := visitasfb.New(pool, reloj(t1))
		svc := app.NewService(repo, reloj(t1))
		in := inputDeServicio(uuid.New())
		in.PromesaVentaID, in.PromesaFecha = p(math.MaxInt32+1), p("2026-10-20")

		v, err := svc.RegistrarVisita(ctx, in, uuid.New())

		require.ErrorIs(t, err, domain.ErrVisitaPromesaVentaInvalida)
		assert.Nil(t, v)
		var ae *apperror.Error
		require.ErrorAs(t, err, &ae)
		assert.Equal(t, apperror.KindValidation, ae.Kind, "validación = 422")
		_, err = repo.FindByID(ctx, in.ID)
		require.ErrorIs(t, err, domain.ErrVisitaNoEncontrada, "no se escribió nada")
	})
}
