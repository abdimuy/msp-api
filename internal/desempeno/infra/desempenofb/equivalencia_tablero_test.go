//nolint:misspell // vocabulario español por convención del proyecto.
package desempenofb_test

// Arnés de EQUIVALENCIA del módulo desempeno contra el Firebird de
// desarrollo (datos reales). Graba la salida completa de las consultas del
// servicio (tablero hoy y semana, jornada, actividad paginada completa y
// cuentas) para todas las zonas reales y un conjunto de usuarios sintéticos, y
// la compara campo por campo contra una grabación previa.
//
// Uso (CLAUDE.md §8: la grabación se hace con el código ANTERIOR al cambio):
//
//	EQUIV_GRABAR=/ruta/fuera/del/repo/antes.json   go test -run TestEquivalenciaDesempeno ...
//	EQUIV_COMPARAR=/ruta/fuera/del/repo/antes.json go test -run TestEquivalenciaDesempeno ...
//
// Con EQUIV_SOLO=tablero solo se calculan y comparan los dos casos del
// tablero (minutos en vez de cuarenta).
//
// La grabación contiene nombres de clientes de la base de desarrollo: va
// SIEMPRE fuera del repositorio. Sin ninguna de las dos variables la prueba se
// salta (CI corre sin FB_DATABASE).
//
// Contrato 2.2 (pulido 2, Tarea 14; E-INF-018, E-INF-019, E-INF-020): la
// comparación contra una grabación de e1762f5 aplica, a las DOS grabaciones y
// por nombre, sólo las diferencias que el plan permite, y cuenta cuántas veces
// actuó cada una (nada se silencia en bloque):
//
//   - campos v2.2 (camposV22): existen en los structs de app y v2.1 no los
//     serializa; se quitan. La grabación anterior no puede traer ninguno (se
//     exige). EQUIV_SIN_PROYECCION=1 la apaga (control positivo).
//   - EQUIV_PCT_ESPERADO_CERO=1: Pct = null en todo objeto con Esperado = 0
//     (E-INF-019).
//   - EQUIV_ZONAS_EXCLUIDAS=23301[,…]: el servicio de ahora se arma con esas
//     zonas excluidas (D20) y en la grabación anterior se quitan sus filas del
//     tablero y cada caso por usuario de esas zonas pasa a ser el 409
//     desempeno_zona_excluida.
//
// EQUIV_DESPUES=/ruta/despues.json compara contra una grabación de ahora ya
// hecha (EQUIV_GRABAR con el código actual) en vez de recalcularla: sirve para
// los controles positivos sin volver a leer la base.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	desempenoclients "github.com/abdimuy/msp-api/internal/desempeno/infra/clients"
	"github.com/abdimuy/msp-api/internal/desempeno/infra/desempenofb"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/rutas"
	rutasapp "github.com/abdimuy/msp-api/internal/rutas/app"
	"github.com/abdimuy/msp-api/internal/rutas/infra/rutasfb"
)

// equivAhora: último día denso de la base de desarrollo (18-feb-2026 20:00
// CDMX), el mismo reloj que la medición del tablero.
var equivAhora = time.Date(2026, 2, 19, 2, 0, 0, 0, time.UTC)

type relojEquiv struct{ t time.Time }

func (r relojEquiv) Now() time.Time { return r.t }

// lectorSintetico es el lector de rutas real con la lista de usuarios
// reemplazada por la sintética (sin Firestore). Embebe *rutasapp.Service:
// cualquier otro método del contrato (incluido uno por lote) es el real.
type lectorSintetico struct {
	*rutasapp.Service
	us []rutas.UsuarioCobrador
}

func (l lectorSintetico) UsuariosCobradores(context.Context) ([]rutas.UsuarioCobrador, error) {
	return l.us, nil
}

type registrador struct {
	uid string
	cob int
}

// zonasYRegistradores: todas las zonas con ventas y, por zona, el uid de app
// que más pagos capturó y el COBRADOR_ID que más visitas registró en los 30
// días previos a equivAhora.
func zonasYRegistradores(t *testing.T, pool *firebird.Pool) ([]int, map[int]registrador, map[int]int) {
	t.Helper()
	ctx := context.Background()
	desde, hasta := firebird.ToWallClock(equivAhora.Add(-30*24*time.Hour)), firebird.ToWallClock(equivAhora)
	var zonas []int
	rows, err := pool.QueryContext(ctx, `SELECT DISTINCT ZONA_CLIENTE_ID FROM MSP_SALDOS_VENTAS
		WHERE ZONA_CLIENTE_ID IS NOT NULL ORDER BY 1`)
	require.NoError(t, err)
	for rows.Next() {
		var z int
		require.NoError(t, rows.Scan(&z))
		zonas = append(zonas, z)
	}
	require.NoError(t, rows.Err())
	_ = rows.Close()

	porUID := map[int]registrador{}
	rows, err = pool.QueryContext(ctx, `
SELECT s.ZONA_CLIENTE_ID, u.FIREBASE_UID, pr.COBRADOR_ID, COUNT(*)
FROM MSP_PAGOS_RECIBIDOS pr
JOIN MSP_SALDOS_VENTAS s ON s.DOCTO_CC_ID = pr.CARGO_DOCTO_CC_ID
JOIN MSP_USUARIOS u ON u.ID = pr.CREATED_BY
WHERE pr.FECHA >= ? AND pr.FECHA <= ? AND u.FIREBASE_UID IS NOT NULL
GROUP BY 1, 2, 3 ORDER BY 4 DESC, 2`, desde, hasta)
	require.NoError(t, err)
	for rows.Next() {
		var z, n int
		var uid string
		var cob *int
		require.NoError(t, rows.Scan(&z, &uid, &cob, &n))
		if _, ok := porUID[z]; ok {
			continue
		}
		r := registrador{uid: strings.TrimSpace(uid)}
		if cob != nil {
			r.cob = *cob
		}
		porUID[z] = r
	}
	require.NoError(t, rows.Err())
	_ = rows.Close()

	porCob := map[int]int{}
	rows, err = pool.QueryContext(ctx, `
SELECT ZONA_CLIENTE_ID, COBRADOR_ID, COUNT(*) FROM MSP_VISITAS
WHERE FECHA >= ? AND FECHA <= ? GROUP BY 1, 2 ORDER BY 3 DESC, 2`, desde, hasta)
	require.NoError(t, err)
	for rows.Next() {
		var z, cob, n int
		require.NoError(t, rows.Scan(&z, &cob, &n))
		if _, ok := porCob[z]; !ok {
			porCob[z] = cob
		}
	}
	require.NoError(t, rows.Err())
	_ = rows.Close()
	return zonas, porUID, porCob
}

