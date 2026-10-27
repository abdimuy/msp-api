package sim

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"sort"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── El mundo de las tareas de oficina (P3 Tarea 7, E-VIS-102) ─────────────
//
// Modela lo que P3 agrega encima de la bajada de P2, con tiempo virtual:
//
//   - asignar, cancelar y reemplazar por el app.Service REAL (CrearTarea,
//     CancelarTarea), con doble envío seguido, doble envío CONCURRENTE (la
//     segunda petición corre entera dentro del INSERT de la primera, que
//     choca con la llave) y el INSERT de un reemplazo que falla;
//   - la bajada de tareas por el app.Service REAL (SyncTareasZona, digest,
//     ids, by-ids) sobre un repositorio falso de MSP_TAREAS_VISITA con UN
//     predicado (zona, FECHA ≥ desde, UPDATED_AT ≤ upper) y la marca segura
//     upper = ahora − N;
//   - el aviso FCM tras el COMMIT como despertador que se puede perder, y un
//     teléfono modelo con cursor par que baja cuando le llega el push y en el
//     periódico de 15 minutos;
//   - el estado derivado por ListarTareas (desktop) y por
//     domain.DerivarEstadoTarea sobre lo que el teléfono bajó.
//
// Lo que NO es código de producción, dicho en voz alta: el repositorio y su
// transacción están MODELADOS (la transacción real es visitasfb.Repo.RunInTx;
// el reemplazo y la carrera contra Firebird los mide
// visitashttp/tareas_carrera_e2e_test.go, E-VIS-103). El COMMIT es
// instantáneo: el commit tardío de una tarea ya lo cubre E-VIS-094 con la
// misma marca. El periódico es exacto cada 15 min desde el arranque (Android
// lo atrasa: WorkManager no garantiza el minuto; eso es del teléfono, P3
// Tareas 11 y 14). El push llega con una latencia sorteada de 0.5 a 10 s.
//
// Invariantes (verificarT, después de CADA acción):
//
//   - I2: un id = una fila en MSP_TAREAS_VISITA; un doble envío (seguido o
//     concurrente) responde lo mismo las dos veces; con otro contenido, 422.
//   - I4: para la zona del teléfono, sync drenado, ids, by-ids y digest (count
//     y hash) dan el mismo conjunto (id, updated_at).
//   - I9: el estado que se muestra es el de recalcular desde cero (un
//     app.Service nuevo, sin nada guardado), y el teléfono deriva lo mismo
//     sobre lo que bajó.
//   - I-llegada: toda versión de una tarea de la zona escrita en u está en el
//     teléfono a más tardar en u + N + 15 min, aunque se pierdan TODOS los
//     push (el push es opcional para el resultado).
//   - I-reemplazo (en la acción): si el INSERT de la nueva falla, la vieja
//     queda como estaba y la nueva no existe; si no falla, las dos cambian.

const (
	periodoTareas = 15 * time.Minute
	pasosGuionT   = 80
	ventasT       = 6
)

// opcionesTareas: cada bandera es UN defecto (control positivo de su
// invariante), salvo pushPerdidos, que es el escenario "se pierden todos los
// push".
type opcionesTareas struct {
	sinUnico         bool // la tabla sin PRIMARY KEY: el INSERT no choca (I2)
	cursorSoloTiempo bool // el sync sin desempate por ID (I4)
	idsSinMarca      bool // el canal ids sin UPDATED_AT ≤ upper (I4)
	estadoGuardado   bool // el estado se guarda la primera vez que se ve (I9)
	sinPeriodico     bool // el teléfono solo baja cuando le llega un push (I-llegada)
	txNoAtomica      bool // cancelar la vieja y el INSERT de la nueva sin rollback (I-reemplazo)
	pushPerdidos     bool // escenario: ningún push llega
}

// AccionT es un paso del guion de tareas.
type AccionT struct {
	Nombre string `json:"nombre"`
	Cual   int    `json:"cual,omitempty"`
	// Modo de asignar: 0 una vez, 1 doble seguido, 2 doble concurrente, 3
	// doble con otro contenido, 4 doble concurrente con otro contenido
	// (E-VIS-107). De cancelar: 0 una vez, 1 dos veces.
	Modo   int   `json:"modo,omitempty"`
	Dias   int   `json:"dias,omitempty"`
	Hora   bool  `json:"hora,omitempty"`
	Falla  bool  `json:"falla,omitempty"`
	D      int64 `json:"d,omitempty"` // ms
	Limite int   `json:"limite,omitempty"`
}

type telT struct {
	cursor  *time.Time
	afterID *string
	tareas  map[string]*domain.Tarea
}

type entregaPush struct {
	en   time.Time
	zona int
}

