package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"

	"github.com/google/uuid"
)

// EventoDeSemana es una fila de la bitácora. Sólo se agrega: no tiene métodos
// que cambien nada ni UPDATED_AT (I9).
type EventoDeSemana struct {
	id                 uuid.UUID
	uid                string
	secuencia          int
	tipo               TipoEvento
	resultado          Resultado
	codigoRechazo      string
	semanaID           *uuid.UUID
	semanaBaseID       *uuid.UUID
	inicioAntes        *time.Time
	inicioDespues      *time.Time
	finAntes           *time.Time
	finDespues         *time.Time
	vecinaID           *uuid.UUID
	vecinaFinAntes     *time.Time
	vecinaFinDespues   *time.Time
	versionAntes       int
	versionDespues     int
	actorUID           string
	actorRol           string
	canal              Canal
	dispositivoID      string
	appVersion         string
	capturadoEnCliente *time.Time
	enviadoEnCliente   *time.Time
	recibidoEn         time.Time
	confirmado         *bool
	motivo             string
	huella             string
	datos              string
	createdAt          time.Time
}

// HydrateEventoParams lleva un campo por cada campo privado del evento.
type HydrateEventoParams struct {
	ID                 uuid.UUID
	UID                string
	Secuencia          int
	Tipo               TipoEvento
	Resultado          Resultado
	CodigoRechazo      string
	SemanaID           *uuid.UUID
	SemanaBaseID       *uuid.UUID
	InicioAntes        *time.Time
	InicioDespues      *time.Time
	FinAntes           *time.Time
	FinDespues         *time.Time
	VecinaID           *uuid.UUID
	VecinaFinAntes     *time.Time
	VecinaFinDespues   *time.Time
	VersionAntes       int
	VersionDespues     int
	ActorUID           string
	ActorRol           string
	Canal              Canal
	DispositivoID      string
	AppVersion         string
	CapturadoEnCliente *time.Time
	EnviadoEnCliente   *time.Time
	RecibidoEn         time.Time
	Confirmado         *bool
	Motivo             string
	Huella             string
	Datos              string
	CreatedAt          time.Time
}

// HydrateEvento reconstruye un evento persistido sin validar.
func HydrateEvento(p HydrateEventoParams) *EventoDeSemana {
	return &EventoDeSemana{
		id: p.ID, uid: p.UID, secuencia: p.Secuencia, tipo: p.Tipo, resultado: p.Resultado,
		codigoRechazo: p.CodigoRechazo, semanaID: p.SemanaID, semanaBaseID: p.SemanaBaseID,
		inicioAntes: utcPtr(p.InicioAntes), inicioDespues: utcPtr(p.InicioDespues),
		finAntes: utcPtr(p.FinAntes), finDespues: utcPtr(p.FinDespues), vecinaID: p.VecinaID,
		vecinaFinAntes: utcPtr(p.VecinaFinAntes), vecinaFinDespues: utcPtr(p.VecinaFinDespues),
		versionAntes: p.VersionAntes, versionDespues: p.VersionDespues, actorUID: p.ActorUID,
		actorRol: p.ActorRol, canal: p.Canal, dispositivoID: p.DispositivoID, appVersion: p.AppVersion,
		capturadoEnCliente: utcPtr(p.CapturadoEnCliente), enviadoEnCliente: utcPtr(p.EnviadoEnCliente),
		recibidoEn: utc(p.RecibidoEn), confirmado: p.Confirmado, motivo: p.Motivo, huella: p.Huella,
		datos: p.Datos, createdAt: utc(p.CreatedAt),
	}
}

// ID es el identificador del evento (el UUID del cliente si lo mandó).
func (e *EventoDeSemana) ID() uuid.UUID { return e.id }

// UID es el FIREBASE_UID del calendario.
func (e *EventoDeSemana) UID() string { return e.uid }

// Secuencia es el número de orden por usuario, sin huecos (I9).
func (e *EventoDeSemana) Secuencia() int { return e.secuencia }

// Tipo es el tipo de evento.
func (e *EventoDeSemana) Tipo() TipoEvento { return e.tipo }

// Resultado es aplicado, rechazado o sin_cambio.
func (e *EventoDeSemana) Resultado() Resultado { return e.resultado }

// CodigoRechazo es el código de error si fue rechazado.
func (e *EventoDeSemana) CodigoRechazo() string { return e.codigoRechazo }

// SemanaID es la semana afectada.
func (e *EventoDeSemana) SemanaID() *uuid.UUID { return e.semanaID }

// SemanaBaseID es lo que el cliente creía vigente.
func (e *EventoDeSemana) SemanaBaseID() *uuid.UUID { return e.semanaBaseID }

// InicioAntes es el inicio de la semana afectada antes del evento.
func (e *EventoDeSemana) InicioAntes() *time.Time { return copyTimePtr(e.inicioAntes) }

