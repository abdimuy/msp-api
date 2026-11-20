//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package app_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"maps"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Hand-written fakes (mockery/gomock are forbidden in this repo) ─────────

// fakeImagenesRepo is an in-memory stand-in for
// outbound.VisitasImagenesRepo. It records what it was asked to insert so a
// test can assert on the exact rows, and can be made to fail on demand.
type fakeImagenesRepo struct {
	porVisita map[uuid.UUID][]*domain.Imagen

	insertErr  error
	findIDsErr error
	// ocultarEnLecturaPrevia makes FindImagenIDs and ListImagenes answer
	// "nothing attached" while InsertImagen still collides — the shape of a
	// concurrent request that commits between this one's pre-flight read and
	// its insert. FindImagenDeVisita (the post-commit check) still sees rows.
	ocultarEnLecturaPrevia bool

	// reemplazarErr makes ReemplazarStorageImagen fail with this error
	// without touching the row.
	reemplazarErr   error
	reemplazarCalls int

	// findImagenErr makes FindImagenDeVisita fail — the post-commit re-read
	// of borrarClavesSinReferencia (E-VIS-004).
	findImagenErr error

	// listErr / listNil shape ListImagenes: a failing read, and a repo that
	// answers (nil, nil) for "no photos".
	listErr error
	listNil bool

	insertCalls  int
	findIDsCalls int
	listCalls    int
}

func newFakeImagenesRepo() *fakeImagenesRepo {
	return &fakeImagenesRepo{porVisita: make(map[uuid.UUID][]*domain.Imagen)}
}

func (r *fakeImagenesRepo) InsertImagen(_ context.Context, visitaID uuid.UUID, img *domain.Imagen) error {
	r.insertCalls++
	if r.insertErr != nil {
		return r.insertErr
	}
	// La PK de MSP_VISITAS_IMAGENES es ID sola (000063): el choque es contra
	// la foto de CUALQUIER visita, no solo de esta (E-VIS-051).
	for _, fotos := range r.porVisita {
		for _, existing := range fotos {
			if existing.ID() == img.ID() {
				return domain.ErrImagenYaExiste
			}
		}
	}
	r.porVisita[visitaID] = append(r.porVisita[visitaID], img)
	return nil
}

func (r *fakeImagenesRepo) FindImagenIDs(_ context.Context, visitaID uuid.UUID) ([]uuid.UUID, error) {
	r.findIDsCalls++
	if r.findIDsErr != nil {
		return nil, r.findIDsErr
	}
	if r.ocultarEnLecturaPrevia {
		return nil, nil
	}
	out := make([]uuid.UUID, 0, len(r.porVisita[visitaID]))
	for _, img := range r.porVisita[visitaID] {
		out = append(out, img.ID())
	}
	return out, nil
}

func (r *fakeImagenesRepo) ListImagenes(_ context.Context, visitaID uuid.UUID) ([]*domain.Imagen, error) {
	r.listCalls++
	if r.listErr != nil {
		return nil, r.listErr
	}
	if r.listNil || r.ocultarEnLecturaPrevia {
		return nil, nil
	}
	return append([]*domain.Imagen{}, r.porVisita[visitaID]...), nil
}

// ReemplazarStorageImagen replica el UPDATE condicionado del repo real
// (E-VIS-004): reemplaza la fila solo si sigue apuntando a claveAnterior.
func (r *fakeImagenesRepo) ReemplazarStorageImagen(
	_ context.Context, visitaID uuid.UUID, img *domain.Imagen, claveAnterior string,
) error {
	r.reemplazarCalls++
	if r.reemplazarErr != nil {
		return r.reemplazarErr
	}
	for i, existing := range r.porVisita[visitaID] {
		if existing.ID() == img.ID() && existing.Storage().Key() == claveAnterior {
			r.porVisita[visitaID][i] = img
			return nil
		}
	}
	return domain.ErrImagenStorageCambiado
}

// FindImagenDeVisita replica el WHERE ID = ? AND VISITA_ID = ? del repo real.
func (r *fakeImagenesRepo) FindImagenDeVisita(_ context.Context, visitaID, imagenID uuid.UUID) (*domain.Imagen, error) {
	if r.findImagenErr != nil {
		return nil, r.findImagenErr
	}
	for _, img := range r.porVisita[visitaID] {
		if img.ID() == imagenID {
			return img, nil
		}
	}
	return nil, domain.ErrImagenNoEncontrada
}

func (r *fakeImagenesRepo) count(visitaID uuid.UUID) int { return len(r.porVisita[visitaID]) }

// fakeStorage is an in-memory blob store that records every Store and Delete
// so a test can prove no blob was orphaned or wrongly removed.
type fakeStorage struct {
	blobs map[string][]byte

	// existsErr makes Exists fail — a stat that fails for a reason other
	// than "not there" (permissions, disk).
	existsErr error

	storeCalls  int
	deleteCalls int
	existsCalls int
	deletedKeys []string
}

func newFakeStorage() *fakeStorage {
	return &fakeStorage{blobs: make(map[string][]byte)}
}

func (s *fakeStorage) Store(_ context.Context, key, _ string, _ int64, body io.Reader) error {
	s.storeCalls++
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	s.blobs[key] = data
	return nil
}

func (s *fakeStorage) Get(_ context.Context, key string) (outbound.StorageObject, error) {
	data, ok := s.blobs[key]
	if !ok {
		return outbound.StorageObject{}, errNotFoundBlob
	}
	return outbound.StorageObject{
		Body:      io.NopCloser(bytes.NewReader(data)),
		SizeBytes: int64(len(data)),
	}, nil
}

func (s *fakeStorage) Delete(_ context.Context, key string) error {
	s.deleteCalls++
	s.deletedKeys = append(s.deletedKeys, key)
	delete(s.blobs, key)
	return nil
}

func (s *fakeStorage) Exists(_ context.Context, key string) (bool, error) {
	s.existsCalls++
	if s.existsErr != nil {
		return false, s.existsErr
	}
	_, ok := s.blobs[key]
	return ok, nil
}

func (s *fakeStorage) keys() []string { return slices.Sorted(maps.Keys(s.blobs)) }

var errNotFoundBlob = errors.New("fake storage: blob not found")