type mundoT struct {
	op     opcionesTareas
	r      *rand.Rand
	ahora  time.Time
	inicio time.Time
	loc    *time.Location
	por    uuid.UUID

	filas []*domain.Tarea // la tabla; con sinUnico puede repetir id
	pagos []domain.PagoCompromiso
	svc   *app.Service
	tel   telT

	pushPerdido bool // perderPush lo enciende para el resto del guion
	entregas    []entregaPush
	insertFalla bool   // el próximo INSERT falla
	hook        func() // corre al entrar al próximo INSERT
	guardados   map[string]domain.EstadoTarea

	paso      int
	h         []Evento
	errAccion error
	ids       int
	guion     []AccionT
}

var errInsertSim = apperror.NewInternal("sim_insert_falla", "falla simulada del insert")

func nuevoMundoT(semilla uint64, op opcionesTareas) *mundoT {
	inicio := time.Date(2026, 10, 19, 15, 0, 0, 0, time.UTC) // 09:00 en CDMX
	m := &mundoT{
		op:        op,
		r:         rand.New(rand.NewPCG(semilla, 7007)),
		ahora:     inicio,
		inicio:    inicio,
		loc:       firebird.BusinessTZ(),
		por:       uuid.MustParse("0f1c1a2b-0000-4000-8000-00000000f1c1"),
		tel:       telT{tareas: map[string]*domain.Tarea{}},
		guardados: map[string]domain.EstadoTarea{},
	}
	m.svc = m.nuevoServicio()
	return m
}

// nuevoServicio arma un app.Service sobre la misma tabla: "borrar todo lo
// derivado y recalcular" (I9) es pedirle el estado a uno recién creado.
func (m *mundoT) nuevoServicio() *app.Service {
	repo := &repoT{m: m}
	return app.NewService(nil, relojT{m},
		app.WithBajada(nil, epochT{}, ventanaBajada, m.loc),
		app.WithAgenda(agendaT{m}),
		app.WithTareas(repo, repo, repo, avisadorT{m}, m.marca, nil),
		app.WithLogger(slog.New(slog.DiscardHandler)),
	)
}

func (m *mundoT) marca() (time.Time, time.Time) { return m.ahora, m.ahora.Add(-nBajada) }

func (m *mundoT) evento(tipo, tarea, detalle string) {
	m.h = append(m.h, Evento{Paso: m.paso, Tipo: tipo, VisitaID: tarea, Detalle: detalle})
}

func (m *mundoT) nuevoUUID() uuid.UUID {
	m.ids++
	return uuid.MustParse(fmt.Sprintf("%08x-0000-4000-8000-%012d", m.r.Uint32(), m.ids))
}

func (m *mundoT) hoy() domain.FechaCivil { return domain.FechaCivilDe(m.ahora, m.loc) }

func (m *mundoT) desde() domain.FechaCivil {
	return domain.FechaCivilDe(domain.DesdeBajadaPorOmision(m.hoy(), ventanaBajada, m.loc), m.loc)
}

// ventaT: las ventas 1000…1004 son de la zona del teléfono; la 1005 de otra.
func ventaT(k int) int { return 1000 + k%ventasT }

func zonaDeVenta(v int) int {
	if v == 1000+ventasT-1 {
		return zonaB
	}
	return zonaA
}

func copiaT(t *domain.Tarea) *domain.Tarea {
	return domain.RehydrateTarea(domain.RehydrateTareaParams{
		ID: t.ID(), VentaID: t.VentaID(), ClienteID: t.ClienteID(), ZonaClienteID: t.ZonaClienteID(),
		Fecha: t.Fecha(), Hora: t.Hora(), Nota: t.Nota(), ReemplazaA: t.ReemplazaA(),
		CreatedAt: t.CreatedAt(), CreatedBy: t.CreatedBy(), UpdatedAt: t.UpdatedAt(), UpdatedBy: t.UpdatedBy(),
		CanceladaAt: t.CanceladaAt(), CanceladaBy: t.CanceladaBy(),
	})
}

// ─── Repositorio falso de MSP_TAREAS_VISITA ────────────────────────────────

type repoT struct{ m *mundoT }

// opT es una sentencia de la transacción: se aplica a la vista de la
// transacción al ejecutarse y se vuelve a ejecutar sobre la tabla confirmada
// en el COMMIT (así una petición concurrente que confirmó antes se ve, como
// en READ COMMITTED). Devuelve si cambió algo.
type opT func(filas *[]*domain.Tarea) (bool, error)

type txT struct {
	vista []*domain.Tarea
	ops   []opT
}

type ctxTxT struct{}

func clonarTabla(filas []*domain.Tarea) []*domain.Tarea {
	out := make([]*domain.Tarea, len(filas))
	for i, f := range filas {
		out[i] = copiaT(f)
	}
	return out
}

