//nolint:misspell // vocabulario español por convención del proyecto.
package domain

import "time"

// Eje es el rango de horas que pinta la línea del día (contrato v2.2, D21):
// [DesdeHora, HastaHora), horas de negocio enteras, 0 ≤ DesdeHora < HastaHora ≤ 24.
type Eje struct {
	DesdeHora int
	HastaHora int
}

// EjePorOmision es el eje fijo de v2.1 (7–20).
var EjePorOmision = Eje{DesdeHora: 7, HastaHora: 20}

// EjeDe (spec §3.4, D21): desde = min(7, hora(D), hora(primera)); hasta = max(20,
// ⌈H⌉, hora(última)+1); acotado a 0–24. horas son las actividades visibles.
func EjeDe(h *Horario, horas []time.Time, loc *time.Location) Eje {
	e := EjePorOmision
	if h != nil {
		e.DesdeHora = min(e.DesdeHora, h.Desde.Hora())
		e.HastaHora = max(e.HastaHora, h.Hasta.HoraArriba())
	}
	for _, t := range horas {
		hh := t.In(loc).Hour()
		e.DesdeHora = min(e.DesdeHora, hh)
		e.HastaHora = max(e.HastaHora, hh+1)
	}
	e.DesdeHora = max(0, e.DesdeHora)
	e.HastaHora = min(24, e.HastaHora)
	return e
}

// HorasDeLineas junta la hora de cada punto de las líneas.
func HorasDeLineas(ls []LineaDelDia) []time.Time {
	out := []time.Time{}
	for _, l := range ls {
		for _, p := range l.Puntos {
			out = append(out, p.Hora)
		}
	}
	return out
}

// EnEje devuelve la línea con PorHora reducido a [e.DesdeHora, e.HastaHora).
func (l LineaDelDia) EnEje(e Eje) LineaDelDia {
	ph := make([]Hora, 0, max(0, e.HastaHora-e.DesdeHora))
	for _, h := range l.PorHora {
		if h.Hora >= e.DesdeHora && h.Hora < e.HastaHora {
			ph = append(ph, h)
		}
	}
	l.PorHora = ph
	return l
}

// Hora es la hora entera (0–23).
func (h HoraDelDia) Hora() int { return h.hora }

// HoraArriba es la hora redondeada hacia arriba: 18:00 → 18, 18:30 → 19, 23:59 → 24.
func (h HoraDelDia) HoraArriba() int {
	if h.minuto > 0 {
		return h.hora + 1
	}
	return h.hora
}
