package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
)

// Caso 4.24a / 4.47: una app vieja inicia la semana escribiendo directo a
// Firestore. El valor es posterior a la vigente y cercano a la escritura.
func TestIncorporarInicioExterno_A_Iniciada(t *testing.T) {
	t.Parallel()
	vInicio := t0.Add(-7 * 24 * time.Hour)
	c := migrado(t, vInicio, t0.Add(-7*24*time.Hour))
	nuevo := t0.Add(-2 * time.Minute)

	ev, err := c.IncorporarInicioExterno(externo(nuevo, t0.Add(-1*time.Minute), t0))
	require.NoError(t, err)
	require.NotNil(t, ev)

	assert.Equal(t, domain.TipoIniciada, ev.Tipo())
	assert.Equal(t, domain.ResultadoAplicado, ev.Resultado())
	assert.Equal(t, domain.CanalFirestore, ev.Canal())
	assert.Equal(t, domain.ActorDesconocido, ev.ActorUID())

	vig := c.SemanaVigente()
	require.NotNil(t, vig)
	assert.Equal(t, domain.OrigenExterno, vig.Origen())
	assert.Equal(t, domain.RevisionExternoSinReglas, vig.Revision())
	assert.True(t, vig.Inicio().Equal(nuevo))
	assert.Equal(t, ev.ID(), vig.EventoCreadorID())

	vs := semanasValidas(c)
	require.Len(t, vs, 2)
	assert.Equal(t, domain.EstadoCerrada, vs[0].Estado())
	assert.Equal(t, domain.MotivoFinSiguiente, vs[0].MotivoFin())
	assert.True(t, fin(vs[0]).Equal(nuevo), "FIN de la anterior = INICIO de la nueva")
	require.NoError(t, domain.Verificar(c))
	require.NoError(t, domain.VerificarBitacora(c, c.PendingEventos()))
	assert.Equal(t, 2, c.Version())
}

// 3.7: nunca se rechaza por la política de días: un inicio a un minuto del
// anterior (0 días, lo que el teléfono bloquearía) se incorpora igual.
func TestIncorporarInicioExterno_NuncaRechazaPorPolitica(t *testing.T) {
	t.Parallel()
	vInicio := t0.Add(-3 * time.Minute)
	c := migrado(t, vInicio, t0)
	p := externo(t0.Add(-time.Minute), t0, t0)
	ev, err := c.IncorporarInicioExterno(p)
	require.NoError(t, err)
	require.NotNil(t, ev)
	assert.Equal(t, domain.ResultadoAplicado, ev.Resultado())
	assert.Equal(t, domain.RevisionExternoSinReglas, c.SemanaVigente().Revision(), "sin indicación del llamador no se marca fuera_de_politica")
}

func TestIncorporarInicioExterno_FueraDePoliticaSoloSiLoIndicaElLlamador(t *testing.T) {
	t.Parallel()
	c := migrado(t, t0.Add(-3*time.Hour), t0)
	p := externo(t0.Add(-time.Minute), t0, t0)
	p.FueraDePolitica = true
	ev, err := c.IncorporarInicioExterno(p)
	require.NoError(t, err)
	assert.Equal(t, domain.RevisionFueraDePolitica, c.SemanaVigente().Revision())
	assert.Equal(t, domain.OrigenExterno, c.SemanaVigente().Origen(), "el origen sigue diciendo que fue externo")
	assert.Contains(t, ev.Datos(), `"fuera_de_politica":true`)
}

func TestIncorporarInicioExterno_SinSemanasCreaLaPrimera(t *testing.T) {
	t.Parallel()
	c := nuevoCalendario(t, t0)
	ev, err := c.IncorporarInicioExterno(externo(t0.Add(-30*24*time.Hour), t0, t0))
	require.NoError(t, err)
	assert.Equal(t, domain.TipoIniciada, ev.Tipo())
	assert.Equal(t, domain.OrigenExterno, c.SemanaVigente().Origen())
	require.NoError(t, domain.Verificar(c))
}

