//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package app

import (
	"context"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// ImagenUploadInput describes one photo arriving inside the atomic
// RegistrarVisitaConImagenes flow.
//
// The HTTP layer owns ImagenID (honoring the client's `id_<n>` when present)
// and StorageKey (built as "visitas/<visita_id>/<imagen_id>-<nonce><ext>",
// the nonce being per request — E-VIS-004); Body is the multipart part,
// already open and positioned at the start. The service never re-reads Body,
// so a caller may stream a part straight through without buffering it.
type ImagenUploadInput struct {
	ImagenID    uuid.UUID
	StorageKind domain.StorageKind
	StorageKey  string
	Mime        string
	SizeBytes   int64
	Descripcion *string
	Body        io.Reader
}

// errVisitasImagenesNoConfigurado is returned when a request carries photos
// but the service was built without [WithImagenes]. It is an INTERNAL error,
// not a validation one: the client did nothing wrong, the deployment is
// misconfigured.
var errVisitasImagenesNoConfigurado = apperror.NewInternal(
	"visitas_imagenes_no_configurado",
	"el servidor no está configurado para recibir imágenes de visita",
)

// RegistrarVisitaConImagenes persists a visita and its photos in ONE atomic
// write, and is idempotent on the client-generated visita UUID exactly as
// [Service.RegistrarVisita] is.
//
// With no photos it delegates to RegistrarVisita verbatim: no transaction, no
// storage, no behavior change for the callers that existed before photos did.
//
// # Why the blobs are written before the transaction
//
// A Firebird transaction cannot enclose a filesystem write. So blobs go to
// disk first and the transaction follows; if the transaction fails, every
// blob this call wrote is deleted again.
//
// # Keys are per attempt (E-VIS-004)
//
// Every attempt writes its blobs under keys of its own (the HTTP layer adds a
// per-request nonce). That is what makes the cleanup above safe: it can only
// ever delete files this attempt wrote. With the deterministic key used
// before, two attempts of the same photo shared one key, and the cleanup of a
// failed attempt deleted the file a committed row of the OTHER attempt
// pointed at — measured in dev against the real API and Firebird
// (docs/evidencia/visitas.md, E-VIS-004).
//
// # Idempotency, including the case with a photo
//
// Before writing anything, the service asks what the server already has: does
// this visita exist, which of these image ids are already attached to it, and
// is each attached photo's file still on disk? That answer drives everything:
//
//   - Visita exists and every image id is attached WITH its file → nothing is
//     written at all. The existing visita is returned.
//   - Visita exists and some image id is new → only the new photos are stored
//     and attached to the EXISTING visita.
//   - An attached photo whose file is gone (E-VIS-004) → its blob is stored
//     again under this attempt's key and the row is pointed at it, in the same
//     transaction. A replay never answers success while a file is missing,
//     because the phone lets go of a visit on any 2xx. If the disk cannot
//     tell whether the file is there, the request fails before writing.
//   - Visita does not exist → the ordinary path; everything is new.
//
// A concurrent duplicate request can still slip past the pre-flight read; the
// transaction absorbs it. domain.ErrVisitaYaExiste from Insert re-loads the
// existing visita and carries on; domain.ErrImagenYaExiste from InsertImagen
// and domain.ErrImagenStorageCambiado from a repair mean another attempt got
// there first, which is success, not failure. This attempt's blob is then
// referenced by no row, and is deleted after the commit.
func (s *Service) RegistrarVisitaConImagenes(
	ctx context.Context,
	in RegistrarVisitaInput,
	imgs []ImagenUploadInput,
	by uuid.UUID,
) (*domain.Visita, error) {
	if len(imgs) == 0 {
		return s.RegistrarVisita(ctx, in, by)
	}
	if s.imagenes == nil || s.storage == nil || s.tx == nil {
		return nil, errVisitasImagenesNoConfigurado
	}
	if err := detectDuplicateImagenIDs(imgs); err != nil {
		return nil, err
	}

	// now feeds the domain constructor and the images' audit only. It is
	// taken BEFORE the blobs and the transaction, so it must never become
	// MSP_VISITAS.UPDATED_AT: the repository stamps that one itself, inside
	// its transaction (spec §5.4.4-2, RCI:100).
	now := s.clock.Now()
	visita, err := domain.NewVisita(crearVisitaParams(in, by, now))
	if err != nil {
		return nil, err
	}
	s.contarFechaAtipica(ctx, visita, diaDelNegocio(now))

	existing, pendientes, err := s.planImagenes(ctx, in.ID, imgs)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		// Same id again: table 5.2.3 decides BEFORE any blob is written, so
		// a 422 visita_compromiso_distinto leaves nothing behind.
		existing, err = s.resolverReenvio(ctx, existing, visita)
		if err != nil {
			return nil, err
		}
	}
	if existing != nil && len(pendientes) == 0 {
		// Pure replay: the visita and every one of its photos are already
		// stored, files included. Nothing to write and, crucially, nothing to
		// clean up — but still worth announcing, since the phone retrying
		// here is the phone that never saw the original response.
		s.anunciarVisitaConfirmada()
		return existing, nil
	}

	stored, storedKeys, err := s.storeAllBlobs(ctx, pendientes)
	if err != nil {
		s.cleanupBlobs(ctx, storedKeys)
		return nil, err
	}

	result, sinReferencia, err := s.persistVisitaConImagenes(ctx, visita, existing, stored, in.ID, by, now)
	if err != nil {
		s.cleanupBlobs(ctx, storedKeys)
		return nil, err
	}
	// After the transaction has committed, never inside it.
	s.borrarClavesSinReferencia(ctx, in.ID, sinReferencia)
	s.anunciarVisitaConfirmada()
	return result, nil
}

