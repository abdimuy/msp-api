//nolint:misspell // vocabulario español (comando, Comandos) por convención del proyecto.
package garhttp_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

// ejemploRecolectar es el ejemplo de avanzar-articulo con etapa_destino
// recolectado: lo que manda el teléfono del cobrador al recoger en domicilio.
func ejemploRecolectar(t *testing.T, instante string) ejemploOperacion {
	t.Helper()
	ejemplo := ejemploConInstante(t, "avanzar-articulo", instante)
	original := []byte(`"etapa_destino": "reparado_taller"`)
	require.Equal(t, 1, bytes.Count(ejemplo.Body, original))
	ejemplo.Body = bytes.Replace(ejemplo.Body, original, []byte(`"etapa_destino": "recolectado"`), 1)
	return ejemplo
}

// TestRecolectarEnDomicilio_ReintentoDelTelefono: el teléfono manda la
// recolección sobre un folio de cliente abierto y la reintenta con la misma
// clave. La primera escribe los tres eventos (folio_en_proceso y los dos
// saltos); la repetición responde 200 sin escribir nada; la misma clave con
// otro contenido responde 409.
func TestRecolectarEnDomicilio_ReintentoDelTelefono(t *testing.T) {
	t.Parallel()

	fakes := nuevoRouterCompleto("avanzar-articulo")
	g := folioDeComando(domain.EstadoFolioAbierto, domain.EtapaRegistrado, domain.UbicacionDomicilioCliente, nil)
	fakes.repositorio.paraActualizar = g

	primera := enviarEjemplo(fakes.router, ejemploRecolectar(t, instanteUTC), claveEjemplo)
	require.Equal(t, http.StatusOK, primera.Code, primera.Body.String())
	require.Equal(t, domain.EstadoFolioEnProceso, g.Estado())
	for a := range g.Articulos() {
		require.Equal(t, domain.EtapaRecolectado, a.Etapa())
		require.Equal(t, domain.UbicacionEnTransito, a.Ubicacion())
	}
	require.Len(t, fakes.eventos.eventos, 3, "folio_en_proceso + dos etapa_avanzada")
	require.Equal(t, domain.TipoEventoFolioEnProceso, fakes.eventos.eventos[0].Tipo())
	require.Len(t, fakes.eventos.eventosConClave(claveEjemplo), 1, "sólo un evento lleva la clave del comando")
	require.Equal(t, 1, fakes.repositorio.guardados)

	repeticion := enviarEjemplo(fakes.router, ejemploRecolectar(t, mismoInstanteOtroHuso), claveEjemplo)
	require.Equal(t, http.StatusOK, repeticion.Code, repeticion.Body.String())
	require.Len(t, fakes.eventos.eventos, 3, "la repetición no escribe")
	require.Equal(t, 1, fakes.repositorio.guardados, "la repetición no guarda")

	conflicto := enviarEjemplo(fakes.router, ejemploRecolectar(t, otroInstanteOtroHuso), claveEjemplo)
	require.Equal(t, http.StatusConflict, conflicto.Code, conflicto.Body.String())
	require.Contains(t, conflicto.Body.String(), domain.ErrClaveIdempotenciaMismatch.Code)
	require.Len(t, fakes.eventos.eventos, 3, "el conflicto no escribe")
}

// TestRecolectarEnDomicilio_DetalleDelFolioAbierto fija el JSON que pinta el
// teléfono: en un folio de cliente abierto, el artículo registrado trae
// "Recolectar" y el folio conserva sus botones (iniciar_proceso incluido).
// siguiente_paso sigue siendo iniciar_proceso.
func TestRecolectarEnDomicilio_DetalleDelFolioAbierto(t *testing.T) {
	t.Parallel()
	g, _ := folioConArticulos(domain.EstadoFolioAbierto, [2]string{"registrado", "domicilio_cliente"})
	identity := &fakeHTTPIdentity{usuario: outbound.Usuario{ID: "usuario-1", Nombre: "Ruben"}, permitido: true}
	r := buildHTTPRouter(identity, &fakeHTTPGarantiaRepo{garantia: g}, nil, &fakeHTTPEventoRepo{})
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/"+g.ID().String(), nil))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var det struct {
		Garantia struct {
			Acciones    json.RawMessage `json:"acciones_disponibles"`
			Seguimiento struct {
				SiguientePaso json.RawMessage `json:"siguiente_paso"`
			} `json:"seguimiento"`
			Articulos []struct {
				Acciones json.RawMessage `json:"acciones_disponibles"`
			} `json:"articulos"`
		} `json:"garantia"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &det))
	require.Len(t, det.Garantia.Articulos, 1)
	require.JSONEq(t, `[
		{"accion": "avanzar_articulo", "etiqueta": "Recolectar", "etapa_destino": "recolectado"}
	]`, string(det.Garantia.Articulos[0].Acciones))
	require.JSONEq(t, `[
		{"accion": "agregar_articulo", "etiqueta": "Agregar artículo"},
		{"accion": "iniciar_proceso", "etiqueta": "Iniciar proceso"},
		{"accion": "cancelar", "etiqueta": "Cancelar garantía"}
	]`, string(det.Garantia.Acciones))
	require.JSONEq(t, `{"accion": "iniciar_proceso", "etiqueta": "Iniciar proceso"}`,
		string(det.Garantia.Seguimiento.SiguientePaso))
}
