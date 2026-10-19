//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package sim

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/auth"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitashttp"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Petición en el servidor ───────────────────────────────────────────────

// punto es un lugar del camino de escritura donde una petición puede quedar
// retenida (conexión del pool que no llega; transacción abierta con los
// INSERT hechos y sin confirmar).
type punto int

const (
	puntoNinguno punto = iota
	puntoAntesDeTx
	puntoEnTx
	// puntoTrasCommit: el COMMIT ya quedó en la base (otras peticiones ven las
	// filas) y la llamada de commit todavía no regresa. Es la ventana del
	// commit ambiguo (E-VIS-027) en la que un reintento concurrente hace
	// replay. Agente adversario, Tarea 19: solo se alcanza forzado
	// ("retener:tras_commit"), para no cambiar el sorteo de las semillas.
	puntoTrasCommit
)

func (p punto) String() string {
	switch p {
	case puntoAntesDeTx:
		return "antes_de_tx"
	case puntoEnTx:
		return "en_tx"
	case puntoTrasCommit:
		return "tras_commit"
	case puntoNinguno:
	}
	return "ninguno"
}

// peticionSim viaja en el contexto de cada POST y lleva sus fallas de servidor.
type peticionSim struct {
	n        int
	visitaID string

	retenerEn        punto
	commit           modoCommit
	borrarTrasCommit bool
	storeFallaEn     int // el n-ésimo Store falla (0 = ninguno)

	destino  *bool
	retenida chan struct{}
	soltar   chan bool // true = sigue, false = se cancela (el cliente se fue)
	hecha    chan struct{}

	// tardia es la transacción de un commitTardio, pendiente de aplicar.
	tardia *txFalsa

	mu          sync.Mutex
	stores      int
	claves      []string
	alConfirmar func()
}

type ctxPeticionClave struct{}

func peticionDe(ctx context.Context) *peticionSim {
	p, _ := ctx.Value(ctxPeticionClave{}).(*peticionSim)
	return p
}

func (p *peticionSim) punto(ctx context.Context, pt punto) error {
	if p.retenerEn != pt || pt == puntoNinguno {
		return nil
	}
	p.retenida <- struct{}{}
	if sigue := <-p.soltar; !sigue {
		return context.Canceled
	}
	return ctx.Err()
}

var errStoreInyectado = &simError{"sim: Store falló (disco)"}

type simError struct{ s string }

func (e *simError) Error() string { return e.s }

func (p *peticionSim) alGuardarBlob() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stores++
	if p.storeFallaEn > 0 && p.stores == p.storeFallaEn {
		return errStoreInyectado
	}
	return nil
}

func (p *peticionSim) anotarClave(k string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.claves = append(p.claves, k)
}

func (p *peticionSim) clavesEscritas() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.claves)
}

// ─── Bandeja (MSP_FAILED_INTENTS) modelada ─────────────────────────────────

// filaBandeja es una fila de la bandeja. Entera = el cuerpo guardado es la
// petición completa (se puede reaplicar); una fila cortada no reconstruye la
// visita (E-VIS-024).
type filaBandeja struct {
	visitaID string
	status   int
	entera   bool
	id       string
}

// bandejaFalsa es el fakeStore del plan: su Save puede fallar a la vez que la
// petición (el pool trabado que perdió dos pagos, UploadDecision.kt).
type bandejaFalsa struct {
	mu    sync.Mutex
	filas []filaBandeja
	sig   int
}

func (b *bandejaFalsa) save(f filaBandeja) string {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sig++
	f.id = "intento-" + strconv.Itoa(b.sig)
	b.filas = append(b.filas, f)
	return f.id
}

// ─── Servidor ──────────────────────────────────────────────────────────────

// peso de la visita frente al tope de cuerpo (E-VIS-020, rama de la Tarea 6b
// todavía sin integrar: aquí se modela, no se ejecuta).
type peso int

const (
	pesoNormal       peso = iota
	pesoGrande            // sobre el tope: 413 visita_body_too_large con resguardo entero
	pesoIncapturable      // sobre el techo de la bandeja: 413 _to_capture, sin fila ni cabecera
)

