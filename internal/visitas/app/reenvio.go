//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// diasFechaAtipica: una fecha civil de compromiso a más de un año de hoy (en
// la zona del negocio) es rara pero NO se rechaza (spec §5.2.2): perder la
// visita por un valor raro es peor que guardarlo. Solo se cuenta.
const diasFechaAtipica = 365

// resolverReenvio aplica la tabla 5.2.3 (spec §5.2.3, cierra H6) a un reenvío
// del mismo id: existente es la fila del servidor, entrante la petición ya
// validada por NewVisita. La decisión es domain.CompararReenvio; aquí solo se
// actúa:
//
//   - bloque distinto → 422 visita_compromiso_distinto y NADA escrito (la
//     petición queda en la bandeja, DA-1);
//   - bloque nulo en el servidor y presente en la petición → relleno
//     compare-and-set (rellenar);
//   - todo lo demás (igual, o presente en el servidor y ausente en la
//     petición, I10) → la fila tal cual, sin escribir.
//
// Los campos base distintos solo se registran (fase A, DA-12). Debe llamarse
// ANTES de cualquier escritura del reenvío (blobs, fotos), para que el 422 no
// deje nada a medias.
func (s *Service) resolverReenvio(ctx context.Context, existente, entrante *domain.Visita) (*domain.Visita, error) {
	d := domain.CompararReenvio(existente, entrante)
	id := entrante.ID().String()
	for _, campo := range d.BaseDistinta {
		s.logger().InfoContext(ctx, "visitas.reenvio.base_distinta", "campo", campo, "visita_id", id)
	}
	switch {
	case d.Distinto:
		s.logger().InfoContext(ctx, "visitas.reenvio.compromiso_distinto", "visita_id", id)
		return nil, domain.ErrVisitaCompromisoDistinto
	case d.RellenarPromesa || d.RellenarCita:
		return s.rellenar(ctx, entrante, d)
	default:
		s.logger().InfoContext(ctx, "visitas.reenvio.igual", "visita_id", id)
		return existente, nil
	}
}

// rellenar escribe los bloques que la decisión pide con UN compare-and-set
// (repo.RellenarCompromiso) y relee la fila para devolverla completa. Si el
// compare-and-set afectó menos bloques de los pedidos, otro reenvío rellenó
// en medio: la relectura se reevalúa UNA vez, sin volver a escribir —
//
//   - el otro escribió lo mismo → éxito con la fila releída;
//   - escribió otra cosa → 422 visita_compromiso_distinto;
//   - el bloque sigue leyéndose nulo (la columna trae un valor que el dominio
//     no pudo leer, así que el compare-and-set nunca la tocará) → también
//     422: un 5xx haría que el teléfono reintentara contra una fila que no va
//     a cambiar, y un segundo intento sería un bucle.
func (s *Service) rellenar(ctx context.Context, entrante *domain.Visita, d domain.DecisionReenvio) (*domain.Visita, error) {
	var (
		p       *domain.Promesa
		c       *domain.Cita
		pedidos int64
	)
	if d.RellenarPromesa {
		p = entrante.Promesa()
		pedidos++
	}
	if d.RellenarCita {
		c = entrante.Cita()
		pedidos++
	}
	afectadas, err := s.repo.RellenarCompromiso(ctx, entrante.ID(), p, c)
	if err != nil {
		return nil, err
	}
	releida, err := s.repo.FindByID(ctx, entrante.ID())
	if err != nil {
		return nil, err
	}
	id := entrante.ID().String()
	if afectadas < pedidos {
		d2 := domain.CompararReenvio(releida, entrante)
		if d2.Distinto {
			s.logger().InfoContext(ctx, "visitas.reenvio.compromiso_distinto", "visita_id", id, "tras_relectura", true)
			return nil, domain.ErrVisitaCompromisoDistinto
		}
		if d2.RellenarPromesa || d2.RellenarCita {
			s.logger().WarnContext(ctx, "visitas.reenvio.relleno_sin_efecto", "visita_id", id)
			return nil, domain.ErrVisitaCompromisoDistinto
		}
	}
	s.logger().InfoContext(ctx, "visitas.reenvio.relleno", "visita_id", id,
		"promesa", d.RellenarPromesa, "cita", d.RellenarCita, "filas", afectadas)
	return releida, nil
}

// contarFechaAtipica registra visitas.compromiso.fecha_atipica por cada bloque
// cuya fecha civil está a más de diasFechaAtipica de hoy. "Hoy" es el día
// civil del negocio (America/Mexico_City): a las 23:30 locales ya es mañana en
// UTC (Review Focus 2). Nunca rechaza.
func (s *Service) contarFechaAtipica(ctx context.Context, v *domain.Visita, hoy domain.FechaCivil) {
	revisar := func(bloque string, f domain.FechaCivil) {
		if dias := hoy.DiasHasta(f); dias < -diasFechaAtipica || dias > diasFechaAtipica {
			s.logger().InfoContext(ctx, "visitas.compromiso.fecha_atipica",
				"visita_id", v.ID().String(), "bloque", bloque, "fecha", f.String(), "dias", dias)
		}
	}
	if p := v.Promesa(); p != nil {
		revisar("promesa", p.Fecha())
	}
	if c := v.Cita(); c != nil {
		revisar("cita", c.Fecha())
	}
}

// diaDelNegocio es el día civil del negocio (firebird.BusinessTZ) al que
// pertenece el instante t. La zona se inyecta aquí, en la capa de aplicación:
// el dominio nunca la adivina.
func diaDelNegocio(t time.Time) domain.FechaCivil {
	return domain.FechaCivilDe(t, firebird.BusinessTZ())
}