// 4.24b: un valor lejos de la hora de escritura, dentro del rango corregible,
// corrige la vigente y mueve el fin de la anterior.
func TestIncorporarInicioExterno_B_Corregida(t *testing.T) {
	t.Parallel()
	prim := t0.Add(-14 * 24 * time.Hour)
	c := migrado(t, prim, t0.Add(-14*24*time.Hour))
	seg := t0.Add(-7 * 24 * time.Hour)
	_, err := c.IncorporarInicioExterno(externo(seg, seg, seg.Add(time.Minute)))
	require.NoError(t, err)

	corregido := seg.Add(-26 * time.Hour)
	ev, err := c.IncorporarInicioExterno(externo(corregido, t0, t0))
	require.NoError(t, err)
	assert.Equal(t, domain.TipoCorregida, ev.Tipo())
	assert.Equal(t, domain.ResultadoAplicado, ev.Resultado())

	vs := semanasValidas(c)
	require.Len(t, vs, 2)
	assert.True(t, vs[1].Inicio().Equal(corregido))
	assert.True(t, vs[1].InicioOriginal().Equal(seg), "I14: el inicio original no cambia")
	assert.True(t, fin(vs[0]).Equal(corregido), "la anterior cambia su FIN")
	require.NotNil(t, ev.VecinaID())
	assert.Equal(t, vs[0].ID(), *ev.VecinaID())
	require.NoError(t, domain.Verificar(c))
	require.NoError(t, domain.VerificarBitacora(c, c.PendingEventos()))
}

func TestIncorporarInicioExterno_B_CorregidaDeLaUnicaSemana(t *testing.T) {
	t.Parallel()
	c := migrado(t, t0.Add(-5*24*time.Hour), t0)
	nuevo := t0.Add(-6 * 24 * time.Hour)
	ev, err := c.IncorporarInicioExterno(externo(nuevo, t0, t0))
	require.NoError(t, err)
	assert.Equal(t, domain.TipoCorregida, ev.Tipo())
	assert.True(t, c.SemanaVigente().Inicio().Equal(nuevo))
	assert.Nil(t, ev.VecinaID())
}

// 4.24c: cruza la semana anterior -> rechazada, deriva, nada cambia (I16).
func TestIncorporarInicioExterno_C_CruzaSemanaAnterior(t *testing.T) {
	t.Parallel()
	prim := t0.Add(-14 * 24 * time.Hour)
	c := migrado(t, prim, prim)
	seg := t0.Add(-7 * 24 * time.Hour)
	_, err := c.IncorporarInicioExterno(externo(seg, seg, seg))
	require.NoError(t, err)
	versionAntes := c.Version()
	seqAntes := c.UltimaSecuencia()
	antes := semanasValidas(c)
	finesAntes := []time.Time{fin(antes[0]), fin(antes[1])}

	ev, err := c.IncorporarInicioExterno(externo(prim.Add(-time.Hour), t0, t0))
	require.NoError(t, err, "un rechazo es un evento, no un error")
	require.NotNil(t, ev)
	assert.Equal(t, domain.TipoExternaRechazada, ev.Tipo())
	assert.Equal(t, domain.ResultadoRechazado, ev.Resultado())
	assert.Equal(t, domain.ErrCorrectionCrossesPreviousWeek.Code, ev.CodigoRechazo())

	assert.Equal(t, versionAntes, c.Version(), "I16: la versión no cambia")
	assert.Equal(t, seqAntes+1, c.UltimaSecuencia(), "I16: sólo sube la secuencia")
	assert.Equal(t, seqAntes+1, ev.Secuencia())
	assert.Equal(t, ev.VersionAntes(), ev.VersionDespues())
	assert.True(t, c.Espejo().Deriva, "ESPEJO_DERIVA=1")
	despues := semanasValidas(c)
	require.Len(t, despues, 2)
	assert.True(t, antes[0].Inicio().Equal(despues[0].Inicio()))
	assert.True(t, antes[1].Inicio().Equal(despues[1].Inicio()))
	assert.True(t, fin(despues[0]).Equal(finesAntes[0]))
	assert.Nil(t, despues[1].Fin())
	assert.Contains(t, ev.Datos(), `"valor_intentado"`)
}