// fakeTxRunner runs the closure in-process with a REAL rollback over the
// in-memory repos: whatever the closure wrote is undone when the
// transaction does not commit (the closure failed, or failAfterFn makes the
// commit fail). calls lets a test prove the transaction was entered.
//
// ambiguo models the commit whose outcome the client never learned
// (E-VIS-027): with failAfterFn set, the rows STAY — the COMMIT did land —
// and the error still comes back.
type fakeTxRunner struct {
	calls int
	// failAfterFn, when set, returns this error after fn succeeds — the shape
	// of a commit that fails, which is the nastiest rollback case.
	failAfterFn error
	ambiguo     bool
	// antesDeVolver, when set, runs right before RunInTx returns a commit
	// error — the moment after which the service re-reads.
	antesDeVolver func()
	// tardio models the late COMMIT the gate MEASURED on Firebird (E-VIS-030):
	// with failAfterFn set, the rows are NOT visible when the error comes back
	// (a re-read sees them absent) and land afterwards, when the test calls
	// aterrizar.
	tardio    bool
	aterrizar func()

	repo    *fakeVisitasRepo
	imgRepo *fakeImagenesRepo
}

func (r *fakeTxRunner) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	r.calls++
	restaurar := r.instantanea()
	if err := fn(ctx); err != nil {
		restaurar()
		return err
	}
	if r.failAfterFn != nil && r.tardio {
		r.aterrizar = r.instantanea() // the committed state, re-applied later
		restaurar()
	}
	if r.failAfterFn != nil && !r.ambiguo && !r.tardio {
		restaurar()
	}
	if r.failAfterFn != nil && r.antesDeVolver != nil {
		r.antesDeVolver()
	}
	return r.failAfterFn
}

// instantanea copies the repos' state and returns the function that puts it
// back — the rollback of a transaction that did not commit.
func (r *fakeTxRunner) instantanea() func() {
	if r.repo == nil || r.imgRepo == nil {
		return func() {}
	}
	visitas := maps.Clone(r.repo.byID)
	imagenes := make(map[uuid.UUID][]*domain.Imagen, len(r.imgRepo.porVisita))
	for k, v := range r.imgRepo.porVisita {
		imagenes[k] = slices.Clone(v)
	}
	return func() {
		r.repo.byID = visitas
		r.imgRepo.porVisita = imagenes
	}
}

// ─── Builders ──────────────────────────────────────────────────────────────

type imagenesFixture struct {
	svc     *app.Service
	repo    *fakeVisitasRepo
	imgRepo *fakeImagenesRepo
	store   *fakeStorage
	tx      *fakeTxRunner
}

func newImagenesFixture(t *testing.T) imagenesFixture {
	t.Helper()
	repo := newFakeVisitasRepo()
	imgRepo := newFakeImagenesRepo()
	store := newFakeStorage()
	tx := &fakeTxRunner{repo: repo, imgRepo: imgRepo}
	svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgRepo, store, tx))
	return imagenesFixture{svc: svc, repo: repo, imgRepo: imgRepo, store: store, tx: tx}
}

func imagenesInput(id uuid.UUID) app.RegistrarVisitaInput {
	return app.RegistrarVisitaInput{
		ID:            id,
		Cobrador:      "Ramírez García, Jorge",
		CobradorID:    42,
		Fecha:         fixedNow.Add(-time.Hour),
		FormaCobroID:  87327,
		Lat:           19.432608,
		Lng:           -99.133209,
		TipoVisita:    string(domain.TipoVisitaNoSeEncontraba),
		ZonaClienteID: 7,
		ClienteID:     11486,
	}
}

// upload builds an ImagenUploadInput with the storage-key convention this
// module uses: "visitas/<visita_id>/<imagen_id><ext>".
func upload(visitaID, imagenID uuid.UUID, body string, opts ...func(*app.ImagenUploadInput)) app.ImagenUploadInput {
	in := app.ImagenUploadInput{
		ImagenID:    imagenID,
		StorageKind: domain.StorageKindFilesystem,
		StorageKey:  "visitas/" + visitaID.String() + "/" + imagenID.String() + ".jpg",
		Mime:        domain.MimeJPEG,
		SizeBytes:   int64(len(body)),
		Body:        strings.NewReader(body),
	}
	for _, o := range opts {
		o(&in)
	}
	return in
}

// ─── No images: the pre-existing path is untouched ─────────────────────────

func TestRegistrarVisitaConImagenes_SinImagenesDelegaEnRegistrarVisita(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()

	v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id), nil, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, id, v.ID())

	assert.Equal(t, 1, f.repo.insertCalls)
	assert.Equal(t, 0, f.store.storeCalls, "no blob work without images")
	assert.Equal(t, 0, f.tx.calls, "no transaction is needed without images")
	assert.Equal(t, 0, f.imgRepo.findIDsCalls, "no pre-flight read either")
}

func TestRegistrarVisitaConImagenes_SinImagenesSigueSiendoIdempotente(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	by := uuid.New()

	first, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id), nil, by)
	require.NoError(t, err)
	f.repo.insertErr = domain.ErrVisitaYaExiste

	second, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id), nil, by)
	require.NoError(t, err, "a replay answers success, not a conflict")
	assert.Equal(t, first.ID(), second.ID())
}

// ─── Happy paths: one and several images ───────────────────────────────────

func TestRegistrarVisitaConImagenes_UnaImagen(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	imgID := uuid.New()

	v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "JPEGBYTES")}, uuid.New())
	require.NoError(t, err)

	assert.Equal(t, id, v.ID())
	require.Len(t, v.Imagenes(), 1)
	assert.Equal(t, imgID, v.Imagenes()[0].ID())

	assert.Equal(t, 1, f.tx.calls, "the write ran inside a transaction")
	assert.Equal(t, 1, f.imgRepo.count(id))
	assert.Equal(t, []string{"visitas/" + id.String() + "/" + imgID.String() + ".jpg"}, f.store.keys())
	assert.Equal(t, "JPEGBYTES", string(f.store.blobs[f.store.keys()[0]]))
	assert.Equal(t, 0, f.store.deleteCalls, "nothing failed, so nothing is cleaned up")
}

func TestRegistrarVisitaConImagenes_VariasImagenes(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	ids := []uuid.UUID{uuid.New(), uuid.New(), uuid.New()}
	ups := make([]app.ImagenUploadInput, 0, len(ids))
	for i, imgID := range ids {
		ups = append(ups, upload(id, imgID, strings.Repeat("x", i+1)))
	}

	v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id), ups, uuid.New())
	require.NoError(t, err)

	require.Len(t, v.Imagenes(), 3)
	assert.Equal(t, 3, f.imgRepo.count(id))
	assert.Len(t, f.store.keys(), 3)
	assert.Equal(t, 1, f.tx.calls, "all three land in ONE transaction")
}

func TestRegistrarVisitaConImagenes_AceptaTodaLaWhitelist(t *testing.T) {
	t.Parallel()

	for _, mime := range []string{
		domain.MimeJPEG, domain.MimePNG, domain.MimeGIF, domain.MimeWebP, domain.MimePDF,
	} {
		t.Run(mime, func(t *testing.T) {
			t.Parallel()
			f := newImagenesFixture(t)
			id := uuid.New()
			imgID := uuid.New()
			up := upload(id, imgID, "data", func(u *app.ImagenUploadInput) { u.Mime = mime })

			v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
				[]app.ImagenUploadInput{up}, uuid.New())
			require.NoError(t, err)
			require.Len(t, v.Imagenes(), 1)
			assert.Equal(t, mime, v.Imagenes()[0].Mime())
		})
	}
}

