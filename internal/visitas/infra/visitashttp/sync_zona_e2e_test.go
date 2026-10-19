//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/auth"
	authdomain "github.com/abdimuy/msp-api/internal/auth/domain"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Bajada de visitas por zona, de punta a punta por HTTP (P2 Tarea 10) ─────
//
// Todas corren dentro de una transacción de prueba que se revierte
// (fbtestutil.WithTestTransaction o InjectTx + Rollback): los cuatro canales
// leen con RunInReadTx, que se anida en la transacción de la prueba, así que
// ven las filas sembradas sin confirmar nada. El reloj del repo y del servicio
// es fijo: la marca segura (ahora − N) y el desde por omisión son
// deterministas.

const retrasoBajadaE2E = 30 * time.Second

type relojFijoBajada struct{ t time.Time }

func (r relojFijoBajada) Now() time.Time { return r.t }

// probador es lo que usan los ayudantes: *testing.T y *rapid.T.
type probador interface {
	Helper()
	Errorf(format string, args ...any)
	FailNow()
}

type bajadaE2E struct {
	t      probador
	ctx    context.Context //nolint:containedctx // la transacción de prueba viaja en el contexto
	router http.Handler
	q      firebird.Querier
	zona   int
	ahora  time.Time
	upper  time.Time
	desde  time.Time // desde por omisión del servidor
}

func nuevaBajadaE2E(ctx context.Context, tb probador, pool *firebird.Pool, ahora time.Time) *bajadaE2E {
	tb.Helper()
	reloj := relojFijoBajada{t: ahora}
	repo := visitasfb.New(pool, reloj, visitasfb.WithRetrasoBajada(retrasoBajadaE2E))
	loc := firebird.BusinessTZ()
	svc := app.NewService(repo, reloj, app.WithBajada(repo, visitasfb.NewSyncEpochRepoWithTTL(pool, 0), 92, loc))
	cu := auth.CurrentUser{
		ID: uuid.New(), FirebaseUID: "fb-visitas-bajada-e2e", Email: "bajada-e2e@muebleriamsp.mx",
		Nombre: "Bajada E2E", Permisos: []string{string(authdomain.PermCobranzaVerPagos)},
	}
	root := chi.NewRouter()
	root.Route("/v2", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(visitasTxInjector(ctx), planter(cu))
			visitashttp.MountRouter(r, svc)
		})
	})
	return &bajadaE2E{
		t: tb, ctx: ctx, router: root, q: firebird.GetQuerier(ctx, pool.DB),
		zona: 900000 + rand.IntN(90000), ahora: ahora, upper: ahora.Add(-retrasoBajadaE2E),
		desde: domain.DesdeBajadaPorOmision(domain.FechaCivilDe(ahora, loc), 92, loc),
	}
}

type filaVisita struct {
	id         string
	zona       int
	fecha      time.Time
	updatedAt  *time.Time
	compromiso bool
}

const insertFilaVisitaSQL = `INSERT INTO MSP_VISITAS (
	ID, COBRADOR, COBRADOR_ID, FECHA, FORMA_COBRO_ID, LAT, LNG, NOTA, TIPO_VISITA,
	ZONA_CLIENTE_ID, CLIENTE_ID, PROMESA_FECHA, PROMESA_MONTO_CENTAVOS, CITA_FECHA, CITA_HORA, UPDATED_AT
) VALUES (?, ?, 42, ?, 87327, 19.432608, -99.133209, ?, 'No se encontraba', ?, 11486, ?, ?, ?, ?, ?)`

func (b *bajadaE2E) sembrar(f filaVisita) {
	b.t.Helper()
	var ua, promFecha, promMonto, citaFecha, citaHora any
	if f.updatedAt != nil {
		ua = firebird.ToWallClock(*f.updatedAt)
	}
	if f.compromiso {
		promFecha, promMonto, citaFecha, citaHora = "2026-11-02", int64(15000), "2026-11-03", "10:30"
	}
	_, err := b.q.ExecContext(b.ctx, insertFilaVisitaSQL,
		f.id, "Ramírez Ortega, Julián (bajada e2e)", firebird.ToWallClock(f.fecha), "pasar el lunes",
		f.zona, promFecha, promMonto, citaFecha, citaHora, ua)
	require.NoError(b.t, err)
}

func (b *bajadaE2E) get(ruta string, params url.Values, dst any) int {
	b.t.Helper()
	u := "/v2/visitas/sync/zona/" + strconv.Itoa(b.zona) + ruta
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, u, nil)
	rec := httptest.NewRecorder()
	b.router.ServeHTTP(rec, req)
	if dst != nil && rec.Code == http.StatusOK {
		require.NoError(b.t, json.Unmarshal(rec.Body.Bytes(), dst), rec.Body.String())
	}
	return rec.Code
}

