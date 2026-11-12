//nolint:misspell // Spanish vocabulary (acentos, nombre) per project convention.
package domain

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// combiningTilde is the combining mark that NFD splits the letter N/n into
// when it is a Ñ/ñ. It is the only mark preserved: Ñ is its own letter in
// Spanish, not an accented N.
const combiningTilde = '̃'

// stripAccents removes diacritic marks (á é í ó ú à ü ...) from s while
// keeping Ñ/ñ intact. NFD turns "Ñ" into "N" + U+0303, so the tilde is kept
// only when it follows an N/n; every other combining mark is dropped. The
// result is recomposed to NFC.
func stripAccents(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	var prev rune
	for _, r := range norm.NFD.String(s) {
		isEnyeTilde := r == combiningTilde && (prev == 'N' || prev == 'n')
		if unicode.Is(unicode.Mn, r) && !isEnyeTilde {
			continue // dropped marks do not update prev
		}
		_, _ = b.WriteRune(r) // strings.Builder never returns an error
		prev = r
	}
	return norm.NFC.String(b.String())
}

// NewNombreClienteSinAcentos is NewNombreCliente plus accent removal
// (Ñ preserved): "José Pérez Muñoz" becomes "JOSE PEREZ MUÑOZ". It is used
// for the cliente's own name; the aval keeps NewNombreCliente and its accents.
// Length is measured after normalization.
func NewNombreClienteSinAcentos(s string) (NombreCliente, error) {
	return NewNombreCliente(stripAccents(s))
}