func TestRegistrarVisitaConImagenes_NormalizaElMimeAMinusculas(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	up := upload(id, uuid.New(), "data", func(u *app.ImagenUploadInput) { u.Mime = "IMAGE/JPEG" })

	v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{up}, uuid.New())
	require.NoError(t, err, "the store-side check must lower-case exactly like the domain does")
	assert.Equal(t, "image/jpeg", v.Imagenes()[0].Mime())
}

func TestRegistrarVisitaConImagenes_GuardaLaDescripcion(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	desc := "puerta"
	up := upload(id, uuid.New(), "d", func(u *app.ImagenUploadInput) { u.Descripcion = &desc })

	v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{up}, uuid.New())
	require.NoError(t, err)
	require.NotNil(t, v.Imagenes()[0].Descripcion())
	assert.Equal(t, "puerta", *v.Imagenes()[0].Descripcion())
}

// ─── Idempotency WITH an image — the case the brief singles out ────────────

func TestRegistrarVisitaConImagenes_ReintentoIdenticoNoDuplicaNiHuerfana(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	imgID := uuid.New()
	by := uuid.New()
	key := "visitas/" + id.String() + "/" + imgID.String() + ".jpg"

	first, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO")}, by)
	require.NoError(t, err)
	require.Len(t, first.Imagenes(), 1)

	storeCallsAfterFirst := f.store.storeCalls

	// The phone never saw the 201 and sends the byte-identical request again.
	second, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO")}, by)
	require.NoError(t, err, "a replay must succeed, not conflict")

	assert.Equal(t, id, second.ID(), "same visita, not a second one")
	assert.Len(t, f.repo.byID, 1, "exactly one visita row")
	assert.Equal(t, 1, f.imgRepo.count(id), "exactly one imagen row — not duplicated")
	assert.Equal(t, 1, f.imgRepo.insertCalls, "the replay did not even attempt a second insert")

	assert.Equal(t, storeCallsAfterFirst, f.store.storeCalls,
		"the replay must not re-upload: the key is deterministic, so re-storing would "+
			"overwrite the live blob")
	assert.Equal(t, 0, f.store.deleteCalls,
		"and it must not delete anything either — that is how the blob would be orphaned")
	assert.Equal(t, []string{key}, f.store.keys(), "the one blob is still there")
	assert.Equal(t, "FOTO", string(f.store.blobs[key]), "with its original bytes")
	assert.Equal(t, 1, f.tx.calls,
		"and the replay opened no transaction at all — the pre-flight read answered everything")
}

func TestRegistrarVisitaConImagenes_DependenciasAMedioCablearTambienFallan(t *testing.T) {
	t.Parallel()

	// WithImagenes takes the three dependencies together so a half-wired
	// service cannot be built by accident — but nothing stops a caller
	// passing a nil among them, and each one alone must still be caught.
	// Anything else would let a request with photos run against a missing
	// storage or a missing transaction manager.
	repo := newFakeVisitasRepo()
	imgRepo := newFakeImagenesRepo()
	store := newFakeStorage()
	tx := &fakeTxRunner{}

	cases := map[string]app.Option{
		"sin repo de imágenes": app.WithImagenes(nil, store, tx),
		"sin storage":          app.WithImagenes(imgRepo, nil, tx),
		"sin transacción":      app.WithImagenes(imgRepo, store, nil),
	}
	for name, opt := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			svc := app.NewService(repo, &fakeClock{t: fixedNow}, opt)
			id := uuid.New()

			_, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
				[]app.ImagenUploadInput{upload(id, uuid.New(), "x")}, uuid.New())

			require.Error(t, err)
			assert.Contains(t, err.Error(), "visitas_imagenes_no_configurado")
		})
	}
}

func TestRegistrarVisitaConImagenes_ReintentoConFotoNuevaLaAdjuntaALaVisitaExistente(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	by := uuid.New()
	primera := uuid.New()

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, primera, "A")}, by)
	require.NoError(t, err)

	// The cobrador retried and this time the camera worked: same visita id,
	// the old photo plus a new one.
	segunda := uuid.New()
	v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, primera, "A"), upload(id, segunda, "B")}, by)
	require.NoError(t, err)

	assert.Equal(t, id, v.ID())
	assert.Len(t, f.repo.byID, 1, "still one visita")
	assert.Equal(t, 2, f.imgRepo.count(id), "the new photo landed; the old one was not duplicated")
	assert.Len(t, f.store.keys(), 2)
	assert.Equal(t, 0, f.store.deleteCalls)
}

func TestRegistrarVisitaConImagenes_CarreraConcurrenteSeAbsorbe(t *testing.T) {
	t.Parallel()

	// The pre-flight read says "not there", but between it and the INSERT a
	// concurrent identical request commits. Insert answers ErrVisitaYaExiste
	// and the service must load that row and carry on, not fail.
	f := newImagenesFixture(t)
	id := uuid.New()
	imgID := uuid.New()

	// Seed the row the way the "other" request would have, then make Insert
	// report the collision.
	seeded, err := domain.NewVisita(domain.CrearVisitaParams{
		ID: id, Cobrador: "Otro", ClienteID: 1, Fecha: fixedNow,
		TipoVisita: string(domain.TipoVisitaNoSeEncontraba), CreatedBy: uuid.New(), Now: fixedNow,
	})
	require.NoError(t, err)

	f.repo.findByIDErr = domain.ErrVisitaNoEncontrada // pre-flight read misses
	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "X")}, uuid.New())
	require.NoError(t, err)

	// Now the second, racing call: the row exists and Insert collides.
	f.repo.findByIDErr = nil
	f.repo.byID[id] = seeded
	f.repo.insertErr = domain.ErrVisitaYaExiste

	otra := uuid.New()
	v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, otra, "Y")}, uuid.New())
	require.NoError(t, err, "the collision is absorbed, not surfaced")
	assert.Equal(t, id, v.ID())
}

func TestRegistrarVisitaConImagenes_ImagenYaExisteEnElInsertSeAbsorbe(t *testing.T) {
	t.Parallel()

	// Same race, one level down: another attempt inserted this exact imagen
	// id first. That is the outcome we wanted, so it is success.
	f := newImagenesFixture(t)
	id := uuid.New()
	imgID := uuid.New()

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "A")}, uuid.New())
	require.NoError(t, err)

	// The pre-flight read reports nothing attached, so the service tries to
	// insert an imagen that is in fact already there.
	f.imgRepo.ocultarEnLecturaPrevia = true

	v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "A")}, uuid.New())
	require.NoError(t, err)
	assert.Equal(t, id, v.ID())
	assert.Equal(t, 1, f.imgRepo.count(id))
}

