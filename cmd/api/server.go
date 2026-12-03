//nolint:misspell // clientes vocabulary is Spanish per project convention.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/go-chi/chi/v5"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.uber.org/fx"

	authapp "github.com/abdimuy/msp-api/internal/auth/app"
	"github.com/abdimuy/msp-api/internal/auth/infra/authhttp"
	"github.com/abdimuy/msp-api/internal/auth/ports/outbound"
	"github.com/abdimuy/msp-api/internal/garantias/infra/garhttp"
	"github.com/abdimuy/msp-api/internal/platform/config"
	failedintenthttp "github.com/abdimuy/msp-api/internal/platform/failedintent/http"
	"github.com/abdimuy/msp-api/internal/platform/healthcheck"
	"github.com/abdimuy/msp-api/internal/platform/idempotency"
	"github.com/abdimuy/msp-api/internal/platform/middleware"
	ventasapp "github.com/abdimuy/msp-api/internal/ventas/app"
	"github.com/abdimuy/msp-api/internal/ventas/infra/venthttp"

	cobranzaapp "github.com/abdimuy/msp-api/internal/cobranza/app"
	"github.com/abdimuy/msp-api/internal/cobranza/infra/cobranzahttp"
	cobranzaoutbound "github.com/abdimuy/msp-api/internal/cobranza/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/eventbus"

	archivoapp "github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/infra/archivohttp"
	microsipapp "github.com/abdimuy/msp-api/internal/microsip/app"
	"github.com/abdimuy/msp-api/internal/microsip/infra/microsiphttp"

	inventarioapp "github.com/abdimuy/msp-api/internal/inventario/app"
	"github.com/abdimuy/msp-api/internal/inventario/infra/invhttp"

	analyticsapp "github.com/abdimuy/msp-api/internal/analytics/app"
	"github.com/abdimuy/msp-api/internal/analytics/infra/analyticshttp"

	clientesapp "github.com/abdimuy/msp-api/internal/clientes/app"
	"github.com/abdimuy/msp-api/internal/clientes/infra/clienteshttp"

	rutasapp "github.com/abdimuy/msp-api/internal/rutas/app"
	rutashttp "github.com/abdimuy/msp-api/internal/rutas/infra/rutashttp"

	configapp "github.com/abdimuy/msp-api/internal/config/app"
	confighttp "github.com/abdimuy/msp-api/internal/config/infra/confighttp"

	reactivacionapp "github.com/abdimuy/msp-api/internal/reactivacion/app"
	reactivacionhttp "github.com/abdimuy/msp-api/internal/reactivacion/infra/reactivacionhttp"

	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	desempenohttp "github.com/abdimuy/msp-api/internal/desempeno/infra/desempenohttp"

	visitasapp "github.com/abdimuy/msp-api/internal/visitas/app"
	visitashttp "github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
)

// RootHandler is the assembled chi router exposed as an fx-typed dependency.
// Splitting the construction in two (root handler vs httpServer wrapper) lets
// the failedintent replay dispatcher receive the router via a post-construction
// fx.Invoke, breaking the dispatcher↔router↔handler cycle.
type RootHandler http.Handler

// publicV2PathPrefixes lists request-path prefixes under /v2 that bypass the
// authentication middleware. Huma auto-serves the OpenAPI spec and the docs
// UI at these paths, and industry convention (Stripe, GitHub, Twilio) is to
// keep API documentation publicly reachable — the spec describes the API
// surface, it does not contain user data, and devs need to read it before
// they can integrate.
var publicV2PathPrefixes = []string{
	"/v2/docs",
	"/v2/openapi",
	"/v2/schemas/",
}

// skipAuthForPublicDocs wraps the authn handler so requests whose path falls
// under publicV2PathPrefixes bypass authentication entirely.
func skipAuthForPublicDocs(authn func(http.Handler) http.Handler) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		protected := authn(next)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			for _, p := range publicV2PathPrefixes {
				if strings.HasPrefix(r.URL.Path, p) {
					next.ServeHTTP(w, r)
					return
				}
			}
			protected.ServeHTTP(w, r)
		})
	}
}

