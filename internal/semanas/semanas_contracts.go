// Package semanas es la superficie que otros módulos pueden importar del
// historial de semanas de cobro. En la fase 1 nada lo consume: solo declara el
// tipo mínimo de la semana vigente para cuando desempeño, rutas y cobranza lo
// consuman por contrato (diseno-historial-semanas.md §6.2).
package semanas

import "time"

// SemanaVigente es la semana abierta de un usuario, tal como la ven otros
// módulos.
type SemanaVigente struct {
	// ID de la semana.
	ID string
	// UID es el FIREBASE_UID del usuario.
	UID string
	// Inicio es el instante efectivo de inicio (UTC).
	Inicio time.Time
	// Version es la versión del calendario con que se leyó.
	Version int
}
