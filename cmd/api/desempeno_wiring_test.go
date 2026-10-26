//nolint:misspell // vocabulario español por convención del proyecto.
package main

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	configapp "github.com/abdimuy/msp-api/internal/config/app"
	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	desempenodomain "github.com/abdimuy/msp-api/internal/desempeno/domain"
	desempenooutbound "github.com/abdimuy/msp-api/internal/desempeno/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	rutasapp "github.com/abdimuy/msp-api/internal/rutas/app"
)

// El servicio de desempeño está en el grafo de fx con todas sus dependencias
// (repos Firebird, contrato de rutas y reloj). ValidateApp no invoca
// constructores: no abre Firebird ni Firebase.
func TestDesempenoWiring_ServicioEnElGrafo(t *testing.T) {
	t.Parallel()
	opts := append(appOptions(), fx.Invoke(func(*desempenoapp.Service) {}))
	require.NoError(t, fx.ValidateApp(opts...))
}

// Los adaptadores reales que arma el API leen por lote. Si alguno deja de
// implementar la interfaz por lote (p. ej. un decorador nuevo que no la
// reexpone), el tablero volvería a leer zona por zona —5 sentencias por zona
// en vez de 6 en total— sin que ninguna otra prueba lo note.
func TestDesempenoWiring_TableroPorLote(t *testing.T) {
	t.Parallel()
	d := desempenoDeps(&firebird.Pool{}, rutasapp.NewService(nil, nil, nil), configapp.NewService(nil, nil, nil, nil, nil, nil, time.Now))
	_, ok := d.actividades.(desempenooutbound.ActividadesLoteRepo)
	require.True(t, ok, "las actividades del API deben leer por lote")
	// E-INF-023: sin el filtro previo por registradores, el último movimiento
	// leería todas las filas de cada ventana (mismo resultado, mucho más caro).
	_, ok = d.actividades.(desempenooutbound.ActividadesRegistradasLoteRepo)
	require.True(t, ok, "las actividades del API deben filtrar por registradores")
	_, ok = d.cuentas.(desempenooutbound.CuentasLoteRepo)
	require.True(t, ok, "el universo del API debe leerse por lote")
	_, ok = d.usuarios.(desempenooutbound.CobrosLote)
	require.True(t, ok, "el cobro de rutas del API debe leerse por lote")
	require.NotNil(t, d.zonas, "las zonas excluidas (D20) deben venir de Configuración")
}

type usuariosZonaFake struct {
	us []desempenodomain.UsuarioCobranza
}

func (f usuariosZonaFake) ListarUsuarios(context.Context) ([]desempenodomain.UsuarioCobranza, error) {
	return f.us, nil
}

func (usuariosZonaFake) CobroSemana(context.Context, desempenodomain.UsuarioCobranza) (desempenodomain.CobroSemana, error) {
	return desempenodomain.CobroSemana{}, nil
}

type zonasFake map[int]bool

func (z zonasFake) ZonasExcluidas(context.Context) (map[int]bool, error) { return z, nil }

// E-INF-018 (D20): el servicio que arma el API recibe las zonas excluidas. Si
// alguien quita ConZonasExcluidas del cableado, el mayoreo (zona 23301)
// volvería al tablero sin que ninguna otra prueba lo note.
func TestDesempenoWiring_ZonasExcluidasLlegaAlServicio_E_INF_018(t *testing.T) {
	t.Parallel()
	inicio := time.Date(2026, 10, 9, 14, 46, 0, 0, time.UTC)
	svc := servicioDesempeno(dependenciasDesempeno{
		usuarios: usuariosZonaFake{us: []desempenodomain.UsuarioCobranza{
			{UID: "mayoreo", Nombre: "Mayoreo", CobradorID: 1, ZonaID: 23301, ZonaNombre: "MAYOREO", InicioSemana: &inicio},
		}},
		zonas: zonasFake{23301: true},
	})
	_, err := svc.Jornada(context.Background(), "mayoreo", desempenoapp.JornadaInput{})
	require.ErrorIs(t, err, desempenodomain.ErrZonaExcluida)
}

type actividadesVaciasFake struct{}

func (actividadesVaciasFake) ActividadesZona(context.Context, int, time.Time, time.Time) ([]desempenodomain.Actividad, error) {
	return nil, nil
}

// E-INF-023 (contrato §8): el lote de último movimiento sale del mismo
// servicio que arma el API, con sus zonas excluidas. Si el cableado dejara de
// pasar ConZonasExcluidas, el mayoreo volvería a aparecer en el lote.
func TestDesempenoWiring_LoteUltimoMovimientoExcluyeZonas_E_INF_023(t *testing.T) {
	t.Parallel()
	inicio := time.Now().Add(-3 * 24 * time.Hour)
	svc := servicioDesempeno(dependenciasDesempeno{
		usuarios: usuariosZonaFake{us: []desempenodomain.UsuarioCobranza{
			{UID: "mayoreo", Nombre: "Mayoreo", CobradorID: 1, ZonaID: 23301, ZonaNombre: "MAYOREO", InicioSemana: &inicio},
			{UID: "ruta", Nombre: "Juan Carlos Méndez", CobradorID: 2, ZonaID: 21563, ZonaNombre: "RUTA 21", InicioSemana: &inicio},
		}},
		actividades: actividadesVaciasFake{},
		zonas:       zonasFake{23301: true},
	})
	v, err := svc.UltimosMovimientos(context.Background(), desempenoapp.UltimosMovimientosInput{Contrato: "2.2", UIDs: "mayoreo,ruta"})
	require.NoError(t, err)
	require.Len(t, v.Usuarios, 1, "el de zona excluida no aparece")
	require.Equal(t, "ruta", v.Usuarios[0].UID, "control positivo: el de otra zona sí")
}
