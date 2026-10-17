//nolint:misspell // Spanish vocabulary by project convention.

package failedintents_test

import (
	"bytes"
	"mime/multipart"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/platform/failedintent"
	"github.com/abdimuy/msp-api/internal/visitas/infra/failedintents"
)

const notaPrivada = "dato personal que NO debe salir"

const cuerpoCompleto = `{"id":"8f1c2b8e-1d3a-4e4b-9c55-0a1b2c3d4e5f","cliente_id":4521,"cobrador":"Rosa Méndez",` +
	`"tipo_visita":"No se encontraba","impte_docto_cc_id":13914738,"fecha":"2026-10-16T17:30:00Z",` +
	`"nota":"` + notaPrivada + `"}`

func TestResumenVisita_JSON(t *testing.T) {
	t.Parallel()
	r := failedintents.NewResumenExtractor().Extraer("/v2/visitas", []byte(cuerpoCompleto), "application/json")
	require.NotNil(t, r)
	assert.Equal(t, "No se encontraba · Rosa Méndez", r.Titulo)
	assert.Equal(t, "venta 13914738 · 2026-10-16T17:30:00Z", r.Referencia)
	require.NotNil(t, r.ClienteID)
	assert.Equal(t, 4521, *r.ClienteID)
	assert.Nil(t, r.Monto, "una visita no mueve dinero")
	assert.Empty(t, r.Modulo, "el módulo lo estampa el registro, no el extractor")
	assert.NotContains(t, r.Titulo+r.Referencia, "dato personal", "nunca la nota completa (spec §4.3-2)")
}

func TestResumenVisita_Multipart(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	require.NoError(t, mw.WriteField("datos",
		`{"cliente_id":77,"cobrador":"Juan Pérez","tipo_visita":"Pidió que regrese otro día","fecha":"2026-10-16T10:00:00Z"}`))
	require.NoError(t, mw.Close())
	r := failedintents.NewResumenExtractor().Extraer("/v2/visitas", buf.Bytes(), mw.FormDataContentType())
	require.NotNil(t, r)
	assert.Equal(t, "Pidió que regrese otro día · Juan Pérez", r.Titulo)
	assert.Equal(t, "2026-10-16T10:00:00Z", r.Referencia, "sin venta, la referencia es solo la fecha")
}

// La captura real no le pasa el envoltorio multipart al extractor: le pasa
// cada parte de CAMPO ya aislada (failedintent.ResumenDePartes), con el
// Content-Type de la parte. La parte `datos` debe dar el resumen y las
// compañeras posicionales (id_0, descripcion_0) no deben inventar nada.
func TestResumenVisita_PartesAisladasComoLasPasaLaCaptura(t *testing.T) {
	t.Parallel()
	partes := []failedintent.BlobPart{
		{Index: 0, Name: "datos", Kind: failedintent.BlobPartKindField, ContentType: "application/octet-stream", Value: []byte(cuerpoCompleto)},
		{Index: 1, Name: "imagen", Kind: failedintent.BlobPartKindFile, ContentType: "image/jpeg"},
		{Index: 2, Name: "id_0", Kind: failedintent.BlobPartKindField, ContentType: "application/octet-stream", Value: []byte("1b9d6bcd-bbfd-4b2d-9b5d-ab8dfbbd4bed")},
		{Index: 3, Name: "descripcion_0", Kind: failedintent.BlobPartKindField, ContentType: "application/octet-stream", Value: []byte("fachada")},
	}
	r := failedintent.ResumenDePartes(failedintents.NewResumenExtractor(), "/v2/visitas", partes)
	require.NotNil(t, r)
	assert.Equal(t, "No se encontraba · Rosa Méndez", r.Titulo)

	ex := failedintents.NewResumenExtractor()
	assert.Nil(t, ex.Extraer("/v2/visitas", partes[2].Value, partes[2].ContentType))
	assert.Nil(t, ex.Extraer("/v2/visitas", partes[3].Value, partes[3].ContentType))
}

func TestResumenVisita_CuerpoIrreconocibleDaNil(t *testing.T) {
	t.Parallel()
	ex := failedintents.NewResumenExtractor()
	assert.Nil(t, ex.Extraer("/v2/visitas", []byte("no es json"), "application/json"))
	assert.Nil(t, ex.Extraer("/v2/visitas", []byte(`{}`), "application/json"))
	assert.Nil(t, ex.Extraer("/v2/visitas", []byte(`[1,2]`), "application/json"))
	assert.Nil(t, ex.Extraer("/v2/visitas", []byte(`{"nota":"`+notaPrivada+`"}`), "application/json"),
		"un cuerpo con sólo la nota no tiene nada que mostrar")
	assert.Nil(t, ex.Extraer("/v2/visitas", nil, "multipart/form-data; boundary=x"))
	assert.Nil(t, ex.Extraer("/v2/visitas", nil, ""))
	assert.Nil(t, ex.Extraer("/v2/visitas", []byte("--x\r\nbasura"), "multipart/form-data; boundary=x"))
	assert.Nil(t, ex.Extraer("/v2/visitas", []byte(cuerpoCompleto), "multipart/form-data"),
		"multipart sin boundary no se adivina")
}

// Ceros y negativos son el campo ausente, no un id.
func TestResumenVisita_IDsNoPositivosNoSonAncla(t *testing.T) {
	t.Parallel()
	r := failedintents.NewResumenExtractor().Extraer("/v2/visitas",
		[]byte(`{"cliente_id":-3,"impte_docto_cc_id":0,"tipo_visita":"No se encontraba","fecha":"2026-10-16T10:00:00Z"}`), "")
	require.NotNil(t, r)
	assert.Nil(t, r.ClienteID)
	assert.Equal(t, "2026-10-16T10:00:00Z", r.Referencia)
}

