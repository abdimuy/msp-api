// Package archivofb reads the legacy Node-era MSP_LOCAL_SALE* tables (read-only).
package archivofb

import (
	"unicode/utf8"

	"golang.org/x/text/encoding/charmap"
	"golang.org/x/text/unicode/norm"
)

// decodeLegacyText decodes a text column of the legacy MSP_LOCAL_SALE* tables,
// which are CHARACTER SET NONE (raw bytes, no server-side transcoding).
//
// Heuristic: valid UTF-8 is respected; otherwise the bytes are Windows-1252.
// Accented Win1252 text is almost never valid UTF-8 by accident, so the two
// cases are distinguishable in practice. The result is NFC-normalized.
func decodeLegacyText(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	if utf8.Valid(raw) {
		return norm.NFC.String(string(raw))
	}
	// charmap.Windows1252 maps every byte, so decoding cannot fail.
	decoded, err := charmap.Windows1252.NewDecoder().Bytes(raw)
	if err != nil {
		return norm.NFC.String(string(raw))
	}
	return norm.NFC.String(string(decoded))
}
