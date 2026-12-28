// Package main is the API server entry point.
//
// Run subcommands:
//
//	msp-api serve      run the HTTP server (default).
//	msp-api version    print build metadata and exit.
package main

import (
	"fmt"
	"log/slog"
	"os"

	// Embed the IANA tz database in the binary so business timezones like
	// America/Mexico_City load on Windows Server, which ships no system
	// zoneinfo. Without this, firebird.BusinessTZ panics at runtime.
	_ "time/tzdata"

	"github.com/spf13/cobra"
	"go.uber.org/fx"
	"go.uber.org/fx/fxevent"

	"github.com/abdimuy/msp-api/internal/garantias"
	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/healthcheck"
	idempotencyfb "github.com/abdimuy/msp-api/internal/platform/idempotency/firebird"
	"github.com/abdimuy/msp-api/internal/platform/lifecycle"
	"github.com/abdimuy/msp-api/internal/platform/logger"
	"github.com/abdimuy/msp-api/internal/platform/outboxfb"
)

// Build metadata, populated via -ldflags at compile time. See Makefile.
var (
	version   = "dev"
	buildTime = "unknown"
)

func main() {
	root := &cobra.Command{
		Use:   "msp-api",
		Short: "msp-api server and tooling",
	}
	root.AddCommand(serveCmd(), versionCmd(), authBootstrapCmd())

	if err := root.Execute(); err != nil {
		_, _ = fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func versionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print build metadata and exit",
		RunE: func(_ *cobra.Command, _ []string) error {
			_, err := fmt.Printf("msp-api %s (built %s)\n", version, buildTime)
			return err
		},
	}
}

func serveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "serve",
		Short: "Run the HTTP API server",
		RunE: func(cmd *cobra.Command, _ []string) error {
			// main prints the returned error to stderr and exits 1; cobra
			// must not print it again or dump the usage text.
			cmd.SilenceUsage = true
			cmd.SilenceErrors = true
			app := fx.New(appOptions()...)
			// provideLogger has already installed the API logger as the
			// slog default while fx.New built the event logger, so the
			// failure lands in api.log with everything else.
			return runApp(app, slog.Default())
		},
	}
}

