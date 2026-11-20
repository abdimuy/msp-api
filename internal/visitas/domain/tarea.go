//nolint:misspell // vocabulario español por convención del proyecto.
package domain

import (
	"math"
	"time"

	"github.com/google/uuid"
)

// Tarea es la tarea de oficina "visitar esta venta" (spec §6.1, §6.2; plan P3
// Tarea 3). La asigna el escritorio; llega a toda la zona por el canal de
// bajada y se cierra sola: su estado (cancelada / atendida / no_atendida /
// pendiente) se DERIVA (DerivarEstadoTarea) y nunca se guarda.
//
// Lo único que cambia una tarea guardada es cancelarla. "Editar" es cancelar
// y asignar otra con ReemplazaA apuntando a la vieja (deja el rastro).
//
// Fechas: Fecha es civil (sin zona); CreatedAt, UpdatedAt y CanceladaAt son
// instantes UTC que el llamador inyecta (aquí no se lee el reloj). UpdatedAt
// lo vuelve a estampar el repositorio DENTRO de la transacción (spec §5.4.4).
type Tarea struct {
	id            uuid.UUID
	ventaID       int
	clienteID     int
	zonaClienteID int
	fecha         FechaCivil
	hora          *HoraCivil
	nota          *string
	reemplazaA    *uuid.UUID
	createdAt     time.Time
	createdBy     uuid.UUID
	updatedAt     time.Time
	updatedBy     uuid.UUID
	canceladaAt   *time.Time
	canceladaBy   *uuid.UUID
}

// MaxNotaTarea es el ancho de MSP_TAREAS_VISITA.NOTA en caracteres.
const MaxNotaTarea = 500

// NuevaTareaParams son los datos de una tarea nueva. Fecha y Hora llegan como
// texto del escritorio ("YYYY-MM-DD", "HH:MM"). Hoy es el día civil del
// negocio y Ahora el instante de la asignación; los dos los da el llamador.
type NuevaTareaParams struct {
	ID            uuid.UUID
	VentaID       int
	ClienteID     int
	ZonaClienteID int // zona de la venta AL ASIGNAR (DA-9)
	Fecha         string
	Hora          *string
	Nota          *string
	ReemplazaA    *uuid.UUID
	Por           uuid.UUID
	Hoy           FechaCivil
	Ahora         time.Time
}

// NuevaTarea valida y construye una tarea. Orden de reglas: id, venta,
// cliente, zona, autor, fecha (formato y no pasada), hora, nota, reemplaza_a.
func NuevaTarea(p NuevaTareaParams) (*Tarea, error) {
	switch {
	case p.ID == uuid.Nil:
		return nil, ErrTareaIDRequerido
	case !enteroDeColumna(p.VentaID):
		return nil, ErrTareaVentaInvalida
	case !enteroDeColumna(p.ClienteID):
		return nil, ErrTareaClienteInvalido
	case !enteroDeColumna(p.ZonaClienteID):
		return nil, ErrTareaZonaInvalida
	case p.Por == uuid.Nil:
		return nil, ErrTareaUsuarioRequerido
	}
	fecha, err := ParseFechaCivil(p.Fecha)
	if err != nil {
		return nil, ErrTareaFechaInvalida.WithField("fecha", p.Fecha)
	}
	if fecha.Compare(p.Hoy) < 0 {
		return nil, ErrTareaFechaPasada
	}
	var hora *HoraCivil
	if p.Hora != nil {
		h, err := ParseHoraCivil(*p.Hora)
		if err != nil {
			return nil, ErrTareaHoraInvalida.WithField("hora", *p.Hora)
		}
		hora = &h
	}
	nota, err := trimOptionalBoundedPtr(p.Nota, MaxNotaTarea, ErrTareaNotaDemasiadoLarga)
	if err != nil {
		return nil, err
	}
	if p.ReemplazaA != nil && *p.ReemplazaA == p.ID {
		return nil, ErrTareaReemplazaASiMisma
	}
	ahora := p.Ahora.UTC()
	return &Tarea{
		id:            p.ID,
		ventaID:       p.VentaID,
		clienteID:     p.ClienteID,
		zonaClienteID: p.ZonaClienteID,
		fecha:         fecha,
		hora:          hora,
		nota:          nota,
		reemplazaA:    copiaUUID(p.ReemplazaA),
		createdAt:     ahora,
		createdBy:     p.Por,
		updatedAt:     ahora,
		updatedBy:     p.Por,
	}, nil
}

// enteroDeColumna: positivo y cabe en INTEGER (int32), como las columnas de
// MSP_TAREAS_VISITA.
func enteroDeColumna(n int) bool { return n > 0 && n <= math.MaxInt32 }

