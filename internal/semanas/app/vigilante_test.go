package app_test

import (
	"bytes"
	"context"
	"log/slog"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/abdimuy/msp-api/internal/semanas/app"
	"github.com/abdimuy/msp-api/internal/semanas/domain"
	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }

type banco struct {
	fs    *firestoreFalso
	repo  *repoFalso
	reloj *relojFijo
	tm    *temporizador
	log   *logSeguro
	v     *app.Vigilante
}

func nuevoBanco(t *testing.T, cfg app.ConfigVigilante) *banco {
	t.Helper()
	b := &banco{fs: &firestoreFalso{}, repo: nuevoRepo(), reloj: &relojFijo{t: ahora}, tm: &temporizador{}}
	lg, buf := nuevoLog()
	b.log = buf
	cfg.Despues = b.tm.Despues
	v, err := app.NewVigilante(proyectoDev, b.fs, b.repo, b.reloj, lg, cfg)
	require.NoError(t, err)
	b.v = v
	return b
}

// sembrar deja a uid migrado en `inicio` por la vía normal (Migrar).
func (b *banco) sembrar(t *testing.T, uid string, inicio time.Time) {
	t.Helper()
	b.fs.Poner(usuario(uid, inicio, inicio))
	lg, _ := nuevoLog()
	m, err := app.NewMigrador(proyectoDev, b.fs, b.repo, b.reloj, lg)
	require.NoError(t, err)
	res, err := m.Migrar(context.Background(), false)
	require.NoError(t, err)
	require.Zero(t, res.Errores)
}

func (b *banco) barrer(t *testing.T) app.ResultadoBarrido {
	t.Helper()
	r, err := b.v.Barrer(context.Background())
	require.NoError(t, err)
	return r
}

func (b *banco) ultimo(t *testing.T, uid string) *domain.EventoDeSemana {
	t.Helper()
	evs := b.repo.EventosDe(uid)
	require.NotEmpty(t, evs)
	return evs[len(evs)-1]
}

// ---------- 4.24 a / b / c ----------

func TestVigilante_A_InicioExterno(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	nuevo := ahora.Add(-2 * time.Minute)
	b.fs.Poner(usuario("ana", nuevo, ahora.Add(-time.Minute)))

	r := b.barrer(t)
	assert.Equal(t, 1, r.Incorporados)
	ev := b.ultimo(t, "ana")
	assert.Equal(t, domain.TipoIniciada, ev.Tipo())
	assert.Equal(t, domain.CanalFirestore, ev.Canal())
	assert.Equal(t, domain.ActorDesconocido, ev.ActorUID())
	v := b.repo.Cal(t, "ana").SemanaVigente()
	assert.Equal(t, domain.OrigenExterno, v.Origen())
	assert.Equal(t, domain.RevisionExternoSinReglas, v.Revision())
	assert.True(t, v.Inicio().Equal(nuevo))
}

func TestVigilante_A_FueraDePoliticaSoloMarca(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-26*time.Hour)) // 1 día antes: el teléfono bloquearía (<3 días)
	b.fs.Poner(usuario("ana", ahora.Add(-time.Minute), ahora))
	b.barrer(t)
	assert.Equal(t, domain.ResultadoAplicado, b.ultimo(t, "ana").Resultado(), "nunca se rechaza por política")
	assert.Equal(t, domain.RevisionFueraDePolitica, b.repo.Cal(t, "ana").SemanaVigente().Revision())
}

func TestVigilante_A_SeisDiasNoEsFueraDePolitica(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-6*24*time.Hour))
	b.fs.Poner(usuario("ana", ahora.Add(-time.Minute), ahora))
	b.barrer(t)
	assert.Equal(t, domain.RevisionExternoSinReglas, b.repo.Cal(t, "ana").SemanaVigente().Revision())
}