// pendiente is an upload the pre-flight read decided must be stored. When
// actual is non-nil the photo is already attached but its file is gone
// (E-VIS-004): the upload repairs that row instead of inserting a new one.
type pendiente struct {
	ImagenUploadInput

	actual *domain.Imagen
}

// planImagenes performs the pre-flight read described in
// RegistrarVisitaConImagenes' doc comment. It returns the already-stored
// visita (nil when this is a first attempt) and the uploads that must be
// stored: the genuinely new ones and the attached ones whose file is missing.
// An error from the disk check aborts the request before anything is written.
func (s *Service) planImagenes(
	ctx context.Context, visitaID uuid.UUID, imgs []ImagenUploadInput,
) (*domain.Visita, []pendiente, error) {
	existing, err := s.repo.FindByID(ctx, visitaID)
	if err != nil {
		if errors.Is(err, domain.ErrVisitaNoEncontrada) {
			todas := make([]pendiente, 0, len(imgs))
			for _, img := range imgs {
				todas = append(todas, pendiente{ImagenUploadInput: img})
			}
			return nil, todas, nil
		}
		return nil, nil, err
	}

	attached, err := s.imagenes.ListImagenes(ctx, visitaID)
	if err != nil {
		return nil, nil, err
	}
	yaEstan := make(map[uuid.UUID]*domain.Imagen, len(attached))
	for _, img := range attached {
		yaEstan[img.ID()] = img
	}

	pendientes := make([]pendiente, 0, len(imgs))
	for _, img := range imgs {
		actual, adjunta := yaEstan[img.ImagenID]
		if !adjunta {
			pendientes = append(pendientes, pendiente{ImagenUploadInput: img})
			continue
		}
		hay, err := s.storage.Exists(ctx, actual.Storage().Key())
		if err != nil {
			return nil, nil, err
		}
		if hay {
			continue
		}
		pendientes = append(pendientes, pendiente{ImagenUploadInput: img, actual: actual})
	}
	return existing, pendientes, nil
}

// storedImagen is an upload after its blob has landed on disk, carrying the
// validated storage VO the domain needs to attach it (or, with actual set,
// to repair the row whose file went missing).
type storedImagen struct {
	ImagenID    uuid.UUID
	Storage     domain.ImagenStorage
	Mime        string
	SizeBytes   int64
	Descripcion *string
	actual      *domain.Imagen
}

// storeAllBlobs writes every pending blob to the storage provider, returning
// the materialized uploads plus the keys actually written — the second value
// is what the caller hands to cleanupBlobs on any later failure. On error it
// still returns the keys written so far, so a partial run is fully cleaned.
func (s *Service) storeAllBlobs(
	ctx context.Context, imgs []pendiente,
) ([]storedImagen, []string, error) {
	stored := make([]storedImagen, 0, len(imgs))
	keys := make([]string, 0, len(imgs))
	for _, in := range imgs {
		storage, err := domain.NewImagenStorage(in.StorageKind, in.StorageKey)
		if err != nil {
			return stored, keys, err
		}
		// The MIME is checked here as well as in AdjuntarImagen so a
		// disallowed type never reaches the disk at all. Lower-cased first,
		// exactly as the domain does, so the two checks agree on a client
		// that shouts "IMAGE/JPEG".
		mime := strings.ToLower(in.Mime)
		if !domain.IsAllowedMime(mime) {
			return stored, keys, domain.ErrImagenMimeNoPermitido
		}
		if err := s.storage.Store(ctx, storage.Key(), mime, in.SizeBytes, in.Body); err != nil {
			return stored, keys, err
		}
		keys = append(keys, storage.Key())
		stored = append(stored, storedImagen{
			ImagenID:    in.ImagenID,
			Storage:     storage,
			Mime:        mime,
			SizeBytes:   in.SizeBytes,
			Descripcion: in.Descripcion,
			actual:      in.actual,
		})
	}
	return stored, keys, nil
}