// itemSync es lo que el teléfono lee de cada item (más el resto crudo).
type itemSync struct {
	ID                   string  `json:"id"`
	UpdatedAt            string  `json:"updated_at"`
	ZonaClienteID        int     `json:"zona_cliente_id"`
	PromesaFecha         *string `json:"promesa_fecha"`
	PromesaMontoCentavos *int64  `json:"promesa_monto_centavos"`
	CitaFecha            *string `json:"cita_fecha"`
	CitaHora             *string `json:"cita_hora"`
}

type paginaSync struct {
	Items     []itemSync `json:"items"`
	Cursor    *string    `json:"cursor"`
	AfterID   *string    `json:"after_id"`
	HasMore   bool       `json:"has_more"`
	SyncEpoch int        `json:"sync_epoch"`
	ServerNow string     `json:"server_now"`
}

// sincronizar pagina el sync completo como el teléfono (cursor par; una
// página vacía no mueve after_id) y devuelve los items en orden de llegada y
// el cursor final.
func (b *bajadaE2E) sincronizar(desde string, limit int) ([]itemSync, *string, *string) {
	b.t.Helper()
	var items []itemSync
	var cursor, afterID *string
	for paginas := 0; ; paginas++ {
		require.Less(b.t, paginas, 10000, "el sync no termina")
		p := url.Values{"limit": {strconv.Itoa(limit)}}
		if desde != "" {
			p.Set("desde", desde)
		}
		if cursor != nil {
			p.Set("cursor", *cursor)
		}
		if afterID != nil {
			p.Set("after_id", *afterID)
		}
		var pg paginaSync
		require.Equal(b.t, http.StatusOK, b.get("", p, &pg))
		require.LessOrEqual(b.t, len(pg.Items), limit)
		items = append(items, pg.Items...)
		if len(pg.Items) > 0 {
			require.NotNil(b.t, pg.AfterID, "página con filas lleva after_id")
			require.NotNil(b.t, pg.Cursor, "página con filas lleva cursor")
			last := pg.Items[len(pg.Items)-1]
			require.Equal(b.t, last.ID, *pg.AfterID, "after_id = id de la última fila")
			require.Equal(b.t, last.UpdatedAt, *pg.Cursor, "cursor = updated_at de la última fila")
			cursor, afterID = pg.Cursor, pg.AfterID
		} else {
			require.Nil(b.t, pg.AfterID, "página vacía: after_id nulo")
			if cursor == nil {
				require.Nil(b.t, pg.Cursor, "primer sync vacío: cursor nulo")
			} else {
				require.NotNil(b.t, pg.Cursor)
				require.Equal(b.t, *cursor, *pg.Cursor, "página vacía: el cursor recibido")
			}
		}
		if pg.Cursor == nil {
			require.Nil(b.t, pg.AfterID, "nunca after_id sin cursor")
		}
		if !pg.HasMore {
			return items, cursor, afterID
		}
	}
}

func (b *bajadaE2E) ids(desde string, limit int) []string {
	b.t.Helper()
	out := []string{}
	after := ""
	for {
		p := url.Values{"limit": {strconv.Itoa(limit)}}
		if desde != "" {
			p.Set("desde", desde)
		}
		if after != "" {
			p.Set("after", after)
		}
		var body struct {
			IDs     []string `json:"ids"`
			HasMore bool     `json:"has_more"`
		}
		require.Equal(b.t, http.StatusOK, b.get("/ids", p, &body))
		require.NotNil(b.t, body.IDs, "ids nunca es null")
		out = append(out, body.IDs...)
		if len(body.IDs) > 0 {
			after = body.IDs[len(body.IDs)-1]
		}
		if !body.HasMore {
			return out
		}
	}
}

func (b *bajadaE2E) byIDs(desde string, ids []string) []itemSync {
	b.t.Helper()
	p := url.Values{"ids": {strings.Join(ids, ",")}}
	if desde != "" {
		p.Set("desde", desde)
	}
	var body struct {
		Items []itemSync `json:"items"`
	}
	require.Equal(b.t, http.StatusOK, b.get("/by-ids", p, &body))
	require.NotNil(b.t, body.Items)
	return body.Items
}

type digestBody struct {
	Count        int     `json:"count"`
	Hash         string  `json:"hash"`
	MaxUpdatedAt *string `json:"max_updated_at"`
}

