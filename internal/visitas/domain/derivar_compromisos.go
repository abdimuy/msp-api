//nolint:misspell // vocabulario español por convención del proyecto.
package domain

import "time"

// DerivarCompromisos (spec §5.3, E-VIS-036): el estado del compromiso de cada
// venta se DERIVA del historial y nunca se guarda (I9). Es una función pura:
// "hoy" y la zona del negocio se inyectan; aquí no se lee el reloj (la prueba
// de forma de derivar_compromisos_test.go lo vigila). La misma regla vive en
// msp-app-kt (Compromisos.kt) y las dos se amarran con testdata/compromisos/
// (I5).
//
// La regla, en siete puntos (plan visitas P2, Tarea 5):
//
//  1. Visita APLICABLE a la venta V: alcance CLIENTE del cliente de V, o
//     alcance VENTA con VentaID = V (DA-6: toda visita capturada cuenta).
//  2. M = la aplicable más reciente: mayor Instante; empate → menor ID en orden
//     de bytes (E-INF-014).
//  3. Compromiso de una visita para V: si trae cita → tipo cita (con el monto
//     de la promesa si también la trae y la promesa es de V o del cliente,
//     E-VIS-037); si no, si trae promesa y
//     Promesa.VentaID es nil o V → tipo promesa.
//  4. Si M tiene compromiso para V, es el vigente; su estado: cumplida /
//     cita_cumplida si hay pago que cierra; si no, por día (futura, hoy,
//     incumplida hasta 14 días, cerrada_sin_cumplir después).
//  5. Si M no tiene compromiso: P = la aplicable más reciente CON cita anterior
//     a M. Si existe y alguna aplicable posterior a P tiene Instante ≥ inicio
//     de la cita (día + hora en loc; sin hora, inicio del día) → cita_cumplida
//     de P. Si no, sin entrada (reemplazada: no se muestra).
//  6. Pago que cierra el compromiso de la visita X: pago a V no rechazado con
//     Instante estrictamente posterior a X.Instante; sin hora (DA-7), cierra
//     si su fecha civil ≥ la fecha civil de X en loc. Incluye condonación (no
//     se filtra por forma de cobro).
//  7. ColumnaSugeridaDe (ver abajo).
//
// Promesa y cita a la vez → gana la cita (punto 3): DECIDIDO por el dueño el
// 2026-10-17; es el caso compartido 050 del documento 1
// (testdata/estado-cuenta/050-promesa-y-cita-a-la-vez-por-visitar.json) y su
// espejo aquí, testdata/compromisos/047-promesa-y-cita-a-la-vez-por-visitar-caso-050.json.
//
// Una visita posterior SIN compromiso, anterior al inicio de la cita, NO la
// reemplaza: la cita sigue con su estado por pago o por día. DECIDIDO por el
// dueño el 2026-10-18 (E-VIS-038, opción 2); vive en desenlaceCitaAnterior.

// EstadoCompromiso es el estado derivado del compromiso vigente (tabla 5.3.2).
type EstadoCompromiso string

// Los seis estados.
const (
	EstadoCumplida          EstadoCompromiso = "cumplida"
	EstadoCitaCumplida      EstadoCompromiso = "cita_cumplida"
	EstadoVigenteFutura     EstadoCompromiso = "vigente_futura"
	EstadoVigenteHoy        EstadoCompromiso = "vigente_hoy"
	EstadoIncumplida        EstadoCompromiso = "incumplida"
	EstadoCerradaSinCumplir EstadoCompromiso = "cerrada_sin_cumplir"
)

// EstadosCompromiso devuelve los seis en orden estable.
func EstadosCompromiso() []EstadoCompromiso {
	return []EstadoCompromiso{
		EstadoCumplida, EstadoCitaCumplida, EstadoVigenteFutura,
		EstadoVigenteHoy, EstadoIncumplida, EstadoCerradaSinCumplir,
	}
}

// TipoCompromiso distingue promesa de cita.
type TipoCompromiso string

// Los dos tipos.
const (
	TipoPromesa TipoCompromiso = "promesa"
	TipoCita    TipoCompromiso = "cita"
)

// DiasDeGraciaIncumplida es la gracia: hasta hoy − día ≤ 14 el compromiso es incumplida;
// después, cerrada_sin_cumplir (no se muestra).
const DiasDeGraciaIncumplida = 14

// CuentaCompromiso es una venta del universo a derivar.
type CuentaCompromiso struct{ VentaID, ClienteID int }

