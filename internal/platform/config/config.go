// Package config loads runtime configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
)

// Sentinel errors so each validation produces a wrapped, comparable error.
var (
	errInvalidAppEnv    = errors.New("config: invalid APP_ENV")
	errInvalidLogLevel  = errors.New("config: invalid APP_LOG_LEVEL")
	errInvalidLogFormat = errors.New("config: invalid APP_LOG_FORMAT")
	errInvalidPort      = errors.New("config: invalid APP_PORT")
	errInvalidBodySize  = errors.New("config: invalid HTTP_MAX_BODY_SIZE_MB")
	errFirebaseRequired = errors.New("config: FIREBASE_PROJECT_ID is required " +
		"in this environment (set FIREBASE_DEV_MODE=true for development, or " +
		"FIREBASE_ALLOW_UNCONFIGURED=true to explicitly opt into 401 responses)")
	errFirebaseDevModeOnlyInDev = errors.New("config: FIREBASE_DEV_MODE=true is " +
		"only permitted when APP_ENV=development (refusing to boot)")
	errStorageDirRequired     = errors.New("config: STORAGE_DIR is required")
	errImageProcessor         = errors.New("config: invalid IMAGEPROCESSOR_* configuration")
	errMeilisearchURLRequired = errors.New("config: MEILISEARCH_URL is required " +
		"in this environment (set MEILISEARCH_ALLOW_UNCONFIGURED=true to explicitly " +
		"opt out of Meilisearch-backed search)")
	errLLMBaseURLRequired       = errors.New("config: LLM_BASE_URL is required when LLM_ENABLED=true")
	errMicrosipVentaJuegosLinea = errors.New("config: invalid MICROSIP_VENTA_JUEGOS_* configuration")
	errMicrosipPrecioTipos      = errors.New("config: invalid MICROSIP_PRECIO_TIPO_* configuration")
	errWhatsAppCredsRequired    = errors.New("config: WHATSAPP_TOKEN, WHATSAPP_PHONE_NUMBER_ID and " +
		"WHATSAPP_BUSINESS_ACCOUNT_ID are all required when WHATSAPP_ENABLED=true")
)

// Environment is the runtime environment.
type Environment string

// Recognized values for Environment.
const (
	EnvDevelopment Environment = "development"
	EnvStaging     Environment = "staging"
	EnvProduction  Environment = "production"
	EnvTest        Environment = "test"
)

// IsValid reports whether the environment is one of the recognized values.
func (e Environment) IsValid() bool {
	switch e {
	case EnvDevelopment, EnvStaging, EnvProduction, EnvTest:
		return true
	}
	return false
}

// Config aggregates all runtime configuration.
type Config struct {
	App            App
	Cobranza       Cobranza
	HTTP           HTTP
	Firebird       Firebird
	Firebase       Firebase
	Meilisearch    Meilisearch
	LLM            LLM
	Sync           Sync
	Storage        Storage
	Archivo        Archivo
	ImageProcessor ImageProcessor
	Microsip       Microsip
	MicrosipVenta  MicrosipVenta
	FailedIntent   FailedIntent
	Inventario     Inventario
	Visitas        Visitas
	Reactivacion   Reactivacion
	Flota          Flota
	WhatsApp       WhatsApp
	Canal          Canal
	Winback        Winback
	Desempeno      Desempeno
}

// Desempeno holds the knobs of the read-only cobrador performance dashboard.
type Desempeno struct {
	// StatementTimeout is the Firebird server-side ceiling applied to every
	// statement the dashboard runs (SET STATEMENT TIMEOUT for that statement,
	// restored afterwards). It must stay below HTTP_WRITE_TIMEOUT: the driver
	// ignores context cancellation by design, so without it a request the
	// HTTP layer already answered with 503 keeps its statement running in
	// Firebird (measured: a 78s 503 in production).
	//
	// Unset (or 0), it is derived: min(25s, HTTP_WRITE_TIMEOUT − 5s), never
	// below 1s. An explicit value that does not fit is corrected to that
	// derived value with a WARN. It NEVER stops the API from booting: the
	// phones depend on this server, and a dashboard knob is not worth that.
	StatementTimeout time.Duration `env:"DESEMPENO_STATEMENT_TIMEOUT"`
}

const (
	desempenoTopeMaximo = 25 * time.Second
	desempenoTopeMargen = 5 * time.Second
	desempenoTopeMinimo = time.Second
)

// derivedStatementTimeout is the ceiling that fits httpWriteTimeout.
func derivedStatementTimeout(httpWriteTimeout time.Duration) time.Duration {
	if httpWriteTimeout <= 0 {
		return desempenoTopeMaximo // no HTTP deadline to stay under.
	}
	d := min(desempenoTopeMaximo, httpWriteTimeout-desempenoTopeMargen)
	return max(d, desempenoTopeMinimo)
}

// normalize resolves StatementTimeout against the HTTP budget. It returns a
// non-empty warning when an explicit value had to be corrected.
func (d *Desempeno) normalize(httpWriteTimeout time.Duration) string {
	derived := derivedStatementTimeout(httpWriteTimeout)
	explicit := d.StatementTimeout
	if explicit == 0 {
		d.StatementTimeout = derived
		return ""
	}
	fits := explicit >= desempenoTopeMinimo && (httpWriteTimeout <= 0 || explicit < httpWriteTimeout)
	if fits {
		return ""
	}
	d.StatementTimeout = derived
	return fmt.Sprintf("DESEMPENO_STATEMENT_TIMEOUT=%s no cabe en HTTP_WRITE_TIMEOUT=%s (debe ser >= 1s y menor); se usa %s",
		explicit, httpWriteTimeout, derived)
}

