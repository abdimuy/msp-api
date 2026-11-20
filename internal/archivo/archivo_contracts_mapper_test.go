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

func TestResumenDe_Imagenes_DescartaRutasQueNoSePuedenAbrir(t *testing.T) {
	t.Parallel()
	d := "IMAGEN 1"
	ts := time.Date(2024, 3, 4, 10, 0, 0, 0, time.UTC)
	v := outbound.Venta{ID: uuid.New(), Imagenes: []outbound.Imagen{
		{ID: "ok", Path: "/uploads/ventas-locales/a.jpg", Mime: "image/jpeg", Descripcion: &d, FechaSubida: ts},
		{ID: "mala", Path: "/etc/passwd", Mime: "image/jpeg", FechaSubida: ts},
	}}
	got := archivo.ResumenDe(v, "X").Imagenes
	require.Len(t, got, 1)
	assert.Equal(t, archivo.ImagenResumen{ID: "ok", Descripcion: &d, Mime: "image/jpeg", Fecha: ts}, got[0])
	assert.NotNil(t, archivo.ResumenDe(outbound.Venta{}, "X").Imagenes, "sin fotos es lista vacia, no nil")
}
