package domain_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
)

// paso es una escritura externa generada: el valor relativo a la vigente y a la
// hora de escritura, y cuánto avanza el reloj del servidor antes de aplicarla.
type paso struct {
	tipo    int           // 0 inicio, 1 corrección, 2 salvaje, 3 futuro, 4 basura, 5 mismo valor
	offset  time.Duration // desplazamiento del valor
	avanza  time.Duration
	politik bool
}

func genPaso() *rapid.Generator[paso] {
	return rapid.Custom(func(t *rapid.T) paso {
		return paso{
			tipo:    rapid.IntRange(0, 5).Draw(t, "tipo"),
			offset:  time.Duration(rapid.Int64Range(-20*24*3600, 20*24*3600).Draw(t, "offset")) * time.Second,
			avanza:  time.Duration(rapid.Int64Range(1, 5*24*3600).Draw(t, "avanza")) * time.Second,
			politik: rapid.Bool().Draw(t, "politica"),
		}
	})
}

// aplicar traduce el paso a una escritura externa sobre el calendario c.
func aplicar(c *domain.CalendarioDeSemanas, p paso, ahora time.Time) (*domain.EventoDeSemana, error) {
	var valor time.Time
	escrito := ahora.Add(-30 * time.Second)
	v := c.SemanaVigente()
	ref := ahora
	if v != nil {
		ref = v.Inicio()
	}
	switch p.tipo {
	case 0:
		valor = ahora.Add(-time.Minute)
	case 1:
		valor = ref.Add(p.offset)
		escrito = ahora.Add(-30 * 24 * time.Hour)
	case 2:
		valor = ahora.Add(p.offset)
		escrito = ahora.Add(-time.Duration(abs64(int64(p.offset/time.Second))) * time.Second)
	case 3:
		valor = ahora.Add(3*time.Minute + p.avanza)
	case 4:
		valor = time.Unix(p.offset.Nanoseconds()%1e9, 0).UTC()
	default:
		valor = ref
	}
	pe := externo(valor, escrito, ahora)
	pe.FueraDePolitica = p.politik
	return c.IncorporarInicioExterno(pe)
}

func abs64(x int64) int64 {
	if x < 0 {
		return -x
	}
	return x
}

type corrida struct {
	cal      *domain.CalendarioDeSemanas
	eventos  []*domain.EventoDeSemana
	rechazos int
	ahora    time.Time
}

// correr migra y luego aplica los pasos, verificando todo después de CADA paso.
func correr(t *rapid.T, pasos []paso, migrar bool) corrida {
	ahora := t0
	c, err := domain.CrearCalendario(domain.CrearCalendarioParams{UID: uidPrueba, Ahora: ahora})
	require.NoError(t, err)
	r := corrida{cal: c, ahora: ahora}
	if migrar {
		ev, merr := c.IncorporarMigracion(domain.MigracionParams{Valor: ahora.Add(-12 * 24 * time.Hour), Ahora: ahora})
		require.NoError(t, merr)
		r.eventos = append(r.eventos, ev)
	}
	for _, p := range pasos {
		r.ahora = r.ahora.Add(p.avanza)
		versionAntes := c.Version()
		semanasAntes := foto(c)
		ev, err := aplicar(c, p, r.ahora)
		require.NoError(t, err)
		if ev != nil {
			r.eventos = append(r.eventos, ev)
			if ev.Resultado() == domain.ResultadoRechazado {
				r.rechazos++
				// I16: un rechazo no cambia semanas ni versión.
				require.Equal(t, versionAntes, c.Version(), "I16 versión")
				require.Equal(t, semanasAntes, foto(c), "I16 semanas")
			} else {
				require.Equal(t, versionAntes+1, c.Version())
			}
		} else {
			require.Equal(t, versionAntes, c.Version())
			require.Equal(t, semanasAntes, foto(c))
		}
		// Invariantes tras cada paso (I1-I6, I9, I10, I14, I15, I18, I19, I20).
		require.NoError(t, domain.Verificar(c))
		require.NoError(t, domain.VerificarBitacora(c, r.eventos))
	}
	return r
}

