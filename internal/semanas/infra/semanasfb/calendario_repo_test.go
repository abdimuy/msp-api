//nolint:paralleltest // serial: cada prueba comparte una transacción que se revierte.
package semanasfb_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/semanas/domain"
	"github.com/abdimuy/msp-api/internal/semanas/infra/semanasfb"
)

func TestCalendarioRepo_ObtenerInexistente(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		_, err := semanasfb.NewCalendarioRepo(pool).Obtener(ctx, uidUnico())
		require.ErrorIs(t, err, domain.ErrCalendarNotFound)
	})
}

func TestCalendarioRepo_GuardarMigracionYLeer(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := semanasfb.NewCalendarioRepo(pool)
		uid := uidUnico()
		inicio := t0.Add(-5 * 24 * time.Hour)
		c := calendarioMigrado(t, uid, inicio, t0)
		evMig := c.PendingEventos()[0]
		require.NoError(t, repo.Guardar(ctx, c))

		got, err := repo.Obtener(ctx, uid)
		require.NoError(t, err)
		assert.Equal(t, 1, got.Version())
		assert.Equal(t, 1, got.VersionBase())
		assert.Equal(t, 1, got.UltimaSecuencia())
		assert.Equal(t, domain.UsuarioActivo, got.EstadoUsuario())
		assert.False(t, got.EsNuevo())
		v := got.SemanaVigente()
		require.NotNil(t, v)
		assert.Equal(t, c.SemanaVigente().ID(), v.ID())
		assert.Equal(t, v.ID(), *got.SemanaVigenteID())
		assert.True(t, v.Inicio().Equal(inicio), "ida y vuelta UTC -> hora de pared -> UTC: %v vs %v", v.Inicio(), inicio)
		assert.Equal(t, time.UTC, v.Inicio().Location())
		assert.True(t, v.InicioOriginal().Equal(inicio))
		assert.Nil(t, v.Fin())
		assert.Equal(t, domain.OrigenMigracion, v.Origen())
		assert.Equal(t, domain.PrecisionExacta, v.Precision())
		assert.Equal(t, evMig.ID(), v.EventoCreadorID())
		assert.Equal(t, domain.ActorSistema, v.CreadaPor())
		assert.True(t, got.CreatedAt().Equal(t0))
		require.NoError(t, domain.Verificar(got))

		evs, err := repo.Eventos(ctx, uid)
		require.NoError(t, err)
		require.Len(t, evs, 1)
		assert.Equal(t, evMig.ID(), evs[0].ID())
		assert.Equal(t, domain.TipoMigrada, evs[0].Tipo())
		assert.Equal(t, domain.CanalSistema, evs[0].Canal())
		assert.Equal(t, evMig.Huella(), evs[0].Huella())
		assert.Equal(t, evMig.Datos(), evs[0].Datos(), "el JSON del BLOB vuelve idéntico")
		require.NoError(t, domain.VerificarBitacora(got, evs))
	})
}

// I11 contra la base: lo que la bitácora reproduce es lo que las tablas guardan.
func TestCalendarioRepo_BitacoraReproduceElEstadoGuardado(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := semanasfb.NewCalendarioRepo(pool)
		uid := uidUnico()
		c := calendarioMigrado(t, uid, t0.Add(-14*24*time.Hour), t0.Add(-14*24*time.Hour))
		require.NoError(t, repo.Guardar(ctx, c))

		for _, p := range []struct{ valor, escrito, ahora time.Time }{
			{t0.Add(-7 * 24 * time.Hour), t0.Add(-7 * 24 * time.Hour), t0.Add(-7 * 24 * time.Hour)}, // inicia
			{t0.Add(-8 * 24 * time.Hour), t0, t0},                                                   // corrige
			{t0.Add(-30 * 24 * time.Hour), t0, t0},                                                  // rechaza (cruza)
		} {
			c, err := repo.Obtener(ctx, uid)
			require.NoError(t, err)
			ev, err := c.IncorporarInicioExterno(externoParams(p.valor, p.escrito, p.ahora))
			require.NoError(t, err)
			require.NotNil(t, ev)
			require.NoError(t, repo.Guardar(ctx, c))
		}

		got, err := repo.Obtener(ctx, uid)
		require.NoError(t, err)
		evs, err := repo.Eventos(ctx, uid)
		require.NoError(t, err)
		require.Len(t, evs, 4)
		assert.Equal(t, 3, got.Version(), "migrada + iniciada + corregida; el rechazo no sube la versión")
		assert.Equal(t, 4, got.UltimaSecuencia())
		assert.True(t, got.Espejo().Deriva, "ESPEJO_DERIVA viaja a la base")
		require.NoError(t, domain.VerificarBitacora(got, evs))

		rep, err := domain.ReproducirBitacora(uid, evs)
		require.NoError(t, err)
		assert.True(t, domain.MismoEstado(got, rep), "I11")

		var vigentes int
		for s := range got.Semanas() {
			if s.Estado() == domain.EstadoAbierta {
				vigentes++
				assert.Equal(t, domain.OrigenExterno, s.Origen())
				assert.Equal(t, domain.RevisionExternoSinReglas, s.Revision())
			}
		}
		assert.Equal(t, 1, vigentes)
	})
}

