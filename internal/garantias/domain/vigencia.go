package domain

import (
	"time"

	"github.com/shopspring/decimal"
)

// MesesVigenciaGarantia is how long a sale is covered: the warranty is valid
// until the same calendar day this many months after the sale. Taken from the
// approved design (venta del 14 mar 2026 → "Garantía vigente hasta 14 mar
// 2027"); change the constant and run the tests when the rule changes.
const MesesVigenciaGarantia = 12

// VigenciaDeVenta returns the last day of the warranty of a sale made on
// fechaVenta. Both are calendar dates carried as midnight UTC, the convention
// of VIGENCIA_HASTA (a DATE column). When the target month has no such day
// the warranty ends on that month's last day: a sale of 29 feb ends on 28 feb,
// never on 1 mar (time.AddDate would normalize it into March).
func VigenciaDeVenta(fechaVenta time.Time) time.Time {
	d := fechaVenta.UTC()
	primero := time.Date(d.Year(), d.Month(), 1, 0, 0, 0, 0, time.UTC).AddDate(0, MesesVigenciaGarantia, 0)
	ultimo := primero.AddDate(0, 1, -1).Day()
	return time.Date(primero.Year(), primero.Month(), min(d.Day(), ultimo), 0, 0, 0, 0, time.UTC)
}

// GarantiaVigente reports whether a warranty valid through vigencia (a
// calendar date, midnight UTC) still covers hoy (a calendar date, midnight
// UTC): the last day counts. Opening a folio out of warranty is not blocked
// (spec §9.2); the screens only show it.
func GarantiaVigente(vigencia, hoy time.Time) bool {
	return !hoy.After(vigencia)
}

// EstadoCuentaDeSaldo derives the account state snapshot of a sale from its
// outstanding balance: nothing pending is liquidada, anything above zero is
// saldo_pendiente.
func EstadoCuentaDeSaldo(saldo decimal.Decimal) EstadoCuenta {
	if saldo.IsPositive() {
		return EstadoCuentaSaldoPendiente
	}
	return EstadoCuentaLiquidada
}

// zonaNegocio is America/Mexico_City as a fixed UTC-6 offset: Mexico has had
// no daylight saving time since October 2022, and a fixed zone needs no tzdata
// on the Windows server.
var zonaNegocio = time.FixedZone("America/Mexico_City", -6*60*60)

// HoyEnNegocio returns the business calendar date of ahora as midnight UTC,
// the convention GarantiaVigente compares with.
func HoyEnNegocio(ahora time.Time) time.Time {
	l := ahora.In(zonaNegocio)
	return time.Date(l.Year(), l.Month(), l.Day(), 0, 0, 0, 0, time.UTC)
}
