//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// # The server agenda and the direct reconciliation (P2 Tarea 11, spec §5.5)
//
// AgendaDeZona derives, per venta of the zona, the compromiso in force and its
// state with domain.DerivarCompromisos — the SAME rule the phone runs
// (Compromisos.kt), tied by testdata/compromisos (I5) — over:
//   - the visitas of the zona's download (the four channels' WHERE, desde =
//     hoy − V at 00:00 of the business day, the same V the download uses);
//   - the zona's ventas those visitas name;
//   - the payments to those ventas.
//
// Nothing here is stored (I9): the state is derived on every call. The
// repository only reads (E-VIS-069).
//
// ConciliarAgenda compares what the phone derived with what the server
// derives for the same zona and the same hoy, and answers the differences
// (spec §4.6-2). What the phone cannot see — a payment outside its pagos
// window, a visita it has not downloaded yet — may derive differently; that
// is exactly what the reconciliation exists to count.

// ErrAgendaNoConfigurada means the service has no agenda repository or no
// download (V and the business zone come from WithBajada). It is an error and
// NEVER an empty list, which document 1 would read as "no account has a
// compromiso".
var ErrAgendaNoConfigurada = apperror.NewInternal(
	"visitas_agenda_no_configurada", "la agenda de visitas no está configurada",
)

// MaxItemsConciliacion bounds the body of POST /agenda-compromisos/conciliacion.
// A zona has on the order of a thousand ventas; 5,000 items of ~90 bytes stay
// well under Huma's 1 MB body limit.
const MaxItemsConciliacion = 5000

var (
	errAgendaZonaInvalida = apperror.NewValidation(
		"visitas_agenda_zona_invalida", "zona_id debe ser un número positivo",
	)
	errAgendaHoyInvalido = apperror.NewValidation(
		"visitas_agenda_hoy_invalido", "hoy debe ser una fecha aaaa-mm-dd",
	)
	errConciliacionHoyRequerido = apperror.NewValidation(
		"visitas_conciliacion_hoy_requerido", "hoy es obligatorio",
	)
	errConciliacionDemasiados = apperror.NewValidation(
		"visitas_conciliacion_demasiados_items", "se aceptan como máximo 5000 ventas",
	)
	errConciliacionEstadoInvalido = apperror.NewValidation(
		"visitas_conciliacion_estado_invalido", "el estado del compromiso no es válido",
	)
	errConciliacionVisitaRequerida = apperror.NewValidation(
		"visitas_conciliacion_visita_id_requerido", "visita_id es obligatorio",
	)
	errConciliacionVentaRepetida = apperror.NewValidation(
		"visitas_conciliacion_venta_repetida", "cada venta va una sola vez",
	)
)

// WithAgenda wires the agenda's read repository. The agenda also needs
// WithBajada: it takes V and the business zone from there, so the agenda and
// the download can never use different windows.
func WithAgenda(repo outbound.AgendaRepo) Option {
	return func(s *Service) { s.agenda = repo }
}

// AgendaZona is the agenda of one zona on one civil day.
type AgendaZona struct {
	Hoy   string
	Items []visitas.CompromisoVigente
}

// AgendaDeZona implements visitas.AgendaReader (the agreement with document
// 1). hoy is YYYY-MM-DD; "" = the business's civil day by the service clock.
// Ordered by venta; an empty list when no venta has a compromiso, never nil.
func (s *Service) AgendaDeZona(ctx context.Context, zonaID int, hoy string) ([]visitas.CompromisoVigente, error) {
	ag, err := s.AgendaDeZonaEn(ctx, zonaID, hoy)
	if err != nil {
		return nil, err
	}
	return ag.Items, nil
}

var _ visitas.AgendaReader = (*Service)(nil)

// AgendaDeZonaEn is AgendaDeZona plus the civil day it resolved, for GET
// /visitas/agenda.
func (s *Service) AgendaDeZonaEn(ctx context.Context, zonaID int, hoy string) (AgendaZona, error) {
	if s.agenda == nil || s.bajada == nil {
		return AgendaZona{}, ErrAgendaNoConfigurada
	}
	if zonaID <= 0 {
		return AgendaZona{}, errAgendaZonaInvalida.WithField("zona_id", zonaID)
	}
	dia, err := s.resolverHoyAgenda(hoy)
	if err != nil {
		return AgendaZona{}, err
	}
	items, err := s.derivarAgenda(ctx, zonaID, dia)
	if err != nil {
		return AgendaZona{}, err
	}
	return AgendaZona{Hoy: dia.String(), Items: items}, nil
}

