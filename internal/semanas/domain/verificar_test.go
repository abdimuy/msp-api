package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
)

// spec describe una semana armada a mano para construir calendarios rotos.
type spec struct {
	inicio    time.Time
	fin       *time.Time
	estado    domain.Estado
	motivo    domain.MotivoFin
	precision domain.Precision
	uid       string
}

func tp(t time.Time) *time.Time { return &t }

func semanaDe(s spec) *domain.Semana {
	uid := s.uid
	if uid == "" {
		uid = uidPrueba
	}
	prec := s.precision
	if prec == "" {
		prec = domain.PrecisionExacta
	}
	var anulada *time.Time
	if s.estado == domain.EstadoAnulada {
		anulada = tp(t0)
	}
	return domain.HydrateSemana(domain.HydrateSemanaParams{
		ID: uuid.New(), UID: uid, Inicio: s.inicio, Fin: s.fin, Estado: s.estado, MotivoFin: s.motivo,
		InicioOriginal: s.inicio, Origen: domain.OrigenMigracion, Precision: prec,
		EventoCreadorID: uuid.New(), CreadaPor: domain.ActorSistema, AnuladaEn: anulada,
		CreatedAt: t0, UpdatedAt: t0,
	})
}

func calendarioDe(est domain.EstadoUsuario, specs ...spec) *domain.CalendarioDeSemanas {
	var semanas []*domain.Semana
	var vigente *uuid.UUID
	for _, sp := range specs {
		s := semanaDe(sp)
		semanas = append(semanas, s)
		if s.Estado() == domain.EstadoAbierta {
			id := s.ID()
			vigente = &id
		}
	}
	return domain.HydrateCalendario(domain.HydrateCalendarioParams{
		UID: uidPrueba, Version: len(specs), UltimaSecuencia: len(specs), SemanaVigenteID: vigente,
		EstadoUsuario: est, CreatedAt: t0, UpdatedAt: t0, Semanas: semanas,
	})
}

func dias(n int) time.Time { return t0.Add(time.Duration(n) * 24 * time.Hour) }

func TestVerificar_Valido(t *testing.T) {
	t.Parallel()
	c := calendarioDe(domain.UsuarioActivo,
		spec{inicio: dias(-14), fin: tp(dias(-7)), estado: domain.EstadoCerrada, motivo: domain.MotivoFinSiguiente},
		spec{inicio: dias(-7), estado: domain.EstadoAbierta},
	)
	require.NoError(t, domain.Verificar(c))
	require.NoError(t, domain.Verificar(calendarioDe(domain.UsuarioActivo)), "vacío es válido")
}

func TestVerificar_CadaInvarianteSeDetecta(t *testing.T) {
	t.Parallel()
	cerrada := func(ini, fn time.Time, m domain.MotivoFin) spec {
		return spec{inicio: ini, fin: tp(fn), estado: domain.EstadoCerrada, motivo: m}
	}
	abierta := func(ini time.Time) spec { return spec{inicio: ini, estado: domain.EstadoAbierta} }
	casos := []struct {
		nombre string
		inv    string
		cal    *domain.CalendarioDeSemanas
	}{
		{"I1 se encima", "I1", calendarioDe(domain.UsuarioActivo,
			cerrada(dias(-14), dias(-6), domain.MotivoFinSiguiente), abierta(dias(-7)))},
		{"I2 hueco sin baja", "I2", calendarioDe(domain.UsuarioActivo,
			cerrada(dias(-14), dias(-9), domain.MotivoFinSiguiente), abierta(dias(-7)))},
		{"I4 dos abiertas", "I4", calendarioDe(domain.UsuarioActivo, abierta(dias(-14)), abierta(dias(-7)))},
		{"I4 la última cerrada sin baja", "I4", calendarioDe(domain.UsuarioActivo,
			cerrada(dias(-14), dias(-7), domain.MotivoFinSiguiente))},
		{"I5 abierta con FIN", "I5", calendarioDe(domain.UsuarioActivo,
			spec{inicio: dias(-7), fin: tp(dias(-1)), estado: domain.EstadoAbierta})},
		{"I5 cerrada sin FIN", "I5", calendarioDe(domain.UsuarioActivo,
			spec{inicio: dias(-7), estado: domain.EstadoCerrada, motivo: domain.MotivoFinBaja})},
		{"I5 FIN no posterior al inicio", "I5", calendarioDe(domain.UsuarioActivo,
			cerrada(dias(-7), dias(-7), domain.MotivoFinBaja))},
		{"I6 inicios que no crecen", "I6", calendarioDe(domain.UsuarioActivo,
			cerrada(dias(-7), dias(-3), domain.MotivoFinSiguiente), abierta(dias(-7)))},
		{"I15 aproximada después de exacta", "I15", calendarioDe(domain.UsuarioActivo,
			cerrada(dias(-14), dias(-7), domain.MotivoFinSiguiente),
			spec{inicio: dias(-7), estado: domain.EstadoAbierta, precision: domain.PrecisionAproximada})},
		{"I18 baja con abierta", "I18", calendarioDe(domain.UsuarioBaja, abierta(dias(-7)))},
		{"I19 antes de 2020", "I19", calendarioDe(domain.UsuarioActivo, abierta(time.Date(2019, 6, 1, 0, 0, 0, 0, time.UTC)))},
		{"I20 semana de otro usuario", "I20", calendarioDe(domain.UsuarioActivo,
			spec{inicio: dias(-7), estado: domain.EstadoAbierta, uid: "otro-uid"})},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			err := domain.Verificar(tc.cal)
			require.Error(t, err)
			assert.Equal(t, tc.inv, domain.InvarianteDe(err), err.Error())
		})
	}
}

