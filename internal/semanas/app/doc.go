// Package app tiene los servicios del historial de semanas de la fase 1:
// "Migrar" (carga única e idempotente desde Firestore) y el "Vigilante"
// (observador permanente del espejo). Ninguno escribe en Firestore: el puerto
// outbound.UsuariosFirestore ni siquiera tiene un método de escritura.
//
//nolint:misspell // vocabulario en español por convención del proyecto.
package app