// appOptions returns the fx.Options that build the application graph.
func appOptions() []fx.Option {
	return []fx.Option{
		fx.Provide(
			config.Load,
			provideLogger,
			provideFirebirdPool,
			provideFirebirdPoolWatchdog,
			provideFirebirdTxManager,
			provideHealthService,
			provideOutboxRegistry,
			provideOutboxDispatcher,
			provideAuthUsuarioRepo,
			provideAuthRolRepo,
			provideAuthPermisoRepo,
			provideAuthClock,
			provideAuthFirebase,
			provideAuthNombreResolver,
			provideUserDeactivatedHandler,
			provideAuthOutboxEnqueuer,
			provideAuthService,
			provideGarantiasUsuarioFn,
			provideGarantiasPermisoFn,
			provideGarantiasVentas,
			provideClientesVentasConArticulos,
			provideIdempotencyStore,
			provideIdempotencyStoreConcrete,
			provideIdempotencyJanitor,
			provideVentasRepo,
			provideVentasClienteChecker,
			provideVentasUsuarioChecker,
			provideVentasStorage,
			provideVentasClock,
			provideVentasOutboxEnqueuer,
			provideVentasEventReader,
			provideVentasUsuarioResolver,
			provideVentasAlmacenResolver,
			provideVentasZonaNombreResolver,
			provideVentasFaseResolver,
			provideVentasImageProcessor,
			provideVentasAplicarConfig,
			provideVentasMicrosipWriter,
			provideVentasMicrosipClienteWriter,
			provideVentasSearchIndex,
			provideVentasVendedoresRoster,
			provideVentasUsuarioEmailResolver,
			provideVentasReindexHandlers,
			provideVentasReconcileWorker,
			provideInventarioTraspasoRepo,
			provideInventarioExistenciaQuery,
			provideInventarioFolioMinter,
			provideInventarioAlmacenRepo,
			provideInventarioClock,
			provideInventarioOutboxEnqueuer,
			provideInventarioService,
			provideInventarioServiceAdapter,
			provideVentasInventarioAdapter,
			provideVentasService,
			provideMicrosipAlmacenRepo,
			provideMicrosipZonaRepo,
			provideMicrosipCiudadRepo,
			provideMicrosipService,
			provideMicrosipCatalogo,
			provideArchivoReader,
			provideArchivoStore,
			provideArchivoIndice,
			provideArchivoService,
			provideArchivoIndexador,
			provideVentasArchivoResumenes,
			provideCobranzaSaldosRepo,
			provideCobranzaPagosRepo,
			provideCobranzaVentasRepo,
			provideCobranzaRecomputer,
			provideCobranzaPagosRecomputer,
			provideCobranzaSaldosLister,
			provideCobranzaPagosLister,
			provideCobranzaSaldosTombstoneCleaner,
			provideCobranzaPagosTombstoneCleaner,
			provideCobranzaPagosReconcileRepo,
			provideCobranzaSaldosReconcileRepo,
			provideCobranzaErrorsRepo,
			provideCobranzaSyncEpochRepo,
			provideCobranzaDiaCobroRepo,
			provideVentasDiasAcordadosReader,
			provideCobranzaDiasAcordados,
			provideCobranzaClock,
			provideCobranzaReconcilerConfig,
			provideCobranzaPagosRecibidosRepo,
			provideCobranzaPagosRecibidosPort,
			provideCobranzaPagosImagenesPort,
			provideCobranzaMicrosipPagoWriter,
			provideCobranzaStorage,
			provideCobranzaService,
			provideCobranzaReconciler,
			provideCobranzaPagoRetryWorker,
			provideCobranzaEventBus,
			// Analytics module.
			provideAnalyticsRepo,
			provideAnalyticsWinbackRepo,
			provideAnalyticsMicrosipReader,
			provideAnalyticsClock,
			provideAnalyticsTxRunner,
			provideAnalyticsNarrativaRepo,
			provideAnalyticsCarteraRepo,
			provideAnalyticsService,
			provideAnalyticsRefreshWorker,
			// LLM client + analytics narrativa worker (Fase 2).
			provideLLMClient,
			provideAnalyticsNarrativeGenerator,
			provideAnalyticsNarrativaWorker,
			// Meilisearch.
			provideMeilisearchClient,
			// Clients hub module.
			provideClientesRepo,
			provideClientesClock,
			provideClientesAnalyticsClient,
			provideClientesDirectoryIndex,
			provideClientesService,
			provideClientesDirectoryReconcileWorker,
			// Rutas module.
			provideRutasRepo,
			provideCobranzaRutasRepo,
			provideCalendarioCobradorClient,
			provideRutasService,
			// Config module.
			provideConfigRepo,
			provideConfigUsuariosReader,
			provideConfigService,
			// Reactivación module (R7).
			provideReactivacionRepo,
			provideReactivacionCohorteRepo,
			provideReactivacionUniversoReader,
			provideReactivacionMensajeRepo,
			provideReactivacionClock,
			provideReactivacionTxRunner,
			provideReactivacionSender,
			provideReactivacionRand,
			provideReactivacionGobernador,
			provideReactivacionOpener,
			provideReactivacionCopilotoRepo,
			provideReactivacionConversacionRepo,
			provideReactivacionDecisionRepo,
			provideReactivacionNotaReader,
			provideReactivacionClienteFactsReader,
			provideReactivacionCategoriasClienteReader,
			provideReactivacionCopilotoLLM,
			provideReactivacionNBPReader,
			provideReactivacionService,
			provideReactivacionEnvioWorker,
			provideFbEventSource,
			provideCobranzaPagosChangelogRepo,
			provideCobranzaSaldosChangelogRepo,
			provideFbEventListener,
			provideFailedIntentStore,
			provideFailedIntentStoreInterface,
			provideFailedIntentBlobStorage,
			provideFailedIntentBlobStorageInterface,
			provideFailedIntentResumenExtractor,
			provideFailedIntentCapturas,
			provideSettableReplayDispatcher,
			provideReplayDispatcher,
			provideFailedIntentUsuarioLookup,
			provideFailedIntentHTTPService,
			provideFailedIntentResolutionChecker,
			provideFailedIntentJanitor,
			// Flota module — bitácora de asignaciones de camioneta.
			provideFlotaRepo,
			provideFlotaTxRunner,
			provideFlotaClock,
			provideFlotaRosterReader,
			provideFlotaService,
			provideFlotaSnapshotWorker,
			// Semanas module — vigilante del espejo (apagado por defecto).
			provideSemanasVigilante,
			// Visitas module.
			provideVisitasClock,
			provideVisitasRepoConcrete,
			provideVisitasRepo,
			provideVisitasImagenesRepo,
			provideVisitasStorage,
			provideVisitasService,
			// Despertador FCM de tareas (P3 Tarea 6); lo inyecta el servicio
			// de tareas. Sin consumidor, fx no lo construye.
			provideVisitasAvisador,
			// Desempeño de cobradores (solo lectura).
			provideDesempenoService,
			provideRootHandler,
			provideHTTPServer,
		),
		garantias.Module(),
		fx.Invoke(
			registerFirebirdLifecycle,
			registerFirebirdPoolWatchdogLifecycle,
			registerAuthOutboxHandlers,
			registerVentasOutboxHandlers,
			registerOutboxLifecycle,
			registerIdempotencyJanitorLifecycle,
			invokeAuthCatalogSync,
			wireReplayDispatcher,
			registerFailedIntentJanitorLifecycle,
			invokeFailedIntentOrphanSweep,
			registerCobranzaReconcilerLifecycle,
			registerCobranzaPagoRetryWorkerLifecycle,
			registerCobranzaFbEventSourceLifecycle,
			registerCobranzaFbEventListenerLifecycle,
			registerAnalyticsRefreshWorkerLifecycle,
			registerAnalyticsNarrativaWorkerLifecycle,
			registerMeilisearchBootstrapLifecycle,
			registerClientesDirectoryReconcileWorkerLifecycle,
			registerVentasSearchBootstrapLifecycle,
			registerVentasReconcileWorkerLifecycle,
			registerArchivoIndexadorLifecycle,
			registerReactivacionEnvioWorkerLifecycle,
			registerFlotaSnapshotWorkerLifecycle,
			registerSemanasVigilanteLifecycle,
			registerHTTPLifecycle,
			registerProbes,
		),
		// Only fx's failures reach slog (hook errors, boot timeout, rollback,
		// constructor errors); the successful chatter stays out of api.log.
		fx.WithLogger(provideFxEventLogger),
	}
}

