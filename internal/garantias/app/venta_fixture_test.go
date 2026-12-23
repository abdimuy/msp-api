package app_test

import "github.com/abdimuy/msp-api/internal/garantias/domain"

// ventaDeFixture is the sale a hydrated cliente fixture carries: a cliente
// folio without a sale is "venta por vincular" and the gate would refuse the
// commands these fixtures exercise. A piso folio carries none.
func ventaDeFixture(origen domain.OrigenFolio) *int {
	if origen.EsPiso() {
		return nil
	}
	v := 80
	return &v
}

// venta is the sale a seeded folio carries: none when it is seeded "por
// vincular" or is a piso folio.
func (o opcionesSemilla) venta() *int {
	if o.sinVenta {
		return nil
	}
	return ventaDeFixture(o.origen)
}