// Flota holds the knobs of the roster snapshot worker — the process that
// photographs the Firestore `users` collection and records who changed
// camioneta.
type Flota struct {
	// SnapshotInterval is how often the roster is photographed, and it is the
	// module's whole precision/cost trade-off in one value: a detected change
	// can only ever be bounded to this window, and the pass costs one
	// Firestore document read per person in `users` (62 in the dev project).
	//
	// At the 15m default that is 96 passes and ~5,950 document reads a day —
	// about 12% of Firestore's 50,000/day free tier. Five minutes would cost
	// 36% of it, which is not a trade worth making on a project that has
	// already been taken offline once by an unpaid invoice. See
	// flotaapp.intervaloPorDefecto for the full arithmetic.
	SnapshotInterval time.Duration `env:"FLOTA_SNAPSHOT_INTERVAL" envDefault:"15m"`
	// SnapshotEnabled is the kill switch. It defaults to true, but the worker
	// additionally refuses to start whenever Firebase is unconfigured or in
	// dev mode — there is no roster to photograph then. Set false to stop
	// spending Firestore reads without redeploying.
	SnapshotEnabled bool `env:"FLOTA_SNAPSHOT_ENABLED" envDefault:"true"`
}

// Inventario holds the Microsip configuration knobs used by the inventario
// module when creating traspasos (DOCTOS_IN) and resolving the destination
// almacén for aplicada ventas.
//
// Defaults mirror the legacy Node API (sys_msp_backend) so production
// behavior is identical when the Go module replaces it. Changing any of
// these requires a coordinated cutover — see docs/ops/inventario-cutover.md.
type Inventario struct {
	// AlmacenDestinoVentasID is the Microsip ALMACEN_ID where stock is held
	// once a venta has been created but not yet aplicada. The crear_venta
	// flow transfers the inventory here from each producto's origin almacén
	// (reservation effect); aplicar_venta then writes DOCTOS_PV_DET rows
	// pointing at this almacén so Microsip discharges from the reserved
	// pool. Legacy default: 11058 ("almacén de ventas en tránsito").
	AlmacenDestinoVentasID int `env:"INVENTARIO_ALMACEN_DESTINO_VENTAS_ID" envDefault:"11058"`
	// ConceptoInSalidaID is the Microsip CONCEPTO_IN_ID for the outbound
	// (salida) leg of an automatic traspaso. Legacy default: 36.
	ConceptoInSalidaID int `env:"INVENTARIO_CONCEPTO_IN_SALIDA_ID" envDefault:"36"`
	// ConceptoInEntradaID is the Microsip CONCEPTO_IN_ID for the inbound
	// (entrada) leg of an automatic traspaso. Legacy default: 25.
	ConceptoInEntradaID int `env:"INVENTARIO_CONCEPTO_IN_ENTRADA_ID" envDefault:"25"`
	// SucursalID is the Microsip SUCURSAL_ID stamped on every DOCTOS_IN
	// header created by the module. Legacy default: 225490.
	SucursalID int `env:"INVENTARIO_SUCURSAL_ID" envDefault:"225490"`
}

// FailedIntent holds blob-store knobs for the failedintent capture pipeline.
//
//   - BlobDir is where multipart bodies land on disk. When empty, it defaults
//     to STORAGE_DIR/failed-intents so a sibling exists by construction.
//   - MaxMultipartBytes caps each individual blob (50 MiB by default). A
//     request whose body exceeds the cap is still captured, but the intent's
//     BodyBlobPath is empty and BodyTruncated is true.
type FailedIntent struct {
	BlobDir           string `env:"FAILEDINTENT_BLOB_DIR"`
	MaxMultipartBytes int64  `env:"FAILEDINTENT_MAX_MULTIPART_BYTES" envDefault:"52428800"`
}

// FailedIntentBlobDir returns the resolved blob directory, falling back to
// a sibling under STORAGE_DIR when FAILEDINTENT_BLOB_DIR is unset.
func (c *Config) FailedIntentBlobDir() string {
	if strings.TrimSpace(c.FailedIntent.BlobDir) != "" {
		return c.FailedIntent.BlobDir
	}
	return filepath.Join(c.Storage.Dir, "failed-intents")
}

// Microsip holds runtime knobs for the read-only microsip catalog module.
type Microsip struct {
	// PriceListIDs are the PRECIO_EMPRESA_IDs filtered into the article
	// list query (legacy default: 42 MUEBLERIAS, 8437, 6925). Keeping the
	// list configurable means a future business decision to swap price
	// lists does not require a recompile.
	PriceListIDs []int `env:"MICROSIP_PRICE_LIST_IDS" envSeparator:"," envDefault:"42,8437,6925"`
	// PrecioTipo* map each commercial tier to its PRECIO_EMPRESA_ID so the
	// article prices are classified by ID (stable) and not by NOMBRE (free
	// text): precios_ordenados goes contado → corto plazo → largo plazo, and
	// the legacy precios string keeps contado last for the old APKs
	// (E-INF-017). Dev names: 8437 "Precio 1 Meses", 6925 "Precio 4 Meses",
	// 42 "Precio de lista".
	PrecioTipoContado    int `env:"MICROSIP_PRECIO_TIPO_CONTADO"     envDefault:"8437"`
	PrecioTipoCortoPlazo int `env:"MICROSIP_PRECIO_TIPO_CORTO_PLAZO" envDefault:"6925"`
	PrecioTipoLargoPlazo int `env:"MICROSIP_PRECIO_TIPO_LARGO_PLAZO" envDefault:"42"`
}

// validate rejects a tier map that would misclassify prices: a non-positive
// ID, or two tiers sharing one ID (the second would never be reported).
func (m Microsip) validate() error {
	ids := []int{m.PrecioTipoContado, m.PrecioTipoCortoPlazo, m.PrecioTipoLargoPlazo}
	for _, id := range ids {
		if id <= 0 {
			return fmt.Errorf("%w: MICROSIP_PRECIO_TIPO_* must all be > 0 (got %v)", errMicrosipPrecioTipos, ids)
		}
	}
	if ids[0] == ids[1] || ids[0] == ids[2] || ids[1] == ids[2] {
		return fmt.Errorf("%w: MICROSIP_PRECIO_TIPO_* must be distinct (got %v)", errMicrosipPrecioTipos, ids)
	}
	return nil
}

