//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package app_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// ─── Tercera ronda del adversario, acotada a E-VIS-051 (Tarea 19) ───────────
//
// Invariantes: un 2xx implica cada foto adjunta a ESA visita con su archivo;
// un id de otra visita nunca es éxito; ninguna fila nombra una clave sin
// archivo (I3-foto). Las pruebas "Defecto…" están INVERTIDAS: afirman el
// comportamiento de hoy, que el adversario considera defectuoso, y se ponen
// rojas el día que se arregle (precedente: la prueba invertida de E-VIS-051 en
// la segunda ronda).

func registrarOK(t *testing.T, f imagenesFixture, vid uuid.UUID, fotos ...app.ImagenUploadInput) {
	t.Helper()
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(vid), fotos, uuid.New())
	require.NoError(t, err)
}

// TestRegistrarVisitaConImagenes_T19R3_EVIS051_UnaFotoAjenaTumbaLasLegitimas:
// V1 ya tiene P. V2 llega con {Q, P}: Q es legítima, P es de V1. La petición
// entera falla con ErrImagenIDDeOtraVisita, V2 NO queda registrada y el blob
// de Q se borra. Nada se pierde en el servidor (V1 intacta) y nada responde
// 2xx sin su foto; pero la visita V2 y su foto legítima solo existen en la
// bandeja y en el teléfono (resguardada) hasta que alguien cambie el id de P.
func TestRegistrarVisitaConImagenes_T19R3_EVIS051_UnaFotoAjenaTumbaLasLegitimas(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	v1, v2, p, q := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	registrarOK(t, f, v1, upload(v1, p, "P-de-V1"))
	kq := claveDeIntento(v2, q, "bbbbbbbbbbbbbbbb")

	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(v2), []app.ImagenUploadInput{
		upload(v2, q, "Q-legitima", conClave(kq)), upload(v2, p, "P-ajena", conClave(claveDeIntento(v2, p, "bbbbbbbbbbbbbbbb"))),
	}, uuid.New())

	require.ErrorIs(t, err, domain.ErrImagenIDDeOtraVisita)
	_, existe := f.repo.byID[v2]
	assert.False(t, existe, "V2 no queda registrada: la foto ajena revierte la visita entera")
	assert.Zero(t, f.imgRepo.count(v2), "Q, legítima, tampoco queda")
	assert.NotContains(t, f.store.keys(), kq, "error de fn: el blob de Q se borra")
	assert.Equal(t, 1, f.imgRepo.count(v1), "V1 intacta")
	filasNombranArchivos(t, f, v1)

	// Control: sin la foto ajena, la misma V2 con Q sí entra.
	registrarOK(t, f, v2, upload(v2, q, "Q-legitima", conClave(kq)))
	assert.Equal(t, 1, f.imgRepo.count(v2))
}

// TestRegistrarVisitaConImagenes_T19R3_EVIS051_VisitaYaRegistradaNoSeTocaAlChocar:
// V2 ya existe en el servidor sin fotos (llegó antes, p. ej. por el JSON de
// v2_actual) y v3 la reenvía con P, que es de V1. 422, y la fila de V2 que ya
// estaba sigue ahí: el rollback solo deshace lo de este intento.
func TestRegistrarVisitaConImagenes_T19R3_EVIS051_VisitaYaRegistradaNoSeTocaAlChocar(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	v1, v2, p := uuid.New(), uuid.New(), uuid.New()
	registrarOK(t, f, v1, upload(v1, p, "P-de-V1"))
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(v2), nil, uuid.New())
	require.NoError(t, err)

	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(v2),
		[]app.ImagenUploadInput{upload(v2, p, "P-ajena", conClave(claveDeIntento(v2, p, "cccccccccccccccc")))}, uuid.New())

	require.ErrorIs(t, err, domain.ErrImagenIDDeOtraVisita)
	_, existe := f.repo.byID[v2]
	assert.True(t, existe, "la V2 que ya estaba no se borra")
	assert.Zero(t, f.imgRepo.count(v2))
	assert.Equal(t, []string{claveDeIntento(v2, p, "cccccccccccccccc")}, f.store.deletedKeys, "solo se borra el blob de este intento")
}