// provideFxEventLogger routes fx's failure events to the API logger.
func provideFxEventLogger(l *slog.Logger) fxevent.Logger {
	return lifecycle.NewEventLogger(l)
}

// provideLogger builds the structured logger and installs it as the slog default.
func provideLogger(cfg *config.Config) *slog.Logger {
	l := logger.New(logger.Options{
		Level:  cfg.App.LogLevel,
		Format: cfg.App.LogFormat,
	})
	slog.SetDefault(l)
	return l
}

// provideFirebirdPool builds the Firebird connection pool from config.
func provideFirebirdPool(cfg *config.Config) (*firebird.Pool, error) {
	return firebird.New(cfg.Firebird)
}

// provideFirebirdPoolWatchdog builds the background sampler that warns when
// the Firebird pool runs out of connections.
func provideFirebirdPoolWatchdog(p *firebird.Pool, log *slog.Logger) *firebird.PoolWatchdog {
	return firebird.NewPoolWatchdog(p, 0, log)
}

// provideFirebirdTxManager wraps the Firebird pool with a transaction manager.
func provideFirebirdTxManager(p *firebird.Pool) *firebird.TxManager {
	return firebird.NewTxManager(p.DB)
}

// provideHealthService returns a fresh health-check registry.
func provideHealthService() *healthcheck.Service {
	return healthcheck.New()
}

// provideOutboxRegistry returns an empty handler registry. Modules add their
// handlers via fx.Invoke when they're wired in.
func provideOutboxRegistry() *outboxfb.HandlerRegistry {
	return outboxfb.NewHandlerRegistry()
}

// provideOutboxDispatcher builds the outbox dispatcher. Defaults are applied
// inside NewDispatcher when fields are zero. Single worker per process: see
// ADR-0008 for the rationale and the CLAIMED_AT upgrade recipe.
func provideOutboxDispatcher(p *firebird.Pool, reg *outboxfb.HandlerRegistry) *outboxfb.Dispatcher {
	return outboxfb.NewDispatcher(p, reg, outboxfb.DispatcherConfig{})
}

// registerFirebirdLifecycle hooks the Firebird pool into the fx lifecycle.
func registerFirebirdLifecycle(lc fx.Lifecycle, p *firebird.Pool) {
	lifecycle.Append(lc, "firebird", p)
}

// registerFirebirdPoolWatchdogLifecycle hooks the pool watchdog into the fx
// lifecycle.
func registerFirebirdPoolWatchdogLifecycle(lc fx.Lifecycle, w *firebird.PoolWatchdog) {
	lifecycle.Append(lc, "firebird-pool-watchdog", w)
}

// registerOutboxLifecycle hooks the dispatcher into the fx lifecycle.
func registerOutboxLifecycle(lc fx.Lifecycle, d *outboxfb.Dispatcher) {
	lifecycle.Append(lc, "outboxfb-dispatcher", d)
}

// registerIdempotencyJanitorLifecycle hooks the idempotency janitor into the
// fx lifecycle so expired MSP_IDEMPOTENCY_KEYS rows are purged hourly.
func registerIdempotencyJanitorLifecycle(lc fx.Lifecycle, j *idempotencyfb.Janitor) {
	lifecycle.Append(lc, "idempotency-janitor", j)
}

// registerProbes registers the readiness probes for the dependencies the
// API needs to declare itself healthy.
func registerProbes(svc *healthcheck.Service, fbPool *firebird.Pool) {
	svc.Register(healthcheck.ProbeFunc{
		N: "firebird",
		F: fbPool.HealthCheck,
	})
}
