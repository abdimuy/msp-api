//nolint:misspell // vocabulario español por convención del proyecto.
package domain

import "time"

// DerivarEstadoTarea (spec §6.3, plan P3 Tarea 3, E-VIS-091): el estado de
// una tarea de oficina se DERIVA del historial y nunca se guarda (la tabla no
// tiene columna de estado). Función pura: "hoy" y la zona del negocio se
// inyectan. La misma regla vive en msp-app-kt (Tareas.kt, plan P3 Tarea 11) y
// las dos se amarran con los casos 057–077 de testdata/compromisos/ (I5).
//
// En este orden, el primero que aplique gana:
//
//  1. cancelada: la tarea tiene CanceladaAt. Gana aunque haya atención; no se
//     informa quién atendió.
//  2. atendida: existe un pago a la venta de la tarea (no rechazado; incluye
//     condonación y, en el teléfono, la captura local pendiente) o una visita
//     APLICABLE a la venta (la misma regla de alcance de DerivarCompromisos,
//     DA-6: alcance CLIENTE del cliente de la venta, o alcance VENTA con esa
//     venta) con instante ESTRICTAMENTE posterior a CreatedAt. Una visita o un
//     pago anteriores a la asignación, o en el mismo instante, no la atienden
//     (decisión del dueño). Pago sin hora (DA-7): atiende si su fecha civil ≥
//     la fecha civil de CreatedAt en loc.
//     Se informa el PRIMERO: menor instante; empate → menor id en orden de
//     bytes (sin importar si es pago o visita). Un pago sin hora se ordena al
//     INICIO de su día civil en loc, la misma convención de "sin hora" que la
//     cita (§5.3.2): DA-7 lo cuenta para todo su día, así que no se le supone
//     una hora más tardía; con una visita del mismo día, se informa el pago
//     (caso 076). El día de la asignación es el civil en loc, no el UTC
//     (caso 075, asignación a las 23:30 locales).
//  3. no_atendida: hoy − Fecha > 14 días (DA-11: se cuenta desde la fecha de
//     la tarea, no desde la asignación). Se cierra.
//  4. pendiente.
//
// La hora de la tarea no cambia el estado: solo decide la hora del aviso.

// EstadoTarea es el estado derivado de una tarea.
type EstadoTarea string

// Los cuatro estados.
const (
	EstadoTareaCancelada  EstadoTarea = "cancelada"
	EstadoTareaAtendida   EstadoTarea = "atendida"
	EstadoTareaNoAtendida EstadoTarea = "no_atendida"
	EstadoTareaPendiente  EstadoTarea = "pendiente"
)

// EstadosTarea devuelve los cuatro en orden estable.
func EstadosTarea() []EstadoTarea {
	return []EstadoTarea{EstadoTareaCancelada, EstadoTareaAtendida, EstadoTareaNoAtendida, EstadoTareaPendiente}
}

// DiasParaNoAtendida es la gracia: hasta hoy − Fecha ≤ 14 la tarea sigue pendiente; después
// es no_atendida (DA-11).
const DiasParaNoAtendida = 14

// TipoAtencion dice qué atendió la tarea.
type TipoAtencion string

// Los dos tipos de atención.
const (
	AtencionPago   TipoAtencion = "pago"
	AtencionVisita TipoAtencion = "visita"
)

// AtendidaPor es el primer pago o visita que atendió la tarea, con su
// cobrador (Por) para pintar "Atendida por <cobrador>".
type AtendidaPor struct {
	Tipo     TipoAtencion
	ID       string
	Por      *int       // cobrador_id de la visita o del pago; nil si no lo trae
	Instante *time.Time // UTC; nil = pago de oficina sin hora (DA-7)
	Fecha    FechaCivil // día civil en la zona del negocio
}

// EstadoDeTarea es el resultado de la derivación. Atendida va solo con
// EstadoTareaAtendida.
type EstadoDeTarea struct {
	Estado   EstadoTarea
	Atendida *AtendidaPor
}

// TareaCompromiso es lo que la derivación necesita de una tarea.
type TareaCompromiso struct {
	ID          string
	VentaID     int
	Fecha       FechaCivil
	Hora        *HoraCivil
	CreatedAt   time.Time  // UTC
	CanceladaAt *time.Time // UTC
}

// DerivarEstadoTarea devuelve el estado de t. cuenta aporta el CLIENTE de la
// venta de la tarea (para el alcance CLIENTE); la venta es siempre t.VentaID.
// Las visitas y pagos que no son de esa venta ni de ese cliente se ignoran, así
// que se puede pasar el historial completo de la zona.
func DerivarEstadoTarea(
	t TareaCompromiso,
	visitas []VisitaCompromiso,
	pagos []PagoCompromiso,
	cuenta CuentaCompromiso,
	hoy FechaCivil,
	loc *time.Location,
) EstadoDeTarea {
	if t.CanceladaAt != nil {
		return EstadoDeTarea{Estado: EstadoTareaCancelada}
	}
	c := CuentaCompromiso{VentaID: t.VentaID, ClienteID: cuenta.ClienteID}
	if a := primeraAtencion(t, indexarVisitasCompromiso(visitas).aplicables(c), pagos, loc); a != nil {
		return EstadoDeTarea{Estado: EstadoTareaAtendida, Atendida: a}
	}
	if t.Fecha.DiasHasta(hoy) > DiasParaNoAtendida {
		return EstadoDeTarea{Estado: EstadoTareaNoAtendida}
	}
	return EstadoDeTarea{Estado: EstadoTareaPendiente}
}

// primeraAtencion es el punto 2. aplicables ya viene filtrada por alcance.
func primeraAtencion(t TareaCompromiso, aplicables []VisitaCompromiso, pagos []PagoCompromiso, loc *time.Location) *AtendidaPor {
	var mejor *AtendidaPor
	var claveMejor time.Time
	considerar := func(clave time.Time, a AtendidaPor) {
		if mejor == nil || clave.Before(claveMejor) || (clave.Equal(claveMejor) && a.ID < mejor.ID) {
			mejor, claveMejor = &a, clave
		}
	}
	diaAsignacion := FechaCivilDe(t.CreatedAt, loc)
	for _, p := range pagos {
		if p.VentaID != t.VentaID || p.Rechazado {
			continue
		}
		if p.Instante != nil {
			if p.Instante.After(t.CreatedAt) {
				considerar(*p.Instante, AtendidaPor{Tipo: AtencionPago, ID: p.ID, Por: copiaInt(p.CobradorID), Instante: copiaTime(p.Instante), Fecha: p.Fecha})
			}
			continue
		}
		if p.Fecha.Compare(diaAsignacion) >= 0 {
			considerar(p.Fecha.InicioEn(loc), AtendidaPor{Tipo: AtencionPago, ID: p.ID, Por: copiaInt(p.CobradorID), Fecha: p.Fecha})
		}
	}
	for _, v := range aplicables {
		if v.Instante.After(t.CreatedAt) {
			i := v.Instante
			considerar(i, AtendidaPor{Tipo: AtencionVisita, ID: v.ID, Por: copiaInt(v.CobradorID), Instante: &i, Fecha: FechaCivilDe(i, loc)})
		}
	}
	return mejor
}
