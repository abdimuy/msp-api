// Package app contains the visitas module's command service. It depends only
// on the visitas domain, the module's outbound ports, and the standard
// library. Wiring (database pool, http handlers) lives in infra; cross-module
// surfaces live in the visitas root package.
package app

import (
	"context"
	"errors"
	"log/slog"
	"sync/atomic"

	"github.com/abdimuy/msp-api/internal/platform/eventbus"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// TxRunner abstracts the Firebird transaction manager so tests can inject a
// fake without importing infra. *firebird.TxManager satisfies it implicitly.
//
// It is declared here rather than in ports/outbound because it is a property
// of how this service composes its own writes, not a capability the module
// asks of the outside world.
type TxRunner interface {
	RunInTx(ctx context.Context, fn func(ctx context.Context) error) error
}

// Service is the visitas module's command surface. Handlers depend on
// *Service; everything Service depends on goes through the outbound ports.
//
// The image-writing dependencies (imagenes, storage, tx) are OPTIONAL and
// nil by default: a Service built without them still registers visits, it
// just refuses a request that carries photos. They are supplied together via
// [WithImagenes] — together, because a half-wired service (a repo but no
// storage) is a state that must not be representable.
type Service struct {
	repo     outbound.VisitasRepo
	clock    outbound.Clock
	imagenes outbound.VisitasImagenesRepo
	storage  outbound.StorageProvider
	tx       TxRunner
	bus      *eventbus.Bus
	log      *slog.Logger
	// bajada is the visitas download by zona (WithBajada); nil until wired.
	bajada *configBajada
	// agenda is the server agenda's read repository (WithAgenda, P2 Tarea
	// 11); nil until wired. It takes V and the zone from bajada.
	agenda outbound.AgendaRepo
	// tareas are the office tareas (WithTareas, P3 Tarea 5); nil until wired.
	tareas *configTareas

	// conservados counts the blobs kept after an uncertain COMMIT
	// (E-VIS-030); see BlobsConservadosPorCommitIncierto.
	conservados atomic.Int64
}

// Option customizes a Service at construction time.
type Option func(*Service)

// WithImagenes wires the three dependencies the photo path needs. All three
// are required together; passing a nil among them leaves the service unable
// to accept photos, which [Service.RegistrarVisitaConImagenes] reports as a
// configuration error rather than a client error.
func WithImagenes(
	imagenes outbound.VisitasImagenesRepo,
	storage outbound.StorageProvider,
	tx TxRunner,
) Option {
	return func(s *Service) {
		s.imagenes = imagenes
		s.storage = storage
		s.tx = tx
	}
}

// WithEventBus wires the push bus the SSE stream reads from. Optional and nil
// by default: a Service without it registers visits exactly the same way, it
// just announces nothing, and the reconciler's other three triggers still pick
// the visit up. Push is a latency optimization, never a correctness
// dependency, and the wiring reflects that.
//
// The bus is used directly rather than behind a port. A port here would have
// exactly one implementation and would not cross a module boundary — the
// repo's own YAGNI rule calls that a defect — and *eventbus.Bus is a pure
// in-process value with no I/O, so tests subscribe to the real bus and assert
// on what actually arrives instead of trusting a hand-written double.
func WithEventBus(bus *eventbus.Bus) Option {
	return func(s *Service) {
		s.bus = bus
	}
}

// WithLogger sets the logger for the service's operational warnings. Optional:
// without it the service logs through slog.Default() at call time, which
// cmd/api/main.go configures at boot.
func WithLogger(l *slog.Logger) Option {
	return func(s *Service) {
		s.log = l
	}
}

// logger returns the configured logger or slog.Default().
func (s *Service) logger() *slog.Logger {
	if s.log != nil {
		return s.log
	}
	return slog.Default()
}

// NewService builds a Service wired against the given ports.
func NewService(repo outbound.VisitasRepo, clock outbound.Clock, opts ...Option) *Service {
	s := &Service{
		repo:  repo,
		clock: clock,
	}
	for _, opt := range opts {
		opt(s)
	}
	return s
}

// runInTx executes fn inside a transaction when a TxRunner is wired, and
// inline otherwise. The inline fallback exists for tests and for the
// no-photos path, which needs no transaction at all.
//
// It tells apart the two ways a transaction can fail (E-VIS-027). When fn
// itself fails, the transaction was rolled back for certain and the error is
// returned as is. When fn succeeded but RunInTx still failed, the only step
// left was the COMMIT, and its outcome is unknown to us — it may have landed
// in Firebird with the answer lost on the way back — so the error comes
// wrapped in *commitInciertoError. The wrapper is detected here, by the
// service, instead of reading the "firebird: commit" text of the platform
// error (internal/platform/firebird is fenced off by the isolation guard).
func (s *Service) runInTx(ctx context.Context, fn func(context.Context) error) error {
	if s.tx == nil {
		return fn(ctx)
	}
	fnOK := false
	err := s.tx.RunInTx(ctx, func(ctx context.Context) error {
		fnOK = false
		if err := fn(ctx); err != nil {
			return err
		}
		fnOK = true
		return nil
	})
	if err != nil && fnOK && !errors.Is(err, domain.ErrVisitaEscrituraReintentosAgotados) {
		return &commitInciertoError{err: err}
	}
	// ErrVisitaEscrituraReintentosAgotados comes after fn succeeded in its
	// last attempt, but the owner rolled that attempt back itself (the stamp
	// self-check, E-VIS-056): no COMMIT was sent, the rollback is certain, and
	// the caller deletes this request's blobs as for any failed closure.
	return err
}

// commitInciertoError marks an error returned AFTER the transaction's closure
// succeeded: the COMMIT failed or its answer was lost, so whether the rows
// are in Firebird is unknown (E-VIS-027). It unwraps to the original error, so
// errors.Is and apperror mapping are unchanged for every caller.
type commitInciertoError struct{ err error }

func (e *commitInciertoError) Error() string { return e.err.Error() }
func (e *commitInciertoError) Unwrap() error { return e.err }

// anunciarVisitaConfirmada publishes the payload-free wakeup that the visitas
// SSE stream turns into an `event: visitas_confirmadas` for connected phones.
//
// Called ONLY after the write is durable — after the transaction commits on
// the photo path, after Insert returns on the plain one. Announcing from
// inside a transaction would let a rolled-back visita tell the fleet it
// exists.
//
// It is also called on the idempotent-replay paths, and that is deliberate
// rather than sloppy: the case this whole push channel exists for is a phone
// whose upload succeeded but whose RESPONSE was lost. That phone retries, the
// retry resolves to a replay, and if the replay stayed silent the phone would
// wait for the 15-minute periodic tick to learn what the server already knew.
//
// The published payload is an empty []int — the event carries no visit ids
// because it carries no authority. It wakes the reconciler; the reconciler
// confirms through by-ids. Publish is non-blocking and a no-op when no bus is
// wired, so this can never fail a write that already succeeded.
func (s *Service) anunciarVisitaConfirmada() {
	if s.bus == nil {
		return
	}
	s.bus.Publish(eventbusTopicVisitasConfirmadas, []int{})
}

// eventbusTopicVisitasConfirmadas mirrors visitashttp.TopicVisitasConfirmadas.
// The constant is duplicated rather than imported because app must not depend
// on infra (depguard's app-no-infra rule); TestTopicoDePublicacionCoincideConElDelStream
// in the infra package pins the two together so they cannot drift.
const eventbusTopicVisitasConfirmadas = "visitas_confirmadas"

// BlobsConservadosPorCommitIncierto reports how many blobs this process kept
// on disk because their transaction's COMMIT returned an error (E-VIS-030).
// Each one is a POSSIBLE orphan: its row may or may not have landed. The same
// running count goes out as conservados_total on every
// visitas.blob_conservado_commit_incierto WARN, which is where it can actually
// be read — the server exports no metrics.
func (s *Service) BlobsConservadosPorCommitIncierto() int {
	return int(s.conservados.Load())
}