// MicrosipVenta holds runtime knobs for materializing an aplicada venta into
// Microsip's cliente / DOCTOS_PV / DOCTOS_CC families (the write path in
// internal/ventas/infra/microsip). These are catalog-derived constants that a
// business decision could change without a recompile.
type MicrosipVenta struct {
	// ClienteLimiteCredito is the LIMITE_CREDITO stamped on a cliente row when
	// AplicarVenta auto-creates one in Microsip. Default 10000.
	ClienteLimiteCredito int `env:"MICROSIP_CLIENTE_LIMITE_CREDITO" envDefault:"10000"`
	// TiempoCortoPlazoMeses is the LIBRES_CARGOS_CC.TIEMPO_A_CORTO_PLAZOMESES
	// value written for CREDITO ventas. Default 4.
	TiempoCortoPlazoMeses int `env:"MICROSIP_TIEMPO_CORTO_PLAZO_MESES" envDefault:"4"`
	// FormaCobroEnganche is the FORMA_COBRO_ID linked to the enganche document
	// via FORMAS_COBRO_DOCTOS. Default 157 (the value used by the 66k real
	// enganches in the production ledger).
	FormaCobroEnganche int `env:"MICROSIP_FORMA_COBRO_ENGANCHE" envDefault:"157"`
	// JuegosEnabled gates the combo→juego resolution step inside AplicarVenta.
	// When false (the default), combos are flattened to ROL='N' standalone lines
	// exactly as the legacy behavior. Flip to true only when
	// JuegosLineaArticuloID is also configured — the validate() method enforces
	// this invariant at boot.
	JuegosEnabled bool `env:"MICROSIP_VENTA_JUEGOS_ENABLED" envDefault:"false"`
	// JuegosLineaArticuloID is the LINEA_ARTICULO_ID stamped on every juego
	// article created by the JuegoResolver. Must be a valid Microsip
	// LINEAS_ARTICULOS row (e.g. 11774 in the dev DB). Required when
	// JuegosEnabled is true; ignored otherwise.
	JuegosLineaArticuloID int `env:"MICROSIP_VENTA_JUEGOS_LINEA_ARTICULO_ID" envDefault:"0"`
	// ReactivarClienteEnabled gates the cliente-reactivation step inside
	// AplicarVenta: when a CREDITO venta is applied for a cliente whose
	// CLIENTES.ESTATUS is 'B' (baja), flip it back to 'A' in the same
	// transaction. Default false. CONTADO ventas never trigger this
	// regardless of the flag.
	ReactivarClienteEnabled bool `env:"MICROSIP_REACTIVAR_CLIENTE_ENABLED" envDefault:"false"`
	// ZonaObligatoria requires every venta to carry a zona, and resolves
	// caja/cajero from MSP_CFG_ZONA_CAJA for ALL venta types — CONTADO
	// included, which today falls back to the fixed mostrador caja from
	// MSP_CFG_APLICAR.
	//
	// Default false: the backlog of ventas already captured without a zona
	// still has to drain through the defaults path. Turn it on only when
	// adoption of the app version that requires a zona is ~total AND every
	// active zona has a row in MSP_CFG_ZONA_CAJA — a zona without a row makes
	// its ventas fail with zona_sin_caja.
	ZonaObligatoria bool `env:"VENTAS_ZONA_OBLIGATORIA" envDefault:"false"`
	// CiudadCatalogo resolves the captured ciudad against Microsip's CIUDADES
	// catalog when auto-creating a cliente, instead of always writing the
	// fixed Tehuacán/Puebla defaults. A ciudad with no match blocks the apply.
	//
	// Default false. Turn it on only AFTER the catalog is deduplicated: it
	// carries near-duplicates ("TLACHICHUCA" / "TLACHICHUCA, PUE") and rows
	// whose ESTADO_ID contradicts the name (QUERETARO, TECAMAC and
	// TECAMACHALCO are all filed under CIUDAD DE MEXICO).
	CiudadCatalogo bool `env:"VENTAS_CIUDAD_CATALOGO" envDefault:"false"`
}

// validate enforces that the MicrosipVenta configuration is internally
// consistent. JuegosLineaArticuloID is required when JuegosEnabled is true.
func (m MicrosipVenta) validate() error {
	if m.JuegosEnabled && m.JuegosLineaArticuloID <= 0 {
		return fmt.Errorf("%w: MICROSIP_VENTA_JUEGOS_LINEA_ARTICULO_ID must be > 0 when MICROSIP_VENTA_JUEGOS_ENABLED=true", errMicrosipVentaJuegosLinea)
	}
	return nil
}

// Cobranza holds cobranza-module-specific runtime knobs.
type Cobranza struct {
	// SSEEnabled gates the SSE streaming endpoints. Default true: SSE is the
	// designed steady-state delivery channel for the mobile cobranza app and
	// the digest-reconcile path (handlers_sync_reconcile.go) already covers
	// the case where SSE is unavailable. The flag stays as an ops killswitch
	// for emergencies (e.g. proxy buffering, leak): flip COBRANZA_SSE_ENABLED
	// to false in .env and restart, no code change required. Clients
	// gracefully fall through to polling+reconcile when the endpoint returns
	// 503 (see CobranzaSseSubscriber.kt in msp-app-kt).
	SSEEnabled bool `env:"COBRANZA_SSE_ENABLED" envDefault:"true"`
	// SSEPingEvery controls how often the server writes an SSE keep-alive
	// comment. Clients and proxies silently drop the ping; it only exists to
	// keep the TCP connection alive through idle timeouts.
	SSEPingEvery time.Duration `env:"COBRANZA_SSE_PING_INTERVAL" envDefault:"25s"`
}

