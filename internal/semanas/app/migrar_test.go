package app_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/semanas/app"
	"github.com/abdimuy/msp-api/internal/semanas/domain"
	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

func nuevoMigrador(t *testing.T, fs *firestoreFalso, repo *repoFalso) *app.Migrador {
	t.Helper()
	lg, _ := nuevoLog()
	m, err := app.NewMigrador(proyectoDev, fs, repo, &relojFijo{t: ahora}, lg)
	require.NoError(t, err)
	return m
}

func TestMigrar_CreaCalendarioYSemanaExacta(t *testing.T) {
	t.Parallel()
	inicio := ahora.Add(-5 * 24 * time.Hour)
	escrito := ahora.Add(-4 * 24 * time.Hour)
	fs := &firestoreFalso{lista: []outbound.UsuarioFirestore{usuario("ana", inicio, escrito)}}
	repo := nuevoRepo()

	res, err := nuevoMigrador(t, fs, repo).Migrar(context.Background(), false)
	require.NoError(t, err)

	assert.Equal(t, 1, res.Usuarios)
	assert.Equal(t, 1, res.Creados)
	assert.Zero(t, res.Errores+res.Omitidos+res.YaExistian)
	cal := repo.Cal(t, "ana")
	v := cal.SemanaVigente()
	require.NotNil(t, v)
	assert.Equal(t, domain.OrigenMigracion, v.Origen())
	assert.Equal(t, domain.PrecisionExacta, v.Precision(), "esta semana cuenta para dinero")
	assert.True(t, v.Inicio().Equal(inicio))
	evs := repo.EventosDe("ana")
	require.Len(t, evs, 1)
	assert.Equal(t, domain.TipoMigrada, evs[0].Tipo())
	assert.Equal(t, domain.EventoIDMigracion("ana", inicio), evs[0].ID())
	assert.Contains(t, evs[0].Datos(), escrito.Format(time.RFC3339Nano), "el update_time del documento queda en la bitácora")
	require.NoError(t, domain.Verificar(cal))
}

func TestMigrar_Idempotente_DosCorridasNoDuplican(t *testing.T) {
	t.Parallel()
	fs := &firestoreFalso{}
	for _, uid := range uids(5) {
		fs.Poner(usuario(uid, ahora.Add(-6*24*time.Hour), ahora.Add(-time.Hour)))
	}
	fs.Poner(outbound.UsuarioFirestore{UID: "sin-fecha", ActualizadoEn: ahora})
	repo := nuevoRepo()
	m := nuevoMigrador(t, fs, repo)

	r1, err := m.Migrar(context.Background(), false)
	require.NoError(t, err)
	assert.Equal(t, 5, r1.Creados)
	assert.Equal(t, 1, r1.CalendariosSinSemana)
	eventos, calendarios, guardados := repo.TotalEventos(), repo.Calendarios(), repo.Guardados()

	r2, err := m.Migrar(context.Background(), false)
	require.NoError(t, err)
	assert.Zero(t, r2.Creados+r2.CalendariosSinSemana, "la segunda corrida no crea nada")
	assert.Equal(t, 6, r2.YaExistian)
	assert.Equal(t, eventos, repo.TotalEventos())
	assert.Equal(t, calendarios, repo.Calendarios())
	assert.Equal(t, guardados, repo.Guardados(), "ni siquiera escribe")
}

func TestMigrar_UsuarioSinFecha_CalendarioSinSemana(t *testing.T) {
	t.Parallel()
	fs := &firestoreFalso{lista: []outbound.UsuarioFirestore{{UID: "luis", ActualizadoEn: ahora}}}
	repo := nuevoRepo()
	res, err := nuevoMigrador(t, fs, repo).Migrar(context.Background(), false)
	require.NoError(t, err)
	assert.Equal(t, 1, res.CalendariosSinSemana)
	assert.Zero(t, res.Creados)
	cal := repo.Cal(t, "luis")
	assert.Nil(t, cal.SemanaVigente(), "sin fecha no se inventa una semana")
	assert.Empty(t, repo.EventosDe("luis"))
	require.NoError(t, domain.Verificar(cal))
}

