package domain_test

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// Tarea de oficina "visitar esta venta" (spec §6.1, §6.2; plan P3 Tarea 3).

var (
	ahoraTarea = time.Date(2026, 10, 19, 17, 0, 0, 0, time.UTC) // 11:00 en CDMX
	oficina    = uuid.MustParse("22222222-2222-4222-8222-222222222222")
	otroUsr    = uuid.MustParse("33333333-3333-4333-8333-333333333333")
)

func hoyTarea(t *testing.T) domain.FechaCivil {
	t.Helper()
	f, err := domain.ParseFechaCivil("2026-10-19")
	require.NoError(t, err)
	return f
}

func strp(s string) *string { return &s }

func paramsTarea(t *testing.T) domain.NuevaTareaParams {
	t.Helper()
	return domain.NuevaTareaParams{
		ID:            uuid.MustParse("44444444-4444-4444-8444-444444444444"),
		VentaID:       918273,
		ClienteID:     24037,
		ZonaClienteID: 12,
		Fecha:         "2026-10-20",
		Hora:          strp("10:30"),
		Nota:          strp("  la señora pidió que pasen temprano  "),
		Por:           oficina,
		Hoy:           hoyTarea(t),
		Ahora:         ahoraTarea,
	}
}

func TestNuevaTarea_ConstruyeYLosGettersDevuelvenLoMismo(t *testing.T) {
	t.Parallel()
	p := paramsTarea(t)
	tr, err := domain.NuevaTarea(p)
	require.NoError(t, err)
	assert.Equal(t, p.ID, tr.ID())
	assert.Equal(t, 918273, tr.VentaID())
	assert.Equal(t, 24037, tr.ClienteID())
	assert.Equal(t, 12, tr.ZonaClienteID())
	assert.Equal(t, "2026-10-20", tr.Fecha().String())
	require.NotNil(t, tr.Hora())
	assert.Equal(t, "10:30", tr.Hora().String())
	require.NotNil(t, tr.Nota())
	assert.Equal(t, "la señora pidió que pasen temprano", *tr.Nota(), "la nota se recorta")
	assert.Nil(t, tr.ReemplazaA())
	assert.Equal(t, ahoraTarea, tr.CreatedAt())
	assert.Equal(t, oficina, tr.CreatedBy())
	assert.Equal(t, ahoraTarea, tr.UpdatedAt())
	assert.Equal(t, oficina, tr.UpdatedBy())
	assert.Nil(t, tr.CanceladaAt())
	assert.Nil(t, tr.CanceladaBy())
}

func TestNuevaTarea_AhoraSeGuardaEnUTC(t *testing.T) {
	t.Parallel()
	p := paramsTarea(t)
	loc, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	p.Ahora = ahoraTarea.In(loc)
	tr, err := domain.NuevaTarea(p)
	require.NoError(t, err)
	assert.Equal(t, time.UTC, tr.CreatedAt().Location())
	assert.Equal(t, time.UTC, tr.UpdatedAt().Location())
}

func TestNuevaTarea_FechaHoyYMananaSeAceptanAyerNo(t *testing.T) {
	t.Parallel()
	for fecha, quiero := range map[string]error{
		"2026-10-18": domain.ErrTareaFechaPasada,
		"2026-10-19": nil,
		"2026-10-20": nil,
	} {
		p := paramsTarea(t)
		p.Fecha = fecha
		_, err := domain.NuevaTarea(p)
		if quiero == nil {
			require.NoError(t, err, fecha)
			continue
		}
		require.ErrorIs(t, err, quiero, fecha)
	}
}

func TestNuevaTarea_SinHoraYSinNotaSonNil(t *testing.T) {
	t.Parallel()
	p := paramsTarea(t)
	p.Hora = nil
	p.Nota = strp("   ")
	tr, err := domain.NuevaTarea(p)
	require.NoError(t, err)
	assert.Nil(t, tr.Hora())
	assert.Nil(t, tr.Nota(), "una nota en blanco es sin nota")
}