// ─── Rejections ────────────────────────────────────────────────────────────

func TestRegistrarVisitaConImagenes_RechazaMimeFueraDeLaWhitelist(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	up := upload(id, uuid.New(), "x", func(u *app.ImagenUploadInput) { u.Mime = "image/bmp" })

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{up}, uuid.New())
	require.ErrorIs(t, err, domain.ErrImagenMimeNoPermitido)

	assert.Empty(t, f.store.keys(), "a disallowed type must never reach the disk")
	assert.Empty(t, f.repo.byID, "and the visita must not be written either")
}

func TestRegistrarVisitaConImagenes_RechazaTipoVisitaFueraDelCatalogo(t *testing.T) {
	t.Parallel()

	// Task 7's rule survives the multipart path: the WRITE path validates the
	// closed catalogue, and it stays a distinguishable validation error.
	f := newImagenesFixture(t)
	id := uuid.New()
	in := imagenesInput(id)
	in.TipoVisita = "inventado por el cliente"

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), in,
		[]app.ImagenUploadInput{upload(id, uuid.New(), "x")}, uuid.New())
	require.ErrorIs(t, err, domain.ErrVisitaTipoInvalido)
	assert.Empty(t, f.store.keys(), "nothing is written when the visita itself is invalid")
}

func TestRegistrarVisitaConImagenes_RechazaIDsDeImagenDuplicados(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	imgID := uuid.New()

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "A"), upload(id, imgID, "B")}, uuid.New())
	require.ErrorIs(t, err, domain.ErrImagenIDDuplicado)
	assert.Empty(t, f.store.keys())
}

func TestRegistrarVisitaConImagenes_RechazaStorageKeyInsegura(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	up := upload(id, uuid.New(), "x", func(u *app.ImagenUploadInput) {
		u.StorageKey = "visitas/../../etc/passwd"
	})

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{up}, uuid.New())
	require.ErrorIs(t, err, domain.ErrImagenStorageKeyInvalida)
	assert.Empty(t, f.store.keys())
}

func TestRegistrarVisitaConImagenes_SinDependenciasCableadasEsErrorInterno(t *testing.T) {
	t.Parallel()

	// A Service built without WithImagenes still registers visits, but a
	// request carrying photos is a deployment problem, not a client one.
	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	id := uuid.New()

	_, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, uuid.New(), "x")}, uuid.New())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "visitas_imagenes_no_configurado")

	sinFoto, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id), nil, uuid.New())
	require.NoError(t, err, "the same service still handles a visita without photos")
	assert.Equal(t, id, sinFoto.ID())
}

// ─── Failure paths: nothing is left behind ─────────────────────────────────

func TestRegistrarVisitaConImagenes_FalloDeStorageLimpiaLoYaEscrito(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	first := uuid.New()
	second := uuid.New()

	// The first blob lands, the second fails.
	calls := 0
	failing := &failingSecondStore{inner: f.store, failOn: 2, calls: &calls}
	svc := app.NewService(f.repo, &fakeClock{t: fixedNow}, app.WithImagenes(f.imgRepo, failing, f.tx))

	_, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, first, "A"), upload(id, second, "B")}, uuid.New())
	require.Error(t, err)

	assert.Empty(t, f.store.keys(), "the blob that DID land was deleted again")
	assert.Empty(t, f.repo.byID, "and no visita row exists")
	assert.Equal(t, 0, f.tx.calls, "the transaction was never entered")
}

func TestRegistrarVisitaConImagenes_FalloDelRepoLimpiaLosBlobs(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	f.repo.insertErr = errBoom
	id := uuid.New()
	imgID := uuid.New()

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "A")}, uuid.New())
	require.ErrorIs(t, err, errBoom)

	assert.Empty(t, f.store.keys(), "no orphan blob survives a failed write")
	assert.Equal(t, 1, f.store.deleteCalls)
	assert.Equal(t,
		[]string{"visitas/" + id.String() + "/" + imgID.String() + ".jpg"},
		f.store.deletedKeys,
		"and it deleted exactly the key it had just written")
}

func TestRegistrarVisitaConImagenes_FalloAlInsertarLaImagenLimpiaLosBlobs(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	f.imgRepo.insertErr = errBoom
	id := uuid.New()

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, uuid.New(), "A")}, uuid.New())
	require.ErrorIs(t, err, errBoom)
	assert.Empty(t, f.store.keys())
}

func TestRegistrarVisitaConImagenes_EVIS030_FalloAlHacerCommitConservaLosBlobs(t *testing.T) {
	t.Parallel()

	// Every step inside the closure succeeded and the COMMIT itself failed —
	// here it rolled back for real, but the service cannot know that: the
	// gate MEASURED a COMMIT that landed and still returned an error, and one
	// that landed 2 s later (E-VIS-030). So nothing is deleted: the blob stays
	// as a possible orphan, logged, instead of risking a committed row without
	// its file. Before E-VIS-030 (and before T4b) this test asserted the blob
	// was gone.
	f := newImagenesFixture(t)
	f.tx.failAfterFn = errBoom
	id, imgID := uuid.New(), uuid.New()
	clave := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "A", conClave(clave))}, uuid.New())
	require.ErrorIs(t, err, errBoom)
	assert.Empty(t, f.repo.byID, "the rollback removed the visita")
	assert.Equal(t, 0, f.imgRepo.count(id), "and the imagen row")
	assert.Equal(t, []string{clave}, f.store.keys(), "E-VIS-030: con error de commit el blob se conserva")
	assert.Equal(t, 0, f.store.deleteCalls)
}

func TestRegistrarVisitaConImagenes_FalloDeLaLecturaPreviaNoEscribeNada(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	f.repo.findByIDErr = errBoom
	id := uuid.New()

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, uuid.New(), "A")}, uuid.New())
	require.ErrorIs(t, err, errBoom)
	assert.Equal(t, 0, f.store.storeCalls, "the pre-flight read runs before any blob work")
}

func TestRegistrarVisitaConImagenes_FalloAlListarImagenesExistentesNoEscribeNada(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id := uuid.New()
	by := uuid.New()
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, uuid.New(), "A")}, by)
	require.NoError(t, err)

	storeCalls := f.store.storeCalls
	f.imgRepo.listErr = errBoom

	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, uuid.New(), "B")}, by)
	require.ErrorIs(t, err, errBoom)
	assert.Equal(t, storeCalls, f.store.storeCalls, "no upload happens when the plan cannot be built")
}

// failingSecondStore wraps a storage provider and fails the Nth Store call,
// so a test can exercise a partial upload without hand-rolling a whole fake.
type failingSecondStore struct {
	inner  *fakeStorage
	failOn int
	calls  *int
}