// Visitas holds visitas-module-specific runtime knobs.
//
// The SSE knobs deliberately mirror Cobranza's rather than reusing them. The
// two push channels are independent by design: the visitas stream is a
// separate route with its own topic, and an ops emergency on one (proxy
// buffering, a connection leak) must be switchable without taking the other
// down with it. One shared flag would fuse the two blast radii — a cobranza
// incident would silently kill the visits reconciler's fastest trigger, and
// a visits incident would kill the push channel that moves money.
type Visitas struct {
	// SSEEnabled gates GET /v2/visitas/sync/visitas/zona/{zona_id}/stream.
	// Default true: SSE is only the FASTEST of the visits reconciler's four
	// triggers, never the only one — app-open, the 15-minute periodic worker
	// and connectivity-restored all still run when this is off, so flipping
	// it costs latency, never correctness. Clients fall through to those
	// three when the endpoint returns 503.
	SSEEnabled bool `env:"VISITAS_SSE_ENABLED" envDefault:"true"`
	// SSEPingEvery controls how often the server writes an SSE keep-alive
	// comment. Clients and proxies silently drop the ping; it only exists to
	// keep the TCP connection alive through idle timeouts.
	SSEPingEvery time.Duration `env:"VISITAS_SSE_PING_INTERVAL" envDefault:"25s"`
	// CompromisosEnabled is what GET /v2/visitas/capacidades answers as
	// "compromisos" (contrato de visitas 3, spec §5.2.1). Default false: a
	// phone only sends promesa/cita once this is on, so the server can ship
	// first and the flag flips in its own step (spec §11). The body accepts
	// the five fields either way.
	CompromisosEnabled bool `env:"VISITAS_COMPROMISOS_ENABLED" envDefault:"false"`
	// VentanaBajadaDias is V of DA-3: how far back the visitas download
	// channel reaches (P2 Tarea 10). Changing it changes the channel's WHERE,
	// so it OBLIGES bumping the 'visitas' row of MSP_CFG_SYNC_EPOCH in the
	// same deploy (COBRANZA-SYNC.md §3) — otherwise rows that now qualify sit
	// below every phone's cursor and never arrive.
	VentanaBajadaDias int `env:"VISITAS_BAJADA_VENTANA_DIAS" envDefault:"92"`
	// RetrasoBajada is N of the download's safe mark (spec §5.4.4,
	// E-VIS-056): a row is delivered only when UPDATED_AT ≤ now − N, and the
	// writer rolls back a transaction whose stamp is N/2 old, waits on a lock
	// at most N/4 and stamps again after a COMMIT that returned N/2 late. It
	// delays WHEN a row arrives, not WHICH rows a zona gets, so it does not
	// oblige a sync_epoch bump by itself. Reader and writer read it from the
	// same process.
	RetrasoBajada time.Duration `env:"VISITAS_BAJADA_RETRASO" envDefault:"30s"`
	// TareasFCMEnabled turns on the FCM v1 alarm clock for the tareas channel
	// (spec §6.4, P3 Tarea 6): after the COMMIT of crear/cancelar a tarea,
	// one data message {"tipo":"sync"} goes to topic zona-<id>. Default
	// false. It is only an alarm clock — the phone always pulls — so off
	// costs latency (the 15-minute periodic brings the tarea), never data.
	TareasFCMEnabled bool `env:"TAREAS_FCM_ENABLED" envDefault:"false"`
	// FCMCredentialsFile is the path of the service-account JSON the owner
	// installs on the server. Empty, or a file that does not load, falls back
	// to the null avisador and the API boots anyway.
	FCMCredentialsFile string `env:"FCM_CREDENTIALS_FILE"`
}

// Reactivacion holds runtime knobs for the reactivación (R7) module's canal
// de envío — Fase 2. See docs/superpowers/specs/2026-07-20-reactivacion-r7-fase2-canal-design.md.
type Reactivacion struct {
	// Sender selects the MessageSender implementation: "fake" (default, always
	// succeeds, never touches a real number) or "cloudapi" (the real channel,
	// Meta's WhatsApp Cloud API via internal/platform/whatsapp — see
	// docs/adr/0010-whatsapp-cloud-api-and-the-always-on-edge.md). Any other
	// value falls back to "fake".
	Sender string `env:"REACTIVACION_SENDER" envDefault:"fake"`
	// PerfilEnvio selects the gobernador's pacing preset — see
	// reactivacionapp.PerfilProduccion (real anti-baneo pacing) and
	// reactivacionapp.PerfilDemo (relaxed knobs for a fast end-to-end demo).
	PerfilEnvio string `env:"REACTIVACION_PERFIL_ENVIO" envDefault:"demo"`
	// AutoSend gates whether the channel actually sends: true drains the queue
	// automatically (worker + governed pacing); false leaves every mensaje
	// encolado awaiting the Fase 3 approval action.
	AutoSend bool `env:"REACTIVACION_AUTO_SEND" envDefault:"false"`
	// ControlPct is the percentage of the cohorte assigned to the control
	// group (see reactivacionapp.Config.ControlPct).
	ControlPct int `env:"REACTIVACION_CONTROL_PCT" envDefault:"50"`
	// WorkerIntervalSeg is how often (in seconds) the EnvioWorker wakes to
	// drain a batch of the queue when AutoSend is true.
	WorkerIntervalSeg int `env:"REACTIVACION_WORKER_INTERVAL_SEG" envDefault:"30"`

	// ─── Copiloto next-best-product (Fase 3a) ───────────────────────────────

	// NBPAlmacenID is the Microsip ALMACEN_ID whose in-stock catalog the
	// copiloto draws next-best-product suggestions from.
	NBPAlmacenID int `env:"REACTIVACION_NBP_ALMACEN_ID" envDefault:"19"`
	// NBPPisoPrecio is the minimum credit-list price (whole pesos) a product
	// must reach to be offered as a next-best-product. [POR CONFIRMAR ~3000].
	NBPPisoPrecio int `env:"REACTIVACION_NBP_PISO_PRECIO" envDefault:"3000"`
	// NBPListaCredito is the PRECIOS_EMPRESA name whose price funds the payment
	// plan. It must match a PRECIOS_EMPRESA.NOMBRE among MICROSIP_PRICE_LIST_IDS:
	// list 42 (the base list the legacy code nicknamed "MUEBLERIAS") is named
	// "Precio de lista" in Microsip — that verbatim name is the default.
	NBPListaCredito string `env:"REACTIVACION_NBP_LISTA_CREDITO" envDefault:"Precio de lista"`
}