func TestNuevaTarea_Rechazos(t *testing.T) {
	t.Parallel()
	casos := []struct {
		nombre string
		romper func(*domain.NuevaTareaParams)
		quiero error
	}{
		{"id cero", func(p *domain.NuevaTareaParams) { p.ID = uuid.Nil }, domain.ErrTareaIDRequerido},
		{"venta cero", func(p *domain.NuevaTareaParams) { p.VentaID = 0 }, domain.ErrTareaVentaInvalida},
		{"venta fuera de int32", func(p *domain.NuevaTareaParams) { p.VentaID = math.MaxInt32 + 1 }, domain.ErrTareaVentaInvalida},
		{"cliente cero", func(p *domain.NuevaTareaParams) { p.ClienteID = 0 }, domain.ErrTareaClienteInvalido},
		{"cliente fuera de int32", func(p *domain.NuevaTareaParams) { p.ClienteID = math.MaxInt32 + 1 }, domain.ErrTareaClienteInvalido},
		{"zona cero", func(p *domain.NuevaTareaParams) { p.ZonaClienteID = 0 }, domain.ErrTareaZonaInvalida},
		{"zona fuera de int32", func(p *domain.NuevaTareaParams) { p.ZonaClienteID = math.MaxInt32 + 1 }, domain.ErrTareaZonaInvalida},
		{"autor cero", func(p *domain.NuevaTareaParams) { p.Por = uuid.Nil }, domain.ErrTareaUsuarioRequerido},
		{"fecha mal formada", func(p *domain.NuevaTareaParams) { p.Fecha = "2026-10-2" }, domain.ErrTareaFechaInvalida},
		{"fecha inexistente", func(p *domain.NuevaTareaParams) { p.Fecha = "2026-02-30" }, domain.ErrTareaFechaInvalida},
		{"hora 25:00", func(p *domain.NuevaTareaParams) { p.Hora = strp("25:00") }, domain.ErrTareaHoraInvalida},
		{"hora sin cero", func(p *domain.NuevaTareaParams) { p.Hora = strp("9:30") }, domain.ErrTareaHoraInvalida},
		{"nota 501", func(p *domain.NuevaTareaParams) { p.Nota = strp(strings.Repeat("ñ", 501)) }, domain.ErrTareaNotaDemasiadoLarga},
		{"nota con NUL", func(p *domain.NuevaTareaParams) { p.Nota = strp("a\x00b") }, domain.ErrVisitaStringCaracteresInvalidos},
		{"se reemplaza a sí misma", func(p *domain.NuevaTareaParams) { id := p.ID; p.ReemplazaA = &id }, domain.ErrTareaReemplazaASiMisma},
	}
	for _, c := range casos {
		p := paramsTarea(t)
		c.romper(&p)
		tr, err := domain.NuevaTarea(p)
		require.ErrorIs(t, err, c.quiero, c.nombre)
		assert.Nil(t, tr, c.nombre)
	}
}

func TestNuevaTarea_Nota500CodepointsSeAcepta(t *testing.T) {
	t.Parallel()
	p := paramsTarea(t)
	p.Nota = strp(strings.Repeat("ñ", 500)) // 1000 bytes, 500 caracteres
	tr, err := domain.NuevaTarea(p)
	require.NoError(t, err)
	assert.Len(t, []rune(*tr.Nota()), 500)
}

func TestNuevaTarea_NotaSeNormalizaANFC(t *testing.T) {
	t.Parallel()
	p := paramsTarea(t)
	p.Nota = strp("María") // NFD
	tr, err := domain.NuevaTarea(p)
	require.NoError(t, err)
	assert.Equal(t, "María", *tr.Nota())
}

func TestTarea_MismoContenido(t *testing.T) {
	t.Parallel()
	base, err := domain.NuevaTarea(paramsTarea(t))
	require.NoError(t, err)

	// Mismo contenido aunque cambie lo que no es contenido (autor, instante)
	// y aunque la nota llegue en NFD: el reintento del escritorio es igual.
	p := paramsTarea(t)
	p.Nota = strp("la señora pidió que pasen temprano")
	p.Por = otroUsr
	p.Ahora = ahoraTarea.Add(time.Hour)
	igual, err := domain.NuevaTarea(p)
	require.NoError(t, err)
	assert.True(t, base.MismoContenido(igual))
	assert.True(t, igual.MismoContenido(base))

	otra := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	for nombre, romper := range map[string]func(*domain.NuevaTareaParams){
		"venta":       func(p *domain.NuevaTareaParams) { p.VentaID++ },
		"fecha":       func(p *domain.NuevaTareaParams) { p.Fecha = "2026-10-21" },
		"hora":        func(p *domain.NuevaTareaParams) { p.Hora = strp("10:31") },
		"sin hora":    func(p *domain.NuevaTareaParams) { p.Hora = nil },
		"nota":        func(p *domain.NuevaTareaParams) { p.Nota = strp("otra cosa") },
		"sin nota":    func(p *domain.NuevaTareaParams) { p.Nota = nil },
		"reemplaza_a": func(p *domain.NuevaTareaParams) { p.ReemplazaA = &otra },
	} {
		p := paramsTarea(t)
		romper(&p)
		distinta, err := domain.NuevaTarea(p)
		require.NoError(t, err, nombre)
		assert.False(t, base.MismoContenido(distinta), nombre)
		assert.False(t, distinta.MismoContenido(base), nombre)
	}
}

