package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/desempeno/ports/outbound"
)

// E-INF-020: en v2.2 una semana vencida no entra al lote; su fila sale vacía,
// configurada y marcada, con último movimiento.
func TestTablero_V22_SemanaVencidaFueraDelLote_E_INF_020(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	viejo := m.ahora.AddDate(0, 0, -338)
	ivan := domain.UsuarioCobranza{
		UID: "uid-ivan", Nombre: "Iván Vázquez Aldama", CobradorID: 11800,
		ZonaID: zonaRuta34, ZonaNombre: "MAYOREO", InicioSemana: &viejo,
	}
	m.usuarios.usuarios = append(m.usuarios.usuarios, ivan)
	m.actividades.porZona[zonaRuta34] = []domain.Actividad{
		visitaDe("visita:vieja", ivan, m.ahora.AddDate(0, 0, -40), 0, 99, domain.TipoVisitaNoSeEncontraba),
	}
	lote := &fakeActividadesLote{fakeActividades: m.actividades}
	svc := desempenoapp.NewService(m.usuarios, lote, m.cuentas, relojFijo{m.ahora}, cdmx(t))

	tb, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: "semana", Contrato: "2.2"})
	require.NoError(t, err)
	f := filaDe(t, tb, "uid-ivan")
	assert.True(t, f.Configurado)
	assert.True(t, f.SemanaVencida)
	assert.Empty(t, f.Lineas)
	assert.Nil(t, f.Cobro.Pct)
	assert.Nil(t, f.PromedioDiario)
	assert.Equal(t, 0, f.CoberturaTotal)
	require.NotNil(t, f.UltimoMovimiento)
	assert.Equal(t, "visita:vieja", f.UltimoMovimiento.ID)
	require.Len(t, lote.lotes, 2, "el lote del tablero y la lectura de último movimiento")
	for _, c := range lote.lotes[0] {
		assert.NotEqual(t, zonaRuta34, c.ZonaID, "la ventana del vencido no se lee en el lote")
	}
	assert.Equal(t, []int{zonaRuta34}, zonasDe(lote.lotes[1]), "último movimiento: una ventana por zona")

	// v2.1: el mismo usuario se sigue calculando completo (spec §6.1, costo aceptado).
	tb21, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: "semana"})
	require.NoError(t, err)
	assert.False(t, filaDe(t, tb21, "uid-ivan").SemanaVencida)
	assert.Nil(t, filaDe(t, tb21, "uid-ivan").UltimoMovimiento, "v2.1 no lleva ultimo_movimiento")
}

// Review Focus 1: un vencido que comparte zona con uno vigente no lo vacía.
func TestTablero_V22_VencidoEnZonaCompartidaNoTocaAlVigente_E_INF_020(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	svc := desempenoapp.NewService(m.usuarios, m.actividades, m.cuentas, relojFijo{m.ahora}, cdmx(t))
	antes, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: "semana", Contrato: "2.2"})
	require.NoError(t, err)

	viejo := m.ahora.AddDate(0, 0, -30)
	m.usuarios.usuarios = append(m.usuarios.usuarios, domain.UsuarioCobranza{
		UID: "uid-beto", Nombre: "Alberto Ruiz Cano", CobradorID: 11900, ZonaID: zonaRuta21, ZonaNombre: "RUTA 21", InicioSemana: &viejo,
	})
	despues, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: "semana", Contrato: "2.2"})
	require.NoError(t, err)
	assert.Equal(t, filaDe(t, antes, "uid-juan"), filaDe(t, despues, "uid-juan"))
	assert.True(t, filaDe(t, despues, "uid-beto").SemanaVencida)
}

