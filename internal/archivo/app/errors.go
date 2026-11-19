package app

import "github.com/abdimuy/msp-api/internal/platform/apperror"

var (
	// ErrVentaArchivoNoEncontrada is returned when the archived sale does not exist.
	ErrVentaArchivoNoEncontrada = apperror.NewNotFound("venta_archivo_no_encontrada", "la venta de archivo no existe")
	// ErrArchivoImagenNoEncontrada is returned when the photo is unavailable.
	ErrArchivoImagenNoEncontrada = apperror.NewNotFound("archivo_imagen_no_encontrada", "la foto no está disponible")
)
