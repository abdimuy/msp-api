package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
)

func TestEnums_Valid(t *testing.T) {
	t.Parallel()
	assert.True(t, domain.EstadoAbierta.Valid() && domain.EstadoCerrada.Valid() && domain.EstadoAnulada.Valid())
	assert.False(t, domain.Estado("x").Valid())
	assert.True(t, domain.MotivoFin("").Valid() && domain.MotivoFinBaja.Valid() && domain.MotivoFinSiguiente.Valid())
	assert.False(t, domain.MotivoFin("x").Valid())
	for _, o := range []domain.Origen{
		domain.OrigenTelefono, domain.OrigenOficina, domain.OrigenAlta,
		domain.OrigenMigracion, domain.OrigenReconstruida, domain.OrigenExterno,
	} {
		assert.True(t, o.Valid(), o)
	}
	assert.False(t, domain.Origen("x").Valid())
	assert.True(t, domain.PrecisionExacta.Valid() && domain.PrecisionAproximada.Valid())
	assert.False(t, domain.Precision("x").Valid())
	for _, r := range []domain.Revision{
		"", domain.RevisionSinConfirmar, domain.RevisionRelojDesfasado,
		domain.RevisionFueraDePolitica, domain.RevisionLlegadaTardia, domain.RevisionExternoSinReglas,
	} {
		assert.True(t, r.Valid(), r)
	}
	assert.False(t, domain.Revision("x").Valid())
	assert.True(t, domain.UsuarioActivo.Valid() && domain.UsuarioBaja.Valid() && domain.UsuarioBorrado.Valid())
	assert.False(t, domain.EstadoUsuario("x").Valid())
	for _, tp := range []domain.TipoEvento{
		domain.TipoIniciada, domain.TipoCorregida, domain.TipoAnulada,
		domain.TipoRegistradaOficina, domain.TipoCerradaPorBaja, domain.TipoReactivado, domain.TipoAlta,
		domain.TipoMigrada, domain.TipoReconstruida, domain.TipoExternaIncorporada, domain.TipoExternaRechazada,
		domain.TipoRechazada, domain.TipoEspejoEscrito,
	} {
		assert.True(t, tp.Valid(), tp)
	}
	assert.False(t, domain.TipoEvento("x").Valid())
	assert.True(t, domain.ResultadoAplicado.Valid() && domain.ResultadoRechazado.Valid() && domain.ResultadoSinCambio.Valid())
	assert.False(t, domain.Resultado("x").Valid())
	for _, c := range []domain.Canal{domain.CanalTelefono, domain.CanalEscritorio, domain.CanalSistema, domain.CanalFirestore} {
		assert.True(t, c.Valid(), c)
	}
	assert.False(t, domain.Canal("x").Valid())
}