func (b *bajadaE2E) digest(desde string) digestBody {
	b.t.Helper()
	p := url.Values{}
	if desde != "" {
		p.Set("desde", desde)
	}
	var d digestBody
	require.Equal(b.t, http.StatusOK, b.get("/digest", p, &d))
	return d
}

// hashDeItems recalcula el hash del contrato desde los items del SYNC:
// "<id>|<updated_at>" ordenadas por id en bytes, unidas con \n.
func hashDeItems(items []itemSync) string {
	lineas := make([]string, 0, len(items))
	for _, it := range items {
		lineas = append(lineas, it.ID+"|"+it.UpdatedAt)
	}
	sort.Strings(lineas)
	s := sha256.Sum256([]byte(strings.Join(lineas, "\n")))
	return hex.EncodeToString(s[:])
}

func idsDe(items []itemSync) []string {
	out := make([]string, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

func ordenados(xs []string) []string {
	out := slices.Clone(xs)
	sort.Strings(out)
	return out
}

// verificarParidad afirma I4 sobre lo que entregaron los cuatro canales y
// devuelve los ids del sync, ordenados.
func (b *bajadaE2E) verificarParidad(desde string, limitSync, limitIDs int, candidatos []string) []string {
	b.t.Helper()
	sync, _, _ := b.sincronizar(desde, limitSync)
	delSync := idsDe(sync)
	assert.Len(b.t, ordenados(delSync), len(slices.Compact(ordenados(delSync))), "el sync no repite filas")
	for i := 1; i < len(sync); i++ {
		a, c := sync[i-1], sync[i]
		assert.True(b.t, posicionMenor(b.t, a.UpdatedAt, c.UpdatedAt, a.ID, c.ID),
			"orden (UPDATED_AT, ID): %v antes de %v", a, c)
	}
	delIDs := b.ids(desde, limitIDs)
	assert.Equal(b.t, ordenados(delSync), delIDs, "I4: ids = sync (y ordenado por id en bytes)")
	porIDs := b.byIDs(desde, candidatos)
	assert.Equal(b.t, ordenados(delSync), ordenados(idsDe(porIDs)), "I4: by-ids = sync")
	porID := map[string]itemSync{}
	for _, it := range sync {
		porID[it.ID] = it
	}
	for _, it := range porIDs {
		assert.Equal(b.t, porID[it.ID], it, "by-ids entrega la misma fila que el sync")
	}
	d := b.digest(desde)
	assert.Equal(b.t, len(delSync), d.Count, "I4: digest.count = sync")
	assert.Equal(b.t, hashDeItems(sync), d.Hash, "I4: digest.hash = hash recalculado desde los items del sync")
	if len(sync) == 0 {
		assert.Nil(b.t, d.MaxUpdatedAt)
	} else if assert.NotNil(b.t, d.MaxUpdatedAt) {
		assert.Equal(b.t, sync[len(sync)-1].UpdatedAt, *d.MaxUpdatedAt, "max_updated_at = updated_at de la última fila del sync")
	}
	return ordenados(delSync)
}

// posicionMenor dice si (ua, ida) va antes que (ub, idb) en el orden del
// cursor; compara updated_at como instantes (los strings RFC3339Nano no
// ordenan lexicográficamente cuando difieren en fracción).
func posicionMenor(t probador, ua, ub, ida, idb string) bool {
	t.Helper()
	a, err := time.Parse(time.RFC3339Nano, ua)
	require.NoError(t, err)
	c, err := time.Parse(time.RFC3339Nano, ub)
	require.NoError(t, err)
	return a.Before(c) || (a.Equal(c) && ida < idb)
}

func ptrTiempo(t time.Time) *time.Time { return &t }

// TestE2E_ParidadCanales_Visitas (spec §5.4.6, I4; patrón de
// TestE2E_ParidadCanales_Pagos): 30 visitas sembradas — 10 dentro de la
// ventana, 5 con FECHA < desde, 5 con UPDATED_AT nulo, 5 de otra zona, 5 con
// compromiso — más 3 con UPDATED_AT por encima de la marca segura. Las 15 que
// cumplen el predicado y la marca son exactamente lo que entregan el sync, ids
// y by-ids (pidiendo las 33), y el hash del digest es el recalculado desde los
// items del sync.
//
//nolint:paralleltest // serial: comparte el pool con las demás de solo-reversión.
func TestE2E_ParidadCanales_Visitas(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		b := nuevaBajadaE2E(ctx, t, pool, time.Now().UTC().Truncate(time.Second))
		var esperado, todos []string
		alta := func(f filaVisita, entra bool) {
			b.sembrar(f)
			todos = append(todos, f.id)
			if entra {
				esperado = append(esperado, f.id)
			}
		}
		for i := range 10 {
			alta(filaVisita{
				id: uuid.NewString(), zona: b.zona, fecha: b.desde.Add(time.Duration(i+1) * time.Hour),
				updatedAt: ptrTiempo(b.upper.Add(-time.Duration(i) * time.Minute)),
			}, true)
		}
		for i := range 5 {
			alta(filaVisita{
				id: uuid.NewString(), zona: b.zona, fecha: b.desde.Add(-time.Duration(i+1) * time.Second),
				updatedAt: ptrTiempo(b.upper.Add(-time.Hour)),
			}, false)
			alta(filaVisita{id: uuid.NewString(), zona: b.zona, fecha: b.desde.Add(time.Hour)}, false) // UPDATED_AT nulo
			alta(filaVisita{
				id: uuid.NewString(), zona: b.zona + 1, fecha: b.desde.Add(time.Hour),
				updatedAt: ptrTiempo(b.upper.Add(-time.Hour)),
			}, false)
			alta(filaVisita{
				id: uuid.NewString(), zona: b.zona, fecha: b.desde.Add(2 * time.Hour),
				updatedAt: ptrTiempo(b.upper.Add(-time.Duration(i) * time.Second)), compromiso: true,
			}, true)
		}
		for i := range 3 {
			alta(filaVisita{
				id: uuid.NewString(), zona: b.zona, fecha: b.desde.Add(time.Hour),
				updatedAt: ptrTiempo(b.upper.Add(time.Duration(i+1) * time.Second)),
			}, false) // sobre la marca
		}
		require.Len(t, esperado, 15)

		got := b.verificarParidad("", 4, 4, todos)
		assert.Equal(t, ordenados(esperado), got, "el conjunto es el del predicado de §5.4.2 bajo la marca")

		// Los compromisos viajan en la bajada (spec §5.4.8).
		sync, _, _ := b.sincronizar("", 500)
		conCompromiso := 0
		for _, it := range sync {
			if it.PromesaFecha != nil {
				conCompromiso++
				assert.Equal(t, "2026-11-02", *it.PromesaFecha, "fecha civil sin conversión de zona")
				assert.Equal(t, "2026-11-03", *it.CitaFecha)
				assert.Equal(t, "10:30", *it.CitaHora)
				assert.Equal(t, int64(15000), *it.PromesaMontoCentavos)
			}
		}
		assert.Equal(t, 5, conCompromiso)

		// Mismo `desde` explícito en los cuatro canales: mismo resultado.
		desde := b.desde.Format(time.RFC3339)
		assert.Equal(t, got, b.verificarParidad(desde, 3, 7, todos), "desde explícito = desde por omisión")
	})
}

