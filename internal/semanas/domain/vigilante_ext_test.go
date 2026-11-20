package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
)

// PUNTO ABIERTO (4.24b literal contra 4.48): un valor anterior al inicio de la
// vigente se incorpora como "corregida" por defecto; con la lectura estricta se
// rechaza como externa. Las dos pruebas documentan las dos políticas.
func TestExterno_AnteriorAVigente_PorDefectoEsCorregida(t *testing.T) {
	t.Parallel()
	c := migrado(t, t0.Add(-2*24*time.Hour), t0)
	tardio := t0.Add(-3 * 24 * time.Hour)
	ev, err := c.IncorporarInicioExterno(externo(tardio, t0, t0))
	require.NoError(t, err)
	assert.Equal(t, domain.TipoCorregida, ev.Tipo())
	assert.True(t, c.SemanaVigente().Inicio().Equal(tardio))
}

func TestExterno_AnteriorAVigente_Estricta_Rechaza(t *testing.T) {
	t.Parallel()
	vInicio := t0.Add(-2 * 24 * time.Hour)
	c := migrado(t, vInicio, t0)
	p := externo(t0.Add(-3*24*time.Hour), t0, t0)
	p.RechazarAnteriorAVigente = true
	ev, err := c.IncorporarInicioExterno(p)
	require.NoError(t, err)
	assert.Equal(t, domain.TipoExternaRechazada, ev.Tipo())
	assert.Equal(t, domain.ErrLateWriteBeforeCurrentWeek.Code, ev.CodigoRechazo())
	assert.True(t, c.Espejo().Deriva)
	assert.True(t, c.SemanaVigente().Inicio().Equal(vInicio), "la semana no cambia")
}

func TestExterno_Estricta_NoAfectaAPosterioresNiIguales(t *testing.T) {
	t.Parallel()
	vInicio := t0.Add(-7 * 24 * time.Hour)
	c := migrado(t, vInicio, t0)
	p := externo(t0.Add(-time.Minute), t0, t0)
	p.RechazarAnteriorAVigente = true
	ev, err := c.IncorporarInicioExterno(p)
	require.NoError(t, err)
	assert.Equal(t, domain.TipoIniciada, ev.Tipo())
	pIgual := externo(t0.Add(-time.Minute), t0, t0)
	pIgual.RechazarAnteriorAVigente = true
	ev, err = c.IncorporarInicioExterno(pIgual)
	require.NoError(t, err)
	assert.Nil(t, ev, "mismo valor que la vigente: sin evento")
}

func TestEventoIDExterno_DeterministaYSensibleATodo(t *testing.T) {
	t.Parallel()
	a := domain.EventoIDExterno("u1", t0, t0.Add(time.Second))
	assert.Equal(t, a, domain.EventoIDExterno("u1", t0, t0.Add(time.Second)))
	assert.NotEqual(t, a, domain.EventoIDExterno("u2", t0, t0.Add(time.Second)))
	assert.NotEqual(t, a, domain.EventoIDExterno("u1", t0.Add(time.Second), t0.Add(time.Second)))
	assert.NotEqual(t, a, domain.EventoIDExterno("u1", t0, t0.Add(2*time.Second)))
}

func TestMigracion_GuardaElUpdateTimeDeFirestore(t *testing.T) {
	t.Parallel()
	c := nuevoCalendario(t, t0)
	escrito := t0.Add(-time.Hour)
	ev, err := c.IncorporarMigracion(domain.MigracionParams{Valor: t0.Add(-24 * time.Hour), EscritoEn: escrito, Ahora: t0})
	require.NoError(t, err)
	assert.Contains(t, ev.Datos(), `"firestore_update_time":"`+escrito.Format(time.RFC3339Nano)+`"`)
	assert.Equal(t, domain.PrecisionExacta, c.SemanaVigente().Precision(), "la migración cuenta para dinero")
	require.NoError(t, domain.VerificarBitacora(c, c.PendingEventos()))
}

func TestExterno_GuardaElUpdateTimeEnAplicadoYRechazado(t *testing.T) {
	t.Parallel()
	escrito := t0.Add(-time.Minute)
	c := migrado(t, t0.Add(-7*24*time.Hour), t0)
	ev, err := c.IncorporarInicioExterno(externo(t0.Add(-2*time.Minute), escrito, t0))
	require.NoError(t, err)
	assert.Contains(t, ev.Datos(), `"firestore_update_time":"`+escrito.Format(time.RFC3339Nano)+`"`)
	rech, err := c.IncorporarInicioExterno(externo(t0.Add(time.Hour), escrito, t0))
	require.NoError(t, err)
	assert.Equal(t, domain.TipoExternaRechazada, rech.Tipo())
	assert.Contains(t, rech.Datos(), `"firestore_update_time"`)
}
