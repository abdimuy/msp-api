//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// # Tareas de oficina (plan P3 Tarea 5, spec §6.2–§6.5, E-VIS-100)
//
// The office assigns "visitar esta venta" from the desktop; the tarea reaches
// the whole zona through the cursor download (sync, digest, ids, by-ids) and
// closes by itself: its state is DERIVED (domain.DerivarEstadoTarea) and never
// stored.
//
// Three rules hold here and each has its test:
//   - Idempotent by id: the desktop generates the UUID when the form opens, so
//     a double click or a retry carries the same id. Same id and same content
//     → the stored tarea, unchanged; same id and other content → 422.
//   - "Editar" is cancel + assign another with reemplaza_a. The old one is
//     cancelled IN THE SAME TRANSACTION as the insert of the new one: if the
//     insert fails, the old one is not left cancelled.
//   - The FCM alarm clock (AvisadorDeZona) goes AFTER the COMMIT, never inside,
//     and only when something changed. Its failure never changes the answer:
//     the phones get the tarea through the 15-minute periodic sync.

// RecursoEpochTareas is MSP_CFG_SYNC_EPOCH.RECURSO of the tareas download
// (row seeded by migration 000067). This work never reads or bumps 'pagos'
// or 'ventas'.
const RecursoEpochTareas = "tareas"

// ErrTareasNoConfiguradas means the service was built without WithTareas (or
// without WithBajada, which gives V and the business zone). It is an error and
// never an empty answer, which a phone would read as "the zona has no tareas".
var ErrTareasNoConfiguradas = apperror.NewInternal(
	"visitas_tareas_no_configuradas", "las tareas de visitas no están configuradas",
)

var (
	errTareasZonaInvalida = apperror.NewValidation(
		"tareas_zona_invalida", "zona_id debe ser un número positivo",
	)
	errTareasEstadoInvalido = apperror.NewValidation(
		"tareas_estado_invalido", "el estado de la tarea no es válido",
	)
	errTareasDesdeInvalido = apperror.NewValidation(
		"tareas_desde_invalido", "desde debe ser una fecha aaaa-mm-dd",
	)
)

// MarcaTareas returns the safe mark of one read of the tareas download: ahora
// (the repository's clock, the one that stamps UPDATED_AT) and upper = ahora −
// N. The caller reads it BEFORE calling the repository (E-VIS-061); the
// composition root wires visitasfb.Repo.LeerMarcaSegura.
type MarcaTareas func() (ahora, upper time.Time)

// configTareas is what WithTareas wires. All of it or nothing.
type configTareas struct {
	repo       outbound.TareasRepo
	bajada     outbound.TareasBajadaRepo
	tx         TxRunner
	avisador   outbound.AvisadorDeZona
	marca      MarcaTareas
	cobradores outbound.CobradoresRepo
}

// WithTareas wires the office tareas: their repository, their download's
// repository (the four channels), the transaction
// runner of the replacement (cancel + insert in one transaction), the FCM
// alarm clock (outbound.AvisadorNulo when FCM is off), the safe mark of the
// download and the cobradores catalog that names who attended (nil = no
// names). Tareas also need WithBajada (V, business zone, epoch reader) and,
// for the derived state of GET /visitas/tareas, WithAgenda.
func WithTareas(
	repo outbound.TareasRepo,
	bajada outbound.TareasBajadaRepo,
	tx TxRunner,
	avisador outbound.AvisadorDeZona,
	marca MarcaTareas,
	cobradores outbound.CobradoresRepo,
) Option {
	return func(s *Service) {
		if avisador == nil {
			avisador = outbound.AvisadorNulo{}
		}
		s.tareas = &configTareas{repo: repo, bajada: bajada, tx: tx, avisador: avisador, marca: marca, cobradores: cobradores}
	}
}

func (s *Service) tareasListas() error {
	if s.tareas == nil || s.tareas.repo == nil || s.tareas.bajada == nil || s.tareas.tx == nil || s.tareas.marca == nil || s.bajada == nil {
		return ErrTareasNoConfiguradas
	}
	return nil
}

// CrearTareaInput is the body of POST /visitas/tareas.
type CrearTareaInput struct {
	ID         uuid.UUID
	VentaID    int
	Fecha      string
	Hora       *string
	Nota       *string
	ReemplazaA *uuid.UUID
}

