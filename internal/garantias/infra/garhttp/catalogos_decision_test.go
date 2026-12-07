//nolint:misspell // vocabulario español (comando, Comandos) por convención del proyecto.
package garhttp_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// Estas pruebas guardan que GET /garantias/catalogos y los comandos que usan
// sus valores digan lo mismo. El escritorio dejó de escribir a mano las listas
// de ruta, dictamen, desenlace y rol de quien decide: si el catálogo ofrece un
// valor que el comando rechaza, o al revés, la pantalla queda rota sin que
// nadie lo note.

type valorCatalogo struct {
	Codigo   string `json:"codigo"`
	Etiqueta string `json:"etiqueta"`
}

type desenlaceCatalogo struct {
	Codigo      string `json:"codigo"`
	Etiqueta    string `json:"etiqueta"`
	Registrable bool   `json:"registrable"`
}

type catalogosDeDecision struct {
	Rutas        []valorCatalogo     `json:"rutas"`
	Dictamenes   []valorCatalogo     `json:"dictamenes"`
	Desenlaces   []desenlaceCatalogo `json:"desenlaces"`
	RolesDecisor []valorCatalogo     `json:"roles_decisor"`
}

// leerCatalogosDeDecision pide el catálogo al mismo router que atiende los
// comandos, así lo que se ofrece y lo que se valida salen del mismo armado.
func leerCatalogosDeDecision(t *testing.T, router http.Handler) catalogosDeDecision {
	t.Helper()

	req := httptest.NewRequest(http.MethodGet, "/garantias/catalogos", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var got catalogosDeDecision
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))

	return got
}

// cuerpoCon reemplaza un campo del cuerpo JSON de ejemplo.
func cuerpoCon(t *testing.T, cuerpo []byte, campo, valor string) []byte {
	t.Helper()

	var objeto map[string]any
	require.NoError(t, json.Unmarshal(cuerpo, &objeto))
	objeto[campo] = valor

	out, err := json.Marshal(objeto)
	require.NoError(t, err)

	return out
}

// enviarCon manda el ejemplo de la operación con un campo cambiado, sobre un
// router recién armado con la precondición de esa operación.
func enviarCon(t *testing.T, op, campo, valor string) (*httptest.ResponseRecorder, *fakeComandoGarantiaRepo) {
	t.Helper()

	ejemplo := ejemploDe(op)
	ejemplo.Body = cuerpoCon(t, ejemplo.Body, campo, valor)

	router, repositorio, _ := nuevoRouter(op)

	return enviarEjemplo(router, ejemplo, claveEjemplo), repositorio
}

// TestCatalogos_ListasDeDecision_Completas fija las cuatro listas, con su
// orden, etiqueta y bandera. Están escritas a mano a propósito: si alguien
// quita un valor del dominio, el catálogo lo pierde en silencio y sólo una
// lista fija lo detecta.
func TestCatalogos_ListasDeDecision_Completas(t *testing.T) {
	t.Parallel()

	router, _, _ := nuevoRouter("registrar-diagnostico")
	got := leerCatalogosDeDecision(t, router)

	require.Equal(t, []valorCatalogo{
		{Codigo: "proveedor", Etiqueta: "Proveedor"},
		{Codigo: "taller", Etiqueta: "Taller"},
	}, got.Rutas)

	require.Equal(t, []valorCatalogo{
		{Codigo: "aceptada", Etiqueta: "Aceptada"},
		{Codigo: "rechazada", Etiqueta: "Rechazada"},
		{Codigo: "sin_falla", Etiqueta: "Sin falla"},
	}, got.Dictamenes)

	require.Equal(t, []desenlaceCatalogo{
		{Codigo: "reparado", Etiqueta: "Reparado", Registrable: false},
		{Codigo: "reemplazado", Etiqueta: "Reemplazado", Registrable: false},
		{Codigo: "devuelto", Etiqueta: "Devuelto", Registrable: false},
		{Codigo: "segunda_mano", Etiqueta: "Segunda mano", Registrable: true},
		{Codigo: "desarmado", Etiqueta: "Desarmado", Registrable: true},
		{Codigo: "merma", Etiqueta: "Merma", Registrable: true},
	}, got.Desenlaces)

	require.Equal(t, []valorCatalogo{
		{Codigo: "oficina", Etiqueta: "Oficina"},
		{Codigo: "tecnica", Etiqueta: "Técnica"},
		{Codigo: "carpinteria", Etiqueta: "Carpintería"},
	}, got.RolesDecisor)
}

