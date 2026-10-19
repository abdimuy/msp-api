// Pruebas del reenvío del mismo id (spec §5.2.3, tabla completa; cierra H6,
// I10) contra los DOS puntos de entrada del servicio: RegistrarVisita (sin
// fotos) y RegistrarVisitaConImagenes (con fotos). La decisión es
// domain.CompararReenvio; aquí se prueba lo que el servicio HACE con ella:
// cuántas escrituras, cuántas lecturas, qué devuelve, qué anuncia y qué
// registra en el log.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package app_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/eventbus"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

func ptr[T any](v T) *T { return &v }

func inputSinCompromiso(id uuid.UUID) app.RegistrarVisitaInput {
	in := imagenesInput(id)
	in.Nota = "dejó recado con la vecina"
	return in
}

func inputConPromesa(id uuid.UUID, fecha string) app.RegistrarVisitaInput {
	in := inputSinCompromiso(id)
	in.PromesaVentaID = ptr(13914738)
	in.PromesaFecha = ptr(fecha)
	in.PromesaMontoCentavos = ptr(int64(15000))
	return in
}

func inputConCita(id uuid.UUID, fecha, hora string) app.RegistrarVisitaInput {
	in := inputSinCompromiso(id)
	in.CitaFecha = ptr(fecha)
	in.CitaHora = ptr(hora)
	return in
}

// entradas son los dos puntos de entrada del servicio. "con imágenes" manda
// SIEMPRE la misma foto (mismo id): el primer envío la guarda y el reenvío la
// encuentra ya adjunta con su archivo, que es el reenvío real del teléfono.
type entrada struct {
	nombre    string
	registrar func(f imagenesFixture, in app.RegistrarVisitaInput) (*domain.Visita, error)
}

func entradas() []entrada {
	imagenID := uuid.New()
	return []entrada{
		{"sin imágenes", func(f imagenesFixture, in app.RegistrarVisitaInput) (*domain.Visita, error) {
			return f.svc.RegistrarVisita(context.Background(), in, uuid.New())
		}},
		{"con imágenes", func(f imagenesFixture, in app.RegistrarVisitaInput) (*domain.Visita, error) {
			return f.svc.RegistrarVisitaConImagenes(context.Background(), in,
				[]app.ImagenUploadInput{upload(in.ID, imagenID, "jpeg-bytes")}, uuid.New())
		}},
	}
}

// TestRegistrarVisita_ReenvioRellenaElBloqueNulo — fila 2 de 5.2.3: el
// servidor tiene la visita sin promesa y llega con promesa → un solo UPDATE
// compare-and-set y la respuesta trae la fila completa.
func TestRegistrarVisita_ReenvioRellenaElBloqueNulo(t *testing.T) {
	t.Parallel()
	for _, e := range entradas() {
		t.Run(e.nombre, func(t *testing.T) {
			t.Parallel()
			f := newImagenesFixture(t)
			id := uuid.New()
			_, err := e.registrar(f, inputSinCompromiso(id))
			require.NoError(t, err)

			v, err := e.registrar(f, inputConPromesa(id, "2026-10-20"))

			require.NoError(t, err)
			require.NotNil(t, v.Promesa())
			assert.Equal(t, "2026-10-20", v.Promesa().Fecha().String())
			assert.Equal(t, 1, f.repo.rellenos, "un solo UPDATE compare-and-set")
			require.NotNil(t, f.repo.byID[id].Promesa(), "la fila guardada quedó rellenada")
			assert.Nil(t, f.repo.byID[id].Cita(), "solo se rellena el bloque que llegó")
		})
	}
}