// Servidor envuelve el router REAL de visitas (visitashttp.MountRouter sobre
// el app.Service real): la clave con nonce (multipart_helpers.go), la
// reparación del reenvío (registrar_visita_con_imagenes.go) e imagen_ids con
// fila Y archivo (obtener_visita.go) son código de producción. Lo modelado es
// lo que va por fuera del módulo: la captura a la bandeja y el tope de 413.
type Servidor struct {
	repo    outbound.VisitasRepo
	imgs    outbound.VisitasImagenesRepo
	disco   outbound.StorageProvider
	base    *baseFalsa // nil en la versión Firebird
	borrar  func(key string)
	h       http.Handler
	bandeja *bandejaFalsa
	baseCtx context.Context //nolint:containedctx // la versión Firebird lleva aquí la transacción de prueba

	// cabeceraConCuerpoCortado reproduce el defecto anterior a E-VIS-024:
	// X-Intent-Captured con una fila cortada. Solo para el control positivo.
	cabeceraConCuerpoCortado bool

	retenida  *peticionSim
	resueltas []resuelta // retenidas resueltas porque otra petición se bloqueó en su candado
	sigN      int
}

func usuarioSim() auth.CurrentUser {
	return auth.CurrentUser{
		ID:          uuid.MustParse("5b0c1e2a-7d3f-4a51-9c2e-1f0a9b8c7d6e"),
		FirebaseUID: "fb-sim-visitas",
		Email:       "cobrador.sim@muebleriamsp.mx",
		Nombre:      "Hernández López, Rosa",
		Permisos:    []string{string(auth.PermCobranzaVerPagos)},
	}
}

func nuevoServidorFalso(clock outbound.Clock) *Servidor {
	base := nuevaBaseFalsa()
	disco := nuevoDiscoFalso()
	svc := app.NewService(base, clock, app.WithImagenes(base, disco, base), app.WithLogger(slog.New(slog.DiscardHandler)))
	s := &Servidor{repo: base, imgs: base, disco: disco, base: base, borrar: disco.borrar, bandeja: &bandejaFalsa{}, baseCtx: context.Background()}
	s.h = montar(svc)
	return s
}

// montar arma el router real con el usuario plantado (como el authn real).
// Cada petición se arma sobre baseCtx, que en la versión Firebird lleva la
// transacción de prueba (firebird.GetQuerier la toma de ahí).
func montar(svc *app.Service) http.Handler {
	r := chi.NewRouter()
	cu := usuarioSim()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			next.ServeHTTP(w, req.WithContext(auth.PlantCurrentUser(req.Context(), cu)))
		})
	})
	visitashttp.MountRouter(r, svc)
	return r
}

// Peticion es lo que el teléfono manda.
type Peticion struct {
	VisitaID    string
	Cuerpo      []byte
	ContentType string
	Peso        peso
}

// Respuesta es lo que el teléfono recibe. Eco nil = sin cuerpo legible.
type Respuesta struct {
	Status   int
	Eco      *string
	Cabecera string
}

// FallasServidor son las fallas que el POST sufre dentro del servidor.
type FallasServidor struct {
	RetenerEn        punto
	Commit           modoCommit
	BorrarTrasCommit bool
	StoreFallaEn     int
	CapturaFalla     bool
	CortarSubida     bool
	// Destino fija qué hace la retenida cuando otra petición se bloquea en su
	// candado (nil = se sortea).
	Destino *bool
}

// resultadoPost es lo que pasó en el servidor (para el historial).
type resultadoPost struct {
	resp     Respuesta
	retenida bool
	bandeja  *filaBandeja
}