// cleanupBlobs best-effort deletes every key written by this call. Delete is
// idempotent by contract, so a key that never made it to disk is harmless.
// Errors are swallowed on purpose: the caller is already returning a failure
// and a cleanup error must not replace it.
//
// It is safe only because every key it receives was written by THIS attempt
// under a key no other attempt uses (the per-request nonce, E-VIS-004). With
// a key shared between attempts it deleted files of committed rows.
//
// # Why the context is detached
//
// The most common reason to be here is that the request was cancelled or
// timed out — and on THAT context every Delete would return immediately
// without deleting anything, leaving exactly the orphans this function
// exists to prevent. context.WithoutCancel keeps the values (tracing,
// the ambient transaction) and drops the cancellation.
//
// # The window this does NOT close
//
// Blobs are written BEFORE the transaction opens, because a Firebird
// transaction cannot enclose a filesystem write. If the process dies between
// storeAllBlobs and the commit — a panic, a kill, the machine losing power —
// nothing runs this function and the blobs stay on disk with no row pointing
// at them. That window is inherent to writing to two stores without a
// distributed transaction; it cannot be closed here, only swept later.
//
// It is a leak of disk space, never of correctness: an orphan is unreachable
// (nothing references its key). Since keys are per attempt, a retry adds a
// new file instead of overwriting the old one, so these orphans accumulate
// until a janitor lists STORAGE_DIR/visitas/ and deletes keys absent from
// MSP_VISITAS_IMAGENES — not more logic in this path.
func (s *Service) cleanupBlobs(ctx context.Context, keys []string) {
	ctx = context.WithoutCancel(ctx)
	for _, k := range keys {
		_ = s.storage.Delete(ctx, k)
	}
}

// claveCandidata is a key that may be referenced by no row once the
// transaction commits: this attempt's own key when another attempt won the
// photo, or the old key of a repaired row.
type claveCandidata struct {
	imagenID uuid.UUID
	key      string
}

// borrarClavesSinReferencia runs AFTER the commit and deletes each candidate
// key that the photo's row does not point at (E-VIS-004). The row is re-read
// first, so a key that a committed row still names is never deleted, whoever
// built it. A failed read or delete is logged and left for the janitor: the
// request already succeeded and a leftover file is never a correctness
// problem, while a wrong delete would be.
func (s *Service) borrarClavesSinReferencia(ctx context.Context, visitaID uuid.UUID, candidatas []claveCandidata) {
	if len(candidatas) == 0 {
		return
	}
	ctx = context.WithoutCancel(ctx)
	for _, c := range candidatas {
		fila, err := s.imagenes.FindImagenDeVisita(ctx, visitaID, c.imagenID)
		if err != nil {
			s.logger().WarnContext(ctx, "visitas.huerfano_no_verificado",
				"visita_id", visitaID.String(), "imagen_id", c.imagenID.String(), "storage_key", c.key, "error", err)
			continue
		}
		if fila.Storage().Key() == c.key {
			continue
		}
		if err := s.storage.Delete(ctx, c.key); err != nil {
			s.logger().WarnContext(ctx, "visitas.huerfano_no_borrado",
				"visita_id", visitaID.String(), "imagen_id", c.imagenID.String(), "storage_key", c.key, "error", err)
		}
	}
}

// persistVisitaConImagenes runs the atomic write. When existing is non-nil
// the visita row is already there and only the new or repaired images are
// written; otherwise the visita is inserted first and the images hang off it.
// It also returns the keys that may be left without a row once the
// transaction commits (see borrarClavesSinReferencia).
func (s *Service) persistVisitaConImagenes(
	ctx context.Context,
	visita *domain.Visita,
	existing *domain.Visita,
	imgs []storedImagen,
	visitaID uuid.UUID,
	by uuid.UUID,
	now time.Time,
) (*domain.Visita, []claveCandidata, error) {
	target := existing
	var candidatas []claveCandidata
	err := s.runInTx(ctx, func(ctx context.Context) error {
		candidatas = nil // a retried closure starts clean
		if target == nil {
			inserted, err := s.insertOrLoadVisita(ctx, visita, visitaID)
			if err != nil {
				return err
			}
			target = inserted
		}
		c, err := s.attachAllImagenes(ctx, target, imgs, by, now)
		candidatas = c
		return err
	})
	if err != nil {
		return nil, nil, err
	}
	return target, candidatas, nil
}