func (r *repoT) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	if r.m.op.txNoAtomica {
		return fn(ctx) // cada sentencia va directo a la tabla y nada se revierte
	}
	if _, ya := ctx.Value(ctxTxT{}).(*txT); ya {
		return fn(ctx)
	}
	tx := &txT{vista: clonarTabla(r.m.filas)}
	if err := fn(context.WithValue(ctx, ctxTxT{}, tx)); err != nil {
		return err // rollback: la tabla no se tocó
	}
	tabla := clonarTabla(r.m.filas)
	for _, op := range tx.ops {
		if _, err := op(&tabla); err != nil {
			return err
		}
	}
	r.m.filas = tabla
	return nil
}

// ejecutar corre la sentencia en la transacción del contexto o, sin ella,
// directo sobre la tabla.
func (r *repoT) ejecutar(ctx context.Context, op opT) (bool, error) {
	if tx, ok := ctx.Value(ctxTxT{}).(*txT); ok {
		c, err := op(&tx.vista)
		if err == nil {
			tx.ops = append(tx.ops, op)
		}
		return c, err
	}
	return op(&r.m.filas)
}

func (r *repoT) leer(ctx context.Context) []*domain.Tarea {
	if tx, ok := ctx.Value(ctxTxT{}).(*txT); ok {
		return tx.vista
	}
	return r.m.filas
}

func buscarEn(filas []*domain.Tarea, id uuid.UUID) *domain.Tarea {
	for _, f := range filas {
		if f.ID() == id {
			return f
		}
	}
	return nil
}

func (r *repoT) Insertar(ctx context.Context, t *domain.Tarea) error {
	if h := r.m.hook; h != nil {
		r.m.hook = nil
		h() // la otra petición con el mismo id corre entera y confirma primero
	}
	if r.m.insertFalla {
		r.m.insertFalla = false
		return errInsertSim
	}
	ahora := r.m.ahora // el reloj del repositorio, leído dentro de la transacción
	fila := domain.RehydrateTarea(domain.RehydrateTareaParams{
		ID: t.ID(), VentaID: t.VentaID(), ClienteID: t.ClienteID(), ZonaClienteID: t.ZonaClienteID(),
		Fecha: t.Fecha(), Hora: t.Hora(), Nota: t.Nota(), ReemplazaA: t.ReemplazaA(),
		CreatedAt: ahora, CreatedBy: t.CreatedBy(), UpdatedAt: ahora, UpdatedBy: t.UpdatedBy(),
	})
	unico := !r.m.op.sinUnico
	if unico && buscarEn(r.m.filas, t.ID()) != nil {
		r.m.evento("insert", t.ID().String(), "choque_llave")
		return outbound.ErrTareaYaExiste // ya confirmada por otra transacción
	}
	_, err := r.ejecutar(ctx, func(filas *[]*domain.Tarea) (bool, error) {
		if unico && buscarEn(*filas, t.ID()) != nil {
			return false, outbound.ErrTareaYaExiste
		}
		*filas = append(*filas, copiaT(fila))
		return true, nil
	})
	return err
}

func (r *repoT) Buscar(ctx context.Context, id uuid.UUID) (*domain.Tarea, error) {
	if f := buscarEn(r.leer(ctx), id); f != nil {
		return copiaT(f), nil
	}
	return nil, domain.ErrTareaNoEncontrada
}

func (r *repoT) Cancelar(ctx context.Context, id, por uuid.UUID) (bool, error) {
	ahora := r.m.ahora
	return r.ejecutar(ctx, func(filas *[]*domain.Tarea) (bool, error) {
		cambio, existe := false, false
		for _, f := range *filas {
			if f.ID() == id {
				existe = true
				// WHERE ID = ? AND CANCELADA_AT IS NULL
				cambio = f.Cancelar(por, ahora) || cambio
			}
		}
		if !existe {
			return false, domain.ErrTareaNoEncontrada
		}
		return cambio, nil
	})
}

func (r *repoT) VentaParaTarea(_ context.Context, venta int) (int, int, error) {
	if venta < 1000 || venta >= 1000+ventasT {
		return 0, 0, domain.ErrTareaVentaNoEncontrada
	}
	return clienteDeVenta(venta), zonaDeVenta(venta), nil
}

func (r *repoT) ListarPorZona(_ context.Context, zona int, desde time.Time) ([]*domain.Tarea, error) {
	d := domain.FechaCivilDe(desde, r.m.loc)
	var out []*domain.Tarea
	for _, f := range r.m.filas {
		if f.ZonaClienteID() == zona && f.Fecha().Compare(d) >= 0 {
			out = append(out, copiaT(f))
		}
	}
	return out, nil
}

