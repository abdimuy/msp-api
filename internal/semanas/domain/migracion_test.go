package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
)

func TestCrearCalendario_ValidaUID(t *testing.T) {
	t.Parallel()
	for nombre, uid := range map[string]string{
		"vacío": "", "con espacio": "uid con espacio", "no ascii": "uidñ", "muy largo": string(make([]byte, 129)),
	} {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			_, err := domain.CrearCalendario(domain.CrearCalendarioParams{UID: uid, Ahora: t0})
			require.Error(t, err)
		})
	}
	c, err := domain.CrearCalendario(domain.CrearCalendarioParams{UID: "abc123", Ahora: t0})
	require.NoError(t, err)
	assert.Equal(t, 0, c.Version())
	assert.Equal(t, 0, c.UltimaSecuencia())
	assert.Equal(t, domain.UsuarioActivo, c.EstadoUsuario())
	assert.True(t, c.EsNuevo())
	assert.Nil(t, c.SemanaVigente())
	require.NoError(t, domain.Verificar(c))
}

func TestIncorporarMigracion_CreaUnaSemanaExacta(t *testing.T) {
	t.Parallel()
	inicio := t0.Add(-5 * 24 * time.Hour)
	c := nuevoCalendario(t, t0)
	ev, err := c.IncorporarMigracion(domain.MigracionParams{Valor: inicio, Ahora: t0})
	require.NoError(t, err)

	v := c.SemanaVigente()
	require.NotNil(t, v)
	assert.Equal(t, domain.OrigenMigracion, v.Origen())
	assert.Equal(t, domain.PrecisionExacta, v.Precision())
	assert.Equal(t, domain.EstadoAbierta, v.Estado())
	assert.True(t, v.Inicio().Equal(inicio))
	assert.True(t, v.InicioOriginal().Equal(inicio))
	assert.Nil(t, v.Fin())
	assert.Equal(t, domain.ActorSistema, v.CreadaPor())
	assert.Equal(t, ev.ID(), v.EventoCreadorID())
	assert.Equal(t, domain.EventoIDMigracion(uidPrueba, inicio), ev.ID(), "UUIDv5 determinista de uid+valor")
	assert.EqualValues(t, 5, ev.ID().Version(), "es UUIDv5")

	assert.Equal(t, domain.TipoMigrada, ev.Tipo())
	assert.Equal(t, domain.ResultadoAplicado, ev.Resultado())
	assert.Equal(t, domain.CanalSistema, ev.Canal())
	assert.Equal(t, 1, ev.Secuencia())
	assert.Equal(t, 0, ev.VersionAntes())
	assert.Equal(t, 1, ev.VersionDespues())
	assert.Equal(t, 1, c.Version())
	assert.Equal(t, 0, c.VersionBase(), "la base es la que el UPDATE optimista exige")
	assert.Equal(t, 1, c.UltimaSecuencia())
	require.NoError(t, domain.Verificar(c))
	require.NoError(t, domain.VerificarBitacora(c, c.PendingEventos()))
}

func TestIncorporarMigracion_Reproducible(t *testing.T) {
	t.Parallel()
	inicio := t0.Add(-9 * 24 * time.Hour)
	a, b := nuevoCalendario(t, t0), nuevoCalendario(t, t0.Add(time.Hour))
	ea, err := a.IncorporarMigracion(domain.MigracionParams{Valor: inicio, Ahora: t0})
	require.NoError(t, err)
	eb, err := b.IncorporarMigracion(domain.MigracionParams{Valor: inicio, Ahora: t0.Add(time.Hour)})
	require.NoError(t, err)
	assert.Equal(t, ea.ID(), eb.ID(), "mismo uid y valor, mismo evento: correr dos veces no duplica")
	assert.Equal(t, ea.Huella(), eb.Huella())
	assert.True(t, a.SemanaVigente().Inicio().Equal(b.SemanaVigente().Inicio()))
}

func TestIncorporarMigracion_SegundaVezNoHaceNada(t *testing.T) {
	t.Parallel()
	inicio := t0.Add(-3 * 24 * time.Hour)
	c := migrado(t, inicio, t0)
	antesVersion, antesSec := c.Version(), c.UltimaSecuencia()
	nSemanas := len(c.SemanasForRepo())

	ev, err := c.IncorporarMigracion(domain.MigracionParams{Valor: inicio, Ahora: t0.Add(time.Minute)})
	require.NoError(t, err)
	assert.Nil(t, ev, "la misma migración ya incorporada es un no-op")
	assert.Equal(t, antesVersion, c.Version())
	assert.Equal(t, antesSec, c.UltimaSecuencia())
	assert.Len(t, c.SemanasForRepo(), nSemanas)
	assert.Len(t, c.PendingEventos(), 1)
}

func TestIncorporarMigracion_ConOtraSemanaSeRechaza(t *testing.T) {
	t.Parallel()
	c := migrado(t, t0.Add(-10*24*time.Hour), t0)
	_, err := c.IncorporarMigracion(domain.MigracionParams{Valor: t0.Add(-2 * 24 * time.Hour), Ahora: t0})
	require.ErrorIs(t, err, domain.ErrCalendarNotEmpty)
}

func TestIncorporarMigracion_ValoresImposibles(t *testing.T) {
	t.Parallel()
	c := nuevoCalendario(t, t0)
	_, err := c.IncorporarMigracion(domain.MigracionParams{Valor: time.Date(2019, 12, 31, 23, 59, 59, 0, time.UTC), Ahora: t0})
	require.ErrorIs(t, err, domain.ErrExternalValueInvalid, "I19: antes de 2020")
	_, err = c.IncorporarMigracion(domain.MigracionParams{Valor: time.Unix(0, 0), Ahora: t0})
	require.ErrorIs(t, err, domain.ErrExternalValueInvalid, "1970")
	_, err = c.IncorporarMigracion(domain.MigracionParams{Valor: t0.Add(time.Hour), Ahora: t0})
	require.ErrorIs(t, err, domain.ErrStartInFuture)
	_, err = c.IncorporarMigracion(domain.MigracionParams{Valor: t0.Add(100 * time.Second), Ahora: t0})
	require.NoError(t, err, "dentro del tope de 120 s")
	assert.Equal(t, 1, c.Version(), "los rechazos de arriba no tocaron nada")
}

func TestIncorporarMigracion_ExactamenteEnElPisoDe2020(t *testing.T) {
	t.Parallel()
	c := nuevoCalendario(t, t0)
	_, err := c.IncorporarMigracion(domain.MigracionParams{Valor: domain.InicioMinimo, Ahora: t0})
	require.NoError(t, err)
}