// TestRegistrarVisita_ReenvioRellenaPromesaYCitaEnUnaLlamada — los dos bloques
// nulos y los dos presentes: una sola llamada con los dos.
func TestRegistrarVisita_ReenvioRellenaPromesaYCitaEnUnaLlamada(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id := uuid.New()
	_, err := f.svc.RegistrarVisita(context.Background(), inputSinCompromiso(id), uuid.New())
	require.NoError(t, err)
	in := inputConPromesa(id, "2026-10-20")
	in.CitaFecha = ptr("2026-10-18")

	v, err := f.svc.RegistrarVisita(context.Background(), in, uuid.New())

	require.NoError(t, err)
	require.NotNil(t, v.Promesa())
	require.NotNil(t, v.Cita())
	assert.Equal(t, 1, f.repo.rellenos)
	assert.Equal(t, 2, f.repo.ultimoRellenoBloques, "los dos bloques en la misma llamada")
}

// TestRegistrarVisita_ReenvioConCompromisoDistintoEs422 — fila 5: bloque
// presente y distinto → 422 visita_compromiso_distinto, nada escrito (ni
// relleno, ni foto, ni blob), nada anunciado.
func TestRegistrarVisita_ReenvioConCompromisoDistintoEs422(t *testing.T) {
	t.Parallel()
	for _, e := range entradas() {
		t.Run(e.nombre, func(t *testing.T) {
			t.Parallel()
			f := newImagenesFixture(t)
			id := uuid.New()
			_, err := e.registrar(f, inputConPromesa(id, "2026-10-20"))
			require.NoError(t, err)
			antes := f.repo.byID[id]
			storeAntes, imgAntes := f.store.storeCalls, len(f.imgRepo.porVisita[id])

			bus := eventbus.New()
			llego := suscribir(t, bus)
			f.svc = app.NewService(f.repo, &fakeClock{t: fixedNow},
				app.WithImagenes(f.imgRepo, f.store, f.tx), app.WithEventBus(bus))
			// La foto del reenvío es NUEVA: aun así no se guarda nada.
			in := inputConPromesa(id, "2026-10-21")
			var v *domain.Visita
			if e.nombre == "con imágenes" {
				v, err = f.svc.RegistrarVisitaConImagenes(context.Background(), in,
					[]app.ImagenUploadInput{upload(id, uuid.New(), "otra-foto")}, uuid.New())
			} else {
				v, err = f.svc.RegistrarVisita(context.Background(), in, uuid.New())
			}

			require.ErrorIs(t, err, domain.ErrVisitaCompromisoDistinto)
			assert.Nil(t, v)
			assert.Same(t, antes, f.repo.byID[id], "la fila no cambia")
			assert.Equal(t, 0, f.repo.rellenos, "ningún UPDATE")
			assert.Equal(t, storeAntes, f.store.storeCalls, "ningún blob escrito")
			assert.Len(t, f.imgRepo.porVisita[id], imgAntes, "ninguna foto adjuntada")
			assert.False(t, llego(), "el 422 no se anuncia")
		})
	}
}

// TestReenvio_BloqueAusenteNoBorra — Review Focus 3 (I10): un APK viejo
// reenvía sin los campos de compromiso sobre una fila que ya tiene promesa y
// cita. La fila se queda como estaba y la respuesta trae los bloques.
func TestReenvio_BloqueAusenteNoBorra(t *testing.T) {
	t.Parallel()
	for _, e := range entradas() {
		t.Run(e.nombre, func(t *testing.T) {
			t.Parallel()
			f := newImagenesFixture(t)
			id := uuid.New()
			con := inputConPromesa(id, "2026-10-20")
			con.CitaFecha, con.CitaHora = ptr("2026-10-18"), ptr("16:30")
			_, err := e.registrar(f, con)
			require.NoError(t, err)

			v, err := e.registrar(f, inputSinCompromiso(id))

			require.NoError(t, err)
			require.NotNil(t, v.Promesa(), "la ausencia nunca borra la promesa")
			require.NotNil(t, v.Cita(), "la ausencia nunca borra la cita")
			assert.Equal(t, "2026-10-20", f.repo.byID[id].Promesa().Fecha().String())
			assert.Equal(t, "16:30", f.repo.byID[id].Cita().Hora().String())
			assert.Equal(t, 0, f.repo.rellenos, "nada que escribir")
		})
	}
}