// CrearTarea assigns a tarea (spec §6.2). Same id and same content → the
// stored tarea, no write, no alarm (E-VIS-100). With reemplaza_a, the old
// tarea is cancelled in the same transaction as the insert. The zona is the
// venta's AT ASSIGNMENT (DA-9). The alarm goes after the COMMIT.
func (s *Service) CrearTarea(ctx context.Context, in CrearTareaInput, por uuid.UUID) (*domain.Tarea, error) {
	if err := s.tareasListas(); err != nil {
		return nil, err
	}
	if in.ID == uuid.Nil {
		return nil, domain.ErrTareaIDRequerido
	}
	ahora := s.clock.Now().UTC()
	nueva, err := s.construirTarea(ctx, in, por, ahora)
	if err != nil {
		return nil, err
	}
	if previa, ok, err := s.tareaGuardada(ctx, in.ID); err != nil {
		return nil, err
	} else if ok {
		return s.repeticion(ctx, previa, nueva)
	}
	if err := s.escribirTarea(ctx, nueva, por); err != nil {
		if !errors.Is(err, outbound.ErrTareaYaExiste) {
			return nil, err
		}
		// Two requests with the same id crossed: the other one committed
		// first. Ours rolled back (its cancellation too); answer as a retry,
		// under the same rule: same content → the stored tarea, other content
		// → 422 (E-VIS-107).
		previa, ok, errB := s.tareaGuardada(ctx, in.ID)
		if errB != nil {
			return nil, errB
		}
		if !ok {
			// The key collided but the row cannot be read to compare. The
			// internal sentinel never leaves the service (it became a 500
			// with its text in the body): 409, the client retries (E-VIS-107).
			return nil, domain.ErrTareaYaExisteSinComparar.WithField("id", nueva.ID().String())
		}
		return s.repeticion(ctx, previa, nueva)
	}
	guardada, ok, err := s.tareaGuardada(ctx, in.ID)
	if err != nil || !ok {
		// Committed but not readable back: answer with what was written.
		guardada = nueva
	}
	s.logger().InfoContext(ctx, "tareas.creada",
		slog.String("tarea_id", nueva.ID().String()),
		slog.Int("zona", nueva.ZonaClienteID()),
		slog.Bool("reemplaza", nueva.ReemplazaA() != nil),
	)
	s.avisarZona(ctx, nueva.ZonaClienteID())
	return guardada, nil
}

// escribirTarea is THE transaction of an assignment: with reemplaza_a, the
// old tarea is cancelled and the new one inserted in the same transaction, so
// a failed insert leaves the old one uncancelled (E-VIS-100).
func (s *Service) escribirTarea(ctx context.Context, nueva *domain.Tarea, por uuid.UUID) error {
	return s.tareas.tx.RunInTx(ctx, func(ctx context.Context) error {
		if r := nueva.ReemplazaA(); r != nil {
			if _, ok, err := s.tareaGuardada(ctx, *r); err != nil {
				return err
			} else if !ok {
				return domain.ErrTareaReemplazaInexistente.WithField("reemplaza_a", r.String())
			}
			if _, err := s.tareas.repo.Cancelar(ctx, *r, por); err != nil {
				return err
			}
		}
		return s.tareas.repo.Insertar(ctx, nueva)
	})
}

func (s *Service) construirTarea(ctx context.Context, in CrearTareaInput, por uuid.UUID, ahora time.Time) (*domain.Tarea, error) {
	if in.VentaID <= 0 {
		return nil, domain.ErrTareaVentaInvalida.WithField("venta_id", in.VentaID)
	}
	clienteID, zonaID, err := s.tareas.repo.VentaParaTarea(ctx, in.VentaID)
	if err != nil {
		return nil, err
	}
	return domain.NuevaTarea(domain.NuevaTareaParams{
		ID:            in.ID,
		VentaID:       in.VentaID,
		ClienteID:     clienteID,
		ZonaClienteID: zonaID,
		Fecha:         in.Fecha,
		Hora:          in.Hora,
		Nota:          in.Nota,
		ReemplazaA:    in.ReemplazaA,
		Por:           por,
		Hoy:           domain.FechaCivilDe(ahora, s.bajada.loc),
		Ahora:         ahora,
	})
}