func TestVerificar_AnuladasNoCuentan(t *testing.T) {
	t.Parallel()
	// Una anulada puede compartir instante con la que la reemplaza y estar antes de 2020.
	c := calendarioDe(domain.UsuarioActivo,
		spec{inicio: time.Date(2019, 1, 1, 0, 0, 0, 0, time.UTC), estado: domain.EstadoAnulada},
		spec{inicio: dias(-7), estado: domain.EstadoAnulada},
		spec{inicio: dias(-7), estado: domain.EstadoAbierta},
	)
	require.NoError(t, domain.Verificar(c))
	assert.Nil(t, c.SemanaQueContiene(dias(-8)), "I8: la anulada no contiene instantes")
	assert.NotNil(t, c.SemanaQueContiene(dias(-6)))
}

func TestVerificar_BajaDeclaraElHueco(t *testing.T) {
	t.Parallel()
	c := calendarioDe(domain.UsuarioActivo,
		spec{inicio: dias(-30), fin: tp(dias(-20)), estado: domain.EstadoCerrada, motivo: domain.MotivoFinBaja},
		spec{inicio: dias(-5), estado: domain.EstadoAbierta},
	)
	require.NoError(t, domain.Verificar(c), "I2 no aplica tras una baja")
	assert.Nil(t, c.SemanaQueContiene(dias(-10)), "el hueco de baja no pertenece a ninguna semana")
}

func TestVerificar_ReactivadoSinSemana(t *testing.T) {
	t.Parallel()
	c := calendarioDe(domain.UsuarioActivo,
		spec{inicio: dias(-30), fin: tp(dias(-20)), estado: domain.EstadoCerrada, motivo: domain.MotivoFinBaja})
	require.NoError(t, domain.Verificar(c))
}

func TestVerificarInmutables_I14(t *testing.T) {
	t.Parallel()
	mk := func(mut func(p *domain.HydrateSemanaParams)) *domain.CalendarioDeSemanas {
		p := domain.HydrateSemanaParams{
			ID: uuid.MustParse("11111111-1111-1111-1111-111111111111"), UID: uidPrueba, Inicio: dias(-7),
			Estado: domain.EstadoAbierta, InicioOriginal: dias(-7), Origen: domain.OrigenMigracion,
			Precision: domain.PrecisionExacta, EventoCreadorID: uuid.MustParse("22222222-2222-2222-2222-222222222222"),
			CreadaPor: domain.ActorSistema, CreatedAt: t0, UpdatedAt: t0,
		}
		mut(&p)
		id := p.ID
		return domain.HydrateCalendario(domain.HydrateCalendarioParams{
			UID: uidPrueba, SemanaVigenteID: &id, EstadoUsuario: domain.UsuarioActivo,
			Semanas: []*domain.Semana{domain.HydrateSemana(p)},
		})
	}
	base := mk(func(*domain.HydrateSemanaParams) {})
	require.NoError(t, domain.VerificarInmutables(base, mk(func(p *domain.HydrateSemanaParams) { p.Inicio = dias(-6) })),
		"INICIO sí puede cambiar")
	for nombre, mut := range map[string]func(*domain.HydrateSemanaParams){
		"inicio original": func(p *domain.HydrateSemanaParams) { p.InicioOriginal = dias(-1) },
		"origen":          func(p *domain.HydrateSemanaParams) { p.Origen = domain.OrigenOficina },
		"evento creador":  func(p *domain.HydrateSemanaParams) { p.EventoCreadorID = uuid.New() },
		"creada por":      func(p *domain.HydrateSemanaParams) { p.CreadaPor = "otro" },
		"desaparece":      nil,
	} {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			var despues *domain.CalendarioDeSemanas
			if mut == nil {
				despues = domain.HydrateCalendario(domain.HydrateCalendarioParams{UID: uidPrueba, EstadoUsuario: domain.UsuarioActivo})
			} else {
				despues = mk(mut)
			}
			err := domain.VerificarInmutables(base, despues)
			require.Error(t, err)
			assert.Equal(t, "I14", domain.InvarianteDe(err))
		})
	}
}

func evento(uid string, secuencia int, res domain.Resultado, id uuid.UUID) *domain.EventoDeSemana {
	return domain.HydrateEvento(domain.HydrateEventoParams{
		ID: id, UID: uid, Secuencia: secuencia, Tipo: domain.TipoMigrada, Resultado: res,
		Canal: domain.CanalSistema, ActorUID: domain.ActorSistema, RecibidoEn: t0, CreatedAt: t0,
	})
}

