package app_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

func requireCode(t *testing.T, err error, code string) {
	t.Helper()
	ae, ok := apperror.As(err)
	require.True(t, ok, "esperaba apperror, obtuve %v", err)
	assert.Equal(t, code, ae.Code)
	assert.Equal(t, apperror.KindNotFound, ae.Kind)
}

func TestObtenerVenta_NoExiste_DevuelveErrorConCodigo(t *testing.T) {
	t.Parallel()
	s := app.NewService(&fakeReader{}, &fakeStore{})
	_, err := s.ObtenerVenta(context.Background(), uuid.New())
	requireCode(t, err, "venta_archivo_no_encontrada")
}

func imagenSvc(path string, storeErr error) (*app.Service, *fakeStore) {
	st := &fakeStore{err: storeErr}
	r := &fakeReader{found: true, imagenOK: true, imagen: outbound.Imagen{ID: "i", Path: path}}
	return app.NewService(r, st), st
}

func TestObtenerImagen_OK(t *testing.T) {
	t.Parallel()
	s, st := imagenSvc("/uploads/ventas-locales/a.jpg", nil)
	img, obj, err := s.ObtenerImagen(context.Background(), uuid.New(), "i")
	require.NoError(t, err)
	defer func() { _ = obj.Body.Close() }()
	assert.Equal(t, "i", img.ID)
	assert.Equal(t, 1, st.calls)
}

func TestObtenerImagen_VentaInexistente(t *testing.T) {
	t.Parallel()
	s := app.NewService(&fakeReader{}, &fakeStore{})
	_, _, err := s.ObtenerImagen(context.Background(), uuid.New(), "i")
	requireCode(t, err, "venta_archivo_no_encontrada")
}

func TestObtenerImagen_ImagenInexistente(t *testing.T) {
	t.Parallel()
	s := app.NewService(&fakeReader{found: true}, &fakeStore{})
	_, _, err := s.ObtenerImagen(context.Background(), uuid.New(), "i")
	requireCode(t, err, "archivo_imagen_no_encontrada")
}

func TestObtenerImagen_ArchivoFaltanteEnDisco_404Propio(t *testing.T) {
	t.Parallel()
	s, _ := imagenSvc("/uploads/ventas-locales/a.jpg", fmt.Errorf("x: %w", outbound.ErrObjetoNoEncontrado))
	_, _, err := s.ObtenerImagen(context.Background(), uuid.New(), "i")
	requireCode(t, err, "archivo_imagen_no_encontrada")
}

func TestObtenerImagen_PathRaro_NoTocaStorage(t *testing.T) {
	t.Parallel()
	s, st := imagenSvc("/etc/passwd", nil)
	_, _, err := s.ObtenerImagen(context.Background(), uuid.New(), "i")
	requireCode(t, err, "archivo_imagen_no_encontrada")
	assert.Zero(t, st.calls)
}

func TestObtenerImagen_OtroErrorDeStorageSePropaga(t *testing.T) {
	t.Parallel()
	boom := errors.New("disco roto")
	s, _ := imagenSvc("/uploads/ventas-locales/a.jpg", boom)
	_, _, err := s.ObtenerImagen(context.Background(), uuid.New(), "i")
	require.ErrorIs(t, err, boom)
	_, isApp := apperror.As(err)
	assert.False(t, isApp)
}

func TestObtenerVenta_ErrorDelLectorSePropaga(t *testing.T) {
	t.Parallel()
	boom := errors.New("fb caido")
	_, err := app.NewService(&fakeReader{err: boom}, &fakeStore{}).ObtenerVenta(context.Background(), uuid.New())
	require.ErrorIs(t, err, boom)
	_, isApp := apperror.As(err)
	assert.False(t, isApp)
}

func TestObtenerImagen_ErrorDelLectorSePropaga(t *testing.T) {
	t.Parallel()
	boom := errors.New("fb caido")
	for name, r := range map[string]*fakeReader{
		"obtener": {err: boom},
		"imagen":  {found: true, imagenErr: boom},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, _, err := app.NewService(r, &fakeStore{}).ObtenerImagen(context.Background(), uuid.New(), "i")
			require.ErrorIs(t, err, boom)
			_, isApp := apperror.As(err)
			assert.False(t, isApp)
		})
	}
}
