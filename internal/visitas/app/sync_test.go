//nolint:misspell // vocabulario español por convención del proyecto.
package app_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── fakes de la bajada ──────────────────────────────────────────────────────

type llamadaBajada struct {
	canal  string
	zona   int
	desde  time.Time
	cursor outbound.CursorBajada
	after  string
	limit  int
	ids    []string
}

type fakeBajada struct {
	llamadas   []llamadaBajada
	pagina     outbound.PaginaBajada
	inventario outbound.InventarioBajada
	ids        []string
	hayMas     bool
	byIDs      []outbound.VisitaBajada
	err        error
}

func (f *fakeBajada) SyncPorZona(_ context.Context, zona int, desde time.Time, c outbound.CursorBajada, limit int) (outbound.PaginaBajada, error) {
	f.llamadas = append(f.llamadas, llamadaBajada{canal: "sync", zona: zona, desde: desde, cursor: c, limit: limit})
	return f.pagina, f.err
}

func (f *fakeBajada) DigestZona(_ context.Context, zona int, desde time.Time) (outbound.InventarioBajada, error) {
	f.llamadas = append(f.llamadas, llamadaBajada{canal: "digest", zona: zona, desde: desde})
	return f.inventario, f.err
}

func (f *fakeBajada) IDsZona(_ context.Context, zona int, desde time.Time, after string, limit int) ([]string, bool, error) {
	f.llamadas = append(f.llamadas, llamadaBajada{canal: "ids", zona: zona, desde: desde, after: after, limit: limit})
	return f.ids, f.hayMas, f.err
}

func (f *fakeBajada) ByIDsZona(_ context.Context, zona int, desde time.Time, ids []string) ([]outbound.VisitaBajada, error) {
	f.llamadas = append(f.llamadas, llamadaBajada{canal: "by-ids", zona: zona, desde: desde, ids: ids})
	return f.byIDs, f.err
}

type fakeEpoch struct {
	valor   int
	err     error
	recurso string
	zona    int
}

func (f *fakeEpoch) Efectivo(_ context.Context, recurso string, zona int) (int, error) {
	f.recurso, f.zona = recurso, zona
	return f.valor, f.err
}

func cdmxApp(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	return loc
}

// 23:30 del 18 de octubre en CDMX = 05:30 del 19 en UTC (Review Focus 2).
var ahoraBajada = time.Date(2026, 10, 19, 5, 30, 0, 0, time.UTC)

func nuevoServicioBajada(t *testing.T, b *fakeBajada, e outbound.SyncEpochRepo, log *bytes.Buffer) *app.Service {
	t.Helper()
	opts := []app.Option{app.WithBajada(b, e, 92, cdmxApp(t))}
	if log != nil {
		opts = append(opts, app.WithLogger(slog.New(slog.NewTextHandler(log, nil))))
	}
	return app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraBajada}, opts...)
}

func codigoDe(t *testing.T, err error) string {
	t.Helper()
	var ae *apperror.Error
	require.ErrorAs(t, err, &ae)
	return ae.Code
}

// ─── desde por omisión (spec §5.4.2, DA-3) ───────────────────────────────────

// TestBajada_DesdePorOmisionEsElMismoEnLosCuatroCanales: sin `desde`, el caso
// de uso aplica hoy − V a las 00:00 del día del NEGOCIO (a las 23:30 locales
// ya es mañana en UTC) y los cuatro canales reciben exactamente el mismo
// instante (I4: "para la misma zona y el mismo desde").
func TestBajada_DesdePorOmisionEsElMismoEnLosCuatroCanales(t *testing.T) {
	t.Parallel()
	b := &fakeBajada{}
	svc := nuevoServicioBajada(t, b, nil, nil)
	ctx := context.Background()

	_, err := svc.SyncVisitasZona(ctx, 7, nil, outbound.CursorBajada{}, 0)
	require.NoError(t, err)
	_, err = svc.DigestVisitasZona(ctx, 7, nil)
	require.NoError(t, err)
	_, _, err = svc.IDsVisitasZona(ctx, 7, nil, "", 0)
	require.NoError(t, err)
	_, err = svc.ByIDsVisitasZona(ctx, 7, nil, []string{"0b9f6c1e-0000-4000-8000-000000000001"})
	require.NoError(t, err)

	esperado := time.Date(2026, 7, 18, 0, 0, 0, 0, cdmxApp(t)).UTC()
	require.Len(t, b.llamadas, 4)
	for _, l := range b.llamadas {
		assert.Equal(t, esperado, l.desde, "canal %s: hoy (18-oct del negocio) − 92 días a las 00:00 CDMX", l.canal)
		assert.Equal(t, 7, l.zona)
	}
}