// usuariosEquivalencia arma varios usuarios por zona con inicios distintos:
//   - a: uid real de app (si la zona tiene) con su COBRADOR_ID, inicio hace 6 días;
//   - b: COBRADOR_ID de visitas, inicio hace 2 días a medianoche;
//   - c: mismo COBRADOR_ID que b (lo comparten, D-API-4), inicio HOY a las 10:00;
//   - d: (una de cada tres zonas) inicio hace 30 días;
//   - e: (una de cada cinco) mismo inicio que a, para compartir semana;
//
// más tres sin configurar (sin zona, sin inicio, inicio futuro).
func usuariosEquivalencia(zonas []int, porUID map[int]registrador, porCob map[int]int, nombres map[int]string) []rutas.UsuarioCobrador {
	loc := firebird.BusinessTZ()
	hoy := equivAhora.In(loc)
	medianoche := time.Date(hoy.Year(), hoy.Month(), hoy.Day(), 0, 0, 0, 0, loc)
	ptr := func(t time.Time) *time.Time { u := t.UTC(); return &u }
	var us []rutas.UsuarioCobrador
	add := func(uid string, cob, zona int, ini *time.Time) {
		us = append(us, rutas.UsuarioCobrador{
			UID: uid, Nombre: "Cobrador " + uid, Email: uid + "@muebleriamsp.mx",
			CobradorID: cob, ZonaID: zona, ZonaNombre: nombres[zona], InicioSemana: ini,
		})
	}
	for i, z := range zonas {
		ra := porUID[z]
		uidA := ra.uid
		if uidA == "" {
			uidA = fmt.Sprintf("equiv-a-%d", z)
		}
		cobA := ra.cob
		if cobA <= 0 {
			cobA = 800000 + z
		}
		add(uidA, cobA, z, ptr(equivAhora.Add(-6*24*time.Hour)))
		cobB := porCob[z]
		if cobB <= 0 {
			cobB = 900000 + z
		}
		add(fmt.Sprintf("equiv-b-%d", z), cobB, z, ptr(medianoche.AddDate(0, 0, -2)))
		add(fmt.Sprintf("equiv-c-%d", z), cobB, z, ptr(medianoche.Add(10*time.Hour)))
		if i%3 == 0 {
			add(fmt.Sprintf("equiv-d-%d", z), 700000+z, z, ptr(equivAhora.Add(-30*24*time.Hour)))
		}
		if i%5 == 0 {
			add(fmt.Sprintf("equiv-e-%d", z), 600000+z, z, ptr(equivAhora.Add(-6*24*time.Hour)))
		}
	}
	add("equiv-sin-zona", 1, 0, ptr(equivAhora.Add(-6*24*time.Hour)))
	add("equiv-sin-inicio", 2, zonas[0], nil)
	add("equiv-inicio-futuro", 3, zonas[0], ptr(equivAhora.Add(24*time.Hour)))
	return us
}

// grabacion junta la salida de cada caso, serializada.
type grabacion map[string]string

func (g grabacion) poner(t *testing.T, nombre string, v any, err error) {
	t.Helper()
	if err != nil {
		g[nombre] = "ERROR: " + err.Error()
		return
	}
	b, jerr := json.MarshalIndent(v, "", " ")
	require.NoError(t, jerr, nombre)
	g[nombre] = string(b)
}

// actividadCompleta recorre todas las páginas de una consulta de actividad.
func actividadCompleta(ctx context.Context, svc *desempenoapp.Service, uid string, in desempenoapp.FiltroActividadInput,
) ([]desempenoapp.PaginaActividad, error) {
	var paginas []desempenoapp.PaginaActividad
	for range 1000 {
		p, err := svc.Actividad(ctx, uid, in)
		if err != nil {
			return paginas, err
		}
		paginas = append(paginas, p)
		if p.SiguienteCursor == "" {
			return paginas, nil
		}
		in.Cursor = p.SiguienteCursor
	}
	return paginas, errors.New("más de 1000 páginas")
}