// repeticion answers a request whose id is already stored: the stored tarea
// when the content is the same, 422 otherwise. Nothing changed, so no alarm.
func (s *Service) repeticion(ctx context.Context, previa, nueva *domain.Tarea) (*domain.Tarea, error) {
	if !previa.MismoContenido(nueva) {
		return nil, domain.ErrTareaContenidoDistinto.WithField("id", nueva.ID().String())
	}
	s.logger().InfoContext(ctx, "tareas.repetida", slog.String("tarea_id", previa.ID().String()))
	return previa, nil
}

// tareaGuardada reads a tarea; (nil, false, nil) when it does not exist.
func (s *Service) tareaGuardada(ctx context.Context, id uuid.UUID) (*domain.Tarea, bool, error) {
	t, err := s.tareas.repo.Buscar(ctx, id)
	if errors.Is(err, domain.ErrTareaNoEncontrada) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return t, t != nil, nil
}

// CancelarTarea cancels a tarea (POST /visitas/tareas/{id}/cancelar).
// Idempotent: a second call answers the same tarea and sends no alarm.
func (s *Service) CancelarTarea(ctx context.Context, id, por uuid.UUID) (*domain.Tarea, error) {
	if err := s.tareasListas(); err != nil {
		return nil, err
	}
	t, ok, err := s.tareaGuardada(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, domain.ErrTareaNoEncontrada.WithField("id", id.String())
	}
	var cambio bool
	err = s.tareas.tx.RunInTx(ctx, func(ctx context.Context) error {
		c, err := s.tareas.repo.Cancelar(ctx, id, por)
		cambio = c
		return err
	})
	if err != nil {
		return nil, err
	}
	if !cambio {
		return t, nil
	}
	if leida, ok, err := s.tareaGuardada(ctx, id); err == nil && ok {
		t = leida
	}
	s.logger().InfoContext(ctx, "tareas.cancelada",
		slog.String("tarea_id", id.String()),
		slog.Int("zona", t.ZonaClienteID()),
	)
	s.avisarZona(ctx, t.ZonaClienteID())
	return t, nil
}

// avisarZona wakes the zona's phones. Called only after a COMMIT that changed
// something. Its error is logged by the avisador and never returned: the
// periodic sync brings the tarea anyway (Review Focus 5).
func (s *Service) avisarZona(ctx context.Context, zonaID int) {
	_ = s.tareas.avisador.AvisarSync(ctx, zonaID) //nolint:errcheck // el avisador ya registró el fallo
}

// ─── GET /visitas/tareas ─────────────────────────────────────────────────────

// FiltroTareas are the parameters of GET /visitas/tareas.
type FiltroTareas struct {
	ZonaID int
	// Estado filters AFTER deriving; "" = all.
	Estado string
	// Desde is the first civil day (YYYY-MM-DD) of the tareas listed; "" =
	// the download's default, hoy − V.
	Desde string
}

// AtencionTarea is who attended a tarea, ready for the desktop.
type AtencionTarea struct {
	Tipo           domain.TipoAtencion
	ID             string
	CobradorID     *int
	CobradorNombre *string
	Instante       *time.Time
	Fecha          domain.FechaCivil
}

// TareaConEstado is one item of GET /visitas/tareas.
type TareaConEstado struct {
	Tarea    *domain.Tarea
	Estado   domain.EstadoTarea
	Atendida *AtencionTarea
}

