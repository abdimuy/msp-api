// Package semanasfirestore es el adaptador de SOLO LECTURA de la colección
// `users` de Firestore para el historial de semanas (fase 1).
//
// Lee FECHA_CARGA_INICIAL y el update_time de cada documento, y escucha
// cambios en vivo. No escribe, no actualiza y no borra nada en Firestore: el
// vigilante nunca revierte ni restaura (P9 = C, P12 = A). La prueba
// arquitectura_test.go falla si aparece cualquier llamada de escritura del
// SDK en este paquete.
//
// La colección la escriben tres clientes (escritorio, app Android y personas
// en la consola de Firebase), así que toda lectura es defensiva: un campo
// ausente, null o de otro tipo nunca es un error; se traduce a "sin fecha" o a
// "ilegible" y el resto de los usuarios sigue.
//
//nolint:misspell // vocabulario en español por convención del proyecto.
package semanasfirestore