// TestCatalogos_CadaValor_LoAceptaSuComando manda cada valor que ofrece el
// catálogo por el comando real (Huma + servicio + dominio, sólo los puertos
// son falsos) y exige 200. Los desenlaces no registrables deben dar 422 con
// el código del dominio: el catálogo los lista para pintarlos, no para
// ofrecerlos en el formulario.
func TestCatalogos_CadaValor_LoAceptaSuComando(t *testing.T) {
	t.Parallel()

	router, _, _ := nuevoRouter("registrar-diagnostico")
	catalogo := leerCatalogosDeDecision(t, router)

	for _, ruta := range catalogo.Rutas {
		t.Run("ruta/"+ruta.Codigo, func(t *testing.T) {
			t.Parallel()
			rec, repositorio := enviarCon(t, "registrar-diagnostico", "ruta", ruta.Codigo)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, 1, repositorio.guardados)
		})
	}

	for _, dictamen := range catalogo.Dictamenes {
		t.Run("dictamen/"+dictamen.Codigo, func(t *testing.T) {
			t.Parallel()
			rec, repositorio := enviarCon(t, "registrar-dictamen", "dictamen", dictamen.Codigo)
			require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
			require.Equal(t, 1, repositorio.guardados)
		})
	}

	for _, desenlace := range catalogo.Desenlaces {
		t.Run("desenlace/"+desenlace.Codigo, func(t *testing.T) {
			t.Parallel()
			rec, repositorio := enviarCon(t, "registrar-desenlace", "desenlace", desenlace.Codigo)
			if desenlace.Registrable {
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				require.Equal(t, 1, repositorio.guardados)
				return
			}
			require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
			require.Contains(t, rec.Body.String(), domain.ErrArticuloDesenlaceSoloParalelo.Code)
			require.Zero(t, repositorio.guardados)
		})
	}

	operacionesConRol := []string{
		"registrar-diagnostico",
		"autorizar-cambio-fisico",
		"marcar-no-devuelto",
		"registrar-desenlace",
	}
	for _, rol := range catalogo.RolesDecisor {
		for _, op := range operacionesConRol {
			t.Run("rol_decisor/"+op+"/"+rol.Codigo, func(t *testing.T) {
				t.Parallel()
				rec, repositorio := enviarCon(t, op, "rol_decisor", rol.Codigo)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				require.Equal(t, 1, repositorio.guardados)
			})
		}
	}
}

// TestCatalogos_ValorFueraDelCatalogo_422 manda, por cada campo de decisión,
// un valor inventado, uno con otra capitalización y uno que es válido en OTRA
// lista del catálogo. Los tres son 422 y nada se guarda.
func TestCatalogos_ValorFueraDelCatalogo_422(t *testing.T) {
	t.Parallel()

	casos := []struct {
		op, campo string
		invalidos []string
	}{
		{"registrar-diagnostico", "ruta", []string{"no_existe", "Taller", "segunda_mano"}},
		{"registrar-dictamen", "dictamen", []string{"no_existe", "Aceptada", "taller"}},
		{"registrar-desenlace", "desenlace", []string{"no_existe", "Merma", "aceptada"}},
		{"registrar-diagnostico", "rol_decisor", []string{"no_existe", "Oficina", "proveedor"}},
		{"autorizar-cambio-fisico", "rol_decisor", []string{"no_existe", "Oficina", "proveedor"}},
		{"marcar-no-devuelto", "rol_decisor", []string{"no_existe", "Oficina", "proveedor"}},
		{"registrar-desenlace", "rol_decisor", []string{"no_existe", "Oficina", "proveedor"}},
	}

	for _, caso := range casos {
		for _, invalido := range caso.invalidos {
			t.Run(caso.op+"/"+caso.campo+"/"+invalido, func(t *testing.T) {
				t.Parallel()
				rec, repositorio := enviarCon(t, caso.op, caso.campo, invalido)
				require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
				require.Zero(t, repositorio.guardados)
			})
		}
	}
}

// TestCatalogos_OpenAPI_EnumsSalenDelDominio comprueba que el enum que Huma
// publica y valida en cada cuerpo es la lista del dominio, en su orden. Es el
// control de que TransformSchema se aplica: sin él, el 422 de un valor
// inventado lo daría sólo el dominio y la documentación no listaría nada.
func TestCatalogos_OpenAPI_EnumsSalenDelDominio(t *testing.T) {
	t.Parallel()

	router, _, _ := nuevoRouter("registrar-diagnostico")
	req := httptest.NewRequest(http.MethodGet, "/openapi.json", nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var doc struct {
		Components struct {
			Schemas map[string]struct {
				Properties map[string]struct {
					Enum []string `json:"enum"`
				} `json:"properties"`
			} `json:"schemas"`
		} `json:"components"`
	}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &doc))

	rutas := codigos(domain.RutasReparacion())
	dictamenes := codigos(domain.Dictamenes())
	desenlaces := codigos(domain.Desenlaces())
	roles := codigos(domain.RolesDecisor())

	casos := []struct {
		esquema, campo string
		quiero         []string
	}{
		{"RegistrarDiagnosticoBody", "ruta", rutas},
		{"RegistrarDiagnosticoBody", "rol_decisor", roles},
		{"RegistrarDictamenBody", "dictamen", dictamenes},
		{"AutorizarCambioFisicoBody", "rol_decisor", roles},
		{"MarcarNoDevueltoBody", "rol_decisor", roles},
		{"RegistrarDesenlaceBody", "desenlace", desenlaces},
		{"RegistrarDesenlaceBody", "rol_decisor", roles},
	}
	for _, caso := range casos {
		esquema, ok := doc.Components.Schemas[caso.esquema]
		require.True(t, ok, "falta el esquema %s", caso.esquema)
		require.Equal(t, caso.quiero, esquema.Properties[caso.campo].Enum, "%s.%s", caso.esquema, caso.campo)
	}
}

// codigos convierte una lista del dominio en sus códigos.
func codigos[T ~string](valores []T) []string {
	out := make([]string, 0, len(valores))
	for _, valor := range valores {
		out = append(out, string(valor))
	}
	return out
}