// splitAllowedIPs parses config.Canal.TiendaAllowedIPs (a comma-separated
// list) into the slice reactivacionhttp.TiendaConfig.AllowedIPs expects.
// An empty or all-blank raw value yields a nil slice — TiendaIPMiddleware
// treats that as "check disabled", the required default.
func splitAllowedIPs(raw string) []string {
	if raw == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	ips := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			ips = append(ips, trimmed)
		}
	}
	return ips
}

// otelMiddleware wraps the chi-served handler chain in otelhttp, so every
// incoming request gets a server span. Sits BEFORE RequestID so the span is
// the outermost context and the request_id slot inside the span can later be
// correlated by the access-log middleware.
func otelMiddleware(next http.Handler) http.Handler {
	return otelhttp.NewHandler(next, "msp-api.http")
}

// httpServer wraps *http.Server so we can implement the lifecycle.Hooks
// interface and orchestrate graceful shutdown.
type httpServer struct {
	srv *http.Server
	cfg config.HTTP
}

// Start binds the listening socket and serves in a goroutine. Returning early
// lets fx mark startup as complete; the actual listen loop runs until Stop.
func (s *httpServer) Start(ctx context.Context) error {
	addr := s.srv.Addr
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("http: listen %s: %w", addr, err)
	}
	go func() {
		slog.InfoContext(ctx, "http: listening", "addr", addr)
		if err := s.srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			slog.ErrorContext(ctx, "http: serve failed", "error", err)
		}
	}()
	return nil
}

// Stop performs a graceful shutdown bounded by ShutdownTimeout.
func (s *httpServer) Stop(ctx context.Context) error {
	shutdownCtx, cancel := context.WithTimeout(ctx, s.cfg.ShutdownTimeout)
	defer cancel()
	return s.srv.Shutdown(shutdownCtx)
}

// v2RouterDeps agrupa las dependencias que montan la superficie /v2 sobre el
// router chi. Extraído de provideRootHandler para que las pruebas de arranque y
// montaje ejecuten exactamente la misma construcción que producción.
type v2RouterDeps struct {
	cfg                *config.Config
	authSvc            *authapp.Service
	authFirebase       outbound.FirebaseClient
	authUsuarios       outbound.UsuarioRepo
	idemStore          idempotency.Store
	ventasSvc          *ventasapp.Service
	fiCapturas         failedIntentCapturas
	fiSvc              *failedintenthttp.Service
	cobranzaSvc        *cobranzaapp.Service
	cobranzaReconciler *cobranzaapp.Reconciler
	cobranzaErrors     cobranzaoutbound.ErrorsRepo
	eventBus           *eventbus.Bus
	cobranzaPagosRepo  cobranzaoutbound.PagosRepo
	cobranzaVentasRepo cobranzaoutbound.VentasRepo
	cobranzaClock      cobranzaoutbound.Clock
	microsipSvc        *microsipapp.Service
	archivoSvc         *archivoapp.Service
	inventarioSvc      *inventarioapp.Service
	analyticsSvc       *analyticsapp.Service
	clientesSvc        *clientesapp.Service
	rutasSvc           *rutasapp.Service
	configSvc          *configapp.Service
	reactivacionSvc    *reactivacionapp.Service
	visitasSvc         *visitasapp.Service
	// visitasTopes son los límites de cuerpo de POST /v2/visitas (E-VIS-020).
	// provideRootHandler los calcula una sola vez porque también alimentan el
	// límite raíz; el grupo de visitas los recibe de aquí para que no difieran.
	visitasTopes  topesVisitas
	desempenoSvc  *desempenoapp.Service
	garantiasHTTP garhttp.Deps
	logger        *slog.Logger
}

