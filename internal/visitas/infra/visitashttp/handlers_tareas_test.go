// Pruebas HTTP (con fakes) de las tareas de oficina (plan P3 Tarea 5, spec
// §6.2–§6.5, E-VIS-100).
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitashttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

type httpFakeTareas struct {
	mu      sync.Mutex
	filas   map[uuid.UUID]*domain.Tarea
	inserts int
	ahora   time.Time
}

func copiaTarea(t *domain.Tarea) *domain.Tarea {
	return domain.RehydrateTarea(domain.RehydrateTareaParams{
		ID: t.ID(), VentaID: t.VentaID(), ClienteID: t.ClienteID(), ZonaClienteID: t.ZonaClienteID(),
		Fecha: t.Fecha(), Hora: t.Hora(), Nota: t.Nota(), ReemplazaA: t.ReemplazaA(),
		CreatedAt: t.CreatedAt(), CreatedBy: t.CreatedBy(), UpdatedAt: t.UpdatedAt(), UpdatedBy: t.UpdatedBy(),
		CanceladaAt: t.CanceladaAt(), CanceladaBy: t.CanceladaBy(),
	})
}

func (f *httpFakeTareas) Insertar(_ context.Context, t *domain.Tarea) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ya := f.filas[t.ID()]; ya {
		return outbound.ErrTareaYaExiste
	}
	f.inserts++
	f.filas[t.ID()] = copiaTarea(t)
	return nil
}

func (f *httpFakeTareas) Buscar(_ context.Context, id uuid.UUID) (*domain.Tarea, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.filas[id]
	if !ok {
		return nil, domain.ErrTareaNoEncontrada
	}
	return copiaTarea(t), nil
}

func (f *httpFakeTareas) Cancelar(_ context.Context, id, por uuid.UUID) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	t, ok := f.filas[id]
	if !ok {
		return false, nil
	}
	return t.Cancelar(por, f.ahora), nil
}

func (f *httpFakeTareas) VentaParaTarea(_ context.Context, venta int) (int, int, error) {
	if venta != 501 {
		return 0, 0, domain.ErrTareaVentaNoEncontrada
	}
	return 10, 7, nil
}

func (f *httpFakeTareas) todas() []*domain.Tarea {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]*domain.Tarea, 0, len(f.filas))
	for _, t := range f.filas {
		out = append(out, copiaTarea(t))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID().String() < out[j].ID().String() })
	return out
}

func (f *httpFakeTareas) ListarPorZona(context.Context, int, time.Time) ([]*domain.Tarea, error) {
	return f.todas(), nil
}

func (f *httpFakeTareas) SyncTareasPorZona(context.Context, int, time.Time, *time.Time, *string, int, time.Time) ([]*domain.Tarea, error) {
	return f.todas(), nil
}

func (f *httpFakeTareas) DigestTareasZona(context.Context, int, time.Time, time.Time) (outbound.Digest, error) {
	return outbound.Digest{}, nil
}

func (f *httpFakeTareas) IDsTareasZona(context.Context, int, time.Time, time.Time, string, int) ([]string, bool, error) {
	return nil, false, nil
}

func (f *httpFakeTareas) ByIDsTareasZona(context.Context, int, time.Time, time.Time, []string) ([]*domain.Tarea, error) {
	return f.todas(), nil
}

type httpTxDirecta struct{}

func (httpTxDirecta) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	return fn(ctx)
}

type httpAvisador struct {
	mu    sync.Mutex
	zonas []int
}

func (a *httpAvisador) AvisarSync(_ context.Context, zona int) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.zonas = append(a.zonas, zona)
	return nil
}

type httpCobradores map[int]string

func (c httpCobradores) NombresDeCobradores(context.Context, []int) (map[int]string, error) {
	return c, nil
}

// 10:00 del 19 de octubre en CDMX.
var ahoraTareasHTTP = time.Date(2026, 10, 19, 16, 0, 0, 0, time.UTC)

const idTareaHTTP = "0a7e0c3b-0000-4000-8000-00000000000a"

