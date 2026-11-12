// Package ventas is the cross-module surface of the ventas bounded context.
// Other modules import only this package — never internal/ventas/domain,
// internal/ventas/app or internal/ventas/infra (depguard).
//
// The contract exports the día de cobranza que el vendedor acordó al vender
// (MSP_VENTAS.DIA_COBRANZA_SEMANA / DIA_COBRANZA_MES), para que cobranza lo
// muestre en el detalle de la venta sin leer las tablas de ventas.
//
//nolint:misspell // ventas vocabulary is Spanish per project convention.
package ventas

import "context"

// DiaCobranzaAcordado es el día que el vendedor anotó al vender, tal cual
// está guardado. Semana vacía y Mes nil = el vendedor no anotó ninguno. El
// consumidor valida; este contrato no inventa nada.
type DiaCobranzaAcordado struct {
	// Semana es DIA_COBRANZA_SEMANA (LUNES..DOMINGO) o vacío.
	Semana string
	// Mes es DIA_COBRANZA_MES (1..31) o nil.
	Mes *int
}

// DiasAcordadosReader lee el día de cobranza acordado de las ventas hechas
// con la app nueva, ligadas a Microsip por su DOCTO_PV_ID
// (MSP_VENTAS.MICROSIP_DOCTO_PV_ID, que es el mismo que
// MSP_SALDOS_VENTAS.DOCTO_PV_ID de la cobranza).
type DiasAcordadosReader interface {
	// DiasAcordadosPorDoctoPV devuelve, por DOCTO_PV_ID, el día acordado de
	// las ventas que lo tienen. Los ids sin venta nueva, o sin día anotado,
	// no aparecen en el mapa. Solo lectura.
	DiasAcordadosPorDoctoPV(ctx context.Context, doctoPVIDs []int) (map[int]DiaCobranzaAcordado, error)
}