// TestE2E_SyncVisitas_EmpateDe2000 (Review Focus 4): 2,000 visitas con el
// MISMO UPDATED_AT, una antes y una después. Con páginas que terminan dentro
// del grupo empatado (333) y que caen justo en su borde (500), el sync sigue
// por ID: 2,002 ids distintos, ninguno repetido ni saltado; la página final
// vacía devuelve el cursor recibido y after_id nulo.
//
//nolint:paralleltest // serial: comparte el pool con las demás de solo-reversión.
func TestE2E_SyncVisitas_EmpateDe2000(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		b := nuevaBajadaE2E(ctx, t, pool, time.Now().UTC().Truncate(time.Second))
		empate := b.upper.Add(-time.Hour)
		var todos []string
		for i := range 2002 {
			ua := empate
			switch i {
			case 0:
				ua = empate.Add(-time.Second)
			case 2001:
				ua = empate.Add(time.Second)
			}
			id := uuid.NewString()
			b.sembrar(filaVisita{id: id, zona: b.zona, fecha: b.desde.Add(time.Hour), updatedAt: ptrTiempo(ua)})
			todos = append(todos, id)
		}
		for _, limit := range []int{333, 500, 2000} {
			items, cursor, afterID := b.sincronizar("", limit)
			ids := idsDe(items)
			assert.Len(t, ids, 2002, "limit=%d: ninguna fila saltada", limit)
			assert.Len(t, slices.Compact(ordenados(ids)), 2002, "limit=%d: ninguna fila repetida", limit)
			assert.Equal(t, ordenados(todos), ordenados(ids), "limit=%d", limit)
			for i := 2; i < 2001; i++ {
				assert.Less(t, ids[i-1], ids[i], "limit=%d: dentro del empate sigue por ID", limit)
			}

			// Una corrida más desde la posición final: vacía, cursor recibido, after_id nulo.
			var pg paginaSync
			p := url.Values{"cursor": {*cursor}, "after_id": {*afterID}, "limit": {strconv.Itoa(limit)}}
			require.Equal(t, http.StatusOK, b.get("", p, &pg))
			assert.Empty(t, pg.Items)
			require.NotNil(t, pg.Cursor)
			assert.Equal(t, *cursor, *pg.Cursor, "página vacía: el cursor recibido")
			assert.Nil(t, pg.AfterID, "página vacía: after_id nulo")
			assert.False(t, pg.HasMore)
		}
	})
}