func TestVigilante_B_Corregida(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	// Alguien edita a mano: valor posterior pero lejos de la hora de escritura.
	corregido := ahora.Add(-5 * 24 * time.Hour)
	b.fs.Poner(usuario("ana", corregido, ahora))
	b.barrer(t)
	assert.Equal(t, domain.TipoCorregida, b.ultimo(t, "ana").Tipo())
	assert.True(t, b.repo.Cal(t, "ana").SemanaVigente().Inicio().Equal(corregido))
}

func TestVigilante_C_RechazosNoTocanLaSemanaYDejanDeriva(t *testing.T) {
	t.Parallel()
	casos := map[string]outbound.UsuarioFirestore{
		"futuro":   usuario("u", ahora.Add(10*24*time.Hour), ahora),
		"epoca":    usuario("u", time.Unix(0, 0), ahora),
		"ilegible": {UID: "u", Ilegible: true, ActualizadoEn: ahora},
	}
	for nombre, u := range casos {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			b := nuevoBanco(t, app.ConfigVigilante{})
			inicio := ahora.Add(-7 * 24 * time.Hour)
			b.sembrar(t, "u", inicio)
			b.fs.Poner(u)
			r := b.barrer(t)
			assert.Equal(t, 1, r.Rechazados)
			ev := b.ultimo(t, "u")
			assert.Equal(t, domain.TipoExternaRechazada, ev.Tipo())
			cal := b.repo.Cal(t, "u")
			assert.True(t, b.repo.cals["u"].espejo.Deriva, "ESPEJO_DERIVA=1")
			assert.True(t, cal.SemanaVigente().Inicio().Equal(inicio), "la semana vigente no cambia")
			assert.Contains(t, b.log.String(), "rechazada", "se avisa por log")
			assert.Contains(t, b.log.String(), "no se toca Firestore")
			// Segundo barrido: el mismo valor no vuelve a generar eventos.
			n := b.repo.TotalEventos()
			b.barrer(t)
			assert.Equal(t, n, b.repo.TotalEventos())
		})
	}
}

func TestVigilante_C_CruzaSemanaAnterior(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-20*24*time.Hour))
	b.fs.Poner(usuario("ana", ahora.Add(-time.Minute), ahora)) // segunda semana
	b.barrer(t)
	// Ahora alguien pone una fecha anterior al inicio de la semana previa.
	b.fs.Poner(usuario("ana", ahora.Add(-30*24*time.Hour), ahora.Add(time.Second)))
	b.barrer(t)
	ev := b.ultimo(t, "ana")
	assert.Equal(t, domain.TipoExternaRechazada, ev.Tipo())
	assert.Equal(t, domain.ErrCorrectionCrossesPreviousWeek.Code, ev.CodigoRechazo())
}

// ---------- punto abierto: 4.24b contra 4.48 ----------

func TestVigilante_Politica_RetroactivaPorDefectoEsCorregida(t *testing.T) {
	t.Parallel()
	assert.Equal(t, app.IncorporarComoCorregida, app.PoliticaRetroactivaPorDefecto)
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-2*24*time.Hour))
	b.fs.Poner(usuario("ana", ahora.Add(-3*24*time.Hour), ahora)) // tardía, antes de V
	b.barrer(t)
	assert.Equal(t, domain.TipoCorregida, b.ultimo(t, "ana").Tipo())
}

func TestVigilante_Politica_EstrictaRechazaAnteriorAV(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{Politica: app.RechazarAnteriorAVigente})
	inicio := ahora.Add(-2 * 24 * time.Hour)
	b.sembrar(t, "ana", inicio)
	b.fs.Poner(usuario("ana", ahora.Add(-3*24*time.Hour), ahora))
	b.barrer(t)
	ev := b.ultimo(t, "ana")
	assert.Equal(t, domain.TipoExternaRechazada, ev.Tipo())
	assert.Equal(t, domain.ErrLateWriteBeforeCurrentWeek.Code, ev.CodigoRechazo())
	assert.True(t, b.repo.Cal(t, "ana").SemanaVigente().Inicio().Equal(inicio))
}

