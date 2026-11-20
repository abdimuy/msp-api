package app_test

import (
	"context"
	"io"
	"strings"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

type fakeReader struct {
	venta      outbound.Venta
	found      bool
	imagen     outbound.Imagen
	imagenOK   bool
	resumenes  map[uuid.UUID]outbound.Venta
	resumCalls int
	err        error
	imagenErr  error
}

func (f *fakeReader) Obtener(context.Context, uuid.UUID) (outbound.Venta, bool, error) {
	return f.venta, f.found, f.err
}

func (f *fakeReader) Resumenes(context.Context, []uuid.UUID) (map[uuid.UUID]outbound.Venta, error) {
	f.resumCalls++
	return f.resumenes, nil
}

func (*fakeReader) ListarParaIndice(context.Context, string, int) ([]outbound.Venta, error) {
	return nil, nil
}

func (f *fakeReader) Imagen(context.Context, uuid.UUID, string) (outbound.Imagen, bool, error) {
	return f.imagen, f.imagenOK, f.imagenErr
}

type fakeStore struct {
	err   error
	calls int
}

func (f *fakeStore) Get(context.Context, string) (outbound.Objeto, error) {
	f.calls++
	if f.err != nil {
		return outbound.Objeto{}, f.err
	}
	return outbound.Objeto{Body: io.NopCloser(strings.NewReader("x")), SizeBytes: 1}, nil
}