// InicioDespues es el inicio de la semana afectada después del evento.
func (e *EventoDeSemana) InicioDespues() *time.Time { return copyTimePtr(e.inicioDespues) }

// FinAntes es el fin de la semana afectada antes del evento.
func (e *EventoDeSemana) FinAntes() *time.Time { return copyTimePtr(e.finAntes) }

// FinDespues es el fin de la semana afectada después del evento.
func (e *EventoDeSemana) FinDespues() *time.Time { return copyTimePtr(e.finDespues) }

// VecinaID es la semana anterior cuyo fin se movió.
func (e *EventoDeSemana) VecinaID() *uuid.UUID { return e.vecinaID }

// VecinaFinAntes es el fin de la vecina antes del evento.
func (e *EventoDeSemana) VecinaFinAntes() *time.Time { return copyTimePtr(e.vecinaFinAntes) }

// VecinaFinDespues es el fin de la vecina después del evento.
func (e *EventoDeSemana) VecinaFinDespues() *time.Time { return copyTimePtr(e.vecinaFinDespues) }

// VersionAntes es la versión del calendario antes del evento.
func (e *EventoDeSemana) VersionAntes() int { return e.versionAntes }

// VersionDespues es la versión del calendario después del evento.
func (e *EventoDeSemana) VersionDespues() int { return e.versionDespues }

// ActorUID es el uid del actor, "sistema" o "desconocido".
func (e *EventoDeSemana) ActorUID() string { return e.actorUID }

// ActorRol es el rol del actor, si se conoce.
func (e *EventoDeSemana) ActorRol() string { return e.actorRol }

// Canal es la vía por la que llegó.
func (e *EventoDeSemana) Canal() Canal { return e.canal }

// DispositivoID identifica el aparato, si se conoce.
func (e *EventoDeSemana) DispositivoID() string { return e.dispositivoID }

// AppVersion es la versión de la app (X-App-Version), si se conoce.
func (e *EventoDeSemana) AppVersion() string { return e.appVersion }

// CapturadoEnCliente es el reloj del cliente al tocar.
func (e *EventoDeSemana) CapturadoEnCliente() *time.Time { return copyTimePtr(e.capturadoEnCliente) }

// EnviadoEnCliente es el reloj del cliente al enviar.
func (e *EventoDeSemana) EnviadoEnCliente() *time.Time { return copyTimePtr(e.enviadoEnCliente) }

// RecibidoEn es el reloj del servidor.
func (e *EventoDeSemana) RecibidoEn() time.Time { return e.recibidoEn }

// Confirmado dice si el cobrador aceptó el aviso, si aplica.
func (e *EventoDeSemana) Confirmado() *bool { return e.confirmado }

// Motivo es el texto libre del actor.
func (e *EventoDeSemana) Motivo() string { return e.motivo }

// Huella es el SHA-256 del cuerpo normalizado (idempotencia, I12).
func (e *EventoDeSemana) Huella() string { return e.huella }

// Datos es el JSON con el estado y la regla aplicada.
func (e *EventoDeSemana) Datos() string { return e.datos }

// CreatedAt es el instante de inserción.
func (e *EventoDeSemana) CreatedAt() time.Time { return e.createdAt }

// HuellaDe calcula la huella SHA-256 (64 hex) de las partes, unidas con "|".
func HuellaDe(partes ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(partes, "|")))
	return hex.EncodeToString(sum[:])
}

// namespaceMigracion es el espacio de nombres fijo de los UUIDv5 de migración.
var namespaceMigracion = uuid.MustParse("6f1d5a52-3c4e-5b6a-9d1e-5e0a3b8f7c21")

// EventoIDMigracion es el ID determinista (UUIDv5) del evento de migración de
// un usuario con un valor dado: correr la migración dos veces produce el mismo
// ID y por tanto no duplica nada (§8 fase 1).
func EventoIDMigracion(uid string, valor time.Time) uuid.UUID {
	return uuid.NewSHA1(namespaceMigracion, []byte(uid+"|"+valor.UTC().Format(time.RFC3339Nano)))
}

// namespaceExterno es el espacio de nombres fijo de los UUIDv5 de las
// escrituras externas incorporadas por el vigilante.
var namespaceExterno = uuid.MustParse("0b7c9d3e-8a41-5f27-b6c4-2d9e1a7f4c58")

// EventoIDExterno es el ID determinista (UUIDv5) del evento que incorpora una
// escritura externa: uid + valor + update_time del documento en Firestore. El
// oyente en vivo y el barrido ven la misma escritura con los mismos tres
// datos, así que calculan el mismo ID y no crean dos eventos (I12).
func EventoIDExterno(uid string, valor, escritoEn time.Time) uuid.UUID {
	return uuid.NewSHA1(namespaceExterno, []byte(uid+"|"+valor.UTC().Format(time.RFC3339Nano)+"|"+escritoEn.UTC().Format(time.RFC3339Nano)))
}