func TestVigilante_Politica_EstrictaNoAfectaInicioNormal(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{Politica: app.RechazarAnteriorAVigente})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	b.fs.Poner(usuario("ana", ahora.Add(-time.Minute), ahora))
	b.barrer(t)
	assert.Equal(t, domain.TipoIniciada, b.ultimo(t, "ana").Tipo())
}

// ---------- idempotencia entre canales ----------

func TestVigilante_MismoCambioPorOyenteYBarrido_UnSoloEvento(t *testing.T) {
	t.Parallel()
	for _, oyenteAntes := range []bool{true, false} {
		b := nuevoBanco(t, app.ConfigVigilante{})
		b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
		u := usuario("ana", ahora.Add(-time.Minute), ahora)
		b.fs.Poner(u)
		require.NoError(t, b.v.Start(context.Background()))
		cambio := outbound.CambioUsuario{Usuario: u}
		if oyenteAntes {
			b.fs.Emitir(t, cambio)
			b.barrer(t)
		} else {
			b.barrer(t)
			b.fs.Emitir(t, cambio)
		}
		require.NoError(t, b.v.Stop(context.Background()))
		assert.Equal(t, []string{"migrada", "iniciada"}, tipos(b.repo.EventosDe("ana")), "oyenteAntes=%v", oyenteAntes)
	}
}

