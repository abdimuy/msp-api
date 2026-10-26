//nolint:misspell,paralleltest // medición local contra la base de desarrollo; vocabulario español.
package desempenohttp_test

// Control positivo, en dev, de los scripts de medición de producción del plan
// 2026-10-16-desempeno-pulido-2 (Tareas 1 y 2; E-INF-018…022). Levanta un
// servidor HTTP con el MISMO cableado de producción para desempeño y rutas
// (repositorios Firebird reales, cliente de rutas real) y sólo dos piezas
// falsas: el calendario de Firestore (usuarios sintéticos) y el reloj (fijo en
// el último día denso de la base de desarrollo). Corre los scripts tal cual los
// correrá el dueño (curl contra el servidor) y el análisis con jq, y exige que
// aparezcan los casos que el análisis debe detectar. Si un control no aparece,
// el análisis está mal y no se pide la corrida en producción.
//
// Sólo lee: ningún repositorio tocado aquí escribe. Corre con MEDIR_TABLERO=1 y
// la base de desarrollo en el entorno; deja la salida en MEDIR_SALIDA (fuera del
// repo: tiene nombres de clientes de dev).

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	desempenoclients "github.com/abdimuy/msp-api/internal/desempeno/infra/clients"
	"github.com/abdimuy/msp-api/internal/desempeno/infra/desempenofb"
	"github.com/abdimuy/msp-api/internal/desempeno/infra/desempenohttp"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	rutasapp "github.com/abdimuy/msp-api/internal/rutas/app"
	"github.com/abdimuy/msp-api/internal/rutas/infra/rutasfb"
	"github.com/abdimuy/msp-api/internal/rutas/infra/rutashttp"
	rutasoutbound "github.com/abdimuy/msp-api/internal/rutas/ports/outbound"
)

// Reloj de la medición: 18-feb-2026 20:00 CDMX, igual que
// desempenofb/medicion_tablero_test.go.
var medAhoraP2 = time.Date(2026, 2, 19, 2, 0, 0, 0, time.UTC)

// zonaMayoreo es la zona 23301 (spec D20).
const zonaMayoreo = 23301

type calendarioMed struct {
	us []rutasoutbound.UsuarioCobrador
}

func (c calendarioMed) FechaInicioPorCobrador(context.Context) (map[int]time.Time, error) {
	m := map[int]time.Time{}
	for _, u := range c.us {
		m[u.CobradorID] = u.FechaInicio
	}
	return m, nil
}

func (c calendarioMed) ListarCobradores(context.Context) ([]rutasoutbound.UsuarioCobrador, error) {
	return c.us, nil
}

func enterosDe(t *testing.T, pool *firebird.Pool, q string, args ...any) [][2]int {
	t.Helper()
	rows, err := pool.QueryContext(context.Background(), q, args...)
	require.NoError(t, err)
	defer func() { _ = rows.Close() }()
	var out [][2]int
	for rows.Next() {
		var a, b int
		require.NoError(t, rows.Scan(&a, &b))
		out = append(out, [2]int{a, b})
	}
	require.NoError(t, rows.Err())
	return out
}