func TestTarea_CancelarEsIdempotente(t *testing.T) {
	t.Parallel()
	tr, err := domain.NuevaTarea(paramsTarea(t))
	require.NoError(t, err)
	primera := ahoraTarea.Add(time.Hour)
	require.True(t, tr.Cancelar(otroUsr, primera))
	require.NotNil(t, tr.CanceladaAt())
	assert.Equal(t, primera, *tr.CanceladaAt())
	assert.Equal(t, otroUsr, *tr.CanceladaBy())
	assert.Equal(t, primera, tr.UpdatedAt())
	assert.Equal(t, otroUsr, tr.UpdatedBy())
	assert.Equal(t, ahoraTarea, tr.CreatedAt(), "cancelar no toca CreatedAt")
	assert.Equal(t, oficina, tr.CreatedBy())

	segunda := primera.Add(time.Hour)
	assert.False(t, tr.Cancelar(oficina, segunda), "la segunda cancelación no cambia nada")
	assert.Equal(t, primera, *tr.CanceladaAt())
	assert.Equal(t, otroUsr, *tr.CanceladaBy())
	assert.Equal(t, primera, tr.UpdatedAt())
	assert.Equal(t, otroUsr, tr.UpdatedBy())
}

func TestTarea_GettersDevuelvenCopias(t *testing.T) {
	t.Parallel()
	otra := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	p := paramsTarea(t)
	p.ReemplazaA = &otra
	tr, err := domain.NuevaTarea(p)
	require.NoError(t, err)
	*tr.Nota() = "cambiada"
	*tr.ReemplazaA() = uuid.Nil
	assert.Equal(t, "la señora pidió que pasen temprano", *tr.Nota())
	assert.Equal(t, otra, *tr.ReemplazaA())
	otra = uuid.Nil
	assert.NotEqual(t, uuid.Nil, *tr.ReemplazaA(), "el constructor copia el puntero de entrada")
	require.True(t, tr.Cancelar(otroUsr, ahoraTarea.Add(time.Minute)))
	*tr.CanceladaAt() = time.Time{}
	*tr.CanceladaBy() = uuid.Nil
	assert.False(t, tr.CanceladaAt().IsZero())
	assert.Equal(t, otroUsr, *tr.CanceladaBy())
}

func TestRehydrateTarea_NoValidaYConservaTodo(t *testing.T) {
	t.Parallel()
	fecha, err := domain.ParseFechaCivil("2026-09-01") // pasada: rehidratar no valida
	require.NoError(t, err)
	hora, err := domain.ParseHoraCivil("08:00")
	require.NoError(t, err)
	cancelada := ahoraTarea.Add(2 * time.Hour)
	reemplaza := uuid.MustParse("55555555-5555-4555-8555-555555555555")
	tr := domain.RehydrateTarea(domain.RehydrateTareaParams{
		ID:            uuid.MustParse("44444444-4444-4444-8444-444444444444"),
		VentaID:       1,
		ClienteID:     2,
		ZonaClienteID: 3,
		Fecha:         fecha,
		Hora:          &hora,
		Nota:          strp("x"),
		ReemplazaA:    &reemplaza,
		CreatedAt:     ahoraTarea,
		CreatedBy:     oficina,
		UpdatedAt:     cancelada,
		UpdatedBy:     otroUsr,
		CanceladaAt:   &cancelada,
		CanceladaBy:   &otroUsr,
	})
	assert.Equal(t, "2026-09-01", tr.Fecha().String())
	assert.Equal(t, "08:00", tr.Hora().String())
	assert.Equal(t, reemplaza, *tr.ReemplazaA())
	assert.Equal(t, cancelada, *tr.CanceladaAt())
	assert.Equal(t, otroUsr, *tr.CanceladaBy())
	assert.Equal(t, cancelada, tr.UpdatedAt())
	assert.False(t, tr.Cancelar(oficina, cancelada.Add(time.Hour)), "rehidratada cancelada no se vuelve a cancelar")
}

func TestErroresDeTarea_CodigosYMensajes(t *testing.T) {
	t.Parallel()
	for _, err := range []error{
		domain.ErrTareaFechaPasada, domain.ErrTareaHoraInvalida, domain.ErrTareaContenidoDistinto,
		domain.ErrTareaReemplazaInexistente, domain.ErrTareaVentaNoEncontrada, domain.ErrTareaNoEncontrada,
		domain.ErrTareaNotaDemasiadoLarga, domain.ErrTareaYaExisteSinComparar,
	} {
		require.Error(t, err)
		require.NotErrorIs(t, err, domain.ErrTareaIDRequerido)
	}
	assert.Contains(t, domain.ErrTareaFechaPasada.Error(), "tarea_fecha_pasada")
	assert.Contains(t, domain.ErrTareaContenidoDistinto.Error(), "tarea_contenido_distinto")
	assert.Contains(t, domain.ErrTareaNoEncontrada.Error(), "tarea_no_encontrada")
	// E-VIS-107: el choque de PK sin fila legible es 409, no 422 ni 500.
	assert.Equal(t, apperror.KindConflict, domain.ErrTareaYaExisteSinComparar.Kind)
	assert.Equal(t, "tarea_already_exists", domain.ErrTareaYaExisteSinComparar.Code)
	assert.Equal(t, "la tarea ya existe", domain.ErrTareaYaExisteSinComparar.Message)
}
