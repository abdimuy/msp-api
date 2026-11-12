//nolint:misspell // Spanish domain vocabulary by project convention.
package cobranzahttp

import (
	"time"

	cobranzaapp "github.com/abdimuy/msp-api/internal/cobranza/app"
	"github.com/abdimuy/msp-api/internal/cobranza/domain"
)

// DiaDeCobroInput contiene los parámetros de GET /cobranza/dia-de-cobro.
type DiaDeCobroInput struct {
	Zona int `query:"zona" required:"true" minimum:"1" doc:"ZONA_CLIENTE_ID de la zona del cobrador"`
}

// DiaDeCobroOutput envuelve la respuesta.
type DiaDeCobroOutput struct {
	Body DiaDeCobroBody
}

// DiaDeCobroBody es el contrato FIJO de la sección 10 del diseño
// (docs/superpowers/specs/2026-11-11-dia-de-cobro-design.md). No cambiarlo sin
// coordinar con la app: se construye en paralelo contra esta forma.
type DiaDeCobroBody struct {
	CalculadoEn string               `json:"calculado_en" doc:"RFC3339 UTC"`
	Ventas      []DiaDeCobroVentaDTO `json:"ventas"`
}

// DiaDeCobroVentaDTO es una venta con su día acordado y su estimación.
type DiaDeCobroVentaDTO struct {
	DoctoCCID  int                    `json:"docto_cc_id"`
	Acordado   *AcordadoDTO           `json:"acordado"   doc:"Día que anotó el vendedor; nulo si no hay"`
	Estimacion *EstimacionDiaCobroDTO `json:"estimacion" doc:"Nulo: menos de 4 pagos o venta mensual"`
}

// AcordadoDTO es el día acordado: tipo "semana" → dia es LUNES..DOMINGO (sin acentos); tipo "mes"
// → dia es un entero 1..31.
type AcordadoDTO struct {
	Tipo string `json:"tipo" enum:"semana,mes"`
	Dia  any    `json:"dia"  doc:"LUNES..DOMINGO (tipo semana) o 1..31 (tipo mes)"`
}

// EstimacionDiaCobroDTO es el "suele pagar" de la venta.
type EstimacionDiaCobroDTO struct {
	PagosConsiderados int           `json:"pagos_considerados" doc:"4 a 10"`
	Principal         *string       `json:"principal"          doc:"Día con más pagos; nulo si hay empate en el primer lugar"`
	Dias              []DiaPagosDTO `json:"dias"               doc:"Todos los días con al menos un pago, de más a menos; empate: LUNES..DOMINGO"`
}

// DiaPagosDTO cuenta los pagos de un día.
type DiaPagosDTO struct {
	Dia   string `json:"dia"`
	Pagos int    `json:"pagos"`
}

func toDiaDeCobroBody(r cobranzaapp.DiaDeCobroResultado) DiaDeCobroBody {
	ventas := make([]DiaDeCobroVentaDTO, 0, len(r.Ventas))
	for _, v := range r.Ventas {
		ventas = append(ventas, DiaDeCobroVentaDTO{
			DoctoCCID:  v.DoctoCCID,
			Acordado:   toAcordadoDTO(v.Acordado),
			Estimacion: toEstimacionDTO(v.Estimacion),
		})
	}
	return DiaDeCobroBody{CalculadoEn: r.CalculadoEn.UTC().Format(time.RFC3339), Ventas: ventas}
}

func toAcordadoDTO(a *domain.DiaAcordado) *AcordadoDTO {
	if a == nil {
		return nil
	}
	if a.Tipo == domain.AcordadoTipoMes {
		return &AcordadoDTO{Tipo: string(a.Tipo), Dia: a.Mes}
	}
	return &AcordadoDTO{Tipo: string(a.Tipo), Dia: string(a.Semana)}
}

func toEstimacionDTO(e *domain.EstimacionDiaCobro) *EstimacionDiaCobroDTO {
	if e == nil {
		return nil
	}
	dias := make([]DiaPagosDTO, 0, len(e.Dias))
	for _, d := range e.Dias {
		dias = append(dias, DiaPagosDTO{Dia: string(d.Dia), Pagos: d.Pagos})
	}
	var principal *string
	if e.Principal != nil {
		p := string(*e.Principal)
		principal = &p
	}
	return &EstimacionDiaCobroDTO{PagosConsiderados: e.PagosConsiderados, Principal: principal, Dias: dias}
}