func TestIncorporarInicioExterno_C_IgualAlInicioDeLaAnteriorTambienRechaza(t *testing.T) {
	t.Parallel()
	prim := t0.Add(-14 * 24 * time.Hour)
	c := migrado(t, prim, prim)
	seg := t0.Add(-7 * 24 * time.Hour)
	_, err := c.IncorporarInicioExterno(externo(seg, seg, seg))
	require.NoError(t, err)
	ev, err := c.IncorporarInicioExterno(externo(prim, t0, t0))
	require.NoError(t, err)
	assert.Equal(t, domain.ResultadoRechazado, ev.Resultado(), "I6: estrictamente creciente")
}

func TestIncorporarInicioExterno_C_FuturoYBasura(t *testing.T) {
	t.Parallel()
	casos := map[string]struct {
		valor  time.Time
		codigo string
	}{
		"futuro":     {t0.Add(3 * time.Minute), domain.ErrStartInFuture.Code},
		"1970":       {time.Unix(0, 0), domain.ErrExternalValueInvalid.Code},
		"2019":       {time.Date(2019, 12, 31, 23, 59, 59, 0, time.UTC), domain.ErrExternalValueInvalid.Code},
		"año 3000":   {time.Date(3000, 1, 1, 0, 0, 0, 0, time.UTC), domain.ErrStartInFuture.Code},
		"cero de Go": {time.Time{}, domain.ErrExternalValueInvalid.Code},
	}
	for nombre, tc := range casos {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			c := migrado(t, t0.Add(-7*24*time.Hour), t0)
			v := c.Version()
			ev, err := c.IncorporarInicioExterno(externo(tc.valor, t0, t0))
			require.NoError(t, err)
			assert.Equal(t, domain.TipoExternaRechazada, ev.Tipo())
			assert.Equal(t, tc.codigo, ev.CodigoRechazo())
			assert.Equal(t, v, c.Version())
			assert.True(t, c.Espejo().Deriva)
			require.NoError(t, domain.Verificar(c))
		})
	}
}

func TestIncorporarInicioExterno_C_UsuarioEnBaja(t *testing.T) {
	t.Parallel()
	c := domain.HydrateCalendario(domain.HydrateCalendarioParams{
		UID: uidPrueba, EstadoUsuario: domain.UsuarioBaja, CreatedAt: t0, UpdatedAt: t0,
	})
	ev, err := c.IncorporarInicioExterno(externo(t0.Add(-time.Minute), t0, t0))
	require.NoError(t, err)
	assert.Equal(t, domain.ResultadoRechazado, ev.Resultado())
	assert.Equal(t, domain.ErrUserOnLeave.Code, ev.CodigoRechazo())
	assert.Empty(t, semanasValidas(c), "I18: nadie abre una semana a un usuario en baja")
}

// Frontera: el tope de futuro es inclusivo en 120 s y la ventana de ±10 min
// también.
func TestIncorporarInicioExterno_Fronteras(t *testing.T) {
	t.Parallel()
	c := migrado(t, t0.Add(-7*24*time.Hour), t0)
	ev, err := c.IncorporarInicioExterno(externo(t0.Add(120*time.Second), t0.Add(120*time.Second), t0))
	require.NoError(t, err)
	assert.Equal(t, domain.ResultadoAplicado, ev.Resultado(), "justo en el tope de futuro")

	d := migrado(t, t0.Add(-7*24*time.Hour), t0)
	ev, err = d.IncorporarInicioExterno(externo(t0.Add(-time.Hour), t0.Add(-time.Hour+domain.VentanaInicioExterno), t0))
	require.NoError(t, err)
	assert.Equal(t, domain.TipoIniciada, ev.Tipo(), "a 10 min exactos de la escritura todavía es un inicio")

	e := migrado(t, t0.Add(-7*24*time.Hour), t0)
	ev, err = e.IncorporarInicioExterno(externo(t0.Add(-time.Hour), t0.Add(-time.Hour+domain.VentanaInicioExterno+time.Second), t0))
	require.NoError(t, err)
	assert.Equal(t, domain.TipoCorregida, ev.Tipo(), "a 10 min y 1 s ya es una corrección")
}