func servicioTareasHTTP(t *testing.T, agenda *httpFakeAgenda) (*app.Service, *httpFakeTareas, *httpAvisador) {
	t.Helper()
	repo := &httpFakeTareas{filas: map[uuid.UUID]*domain.Tarea{}, ahora: ahoraTareasHTTP}
	av := &httpAvisador{}
	if agenda == nil {
		agenda = &httpFakeAgenda{}
	}
	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraTareasHTTP},
		app.WithBajada(nil, nil, 92, cdmxHTTP(t)),
		app.WithAgenda(agenda),
		app.WithTareas(repo, repo, httpTxDirecta{}, av,
			func() (time.Time, time.Time) { return ahoraTareasHTTP, ahoraTareasHTTP.Add(-90 * time.Second) },
			httpCobradores{11502: "Juan Carlos Méndez"}),
	)
	return svc, repo, av
}

func oficinaUser() auth.CurrentUser {
	u := visitaUser()
	u.Permisos = []string{string(auth.PermVisitasAsignarTareas)}
	return u
}

const cuerpoTareaHTTP = `{"id":"` + idTareaHTTP + `","venta_id":501,"fecha":"2026-10-20","hora":"10:30","nota":"toca el timbre azul"}`

// TestHTTP_CrearTarea_Contrato_EVIS100 fija la forma JSON de TareaDTO.
func TestHTTP_CrearTarea_Contrato_EVIS100(t *testing.T) {
	t.Parallel()
	svc, _, av := servicioTareasHTTP(t, nil)
	cu := oficinaUser()
	h := mountWithUser(cu, svc)
	rec := pedir(t, h, http.MethodPost, "/visitas/tareas", cuerpoTareaHTTP)
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{
		"id": "`+idTareaHTTP+`", "venta_id": 501, "cliente_id": 10, "zona_cliente_id": 7,
		"fecha": "2026-10-20", "hora": "10:30", "nota": "toca el timbre azul", "reemplaza_a": null,
		"created_at": "2026-10-19T16:00:00Z", "created_by": "`+cu.ID.String()+`",
		"updated_at": "2026-10-19T16:00:00Z", "cancelada_at": null
	}`, sinSchema(t, rec.Body.Bytes()))
	assert.Equal(t, []int{7}, av.zonas)
}

// TestHTTP_CrearTarea_DobleClicMismaRespuesta_EVIS100: dos POST iguales → 201
// y el mismo cuerpo, una sola fila, un solo aviso (Review Focus 1).
func TestHTTP_CrearTarea_DobleClicMismaRespuesta_EVIS100(t *testing.T) {
	t.Parallel()
	svc, repo, av := servicioTareasHTTP(t, nil)
	h := mountWithUser(oficinaUser(), svc)
	r1 := pedir(t, h, http.MethodPost, "/visitas/tareas", cuerpoTareaHTTP)
	r2 := pedir(t, h, http.MethodPost, "/visitas/tareas", cuerpoTareaHTTP)
	require.Equal(t, http.StatusCreated, r1.Code, r1.Body.String())
	require.Equal(t, http.StatusCreated, r2.Code, r2.Body.String())
	assert.JSONEq(t, r1.Body.String(), r2.Body.String())
	assert.Equal(t, 1, repo.inserts)
	assert.Equal(t, []int{7}, av.zonas)

	otra := strings.Replace(cuerpoTareaHTTP, "2026-10-20", "2026-10-21", 1)
	r3 := pedir(t, h, http.MethodPost, "/visitas/tareas", otra)
	require.Equal(t, http.StatusUnprocessableEntity, r3.Code, r3.Body.String())
	assert.Contains(t, r3.Body.String(), "code=tarea_contenido_distinto")
}

// TestHTTP_Tareas_SinPermisoEs403_EVIS100: sin visitas:asignar_tareas no se
// asigna ni se cancela (DA-13); la lista sí se lee con cobranza:ver_pagos.
func TestHTTP_Tareas_SinPermisoEs403_EVIS100(t *testing.T) {
	t.Parallel()
	svc, repo, _ := servicioTareasHTTP(t, nil)
	h := mountWithUser(visitaUser(), svc) // solo cobranza:ver_pagos
	rec := pedir(t, h, http.MethodPost, "/visitas/tareas", cuerpoTareaHTTP)
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "visitas:asignar_tareas")
	assert.Equal(t, 0, repo.inserts)

	rec = pedir(t, h, http.MethodPost, "/visitas/tareas/"+idTareaHTTP+"/cancelar", "")
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())

	rec = pedir(t, h, http.MethodGet, "/visitas/tareas?zona_id=7", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	sinNada := mountWithUser(noPermUser(), svc)
	rec = pedir(t, sinNada, http.MethodGet, "/visitas/tareas?zona_id=7", "")
	require.Equal(t, http.StatusForbidden, rec.Code, rec.Body.String())
}

// TestHTTP_Tareas_Nota500ViajaCompleta_EVIS100: decisión del dueño 2026-10-20
// (la nota viaja a los teléfonos, hasta 500 caracteres). 500 codepoints → 201
// y la nota completa en el DTO y en la página de sync; 501 → 422.
func TestHTTP_Tareas_Nota500ViajaCompleta_EVIS100(t *testing.T) {
	t.Parallel()
	svc, _, _ := servicioTareasHTTP(t, nil)
	h := mountWithUser(oficinaUser(), svc)
	nota := strings.Repeat("ñ", 499) + "é"
	require.Len(t, []rune(nota), 500)
	cuerpo := func(n string) string {
		b, err := json.Marshal(map[string]any{"id": idTareaHTTP, "venta_id": 501, "fecha": "2026-10-20", "nota": n})
		require.NoError(t, err)
		return string(b)
	}

	rec := pedir(t, h, http.MethodPost, "/visitas/tareas", cuerpo(nota+"x"))
	require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "code=tarea_nota_demasiado_larga")

	rec = pedir(t, h, http.MethodPost, "/visitas/tareas", cuerpo(nota))
	require.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	var dto struct {
		Nota *string `json:"nota"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &dto))
	require.NotNil(t, dto.Nota)
	assert.Equal(t, nota, *dto.Nota)

	cobrador := mountWithUser(visitaUser(), svc)
	rec = pedir(t, cobrador, http.MethodGet, "/visitas/sync/tareas/zona/7", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var pagina struct {
		Items []struct {
			Nota *string `json:"nota"`
		} `json:"items"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &pagina))
	require.Len(t, pagina.Items, 1)
	require.NotNil(t, pagina.Items[0].Nota, "la nota viaja en la bajada")
	assert.Equal(t, nota, *pagina.Items[0].Nota)
}

// TestHTTP_CancelarTarea_Idempotente_EVIS100: 200 la primera y la segunda vez
// con el mismo cuerpo; inexistente → 404.
func TestHTTP_CancelarTarea_Idempotente_EVIS100(t *testing.T) {
	t.Parallel()
	svc, _, av := servicioTareasHTTP(t, nil)
	h := mountWithUser(oficinaUser(), svc)
	require.Equal(t, http.StatusCreated, pedir(t, h, http.MethodPost, "/visitas/tareas", cuerpoTareaHTTP).Code)
	r1 := pedir(t, h, http.MethodPost, "/visitas/tareas/"+idTareaHTTP+"/cancelar", "")
	r2 := pedir(t, h, http.MethodPost, "/visitas/tareas/"+idTareaHTTP+"/cancelar", "")
	require.Equal(t, http.StatusOK, r1.Code, r1.Body.String())
	require.Equal(t, http.StatusOK, r2.Code, r2.Body.String())
	assert.JSONEq(t, r1.Body.String(), r2.Body.String())
	assert.Contains(t, r1.Body.String(), `"cancelada_at":"2026-10-19T16:00:00Z"`)
	assert.Equal(t, []int{7, 7}, av.zonas, "crear y la primera cancelación avisan; la segunda no")

	r404 := pedir(t, h, http.MethodPost, "/visitas/tareas/0a7e0c3b-0000-4000-8000-0000000000ff/cancelar", "")
	require.Equal(t, http.StatusNotFound, r404.Code, r404.Body.String())
	assert.Contains(t, r404.Body.String(), "code=tarea_no_encontrada")
}

// TestHTTP_ListarTareas_AtendidaPorContrato_EVIS100 fija atendida_por: tipo,
// id, cobrador_id, cobrador_nombre (resuelto en el servidor), instante, fecha.
func TestHTTP_ListarTareas_AtendidaPorContrato_EVIS100(t *testing.T) {
	t.Parallel()
	cobrador := 11502
	instante := ahoraTareasHTTP.Add(2 * time.Hour)
	agenda := &httpFakeAgenda{pagos: []domain.PagoCompromiso{{
		ID: "88123", VentaID: 501, Instante: &instante,
		Fecha: domain.FechaCivilDe(instante, cdmxHTTP(t)), CobradorID: &cobrador,
	}}}
	svc, _, _ := servicioTareasHTTP(t, agenda)
	h := mountWithUser(oficinaUser(), svc)
	require.Equal(t, http.StatusCreated, pedir(t, h, http.MethodPost, "/visitas/tareas", cuerpoTareaHTTP).Code)

	rec := pedir(t, h, http.MethodGet, "/visitas/tareas?zona_id=7", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Len(t, body.Items, 1)
	assert.JSONEq(t, `"atendida"`, string(body.Items[0]["estado"]))
	assert.JSONEq(t, `{"tipo":"pago","id":"88123","cobrador_id":11502,"cobrador_nombre":"Juan Carlos Méndez",
		"instante":"2026-10-19T18:00:00Z","fecha":"2026-10-19"}`, string(body.Items[0]["atendida_por"]))

	rec = pedir(t, h, http.MethodGet, "/visitas/tareas?zona_id=7&estado=pendiente", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.JSONEq(t, `{"items":[]}`, sinSchema(t, rec.Body.Bytes()))
}

// TestHTTP_BajadaTareas_ExigeVerPagos_EVIS106: las cuatro vías de la bajada
// de tareas exigen cobranza:ver_pagos (la del teléfono); visitas:asignar_tareas
// sola no basta → 403. Con ver_pagos, 200 (control positivo).
func TestHTTP_BajadaTareas_ExigeVerPagos_EVIS106(t *testing.T) {
	t.Parallel()
	svc, _, _ := servicioTareasHTTP(t, nil)
	soloAsignar := mountWithUser(oficinaUser(), svc)
	cobrador := mountWithUser(visitaUser(), svc)
	rutas := []string{
		"/visitas/sync/tareas/zona/7",
		"/visitas/sync/tareas/zona/7/digest",
		"/visitas/sync/tareas/zona/7/ids",
		"/visitas/sync/tareas/zona/7/by-ids?ids=" + idTareaHTTP,
	}
	for _, ruta := range rutas {
		rec := pedir(t, soloAsignar, http.MethodGet, ruta, "")
		assert.Equal(t, http.StatusForbidden, rec.Code, "%s: %s", ruta, rec.Body.String())
		assert.Contains(t, rec.Body.String(), string(auth.PermCobranzaVerPagos), ruta)
		rec = pedir(t, cobrador, http.MethodGet, ruta, "")
		assert.Equal(t, http.StatusOK, rec.Code, "%s: %s", ruta, rec.Body.String())
	}
}

// TestHTTP_ListarTareas_SinCobradorEsNull_EVIS106: un pago sin cobrador (ni en
// la captura ni en el documento) sale con cobrador_id y cobrador_nombre null
// —nunca "" ni 0—; y un nombre en blanco del catálogo con una visita sin texto
// también es null.
func TestHTTP_ListarTareas_SinCobradorEsNull_EVIS106(t *testing.T) {
	t.Parallel()
	instante := ahoraTareasHTTP.Add(2 * time.Hour)
	agenda := &httpFakeAgenda{pagos: []domain.PagoCompromiso{{
		ID: "88124", VentaID: 501, Instante: &instante, Fecha: domain.FechaCivilDe(instante, cdmxHTTP(t)),
	}}}
	svc, _, _ := servicioTareasHTTP(t, agenda)
	h := mountWithUser(oficinaUser(), svc)
	require.Equal(t, http.StatusCreated, pedir(t, h, http.MethodPost, "/visitas/tareas", cuerpoTareaHTTP).Code)
	rec := pedir(t, h, http.MethodGet, "/visitas/tareas?zona_id=7", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var body struct {
		Items []map[string]json.RawMessage `json:"items"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Len(t, body.Items, 1)
	assert.JSONEq(t, `{"tipo":"pago","id":"88124","cobrador_id":null,"cobrador_nombre":null,
		"instante":"2026-10-19T18:00:00Z","fecha":"2026-10-19"}`, string(body.Items[0]["atendida_por"]))

	// Cobrador 4410 con nombre en blanco en el catálogo y visita sin texto.
	cobrador := 4410
	agenda2 := &httpFakeAgenda{pagos: []domain.PagoCompromiso{{
		ID: "88125", VentaID: 501, Instante: &instante, Fecha: domain.FechaCivilDe(instante, cdmxHTTP(t)), CobradorID: &cobrador,
	}}}
	repo := &httpFakeTareas{filas: map[uuid.UUID]*domain.Tarea{}, ahora: ahoraTareasHTTP}
	repoVisitas := newFakeVisitasRepo()
	svc2 := app.NewService(repoVisitas, &fakeClock{t: ahoraTareasHTTP},
		app.WithBajada(nil, nil, 92, cdmxHTTP(t)),
		app.WithAgenda(agenda2),
		app.WithTareas(repo, repo, httpTxDirecta{}, &httpAvisador{},
			func() (time.Time, time.Time) { return ahoraTareasHTTP, ahoraTareasHTTP },
			httpCobradores{4410: "   "}),
	)
	h2 := mountWithUser(oficinaUser(), svc2)
	require.Equal(t, http.StatusCreated, pedir(t, h2, http.MethodPost, "/visitas/tareas", cuerpoTareaHTTP).Code)
	rec = pedir(t, h2, http.MethodGet, "/visitas/tareas?zona_id=7", "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body))
	require.Len(t, body.Items, 1)
	assert.JSONEq(t, `{"tipo":"pago","id":"88125","cobrador_id":4410,"cobrador_nombre":null,
		"instante":"2026-10-19T18:00:00Z","fecha":"2026-10-19"}`, string(body.Items[0]["atendida_por"]))
}

// httpChoqueInvisible: Buscar nunca ve la tarea y el Insertar choca con la
// PK, como si otra petición con el mismo id la tuviera sin poder leerse.
type httpChoqueInvisible struct{ *httpFakeTareas }

func (r httpChoqueInvisible) Buscar(context.Context, uuid.UUID) (*domain.Tarea, error) {
	return nil, domain.ErrTareaNoEncontrada
}

func (r httpChoqueInvisible) Insertar(context.Context, *domain.Tarea) error {
	return outbound.ErrTareaYaExiste
}

// TestHTTP_CrearTarea_ChoqueSinFilaLegibleEs409_EVIS107: el choque con la PK
// que no se puede comparar responde 409 tarea_already_exists; antes era 500
// con el texto interno "visitas: la tarea ya existe" en el cuerpo.
func TestHTTP_CrearTarea_ChoqueSinFilaLegibleEs409_EVIS107(t *testing.T) {
	t.Parallel()
	base := &httpFakeTareas{filas: map[uuid.UUID]*domain.Tarea{}, ahora: ahoraTareasHTTP}
	repo := httpChoqueInvisible{base}
	av := &httpAvisador{}
	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraTareasHTTP},
		app.WithBajada(nil, nil, 92, cdmxHTTP(t)),
		app.WithAgenda(&httpFakeAgenda{}),
		app.WithTareas(repo, repo, httpTxDirecta{}, av,
			func() (time.Time, time.Time) { return ahoraTareasHTTP, ahoraTareasHTTP.Add(-90 * time.Second) },
			httpCobradores{}),
	)
	h := mountWithUser(oficinaUser(), svc)
	rec := pedir(t, h, http.MethodPost, "/visitas/tareas", cuerpoTareaHTTP)
	require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "code=tarea_already_exists")
	assert.NotContains(t, rec.Body.String(), "visitas: la tarea ya existe", "sin texto interno")
	assert.Empty(t, av.zonas)
}
