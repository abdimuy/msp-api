//nolint:misspell // visitas vocabulary is Spanish per project convention.
package domain_test

import (
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

var imagenNow = time.Date(2026, 9, 1, 12, 0, 0, 0, time.UTC)

// validVisitaForImagen builds a Visita through the real constructor so the
// image tests exercise the aggregate root, not a hand-assembled struct.
func validVisitaForImagen(t *testing.T) *domain.Visita {
	t.Helper()
	v, err := domain.NewVisita(domain.CrearVisitaParams{
		ID:         uuid.New(),
		Cobrador:   "Ana Ruiz",
		ClienteID:  4321,
		Fecha:      imagenNow.Add(-2 * time.Hour),
		TipoVisita: string(domain.TipoVisitaNoSeEncontraba),
		CreatedBy:  uuid.New(),
		Now:        imagenNow,
	})
	require.NoError(t, err)
	return v
}

func validStorage(t *testing.T, key string) domain.ImagenStorage {
	t.Helper()
	s, err := domain.NewImagenStorage(domain.StorageKindFilesystem, key)
	require.NoError(t, err)
	return s
}

func ptr(s string) *string { return &s }

// ─── AdjuntarImagen: happy path ───────────────────────────────────────────────

func TestAdjuntarImagen_HappyPath(t *testing.T) {
	t.Parallel()

	v := validVisitaForImagen(t)
	imgID := uuid.New()
	by := uuid.New()

	img, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:          imgID,
		Storage:     validStorage(t, "visitas/v/i.jpg"),
		Mime:        domain.MimeJPEG,
		SizeBytes:   1024,
		Descripcion: ptr("puerta"),
		By:          by,
		Now:         imagenNow,
	})
	require.NoError(t, err)

	assert.Equal(t, imgID, img.ID())
	assert.Equal(t, "image/jpeg", img.Mime())
	assert.Equal(t, int64(1024), img.SizeBytes())
	assert.Equal(t, "visitas/v/i.jpg", img.Storage().Key())
	assert.Equal(t, domain.StorageKindFilesystem, img.Storage().Kind())
	require.NotNil(t, img.Descripcion())
	assert.Equal(t, "puerta", *img.Descripcion())

	aud := img.Audit()
	assert.Equal(t, imagenNow, aud.CreatedAt(), "the imagen DOES persist audit, unlike its parent")
	assert.Equal(t, imagenNow, aud.UpdatedAt())
	assert.Equal(t, by, aud.CreatedBy())
}

func TestAdjuntarImagen_AppendsToTheAggregateInOrder(t *testing.T) {
	t.Parallel()

	v := validVisitaForImagen(t)
	assert.Empty(t, v.Imagenes(), "a fresh visita carries no images")

	first := uuid.New()
	second := uuid.New()
	for i, id := range []uuid.UUID{first, second} {
		_, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
			ID:        id,
			Storage:   validStorage(t, "visitas/v/"+id.String()+".jpg"),
			Mime:      domain.MimeJPEG,
			SizeBytes: int64(100 * (i + 1)),
			By:        uuid.New(),
			Now:       imagenNow,
		})
		require.NoError(t, err)
	}

	imgs := v.Imagenes()
	require.Len(t, imgs, 2)
	assert.Equal(t, first, imgs[0].ID())
	assert.Equal(t, second, imgs[1].ID())
}

func TestImagenes_ReturnsACopy(t *testing.T) {
	t.Parallel()

	v := validVisitaForImagen(t)
	_, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:        uuid.New(),
		Storage:   validStorage(t, "visitas/v/a.jpg"),
		Mime:      domain.MimeJPEG,
		SizeBytes: 1,
		By:        uuid.New(),
		Now:       imagenNow,
	})
	require.NoError(t, err)

	got := v.Imagenes()
	require.Len(t, got, 1)
	got[0] = nil // mutate the copy

	assert.NotNil(t, v.Imagenes()[0], "the aggregate's own slice must be untouched")
}

func TestAdjuntarImagen_AcceptsEveryWhitelistedMime(t *testing.T) {
	t.Parallel()

	for _, mime := range []string{
		domain.MimeJPEG, domain.MimePNG, domain.MimeGIF, domain.MimeWebP, domain.MimePDF,
	} {
		t.Run(mime, func(t *testing.T) {
			t.Parallel()
			v := validVisitaForImagen(t)
			img, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
				ID:        uuid.New(),
				Storage:   validStorage(t, "visitas/v/x"),
				Mime:      mime,
				SizeBytes: 10,
				By:        uuid.New(),
				Now:       imagenNow,
			})
			require.NoError(t, err)
			assert.Equal(t, mime, img.Mime())
		})
	}
}