// TestE2E_SyncVisitas_IDConMayusculasViajaComoEstaEnLaBase: el cursor, ids y
// by-ids comparan el texto de MSP_VISITAS.ID. Una fila con el id en
// mayúsculas se entrega con ESE texto (no reformateado por uuid.String()),
// así el teléfono puede devolverlo en after_id y en by-ids.
//
//nolint:paralleltest // serial: comparte el pool con las demás de solo-reversión.
func TestE2E_SyncVisitas_IDConMayusculasViajaComoEstaEnLaBase(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		b := nuevaBajadaE2E(ctx, t, pool, time.Now().UTC().Truncate(time.Second))
		ua := b.upper.Add(-time.Minute)
		mayus := strings.ToUpper(uuid.NewString())
		var todos []string
		for _, id := range []string{mayus, uuid.NewString(), uuid.NewString()} {
			b.sembrar(filaVisita{id: id, zona: b.zona, fecha: b.desde.Add(time.Hour), updatedAt: ptrTiempo(ua)})
			todos = append(todos, id)
		}
		got := b.verificarParidad("", 1, 1, todos)
		assert.Contains(t, got, mayus)
	})
}

// TestE2E_SyncVisitas_Validaciones: lo que el teléfono puede mandar mal
// responde 422 con su código, nunca 500.
//
//nolint:paralleltest // serial: comparte el pool con las demás de solo-reversión.
func TestE2E_SyncVisitas_Validaciones(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		b := nuevaBajadaE2E(ctx, t, pool, time.Now().UTC().Truncate(time.Second))
		for _, tc := range []struct {
			ruta   string
			params url.Values
		}{
			{"", url.Values{"after_id": {uuid.NewString()}}},
			{"", url.Values{"cursor": {"ayer"}}},
			{"", url.Values{"desde": {"2026-10-01"}}},
			{"", url.Values{"limit": {"2001"}}},
			{"/ids", url.Values{"limit": {"10001"}}},
			{"/by-ids", url.Values{}},
			{"/by-ids", url.Values{"ids": {"no-es-uuid"}}},
			{"/digest", url.Values{"desde": {"x"}}},
		} {
			assert.Equal(t, http.StatusUnprocessableEntity, b.get(tc.ruta, tc.params, nil), "%s %v", tc.ruta, tc.params)
		}
	})
}

