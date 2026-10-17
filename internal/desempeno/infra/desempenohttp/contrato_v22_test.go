package desempenohttp_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/auth"
)

// Claves del contrato v2.2 (docs/superpowers/specs/2026-10-14-desempeno-contratos.md §8),
// copiadas A MANO del documento y NO de los DTOs (E-INF-018).
var (
	clavesTableroV22 = []string{"generado_at", "hoy", "periodo", "pausa_min", "eje", "usuarios"}
	clavesUsuarioV22 = []string{
		"uid", "nombre", "email", "zona_id", "zona_nombre", "configurado", "motivo_no_configurado", "inicio_semana",
		"ventas_universo", "estado_ahora", "estado_desde", "ultima", "primera_actividad", "ultima_actividad",
		"minutos_activos", "pausas", "pagos", "pagos_por_forma", "condonaciones", "no_aplicados", "visitas",
		"cobertura", "cobertura_por_columna", "cobro", "lineas",
		"semana_vencida", "ultimo_movimiento", "promedio_diario",
	}
	clavesColumnas = []string{"por_visitar", "no_paga", "pagados", "sin_nada"}
	clavesEje      = []string{"desde_hora", "hasta_hora"}
	clavesPromedio = []string{"dias", "minutos_activos", "pagos_importe", "visitas"}
)

func TestContratoV22_Tablero_E_INF_018(t *testing.T) {
	t.Parallel()
	m := get(t, "/desempeno/usuarios?periodo=semana&contrato=2.2")
	claves(t, m, clavesTableroV22, "tablero v2.2")
	claves(t, m["eje"], clavesEje, "eje")
	require.Len(t, m["usuarios"], 4)
	for _, v := range m["usuarios"].([]any) {
		u := claves(t, v, clavesUsuarioV22, "usuario v2.2")
		claves(t, u["cobertura_por_columna"], clavesColumnas, "cobertura_por_columna")
	}
	u := usuarioPorUID(t, m, "abc123")
	require.NotNil(t, u["promedio_diario"], "el usuario configurado trae promedio en semana")
	p := claves(t, u["promedio_diario"], clavesPromedio, "promedio_diario")
	_, esNumero := p["visitas"].(float64)
	assert.True(t, esNumero, "visitas del promedio es número JSON")
	_, esTexto := p["pagos_importe"].(string)
	assert.True(t, esTexto, "pagos_importe es dinero en string")
	assert.Nil(t, u["ultimo_movimiento"])
	assert.Equal(t, false, u["semana_vencida"])
	fixture(t, "tablero_semana_v22", getCrudo(t, "/desempeno/usuarios?periodo=semana&contrato=2.2"))
}

func TestContratoV22_PromedioNuloEnHoy(t *testing.T) {
	t.Parallel()
	m := get(t, "/desempeno/usuarios?periodo=hoy&contrato=2.2")
	assert.Nil(t, usuarioPorUID(t, m, "abc123")["promedio_diario"])
}

// v2.1 congelado: la misma petición sin contrato no trae ni una clave nueva.
func TestContratoV22_SinParametroNoTraeClavesNuevas(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/desempeno/usuarios?periodo=semana", "/desempeno/usuarios?periodo=semana&contrato=2.1"} {
		m := get(t, path)
		claves(t, m, clavesTablero, "tablero v2.1 "+path)
		claves(t, primero(t, m["usuarios"], "usuarios"), clavesUsuario, "usuario v2.1 "+path)
	}
}

func TestContratoV22_ContratoDesconocidoEs422(t *testing.T) {
	t.Parallel()
	cu := usuarioCon(auth.PermDesempenoVer)
	rec := httptest.NewRecorder()
	router(t, &cu).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/desempeno/usuarios?contrato=3", nil))
	assert.Equal(t, http.StatusUnprocessableEntity, rec.Code)
	assert.Contains(t, rec.Body.String(), "query.contrato")
	assert.Contains(t, rec.Body.String(), "desempeno_parametro_invalido")
}
