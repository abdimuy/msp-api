package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

// Jornada v2.2 (contrato §8, spec §3.4–3.5): hoy, eje, eco del horario,
// por_hora en el eje y condonaciones con importe. v2.1 igual que hoy.
func TestJornada_V22_HoyEjeHorarioYCondonaciones(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	svc := nuevoServicio(t, m.usuarios, m.actividades, m.cuentas, m.ahora)
	v, err := svc.Jornada(context.Background(), "uid-juan", desempenoapp.JornadaInput{Contrato: "2.2", DesdeHora: "08:00", HastaHora: "18:00"})
	require.NoError(t, err)
	assert.Equal(t, desempenoapp.Contrato22, v.Contrato)
	assert.Equal(t, "2026-10-14", v.Hoy.String())
	require.NotNil(t, v.Horario)
	assert.Equal(t, "08:00", v.Horario.Desde.String())
	assert.Equal(t, "18:00", v.Horario.Hasta.String())
	assert.Equal(t, domain.Eje{DesdeHora: 7, HastaHora: 20}, v.Eje)
	require.Len(t, v.Jornada.Linea.PorHora, 13)
	assert.Equal(t, 7, v.Jornada.Linea.PorHora[0].Hora)
	assert.Equal(t, 1, v.Jornada.Resumen.Condonaciones.N)
	assert.Equal(t, "50.00", v.Jornada.Resumen.Condonaciones.Importe.StringFixed(2))

	v21, err := svc.Jornada(context.Background(), "uid-juan", desempenoapp.JornadaInput{DesdeHora: "08:00", HastaHora: "18:00"})
	require.NoError(t, err)
	assert.Equal(t, desempenoapp.Contrato21, v21.Contrato)
	assert.Equal(t, v21.Jornada.Resumen.Pagos, v.Jornada.Resumen.Pagos, "el horario nunca recorta dinero")
	assert.Len(t, v21.Jornada.Linea.PorHora, 13, "v2.1: 7..19")

	sin, err := svc.Jornada(context.Background(), "uid-juan", desempenoapp.JornadaInput{Contrato: "2.2"})
	require.NoError(t, err)
	assert.Nil(t, sin.Horario, "sin horario en la consulta, horario null")

	_, err = svc.Jornada(context.Background(), "uid-juan", desempenoapp.JornadaInput{Contrato: "3"})
	require.ErrorIs(t, err, domain.ErrParametroInvalido)
}

// Eje de la jornada: una actividad a las 05:10 y otra a las 21:30 lo abren a
// [5, 22) y por_hora trae esas 17 horas (D21).
func TestJornada_V22_EjeSeAbreConLaActividad(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	m.actividades.porZona[zonaRuta21] = append(m.actividades.porZona[zonaRuta21],
		pagoDe("pago:temprano", m.juan, local(t, 14, "05:10"), 1, 10, "10.00", domain.FormaCobroEfectivo))
	svc := nuevoServicio(t, m.usuarios, m.actividades, m.cuentas, local(t, 14, "21:40"))
	m.actividades.porZona[zonaRuta21] = append(m.actividades.porZona[zonaRuta21],
		pagoDe("pago:tarde", m.juan, local(t, 14, "21:30"), 2, 11, "10.00", domain.FormaCobroEfectivo))
	v, err := svc.Jornada(context.Background(), "uid-juan", desempenoapp.JornadaInput{Contrato: "2.2"})
	require.NoError(t, err)
	assert.Equal(t, domain.Eje{DesdeHora: 5, HastaHora: 22}, v.Eje)
	require.Len(t, v.Jornada.Linea.PorHora, 17)
	assert.Equal(t, 5, v.Jornada.Linea.PorHora[0].Hora)
	assert.Equal(t, 21, v.Jornada.Linea.PorHora[16].Hora)
}

func TestCuentas_V22_ColumnaYConteos_E_INF_018(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	svc := nuevoServicio(t, m.usuarios, m.actividades, m.cuentas, m.ahora)
	v, err := svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{Contrato: "2.2"})
	require.NoError(t, err)
	assert.Equal(t, desempenoapp.Contrato22, v.Contrato)
	assert.Equal(t, desempenoapp.ConteosColumnas{PorVisitar: 2, NoPaga: 0, Pagados: 6, SinNada: 1, Total: 8}, v.Columnas)
	assert.Equal(t, v.Columnas.Total, v.Columnas.PorVisitar+v.Columnas.NoPaga+v.Columnas.Pagados, "las columnas son totales")
	for _, c := range v.Cuentas {
		assert.Equal(t, domain.ColumnaDe(c.Resultado, domain.DiaDe(m.ahora, cdmx(t))), c.Columna)
	}
	f, err := svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{Contrato: "2.2", Columna: "pagados"})
	require.NoError(t, err)
	assert.Len(t, f.Cuentas, 6)
	assert.Equal(t, v.Columnas, f.Columnas, "los conteos son del universo, antes de filtrar")
	pv, err := svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{Contrato: "2.2", Columna: "por_visitar"})
	require.NoError(t, err)
	assert.Len(t, pv.Cuentas, 2)
	_, err = svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{Contrato: "2.2", Segmento: "volver"})
	require.ErrorIs(t, err, domain.ErrParametroInvalido, "segmento no existe en 2.2")
	_, err = svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{Contrato: "2.2", Columna: "volver"})
	require.ErrorIs(t, err, domain.ErrParametroInvalido)
	sn, err := svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{Contrato: "2.2", Columna: "sin_nada"})
	require.NoError(t, err)
	assert.Len(t, sn.Cuentas, 1)

	// v2.1: columna se ignora, segmento sigue filtrando.
	v21, err := svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{Columna: "volver"})
	require.NoError(t, err)
	assert.Len(t, v21.Cuentas, 8, "v2.1 ignora columna")
}

