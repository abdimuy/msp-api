//nolint:misspell // Spanish vocabulary by project convention.

// Package failedintents resume una visita rechazada para la bandeja de
// intentos fallidos (spec visitas §4.3-2, H10): cliente, venta, tipo y fecha.
// Nunca la nota: puede traer datos personales y no ayuda a corregir.
package failedintents

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"mime/multipart"
	"strconv"
	"strings"

	"github.com/abdimuy/msp-api/internal/platform/failedintent"
)

// ResumenExtractor implementa failedintent.ResumenExtractor para /v2/visitas.
//
// El cero valor sirve.
type ResumenExtractor struct{}

// NewResumenExtractor construye el extractor. No tiene estado.
func NewResumenExtractor() *ResumenExtractor { return &ResumenExtractor{} }

var _ failedintent.ResumenExtractor = (*ResumenExtractor)(nil)

// cuerpoVisita es la proyección MÍNIMA del cuerpo de POST /v2/visitas. No es
// el DTO de visitashttp a propósito: el extractor debe seguir leyendo cuerpos
// capturados hace semanas. La nota no se declara: lo que no se lee no se
// puede filtrar.
type cuerpoVisita struct {
	ClienteID      int    `json:"cliente_id"`
	Cobrador       string `json:"cobrador"`
	TipoVisita     string `json:"tipo_visita"`
	ImpteDoctoCCID *int   `json:"impte_docto_cc_id"`
	Fecha          string `json:"fecha"`
}

// maxDatosBytes acota cuánto se lee del campo datos de un multipart.
const maxDatosBytes = 64 * 1024

// Extraer implementa failedintent.ResumenExtractor.
//
// La captura real le pasa partes ya aisladas (failedintent.ResumenDePartes);
// el envoltorio multipart se acepta también por si alguien lo llama con el
// cuerpo crudo. Es puro y total: ante cualquier cosa rara —JSON malformado,
// truncado por el tope de la bandeja, vacío, multipart sin boundary— nil.
func (ResumenExtractor) Extraer(_ string, body []byte, contentType string) *failedintent.Resumen {
	raw := body
	if mt, params, err := mime.ParseMediaType(contentType); err == nil && strings.HasPrefix(mt, "multipart/") {
		raw = datosDeMultipart(body, params["boundary"])
	}
	if len(raw) == 0 {
		return nil
	}
	var c cuerpoVisita
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil
	}
	r := &failedintent.Resumen{Titulo: unir(" · ", c.TipoVisita, c.Cobrador)}
	venta := ""
	if c.ImpteDoctoCCID != nil && *c.ImpteDoctoCCID > 0 {
		venta = "venta " + strconv.Itoa(*c.ImpteDoctoCCID)
	}
	r.Referencia = unir(" · ", venta, c.Fecha)
	if c.ClienteID > 0 {
		id := c.ClienteID
		r.ClienteID = &id
	}
	if r.Vacio() && r.ClienteID == nil {
		return nil
	}
	return r
}

// datosDeMultipart devuelve el valor del campo `datos`, acotado a
// maxDatosBytes, o nil si el envoltorio no se puede recorrer hasta él.
func datosDeMultipart(body []byte, boundary string) []byte {
	if boundary == "" || len(body) == 0 {
		return nil
	}
	mr := multipart.NewReader(bytes.NewReader(body), boundary)
	for {
		p, err := mr.NextPart()
		if err != nil {
			return nil
		}
		if p.FormName() != "datos" {
			continue
		}
		datos, err := io.ReadAll(io.LimitReader(p, maxDatosBytes))
		if err != nil {
			// Un campo cortado a medias no es un documento: mejor nada que
			// un resumen de un JSON incompleto.
			return nil
		}
		return datos
	}
}

func unir(sep string, partes ...string) string {
	out := make([]string, 0, len(partes))
	for _, p := range partes {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return strings.Join(out, sep)
}
