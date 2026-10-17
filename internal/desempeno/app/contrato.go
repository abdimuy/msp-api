//nolint:misspell // vocabulario español por convención del proyecto.
package app

import "github.com/abdimuy/msp-api/internal/desempeno/domain"

// Contrato es la versión de respuesta que pide el cliente (spec §6.1): sin el
// parámetro se sirve v2.1 congelado, el que entiende el escritorio 1.26.0.
type Contrato string

// Versiones servidas.
const (
	Contrato21 Contrato = "2.1"
	Contrato22 Contrato = "2.2"
)

// ParseContrato interpreta el parámetro: "" o "2.1" → 2.1; "2.2" → 2.2; cualquier otro, 422.
func ParseContrato(s string) (Contrato, error) {
	switch s {
	case "", string(Contrato21):
		return Contrato21, nil
	case string(Contrato22):
		return Contrato22, nil
	}
	return "", invalido("contrato")
}

// Parametros enciende en 2.2 el recorte de horas activas al horario y el
// por_hora de 24 h (D21). En 2.1 los deja como vienen (apagados).
func (c Contrato) Parametros(p domain.ParametrosJornada) domain.ParametrosJornada {
	if c == Contrato22 {
		p.RecortarAlHorario = true
		p.PorHoraDelDia = true
	}
	return p
}