func (s *failingSecondStore) Store(ctx context.Context, key, ct string, size int64, body io.Reader) error {
	*s.calls++
	if *s.calls == s.failOn {
		return errBoom
	}
	return s.inner.Store(ctx, key, ct, size, body)
}

func (s *failingSecondStore) Get(ctx context.Context, key string) (outbound.StorageObject, error) {
	return s.inner.Get(ctx, key)
}

func (s *failingSecondStore) Delete(ctx context.Context, key string) error {
	return s.inner.Delete(ctx, key)
}

func (s *failingSecondStore) Exists(ctx context.Context, key string) (bool, error) {
	return s.inner.Exists(ctx, key)
}

var errBoom = errors.New("boom")

// ─── E-VIS-004 (H11): medición del defecto de hoy ──────────────────────────

// evis004Tx runs a hook once, before the closure, so a test can interleave a
// second attempt exactly where the real one would land: after this attempt
// stored its blobs and before its transaction could finish. The hook's error,
// if any, is what this attempt's transaction returns (the closure never runs).
// That is the shape of a failure BEFORE this attempt's INSERT: the context
// expiring while BeginTx waits for a pool connection, or Firebird failing to
// start the transaction. It is NOT a wait on B's lock: in this order B has
// already committed before A opens its transaction, so there is no lock to
// wait on. The order where A holds an uncommitted INSERT while B waits on it
// is measured against real Firebird (E-VIS-004, medición d).
type evis004Tx struct {
	antes func(ctx context.Context) error
}

func (r *evis004Tx) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	if h := r.antes; h != nil {
		r.antes = nil
		if err := h(ctx); err != nil {
			return err
		}
	}
	return fn(ctx)
}

// evis004Store runs a hook once, on the Nth Store call, instead of storing:
// the hook interleaves the other attempt and returns the error this attempt's
// Store sees.
type evis004Store struct {
	inner   *fakeStorage
	enStore int
	antes   func() error
	n       int
}

func (s *evis004Store) Store(ctx context.Context, key, ct string, size int64, body io.Reader) error {
	s.n++
	if h := s.antes; h != nil && s.n == s.enStore {
		s.antes = nil
		return h()
	}
	return s.inner.Store(ctx, key, ct, size, body)
}

func (s *evis004Store) Get(ctx context.Context, key string) (outbound.StorageObject, error) {
	return s.inner.Get(ctx, key)
}

func (s *evis004Store) Delete(ctx context.Context, key string) error { return s.inner.Delete(ctx, key) }

func (s *evis004Store) Exists(ctx context.Context, key string) (bool, error) {
	return s.inner.Exists(ctx, key)
}

// TestRegistrarVisitaConImagenes_EVIS004_CleanupDeOtroIntentoBorraElBlobConfirmado
// MIDE E-VIS-004 (H11) en el servicio, con fallas inyectadas y sin base.
//
// Dos intentos de la MISMA visita y la MISMA foto. El intento A guarda su
// blob; antes de que A termine, el intento B (el reintento del teléfono)
// corre completo y confirma su fila apuntando a la clave K. Luego A falla
// por una causa que NO es la colisión (la colisión sola se absorbe:
// ErrVisitaYaExiste recarga y ErrImagenYaExiste se ignora, ver
// TestRegistrarVisitaConImagenes_CarreraConcurrenteSeAbsorbe), y su
// cleanupBlobs borra todo lo que escribió.
//
// Con la clave determinista de hoy, "lo que A escribió" ES K, el archivo de
// la fila confirmada de B: la fila queda apuntando a un archivo que no
// existe. Con claves distintas por intento (lo que hará el nonce de la
// capa HTTP, plan P1 Tarea 4) el mismo camino deja el archivo de B intacto,
// porque el servicio solo borra las claves que este intento escribió.
//
// Esta prueba documenta el contrato del servicio con claves que vienen de
// afuera: cleanupBlobs borra lo que el intento escribió, y por eso la
// seguridad depende de que la clave sea por intento. La prueba que se pone
// roja al quitar el nonce es la de la capa HTTP:
// TestHTTP_CrearVisita_Multipart_EVIS004_IntentoFallidoNoBorraElBlobConfirmado.
// La fila "control: A no falla, misma clave" además guarda la relectura de
// borrarClavesSinReferencia: después del commit no se borra una clave que la
// fila confirmada todavía nombra, aunque el intento la haya escrito.
func TestRegistrarVisitaConImagenes_EVIS004_CleanupDeOtroIntentoBorraElBlobConfirmado(t *testing.T) {
	t.Parallel()

	type causa int
	const (
		ninguna causa = iota
		ctxVencidoEsperandoPool
		errorDeFirebirdAntesDelInsert
		storeFallaEnImagenPosterior
	)
	cases := []struct {
		name          string
		causa         causa
		claveDistinta bool
		// wantBlobDeB: ¿sigue el archivo al que apunta la fila confirmada?
		// false = el defecto E-VIS-004 se reproduce.
		wantBlobDeB bool
	}{
		{"control: A no falla, misma clave", ninguna, false, true},
		{"A vence esperando conexión del pool, misma clave", ctxVencidoEsperandoPool, false, false},
		{"A recibe un error de firebird antes del insert, misma clave", errorDeFirebirdAntesDelInsert, false, false},
		{"A falla al guardar una foto posterior, misma clave", storeFallaEnImagenPosterior, false, false},
		{"control: A vence esperando conexión del pool, clave distinta", ctxVencidoEsperandoPool, true, true},
		{"control: A falla al guardar una foto posterior, clave distinta", storeFallaEnImagenPosterior, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			repo := newFakeVisitasRepo()
			imgRepo := newFakeImagenesRepo()
			inner := newFakeStorage()
			tx := &evis004Tx{}
			store := &evis004Store{inner: inner}
			svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgRepo, store, tx))

			id, img1, img2 := uuid.New(), uuid.New(), uuid.New()
			claveK := "visitas/" + id.String() + "/" + img1.String() + ".jpg"
			claveA := claveK
			if tc.claveDistinta {
				claveA = "visitas/" + id.String() + "/" + img1.String() + "-0123456789abcdef.jpg"
			}
			withKey := func(k string) func(*app.ImagenUploadInput) {
				return func(u *app.ImagenUploadInput) { u.StorageKey = k }
			}

			// Intento B: el reintento que corre completo y confirma con clave K.
			var errB error
			correB := func() {
				_, errB = svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
					[]app.ImagenUploadInput{upload(id, img1, "FOTO-B", withKey(claveK))}, uuid.New())
				// Desde aquí la fila existe: un Insert posterior colisiona,
				// como el PK real de MSP_VISITAS.
				repo.insertErr = domain.ErrVisitaYaExiste
			}

			ctxA, cancelA := context.WithCancel(context.Background())
			defer cancelA()
			errFirebird := errors.New("firebird: error al abrir la transacción")
			upsA := []app.ImagenUploadInput{upload(id, img1, "FOTO-A", withKey(claveA))}

			switch tc.causa {
			case ninguna:
				tx.antes = func(context.Context) error { correB(); return nil }
			case ctxVencidoEsperandoPool:
				tx.antes = func(ctx context.Context) error { correB(); cancelA(); return ctx.Err() }
			case errorDeFirebirdAntesDelInsert:
				tx.antes = func(context.Context) error { correB(); return errFirebird }
			case storeFallaEnImagenPosterior:
				upsA = append(upsA, upload(id, img2, "FOTO-A2"))
				store.enStore = 2
				store.antes = func() error { correB(); return errBoom }
			}

			_, errA := svc.RegistrarVisitaConImagenes(ctxA, imagenesInput(id), upsA, uuid.New())

			require.NoError(t, errB, "B confirma")
			if tc.causa == ninguna {
				require.NoError(t, errA, "sin falla inyectada, la colisión se absorbe")
			} else {
				require.Error(t, errA, "A falla por la causa inyectada")
			}

			require.Equal(t, 1, imgRepo.count(id), "una sola fila de imagen, la de B")
			claveConfirmada := imgRepo.porVisita[id][0].Storage().Key()
			require.Equal(t, claveK, claveConfirmada, "la fila confirmada es la de B")

			_, sigue := inner.blobs[claveConfirmada]
			t.Logf("E-VIS-004 causa=%d claveA=%s claveConfirmada=%s borradas=%v blobDeBSigue=%v",
				tc.causa, claveA, claveConfirmada, inner.deletedKeys, sigue)
			assert.Equal(t, tc.wantBlobDeB, sigue,
				"E-VIS-004: la fila confirmada apunta a %s; ¿sigue su archivo?", claveConfirmada)
			if tc.causa != ninguna {
				_, quedaDeA := inner.blobs[claveA]
				if tc.claveDistinta {
					assert.False(t, quedaDeA, "A sí limpia lo suyo")
				}
				assert.Contains(t, inner.deletedKeys, claveA, "el cleanup de A corrió sobre su propia clave")
			}
		})
	}
}

