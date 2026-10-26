package app_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

const dia = 24 * time.Hour

// anaVencida es una cobradora de la zona 34 con la semana vencida hace mucho:
// nada de su semana se lee, así que su último movimiento sale de las etapas.
func anaVencida(m mundo) domain.UsuarioCobranza {
	viejo := m.ahora.AddDate(0, 0, -200)
	return domain.UsuarioCobranza{
		UID: "uid-ana", Nombre: "Ana Lilia Ortega", CobradorID: 12000,
		ZonaID: zonaRuta34, ZonaNombre: "RUTA 34", InicioSemana: &viejo,
	}
}

func parametroDe(t *testing.T, err error) string {
	t.Helper()
	require.ErrorIs(t, err, domain.ErrParametroInvalido)
	var ae *apperror.Error
	require.ErrorAs(t, err, &ae)
	p, _ := ae.Fields["parametro"].(string)
	return p
}

func movimientoDe(t *testing.T, v desempenoapp.VistaUltimosMovimientos, uid string) *desempenoapp.UltimoMovimiento {
	t.Helper()
	for _, u := range v.Usuarios {
		if u.UID == uid {
			return u.UltimoMovimiento
		}
	}
	require.Failf(t, "uid ausente del lote", "%s", uid)
	return nil
}

func uidsDe(v desempenoapp.VistaUltimosMovimientos) []string {
	out := []string{}
	for _, u := range v.Usuarios {
		out = append(out, u.UID)
	}
	return out
}

// E-INF-023 (contrato §8, 2026-10-18): el tablero corre sólo las etapas de 1 y
// 7 días; una cobradora con su último movimiento hace 30 días sale con null en
// el tablero (null = "sin movimiento en 7 días") y con fecha en la ficha y en
// el lote, que sí llegan a 92 días.
func TestUltimoMovimiento_TableroSieteDiasFichaYLote92_E_INF_023(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	ana := anaVencida(m)
	m.usuarios.usuarios = append(m.usuarios.usuarios, ana)
	m.actividades.porZona[zonaRuta34] = []domain.Actividad{
		visitaDe("visita:hace-30", ana, m.ahora.Add(-30*dia), 0, 91, domain.TipoVisitaNoSeEncontraba),
	}
	lote := &fakeActividadesLote{fakeActividades: m.actividades}
	svc := desempenoapp.NewService(m.usuarios, lote, m.cuentas, relojFijo{m.ahora}, cdmx(t))

	for _, periodo := range []string{"hoy", "semana"} {
		lote.lotes = nil
		tb, err := svc.Tablero(context.Background(), desempenoapp.TableroInput{Periodo: periodo, Contrato: "2.2"})
		require.NoError(t, err)
		assert.Nil(t, filaDe(t, tb, "uid-ana").UltimoMovimiento, "%s: el tablero no mira 92 días", periodo)
		require.Len(t, lote.lotes, 3, "%s: el lote del tablero y las etapas de 1 y 7 días", periodo)
		assert.Equal(t, []time.Time{m.ahora.Add(-dia), m.ahora.Add(-7 * dia)}, desdesDe(lote.lotes[1:]), periodo)
		for _, l := range lote.lotes {
			for _, c := range l {
				assert.False(t, c.Desde.Before(m.ahora.Add(-7*dia)), "%s: ninguna lectura del tablero va más atrás de 7 días", periodo)
			}
		}
		// Control positivo: la misma fila sí trae el movimiento de hoy de Juan.
		require.NotNil(t, filaDe(t, tb, "uid-juan").UltimoMovimiento, periodo)
	}

	lote.lotes = nil
	v, err := svc.Usuario(context.Background(), "uid-ana", desempenoapp.TableroInput{Contrato: "2.2"})
	require.NoError(t, err)
	require.NotNil(t, v.Fila.UltimoMovimiento, "la ficha sí llega a 92 días")
	assert.Equal(t, "visita:hace-30", v.Fila.UltimoMovimiento.ID)
	assert.Equal(t, m.ahora.Add(-desempenoapp.RangoMaximo), lote.lotes[len(lote.lotes)-1][0].Desde, "la ficha corre la etapa de 92 días")

	lt, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: "uid-ana"})
	require.NoError(t, err)
	require.NotNil(t, movimientoDe(t, lt, "uid-ana"), "el lote sí llega a 92 días")
	assert.Equal(t, "visita:hace-30", movimientoDe(t, lt, "uid-ana").ID)
}

