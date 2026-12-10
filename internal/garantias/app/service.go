// Package app contains the use cases of the garantias module.
package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

// Deps holds the outbound dependencies of the garantias application service.
//
// ImagenRepo and Storage belong to the contract of tareas 9 y 10: the
// delivery signature (Entregar, tarea 9) and the evidence upload
// (AdjuntarImagen, tarea 10) are the two commands that write a blob.
type Deps struct {
	GarantiaRepo   outbound.GarantiaRepo
	EventoRepo     outbound.EventoRepo
	ImagenRepo     outbound.ImagenRepo
	FolioGenerator outbound.FolioGenerator
	TxRunner       outbound.TxRunner
	Identity       outbound.Identity
	Clock          outbound.Clock
	Storage        outbound.StorageProvider
	// Ventas reads the sale a cliente folio is opened from: the server
	// derives the account state, the validity and the address from it.
	Ventas outbound.VentasClientes
	// Bandeja answers which folios of a client are still open, for the
	// one-open-folio-per-sale rule of AbrirGarantia.
	Bandeja outbound.BandejaRepo
}

// Service is the application service for garantias commands.
//
// An aggregate is saved once: a command loads it, mutates it, saves it and
// drops it. The repository does not empty eventosPendientes after saving and
// no command reuses an aggregate that was already saved.
type Service struct {
	garantias outbound.GarantiaRepo
	eventos   outbound.EventoRepo
	imagenes  outbound.ImagenRepo
	folios    outbound.FolioGenerator
	tx        outbound.TxRunner
	identity  outbound.Identity
	clock     outbound.Clock
	storage   outbound.StorageProvider
	ventas    outbound.VentasClientes
	bandeja   outbound.BandejaRepo
}

// NewService creates a new Service.
func NewService(deps Deps) *Service {
	return &Service{
		garantias: deps.GarantiaRepo,
		eventos:   deps.EventoRepo,
		imagenes:  deps.ImagenRepo,
		folios:    deps.FolioGenerator,
		tx:        deps.TxRunner,
		identity:  deps.Identity,
		clock:     deps.Clock,
		storage:   deps.Storage,
		ventas:    deps.Ventas,
		bandeja:   deps.Bandeja,
	}
}

// operacion is what a command does to the folio once it is locked and the
// idempotency key is clear. Every mutating command is this plus the identity
// and permission checks around it, which is why the five steps live in one
// helper instead of being copied per command.
type operacion func(ctx context.Context, g *domain.Garantia, actor domain.ActorParams) error

// ejecutarFolio applies the five steps every mutating command shares:
//
//  1. resolve the user from Identity — never from the command
//  2. check the command's permission
//  3. inside a transaction: lock the folio first, then reject a replayed or
//     foreign idempotency key, mutate it, save it
//  4. a duplicate key surfacing from Guardar is a rollback, not a commit: the
//     write already placed the folio rows but failed on the event UNIQUE, and
//     committing them would persist a change without its event (§4.4)
//  5. after the rollback, re-read who owns the key — the twin won, so the
//     command answers with the current state — and re-read the folio outside
//     the transaction to return it
//
// tipo is the event this command records. The lock must come before the key
// lookup (3 before a): two requests to the same folio then serialize, the
// second one sees the first one's event and answers as a replay. That serial
// behavior is not a performance detail — it is what the phone receives: the
// simultaneous retry must be a success, not a stage_transition_forbidden over
// an article that actually saved.
//
// huella is the fingerprint of the whole command, computed by the command
// itself with huellaDe. It travels in ActorParams so the domain copies it to
// every event the mutation writes, and the replay check compares it against
// the stored one.
func (s *Service) ejecutarFolio(
	ctx context.Context,
	garantiaID uuid.UUID,
	permiso domain.Permiso,
	actor domain.ActorParams,
	huella string,
	mutar operacion,
) (*domain.Garantia, error) {
	usuario, err := s.usuario(ctx)
	if err != nil {
		return nil, err
	}
	actor.Usuario = usuario
	if err := s.exigirPermiso(ctx, permiso); err != nil {
		return nil, err
	}
	clave, err := normalizarClave(actor.ClaveIdempotencia)
	if err != nil {
		return nil, err
	}
	actor.ClaveIdempotencia = clave
	actor.Huella = huella

	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		// Lock the folio before looking at the key. With the lock held, two
		// requests to the same folio serialize, so the second one does see the
		// event the first one wrote and the cheap replay path below triggers
		// instead of racing into Guardar.
		g, err := s.garantias.ObtenerParaActualizar(ctx, garantiaID)
		if err != nil {
			return err
		}
		vista, err := s.eventos.ObtenerPorClaveIdempotencia(ctx, actor.ClaveIdempotencia)
		if err != nil {
			return err
		}
		repite, err := revisarClave(vista, garantiaID, huella)
		if err != nil {
			return err
		}
		if repite {
			// Replay of this exact command: succeed with the current state
			// and write nothing.
			return nil
		}

		if err := mutar(ctx, g, actor); err != nil {
			return err
		}
		if err := s.garantias.Guardar(ctx, g); err != nil {
			if errors.Is(err, domain.ErrClaveIdempotenciaDuplicada) {
				// Return the error so RunInTx rolls back the half-written
				// folio; the twin's key is resolved again right below.
				return domain.ErrClaveIdempotenciaDuplicada
			}
			return err
		}
		return nil
	})
	if err != nil {
		if !errors.Is(err, domain.ErrClaveIdempotenciaDuplicada) {
			return nil, err
		}
		return s.resolverDuplicada(ctx, actor.ClaveIdempotencia, garantiaID, huella)
	}
	return s.garantias.Obtener(ctx, garantiaID)
}

