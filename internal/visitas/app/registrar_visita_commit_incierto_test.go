//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package app_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// ─── E-VIS-030: con error de COMMIT no se borra ningún archivo ─────────────
//
// La compuerta antes de E-VIS-030 MIDIÓ en Firebird 4 y 5.0.3 (2026-10-19)
// que un COMMIT puede quedar en la base y aun así devolver
// `firebird: commit: EOF`, y que un COMMIT que llega 2 s tarde no lo ve la
// relectura de T4b: la visita se lee ausente, T4b borra el archivo y la fila
// aparece después sin él. No hay forma de distinguir "commit perdido" de
// "commit hecho", así que con error de commit no se borra nada.

// TestRegistrarVisitaConImagenes_EVIS030_CommitTardioNoBorraElArchivo: el
// COMMIT devuelve error, la relectura no ve las filas y el COMMIT aterriza
// después. El archivo que la fila nombra tiene que seguir en el disco. Con T4b
// sola (relee y borra si la visita nueva no aparece, o si la fila de la foto
// nombra otra clave) las dos variantes se ponen rojas.
func TestRegistrarVisitaConImagenes_EVIS030_CommitTardioNoBorraElArchivo(t *testing.T) {
	t.Parallel()

	t.Run("visita nueva", func(t *testing.T) {
		t.Parallel()
		f := newImagenesFixture(t)
		id, imgID, by := uuid.New(), uuid.New(), uuid.New()
		mia := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")
		f.tx.failAfterFn = errCommitAmbiguo
		f.tx.tardio = true

		_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
			[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(mia))}, by)
		require.ErrorIs(t, err, errCommitAmbiguo)
		require.NotNil(t, f.tx.aterrizar)
		f.tx.aterrizar() // el COMMIT llega tarde

		require.Equal(t, 1, f.imgRepo.count(id), "la fila aterrizó")
		require.Equal(t, mia, f.imgRepo.porVisita[id][0].Storage().Key())
		_, sigue := f.store.blobs[mia]
		assert.True(t, sigue, "E-VIS-030: la fila confirmada conserva su archivo")
		assert.Equal(t, 0, f.store.deleteCalls, "E-VIS-030: con error de commit ningún Delete")
	})

	t.Run("reparación en vuelo", func(t *testing.T) {
		t.Parallel()
		f := newImagenesFixture(t)
		id, imgID, by := uuid.New(), uuid.New(), uuid.New()
		vieja := claveDeIntento(id, imgID, "aaaaaaaaaaaaaaaa")
		_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
			[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(vieja))}, by)
		require.NoError(t, err)
		delete(f.store.blobs, vieja) // el archivo se perdió: el reenvío repara
		f.tx.failAfterFn = errCommitAmbiguo
		f.tx.tardio = true
		deletesAntes := f.store.deleteCalls

		nueva := claveDeIntento(id, imgID, "bbbbbbbbbbbbbbbb")
		_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
			[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(nueva))}, by)
		require.ErrorIs(t, err, errCommitAmbiguo)
		require.NotNil(t, f.tx.aterrizar)
		f.tx.aterrizar()

		require.Equal(t, nueva, f.imgRepo.porVisita[id][0].Storage().Key(), "la reparación aterrizó")
		_, sigue := f.store.blobs[nueva]
		assert.True(t, sigue, "E-VIS-030: la clave nueva no se toma por huérfana")
		assert.Equal(t, deletesAntes, f.store.deleteCalls, "E-VIS-030: con error de commit ningún Delete")
	})
}