// insertOrLoadVisita inserts the visita, or — when a concurrent identical
// request beat this one to it between the pre-flight read and here — loads
// the row that request committed, resolved through the reenvío table. Either
// way the caller gets the aggregate the images must hang off.
func (s *Service) insertOrLoadVisita(
	ctx context.Context, visita *domain.Visita, visitaID uuid.UUID,
) (*domain.Visita, error) {
	err := s.repo.Insert(ctx, visita)
	if err == nil {
		return visita, nil
	}
	if !errors.Is(err, domain.ErrVisitaYaExiste) {
		return nil, err
	}
	existing, err := s.repo.FindByID(ctx, visitaID)
	if err != nil {
		return nil, err
	}
	// The concurrent request may have carried a different compromiso: the
	// same table 5.2.3 applies here, inside this transaction, so a 422 rolls
	// back the images of this attempt too.
	return s.resolverReenvio(ctx, existing, visita)
}

// attachAllImagenes validates each stored upload through the aggregate root
// and persists it inside the surrounding transaction. Any error rolls the
// whole write back. It returns the keys that may end up referenced by no row
// once the transaction commits.
//
// domain.ErrImagenYaExiste is absorbed: it means a concurrent attempt already
// inserted that exact imagen id, which is the outcome we wanted anyway.
func (s *Service) attachAllImagenes(
	ctx context.Context, v *domain.Visita, imgs []storedImagen, by uuid.UUID, now time.Time,
) ([]claveCandidata, error) {
	var candidatas []claveCandidata
	for _, p := range imgs {
		if p.actual != nil {
			c, err := s.repararImagen(ctx, v.ID(), p, by, now)
			if err != nil {
				return nil, err
			}
			candidatas = append(candidatas, c)
			continue
		}
		img, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
			ID:          p.ImagenID,
			Storage:     p.Storage,
			Mime:        p.Mime,
			SizeBytes:   p.SizeBytes,
			Descripcion: p.Descripcion,
			By:          by,
			Now:         now,
		})
		if err != nil {
			return nil, err
		}
		if err := s.imagenes.InsertImagen(ctx, v.ID(), img); err != nil {
			if errors.Is(err, domain.ErrImagenYaExiste) {
				candidatas = append(candidatas, claveCandidata{imagenID: p.ImagenID, key: p.Storage.Key()})
				continue
			}
			return nil, err
		}
	}
	return candidatas, nil
}

// repararImagen points an attached photo whose file went missing at the blob
// this attempt just stored (E-VIS-004). The UPDATE only applies while the row
// still names the key the pre-flight read saw; when another attempt repaired
// it first, domain.ErrImagenStorageCambiado is absorbed like ErrImagenYaExiste.
// Either way the returned candidate is the key that ends up unreferenced: the
// old one when this repair applied, this attempt's own when it lost.
func (s *Service) repararImagen(
	ctx context.Context, visitaID uuid.UUID, p storedImagen, by uuid.UUID, now time.Time,
) (claveCandidata, error) {
	claveAnterior := p.actual.Storage().Key()
	// The pre-flight read's entity is never mutated: a rolled-back attempt
	// must not leave it pointing at a key that was deleted again.
	aud := p.actual.Audit()
	repuesta := domain.HydrateImagen(domain.HydrateImagenParams{
		ID:          p.actual.ID(),
		Storage:     p.actual.Storage(),
		Mime:        p.actual.Mime(),
		SizeBytes:   p.actual.SizeBytes(),
		Descripcion: p.actual.Descripcion(),
		CreatedAt:   aud.CreatedAt(),
		UpdatedAt:   aud.UpdatedAt(),
		CreatedBy:   aud.CreatedBy(),
		UpdatedBy:   aud.UpdatedBy(),
	})
	if err := repuesta.ReponerArchivo(domain.ReponerArchivoParams{
		Storage:   p.Storage,
		Mime:      p.Mime,
		SizeBytes: p.SizeBytes,
		By:        by,
		Now:       now,
	}); err != nil {
		return claveCandidata{}, err
	}
	err := s.imagenes.ReemplazarStorageImagen(ctx, visitaID, repuesta, claveAnterior)
	if errors.Is(err, domain.ErrImagenStorageCambiado) {
		return claveCandidata{imagenID: p.ImagenID, key: p.Storage.Key()}, nil
	}
	if err != nil {
		return claveCandidata{}, err
	}
	return claveCandidata{imagenID: p.ImagenID, key: claveAnterior}, nil
}

// detectDuplicateImagenIDs rejects a request carrying the same imagen id
// twice. Collapsing them silently would hide a bug in the uploader, and
// storing them twice would mean two rows pointing at one blob.
func detectDuplicateImagenIDs(imgs []ImagenUploadInput) error {
	if len(imgs) < 2 {
		return nil
	}
	seen := make(map[uuid.UUID]struct{}, len(imgs))
	for _, img := range imgs {
		if img.ImagenID == uuid.Nil {
			continue
		}
		if _, dup := seen[img.ImagenID]; dup {
			return domain.ErrImagenIDDuplicado
		}
		seen[img.ImagenID] = struct{}{}
	}
	return nil
}