// TestRegistrarVisita_ReenvioIgualNoEscribe — fila 3: bloque igual → nada.
func TestRegistrarVisita_ReenvioIgualNoEscribe(t *testing.T) {
	t.Parallel()
	for _, e := range entradas() {
		t.Run(e.nombre, func(t *testing.T) {
			t.Parallel()
			f := newImagenesFixture(t)
			id := uuid.New()
			_, err := e.registrar(f, inputConCita(id, "2026-10-18", "16:30"))
			require.NoError(t, err)

			v, err := e.registrar(f, inputConCita(id, "2026-10-18", "16:30"))

			require.NoError(t, err)
			require.NotNil(t, v.Cita())
			assert.Equal(t, 0, f.repo.rellenos)
		})
	}
}

// TestRegistrarVisita_RellenoQueAfecta0FilasReleeUnaVez — el relleno es
// compare-and-set: si afectó 0 filas, otro reenvío rellenó en medio. Se relee
// UNA vez y se reevalúa: mismo bloque → éxito; otro bloque → 422. Exactamente
// dos lecturas (la inicial y la relectura).
func TestRegistrarVisita_RellenoQueAfecta0FilasReleeUnaVez(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre      string
		otroRellena string
		quiereErr   error
	}{
		{"el otro rellenó lo mismo: éxito", "2026-10-20", nil},
		{"el otro rellenó otra cosa: 422", "2026-10-25", domain.ErrVisitaCompromisoDistinto},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			f := newImagenesFixture(t)
			id := uuid.New()
			_, err := f.svc.RegistrarVisita(context.Background(), inputSinCompromiso(id), uuid.New())
			require.NoError(t, err)
			f.repo.antesDeRellenar = func(r *fakeVisitasRepo) {
				p, perr := domain.NuevaPromesa(ptr(13914738), ptr(tc.otroRellena), ptr(int64(15000)))
				require.NoError(t, perr)
				r.byID[id] = conBloques(r.byID[id], p, nil)
			}
			lecturasAntes := f.repo.findByIDCalls

			v, err := f.svc.RegistrarVisita(context.Background(), inputConPromesa(id, "2026-10-20"), uuid.New())

			assert.Equal(t, 2, f.repo.findByIDCalls-lecturasAntes, "la inicial y UNA relectura")
			assert.Equal(t, 1, f.repo.rellenos, "no se reintenta el UPDATE")
			if tc.quiereErr != nil {
				require.ErrorIs(t, err, tc.quiereErr)
				assert.Nil(t, v)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.otroRellena, v.Promesa().Fecha().String())
		})
	}
}

// TestRegistrarVisita_RellenoSinEfectoDosVecesEs422 — si tras la relectura el
// bloque sigue pareciendo nulo (la fila trae un valor que el dominio no puede
// leer, así que se lee nulo, pero la columna no está vacía y el CAS no la
// toca) no se escribe nada más: 422, nunca un bucle ni un 5xx que el teléfono
// reintentaría.
func TestRegistrarVisita_RellenoSinEfectoDosVecesEs422(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id := uuid.New()
	_, err := f.svc.RegistrarVisita(context.Background(), inputSinCompromiso(id), uuid.New())
	require.NoError(t, err)
	f.repo.rellenoSinEfecto = true

	v, err := f.svc.RegistrarVisita(context.Background(), inputConPromesa(id, "2026-10-20"), uuid.New())

	require.ErrorIs(t, err, domain.ErrVisitaCompromisoDistinto)
	assert.Nil(t, v)
	assert.Equal(t, 1, f.repo.rellenos)
}