func TestAdjuntarImagen_LowerCasesTheMime(t *testing.T) {
	t.Parallel()

	// A phone that sends "IMAGE/JPEG" must be accepted and stored canonically
	// — the whitelist check itself lower-cases before comparing.
	v := validVisitaForImagen(t)
	img, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:        uuid.New(),
		Storage:   validStorage(t, "visitas/v/x.jpg"),
		Mime:      "IMAGE/JPEG",
		SizeBytes: 10,
		By:        uuid.New(),
		Now:       imagenNow,
	})
	require.NoError(t, err)
	assert.Equal(t, "image/jpeg", img.Mime())
}

// ─── AdjuntarImagen: rejections ───────────────────────────────────────────────

func TestAdjuntarImagen_RejectsZeroID(t *testing.T) {
	t.Parallel()

	v := validVisitaForImagen(t)
	_, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:        uuid.Nil,
		Storage:   validStorage(t, "visitas/v/x.jpg"),
		Mime:      domain.MimeJPEG,
		SizeBytes: 1,
		By:        uuid.New(),
		Now:       imagenNow,
	})
	require.ErrorIs(t, err, domain.ErrImagenIDRequerido)
	assert.Empty(t, v.Imagenes(), "a rejected imagen must not reach the aggregate")
}

func TestAdjuntarImagen_RejectsDisallowedMime(t *testing.T) {
	t.Parallel()

	for _, mime := range []string{"", "image/bmp", "image/svg+xml", "text/html", "application/zip"} {
		t.Run(mime, func(t *testing.T) {
			t.Parallel()
			v := validVisitaForImagen(t)
			_, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
				ID:        uuid.New(),
				Storage:   validStorage(t, "visitas/v/x"),
				Mime:      mime,
				SizeBytes: 1,
				By:        uuid.New(),
				Now:       imagenNow,
			})
			require.ErrorIs(t, err, domain.ErrImagenMimeNoPermitido)
			assert.Empty(t, v.Imagenes())
		})
	}
}

func TestAdjuntarImagen_RejectsNegativeSize(t *testing.T) {
	t.Parallel()

	v := validVisitaForImagen(t)
	_, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:        uuid.New(),
		Storage:   validStorage(t, "visitas/v/x.jpg"),
		Mime:      domain.MimeJPEG,
		SizeBytes: -1,
		By:        uuid.New(),
		Now:       imagenNow,
	})
	require.ErrorIs(t, err, domain.ErrImagenSizeBytesNegativo)
}

func TestAdjuntarImagen_AcceptsZeroSize(t *testing.T) {
	t.Parallel()

	// Zero is not negative. An empty part is a client bug, not a domain
	// violation, and rejecting it here would lose the whole visita.
	v := validVisitaForImagen(t)
	img, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:        uuid.New(),
		Storage:   validStorage(t, "visitas/v/x.jpg"),
		Mime:      domain.MimeJPEG,
		SizeBytes: 0,
		By:        uuid.New(),
		Now:       imagenNow,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(0), img.SizeBytes())
}

func TestAdjuntarImagen_AcceptsAVeryLargeSize(t *testing.T) {
	t.Parallel()

	// There is NO per-image cap in this module, by design: the only ceiling
	// is the global HTTP BodyLimit. If someone ever adds one, this test goes
	// red and they have to justify it.
	v := validVisitaForImagen(t)
	img, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:        uuid.New(),
		Storage:   validStorage(t, "visitas/v/x.jpg"),
		Mime:      domain.MimeJPEG,
		SizeBytes: 500 << 20, // 500 MB
		By:        uuid.New(),
		Now:       imagenNow,
	})
	require.NoError(t, err)
	assert.Equal(t, int64(500<<20), img.SizeBytes())
}

