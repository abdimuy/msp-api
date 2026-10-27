// Goldens del contrato de tareas (plan P3 Tarea 8, E-VIS-104). Los archivos
// testdata/tareas-*.golden.json son LA forma del contrato: se copian como
// fixtures del escritorio (MSW, Tarea 9) y del teléfono (MockWebServer, Tarea
// 11) para que los tres lados prueben la misma. Cada prueba arma la respuesta
// REAL (handlers y app.Service reales sobre fakes deterministas) y la compara
// contra su golden.
//
// Forma del archivo: el JSON de la respuesta sin "$schema" (lo agrega Huma y
// los clientes lo ignoran), con llaves ordenadas y sangría de dos espacios.
// Regrabar SOLO si el cambio del contrato es deliberado (y entonces copiarlo
// a los otros dos repos):
//
//	GOLDEN_UPDATE=1 go test ./internal/visitas/infra/visitashttp/ -run TestHTTP_GoldenTareas
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Fake determinista de MSP_TAREAS_VISITA con el predicado de la bajada ──

type goldenTareas struct {
	filas map[uuid.UUID]*domain.Tarea
	ahora time.Time // reloj del repositorio: estampa CREATED_AT/UPDATED_AT
	zona  int
}

func (g *goldenTareas) Insertar(_ context.Context, t *domain.Tarea) error {
	if _, ya := g.filas[t.ID()]; ya {
		return outbound.ErrTareaYaExiste
	}
	g.filas[t.ID()] = domain.RehydrateTarea(domain.RehydrateTareaParams{
		ID: t.ID(), VentaID: t.VentaID(), ClienteID: t.ClienteID(), ZonaClienteID: t.ZonaClienteID(),
		Fecha: t.Fecha(), Hora: t.Hora(), Nota: t.Nota(), ReemplazaA: t.ReemplazaA(),
		CreatedAt: g.ahora, CreatedBy: t.CreatedBy(), UpdatedAt: g.ahora, UpdatedBy: t.UpdatedBy(),
	})
	return nil
}

func (g *goldenTareas) Buscar(_ context.Context, id uuid.UUID) (*domain.Tarea, error) {
	if t, ok := g.filas[id]; ok {
		return copiaTarea(t), nil
	}
	return nil, domain.ErrTareaNoEncontrada
}

func (g *goldenTareas) Cancelar(_ context.Context, id, por uuid.UUID) (bool, error) {
	t, ok := g.filas[id]
	if !ok {
		return false, domain.ErrTareaNoEncontrada
	}
	return t.Cancelar(por, g.ahora), nil
}

func (g *goldenTareas) VentaParaTarea(_ context.Context, venta int) (int, int, error) {
	if venta != 501 {
		return 0, 0, domain.ErrTareaVentaNoEncontrada
	}
	return 10, g.zona, nil
}

func (g *goldenTareas) delaZona(zona int, desde time.Time, upper *time.Time) []*domain.Tarea {
	d := domain.FechaCivilDe(desde, cdmxGolden)
	var out []*domain.Tarea
	for _, t := range g.filas {
		if t.ZonaClienteID() == zona && t.Fecha().Compare(d) >= 0 && (upper == nil || !t.UpdatedAt().After(*upper)) {
			out = append(out, copiaTarea(t))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID().String() < out[j].ID().String() })
	return out
}

func (g *goldenTareas) ListarPorZona(_ context.Context, zona int, desde time.Time) ([]*domain.Tarea, error) {
	return g.delaZona(zona, desde, nil), nil
}