func TestVigilante_Concurrente_OyenteYBarridoAlMismoTiempo(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	u := usuario("ana", ahora.Add(-time.Minute), ahora)
	b.fs.Poner(u)
	require.NoError(t, b.v.Start(context.Background()))
	var wg sync.WaitGroup
	errs := make(chan error, 4)
	for range 4 {
		wg.Add(2)
		go func() { defer wg.Done(); _, _ = b.v.Barrer(context.Background()) }()
		go func() { defer wg.Done(); errs <- b.fs.EmitirSinT(outbound.CambioUsuario{Usuario: u}) }()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	require.NoError(t, b.v.Stop(context.Background()))
	assert.Equal(t, []string{"migrada", "iniciada"}, tipos(b.repo.EventosDe("ana")))
}

func TestVigilante_Reinicio_NoRepiteLoYaIncorporado(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	b.fs.Poner(usuario("ana", ahora.Add(-time.Minute), ahora))
	b.barrer(t)
	// Proceso nuevo: memoria vacía, misma base.
	lg, _ := nuevoLog()
	v2, err := app.NewVigilante(proyectoDev, b.fs, b.repo, b.reloj, lg, app.ConfigVigilante{})
	require.NoError(t, err)
	r, err := v2.Barrer(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, r.Duplicados)
	assert.Equal(t, []string{"migrada", "iniciada"}, tipos(b.repo.EventosDe("ana")))
}

func TestVigilante_OtraEdicionDelDocumentoNoCreaEventos(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	u := usuario("ana", ahora.Add(-time.Minute), ahora)
	b.fs.Poner(u)
	b.barrer(t)
	n := b.repo.TotalEventos()
	u.ActualizadoEn = ahora.Add(time.Hour) // cambió OTRO campo del documento
	b.fs.Poner(u)
	r := b.barrer(t)
	assert.Equal(t, 1, r.SinCambio)
	assert.Equal(t, n, b.repo.TotalEventos())
}

func TestVigilante_NanosegundosDeFirestoreNoGeneranCorrecciones(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	conNanos := ahora.Add(-3 * 24 * time.Hour).Add(987_654_321 * time.Nanosecond)
	b.fs.Poner(usuario("ana", conNanos, conNanos))
	lg, _ := nuevoLog()
	m, err := app.NewMigrador(proyectoDev, b.fs, b.repo, b.reloj, lg)
	require.NoError(t, err)
	_, err = m.Migrar(context.Background(), false)
	require.NoError(t, err)
	// Proceso nuevo del vigilante (sin memoria) ve el mismo valor con nanos.
	for range 3 {
		b.barrer(t)
	}
	assert.Equal(t, []string{"migrada"}, tipos(b.repo.EventosDe("ana")))
}

// ---------- usuarios nuevos y sin fecha ----------

func TestVigilante_UsuarioNuevoSinCalendario_NaceConMigracion(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	inicio := ahora.Add(-3 * 24 * time.Hour)
	b.fs.Poner(usuario("nuevo", inicio, ahora))
	b.barrer(t)
	assert.Equal(t, []string{"migrada"}, tipos(b.repo.EventosDe("nuevo")))
	v := b.repo.Cal(t, "nuevo").SemanaVigente()
	assert.Equal(t, domain.OrigenMigracion, v.Origen())
	assert.Equal(t, domain.PrecisionExacta, v.Precision())
}

func TestVigilante_UsuarioNuevoConValorBasura_CalendarioVacioYRechazo(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.fs.Poner(outbound.UsuarioFirestore{UID: "raro", Ilegible: true, ActualizadoEn: ahora})
	r := b.barrer(t)
	assert.Equal(t, 1, r.Rechazados)
	assert.Equal(t, []string{"externa_rechazada"}, tipos(b.repo.EventosDe("raro")))
	assert.Nil(t, b.repo.Cal(t, "raro").SemanaVigente())
}

func TestVigilante_UsuarioSinFecha_NoHaceNada(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.fs.Poner(outbound.UsuarioFirestore{UID: "luis", ActualizadoEn: ahora})
	r := b.barrer(t)
	assert.Equal(t, 1, r.SinFecha)
	assert.Zero(t, b.repo.Calendarios())
}

func TestVigilante_CalendarioVacioQueRecibeValor_SeIncorpora(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.fs.Poner(outbound.UsuarioFirestore{UID: "luis", ActualizadoEn: ahora})
	lg, _ := nuevoLog()
	m, err := app.NewMigrador(proyectoDev, b.fs, b.repo, b.reloj, lg)
	require.NoError(t, err)
	_, err = m.Migrar(context.Background(), false)
	require.NoError(t, err)
	b.fs.Poner(usuario("luis", ahora.Add(-time.Minute), ahora))
	b.barrer(t)
	assert.Equal(t, []string{"iniciada"}, tipos(b.repo.EventosDe("luis")))
	assert.Equal(t, domain.OrigenExterno, b.repo.Cal(t, "luis").SemanaVigente().Origen())
}

func TestVigilante_EliminadoSeIgnoraYConservaElCalendario(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	require.NoError(t, b.v.Start(context.Background()))
	b.fs.Emitir(t, outbound.CambioUsuario{Usuario: outbound.UsuarioFirestore{UID: "ana"}, Eliminado: true})
	require.NoError(t, b.v.Stop(context.Background()))
	assert.Equal(t, []string{"migrada"}, tipos(b.repo.EventosDe("ana")))
}

// ---------- 4.25: posible pérdida ----------

func TestVigilante_PosiblePerdida(t *testing.T) {
	t.Parallel()
	t.Run("oyente en vivo sano: no", func(t *testing.T) {
		t.Parallel()
		b := nuevoBanco(t, app.ConfigVigilante{})
		b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
		require.NoError(t, b.v.Start(context.Background()))
		b.fs.Emitir(t, outbound.CambioUsuario{Usuario: usuario("otro", ahora.Add(-8*24*time.Hour), ahora), Inicial: true})
		b.fs.Emitir(t, outbound.CambioUsuario{Usuario: usuario("ana", ahora.Add(-time.Minute), ahora)})
		require.NoError(t, b.v.Stop(context.Background()))
		assert.NotContains(t, b.ultimo(t, "ana").Datos(), "posible_perdida")
	})
	t.Run("barrido con oyente caído: sí", func(t *testing.T) {
		t.Parallel()
		b := nuevoBanco(t, app.ConfigVigilante{})
		b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
		b.fs.Poner(usuario("ana", ahora.Add(-time.Minute), ahora))
		b.barrer(t) // el oyente nunca abrió
		assert.Contains(t, b.ultimo(t, "ana").Datos(), `"posible_perdida":true`)
		assert.EqualValues(t, 1, b.v.Metricas().PosiblePerdida)
	})
	t.Run("foto inicial del oyente: sí", func(t *testing.T) {
		t.Parallel()
		b := nuevoBanco(t, app.ConfigVigilante{})
		b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
		require.NoError(t, b.v.Start(context.Background()))
		b.fs.Emitir(t, outbound.CambioUsuario{Usuario: usuario("ana", ahora.Add(-time.Minute), ahora), Inicial: true})
		require.NoError(t, b.v.Stop(context.Background()))
		assert.Contains(t, b.ultimo(t, "ana").Datos(), `"posible_perdida":true`)
	})
	t.Run("barrido con oyente sano desde antes del barrido anterior: no", func(t *testing.T) {
		t.Parallel()
		b := nuevoBanco(t, app.ConfigVigilante{})
		b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
		require.NoError(t, b.v.Start(context.Background()))
		b.fs.Emitir(t, outbound.CambioUsuario{Usuario: usuario("x", ahora.Add(-9*24*time.Hour), ahora), Inicial: true}) // oyente vivo desde ahora
		b.reloj.Set(ahora.Add(time.Hour))
		b.barrer(t) // barrido #n: registra su inicio
		b.reloj.Set(ahora.Add(2 * time.Hour))
		b.fs.Poner(usuario("ana", ahora.Add(2*time.Hour-time.Minute), ahora.Add(2*time.Hour)))
		b.barrer(t)
		require.NoError(t, b.v.Stop(context.Background()))
		assert.NotContains(t, b.ultimo(t, "ana").Datos(), "posible_perdida")
	})
}

// ---------- oyente: caídas, backoff, pánicos, fugas ----------

func TestVigilante_OyenteSeCae_ReintentaConBackoffExponencialYSeRecupera(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{BackoffInicial: time.Second, BackoffMax: 4 * time.Second})
	b.fs.falloAlAbrir = []error{errBoom, errBoom, errBoom, errBoom}
	require.NoError(t, b.v.Start(context.Background()))

	for i := 1; i <= 4; i++ {
		require.Eventually(t, func() bool { return len(b.tm.EsperasDelOyente()) >= i }, 5*time.Second, time.Millisecond)
		b.tm.Disparar()
	}
	require.Eventually(t, func() bool { return b.fs.Aperturas() == 5 }, 5*time.Second, time.Millisecond)
	// La quinta apertura es buena: un cambio llega.
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	b.fs.Emitir(t, outbound.CambioUsuario{Usuario: usuario("ana", ahora.Add(-time.Minute), ahora)})
	require.NoError(t, b.v.Stop(context.Background()))

	assert.Equal(t, []time.Duration{time.Second, 2 * time.Second, 4 * time.Second, 4 * time.Second},
		b.tm.EsperasDelOyente(), "dobla hasta el máximo")
	assert.EqualValues(t, 4, b.v.Metricas().OyenteCaidas)
	assert.Equal(t, []string{"migrada", "iniciada"}, tipos(b.repo.EventosDe("ana")))
}

