package garhttp_test

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// Estas pruebas guardan que GET /garantias/catalogos entregue la etiqueta de
// cada código que el detalle y la bandeja pueden mostrar, sin cambiar la forma
// de las listas de códigos que la app y el escritorio ya leen.

type catalogosConEtiquetas struct {
	Etapas             []string        `json:"etapas"`
	Ubicaciones        []string        `json:"ubicaciones"`
	Estados            []string        `json:"estados"`
	TiposEvento        []string        `json:"tipos_evento"`
	EtapasDetalle      []valorCatalogo `json:"etapas_detalle"`
	UbicacionesDetalle []valorCatalogo `json:"ubicaciones_detalle"`
	EstadosDetalle     []valorCatalogo `json:"estados_detalle"`
	TiposEventoDetalle []valorCatalogo `json:"tipos_evento_detalle"`
	Origenes           []valorCatalogo `json:"origenes"`
	EstadosCuenta      []valorCatalogo `json:"estados_cuenta"`
	RolesArticulo      []valorCatalogo `json:"roles_articulo"`
	AuditoriasGPS      []valorCatalogo `json:"auditorias_gps"`
	TiposImagen        []valorCatalogo `json:"tipos_imagen"`
	MotivosNoEntrega   []valorCatalogo `json:"motivos_no_entrega"`
}

// esperadoDe arma lo que el catálogo debe decir de una lista del dominio.
func esperadoDe[T interface {
	~string
	Etiqueta() string
}](valores []T) []valorCatalogo {
	out := make([]valorCatalogo, 0, len(valores))
	for _, v := range valores {
		out = append(out, valorCatalogo{Codigo: string(v), Etiqueta: v.Etiqueta()})
	}
	return out
}

func codigosDe(valores []valorCatalogo) []string {
	out := make([]string, 0, len(valores))
	for _, v := range valores {
		out = append(out, v.Codigo)
	}
	return out
}

func leerCatalogosConEtiquetas(t *testing.T) (catalogosConEtiquetas, map[string]json.RawMessage) {
	t.Helper()

	rec := solicitarCatalogos(t, &seguridadIdentity{
		permitidos: map[domain.Permiso]bool{
			domain.PermisoLeer:       true,
			domain.PermisoCrear:      false,
			domain.PermisoActualizar: false,
			domain.PermisoAutorizar:  false,
			domain.PermisoCerrar:     false,
		},
	})
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())

	var got catalogosConEtiquetas
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &got))

	var crudo map[string]json.RawMessage
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &crudo))

	return got, crudo
}

// TestCatalogos_Etiquetas_TodasLasListas: cada lista con etiqueta es la del
// dominio, completa, en orden, y cada etiqueta es propia (no vacía, distinta
// del código). Los conteos están fijos para que perder un valor no pase en
// silencio.
func TestCatalogos_Etiquetas_TodasLasListas(t *testing.T) {
	t.Parallel()

	got, _ := leerCatalogosConEtiquetas(t)

	casos := []struct {
		nombre string
		got    []valorCatalogo
		quiero []valorCatalogo
		n      int
	}{
		{"etapas_detalle", got.EtapasDetalle, esperadoDe(domain.Etapas()), 19},
		{"ubicaciones_detalle", got.UbicacionesDetalle, esperadoDe(domain.Ubicaciones()), 8},
		{"estados_detalle", got.EstadosDetalle, esperadoDe(domain.EstadosFolio()), 6},
		{"tipos_evento_detalle", got.TiposEventoDetalle, esperadoDe(domain.TiposEvento()), 18},
		{"origenes", got.Origenes, esperadoDe(domain.OrigenesFolio()), 2},
		{"estados_cuenta", got.EstadosCuenta, esperadoDe(domain.EstadosCuenta()), 2},
		{"roles_articulo", got.RolesArticulo, esperadoDe(domain.RolesArticulo()), 2},
		{"auditorias_gps", got.AuditoriasGPS, esperadoDe(domain.AuditoriasGPS()), 4},
		{"tipos_imagen", got.TiposImagen, esperadoDe(domain.TiposImagen()), 2},
		{"motivos_no_entrega", got.MotivosNoEntrega, esperadoDe(domain.MotivosNoEntrega()), 4},
	}

	for _, c := range casos {
		require.Len(t, c.got, c.n, c.nombre)
		require.Equal(t, c.quiero, c.got, c.nombre)
		for _, v := range c.got {
			require.NotEmpty(t, v.Etiqueta, "%s: %s sin etiqueta", c.nombre, v.Codigo)
			require.NotEqual(t, v.Codigo, v.Etiqueta, "%s: %s sin etiqueta propia", c.nombre, v.Codigo)
		}
	}

	// Muestra fija: cancelado y la auditoría GPS eran justo lo que le faltaba
	// al mapa a mano del escritorio.
	require.Contains(t, got.EstadosDetalle, valorCatalogo{Codigo: "cancelado", Etiqueta: "Cancelado"})
	require.Equal(t, []valorCatalogo{
		{Codigo: "sin_desvio", Etiqueta: "Sin desvío"},
		{Codigo: "con_desvio", Etiqueta: "Con desvío"},
		{Codigo: "no_aplica", Etiqueta: "No aplica"},
		{Codigo: "sin_ubicacion", Etiqueta: "Sin ubicación"},
	}, got.AuditoriasGPS)
}

// TestCatalogos_Etiquetas_ListasViejasIntactas: etapas, ubicaciones, estados
// y tipos_evento siguen siendo listas de strings (la app y el escritorio las
// leen así) y traen los mismos códigos, en el mismo orden, que su lista
// *_detalle.
func TestCatalogos_Etiquetas_ListasViejasIntactas(t *testing.T) {
	t.Parallel()

	got, crudo := leerCatalogosConEtiquetas(t)

	for _, campo := range []string{"etapas", "ubicaciones", "estados", "tipos_evento"} {
		var comoStrings []string
		require.NoError(t, json.Unmarshal(crudo[campo], &comoStrings), "%s dejó de ser lista de strings", campo)
		require.NotEmpty(t, comoStrings, campo)
	}

	require.Equal(t, got.Etapas, codigosDe(got.EtapasDetalle))
	require.Equal(t, got.Ubicaciones, codigosDe(got.UbicacionesDetalle))
	require.Equal(t, got.Estados, codigosDe(got.EstadosDetalle))
	require.Equal(t, got.TiposEvento, codigosDe(got.TiposEventoDetalle))
	require.Contains(t, got.Estados, "cancelado")
}