// ImageProcessor holds the runtime knobs for the
// internal/platform/imageprocessor pipeline. Set Enabled=false to opt out
// at runtime; the package falls back to its NoOp passthrough impl. The
// other fields are only consulted when Enabled is true.
type ImageProcessor struct {
	Enabled              bool  `env:"IMAGEPROCESSOR_ENABLED" envDefault:"true"`
	MaxLongSidePx        int   `env:"IMAGEPROCESSOR_MAX_LONG_SIDE_PX" envDefault:"1920"`
	JPEGQuality          int   `env:"IMAGEPROCESSOR_JPEG_QUALITY" envDefault:"85"`
	PNGCompression       int   `env:"IMAGEPROCESSOR_PNG_COMPRESSION" envDefault:"-1"`
	MaxInputBytes        int64 `env:"IMAGEPROCESSOR_MAX_INPUT_BYTES" envDefault:"15728640"`
	RecompressWebPToJPEG bool  `env:"IMAGEPROCESSOR_WEBP_TO_JPEG" envDefault:"true"`
	PreserveSmallImages  bool  `env:"IMAGEPROCESSOR_PRESERVE_SMALL" envDefault:"true"`
	SmallImageBytes      int64 `env:"IMAGEPROCESSOR_SMALL_IMAGE_BYTES" envDefault:"524288"`
}

// validate enforces shape invariants on the knob ranges. The
// imageprocessor package re-validates after mapping to its Options type;
// this layer catches obvious misconfigs before the package is even
// invoked.
func (i ImageProcessor) validate() error {
	if !i.Enabled {
		return nil
	}
	if i.MaxLongSidePx < 0 {
		return fmt.Errorf("%w: IMAGEPROCESSOR_MAX_LONG_SIDE_PX must be >= 0 (got %d)", errImageProcessor, i.MaxLongSidePx)
	}
	if i.JPEGQuality < 1 || i.JPEGQuality > 100 {
		return fmt.Errorf("%w: IMAGEPROCESSOR_JPEG_QUALITY must be in [1,100] (got %d)", errImageProcessor, i.JPEGQuality)
	}
	if i.MaxInputBytes < 1 {
		return fmt.Errorf("%w: IMAGEPROCESSOR_MAX_INPUT_BYTES must be >= 1 (got %d)", errImageProcessor, i.MaxInputBytes)
	}
	switch i.PNGCompression {
	case -1, 0, -2, -3:
	default:
		return fmt.Errorf("%w: IMAGEPROCESSOR_PNG_COMPRESSION must be one of {-1,0,-2,-3} (got %d)", errImageProcessor, i.PNGCompression)
	}
	if i.SmallImageBytes < 0 {
		return fmt.Errorf("%w: IMAGEPROCESSOR_SMALL_IMAGE_BYTES must be >= 0 (got %d)", errImageProcessor, i.SmallImageBytes)
	}
	return nil
}

// Storage holds blob-storage configuration for the ventas module's image
// uploads. The deployment target writes blobs to a local directory; cloud
// object storage is intentionally not part of this configuration.
type Storage struct {
	Dir string `env:"STORAGE_DIR" envDefault:"./var/uploads"`
}

// Archivo holds configuration of the read-only archivo module (legacy
// "ventas locales"). Its photos are NOT copied: they are read in place from
// the folder the old Node backend wrote them to (ruling R13).
type Archivo struct {
	// FotosDir is the folder holding the legacy photos. Optional: empty means
	// not configured and every photo shows as "no disponible".
	FotosDir string `env:"ARCHIVO_FOTOS_DIR" envDefault:""`
}

// App holds general app settings.
type App struct {
	Env       Environment `env:"APP_ENV" envDefault:"development"`
	LogLevel  string      `env:"APP_LOG_LEVEL" envDefault:"info"`
	LogFormat string      `env:"APP_LOG_FORMAT" envDefault:"text"`
	// MinAppVersion is the minimum mobile app version NAME ("2.17.0") the API
	// accepts. Empty disables the gate. It is a version name, not a
	// versionCode, because that is what X-App-Version carries — and the gate
	// exists to stop OLD builds, which only ever send the name.
	//
	// This is the backstop for the in-app gate: a phone that never reads the
	// Firestore config still reaches the API. Turn it on only AFTER the new
	// app is published; a wrong value locks out the fleet, and clearing it
	// reverts just as fast. See docs/module-standards/ENTREGA_GARANTIZADA.md.
	MinAppVersion string `env:"MIN_APP_VERSION" envDefault:""`
}

// HTTP holds HTTP server settings.
type HTTP struct {
	Port            int           `env:"APP_PORT" envDefault:"3001"`
	ReadTimeout     time.Duration `env:"HTTP_READ_TIMEOUT" envDefault:"10s"`
	WriteTimeout    time.Duration `env:"HTTP_WRITE_TIMEOUT" envDefault:"30s"`
	IdleTimeout     time.Duration `env:"HTTP_IDLE_TIMEOUT" envDefault:"120s"`
	ShutdownTimeout time.Duration `env:"HTTP_SHUTDOWN_TIMEOUT" envDefault:"30s"`
	MaxBodySizeMB   int           `env:"HTTP_MAX_BODY_SIZE_MB" envDefault:"10"`
	CORSOrigins     []string      `env:"CORS_ALLOWED_ORIGINS" envSeparator:"," envDefault:"http://localhost:3000"`
}

