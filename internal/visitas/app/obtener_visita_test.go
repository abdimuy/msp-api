package app_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// TestObtenerVisita_Delegates verifies the query returns the stored aggregate
// and consults the repo exactly once — it must not cache or re-query.
func TestObtenerVisita_Delegates(t *testing.T) {
	t.Parallel()

	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})

	in := validInput()
	created, err := svc.RegistrarVisita(context.Background(), in, uuid.New())
	require.NoError(t, err)

	got, err := svc.ObtenerVisita(context.Background(), in.ID)
	require.NoError(t, err)
	require.NotNil(t, got)

	assert.Equal(t, created.ID(), got.ID())
	assert.Equal(t, in.ClienteID, got.ClienteID())
	assert.Equal(t, in.Cobrador, got.Cobrador())
	assert.Equal(t, in.TipoVisita, got.TipoVisita().String())
	assert.Equal(t, 1, repo.findByIDCalls, "ObtenerVisita must hit the repo exactly once")
}

// TestObtenerVisita_NotFound verifies a miss surfaces the domain's typed
// not-found sentinel, which the HTTP layer maps to 404 (never 500).
func TestObtenerVisita_NotFound(t *testing.T) {
	t.Parallel()

	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})

	got, err := svc.ObtenerVisita(context.Background(), uuid.New())

	require.Error(t, err)
	assert.Nil(t, got)
	assert.ErrorIs(t, err, domain.ErrVisitaNoEncontrada)
}

// TestObtenerVisita_RepoErrorPropagates verifies an infrastructure failure is
// passed through untouched rather than being flattened into "not found".
func TestObtenerVisita_RepoErrorPropagates(t *testing.T) {
	t.Parallel()

	boom := errors.New("firebird connection reset")
	repo := newFakeVisitasRepo()
	repo.findByIDErr = boom
	svc := app.NewService(repo, &fakeClock{t: fixedNow})

	got, err := svc.ObtenerVisita(context.Background(), uuid.New())

	require.Error(t, err)
	assert.Nil(t, got)
	require.ErrorIs(t, err, boom)
	assert.NotErrorIs(t, err, domain.ErrVisitaNoEncontrada,
		"an infra failure must not masquerade as a missing row")
}

// TestObtenerVisita_LeeFilasLegacyFueraDelCatalogo is the read-path
// guarantee at the application layer, and the reason this endpoint could ship
// at all.
//
// The repo rehydrates rows written years before the TipoVisita catalogue
// existed. ~59k rows in MSP_VISITAS carry retired literals and 200 carry the
// empty string. If ObtenerVisita validated what it read, GET /v2/visitas/{id}
// would fail on every one of them. The values below are seeded straight
// through domain.RehydrateVisita — the exact path visitasfb takes — and each
// must come back verbatim.
func TestObtenerVisita_LeeFilasLegacyFueraDelCatalogo(t *testing.T) {
	t.Parallel()

	legacy := []struct {
		name string
		tipo string
	}{
		{"empty string (200 real rows)", ""},
		{"retired literal (38,855 real rows)", "No va a dar pago"},
		{"retired literal (16,925 real rows)", "Dijo que no va a pagar"},
		{"retired literal (3,682 real rows)", "Se esconde y no sale"},
		{"a value no app build ever sent", "cobro"},
	}

	for _, tc := range legacy {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			id := uuid.New()
			repo := newFakeVisitasRepo()
			repo.byID[id] = domain.RehydrateVisita(domain.RehydrateVisitaParams{
				ID:            id,
				Cobrador:      "Ramírez García, Jorge",
				CobradorID:    42,
				Fecha:         time.Date(2024, 9, 15, 9, 59, 46, 0, time.UTC),
				FormaCobroID:  87327,
				Lat:           19.432608,
				Lng:           -99.133209,
				TipoVisita:    tc.tipo,
				ZonaClienteID: 7,
				ClienteID:     11486,
			})
			svc := app.NewService(repo, &fakeClock{t: fixedNow})

			got, err := svc.ObtenerVisita(context.Background(), id)

			require.NoError(t, err, "a legacy row must never fail to read")
			require.NotNil(t, got)
			assert.Equal(t, tc.tipo, got.TipoVisita().String(), "the stored value must come back verbatim")
		})
	}
}