func (g *goldenTareas) SyncTareasPorZona(_ context.Context, zona int, desde time.Time, cursor *time.Time, afterID *string, limit int, upper time.Time) ([]*domain.Tarea, error) {
	after := ""
	if afterID != nil {
		after = *afterID
	}
	var out []*domain.Tarea
	for _, t := range g.delaZona(zona, desde, &upper) {
		u, id := t.UpdatedAt(), t.ID().String()
		if cursor == nil || u.After(*cursor) || (u.Equal(*cursor) && id > after) {
			out = append(out, t)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].UpdatedAt().Equal(out[j].UpdatedAt()) {
			return out[i].UpdatedAt().Before(out[j].UpdatedAt())
		}
		return out[i].ID().String() < out[j].ID().String()
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (g *goldenTareas) DigestTareasZona(_ context.Context, zona int, desde, upper time.Time) (outbound.Digest, error) {
	var d outbound.Digest
	for _, t := range g.delaZona(zona, desde, &upper) {
		d.Entradas = append(d.Entradas, outbound.EntradaInventario{IDCrudo: t.ID().String(), UpdatedAt: t.UpdatedAt()})
	}
	return d, nil
}

func (g *goldenTareas) IDsTareasZona(_ context.Context, zona int, desde, upper time.Time, after string, limit int) ([]string, bool, error) {
	var ids []string
	for _, t := range g.delaZona(zona, desde, &upper) {
		if t.ID().String() > after {
			ids = append(ids, t.ID().String())
		}
	}
	if len(ids) > limit {
		return ids[:limit], true, nil
	}
	return ids, false, nil
}

func (g *goldenTareas) ByIDsTareasZona(_ context.Context, zona int, desde, upper time.Time, ids []string) ([]*domain.Tarea, error) {
	var out []*domain.Tarea
	for _, t := range g.delaZona(zona, desde, &upper) {
		if slices.Contains(ids, t.ID().String()) {
			out = append(out, t)
		}
	}
	return out, nil
}

// ─── Escenario: una zona con una tarea de cada forma ───────────────────────

var cdmxGolden = func() *time.Location {
	loc, err := time.LoadLocation("America/Mexico_City")
	if err != nil {
		panic(err)
	}
	return loc
}()

// 10:00 del 19 de octubre de 2026 en CDMX.
var ahoraGolden = time.Date(2026, 10, 19, 16, 0, 0, 0, time.UTC)

const (
	zonaGolden       = 7
	oficinaGolden    = "5b1e0c2d-7a3f-4c11-9e2a-0c0ffee00001"
	idCrearGolden    = "0a7e0c3b-0000-4000-8000-00000000000a"
	idPendiente      = "0a7e0c3b-0000-4000-8000-000000000001"
	idCancelada      = "0a7e0c3b-0000-4000-8000-000000000002"
	idPagoConNombre  = "0a7e0c3b-0000-4000-8000-000000000003"
	idPagoSinHora    = "0a7e0c3b-0000-4000-8000-000000000004"
	idPagoSinNombre  = "0a7e0c3b-0000-4000-8000-000000000005"
	idVisitaTexto    = "0a7e0c3b-0000-4000-8000-000000000006"
	idNoAtendida     = "0a7e0c3b-0000-4000-8000-000000000007"
	idReemplazo      = "0a7e0c3b-0000-4000-8000-000000000008"
	idVisitaAtiende  = "9c1d2e3f-4a5b-4c6d-8e7f-0a1b2c3d4e5f"
	idOtraZonaGolden = "0a7e0c3b-0000-4000-8000-000000000009"
)

func instanteGolden(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return t
}

func tareaGolden(id string, venta, cliente int, fecha, hora, nota, creada, actualizada, cancelada, reemplaza string) *domain.Tarea {
	f, err := domain.ParseFechaCivil(fecha)
	if err != nil {
		panic(err)
	}
	p := domain.RehydrateTareaParams{
		ID: uuid.MustParse(id), VentaID: venta, ClienteID: cliente, ZonaClienteID: zonaGolden, Fecha: f,
		CreatedAt: instanteGolden(creada), CreatedBy: uuid.MustParse(oficinaGolden),
		UpdatedAt: instanteGolden(actualizada), UpdatedBy: uuid.MustParse(oficinaGolden),
	}
	if hora != "" {
		h, err := domain.ParseHoraCivil(hora)
		if err != nil {
			panic(err)
		}
		p.Hora = &h
	}
	if nota != "" {
		p.Nota = &nota
	}
	if cancelada != "" {
		c, por := instanteGolden(cancelada), uuid.MustParse(oficinaGolden)
		p.CanceladaAt, p.CanceladaBy = &c, &por
	}
	if reemplaza != "" {
		r := uuid.MustParse(reemplaza)
		p.ReemplazaA = &r
	}
	return domain.RehydrateTarea(p)
}

// escenarioGolden: ocho tareas de la zona 7 (una por forma del contrato) y
// una de otra zona que no debe aparecer en nada.
//
//	001 pendiente, con hora y nota con acentos
//	002 cancelada (cancelada_at con nanosegundos), sin hora ni nota
//	003 atendida por un pago con hora; cobrador del catálogo con nombre
//	004 atendida por un pago SIN hora (instante null, DA-7) y sin cobrador
//	005 atendida por un pago con hora; cobrador fuera del catálogo (nombre null)
//	006 atendida por una visita; nombre del texto de la visita
//	007 no_atendida (fecha de hace 18 días)
//	008 pendiente que reemplaza a la 002
func escenarioGolden(t *testing.T) (*app.Service, *goldenTareas) {
	t.Helper()
	repo := &goldenTareas{filas: map[uuid.UUID]*domain.Tarea{}, ahora: ahoraGolden, zona: zonaGolden}
	for _, x := range []*domain.Tarea{
		tareaGolden(idPendiente, 501, 10, "2026-10-20", "10:30", "toca el timbre azul; pregunta por doña Inés",
			"2026-10-18T22:15:00Z", "2026-10-18T22:15:00Z", "", ""),
		tareaGolden(idCancelada, 502, 20, "2026-10-21", "", "",
			"2026-10-18T22:16:00Z", "2026-10-19T15:45:30.123456789Z", "2026-10-19T15:45:30.123456789Z", ""),
		tareaGolden(idPagoConNombre, 503, 30, "2026-10-19", "", "", "2026-10-18T23:00:00Z", "2026-10-18T23:00:00Z", "", ""),
		tareaGolden(idPagoSinHora, 504, 40, "2026-10-19", "", "", "2026-10-18T23:00:00Z", "2026-10-18T23:00:00Z", "", ""),
		tareaGolden(idPagoSinNombre, 505, 50, "2026-10-19", "", "", "2026-10-18T23:00:00Z", "2026-10-18T23:00:00Z", "", ""),
		tareaGolden(idVisitaTexto, 506, 60, "2026-10-19", "09:00", "", "2026-10-18T23:00:00Z", "2026-10-18T23:00:00Z", "", ""),
		tareaGolden(idNoAtendida, 507, 70, "2026-10-01", "", "", "2026-09-30T18:00:00Z", "2026-09-30T18:00:00Z", "", ""),
		tareaGolden(idReemplazo, 502, 20, "2026-10-22", "16:00", "mejor el jueves en la tarde",
			"2026-10-19T15:45:30.123456789Z", "2026-10-19T15:45:30.123456789Z", "", idCancelada),
	} {
		repo.filas[x.ID()] = x
	}
	otra := tareaGolden(idOtraZonaGolden, 508, 80, "2026-10-20", "", "", "2026-10-18T22:00:00Z", "2026-10-18T22:00:00Z", "", "")
	repo.filas[otra.ID()] = domain.RehydrateTarea(domain.RehydrateTareaParams{
		ID: otra.ID(), VentaID: 508, ClienteID: 80, ZonaClienteID: 8, Fecha: otra.Fecha(),
		CreatedAt: otra.CreatedAt(), CreatedBy: otra.CreatedBy(), UpdatedAt: otra.UpdatedAt(), UpdatedBy: otra.UpdatedBy(),
	})

	conCatalogo, fueraDelCatalogo := 11502, 11999
	pagoConHora := instanteGolden("2026-10-19T14:05:00Z")
	pagoFuera := instanteGolden("2026-10-19T15:10:00.5Z")
	visita := instanteGolden("2026-10-19T15:30:00Z")
	venta506 := 506
	agenda := &httpFakeAgenda{
		pagos: []domain.PagoCompromiso{
			{ID: "88123", VentaID: 503, Instante: &pagoConHora, Fecha: domain.FechaCivilDe(pagoConHora, cdmxGolden), CobradorID: &conCatalogo},
			{ID: "88124", VentaID: 504, Fecha: domain.FechaCivilDe(ahoraGolden, cdmxGolden)},
			{ID: "5d6e7f80-91a2-4b3c-8d4e-5f6071829304", VentaID: 505, Instante: &pagoFuera, Fecha: domain.FechaCivilDe(pagoFuera, cdmxGolden), CobradorID: &fueraDelCatalogo},
		},
		visitas: []outbound.VisitaBajada{{
			Visita: domain.RehydrateVisita(domain.RehydrateVisitaParams{
				ID: uuid.MustParse(idVisitaAtiende), Fecha: visita, TipoVisita: "Cliente no se encontraba",
				ZonaClienteID: zonaGolden, ClienteID: 60, ImpteDoctoCCID: &venta506,
				CobradorID: 11777, Cobrador: "Rosa Elena Pacheco", UpdatedAt: &visita,
			}),
			IDCrudo: idVisitaAtiende, UpdatedAt: visita,
		}},
	}
	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraGolden},
		app.WithBajada(nil, epochGolden{}, 92, cdmxGolden),
		app.WithAgenda(agenda),
		app.WithTareas(repo, repo, httpTxDirecta{}, &httpAvisador{},
			func() (time.Time, time.Time) { return ahoraGolden, ahoraGolden.Add(-30 * time.Second) },
			httpCobradores{conCatalogo: "Juan Carlos Méndez"}),
	)
	return svc, repo
}