// E-INF-023: el lote exige contrato=2.2 (422 query.contrato).
func TestUltimosMovimientos_ContratoObligatorio_E_INF_023(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	svc := servicioV22(t, m)
	for _, c := range []string{"", "2.1", "3"} {
		_, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: c, UIDs: "uid-juan"})
		assert.Equal(t, "contrato", parametroDe(t, err), "contrato=%q", c)
	}
	_, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: "uid-juan"})
	require.NoError(t, err, "control positivo")
}

// E-INF-023: uids obligatorio, de 1 a 100 distintos (422 query.uids); los
// duplicados se descartan antes de contar.
func TestUltimosMovimientos_UIDs_E_INF_023(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	svc := servicioV22(t, m)
	n := func(k int, prefijo string) string {
		us := make([]string, k)
		for i := range us {
			us[i] = fmt.Sprintf("%s%03d", prefijo, i)
		}
		return strings.Join(us, ",")
	}
	for _, uids := range []string{"", ",", " , ,", n(desempenoapp.MaxUIDsUltimoMovimiento+1, "u")} {
		_, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: uids})
		assert.Equal(t, "uids", parametroDe(t, err), "uids=%.40q", uids)
	}
	for _, uids := range []string{
		n(desempenoapp.MaxUIDsUltimoMovimiento, "u"),
		n(desempenoapp.MaxUIDsUltimoMovimiento, "u") + "," + n(desempenoapp.MaxUIDsUltimoMovimiento, "u"), // 200 con duplicados = 100
	} {
		v, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: uids})
		require.NoError(t, err, "100 distintos sí")
		assert.Empty(t, v.Usuarios, "ninguno existe")
	}
	assert.Equal(t, 100, desempenoapp.MaxUIDsUltimoMovimiento)
}

// E-INF-023: el orden es el de la consulta sin duplicados; un uid que no
// existe, no está configurado o tiene la zona excluida no aparece y no es
// error. Todo el lote usa el mismo ahora.
func TestUltimosMovimientos_OrdenYAusentes_E_INF_023(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	ana := anaVencida(m)
	excluido := domain.UsuarioCobranza{
		UID: "uid-mayoreo", Nombre: "Iván Vázquez Aldama", CobradorID: 11800,
		ZonaID: 23301, ZonaNombre: "MAYOREO", InicioSemana: ana.InicioSemana,
	}
	m.usuarios.usuarios = append(m.usuarios.usuarios, ana, excluido)
	m.actividades.porZona[23301] = []domain.Actividad{
		visitaDe("visita:mayoreo", excluido, m.ahora.Add(-time.Hour), 0, 90, domain.TipoVisitaNoSeEncontraba),
	}
	lote := &fakeActividadesLote{fakeActividades: m.actividades}
	svc := desempenoapp.NewService(m.usuarios, lote, m.cuentas, relojFijo{m.ahora}, cdmx(t),
		desempenoapp.ConZonasExcluidas(fakeZonasExcluidas{zonas: map[int]bool{23301: true}}))
	v, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{
		Contrato: "2.2", UIDs: "uid-rosa,uid-nadie,uid-juan,uid-lupe,uid-rosa,uid-mayoreo,uid-ana",
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"uid-rosa", "uid-juan", "uid-ana"}, uidsDe(v))
	assert.Equal(t, m.ahora, v.GeneradoAt)
	assert.Nil(t, movimientoDe(t, v, "uid-ana"), "nada en 92 días")
	require.NotNil(t, movimientoDe(t, v, "uid-juan"))
	assert.Equal(t, "pago:p-80", movimientoDe(t, v, "uid-juan").ID)
	require.NotNil(t, movimientoDe(t, v, "uid-rosa"))
	assert.Equal(t, "pago:1003", movimientoDe(t, v, "uid-rosa").ID)
	for _, l := range lote.lotes {
		for _, c := range l {
			assert.NotEqual(t, 23301, c.ZonaID, "la zona excluida no se lee")
			assert.Equal(t, m.ahora, c.Hasta, "el mismo ahora en todo el lote")
		}
	}

	// Control positivo: sin la exclusión el de mayoreo sí sale.
	svc2 := desempenoapp.NewService(m.usuarios, m.actividades, m.cuentas, relojFijo{m.ahora}, cdmx(t))
	v2, err := svc2.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: "uid-mayoreo"})
	require.NoError(t, err)
	assert.Equal(t, []string{"uid-mayoreo"}, uidsDe(v2))
}