// TestRegistrarVisita_RechazaTipoFueraDelCatalogo is the write-path half of
// the pair above: the same values the read path returns happily are refused
// on write, with the distinguishable catalogue error.
func TestRegistrarVisita_RechazaTipoFueraDelCatalogo(t *testing.T) {
	t.Parallel()

	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})

	in := validInput()
	in.TipoVisita = "cobro"

	got, err := svc.RegistrarVisita(context.Background(), in, uuid.New())

	require.Error(t, err)
	assert.Nil(t, got)
	require.ErrorIs(t, err, domain.ErrVisitaTipoInvalido)
	assert.Equal(t, 0, repo.insertCalls, "an invalid tipo must be refused before touching the repo")
}

// TestRegistrarVisita_AceptaLiteralRetirado proves the write path still takes
// what unupdated phones send. "Dijo que no va a pagar" was renamed away in
// the app on 2025-09-02 and was still arriving on 2026-02-18.
func TestRegistrarVisita_AceptaLiteralRetirado(t *testing.T) {
	t.Parallel()

	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})

	in := validInput()
	in.TipoVisita = string(domain.TipoVisitaLegacyDijoQueNoVaAPagar)

	got, err := svc.RegistrarVisita(context.Background(), in, uuid.New())

	require.NoError(t, err, "a phone still running the old build must not be rejected")
	require.NotNil(t, got)
	assert.Equal(t, domain.TipoVisitaLegacyDijoQueNoVaAPagar, got.TipoVisita())
	assert.Equal(t, 1, repo.insertCalls)
}

// ─── ObtenerVisitaConImagenIDs: prueba de existencia completa (spec §4.2-3, §4.3-4) ───

func TestObtenerVisitaConImagenIDs_DevuelveLasFotosOrdenadas(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id := uuid.New()
	a, b := uuid.MustParse("00000000-0000-4000-8000-00000000000b"), uuid.MustParse("00000000-0000-4000-8000-00000000000a")
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, a, "A"), upload(id, b, "B")}, uuid.New())
	require.NoError(t, err)

	v, ids, err := f.svc.ObtenerVisitaConImagenIDs(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, id, v.ID())
	assert.Equal(t, []uuid.UUID{b, a}, ids, "ordenados por texto para que la comparación del teléfono sea estable")
}

func TestObtenerVisitaConImagenIDs_SinFotosEsVacioNoNil(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id := uuid.New()
	_, err := f.svc.RegistrarVisita(context.Background(), imagenesInput(id), uuid.New())
	require.NoError(t, err)
	_, ids, err := f.svc.ObtenerVisitaConImagenIDs(context.Background(), id)
	require.NoError(t, err)
	assert.NotNil(t, ids)
	assert.Empty(t, ids)
}

// El repo puede contestar nil (no sólo []) para "sin fotos": el servicio debe
// normalizarlo, porque el handler serializa lo que reciba y un nil saldría
// como `null`.
func TestObtenerVisitaConImagenIDs_RepoNilEsVacioNoNil(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id := uuid.New()
	_, err := f.svc.RegistrarVisita(context.Background(), imagenesInput(id), uuid.New())
	require.NoError(t, err)
	f.imgRepo.listNil = true // ListImagenes devuelve (nil, nil)

	_, ids, err := f.svc.ObtenerVisitaConImagenIDs(context.Background(), id)
	require.NoError(t, err)
	assert.NotNil(t, ids)
	assert.Empty(t, ids)
}

// Una visita inexistente sigue siendo ErrVisitaNoEncontrada (404) y no se
// consultan las fotos: no hay ids que inventar para una fila que no existe.
func TestObtenerVisitaConImagenIDs_VisitaInexistenteEsNoEncontrada(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)

	v, ids, err := f.svc.ObtenerVisitaConImagenIDs(context.Background(), uuid.New())
	require.ErrorIs(t, err, domain.ErrVisitaNoEncontrada)
	assert.Nil(t, v)
	assert.Nil(t, ids)
	assert.Equal(t, 0, f.imgRepo.listCalls)
	assert.Equal(t, 0, f.store.existsCalls)
}

// Si la lectura de fotos falla, NO se contesta la visita con una lista vacía:
// eso le diría al teléfono "el servidor no tiene fotos" cuando no lo sabe.
func TestObtenerVisitaConImagenIDs_ErrorDeFotosSePropaga(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id := uuid.New()
	_, err := f.svc.RegistrarVisita(context.Background(), imagenesInput(id), uuid.New())
	require.NoError(t, err)
	boom := errors.New("firebird connection reset")
	f.imgRepo.listErr = boom

	v, ids, err := f.svc.ObtenerVisitaConImagenIDs(context.Background(), id)
	require.ErrorIs(t, err, boom)
	assert.Nil(t, v)
	assert.Nil(t, ids)
}