// usuariosMedP2 arma la flota sintética: 55 usuarios en las zonas con pagos de
// la semana (inicio hace 6 días) más tres controles:
//   - med-00: semana de hace 30 días, COBRADOR_ID sintético (vencido sin
//     actividad propia; reproduce el cobrado de 30 días contra una parcialidad);
//   - med-01: semana de hace 20 días con el COBRADOR_ID real que más visitas
//     registró en su zona en los últimos 14 días (vencido CON actividad propia);
//   - med-02: zona 23301 (mayoreo), semana de hace 6 días;
//   - med-03: zona R/03 con un nombre que contiene "Patricio", para que
//     medir-produccion.sh lo encuentre solo, como encontrará al de producción.
func usuariosMedP2(t *testing.T, pool *firebird.Pool) []rutasoutbound.UsuarioCobrador {
	t.Helper()
	inicio := medAhoraP2.Add(-6 * 24 * time.Hour)
	zonas := enterosDe(t, pool, `
SELECT p.ZONA_CLIENTE_ID, COUNT(*) FROM MSP_PAGOS_VENTAS p
WHERE p.FECHA >= ? AND p.FECHA <= ? AND p.ZONA_CLIENTE_ID IS NOT NULL GROUP BY 1 ORDER BY 2 DESC, 1`,
		firebird.ToWallClock(inicio), firebird.ToWallClock(medAhoraP2))
	require.NotEmpty(t, zonas, "la base de desarrollo no tiene pagos en la semana del reloj")
	activo := enterosDe(t, pool, `
SELECT FIRST 1 v.ZONA_CLIENTE_ID, v.COBRADOR_ID FROM MSP_VISITAS v
WHERE v.FECHA >= ? AND v.FECHA <= ? AND v.COBRADOR_ID > 0 AND v.ZONA_CLIENTE_ID IS NOT NULL
GROUP BY 1, 2 ORDER BY COUNT(*) DESC, 1, 2`,
		firebird.ToWallClock(medAhoraP2.Add(-14*24*time.Hour)), firebird.ToWallClock(medAhoraP2))
	require.Len(t, activo, 1, "ninguna visita con COBRADOR_ID en los 14 días del reloj")

	us := make([]rutasoutbound.UsuarioCobrador, 0, 55)
	for i := range 55 {
		us = append(us, rutasoutbound.UsuarioCobrador{
			UID: fmt.Sprintf("med-%02d", i), Nombre: fmt.Sprintf("Cobrador %02d", i),
			Email: fmt.Sprintf("cobrador%02d@muebleriamsp.mx", i), CobradorID: 900000 + i,
			ZonaID: zonas[i%len(zonas)][0], FechaInicio: inicio,
		})
	}
	diasViejo := 30
	if v := os.Getenv("MEDIR_DIAS_VIEJO"); v != "" {
		_, _ = fmt.Sscanf(v, "%d", &diasViejo)
	}
	us[0].FechaInicio = medAhoraP2.Add(-time.Duration(diasViejo) * 24 * time.Hour)
	us[1].ZonaID, us[1].CobradorID = activo[0][0], activo[0][1]
	us[1].FechaInicio = medAhoraP2.Add(-20 * 24 * time.Hour)
	us[2].ZonaID = zonaMayoreo
	rs, err := rutasfb.NewRutasRepo(pool).ListarRutas(context.Background())
	require.NoError(t, err)
	for _, z := range rs {
		if z.ZonaNombre == "R/03" {
			us[3].ZonaID, us[3].Nombre = z.ZonaID, "Patricio Ramírez Olvera"
		}
	}
	require.Equal(t, "Patricio Ramírez Olvera", us[3].Nombre, "la base de desarrollo no tiene la zona R/03")
	t.Logf("flota: %d usuarios, %d zonas con pagos; med-01 = zona %d cobrador %d",
		len(us), len(zonas), us[1].ZonaID, us[1].CobradorID)
	return us
}

func correr(t *testing.T, dir string, env []string, nombre string, args ...string) []byte {
	t.Helper()
	cmd := exec.Command(nombre, args...) //nolint:gosec // scripts del repo con argumentos fijos.
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), env...)
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, "%s %v: %s", nombre, args, out)
	return out
}