// TestE2E_PropiedadParidadCanales_Visitas (rapid, I4): para cualquier mezcla
// de filas —zonas, FECHA en el borde de desde o antes, UPDATED_AT nulo,
// empatado, justo en la marca o por encima—, cualquier tamaño de página y
// desde por omisión o explícito, los cuatro canales entregan el MISMO
// conjunto, que es el que dice el modelo del predicado.
//
//nolint:paralleltest // serial: comparte el pool con las demás de solo-reversión.
func TestE2E_PropiedadParidadCanales_Visitas(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	ahora := time.Now().UTC().Truncate(time.Second)
	rapid.Check(t, func(rt *rapid.T) {
		tx, err := pool.BeginTx(context.Background(), nil)
		require.NoError(rt, err)
		defer func() { _ = tx.Rollback() }()
		ctx := firebird.InjectTx(context.Background(), tx)
		b := nuevaBajadaE2E(ctx, rt, pool, ahora)

		desde, desdeParam := b.desde, ""
		if rapid.Bool().Draw(rt, "desde_explicito") {
			desde = b.desde.Add(-time.Duration(rapid.IntRange(0, 400).Draw(rt, "desde_horas")) * time.Hour)
			desdeParam = desde.Format(time.RFC3339Nano)
		}
		empates := []time.Time{b.upper.Add(-100 * time.Second), b.upper.Add(-200 * time.Second)}
		n := rapid.IntRange(0, 25).Draw(rt, "n")
		var esperado, todos []string
		for i := range n {
			id := uuid.NewString()
			if rapid.IntRange(0, 6).Draw(rt, fmt.Sprintf("mayus_%d", i)) == 0 {
				id = strings.ToUpper(id)
			}
			zona := b.zona
			if rapid.IntRange(0, 4).Draw(rt, fmt.Sprintf("otra_zona_%d", i)) == 0 {
				zona = b.zona + 1
			}
			var fecha time.Time
			switch rapid.SampledFrom([]string{"dentro", "borde", "antes"}).Draw(rt, fmt.Sprintf("fecha_%d", i)) {
			case "dentro":
				fecha = desde.Add(time.Duration(rapid.IntRange(1, 5000).Draw(rt, fmt.Sprintf("fecha_h_%d", i))) * time.Minute)
			case "borde":
				fecha = desde
			default:
				fecha = desde.Add(-time.Duration(rapid.IntRange(1, 5000).Draw(rt, fmt.Sprintf("fecha_a_%d", i))) * time.Second)
			}
			var ua *time.Time
			switch rapid.SampledFrom([]string{"nulo", "pasado", "empate", "marca", "encima"}).Draw(rt, fmt.Sprintf("ua_%d", i)) {
			case "pasado":
				ua = ptrTiempo(b.upper.Add(-time.Duration(rapid.IntRange(1, 1_000_000).Draw(rt, fmt.Sprintf("ua_s_%d", i))) * 100 * time.Microsecond))
			case "empate":
				ua = ptrTiempo(empates[rapid.IntRange(0, 1).Draw(rt, fmt.Sprintf("ua_e_%d", i))])
			case "marca":
				ua = ptrTiempo(b.upper)
			case "encima":
				ua = ptrTiempo(b.upper.Add(time.Duration(rapid.IntRange(1, 100_000).Draw(rt, fmt.Sprintf("ua_f_%d", i))) * 100 * time.Microsecond))
			}
			b.sembrar(filaVisita{id: id, zona: zona, fecha: fecha, updatedAt: ua, compromiso: i%3 == 0})
			todos = append(todos, id)
			if zona == b.zona && ua != nil && !ua.After(b.upper) && !fecha.Before(desde) {
				esperado = append(esperado, id)
			}
		}
		candidatos := append(slices.Clone(todos), uuid.NewString()) // uno que no existe
		got := b.verificarParidad(desdeParam, rapid.IntRange(1, 6).Draw(rt, "limit_sync"), rapid.IntRange(1, 6).Draw(rt, "limit_ids"), candidatos)
		if esperado == nil {
			esperado = []string{}
		}
		if got == nil {
			got = []string{}
		}
		assert.Equal(rt, ordenados(esperado), got, "el conjunto es el del modelo del predicado")
	})
}

// TestE2E_SyncVisitas_EpochEsElDeVisitas (spec §5.4.5): sync_epoch sale de
// MSP_CFG_SYNC_EPOCH con RECURSO = 'visitas' — fila global + fila de la zona,
// la semántica de 000055 — y no de 'pagos' ni 'ventas'. Solo se escriben
// filas de 'visitas', dentro de la transacción de prueba que se revierte.
//
//nolint:paralleltest // serial: comparte el pool con las demás de solo-reversión.
func TestE2E_SyncVisitas_EpochEsElDeVisitas(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		b := nuevaBajadaE2E(ctx, t, pool, time.Now().UTC().Truncate(time.Second))
		epochDe := func() int {
			var pg paginaSync
			require.Equal(t, http.StatusOK, b.get("", nil, &pg))
			return pg.SyncEpoch
		}
		var pagos, visitas int
		require.NoError(t, b.q.QueryRowContext(ctx,
			`SELECT EPOCH FROM MSP_CFG_SYNC_EPOCH WHERE RECURSO = 'pagos' AND ZONA_CLIENTE_ID = 0`).Scan(&pagos))
		require.NoError(t, b.q.QueryRowContext(ctx,
			`SELECT EPOCH FROM MSP_CFG_SYNC_EPOCH WHERE RECURSO = 'visitas' AND ZONA_CLIENTE_ID = 0`).Scan(&visitas))
		require.NotEqual(t, pagos, visitas, "control positivo: pagos y visitas tienen epochs distintos en la base")
		assert.Equal(t, visitas, epochDe(), "el epoch es el de visitas, no el de pagos")

		ua := firebird.ToWallClock(b.ahora)
		_, err := b.q.ExecContext(ctx, `UPDATE MSP_CFG_SYNC_EPOCH SET EPOCH = ?, UPDATED_AT = ? WHERE RECURSO = 'visitas' AND ZONA_CLIENTE_ID = 0`, visitas+2, ua)
		require.NoError(t, err)
		assert.Equal(t, visitas+2, epochDe(), "subir la fila global mueve la zona")
		_, err = b.q.ExecContext(ctx, `INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT) VALUES ('visitas', ?, 3, 'prueba e2e', ?)`, b.zona, ua)
		require.NoError(t, err)
		assert.Equal(t, visitas+5, epochDe(), "global + zona")
	})
}

