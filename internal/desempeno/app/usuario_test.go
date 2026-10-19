package app_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

// Spec §3.5 (D26): la ficha pide una sola fila, calculada sólo con la zona del
// usuario, idéntica a la suya del tablero (E-INF-018, E-INF-020).
func TestUsuario_V22_UnaFilaSoloDeSuZona(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	lote := &fakeActividadesLote{fakeActividades: m.actividades}
	svc := desempenoapp.NewService(m.usuarios, lote, m.cuentas, relojFijo{m.ahora}, cdmx(t))
	v, err := svc.Usuario(context.Background(), "uid-juan", desempenoapp.TableroInput{Contrato: "2.2"})
	require.NoError(t, err)
	tb, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Contrato: "2.2"})
	require.NoError(t, err)
	esperada := filaDe(t, tb, "uid-juan")
	esperada.Lineas = v.Fila.Lineas // el eje de la fila sola puede ser más angosto que el del tablero
	assert.Equal(t, esperada, v.Fila, "misma fila que en el tablero")
	require.NotNil(t, v.InicioSemanaDia)
	assert.Equal(t, "2026-10-09", v.InicioSemanaDia.String())
	require.Len(t, v.DiasNavegables, 6)
	assert.Equal(t, "2026-10-14", v.Hoy.String())
	assert.Equal(t, desempenoapp.PeriodoHoy, v.Periodo)
	assert.Equal(t, 45, v.PausaMin)
	for _, l := range v.Fila.Lineas {
		assert.Len(t, l.PorHora, v.Eje.HastaHora-v.Eje.DesdeHora, "por_hora cubre el eje de la respuesta")
	}
	require.NotEmpty(t, lote.lotes)
	for _, l := range lote.lotes {
		for _, c := range l {
			assert.Equal(t, zonaRuta21, c.ZonaID, "sólo la zona del usuario")
		}
	}
	_, err = svc.Usuario(context.Background(), "uid-juan", desempenoapp.TableroInput{})
	require.ErrorIs(t, err, domain.ErrParametroInvalido, "sin contrato=2.2 no existe")
	_, err = svc.Usuario(context.Background(), "uid-juan", desempenoapp.TableroInput{Contrato: "2.1"})
	require.ErrorIs(t, err, domain.ErrParametroInvalido, "contrato=2.1 tampoco")
	_, err = svc.Usuario(context.Background(), "uid-nadie", desempenoapp.TableroInput{Contrato: "2.2"})
	require.ErrorIs(t, err, domain.ErrUsuarioNoEncontrado)
}

// Lote de una zona con otro usuario en otra zona: la consulta de la ficha no
// toca la zona ajena (spec §3.5).
func TestUsuario_V22_NoLeeOtrasZonas(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	otro := m.rosa
	otro.UID, otro.ZonaID, otro.ZonaNombre = "uid-otro", zonaRuta34, "RUTA 34"
	m.usuarios.usuarios = append(m.usuarios.usuarios, otro)
	lote := &fakeActividadesLote{fakeActividades: m.actividades}
	svc := desempenoapp.NewService(m.usuarios, lote, m.cuentas, relojFijo{m.ahora}, cdmx(t))
	_, err := svc.Usuario(context.Background(), "uid-juan", desempenoapp.TableroInput{Contrato: "2.2", Periodo: "semana"})
	require.NoError(t, err)
	require.NotEmpty(t, lote.lotes)
	for _, l := range lote.lotes {
		for _, c := range l {
			assert.Equal(t, zonaRuta21, c.ZonaID, "sólo la zona del usuario")
		}
	}
}

// D19 en la ficha: semana vencida sale vacía con su último movimiento, como
// en el tablero, y los días navegables son los últimos 14 (E-INF-020).
func TestUsuario_V22_SemanaVencida_E_INF_020(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	viejo := m.ahora.AddDate(0, 0, -40)
	for i := range m.usuarios.usuarios {
		if m.usuarios.usuarios[i].UID == "uid-juan" {
			m.usuarios.usuarios[i].InicioSemana = &viejo
		}
	}
	svc := nuevoServicio(t, m.usuarios, m.actividades, m.cuentas, m.ahora)
	v, err := svc.Usuario(context.Background(), "uid-juan", desempenoapp.TableroInput{Contrato: "2.2"})
	require.NoError(t, err)
	assert.True(t, v.Fila.SemanaVencida)
	assert.True(t, v.Fila.Configurado)
	assert.Empty(t, v.Fila.Lineas)
	require.NotNil(t, v.Fila.UltimoMovimiento)
	assert.Equal(t, "pago:p-80", v.Fila.UltimoMovimiento.ID, "la última propia en 92 días")
	require.Len(t, v.DiasNavegables, domain.DiasSemanaVencida)
	assert.Equal(t, "2026-10-14", v.DiasNavegables[len(v.DiasNavegables)-1].String())
	assert.Equal(t, domain.EjePorOmision, v.Eje, "sin líneas el eje es el de por omisión")

	tb, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Contrato: "2.2"})
	require.NoError(t, err)
	assert.Equal(t, filaDe(t, tb, "uid-juan"), v.Fila, "misma fila que en el tablero")
}

func TestUsuario_V22_ZonaExcluidaEs409(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	svc := servicioV22(t, m, desempenoapp.ConZonasExcluidas(fakeZonasExcluidas{zonas: map[int]bool{zonaRuta21: true}}))
	_, err := svc.Usuario(context.Background(), "uid-juan", desempenoapp.TableroInput{Contrato: "2.2"})
	require.ErrorIs(t, err, domain.ErrZonaExcluida)
}