// ─── E-VIS-004: reparación en el reenvío y huérfanos ───────────────────────

func claveDeIntento(visitaID, imagenID uuid.UUID, nonce string) string {
	return "visitas/" + visitaID.String() + "/" + imagenID.String() + "-" + nonce + ".jpg"
}

func conClave(k string) func(*app.ImagenUploadInput) {
	return func(u *app.ImagenUploadInput) { u.StorageKey = k }
}

// Prueba 1: una foto adjunta cuyo archivo ya no está cuenta como pendiente;
// el reenvío guarda su blob con su clave, la fila pasa a esa clave en la
// transacción y la clave vieja se borra después del commit.
func TestRegistrarVisitaConImagenes_EVIS004_ReenvioReponeElArchivoFaltante(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id, imgID, by := uuid.New(), uuid.New(), uuid.New()
	vieja, nueva := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa"), claveDeIntento(id, imgID, "bbbbbbbbbbbbbbbb")

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(vieja))}, by)
	require.NoError(t, err)
	delete(f.store.blobs, vieja) // el archivo se pierde (H11, o a mano)
	txAntes := f.tx.calls

	v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO-REENVIO", conClave(nueva))}, by)
	require.NoError(t, err)
	assert.Equal(t, id, v.ID())

	assert.Equal(t, txAntes+1, f.tx.calls, "E-VIS-004: con un archivo faltante no hay replay puro")
	require.Equal(t, 1, f.imgRepo.count(id), "ninguna fila de más")
	assert.Equal(t, nueva, f.imgRepo.porVisita[id][0].Storage().Key(), "la fila apunta a la clave del reenvío")
	assert.Equal(t, int64(len("FOTO-REENVIO")), f.imgRepo.porVisita[id][0].SizeBytes())
	assert.Equal(t, []string{nueva}, f.store.keys(), "el archivo volvió")
	assert.Contains(t, f.store.deletedKeys, vieja, "la clave vieja se barre (puede quedar su .meta)")
}

// Prueba 2: si Exists falla, el reenvío aborta antes de escribir nada.
func TestRegistrarVisitaConImagenes_EVIS004_ExistsConErrorAborta(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id, imgID, by := uuid.New(), uuid.New(), uuid.New()
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")))}, by)
	require.NoError(t, err)
	storeAntes, txAntes := f.store.storeCalls, f.tx.calls
	f.store.existsErr = errBoom

	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(claveDeIntento(id, imgID, "bbbbbbbbbbbbbbbb")))}, by)
	require.ErrorIs(t, err, errBoom, "E-VIS-004: un error de disco nunca es 2xx")
	assert.Equal(t, storeAntes, f.store.storeCalls, "no se escribe ningún blob")
	assert.Equal(t, txAntes, f.tx.calls, "ni se abre transacción")
}

// Prueba 3: el UPDATE condicionado pierde (otro intento repuso primero): se
// absorbe, y la clave de este intento —sin fila que la nombre— se borra.
func TestRegistrarVisitaConImagenes_EVIS004_ReparacionQuePierdeSeAbsorbeYBorraSuClave(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id, imgID, by := uuid.New(), uuid.New(), uuid.New()
	vieja := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(vieja))}, by)
	require.NoError(t, err)
	delete(f.store.blobs, vieja)
	f.imgRepo.reemplazarErr = domain.ErrImagenStorageCambiado

	mia := claveDeIntento(id, imgID, "cccccccccccccccc")
	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(mia))}, by)
	require.NoError(t, err, "el otro intento ya dejó la foto: es éxito")
	assert.Equal(t, 1, f.imgRepo.reemplazarCalls)
	assert.Equal(t, 1, f.imgRepo.count(id))
	_, sigue := f.store.blobs[mia]
	assert.False(t, sigue, "E-VIS-004: la clave propia sin fila se borra después del commit")
}