// 4.26/4.27: mismo valor que la vigente, o evento repetido: sin evento.
func TestIncorporarInicioExterno_SinCambioEIdempotente(t *testing.T) {
	t.Parallel()
	inicio := t0.Add(-7 * 24 * time.Hour)
	c := migrado(t, inicio, t0)
	ev, err := c.IncorporarInicioExterno(externo(inicio, t0, t0))
	require.NoError(t, err)
	assert.Nil(t, ev, "4.26: el valor es el de la vigente")
	assert.Equal(t, 1, c.Version())

	p := externo(t0.Add(-time.Minute), t0, t0)
	first, err := c.IncorporarInicioExterno(p)
	require.NoError(t, err)
	require.NotNil(t, first)
	v := c.Version()
	again, err := c.IncorporarInicioExterno(p)
	require.NoError(t, err)
	assert.Nil(t, again, "el mismo evento no crea una segunda semana")
	assert.Equal(t, v, c.Version())
	assert.Len(t, semanasValidas(c), 2)
}

func TestIncorporarInicioExterno_RequiereIDDeEvento(t *testing.T) {
	t.Parallel()
	c := migrado(t, t0.Add(-7*24*time.Hour), t0)
	p := externo(t0, t0, t0)
	p.EventoID = uuid.Nil
	_, err := c.IncorporarInicioExterno(p)
	require.ErrorIs(t, err, domain.ErrEventIDRequired)
}

func TestIncorporarInicioExterno_PosiblePerdidaQuedaEnDatos(t *testing.T) {
	t.Parallel()
	c := migrado(t, t0.Add(-7*24*time.Hour), t0)
	p := externo(t0.Add(-time.Minute), t0, t0)
	p.PosiblePerdida = true
	ev, err := c.IncorporarInicioExterno(p)
	require.NoError(t, err)
	assert.Contains(t, ev.Datos(), `"posible_perdida":true`)
}

func TestRegistrarRechazo_SoloSubeLaSecuencia(t *testing.T) {
	t.Parallel()
	c := migrado(t, t0.Add(-7*24*time.Hour), t0)
	v, s := c.Version(), c.UltimaSecuencia()
	ev, err := c.RegistrarRechazo(domain.RechazoParams{
		EventoID: uuid.New(), Codigo: "week_started_too_recently", Canal: domain.CanalTelefono,
		ActorUID: "uid-x", Huella: domain.HuellaDe("a"), Ahora: t0,
	})
	require.NoError(t, err)
	assert.Equal(t, domain.TipoRechazada, ev.Tipo())
	assert.Equal(t, v, c.Version())
	assert.Equal(t, s+1, c.UltimaSecuencia())
	assert.False(t, c.Espejo().Deriva, "un rechazo ordinario no marca deriva")
	require.NoError(t, domain.VerificarBitacora(c, c.PendingEventos()))

	_, err = c.RegistrarRechazo(domain.RechazoParams{EventoID: uuid.New(), Canal: "x", ActorUID: "u", Huella: domain.HuellaDe("a"), Ahora: t0, Codigo: "c"})
	require.ErrorIs(t, err, domain.ErrEventInvalid)
	_, err = c.RegistrarRechazo(domain.RechazoParams{Codigo: "c", Canal: domain.CanalSistema, ActorUID: "u", Huella: domain.HuellaDe("a"), Ahora: t0})
	require.ErrorIs(t, err, domain.ErrEventIDRequired)
}

// TestVentanaInicioExterno_Literal fija el valor de la ventana del caso 4.24a
// (diseño: ±10 min) para que no pueda cambiar sin que una prueba se ponga roja.
func TestVentanaInicioExterno_Literal(t *testing.T) {
	t.Parallel()
	if domain.VentanaInicioExterno != 10*time.Minute {
		t.Fatalf("la ventana debe ser de 10 minutos, es %v", domain.VentanaInicioExterno)
	}
}