// revisarClave decides what an already-registered idempotency key means for
// this command, inside the transaction and after the folio is locked. Absent:
// the command proceeds. Present on this same folio with the same fingerprint:
// a replay, which succeeds writing nothing. Present on this same folio with a
// different fingerprint: the key is a repeat, its content is not, and
// answering "already done" would drop the operation being asked for now. Any
// other owner is a key reused against the wrong folio.
//
// An empty fingerprint, on either side, never matches. A row written before
// tarea 9 carries none, and an empty request is not content: both fail closed
// with a mismatch instead of guessing "already done".
//
// garantiaID is uuid.Nil for AbrirGarantia, which has no folio yet: the key is
// the only thing that can identify the twin, so the folio check is skipped.
func revisarClave(vista *domain.Evento, garantiaID uuid.UUID, huella string) (bool, error) {
	// Las guardas van en if y no en switch a propósito: gremlins v0.6.0 no ve
	// la condición de un `case` como cubierta (el bloque de cobertura empieza
	// después de los dos puntos) y reportaba estos mutantes como NOT COVERED
	// aunque las pruebas los matan. Con if, el bloque que termina en la llave
	// cubre la condición y el mutante se evalúa.
	if vista == nil {
		return false, nil
	}
	if garantiaID != uuid.Nil && vista.GarantiaID() != garantiaID {
		return false, domain.ErrClaveIdempotenciaDeOtroFolio
	}
	if huella != "" && vista.Huella() == huella {
		return true, nil
	}
	return false, domain.ErrClaveIdempotenciaMismatch
}

// resolverDuplicada runs after the rollback caused by a duplicate key: the
// twin's event owns it now. An absent key means there was no twin and the
// write is simply lost; an event on another folio means the key was reused
// against the wrong folio; an event on this folio with another fingerprint is
// the content mismatch the locked path already rejects, and it must keep
// failing here too. Otherwise the folio behind the event is re-read and
// returned.
//
// garantiaID is uuid.Nil for AbrirGarantia, which has no folio to name: the
// key is the only thing that can identify the twin, so the folio check is
// skipped and the huella decides.
func (s *Service) resolverDuplicada(
	ctx context.Context,
	clave string,
	garantiaID uuid.UUID,
	huella string,
) (*domain.Garantia, error) {
	vista, err := s.eventos.ObtenerPorClaveIdempotencia(ctx, clave)
	if err != nil {
		return nil, err
	}
	if vista == nil {
		return nil, domain.ErrClaveIdempotenciaDuplicada
	}
	if _, err := revisarClave(vista, garantiaID, huella); err != nil {
		return nil, err
	}
	return s.garantias.Obtener(ctx, vista.GarantiaID())
}

// normalizarClave canonicalizes the idempotency key before any lookup. The
// domain stores the canonical form (parsed.String(), ronda 3 of #24): a
// search done with the raw spelling would miss a replay sent in uppercase or
// with braces and let it race into the UNIQUE index again.
func normalizarClave(clave string) (string, error) {
	clave = strings.TrimSpace(clave)
	if clave == "" {
		return "", domain.ErrEventoClaveIdempotenciaObligatoria
	}
	parsed, err := uuid.Parse(clave)
	if err != nil {
		return "", domain.ErrEventoClaveIdempotenciaInvalida
	}
	return parsed.String(), nil
}

// usuario resolves the caller from Identity. The value never comes from the
// command: if it did, a phone could sign as somebody else.
func (s *Service) usuario(ctx context.Context) (string, error) {
	u, err := s.identity.UsuarioActual(ctx)
	if err != nil {
		return "", err
	}
	return u.Nombre, nil
}

// exigirPermiso enforces the permission in app, not in http: the command knows
// which action is being asked for, the handler only knows the route.
func (s *Service) exigirPermiso(ctx context.Context, p domain.Permiso) error {
	ok, err := s.identity.TienePermiso(ctx, p)
	if err != nil {
		return err
	}
	if !ok {
		return domain.ErrPermisoDenegado
	}
	return nil
}

// actorDe builds the ActorParams of a command. Usuario is filled in by
// ejecutarFolio from Identity; the rest (key, device time, GPS) comes from the
// command because it describes what the device reported, not who is calling.
// huella is the command's fingerprint, copied to every event it writes.
func actorDe(clave string, deviceCreatedAt time.Time, lat, lon *float64, huella string) domain.ActorParams {
	return domain.ActorParams{
		ClaveIdempotencia: clave,
		DeviceCreatedAt:   deviceCreatedAt,
		GPSLat:            lat,
		GPSLon:            lon,
		Huella:            huella,
	}
}