// RehydrateTareaParams son las columnas de una fila de MSP_TAREAS_VISITA.
type RehydrateTareaParams struct {
	ID            uuid.UUID
	VentaID       int
	ClienteID     int
	ZonaClienteID int
	Fecha         FechaCivil
	Hora          *HoraCivil
	Nota          *string
	ReemplazaA    *uuid.UUID
	CreatedAt     time.Time
	CreatedBy     uuid.UUID
	UpdatedAt     time.Time
	UpdatedBy     uuid.UUID
	CanceladaAt   *time.Time
	CanceladaBy   *uuid.UUID
}

// RehydrateTarea reconstruye una tarea leída de la base. No valida: una fila
// guardada se carga tal cual (su fecha ya pasó, por ejemplo).
func RehydrateTarea(p RehydrateTareaParams) *Tarea {
	return &Tarea{
		id:            p.ID,
		ventaID:       p.VentaID,
		clienteID:     p.ClienteID,
		zonaClienteID: p.ZonaClienteID,
		fecha:         p.Fecha,
		hora:          copiaHora(p.Hora),
		nota:          copiaString(p.Nota),
		reemplazaA:    copiaUUID(p.ReemplazaA),
		createdAt:     p.CreatedAt,
		createdBy:     p.CreatedBy,
		updatedAt:     p.UpdatedAt,
		updatedBy:     p.UpdatedBy,
		canceladaAt:   copiaTime(p.CanceladaAt),
		canceladaBy:   copiaUUID(p.CanceladaBy),
	}
}

// MismoContenido dice si o es la misma tarea en lo que el escritorio
// captura: venta, fecha, hora, nota (comparada en NFC) y reemplaza_a. El
// autor y los instantes no cuentan: un reintento los trae distintos y es la
// misma tarea (spec §6.2, mismo id y mismo contenido ⇒ 201 igual).
func (t *Tarea) MismoContenido(o *Tarea) bool {
	return t.ventaID == o.ventaID &&
		t.fecha == o.fecha &&
		igualHora(t.hora, o.hora) &&
		igualNota(t.nota, o.nota) &&
		igualUUID(t.reemplazaA, o.reemplazaA)
}

// Cancelar estampa la cancelación y UpdatedAt/UpdatedBy. Es idempotente:
// devuelve false y no cambia nada si ya estaba cancelada.
func (t *Tarea) Cancelar(por uuid.UUID, ahora time.Time) bool {
	if t.canceladaAt != nil {
		return false
	}
	a := ahora.UTC()
	t.canceladaAt = &a
	t.canceladaBy = copiaUUID(&por)
	t.updatedAt = a
	t.updatedBy = por
	return true
}

// ─── Getters ────────────────────────────────────────────────────────────────

// ID es el UUID de la tarea (llave de idempotencia).
func (t *Tarea) ID() uuid.UUID { return t.id }

// VentaID es el DOCTO_CC_ACR_ID de la venta a visitar.
func (t *Tarea) VentaID() int { return t.ventaID }

// ClienteID es el cliente de la venta.
func (t *Tarea) ClienteID() int { return t.clienteID }

// ZonaClienteID es la zona de la venta al asignar (DA-9).
func (t *Tarea) ZonaClienteID() int { return t.zonaClienteID }

// Fecha es el día civil de la tarea.
func (t *Tarea) Fecha() FechaCivil { return t.fecha }

// Hora es la hora civil de la tarea, o nil si es "sin hora".
func (t *Tarea) Hora() *HoraCivil { return copiaHora(t.hora) }

// Nota es la nota de la oficina, o nil.
func (t *Tarea) Nota() *string { return copiaString(t.nota) }

// ReemplazaA es la tarea que esta reemplaza, o nil.
func (t *Tarea) ReemplazaA() *uuid.UUID { return copiaUUID(t.reemplazaA) }

// CreatedAt es el instante de la asignación (UTC).
func (t *Tarea) CreatedAt() time.Time { return t.createdAt }

// CreatedBy es el usuario que asignó.
func (t *Tarea) CreatedBy() uuid.UUID { return t.createdBy }

// UpdatedAt es el último cambio (UTC); cursor del canal de bajada.
func (t *Tarea) UpdatedAt() time.Time { return t.updatedAt }

// UpdatedBy es el usuario del último cambio.
func (t *Tarea) UpdatedBy() uuid.UUID { return t.updatedBy }

// CanceladaAt es el instante de la cancelación (UTC), o nil.
func (t *Tarea) CanceladaAt() *time.Time { return copiaTime(t.canceladaAt) }

// CanceladaBy es el usuario que canceló, o nil.
func (t *Tarea) CanceladaBy() *uuid.UUID { return copiaUUID(t.canceladaBy) }

func copiaHora(h *HoraCivil) *HoraCivil {
	if h == nil {
		return nil
	}
	v := *h
	return &v
}

func copiaString(s *string) *string {
	if s == nil {
		return nil
	}
	v := *s
	return &v
}

func igualHora(a, b *HoraCivil) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

func igualNota(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return normalizeNFC(*a) == normalizeNFC(*b)
}

func igualUUID(a, b *uuid.UUID) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}
