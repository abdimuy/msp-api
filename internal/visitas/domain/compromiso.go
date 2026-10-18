//nolint:misspell // vocabulario español por convención del proyecto.
package domain

import "math"

// Bloques de compromiso de una visita (spec §5.2.2, E-VIS-034): la promesa y la cita son
// dos bloques INDEPENDIENTES que viajan con la visita y se comparan enteros en
// el reenvío (tabla 5.2.3). Su estado (vigente, cumplida, incumplida…) no vive
// aquí ni en la base: se deriva (DerivarCompromisos, I9).
//
// No se rechaza una fecha civil pasada o lejana: perder la visita por un valor
// raro es peor que guardarlo; la métrica visitas.compromiso.fecha_atipica la
// cuenta en la capa de aplicación.

// Promesa es "pagaré tal día (tal monto, de tal venta)". La fecha es
// obligatoria (DA-16: una promesa sin fecha no es compromiso).
type Promesa struct {
	ventaID       *int
	fecha         FechaCivil
	montoCentavos *int64
}

// NuevaPromesa valida el bloque promesa. Devuelve (nil, nil) si los tres campos
// son nil: la visita no trae promesa. Orden de reglas: incompleta, fecha,
// monto, venta.
func NuevaPromesa(ventaID *int, fecha *string, montoCentavos *int64) (*Promesa, error) {
	if ventaID == nil && fecha == nil && montoCentavos == nil {
		return nil, nil //nolint:nilnil // sin bloque es un valor válido del contrato.
	}
	if fecha == nil {
		return nil, ErrVisitaPromesaIncompleta
	}
	f, err := ParseFechaCivil(*fecha)
	if err != nil {
		return nil, ErrVisitaPromesaFechaInvalida.WithField("promesa_fecha", *fecha)
	}
	if montoCentavos != nil && *montoCentavos <= 0 {
		return nil, ErrVisitaPromesaMontoInvalido
	}
	// PROMESA_VENTA_ID es INTEGER: un id que no cabe en int32 no es una venta
	// de Microsip, y sin esta regla llegaba al INSERT como un 500 del driver.
	if ventaID != nil && (*ventaID <= 0 || *ventaID > math.MaxInt32) {
		return nil, ErrVisitaPromesaVentaInvalida
	}
	return &Promesa{ventaID: copiaInt(ventaID), fecha: f, montoCentavos: copiaInt64(montoCentavos)}, nil
}

// VentaID es el DOCTO_CC_ACR_ID prometido, o nil si la promesa es del cliente.
func (p *Promesa) VentaID() *int { return copiaInt(p.ventaID) }

// Fecha es el día civil prometido.
func (p *Promesa) Fecha() FechaCivil { return p.fecha }

// MontoCentavos es el monto prometido en centavos, o nil si no se dijo.
func (p *Promesa) MontoCentavos() *int64 { return copiaInt64(p.montoCentavos) }

// Igual compara los bloques enteros; nil-safe (nil solo es igual a nil).
func (p *Promesa) Igual(o *Promesa) bool {
	if p == nil || o == nil {
		return p == nil && o == nil
	}
	return p.fecha == o.fecha && igualInt(p.ventaID, o.ventaID) && igualInt64(p.montoCentavos, o.montoCentavos)
}

// Cita es "regresa tal día (a tal hora)". La hora es opcional; sin hora, la
// cita empieza al inicio del día (spec §5.3.2).
type Cita struct {
	fecha FechaCivil
	hora  *HoraCivil
}

// NuevaCita valida el bloque cita. Devuelve (nil, nil) si los dos son nil.
func NuevaCita(fecha, hora *string) (*Cita, error) {
	if fecha == nil && hora == nil {
		return nil, nil //nolint:nilnil // sin bloque es un valor válido del contrato.
	}
	if fecha == nil {
		return nil, ErrVisitaCitaIncompleta
	}
	f, err := ParseFechaCivil(*fecha)
	if err != nil {
		return nil, ErrVisitaCitaInvalida.WithField("cita_fecha", *fecha)
	}
	c := &Cita{fecha: f}
	if hora != nil {
		h, err := ParseHoraCivil(*hora)
		if err != nil {
			return nil, ErrVisitaCitaInvalida.WithField("cita_hora", *hora)
		}
		c.hora = &h
	}
	return c, nil
}

// Fecha es el día civil de la cita.
func (c *Cita) Fecha() FechaCivil { return c.fecha }

// Hora es la hora civil de la cita, o nil si es "sin hora".
func (c *Cita) Hora() *HoraCivil {
	if c.hora == nil {
		return nil
	}
	h := *c.hora
	return &h
}

// Igual compara los bloques enteros; nil-safe.
func (c *Cita) Igual(o *Cita) bool {
	if c == nil || o == nil {
		return c == nil && o == nil
	}
	if c.fecha != o.fecha {
		return false
	}
	if c.hora == nil || o.hora == nil {
		return c.hora == nil && o.hora == nil
	}
	return *c.hora == *o.hora
}

func copiaInt(p *int) *int {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func copiaInt64(p *int64) *int64 {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func igualInt(a, b *int) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func igualInt64(a, b *int64) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