func TestAdjuntarImagen_RejectsUnvalidatedStorage(t *testing.T) {
	t.Parallel()

	cases := map[string]domain.ImagenStorage{
		"zero value": {},
		"empty key":  domain.HydrateImagenStorage(domain.StorageKindFilesystem, ""),
		"bad kind":   domain.HydrateImagenStorage(domain.StorageKind("R2"), "visitas/v/x.jpg"),
	}
	for name, st := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			v := validVisitaForImagen(t)
			_, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
				ID:        uuid.New(),
				Storage:   st,
				Mime:      domain.MimeJPEG,
				SizeBytes: 1,
				By:        uuid.New(),
				Now:       imagenNow,
			})
			require.ErrorIs(t, err, domain.ErrImagenStorageKeyInvalida,
				"a storage value that skipped NewImagenStorage must not slip through the root")
		})
	}
}

// ─── Descripcion handling ─────────────────────────────────────────────────────

func TestAdjuntarImagen_DescripcionNilStaysNil(t *testing.T) {
	t.Parallel()

	v := validVisitaForImagen(t)
	img, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:        uuid.New(),
		Storage:   validStorage(t, "visitas/v/x.jpg"),
		Mime:      domain.MimeJPEG,
		SizeBytes: 1,
		By:        uuid.New(),
		Now:       imagenNow,
	})
	require.NoError(t, err)
	assert.Nil(t, img.Descripcion())
}

func TestAdjuntarImagen_DescripcionBlankBecomesNil(t *testing.T) {
	t.Parallel()

	v := validVisitaForImagen(t)
	img, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:          uuid.New(),
		Storage:     validStorage(t, "visitas/v/x.jpg"),
		Mime:        domain.MimeJPEG,
		SizeBytes:   1,
		Descripcion: ptr("   \t "),
		By:          uuid.New(),
		Now:         imagenNow,
	})
	require.NoError(t, err)
	assert.Nil(t, img.Descripcion(), "blank means 'not provided', i.e. SQL NULL")
}

func TestAdjuntarImagen_DescripcionIsTrimmedAndNFCNormalized(t *testing.T) {
	t.Parallel()

	// "e" + combining acute must come back as the single composed rune, or
	// two visually identical descriptions would compare unequal.
	v := validVisitaForImagen(t)
	img, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:          uuid.New(),
		Storage:     validStorage(t, "visitas/v/x.jpg"),
		Mime:        domain.MimeJPEG,
		SizeBytes:   1,
		Descripcion: ptr("  cliente no está  "),
		By:          uuid.New(),
		Now:         imagenNow,
	})
	require.NoError(t, err)
	require.NotNil(t, img.Descripcion())
	assert.Equal(t, "cliente no está", *img.Descripcion())
}

func TestAdjuntarImagen_DescripcionAtTheColumnWidthPasses(t *testing.T) {
	t.Parallel()

	v := validVisitaForImagen(t)
	img, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:          uuid.New(),
		Storage:     validStorage(t, "visitas/v/x.jpg"),
		Mime:        domain.MimeJPEG,
		SizeBytes:   1,
		Descripcion: ptr(strings.Repeat("á", 200)),
		By:          uuid.New(),
		Now:         imagenNow,
	})
	require.NoError(t, err)
	require.NotNil(t, img.Descripcion())
	assert.Len(t, []rune(*img.Descripcion()), 200,
		"the cap counts runes, not bytes — 200 accented chars fit")
}

func TestAdjuntarImagen_RejectsOverlongDescripcion(t *testing.T) {
	t.Parallel()

	v := validVisitaForImagen(t)
	_, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:          uuid.New(),
		Storage:     validStorage(t, "visitas/v/x.jpg"),
		Mime:        domain.MimeJPEG,
		SizeBytes:   1,
		Descripcion: ptr(strings.Repeat("a", 201)),
		By:          uuid.New(),
		Now:         imagenNow,
	})
	require.ErrorIs(t, err, domain.ErrImagenDescripcionDemasiadoLarga)
}

func TestAdjuntarImagen_RejectsUnsafeCharsInDescripcion(t *testing.T) {
	t.Parallel()

	v := validVisitaForImagen(t)
	_, err := v.AdjuntarImagen(domain.AdjuntarImagenParams{
		ID:          uuid.New(),
		Storage:     validStorage(t, "visitas/v/x.jpg"),
		Mime:        domain.MimeJPEG,
		SizeBytes:   1,
		Descripcion: ptr("foto\x00rota"),
		By:          uuid.New(),
		Now:         imagenNow,
	})
	require.ErrorIs(t, err, domain.ErrVisitaStringCaracteresInvalidos)
}

// ─── HydrateImagen ────────────────────────────────────────────────────────────