// TestRegistrarVisita_SSESeAnunciaEnTodoExito — §5.2.3: el evento SSE se sigue
// anunciando en todos los caminos de éxito (nuevo, relleno, igual); el 422 no.
func TestRegistrarVisita_SSESeAnunciaEnTodoExito(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre     string
		primero    func(uuid.UUID) *app.RegistrarVisitaInput
		segundo    func(uuid.UUID) app.RegistrarVisitaInput
		anunciaRee bool
	}{
		{"nuevo", nil, func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-20") }, true},
		{
			"relleno", func(id uuid.UUID) *app.RegistrarVisitaInput { return ptr(inputSinCompromiso(id)) },
			func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-20") }, true,
		},
		{
			"igual", func(id uuid.UUID) *app.RegistrarVisitaInput { return ptr(inputConPromesa(id, "2026-10-20")) },
			func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-20") }, true,
		},
		{
			"distinto", func(id uuid.UUID) *app.RegistrarVisitaInput { return ptr(inputConPromesa(id, "2026-10-20")) },
			func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-21") }, false,
		},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			repo := newFakeVisitasRepo()
			id := uuid.New()
			if tc.primero != nil {
				svc0 := app.NewService(repo, &fakeClock{t: fixedNow})
				_, err := svc0.RegistrarVisita(context.Background(), *tc.primero(id), uuid.New())
				require.NoError(t, err)
			}
			bus := eventbus.New()
			llego := suscribir(t, bus)
			svc := app.NewService(repo, &fakeClock{t: fixedNow}, app.WithEventBus(bus))

			_, _ = svc.RegistrarVisita(context.Background(), tc.segundo(id), uuid.New())

			assert.Equal(t, tc.anunciaRee, llego())
		})
	}
}

// TestRegistrarVisita_MetricasDeReenvio — los eventos de log de §7 Step 2:
// relleno, igual, compromiso_distinto y base_distinta con su campo.
func TestRegistrarVisita_MetricasDeReenvio(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre  string
		primero func(uuid.UUID) app.RegistrarVisitaInput
		segundo func(uuid.UUID) app.RegistrarVisitaInput
		evento  string
	}{
		{"relleno", inputSinCompromiso, func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-20") }, "visitas.reenvio.relleno"},
		{"igual", inputSinCompromiso, inputSinCompromiso, "visitas.reenvio.igual"},
		{
			"distinto", func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-20") },
			func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-21") }, "visitas.reenvio.compromiso_distinto",
		},
		{"base distinta", inputSinCompromiso, func(id uuid.UUID) app.RegistrarVisitaInput {
			in := inputSinCompromiso(id)
			in.Nota = "otra nota"
			return in
		}, "visitas.reenvio.base_distinta campo=nota"},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			repo := newFakeVisitasRepo()
			svc := app.NewService(repo, &fakeClock{t: fixedNow},
				app.WithLogger(slog.New(slog.NewTextHandler(&buf, nil))))
			id := uuid.New()
			_, err := svc.RegistrarVisita(context.Background(), tc.primero(id), uuid.New())
			require.NoError(t, err)

			_, _ = svc.RegistrarVisita(context.Background(), tc.segundo(id), uuid.New())

			assert.Contains(t, buf.String(), "msg="+tc.evento, buf.String())
			assert.Contains(t, buf.String(), "visita_id="+id.String())
		})
	}
}

