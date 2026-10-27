package domain_test

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// La paridad literal por literal con desempeño vive en
// cmd/api/alcance_visitas_paridad_test.go (este paquete no puede importar el
// dominio de desempeño). Aquí, la tabla en sí.
func TestAlcanceDe(t *testing.T) {
	t.Parallel()
	esCliente := func(t domain.TipoVisita) bool {
		return t == domain.TipoVisitaNoSeEncontraba || t == domain.TipoVisitaCasaCerrada || t == domain.TipoVisitaSoloMenores
	}
	for _, tipo := range domain.TiposVisitaValidos() {
		quiero := domain.AlcanceVenta
		if esCliente(tipo) {
			quiero = domain.AlcanceCliente
		}
		assert.Equal(t, quiero, domain.AlcanceDe(string(tipo), false), tipo)
		assert.Equal(t, domain.AlcanceCliente, domain.AlcanceDe(string(tipo), true), "%s con cita", tipo)
	}
	assert.Equal(t, domain.AlcanceVenta, domain.AlcanceDe("", false), "fuera del catálogo: venta")
	assert.Equal(t, domain.AlcanceVenta, domain.AlcanceDe("Pidió tiempo para pagar", false))
	assert.Equal(t, domain.AlcanceCliente, domain.AlcanceDe("", true))
}