// provideRootHandler assembles the chi router with the standard middleware
// stack, platform endpoints, the protected /v2 module routes, and the admin
// /v2/_admin/failed-intents endpoints. The returned http.Handler is then
// wrapped by provideHTTPServer; splitting the two lets the failedintent
// replay dispatcher receive the router via fx.Invoke.
//
//nolint:funlen // wiring function — the v2RouterDeps literal lists every module once, in mount order.
func provideRootHandler(
	cfg *config.Config,
	health *healthcheck.Service,
	authSvc *authapp.Service,
	authFirebase outbound.FirebaseClient,
	authUsuarios outbound.UsuarioRepo,
	idemStore idempotency.Store,
	ventasSvc *ventasapp.Service,
	fiCapturas failedIntentCapturas,
	fiSvc *failedintenthttp.Service,
	cobranzaSvc *cobranzaapp.Service,
	cobranzaReconciler *cobranzaapp.Reconciler,
	cobranzaErrors cobranzaoutbound.ErrorsRepo,
	eventBus *eventbus.Bus,
	cobranzaPagosRepo cobranzaoutbound.PagosRepo,
	cobranzaVentasRepo cobranzaoutbound.VentasRepo,
	cobranzaClock cobranzaoutbound.Clock,
	microsipSvc *microsipapp.Service,
	archivoSvc *archivoapp.Service,
	inventarioSvc *inventarioapp.Service,
	analyticsSvc *analyticsapp.Service,
	clientesSvc *clientesapp.Service,
	rutasSvc *rutasapp.Service,
	configSvc *configapp.Service,
	reactivacionSvc *reactivacionapp.Service,
	visitasSvc *visitasapp.Service,
	desempenoSvc *desempenoapp.Service,
	garantiasHTTP garhttp.Deps,
	logger *slog.Logger,
) RootHandler {
	r := chi.NewRouter()

	// Body limits of POST /v2/visitas (E-VIS-020): the root limit, a guard
	// before the capture and the route's own limit inside it come from one
	// place so they cannot disagree. See visitas_tope.go.
	visitasTopes := topesDeVisitas(cfg, fiCapturas.Visitas)

	// Middleware applied to every request. otelMiddleware sits outermost so
	// every other middleware runs inside a server span; RequestID then adds
	// the request_id attribute the access log correlates against.
	r.Use(
		otelMiddleware,
		middleware.RequestID,
		middleware.Recovery,
		middleware.AccessLog,
		middleware.SecurityHeaders,
		middleware.CORS(cfg.HTTP.CORSOrigins),
		// HTTP_MAX_BODY_SIZE_MB for every route except POST /v2/visitas,
		// which needs room to read an oversized visita whole (E-VIS-020).
		limiteDeCuerpoRaiz(cfg, visitasTopes),
		middleware.Timeout(cfg.HTTP.WriteTimeout),
		// Version gate sits in the ROOT chain, which puts it ahead of every
		// per-module failed-intent capture — otherwise a fleet of outdated
		// phones writes one MSP_FAILED_INTENTS row per attempt. Disabled
		// while cfg.App.MinAppVersion is empty, and fails open for clients
		// that do not send X-App-Version (desktop, web, v1).
		middleware.MinAppVersion(cfg.App.MinAppVersion),
	)

	// Platform endpoints — kept off the /v2 prefix so they don't trigger
	// auth/idempotency middleware once those are wired.
	r.Get("/healthz", health.Liveness)
	r.Get("/readyz", health.Readiness)
	r.Get("/version", versionHandler)

	_ = mountV2Routes(r, v2RouterDeps{
		cfg:                cfg,
		authSvc:            authSvc,
		authFirebase:       authFirebase,
		authUsuarios:       authUsuarios,
		idemStore:          idemStore,
		ventasSvc:          ventasSvc,
		fiCapturas:         fiCapturas,
		fiSvc:              fiSvc,
		cobranzaSvc:        cobranzaSvc,
		cobranzaReconciler: cobranzaReconciler,
		cobranzaErrors:     cobranzaErrors,
		eventBus:           eventBus,
		cobranzaPagosRepo:  cobranzaPagosRepo,
		cobranzaVentasRepo: cobranzaVentasRepo,
		cobranzaClock:      cobranzaClock,
		microsipSvc:        microsipSvc,
		archivoSvc:         archivoSvc,
		inventarioSvc:      inventarioSvc,
		analyticsSvc:       analyticsSvc,
		clientesSvc:        clientesSvc,
		rutasSvc:           rutasSvc,
		configSvc:          configSvc,
		reactivacionSvc:    reactivacionSvc,
		visitasSvc:         visitasSvc,
		visitasTopes:       visitasTopes,
		desempenoSvc:       desempenoSvc,
		garantiasHTTP:      garantiasHTTP,
		logger:             logger,
	})

	return RootHandler(r)
}