// TestRegistrarVisita_FechaAtipicaSoloSeCuenta — §5.2.2: una fecha civil a más
// de 365 días de hoy (en la zona del negocio) NO se rechaza; se registra
// visitas.compromiso.fecha_atipica. A 365 días o menos no se registra.
func TestRegistrarVisita_FechaAtipicaSoloSeCuenta(t *testing.T) {
	t.Parallel()
	// fixedNow = 2026-07-29 12:00 UTC = 2026-07-29 en CDMX.
	casos := []struct {
		nombre  string
		in      func(uuid.UUID) app.RegistrarVisitaInput
		atipica bool
	}{
		{"promesa a 366 días en el pasado", func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2025-07-28") }, true},
		{"promesa a 365 días en el pasado", func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2025-07-29") }, false},
		{"cita a 366 días en el futuro", func(id uuid.UUID) app.RegistrarVisitaInput { return inputConCita(id, "2027-07-30", "10:00") }, true},
		{"cita a 365 días en el futuro", func(id uuid.UUID) app.RegistrarVisitaInput { return inputConCita(id, "2027-07-29", "10:00") }, false},
		{"sin compromiso", inputSinCompromiso, false},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			var buf bytes.Buffer
			repo := newFakeVisitasRepo()
			svc := app.NewService(repo, &fakeClock{t: fixedNow},
				app.WithLogger(slog.New(slog.NewTextHandler(&buf, nil))))

			v, err := svc.RegistrarVisita(context.Background(), tc.in(uuid.New()), uuid.New())

			require.NoError(t, err, "una fecha atípica nunca se rechaza")
			require.NotNil(t, v)
			assert.Equal(t, tc.atipica, strings.Contains(buf.String(), "visitas.compromiso.fecha_atipica"), buf.String())
		})
	}
}

// TestRegistrarVisita_FechaAtipicaUsaElDiaDelNegocio — 23:30 en CDMX ya es el
// día siguiente en UTC (Review Focus 2): "hoy" se calcula en la zona del
// negocio. 2026-07-30 05:30 UTC = 2026-07-29 23:30 CDMX; 2025-07-29 está a 365
// días del 29 (no atípica) y a 366 del 30 UTC.
func TestRegistrarVisita_FechaAtipicaUsaElDiaDelNegocio(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	ahora := time.Date(2026, 7, 30, 5, 30, 0, 0, time.UTC)
	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: ahora}, app.WithLogger(slog.New(slog.NewTextHandler(&buf, nil))))
	in := inputConPromesa(uuid.New(), "2025-07-29")
	in.Fecha = ahora.Add(-time.Minute)

	_, err := svc.RegistrarVisita(context.Background(), in, uuid.New())

	require.NoError(t, err)
	assert.NotContains(t, buf.String(), "visitas.compromiso.fecha_atipica")
}

// TestRegistrarVisita_CamposDeCompromisoLleganAlDominio — los cinco campos del
// input llegan a NewVisita (y sus errores salen tal cual).
func TestRegistrarVisita_CamposDeCompromisoLleganAlDominio(t *testing.T) {
	t.Parallel()
	repo := newFakeVisitasRepo()
	svc := app.NewService(repo, &fakeClock{t: fixedNow})
	in := inputConPromesa(uuid.New(), "2026-10-20")
	in.CitaFecha, in.CitaHora = ptr("2026-10-18"), ptr("16:30")

	v, err := svc.RegistrarVisita(context.Background(), in, uuid.New())

	require.NoError(t, err)
	require.NotNil(t, v.Promesa())
	assert.Equal(t, 13914738, *v.Promesa().VentaID())
	assert.Equal(t, int64(15000), *v.Promesa().MontoCentavos())
	assert.Equal(t, "2026-10-18", v.Cita().Fecha().String())
	assert.Equal(t, "16:30", v.Cita().Hora().String())
	assert.Nil(t, v.UpdatedAt(), "el servicio nunca estampa UPDATED_AT: lo hace el repo en su transacción")

	malo := inputSinCompromiso(uuid.New())
	malo.CitaHora = ptr("16:30")
	_, err = svc.RegistrarVisita(context.Background(), malo, uuid.New())
	require.ErrorIs(t, err, domain.ErrVisitaCitaIncompleta)
}

