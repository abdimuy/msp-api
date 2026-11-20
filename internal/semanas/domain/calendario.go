package domain

import (
	"iter"
	"sort"
	"time"

	"github.com/google/uuid"
)

// Constantes estructurales del calendario.
const (
	// maxLongitudUID es el tamaño de FIREBASE_UID (VARCHAR(128) ASCII).
	maxLongitudUID = 128
	// TopeFuturoPorDefecto es cuánto puede ir un inicio por delante de la hora
	// del servidor (TOPE_FUTURO_SEG = 120, §1.2).
	TopeFuturoPorDefecto = 120 * time.Second
	// VentanaInicioExterno es la cercanía entre el valor y la hora en que se
	// escribió el documento para tomarlo como "un inicio" (caso 4.24a: ±10 min).
	VentanaInicioExterno = 10 * time.Minute
)

// InicioMinimo es la cota estructural contra relojes en cero o en 1970 (I19).
var InicioMinimo = time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)

// Espejo es el estado de la copia de compatibilidad en Firestore.
type Espejo struct {
	Valor      *time.Time
	EscritoEn  *time.Time
	LeidoValor *time.Time
	LeidoEn    *time.Time
	Deriva     bool
}

// CalendarioDeSemanas es la raíz del agregado: una por FIREBASE_UID. Toda
// operación toca a dos semanas vecinas, por eso la versión es del calendario y
// no de la semana (§1.1).
type CalendarioDeSemanas struct {
	uid             string
	usuarioID       *uuid.UUID
	version         int
	versionBase     int
	ultimaSecuencia int
	semanaVigenteID *uuid.UUID
	estadoUsuario   EstadoUsuario
	espejo          Espejo
	createdAt       time.Time
	updatedAt       time.Time
	semanas         []*Semana
	nuevo           bool
	pendientes      []*EventoDeSemana
}

// CrearCalendarioParams son los datos para crear un calendario vacío.
type CrearCalendarioParams struct {
	UID       string
	UsuarioID *uuid.UUID
	Ahora     time.Time
}

// CrearCalendario crea un calendario activo, sin semanas, en versión 0.
func CrearCalendario(p CrearCalendarioParams) (*CalendarioDeSemanas, error) {
	if err := validarUID(p.UID); err != nil {
		return nil, err
	}
	ahora := p.Ahora.UTC()
	return &CalendarioDeSemanas{
		uid: p.UID, usuarioID: p.UsuarioID, estadoUsuario: UsuarioActivo,
		createdAt: ahora, updatedAt: ahora, nuevo: true,
	}, nil
}

// HydrateCalendarioParams lleva un campo por cada campo privado persistido.
type HydrateCalendarioParams struct {
	UID             string
	UsuarioID       *uuid.UUID
	Version         int
	UltimaSecuencia int
	SemanaVigenteID *uuid.UUID
	EstadoUsuario   EstadoUsuario
	Espejo          Espejo
	CreatedAt       time.Time
	UpdatedAt       time.Time
	Semanas         []*Semana
}

// HydrateCalendario reconstruye un calendario persistido sin validar. Las
// semanas se ordenan por INICIO.
func HydrateCalendario(p HydrateCalendarioParams) *CalendarioDeSemanas {
	c := &CalendarioDeSemanas{
		uid: p.UID, usuarioID: p.UsuarioID, version: p.Version, versionBase: p.Version,
		ultimaSecuencia: p.UltimaSecuencia, semanaVigenteID: p.SemanaVigenteID,
		estadoUsuario: p.EstadoUsuario, espejo: p.Espejo,
		createdAt: utc(p.CreatedAt), updatedAt: utc(p.UpdatedAt),
		semanas: append([]*Semana(nil), p.Semanas...),
	}
	c.ordenar()
	return c
}

// UID es el FIREBASE_UID del usuario.
func (c *CalendarioDeSemanas) UID() string { return c.uid }

// UsuarioID enlaza con MSP_USUARIOS cuando existe.
func (c *CalendarioDeSemanas) UsuarioID() *uuid.UUID { return c.usuarioID }

// Version es la versión actual en memoria (sube 1 con cada cambio aplicado).
func (c *CalendarioDeSemanas) Version() int { return c.version }