func TestHydrate_RoundTripDeTodosLosCampos(t *testing.T) {
	t.Parallel()
	zona, cob := 7, 9
	id, creador, evID, vec := uuid.New(), uuid.New(), uuid.New(), uuid.New()
	cliente := t0.Add(-time.Minute)
	anulada := t0.Add(time.Minute)
	f := t0.Add(24 * time.Hour)
	// Un instante con zona de CDMX: el dominio lo normaliza a UTC.
	cdmx, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	s := domain.HydrateSemana(domain.HydrateSemanaParams{
		ID: id, UID: uidPrueba, Inicio: t0.In(cdmx), Fin: &f, Estado: domain.EstadoAnulada, MotivoFin: domain.MotivoFinSiguiente,
		InicioOriginal: t0, InicioCliente: &cliente, Origen: domain.OrigenTelefono, Precision: domain.PrecisionAproximada,
		ZonaClienteID: &zona, CobradorID: &cob, EventoCreadorID: creador, CreadaPor: "u1", AnuladaEn: &anulada,
		AnuladaPor: "u2", MotivoAnulacion: "por error", Revision: domain.RevisionSinConfirmar, CreatedAt: t0, UpdatedAt: anulada,
	})
	assert.Equal(t, id, s.ID())
	assert.Equal(t, uidPrueba, s.UID())
	assert.Equal(t, time.UTC, s.Inicio().Location())
	assert.True(t, s.Inicio().Equal(t0))
	assert.True(t, s.Fin().Equal(f))
	assert.True(t, s.InicioCliente().Equal(cliente))
	assert.Equal(t, 7, *s.ZonaClienteID())
	assert.Equal(t, 9, *s.CobradorID())
	assert.True(t, s.AnuladaEn().Equal(anulada))
	assert.Equal(t, "u2", s.AnuladaPor())
	assert.Equal(t, "por error", s.MotivoAnulacion())
	assert.Equal(t, "u1", s.CreadaPor())
	assert.Equal(t, creador, s.EventoCreadorID())
	assert.Equal(t, domain.MotivoFinSiguiente, s.MotivoFin())
	assert.Equal(t, domain.RevisionSinConfirmar, s.Revision())
	assert.Equal(t, domain.PrecisionAproximada, s.Precision())
	assert.True(t, s.CreatedAt().Equal(t0))
	assert.True(t, s.UpdatedAt().Equal(anulada))
	assert.False(t, s.EsValida())
	assert.False(t, s.Contiene(t0.Add(time.Hour)), "una anulada no contiene nada")
	// El getter devuelve copia: mutar no altera la semana.
	*s.Fin() = t0
	assert.True(t, s.Fin().Equal(f))

	vigente := uuid.New()
	espejo := domain.Espejo{Valor: &t0, EscritoEn: &t0, LeidoValor: &t0, LeidoEn: &t0, Deriva: true}
	uu := uuid.New()
	c := domain.HydrateCalendario(domain.HydrateCalendarioParams{
		UID: uidPrueba, UsuarioID: &uu, Version: 4, UltimaSecuencia: 6, SemanaVigenteID: &vigente,
		EstadoUsuario: domain.UsuarioBaja, Espejo: espejo, CreatedAt: t0, UpdatedAt: anulada, Semanas: []*domain.Semana{s},
	})
	assert.Equal(t, uidPrueba, c.UID())
	assert.Equal(t, uu, *c.UsuarioID())
	assert.Equal(t, 4, c.Version())
	assert.Equal(t, 4, c.VersionBase())
	assert.Equal(t, 6, c.UltimaSecuencia())
	assert.Equal(t, vigente, *c.SemanaVigenteID())
	assert.Equal(t, domain.UsuarioBaja, c.EstadoUsuario())
	assert.Equal(t, espejo, c.Espejo())
	assert.True(t, c.CreatedAt().Equal(t0))
	assert.True(t, c.UpdatedAt().Equal(anulada))
	assert.False(t, c.EsNuevo())
	n := 0
	for range c.Semanas() {
		n++
		break // corta la iteración: cubre el retorno temprano
	}
	assert.Equal(t, 1, n)

	semID, base, vecID := uuid.New(), uuid.New(), vec
	conf := true
	e := domain.HydrateEvento(domain.HydrateEventoParams{
		ID: evID, UID: uidPrueba, Secuencia: 3, Tipo: domain.TipoCorregida, Resultado: domain.ResultadoRechazado,
		CodigoRechazo: "x", SemanaID: &semID, SemanaBaseID: &base, InicioAntes: &t0, InicioDespues: &f, FinAntes: &t0,
		FinDespues: &f, VecinaID: &vecID, VecinaFinAntes: &t0, VecinaFinDespues: &f, VersionAntes: 1, VersionDespues: 2,
		ActorUID: "a", ActorRol: "oficina", Canal: domain.CanalEscritorio, DispositivoID: "d", AppVersion: "2.0",
		CapturadoEnCliente: &t0, EnviadoEnCliente: &f, RecibidoEn: t0.In(cdmx), Confirmado: &conf, Motivo: "m",
		Huella: "h", Datos: "{}", CreatedAt: f,
	})
	assert.Equal(t, evID, e.ID())
	assert.Equal(t, uidPrueba, e.UID())
	assert.Equal(t, 3, e.Secuencia())
	assert.Equal(t, domain.TipoCorregida, e.Tipo())
	assert.Equal(t, domain.ResultadoRechazado, e.Resultado())
	assert.Equal(t, "x", e.CodigoRechazo())
	assert.Equal(t, semID, *e.SemanaID())
	assert.Equal(t, base, *e.SemanaBaseID())
	assert.True(t, e.InicioAntes().Equal(t0) && e.InicioDespues().Equal(f))
	assert.True(t, e.FinAntes().Equal(t0) && e.FinDespues().Equal(f))
	assert.Equal(t, vecID, *e.VecinaID())
	assert.True(t, e.VecinaFinAntes().Equal(t0) && e.VecinaFinDespues().Equal(f))
	assert.Equal(t, 1, e.VersionAntes())
	assert.Equal(t, 2, e.VersionDespues())
	assert.Equal(t, "a", e.ActorUID())
	assert.Equal(t, "oficina", e.ActorRol())
	assert.Equal(t, domain.CanalEscritorio, e.Canal())
	assert.Equal(t, "d", e.DispositivoID())
	assert.Equal(t, "2.0", e.AppVersion())
	assert.True(t, e.CapturadoEnCliente().Equal(t0) && e.EnviadoEnCliente().Equal(f))
	assert.Equal(t, time.UTC, e.RecibidoEn().Location())
	assert.True(t, *e.Confirmado())
	assert.Equal(t, "m", e.Motivo())
	assert.Equal(t, "h", e.Huella())
	assert.Equal(t, "{}", e.Datos())
	assert.True(t, e.CreatedAt().Equal(f))
}

