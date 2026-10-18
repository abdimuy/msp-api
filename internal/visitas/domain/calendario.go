//nolint:misspell // vocabulario español por convención del proyecto.
package domain

import (
	"fmt"
	"time"
)

// Fecha y hora CIVILES del compromiso (spec §5.1, §5.3, E-VIS-034): un día del
// calendario y una hora de reloj, sin zona. La zona del negocio
// (America/Mexico_City, firebird.BusinessTZ()) se INYECTA cada vez que hay que
// pasar a un instante; este paquete nunca la adivina ni lee el reloj.
//
// Es una copia deliberada de internal/desempeno/domain/calendario.go (Fecha,
// HoraDelDia): depguard impide importar el dominio de otro módulo. Difiere en
// una cosa a propósito: el parseo es ESTRICTO (solo la forma canónica), porque
// aquí la cadena llega del teléfono y una forma no canónica que time.Parse
// aceptara se guardaría distinta de como se capturó.

const (
	formatoFechaCivil = "2006-01-02"
	formatoHoraCivil  = "15:04"
	segundosPorDia    = 24 * 60 * 60
)

// FechaCivil es un día del calendario civil, sin hora ni zona. El valor cero no
// es una fecha válida; ningún constructor público lo devuelve sin error.
type FechaCivil struct {
	anio int
	mes  time.Month
	dia  int
}

// ParseFechaCivil lee exactamente "YYYY-MM-DD" con un día que existe. Rechaza
// cualquier otra forma (espacios, un dígito, separadores distintos, hora) con
// ErrFechaCivilInvalida.
func ParseFechaCivil(s string) (FechaCivil, error) {
	t, err := time.Parse(formatoFechaCivil, s)
	if err != nil || t.Format(formatoFechaCivil) != s {
		return FechaCivil{}, ErrFechaCivilInvalida.WithField("fecha", s)
	}
	return FechaCivil{anio: t.Year(), mes: t.Month(), dia: t.Day()}, nil
}

// FechaCivilDe es el día civil en loc al que pertenece el instante t.
func FechaCivilDe(t time.Time, loc *time.Location) FechaCivil {
	l := t.In(loc)
	return FechaCivil{anio: l.Year(), mes: l.Month(), dia: l.Day()}
}

// String devuelve "YYYY-MM-DD".
func (f FechaCivil) String() string {
	return fmt.Sprintf("%04d-%02d-%02d", f.anio, int(f.mes), f.dia)
}

func (f FechaCivil) clave() int { return f.anio*10000 + int(f.mes)*100 + f.dia }

// Compare devuelve -1, 0 o 1 si f es anterior, igual o posterior a o.
func (f FechaCivil) Compare(o FechaCivil) int {
	switch a, b := f.clave(), o.clave(); {
	case a < b:
		return -1
	case a > b:
		return 1
	}
	return 0
}

// DiasHasta es o − f en días civiles. Se cuenta sobre medianoches UTC, así que
// un cambio de horario de cualquier zona no la mueve; usa segundos Unix y no
// time.Duration, que se satura pasados ~292 años.
func (f FechaCivil) DiasHasta(o FechaCivil) int {
	return int((o.unixUTC() - f.unixUTC()) / segundosPorDia)
}

func (f FechaCivil) unixUTC() int64 {
	return time.Date(f.anio, f.mes, f.dia, 0, 0, 0, 0, time.UTC).Unix()
}

// InicioEn es el instante de las 00:00 de f en loc, devuelto en UTC.
func (f FechaCivil) InicioEn(loc *time.Location) time.Time {
	return time.Date(f.anio, f.mes, f.dia, 0, 0, 0, 0, loc).UTC()
}

// HoraCivil es una hora de reloj "HH:MM" sin día ni zona (la hora de una cita).
type HoraCivil struct {
	hora   int
	minuto int
}

// ParseHoraCivil lee exactamente "HH:MM" con 00 ≤ HH ≤ 23 y 00 ≤ MM ≤ 59; otra
// forma es ErrHoraCivilInvalida.
func ParseHoraCivil(s string) (HoraCivil, error) {
	t, err := time.Parse(formatoHoraCivil, s)
	if err != nil || t.Format(formatoHoraCivil) != s {
		return HoraCivil{}, ErrHoraCivilInvalida.WithField("hora", s)
	}
	return HoraCivil{hora: t.Hour(), minuto: t.Minute()}, nil
}

// String devuelve "HH:MM".
func (h HoraCivil) String() string { return fmt.Sprintf("%02d:%02d", h.hora, h.minuto) }

// EnDia es el instante de h en el día f de loc, devuelto en UTC.
func (h HoraCivil) EnDia(f FechaCivil, loc *time.Location) time.Time {
	return time.Date(f.anio, f.mes, f.dia, h.hora, h.minuto, 0, 0, loc).UTC()
}
