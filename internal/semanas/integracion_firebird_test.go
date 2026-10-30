//nolint:paralleltest // serial: cada prueba comparte una transacción que se revierte.
package semanas_test

import (
	"context"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/semanas/app"
	"github.com/abdimuy/msp-api/internal/semanas/domain"
	"github.com/abdimuy/msp-api/internal/semanas/infra/semanasfb"
	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

// Integración del migrador y el vigilante con el repositorio REAL de Firebird,
// dentro de fbtestutil.WithTestTransaction (todo se revierte). Salta si no hay
// FB_DATABASE (CLAUDE.md §7).

func requireFB(t *testing.T) {
	t.Helper()
	if os.Getenv("FB_DATABASE") == "" {
		t.Skip("FB_DATABASE not set; skipping Firebird integration tests")
	}
}

// Segundos enteros: el driver trunca TIMESTAMP a 100 µs y aquí se compara exacto.
var base = time.Date(2026, 10, 12, 14, 0, 0, 0, time.UTC)

type reloj struct{ t time.Time }

func (r reloj) Now() time.Time { return r.t }

type fsFalso struct {
	mu    sync.Mutex
	lista []outbound.UsuarioFirestore
}

func (f *fsFalso) Listar(context.Context) ([]outbound.UsuarioFirestore, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]outbound.UsuarioFirestore(nil), f.lista...), nil
}

func (f *fsFalso) Escuchar(ctx context.Context, _ func(outbound.CambioUsuario)) error {
	<-ctx.Done()
	return ctx.Err()
}

func usr(uid string, f, escrito time.Time) outbound.UsuarioFirestore {
	return outbound.UsuarioFirestore{UID: uid, Fecha: &f, ActualizadoEn: escrito}
}

func uidUnico() string { return "test-b-" + uuid.NewString() }

func TestIntegracion_Migrar_IdempotenteConRepoReal(t *testing.T) {
	requireFB(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := semanasfb.NewCalendarioRepo(pool)
		conFecha, sinFecha := uidUnico(), uidUnico()
		inicio := base.Add(-5 * 24 * time.Hour).Add(123_456_789 * time.Nanosecond) // nanos de Firestore
		escrito := base.Add(-4 * 24 * time.Hour)
		fs := &fsFalso{lista: []outbound.UsuarioFirestore{
			usr(conFecha, inicio, escrito), {UID: sinFecha, ActualizadoEn: escrito},
		}}
		m, err := app.NewMigrador(outbound.ProyectoFirestoreDev, fs, repo, reloj{base}, nil)
		require.NoError(t, err)

		seco, err := m.Migrar(ctx, true)
		require.NoError(t, err)
		assert.Equal(t, 1, seco.Creados)
		_, err = repo.Obtener(ctx, conFecha)
		require.ErrorIs(t, err, domain.ErrCalendarNotFound, "dry-run no escribió nada")

		r1, err := m.Migrar(ctx, false)
		require.NoError(t, err)
		assert.Equal(t, 1, r1.Creados)
		assert.Equal(t, 1, r1.CalendariosSinSemana)
		cal, err := repo.Obtener(ctx, conFecha)
		require.NoError(t, err)
		v := cal.SemanaVigente()
		require.NotNil(t, v)
		assert.Equal(t, domain.OrigenMigracion, v.Origen())
		assert.Equal(t, domain.PrecisionExacta, v.Precision())
		assert.True(t, v.Inicio().Equal(inicio.Truncate(100*time.Microsecond)))
		require.NoError(t, domain.Verificar(cal))
		vacio, err := repo.Obtener(ctx, sinFecha)
		require.NoError(t, err)
		assert.Nil(t, vacio.SemanaVigente())
		require.NoError(t, domain.Verificar(vacio))

		r2, err := m.Migrar(ctx, false)
		require.NoError(t, err)
		assert.Zero(t, r2.Creados+r2.CalendariosSinSemana+r2.Errores)
		assert.Equal(t, 2, r2.YaExistian)
		evs, err := repo.Eventos(ctx, conFecha)
		require.NoError(t, err)
		require.Len(t, evs, 1, "dos corridas, un solo evento")
		assert.Equal(t, domain.EventoIDMigracion(conFecha, inicio.Truncate(100*time.Microsecond)), evs[0].ID())
		assert.Contains(t, evs[0].Datos(), escrito.Format(time.RFC3339Nano))
		require.NoError(t, domain.VerificarBitacora(cal, evs))
	})
}