func TestVerificar_CamposInvalidos(t *testing.T) {
	t.Parallel()
	rota := func(mut func(p *domain.HydrateSemanaParams)) *domain.CalendarioDeSemanas {
		p := domain.HydrateSemanaParams{
			ID: uuid.New(), UID: uidPrueba, Inicio: dias(-7), Estado: domain.EstadoAbierta, InicioOriginal: dias(-7),
			Origen: domain.OrigenMigracion, Precision: domain.PrecisionExacta, EventoCreadorID: uuid.New(), CreadaPor: "s",
		}
		mut(&p)
		id := p.ID
		return domain.HydrateCalendario(domain.HydrateCalendarioParams{
			UID: uidPrueba, SemanaVigenteID: &id, EstadoUsuario: domain.UsuarioActivo, Semanas: []*domain.Semana{domain.HydrateSemana(p)},
		})
	}
	for nombre, c := range map[string]*domain.CalendarioDeSemanas{
		"estado de usuario":   domain.HydrateCalendario(domain.HydrateCalendarioParams{UID: uidPrueba, EstadoUsuario: "x"}),
		"versión negativa":    domain.HydrateCalendario(domain.HydrateCalendarioParams{UID: uidPrueba, EstadoUsuario: domain.UsuarioActivo, Version: -1}),
		"secuencia negativa":  domain.HydrateCalendario(domain.HydrateCalendarioParams{UID: uidPrueba, EstadoUsuario: domain.UsuarioActivo, UltimaSecuencia: -1}),
		"origen":              rota(func(p *domain.HydrateSemanaParams) { p.Origen = "x" }),
		"precisión":           rota(func(p *domain.HydrateSemanaParams) { p.Precision = "x" }),
		"revisión":            rota(func(p *domain.HydrateSemanaParams) { p.Revision = "x" }),
		"motivo fin":          rota(func(p *domain.HydrateSemanaParams) { p.MotivoFin = "x" }),
		"estado":              rota(func(p *domain.HydrateSemanaParams) { p.Estado = "x" }),
		"id nulo":             rota(func(p *domain.HydrateSemanaParams) { p.ID = uuid.Nil }),
		"evento creador nulo": rota(func(p *domain.HydrateSemanaParams) { p.EventoCreadorID = uuid.Nil }),
		"anulada sin fecha":   rota(func(p *domain.HydrateSemanaParams) { p.Estado = domain.EstadoAnulada }),
	} {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			err := domain.Verificar(c)
			require.ErrorIs(t, err, domain.ErrWeekInvalid)
			assert.Empty(t, domain.InvarianteDe(err))
		})
	}
	// Cerrada en medio sin motivo de fin.
	c := calendarioDe(domain.UsuarioActivo,
		spec{inicio: dias(-14), fin: tp(dias(-7)), estado: domain.EstadoCerrada},
		spec{inicio: dias(-7), estado: domain.EstadoAbierta})
	require.ErrorIs(t, domain.Verificar(c), domain.ErrWeekInvalid)
}

func TestInvarianteDe_OtrosErrores(t *testing.T) {
	t.Parallel()
	assert.Empty(t, domain.InvarianteDe(nil))
	assert.Empty(t, domain.InvarianteDe(domain.ErrUserOnLeave))
	assert.Empty(t, domain.InvarianteDe(assert.AnError))
}

func TestPendientes_SeCopianYSeLimpian(t *testing.T) {
	t.Parallel()
	c := migrado(t, t0.Add(-7*24*time.Hour), t0)
	p := c.PendingEventos()
	require.Len(t, p, 1)
	p[0] = nil
	require.NotNil(t, c.PendingEventos()[0], "devuelve copia")
	c.ClearPendingEventos()
	assert.Empty(t, c.PendingEventos())
}

func TestTopeFuturo_Configurable(t *testing.T) {
	t.Parallel()
	c := nuevoCalendario(t, t0)
	_, err := c.IncorporarMigracion(domain.MigracionParams{Valor: t0.Add(30 * time.Second), Ahora: t0, TopeFuturo: 10 * time.Second})
	require.ErrorIs(t, err, domain.ErrStartInFuture)
	_, err = c.IncorporarMigracion(domain.MigracionParams{Valor: t0.Add(30 * time.Second), Ahora: t0, TopeFuturo: time.Minute})
	require.NoError(t, err)
}

func TestMigracion_UsuarioEnBaja(t *testing.T) {
	t.Parallel()
	c := domain.HydrateCalendario(domain.HydrateCalendarioParams{UID: uidPrueba, EstadoUsuario: domain.UsuarioBorrado})
	_, err := c.IncorporarMigracion(domain.MigracionParams{Valor: t0.Add(-time.Hour), Ahora: t0})
	require.ErrorIs(t, err, domain.ErrUserOnLeave)
}