// VersionBase es la versión con que se cargó: la que el repositorio exige en
// el UPDATE optimista (I13).
func (c *CalendarioDeSemanas) VersionBase() int { return c.versionBase }

// UltimaSecuencia es el último número de la bitácora.
func (c *CalendarioDeSemanas) UltimaSecuencia() int { return c.ultimaSecuencia }

// SemanaVigenteID es el puntero a la semana abierta, o nil.
func (c *CalendarioDeSemanas) SemanaVigenteID() *uuid.UUID { return c.semanaVigenteID }

// EstadoUsuario es el estado del usuario.
func (c *CalendarioDeSemanas) EstadoUsuario() EstadoUsuario { return c.estadoUsuario }

// Espejo es el estado de la copia en Firestore.
func (c *CalendarioDeSemanas) Espejo() Espejo { return c.espejo }

// CreatedAt es el instante de creación.
func (c *CalendarioDeSemanas) CreatedAt() time.Time { return c.createdAt }

// UpdatedAt es el instante del último cambio.
func (c *CalendarioDeSemanas) UpdatedAt() time.Time { return c.updatedAt }

// EsNuevo indica que el calendario aún no existe en la base.
func (c *CalendarioDeSemanas) EsNuevo() bool { return c.nuevo }

// Semanas itera todas las semanas (también las anuladas) por INICIO.
func (c *CalendarioDeSemanas) Semanas() iter.Seq[*Semana] {
	return func(yield func(*Semana) bool) {
		for _, s := range c.semanas {
			if !yield(s) {
				return
			}
		}
	}
}

// SemanasForRepo devuelve el slice de semanas para persistir.
func (c *CalendarioDeSemanas) SemanasForRepo() []*Semana { return c.semanas }

// PendingEventos devuelve una copia de los eventos aún no persistidos.
func (c *CalendarioDeSemanas) PendingEventos() []*EventoDeSemana {
	return append([]*EventoDeSemana(nil), c.pendientes...)
}

// ClearPendingEventos descarta los eventos pendientes tras persistirlos.
func (c *CalendarioDeSemanas) ClearPendingEventos() { c.pendientes = nil }

// SemanaVigente devuelve la semana abierta, o nil.
func (c *CalendarioDeSemanas) SemanaVigente() *Semana {
	for _, s := range c.semanas {
		if s.estado == EstadoAbierta {
			return s
		}
	}
	return nil
}

// SemanaQueContiene devuelve la semana válida donde INICIO <= t < FIN, o nil.
// Una anulada nunca cuenta (I8).
func (c *CalendarioDeSemanas) SemanaQueContiene(t time.Time) *Semana {
	for _, s := range c.semanas {
		if s.Contiene(t) {
			return s
		}
	}
	return nil
}

func (c *CalendarioDeSemanas) validas() []*Semana {
	out := make([]*Semana, 0, len(c.semanas))
	for _, s := range c.semanas {
		if s.EsValida() {
			out = append(out, s)
		}
	}
	return out
}

func (c *CalendarioDeSemanas) ordenar() {
	sort.SliceStable(c.semanas, func(i, j int) bool { return c.semanas[i].inicio.Before(c.semanas[j].inicio) })
}

func (c *CalendarioDeSemanas) clone() *CalendarioDeSemanas {
	d := *c
	d.semanas = make([]*Semana, len(c.semanas))
	for i, s := range c.semanas {
		d.semanas[i] = s.clone()
	}
	d.pendientes = append([]*EventoDeSemana(nil), c.pendientes...)
	return &d
}

func (c *CalendarioDeSemanas) semanaPorEventoCreador(id uuid.UUID) *Semana {
	for _, s := range c.semanas {
		if s.eventoCreadorID == id {
			return s
		}
	}
	return nil
}

func validarUID(uid string) error {
	if uid == "" {
		return ErrCalendarUIDRequired
	}
	if len(uid) > maxLongitudUID {
		return ErrCalendarUIDInvalid
	}
	for i := range len(uid) {
		if uid[i] <= ' ' || uid[i] >= 0x7f {
			return ErrCalendarUIDInvalid
		}
	}
	return nil
}