func TestIntegracion_Vigilante_IncorporaYEsIdempotenteConRepoReal(t *testing.T) {
	requireFB(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := semanasfb.NewCalendarioRepo(pool)
		a, c, n := uidUnico(), uidUnico(), uidUnico()
		migrados := base.Add(-7 * 24 * time.Hour)
		fs := &fsFalso{lista: []outbound.UsuarioFirestore{usr(a, migrados, migrados), usr(c, migrados, migrados)}}
		m, err := app.NewMigrador(outbound.ProyectoFirestoreDev, fs, repo, reloj{base}, nil)
		require.NoError(t, err)
		_, err = m.Migrar(ctx, false)
		require.NoError(t, err)

		v, err := app.NewVigilante(outbound.ProyectoFirestoreDev, fs, repo, reloj{base}, nil, app.ConfigVigilante{})
		require.NoError(t, err)
		// a: inicio nuevo con nanosegundos (4.24a). c: valor imposible (4.24c).
		// n: usuario sin calendario que recibe un valor (nace con migración).
		nuevo := base.Add(-2 * time.Minute).Add(777_777_777 * time.Nanosecond)
		fs.mu.Lock()
		fs.lista = []outbound.UsuarioFirestore{
			usr(a, nuevo, base.Add(-time.Minute)),
			usr(c, base.Add(30*24*time.Hour), base),
			usr(n, base.Add(-3*24*time.Hour), base),
		}
		fs.mu.Unlock()

		r1, err := v.Barrer(ctx)
		require.NoError(t, err)
		assert.Equal(t, 2, r1.Incorporados)
		assert.Equal(t, 1, r1.Rechazados)

		// Proceso nuevo (sin memoria): dos barridos más no deben crear NADA,
		// ni siquiera con los nanosegundos truncados por la base.
		v2, err := app.NewVigilante(outbound.ProyectoFirestoreDev, fs, repo, reloj{base}, nil, app.ConfigVigilante{})
		require.NoError(t, err)
		for range 2 {
			r, err := v2.Barrer(ctx)
			require.NoError(t, err)
			assert.Zero(t, r.Incorporados+r.Rechazados+r.Errores)
		}

		evA, err := repo.Eventos(ctx, a)
		require.NoError(t, err)
		require.Len(t, evA, 2)
		assert.Equal(t, domain.TipoIniciada, evA[1].Tipo())
		calA, err := repo.Obtener(ctx, a)
		require.NoError(t, err)
		assert.Equal(t, domain.OrigenExterno, calA.SemanaVigente().Origen())
		assert.Equal(t, domain.RevisionExternoSinReglas, calA.SemanaVigente().Revision())
		require.NoError(t, domain.Verificar(calA))
		require.NoError(t, domain.VerificarBitacora(calA, evA))

		evC, err := repo.Eventos(ctx, c)
		require.NoError(t, err)
		require.Len(t, evC, 2)
		assert.Equal(t, domain.TipoExternaRechazada, evC[1].Tipo())
		calC, err := repo.Obtener(ctx, c)
		require.NoError(t, err)
		assert.True(t, calC.Espejo().Deriva, "ESPEJO_DERIVA=1 persistido")
		assert.True(t, calC.SemanaVigente().Inicio().Equal(migrados), "la semana no cambia")

		evN, err := repo.Eventos(ctx, n)
		require.NoError(t, err)
		require.Len(t, evN, 1)
		assert.Equal(t, domain.TipoMigrada, evN[0].Tipo())
	})
}