// El borde de D19: 14 d exactos no es vencida (sigue en el lote); 14 d + 1 min sí.
func TestTablero_V22_BordeDe14Dias_E_INF_020(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	exacto := m.ahora.Add(-14 * 24 * time.Hour)
	pasado := exacto.Add(-time.Minute)
	m.usuarios.usuarios = append(m.usuarios.usuarios,
		domain.UsuarioCobranza{UID: "uid-exacto", Nombre: "Exacto", CobradorID: 12100, ZonaID: zonaRuta34, ZonaNombre: "RUTA 34", InicioSemana: &exacto},
		domain.UsuarioCobranza{UID: "uid-pasado", Nombre: "Pasado", CobradorID: 12200, ZonaID: 34002, ZonaNombre: "RUTA 35", InicioSemana: &pasado},
	)
	svc := desempenoapp.NewService(m.usuarios, m.actividades, m.cuentas, relojFijo{m.ahora}, cdmx(t))
	tb, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: "semana", Contrato: "2.2"})
	require.NoError(t, err)
	assert.False(t, filaDe(t, tb, "uid-exacto").SemanaVencida)
	assert.True(t, filaDe(t, tb, "uid-pasado").SemanaVencida)
}

// ultimo_movimiento de un vigente sale de su ventana sin otra lectura; nulo a 92 d + 1 min.
func TestTablero_V22_UltimoMovimiento_E_INF_020(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	lote := &fakeActividadesLote{fakeActividades: m.actividades}
	svc := desempenoapp.NewService(m.usuarios, lote, m.cuentas, relojFijo{m.ahora}, cdmx(t))
	tb, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Contrato: "2.2"})
	require.NoError(t, err)
	juan := filaDe(t, tb, "uid-juan")
	require.NotNil(t, juan.UltimoMovimiento)
	assert.Equal(t, "pago:p-80", juan.UltimoMovimiento.ID, "la última propia de la ventana")
	assert.Len(t, lote.lotes, 1, "con actividad en la ventana no se consulta aparte")

	viejo := m.ahora.AddDate(0, 0, -200)
	m.usuarios.usuarios = append(m.usuarios.usuarios, domain.UsuarioCobranza{
		UID: "uid-ana", Nombre: "Ana Lilia Ortega", CobradorID: 12000, ZonaID: zonaRuta34, ZonaNombre: "RUTA 34", InicioSemana: &viejo,
	})
	m.actividades.porZona[zonaRuta34] = []domain.Actividad{
		visitaDe("visita:fuera", domain.UsuarioCobranza{CobradorID: 12000}, m.ahora.Add(-92*24*time.Hour-time.Minute), 0, 98, domain.TipoVisitaNoSeEncontraba),
	}
	lote.lotes = nil
	tb, err = svc.Tablero(context.Background(), desempenoapp.TableroInput{Contrato: "2.2"})
	require.NoError(t, err)
	assert.Nil(t, filaDe(t, tb, "uid-ana").UltimoMovimiento, "92 d + 1 min: nada")
	require.Len(t, lote.lotes, 2, "el lote del tablero y UNA lectura de último movimiento")
	require.Len(t, lote.lotes[1], 1)
	assert.Equal(t, m.ahora.Add(-92*24*time.Hour), lote.lotes[1][0].Desde)
}

func zonasDe(cs []outbound.ConsultaActividades) []int {
	var out []int
	for _, c := range cs {
		out = append(out, c.ZonaID)
	}
	return out
}

// Periodo hoy, sin nada hoy: el último movimiento sale de la semana ya leída,
// sin otra lectura (D19).
func TestTablero_V22_UltimoMovimientoEnHoySaleDeLaSemana_E_INF_020(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	carlos := domain.UsuarioCobranza{
		UID: "uid-carlos", Nombre: "Carlos Ibarra Soto", CobradorID: 12300,
		ZonaID: zonaRuta21, ZonaNombre: "RUTA 21", InicioSemana: m.juan.InicioSemana,
	}
	m.usuarios.usuarios = append(m.usuarios.usuarios, carlos)
	m.actividades.porZona[zonaRuta21] = append(m.actividades.porZona[zonaRuta21],
		pagoDe("pago:2001", carlos, local(t, 10, "11:00"), 9, 19, "100.00", domain.FormaCobroEfectivo))
	lote := &fakeActividadesLote{fakeActividades: m.actividades}
	svc := desempenoapp.NewService(m.usuarios, lote, m.cuentas, relojFijo{m.ahora}, cdmx(t))
	tb, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: "hoy", Contrato: "2.2"})
	require.NoError(t, err)
	f := filaDe(t, tb, "uid-carlos")
	require.NotNil(t, f.UltimoMovimiento)
	assert.Equal(t, "pago:2001", f.UltimoMovimiento.ID)
	assert.Len(t, lote.lotes, 1, "sin otra lectura")
}