func grabarTodo(t *testing.T, svc *desempenoapp.Service, us []rutas.UsuarioCobrador) grabacion {
	t.Helper()
	ctx := context.Background()
	g := grabacion{}
	for _, periodo := range []string{"hoy", "semana"} {
		tab, err := svc.Tablero(ctx, desempenoapp.TableroInput{Periodo: periodo})
		g.poner(t, "tablero/"+periodo, tab, err)
	}
	if os.Getenv("EQUIV_SOLO") == "tablero" {
		return g
	}
	zonasVistas := map[int]int{}
	for _, u := range us {
		uid := u.UID
		for _, fecha := range []string{"", "2026-02-16"} {
			j, err := svc.Jornada(ctx, uid, desempenoapp.JornadaInput{Fecha: fecha})
			g.poner(t, "jornada/"+uid+"/"+fecha, j, err)
		}
		cs, err := svc.Cuentas(ctx, uid, desempenoapp.CuentasInput{})
		g.poner(t, "cuentas/"+uid, cs, err)
		cs, err = svc.Cuentas(ctx, uid, desempenoapp.CuentasInput{Segmento: "sin_nada", Orden: "saldo", Dir: "desc"})
		g.poner(t, "cuentas-sin-nada/"+uid, cs, err)

		// Actividad: la consulta por omisión completa para el primer usuario de
		// cada zona; todos los órdenes y algunos filtros para las tres primeras.
		n := zonasVistas[u.ZonaID]
		zonasVistas[u.ZonaID]++
		if n > 0 {
			continue
		}
		pags, err := actividadCompleta(ctx, svc, uid, desempenoapp.FiltroActividadInput{})
		g.poner(t, "actividad/"+uid+"/omision", pags, err)
		if len(zonasVistas) > 3 {
			continue
		}
		for _, orden := range []string{"hora", "cliente", "monto", "tipo", "registrado_por"} {
			for _, dir := range []string{"asc", "desc"} {
				pags, err := actividadCompleta(ctx, svc, uid, desempenoapp.FiltroActividadInput{Orden: orden, Dir: dir, Limit: "150"})
				g.poner(t, "actividad/"+uid+"/"+orden+"-"+dir, pags, err)
			}
		}
		for nombre, f := range map[string]desempenoapp.FiltroActividadInput{
			"visitas":   {Tipos: []string{"visita"}, Limit: "25"},
			"oficina":   {RegistradoPor: []string{"oficina"}, Orden: "monto"},
			"q":         {Q: "ma", Orden: "cliente", Dir: "asc", Limit: "20"},
			"fotos-gps": {ConFotos: "true", ConGPS: "true"},
			"monto":     {MontoMin: "100", MontoMax: "500", FormasCobro: []string{"efectivo", "transferencia"}},
			"rango":     {Desde: "2026-01-20T06:00:00Z", Hasta: "2026-02-10T06:00:00Z", Limit: "500"},
		} {
			pags, err := actividadCompleta(ctx, svc, uid, f)
			g.poner(t, "actividad/"+uid+"/filtro-"+nombre, pags, err)
		}
	}
	return g
}

func armarEquivalencia(t *testing.T) (*desempenoapp.Service, []rutas.UsuarioCobrador) {
	t.Helper()
	pool := fbtestutil.NewTestFirebirdPool(t)
	zonas, porUID, porCob := zonasYRegistradores(t, pool)
	rs, err := rutasfb.NewRutasRepo(pool).ListarRutas(context.Background())
	require.NoError(t, err)
	nombres := map[int]string{}
	for _, r := range rs {
		nombres[r.ZonaID] = r.ZonaNombre
	}
	us := usuariosEquivalencia(zonas, porUID, porCob, nombres)
	rutasSvc := rutasapp.NewService(rutasfb.NewRutasRepo(pool), rutasfb.NewCobranzaRepo(pool), nil)
	lector := lectorSintetico{Service: rutasSvc, us: us}
	excluidas := zonasExcluidasEquiv(t)
	svc := desempenoapp.NewService(desempenoclients.NewRutasUsuariosClient(lector),
		desempenofb.NewActividadesRepo(pool), desempenofb.NewCuentasRepo(pool),
		relojEquiv{equivAhora}, firebird.BusinessTZ(), desempenoapp.ConZonasExcluidas(excluidas))
	t.Logf("equivalencia: %d zonas, %d usuarios, zonas excluidas %v", len(zonas), len(us), excluidas)
	return svc, us
}

// zonasFijas es outbound.ZonasExcluidas con un conjunto fijo: el arnés no
// escribe en MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS (base de desarrollo compartida).
type zonasFijas map[int]bool

func (z zonasFijas) ZonasExcluidas(context.Context) (map[int]bool, error) {
	out := make(map[int]bool, len(z))
	for k := range z {
		out[k] = true
	}
	return out, nil
}

// zonasExcluidasEquiv lee EQUIV_ZONAS_EXCLUIDAS ("23301" o "23301,71190").
func zonasExcluidasEquiv(t *testing.T) zonasFijas {
	t.Helper()
	out := zonasFijas{}
	for _, p := range strings.Split(os.Getenv("EQUIV_ZONAS_EXCLUIDAS"), ",") {
		if p = strings.TrimSpace(p); p == "" {
			continue
		}
		var z int
		_, err := fmt.Sscanf(p, "%d", &z)
		require.NoError(t, err, "EQUIV_ZONAS_EXCLUIDAS")
		out[z] = true
	}
	return out
}