func TestVigilante_OyenteCaido_ElBarridoCubreYMarcaPosiblePerdida(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	b.fs.falloAlAbrir = []error{errBoom}
	require.NoError(t, b.v.Start(context.Background()))
	require.Eventually(t, func() bool { return b.v.Metricas().OyenteCaidas == 1 }, 5*time.Second, time.Millisecond)
	// Mientras el oyente está caído, una app vieja escribe.
	b.fs.Poner(usuario("ana", ahora.Add(-time.Minute), ahora))
	require.Eventually(t, func() bool { return b.tm.Pendientes() >= 2 }, 5*time.Second, time.Millisecond) // oyente + barrido esperando
	b.tm.Disparar()                                                                                       // vence el barrido (y el backoff)
	require.Eventually(t, func() bool { return len(b.repo.EventosDe("ana")) == 2 }, 5*time.Second, time.Millisecond)
	require.NoError(t, b.v.Stop(context.Background()))
	assert.Contains(t, b.ultimo(t, "ana").Datos(), `"posible_perdida":true`)
}

func TestVigilante_PanicDelOyente_SeRecuperaYReintenta(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.fs.panicAlAbrir = 1
	require.NoError(t, b.v.Start(context.Background()))
	require.Eventually(t, func() bool { return b.v.Metricas().Panicos == 1 }, 5*time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return len(b.tm.EsperasDelOyente()) >= 1 }, 5*time.Second, time.Millisecond)
	b.tm.Disparar()
	require.Eventually(t, func() bool { return b.fs.Aperturas() == 2 }, 5*time.Second, time.Millisecond)
	require.NoError(t, b.v.Stop(context.Background()))
}

