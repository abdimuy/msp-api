package outbound

import "time"

// Clock devuelve la hora actual. Los servicios dependen de este puerto y no de
// time.Now() para que las pruebas usen un reloj fijo o controlable.
type Clock interface {
	Now() time.Time
}

// ProductionClock es el reloj real; siempre devuelve UTC.
type ProductionClock struct{}

// Now devuelve la hora actual en UTC.
func (ProductionClock) Now() time.Time { return time.Now().UTC() }
