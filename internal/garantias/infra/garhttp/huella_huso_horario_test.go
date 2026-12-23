//nolint:misspell // vocabulario español (comando, Comandos) por convención del proyecto.
package garhttp_test

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// Tres maneras de escribir device_created_at. Las dos primeras son el mismo
// instante (15:00 UTC) con otro offset; la tercera es un segundo después,
// escrita con el mismo offset que la segunda, para que lo único distinto sea el
// instante.
const (
	instanteUTC           = deviceCreatedAtEjemplo // 2026-10-13T15:00:00Z
	mismoInstanteOtroHuso = "2026-10-13T09:00:00-06:00"
	otroInstanteOtroHuso  = "2026-10-13T09:00:01-06:00"
)

// ejemploConInstante returns the example of op with device_created_at written
// as instante. The JSON routes carry it in the body; entregar carries it as a
// form field.
func ejemploConInstante(t *testing.T, op, instante string) ejemploOperacion {
	t.Helper()

	if op == "entregar-garantia" {
		return ejemploEntregaCon(t, entregaMultipart{campos: []campoFormulario{
			{nombre: "device_created_at", valor: instante},
		}})
	}

	ejemplo := ejemploDe(op)
	original := []byte(`"device_created_at": "` + deviceCreatedAtEjemplo + `"`)
	require.Equal(t, 1, bytes.Count(ejemplo.Body, original), "%s: el ejemplo debe llevar un device_created_at", op)
	ejemplo.Body = bytes.Replace(ejemplo.Body, original,
		[]byte(`"device_created_at": "`+instante+`"`), 1)

	return ejemplo
}

func exitoso(code int) bool { return code >= 200 && code < 300 }

// TestComandos_ReintentoMismoInstanteOtroHuso_NoEs409 es el guardián de la
// huella en UTC para los catorce comandos: el reintento de la misma operación,
// con el mismo instante escrito con otro offset (otro teléfono, otro huso), es
// una repetición, no un conflicto. Antes del arreglo sólo entregar normalizaba;
// revertir la normalización de huellaDe deja en 409 los otros trece.
func TestComandos_ReintentoMismoInstanteOtroHuso_NoEs409(t *testing.T) {
	t.Parallel()

	ejemplos := ejemplosComandos()
	require.Len(t, ejemplos, 16, "los dieciséis comandos con device_created_at")

	for _, ejemplo := range ejemplos {
		op := ejemplo.OperationID
		t.Run(op, func(t *testing.T) {
			t.Parallel()

			fakes := nuevoRouterCompleto(op)

			primera := enviarEjemplo(fakes.router, ejemploConInstante(t, op, instanteUTC), claveEjemplo)
			require.True(t, exitoso(primera.Code), "primera: %d %s", primera.Code, primera.Body.String())

			segunda := enviarEjemplo(fakes.router, ejemploConInstante(t, op, mismoInstanteOtroHuso), claveEjemplo)
			require.True(t, exitoso(segunda.Code), "mismo instante en otro huso: %d %s",
				segunda.Code, segunda.Body.String())

			require.Len(t, fakes.eventos.eventosConClave(claveEjemplo), 1,
				"la repetición no escribe otro evento")
		})
	}
}

// TestComandos_ReintentoOtroInstante_409 fija la otra mitad: normalizar el huso
// no puede tragarse un instante distinto. El mismo id con un instante real
// distinto (un segundo después) es otro contenido y responde 409.
//
// Antes del conflicto corre el control positivo: con el mismo id, el mismo
// instante en otro huso sí se repite. Sin ese paso, un 409 no probaría que la
// diferencia de instante es lo que lo causa (el huso solo ya bastaba antes del
// arreglo), y la prueba seguiría verde con la normalización revertida.
func TestComandos_ReintentoOtroInstante_409(t *testing.T) {
	t.Parallel()

	ejemplos := ejemplosComandos()
	require.Len(t, ejemplos, 16, "los dieciséis comandos con device_created_at")

	for _, ejemplo := range ejemplos {
		op := ejemplo.OperationID
		t.Run(op, func(t *testing.T) {
			t.Parallel()

			fakes := nuevoRouterCompleto(op)

			primera := enviarEjemplo(fakes.router, ejemploConInstante(t, op, instanteUTC), claveEjemplo)
			require.True(t, exitoso(primera.Code), "primera: %d %s", primera.Code, primera.Body.String())

			control := enviarEjemplo(fakes.router, ejemploConInstante(t, op, mismoInstanteOtroHuso), claveEjemplo)
			require.True(t, exitoso(control.Code), "control positivo, mismo instante: %d %s",
				control.Code, control.Body.String())

			conflicto := enviarEjemplo(fakes.router, ejemploConInstante(t, op, otroInstanteOtroHuso), claveEjemplo)
			require.Equal(t, http.StatusConflict, conflicto.Code, conflicto.Body.String())
			require.Contains(t, conflicto.Body.String(), domain.ErrClaveIdempotenciaMismatch.Code)

			require.Len(t, fakes.eventos.eventosConClave(claveEjemplo), 1,
				"ni la repetición ni el conflicto escriben otro evento")
		})
	}
}