// ListarTareas derives the state of the zona's tareas with
// domain.DerivarEstadoTarea over the SAME inputs as the server agenda — the
// visitas of the zona's download (desde hoy − V) and the payments to the
// tareas' ventas — read by the agenda's repository. Nothing is stored.
func (s *Service) ListarTareas(ctx context.Context, f FiltroTareas) ([]TareaConEstado, error) {
	if err := s.tareasListas(); err != nil {
		return nil, err
	}
	if s.agenda == nil {
		return nil, ErrAgendaNoConfigurada
	}
	loc := s.bajada.loc
	hoy := domain.FechaCivilDe(s.clock.Now(), loc)
	desdeVisitas := domain.DesdeBajadaPorOmision(hoy, s.bajada.ventanaDias, loc)
	desde, err := validarFiltroTareas(f, desdeVisitas, loc)
	if err != nil {
		return nil, err
	}
	tareas, err := s.tareas.repo.ListarPorZona(ctx, f.ZonaID, desde)
	if err != nil {
		return nil, err
	}
	out := []TareaConEstado{}
	if len(tareas) == 0 {
		return out, nil
	}
	filas, err := s.agenda.VisitasDeAgenda(ctx, f.ZonaID, desdeVisitas)
	if err != nil {
		return nil, err
	}
	vcs, _, _ := visitasDeCompromiso(filas)
	pagos, err := s.agenda.PagosDeVentas(ctx, ventasDeTareas(tareas), desdeVisitas)
	if err != nil {
		return nil, err
	}
	quien := quienAtendio(filas, pagos)
	nombres := s.nombresDeCobradores(ctx, quien)
	for _, t := range tareas {
		e := domain.DerivarEstadoTarea(tareaCompromiso(t), vcs, pagos,
			domain.CuentaCompromiso{VentaID: t.VentaID(), ClienteID: t.ClienteID()}, hoy, loc)
		if f.Estado != "" && string(e.Estado) != f.Estado {
			continue
		}
		item := TareaConEstado{Tarea: t, Estado: e.Estado}
		if a := e.Atendida; a != nil {
			item.Atendida = atencionDe(a, quien, nombres)
		}
		out = append(out, item)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].Tarea, out[j].Tarea
		if c := a.Fecha().Compare(b.Fecha()); c != 0 {
			return c < 0
		}
		return a.ID().String() < b.ID().String()
	})
	return out, nil
}

// validarFiltroTareas checks the filter and resolves desde: the civil day
// asked, or the download's default.
func validarFiltroTareas(f FiltroTareas, porOmision time.Time, loc *time.Location) (time.Time, error) {
	if f.ZonaID <= 0 {
		return time.Time{}, errTareasZonaInvalida.WithField("zona_id", f.ZonaID)
	}
	if f.Estado != "" && !estadoTareaValido(f.Estado) {
		return time.Time{}, errTareasEstadoInvalido.WithField("estado", f.Estado)
	}
	raw := strings.TrimSpace(f.Desde)
	if raw == "" {
		return porOmision, nil
	}
	d, err := domain.ParseFechaCivil(raw)
	if err != nil {
		return time.Time{}, errTareasDesdeInvalido.WithField("desde", f.Desde)
	}
	return d.InicioEn(loc), nil
}

func estadoTareaValido(e string) bool {
	for _, v := range domain.EstadosTarea() {
		if string(v) == e {
			return true
		}
	}
	return false
}

func ventasDeTareas(ts []*domain.Tarea) []int {
	m := map[int]struct{}{}
	for _, t := range ts {
		m[t.VentaID()] = struct{}{}
	}
	return llaves(m)
}

func tareaCompromiso(t *domain.Tarea) domain.TareaCompromiso {
	return domain.TareaCompromiso{
		ID:          t.ID().String(),
		VentaID:     t.VentaID(),
		Fecha:       t.Fecha(),
		Hora:        t.Hora(),
		CreatedAt:   t.CreatedAt(),
		CanceladaAt: t.CanceladaAt(),
	}
}

// claveAtencion identifies a visita or a payment among the derivation's
// inputs: the derivation answers (tipo, id) and the cobrador is looked up
// here, from the same rows.
type claveAtencion struct {
	tipo domain.TipoAtencion
	id   string
}

// cobradorDe is who made the visita or the payment, as its row says.
type cobradorDe struct {
	id     *int
	nombre string // the text the row carries (MSP_VISITAS.COBRADOR); "" = none
}

func quienAtendio(filas []outbound.VisitaBajada, pagos []domain.PagoCompromiso) map[claveAtencion]cobradorDe {
	m := make(map[claveAtencion]cobradorDe, len(filas)+len(pagos))
	for _, f := range filas {
		id := f.Visita.CobradorID()
		m[claveAtencion{domain.AtencionVisita, f.IDCrudo}] = cobradorDe{id: &id, nombre: strings.TrimSpace(f.Visita.Cobrador())}
	}
	for _, p := range pagos {
		if p.ID == "" {
			continue
		}
		m[claveAtencion{domain.AtencionPago, p.ID}] = cobradorDe{id: copiaEntero(p.CobradorID)}
	}
	return m
}

