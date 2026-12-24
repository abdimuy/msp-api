package domain

import "time"

// TonoCobrador is the colour of the warranty band the cobrador's app shows on
// the sale and client details. The phone maps each code to a colour and
// decides nothing else.
//
// The rule, in priority order:
//
//   - atencion: the folio is detenido (it has been in its state for its
//     threshold or longer), whoever has to move it.
//   - lista: the folio is por_entregar (ready for the cobrador to deliver).
//   - te_toca: the folio is por_recolectar (the article is still at the
//     client).
//   - en_curso: anything else — the office has it, or it was delivered and
//     waits to be closed.
type TonoCobrador string

// The tones of the band.
const (
	TonoCobradorEnCurso  TonoCobrador = "en_curso"
	TonoCobradorTeToca   TonoCobrador = "te_toca"
	TonoCobradorLista    TonoCobrador = "lista"
	TonoCobradorAtencion TonoCobrador = "atencion"
)

// String returns the wire form of t.
func (t TonoCobrador) String() string { return string(t) }

// PasosApp is how many simple steps the app shows (D2): the "de 5" of
// "paso 3 de 5".
const PasosApp = len(etiquetasPasoApp) - 1

// What the cobrador has to do, by group. Empty when nothing: the phone then
// shows its own "No te toca nada por ahora".
const (
	TeTocaRecolectar = "Te toca recolectarlo"
	TeTocaEntregar   = "Te toca entregarla en tu visita"
)

// ResumenCobrador is the warranty band of the sale and client details in the
// cobrador's app: where the open folio is on the five simple steps, since
// when, whether it is stopped, its colour and what the cobrador has to do.
// It is derived from Seguimiento and reuses its group (GrupoApp) and step
// (PasoApp), so the band and the app's warranty list say the same thing.
type ResumenCobrador struct {
	Estado     GrupoApp
	Paso       int
	PasosTotal int
	// Etiqueta is the label of Paso ("En la oficina", "Listo para
	// entregar", …), empty when the folio has no step (cancelado).
	Etiqueta string
	// Desde is when the folio entered its current state
	// (Seguimiento.EnFaseDesde).
	Desde      time.Time
	DiasEnFase int
	Detenido   bool
	Tono       TonoCobrador
	TeToca     string
}

// ResumenCobradorDe derives the band from the folio's Seguimiento.
func ResumenCobradorDe(s Seguimiento) ResumenCobrador {
	r := ResumenCobrador{
		Estado:     s.GrupoApp,
		PasosTotal: PasosApp,
		Desde:      s.EnFaseDesde,
		DiasEnFase: s.DiasEnFase,
		Detenido:   s.Detenido,
		Tono:       TonoCobradorEnCurso,
	}
	if s.PasoApp != nil {
		r.Paso = s.PasoApp.Numero
		r.Etiqueta = s.PasoApp.Etiqueta
	}
	switch s.GrupoApp {
	case GrupoAppPorRecolectar:
		r.TeToca = TeTocaRecolectar
		r.Tono = TonoCobradorTeToca
	case GrupoAppPorEntregar:
		r.TeToca = TeTocaEntregar
		r.Tono = TonoCobradorLista
	case GrupoAppEnOficina, GrupoAppTerminado:
	}
	if s.Detenido {
		r.Tono = TonoCobradorAtencion
	}
	return r
}