func TestCalendarioRepo_ConflictoDeVersion(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := semanasfb.NewCalendarioRepo(pool)
		uid := uidUnico()
		require.NoError(t, repo.Guardar(ctx, calendarioMigrado(t, uid, t0.Add(-14*24*time.Hour), t0.Add(-14*24*time.Hour))))

		a, err := repo.Obtener(ctx, uid)
		require.NoError(t, err)
		b, err := repo.Obtener(ctx, uid)
		require.NoError(t, err)
		_, err = a.IncorporarInicioExterno(externoParams(t0.Add(-time.Minute), t0, t0))
		require.NoError(t, err)
		_, err = b.IncorporarInicioExterno(externoParams(t0.Add(-2*time.Minute), t0, t0))
		require.NoError(t, err)

		require.NoError(t, repo.Guardar(ctx, a))
		err = repo.Guardar(ctx, b)
		require.ErrorIs(t, err, domain.ErrCalendarVersionConflict, "I13: quien llega con la versión vieja pierde")

		got, err := repo.Obtener(ctx, uid)
		require.NoError(t, err)
		assert.Equal(t, 2, got.Version())
		assert.Equal(t, 2, got.UltimaSecuencia())
		evs, err := repo.Eventos(ctx, uid)
		require.NoError(t, err)
		assert.Len(t, evs, 2, "el perdedor no dejó ni semana ni evento")
		n := 0
		for range got.Semanas() {
			n++
		}
		assert.Equal(t, 2, n)
		require.NoError(t, domain.VerificarBitacora(got, evs))
	})
}

// I16 contra la base: un rechazo no cambia VERSION pero sí ULTIMA_SECUENCIA, y
// el evento queda.
func TestCalendarioRepo_RechazoSoloSubeSecuencia(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := semanasfb.NewCalendarioRepo(pool)
		uid := uidUnico()
		require.NoError(t, repo.Guardar(ctx, calendarioMigrado(t, uid, t0.Add(-14*24*time.Hour), t0)))
		c, err := repo.Obtener(ctx, uid)
		require.NoError(t, err)
		confirmado := uuid.New()
		_, err = c.RegistrarRechazo(domain.RechazoParams{
			EventoID: confirmado, Codigo: "week_started_too_recently", Canal: domain.CanalTelefono, ActorUID: "uid-cobrador",
			ActorRol: "cobrador", DispositivoID: "dev-1", AppVersion: "2.20.0", Huella: domain.HuellaDe("x"), Ahora: t0,
			Motivo: "Señor Muñoz — café ☕ y ñandú",
		})
		require.NoError(t, err)
		require.NoError(t, repo.Guardar(ctx, c))

		got, err := repo.Obtener(ctx, uid)
		require.NoError(t, err)
		assert.Equal(t, 1, got.Version())
		assert.Equal(t, 2, got.UltimaSecuencia())

		ev, err := repo.BuscarEvento(ctx, confirmado)
		require.NoError(t, err)
		assert.Equal(t, domain.ResultadoRechazado, ev.Resultado())
		assert.Equal(t, "week_started_too_recently", ev.CodigoRechazo())
		assert.Equal(t, "cobrador", ev.ActorRol())
		assert.Equal(t, "dev-1", ev.DispositivoID())
		assert.Equal(t, "2.20.0", ev.AppVersion())
		assert.Equal(t, "Señor Muñoz — café ☕ y ñandú", ev.Motivo(), "UTF-8 sin conversión (ENCODING_HANDLING)")
		assert.Equal(t, 1, ev.VersionAntes())
		assert.Equal(t, 1, ev.VersionDespues())
	})
}

