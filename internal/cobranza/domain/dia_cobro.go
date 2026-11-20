// Día de cobro: regla pura que decide qué día de la semana conviene ir a
// cobrar una venta, a partir de (a) el día que el vendedor acordó con el
// cliente y (b) los días en que esa venta realmente ha pagado.
//
// Diseño: docs/superpowers/specs/2026-11-11-dia-de-cobro-design.md §8 y §9.
// Esta regla es de SOLO LECTURA: no toca el sync de pagos ni saldos
// (docs/COBRANZA-SYNC.md). Vive aquí, en Go, y se prueba sin base de datos.
//

//nolint:misspell // Spanish domain vocabulary by project convention.
package domain

import (
	"sort"
	"strings"
	"time"
)

// Parámetros de la estimación (spec §8). Son constantes con nombre para que
// las pruebas las fijen en rojo al cambiarlas.
const (
	// VentanaPagosDiaCobro es cuántos de los últimos pagos de una venta
	// entran a la estimación, sin importar su antigüedad.
	VentanaPagosDiaCobro = 10
	// MinPagosDiaCobro es el mínimo de pagos para estimar; con menos no hay
	// estimación.
	MinPagosDiaCobro = 4
	// MesesHistorialDiaCobro es cuántos meses atrás se leen pagos: los
	// últimos VentanaPagosDiaCobro pagos DENTRO de los últimos 6 meses.
	MesesHistorialDiaCobro = 6
)

// DiaSemanaCobro es un día de la semana en el vocabulario del contrato:
// mayúsculas y sin acentos. Coincide con MSP_VENTAS.DIA_COBRANZA_SEMANA.
type DiaSemanaCobro string

// Días de la semana del contrato.
const (
	DiaCobroLunes     DiaSemanaCobro = "LUNES"
	DiaCobroMartes    DiaSemanaCobro = "MARTES"
	DiaCobroMiercoles DiaSemanaCobro = "MIERCOLES"
	DiaCobroJueves    DiaSemanaCobro = "JUEVES"
	DiaCobroViernes   DiaSemanaCobro = "VIERNES"
	DiaCobroSabado    DiaSemanaCobro = "SABADO"
	DiaCobroDomingo   DiaSemanaCobro = "DOMINGO"
)

// ordenSemanaCobro es el orden de desempate entre días: LUNES..DOMINGO.
var ordenSemanaCobro = [...]DiaSemanaCobro{
	DiaCobroLunes, DiaCobroMartes, DiaCobroMiercoles, DiaCobroJueves,
	DiaCobroViernes, DiaCobroSabado, DiaCobroDomingo,
}

// DiaSemanaCobroDe convierte un time.Weekday al día del contrato.
func DiaSemanaCobroDe(wd time.Weekday) DiaSemanaCobro {
	// time.Weekday: domingo=0..sábado=6; el orden del contrato empieza en lunes.
	return ordenSemanaCobro[(int(wd)+6)%7]
}

// posicionSemana devuelve 0..6 (LUNES..DOMINGO).
func posicionSemana(d DiaSemanaCobro) int {
	for i, v := range ordenSemanaCobro {
		if v == d {
			return i
		}
	}
	return len(ordenSemanaCobro)
}

// AcordadoTipo distingue el día acordado por semana del acordado por mes.
type AcordadoTipo string

// Tipos de día acordado, tal como viajan en el contrato.
const (
	AcordadoTipoSemana AcordadoTipo = "semana"
	AcordadoTipoMes    AcordadoTipo = "mes"
)

// DiaAcordado es el día que el vendedor anotó al vender. Nunca se inventa:
// solo existe si la fuente trae un valor válido.
type DiaAcordado struct {
	Tipo   AcordadoTipo
	Semana DiaSemanaCobro // sólo si Tipo == semana
	Mes    int            // 1..31, sólo si Tipo == mes
}

// AcordadoSemana valida un nombre de día. Solo acepta EXACTAMENTE los siete
// nombres del contrato (spec §9: "solo si es uno de los 7 nombres válidos"):
// ni minúsculas, ni acentos, ni espacios, ni listas. Lo demás no es un día
// acordado y devuelve false.
func AcordadoSemana(nombre string) (DiaAcordado, bool) {
	d := DiaSemanaCobro(nombre)
	if posicionSemana(d) >= len(ordenSemanaCobro) {
		return DiaAcordado{}, false
	}
	return DiaAcordado{Tipo: AcordadoTipoSemana, Semana: d}, true
}