// TestE2E_SyncVisitas_ByIDsAceptaCienIDs: el tope de by-ids es 100 ids, el
// mismo que el by-ids de P1 (maxIDsPorRequest). 100 × 37 bytes ≈ 3.7 KB de
// query; 500 serían ≈ 18.5 KB, por encima del límite típico de 8 KB de un
// proxy (compuerta después de T10). 101 es 422.
//
//nolint:paralleltest // serial: comparte el pool con las demás de solo-reversión.
func TestE2E_SyncVisitas_ByIDsAceptaCienIDs(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		b := nuevaBajadaE2E(ctx, t, pool, time.Now().UTC().Truncate(time.Second))
		ids := make([]string, 0, 101)
		for range 101 {
			ids = append(ids, uuid.NewString())
		}
		b.sembrar(filaVisita{id: ids[99], zona: b.zona, fecha: b.desde.Add(time.Hour), updatedAt: ptrTiempo(b.upper.Add(-time.Minute))})
		got := b.byIDs("", ids[:100])
		require.Len(t, got, 1)
		assert.Equal(t, ids[99], got[0].ID)
		assert.Less(t, len(strings.Join(ids[:100], ",")), 8*1024, "100 ids caben en 8 KB de URL")
		assert.Equal(t, http.StatusUnprocessableEntity, b.get("/by-ids", url.Values{"ids": {strings.Join(ids, ",")}}, nil))
	})
}

// cuerpoCrudo devuelve el cuerpo JSON serializado, tal como lo lee el teléfono.
func (b *bajadaE2E) cuerpoCrudo(ruta string, params url.Values) string {
	b.t.Helper()
	u := "/v2/visitas/sync/zona/" + strconv.Itoa(b.zona) + ruta
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	rec := httptest.NewRecorder()
	b.router.ServeHTTP(rec, httptest.NewRequestWithContext(context.Background(), http.MethodGet, u, nil))
	require.Equal(b.t, http.StatusOK, rec.Code, rec.Body.String())
	return rec.Body.String()
}

// clavesDeItems devuelve, por item, las claves JSON crudas de la respuesta.
func (b *bajadaE2E) clavesDeItems(ruta string, params url.Values) []map[string]json.RawMessage {
	b.t.Helper()
	var body struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	require.Equal(b.t, http.StatusOK, b.get(ruta, params, &body))
	return body.Items
}

// TestE2E_SyncVisitas_LaNotaNoViaja (compuerta después de T10, decisión
// provisional del coordinador, pendiente del dueño): la nota libre de la
// visita puede traer datos personales y la agenda no la necesita, así que
// NO viaja en la bajada — ni en el sync ni en by-ids — y el repositorio ni
// siquiera la lee para esos canales. El resto (compromiso, fecha, tipo,
// cuenta, lat/lng, cobrador) sí. Rojo si la clave "nota" vuelve a aparecer.
//
//nolint:paralleltest // serial: comparte el pool con las demás de solo-reversión.
func TestE2E_SyncVisitas_LaNotaNoViaja(t *testing.T) {
	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		b := nuevaBajadaE2E(ctx, t, pool, time.Now().UTC().Truncate(time.Second))
		id := uuid.NewString()
		b.sembrar(filaVisita{id: id, zona: b.zona, fecha: b.desde.Add(time.Hour), updatedAt: ptrTiempo(b.upper.Add(-time.Minute)), compromiso: true})
		var nota string
		require.NoError(t, b.q.QueryRowContext(ctx, `SELECT NOTA FROM MSP_VISITAS WHERE ID = ?`, id).Scan(&nota))
		require.Equal(t, "pasar el lunes", strings.TrimSpace(nota), "control positivo: la fila sí tiene nota")

		for _, canal := range []struct {
			ruta   string
			params url.Values
		}{{"", url.Values{}}, {"/by-ids", url.Values{"ids": {id}}}} {
			items := b.clavesDeItems(canal.ruta, canal.params)
			require.Len(t, items, 1, "canal %q", canal.ruta)
			assert.NotContains(t, items[0], "nota", "canal %q: la nota no viaja", canal.ruta)
			for _, clave := range []string{
				"id", "fecha", "tipo_visita", "cliente_id", "impte_docto_cc_id", "lat", "lng",
				"cobrador", "cobrador_id", "zona_cliente_id", "promesa_fecha", "promesa_monto_centavos", "cita_fecha", "cita_hora", "updated_at",
			} {
				if clave == "impte_docto_cc_id" {
					continue // omitempty y la fila no tiene cargo vinculado
				}
				assert.Contains(t, items[0], clave, "canal %q: %s sí viaja", canal.ruta, clave)
			}
		}

		// Tampoco la proyección del repositorio la lleva.
		repo := visitasfb.New(pool, relojFijoBajada{t: b.ahora}, visitasfb.WithRetrasoBajada(retrasoBajadaE2E))
		p, err := repo.SyncPorZona(ctx, b.zona, b.desde, visitasoutbound.CursorBajada{}, 10)
		require.NoError(t, err)
		require.Len(t, p.Items, 1)
		assert.Empty(t, p.Items[0].Visita.Nota(), "la bajada no lee NOTA")
		filas, err := repo.ByIDsZona(ctx, b.zona, b.desde, []string{id})
		require.NoError(t, err)
		require.Len(t, filas, 1)
		assert.Empty(t, filas[0].Visita.Nota(), "by-ids no lee NOTA")
	})
}