func (s *Service) resolverHoyAgenda(hoy string) (domain.FechaCivil, error) {
	if strings.TrimSpace(hoy) == "" {
		return domain.FechaCivilDe(s.clock.Now(), s.bajada.loc), nil
	}
	dia, err := domain.ParseFechaCivil(hoy)
	if err != nil {
		return domain.FechaCivil{}, errAgendaHoyInvalido.WithField("hoy", hoy)
	}
	return dia, nil
}

// derivarAgenda reads the three inputs and derives. desde is the download's
// default for this hoy (domain.DesdeBajadaPorOmision with the same V): a
// compromiso of a visita older than that does not exist for the agenda on
// either side (spec §5.4.2).
func (s *Service) derivarAgenda(ctx context.Context, zonaID int, hoy domain.FechaCivil) ([]visitas.CompromisoVigente, error) {
	inicio := time.Now()
	loc := s.bajada.loc
	desde := domain.DesdeBajadaPorOmision(hoy, s.bajada.ventanaDias, loc)
	filas, err := s.agenda.VisitasDeAgenda(ctx, zonaID, desde)
	if err != nil {
		return nil, err
	}
	out := []visitas.CompromisoVigente{}
	if len(filas) == 0 {
		return out, nil
	}
	vcs, clientes, ventas := visitasDeCompromiso(filas)
	cuentas, err := s.agenda.CuentasDeAgenda(ctx, zonaID, clientes, ventas)
	if err != nil {
		return nil, err
	}
	idsCuentas := make([]int, 0, len(cuentas))
	for _, c := range cuentas {
		idsCuentas = append(idsCuentas, c.VentaID)
	}
	pagos, err := s.agenda.PagosDeVentas(ctx, idsCuentas, desde)
	if err != nil {
		return nil, err
	}
	derivados := domain.DerivarCompromisos(cuentas, vcs, pagos, hoy, loc)
	for _, c := range derivados {
		out = append(out, visitas.CompromisoToContract(c))
	}
	sort.Slice(out, func(i, j int) bool { return out[i].VentaID < out[j].VentaID })
	s.logger().InfoContext(ctx, "visitas.agenda",
		slog.Int("zona", zonaID),
		slog.Int("visitas", len(filas)),
		slog.Int("cuentas", len(cuentas)),
		slog.Int("pagos", len(pagos)),
		slog.Int("compromisos", len(out)),
		slog.Int64("ms", time.Since(inicio).Milliseconds()),
	)
	return out, nil
}

// visitasDeCompromiso maps the download's rows to the derivation's input and
// collects the clientes and ventas they name (the visita's venta and the
// promise's). The id is the database text the download delivers (IDCrudo,
// E-VIS-066): the phone derives with that same text, and the tie-break of two
// visitas in the same second compares ids as bytes (E-INF-014).
func visitasDeCompromiso(filas []outbound.VisitaBajada) ([]domain.VisitaCompromiso, []int, []int) {
	vcs := make([]domain.VisitaCompromiso, 0, len(filas))
	clientes := map[int]struct{}{}
	ventas := map[int]struct{}{}
	for _, f := range filas {
		v := f.Visita
		cobrador := v.CobradorID()
		vcs = append(vcs, domain.VisitaCompromiso{
			ID:         f.IDCrudo,
			CobradorID: &cobrador, // quién atendió una tarea (E-VIS-101)
			ClienteID:  v.ClienteID(),
			VentaID:    v.ImpteDoctoCCID(),
			TipoVisita: v.TipoVisita().String(),
			Instante:   v.Fecha().UTC(),
			Promesa:    v.Promesa(),
			Cita:       v.Cita(),
		})
		clientes[v.ClienteID()] = struct{}{}
		if id := v.ImpteDoctoCCID(); id != nil {
			ventas[*id] = struct{}{}
		}
		if p := v.Promesa(); p != nil {
			if id := p.VentaID(); id != nil {
				ventas[*id] = struct{}{}
			}
		}
	}
	return vcs, llaves(clientes), llaves(ventas)
}