func TestHydrateImagen_DoesNotValidate(t *testing.T) {
	t.Parallel()

	id := uuid.New()
	createdBy := uuid.New()
	updatedBy := uuid.New()
	created := imagenNow
	updated := imagenNow.Add(time.Hour)

	// A MIME that is NOT on the whitelist and a storage value that would be
	// rejected on write both hydrate cleanly: the read path never rejects a
	// stored row.
	img := domain.HydrateImagen(domain.HydrateImagenParams{
		ID:          id,
		Storage:     domain.HydrateImagenStorage(domain.StorageKind("R2"), "/unsafe/../key"),
		Mime:        "image/bmp",
		SizeBytes:   77,
		Descripcion: ptr("cualquier cosa"),
		CreatedAt:   created,
		UpdatedAt:   updated,
		CreatedBy:   createdBy,
		UpdatedBy:   updatedBy,
	})

	assert.Equal(t, id, img.ID())
	assert.Equal(t, "image/bmp", img.Mime(), "hydration does not re-check the whitelist")
	assert.Equal(t, int64(77), img.SizeBytes())
	assert.Equal(t, "/unsafe/../key", img.Storage().Key())
	require.NotNil(t, img.Descripcion())
	assert.Equal(t, "cualquier cosa", *img.Descripcion())

	aud := img.Audit()
	assert.Equal(t, created, aud.CreatedAt())
	assert.Equal(t, updated, aud.UpdatedAt())
	assert.Equal(t, createdBy, aud.CreatedBy())
	assert.Equal(t, updatedBy, aud.UpdatedBy())
}

func TestHydrateImagen_KeepsMimeVerbatim(t *testing.T) {
	t.Parallel()

	// Not lower-cased on the way in either — whatever the column holds is
	// what comes back.
	img := domain.HydrateImagen(domain.HydrateImagenParams{
		ID:   uuid.New(),
		Mime: "IMAGE/JPEG",
	})
	assert.Equal(t, "IMAGE/JPEG", img.Mime())
}

// ─── The parent stays unaffected ──────────────────────────────────────────────

func TestRehydrateVisita_HasNoImagenes(t *testing.T) {
	t.Parallel()

	// GET /v2/visitas/{id} does not project images, so the read-path
	// constructor must leave the collection empty rather than fabricate one.
	v := domain.RehydrateVisita(domain.RehydrateVisitaParams{
		ID:         uuid.New(),
		Cobrador:   "Legacy",
		ClienteID:  1,
		Fecha:      imagenNow,
		TipoVisita: "lo que sea",
	})
	assert.Empty(t, v.Imagenes())
}

// ─── ReponerArchivo (E-VIS-004) ─────────────────────────────────────────────

func reponibleImagen(t *testing.T, by uuid.UUID) *domain.Imagen {
	t.Helper()
	desc := "puerta"
	return domain.HydrateImagen(domain.HydrateImagenParams{
		ID:          uuid.New(),
		Storage:     validStorage(t, "visitas/v/i.jpg"),
		Mime:        domain.MimeJPEG,
		SizeBytes:   10,
		Descripcion: &desc,
		CreatedAt:   imagenNow.Add(-time.Hour),
		UpdatedAt:   imagenNow.Add(-time.Hour),
		CreatedBy:   by,
		UpdatedBy:   by,
	})
}

func TestImagen_EVIS004_ReponerArchivoCambiaArchivoYConservaIdentidad(t *testing.T) {
	t.Parallel()

	creador, reponedor := uuid.New(), uuid.New()
	img := reponibleImagen(t, creador)
	id := img.ID()

	err := img.ReponerArchivo(domain.ReponerArchivoParams{
		Storage:   validStorage(t, "visitas/v/i-0123456789abcdef.png"),
		Mime:      "IMAGE/PNG",
		SizeBytes: 25,
		By:        reponedor,
		Now:       imagenNow,
	})
	require.NoError(t, err)

	assert.Equal(t, id, img.ID())
	assert.Equal(t, "visitas/v/i-0123456789abcdef.png", img.Storage().Key())
	assert.Equal(t, domain.MimePNG, img.Mime(), "minúsculas, como al adjuntar")
	assert.Equal(t, int64(25), img.SizeBytes())
	require.NotNil(t, img.Descripcion())
	assert.Equal(t, "puerta", *img.Descripcion(), "la descripción es de la foto, no del archivo")
	aud := img.Audit()
	assert.Equal(t, creador, aud.CreatedBy())
	assert.Equal(t, imagenNow.Add(-time.Hour), aud.CreatedAt())
	assert.Equal(t, reponedor, aud.UpdatedBy())
	assert.Equal(t, imagenNow, aud.UpdatedAt(), "UPDATED_AT lo pone Go (CLAUDE.md §1)")
}

