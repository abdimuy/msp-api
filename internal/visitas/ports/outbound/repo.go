package outbound

import (
	"context"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// VisitasRepo is the writable side of the visitas module — it backs
// MSP_VISITAS, a preexisting legacy table with no audit columns (see the
// domain.Visita doc comment).
type VisitasRepo interface {
	// Insert persists a new Visita. Returns [domain.ErrVisitaYaExiste] if the
	// UUID collides with an existing row (idempotency key — the mobile app
	// generates the ID offline and may safely retry the request).
	//
	// It writes UPDATED_AT and CREATED_BY too (contract 3). UPDATED_AT is
	// stamped by the repository INSIDE its transaction, after a trivial read
	// that forces the transaction to exist on the server, from its own clock
	// — never from v nor from a "now" the caller took earlier (spec §5.4.4-2,
	// RCI:100): the safe mark of the download channel depends on
	// UPDATED_AT ≥ start of the transaction that wrote it.
	Insert(ctx context.Context, v *domain.Visita) error

	// FindByID loads a single Visita by its UUID, with its compromiso blocks,
	// UpdatedAt and CreatedBy (nil on legacy rows). Returns
	// [domain.ErrVisitaNoEncontrada] on miss.
	FindByID(ctx context.Context, id uuid.UUID) (*domain.Visita, error)

	// RellenarCompromiso fills the given blocks of an existing visita (spec
	// §5.2.3 row 2) with one compare-and-set UPDATE per block — each applies
	// only while that block's columns are still NULL — both in ONE
	// transaction with one UPDATED_AT stamped as Insert does. A nil block is
	// not touched (I10: absence never erases). Returns the rows affected
	// summed over the blocks; fewer than the blocks passed means another
	// request filled one first, and the caller re-reads.
	RellenarCompromiso(ctx context.Context, id uuid.UUID, p *domain.Promesa, c *domain.Cita) (int64, error)

	// FindExistingIDs returns the subset of ids that already exist in
	// MSP_VISITAS, in no particular order. An id the table does not hold is
	// simply absent from the result — never an error; that is the expected,
	// common case for the caller (the visits reconciler channel, GET
	// /v2/visitas/by-ids, which answers "which of these ids — that the phone
	// itself generated and uploaded — do you already have?"). An empty ids
	// slice returns an empty slice without issuing a query.
	FindExistingIDs(ctx context.Context, ids []uuid.UUID) ([]uuid.UUID, error)

	// FindByIDs returns the visitas among ids that exist, in no particular
	// order, each row once even if its id repeats. One read transaction, one
	// SELECT ... WHERE ID IN (...) per batch of up to 100 ids (E-VIS-050). An
	// empty ids answers an empty slice without a query.
	FindByIDs(ctx context.Context, ids []uuid.UUID) ([]*domain.Visita, error)

	// AplicarUbicacion sets LAT/LNG of a visita that is still stored at 0,0 and
	// reports whether it did. A visita that already has a location is left
	// untouched (false, nil). domain.ErrVisitaNoEncontrada if the id is unknown.
	AplicarUbicacion(ctx context.Context, id uuid.UUID, lat, lng float64) (bool, error)
}

// VisitasImagenesRepo is the write side of MSP_VISITAS_IMAGENES (migration
// 000063), the child collection of the Visita aggregate.
//
// It is a SEPARATE interface from VisitasRepo, not extra methods on it, so a
// caller that only registers visits without photos keeps depending on the
// smaller surface — and so a test can supply one without the other.
type VisitasImagenesRepo interface {
	// InsertImagen persists one imagen belonging to visitaID. It is expected
	// to run inside the caller's transaction (the Firebird repos are
	// tx-aware via firebird.GetQuerier), so a failure here rolls back the
	// parent visita too.
	//
	// Returns [domain.ErrImagenYaExiste] when the imagen UUID already exists.
	// That is not an error condition for the caller: it means this exact
	// image was already stored by an earlier attempt of the same request.
	InsertImagen(ctx context.Context, visitaID uuid.UUID, img *domain.Imagen) error

	// FindImagenIDs returns the ids of the images already attached to
	// visitaID, in no particular order. Used by the idempotent-replay path to
	// decide which images of a retried request are genuinely new.
	FindImagenIDs(ctx context.Context, visitaID uuid.UUID) ([]uuid.UUID, error)

	// ReemplazarStorageImagen points an attached imagen at a freshly stored
	// blob (E-VIS-004): it writes img's storage kind, key, mime, size and
	// update audit, but ONLY while the row still points at claveAnterior and
	// belongs to visitaID. When it no longer does — another attempt put the
	// photo back first — it returns [domain.ErrImagenStorageCambiado] and
	// changes nothing. Expected to run inside the caller's transaction.
	ReemplazarStorageImagen(ctx context.Context, visitaID uuid.UUID, img *domain.Imagen, claveAnterior string) error

	// ListImagenes devuelve las imágenes de la visita en orden de CREATED_AT.
	ListImagenes(ctx context.Context, visitaID uuid.UUID) ([]*domain.Imagen, error)

	// ListImagenesDeVisitas is ListImagenes for several visitas at once:
	// one read transaction, one SELECT ... WHERE VISITA_ID IN (...) per batch
	// of up to 100 ids (E-VIS-050). A visita without photos is absent from
	// the map. Each list keeps ListImagenes' order (CREATED_AT, ID).
	ListImagenesDeVisitas(ctx context.Context, visitaIDs []uuid.UUID) (map[uuid.UUID][]*domain.Imagen, error)

	// FindImagenDeVisita carga una imagen SOLO si pertenece a visitaID;
	// si no, domain.ErrImagenNoEncontrada.
	FindImagenDeVisita(ctx context.Context, visitaID, imagenID uuid.UUID) (*domain.Imagen, error)
}