func foto(c *domain.CalendarioDeSemanas) []string {
	var out []string
	for s := range c.Semanas() {
		f := ""
		if s.Fin() != nil {
			f = s.Fin().Format(time.RFC3339Nano)
		}
		out = append(out, s.ID().String()+"|"+s.Inicio().Format(time.RFC3339Nano)+"|"+f+"|"+string(s.Estado())+"|"+string(s.Revision()))
	}
	return out
}

// I1-I6, I9, I10, I14, I15, I18, I19, I20 e I16 para cualquier secuencia de
// escrituras externas, con y sin migración previa.
func TestPropiedad_InvariantesSeMantienen(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		pasos := rapid.SliceOfN(genPaso(), 1, 25).Draw(t, "pasos")
		correr(t, pasos, rapid.Bool().Draw(t, "migrar"))
	})
}

// I3: todo instante pertenece a lo sumo a una semana válida, y la frontera
// pertenece a la semana nueva ([INICIO, FIN)).
func TestPropiedad_UnInstanteUnaSemana(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		pasos := rapid.SliceOfN(genPaso(), 1, 20).Draw(t, "pasos")
		r := correr(t, pasos, true)
		for range 40 {
			inst := t0.Add(time.Duration(rapid.Int64Range(-40*24*3600, 60*24*3600).Draw(t, "inst")) * time.Second)
			n := 0
			for s := range r.cal.Semanas() {
				if s.Contiene(inst) {
					n++
				}
			}
			require.LessOrEqual(t, n, 1, "I3")
		}
		for s := range r.cal.Semanas() {
			if f := s.Fin(); f != nil {
				if got := r.cal.SemanaQueContiene(*f); got != nil {
					require.True(t, got.Inicio().Equal(*f) || got.Inicio().After(*f), "el FIN pertenece a la siguiente, no a esta")
					require.NotEqual(t, s.ID(), got.ID())
				}
			}
		}
	})
}

// I11: repetir los eventos aplicados de la bitácora reproduce el estado.
func TestPropiedad_ReproducibleDesdeLaBitacora(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		pasos := rapid.SliceOfN(genPaso(), 1, 25).Draw(t, "pasos")
		r := correr(t, pasos, rapid.Bool().Draw(t, "migrar"))
		rep, err := domain.ReproducirBitacora(uidPrueba, r.eventos)
		require.NoError(t, err)
		require.True(t, domain.MismoEstado(r.cal, rep), "I11: la bitácora reproduce el estado actual")
		require.NoError(t, domain.Verificar(rep))
	})
}

// Reproducibilidad de la migración: mismo uid y valor, mismo evento y mismo
// resultado, sin importar cuántas veces ni en qué calendario.
func TestPropiedad_MigracionDeterminista(t *testing.T) {
	t.Parallel()
	rapid.Check(t, func(t *rapid.T) {
		uid := rapid.StringMatching(`[A-Za-z0-9]{1,40}`).Draw(t, "uid")
		valor := t0.Add(-time.Duration(rapid.Int64Range(1, 400*24*3600).Draw(t, "valor")) * time.Second)
		mk := func() (*domain.CalendarioDeSemanas, *domain.EventoDeSemana) {
			c, err := domain.CrearCalendario(domain.CrearCalendarioParams{UID: uid, Ahora: t0})
			require.NoError(t, err)
			ev, err := c.IncorporarMigracion(domain.MigracionParams{Valor: valor, Ahora: t0})
			require.NoError(t, err)
			return c, ev
		}
		c1, e1 := mk()
		c2, e2 := mk()
		require.Equal(t, e1.ID(), e2.ID())
		require.Equal(t, e1.Huella(), e2.Huella())
		require.True(t, c1.SemanaVigente().Inicio().Equal(c2.SemanaVigente().Inicio()))
		// Repetir sobre el mismo calendario no cambia nada.
		again, err := c1.IncorporarMigracion(domain.MigracionParams{Valor: valor, Ahora: t0.Add(time.Hour)})
		require.NoError(t, err)
		require.Nil(t, again)
		require.Equal(t, 1, c1.Version())
		require.NotEqual(t, uuid.Nil, e1.ID())
	})
}
