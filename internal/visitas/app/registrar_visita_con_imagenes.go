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
// disk first and the transaction follows. If the closure fails, the
// transaction rolled back for certain and every blob this call wrote is
// deleted again. If the COMMIT itself returns an error, nothing is deleted:
// the rows may have landed, or may still land (E-VIS-030, measured); the
// blobs stay and are logged as possible orphans.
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
		var incierto *commitInciertoError
		if errors.As(err, &incierto) {
			// E-VIS-027 / E-VIS-030: the COMMIT may have landed, now or
			// seconds from now. Nothing is deleted; every key is logged.
			s.conservarTrasCommitIncierto(ctx, in.ID, stored, err)
		} else {
			// fn failed: the transaction rolled back for certain.
			s.cleanupBlobs(ctx, storedKeys)
		}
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

// conservarTrasCommitIncierto is what happens to this attempt's blobs when
// the transaction's COMMIT returned an error (E-VIS-030): NOTHING is deleted.
// Each key is logged as a possible orphan and counted.
//
// # Why not re-read and delete what is unreferenced (T4b, E-VIS-027)
//
// The gate before E-VIS-030 MEASURED, on disposable Firebird 4 and 5.0.3
// (2026-10-19), that:
//
//   - a COMMIT can land and still come back as `firebird: commit: EOF`;
//   - "COMMIT lost" and "COMMIT done" cannot be told apart from here;
//   - a COMMIT that lands 2 s late is invisible to a re-read that runs right
//     away: the new visita reads as absent, T4b deleted its files, and the
//     rows appeared afterwards pointing at nothing. The repair-in-flight
//     variant is the same window: the re-read still sees the OLD key, the
//     new key reads as orphaned and is deleted, then the repair lands on it.
//
// No re-read can close that window, because no re-read can know how late a
// COMMIT may still land. A kept file costs disk; a wrong delete loses a photo
// the phone may already have let go of. So, only on this path, keep all.
//
// # What it leaves behind
//
// When the COMMIT really did not land, the files stay with no row naming
// them. There is no visitas janitor; the only record is the WARN
// visitas.blob_conservado_commit_incierto (visita_id, imagen_id, storage_key,
// conservados_total, error) — one line per key — and
// [Service.BlobsConservadosPorCommitIncierto]. A janitor, when one exists,
// takes keys from there and deletes those that MSP_VISITAS_IMAGENES does not
// name after a safe delay. An error from fn (the closure) does not come here:
// that transaction rolled back for certain and cleanupBlobs deletes as before.
//
// The old key of a repaired row is not touched here either: it is only
// swept after a successful COMMIT (borrarClavesSinReferencia).
func (s *Service) conservarTrasCommitIncierto(
	ctx context.Context, visitaID uuid.UUID, stored []storedImagen, commitErr error,
) {
	ctx = context.WithoutCancel(ctx)
	for _, p := range stored {
		total := s.conservados.Add(1)
		s.logger().WarnContext(ctx, "visitas.blob_conservado_commit_incierto",
			"evidencia", "E-VIS-030",
			"visita_id", visitaID.String(),
			"imagen_id", p.ImagenID.String(),
			"storage_key", p.Storage.Key(),
			"conservados_total", total,
			"error", commitErr)
	}
}

// veredictoClave is what a re-read says about one candidate key.
type veredictoClave int

const (
	// claveSinVeredicto: the read failed or found no row — don't know.
	claveSinVeredicto veredictoClave = iota
	// claveNombrada: the photo's row names this key; it must stay.
	claveNombrada
	// claveHuerfana: the photo's row exists and names ANOTHER key.
	claveHuerfana
)

// filaDeLaClave is the ONE criterion for "does a row name this key?" used by
// the post-commit sweep (E-VIS-004). Since E-VIS-030 it is NOT used after an
// uncertain COMMIT: there nothing is deleted at all. A key is orphaned only when the photo's own row exists and
// names a different key; keys embed the imagen id, which is the primary key,
// so no other row can name it.
func (s *Service) filaDeLaClave(ctx context.Context, visitaID uuid.UUID, c claveCandidata) (veredictoClave, error) {
	fila, err := s.imagenes.FindImagenDeVisita(ctx, visitaID, c.imagenID)
	if err != nil {
		return claveSinVeredicto, err
	}
	if fila.Storage().Key() == c.key {
		return claveNombrada, nil
	}
	return claveHuerfana, nil
}

