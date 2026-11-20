package archivo_test

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/archivo"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

func TestResumenDe_Imagenes_MismaListaYOrdenQueElDetalle(t *testing.T) {
	t.Parallel()
	d := "IMAGEN 1"
	ts := time.Date(2024, 3, 4, 10, 0, 0, 0, time.UTC)
	v := outbound.Venta{ID: uuid.New(), Imagenes: []outbound.Imagen{
		{ID: "ok", Path: "/uploads/ventas-locales/a.jpg", Mime: "image/jpeg", Descripcion: &d, FechaSubida: ts},
		{ID: "mala", Path: "/etc/passwd", Mime: "image/jpeg", FechaSubida: ts},
		{ID: "ok2", Path: "/uploads/ventas-locales/b.jpg", Mime: "image/png", FechaSubida: ts},
	}}
	got := archivo.ResumenDe(v, "X").Imagenes
	// The detail lists every image of the venta, in this same order,
	// including the one whose path does not map to an ImagenKey.
	require.Len(t, got, len(v.Imagenes))
	for i, im := range v.Imagenes {
		assert.Equal(t, im.ID, got[i].ID, "indice %d", i)
	}
	assert.Equal(t, archivo.ImagenResumen{ID: "ok", Descripcion: &d, Mime: "image/jpeg", Fecha: ts}, got[0])
	assert.NotNil(t, archivo.ResumenDe(outbound.Venta{}, "X").Imagenes, "sin fotos es lista vacia, no nil")
}