// TestMedirPulido2_ScriptsDeProduccion es el control positivo de capturar.sh,
// analizar.jq, m4-desglose.sh y analizar-m4.jq (E-INF-018…022).
func TestMedirPulido2_ScriptsDeProduccion(t *testing.T) {
	if os.Getenv("MEDIR_TABLERO") == "" {
		t.Skip("MEDIR_TABLERO no definido")
	}
	if os.Getenv("FB_DATABASE") == "" {
		t.Skip("FB_DATABASE no definido")
	}
	for _, b := range []string{"bash", "curl", "jq"} {
		if _, err := exec.LookPath(b); err != nil {
			t.Skipf("falta %s", b)
		}
	}
	salida := os.Getenv("MEDIR_SALIDA")
	if salida == "" {
		salida = t.TempDir()
	}
	scripts, err := filepath.Abs("../../../../scripts/medicion/desempeno-pulido2")
	require.NoError(t, err)

	pool := fbtestutil.NewTestFirebirdPool(t)
	loc := firebird.BusinessTZ()
	us := usuariosMedP2(t, pool)
	rutasSvc := rutasapp.NewService(rutasfb.NewRutasRepo(pool), rutasfb.NewCobranzaRepo(pool), calendarioMed{us: us})
	svc := desempenoapp.NewService(desempenoclients.NewRutasUsuariosClient(rutasSvc),
		desempenofb.NewActividadesRepo(pool), desempenofb.NewCuentasRepo(pool), reloj{medAhoraP2}, loc)

	cu := auth.CurrentUser{
		ID: uuid.New(), FirebaseUID: "fb-medicion", Email: "medicion@muebleriamsp.mx", Nombre: "Medición",
		Permisos: []string{string(auth.PermDesempenoVer), string(auth.PermRutasLeer)},
	}
	r := chi.NewRouter()
	r.Use(planter(cu))
	r.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) { rutashttp.MountRouter(r, rutasSvc) })
		r.Group(func(r chi.Router) { desempenohttp.MountRouter(r, svc) })
	})
	srv := httptest.NewServer(r)
	t.Cleanup(srv.Close)

	env := []string{"MSP_TOKEN=token-de-prueba", "API=" + srv.URL, "SALIDA=" + salida, "PAUSA_S=0"}
	// Primera corrida, como la hará el dueño sin haber elegido el control: debe
	// dejar el análisis y la lista para elegir, sin correr M4.
	primera := correr(t, scripts, env, "bash", "medir-produccion.sh")
	require.Contains(t, string(primera), "M4 no corrió")
	analisis, err := os.ReadFile(filepath.Join(salida, "analisis.json"))
	require.NoError(t, err)

	var a struct {
		Ahora               string         `json:"ahora"`
		Configurados        int            `json:"configurados"`
		UsuariosConCuentas  int            `json:"usuarios_con_cuentas"`
		Cuentas             int            `json:"m1_cuentas"`
		SumaConteos         int            `json:"m1_suma_conteos_total"`
		Pares               map[string]int `json:"m1_pares_trato_segmento"`
		Columnas            map[string]int `json:"m1_distribucion_columnas"`
		EsperadoCeroPct     []any          `json:"m2_esperado_cero_pct_no_nulo"`
		ControlPositivo     int            `json:"m2_control_esperado_positivo"`
		ControlPositivoNulo int            `json:"m2_control_esperado_positivo_pct_nulo"`
		Vencidos            []struct {
			UID       string `json:"uid"`
			Dias      int    `json:"dias"`
			Actividad int    `json:"actividad_propia_ultimos_14d"`
		} `json:"m6_vencidos"`
		NoVencidos int `json:"m6_no_vencidos"`
		Razones    []struct {
			UID   string `json:"uid"`
			Dias  int    `json:"dias"`
			Razon int    `json:"razon"`
		} `json:"m3_cobrado_sobre_esperado"`
		PctBajoFaltaCero []struct {
			UID string `json:"uid"`
		} `json:"m4_pct_bajo_falta_cero"`
	}
	require.NoError(t, json.Unmarshal(analisis, &a), "%s", analisis)
	t.Logf("análisis (sin nombres de clientes): %s", analisis)

	// El análisis usa el `ahora` del servidor, no el de la máquina.
	require.Equal(t, medAhoraP2.Format(time.RFC3339), a.Ahora)
	require.Equal(t, len(us), a.Configurados)
	require.Equal(t, a.Configurados, a.UsuariosConCuentas, "capturar.sh bajó las cuentas de cada configurado")
	require.Equal(t, a.Cuentas, a.SumaConteos, "las cuentas leídas cuadran con conteos.total")

	// M1: E-INF-016 vigente (parcial → pagados) y ningún diferido ni cita.
	require.Positive(t, a.Pares["parcial|pagados"], "control M1: parcial|pagados debe aparecer")
	for par := range a.Pares {
		require.NotRegexp(t, `^(diferido|cita)\|`, par, "el servidor no tiene fecha de promesa ni de cita")
	}
	require.Zero(t, a.Columnas["REVISAR_FECHA"])

	// M6: med-00 y med-01 vencidos; sólo med-01 con actividad propia.
	vencidos := map[string]int{}
	for _, v := range a.Vencidos {
		vencidos[v.UID] = v.Actividad
	}
	require.Contains(t, vencidos, "med-00")
	require.Contains(t, vencidos, "med-01")
	require.Zero(t, vencidos["med-00"], "med-00 tiene COBRADOR_ID sintético")
	require.Positive(t, vencidos["med-01"], "control M6: el contador de actividad propia debe ver a med-01")
	require.Equal(t, len(us)-len(a.Vencidos), a.NoVencidos)

	// M3: el usuario de 30 días suma el cobrado de toda su ventana contra una
	// sola parcialidad (medido 2026-10-16: 290 %; con 338 días, 1,712 %); las
	// semanas de 6 días no pasan de 150 %. El "330 %" del spec no se reproduce
	// con este procedimiento (E-INF-021).
	var viejo int
	for _, x := range a.Razones {
		if x.UID == "med-00" {
			viejo = x.Razon
		}
		if x.Dias <= 7 {
			require.LessOrEqual(t, x.Razon, 150, "control M3: %s con semana normal", x.UID)
		}
	}
	require.GreaterOrEqual(t, viejo, 200, "control M3: la ventana larga debe inflar cobrado/esperado")

	// M4: el recómputo a mano cuadra con rutas y con el tablero para dos
	// usuarios (el de pct bajo con falta 0 si dev tiene uno, y uno común).
	// Segunda corrida con UID_CONTROL: med-03 (R/03, "Patricio") se detecta
	// solo. En dev ninguna fila tiene pct < 100 con falta 0 a este reloj; si
	// alguna la tuviera, se mide también.
	control := "med-04"
	segunda := correr(t, scripts, append(env, "UID_CONTROL="+control), "bash", "medir-produccion.sh")
	t.Logf("%s", segunda)
	uids := []string{"med-03", control}
	for _, x := range a.PctBajoFaltaCero {
		correr(t, scripts, append(env, "UID_PATRICIO="+x.UID, "UID_CONTROL="+control), "bash", "medir-produccion.sh")
		uids = append(uids, x.UID)
	}
	for _, uid := range uids {
		out, err := os.ReadFile(filepath.Join(salida, "analisis_m4_"+uid+".json"))
		require.NoError(t, err, "medir-produccion.sh no dejó el análisis M4 de %s", uid)
		var m4 struct {
			Cuadra   map[string]bool `json:"cuadra"`
			AMano    map[string]any  `json:"a_mano"`
			Piezas   map[string]any  `json:"piezas"`
			Hipotes  bool            `json:"hipotesis_sobrepago_tapa_falta"`
			Ventas   int             `json:"ventas"`
			Aplican  int             `json:"ventas_que_aplican"`
			Tablero  map[string]any  `json:"tablero_cobro"`
			ZonaID   int             `json:"zona_id"`
			Generado string          `json:"tablero_generado_at"`
		}
		require.NoError(t, json.Unmarshal(out, &m4), "%s", out)
		t.Logf("M4 %s zona=%d ventas=%d aplican=%d a_mano=%v tablero=%v piezas=%v hipotesis=%v cuadra=%v",
			uid, m4.ZonaID, m4.Ventas, m4.Aplican, m4.AMano, m4.Tablero, m4.Piezas, m4.Hipotes, m4.Cuadra)
		for k, ok := range m4.Cuadra {
			require.True(t, ok, "M4 %s: %s no cuadra", uid, k)
		}
	}
	t.Logf("salida en %s", salida)
}