func TestVerificarBitacora_I9_I10(t *testing.T) {
	t.Parallel()
	creador := uuid.New()
	mkCal := func() *domain.CalendarioDeSemanas {
		s := domain.HydrateSemana(domain.HydrateSemanaParams{
			ID: uuid.New(), UID: uidPrueba, Inicio: dias(-7), Estado: domain.EstadoAbierta, InicioOriginal: dias(-7),
			Origen: domain.OrigenMigracion, Precision: domain.PrecisionExacta, EventoCreadorID: creador,
			CreadaPor: domain.ActorSistema, CreatedAt: t0, UpdatedAt: t0,
		})
		id := s.ID()
		return domain.HydrateCalendario(domain.HydrateCalendarioParams{
			UID: uidPrueba, Version: 1, UltimaSecuencia: 2, SemanaVigenteID: &id,
			EstadoUsuario: domain.UsuarioActivo, Semanas: []*domain.Semana{s},
		})
	}
	bien := []*domain.EventoDeSemana{
		evento(uidPrueba, 1, domain.ResultadoAplicado, creador),
		evento(uidPrueba, 2, domain.ResultadoRechazado, uuid.New()),
	}
	require.NoError(t, domain.VerificarBitacora(mkCal(), bien))

	t.Run("I9 hueco", func(t *testing.T) {
		t.Parallel()
		err := domain.VerificarBitacora(mkCal(), bien[:1])
		assert.Equal(t, "I9", domain.InvarianteDe(err))
	})
	t.Run("I9 repetida", func(t *testing.T) {
		t.Parallel()
		err := domain.VerificarBitacora(mkCal(), []*domain.EventoDeSemana{bien[0], evento(uidPrueba, 1, domain.ResultadoRechazado, uuid.New())})
		assert.Equal(t, "I9", domain.InvarianteDe(err))
	})
	t.Run("I9 más allá de la última", func(t *testing.T) {
		t.Parallel()
		err := domain.VerificarBitacora(mkCal(), append([]*domain.EventoDeSemana{evento(uidPrueba, 3, domain.ResultadoRechazado, uuid.New())}, bien...))
		assert.Equal(t, "I9", domain.InvarianteDe(err))
	})
	t.Run("I10 versión distinta de aplicados", func(t *testing.T) {
		t.Parallel()
		malos := []*domain.EventoDeSemana{
			evento(uidPrueba, 1, domain.ResultadoAplicado, creador),
			evento(uidPrueba, 2, domain.ResultadoAplicado, uuid.New()),
		}
		assert.Equal(t, "I10", domain.InvarianteDe(domain.VerificarBitacora(mkCal(), malos)))
	})
	t.Run("I10 semana sin evento creador", func(t *testing.T) {
		t.Parallel()
		malos := []*domain.EventoDeSemana{
			evento(uidPrueba, 1, domain.ResultadoAplicado, uuid.New()),
			evento(uidPrueba, 2, domain.ResultadoRechazado, uuid.New()),
		}
		assert.Equal(t, "I10", domain.InvarianteDe(domain.VerificarBitacora(mkCal(), malos)))
	})
}

func TestVerificar_PunteroVigente(t *testing.T) {
	t.Parallel()
	s := semanaDe(spec{inicio: dias(-7), estado: domain.EstadoAbierta})
	otro := uuid.New()
	apuntaAOtro := domain.HydrateCalendario(domain.HydrateCalendarioParams{
		UID: uidPrueba, SemanaVigenteID: &otro, EstadoUsuario: domain.UsuarioActivo, Semanas: []*domain.Semana{s},
	})
	assert.Equal(t, "I4", domain.InvarianteDe(domain.Verificar(apuntaAOtro)), "el puntero no apunta a la abierta")
	sinPuntero := domain.HydrateCalendario(domain.HydrateCalendarioParams{
		UID: uidPrueba, EstadoUsuario: domain.UsuarioActivo, Semanas: []*domain.Semana{s},
	})
	assert.Equal(t, "I4", domain.InvarianteDe(domain.Verificar(sinPuntero)), "hay abierta y el puntero es nulo")
	sobrante := domain.HydrateCalendario(domain.HydrateCalendarioParams{
		UID: uidPrueba, SemanaVigenteID: &otro, EstadoUsuario: domain.UsuarioActivo,
	})
	assert.Equal(t, "I4", domain.InvarianteDe(domain.Verificar(sobrante)), "puntero sin semana abierta")
}

func TestVerificarBitacora_PropagaVerificar(t *testing.T) {
	t.Parallel()
	c := calendarioDe(domain.UsuarioActivo, spec{inicio: dias(-7), estado: domain.EstadoAbierta}, spec{inicio: dias(-7), estado: domain.EstadoAbierta})
	assert.NotEmpty(t, domain.InvarianteDe(domain.VerificarBitacora(c, nil)))
	otroUID := evento("otro", 1, domain.ResultadoAplicado, uuid.New())
	ok := calendarioDe(domain.UsuarioActivo)
	assert.Equal(t, "I9", domain.InvarianteDe(domain.VerificarBitacora(ok, []*domain.EventoDeSemana{otroUID})))
}