func TestBajada_DesdeExplicitoSePasaTalCual(t *testing.T) {
	t.Parallel()
	b := &fakeBajada{}
	svc := nuevoServicioBajada(t, b, nil, nil)
	desde := time.Date(2026, 9, 1, 6, 0, 0, 0, time.UTC)
	_, err := svc.SyncVisitasZona(context.Background(), 7, &desde, outbound.CursorBajada{}, 10)
	require.NoError(t, err)
	assert.Equal(t, desde, b.llamadas[0].desde)
	assert.Equal(t, 10, b.llamadas[0].limit)
}

// ─── cursor par (COBRANZA-SYNC.md §2) ────────────────────────────────────────

// TestBajada_AfterIDSinCursorSeRechaza: ningún camino deja CURSOR nulo con
// AFTER_ID no nulo; tampoco se acepta de entrada.
func TestBajada_AfterIDSinCursorSeRechaza(t *testing.T) {
	t.Parallel()
	b := &fakeBajada{}
	svc := nuevoServicioBajada(t, b, nil, nil)
	id := "0b9f6c1e-0000-4000-8000-000000000001"
	_, err := svc.SyncVisitasZona(context.Background(), 7, nil, outbound.CursorBajada{AfterID: &id}, 0)
	require.Error(t, err)
	assert.Equal(t, "visitas_sync_after_id_sin_cursor", codigoDe(t, err))
	assert.Empty(t, b.llamadas, "no consulta la base")
}

func TestBajada_AfterIDQueNoEsUUIDSeRechaza(t *testing.T) {
	t.Parallel()
	b := &fakeBajada{}
	svc := nuevoServicioBajada(t, b, nil, nil)
	c := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	malo := "no-es-uuid"
	_, err := svc.SyncVisitasZona(context.Background(), 7, nil, outbound.CursorBajada{UpdatedAt: &c, AfterID: &malo}, 0)
	require.Error(t, err)
	assert.Equal(t, "visitas_sync_after_id_invalido", codigoDe(t, err))
	assert.Empty(t, b.llamadas)
}

func TestBajada_LimiteDelSync(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		pedido, pasado int
		codigo         string
	}{
		{0, app.LimiteSyncPorOmision, ""},
		{1, 1, ""},
		{app.LimiteSyncMax, app.LimiteSyncMax, ""},
		{app.LimiteSyncMax + 1, 0, "visitas_sync_limite_invalido"},
		{-1, 0, "visitas_sync_limite_invalido"},
	} {
		b := &fakeBajada{}
		svc := nuevoServicioBajada(t, b, nil, nil)
		_, err := svc.SyncVisitasZona(context.Background(), 7, nil, outbound.CursorBajada{}, tc.pedido)
		if tc.codigo != "" {
			require.Error(t, err, "limit=%d", tc.pedido)
			assert.Equal(t, tc.codigo, codigoDe(t, err))
			assert.Empty(t, b.llamadas)
			continue
		}
		require.NoError(t, err, "limit=%d", tc.pedido)
		assert.Equal(t, tc.pasado, b.llamadas[0].limit, "limit=%d", tc.pedido)
	}
	assert.Equal(t, 500, app.LimiteSyncPorOmision)
	assert.Equal(t, 2000, app.LimiteSyncMax)
}