// E-INF-023: una sola pasada por lote — una lectura por etapa para todos los
// uids que faltan, no una ficha por uid; quien sale en la etapa de 1 día no
// vuelve a leerse.
func TestUltimosMovimientos_UnaPasada_E_INF_023(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	ana := anaVencida(m)
	m.usuarios.usuarios = append(m.usuarios.usuarios, ana)
	m.actividades.porZona[zonaRuta34] = []domain.Actividad{
		visitaDe("visita:hace-30", ana, m.ahora.Add(-30*dia), 0, 91, domain.TipoVisitaNoSeEncontraba),
	}
	lote := &fakeActividadesLote{fakeActividades: m.actividades}
	svc := desempenoapp.NewService(m.usuarios, lote, m.cuentas, relojFijo{m.ahora}, cdmx(t))
	v, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: "uid-juan,uid-rosa,uid-ana"})
	require.NoError(t, err)
	require.Len(t, lote.lotes, 3, "una lectura por etapa (1, 7 y 92 días)")
	assert.ElementsMatch(t, []int{zonaRuta21, zonaRuta34}, zonasDe(lote.lotes[0]), "etapa de 1 día: las dos zonas en una lectura")
	assert.Equal(t, []int{zonaRuta34}, zonasDe(lote.lotes[1]), "Juan y Rosa ya salieron")
	assert.Equal(t, []int{zonaRuta34}, zonasDe(lote.lotes[2]))
	assert.Equal(t, []time.Time{m.ahora.Add(-dia), m.ahora.Add(-7 * dia), m.ahora.Add(-desempenoapp.RangoMaximo)}, desdesDe(lote.lotes))
	require.NotNil(t, movimientoDe(t, v, "uid-ana"))
	assert.Equal(t, "visita:hace-30", movimientoDe(t, v, "uid-ana").ID)
	assert.Zero(t, m.cuentas.llamadas, "el lote no lee universo ni cobro: no es la ficha")
}

// E-INF-023: el borde de 92 días: a 92 d exactos sale; a 92 d + 1 min, null.
func TestUltimosMovimientos_BordeDe92Dias_E_INF_023(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	ana := anaVencida(m)
	beto := ana
	beto.UID, beto.Nombre, beto.CobradorID = "uid-beto", "Alberto Ruiz Cano", 12001
	m.usuarios.usuarios = append(m.usuarios.usuarios, ana, beto)
	m.actividades.porZona[zonaRuta34] = []domain.Actividad{
		visitaDe("visita:92-exactos", ana, m.ahora.Add(-desempenoapp.RangoMaximo), 0, 91, domain.TipoVisitaNoSeEncontraba),
		visitaDe("visita:92-mas-1", beto, m.ahora.Add(-desempenoapp.RangoMaximo-time.Minute), 0, 92, domain.TipoVisitaNoSeEncontraba),
	}
	svc := servicioV22(t, m)
	v, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: "uid-ana,uid-beto"})
	require.NoError(t, err)
	require.NotNil(t, movimientoDe(t, v, "uid-ana"))
	assert.Equal(t, "visita:92-exactos", movimientoDe(t, v, "uid-ana").ID)
	assert.Nil(t, movimientoDe(t, v, "uid-beto"), "92 d + 1 min: nada")
}