// Firebird holds Firebird connection settings (Microsip database).
//
// Charset defaults to UTF8: the firebirdsql driver delegates encoding
// translation to the Firebird server and Go strings stay UTF-8 native.
// Set FB_CHARSET=WIN1252 only when running against a server that does not
// transcode (legacy Microsip installs) and you can tolerate the parallel-write
// scenarios that motivated the old Node API choice.
type Firebird struct {
	Host         string `env:"FB_HOST" envDefault:"localhost"`
	Port         int    `env:"FB_PORT" envDefault:"3050"`
	Database     string `env:"FB_DATABASE"`
	User         string `env:"FB_USER" envDefault:"SYSDBA"`
	Password     string `env:"FB_PASSWORD"`
	Charset      string `env:"FB_CHARSET" envDefault:"UTF8"`
	PoolSize     int    `env:"FB_POOL_SIZE" envDefault:"10"`
	WireCrypt    bool   `env:"FB_WIRE_CRYPT" envDefault:"true"`
	WireCompress bool   `env:"FB_WIRE_COMPRESS" envDefault:"false"`
	// StatementTimeout is the server-side ceiling applied to every connection
	// via SET STATEMENT TIMEOUT. It is a guard against hung statements, not a
	// per-request SLA: legitimate background work (the clientes reconcile)
	// runs for minutes, so the default is deliberately generous. Set to 0 to
	// disable the SET entirely.
	StatementTimeout time.Duration `env:"FB_STATEMENT_TIMEOUT" envDefault:"10m"`
	// SlowQueryThreshold logs (WARN "firebird.consulta_lenta") every statement
	// whose execution plus fetch takes longer than this. Set to 0 to disable.
	SlowQueryThreshold time.Duration `env:"FB_SLOW_QUERY_THRESHOLD" envDefault:"1s"`
}

// DSN returns the connection string for the Firebird driver.
func (f Firebird) DSN() string {
	hostPort := net.JoinHostPort(f.Host, strconv.Itoa(f.Port))
	return fmt.Sprintf(
		"%s:%s@%s/%s?charset=%s&wire_crypt=%t&wire_compress=%t",
		f.User, f.Password, hostPort, f.Database, f.Charset,
		f.WireCrypt, f.WireCompress,
	)
}

// Meilisearch holds settings for the Meilisearch full-text search engine used
// by the clientes directory hub.
//
// URL is conditionally required by [Config.validate]:
//
//   - APP_ENV=production: required (no escape hatch).
//   - Anywhere else: required unless MEILISEARCH_ALLOW_UNCONFIGURED=true,
//     which boots with the NotConfigured client that returns
//     ErrMeilisearchNotConfigured on every call. Use only for environments
//     where search is not needed.
type Meilisearch struct {
	// URL is the base URL of the Meilisearch instance (e.g. http://localhost:7700).
	URL string `env:"MEILISEARCH_URL"`
	// APIKey is the Meilisearch master key or API key. Optional for local
	// development when MEILI_ENV=development (no auth required).
	APIKey string `env:"MEILISEARCH_API_KEY"`
	// IndexName is the UID of the clientes index. Defaults to "clientes".
	IndexName string `env:"MEILISEARCH_INDEX_NAME" envDefault:"clientes"`
	// VentasIndexName is the UID of the ventas index. Defaults to "ventas".
	VentasIndexName string `env:"MEILISEARCH_VENTAS_INDEX_NAME" envDefault:"ventas"`
	// SyncInterval is how often the background reconcile worker pushes
	// updates from Firebird into Meilisearch. Defaults to 5 minutes.
	// Task A3: wire into the reconcile worker.
	SyncInterval time.Duration `env:"MEILISEARCH_SYNC_INTERVAL" envDefault:"5m"`
	// AllowUnconfigured opts into the NotConfigured client when URL is unset.
	// Mutually exclusive with URL being set. Default false.
	AllowUnconfigured bool `env:"MEILISEARCH_ALLOW_UNCONFIGURED" envDefault:"false"`
}

// LLM holds settings for the local LLM client (Ollama dev / llama-server prod).
//
// Enabled defaults to false — the model never runs unless explicitly turned on
// via LLM_ENABLED=true. When Enabled is true, BaseURL is required.
type LLM struct {
	// BaseURL is the base URL of the local inference server (e.g. http://localhost:11434).
	// Required when Enabled is true.
	BaseURL string `env:"LLM_BASE_URL"`
	// Model is the model tag to use for inference requests. Defaults to a small
	// NON-reasoning instruct model: reasoning models (e.g. qwen3) emit thousands
	// of hidden "thinking" tokens per request (~100s/client), unusable for the
	// background worker; an instruct model answers directly (~10s/client).
	Model string `env:"LLM_MODEL" envDefault:"qwen2.5:7b-instruct"`
	// Enabled gates all LLM-backed features. Default false: the client is a
	// no-op and no network connection to an inference server is attempted.
	Enabled bool `env:"LLM_ENABLED" envDefault:"false"`
	// Timeout is the per-request deadline for inference calls. Defaults to 30s.
	Timeout time.Duration `env:"LLM_TIMEOUT" envDefault:"30s"`
	// APIKey is the bearer token for hosted OpenAI-compatible providers (e.g.
	// Gemini, OpenAI, Groq). Empty for local inference servers (Ollama,
	// llama-server) that need no auth — the Authorization header is omitted then.
	APIKey string `env:"LLM_API_KEY"`
}

// validate enforces that the LLM configuration is internally consistent.
// BaseURL is only required when Enabled is true.
func (l LLM) validate() error {
	if !l.Enabled {
		return nil
	}
	if l.BaseURL == "" {
		return errLLMBaseURLRequired
	}
	return nil
}

