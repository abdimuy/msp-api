package main

import (
	"context"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	visitasfb "github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

type relojFijoWiring struct{ t time.Time }

func (r relojFijoWiring) Now() time.Time { return r.t }

// TestVisitasWiring_EVIS056_ElRepoEsElDuenoDeLaTransaccion: el TxRunner del
// servicio de visitas es el repo (Repo.RunInTx, que autocomprueba la estampa
// y reestampa), no el *firebird.TxManager compartido. Con el TxManager el
// camino con fotos escribiría sin ninguna de las reglas de E-VIS-056.
func TestVisitasWiring_EVIS056_ElRepoEsElDuenoDeLaTransaccion(t *testing.T) {
	t.Parallel()
	tipo := reflect.TypeOf(provideVisitasService)
	recibeRepo := false
	for i := range tipo.NumIn() {
		recibeRepo = recibeRepo || tipo.In(i) == reflect.TypeOf(&visitasfb.Repo{})
		assert.NotEqual(t, "*firebird.TxManager", tipo.In(i).String(), "parámetro %d", i)
	}
	assert.True(t, recibeRepo, "provideVisitasService recibe el *visitasfb.Repo como TxRunner")
}

// TestVisitasWiring_EVIS056_RetrasoDeLaConfiguracion: N sale de
// VISITAS_BAJADA_RETRASO y llega al repo (la marca y los umbrales).
func TestVisitasWiring_EVIS056_RetrasoDeLaConfiguracion(t *testing.T) {
	t.Parallel()
	ahora := time.Date(2026, 10, 18, 17, 0, 0, 0, time.UTC)
	cfg := &config.Config{}
	cfg.Visitas.RetrasoBajada = 45 * time.Second
	r := provideVisitasRepoConcrete(nil, relojFijoWiring{t: ahora}, cfg)
	assert.Equal(t, ahora.Add(-45*time.Second), r.LeerMarcaSegura().Upper)
}

// fakeBajadaWiring registra el desde que recibe el canal.
type fakeBajadaWiring struct{ desde time.Time }

func (f *fakeBajadaWiring) SyncPorZona(_ context.Context, _ int, desde time.Time, _ visitasoutbound.CursorBajada, _ int) (visitasoutbound.PaginaBajada, error) {
	f.desde = desde
	return visitasoutbound.PaginaBajada{}, nil
}

func (f *fakeBajadaWiring) DigestZona(context.Context, int, time.Time) (visitasoutbound.InventarioBajada, error) {
	return visitasoutbound.InventarioBajada{}, nil
}

func (f *fakeBajadaWiring) IDsZona(context.Context, int, time.Time, string, int) ([]string, bool, error) {
	return nil, false, nil
}

func (f *fakeBajadaWiring) ByIDsZona(context.Context, int, time.Time, []string) ([]visitasoutbound.VisitaBajada, error) {
	return nil, nil
}

type epochWiring struct{ recurso string }

func (e *epochWiring) Efectivo(_ context.Context, recurso string, _ int) (int, error) {
	e.recurso = recurso
	return 7, nil
}

// TestVisitasWiring_BajadaConVDeLaConfiguracionYZonaDelNegocio (P2 Tarea 10):
// la bajada queda cableada en el servicio, su V sale de
// VISITAS_BAJADA_VENTANA_DIAS y "hoy" es el día de America/Mexico_City (a las
// 23:30 locales ya es mañana en UTC), y el epoch es el de 'visitas'.
func TestVisitasWiring_BajadaConVDeLaConfiguracionYZonaDelNegocio(t *testing.T) {
	t.Parallel()
	cfg := &config.Config{}
	cfg.Visitas.VentanaBajadaDias = 10
	ahora := time.Date(2026, 10, 19, 5, 30, 0, 0, time.UTC) // 18-oct 23:30 en CDMX
	b, e := &fakeBajadaWiring{}, &epochWiring{}
	svc := visitasapp.NewService(nil, relojFijoWiring{t: ahora}, opcionBajadaVisitas(b, e, cfg))
	p, err := svc.SyncVisitasZona(context.Background(), 12271, nil, visitasoutbound.CursorBajada{}, 0)
	require.NoError(t, err)
	assert.Equal(t, time.Date(2026, 10, 8, 0, 0, 0, 0, firebird.BusinessTZ()).UTC(), b.desde)
	assert.Equal(t, 7, p.SyncEpoch)
	assert.Equal(t, "visitas", e.recurso)

	tipo := reflect.TypeOf(provideVisitasService)
	var tienePool, tieneCfg bool
	for i := range tipo.NumIn() {
		tienePool = tienePool || tipo.In(i) == reflect.TypeOf(&firebird.Pool{})
		tieneCfg = tieneCfg || tipo.In(i) == reflect.TypeOf(&config.Config{})
	}
	assert.True(t, tienePool && tieneCfg, "provideVisitasService recibe el pool (epoch) y la configuración (V)")
}

// TestVisitasWiring_AgendaCableadaConElRepo_EVIS069 (P2 Tarea 11): el servicio
// que arma la composición tiene la agenda cableada al repositorio de
// Firebird. Sin WithAgenda responde visitas_agenda_no_configurada. Corre
// contra la base (FB_DATABASE); solo lee una zona vacía.
func TestVisitasWiring_AgendaCableadaConElRepo_EVIS069(t *testing.T) {
	t.Parallel()
	if os.Getenv("FB_DATABASE") == "" {
		t.Skip("FB_DATABASE no definido")
	}
	pool := fbtestutil.NewTestFirebirdPool(t)
	cfg := &config.Config{}
	cfg.Visitas.VentanaBajadaDias = 92
	reloj := relojFijoWiring{t: time.Date(2026, 10, 19, 18, 0, 0, 0, time.UTC)}
	repo := visitasfb.New(pool, reloj)
	svc := provideVisitasService(repo, repo, nil, repo, reloj, nil, pool, cfg, visitasoutbound.AvisadorNulo{})
	got, err := svc.AgendaDeZona(context.Background(), 989898, "")
	require.NoError(t, err, "la agenda está cableada")
	assert.NotNil(t, got)
	assert.Empty(t, got)
}
