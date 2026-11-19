package app_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

func TestResumenes_MapeaContratoYCapturadaPor(t *testing.T) {
	t.Parallel()
	id1, id2 := uuid.New(), uuid.New()
	r := &fakeReader{resumenes: map[uuid.UUID]outbound.Venta{
		id1: {ID: id1, Direccion: "Calle 1", CapturadoPorEmail: "a@x", Vendedores: []outbound.Vendedor{{Email: "v@x", Nombre: "Ana"}}},
		id2: {ID: id2, Direccion: "Calle 2", CapturadoPorEmail: "b@x"},
	}}
	s := app.NewService(r, &fakeStore{})
	got, err := s.Resumenes(context.Background(), []uuid.UUID{id1, id2})
	require.NoError(t, err)
	assert.Equal(t, "Calle 1", got[id1].Calle)
	assert.Equal(t, "Ana", got[id1].CapturadaPor)
	assert.Equal(t, "Calle 2", got[id2].Calle)
	assert.Equal(t, "b@x", got[id2].CapturadaPor)
	require.Len(t, got[id1].Vendedores, 1)
}

func TestResumenes_IdsVacios_NoLlamaAlReader(t *testing.T) {
	t.Parallel()
	r := &fakeReader{}
	got, err := app.NewService(r, &fakeStore{}).Resumenes(context.Background(), nil)
	require.NoError(t, err)
	assert.Empty(t, got)
	assert.Zero(t, r.resumCalls)
}