func TestBajada_LimiteDeIDs(t *testing.T) {
	t.Parallel()
	b := &fakeBajada{}
	svc := nuevoServicioBajada(t, b, nil, nil)
	_, _, err := svc.IDsVisitasZona(context.Background(), 7, nil, "", 0)
	require.NoError(t, err)
	assert.Equal(t, 5000, b.llamadas[0].limit)
	_, _, err = svc.IDsVisitasZona(context.Background(), 7, nil, "", 10001)
	require.Error(t, err)
	assert.Equal(t, "visitas_sync_limite_invalido", codigoDe(t, err))
}

// TestBajada_PaginaSeEntregaComoLaArmaElRepo: el caso de uso no toca el
// cursor que arma el repo (CursorTrasPagina); solo agrega epoch y server_now.
func TestBajada_PaginaSeEntregaComoLaArmaElRepo(t *testing.T) {
	t.Parallel()
	c := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	ahora := time.Date(2026, 10, 19, 5, 29, 0, 0, time.UTC)
	b := &fakeBajada{pagina: outbound.PaginaBajada{Cursor: outbound.CursorBajada{UpdatedAt: &c}, Ahora: ahora, Upper: ahora.Add(-30 * time.Second)}}
	svc := nuevoServicioBajada(t, b, &fakeEpoch{valor: 3}, nil)
	p, err := svc.SyncVisitasZona(context.Background(), 7, nil, outbound.CursorBajada{UpdatedAt: &c}, 0)
	require.NoError(t, err)
	require.NotNil(t, p.Cursor.UpdatedAt)
	assert.Equal(t, c, *p.Cursor.UpdatedAt, "página vacía: el cursor recibido")
	assert.Nil(t, p.Cursor.AfterID, "página vacía: after_id nulo")
	assert.Equal(t, ahora, p.ServerNow, "server_now es el ahora de Go de la marca")
	assert.Equal(t, 3, p.SyncEpoch)
	assert.Empty(t, p.Items)
}

// ─── epoch `visitas` (spec §5.4.5) ───────────────────────────────────────────

func TestBajada_EpochEsElDeVisitasYDeLaZona(t *testing.T) {
	t.Parallel()
	e := &fakeEpoch{valor: 4}
	svc := nuevoServicioBajada(t, &fakeBajada{}, e, nil)
	p, err := svc.SyncVisitasZona(context.Background(), 12271, nil, outbound.CursorBajada{}, 0)
	require.NoError(t, err)
	assert.Equal(t, 4, p.SyncEpoch)
	assert.Equal(t, "visitas", e.recurso, "nunca pagos ni ventas")
	assert.Equal(t, 12271, e.zona)
}

// TestBajada_EpochQueFallaEsCeroYSeRegistra: el epoch no puede tumbar una
// página; 0 es "mecanismo apagado" para el teléfono (regla 3 de
// COBRANZA-SYNC.md §3).
func TestBajada_EpochQueFallaEsCeroYSeRegistra(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	svc := nuevoServicioBajada(t, &fakeBajada{}, &fakeEpoch{valor: 9, err: errors.New("fb caído")}, &log)
	p, err := svc.SyncVisitasZona(context.Background(), 7, nil, outbound.CursorBajada{}, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, p.SyncEpoch)
	assert.Contains(t, log.String(), "visitas.sync_epoch.read_failed")
}

func TestBajada_SinRepoDeEpochEsCero(t *testing.T) {
	t.Parallel()
	svc := nuevoServicioBajada(t, &fakeBajada{}, nil, nil)
	p, err := svc.SyncVisitasZona(context.Background(), 7, nil, outbound.CursorBajada{}, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, p.SyncEpoch)
}

func TestBajada_RegistraLaPagina(t *testing.T) {
	t.Parallel()
	var log bytes.Buffer
	svc := nuevoServicioBajada(t, &fakeBajada{}, nil, &log)
	_, err := svc.SyncVisitasZona(context.Background(), 7, nil, outbound.CursorBajada{}, 0)
	require.NoError(t, err)
	assert.Contains(t, log.String(), "visitas.sync.pagina")
	assert.Contains(t, log.String(), "zona=7")
	assert.Contains(t, log.String(), "marca_retenida_s=")
}

// ─── digest ──────────────────────────────────────────────────────────────────