// La atribución del lote: cada vencido recibe SU último movimiento, no el más
// reciente de la lista ni el de un cobrador ajeno.
func TestTablero_V22_UltimoMovimientoSeAtribuyePorUsuario_E_INF_020(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	viejo := m.ahora.AddDate(0, 0, -200)
	ivan := domain.UsuarioCobranza{UID: "uid-ivan", Nombre: "Iván Vázquez", CobradorID: 11800, ZonaID: zonaRuta34, ZonaNombre: "RUTA 34", InicioSemana: &viejo}
	ana := domain.UsuarioCobranza{UID: "uid-ana", Nombre: "Ana Ortega", CobradorID: 12000, ZonaID: zonaRuta34, ZonaNombre: "RUTA 34", InicioSemana: &viejo}
	m.usuarios.usuarios = append(m.usuarios.usuarios, ivan, ana)
	m.actividades.porZona[zonaRuta34] = []domain.Actividad{
		visitaDe("visita:ajena", domain.UsuarioCobranza{CobradorID: 55555}, m.ahora.AddDate(0, 0, -1), 0, 90, domain.TipoVisitaNoSeEncontraba),
		visitaDe("visita:de-ana", ana, m.ahora.AddDate(0, 0, -50), 0, 91, domain.TipoVisitaNoSeEncontraba),
		visitaDe("visita:de-ivan", ivan, m.ahora.AddDate(0, 0, -40), 0, 92, domain.TipoVisitaNoSeEncontraba),
	}
	lote := &fakeActividadesLote{fakeActividades: m.actividades}
	svc := desempenoapp.NewService(m.usuarios, lote, m.cuentas, relojFijo{m.ahora}, cdmx(t))
	tb, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Contrato: "2.2"})
	require.NoError(t, err)
	require.Len(t, lote.lotes, 2)
	assert.Len(t, lote.lotes[1], 1, "dos vencidos de la misma zona: una sola ventana")
	require.NotNil(t, filaDe(t, tb, "uid-ivan").UltimoMovimiento)
	require.NotNil(t, filaDe(t, tb, "uid-ana").UltimoMovimiento)
	assert.Equal(t, "visita:de-ivan", filaDe(t, tb, "uid-ivan").UltimoMovimiento.ID)
	assert.Equal(t, "visita:de-ana", filaDe(t, tb, "uid-ana").UltimoMovimiento.ID)
}

// El repositorio real entrega de la más reciente a la más antigua: el servicio
// se queda con la más reciente (hora desc) y, en empate de hora, la de id mayor.
func TestTablero_V22_UltimoMovimientoOrdenaComoActividad_E_INF_020(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	viejo := m.ahora.AddDate(0, 0, -200)
	ana := domain.UsuarioCobranza{UID: "uid-ana", Nombre: "Ana Ortega", CobradorID: 12000, ZonaID: zonaRuta34, ZonaNombre: "RUTA 34", InicioSemana: &viejo}
	m.usuarios.usuarios = append(m.usuarios.usuarios, ana)
	hora := m.ahora.AddDate(0, 0, -40)
	m.actividades.descendente = true // como el repositorio real
	m.actividades.porZona[zonaRuta34] = []domain.Actividad{
		visitaDe("visita:vieja", ana, hora.Add(-time.Hour), 0, 91, domain.TipoVisitaNoSeEncontraba),
		visitaDe("visita:a", ana, hora, 0, 92, domain.TipoVisitaNoSeEncontraba),
		visitaDe("visita:b", ana, hora, 0, 93, domain.TipoVisitaNoSeEncontraba),
	}
	svc := desempenoapp.NewService(m.usuarios, m.actividades, m.cuentas, relojFijo{m.ahora}, cdmx(t))
	tb, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Contrato: "2.2"})
	require.NoError(t, err)
	require.NotNil(t, filaDe(t, tb, "uid-ana").UltimoMovimiento)
	assert.Equal(t, "visita:b", filaDe(t, tb, "uid-ana").UltimoMovimiento.ID)
}