// TestRegistrarVisitaConImagenes_EVIS030_CommitInciertoAvisaCadaClaveConservada:
// cada clave que se queda por un error de commit sale en un WARN estructurado
// con la visita, la imagen, la clave y un contador acumulado del proceso. Es
// la única medida de huérfanos que hay: no hay conserje de blobs de visitas
// ni métricas de servidor.
func TestRegistrarVisitaConImagenes_EVIS030_CommitInciertoAvisaCadaClaveConservada(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	repo := newFakeVisitasRepo()
	imgRepo := newFakeImagenesRepo()
	store := newFakeStorage()
	tx := &fakeTxRunner{repo: repo, imgRepo: imgRepo, failAfterFn: errCommitAmbiguo}
	svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithImagenes(imgRepo, store, tx), app.WithLogger(logger))

	id, a, b := uuid.New(), uuid.New(), uuid.New()
	ka, kb := claveDeIntento(id, a, "aaaaaaaaaaaaaaaa"), claveDeIntento(id, b, "aaaaaaaaaaaaaaaa")
	_, err := svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, a, "A", conClave(ka)), upload(id, b, "B", conClave(kb))}, uuid.New())
	require.ErrorIs(t, err, errCommitAmbiguo)

	id2, c := uuid.New(), uuid.New()
	kc := claveDeIntento(id2, c, "cccccccccccccccc")
	_, err = svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id2),
		[]app.ImagenUploadInput{upload(id2, c, "C", conClave(kc))}, uuid.New())
	require.ErrorIs(t, err, errCommitAmbiguo)

	type linea struct {
		Msg       string  `json:"msg"`
		VisitaID  string  `json:"visita_id"`
		ImagenID  string  `json:"imagen_id"`
		Clave     string  `json:"storage_key"`
		Total     float64 `json:"conservados_total"`
		Error     string  `json:"error"`
		EvidenceI string  `json:"evidencia"`
	}
	var got []linea
	for _, l := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var x linea
		require.NoError(t, json.Unmarshal([]byte(l), &x), l)
		if x.Msg == "visitas.blob_conservado_commit_incierto" {
			got = append(got, x)
		}
	}
	require.Len(t, got, 3, "E-VIS-030: un WARN por clave conservada\n%s", buf.String())
	assert.Equal(t, []string{ka, kb, kc}, []string{got[0].Clave, got[1].Clave, got[2].Clave})
	assert.Equal(t, []float64{1, 2, 3}, []float64{got[0].Total, got[1].Total, got[2].Total}, "contador acumulado")
	assert.Equal(t, id.String(), got[0].VisitaID)
	assert.Equal(t, a.String(), got[0].ImagenID)
	assert.Equal(t, errCommitAmbiguo.Error(), got[0].Error)
	assert.Equal(t, "E-VIS-030", got[0].EvidenceI)
	assert.Equal(t, 3, svc.BlobsConservadosPorCommitIncierto(), "el contador también se lee del servicio")
	assert.Equal(t, 0, store.deleteCalls)
}

// TestRegistrarVisitaConImagenes_EVIS030_CommitConEOFNoSeTrataComoErrorDeFn:
// el error de commit que MIDIÓ la compuerta en Firebird real es
// `firebird: commit: EOF` (Is(io.EOF)=true), con la fila confirmada. Un EOF
// del commit es un commit incierto, no un error de fn: el archivo que la fila
// nombra no se borra. Mata al mutante que excluye io.EOF de commitInciertoError
// (antes solo lo mataba la prueba de integración, que no corre en CI).
func TestRegistrarVisitaConImagenes_EVIS030_CommitConEOFNoSeTrataComoErrorDeFn(t *testing.T) {
	t.Parallel()

	errEOF := fmt.Errorf("firebird: commit: %w", io.EOF)
	for _, tc := range []struct {
		nombre  string
		ambiguo bool // true: la fila quedó; false: rollback real
	}{
		{"commit confirmado con EOF", true},
		{"rollback real con EOF", false},
	} {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			f := newImagenesFixture(t)
			f.tx.failAfterFn = errEOF
			f.tx.ambiguo = tc.ambiguo
			id, imgID := uuid.New(), uuid.New()
			clave := claveDeIntento(id, imgID, "eeeeeeeeeeeeeeee")

			_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
				[]app.ImagenUploadInput{upload(id, imgID, "FOTO", conClave(clave))}, uuid.New())
			require.ErrorIs(t, err, io.EOF)
			_, sigue := f.store.blobs[clave]
			assert.True(t, sigue, "E-VIS-030: un EOF del commit no borra el archivo")
			assert.Equal(t, 0, f.store.deleteCalls)
			assert.Equal(t, 1, f.svc.BlobsConservadosPorCommitIncierto(), "cuenta como posible huérfano")
		})
	}
}

// ─── E-VIS-051: id de imagen que ya es foto de OTRA visita ─────────────────