// TestBajada_DigestEsSHA256DeLineasOrdenadasPorIDEnBytes: el hash del
// contrato (plan P2, Tarea 10): líneas "<ID>|<updated_at>" ordenadas por ID
// en bytes, unidas con \n, con updated_at EXACTAMENTE el string del sync.
func TestBajada_DigestEsSHA256DeLineasOrdenadasPorIDEnBytes(t *testing.T) {
	t.Parallel()
	u1 := time.Date(2026, 10, 1, 12, 0, 0, 123400000, time.UTC)
	u2 := time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
	b := &fakeBajada{inventario: outbound.InventarioBajada{Entradas: []outbound.EntradaInventario{
		{IDCrudo: "b0000000-0000-4000-8000-000000000000", UpdatedAt: u2},
		{IDCrudo: "a0000000-0000-4000-8000-000000000000", UpdatedAt: u1},
		{IDCrudo: "B0000000-0000-4000-8000-000000000000", UpdatedAt: u1}, // mayúscula: va ANTES en bytes
	}}}
	svc := nuevoServicioBajada(t, b, nil, nil)
	d, err := svc.DigestVisitasZona(context.Background(), 7, nil)
	require.NoError(t, err)

	lineas := strings.Join([]string{
		"B0000000-0000-4000-8000-000000000000|2026-10-01T12:00:00.1234Z",
		"a0000000-0000-4000-8000-000000000000|2026-10-01T12:00:00.1234Z",
		"b0000000-0000-4000-8000-000000000000|2026-10-02T12:00:00Z",
	}, "\n")
	suma := sha256.Sum256([]byte(lineas))
	assert.Equal(t, hex.EncodeToString(suma[:]), d.Hash)
	assert.Equal(t, 3, d.Count)
	require.NotNil(t, d.MaxUpdatedAt)
	assert.Equal(t, u2, *d.MaxUpdatedAt)
}

func TestBajada_DigestVacio(t *testing.T) {
	t.Parallel()
	svc := nuevoServicioBajada(t, &fakeBajada{}, nil, nil)
	d, err := svc.DigestVisitasZona(context.Background(), 7, nil)
	require.NoError(t, err)
	vacio := sha256.Sum256(nil)
	assert.Equal(t, 0, d.Count)
	assert.Nil(t, d.MaxUpdatedAt)
	assert.Equal(t, hex.EncodeToString(vacio[:]), d.Hash)
}

func TestFormatearUpdatedAt_EsRFC3339NanoUTC(t *testing.T) {
	t.Parallel()
	loc := cdmxApp(t)
	assert.Equal(t, "2026-10-18T05:30:00.1234Z", app.FormatearUpdatedAt(time.Date(2026, 10, 17, 23, 30, 0, 123400000, loc)))
	assert.Equal(t, "2026-10-18T05:30:00Z", app.FormatearUpdatedAt(time.Date(2026, 10, 18, 5, 30, 0, 0, time.UTC)))
}

// ─── by-ids ──────────────────────────────────────────────────────────────────

func TestBajada_ByIDs(t *testing.T) {
	t.Parallel()
	b := &fakeBajada{}
	svc := nuevoServicioBajada(t, b, nil, nil)
	ctx := context.Background()

	_, err := svc.ByIDsVisitasZona(ctx, 7, nil, nil)
	require.Error(t, err)
	assert.Equal(t, "visitas_sync_ids_requeridos", codigoDe(t, err))

	_, err = svc.ByIDsVisitasZona(ctx, 7, nil, []string{"no-es-uuid"})
	require.Error(t, err)
	assert.Equal(t, "visitas_sync_id_invalido", codigoDe(t, err))

	muchos := make([]string, app.MaxIDsByIDsBajada+1)
	for i := range muchos {
		muchos[i] = "0b9f6c1e-0000-4000-8000-000000000001"
	}
	_, err = svc.ByIDsVisitasZona(ctx, 7, nil, muchos)
	require.Error(t, err)
	assert.Equal(t, "visitas_sync_ids_demasiados", codigoDe(t, err))
	assert.Empty(t, b.llamadas)
	assert.Equal(t, 100, app.MaxIDsByIDsBajada, "el mismo tope que el by-ids de P1: 100 × 37 B ≈ 3.7 KB de URL")

	// El texto del id viaja tal cual (sin pasar por uuid.String()): el repo
	// compara el texto de la base.
	_, err = svc.ByIDsVisitasZona(ctx, 7, nil, []string{"0B9F6C1E-0000-4000-8000-000000000001"})
	require.NoError(t, err)
	assert.Equal(t, []string{"0B9F6C1E-0000-4000-8000-000000000001"}, b.llamadas[0].ids)
}