// Post corre el POST en su propia gorutina y espera a que termine, a que quede
// retenido o a que se bloquee en un candado de la retenida (entonces la
// resuelve con su destino, que es lo que haría Firebird al soltar el candado).
func (s *Servidor) Post(req Peticion, f FallasServidor, destinoRetenida func() bool) resultadoPost {
	s.sigN++
	p := &peticionSim{
		n: s.sigN, visitaID: req.VisitaID, retenerEn: f.RetenerEn, commit: f.Commit, storeFallaEn: f.StoreFallaEn, destino: f.Destino,
		retenida: make(chan struct{}), soltar: make(chan bool), hecha: make(chan struct{}),
	}
	if s.retenida != nil {
		p.retenerEn = puntoNinguno // una sola retenida a la vez
	}
	if f.BorrarTrasCommit {
		p.alConfirmar = func() {
			for _, k := range p.clavesEscritas() {
				s.borrar(k)
			}
		}
	}
	var out resultadoPost
	go func() {
		defer close(p.hecha)
		out = s.servir(p, req, f)
	}()
	for {
		select {
		case <-p.hecha:
			return out
		case <-p.retenida:
			s.retenida = p
			return resultadoPost{retenida: true}
		case a := <-s.bloqueos():
			if a.dueno == s.retenida && s.retenida != nil {
				sigue := destinoRetenida()
				if s.retenida.destino != nil {
					sigue = *s.retenida.destino
				}
				s.resueltas = append(s.resueltas, resuelta{s.retenida.visitaID, sigue})
				s.resolverRetenida(sigue)
			}
		}
	}
}

func (s *Servidor) bloqueos() chan aviso {
	if s.base == nil {
		return nil
	}
	return s.base.bloqueos
}

type resuelta struct {
	visitaID string
	sigue    bool
}

// resolverRetenida suelta a la petición retenida y espera a que termine. Su
// respuesta no la recibe nadie (el cliente ya se fue); lo que dejó en la base,
// el disco y la bandeja lo ve el mundo al observar. Devuelve la visita.
func (s *Servidor) resolverRetenida(sigue bool) (string, bool) {
	p := s.retenida
	if p == nil {
		return "", false
	}
	s.retenida = nil
	p.soltar <- sigue
	<-p.hecha
	return p.visitaID, true
}

func (s *Servidor) servir(p *peticionSim, req Peticion, f FallasServidor) resultadoPost {
	if s.base != nil {
		defer s.base.liberar(p)
	}
	switch req.Peso {
	case pesoIncapturable:
		return resultadoPost{resp: Respuesta{Status: http.StatusRequestEntityTooLarge}}
	case pesoGrande:
		return s.capturar(req, f, http.StatusRequestEntityTooLarge, nil)
	case pesoNormal:
	}
	cuerpo := req.Cuerpo
	if f.CortarSubida {
		cuerpo = cuerpo[:len(cuerpo)/2]
	}
	ctx := context.WithValue(s.baseCtx, ctxPeticionClave{}, p)
	r := httptest.NewRequestWithContext(ctx, http.MethodPost, "/visitas", bytes.NewReader(cuerpo))
	r.Header.Set("Content-Type", req.ContentType)
	r.Header.Set("Idempotency-Key", req.VisitaID)
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, r)
	if s.base != nil {
		s.base.aplicarTardia(p) // E-VIS-030: el COMMIT tardío aterriza ahora
	}
	if rec.Code >= http.StatusBadRequest {
		return s.capturar(req, f, rec.Code, rec.Body.Bytes())
	}
	return resultadoPost{resp: Respuesta{Status: rec.Code, Eco: ecoDe(rec.Body.Bytes())}}
}

// capturar modela la captura a la bandeja de un 4xx/5xx: fila si Save no
// falla; X-Intent-Captured solo con la fila guardada y entera (E-VIS-024).
func (s *Servidor) capturar(req Peticion, f FallasServidor, status int, cuerpo []byte) resultadoPost {
	out := resultadoPost{resp: Respuesta{Status: status, Eco: ecoDe(cuerpo)}}
	if f.CapturaFalla {
		return out
	}
	fila := filaBandeja{visitaID: req.VisitaID, status: status, entera: !f.CortarSubida}
	fila.id = s.bandeja.save(fila)
	out.bandeja = &fila
	if fila.entera || s.cabeceraConCuerpoCortado {
		out.resp.Cabecera = fila.id
	}
	return out
}

func ecoDe(b []byte) *string {
	var dto struct {
		ID *string `json:"id"`
	}
	if len(b) == 0 || json.Unmarshal(b, &dto) != nil || dto.ID == nil {
		return nil
	}
	return dto.ID
}

// RespuestaGet es GET /v2/visitas/{id} visto por el teléfono. Codigo nil =
// sin respuesta HTTP.
type RespuestaGet struct {
	Codigo    *int
	ID        *string
	ImagenIDs []string // nil = el campo no vino
	HayCuerpo bool
}

