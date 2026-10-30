//nolint:misspell // vocabulario en español por convención del proyecto.
package outbound

import (
	"context"
	"time"
)

// UsuarioFirestore es la foto de un documento de la colección `users` de
// Firestore, reducida a lo que el historial de semanas necesita.
//
// Este puerto es SOLO LECTURA a propósito: el vigilante del espejo observa y
// copia, nunca revierte ni restaura Firestore (P9 = C, P12 = A). No existe,
// ni debe existir aquí, ningún método que escriba.
type UsuarioFirestore struct {
	// UID es el id del documento (el FIREBASE_UID).
	UID string
	// Fecha es FECHA_CARGA_INICIAL en UTC. nil cuando el campo no existe o es
	// null (usuario sin fecha).
	Fecha *time.Time
	// Ilegible indica que el campo existe pero no es una fecha (un texto, un
	// número...): basura que alguien escribió a mano. Fecha es nil.
	Ilegible bool
	// ActualizadoEn es el update_time del documento. Cambia con CUALQUIER
	// edición del documento, no sólo con la de FECHA_CARGA_INICIAL.
	ActualizadoEn time.Time
}

// CambioUsuario es un evento del oyente en vivo.
type CambioUsuario struct {
	Usuario UsuarioFirestore
	// Eliminado indica que el documento se borró.
	Eliminado bool
	// Inicial es true en los documentos de la primera entrega del flujo (la
	// foto completa de la colección) y false en los cambios posteriores.
	Inicial bool
}

// UsuariosFirestore lee la colección `users`. Sólo lectura.
type UsuariosFirestore interface {
	// Listar devuelve todos los usuarios (una lectura completa).
	Listar(ctx context.Context) ([]UsuarioFirestore, error)
	// Escuchar entrega en vivo cada cambio a alCambiar, en orden y de forma
	// síncrona (no llama otra vez hasta que la anterior vuelve). Bloquea hasta
	// que ctx se cancela (devuelve ctx.Err()) o el flujo se cae (devuelve el
	// error). La primera entrega trae todos los documentos actuales.
	Escuchar(ctx context.Context, alCambiar func(CambioUsuario)) error
}