// ─── sin configurar ──────────────────────────────────────────────────────────

func TestBajada_SinConfigurarNoRespondeVacio(t *testing.T) {
	t.Parallel()
	svc := app.NewService(newFakeVisitasRepo(), &fakeClock{t: ahoraBajada})
	ctx := context.Background()
	_, err := svc.SyncVisitasZona(ctx, 7, nil, outbound.CursorBajada{}, 0)
	require.ErrorIs(t, err, app.ErrBajadaNoConfigurada)
	_, err = svc.DigestVisitasZona(ctx, 7, nil)
	require.ErrorIs(t, err, app.ErrBajadaNoConfigurada)
	_, _, err = svc.IDsVisitasZona(ctx, 7, nil, "", 0)
	require.ErrorIs(t, err, app.ErrBajadaNoConfigurada)
	_, err = svc.ByIDsVisitasZona(ctx, 7, nil, []string{"0b9f6c1e-0000-4000-8000-000000000001"})
	require.ErrorIs(t, err, app.ErrBajadaNoConfigurada)
}

func TestBajada_ErrorDelRepoSePropaga(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	svc := nuevoServicioBajada(t, &fakeBajada{err: boom}, nil, nil)
	_, err := svc.SyncVisitasZona(context.Background(), 7, nil, outbound.CursorBajada{}, 0)
	require.ErrorIs(t, err, boom)
}

// TestBajada_ByIDsAceptaExactamenteElTope_EVIS070: 100 ids pasan al repo.
// Mutante vivo de gremlins en T12 sin base (sync.go:257, `>` → `>=`); la
// prueba e2e ByIDsAceptaCienIDs lo mata solo con Firebird.
func TestBajada_ByIDsAceptaExactamenteElTope_EVIS070(t *testing.T) {
	t.Parallel()
	b := &fakeBajada{}
	svc := nuevoServicioBajada(t, b, nil, nil)
	ids := make([]string, app.MaxIDsByIDsBajada)
	for i := range ids {
		ids[i] = "0b9f6c1e-0000-4000-8000-000000000001"
	}
	_, err := svc.ByIDsVisitasZona(context.Background(), 7, nil, ids)
	require.NoError(t, err)
	require.Len(t, b.llamadas, 1)
	assert.Len(t, b.llamadas[0].ids, app.MaxIDsByIDsBajada)
}

// TestHashInventario_VectorDelTelefono pins the digest hash to the vector the
// phone's VisitasZonaReconcilerTest asserts (P2 Tarea 18, E-APP-109): if
// either side changes how it builds the lines, sorts or encodes, one of the two
// tests goes red. The rows are given out of order on purpose.
func TestHashInventario_VectorDelTelefono(t *testing.T) {
	t.Parallel()

	u1, err := time.Parse(time.RFC3339Nano, "2026-10-16T18:00:00.123456Z")
	require.NoError(t, err)
	u2, err := time.Parse(time.RFC3339Nano, "2026-10-16T19:00:00Z")
	require.NoError(t, err)

	got := app.HashInventario([]outbound.EntradaInventario{
		{IDCrudo: "6f1c2a3b-0000-4000-8000-000000000002", UpdatedAt: u2},
		{IDCrudo: "6f1c2a3b-0000-4000-8000-000000000001", UpdatedAt: u1},
	})

	assert.Equal(t, "70e84806bbb23f9a1f2be8ae4da76dd1dffd658f90bb90aae551bf8b9dce7af4", got)
	assert.Equal(t, "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855", app.HashInventario(nil))
}