func TestImagen_EVIS004_ReponerArchivoValidaComoAlAdjuntar(t *testing.T) {
	t.Parallel()

	for name, tc := range map[string]struct {
		p    domain.ReponerArchivoParams
		want error
	}{
		"mime fuera de la lista": {domain.ReponerArchivoParams{Storage: domain.HydrateImagenStorage(domain.StorageKindFilesystem, "visitas/v/x.bmp"), Mime: "image/bmp"}, domain.ErrImagenMimeNoPermitido},
		"tamaño negativo":        {domain.ReponerArchivoParams{Storage: domain.HydrateImagenStorage(domain.StorageKindFilesystem, "visitas/v/x.jpg"), Mime: domain.MimeJPEG, SizeBytes: -1}, domain.ErrImagenSizeBytesNegativo},
		"sin clave":              {domain.ReponerArchivoParams{Mime: domain.MimeJPEG}, domain.ErrImagenStorageKeyInvalida},
		// E-APP-076 (gremlins INVERT_LOGICAL imagen.go:132): cada mitad del
		// `||` por separado. HydrateImagenStorage no valida, así que un
		// ImagenStorage con solo una mitad mala sí se puede construir.
		"clave vacía con tipo válido": {domain.ReponerArchivoParams{Storage: domain.HydrateImagenStorage(domain.StorageKindFilesystem, ""), Mime: domain.MimeJPEG}, domain.ErrImagenStorageKeyInvalida},
		"tipo inválido con clave":     {domain.ReponerArchivoParams{Storage: domain.HydrateImagenStorage("s3", "visitas/v/x.jpg"), Mime: domain.MimeJPEG}, domain.ErrImagenStorageKeyInvalida},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			img := reponibleImagen(t, uuid.New())
			antes := img.Storage().Key()
			err := img.ReponerArchivo(tc.p)
			require.ErrorIs(t, err, tc.want)
			assert.Equal(t, antes, img.Storage().Key(), "un error no cambia nada")
		})
	}
}

// TestVisitaCopia_ColeccionDeImagenesIndependiente_EVIS070: lo que se adjunta
// a la copia de un intento (E-VIS-056) no aparece en el original, y la copia
// conserva las que ya tenía. Sin prueba propia, Copia quedaba en 0 % y el piso
// de cobertura de domain (99 %) fallaba (medido en T12).
func TestVisitaCopia_ColeccionDeImagenesIndependiente_EVIS070(t *testing.T) {
	t.Parallel()
	v := validVisitaForImagen(t)
	adjuntar := func(x *domain.Visita, key string) {
		_, err := x.AdjuntarImagen(domain.AdjuntarImagenParams{
			ID: uuid.New(), Storage: validStorage(t, key), Mime: domain.MimeJPEG,
			SizeBytes: 10, By: uuid.New(), Now: imagenNow,
		})
		require.NoError(t, err)
	}
	vacia := v.Copia()
	adjuntar(vacia, "visitas/v/a.jpg")
	assert.Empty(t, v.Imagenes(), "adjuntar a la copia de una visita sin fotos no toca el original")

	adjuntar(v, "visitas/v/b.jpg")
	c := v.Copia()
	adjuntar(c, "visitas/v/c.jpg")
	assert.Len(t, v.Imagenes(), 1)
	assert.Len(t, c.Imagenes(), 2)
	assert.Equal(t, v.ID(), c.ID())

	// Con capacidad de sobra en el arreglo (3 fotos → cap 4), dos copias que
	// adjuntan no se pisan: cada intento tiene su propia colección.
	adjuntar(v, "visitas/v/d.jpg")
	adjuntar(v, "visitas/v/e.jpg")
	c1, c2 := v.Copia(), v.Copia()
	adjuntar(c1, "visitas/v/uno.jpg")
	adjuntar(c2, "visitas/v/dos.jpg")
	assert.Equal(t, "visitas/v/uno.jpg", c1.Imagenes()[3].Storage().Key())
	assert.Equal(t, "visitas/v/dos.jpg", c2.Imagenes()[3].Storage().Key())
}