// AcordadoMes valida un día del mes (1..31).
func AcordadoMes(dia int) (DiaAcordado, bool) {
	if dia < 1 || dia > 31 {
		return DiaAcordado{}, false
	}
	return DiaAcordado{Tipo: AcordadoTipoMes, Mes: dia}, true
}

// DiaPagos cuenta los pagos de la ventana que cayeron en un día de la semana.
type DiaPagos struct {
	Dia   DiaSemanaCobro
	Pagos int
}

// EstimacionDiaCobro es la estimación "suele pagar" de una venta.
type EstimacionDiaCobro struct {
	// PagosConsiderados es el tamaño real de la ventana usada (4..10).
	PagosConsiderados int
	// Principal es el día con más pagos; nil si hay empate en el primer lugar.
	Principal *DiaSemanaCobro
	// Dias trae todos los días con al menos un pago, de más a menos; el
	// empate entre días se ordena LUNES..DOMINGO.
	Dias []DiaPagos
}

// EstimarDiaDeCobro aplica las reglas de la sección 8 del diseño.
//
// pagos son los instantes REALES de cobro (con hora; el llamador ya excluyó
// capturas de oficina, cancelados, enganche y condonaciones). mensual indica
// una venta mensual, para la que no se estima día de la semana. oficina es la
// zona horaria del negocio (America/Mexico_City): el día de la semana se
// toma de la hora de la oficina, no de UTC.
//
// Devuelve nil si no hay estimación (mensual o menos de MinPagosDiaCobro).
// No muta pagos.
func EstimarDiaDeCobro(pagos []time.Time, mensual bool, oficina *time.Location) *EstimacionDiaCobro {
	if mensual || len(pagos) < MinPagosDiaCobro {
		return nil
	}
	recientes := append([]time.Time(nil), pagos...)
	sort.Slice(recientes, func(i, j int) bool { return recientes[i].After(recientes[j]) })
	if len(recientes) > VentanaPagosDiaCobro {
		recientes = recientes[:VentanaPagosDiaCobro]
	}

	var cuenta [7]int
	for _, p := range recientes {
		cuenta[posicionSemana(DiaSemanaCobroDe(p.In(oficina).Weekday()))]++
	}

	dias := make([]DiaPagos, 0, len(cuenta))
	for i, n := range cuenta {
		if n > 0 {
			dias = append(dias, DiaPagos{Dia: ordenSemanaCobro[i], Pagos: n})
		}
	}
	// Estable: a igual número de pagos se conserva LUNES..DOMINGO.
	sort.SliceStable(dias, func(i, j int) bool { return dias[i].Pagos > dias[j].Pagos })

	est := &EstimacionDiaCobro{PagosConsiderados: len(recientes), Dias: dias}
	if len(dias) == 1 || dias[0].Pagos > dias[1].Pagos {
		principal := dias[0].Dia
		est.Principal = &principal
	}
	return est
}

// VentaDiaCobro es lo que el endpoint entrega por venta.
type VentaDiaCobro struct {
	DoctoCCID  int
	Acordado   *DiaAcordado
	Estimacion *EstimacionDiaCobro
}

// ArmarVentaDiaCobro junta los dos datos de una venta. Una venta sin día
// acordado y sin estimación NO se manda (segundo valor false).
func ArmarVentaDiaCobro(doctoCCID int, acordado *DiaAcordado, est *EstimacionDiaCobro) (VentaDiaCobro, bool) {
	if acordado == nil && est == nil {
		return VentaDiaCobro{}, false
	}
	return VentaDiaCobro{DoctoCCID: doctoCCID, Acordado: acordado, Estimacion: est}, true
}

// VentaBaseDiaCobro es una venta de la cobranza de una zona tal como la
// entrega hoy /sync/ventas/zona, reducida a lo que el día de cobro necesita.
type VentaBaseDiaCobro struct {
	DoctoCCID int
	// DoctoPVID es el DOCTO_PV_ID del cargo (puente DOCTOS_ENTRE_SIS); nil si
	// la venta no tiene punto de venta ligado.
	DoctoPVID *int
	// Mensual es true cuando la frecuencia de pago es MENSUAL.
	Mensual bool
}

// EsFrecuenciaMensual dice si la frecuencia de pago de la venta es MENSUAL.
// Tolera espacios y minúsculas: el valor sale de LISTAS_ATRIBUTOS.VALOR_DESPLEGADO,
// texto libre de Microsip, y con "MENSUAL " (espacio al final) se estimaba un
// día de la semana para una venta mensual.
func EsFrecuenciaMensual(frec string) bool {
	return strings.ToUpper(strings.TrimSpace(frec)) == "MENSUAL"
}
