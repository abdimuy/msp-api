package domain

import "slices"

// TipoImagen says what an image proves. Evidence is any photo of the item
// (spec §3.4); a signature is the client's conformity at delivery (spec §4.1)
// and only Entregar creates one. The value is stored in MSP_GA_IMAGEN.TIPO,
// written by Go on every insert; rows written before the column existed read
// back as evidencia (migración 000071).
type TipoImagen string

// The two image types.
const (
	TipoImagenEvidencia TipoImagen = "evidencia"
	TipoImagenFirma     TipoImagen = "firma"
)

// tiposImagenOrdenados lists both image types once. It is the single source of
// truth: IsValid accepts exactly these values and the catalog endpoint hands
// out exactly these, with their labels (R11).
var tiposImagenOrdenados = []TipoImagen{
	TipoImagenEvidencia, TipoImagenFirma,
}

// TiposImagen returns both image types in a stable order, as a fresh slice the
// caller may keep or reorder.
func TiposImagen() []TipoImagen { return slices.Clone(tiposImagenOrdenados) }

// ParseTipoImagen validates and returns a TipoImagen.
// Returns ErrTipoImagenInvalido if s is not "evidencia" or "firma".
func ParseTipoImagen(s string) (TipoImagen, error) {
	t := TipoImagen(s)
	if !t.IsValid() {
		return "", ErrTipoImagenInvalido
	}
	return t, nil
}

// IsValid reports whether t is a known TipoImagen value: exactly the values of
// tiposImagenOrdenados, so the catalog and the validation cannot drift apart.
func (t TipoImagen) IsValid() bool {
	return slices.Contains(tiposImagenOrdenados, t)
}

// Etiqueta returns the Spanish label the screens show for t. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (t TipoImagen) Etiqueta() string {
	switch t {
	case TipoImagenEvidencia:
		return "Evidencia"
	case TipoImagenFirma:
		return "Firma"
	}
	return string(t)
}

// String returns the string representation of t.
func (t TipoImagen) String() string { return string(t) }
