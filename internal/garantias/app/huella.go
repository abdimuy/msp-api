package app

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"reflect"
	"time"
)

// huellaDe returns the fingerprint of a command: the SHA-256, in lowercase
// hex, of the command's type name, a NUL separator and the JSON of the command
// with ClaveIdempotencia blanked. Every other field counts, including the ids
// that come from the route, the device timestamp and the GPS, so a key reused
// with different content is a mismatch instead of a silent "already done".
//
// Every time.Time and *time.Time field is hashed as an instant in UTC: two
// phones, or one phone in two timezones, writing the same instant with another
// offset send the same request, not different content. Without it the same
// retry answered 409 on every command but entregar.
//
// The key is blanked and the times normalized on a copy: the caller's command
// is never mutated (a *time.Time is replaced by a new pointer, never written
// through). A non-struct value, a nil pointer or a marshal failure yields the
// empty string, which never matches a stored fingerprint, so the check fails
// closed.
func huellaDe(cmd any) string {
	v := reflect.ValueOf(cmd)
	for v.Kind() == reflect.Pointer {
		if v.IsNil() {
			return ""
		}
		v = v.Elem()
	}
	if v.Kind() != reflect.Struct {
		return ""
	}
	copia := reflect.New(v.Type()).Elem()
	copia.Set(v)
	if campo := copia.FieldByName("ClaveIdempotencia"); campo.IsValid() &&
		campo.Kind() == reflect.String && campo.CanSet() {
		campo.SetString("")
	}
	normalizarTiemposAUTC(copia)
	contenido, err := json.Marshal(copia.Interface())
	if err != nil {
		return ""
	}
	h := sha256.New()
	// hash.Hash never returns an error from Write; it is here to keep the
	// hash explicit instead of concatenating a string.
	contenido = sinVentaFolioVacio(contenido)
	_, _ = h.Write([]byte(v.Type().Name()))
	_, _ = h.Write([]byte{0})
	_, _ = h.Write(contenido)
	return hex.EncodeToString(h.Sum(nil))
}

var (
	tipoTime        = reflect.TypeFor[time.Time]()
	tipoPunteroTime = reflect.TypeFor[*time.Time]()
)

// normalizarTiemposAUTC rewrites, in place on v (an addressable struct copy),
// every top-level time.Time field to its UTC form and every non-nil *time.Time
// field to a new pointer holding the UTC form. Commands are flat structs, so
// the top level is the whole command; a nested struct would need its own case.
func normalizarTiemposAUTC(v reflect.Value) {
	for i := range v.NumField() {
		campo := v.Field(i)
		if !campo.CanSet() {
			continue
		}
		switch campo.Type() {
		case tipoTime:
			t, _ := campo.Interface().(time.Time)
			campo.Set(reflect.ValueOf(t.UTC()))
		case tipoPunteroTime:
			if campo.IsNil() {
				continue
			}
			t, _ := campo.Interface().(*time.Time)
			utc := t.UTC()
			campo.Set(reflect.ValueOf(&utc))
		}
	}
}

// huellaDeEntregar is the fingerprint of a delivery retry, normalized so the
// same delivery from another client cannot look like different content.
//
// FirmaContentType is whatever the transport declared for the file part; the
// bytes are the signature. Retries from a client that labels the same file
// differently must still replay, so the declared type is replaced by the one
// the bytes actually carry (the same DetectContentType guardarBlob already
// applies). DeviceCreatedAt needs nothing here: huellaDe already hashes every
// time as an instant in UTC. The type lives on a copy: the caller's command is
// never mutated.
func huellaDeEntregar(cmd EntregarCmd) string {
	copia := cmd
	if len(copia.Firma) > 0 {
		copia.FirmaContentType = http.DetectContentType(copia.Firma)
	}
	return huellaDe(copia)
}

// sinVentaFolioVacio drops an empty VentaFolio from the JSON of the command.
// The field was added after commands were already stored with a fingerprint
// that did not have it: an opening sent by an older client and retried after
// the deploy must still match. A raw `"VentaFolio":""` cannot appear inside a
// string value (its quotes would be escaped), so the replacement only touches
// the field itself.
func sinVentaFolioVacio(contenido []byte) []byte {
	contenido = bytes.Replace(contenido, []byte(`"VentaFolio":"",`), nil, 1)
	return bytes.Replace(contenido, []byte(`,"VentaFolio":""`), nil, 1)
}