// WhatsApp holds settings for Meta's WhatsApp Cloud API client used by the
// internal/platform/whatsapp transport. See
// docs/adr/0010-whatsapp-cloud-api-and-the-always-on-edge.md for why this is
// Meta's official Cloud API and not whatsmeow.
//
// AppSecret is Meta's app secret. It is carried here even though the
// transport itself never reads it: a later task validates the webhook's
// X-Hub-Signature-256 HMAC with it, and splitting Meta's credentials across
// two config sections would be worse. The webhook's own verify token
// (WHATSAPP_WEBHOOK_VERIFY_TOKEN) is NOT part of this section — that is
// added by the task that builds the webhook.
//
// Enabled defaults to false — the real client never attempts a network
// connection unless explicitly turned on via WHATSAPP_ENABLED=true. When
// Enabled is true, Token, PhoneNumberID and BusinessAccountID are required.
type WhatsApp struct {
	// Enabled gates the real client. Default false: NewClient returns the
	// disabled client and no network connection is ever attempted.
	Enabled bool `env:"WHATSAPP_ENABLED" envDefault:"false"`
	// Token is the permanent (or long-lived) access token sent as the
	// Bearer credential on every Graph API call.
	Token string `env:"WHATSAPP_TOKEN"`
	// PhoneNumberID is Meta's phone_number_id: the sending number's id in
	// the Graph API, used to build the /{phone_number_id}/messages and
	// /{phone_number_id}/media endpoints.
	PhoneNumberID string `env:"WHATSAPP_PHONE_NUMBER_ID"`
	// BusinessAccountID is Meta's WhatsApp Business Account id (WABA id).
	// Not used by any Graph API call this transport makes today; carried
	// for the webhook and future template-management calls.
	BusinessAccountID string `env:"WHATSAPP_BUSINESS_ACCOUNT_ID"`
	// AppSecret is Meta's app secret. See the type doc for why it lives
	// here even though this transport does not read it yet.
	AppSecret string `env:"WHATSAPP_APP_SECRET"`
	// APIVersion is the Graph API version segment used to build every
	// endpoint (e.g. "v21.0").
	APIVersion string `env:"WHATSAPP_API_VERSION" envDefault:"v21.0"`
	// Timeout is the per-request deadline applied to every Graph API call.
	Timeout time.Duration `env:"WHATSAPP_TIMEOUT" envDefault:"15s"`
	// BaseURL overrides the Graph API base URL. Empty defaults to
	// https://graph.facebook.com in the real client; tests point this at
	// an httptest.Server so no test ever touches the real network.
	BaseURL string `env:"WHATSAPP_BASE_URL"`
}

// validate enforces that the WhatsApp configuration is internally
// consistent. Token, PhoneNumberID and BusinessAccountID are only required
// when Enabled is true.
func (w WhatsApp) validate() error {
	if !w.Enabled {
		return nil
	}
	if w.Token == "" || w.PhoneNumberID == "" || w.BusinessAccountID == "" {
		return errWhatsAppCredsRequired
	}
	return nil
}

// Canal holds settings for the canal module (internal/canal): where its
// durable SQLite mailbox lives, the webhook's own verify token — which
// [WhatsApp]'s doc comment explicitly says does NOT belong in that
// section — plus the shared secret and forwarding target used for internal
// traffic between the VPS and the store's on-premise server. See
// docs/adr/0010-whatsapp-cloud-api-and-the-always-on-edge.md.
//
// WebhookVerifyToken answers Meta's GET subscription challenge
// (hub.verify_token). It is distinct from WhatsApp.AppSecret, which signs
// the POST payload's X-Hub-Signature-256 header instead — two different
// Meta credentials serving two different purposes.
//
// SharedToken authenticates internal HTTP traffic in both directions: it
// protects POST /canal/v1/salientes on the VPS (checked via hmac.Equal),
// and ForwarderClient sends it to the store's on-premise server when
// pushing an entrante. One value for both legs, because they are the same
// trust boundary (this VPS and this store's on-premise server, nothing
// else).
//
// All fields are optional at this layer: canal's own module wiring (Task 7)
// decides whether an empty value means "feature disabled" or "refuse to
// boot" — this config section only carries the values through.
type Canal struct {
	// SQLitePath is where the durable mailbox
	// (internal/canal/infra/canalsqlite) opens its SQLite file. Read by
	// internal/canal/module.go (Task 7); canalsqlite.Open creates the file
	// and its schema if they do not yet exist. Matches the STORAGE_DIR
	// convention (Storage.Dir above): a relative default under ./var so a
	// bare checkout works without any operator setup.
	SQLitePath string `env:"CANAL_SQLITE_PATH" envDefault:"./var/canal/buzon.db"`
	// WebhookVerifyToken is compared (via hmac.Equal) against Meta's
	// hub.verify_token query parameter on the webhook's GET challenge.
	WebhookVerifyToken string `env:"WHATSAPP_WEBHOOK_VERIFY_TOKEN"`
	// SharedToken is the pre-shared secret for VPS<->store internal traffic.
	// See the type doc for why one value covers both directions.
	SharedToken string `env:"CANAL_SHARED_TOKEN"`
	// ForwarderURL is the store's on-premise server endpoint ForwarderClient
	// POSTs each entrante to. A full URL, not a base to which a path is
	// appended — Task 10 owns the store-side contract and may need to point
	// this at whatever path the real endpoint uses.
	ForwarderURL string `env:"CANAL_FORWARDER_URL"`
	// ForwarderTimeout bounds each forwarding HTTP call. Zero (the env var
	// unset) falls back to a sane default in canalhttp.NewForwarderClient.
	ForwarderTimeout time.Duration `env:"CANAL_FORWARDER_TIMEOUT" envDefault:"15s"`
	// TiendaAllowedIPs optionally restricts POST
	// /v2/reactivacion/tienda/mensaje-entrante (cmd/api, the store's
	// Windows box — NOT internal/canal, which is sealed and never reads
	// this) to a comma-separated list of caller IPs, on top of SharedToken.
	// Empty (the default) disables the check entirely — required so local
	// development and the test suite need no configuration to reach the
	// route. Best-effort only: see reactivacionhttp.tiendaIPMiddleware's
	// doc comment for why this may not see the VPS's real address once
	// traffic crosses the store's pinggy tunnel. The shared token remains
	// the actual security boundary regardless of this setting.
	TiendaAllowedIPs string `env:"CANAL_TIENDA_ALLOWED_IPS"`
}