// VisitaCompromiso es lo que la derivación necesita de una visita.
type VisitaCompromiso struct {
	ID         string
	ClienteID  int
	VentaID    *int
	TipoVisita string
	Instante   time.Time // UTC
	Promesa    *Promesa
	Cita       *Cita
}

// PagoCompromiso es lo que la derivación necesita de un pago (o condonación, o
// captura local pendiente en el teléfono).
type PagoCompromiso struct {
	VentaID   int
	Instante  *time.Time // nil = pago de oficina sin hora (DA-7)
	Fecha     FechaCivil // fecha civil del pago (siempre)
	Rechazado bool
}

// CompromisoVigente es la entrada derivada de una venta.
type CompromisoVigente struct {
	VentaID       int
	VisitaID      string
	Tipo          TipoCompromiso
	Estado        EstadoCompromiso
	Dia           FechaCivil
	Hora          *HoraCivil
	MontoCentavos *int64
}

// ReglaCitaAnterior responde la pregunta abierta del spec (E-VIS-038): cuando
// la visita más reciente a V no trae compromiso y antes hubo una cita, ¿qué le
// pasa a esa cita?
type ReglaCitaAnterior string

// Las dos opciones. En ambas, una visita aplicable con Instante ≥ inicio de la
// cita la CUMPLE (cita_cumplida).
const (
	// ReglaCitaReemplazadaPorCualquierVisita (opción 1): manda la visita más
	// reciente; si no trae compromiso y no llegó al inicio de la cita, la cita
	// queda reemplazada (sin entrada). Un "no estaba" a las 9:00 reemplaza la
	// cita de las 10:00.
	ReglaCitaReemplazadaPorCualquierVisita ReglaCitaAnterior = "cualquier_visita"
	// ReglaCitaSoloDesdeSuInicio (opción 2): una visita SIN compromiso anterior
	// al inicio de la cita no la reemplaza; la cita sigue con su estado (por
	// pago que cierra o por día). Una visita intermedia CON compromiso para V sí
	// la reemplaza (lectura de este dominio, se reporta).
	ReglaCitaSoloDesdeSuInicio ReglaCitaAnterior = "desde_inicio"
)

// ReglaCitaAnteriorVigente es la opción que usa DerivarCompromisos. DECIDIDA
// por el dueño el 2026-10-18 (E-VIS-038): opción 2, una visita anterior a la
// hora de la cita NO la reemplaza y la cita sigue vigente.
const ReglaCitaAnteriorVigente = ReglaCitaSoloDesdeSuInicio

// ReglasCitaAnterior devuelve las dos opciones en orden estable.
func ReglasCitaAnterior() []ReglaCitaAnterior {
	return []ReglaCitaAnterior{ReglaCitaReemplazadaPorCualquierVisita, ReglaCitaSoloDesdeSuInicio}
}

// DerivarCompromisos devuelve, por venta de cuentas, su compromiso derivado.
// Las ventas sin compromiso (o con uno reemplazado) no aparecen. Las visitas y
// pagos de ventas o clientes fuera de cuentas se ignoran. El orden de las
// entradas no importa.
func DerivarCompromisos(
	cuentas []CuentaCompromiso,
	visitas []VisitaCompromiso,
	pagos []PagoCompromiso,
	hoy FechaCivil,
	loc *time.Location,
) map[int]CompromisoVigente {
	return DerivarCompromisosConRegla(cuentas, visitas, pagos, hoy, loc, ReglaCitaAnteriorVigente)
}

// DerivarCompromisosConRegla es DerivarCompromisos con la opción de la regla de
// la cita anterior explícita. Existe para correr los casos compartidos de las
// dos opciones mientras el dueño decide; el código de producción usa
// DerivarCompromisos.
func DerivarCompromisosConRegla(
	cuentas []CuentaCompromiso,
	visitas []VisitaCompromiso,
	pagos []PagoCompromiso,
	hoy FechaCivil,
	loc *time.Location,
	regla ReglaCitaAnterior,
) map[int]CompromisoVigente {
	ix := indexarVisitasCompromiso(visitas)
	pagosPorVenta := map[int][]PagoCompromiso{}
	for _, p := range pagos {
		pagosPorVenta[p.VentaID] = append(pagosPorVenta[p.VentaID], p)
	}
	out := map[int]CompromisoVigente{}
	for _, c := range cuentas {
		if cv, ok := derivarCuenta(c, ix.aplicables(c), pagosPorVenta[c.VentaID], hoy, loc, regla); ok {
			out[c.VentaID] = cv
		}
	}
	return out
}