//nolint:paralleltest // recorre la base compartida de punta a punta; no se mezcla con otras.
func TestEquivalenciaDesempeno(t *testing.T) {
	grabar, comparar := os.Getenv("EQUIV_GRABAR"), os.Getenv("EQUIV_COMPARAR")
	if grabar == "" && comparar == "" {
		t.Skip("EQUIV_GRABAR / EQUIV_COMPARAR no definidos")
	}
	requireFBEnv(t)
	svc, us := armarEquivalencia(t)
	var g grabacion
	if despues := os.Getenv("EQUIV_DESPUES"); despues != "" && grabar == "" {
		g = leerGrabacion(t, despues)
		t.Logf("%d casos leídos de EQUIV_DESPUES (no se recalculan)", len(g))
	} else {
		t0 := time.Now()
		g = grabarTodo(t, svc, us)
		t.Logf("%d casos en %v", len(g), time.Since(t0).Round(time.Millisecond))
	}
	if grabar != "" {
		b, err := json.Marshal(g)
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(grabar, b, 0o600))
		return
	}
	antes := leerGrabacion(t, comparar)
	if solo := os.Getenv("EQUIV_SOLO"); solo != "" {
		// Corrida corta (solo el tablero), p. ej. para el control positivo.
		for _, gr := range []grabacion{antes, g} {
			for k := range gr {
				if !strings.HasPrefix(k, solo+"/") {
					delete(gr, k)
				}
			}
		}
	}
	n := normalizacionDeEntorno(t, us)
	compararNormalizadas(t, n, antes, g)
}

// informe es lo que la comparación usa de *testing.T; la prueba sintética lo
// sustituye para ver qué reportaría sin fallar ella misma.
type informe interface {
	Helper()
	Errorf(format string, args ...any)
	Logf(format string, args ...any)
	FailNow()
}

// compararNormalizadas aplica a las dos grabaciones sólo las diferencias
// permitidas y exige que queden iguales.
func compararNormalizadas(t informe, n normalizacion, antes, despues grabacion) {
	t.Helper()
	antesN, ca := n.aplicar(t, antes, true)
	despuesN, cd := n.aplicar(t, despues, false)
	// La grabación de e1762f5 no puede traer ninguna clave v2.2: si la
	// trajera, quitarla escondería un dato que v2.1 sí servía.
	require.Empty(t, ca.camposQuitados, "la grabación anterior trae claves que se tratan como v2.2")
	t.Logf("diferencias permitidas, antes: %s", ca)
	t.Logf("diferencias permitidas, después: %s", cd)
	// E-INF-019: el Pct no nulo con esperado 0 sólo se permite en la grabación
	// anterior (zona 23301 en e1762f5); el código actual ya debe dar null. Sin
	// esto, anular en las dos escondería una regresión.
	if cd.pctAnulados != 0 {
		t.Errorf("la grabación actual trae %d Pct no nulos con esperado 0 (E-INF-019)", cd.pctAnulados)
	}
	compararGrabaciones(t, antesN, despuesN)
}

func leerGrabacion(t *testing.T, ruta string) grabacion {
	t.Helper()
	b, err := os.ReadFile(ruta)
	require.NoError(t, err)
	var g grabacion
	require.NoError(t, json.Unmarshal(b, &g))
	return g
}

// camposV22 existen en los structs de app desde el contrato 2.2 y no se
// serializan en v2.1: se quitan para comparar v2.1 contra la grabación de
// e1762f5. Tablero: Hoy, Contrato, Eje; fila: PorColumna, PromedioDiario,
// SemanaVencida, UltimoMovimiento; cuentas: Columnas, Contrato y, por venta,
// Columna; jornada: Hoy, Eje, Horario, Contrato. Que v2.1 no los serializa lo
// amarran los golden v2.1 de desempenohttp, no este arnés.
var camposV22 = map[string]bool{
	"Hoy": true, "Contrato": true, "Eje": true, "PorColumna": true, "PromedioDiario": true,
	"SemanaVencida": true, "UltimoMovimiento": true, "Columna": true, "Columnas": true, "Horario": true,
}

// quitarClaves borra recursivamente las claves de un JSON decodificado y
// cuenta cuántas veces quitó cada una.
func quitarClaves(v any, claves map[string]bool, cuenta map[string]int) any {
	switch x := v.(type) {
	case map[string]any:
		for k := range x {
			if claves[k] {
				delete(x, k)
				cuenta[k]++
				continue
			}
			x[k] = quitarClaves(x[k], claves, cuenta)
		}
	case []any:
		for i := range x {
			x[i] = quitarClaves(x[i], claves, cuenta)
		}
	}
	return v
}

// pctNuloSinEsperado pone Pct = null en todo objeto con Esperado = 0
// (E-INF-019) y cuenta los que tenían un Pct no nulo.
func pctNuloSinEsperado(v any, cambiados *int) {
	switch x := v.(type) {
	case map[string]any:
		if p, ok := x["Pct"]; ok && esperadoCero(x["Esperado"]) {
			if p != nil {
				*cambiados++
			}
			x["Pct"] = nil
		}
		for _, h := range x {
			pctNuloSinEsperado(h, cambiados)
		}
	case []any:
		for _, h := range x {
			pctNuloSinEsperado(h, cambiados)
		}
	}
}

func esperadoCero(v any) bool {
	e, ok := v.(string)
	if !ok {
		return false
	}
	d, err := decimal.NewFromString(e)
	return err == nil && d.IsZero()
}

type normalizacion struct {
	proyectar bool
	pctCero   bool
	excluidas map[int]bool
	zonaDe    map[string]int
}

type cuentaNormalizacion struct {
	camposQuitados map[string]int
	pctAnulados    int
	filasExcluidas int
	casosExcluidos int
}

