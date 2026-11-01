// Package semanasfb implementa los puertos de persistencia del módulo semanas
// contra Firebird: MSP_SEMANAS_CALENDARIO, MSP_SEMANAS_COBRO y
// MSP_SEMANAS_BITACORA (migración 000072).
//
// Son tablas nuestras: todo valor sale de Go (CLAUDE.md §1), las fechas se
// escriben con firebird.ToWallClock y se leen con firebird.ScanUTCTime
// (DATETIME_HANDLING.md) y el texto va como string UTF-8 sin conversión
// (ENCODING_HANDLING.md).
//
// MSP_SEMANAS_BITACORA es solo-agregar (I9): este paquete únicamente ejecuta
// INSERT y SELECT sobre ella. Una prueba de arquitectura
// (arquitectura_bitacora_test.go) falla si alguna sentencia UPDATE o DELETE de
// esa tabla aparece en cualquier archivo .go del repositorio.
package semanasfb
