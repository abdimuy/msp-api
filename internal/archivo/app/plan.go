package app

import (
	"strings"

	"github.com/shopspring/decimal"

	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

// PlanTexto renders the payment plan of a sale as display text.
func PlanTexto(tipo *string, parcialidad decimal.Decimal, frecuencia, dia string) string {
	if tipo == nil || strings.TrimSpace(*tipo) == "" {
		return "—"
	}
	switch strings.ToUpper(strings.TrimSpace(*tipo)) {
	case "CONTADO":
		return "Contado"
	case "CREDITO":
		frecuencia = strings.TrimSpace(frecuencia)
		dia = strings.TrimSpace(dia)
		if !parcialidad.IsPositive() || frecuencia == "" {
			return "Crédito · plan sin capturar"
		}
		monto := parcialidad.StringFixed(2)
		if parcialidad.IsInteger() {
			monto = parcialidad.StringFixed(0)
		}
		out := "Crédito · $" + monto + " " + frecuencia
		if dia != "" {
			out += " · " + dia
		}
		return out
	}
	return strings.TrimSpace(*tipo)
}

// CapturadaPor returns the first non-empty salesperson name, else the email
// of whoever captured the sale.
func CapturadaPor(v outbound.Venta) string {
	for _, x := range v.Vendedores {
		if n := strings.TrimSpace(x.Nombre); n != "" {
			return n
		}
	}
	return v.CapturadoPorEmail
}