// DA-2: cuentas de semana vencida → 409 en 2.2; v2.1 sin cambio (E-INF-020).
func TestCuentas_V22_SemanaVencidaEs409_E_INF_020(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	viejo := m.ahora.AddDate(0, 0, -20)
	for i := range m.usuarios.usuarios {
		if m.usuarios.usuarios[i].UID == "uid-juan" {
			m.usuarios.usuarios[i].InicioSemana = &viejo
		}
	}
	svc := nuevoServicio(t, m.usuarios, m.actividades, m.cuentas, m.ahora)
	_, err := svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{Contrato: "2.2"})
	require.ErrorIs(t, err, domain.ErrUsuarioSemanaVencida)
	assert.Zero(t, m.cuentas.llamadas, "el 409 sale antes de leer nada")
	_, err = svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{})
	require.NoError(t, err, "v2.1 congelado")
}

// §3.2: actividad por omisión de semana vencida = últimos 14 días; explícito
// conserva 92 d y su 422 (E-INF-020).
func TestActividad_V22_RangoPorOmisionDeSemanaVencida_E_INF_020(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	viejo := m.ahora.AddDate(0, 0, -338)
	for i := range m.usuarios.usuarios {
		if m.usuarios.usuarios[i].UID == "uid-juan" {
			m.usuarios.usuarios[i].InicioSemana = &viejo
		}
	}
	svc := nuevoServicio(t, m.usuarios, m.actividades, m.cuentas, m.ahora)
	_, err := svc.Actividad(context.Background(), "uid-juan", desempenoapp.FiltroActividadInput{Contrato: "2.2"})
	require.NoError(t, err)
	llamada := m.actividades.llamadas[len(m.actividades.llamadas)-1]
	assert.Equal(t, m.ahora.Add(-14*24*time.Hour), llamada.desde)
	assert.Equal(t, m.ahora, llamada.hasta)

	_, err = svc.Actividad(context.Background(), "uid-juan", desempenoapp.FiltroActividadInput{})
	require.NoError(t, err)
	llamada = m.actividades.llamadas[len(m.actividades.llamadas)-1]
	assert.Equal(t, m.ahora.Add(-desempenoapp.RangoMaximo), llamada.desde, "v2.1 congelado: recorte a 92 d")

	_, err = svc.Actividad(context.Background(), "uid-juan", desempenoapp.FiltroActividadInput{
		Contrato: "2.2", Desde: m.ahora.AddDate(0, 0, -93).Format(time.RFC3339),
	})
	require.ErrorIs(t, err, domain.ErrParametroInvalido, "explícito > 92 d sigue siendo 422")
	_, err = svc.Actividad(context.Background(), "uid-juan", desempenoapp.FiltroActividadInput{Contrato: "9"})
	require.ErrorIs(t, err, domain.ErrParametroInvalido)
}

// Semana no vencida en 2.2: el rango por omisión sigue siendo [inicio, ahora].
func TestActividad_V22_NoVencidaUsaElInicioDeSemana(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	svc := nuevoServicio(t, m.usuarios, m.actividades, m.cuentas, m.ahora)
	_, err := svc.Actividad(context.Background(), "uid-juan", desempenoapp.FiltroActividadInput{Contrato: "2.2"})
	require.NoError(t, err)
	llamada := m.actividades.llamadas[len(m.actividades.llamadas)-1]
	assert.Equal(t, *m.juan.InicioSemana, llamada.desde)
}

// LEÍDO domain/deriver.go:54-56: el servidor no tiene la fecha de la promesa,
// así que una promesa ("Pidió reagendar visita") llega sin fecha y va a por
// visitar; no_paga no sale de Firebird hoy. Si algún día llega la fecha, esta
// prueba se pone roja y hay que revisar la columna No paga del escritorio
// (E-INF-018).
func TestCuentas_V22_PromesaSinFechaVaAPorVisitar_E_INF_018(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	m.actividades.porZona[zonaRuta21] = append(m.actividades.porZona[zonaRuta21],
		visitaDe("visita:v-promesa", m.juan, local(t, 14, "11:30"), 8, 18, domain.TipoVisitaPideReagendar))
	svc := nuevoServicio(t, m.usuarios, m.actividades, m.cuentas, m.ahora)
	v, err := svc.Cuentas(context.Background(), "uid-juan", desempenoapp.CuentasInput{Contrato: "2.2"})
	require.NoError(t, err)
	var promesa *desempenoapp.CuentaVista
	for i := range v.Cuentas {
		if v.Cuentas[i].Cuenta.VentaID == 8 {
			promesa = &v.Cuentas[i]
		}
	}
	require.NotNil(t, promesa)
	assert.Equal(t, domain.EstadoPrometioProxima, promesa.Resultado.Estado, "control positivo: la visita sí es promesa")
	assert.Nil(t, promesa.Resultado.FechaPromesa)
	assert.Equal(t, domain.ColumnaPorVisitar, promesa.Columna)
	assert.Zero(t, v.Columnas.NoPaga)
	assert.Equal(t, v.Columnas.Total, v.Columnas.PorVisitar+v.Columnas.NoPaga+v.Columnas.Pagados)
}