// visibleT es EL predicado de la bajada de tareas (whereBajadaTareas):
// zona, FECHA ≥ desde (civil) y UPDATED_AT ≤ upper.
func (r *repoT) visibleT(f *domain.Tarea, zona int, desde, upper time.Time) bool {
	return f.ZonaClienteID() == zona && f.Fecha().Compare(domain.FechaCivilDe(desde, r.m.loc)) >= 0 &&
		!f.UpdatedAt().After(upper)
}

func (r *repoT) SyncTareasPorZona(_ context.Context, zona int, desde time.Time, cursor *time.Time, afterID *string, limit int, upper time.Time) ([]*domain.Tarea, error) {
	var out []*domain.Tarea
	after := ""
	if afterID != nil {
		after = *afterID
	}
	for _, f := range r.m.filas {
		if !r.visibleT(f, zona, desde, upper) {
			continue
		}
		if cursor != nil {
			u, id := f.UpdatedAt(), f.ID().String()
			pasa := u.After(*cursor) || (u.Equal(*cursor) && id > after)
			if r.m.op.cursorSoloTiempo {
				pasa = u.After(*cursor)
			}
			if !pasa {
				continue
			}
		}
		out = append(out, copiaT(f))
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

func (r *repoT) DigestTareasZona(_ context.Context, zona int, desde, upper time.Time) (outbound.Digest, error) {
	var d outbound.Digest
	for _, f := range r.m.filas {
		if r.visibleT(f, zona, desde, upper) {
			d.Entradas = append(d.Entradas, outbound.EntradaInventario{IDCrudo: f.ID().String(), UpdatedAt: f.UpdatedAt()})
		}
	}
	sort.Slice(d.Entradas, func(i, j int) bool { return d.Entradas[i].IDCrudo < d.Entradas[j].IDCrudo })
	return d, nil
}

func (r *repoT) IDsTareasZona(_ context.Context, zona int, desde, upper time.Time, after string, limit int) ([]string, bool, error) {
	if r.m.op.idsSinMarca {
		upper = time.Date(9999, 1, 1, 0, 0, 0, 0, time.UTC)
	}
	var ids []string
	for _, f := range r.m.filas {
		if r.visibleT(f, zona, desde, upper) && f.ID().String() > after {
			ids = append(ids, f.ID().String())
		}
	}
	slices.Sort(ids)
	if len(ids) > limit {
		return ids[:limit], true, nil
	}
	return ids, false, nil
}

func (r *repoT) ByIDsTareasZona(_ context.Context, zona int, desde, upper time.Time, ids []string) ([]*domain.Tarea, error) {
	var out []*domain.Tarea
	for _, f := range r.m.filas {
		if r.visibleT(f, zona, desde, upper) && slices.Contains(ids, f.ID().String()) {
			out = append(out, copiaT(f))
		}
	}
	return out, nil
}

// ─── Puertos auxiliares ────────────────────────────────────────────────────

type relojT struct{ m *mundoT }

func (r relojT) Now() time.Time { return r.m.ahora }

type epochT struct{}

func (epochT) Efectivo(context.Context, string, int) (int, error) { return 1, nil }

type agendaT struct{ m *mundoT }

func (agendaT) VisitasDeAgenda(context.Context, int, time.Time) ([]outbound.VisitaBajada, error) {
	return nil, nil
}

func (agendaT) CuentasDeAgenda(context.Context, int, []int, []int) ([]domain.CuentaCompromiso, error) {
	return nil, nil
}

func (a agendaT) PagosDeVentas(_ context.Context, ventas []int, _ time.Time) ([]domain.PagoCompromiso, error) {
	var out []domain.PagoCompromiso
	for _, p := range a.m.pagos {
		if slices.Contains(ventas, p.VentaID) {
			out = append(out, p)
		}
	}
	return out, nil
}

// avisadorT es FCM: el push sale tras el COMMIT y llega (o no) al teléfono,
// suscrito al tema de la zona A, con una latencia de 0.5 a 10 s.
type avisadorT struct{ m *mundoT }

func (a avisadorT) AvisarSync(_ context.Context, zona int) error {
	m := a.m
	if zona != zonaA {
		m.evento("push", "", fmt.Sprintf("zona=%d otro_tema", zona))
		return nil
	}
	if m.op.pushPerdidos || m.pushPerdido {
		m.evento("push", "", "push_perdido")
		return nil
	}
	lat := time.Duration(500+m.r.IntN(9500)) * time.Millisecond
	m.entregas = append(m.entregas, entregaPush{en: m.ahora.Add(lat), zona: zona})
	m.evento("push", "", "push_en_camino latencia="+lat.String())
	return nil
}

// ─── Acciones ──────────────────────────────────────────────────────────────

func (m *mundoT) aplicar(a AccionT) {
	m.paso++
	m.guion = append(m.guion, a)
	ctx := context.Background()
	switch a.Nombre {
	case "asignar":
		m.asignar(ctx, a)
	case "cancelar":
		m.cancelar(ctx, a)
	case "reemplazar":
		m.reemplazar(ctx, a)
	case "pull":
		m.pull(ctx, "manual", max(a.Limite, 1))
	case "perder_push":
		m.pushPerdido = true
		m.evento("perder_push", "", "push_perdidos_desde_aqui")
	case "pagar":
		m.pagar(a)
	case "avanzar":
		m.avanzar(ctx, ms(a.D))
	}
}

func (m *mundoT) entradaT(id uuid.UUID, a AccionT, nota string) app.CrearTareaInput {
	f := domain.FechaCivilDe(m.ahora.Add(time.Duration(a.Dias)*24*time.Hour), m.loc).String()
	in := app.CrearTareaInput{ID: id, VentaID: ventaT(a.Cual), Fecha: f, Nota: &nota}
	if a.Hora {
		h := "10:30"
		in.Hora = &h
	}
	return in
}

func mismaRespuesta(a, b *domain.Tarea) bool {
	return a != nil && b != nil && a.ID() == b.ID() && a.MismoContenido(b) &&
		a.CreatedAt().Equal(b.CreatedAt()) && a.UpdatedAt().Equal(b.UpdatedAt()) &&
		a.ClienteID() == b.ClienteID() && a.ZonaClienteID() == b.ZonaClienteID()
}

func (m *mundoT) asignar(ctx context.Context, a AccionT) {
	id := m.nuevoUUID()
	in := m.entradaT(id, a, "toca el timbre azul")
	modo := []string{"una", "seguido", "concurrente", "distinto", "concurrente_distinto"}[a.Modo%5]
	var r2 *domain.Tarea
	var e2 error
	switch modo {
	case "concurrente":
		m.hook = func() { r2, e2 = m.svc.CrearTarea(ctx, in, m.por) }
	case "concurrente_distinto":
		// E-VIS-107: la otra petición, con el mismo id y OTRO contenido,
		// confirma primero; la nuestra choca con la llave y debe compararse.
		otra := m.entradaT(id, a, "otra nota de la otra petición")
		m.hook = func() { r2, e2 = m.svc.CrearTarea(ctx, otra, m.por) }
	}
	r1, e1 := m.svc.CrearTarea(ctx, in, m.por)
	m.hook = nil
	m.evento("asignar", id.String(), fmt.Sprintf("doble=%s venta=%d resultado=%s", modo, in.VentaID, codigoT(e1)))
	if modo == "concurrente_distinto" {
		m.evento("asignar", id.String(), "otra resultado="+codigoT(e2))
		switch {
		case e2 != nil || r2 == nil:
			m.errAccion = &InvarianteError{"I2", m.paso, id.String(), "la petición que confirmó primero falló: " + codigoT(e2)}
		case !errors.Is(e1, domain.ErrTareaContenidoDistinto):
			m.errAccion = &InvarianteError{"I2", m.paso, id.String(), "carrera con otro contenido debía dar 422; dio " + codigoT(e1)}
		}
		return
	}
	if e1 != nil {
		m.errAccion = &InvarianteError{"I2", m.paso, id.String(), "la primera petición falló: " + e1.Error()}
		return
	}
	switch modo {
	case "seguido":
		r2, e2 = m.svc.CrearTarea(ctx, in, m.por)
	case "distinto":
		otra := "otra nota"
		in.Nota = &otra
		_, e2 = m.svc.CrearTarea(ctx, in, m.por)
		m.evento("asignar", id.String(), "segunda resultado="+codigoT(e2))
		if !errors.Is(e2, domain.ErrTareaContenidoDistinto) {
			m.errAccion = &InvarianteError{"I2", m.paso, id.String(), "mismo id con otro contenido debía dar 422; dio " + codigoT(e2)}
		}
		return
	case "una":
		return
	}
	m.evento("asignar", id.String(), "segunda resultado="+codigoT(e2))
	if e2 != nil || !mismaRespuesta(r1, r2) {
		m.errAccion = &InvarianteError{"I2", m.paso, id.String(), "el doble envío no respondió lo mismo las dos veces: " + codigoT(e2)}
	}
}

func codigoT(err error) string {
	if err == nil {
		return "ok"
	}
	if ae, ok := apperror.As(err); ok {
		return ae.Code
	}
	return "error:" + err.Error()
}

// elegida: una tarea confirmada de la tabla (por índice), o nil.
func (m *mundoT) elegida(cual int) *domain.Tarea {
	if len(m.filas) == 0 {
		return nil
	}
	return copiaT(m.filas[cual%len(m.filas)])
}

func (m *mundoT) cancelar(ctx context.Context, a AccionT) {
	t := m.elegida(a.Cual)
	if t == nil {
		return
	}
	r1, e1 := m.svc.CancelarTarea(ctx, t.ID(), m.por)
	m.evento("cancelar", t.ID().String(), "resultado="+codigoT(e1))
	if a.Modo%2 == 1 && e1 == nil {
		r2, e2 := m.svc.CancelarTarea(ctx, t.ID(), m.por)
		m.evento("cancelar", t.ID().String(), "segunda resultado="+codigoT(e2))
		if e2 != nil || !mismaRespuesta(r1, r2) || !equalT(r1.CanceladaAt(), r2.CanceladaAt()) {
			m.errAccion = &InvarianteError{"I2", m.paso, t.ID().String(), "cancelar dos veces no respondió lo mismo"}
		}
	}
}

func equalT(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return a.Equal(*b)
}

// reemplazar es "editar = cancelar + asignar otra" (spec §6.2): la vieja se
// cancela en la MISMA transacción que el INSERT de la nueva.
func (m *mundoT) reemplazar(ctx context.Context, a AccionT) {
	vieja := m.elegida(a.Cual)
	if vieja == nil {
		return
	}
	nueva := m.nuevoUUID()
	in := m.entradaT(nueva, AccionT{Cual: vieja.VentaID() - 1000, Dias: a.Dias, Hora: a.Hora}, "reprogramada")
	vid := vieja.ID()
	in.ReemplazaA = &vid
	m.insertFalla = a.Falla
	_, err := m.svc.CrearTarea(ctx, in, m.por)
	m.insertFalla = false
	m.evento("reemplazo", nueva.String(), fmt.Sprintf("falla=%d vieja=%s resultado=%s", b2i(a.Falla), vid, codigoT(err)))
	despues := buscarEn(m.filas, vid)
	nuevaFila := buscarEn(m.filas, nueva)
	if a.Falla {
		if err == nil || nuevaFila != nil || !equalT(despues.CanceladaAt(), vieja.CanceladaAt()) ||
			!despues.UpdatedAt().Equal(vieja.UpdatedAt()) {
			m.errAccion = &InvarianteError{
				"I-reemplazo", m.paso, vid.String(),
				"el INSERT de la nueva falló y la vieja quedó cambiada o la nueva existe",
			}
		}
		return
	}
	if err != nil || nuevaFila == nil || despues.CanceladaAt() == nil {
		m.errAccion = &InvarianteError{"I-reemplazo", m.paso, vid.String(), "el reemplazo no canceló la vieja e insertó la nueva: " + codigoT(err)}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (m *mundoT) pagar(a AccionT) {
	venta := ventaT(a.Cual)
	cobrador := 11500 + a.Cual%3
	p := domain.PagoCompromiso{
		ID: fmt.Sprintf("88%04d", len(m.pagos)+1), VentaID: venta, Fecha: m.hoy(), CobradorID: &cobrador,
	}
	detalle := "sin_hora"
	if a.Hora {
		i := m.ahora
		p.Instante = &i
		detalle = "con_hora"
	}
	m.pagos = append(m.pagos, p)
	m.evento("pagar", p.ID, fmt.Sprintf("venta=%d %s", venta, detalle))
}

// avanzar mueve el tiempo y, en orden, corre lo que vence: los push que
// llegan (el teléfono baja al recibirlos) y el periódico cada 15 min.
func (m *mundoT) avanzar(ctx context.Context, d time.Duration) {
	fin := m.ahora.Add(d)
	for {
		sig, push := m.siguienteVencimiento(fin)
		if sig.IsZero() {
			break
		}
		m.ahora = sig
		if push {
			m.entregas = m.entregas[1:]
			m.pull(ctx, "push", 2)
			continue
		}
		m.pull(ctx, "periodico", 2)
	}
	m.ahora = fin
}

// siguienteVencimiento: el primer push o periódico en (ahora, fin]; a igual
// instante, el push primero.
func (m *mundoT) siguienteVencimiento(fin time.Time) (time.Time, bool) {
	sort.SliceStable(m.entregas, func(i, j int) bool { return m.entregas[i].en.Before(m.entregas[j].en) })
	var periodico time.Time
	if !m.op.sinPeriodico {
		k := int64(m.ahora.Sub(m.inicio)/periodoTareas) + 1
		periodico = m.inicio.Add(time.Duration(k) * periodoTareas)
		if periodico.After(fin) {
			periodico = time.Time{}
		}
	}
	if len(m.entregas) > 0 && !m.entregas[0].en.After(fin) {
		if e := m.entregas[0].en; periodico.IsZero() || !e.After(periodico) {
			if e.Before(m.ahora) {
				e = m.ahora
			}
			return e, true
		}
	}
	return periodico, false
}

// pull es el teléfono bajando la zona hasta has_more = false por el
// app.Service real, con el cursor par que guarda tras cada página.
func (m *mundoT) pull(ctx context.Context, por string, limite int) {
	nuevas := 0
	for range 1000 {
		p, err := m.svc.SyncTareasZona(ctx, zonaA, nil, outbound.CursorBajada{UpdatedAt: m.tel.cursor, AfterID: m.tel.afterID}, limite)
		if err != nil {
			m.errAccion = &InvarianteError{"I4", m.paso, "", "el sync de tareas falló: " + err.Error()}
			return
		}
		for _, t := range p.Items {
			previa, ya := m.tel.tareas[t.ID().String()]
			if !ya || !previa.UpdatedAt().Equal(t.UpdatedAt()) {
				nuevas++
				m.evento("llegada", t.ID().String(), "llegada="+por)
			}
			m.tel.tareas[t.ID().String()] = copiaT(t)
		}
		if p.Cursor.AfterID != nil {
			m.tel.cursor, m.tel.afterID = copiarT(p.Cursor.UpdatedAt), copiarS(p.Cursor.AfterID)
		}
		if p.HasMore {
			m.evento("pull", "", "has_more=1")
		}
		if !p.HasMore {
			break
		}
	}
	m.evento("pull", "", fmt.Sprintf("por=%s nuevas=%d", por, nuevas))
}

// ─── Verificador ───────────────────────────────────────────────────────────

func (m *mundoT) verificar() error {
	if m.errAccion != nil {
		return m.errAccion
	}
	for _, f := range []func() error{m.verificarI2, m.verificarI4, m.verificarLlegada, m.verificarI9} {
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

func (m *mundoT) verificarI2() error {
	vistos := map[uuid.UUID]bool{}
	for _, f := range m.filas {
		if vistos[f.ID()] {
			return &InvarianteError{"I2", m.paso, f.ID().String(), "la tarea está más de una vez en MSP_TAREAS_VISITA"}
		}
		vistos[f.ID()] = true
	}
	return nil
}

type versionT struct {
	id string
	u  time.Time
}

// verificarI4 drena los cuatro canales de la zona del teléfono en el mismo
// instante (misma marca) y exige el mismo conjunto (id, updated_at).
func (m *mundoT) verificarI4() error {
	ctx := context.Background()
	var sync []versionT
	var cur outbound.CursorBajada
	for {
		p, err := m.svc.SyncTareasZona(ctx, zonaA, nil, cur, 2)
		if err != nil {
			return &InvarianteError{"I4", m.paso, "", "sync: " + err.Error()}
		}
		for _, t := range p.Items {
			sync = append(sync, versionT{t.ID().String(), t.UpdatedAt()})
		}
		if p.Cursor.AfterID != nil {
			cur = p.Cursor
		}
		if !p.HasMore {
			break
		}
	}
	var ids []string
	after := ""
	for {
		pagina, mas, err := m.svc.IDsTareasZona(ctx, zonaA, nil, after, 2)
		if err != nil {
			return &InvarianteError{"I4", m.paso, "", "ids: " + err.Error()}
		}
		ids = append(ids, pagina...)
		if !mas || len(pagina) == 0 {
			break
		}
		after = pagina[len(pagina)-1]
	}
	var porIDs []versionT
	if len(ids) > 0 {
		ts, err := m.svc.ByIDsTareasZona(ctx, zonaA, nil, ids)
		if err != nil {
			return &InvarianteError{"I4", m.paso, "", "by-ids: " + err.Error()}
		}
		for _, t := range ts {
			porIDs = append(porIDs, versionT{t.ID().String(), t.UpdatedAt()})
		}
	}
	dig, err := m.svc.DigestTareasZona(ctx, zonaA, nil)
	if err != nil {
		return &InvarianteError{"I4", m.paso, "", "digest: " + err.Error()}
	}
	orden := func(v []versionT) []versionT {
		slices.SortFunc(v, func(a, b versionT) int {
			if a.id != b.id {
				if a.id < b.id {
					return -1
				}
				return 1
			}
			return a.u.Compare(b.u)
		})
		return v
	}
	sync, porIDs = orden(sync), orden(porIDs)
	idsSync := make([]string, len(sync))
	entradas := make([]outbound.EntradaInventario, len(sync))
	for i, v := range sync {
		idsSync[i] = v.id
		entradas[i] = outbound.EntradaInventario{IDCrudo: v.id, UpdatedAt: v.u}
	}
	switch {
	case !slices.Equal(idsSync, ids):
		return &InvarianteError{"I4", m.paso, "", fmt.Sprintf("sync (%d) e ids (%d) no dan el mismo conjunto", len(sync), len(ids))}
	case !slices.EqualFunc(sync, porIDs, func(a, b versionT) bool { return a.id == b.id && a.u.Equal(b.u) }):
		return &InvarianteError{"I4", m.paso, "", "sync y by-ids no dan las mismas versiones"}
	case dig.Count != len(sync) || dig.Hash != app.HashInventario(entradas):
		return &InvarianteError{"I4", m.paso, "", fmt.Sprintf("el digest (%d) no es el del sync (%d)", dig.Count, len(sync))}
	}
	for id, t := range m.tel.tareas {
		if t.ZonaClienteID() != zonaA {
			return &InvarianteError{"I4", m.paso, id, "el teléfono bajó una tarea de otra zona"}
		}
	}
	return nil
}

// verificarLlegada: toda versión confirmada de una tarea de la zona, dentro
// de la ventana, escrita en u, está en el teléfono si ahora ≥ u + N + 15 min.
func (m *mundoT) verificarLlegada() error {
	desde := m.desde()
	for _, f := range m.filas {
		if f.ZonaClienteID() != zonaA || f.Fecha().Compare(desde) < 0 {
			continue
		}
		if m.ahora.Before(f.UpdatedAt().Add(nBajada + periodoTareas)) {
			continue
		}
		t, ok := m.tel.tareas[f.ID().String()]
		if !ok || t.UpdatedAt().Before(f.UpdatedAt()) {
			return &InvarianteError{"I-llegada", m.paso, f.ID().String(), fmt.Sprintf(
				"escrita en %s y a las %s el teléfono no la tiene",
				f.UpdatedAt().Format(time.RFC3339), m.ahora.Format(time.RFC3339))}
		}
	}
	return nil
}

// verificarI9: el estado mostrado = recalcular desde cero en un servicio
// nuevo; y el teléfono, sobre lo que bajó, deriva lo mismo.
func (m *mundoT) verificarI9() error {
	ctx := context.Background()
	mostrado, err := m.svc.ListarTareas(ctx, app.FiltroTareas{ZonaID: zonaA})
	if err != nil {
		return &InvarianteError{"I9", m.paso, "", "listar: " + err.Error()}
	}
	recalculado, err := m.nuevoServicio().ListarTareas(ctx, app.FiltroTareas{ZonaID: zonaA})
	if err != nil {
		return &InvarianteError{"I9", m.paso, "", "recalcular: " + err.Error()}
	}
	if len(mostrado) != len(recalculado) {
		return &InvarianteError{"I9", m.paso, "", "recalcular da otra cantidad de tareas"}
	}
	hoy := m.hoy()
	for i, x := range mostrado {
		id := x.Tarea.ID().String()
		estado := x.Estado
		if m.op.estadoGuardado { // el defecto: guardar el estado la primera vez
			if g, ok := m.guardados[id]; ok {
				estado = g
			} else {
				m.guardados[id] = estado
			}
		}
		y := recalculado[i]
		if y.Tarea.ID().String() != id || estado != y.Estado || claveAtendida(x.Atendida) != claveAtendida(y.Atendida) {
			return &InvarianteError{"I9", m.paso, id, fmt.Sprintf("se muestra %s y recalcular desde cero da %s", estado, y.Estado)}
		}
		m.evento("estado", id, "estado="+string(y.Estado))
		if tel, ok := m.tel.tareas[id]; ok && tel.UpdatedAt().Equal(y.Tarea.UpdatedAt()) {
			e := domain.DerivarEstadoTarea(domain.TareaCompromiso{
				ID: id, VentaID: tel.VentaID(), Fecha: tel.Fecha(), Hora: tel.Hora(),
				CreatedAt: tel.CreatedAt(), CanceladaAt: tel.CanceladaAt(),
			}, nil, m.pagos, domain.CuentaCompromiso{VentaID: tel.VentaID(), ClienteID: tel.ClienteID()}, hoy, m.loc)
			if e.Estado != y.Estado {
				return &InvarianteError{"I9", m.paso, id, fmt.Sprintf("el teléfono deriva %s y el servidor %s", e.Estado, y.Estado)}
			}
		}
	}
	return nil
}

func claveAtendida(a *app.AtencionTarea) string {
	if a == nil {
		return "-"
	}
	return string(a.Tipo) + "/" + a.ID
}

// drenar: avanza un periodo más N sin acciones (todo lo pendiente vence) y
// verifica.
func (m *mundoT) drenar() error {
	m.aplicar(AccionT{Nombre: "avanzar", D: int64((periodoTareas + nBajada) / time.Millisecond)})
	return m.verificar()
}