func TestReproducirBitacora_Errores(t *testing.T) {
	t.Parallel()
	_, err := domain.ReproducirBitacora("", nil)
	require.ErrorIs(t, err, domain.ErrCalendarUIDRequired)

	c := migrado(t, t0.Add(-7*24*time.Hour), t0)
	_, err = c.IncorporarInicioExterno(externo(t0.Add(-time.Minute), t0, t0))
	require.NoError(t, err)
	evs := c.PendingEventos()

	_, err = domain.ReproducirBitacora(uidPrueba, evs[1:])
	assert.Equal(t, "I9", domain.InvarianteDe(err), "falta el evento 1")
	_, err = domain.ReproducirBitacora("otro", evs)
	assert.Equal(t, "I9", domain.InvarianteDe(err), "eventos de otro usuario")

	roto := domain.HydrateEvento(domain.HydrateEventoParams{
		ID: uuid.New(), UID: uidPrueba, Secuencia: 1, Tipo: domain.TipoMigrada, Resultado: domain.ResultadoAplicado,
		Datos: "no es json", RecibidoEn: t0, CreatedAt: t0,
	})
	_, err = domain.ReproducirBitacora(uidPrueba, []*domain.EventoDeSemana{roto})
	require.ErrorIs(t, err, domain.ErrEventInvalid)

	malID := domain.HydrateEvento(domain.HydrateEventoParams{
		ID: uuid.New(), UID: uidPrueba, Secuencia: 1, Tipo: domain.TipoMigrada, Resultado: domain.ResultadoAplicado,
		Datos: `{"semanas_despues":[{"id":"no-uuid"}]}`, RecibidoEn: t0, CreatedAt: t0,
	})
	_, err = domain.ReproducirBitacora(uidPrueba, []*domain.EventoDeSemana{malID})
	require.ErrorIs(t, err, domain.ErrEventInvalid)

	badTime := domain.HydrateEvento(domain.HydrateEventoParams{
		ID: uuid.New(), UID: uidPrueba, Secuencia: 1, Tipo: domain.TipoMigrada, Resultado: domain.ResultadoAplicado,
		Datos:      `{"semanas_despues":[{"id":"` + uuid.NewString() + `","evento_creador_id":"` + uuid.NewString() + `","inicio":"ayer"}]}`,
		RecibidoEn: t0, CreatedAt: t0,
	})
	_, err = domain.ReproducirBitacora(uidPrueba, []*domain.EventoDeSemana{badTime})
	require.ErrorIs(t, err, domain.ErrEventInvalid)

	badCreator := domain.HydrateEvento(domain.HydrateEventoParams{
		ID: uuid.New(), UID: uidPrueba, Secuencia: 1, Tipo: domain.TipoMigrada, Resultado: domain.ResultadoAplicado,
		Datos: `{"semanas_despues":[{"id":"` + uuid.NewString() + `","evento_creador_id":"x"}]}`, RecibidoEn: t0, CreatedAt: t0,
	})
	_, err = domain.ReproducirBitacora(uidPrueba, []*domain.EventoDeSemana{badCreator})
	require.ErrorIs(t, err, domain.ErrEventInvalid)
}

func TestMismoEstado_DetectaDiferencias(t *testing.T) {
	t.Parallel()
	a := migrado(t, t0.Add(-7*24*time.Hour), t0)
	rep := func(c *domain.CalendarioDeSemanas) *domain.CalendarioDeSemanas {
		r, err := domain.ReproducirBitacora(uidPrueba, c.PendingEventos())
		require.NoError(t, err)
		return r
	}
	require.True(t, domain.MismoEstado(a, rep(a)))

	b := migrado(t, t0.Add(-7*24*time.Hour), t0) // otra semana (otro UUID)
	require.False(t, domain.MismoEstado(a, b), "otra semana")
	_, err := b.IncorporarInicioExterno(externo(t0.Add(-time.Minute), t0, t0))
	require.NoError(t, err)
	require.False(t, domain.MismoEstado(a, b), "versión y cantidad de semanas")
	// vigente distinto con las mismas semanas
	c := rep(b)
	require.True(t, domain.MismoEstado(b, c))
	vac := domain.HydrateCalendario(domain.HydrateCalendarioParams{UID: uidPrueba, EstadoUsuario: domain.UsuarioActivo})
	require.False(t, domain.MismoEstado(a, vac))
	otro := domain.HydrateCalendario(domain.HydrateCalendarioParams{UID: "otro", EstadoUsuario: domain.UsuarioActivo})
	require.False(t, domain.MismoEstado(vac, otro))
}