// mountV2Routes monta todos los módulos de la superficie /v2 sobre r usando la
// misma pila de middlewares de autenticación, idempotencia y captura de
// producción, y devuelve la instancia Huma de garantías para introspección en
// pruebas de arranque.
//
//nolint:funlen // wiring function — splitting it would just hide the structural mount order from one obvious place.
func mountV2Routes(r chi.Router, d v2RouterDeps) huma.API {
	cfg := d.cfg
	if cfg == nil {
		cfg = &config.Config{}
	}

	// Shared chi middlewares for protected modules under /v2.
	authn := authhttp.NewAuthnMiddleware(d.authFirebase, d.authUsuarios, d.authSvc)
	idem := idempotency.Middleware(idempotency.Config{
		Store:      d.idemStore,
		TTL:        24 * time.Hour,
		Methods:    []string{http.MethodPost, http.MethodPatch},
		RequireKey: false,
	})
	// The three capture configs (ventas/cobranza/visitas) are declared once
	// in failedIntentCapturas (cmd/api/failedintent_wiring.go); here they
	// only become middlewares. Each module gets a PAIR — one outside the
	// auth chain for the 401 authn answers on its own, one inside it for
	// everything else. See captureAroundAuth for why one is not enough.
	ventasCapture := captureAroundAuth(d.fiCapturas.Ventas)
	cobranzaCapture := captureAroundAuth(d.fiCapturas.Cobranza)
	visitasCapture := captureAroundAuth(d.fiCapturas.Visitas)

	var garantiasAPI huma.API

	// API surface. Module routers mount under /v2.
	r.Route("/v2", func(r chi.Router) {
		authhttp.MountRouter(r, d.authSvc, d.authFirebase, d.authUsuarios, d.idemStore)

		// Ventas routes share the authentication, idempotency, and
		// failed-intent capture chi middlewares; per-route authorization
		// (RequirePermission) is enforced inside each Huma handler against
		// the planted CurrentUser.
		r.Group(func(r chi.Router) {
			// capture wraps idem so it observes 409 idempotency_key_mismatch
			// and 400 idempotency_key_required — without this order the
			// "venta-zombie" pattern (app reposts with a fresh body under the
			// same key) escapes capture entirely. Capture skips its own work
			// when idem responds with the Idempotent-Replay header, which
			// signals "this 4xx/5xx was already captured on the original call".
			// OutsideAuth sits before the auth handler because that is the
			// only place from which a rejected-at-the-boundary POST is
			// observable at all; it captures nothing else.
			r.Use(
				ventasCapture.OutsideAuth,
				skipAuthForPublicDocs(authn.Handler),
				ventasCapture.InsideAuth,
				idem,
			)
			venthttp.MountRouter(r, d.ventasSvc)
		})

		// Microsip catalog endpoints — read-only listings of almacenes,
		// articulos y zonas-cliente. Authn only: no permission gate (any
		// authenticated user reads catalogs), no idempotency (GET), no
		// failed-intent capture (no writes). The Huma API mounts a sub-
		// router so the docs-bypass skip still applies for /v2/docs etc.
		r.Group(func(r chi.Router) {
			r.Use(skipAuthForPublicDocs(authn.Handler))
			microsiphttp.MountRouter(r, d.microsipSvc)
		})

		// Archivo de ventas (legacy "ventas locales") — read-only GETs under
		// /ventas/archivo/*. Authn only (permission inside the handlers), no
		// idempotency and no failed-intent capture (no writes). Mounted in its
		// own group so ventas' idempotency/capture never see it; chi's static
		// segment "archivo" wins over ventas' /ventas/{id}.
		r.Group(func(r chi.Router) {
			r.Use(skipAuthForPublicDocs(authn.Handler))
			archivohttp.MountRouter(r, d.archivoSvc)
		})

		// Inventario admin endpoints — GET /traspasos/{id}, GET /traspasos?venta_id=,
		// GET /inventario/stock, GET /inventario/almacenes. Authn + per-route
		// permission inside the handler (mirrors venthttp). No idempotency
		// (read-only). No failed-intent capture (no writes).
		r.Group(func(r chi.Router) {
			r.Use(skipAuthForPublicDocs(authn.Handler))
			invhttp.MountRouter(r, d.inventarioSvc)
		})

		// Analytics endpoints — authn only; permission enforced inside handlers.
		// The winback list and attribution are reads; the manual refresh POST is
		// a demo trigger guarded by PermAnalyticsRefresh inside the handler.
		// Authn-only, read-oriented (no idempotency middleware) like inventario;
		// mounted under a chi route prefix like cobranza (the handlers register
		// bare /winback paths, so the /analytics prefix lives here).
		r.Route("/analytics", func(r chi.Router) {
			r.Use(skipAuthForPublicDocs(authn.Handler))
			analyticshttp.MountRouter(r, d.analyticsSvc)
		})

		// Clientes hub endpoints — read-only Customer 360. Authn only (no
		// idempotency, no failed-intent capture — zero writes). The Huma
		// operations register bare /clientes/* paths, so we mount with Group
		// (not r.Route("/clientes")) to avoid a /v2/clientes/clientes double-prefix.
		// Final paths: /v2/clientes, /v2/clientes/{id}, /v2/clientes/{id}/ventas,
		// /v2/clientes/{id}/ventas/{doctoPvId}, /v2/clientes/_search/refresh.
		r.Group(func(r chi.Router) {
			r.Use(skipAuthForPublicDocs(authn.Handler))
			clienteshttp.MountRouter(r, d.clientesSvc)
		})

		// Rutas listing endpoint — read-only, authn only (no idempotency, no
		// failed-intent capture). MountRouter registers the operation at Path
		// "/rutas", so mount it on a bare group (like clientes) — NOT via
		// r.Route("/rutas"), which would double the prefix to /v2/rutas/rutas.
		// Final path: GET /v2/rutas.
		r.Group(func(r chi.Router) {
			r.Use(skipAuthForPublicDocs(authn.Handler))
			rutashttp.MountRouter(r, d.rutasSvc)
		})

		// Config endpoints — vendedores administration (task 3 adds
		// zonas/cajas to this same confighttp package). Authn only;
		// per-route permission (config:leer / config:administrar) is
		// enforced inside each handler. MountRouter registers bare
		// /config/* paths, so mount on a bare Group (like rutas/clientes)
		// — NOT r.Route("/config"), which would double the prefix.
		// Final paths: GET/PUT/DELETE /v2/config/vendedores[...].
		r.Group(func(r chi.Router) {
			r.Use(skipAuthForPublicDocs(authn.Handler))
			confighttp.MountRouter(r, d.configSvc)
		})

		// Reactivación endpoints (R7) — read-only cohorte/atribución plus an admin
		// build POST. Authn only; per-route permission (reactivacion:leer /
		// reactivacion:administrar) is enforced inside each handler. MountRouter
		// registers bare /reactivacion/* paths, so mount on a bare Group (like
		// rutas/config) — NOT r.Route("/reactivacion"), which would double the
		// prefix. Final paths: GET /v2/reactivacion/cohorte,
		// GET /v2/reactivacion/atribucion, POST /v2/reactivacion/cohorte/construir.
		r.Group(func(r chi.Router) {
			r.Use(skipAuthForPublicDocs(authn.Handler))
			reactivacionhttp.MountRouter(r, d.reactivacionSvc)
		})

		// Reactivación — store-side machine-to-machine ingest (Task 10). The
		// VPS's ForwarderClient (internal/canal, cmd/winback) has no Firebase
		// user, so this is a Group with NO authn middleware at all — a
		// deliberate SIBLING of the Group above, never nested inside it.
		// Authentication is the shared token (config.Canal.SharedToken),
		// checked as a per-operation Huma middleware inside
		// MountTiendaRouter itself; see that function's doc comment. Final
		// path: POST /v2/reactivacion/tienda/mensaje-entrante.
		r.Group(func(r chi.Router) {
			reactivacionhttp.MountTiendaRouter(r, d.reactivacionSvc, reactivacionhttp.TiendaConfig{
				SharedToken: cfg.Canal.SharedToken,
				AllowedIPs:  splitAllowedIPs(cfg.Canal.TiendaAllowedIPs),
			})
		})

		// Visitas endpoint — write-only (POST). Capture runs INSIDE authn so
		// the captured intent carries the planted CurrentUser (needed for
		// /replay-with and for the internal-replay Idempotency-Key bypass in
		// the handler). MountRouter registers the operation at bare path
		// "/visitas", so mount on a bare Group (like rutas/config) — NOT
		// r.Route("/visitas"), which would double the prefix to
		// /v2/visitas/visitas. Final path: POST /v2/visitas.
		r.Group(func(r chi.Router) {
			// Same split as ventas and cobranza: one instance outside
			// authn, one inside it. Kept from main — it is what production
			// runs, and it is what makes a 401 leave a captured intent.
			//
			// Before the pair: what the capture could not store whole is
			// rejected with 413 and no row, so the phone keeps it (E-VIS-020).
			r.Use(d.visitasTopes.fueraDeLaCaptura())
			r.Use(visitasCapture.OutsideAuth, authn.Handler, visitasCapture.InsideAuth)
			// WithSSE also mounts GET
			// /v2/visitas/sync/visitas/zona/{zona_id}/stream — a route of its
			// own rather than a second event type on cobranza's streams. The
			// shipped client decides an event's meaning from which socket it
			// arrived on and ignores the event name, so multiplexing would
			// make every old phone re-sync cobranza on every visit; a separate
			// path they never open makes their exposure zero by construction.
			// The route's own limit sits INSIDE the capture: over it, 413 with
			// the whole visita in MSP_FAILED_INTENTS (E-VIS-020).
			// WithCapacidades: GET /v2/visitas/capacidades answers
			// compromisos from VISITAS_COMPROMISOS_ENABLED (spec §5.2.1).
			visitashttp.MountRouter(r, d.visitasSvc,
				visitashttp.WithSSE(d.eventBus, cfg.Visitas, d.logger),
				visitashttp.WithCapacidades(cfg.Visitas),
				d.visitasTopes.opcionDeMontaje())
		})

		// Garantías — autenticación común y autorización dentro de app.
		// No usa el middleware idempotency del API: el módulo implementa su
		// propia idempotencia de dominio mediante ClaveIdempotencia.
		r.Group(func(r chi.Router) {
			r.Use(skipAuthForPublicDocs(authn.Handler))
			garantiasAPI = garhttp.MountRouter(r, d.garantiasHTTP)
		})

		// Desempeño de cobradores — solo lectura, authn únicamente (sin
		// idempotencia ni captura de intents: no hay escrituras). desempeno:ver
		// se exige dentro de cada handler. MountRouter registra rutas
		// /desempeno/*, así que va en un Group (como rutas), NO en
		// r.Route("/desempeno"), que duplicaría el prefijo.
		// Rutas finales: GET /v2/desempeno/catalogos,
		// /v2/desempeno/usuarios[/{uid}[/jornada|actividad|cuentas]] y
		// /v2/desempeno/ultimo-movimiento (E-INF-023).
		r.Group(func(r chi.Router) {
			r.Use(skipAuthForPublicDocs(authn.Handler))
			// Tope de sentencia de Firebird por debajo del Timeout HTTP: el
			// driver ignora la cancelación, así que sin él la sentencia
			// seguía corriendo después del 503 (config.Desempeno).
			desempenohttp.MountRouter(r, d.desempenoSvc,
				desempenohttp.WithStatementTimeout(cfg.Desempeno.StatementTimeout))
		})

		// Cobranza endpoints — authn only. Read (saldos, pagos, sync) plus
		// pago write (CrearPago, imágenes) share one chi router + huma.API.
		// Idempotency for POST /pagos is enforced end-to-end via body.id as
		// the canonical key (the repo INSERT trips DUPLICATE_KEY on retry and
		// the handler falls back to the idempotent fast-path).
		r.Route("/cobranza", func(r chi.Router) {
			// InsideAuth runs after authn so the captured intent carries the
			// planted CurrentUser (UsuarioID) — required for /me scoping and
			// for /replay-with-multipart to rebuild the original requester.
			// OutsideAuth runs before it for the rejection that never reaches
			// the inside: a pago sent with an expired session used to answer
			// 401 and leave nothing behind.
			r.Use(cobranzaCapture.OutsideAuth, authn.Handler, cobranzaCapture.InsideAuth)
			cobranzahttp.MountReadRouter(
				r, d.cobranzaSvc, d.eventBus, cfg.Cobranza, d.logger,
				d.cobranzaPagosRepo, d.cobranzaVentasRepo, d.cobranzaClock,
			)
		})

		// Cobranza admin endpoints — authn only; no failed-intent capture.
		r.Route("/_admin/saldos", func(r chi.Router) {
			r.Use(authn.Handler)
			cobranzahttp.MountAdminRouter(r, d.cobranzaSvc, d.cobranzaReconciler, d.cobranzaErrors)
		})

		// Admin endpoints for failed-intent inspection / replay / resolution.
		// Authn is applied at the group level; per-route permission gates
		// live inside failedintenthttp.MountRouter.
		r.Route("/_admin/failed-intents", func(r chi.Router) {
			r.Use(authn.Handler)
			failedintenthttp.MountRouter(r, d.fiSvc)
		})

		// Self-service endpoint: lets the authenticated user query their own
		// failed intents. Authn is the only gate — no failed_intents:* perm
		// because the handler scopes results to the calling user's id.
		r.Route("/me/failed-intents", func(r chi.Router) {
			r.Use(authn.Handler)
			failedintenthttp.MountMeRouter(r, d.fiSvc)
		})
	})

	return garantiasAPI
}