type epochGolden struct{}

func (epochGolden) Efectivo(context.Context, string, int) (int, error) { return 3, nil }

func usuarioGolden() auth.CurrentUser {
	u := visitaUser()
	u.ID = uuid.MustParse(oficinaGolden) // created_by fijo en el golden
	u.Permisos = []string{string(auth.PermVisitasAsignarTareas), string(auth.PermCobranzaVerPagos)}
	return u
}

// canonico: el cuerpo sin "$schema", llaves ordenadas, sangría de 2 y salto
// de línea final. Los números se conservan tal cual (UseNumber).
func canonico(t *testing.T, body []byte) []byte {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.UseNumber()
	var v any
	require.NoError(t, dec.Decode(&v))
	if m, ok := v.(map[string]any); ok {
		delete(m, "$schema")
	}
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	require.NoError(t, enc.Encode(v))
	return buf.Bytes()
}

func compararGolden(t *testing.T, nombre string, rec *httptest.ResponseRecorder, body []byte) {
	t.Helper()
	require.Equal(t, "application/json", rec.Header().Get("Content-Type"))
	got := canonico(t, body)
	path := filepath.Join("testdata", "tareas-"+nombre+".golden.json")
	if os.Getenv("GOLDEN_UPDATE") == "1" {
		require.NoError(t, os.WriteFile(path, got, 0o600))
	}
	want, err := os.ReadFile(filepath.Clean(path))
	require.NoError(t, err, "falta el golden %s (GOLDEN_UPDATE=1 lo graba)", path)
	require.Equal(t, string(want), string(got), "la respuesta real ya no es la del golden %s", path)
}