// TestRegistrarVisitaConImagenes_CarreraPasaPorLaTabla523 — el camino de
// carrera de insertOrLoadVisita: la lectura previa no ve la visita (otra
// petición la confirma en medio), el Insert choca con ErrVisitaYaExiste y la
// fila cargada pasa por la MISMA tabla 5.2.3 dentro de la transacción. Sin
// eso, un compromiso distinto se tragaba en silencio con 201.
func TestRegistrarVisitaConImagenes_CarreraPasaPorLaTabla523(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre    string
		guardada  func(uuid.UUID) app.RegistrarVisitaInput
		entrante  func(uuid.UUID) app.RegistrarVisitaInput
		quiereErr error
		rellenos  int
		promesa   string // "" = sin promesa en la respuesta
	}{
		{
			"distinto: 422 y nada adjuntado",
			func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-20") },
			func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-21") },
			domain.ErrVisitaCompromisoDistinto, 0, "",
		},
		{
			"bloque nulo: se rellena",
			inputSinCompromiso,
			func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-20") },
			nil, 1, "2026-10-20",
		},
		{
			"bloque ausente: no borra",
			func(id uuid.UUID) app.RegistrarVisitaInput { return inputConPromesa(id, "2026-10-20") },
			inputSinCompromiso,
			nil, 0, "2026-10-20",
		},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			f := newImagenesFixture(t)
			id := uuid.New()
			_, err := f.svc.RegistrarVisita(context.Background(), tc.guardada(id), uuid.New())
			require.NoError(t, err)
			f.repo.ocultarLecturas = 1 // la lectura previa de planImagenes no la ve
			insertsAntes := f.repo.insertCalls

			v, err := f.svc.RegistrarVisitaConImagenes(context.Background(), tc.entrante(id),
				[]app.ImagenUploadInput{upload(id, uuid.New(), "jpeg-bytes")}, uuid.New())

			assert.Equal(t, insertsAntes+1, f.repo.insertCalls, "se llegó al Insert (camino de carrera)")
			assert.Equal(t, tc.rellenos, f.repo.rellenos)
			if tc.quiereErr != nil {
				require.ErrorIs(t, err, tc.quiereErr)
				assert.Nil(t, v)
				assert.Equal(t, 0, f.imgRepo.insertCalls, "el 422 no adjunta la foto")
				assert.Empty(t, f.store.keys(), "el blob de este intento se limpia")
				assert.Equal(t, "2026-10-20", f.repo.byID[id].Promesa().Fecha().String(), "la fila no cambia")
				return
			}
			require.NoError(t, err)
			require.NotNil(t, v.Promesa())
			assert.Equal(t, tc.promesa, v.Promesa().Fecha().String())
			assert.Len(t, f.imgRepo.porVisita[id], 1, "la foto cuelga de la visita existente")
		})
	}
}

// TestRegistrarVisita_RellenoDeCitaQueAfecta0FilasRelee_EVIS070: el mismo
// compare-and-set que la promesa, pero pidiendo solo la cita. Otro reenvío
// rellenó OTRA cita en medio: el UPDATE afecta 0 filas, se relee y es 422.
// Mutante vivo de gremlins en T12 (reenvio.go:73, `pedidos++` → `pedidos--`):
// con el contador al revés no se relee y responde 201 con una cita ajena.
func TestRegistrarVisita_RellenoDeCitaQueAfecta0FilasRelee_EVIS070(t *testing.T) {
	t.Parallel()
	f := newImagenesFixture(t)
	id := uuid.New()
	_, err := f.svc.RegistrarVisita(context.Background(), inputSinCompromiso(id), uuid.New())
	require.NoError(t, err)
	f.repo.antesDeRellenar = func(r *fakeVisitasRepo) {
		c, cerr := domain.NuevaCita(ptr("2026-10-25"), ptr("09:00"))
		require.NoError(t, cerr)
		r.byID[id] = conBloques(r.byID[id], nil, c)
	}
	lecturasAntes := f.repo.findByIDCalls

	v, err := f.svc.RegistrarVisita(context.Background(), inputConCita(id, "2026-10-20", "10:00"), uuid.New())

	require.ErrorIs(t, err, domain.ErrVisitaCompromisoDistinto)
	assert.Nil(t, v)
	assert.Equal(t, 2, f.repo.findByIDCalls-lecturasAntes, "la inicial y UNA relectura")
}