// borrarSiOtraFilaLaReemplaza deletes c.key only on a claveHuerfana verdict
// and logs everything it leaves behind for lack of one.
func (s *Service) borrarSiOtraFilaLaReemplaza(ctx context.Context, visitaID uuid.UUID, c claveCandidata) {
	v, err := s.filaDeLaClave(ctx, visitaID, c)
	switch v {
	case claveNombrada:
		return
	case claveSinVeredicto:
		s.logger().WarnContext(ctx, "visitas.huerfano_no_verificado",
			"visita_id", visitaID.String(), "imagen_id", c.imagenID.String(), "storage_key", c.key, "error", err)
		return
	case claveHuerfana:
	}
	if err := s.storage.Delete(ctx, c.key); err != nil {
		s.logger().WarnContext(ctx, "visitas.huerfano_no_borrado",
			"visita_id", visitaID.String(), "imagen_id", c.imagenID.String(), "storage_key", c.key, "error", err)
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
		s.borrarSiOtraFilaLaReemplaza(ctx, visitaID, c)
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
	var target *domain.Visita
	var candidatas []claveCandidata
	err := s.runInTx(ctx, func(ctx context.Context) error {
		// A retried closure starts clean (E-VIS-056: the transaction owner
		// rolls an attempt back and runs it again when its UPDATED_AT stamp
		// got old). Each attempt works on copies, so the photos of a
		// rolled-back attempt are not attached twice and its insert is
		// redone instead of assumed.
		candidatas = nil
		if existing != nil {
			target = existing.Copia()
		} else {
			inserted, err := s.insertOrLoadVisita(ctx, visita.Copia(), visitaID)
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
// domain.ErrImagenYaExiste is absorbed only when the colliding row is a photo
// of THIS visita (a concurrent attempt inserted that exact imagen id, which is
// the outcome we wanted anyway). When it belongs to another visita the request
// fails with domain.ErrImagenIDDeOtraVisita (E-VIS-051).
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
			if !errors.Is(err, domain.ErrImagenYaExiste) {
				return nil, err
			}
			if err := s.exigirImagenDeEstaVisita(ctx, v.ID(), p.ImagenID); err != nil {
				return nil, err
			}
			candidatas = append(candidatas, claveCandidata{imagenID: p.ImagenID, key: p.Storage.Key()})
		}
	}
	return candidatas, nil
}

// exigirImagenDeEstaVisita decides what a PK collision on InsertImagen means
// (E-VIS-051). The PK of MSP_VISITAS_IMAGENES is ID alone, so the row that
// won may belong to THIS visita (a concurrent retry got there first: absorb,
// as before) or to ANOTHER visita (a reused imagen id: absorbing it answered
// 2xx without the photo and the phone let go of it). It re-reads inside the
// transaction (READ COMMITTED). The colliding row is NOT always committed:
// in a deadlock over crossed order (V1{P,Q}, V2{Q,P}) Firebird reports to the
// victim, after ~10 s, a PK violation against a row the other transaction has
// not committed (E-VIS-052, measured on FB 5.0.3). That is harmless here: the
// re-read does not see it in this visita and the victim gets 422 with the
// request in custody. Not found in this visita →
// domain.ErrImagenIDDeOtraVisita; any other read error is returned as is.
// Both are errors of fn: the transaction rolls back for certain and this
// attempt's blobs are cleaned as usual (E-VIS-030 only keeps them after a
// COMMIT error).
func (s *Service) exigirImagenDeEstaVisita(ctx context.Context, visitaID, imagenID uuid.UUID) error {
	_, err := s.imagenes.FindImagenDeVisita(ctx, visitaID, imagenID)
	if errors.Is(err, domain.ErrImagenNoEncontrada) {
		return domain.ErrImagenIDDeOtraVisita
	}
	return err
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