// TestRegistrarVisitaConImagenes_T19R3_DefectoEVIS051_FotoAjenaImpideRepararLaLegitima
// (INVERTIDA). V2 ya tiene Q confirmada pero su archivo se perdió (E-VIS-004).
// El reintento trae Q (reparación) y P, que es de V1. La reparación de Q se
// revierte con P: la fila de Q sigue nombrando una clave SIN archivo (I3-foto)
// mientras P no cambie de id. Sin P, la misma reparación funciona (control).
func TestRegistrarVisitaConImagenes_T19R3_DefectoEVIS051_FotoAjenaImpideRepararLaLegitima(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	v1, v2, p, q := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	registrarOK(t, f, v1, upload(v1, p, "P-de-V1"))
	k0 := claveDeIntento(v2, q, "0000000000000000")
	registrarOK(t, f, v2, upload(v2, q, "Q-original", conClave(k0)))
	delete(f.store.blobs, k0) // el archivo de Q se perdió

	kq := claveDeIntento(v2, q, "rrrrrrrrrrrrrrrr")
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(v2), []app.ImagenUploadInput{
		upload(v2, q, "Q-original", conClave(kq)), upload(v2, p, "P-ajena", conClave(claveDeIntento(v2, p, "rrrrrrrrrrrrrrrr"))),
	}, uuid.New())

	require.ErrorIs(t, err, domain.ErrImagenIDDeOtraVisita)
	require.Equal(t, 1, f.imgRepo.count(v2))
	assert.Equal(t, k0, f.imgRepo.porVisita[v2][0].Storage().Key(), "DEFECTO: Q sigue nombrando la clave perdida")
	assert.NotContains(t, f.store.keys(), k0, "DEFECTO: y esa clave no tiene archivo")

	// Control: la misma reparación sin la foto ajena sí repara.
	registrarOK(t, f, v2, upload(v2, q, "Q-original", conClave(kq)))
	got := filasNombranArchivos(t, f, v2)
	assert.Equal(t, kq, got[q])
}

// TestRegistrarVisitaConImagenes_T19R3_DefectoEVIS051_ReinyeccionConIDNuevoMasReintentoDuplica
// (INVERTIDA). Recuperación que E-VIS-051 deja a la oficina: cambiar el id de
// la foto y reinyectar. V2 queda con P'. Si el teléfono vuelve a mandar V2 con
// P (kill-switch a v3, E-VIS-042, o el reenvío diario del barrido con el
// worker v2), recibe otra vez 422 y deja otra fila en la bandeja; si la
// oficina la reinyecta de nuevo con otro id P”, V2 termina con DOS filas de
// la MISMA foto. Nada se pierde; la foto se duplica.
func TestRegistrarVisitaConImagenes_T19R3_DefectoEVIS051_ReinyeccionConIDNuevoMasReintentoDuplica(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	v1, v2, p := uuid.New(), uuid.New(), uuid.New()
	registrarOK(t, f, v1, upload(v1, p, "P-de-V1"))

	// El teléfono: 422.
	_, err := f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(v2),
		[]app.ImagenUploadInput{upload(v2, p, "foto-de-V2")}, uuid.New())
	require.ErrorIs(t, err, domain.ErrImagenIDDeOtraVisita)

	// La oficina reinyecta con un id nuevo.
	registrarOK(t, f, v2, upload(v2, uuid.New(), "foto-de-V2"))

	// El teléfono reenvía V2 con el id original: sigue sin ser éxito.
	_, err = f.svc.RegistrarVisitaConImagenes(context.Background(), imagenesInput(v2),
		[]app.ImagenUploadInput{upload(v2, p, "foto-de-V2")}, uuid.New())
	require.ErrorIs(t, err, domain.ErrImagenIDDeOtraVisita, "el reenvío no se confunde con la reinyección")

	// La oficina reinyecta esa segunda fila con otro id nuevo.
	registrarOK(t, f, v2, upload(v2, uuid.New(), "foto-de-V2"))

	assert.Equal(t, 2, f.imgRepo.count(v2), "DEFECTO: la misma foto quedó dos veces en V2")
	filasNombranArchivos(t, f, v2)
}