func derivarCuenta(
	c CuentaCompromiso,
	aplicables []VisitaCompromiso,
	pagos []PagoCompromiso,
	hoy FechaCivil,
	loc *time.Location,
	regla ReglaCitaAnterior,
) (CompromisoVigente, bool) {
	if len(aplicables) == 0 {
		return CompromisoVigente{}, false
	}
	ordenarPorRecencia(aplicables) // [0] = M (punto 2)
	m := aplicables[0]
	if cv, ok := compromisoDe(m, c.VentaID); ok {
		return conEstado(cv, m, pagos, hoy, loc), true
	}
	// Punto 5: M no trae compromiso para V. Solo cuenta la cita más reciente.
	for i := 1; i < len(aplicables); i++ {
		p := aplicables[i]
		if p.Cita == nil {
			continue
		}
		cv, _ := compromisoDe(p, c.VentaID)
		switch desenlaceCitaAnterior(regla, p, aplicables[:i], c.VentaID, loc) {
		case citaCumplida:
			cv.Estado = EstadoCitaCumplida
			return cv, true
		case citaSigue:
			return conEstado(cv, p, pagos, hoy, loc), true
		case citaReemplazada:
		}
		break
	}
	return CompromisoVigente{}, false
}

// conEstado es el punto 4: el estado del compromiso de la visita x.
func conEstado(cv CompromisoVigente, x VisitaCompromiso, pagos []PagoCompromiso, hoy FechaCivil, loc *time.Location) CompromisoVigente {
	cerrado := hayPagoQueCierra(x, pagos, loc)
	switch {
	case cerrado && cv.Tipo == TipoPromesa:
		cv.Estado = EstadoCumplida
	case cerrado:
		cv.Estado = EstadoCitaCumplida
	default:
		cv.Estado = estadoPorDia(cv.Dia, hoy)
	}
	return cv
}

type desenlaceCita int

const (
	citaReemplazada desenlaceCita = iota
	citaCumplida
	citaSigue
)

// desenlaceCitaAnterior es la ÚNICA función que responde "¿una visita posterior
// reemplaza o cumple la cita?" (E-VIS-038, PENDIENTE DUEÑO). p trae la cita;
// posteriores son las visitas aplicables más recientes que p, ninguna con cita.
func desenlaceCitaAnterior(
	regla ReglaCitaAnterior,
	p VisitaCompromiso,
	posteriores []VisitaCompromiso,
	ventaID int,
	loc *time.Location,
) desenlaceCita {
	inicio := inicioDeCita(p.Cita, loc)
	for _, v := range posteriores {
		if !v.Instante.Before(inicio) {
			return citaCumplida
		}
	}
	if regla != ReglaCitaSoloDesdeSuInicio {
		return citaReemplazada
	}
	for _, v := range posteriores {
		if _, ok := compromisoDe(v, ventaID); ok {
			return citaReemplazada
		}
	}
	return citaSigue
}

// compromisoDe es el punto 3, sin estado.
func compromisoDe(v VisitaCompromiso, ventaID int) (CompromisoVigente, bool) {
	cv := CompromisoVigente{VentaID: ventaID, VisitaID: v.ID}
	switch {
	case v.Cita != nil:
		cv.Tipo = TipoCita
		cv.Dia = v.Cita.Fecha()
		cv.Hora = v.Cita.Hora()
		// El monto prometido viaja con la cita solo a la venta de la promesa (o
		// a todas si la promesa es del cliente): la cita es de alcance cliente,
		// la promesa no siempre (E-VIS-037).
		if promesaEsDe(v.Promesa, ventaID) {
			cv.MontoCentavos = v.Promesa.MontoCentavos()
		}
		return cv, true
	case promesaEsDe(v.Promesa, ventaID):
		cv.Tipo = TipoPromesa
		cv.Dia = v.Promesa.Fecha()
		cv.MontoCentavos = v.Promesa.MontoCentavos()
		return cv, true
	}
	return CompromisoVigente{}, false
}

// promesaEsDe: la promesa existe y es de V (su VentaID es V o es nil, del cliente).
func promesaEsDe(p *Promesa, ventaID int) bool {
	return p != nil && (p.ventaID == nil || *p.ventaID == ventaID)
}