// Sin WithImagenes el servicio no puede probar la existencia de las fotos:
// error interno, nunca una lista vacía que pase por "sin fotos".
func TestObtenerVisitaConImagenIDs_SinImagenesConfiguradasEsError(t *testing.T) {
	t.Parallel()
	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	in := validInput()
	_, err := svc.RegistrarVisita(context.Background(), in, uuid.New())
	require.NoError(t, err)

	v, ids, err := svc.ObtenerVisitaConImagenIDs(context.Background(), in.ID)
	require.Error(t, err)
	assert.Nil(t, v)
	assert.Nil(t, ids)
}

// ─── Fila Y archivo (E-VIS-022) ───────────────────────────────────────────

// fotoKey is the storage key upload() builds.
func fotoKey(visitaID, imagenID uuid.UUID) string {
	return "visitas/" + visitaID.String() + "/" + imagenID.String() + ".jpg"
}

func registrarConDosFotos(t *testing.T, f imagenesFixture) (uuid.UUID, uuid.UUID, uuid.UUID) {
	t.Helper()
	id := uuid.New()
	a, b := uuid.New(), uuid.New()
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, a, "A"), upload(id, b, "B")}, uuid.New())
	require.NoError(t, err)
	return id, a, b
}

func TestObtenerVisitaConImagenIDs_E_VIS_022_FilaConArchivoSeLista(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id, a, b := registrarConDosFotos(t, f)

	_, ids, err := f.svc.ObtenerVisitaConImagenIDs(context.Background(), id)
	require.NoError(t, err)
	assert.ElementsMatch(t, []uuid.UUID{a, b}, ids)
	assert.Equal(t, 2, f.store.existsCalls, "cada foto se verifica en disco")
}

func TestObtenerVisitaConImagenIDs_E_VIS_022_FilaSinArchivoNoSeListaYSeRegistra(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	repo, imgRepo, store := newFakeVisitasRepo(), newFakeImagenesRepo(), newFakeStorage()
	svc := app.NewService(repo, &fakeClock{t: fixedNow},
		app.WithImagenes(imgRepo, store, &fakeTxRunner{}),
		app.WithLogger(slog.New(slog.NewJSONHandler(&buf, nil))))
	f := imagenesFixture{svc: svc, repo: repo, imgRepo: imgRepo, store: store}
	id, a, b := registrarConDosFotos(t, f)
	delete(store.blobs, fotoKey(id, a)) // la fila queda, el archivo no

	_, ids, err := svc.ObtenerVisitaConImagenIDs(context.Background(), id)
	require.NoError(t, err)
	assert.Equal(t, []uuid.UUID{b}, ids, "una fila sin archivo NO se lista: el teléfono no debe creerla entregada")

	logged := buf.String()
	assert.Contains(t, logged, `"level":"WARN"`)
	assert.Contains(t, logged, "visitas.imagen_sin_archivo")
	assert.Contains(t, logged, `"visita_id":"`+id.String()+`"`)
	assert.Contains(t, logged, `"imagen_id":"`+a.String()+`"`)
	assert.NotContains(t, logged, b.String(), "sólo se registra la que falta")
	assert.NotContains(t, logged, "Ramírez", "sin datos personales")
}

// Un error de disco distinto de "no existe" NO es "falta la foto": es un
// error, nunca una lista corta.
func TestObtenerVisitaConImagenIDs_E_VIS_022_ErrorDeDiscoSePropaga(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id, _, _ := registrarConDosFotos(t, f)
	boom := errors.New("permission denied")
	f.store.existsErr = boom

	v, ids, err := f.svc.ObtenerVisitaConImagenIDs(context.Background(), id)
	require.ErrorIs(t, err, boom)
	assert.Nil(t, v)
	assert.Nil(t, ids)
}

// Una clave insegura en la fila no llega al disco: error, no una lista corta.
func TestObtenerVisitaConImagenIDs_E_VIS_022_ClaveInseguraEsErrorSinTocarDisco(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id := uuid.New()
	_, err := f.svc.RegistrarVisita(context.Background(), imagenesInput(id), uuid.New())
	require.NoError(t, err)
	f.imgRepo.porVisita[id] = []*domain.Imagen{domain.HydrateImagen(domain.HydrateImagenParams{
		ID:      uuid.New(),
		Storage: domain.HydrateImagenStorage(domain.StorageKindFilesystem, "../../etc/passwd"),
		Mime:    domain.MimeJPEG,
	})}

	v, ids, err := f.svc.ObtenerVisitaConImagenIDs(context.Background(), id)
	require.Error(t, err)
	assert.Nil(t, v)
	assert.Nil(t, ids)
	assert.Equal(t, 0, f.store.existsCalls, "la clave se valida antes del stat")
}