func TestMigrar_DryRun_ContabilizaPeroNoEscribe(t *testing.T) {
	t.Parallel()
	fs := &firestoreFalso{lista: []outbound.UsuarioFirestore{
		usuario("ana", ahora.Add(-5*24*time.Hour), ahora),
		usuario("beto", ahora.Add(-6*24*time.Hour), ahora),
		{UID: "sin-fecha"},
	}}
	repo := nuevoRepo()
	res, err := nuevoMigrador(t, fs, repo).Migrar(context.Background(), true)
	require.NoError(t, err)
	assert.True(t, res.DryRun)
	assert.Equal(t, 2, res.Creados)
	assert.Equal(t, 1, res.CalendariosSinSemana)
	assert.Zero(t, repo.llamadasGuardar, "dry-run jamás llama a Guardar")
	assert.Zero(t, repo.Calendarios())

	// Y lo que dijo que haría es lo que luego hace.
	enReal, err := nuevoMigrador(t, fs, repo).Migrar(context.Background(), false)
	require.NoError(t, err)
	res.DryRun = false
	assert.Equal(t, res, enReal)
}

func TestMigrar_Omitidos_FechaIlegibleImposibleOFutura(t *testing.T) {
	t.Parallel()
	fs := &firestoreFalso{lista: []outbound.UsuarioFirestore{
		{UID: "basura", Ilegible: true},
		usuario("epoca", time.Unix(0, 0), ahora),
		usuario("futuro", ahora.Add(48*time.Hour), ahora),
		usuario("bueno", ahora.Add(-24*time.Hour), ahora),
	}}
	repo := nuevoRepo()
	res, err := nuevoMigrador(t, fs, repo).Migrar(context.Background(), false)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Creados)
	assert.Equal(t, 3, res.Omitidos)
	assert.Zero(t, res.Errores)
	motivos := map[string]string{}
	for _, i := range res.Incidencias {
		motivos[i.UID] = i.Motivo
	}
	assert.Equal(t, "fecha_ilegible", motivos["basura"])
	assert.Equal(t, domain.ErrExternalValueInvalid.Code, motivos["epoca"])
	assert.Equal(t, domain.ErrStartInFuture.Code, motivos["futuro"])
	assert.Equal(t, 1, repo.Calendarios(), "los omitidos no dejan calendario a medias")
}

func TestMigrar_CalendarioConOtrasSemanas_SeOmite(t *testing.T) {
	t.Parallel()
	repo := nuevoRepo()
	viejo := ahora.Add(-30 * 24 * time.Hour)
	fs := &firestoreFalso{lista: []outbound.UsuarioFirestore{usuario("ana", viejo, ahora)}}
	_, err := nuevoMigrador(t, fs, repo).Migrar(context.Background(), false)
	require.NoError(t, err)
	// Firestore cambió después: ya no es la misma migración. No se toca (eso es del vigilante).
	fs.Poner(usuario("ana", ahora.Add(-2*24*time.Hour), ahora))
	res, err := nuevoMigrador(t, fs, repo).Migrar(context.Background(), false)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Omitidos)
	assert.Equal(t, domain.ErrCalendarNotEmpty.Code, res.Incidencias[0].Motivo)
	assert.Equal(t, 1, repo.TotalEventos())
}

func TestMigrar_PrecisionDeNanosegundos(t *testing.T) {
	t.Parallel()
	conNanos := ahora.Add(-24 * time.Hour).Add(123_456_789 * time.Nanosecond)
	fs := &firestoreFalso{lista: []outbound.UsuarioFirestore{usuario("ana", conNanos, ahora)}}
	repo := nuevoRepo()
	_, err := nuevoMigrador(t, fs, repo).Migrar(context.Background(), false)
	require.NoError(t, err)
	truncado := conNanos.Truncate(100 * time.Microsecond)
	assert.True(t, repo.Cal(t, "ana").SemanaVigente().Inicio().Equal(truncado),
		"Firebird guarda 100 µs: se trunca antes para que el valor guardado sea el leído")
	assert.Equal(t, domain.EventoIDMigracion("ana", truncado), repo.EventosDe("ana")[0].ID())
}

