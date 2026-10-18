//nolint:misspell // vocabulario español por convención del proyecto.
package domain

// Alcance de una visita sobre las ventas del cliente (spec §5.3.1, DA-6): una
// visita de alcance VENTA toca solo la venta ligada (IMPTE_DOCTO_CC_ID); una de
// alcance CLIENTE toca todas las ventas de su cliente.
//
// Copia FIEL de internal/desempeno/domain (estadoPorTipoVisita +
// EstadoCuenta.Alcance, que a su vez copian TipoVisitaCatalogo.kt de
// msp-app-kt): depguard impide importar el dominio de otro módulo, así que la
// igualdad la amarra cmd/api/alcance_visitas_paridad_test.go literal por
// literal. Si cambia allá, esa prueba se pone roja aquí.
type Alcance int

// Los dos alcances.
const (
	AlcanceVenta Alcance = iota
	AlcanceCliente
)

// alcancePorTipoVisita: solo los tres "no estaba" (EstadoNoEstaba en
// desempeño) son de cliente; todo lo demás, de venta. Los 14 literales van
// explícitos para que la tabla se revise contra la de desempeño a ojo.
var alcancePorTipoVisita = map[TipoVisita]Alcance{
	TipoVisitaNoSeEncontraba:          AlcanceCliente,
	TipoVisitaCasaCerrada:             AlcanceCliente,
	TipoVisitaSoloMenores:             AlcanceCliente,
	TipoVisitaSeEsconde:               AlcanceVenta,
	TipoVisitaNoResponde:              AlcanceVenta,
	TipoVisitaSeEscuchanRuidos:        AlcanceVenta,
	TipoVisitaPideTiempo:              AlcanceVenta,
	TipoVisitaNoVaADarPago:            AlcanceVenta,
	TipoVisitaTienePeroNoPaga:         AlcanceVenta,
	TipoVisitaFueGrosero:              AlcanceVenta,
	TipoVisitaPideReagendar:           AlcanceVenta,
	TipoVisitaLegacyNoVaADarPago:      AlcanceVenta,
	TipoVisitaLegacyDijoQueNoVaAPagar: AlcanceVenta,
	TipoVisitaLegacySeEscondeYNoSale:  AlcanceVenta,
}

// AlcanceDe es desempenodomain.AlcanceDeTipoVisita: función TOTAL. Tener cita
// fuerza el alcance de la cita (CLIENTE) venga con el literal que venga, igual
// que EstadoDeTipoVisita fuerza cita_a_una_hora; un literal fuera del catálogo
// es VENTA (el estado desconocido de desempeño es visite_vuelvo).
func AlcanceDe(tipo string, tieneCita bool) Alcance {
	if tieneCita {
		return AlcanceCliente
	}
	if a, ok := alcancePorTipoVisita[TipoVisita(tipo)]; ok {
		return a
	}
	return AlcanceVenta
}