// Winback holds settings for cmd/winback, the always-on binary that runs
// internal/canal on the Linux VPS. See
// docs/adr/0010-whatsapp-cloud-api-and-the-always-on-edge.md for why that
// binary exists.
//
// Port is the only field here: every other HTTP knob (read/write/idle/
// shutdown timeouts, max body size) is shared with cmd/api via [HTTP].
// cmd/winback and cmd/api never run on the same machine — they read
// separate .env files on separate hosts — so sharing those four fields
// costs nothing and avoids a second place for them to drift out of sync.
type Winback struct {
	// Port is the HTTP port cmd/winback binds. Distinct from HTTP.Port
	// (cmd/api's port, read from APP_PORT) so both fields can be set at
	// once in a shared .env.example without colliding.
	Port int `env:"WINBACK_PORT" envDefault:"8090"`
}

// validate enforces that the Meilisearch configuration is internally
// consistent. See the [Meilisearch] type doc for the conditional-URL matrix.
func (m Meilisearch) validate(appEnv Environment) error {
	if m.URL != "" {
		return nil
	}
	if appEnv == EnvProduction {
		return errMeilisearchURLRequired
	}
	if m.AllowUnconfigured {
		return nil
	}
	return errMeilisearchURLRequired
}

// Firebase holds Firebase Admin SDK settings.
//
// ProjectID is conditionally required by [Config.validate]:
//
//   - APP_ENV=production: required (no escape hatch).
//   - APP_ENV=development with FIREBASE_DEV_MODE=true: not required;
//     the DevMode token client takes over and accepts "dev:<uid>" tokens.
//   - Anywhere else: required unless FIREBASE_ALLOW_UNCONFIGURED=true,
//     which boots with the NotConfigured client that returns 401 on every
//     authenticated request. Use only for staging-without-auth or
//     internal-tooling-only deployments.
type Firebase struct {
	ProjectID          string `env:"FIREBASE_PROJECT_ID"`
	ServiceAccountPath string `env:"FIREBASE_SERVICE_ACCOUNT_PATH" envDefault:"./serviceAccountKey.json"`
	DevMode            bool   `env:"FIREBASE_DEV_MODE" envDefault:"false"`
	AllowUnconfigured  bool   `env:"FIREBASE_ALLOW_UNCONFIGURED" envDefault:"false"`
}

// Sync holds Microsip sync worker settings.
type Sync struct {
	Enabled   bool          `env:"MICROSIP_SYNC_ENABLED" envDefault:"false"`
	Interval  time.Duration `env:"MICROSIP_SYNC_INTERVAL" envDefault:"5s"`
	BatchSize int           `env:"MICROSIP_SYNC_BATCH_SIZE" envDefault:"500"`
}

// Load parses environment variables into a Config and validates it.
func Load() (*Config, error) {
	cfg := &Config{}
	if err := env.Parse(cfg); err != nil {
		return nil, fmt.Errorf("config: parse env: %w", err)
	}
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("config: validate: %w", err)
	}
	// Performance and logging knobs are corrected, never fatal: the phones
	// depend on this API being up.
	if warn := cfg.Desempeno.normalize(cfg.HTTP.WriteTimeout); warn != "" {
		slog.Warn("config: valor corregido", "detalle", warn)
	}
	if cfg.Firebird.SlowQueryThreshold < 0 {
		slog.Warn("config: valor corregido", "detalle",
			fmt.Sprintf("FB_SLOW_QUERY_THRESHOLD=%s es negativo; se usa 1s", cfg.Firebird.SlowQueryThreshold))
		cfg.Firebird.SlowQueryThreshold = time.Second
	}
	return cfg, nil
}

func (c *Config) validate() error {
	var errs []error

	if !c.App.Env.IsValid() {
		errs = append(errs, fmt.Errorf("%w: %q", errInvalidAppEnv, c.App.Env))
	}

	switch strings.ToLower(c.App.LogLevel) {
	case "debug", "info", "warn", "error":
	default:
		errs = append(errs, fmt.Errorf("%w: %q", errInvalidLogLevel, c.App.LogLevel))
	}

	switch strings.ToLower(c.App.LogFormat) {
	case "text", "json":
	default:
		errs = append(errs, fmt.Errorf("%w: %q", errInvalidLogFormat, c.App.LogFormat))
	}

	if c.HTTP.Port < 1 || c.HTTP.Port > 65535 {
		errs = append(errs, fmt.Errorf("%w: %d", errInvalidPort, c.HTTP.Port))
	}

	if c.HTTP.MaxBodySizeMB < 1 {
		errs = append(errs, fmt.Errorf("%w: %d", errInvalidBodySize, c.HTTP.MaxBodySizeMB))
	}

	// Each section owns its own conditional rules; collecting them behind a
	// single loop (rather than one `if err := X.validate(); err != nil`
	// block per section) keeps this function's cyclomatic complexity flat
	// as sections are added.
	for _, validate := range []func() error{
		func() error { return c.Firebase.validate(c.App.Env) },
		func() error { return c.Meilisearch.validate(c.App.Env) },
		c.LLM.validate,
		c.Storage.validate,
		c.ImageProcessor.validate,
		c.MicrosipVenta.validate,
		c.Microsip.validate,
		c.WhatsApp.validate,
	} {
		if err := validate(); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// validate enforces that the storage configuration is internally
// consistent.
func (s Storage) validate() error {
	if strings.TrimSpace(s.Dir) == "" {
		return errStorageDirRequired
	}
	return nil
}

// validate enforces the conditional rules around Firebase configuration.
// See the [Firebase] type doc for the matrix.
func (f Firebase) validate(appEnv Environment) error {
	if f.DevMode && appEnv != EnvDevelopment {
		return errFirebaseDevModeOnlyInDev
	}
	if f.ProjectID != "" {
		return nil
	}
	switch appEnv {
	case EnvProduction:
		return errFirebaseRequired
	case EnvDevelopment:
		if f.DevMode {
			return nil
		}
	case EnvStaging, EnvTest:
		// fall through to the AllowUnconfigured escape hatch.
	}
	if f.AllowUnconfigured {
		return nil
	}
	return errFirebaseRequired
}