// actorDeConRol is actorDe plus the decider role a decision command carries.
// The role travels in the command because it says in which capacity the
// operator is deciding, not who they are.
func actorDeConRol(clave string, deviceCreatedAt time.Time, lat, lon *float64, rol *domain.RolDecisor, huella string) domain.ActorParams {
	actor := actorDe(clave, deviceCreatedAt, lat, lon, huella)
	actor.RolDecisor = rol
	return actor
}

// decisionCmd is the envelope of a decision command after its own input has
// been parsed. It keeps the shared plumbing of those commands — role, key,
// device stamp, GPS — in one type so each command reads as what it is: a parse,
// a permission, an event type, and the aggregate method it calls.
type decisionCmd struct {
	GarantiaID        uuid.UUID
	ArticuloID        uuid.UUID
	RolDecisor        string
	ClaveIdempotencia string
	DeviceCreatedAt   time.Time
	GPSLat            *float64
	GPSLon            *float64
}

// nuevoDecisionCmd fills the shared envelope of a decision command from its
// fields. Both RegistrarDiagnostico and RegistrarDesenlace build it the same
// way; the constructor keeps that one line in one place.
func nuevoDecisionCmd(
	garantiaID, articuloID uuid.UUID,
	rolDecisor, clave string,
	deviceCreatedAt time.Time,
	lat, lon *float64,
) decisionCmd {
	return decisionCmd{
		GarantiaID:        garantiaID,
		ArticuloID:        articuloID,
		RolDecisor:        rolDecisor,
		ClaveIdempotencia: clave,
		DeviceCreatedAt:   deviceCreatedAt,
		GPSLat:            lat,
		GPSLon:            lon,
	}
}

// ejecutarDecision parses the decider role, then runs the aggregate method
// inside the folio transaction. The role is parsed here, before the transaction
// opens: an unknown role fails with ErrRolDecisorInvalido, and an empty one
// travels as nil so the domain raises ErrRolDecisorObligatorio.
//
// huella is the fingerprint of the whole decision command, computed once by
// the command before it gets here.
func (s *Service) ejecutarDecision(
	ctx context.Context,
	cmd decisionCmd,
	permiso domain.Permiso,
	huella string,
	ejecutar func(g *domain.Garantia, actor domain.ActorParams, ahora time.Time) error,
) (*domain.Garantia, error) {
	rol, err := rolDecisorPtr(cmd.RolDecisor)
	if err != nil {
		return nil, err
	}
	return s.ejecutarFolio(ctx, cmd.GarantiaID, permiso,
		actorDeConRol(cmd.ClaveIdempotencia, cmd.DeviceCreatedAt, cmd.GPSLat, cmd.GPSLon, rol, huella),
		huella,
		func(_ context.Context, g *domain.Garantia, actor domain.ActorParams) error {
			return ejecutar(g, actor, s.clock.Now())
		})
}

// articuloCmd is the envelope of an article-scoped command that is not a
// decision: it names the article, the key, the device stamp and the GPS, but
// carries no decider role (the domain decides who may run it from the stage and
// the route).
type articuloCmd struct {
	GarantiaID        uuid.UUID
	ArticuloID        uuid.UUID
	ClaveIdempotencia string
	DeviceCreatedAt   time.Time
	GPSLat            *float64
	GPSLon            *float64
}

// ejecutarArticulo runs an article-scoped command that is not a decision.
// huella is the fingerprint of the whole command, computed once by the command
// before it gets here, so each command reads as what it is: a parse, a
// permission and the aggregate method.
func (s *Service) ejecutarArticulo(
	ctx context.Context,
	cmd articuloCmd,
	permiso domain.Permiso,
	huella string,
	ejecutar func(g *domain.Garantia, actor domain.ActorParams, ahora time.Time) error,
) (*domain.Garantia, error) {
	return s.ejecutarFolio(ctx, cmd.GarantiaID, permiso,
		actorDe(cmd.ClaveIdempotencia, cmd.DeviceCreatedAt, cmd.GPSLat, cmd.GPSLon, huella),
		huella,
		func(_ context.Context, g *domain.Garantia, actor domain.ActorParams) error {
			return ejecutar(g, actor, s.clock.Now())
		})
}

// rolDecisorPtr parses the decider role of a command. An empty value means the
// caller did not send one: it yields nil so the domain raises
// ErrRolDecisorObligatorio, while a non-empty but unknown value fails here with
// the domain's ErrRolDecisorInvalido.
func rolDecisorPtr(rol string) (*domain.RolDecisor, error) {
	rol = strings.TrimSpace(rol)
	if rol == "" {
		//nolint:nilnil // an empty role is "the caller sent none", not an error: the domain decides
		return nil, nil
	}
	parsed, err := domain.ParseRolDecisor(rol)
	if err != nil {
		return nil, err
	}
	return &parsed, nil
}