// nombresDeCobradores reads the catalog names (COBRADORES.NOMBRE) of every
// cobrador that may appear. A failure is logged and leaves the names out: a
// missing name never fails the list.
func (s *Service) nombresDeCobradores(ctx context.Context, quien map[claveAtencion]cobradorDe) map[int]string {
	if s.tareas.cobradores == nil {
		return nil
	}
	ids := map[int]struct{}{}
	for _, c := range quien {
		if c.id != nil && *c.id > 0 {
			ids[*c.id] = struct{}{}
		}
	}
	if len(ids) == 0 {
		return nil
	}
	nombres, err := s.tareas.cobradores.NombresDeCobradores(ctx, llaves(ids))
	if err != nil {
		s.logger().WarnContext(ctx, "tareas.cobradores.lectura_fallida", slog.String("error", err.Error()))
		return nil
	}
	return nombres
}

// atencionDe completes the derivation's answer with the cobrador. cobrador_id
// is AtendidaPor.Por (the derivation's, from the input rows); the name is
// the catalog's for that id, else the text the visita row carries, else nil.
func atencionDe(a *domain.AtendidaPor, quien map[claveAtencion]cobradorDe, nombres map[int]string) *AtencionTarea {
	out := &AtencionTarea{Tipo: a.Tipo, ID: a.ID, Instante: copiaInstante(a.Instante), Fecha: a.Fecha, CobradorID: copiaEntero(a.Por)}
	c := quien[claveAtencion{a.Tipo, a.ID}]
	if out.CobradorID == nil {
		out.CobradorID = copiaEntero(c.id)
	}
	if out.CobradorID != nil {
		if n := strings.TrimSpace(nombres[*out.CobradorID]); n != "" {
			out.CobradorNombre = &n
			return out
		}
	}
	if c.nombre != "" {
		n := c.nombre
		out.CobradorNombre = &n
	}
	return out
}