func TestVigilante_PanicAlProcesarUnUsuario_NoDetieneElBarrido(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.fs.Poner(usuario("malo", ahora.Add(-time.Hour), ahora))
	b.fs.Poner(usuario("bueno", ahora.Add(-time.Hour), ahora))
	b.repo.errBuscar = nil
	repoPanico := &repoQuePanica{repoFalso: b.repo, uid: "malo"}
	lg, _ := nuevoLog()
	v, err := app.NewVigilante(proyectoDev, b.fs, repoPanico, b.reloj, lg, app.ConfigVigilante{})
	require.NoError(t, err)
	r, err := v.Barrer(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, r.Errores)
	assert.Equal(t, 1, r.Incorporados, "el otro usuario sí se procesó")
	assert.EqualValues(t, 1, v.Metricas().Panicos)
}

type repoQuePanica struct {
	*repoFalso
	uid string
}

func (r *repoQuePanica) Obtener(ctx context.Context, uid string) (*domain.CalendarioDeSemanas, error) {
	if uid == r.uid {
		panic("repositorio roto")
	}
	return r.repoFalso.Obtener(ctx, uid)
}

func TestVigilante_ErrorAlBuscarEvento_NoSeTomaPorNoExiste(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	b.fs.Poner(usuario("ana", ahora.Add(-time.Minute), ahora))
	b.repo.errBuscar = errBoom
	r := b.barrer(t)
	assert.Equal(t, 1, r.Errores)
	assert.Equal(t, []string{"migrada"}, tipos(b.repo.EventosDe("ana")), "ante la duda no escribe")
	// Cuando la base vuelve, el siguiente barrido lo incorpora.
	b.repo.errBuscar = nil
	b.barrer(t)
	assert.Equal(t, []string{"migrada", "iniciada"}, tipos(b.repo.EventosDe("ana")))
}

func TestVigilante_ErrorDeGuardado_SeReintentaEnElSiguienteBarrido(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	b.fs.Poner(usuario("ana", ahora.Add(-time.Minute), ahora))
	b.repo.errGuardar = []error{nil, errBoom} // 1er Guardar fue de sembrar
	r := b.barrer(t)
	assert.Equal(t, 1, r.Errores)
	r = b.barrer(t)
	assert.Equal(t, 1, r.Incorporados)
}

func TestVigilante_CarreraAlGuardar_Reintenta(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	b.fs.Poner(usuario("ana", ahora.Add(-time.Minute), ahora))
	b.repo.errGuardar = []error{nil, domain.ErrCalendarVersionConflict}
	r := b.barrer(t)
	assert.Equal(t, 1, r.Incorporados)
	assert.Equal(t, []string{"migrada", "iniciada"}, tipos(b.repo.EventosDe("ana")))
}

func TestVigilante_BarridoFallaSiFirestoreFalla_YSeContabiliza(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.fs.errListar = errBoom
	_, err := b.v.Barrer(context.Background())
	require.ErrorIs(t, err, errBoom)
	assert.EqualValues(t, 1, b.v.Metricas().BarridosFallidos)
}