// provideHTTPServer wraps the assembled root handler in an *http.Server with
// the configured timeouts.
func provideHTTPServer(cfg *config.Config, root RootHandler) *httpServer {
	return &httpServer{
		srv: &http.Server{
			Addr:         net.JoinHostPort("0.0.0.0", strconv.Itoa(cfg.HTTP.Port)),
			Handler:      root,
			ReadTimeout:  cfg.HTTP.ReadTimeout,
			WriteTimeout: cfg.HTTP.WriteTimeout,
			IdleTimeout:  cfg.HTTP.IdleTimeout,
		},
		cfg: cfg.HTTP,
	}
}

// versionHandler returns build metadata as JSON.
func versionHandler(w http.ResponseWriter, _ *http.Request) {
	body := []byte(fmt.Sprintf(
		`{"version":%q,"build_time":%q,"started_at":%q}`,
		version, buildTime, startedAt.UTC().Format(time.RFC3339),
	))
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(body)
}

// startedAt is captured at process boot for the version endpoint's uptime info.
var startedAt = time.Now()

// registerHTTPLifecycle hooks the HTTP server into fx.
func registerHTTPLifecycle(lc fx.Lifecycle, s *httpServer) {
	lc.Append(fx.Hook{
		OnStart: s.Start,
		OnStop:  s.Stop,
	})
}