// TestRegistrarVisitaConImagenes_EVIS051_ImagenIDDeOtraVisitaNoRespondeExito:
// la PK de MSP_VISITAS_IMAGENES es ID sola. Si V2 trae un id de imagen que ya
// es foto de V1, la petición NO puede responder éxito sin la foto (el teléfono
// la soltaría): responde domain.ErrImagenIDDeOtraVisita (409). El error sale
// de fn, la transacción se revirtió con certeza: V2 no queda y el blob de este
// intento se borra (E-VIS-030 solo conserva tras un error de COMMIT). La foto
// de V1 y su archivo no se tocan.
func TestRegistrarVisitaConImagenes_EVIS051_ImagenIDDeOtraVisitaNoRespondeExito(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	v1, v2, p := uuid.New(), uuid.New(), uuid.New()
	k1, k2 := claveDeIntento(v1, p, "1111111111111111"), claveDeIntento(v2, p, "2222222222222222")
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(v1),
		[]app.ImagenUploadInput{upload(v1, p, "FOTO-V1", conClave(k1))}, uuid.New())
	require.NoError(t, err)

	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(v2),
		[]app.ImagenUploadInput{upload(v2, p, "FOTO-V2", conClave(k2))}, uuid.New())
	require.ErrorIs(t, err, domain.ErrImagenIDDeOtraVisita, "E-VIS-051: no es éxito")
	assert.NotContains(t, f.repo.byID, v2, "la transacción se revirtió: V2 no queda")
	_, sigueK2 := f.store.blobs[k2]
	assert.False(t, sigueK2, "error de fn: el blob de este intento se borra")
	require.Equal(t, 1, f.imgRepo.count(v1))
	assert.Equal(t, k1, f.imgRepo.porVisita[v1][0].Storage().Key(), "la foto de V1 sigue en su clave")
	_, sigueK1 := f.store.blobs[k1]
	assert.True(t, sigueK1, "y con su archivo")
	assert.Equal(t, 0, f.svc.BlobsConservadosPorCommitIncierto())
}

// TestRegistrarVisitaConImagenes_EVIS051_MismoIDEnLaMismaVisitaSigueSiendoExito
// es el control: el mismo id en la MISMA visita (reintento idempotente que
// choca con la PK porque otro intento ganó entre la lectura previa y el
// insert) sigue absorbiéndose y respondiendo éxito.
func TestRegistrarVisitaConImagenes_EVIS051_MismoIDEnLaMismaVisitaSigueSiendoExito(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	id, p := uuid.New(), uuid.New()
	ka, kb := claveDeIntento(id, p, "aaaaaaaaaaaaaaaa"), claveDeIntento(id, p, "bbbbbbbbbbbbbbbb")
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, p, "FOTO", conClave(ka))}, uuid.New())
	require.NoError(t, err)
	f.imgRepo.ocultarEnLecturaPrevia = true // la lectura previa no la ve: choca en el insert

	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(id),
		[]app.ImagenUploadInput{upload(id, p, "FOTO", conClave(kb))}, uuid.New())
	require.NoError(t, err, "E-VIS-051: el reintento de la misma visita sigue siendo éxito")
	require.Equal(t, 1, f.imgRepo.count(id))
	assert.Equal(t, ka, f.imgRepo.porVisita[id][0].Storage().Key())
}

// TestRegistrarVisitaConImagenes_EVIS051_RelecturaFallidaTrasElChoqueNoRespondeExito:
// el INSERT choca con la PK y la relectura que decide de quién es la foto
// falla. Sin saber si es de esta visita, la petición no puede responder 2xx
// (sería otra vez éxito sin la foto): falla con el error de la relectura. Es
// error de fn: la transacción se revierte y el blob de este intento se borra.
func TestRegistrarVisitaConImagenes_EVIS051_RelecturaFallidaTrasElChoqueNoRespondeExito(t *testing.T) {
	t.Parallel()

	f := newImagenesFixture(t)
	v1, v2, p := uuid.New(), uuid.New(), uuid.New()
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(v1),
		[]app.ImagenUploadInput{upload(v1, p, "FOTO-V1", conClave(claveDeIntento(v1, p, "1111111111111111")))}, uuid.New())
	require.NoError(t, err)
	f.imgRepo.findImagenErr = errBoom // la relectura tras el choque falla

	k2 := claveDeIntento(v2, p, "2222222222222222")
	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(v2),
		[]app.ImagenUploadInput{upload(v2, p, "FOTO-V2", conClave(k2))}, uuid.New())
	require.ErrorIs(t, err, errBoom, "E-VIS-051: sin relectura no hay 2xx")
	assert.NotContains(t, f.repo.byID, v2, "la transacción se revirtió")
	_, sigue := f.store.blobs[k2]
	assert.False(t, sigue, "error de fn: el blob de este intento se borra")
}