// hayPagoQueCierra es el punto 6.
func hayPagoQueCierra(x VisitaCompromiso, pagos []PagoCompromiso, loc *time.Location) bool {
	diaDeX := FechaCivilDe(x.Instante, loc)
	for _, p := range pagos {
		if p.Rechazado {
			continue
		}
		if p.Instante != nil {
			if p.Instante.After(x.Instante) {
				return true
			}
			continue
		}
		if p.Fecha.Compare(diaDeX) >= 0 {
			return true
		}
	}
	return false
}

func estadoPorDia(dia, hoy FechaCivil) EstadoCompromiso {
	switch atraso := dia.DiasHasta(hoy); {
	case atraso < 0:
		return EstadoVigenteFutura
	case atraso == 0:
		return EstadoVigenteHoy
	case atraso <= DiasDeGraciaIncumplida:
		return EstadoIncumplida
	}
	return EstadoCerradaSinCumplir
}

func inicioDeCita(c *Cita, loc *time.Location) time.Time {
	if h := c.Hora(); h != nil {
		return h.EnDia(c.Fecha(), loc)
	}
	return c.Fecha().InicioEn(loc)
}

// ordenarPorRecencia deja primero la más reciente; empate → menor ID en orden
// de bytes. Inserción estable a mano: las listas son cortas y así el orden no
// depende de sort.Slice (que no es estable).
func ordenarPorRecencia(vs []VisitaCompromiso) {
	for i := 1; i < len(vs); i++ {
		for j := i; j > 0 && antesQue(vs[j], vs[j-1]); j-- {
			vs[j], vs[j-1] = vs[j-1], vs[j]
		}
	}
}

// antesQue: a va antes que b en recencia (a es "más reciente").
func antesQue(a, b VisitaCompromiso) bool {
	if !a.Instante.Equal(b.Instante) {
		return a.Instante.After(b.Instante)
	}
	return a.ID < b.ID
}

type indiceVisitasCompromiso struct {
	porVenta   map[int][]VisitaCompromiso
	porCliente map[int][]VisitaCompromiso
}

func indexarVisitasCompromiso(visitas []VisitaCompromiso) indiceVisitasCompromiso {
	ix := indiceVisitasCompromiso{porVenta: map[int][]VisitaCompromiso{}, porCliente: map[int][]VisitaCompromiso{}}
	for _, v := range visitas {
		switch {
		case AlcanceDe(v.TipoVisita, v.Cita != nil) == AlcanceCliente:
			ix.porCliente[v.ClienteID] = append(ix.porCliente[v.ClienteID], v)
		case v.VentaID != nil:
			ix.porVenta[*v.VentaID] = append(ix.porVenta[*v.VentaID], v)
		}
	}
	return ix
}

// aplicables es el punto 1. Devuelve una lista NUEVA (se ordena después).
func (ix indiceVisitasCompromiso) aplicables(c CuentaCompromiso) []VisitaCompromiso {
	propias, delCliente := ix.porVenta[c.VentaID], ix.porCliente[c.ClienteID]
	out := make([]VisitaCompromiso, 0, len(propias)+len(delCliente))
	out = append(out, propias...)
	return append(out, delCliente...)
}

// ColumnaSugerida es lo que el compromiso opina de la columna de la cuenta
// (documento 1, spec §5.3.2). "" = sin opinión: decide el documento 1.
type ColumnaSugerida string

// Las sugerencias.
const (
	ColumnaPorVisitar ColumnaSugerida = "por_visitar"
	ColumnaNoPaga     ColumnaSugerida = "no_paga"
	ColumnaSinOpinion ColumnaSugerida = ""
)

// ColumnasSugeridas devuelve las tres en orden estable.
func ColumnasSugeridas() []ColumnaSugerida {
	return []ColumnaSugerida{ColumnaPorVisitar, ColumnaNoPaga, ColumnaSinOpinion}
}

// ColumnaSugeridaDe (punto 7): vigente_hoy o incumplida (de cualquier tipo) y
// toda cita vigente_futura → por_visitar; promesa vigente_futura → no_paga; el
// resto, sin opinión.
func ColumnaSugeridaDe(c CompromisoVigente) ColumnaSugerida {
	switch c.Estado {
	case EstadoVigenteHoy, EstadoIncumplida:
		return ColumnaPorVisitar
	case EstadoVigenteFutura:
		if c.Tipo == TipoCita {
			return ColumnaPorVisitar
		}
		return ColumnaNoPaga
	case EstadoCumplida, EstadoCitaCumplida, EstadoCerradaSinCumplir:
		return ColumnaSinOpinion
	}
	return ColumnaSinOpinion
}