func TestMigrar_ErroresPorUsuarioNoDetienenLaCorrida(t *testing.T) {
	t.Parallel()
	fs := &firestoreFalso{lista: []outbound.UsuarioFirestore{
		usuario("a1", ahora.Add(-24*time.Hour), ahora),
		usuario("a2", ahora.Add(-24*time.Hour), ahora),
	}}
	repo := nuevoRepo()
	repo.errGuardar = []error{errBoom} // el primer guardado falla
	res, err := nuevoMigrador(t, fs, repo).Migrar(context.Background(), false)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Errores)
	assert.Equal(t, 1, res.Creados)
	require.Len(t, res.Incidencias, 1)
	assert.Equal(t, "a1", res.Incidencias[0].UID)
}

func TestMigrar_CarreraAlGuardar_ReintentaYNoDuplica(t *testing.T) {
	t.Parallel()
	fs := &firestoreFalso{lista: []outbound.UsuarioFirestore{usuario("ana", ahora.Add(-24*time.Hour), ahora)}}
	repo := nuevoRepo()
	repo.errGuardar = []error{domain.ErrCalendarVersionConflict}
	res, err := nuevoMigrador(t, fs, repo).Migrar(context.Background(), false)
	require.NoError(t, err)
	assert.Equal(t, 1, res.Creados)
	assert.Equal(t, 1, repo.TotalEventos())
}

func TestMigrar_LecturaDeFirestoreFalla(t *testing.T) {
	t.Parallel()
	fs := &firestoreFalso{errListar: errBoom}
	_, err := nuevoMigrador(t, fs, nuevoRepo()).Migrar(context.Background(), false)
	require.ErrorIs(t, err, errBoom)
}

func TestMigrar_ContextoCancelado(t *testing.T) {
	t.Parallel()
	fs := &firestoreFalso{lista: []outbound.UsuarioFirestore{usuario("ana", ahora.Add(-24*time.Hour), ahora)}}
	repo := nuevoRepo()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := nuevoMigrador(t, fs, repo).Migrar(ctx, false)
	require.ErrorIs(t, err, context.Canceled)
	assert.Zero(t, repo.Calendarios())
}

// Guardia de producción: ni siquiera se construye.
func TestNewMigrador_GuardiaDeProduccion(t *testing.T) {
	t.Parallel()
	for _, p := range []string{"msp-db-1c2ce", " MSP-DB-1C2CE "} {
		m, err := app.NewMigrador(p, &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, nil)
		require.ErrorIs(t, err, outbound.ErrProyectoProduccionVedado, p)
		assert.Nil(t, m)
	}
	_, err := app.NewMigrador("", &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, nil)
	require.ErrorIs(t, err, outbound.ErrProyectoNoAutorizado)
}

const lineaModoProduccion = "semanas: modo producción habilitado explícitamente"

// Con la opción explícita, producción se permite y deja la línea en el log;
// sin ella, sigue vedada.
func TestNewMigrador_OpcionDeProduccion(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	lg := slog.New(slog.NewTextHandler(&buf, nil))
	m, err := app.NewMigrador("msp-db-1c2ce", &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, lg, outbound.PermitirProduccion())
	require.NoError(t, err)
	assert.NotNil(t, m)
	assert.Contains(t, buf.String(), lineaModoProduccion)

	_, err = app.NewMigrador("msp-db-1c2ce", &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, lg)
	require.ErrorIs(t, err, outbound.ErrProyectoProduccionVedado)

	buf.Reset()
	_, err = app.NewMigrador(proyectoDev, &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, lg, outbound.PermitirProduccion())
	require.NoError(t, err)
	assert.NotContains(t, buf.String(), lineaModoProduccion, "en dev no hay modo producción")
	_, err = app.NewMigrador("otro", &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, lg, outbound.PermitirProduccion())
	require.ErrorIs(t, err, outbound.ErrProyectoNoAutorizado)
}