// Get llama al GET real.
func (s *Servidor) Get(id string) RespuestaGet {
	r := httptest.NewRequestWithContext(s.baseCtx, http.MethodGet, "/visitas/"+id, http.NoBody)
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, r)
	codigo := rec.Code
	out := RespuestaGet{Codigo: &codigo}
	var dto struct {
		ID        *string  `json:"id"`
		ImagenIDs []string `json:"imagen_ids"`
	}
	if codigo == http.StatusOK && json.Unmarshal(rec.Body.Bytes(), &dto) == nil {
		out.HayCuerpo = true
		out.ID = dto.ID
		out.ImagenIDs = dto.ImagenIDs
	}
	return out
}

// ByIDs llama al GET /v2/visitas/by-ids real. ok=false = la tanda falló.
func (s *Servidor) ByIDs(ids []string) ([]string, bool) {
	r := httptest.NewRequestWithContext(s.baseCtx, http.MethodGet, "/visitas/by-ids?ids="+strings.Join(ids, ","), http.NoBody)
	rec := httptest.NewRecorder()
	s.h.ServeHTTP(rec, r)
	if rec.Code != http.StatusOK {
		return nil, false
	}
	var out []string
	if json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		return nil, false
	}
	return out, true
}

// estadoDe lee, por los puertos y no por el handler, qué tiene el servidor de
// la visita: fila y fotos con fila Y archivo en disco.
func (s *Servidor) estadoDe(id string) (bool, []string) {
	vid := uuid.MustParse(id)
	if _, err := s.repo.FindByID(s.baseCtx, vid); err != nil {
		return false, nil
	}
	imgs, err := s.imgs.ListImagenes(s.baseCtx, vid)
	if err != nil {
		return true, nil
	}
	var fotos []string
	for _, img := range imgs {
		if ok, err := s.disco.Exists(s.baseCtx, img.Storage().Key()); err == nil && ok {
			fotos = append(fotos, img.ID().String())
		}
	}
	slices.Sort(fotos)
	return true, fotos
}

// clavesDeFotos devuelve las claves de las filas de imagen de la visita.
func (s *Servidor) clavesDeFotos(id string) []string {
	imgs, err := s.imgs.ListImagenes(s.baseCtx, uuid.MustParse(id))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(imgs))
	for _, img := range imgs {
		out = append(out, img.Storage().Key())
	}
	return out
}

// ─── Red ───────────────────────────────────────────────────────────────────

// Falla es una falla inyectable. El catálogo es el de spec §8.1 más los
// pedidos del dueño (corte a media subida, commit ambiguo, archivo que
// desaparece tras el commit, reintentos sin tope y el orden (c) de H11).
type Falla int

const (
	PerderPeticion Falla = iota
	PerderRespuesta
	Duplicar
	Retener
	CortarSubida
	Cuerpo200Truncado
	Proxy200Ajeno
	Status503
	CapturaFalla
	CommitFallido
	CommitAmbiguo
	ArchivoTrasCommit
	StoreFalla
	GetPerdido
	Get503
	ByIDsFalla
	numFallas
)

var nombresFalla = [...]string{
	"perder_peticion", "perder_respuesta", "duplicar", "retener", "cortar_subida", "cuerpo_200_truncado",
	"proxy_200_ajeno", "status_503", "captura_falla", "commit_fallido", "commit_ambiguo",
	"archivo_tras_commit", "store_falla", "get_perdido", "get_503", "by_ids_falla",
}

func (f Falla) String() string { return nombresFalla[f] }

// Red decide las fallas con un RNG sembrado: la misma semilla da las mismas
// fallas en el mismo orden.
type Red struct {
	rng      *rand.Rand
	prob     [numFallas]float64
	perfecta bool
}

func nuevaRed(semilla uint64, prob [numFallas]float64) *Red {
	return &Red{rng: rand.New(rand.NewPCG(semilla, semilla^0x9e3779b97f4a7c15)), prob: prob}
}

func (r *Red) pasa(f Falla) bool {
	if r.perfecta {
		r.rng.Float64() // consume igual, para que reparar la red no cambie el resto
		return false
	}
	return r.rng.Float64() < r.prob[f]
}

func (r *Red) entero(n int) int { return r.rng.IntN(n) }