// La bandeja guarda los cuerpos JSON truncados a BodyCapBytes (256 KiB por
// defecto, failedintent.go: readCappedBody). Un cuerpo cortado no es JSON
// válido y debe degradar a nil, no a un resumen a medias ni a un pánico.
func TestResumenVisita_CuerpoTruncadoA256KiBDaNil(t *testing.T) {
	t.Parallel()
	const tope = 256 * 1024
	largo := `{"cliente_id":4521,"cobrador":"Rosa Méndez","tipo_visita":"No se encontraba","nota":"` +
		strings.Repeat("x", tope) + `"}`
	truncado := []byte(largo)[:tope]
	ex := failedintents.NewResumenExtractor()
	assert.Nil(t, ex.Extraer("/v2/visitas", truncado, "application/json"))

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	require.NoError(t, mw.WriteField("datos", largo))
	require.NoError(t, mw.Close())
	cortado := buf.Bytes()[:tope]
	assert.Nil(t, ex.Extraer("/v2/visitas", cortado, mw.FormDataContentType()))
}

// Total: ningún cuerpo, Content-Type ni corte lo hace entrar en pánico, y
// lo que devuelve nunca trae la nota.
func TestResumenVisita_PropiedadTotalYSinNota(t *testing.T) {
	t.Parallel()
	ex := failedintents.NewResumenExtractor()
	rapid.Check(t, func(rt *rapid.T) {
		var body []byte
		forma := rapid.IntRange(0, 2).Draw(rt, "forma")
		campo := "datos"
		switch forma {
		case 0:
			body = rapid.SliceOf(rapid.Byte()).Draw(rt, "bytes")
		case 1:
			body = []byte(cuerpoCompleto)
		default:
			var buf bytes.Buffer
			mw := multipart.NewWriter(&buf)
			_ = mw.SetBoundary("frontera")
			campo = rapid.SampledFrom([]string{"datos", "otro"}).Draw(rt, "campo")
			_ = mw.WriteField(campo, cuerpoCompleto)
			_ = mw.Close()
			body = buf.Bytes()
		}
		completo := rapid.Bool().Draw(rt, "completo")
		if !completo {
			body = body[:rapid.IntRange(0, len(body)).Draw(rt, "corte")]
		}
		ct := rapid.SampledFrom([]string{
			"", "application/json", "text/plain", "multipart/form-data",
			"multipart/form-data; boundary=frontera", "multipart/form-data; boundary=",
			"multipart/form-data; boundary=\"", ";;;", "multipart/mixed; boundary=frontera",
		}).Draw(rt, "ct")

		r := ex.Extraer("/v2/visitas", body, ct)
		if r == nil {
			// Control positivo dentro de la propiedad: el cuerpo completo con
			// el Content-Type que le corresponde SIEMPRE da resumen; si no, la
			// propiedad estaría pasando por no extraer nada.
			esJSON := forma == 1 && (ct == "" || ct == "application/json" || ct == "text/plain" || ct == ";;;")
			esMultipart := forma == 2 && campo == "datos" &&
				(ct == "multipart/form-data; boundary=frontera" || ct == "multipart/mixed; boundary=frontera")
			if completo && (esJSON || esMultipart) {
				rt.Fatalf("cuerpo completo sin resumen: ct=%q", ct)
			}
			return
		}
		if strings.Contains(r.Titulo+r.Referencia, notaPrivada) {
			rt.Fatalf("la nota salió en el resumen: %+v", r)
		}
		if r.Monto != nil {
			rt.Fatalf("una visita no tiene monto: %+v", r)
		}
	})
}

// multipartCon arma un envoltorio con un solo campo y frontera fija.
func multipartCon(t *testing.T, campo, valor string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	require.NoError(t, mw.SetBoundary("frontera"))
	require.NoError(t, mw.WriteField(campo, valor))
	require.NoError(t, mw.Close())
	return buf.Bytes(), mw.FormDataContentType()
}

// Sólo el campo `datos` es la visita: un JSON válido en otro campo no se lee.
func TestResumenVisita_MultipartSinCampoDatosDaNil(t *testing.T) {
	t.Parallel()
	body, ct := multipartCon(t, "otro", cuerpoCompleto)
	assert.Nil(t, failedintents.NewResumenExtractor().Extraer("/v2/visitas", body, ct))
}

// El campo `datos` se lee hasta 64 KiB: uno más grande queda cortado, deja de
// ser JSON y degrada a nil en vez de leerse entero.
func TestResumenVisita_DatosMayorA64KiBDaNil(t *testing.T) {
	t.Parallel()
	grande := `{"cliente_id":4521,"cobrador":"Rosa Méndez","tipo_visita":"No se encontraba","nota":"` +
		strings.Repeat("x", 64*1024) + `"}`
	body, ct := multipartCon(t, "datos", grande)
	assert.Nil(t, failedintents.NewResumenExtractor().Extraer("/v2/visitas", body, ct))
}

// Un envoltorio cortado justo después del JSON de `datos` (sin la frontera
// que cierra la parte) no prueba que el campo terminara ahí: nil.
func TestResumenVisita_EnvoltorioCortadoTrasDatosDaNil(t *testing.T) {
	t.Parallel()
	body, ct := multipartCon(t, "datos", cuerpoCompleto)
	fin := bytes.Index(body, []byte(cuerpoCompleto)) + len(cuerpoCompleto)
	require.Greater(t, fin, len(cuerpoCompleto))
	assert.Nil(t, failedintents.NewResumenExtractor().Extraer("/v2/visitas", body[:fin], ct))
}