func llaves(m map[int]struct{}) []int {
	out := make([]int, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Ints(out)
	return out
}

// ItemConciliacion is one venta of the phone's derivation, or one side of a
// difference.
type ItemConciliacion struct {
	VentaID  int
	VisitaID string
	Estado   string
}

// DiferenciaAgenda is one venta where the phone and the server disagree. A
// nil side means that side has no compromiso for the venta.
type DiferenciaAgenda struct {
	VentaID  int
	Telefono *ItemConciliacion
	Servidor *ItemConciliacion
}

func validarConciliacion(hoy string, items []ItemConciliacion) error {
	if strings.TrimSpace(hoy) == "" {
		return errConciliacionHoyRequerido
	}
	if len(items) > MaxItemsConciliacion {
		return errConciliacionDemasiados.WithField("items", len(items))
	}
	validos := map[string]struct{}{}
	for _, e := range domain.EstadosCompromiso() {
		validos[string(e)] = struct{}{}
	}
	vistas := make(map[int]struct{}, len(items))
	for _, it := range items {
		if _, ok := validos[it.Estado]; !ok {
			return errConciliacionEstadoInvalido.WithField("estado", it.Estado)
		}
		if strings.TrimSpace(it.VisitaID) == "" {
			return errConciliacionVisitaRequerida.WithField("venta_id", it.VentaID)
		}
		if _, ya := vistas[it.VentaID]; ya {
			return errConciliacionVentaRepetida.WithField("venta_id", it.VentaID)
		}
		vistas[it.VentaID] = struct{}{}
	}
	return nil
}

// ConciliarAgenda serves POST /agenda-compromisos/conciliacion: the server derives
// the zona's agenda with the PHONE's hoy and answers, ordered by venta, every
// venta where the two differ — present on one side only, another visita or
// another state. It logs visitas.agenda.diferencias with the zona and the
// counts only (no personal data, no ids of visitas).
func (s *Service) ConciliarAgenda(ctx context.Context, zonaID int, hoy string, items []ItemConciliacion) ([]DiferenciaAgenda, error) {
	if s.agenda == nil || s.bajada == nil {
		return nil, ErrAgendaNoConfigurada
	}
	if zonaID <= 0 {
		return nil, errAgendaZonaInvalida.WithField("zona_id", zonaID)
	}
	if err := validarConciliacion(hoy, items); err != nil {
		return nil, err
	}
	dia, err := s.resolverHoyAgenda(hoy)
	if err != nil {
		return nil, err
	}
	servidor, err := s.derivarAgenda(ctx, zonaID, dia)
	if err != nil {
		return nil, err
	}
	difs := diferenciasAgenda(servidor, items)
	s.logger().InfoContext(ctx, "visitas.agenda.diferencias",
		slog.Int("zona", zonaID),
		slog.String("hoy", dia.String()),
		slog.Int("telefono", len(items)),
		slog.Int("servidor", len(servidor)),
		slog.Int("n", len(difs)),
	)
	return difs, nil
}

// diferenciasAgenda answers, ordered by venta, every venta where the phone and
// the server differ: on one side only, another visita or another state.
func diferenciasAgenda(servidor []visitas.CompromisoVigente, items []ItemConciliacion) []DiferenciaAgenda {
	delServidor := make(map[int]ItemConciliacion, len(servidor))
	for _, c := range servidor {
		delServidor[c.VentaID] = ItemConciliacion{VisitaID: c.VisitaID, Estado: string(c.Estado)}
	}
	delTelefono := make(map[int]ItemConciliacion, len(items))
	for _, it := range items {
		delTelefono[it.VentaID] = ItemConciliacion{VisitaID: it.VisitaID, Estado: it.Estado}
	}
	ventas := map[int]struct{}{}
	for v := range delServidor {
		ventas[v] = struct{}{}
	}
	for v := range delTelefono {
		ventas[v] = struct{}{}
	}
	difs := []DiferenciaAgenda{}
	for _, v := range llaves(ventas) {
		tel, enTel := delTelefono[v]
		srv, enSrv := delServidor[v]
		if enTel && enSrv && tel == srv {
			continue
		}
		d := DiferenciaAgenda{VentaID: v}
		if enTel {
			d.Telefono = &tel
		}
		if enSrv {
			d.Servidor = &srv
		}
		difs = append(difs, d)
	}
	return difs
}