func TestVigilante_BarridoPeriodico_UsaElIntervaloConfigurado(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{Intervalo: 7 * time.Minute})
	require.NoError(t, b.v.Start(context.Background()))
	require.Eventually(t, func() bool { return b.v.Metricas().Barridos == 1 }, 5*time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return b.tm.Pendientes() >= 1 }, 5*time.Second, time.Millisecond)
	assert.Contains(t, b.tm.Esperas(), 7*time.Minute)
	b.tm.Disparar()
	require.Eventually(t, func() bool { return b.v.Metricas().Barridos >= 2 }, 5*time.Second, time.Millisecond)
	require.NoError(t, b.v.Stop(context.Background()))
}

func TestVigilante_IntervaloPorDefecto_QuinceMinutos(t *testing.T) {
	t.Parallel()
	assert.Equal(t, 15*time.Minute, app.IntervaloBarridoPorDefecto)
	b := nuevoBanco(t, app.ConfigVigilante{})
	require.NoError(t, b.v.Start(context.Background()))
	require.Eventually(t, func() bool { return b.tm.Pendientes() >= 1 }, 5*time.Second, time.Millisecond)
	assert.Contains(t, b.tm.Esperas(), 15*time.Minute)
	require.NoError(t, b.v.Stop(context.Background()))
}