func copiaEntero(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func copiaInstante(p *time.Time) *time.Time {
	if p == nil {
		return nil
	}
	v := p.UTC()
	return &v
}

// ─── Bajada de tareas por zona (spec §6.2, §5.4) ─────────────────────────────

// PaginaTareasZona is one page of GET /visitas/sync/tareas/zona/{zona_id}.
// Every tarea travels whole, nota included, up to 500 characters (owner's
// decision 2026-10-20, E-VIS-100); cancelled ones too, so the phone learns of
// the cancellation (no tombstones: cancelling moves UPDATED_AT).
type PaginaTareasZona struct {
	Items     []*domain.Tarea
	Cursor    outbound.CursorBajada
	HasMore   bool
	SyncEpoch int
	ServerNow time.Time
}

// SyncTareasZona serves the tareas download with the same rules as the
// visitas one: obligatory desde (server default hoy − V, the same V), cursor
// PAIR (UPDATED_AT, ID), safe mark read BEFORE the repository, an empty page
// keeps the received cursor with after_id nil, epoch 'tareas'.
func (s *Service) SyncTareasZona(ctx context.Context, zonaID int, desde *time.Time, cursor outbound.CursorBajada, limit int) (PaginaTareasZona, error) {
	if err := s.tareasListas(); err != nil {
		return PaginaTareasZona{}, err
	}
	if cursor.UpdatedAt == nil && cursor.AfterID != nil {
		return PaginaTareasZona{}, errSyncAfterIDSinCursor
	}
	if cursor.AfterID != nil && !esUUIDTexto(*cursor.AfterID) {
		return PaginaTareasZona{}, errSyncAfterIDInvalido
	}
	lim, err := limiteEn(limit, LimiteSyncPorOmision, LimiteSyncMax)
	if err != nil {
		return PaginaTareasZona{}, err
	}
	ahora, upper := s.tareas.marca() // E-VIS-061: ANTES de la lectura
	d := s.bajada.resolverDesde(desde, s.clock.Now())
	filas, err := s.tareas.bajada.SyncTareasPorZona(ctx, zonaID, d, cursor.UpdatedAt, cursor.AfterID, lim+1, upper)
	if err != nil {
		return PaginaTareasZona{}, err
	}
	p := PaginaTareasZona{SyncEpoch: s.syncEpoch(ctx, RecursoEpochTareas, zonaID), ServerNow: ahora}
	if len(filas) > lim {
		filas, p.HasMore = filas[:lim], true
	}
	p.Items = filas
	if n := len(filas); n > 0 {
		u := filas[n-1].UpdatedAt().UTC()
		id := filas[n-1].ID().String()
		p.Cursor = outbound.CursorBajada{UpdatedAt: &u, AfterID: &id}
	} else {
		p.Cursor = outbound.CursorBajada{UpdatedAt: cursor.UpdatedAt}
	}
	s.logger().InfoContext(ctx, "tareas.sync.pagina",
		slog.Int("zona", zonaID),
		slog.Int("filas", len(filas)),
		slog.Bool("has_more", p.HasMore),
	)
	return p, nil
}

// syncEpoch is syncEpochVisitas for any recurso: never fails a page.
func (s *Service) syncEpoch(ctx context.Context, recurso string, zonaID int) int {
	if s.bajada.epoch == nil {
		return 0
	}
	e, err := s.bajada.epoch.Efectivo(ctx, recurso, zonaID)
	if err != nil {
		s.logger().WarnContext(ctx, "visitas.sync_epoch.read_failed",
			slog.String("recurso", recurso),
			slog.Int("zona_cliente_id", zonaID),
			slog.String("error", err.Error()),
		)
		return 0
	}
	return e
}

// DigestTareasZona serves GET /visitas/sync/tareas/zona/{zona_id}/digest.
func (s *Service) DigestTareasZona(ctx context.Context, zonaID int, desde *time.Time) (DigestVisitasZona, error) {
	if err := s.tareasListas(); err != nil {
		return DigestVisitasZona{}, err
	}
	_, upper := s.tareas.marca()
	inv, err := s.tareas.bajada.DigestTareasZona(ctx, zonaID, s.bajada.resolverDesde(desde, s.clock.Now()), upper)
	if err != nil {
		return DigestVisitasZona{}, err
	}
	out := DigestVisitasZona{Count: len(inv.Entradas), Hash: HashInventario(inv.Entradas)}
	for _, e := range inv.Entradas {
		if out.MaxUpdatedAt == nil || e.UpdatedAt.After(*out.MaxUpdatedAt) {
			u := e.UpdatedAt
			out.MaxUpdatedAt = &u
		}
	}
	return out, nil
}

// IDsTareasZona serves GET /visitas/sync/tareas/zona/{zona_id}/ids.
func (s *Service) IDsTareasZona(ctx context.Context, zonaID int, desde *time.Time, after string, limit int) ([]string, bool, error) {
	if err := s.tareasListas(); err != nil {
		return nil, false, err
	}
	lim, err := limiteEn(limit, LimiteIDsPorOmision, LimiteIDsMax)
	if err != nil {
		return nil, false, err
	}
	_, upper := s.tareas.marca()
	return s.tareas.bajada.IDsTareasZona(ctx, zonaID, s.bajada.resolverDesde(desde, s.clock.Now()), upper, after, lim)
}

// ByIDsTareasZona serves GET /visitas/sync/tareas/zona/{zona_id}/by-ids.
func (s *Service) ByIDsTareasZona(ctx context.Context, zonaID int, desde *time.Time, ids []string) ([]*domain.Tarea, error) {
	if err := s.tareasListas(); err != nil {
		return nil, err
	}
	if len(ids) == 0 {
		return nil, errSyncIDsRequeridos
	}
	if len(ids) > MaxIDsByIDsBajada {
		return nil, errSyncIDsDemasiados.WithField("ids", len(ids))
	}
	for _, id := range ids {
		if !esUUIDTexto(id) {
			return nil, errSyncIDInvalido.WithField("id", id)
		}
	}
	_, upper := s.tareas.marca()
	return s.tareas.bajada.ByIDsTareasZona(ctx, zonaID, s.bajada.resolverDesde(desde, s.clock.Now()), upper, ids)
}