// TestHTTP_GoldenTareas_EVIS104: cada respuesta del contrato de tareas contra
// su golden.
func TestHTTP_GoldenTareas_EVIS104(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre, metodo, ruta, cuerpo string
		estado                       int
	}{
		{
			"crear", http.MethodPost, "/visitas/tareas",
			`{"id":"` + idCrearGolden + `","venta_id":501,"fecha":"2026-10-20","hora":"10:30","nota":"toca el timbre azul; pregunta por doña Inés"}`,
			http.StatusCreated,
		},
		{"cancelar", http.MethodPost, "/visitas/tareas/" + idPendiente + "/cancelar", "", http.StatusOK},
		{"listar", http.MethodGet, "/visitas/tareas?zona_id=7", "", http.StatusOK},
		{"sync-pagina", http.MethodGet, "/visitas/sync/tareas/zona/7?limit=3", "", http.StatusOK},
		{
			"sync-pagina-vacia", http.MethodGet,
			"/visitas/sync/tareas/zona/7?cursor=2026-10-19T15:45:30.123456789Z&after_id=" + idReemplazo, "", http.StatusOK,
		},
		{"digest", http.MethodGet, "/visitas/sync/tareas/zona/7/digest", "", http.StatusOK},
		{"ids", http.MethodGet, "/visitas/sync/tareas/zona/7/ids?limit=3", "", http.StatusOK},
		{"by-ids", http.MethodGet, "/visitas/sync/tareas/zona/7/by-ids?ids=" + idReemplazo + "," + idCancelada + "," + idOtraZonaGolden, "", http.StatusOK},
	}
	for _, c := range casos {
		t.Run(c.nombre, func(t *testing.T) {
			t.Parallel()
			svc, _ := escenarioGolden(t)
			rec := pedir(t, mountWithUser(usuarioGolden(), svc), c.metodo, c.ruta, c.cuerpo)
			require.Equal(t, c.estado, rec.Code, rec.Body.String())
			compararGolden(t, c.nombre, rec, rec.Body.Bytes())
		})
	}
}