func (c cuentaNormalizacion) String() string {
	ks := make([]string, 0, len(c.camposQuitados))
	for k := range c.camposQuitados {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	partes := make([]string, 0, len(ks))
	for _, k := range ks {
		partes = append(partes, fmt.Sprintf("%s=%d", k, c.camposQuitados[k]))
	}
	return fmt.Sprintf("campos v2.2 quitados {%s}; pct anulado con esperado 0: %d; "+
		"filas de zonas excluidas quitadas: %d; casos por usuario pasados a zona excluida: %d",
		strings.Join(partes, " "), c.pctAnulados, c.filasExcluidas, c.casosExcluidos)
}

func normalizacionDeEntorno(t *testing.T, us []rutas.UsuarioCobrador) normalizacion {
	t.Helper()
	n := normalizacion{
		proyectar: os.Getenv("EQUIV_SIN_PROYECCION") == "",
		pctCero:   os.Getenv("EQUIV_PCT_ESPERADO_CERO") != "",
		excluidas: zonasExcluidasEquiv(t),
		zonaDe:    map[string]int{},
	}
	for _, u := range us {
		n.zonaDe[u.UID] = u.ZonaID
	}
	return n
}

// aplicar devuelve una copia normalizada de g. Las zonas excluidas sólo se
// aplican a la grabación anterior (esAntes): la de ahora ya las trae.
func (n normalizacion) aplicar(t informe, g grabacion, esAntes bool) (grabacion, cuentaNormalizacion) {
	t.Helper()
	c := cuentaNormalizacion{camposQuitados: map[string]int{}}
	out := make(grabacion, len(g))
	errZona := "ERROR: " + domain.ErrZonaExcluida.Error()
	for k, v := range g {
		partes := strings.Split(k, "/")
		if esAntes && len(n.excluidas) > 0 && partes[0] != "tablero" && len(partes) > 1 &&
			n.excluidas[n.zonaDe[partes[1]]] {
			out[k] = errZona
			c.casosExcluidos++
			continue
		}
		if strings.HasPrefix(v, "ERROR:") {
			out[k] = v
			continue
		}
		dec := json.NewDecoder(strings.NewReader(v))
		dec.UseNumber()
		var x any
		require.NoError(t, dec.Decode(&x), k)
		if esAntes && len(n.excluidas) > 0 && partes[0] == "tablero" {
			c.filasExcluidas += n.quitarFilasExcluidas(x)
		}
		if n.proyectar {
			x = quitarClaves(x, camposV22, c.camposQuitados)
		}
		if n.pctCero {
			pctNuloSinEsperado(x, &c.pctAnulados)
		}
		b, err := json.MarshalIndent(x, "", " ")
		require.NoError(t, err, k)
		out[k] = string(b)
	}
	return out, c
}

// zonaDeFila es Filas[i].Usuario.ZonaID de un tablero decodificado (0 si no hay).
func zonaDeFila(f any) int {
	fm, _ := f.(map[string]any)
	u, _ := fm["Usuario"].(map[string]any)
	num, _ := u["ZonaID"].(json.Number)
	i, err := num.Int64()
	if err != nil {
		return 0
	}
	return int(i)
}

func (n normalizacion) quitarFilasExcluidas(tablero any) int {
	m, ok := tablero.(map[string]any)
	if !ok {
		return 0
	}
	filas, ok := m["Filas"].([]any)
	if !ok {
		return 0
	}
	quedan := make([]any, 0, len(filas))
	for _, f := range filas {
		if z := zonaDeFila(f); z > 0 && n.excluidas[z] {
			continue
		}
		quedan = append(quedan, f)
	}
	m["Filas"] = quedan
	return len(filas) - len(quedan)
}

// compararGrabaciones falla ante cualquier caso faltante, sobrante o con una
// sola línea distinta, y muestra la primera diferencia de cada caso.
func compararGrabaciones(t informe, antes, despues grabacion) {
	t.Helper()
	nombres := map[string]bool{}
	for k := range antes {
		nombres[k] = true
	}
	for k := range despues {
		nombres[k] = true
	}
	orden := make([]string, 0, len(nombres))
	for k := range nombres {
		orden = append(orden, k)
	}
	sort.Strings(orden)
	diferentes, lineas, errores := 0, 0, 0
	for _, k := range orden {
		a, okA := antes[k]
		d, okD := despues[k]
		switch {
		case !okA:
			t.Errorf("caso nuevo que no estaba en la grabación: %s", k)
			diferentes++
			continue
		case !okD:
			t.Errorf("caso de la grabación que ya no sale: %s", k)
			diferentes++
			continue
		}
		if strings.HasPrefix(a, "ERROR:") {
			errores++
		}
		la, ld := strings.Split(a, "\n"), strings.Split(d, "\n")
		lineas += len(la)
		if a == d {
			continue
		}
		diferentes++
		for i := 0; i < len(la) || i < len(ld); i++ {
			var x, y string
			if i < len(la) {
				x = la[i]
			}
			if i < len(ld) {
				y = ld[i]
			}
			if x != y {
				desde := max(0, i-6)
				t.Errorf("%s difiere en la línea %d:\n  antes:   %q\n  después: %q\n  contexto antes:\n%s",
					k, i+1, x, y, strings.Join(la[desde:min(len(la), i+1)], "\n"))
				break
			}
		}
	}
	t.Logf("comparados %d casos (%d líneas de JSON, %d casos que son error esperado); %d diferentes",
		len(orden), lineas, errores, diferentes)
}

// columnaDeLaTabla es la tabla D18 del spec §3.1 escrita aquí a propósito, sin
// llamar a domain.ColumnaDe (E-INF-018): pagado y parcial → pagados; diferido
// con promesa posterior a hoy → no paga; todo lo demás → por visitar.
func columnaDeLaTabla(trato domain.Trato, fechaPromesa *domain.Fecha, hoy domain.Fecha) domain.Columna {
	switch trato { //nolint:exhaustive // la tabla nombra sólo los tratos con regla; el resto va a por visitar.
	case domain.TratoPagado, domain.TratoParcial:
		return domain.ColumnaPagados
	case domain.TratoDiferido:
		if fechaPromesa != nil && fechaPromesa.Despues(hoy) {
			return domain.ColumnaNoPaga
		}
	}
	return domain.ColumnaPorVisitar
}

// transicionesPermitidas son las de la tabla del spec §3.1 (segmento v2.1 →
// columna v2.2). "null" es una cuenta sin segmento v2.1. Si el servidor llega
// a tener fecha de promesa (hoy no: E-INF-018), despues → no_paga se agrega
// aquí con su evidencia.
var transicionesPermitidas = map[string]bool{
	"sin_visitar→por_visitar": true, "volver→por_visitar": true, "despues→por_visitar": true,
	"pagados→pagados": true, "null→por_visitar": true,
}

// semanaVencidaEquiv decide "vencida" sin domain.SemanaVencidaEn: más de 14
// días entre el inicio y el ahora del arnés (D19).
func semanaVencidaEquiv(u rutas.UsuarioCobrador) bool {
	return u.InicioSemana != nil && equivAhora.Sub(*u.InicioSemana) > 14*24*time.Hour
}

// jsonSin serializa v sin las claves dadas (para comparar "todo lo común").
func jsonSin(t *testing.T, v any, claves map[string]bool) string {
	t.Helper()
	b, err := json.Marshal(v)
	require.NoError(t, err)
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	var x any
	require.NoError(t, dec.Decode(&x))
	b, err = json.MarshalIndent(quitarClaves(x, claves, map[string]int{}), "", " ")
	require.NoError(t, err)
	return string(b)
}

// porHoraEn deja las horas de [desde, hasta).
func porHoraEn(ph []domain.Hora, desde, hasta int) []domain.Hora {
	out := []domain.Hora{}
	for _, h := range ph {
		if h.Hora >= desde && h.Hora < hasta {
			out = append(out, h)
		}
	}
	return out
}

// mismasLineas exige el mismo día y las mismas horas 7..19 (las de v2.1) en
// cada línea; devuelve cuántas líneas v2.2 traen horas fuera de 7..19 (eje
// ampliado, D21).
func mismasLineas(t *testing.T, caso string, l21, l22 []domain.LineaDelDia) int {
	t.Helper()
	require.Len(t, l22, len(l21), caso)
	ampliadas := 0
	for i := range l21 {
		require.Equal(t, l21[i].Dia.String(), l22[i].Dia.String(), caso)
		require.Equal(t, l21[i].PorHora, porHoraEn(l22[i].PorHora, domain.PrimeraHoraDelDia, domain.UltimaHoraDelDia+1), caso)
		if len(l22[i].PorHora) != len(porHoraEn(l22[i].PorHora, domain.PrimeraHoraDelDia, domain.UltimaHoraDelDia+1)) {
			ampliadas++
		}
	}
	return ampliadas
}

// TestEquivalenciaColumnasV22 (spec §8.3-3; E-INF-018, E-INF-020) compara,
// con el código ACTUAL y la misma base, lo que sirve v2.1 contra lo que sirve
// v2.2 para cada usuario sintético del arnés, y enumera cada diferencia que el
// diseño permite:
//
//   - cuentas: mismas ventas y, por venta, mismos Cuenta (saldo, parcialidad…),
//     Resultado (estado, abono de la ventana…), Trato, Etiqueta, Detalle,
//     UltimaActividad, NumAtrasos y Nueva; Columna = columnaDeLaTabla; conteos
//     por columna que suman el total. Semana vencida: 409 sólo en v2.2 (DA-2).
//   - tablero hoy y semana, fila no vencida: todo lo común igual salvo PorHora
//     fuera de 7..19 (eje), UltimoMovimiento y PromedioDiario (sólo v2.2);
//     PorColumna con las dos sumas del contrato. Fila vencida: vacía y marcada
//     sólo en v2.2 (E-INF-020).
//   - ficha (sólo v2.2): la fila de la ficha es la del tablero salvo
//     UltimoMovimiento (92 d contra 7 d) y el eje; dias_navegables del inicio a
//     hoy, y [] (no null) con semana vencida.
//   - jornada: igual salvo PorHora fuera de 7..19 y los campos v2.2.
//
// Imprime la matriz segmento v2.1 → columna v2.2. Se salta sin EQUIV_COLUMNAS=1.
//
//nolint:paralleltest,gocognit,gocyclo,cyclop,funlen,maintidx // recorre la base compartida; un solo recorrido con todas las comparaciones.
func TestEquivalenciaColumnasV22(t *testing.T) {
	if os.Getenv("EQUIV_COLUMNAS") == "" {
		t.Skip("EQUIV_COLUMNAS no definido")
	}
	requireFBEnv(t)
	svc, us := armarEquivalencia(t)
	ctx := context.Background()
	loc := firebird.BusinessTZ()
	hoy := domain.DiaDe(equivAhora, loc)

	// Cuentas.
	matriz := map[string]int{}
	ventas, vencidasCuentas, mismosErrores := 0, 0, 0
	for _, u := range us {
		v21, err21 := svc.Cuentas(ctx, u.UID, desempenoapp.CuentasInput{})
		v22, err22 := svc.Cuentas(ctx, u.UID, desempenoapp.CuentasInput{Contrato: "2.2"})
		if err21 != nil {
			require.Error(t, err22, u.UID)
			require.Equal(t, err21.Error(), err22.Error(), u.UID)
			mismosErrores++
			continue
		}
		if semanaVencidaEquiv(u) {
			require.ErrorIs(t, err22, domain.ErrUsuarioSemanaVencida, u.UID)
			vencidasCuentas++
			continue
		}
		require.NoError(t, err22, u.UID)
		require.Len(t, v22.Cuentas, len(v21.Cuentas), u.UID)
		require.Equal(t, v21.InicioSemana, v22.InicioSemana, u.UID)
		porVenta := make(map[int]desempenoapp.CuentaVista, len(v22.Cuentas))
		for _, c := range v22.Cuentas {
			porVenta[c.Cuenta.VentaID] = c
		}
		for _, a := range v21.Cuentas {
			caso := fmt.Sprintf("%s venta %d", u.UID, a.Cuenta.VentaID)
			b, ok := porVenta[a.Cuenta.VentaID]
			require.True(t, ok, caso)
			require.Equal(t, a.Cuenta, b.Cuenta, caso)
			require.Equal(t, a.Resultado, b.Resultado, caso)
			require.Equal(t, a.Trato, b.Trato, caso)
			require.Equal(t, a.Etiqueta, b.Etiqueta, caso)
			require.Equal(t, a.Detalle, b.Detalle, caso)
			require.Equal(t, a.UltimaActividad, b.UltimaActividad, caso)
			require.Equal(t, a.NumAtrasos, b.NumAtrasos, caso)
			require.Equal(t, a.Nueva, b.Nueva, caso)
			require.Equal(t, columnaDeLaTabla(a.Trato, a.Resultado.FechaPromesa, hoy), b.Columna,
				"%s: trato %s", caso, a.Trato)
			seg := "null"
			if a.Segmento != nil {
				seg = string(*a.Segmento)
			}
			matriz[seg+"→"+string(b.Columna)]++
			ventas++
		}
		col := v22.Columnas
		require.Equal(t, col.Total, col.PorVisitar+col.NoPaga+col.Pagados, u.UID)
		require.Equal(t, v21.Conteos.Total, col.Total, u.UID)
		require.Equal(t, v21.Conteos.SinNada, col.SinNada, u.UID)
	}
	claves := make([]string, 0, len(matriz))
	for k := range matriz {
		claves = append(claves, k)
	}
	sort.Strings(claves)
	for _, k := range claves {
		t.Logf("matriz segmento v2.1 → columna v2.2: %-26s %d", k, matriz[k])
		require.True(t, transicionesPermitidas[k], "transición fuera de la tabla del spec §3.1: %s", k)
	}
	t.Logf("cuentas: %d ventas comparadas; %d usuarios con semana vencida (409 sólo en v2.2); "+
		"%d usuarios con el mismo error en las dos", ventas, vencidasCuentas, mismosErrores)
	require.Positive(t, ventas)
	require.Positive(t, vencidasCuentas, "el arnés debe traer usuarios vencidos (equiv-d-*)")

	// Tablero, hoy y semana.
	sinComunes := map[string]bool{"PorHora": true, "UltimoMovimiento": true, "PromedioDiario": true}
	filasV22 := map[string]desempenoapp.FilaTablero{}
	for _, periodo := range []string{"hoy", "semana"} {
		t21, err := svc.Tablero(ctx, desempenoapp.TableroInput{Periodo: periodo})
		require.NoError(t, err)
		t22, err := svc.Tablero(ctx, desempenoapp.TableroInput{Periodo: periodo, Contrato: "2.2"})
		require.NoError(t, err)
		require.Len(t, t22.Filas, len(t21.Filas), periodo)
		por22 := map[string]desempenoapp.FilaTablero{}
		for _, f := range t22.Filas {
			por22[f.Usuario.UID] = f
		}
		vencidas, comparadas, ampliadas, conPromedio := 0, 0, 0, 0
		for _, a := range t21.Filas {
			caso := periodo + "/" + a.Usuario.UID
			b, ok := por22[a.Usuario.UID]
			require.True(t, ok, caso)
			require.Nil(t, a.UltimoMovimiento, caso)
			require.Nil(t, a.PromedioDiario, caso)
			require.False(t, a.SemanaVencida, caso)
			u := rutas.UsuarioCobrador{InicioSemana: a.Usuario.InicioSemana}
			if a.Configurado && semanaVencidaEquiv(u) {
				require.True(t, b.Configurado, caso)
				require.True(t, b.SemanaVencida, caso)
				require.Empty(t, b.Lineas, caso)
				require.Zero(t, b.CoberturaTotal, caso)
				require.Zero(t, b.Pagos.N, caso)
				require.Zero(t, b.Visitas, caso)
				vencidas++
				continue
			}
			require.False(t, b.SemanaVencida, caso)
			require.Equal(t, jsonSin(t, a, sinComunes), jsonSin(t, b, sinComunes), caso)
			ampliadas += mismasLineas(t, caso, a.Lineas, b.Lineas)
			pc := b.PorColumna
			require.Equal(t, b.CoberturaTotal, pc.PorVisitar+pc.NoPaga+pc.Pagados, caso)
			require.Equal(t, b.CoberturaTotal-b.CoberturaConAlgo, pc.SinNada, caso)
			if b.PromedioDiario != nil {
				conPromedio++
			}
			comparadas++
		}
		if periodo == "semana" {
			for _, f := range t22.Filas {
				filasV22[f.Usuario.UID] = f
			}
		}
		t.Logf("tablero %s: %d filas iguales en lo común, %d vencidas vacías sólo en v2.2, "+
			"%d líneas con eje ampliado, %d con promedio_diario; eje v2.2 %d–%d",
			periodo, comparadas, vencidas, ampliadas, conPromedio, t22.Eje.DesdeHora, t22.Eje.HastaHora)
		require.Positive(t, comparadas, periodo)
		require.Positive(t, vencidas, periodo)
	}

	// Ficha (sólo v2.2) contra la fila del tablero v2.2 de semana.
	vencidasFicha, fichas := 0, 0
	for _, u := range us {
		v, err := svc.Usuario(ctx, u.UID, desempenoapp.TableroInput{Periodo: "semana", Contrato: "2.2"})
		require.NoError(t, err, u.UID)
		require.NotNil(t, v.DiasNavegables, u.UID)
		var esperados []string
		if u.InicioSemana != nil && !semanaVencidaEquiv(u) {
			for d := domain.DiaDe(*u.InicioSemana, loc); !d.Despues(hoy); d = d.Siguiente() {
				esperados = append(esperados, d.String())
			}
		}
		obtenidos := make([]string, 0, len(v.DiasNavegables))
		for _, d := range v.DiasNavegables {
			obtenidos = append(obtenidos, d.String())
		}
		require.ElementsMatch(t, esperados, obtenidos, u.UID)
		if semanaVencidaEquiv(u) {
			require.Empty(t, v.DiasNavegables, u.UID)
			vencidasFicha++
		}
		f, ok := filasV22[u.UID]
		require.True(t, ok, u.UID)
		require.Equal(t, jsonSin(t, f, sinComunes), jsonSin(t, v.Fila, sinComunes), u.UID)
		fichas++
	}
	t.Logf("ficha: %d iguales a su fila del tablero (salvo último movimiento y eje); %d vencidas con dias_navegables []",
		fichas, vencidasFicha)
	require.Positive(t, vencidasFicha)

	// Jornada v2.1 contra v2.2.
	jornadas, ampliadasJ, erroresJ := 0, 0, 0
	sinJornada := map[string]bool{"PorHora": true, "Hoy": true, "Eje": true, "Horario": true, "Contrato": true}
	for _, u := range us {
		for _, fecha := range []string{"", "2026-02-16"} {
			caso := u.UID + "/" + fecha
			j21, err21 := svc.Jornada(ctx, u.UID, desempenoapp.JornadaInput{Fecha: fecha})
			j22, err22 := svc.Jornada(ctx, u.UID, desempenoapp.JornadaInput{Fecha: fecha, Contrato: "2.2"})
			if err21 != nil {
				require.Error(t, err22, caso)
				require.Equal(t, err21.Error(), err22.Error(), caso)
				erroresJ++
				continue
			}
			require.NoError(t, err22, caso)
			require.Equal(t, jsonSin(t, j21, sinJornada), jsonSin(t, j22, sinJornada), caso)
			ampliadasJ += mismasLineas(t, caso, []domain.LineaDelDia{j21.Jornada.Linea}, []domain.LineaDelDia{j22.Jornada.Linea})
			jornadas++
		}
	}
	t.Logf("jornada: %d iguales salvo eje, %d con eje ampliado, %d con el mismo error en las dos", jornadas, ampliadasJ, erroresJ)
	require.Positive(t, jornadas)
}

// informeGrabado junta lo que la comparación reportaría.
type informeGrabado struct{ errores []string }

func (*informeGrabado) Helper()             {}
func (*informeGrabado) Logf(string, ...any) {}
func (*informeGrabado) FailNow()            {}
func (r *informeGrabado) Errorf(f string, a ...any) {
	r.errores = append(r.errores, fmt.Sprintf(f, a...))
}

// TestCompararNormalizadas_PctNoNuloConEsperadoCeroEnDespuesFalla_E_INF_019:
// la normalización de E-INF-019 pone Pct = null con esperado 0 en las DOS
// grabaciones, así que sola dejaría pasar un código actual que volviera a
// servir un Pct no nulo con esperado 0 (hueco medido por la compuerta después
// de la Tarea 14). En la grabación anterior sí se permite (zona 23301).
func TestCompararNormalizadas_PctNoNuloConEsperadoCeroEnDespuesFalla_E_INF_019(t *testing.T) {
	t.Parallel()
	conPct := `{"Filas":[{"Cobro":{"Esperado":"0","Pct":"0"}}]}`
	sinPct := `{"Filas":[{"Cobro":{"Esperado":"0","Pct":null}}]}`
	n := normalizacion{proyectar: true, pctCero: true}

	r := &informeGrabado{}
	compararNormalizadas(r, n, grabacion{"tablero/hoy": conPct}, grabacion{"tablero/hoy": conPct})
	require.NotEmpty(t, r.errores, "un Pct no nulo con esperado 0 en la grabación actual debe fallar")

	// Control: el caso permitido (anterior "0", actual null) sigue pasando.
	r = &informeGrabado{}
	compararNormalizadas(r, n, grabacion{"tablero/hoy": conPct}, grabacion{"tablero/hoy": sinPct})
	require.Empty(t, r.errores)
}
