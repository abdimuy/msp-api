//nolint:misspell // vocabulario español por convención del proyecto.
package clients_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/cobranza/domain"
	"github.com/abdimuy/msp-api/internal/cobranza/infra/clients"
	"github.com/abdimuy/msp-api/internal/ventas"
)

type ventasFalso struct {
	out map[int]ventas.DiaCobranzaAcordado
	err error
	ids []int
}

func (f *ventasFalso) DiasAcordadosPorDoctoPV(_ context.Context, ids []int) (map[int]ventas.DiaCobranzaAcordado, error) {
	f.ids = ids
	return f.out, f.err
}

func ptr(i int) *int { return &i }

func TestClienteDiasAcordados_ValidaYTraduce(t *testing.T) {
	t.Parallel()
	f := &ventasFalso{out: map[int]ventas.DiaCobranzaAcordado{
		1: {Semana: "SABADO"},
		2: {Mes: ptr(15)},
		3: {Semana: "SÁBADO"},         // acento: no es uno de los 7 nombres
		4: {Mes: ptr(40)},             // fuera de 1..31
		5: {},                         // sin nada
		6: {Semana: "", Mes: ptr(31)}, // mes en el borde
		7: {Semana: "LUNES", Mes: ptr(3)},
	}}
	got, err := clients.NewVentasDiasAcordadosClient(f).DiasAcordados(context.Background(), []int{1, 2, 3, 4, 5, 6, 7})
	require.NoError(t, err)

	assert.Equal(t, []int{1, 2, 3, 4, 5, 6, 7}, f.ids)
	assert.Equal(t, domain.DiaAcordado{Tipo: domain.AcordadoTipoSemana, Semana: domain.DiaCobroSabado}, got[1])
	assert.Equal(t, domain.DiaAcordado{Tipo: domain.AcordadoTipoMes, Mes: 15}, got[2])
	assert.NotContains(t, got, 3)
	assert.NotContains(t, got, 4)
	assert.NotContains(t, got, 5)
	assert.Equal(t, 31, got[6].Mes)
	assert.Equal(t, domain.DiaCobroLunes, got[7].Semana, "la semana manda sobre el mes")
}

func TestClienteDiasAcordados_PropagaElError(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	_, err := clients.NewVentasDiasAcordadosClient(&ventasFalso{err: boom}).DiasAcordados(context.Background(), []int{1})
	require.ErrorIs(t, err, boom)
}