func TestCalendarioRepo_BuscarEvento(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := semanasfb.NewCalendarioRepo(pool)
		uid := uidUnico()
		c := calendarioMigrado(t, uid, t0.Add(-3*24*time.Hour), t0)
		id := c.PendingEventos()[0].ID()
		require.NoError(t, repo.Guardar(ctx, c))

		ev, err := repo.BuscarEvento(ctx, id)
		require.NoError(t, err)
		assert.Equal(t, uid, ev.UID())
		assert.Equal(t, 1, ev.Secuencia())

		_, err = repo.BuscarEvento(ctx, uuid.New())
		require.ErrorIs(t, err, domain.ErrEventNotFound)
	})
}

// Un fallo de la base no se confunde con "no existe": con el contexto
// cancelado el error NO es ErrEventNotFound.
func TestCalendarioRepo_BuscarEvento_ErrorDeBaseNoEsNoEncontrado(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := semanasfb.NewCalendarioRepo(pool).BuscarEvento(ctx, uuid.New())
	require.Error(t, err)
	assert.NotErrorIs(t, err, domain.ErrEventNotFound)
}

// Horas de pared de CDMX: el cambio de horario de abril de 2021 y un instante
// de invierno round-trip exactos. (Las horas ambiguas del fin del horario de
// verano no se distinguen en una columna sin zona: límite documentado de
// DATETIME_HANDLING.)
func TestCalendarioRepo_FechasRoundTrip(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := semanasfb.NewCalendarioRepo(pool)
		for _, inicio := range []time.Time{
			time.Date(2021, 4, 4, 8, 30, 0, 0, time.UTC),    // día del cambio a horario de verano
			time.Date(2021, 4, 4, 9, 30, 0, 0, time.UTC),    // una hora después
			time.Date(2022, 10, 30, 12, 0, 0, 0, time.UTC),  // último cambio, antes de la abolición
			time.Date(2026, 1, 15, 23, 59, 59, 0, time.UTC), // invierno, casi medianoche UTC
			time.Date(2026, 7, 1, 5, 59, 59, 0, time.UTC),   // CDMX aún es 30 de junio
		} {
			uid := uidUnico()
			c, err := domain.CrearCalendario(domain.CrearCalendarioParams{UID: uid, Ahora: inicio.Add(time.Hour)})
			require.NoError(t, err)
			_, err = c.IncorporarMigracion(domain.MigracionParams{Valor: inicio, Ahora: inicio.Add(time.Hour)})
			require.NoError(t, err)
			require.NoError(t, repo.Guardar(ctx, c))
			got, err := repo.Obtener(ctx, uid)
			require.NoError(t, err)
			assert.True(t, got.SemanaVigente().Inicio().Equal(inicio), "%v -> %v", inicio, got.SemanaVigente().Inicio())
		}
	})
}

// Guardar devuelve el error de la base sin disfrazarlo: un evento con el ID de
// otro ya guardado choca con la PK (idempotencia: el servicio debe buscarlo
// antes).
func TestCalendarioRepo_EventoDuplicadoChocaConLaPK(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := semanasfb.NewCalendarioRepo(pool)
		uid := uidUnico()
		inicio := t0.Add(-3 * 24 * time.Hour)
		require.NoError(t, repo.Guardar(ctx, calendarioMigrado(t, uid, inicio, t0)))

		otro := uidUnico()
		// Mismo valor de migración con otro uid da otro UUIDv5; se fuerza el choque
		// reutilizando el EventoID del primero.
		c2, err := domain.CrearCalendario(domain.CrearCalendarioParams{UID: otro, Ahora: t0})
		require.NoError(t, err)
		_, err = c2.IncorporarMigracion(domain.MigracionParams{
			EventoID: domain.EventoIDMigracion(uid, inicio), Valor: inicio, Ahora: t0,
		})
		require.NoError(t, err)
		err = repo.Guardar(ctx, c2)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "firebird_unique_violation")
	})
}