// Prueba 4: la transacción falla: solo se borra lo de este intento; nada que
// nombre otra fila.
func TestRegistrarVisitaConImagenes_EVIS004_ReparacionConTxFallidaSoloBorraLoSuyo(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id, imgID, otra, by := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	vieja := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")
	deOtra := claveDeIntento(id, otra, "aaaaaaaaaaaaaaaa")
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(vieja)), upload(id, otra, "OTRA", conClave(deOtra))}, by)
	require.NoError(t, err)
	delete(f.store.blobs, vieja)
	f.tx.failAfterFn = errBoom
	borradasAntes := len(f.store.deletedKeys)

	mia := claveDeIntento(id, imgID, "bbbbbbbbbbbbbbbb")
	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(mia)), upload(id, otra, "OTRA", conClave(claveDeIntento(id, otra, "bbbbbbbbbbbbbbbb")))}, by)
	require.ErrorIs(t, err, errBoom)
	assert.Equal(t, vieja, f.imgRepo.porVisita[id][0].Storage().Key(), "la reversión deja la fila en su clave vieja")
	// E-VIS-030: el error vino del COMMIT, así que no se borra ni siquiera la
	// clave de este intento (antes: []string{mia}).
	assert.Empty(t, f.store.deletedKeys[borradasAntes:], "E-VIS-030: con error de commit ningún Delete")
	_, sigueMia := f.store.blobs[mia]
	assert.True(t, sigueMia, "E-VIS-030: la clave de este intento se conserva")
	_, sigue := f.store.blobs[deOtra]
	assert.True(t, sigue, "el archivo de la otra foto no se toca")
}

// Prueba 5 (control): con el archivo presente el reenvío es replay puro: ni
// blob, ni transacción, ni borrado.
func TestRegistrarVisitaConImagenes_EVIS004_ConArchivoPresenteEsReplayPuro(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id, imgID, by := uuid.New(), uuid.New(), uuid.New()
	vieja := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(vieja))}, by)
	require.NoError(t, err)
	storeAntes, txAntes, existsAntes := f.store.storeCalls, f.tx.calls, f.store.existsCalls

	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(claveDeIntento(id, imgID, "bbbbbbbbbbbbbbbb")))}, by)
	require.NoError(t, err)
	assert.Greater(t, f.store.existsCalls, existsAntes, "E-VIS-004: el replay sí mira el disco")
	assert.Equal(t, storeAntes, f.store.storeCalls)
	assert.Equal(t, txAntes, f.tx.calls)
	assert.Equal(t, 0, f.store.deleteCalls)
	assert.Equal(t, []string{vieja}, f.store.keys())
}

// Prueba 6 (huérfanos): dos intentos concurrentes con claves distintas dejan
// exactamente UN archivo, el que nombra la fila. A guarda su foto; dentro de
// su ventana B corre completo y confirma; A colisiona, absorbe, y después de
// su commit borra su clave, que ninguna fila nombra.
func TestRegistrarVisitaConImagenes_EVIS004_DosIntentosConcurrentesDejanUnSoloArchivo(t *testing.T) {
	t.Parallel()

	repo := newFakeVisitasRepo()
	imgRepo := newFakeImagenesRepo()
	inner := newFakeStorage()
	tx := &evis004Tx{}
	svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgRepo, inner, tx))
	id, imgID := uuid.New(), uuid.New()
	claveA, claveB := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa"), claveDeIntento(id, imgID, "bbbbbbbbbbbbbbbb")

	var errB error
	tx.antes = func(context.Context) error {
		_, errB = svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
			[]app.ImagenUploadInput{upload(id, imgID, "FOTO-B", conClave(claveB))}, uuid.New())
		repo.insertErr = domain.ErrVisitaYaExiste // el PK real de MSP_VISITAS
		return nil
	}
	_, errA := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO-A", conClave(claveA))}, uuid.New())

	require.NoError(t, errB)
	require.NoError(t, errA, "la colisión se absorbe")
	require.Equal(t, 1, imgRepo.count(id))
	assert.Equal(t, claveB, imgRepo.porVisita[id][0].Storage().Key())
	assert.Equal(t, []string{claveB}, inner.keys(), "E-VIS-004: un solo archivo, el de la fila")
}

// Prueba 7 (barrido): si la relectura de la fila falla después del commit, la
// candidata NO se borra: sin saber qué nombra la fila, borrar podría dejarla
// apuntando a nada; un archivo de más es solo espacio para el conserje.
func TestRegistrarVisitaConImagenes_EVIS004_BarridoConRelecturaFallidaNoBorra(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id, imgID, by := uuid.New(), uuid.New(), uuid.New()
	vieja := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(vieja))}, by)
	require.NoError(t, err)
	delete(f.store.blobs, vieja)
	f.imgRepo.reemplazarErr = domain.ErrImagenStorageCambiado // la reparación pierde: su clave es candidata
	f.imgRepo.findImagenErr = errBoom
	deletesAntes := f.store.deleteCalls

	mia := claveDeIntento(id, imgID, "cccccccccccccccc")
	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(mia))}, by)
	require.NoError(t, err, "el barrido es posterior al commit: su fallo no cambia la respuesta")
	_, sigue := f.store.blobs[mia]
	assert.True(t, sigue, "E-VIS-004: sin relectura no se borra la candidata")
	assert.Equal(t, deletesAntes, f.store.deleteCalls, "ningún Delete")
}

// ListImagenesDeVisitas (E-VIS-050) se arma sobre ListImagenes de este mismo
// fake; una visita sin fotos no aparece en el mapa.
func (r *fakeImagenesRepo) ListImagenesDeVisitas(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID][]*domain.Imagen, error) {
	out := map[uuid.UUID][]*domain.Imagen{}
	for _, id := range ids {
		imgs, err := r.ListImagenes(ctx, id)
		if err != nil {
			return nil, err
		}
		if len(imgs) > 0 {
			out[id] = imgs
		}
	}
	return out, nil
}

// ─── E-VIS-027: commit ambiguo (medición, sin arreglo) ─────────────────────

// evis027Tx runs the closure and then answers like a commit whose outcome
// the client never learned:
//   - ambiguo: the rows stay (the COMMIT did land) and an error comes back;
//   - revertido: the rows written by the closure are removed (a real
//     rollback) and an error comes back;
//   - confirmado: the rows stay and no error.
//
// The in-memory repos have no transactions, so "revertido" undoes by hand
// exactly what the closure added for visitaID.
type evis027Tx struct {
	modo     string
	visitaID uuid.UUID
	repo     *fakeVisitasRepo
	imgRepo  *fakeImagenesRepo
}

var errCommitAmbiguo = errors.New("firebird: commit: conexión cortada antes de la respuesta")

func (r *evis027Tx) RunInTx(ctx context.Context, fn func(context.Context) error) error {
	_, visitaAntes := r.repo.byID[r.visitaID]
	imgsAntes := len(r.imgRepo.porVisita[r.visitaID])
	if err := fn(ctx); err != nil {
		return err
	}
	switch r.modo {
	case "ambiguo":
		return errCommitAmbiguo
	case "revertido":
		r.imgRepo.porVisita[r.visitaID] = r.imgRepo.porVisita[r.visitaID][:imgsAntes]
		if !visitaAntes {
			delete(r.repo.byID, r.visitaID)
		}
		return errCommitAmbiguo
	default:
		return nil
	}
}

