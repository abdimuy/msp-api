//nolint:misspell // vocabulario español por convención del proyecto.
package visitas_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

func fecha(t *testing.T, s string) domain.FechaCivil {
	t.Helper()
	f, err := domain.ParseFechaCivil(s)
	require.NoError(t, err)
	return f
}

// (f) domain.CompromisoVigente → contrato, campo por campo, incluida la
// columna sugerida (ColumnaSugeridaDe).
func TestCompromisoToContract_CampoPorCampo(t *testing.T) {
	t.Parallel()

	hora, err := domain.ParseHoraCivil("16:30")
	require.NoError(t, err)
	monto := int64(15000)

	cita := visitas.CompromisoToContract(domain.CompromisoVigente{
		VentaID: 13914738, VisitaID: "0f4f5534-5b3d-4764-aa90-63d87427f601", Tipo: domain.TipoCita,
		Estado: domain.EstadoVigenteFutura, Dia: fecha(t, "2026-10-20"), Hora: &hora,
	})
	require.NotNil(t, cita.Hora)
	assert.Equal(t, visitas.CompromisoVigente{
		VentaID: 13914738, VisitaID: "0f4f5534-5b3d-4764-aa90-63d87427f601", Tipo: "cita",
		Estado: visitas.EstadoVigenteFutura, Dia: "2026-10-20", Hora: cita.Hora,
		Columna: visitas.ColumnaPorVisitar,
	}, cita)
	assert.Equal(t, "16:30", *cita.Hora)
	assert.Nil(t, cita.MontoCentavos)

	promesa := visitas.CompromisoToContract(domain.CompromisoVigente{
		VentaID: 7, VisitaID: "a", Tipo: domain.TipoPromesa,
		Estado: domain.EstadoVigenteFutura, Dia: fecha(t, "2026-10-25"), MontoCentavos: &monto,
	})
	assert.Equal(t, "promesa", promesa.Tipo)
	assert.Nil(t, promesa.Hora)
	require.NotNil(t, promesa.MontoCentavos)
	assert.Equal(t, int64(15000), *promesa.MontoCentavos)
	assert.Equal(t, visitas.ColumnaNoPaga, promesa.Columna)

	monto = 1
	assert.Equal(t, int64(15000), *promesa.MontoCentavos, "el contrato no comparte memoria con el dominio")
}

// La columna del contrato es SIEMPRE la de domain.ColumnaSugeridaDe, para
// todo estado × tipo.
func TestCompromisoToContract_ColumnaEsLaDelDominio(t *testing.T) {
	t.Parallel()
	for _, e := range domain.EstadosCompromiso() {
		for _, tipo := range []domain.TipoCompromiso{domain.TipoPromesa, domain.TipoCita} {
			d := domain.CompromisoVigente{Tipo: tipo, Estado: e, Dia: fecha(t, "2026-10-18")}
			got := visitas.CompromisoToContract(d)
			assert.Equal(t, string(domain.ColumnaSugeridaDe(d)), string(got.Columna), "%s/%s", e, tipo)
			assert.Equal(t, string(e), string(got.Estado))
		}
	}
}

// Los literales del contrato son los del dominio (y los que el documento 1
// lee): si uno cambia, esta prueba se pone roja.
func TestContrato_LiteralesIgualesAlDominio(t *testing.T) {
	t.Parallel()
	estados := []visitas.EstadoCompromiso{
		visitas.EstadoCumplida, visitas.EstadoCitaCumplida, visitas.EstadoVigenteFutura,
		visitas.EstadoVigenteHoy, visitas.EstadoIncumplida, visitas.EstadoCerradaSinCumplir,
	}
	require.Len(t, domain.EstadosCompromiso(), len(estados))
	for i, e := range domain.EstadosCompromiso() {
		assert.Equal(t, string(e), string(estados[i]))
	}
	columnas := []visitas.ColumnaSugerida{visitas.ColumnaPorVisitar, visitas.ColumnaNoPaga, visitas.ColumnaSinOpinion}
	require.Len(t, domain.ColumnasSugeridas(), len(columnas))
	for i, c := range domain.ColumnasSugeridas() {
		assert.Equal(t, string(c), string(columnas[i]))
	}
	assert.Equal(t, "por_visitar", string(visitas.ColumnaPorVisitar))
	assert.Equal(t, "no_paga", string(visitas.ColumnaNoPaga))
	assert.Empty(t, string(visitas.ColumnaSinOpinion))
}
