package confighttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	configapp "github.com/abdimuy/msp-api/internal/config/app"
	configdomain "github.com/abdimuy/msp-api/internal/config/domain"
)

// fakeZonasExcluidas es un outbound.ZonasExcluidasDesempenoRepo en memoria; el
// valor cero sirve y es seguro entre goroutines.
type fakeZonasExcluidas struct {
	mu    sync.Mutex
	filas map[int]configdomain.ZonaExcluidaDesempeno
}

func (f *fakeZonasExcluidas) ListarZonasExcluidasDesempeno(_ context.Context) ([]configdomain.ZonaExcluidaDesempeno, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]configdomain.ZonaExcluidaDesempeno, 0, len(f.filas))
	for _, z := range f.filas {
		z.ZonaNombre = "MAYOREO"
		out = append(out, z)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ZonaID < out[j].ZonaID })
	return out, nil
}

func (f *fakeZonasExcluidas) AgregarZonaExcluidaDesempeno(_ context.Context, z configdomain.ZonaExcluidaDesempeno) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.filas == nil {
		f.filas = map[int]configdomain.ZonaExcluidaDesempeno{}
	}
	if _, ya := f.filas[z.ZonaID]; !ya {
		f.filas[z.ZonaID] = z
	}
	return nil
}

func (f *fakeZonasExcluidas) QuitarZonaExcluidaDesempeno(_ context.Context, zonaID int) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.filas, zonaID)
	return nil
}

// catalogoSinZona reporta que ninguna zona existe.
type catalogoSinZona struct{ fakeCatalogoReader }

func (catalogoSinZona) ZonaExiste(_ context.Context, _ int) (bool, error) { return false, nil }

type itemZonaExcluida struct {
	ZonaID     int    `json:"zona_id"`
	ZonaNombre string `json:"zona_nombre"`
	CreatedAt  string `json:"created_at"`
}

func hacer(t *testing.T, h http.Handler, metodo, ruta string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(metodo, ruta, http.NoBody))
	return rec
}

func TestZonasExcluidasDesempeno_PutIdempotenteListaYDelete(t *testing.T) {
	t.Parallel()
	catalogo := &fakeCatalogoReader{}
	repo := &fakeZonasExcluidas{}
	reloj := time.Date(2026, 10, 16, 15, 0, 0, 0, time.UTC)
	svc := configapp.NewService(newFakeConfigRepo(), catalogo, &fakeUsuariosReader{}, catalogo, catalogo,
		repo, func() time.Time { return reloj })
	cu := fullPerms()
	r := buildRouter(svc, &cu)
	const ruta = "/config/desempeno/zonas-excluidas"

	for range 2 { // idempotente: la segunda vez también 200
		rec := hacer(t, r, http.MethodPut, ruta+"/23301")
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var item itemZonaExcluida
		require.NoError(t, json.NewDecoder(rec.Body).Decode(&item))
		assert.Equal(t, 23301, item.ZonaID)
		assert.Equal(t, "MAYOREO", item.ZonaNombre)
		assert.Equal(t, "2026-10-16T15:00:00Z", item.CreatedAt)
	}

	rec := hacer(t, r, http.MethodGet, ruta)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var lista struct {
		Items []itemZonaExcluida `json:"items"`
	}
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&lista))
	require.Len(t, lista.Items, 1)
	assert.Equal(t, 23301, lista.Items[0].ZonaID)

	for range 2 { // idempotente
		rec = hacer(t, r, http.MethodDelete, ruta+"/23301")
		require.Equal(t, http.StatusNoContent, rec.Code, rec.Body.String())
	}
	rec = hacer(t, r, http.MethodGet, ruta)
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&lista))
	assert.Empty(t, lista.Items)
}

func TestZonasExcluidasDesempeno_ListaVaciaEsArregloNoNull(t *testing.T) {
	t.Parallel()
	catalogo := &fakeCatalogoReader{}
	svc := configapp.NewService(newFakeConfigRepo(), catalogo, &fakeUsuariosReader{}, catalogo, catalogo,
		&fakeZonasExcluidas{}, time.Now)
	cu := fullPerms()
	rec := hacer(t, buildRouter(svc, &cu), http.MethodGet, "/config/desempeno/zonas-excluidas")
	require.Equal(t, http.StatusOK, rec.Code)
	var cuerpo map[string]json.RawMessage
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&cuerpo))
	assert.JSONEq(t, `[]`, string(cuerpo["items"]))
}

func TestZonasExcluidasDesempeno_PutZonaInexistente404(t *testing.T) {
	t.Parallel()
	catalogo := &catalogoSinZona{}
	repo := &fakeZonasExcluidas{}
	svc := configapp.NewService(newFakeConfigRepo(), catalogo, &fakeUsuariosReader{}, catalogo, catalogo,
		repo, time.Now)
	cu := fullPerms()
	rec := hacer(t, buildRouter(svc, &cu), http.MethodPut, "/config/desempeno/zonas-excluidas/99999")
	require.Equal(t, http.StatusNotFound, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), "code=zona_no_existe")
	assert.Empty(t, repo.filas)
}

func TestZonasExcluidasDesempeno_ZonaIdInvalido422(t *testing.T) {
	t.Parallel()
	catalogo := &fakeCatalogoReader{}
	svc := configapp.NewService(newFakeConfigRepo(), catalogo, &fakeUsuariosReader{}, catalogo, catalogo,
		&fakeZonasExcluidas{}, time.Now)
	cu := fullPerms()
	r := buildRouter(svc, &cu)
	for _, m := range []string{http.MethodPut, http.MethodDelete} {
		rec := hacer(t, r, m, "/config/desempeno/zonas-excluidas/no-es-entero")
		assert.Equal(t, http.StatusUnprocessableEntity, rec.Code, m+" "+rec.Body.String())
	}
}

// listaVacia simula que la fila desaparece entre el insert y la relectura
// (DELETE concurrente): el PUT no responde 200 con el cuerpo vacío.
type listaVacia struct{ fakeZonasExcluidas }

func (*listaVacia) ListarZonasExcluidasDesempeno(_ context.Context) ([]configdomain.ZonaExcluidaDesempeno, error) {
	return nil, nil
}

func TestZonasExcluidasDesempeno_PutSiLaFilaDesapareceDevuelveElItem(t *testing.T) {
	t.Parallel()
	catalogo := &fakeCatalogoReader{}
	reloj := time.Date(2026, 10, 16, 15, 0, 0, 0, time.UTC)
	svc := configapp.NewService(newFakeConfigRepo(), catalogo, &fakeUsuariosReader{}, catalogo, catalogo,
		&listaVacia{}, func() time.Time { return reloj })
	cu := fullPerms()
	rec := hacer(t, buildRouter(svc, &cu), http.MethodPut, "/config/desempeno/zonas-excluidas/23301")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var item itemZonaExcluida
	require.NoError(t, json.NewDecoder(rec.Body).Decode(&item))
	assert.Equal(t, 23301, item.ZonaID)
	assert.Equal(t, "2026-10-16T15:00:00Z", item.CreatedAt)
}