// TestRegistrarVisitaConImagenes_EVIS027_CommitAmbiguoNoBorraElArchivoDeLaFilaConfirmada
// guarda el arreglo de E-VIS-027 en el servicio (medido antes del arreglo con
// la fila "ambiguo" en false: el defecto). Un COMMIT que sí quedó en Firebird pero cuya
// respuesta no llegó (conexión cortada, timeout del lado del cliente) vuelve
// como error; la ruta de error (registrar_visita_con_imagenes.go:132-134)
// llama a cleanupBlobs con todas las claves del intento, y una de ellas es la
// que nombra la fila confirmada: la fila queda apuntando a un archivo que no
// existe. Sin resguardo el reenvío lo repara (E-VIS-004); con resguardo el
// teléfono suelta la visita y la foto se pierde.
//
// Con el arreglo (con error de COMMIT se relee antes de borrar y no se borra
// una clave que una fila confirmada nombra) la fila "ambiguo" da true; revertir
// el arreglo la pone roja. Controles en la misma prueba: "confirmado"
// deja el archivo (la prueba sí lo ve cuando está). "revertido" lo borraba
// sin dejar fila; desde E-VIS-030 un error de COMMIT nunca borra (no se
// distingue un rollback real de un COMMIT tardío), así que también lo
// conserva y queda como posible huérfano en el log.
func TestRegistrarVisitaConImagenes_EVIS027_CommitAmbiguoNoBorraElArchivoDeLaFilaConfirmada(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		modo        string
		wantErr     bool
		wantFila    bool
		wantArchivo bool // era false en "ambiguo" antes del arreglo: el defecto E-VIS-027
	}{
		{"confirmado", false, true, true},
		{"revertido", true, false, true}, // E-VIS-030: con error de commit no se borra (antes false)
		{"ambiguo", true, true, true},
	} {
		t.Run(tc.modo, func(t *testing.T) {
			t.Parallel()

			repo := newFakeVisitasRepo()
			imgRepo := newFakeImagenesRepo()
			store := newFakeStorage()
			id, imgID := uuid.New(), uuid.New()
			tx := &evis027Tx{modo: tc.modo, visitaID: id, repo: repo, imgRepo: imgRepo}
			svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgRepo, store, tx))
			clave := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")

			_, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
				[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(clave))}, uuid.New())
			if tc.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}

			fila := imgRepo.count(id) == 1
			_, archivo := store.blobs[clave]
			t.Logf("E-VIS-027 modo=%s err=%v fila=%v archivo=%v borradas=%v", tc.modo, err, fila, archivo, store.deletedKeys)
			require.Equal(t, tc.wantFila, fila)
			if fila {
				require.Equal(t, clave, imgRepo.porVisita[id][0].Storage().Key(), "la fila nombra la clave del intento")
			}
			assert.Equal(t, tc.wantArchivo, archivo, "E-VIS-027: ¿sigue el archivo de la fila?")
		})
	}
}

// E-VIS-027 (f): con error de fn —Firebird caído: falla el INSERT y también
// cualquier lectura posterior— la transacción se revirtió con certeza y la
// limpieza borra sin releer. Si releyera, la relectura fallaría, se
// conservaría todo "por si acaso" y cada reintento durante la caída dejaría
// un huérfano (no hay conserje de visitas).
func TestRegistrarVisitaConImagenes_EVIS027_FalloDeFnConFirebirdCaidoNoDejaHuerfanos(t *testing.T) {
	t.Parallel()

	repo := newFakeVisitasRepo()
	imgRepo := newFakeImagenesRepo()
	store := newFakeStorage()
	tx := &evis004Tx{}
	svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgRepo, store, tx))
	id := uuid.New()
	tx.antes = func(context.Context) error {
		// Firebird se cae después de la lectura previa y del Store.
		repo.insertErr = errBoom
		repo.findByIDErr = errBoom
		imgRepo.findImagenErr = errBoom
		imgRepo.listErr = errBoom
		return nil
	}

	_, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, uuid.New(), "A", conClave(claveDeIntento(id, uuid.New(), "aaaaaaaaaaaaaaaa")))}, uuid.New())
	require.ErrorIs(t, err, errBoom)
	assert.Equal(t, 1, store.storeCalls, "el blob sí llegó al disco")
	assert.Empty(t, store.keys(), "E-VIS-027: con error de fn no queda huérfano")
}

// E-VIS-027: con error de COMMIT y la relectura también fallando no se sabe
// si la fila quedó: no se borra nada (ante la duda, conservar).
func TestRegistrarVisitaConImagenes_EVIS027_CommitInciertoConRelecturaFallidaNoBorra(t *testing.T) {
	t.Parallel()

	for _, nueva := range []bool{true, false} {
		t.Run(map[bool]string{true: "visita nueva", false: "visita existente"}[nueva], func(t *testing.T) {
			t.Parallel()
			f := newImagenesFixture(t)
			id, by := uuid.New(), uuid.New()
			if !nueva {
				_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
					[]app.ImagenUploadInput{upload(id, uuid.New(), "PREVIA", conClave(claveDeIntento(id, uuid.New(), "0000000000000000")))}, by)
				require.NoError(t, err)
			}
			f.tx.failAfterFn = errCommitAmbiguo
			f.tx.ambiguo = true
			imgID := uuid.New()
			mia := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")
			// La relectura (después de la tx) falla; la lectura previa no.
			f.tx.antesDeVolver = func() {
				f.repo.findByIDErr = errBoom
				f.imgRepo.findImagenErr = errBoom
			}
			deletesAntes := f.store.deleteCalls

			_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
				[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(mia))}, by)
			require.ErrorIs(t, err, errCommitAmbiguo)
			_, sigue := f.store.blobs[mia]
			assert.True(t, sigue, "E-VIS-027: sin relectura no se borra")
			assert.Equal(t, deletesAntes, f.store.deleteCalls)
		})
	}
}

// E-VIS-027: con error de COMMIT en una visita que ya existía, la relectura no
// encuentra la fila de la foto nueva. Puede ser un rollback real o un COMMIT
// todavía no visible: es "no sé" y no se borra (queda huérfano en el peor caso).
func TestRegistrarVisitaConImagenes_EVIS027_CommitInciertoSinFilaVisibleNoBorra(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id, by := uuid.New(), uuid.New()
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, uuid.New(), "PREVIA", conClave(claveDeIntento(id, uuid.New(), "0000000000000000")))}, by)
	require.NoError(t, err)
	f.tx.failAfterFn = errCommitAmbiguo // revierte: la fila nueva no queda
	imgID := uuid.New()
	mia := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")

	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(mia))}, by)
	require.ErrorIs(t, err, errCommitAmbiguo)
	_, sigue := f.store.blobs[mia]
	assert.True(t, sigue, "E-VIS-027: relectura vacía en un intento que insertó es \"no sé\"")
}
