package domain

import (
	"time"

	"github.com/google/uuid"
)

// Semana es una semana de cobro de un usuario: el rango semiabierto
// [INICIO, FIN). Es hija de CalendarioDeSemanas: sólo la raíz la construye
// (nuevaSemana); el repositorio la reconstruye con HydrateSemana.
type Semana struct {
	id              uuid.UUID
	uid             string
	inicio          time.Time
	fin             *time.Time
	estado          Estado
	motivoFin       MotivoFin
	inicioOriginal  time.Time
	inicioCliente   *time.Time
	origen          Origen
	precision       Precision
	zonaClienteID   *int
	cobradorID      *int
	eventoCreadorID uuid.UUID
	creadaPor       string
	anuladaEn       *time.Time
	anuladaPor      string
	motivoAnulacion string
	revision        Revision
	createdAt       time.Time
	updatedAt       time.Time
}

// HydrateSemanaParams lleva un campo por cada campo privado de Semana.
type HydrateSemanaParams struct {
	ID              uuid.UUID
	UID             string
	Inicio          time.Time
	Fin             *time.Time
	Estado          Estado
	MotivoFin       MotivoFin
	InicioOriginal  time.Time
	InicioCliente   *time.Time
	Origen          Origen
	Precision       Precision
	ZonaClienteID   *int
	CobradorID      *int
	EventoCreadorID uuid.UUID
	CreadaPor       string
	AnuladaEn       *time.Time
	AnuladaPor      string
	MotivoAnulacion string
	Revision        Revision
	CreatedAt       time.Time
	UpdatedAt       time.Time
}

// HydrateSemana reconstruye una semana persistida sin validar: el repositorio
// garantiza que lo escrito ya pasó por el dominio. Verificar lo comprueba de
// nuevo al cargar un calendario.
func HydrateSemana(p HydrateSemanaParams) *Semana {
	return &Semana{
		id: p.ID, uid: p.UID, inicio: utc(p.Inicio), fin: utcPtr(p.Fin), estado: p.Estado,
		motivoFin: p.MotivoFin, inicioOriginal: utc(p.InicioOriginal), inicioCliente: utcPtr(p.InicioCliente),
		origen: p.Origen, precision: p.Precision, zonaClienteID: p.ZonaClienteID, cobradorID: p.CobradorID,
		eventoCreadorID: p.EventoCreadorID, creadaPor: p.CreadaPor, anuladaEn: utcPtr(p.AnuladaEn),
		anuladaPor: p.AnuladaPor, motivoAnulacion: p.MotivoAnulacion, revision: p.Revision,
		createdAt: utc(p.CreatedAt), updatedAt: utc(p.UpdatedAt),
	}
}

// ID es el identificador de la semana.
func (s *Semana) ID() uuid.UUID { return s.id }

// UID es el FIREBASE_UID del usuario dueño.
func (s *Semana) UID() string { return s.uid }

// Inicio es el instante efectivo vigente (UTC).
func (s *Semana) Inicio() time.Time { return s.inicio }

// Fin es el fin materializado; nil mientras la semana está abierta.
func (s *Semana) Fin() *time.Time { return copyTimePtr(s.fin) }

// Estado es el estado actual.
func (s *Semana) Estado() Estado { return s.estado }

// MotivoFin explica el cierre; vacío si abierta o anulada.
func (s *Semana) MotivoFin() MotivoFin { return s.motivoFin }

// InicioOriginal es el inicio con que nació; no cambia nunca (I14).
func (s *Semana) InicioOriginal() time.Time { return s.inicioOriginal }

// InicioCliente es lo que dijo el reloj del teléfono, sin corregir.
func (s *Semana) InicioCliente() *time.Time { return copyTimePtr(s.inicioCliente) }

// Origen dice quién creó la semana; no cambia nunca (I14).
func (s *Semana) Origen() Origen { return s.origen }

// Precision distingue exacta de aproximada.
func (s *Semana) Precision() Precision { return s.precision }

// ZonaClienteID es la foto de la zona al iniciar.
func (s *Semana) ZonaClienteID() *int { return s.zonaClienteID }

// CobradorID es la foto del cobrador al iniciar.
func (s *Semana) CobradorID() *int { return s.cobradorID }

// EventoCreadorID es el evento de la bitácora que la creó; no cambia nunca (I14).
func (s *Semana) EventoCreadorID() uuid.UUID { return s.eventoCreadorID }

// CreadaPor es el uid del actor que la creó; no cambia nunca (I14).
func (s *Semana) CreadaPor() string { return s.creadaPor }

// AnuladaEn es el instante de la anulación, si existe.
func (s *Semana) AnuladaEn() *time.Time { return copyTimePtr(s.anuladaEn) }

// AnuladaPor es el uid de quien la anuló.
func (s *Semana) AnuladaPor() string { return s.anuladaPor }

// MotivoAnulacion es el motivo escrito al anular.
func (s *Semana) MotivoAnulacion() string { return s.motivoAnulacion }

// Revision es la marca para la oficina.
func (s *Semana) Revision() Revision { return s.revision }

// CreatedAt es el instante de creación.
func (s *Semana) CreatedAt() time.Time { return s.createdAt }

// UpdatedAt es el instante del último cambio.
func (s *Semana) UpdatedAt() time.Time { return s.updatedAt }

// EsValida indica si la semana cuenta (no está anulada).
func (s *Semana) EsValida() bool { return s.estado != EstadoAnulada }

// Contiene indica si el instante t cae en [INICIO, FIN). Una semana anulada
// nunca contiene nada (I8).
func (s *Semana) Contiene(t time.Time) bool {
	if !s.EsValida() {
		return false
	}
	t = t.UTC()
	if t.Before(s.inicio) {
		return false
	}
	return s.fin == nil || t.Before(*s.fin)
}

func (s *Semana) clone() *Semana {
	c := *s
	c.fin = copyTimePtr(s.fin)
	c.inicioCliente = copyTimePtr(s.inicioCliente)
	c.anuladaEn = copyTimePtr(s.anuladaEn)
	return &c
}

func utc(t time.Time) time.Time { return t.UTC() }

func utcPtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}

func copyTimePtr(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	c := *t
	return &c
}