// TestE2E_BajadaVisitas_NotaNuncaViaja_DecisionDuenio20261019 guarda la
// DECISIÓN DEL DUEÑO 2026-10-19 (opción A, definitiva; E-VIS-066, adenda): la
// nota libre de la visita no viaja en la bajada por zona. Más estricta que
// LaNotaNoViaja: (1) el DTO por reflexión no tiene ningún campo cuya clave
// JSON parezca una nota; (2) las claves de cada item son exactamente el
// conjunto permitido (una clave nueva, sea "nota" o "observacion", falla);
// (3) el texto sembrado de la nota no aparece en el cuerpo serializado de
// ningún canal (sync, ids, by-ids, digest).
//
//nolint:paralleltest // serial: comparte el pool con las demás de solo-reversión.
func TestE2E_BajadaVisitas_NotaNuncaViaja_DecisionDuenio20261019(t *testing.T) {
	// (1) el DTO, sin base de datos.
	tp := reflect.TypeOf(visitashttp.VisitaZonaDTO{})
	for i := range tp.NumField() {
		clave := strings.Split(tp.Field(i).Tag.Get("json"), ",")[0]
		for _, sospechosa := range []string{"nota", "observ", "comentario", "texto"} {
			assert.NotContains(t, strings.ToLower(clave), sospechosa, "VisitaZonaDTO.%s", tp.Field(i).Name)
		}
		assert.NotContains(t, strings.ToLower(tp.Field(i).Name), "nota", "campo %s", tp.Field(i).Name)
	}

	visitasE2ERequireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		b := nuevaBajadaE2E(ctx, t, pool, time.Now().UTC().Truncate(time.Second))
		id := uuid.NewString()
		b.sembrar(filaVisita{id: id, zona: b.zona, fecha: b.desde.Add(time.Hour), updatedAt: ptrTiempo(b.upper.Add(-time.Minute)), compromiso: true})
		var nota string
		require.NoError(t, b.q.QueryRowContext(ctx, `SELECT NOTA FROM MSP_VISITAS WHERE ID = ?`, id).Scan(&nota))
		require.Equal(t, "pasar el lunes", strings.TrimSpace(nota), "control positivo: la fila sí tiene nota")

		permitidas := map[string]bool{
			"id": true, "cliente_id": true, "cobrador_id": true, "cobrador": true, "forma_cobro_id": true,
			"lat": true, "lng": true, "tipo_visita": true, "zona_cliente_id": true, "impte_docto_cc_id": true,
			"fecha": true, "promesa_venta_id": true, "promesa_fecha": true, "promesa_monto_centavos": true,
			"cita_fecha": true, "cita_hora": true, "updated_at": true,
		}
		for _, canal := range []struct {
			ruta   string
			params url.Values
		}{
			{"", url.Values{}},
			{"/by-ids", url.Values{"ids": {id}}},
			{"/ids", url.Values{}},
			{"/digest", url.Values{}},
		} {
			cuerpo := b.cuerpoCrudo(canal.ruta, canal.params)
			assert.NotContains(t, strings.ToLower(cuerpo), "pasar el lunes", "canal %q: el texto de la nota no viaja", canal.ruta)
			assert.NotContains(t, strings.ToLower(cuerpo), `"nota"`, "canal %q: sin clave nota", canal.ruta)
			if canal.ruta != "" && canal.ruta != "/by-ids" {
				continue
			}
			items := b.clavesDeItems(canal.ruta, canal.params)
			require.Len(t, items, 1, "canal %q", canal.ruta)
			for clave := range items[0] {
				assert.True(t, permitidas[clave], "canal %q: clave no permitida %q (¿una nota con otro nombre?)", canal.ruta, clave)
			}
		}
	})
}