func TestVigilante_CancelarElContexto_SinFugasDeGoroutines(t *testing.T) { //nolint:paralleltest // goleak mide las goroutines de todo el proceso
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.fs.falloAlAbrir = []error{errBoom}
	require.NoError(t, b.v.Start(context.Background()))
	require.NoError(t, b.v.Start(context.Background()), "Start es idempotente")
	require.Eventually(t, func() bool { return b.v.Metricas().OyenteCaidas == 1 }, 5*time.Second, time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	require.NoError(t, b.v.Stop(ctx))
	require.NoError(t, b.v.Stop(ctx), "Stop es idempotente")
}

func TestVigilante_Stop_ConOyenteEscuchando_NoDejaGoroutines(t *testing.T) { //nolint:paralleltest // goleak mide las goroutines de todo el proceso
	defer goleak.VerifyNone(t, goleak.IgnoreCurrent())
	b := nuevoBanco(t, app.ConfigVigilante{})
	require.NoError(t, b.v.Start(context.Background()))
	require.Eventually(t, func() bool { return b.fs.Aperturas() == 1 }, 5*time.Second, time.Millisecond)
	require.NoError(t, b.v.Stop(context.Background()))
}

func TestVigilante_SobreviveAlContextoDeArranque(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	ctx, cancel := context.WithCancel(context.Background())
	require.NoError(t, b.v.Start(ctx))
	cancel() // fx cancela el contexto de OnStart al terminar el arranque
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	b.fs.Emitir(t, outbound.CambioUsuario{Usuario: usuario("ana", ahora.Add(-time.Minute), ahora)})
	require.NoError(t, b.v.Stop(context.Background()))
	assert.Equal(t, []string{"migrada", "iniciada"}, tipos(b.repo.EventosDe("ana")))
}

// ---------- guardia de producción y solo-lectura ----------

func TestNewVigilante_GuardiaDeProduccion(t *testing.T) {
	t.Parallel()
	v, err := app.NewVigilante("msp-db-1c2ce", &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, nil, app.ConfigVigilante{})
	require.ErrorIs(t, err, outbound.ErrProyectoProduccionVedado)
	assert.Nil(t, v)
	_, err = app.NewVigilante("", &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, nil, app.ConfigVigilante{})
	require.ErrorIs(t, err, outbound.ErrProyectoNoAutorizado)
}

// El puerto de Firestore NO tiene métodos de escritura: no hay forma de que el
// vigilante o el migrador escriban. Esta prueba se pone roja si alguien agrega uno.
func TestPuertoFirestore_EsSoloLectura(t *testing.T) {
	t.Parallel()
	tipo := reflect.TypeOf((*outbound.UsuariosFirestore)(nil)).Elem()
	var nombres []string
	for i := range tipo.NumMethod() {
		nombres = append(nombres, tipo.Method(i).Name)
	}
	assert.ElementsMatch(t, []string{"Listar", "Escuchar"}, nombres,
		"el puerto sólo lee; agregar un método de escritura exige decisión del dueño (P9=C, P12=A)")
}

// Un barrido que leyó ANTES de un cambio y se procesa DESPUÉS de que el oyente
// ya lo incorporó no puede regresar el calendario a un valor superado.
func TestVigilante_FotoVieja_NoRetrocedeElCalendario(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	viejo := usuario("ana", ahora.Add(-7*24*time.Hour), ahora.Add(-7*24*time.Hour))
	nuevo := usuario("ana", ahora.Add(-time.Minute), ahora)
	require.NoError(t, b.v.Start(context.Background()))
	b.fs.Emitir(t, outbound.CambioUsuario{Usuario: nuevo})
	require.NoError(t, b.v.Stop(context.Background()))
	b.fs.lista = []outbound.UsuarioFirestore{viejo} // la foto vieja llega tarde
	r := b.barrer(t)
	assert.Equal(t, 1, r.Duplicados)
	assert.Equal(t, []string{"migrada", "iniciada"}, tipos(b.repo.EventosDe("ana")))
	assert.True(t, b.repo.Cal(t, "ana").SemanaVigente().Inicio().Equal(nuevo.Fecha.UTC()))
}

// Un rechazo ya registrado no se vuelve a registrar tras un reinicio (la
// memoria se pierde; la bitácora no): el ID determinista lo detecta.
func TestVigilante_Reinicio_NoRepiteUnRechazo(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.sembrar(t, "ana", ahora.Add(-7*24*time.Hour))
	b.fs.Poner(usuario("ana", ahora.Add(10*24*time.Hour), ahora))
	b.barrer(t)
	require.Equal(t, []string{"migrada", "externa_rechazada"}, tipos(b.repo.EventosDe("ana")))
	lg, _ := nuevoLog()
	v2, err := app.NewVigilante(proyectoDev, b.fs, b.repo, b.reloj, lg, app.ConfigVigilante{})
	require.NoError(t, err)
	r, err := v2.Barrer(context.Background())
	require.NoError(t, err)
	assert.Equal(t, 1, r.Duplicados)
	assert.Equal(t, []string{"migrada", "externa_rechazada"}, tipos(b.repo.EventosDe("ana")))
}

// Stop espera a que los ciclos terminen: si un oyente no obedece al contexto,
// Stop no devuelve nil sino el vencimiento del contexto que se le dio.
func TestVigilante_Stop_EsperaALosCiclos(t *testing.T) {
	t.Parallel()
	b := nuevoBanco(t, app.ConfigVigilante{})
	b.fs.bloqueo = make(chan struct{})
	require.NoError(t, b.v.Start(context.Background()))
	require.Eventually(t, func() bool { return b.fs.Aperturas() == 1 }, 5*time.Second, time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, b.v.Stop(ctx), context.DeadlineExceeded)
	close(b.fs.bloqueo) // se destraba el oyente: no quedan goroutines
}

func TestNewVigilante_OpcionDeProduccion(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	lg := slog.New(slog.NewTextHandler(&buf, nil))
	v, err := app.NewVigilante("msp-db-1c2ce", &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, lg, app.ConfigVigilante{}, outbound.PermitirProduccion())
	require.NoError(t, err)
	assert.NotNil(t, v)
	assert.Contains(t, buf.String(), lineaModoProduccion)

	_, err = app.NewVigilante("msp-db-1c2ce", &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, lg, app.ConfigVigilante{})
	require.ErrorIs(t, err, outbound.ErrProyectoProduccionVedado)
	_, err = app.NewVigilante("", &firestoreFalso{}, nuevoRepo(), &relojFijo{t: ahora}, lg, app.ConfigVigilante{}, outbound.PermitirProduccion())
	require.ErrorIs(t, err, outbound.ErrProyectoNoAutorizado)
}
