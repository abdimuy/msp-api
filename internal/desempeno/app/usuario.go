//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"
	"time"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

// VistaUsuario es GET /desempeno/usuarios/{uid} (contrato v2.2 §8): una fila
// del tablero con el hoy, el eje y los días navegables de la ficha.
type VistaUsuario struct {
	GeneradoAt      time.Time
	Hoy             domain.Fecha
	Periodo         Periodo
	PausaMin        int
	Eje             domain.Eje
	Fila            FilaTablero
	InicioSemanaDia *domain.Fecha
	DiasNavegables  []domain.Fecha
}

// Usuario es una sola fila del tablero calculada sólo para la zona del usuario
// (spec §3.5, D26): la ficha deja de pedir el tablero de toda la flota cada
// minuto. Sólo existe en contrato 2.2; sin él es 422 query.contrato. La fila
// sale de calcularFilas, la misma del tablero, salvo ultimo_movimiento, que
// aquí llega a 92 días (null = nada en 92 días) y en el tablero sólo a 7
// (contrato §8; E-INF-018, E-INF-020, E-INF-023).
func (s *Service) Usuario(ctx context.Context, uid string, in TableroInput) (VistaUsuario, error) {
	c, err := ParseContrato(in.Contrato)
	if err != nil {
		return VistaUsuario{}, err
	}
	if c != Contrato22 {
		return VistaUsuario{}, invalido("contrato")
	}
	periodo, err := parsePeriodo(in.Periodo)
	if err != nil {
		return VistaUsuario{}, err
	}
	p, err := domain.NuevosParametrosJornada(in.PausaMin, in.DesdeHora, in.HastaHora)
	if err != nil {
		return VistaUsuario{}, err
	}
	p = c.Parametros(p)
	cx, err := s.resolverUsuario(ctx, uid) // devuelve ErrZonaExcluida (D20)
	if err != nil {
		return VistaUsuario{}, err
	}
	// El índice lleva a TODOS los usuarios: la atribución de una actividad no
	// depende de a quién se lista.
	filas, err := s.calcularFilas(ctx, []domain.UsuarioCobranza{cx.usuario}, cx.indice, cx.ahora, periodo, p, c,
		alcanceNoventaYDosDias)
	if err != nil {
		return VistaUsuario{}, err
	}
	f := filas[0]
	eje := domain.EjeDe(p.Horario, domain.HorasDeLineas(f.Lineas), s.loc)
	for i := range f.Lineas {
		f.Lineas[i] = f.Lineas[i].EnEje(eje)
	}
	v := VistaUsuario{
		GeneradoAt: cx.ahora, Hoy: domain.DiaDe(cx.ahora, s.loc), Periodo: periodo, PausaMin: p.PausaMin,
		Eje: eje, Fila: f, DiasNavegables: domain.DiasNavegables(cx.usuario, cx.ahora, s.loc),
	}
	if cx.usuario.InicioSemana != nil {
		d := domain.DiaDe(*cx.usuario.InicioSemana, s.loc)
		v.InicioSemanaDia = &d
	}
	if v.DiasNavegables == nil {
		v.DiasNavegables = []domain.Fecha{}
	}
	return v, nil
}
