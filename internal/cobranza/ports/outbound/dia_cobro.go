//nolint:misspell // Spanish domain vocabulary by project convention.
package outbound

import (
	"context"
	"time"

	"github.com/abdimuy/msp-api/internal/cobranza/domain"
)

// DiaCobroRepo lee, SOLO LECTURA, lo que necesita el día de cobro de una zona.
type DiaCobroRepo interface {
	// VentasDeZona devuelve las ventas que hoy entrega /sync/ventas/zona para
	// la zona y la ventana `desde`, sin lápidas (cargos cancelados o
	// borrados: el teléfono las borra, no tienen día de cobro).
	VentasDeZona(ctx context.Context, zonaID int, desde time.Time) ([]domain.VentaBaseDiaCobro, error)

	// PagosCobradosPorVenta devuelve, por DOCTO_CC_ID de la venta, los
	// instantes REALES de cobro (UTC) de los pagos con FECHA >= pagosDesde de las
	// ventas de VentasDeZona (`desde` define esas ventas):
	// con el mismo filtro de conceptos de /sync/pagos menos las condonaciones,
	// no cancelados, y solo los que traen la hora real de la captura con la
	// app (MSP_PAGOS_RECIBIDOS.FECHA). Sin orden garantizado.
	PagosCobradosPorVenta(ctx context.Context, zonaID int, desde, pagosDesde time.Time) (map[int][]time.Time, error)
}

// DiasAcordadosReader entrega el día de cobranza que anotó el vendedor, por
// DOCTO_PV_ID. Lo implementa un cliente que habla con el módulo ventas por su
// contrato (nunca leyendo sus tablas desde aquí).
type DiasAcordadosReader interface {
	// DiasAcordados devuelve solo los ids que tienen un día acordado válido.
	DiasAcordados(ctx context.Context, doctoPVIDs []int) (map[int]domain.DiaAcordado, error)
}