// TestHTTP_GoldenTareas_CubreLosCasosDelContrato_EVIS104 es el control
// positivo de los goldens: que de verdad contengan cada forma que los otros
// dos lados tienen que leer (si se regraban sin querer con menos casos, roja).
func TestHTTP_GoldenTareas_CubreLosCasosDelContrato_EVIS104(t *testing.T) {
	t.Parallel()
	leer := func(nombre string) map[string]any {
		b, err := os.ReadFile(filepath.Join("testdata", "tareas-"+nombre+".golden.json"))
		require.NoError(t, err)
		var v map[string]any
		require.NoError(t, json.Unmarshal(b, &v))
		return v
	}
	items := leer("listar")["items"].([]any)
	estados := map[string]int{}
	var sinNombre, sinInstante, conNombre, porVisita, conReemplazo bool
	for _, it := range items {
		x := it.(map[string]any)
		estados[x["estado"].(string)]++
		if x["reemplaza_a"] != nil {
			conReemplazo = true
		}
		a, ok := x["atendida_por"].(map[string]any)
		if !ok {
			require.Nil(t, x["atendida_por"], "atendida_por va null fuera de atendida")
			continue
		}
		for _, k := range []string{"tipo", "id", "cobrador_id", "cobrador_nombre", "instante", "fecha"} {
			require.Contains(t, a, k, "atendida_por sin %s", k)
		}
		sinNombre = sinNombre || a["cobrador_nombre"] == nil
		sinInstante = sinInstante || a["instante"] == nil
		conNombre = conNombre || a["cobrador_nombre"] != nil
		porVisita = porVisita || a["tipo"] == "visita"
	}
	for _, e := range []string{"pendiente", "cancelada", "atendida", "no_atendida"} {
		require.Positive(t, estados[e], "el golden de la lista no tiene una tarea %s", e)
	}
	require.True(t, sinNombre && sinInstante && conNombre && porVisita && conReemplazo,
		"faltan casos: sin nombre=%v sin instante=%v con nombre=%v por visita=%v reemplazo=%v",
		sinNombre, sinInstante, conNombre, porVisita, conReemplazo)

	pagina := leer("sync-pagina")
	require.Equal(t, true, pagina["has_more"])
	require.NotNil(t, pagina["after_id"])
	conNota := false
	for _, it := range pagina["items"].([]any) {
		conNota = conNota || it.(map[string]any)["nota"] != nil
	}
	require.True(t, conNota, "la página de sync del golden debe traer una nota")
	vacia := leer("sync-pagina-vacia")
	require.Empty(t, vacia["items"])
	require.Nil(t, vacia["after_id"], "página vacía: after_id null")
	require.NotNil(t, vacia["cursor"], "página vacía: conserva el cursor recibido")
}
