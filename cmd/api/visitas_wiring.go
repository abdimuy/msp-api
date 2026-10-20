//nolint:misspell // visitas vocabulary is Spanish per project convention.
package main

import (
	"context"
	"io"
	"log/slog"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/eventbus"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	ventasoutbound "github.com/abdimuy/msp-api/internal/ventas/ports/outbound"
	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	visitasfb "github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfcm"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasstorage"
	visitasoutbound "github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// provideVisitasClock returns the production UTC clock for the visitas module.
func provideVisitasClock() visitasoutbound.Clock {
	return visitasoutbound.ProductionClock{}
}

// provideVisitasAvisador builds the FCM v1 alarm clock of the tareas channel
// (spec §6.4, P3 Tarea 6). It NEVER stops the boot: with TAREAS_FCM_ENABLED
// off, with FCM_CREDENTIALS_FILE empty, or with a credential that does not
// load, it returns visitasoutbound.AvisadorNulo — the phones still get every
// tarea through the 15-minute periodic sync, only later. The credential is
// installed on the server by the owner; nothing here reads its content
// beyond handing the path to the Firebase SDK.
func provideVisitasAvisador(cfg *config.Config) visitasoutbound.AvisadorDeZona {
	return construirAvisadorDeZona(cfg, slog.Default())
}

// construirAvisadorDeZona is provideVisitasAvisador with the logger injected,
// so the tests can see the credencial_invalida line on a handler of their own.
func construirAvisadorDeZona(cfg *config.Config, log *slog.Logger) visitasoutbound.AvisadorDeZona {
	if !cfg.Visitas.TareasFCMEnabled {
		log.Info("tareas.fcm apagado", "motivo", "bandera_apagada")
		return visitasoutbound.AvisadorNulo{}
	}
	if cfg.Visitas.FCMCredentialsFile == "" {
		log.Warn("tareas.fcm apagado", "motivo", "sin_ruta_de_credencial")
		return visitasoutbound.AvisadorNulo{}
	}
	a, err := visitasfcm.NuevoDesdeCredencial(context.Background(), cfg.Visitas.FCMCredentialsFile, log)
	if err != nil {
		log.Error("tareas.fcm credencial_invalida", "error", err)
		return visitasoutbound.AvisadorNulo{}
	}
	log.Info("tareas.fcm encendido")
	return a
}

// provideVisitasRepoConcrete builds the Firebird-backed repo. It is exposed
// as a concrete type so both visitas ports below are satisfied by the SAME
// instance — the visita row and its images must be able to share one
// transaction, and two separately-constructed repos would only make that
// harder to see. The clock is the repo's source of UPDATED_AT, which it
// reads inside each write transaction (spec §5.4.4-2), and of "ahora" in the
// download's safe mark; VISITAS_BAJADA_RETRASO is N of that mark (E-VIS-056).
func provideVisitasRepoConcrete(pool *firebird.Pool, clock visitasoutbound.Clock, cfg *config.Config) *visitasfb.Repo {
	return visitasfb.New(pool, clock, visitasfb.WithRetrasoBajada(cfg.Visitas.RetrasoBajada))
}

// provideVisitasRepo exposes the concrete repo as the VisitasRepo port.
func provideVisitasRepo(r *visitasfb.Repo) visitasoutbound.VisitasRepo { return r }

// provideVisitasImagenesRepo exposes the same concrete repo as the child
// collection port over MSP_VISITAS_IMAGENES.
func provideVisitasImagenesRepo(r *visitasfb.Repo) visitasoutbound.VisitasImagenesRepo { return r }

// provideVisitasStorage wraps the shared ventas FilesystemProvider in a
// visitas-shaped adapter. All three modules that store blobs — ventas,
// cobranza and now visitas — write under the same STORAGE_DIR tree, but each
// sees only its own port interface so the vertical-slice boundary holds
// (CLAUDE.md §2). Exactly the arrangement provideCobranzaStorage already uses.
func provideVisitasStorage(ventasStorage ventasoutbound.StorageProvider) visitasoutbound.StorageProvider {
	return &visitasStorageAdapter{inner: ventasStorage}
}

// provideVisitasService assembles the visitas command service, including the
// photo path. Its TxRunner is the visitas repo itself, NOT the shared
// *firebird.TxManager: Repo.RunInTx is the owner that checks the UPDATED_AT
// stamp at the end of the transaction, retries it, and stamps again after a
// late COMMIT (E-VIS-056). With the plain TxManager none of that would run
// for the photo path.
// The bus is the SAME process-wide *eventbus.Bus cobranza publishes to — one
// bus, distinct topics. It moved to internal/platform when visitas needed it,
// because depguard forbids importing another module's app package and the
// answer to that rule is to relocate shared infrastructure, not to weaken it.
//
// The same repo is the download by zona (P2 Tarea 10): its four channels,
// the epoch of MSP_CFG_SYNC_EPOCH ('visitas') and V from the config. And it
// is the server agenda's read side (P2 Tarea 11, E-VIS-069), which takes V and
// the business zone from the download.
func provideVisitasService(
	repo visitasoutbound.VisitasRepo,
	imagenes visitasoutbound.VisitasImagenesRepo,
	storage visitasoutbound.StorageProvider,
	tx *visitasfb.Repo,
	clock visitasoutbound.Clock,
	bus *eventbus.Bus,
	pool *firebird.Pool,
	cfg *config.Config,
	avisador visitasoutbound.AvisadorDeZona,
) *visitasapp.Service {
	opts := []visitasapp.Option{
		visitasapp.WithImagenes(imagenes, storage, tx),
		visitasapp.WithEventBus(bus),
		opcionBajadaVisitas(tx, visitasfb.NewSyncEpochRepo(pool), cfg),
		visitasapp.WithAgenda(tx),
	}
	if o := opcionTareasVisitas(tx, avisador); o != nil {
		opts = append(opts, o)
	}
	return visitasapp.NewService(repo, clock, opts...)
}

// opcionTareasVisitas wires the office tareas (P3 Tarea 5, E-VIS-100) on the
// SAME *visitasfb.Repo: it is the TareasRepo, the TxRunner of the replacement
// (cancel + insert in one transaction), the safe mark of the download
// (LeerMarcaSegura, read before each channel), the TareasBajadaRepo and the cobradores catalog. The
// avisador is the FCM alarm clock (AvisadorNulo when off).
//
// PROVISIONAL until the repository of P3 Tarea 4 is merged: the TareasRepo
// methods live on that branch, so the assertion is made at run time and,
// without them, the tareas stay unwired — their endpoints answer 500
// visitas_tareas_no_configuradas, never an empty list — and the boot logs it.
// Once Tarea 4 is merged this becomes a plain call
// (TestWiring_TareasCableadas pins which of the two holds).
func opcionTareasVisitas(repo *visitasfb.Repo, avisador visitasoutbound.AvisadorDeZona) visitasapp.Option {
	tareas, ok := any(repo).(visitasoutbound.TareasRepo)
	bajada, okB := any(repo).(visitasoutbound.TareasBajadaRepo)
	if !ok || !okB {
		slog.Warn("visitas.tareas sin_cablear", "motivo", "repositorio_de_tareas_ausente")
		return nil
	}
	marca := func() (time.Time, time.Time) {
		m := repo.LeerMarcaSegura()
		return m.Ahora, m.Upper
	}
	return visitasapp.WithTareas(tareas, bajada, repo, avisador, marca, repo)
}

// opcionBajadaVisitas wires the visitas download: V is
// VISITAS_BAJADA_VENTANA_DIAS (changing it changes the WHERE and obliges a
// bump of the 'visitas' epoch, COBRANZA-SYNC.md §3) and "hoy" is the
// business's day in firebird.BusinessTZ().
func opcionBajadaVisitas(bajada visitasoutbound.BajadaVisitasRepo, epoch visitasoutbound.SyncEpochRepo, cfg *config.Config) visitasapp.Option {
	return visitasapp.WithBajada(bajada, epoch, cfg.Visitas.VentanaBajadaDias, firebird.BusinessTZ())
}

// visitasStorageAdapter re-packs a ventas StorageProvider as a visitas one.
// The method shapes are identical; only the StorageObject type differs, and
// it differs precisely because neither module may import the other's ports.
type visitasStorageAdapter struct {
	inner ventasoutbound.StorageProvider
}

func (a *visitasStorageAdapter) Store(ctx context.Context, key, contentType string, sizeBytes int64, body io.Reader) error {
	return a.inner.Store(ctx, key, contentType, sizeBytes, body)
}

func (a *visitasStorageAdapter) Get(ctx context.Context, key string) (visitasoutbound.StorageObject, error) {
	obj, err := a.inner.Get(ctx, key)
	if err != nil {
		return visitasoutbound.StorageObject{}, err
	}
	return visitasoutbound.StorageObject{
		Body:        obj.Body,
		ContentType: obj.ContentType,
		SizeBytes:   obj.SizeBytes,
	}, nil
}

func (a *visitasStorageAdapter) Delete(ctx context.Context, key string) error {
	return a.inner.Delete(ctx, key)
}

// Exists reports whether the blob at key is on disk right now (E-VIS-022).
// The logic — Get, close the body at once, storage_object_not_found → false,
// any other failure → error, and its two costs — lives in
// visitasstorage.ExistsViaGet, shared with the E2E test adapter so the two
// cannot diverge.
func (a *visitasStorageAdapter) Exists(ctx context.Context, key string) (bool, error) {
	return visitasstorage.ExistsViaGet(ctx, key, func(ctx context.Context, key string) (io.ReadCloser, error) {
		obj, err := a.inner.Get(ctx, key)
		if err != nil {
			return nil, err
		}
		return obj.Body, nil
	})
}