// E-INF-023: cada uid recibe SU último movimiento, no el más reciente de la
// zona ni el de un cobrador ajeno; en empate de hora, el de id mayor (el
// mismo orden de Actividad).
func TestUltimosMovimientos_AtribucionYOrden_E_INF_023(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	ivan := anaVencida(m)
	ivan.UID, ivan.Nombre, ivan.CobradorID = "uid-ivan", "Iván Vázquez", 11800
	ana := anaVencida(m)
	m.usuarios.usuarios = append(m.usuarios.usuarios, ivan, ana)
	hora := m.ahora.AddDate(0, 0, -40)
	m.actividades.descendente = true // como el repositorio real
	m.actividades.porZona[zonaRuta34] = []domain.Actividad{
		visitaDe("visita:ajena", domain.UsuarioCobranza{CobradorID: 55555}, m.ahora.AddDate(0, 0, -1), 0, 90, domain.TipoVisitaNoSeEncontraba),
		visitaDe("visita:de-ivan", ivan, m.ahora.AddDate(0, 0, -50), 0, 92, domain.TipoVisitaNoSeEncontraba),
		visitaDe("visita:vieja", ana, hora.Add(-time.Hour), 0, 93, domain.TipoVisitaNoSeEncontraba),
		visitaDe("visita:a", ana, hora, 0, 94, domain.TipoVisitaNoSeEncontraba),
		visitaDe("visita:b", ana, hora, 0, 95, domain.TipoVisitaNoSeEncontraba),
	}
	svc := servicioV22(t, m)
	v, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: "uid-ivan,uid-ana"})
	require.NoError(t, err)
	require.NotNil(t, movimientoDe(t, v, "uid-ivan"))
	require.NotNil(t, movimientoDe(t, v, "uid-ana"))
	assert.Equal(t, "visita:de-ivan", movimientoDe(t, v, "uid-ivan").ID)
	assert.Equal(t, "visita:b", movimientoDe(t, v, "uid-ana").ID)
}

// E-INF-023 (contrato §8): el lote es igual a la primera fila de Actividad del
// usuario en [ahora − 92 d, ahora] filtrada por él, para cada uid del mundo.
// Control positivo: al menos un uid sale con fecha y uno con null.
func TestUltimosMovimientos_IgualAPrimeraFilaDeActividad_E_INF_023(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(t)
	ana := anaVencida(m)
	beto := ana
	beto.UID, beto.Nombre, beto.CobradorID = "uid-beto", "Alberto Ruiz Cano", 12001
	m.usuarios.usuarios = append(m.usuarios.usuarios, ana, beto)
	m.actividades.porZona[zonaRuta34] = []domain.Actividad{
		visitaDe("visita:hace-30", ana, m.ahora.Add(-30*dia), 0, 91, domain.TipoVisitaNoSeEncontraba),
		visitaDe("visita:hace-100", beto, m.ahora.Add(-100*dia), 0, 92, domain.TipoVisitaNoSeEncontraba),
	}
	svc := servicioV22(t, m)
	uids := []string{"uid-juan", "uid-rosa", "uid-ana", "uid-beto"}
	v, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: strings.Join(uids, ",")})
	require.NoError(t, err)
	require.Equal(t, uids, uidsDe(v))
	con, sin := 0, 0
	for _, uid := range uids {
		pag, err := svc.Actividad(context.Background(), uid, desempenoapp.FiltroActividadInput{
			Desde: m.ahora.Add(-desempenoapp.RangoMaximo).Format(time.RFC3339), Hasta: m.ahora.Format(time.RFC3339),
			RegistradoPor: []string{uid},
		})
		require.NoError(t, err, uid)
		got := movimientoDe(t, v, uid)
		if len(pag.Items) == 0 {
			assert.Nil(t, got, uid)
			sin++
			continue
		}
		con++
		require.NotNil(t, got, uid)
		assert.Equal(t, pag.Items[0].ID, got.ID, uid)
		assert.Equal(t, pag.Items[0].Tipo, got.Tipo, uid)
		assert.True(t, pag.Items[0].Hora.Equal(got.Hora), uid)

		f, err := svc.Usuario(context.Background(), uid, desempenoapp.TableroInput{Contrato: "2.2"})
		require.NoError(t, err, uid)
		assert.Equal(t, got, f.Fila.UltimoMovimiento, "la ficha da lo mismo que el lote: "+uid)
	}
	assert.Equal(t, 3, con, "control positivo: con fecha")
	assert.Equal(t, 1, sin, "control positivo: null")
}
