package domain

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// BusquedaMaxRunes caps the bandeja search text. A folio, a name or a piece of
// an article description fits well below it.
const BusquedaMaxRunes = 60

// Sentinels of the bandeja search.
var (
	// ErrBusquedaMuyLarga is returned when q exceeds BusquedaMaxRunes.
	ErrBusquedaMuyLarga = apperror.NewValidation(
		"warranty_search_too_long",
		"la búsqueda no puede exceder 60 caracteres",
	)
	// ErrBusquedaInvalida is returned when q carries control characters.
	ErrBusquedaInvalida = apperror.NewValidation(
		"warranty_search_invalid",
		"la búsqueda tiene caracteres no válidos",
	)
)

// NormalizarBusqueda trims q and puts it in NFC, the form the searched columns
// are stored in. An empty result means "no search". It fails on control
// characters and on more than BusquedaMaxRunes characters.
func NormalizarBusqueda(q string) (string, error) {
	q = normalizarNFC(strings.TrimSpace(q))
	if utf8.RuneCountInString(q) > BusquedaMaxRunes {
		return "", ErrBusquedaMuyLarga
	}
	if strings.IndexFunc(q, unicode.IsControl) >= 0 {
		return "", ErrBusquedaInvalida
	}
	return q, nil
}
