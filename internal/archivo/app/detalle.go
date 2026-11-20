package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

// ObtenerVenta returns one archived sale.
func (s *Service) ObtenerVenta(ctx context.Context, id uuid.UUID) (outbound.Venta, error) {
	v, ok, err := s.reader.Obtener(ctx, id)
	if err != nil {
		return outbound.Venta{}, fmt.Errorf("archivo: obtener venta: %w", err)
	}
	if !ok {
		return outbound.Venta{}, ErrVentaArchivoNoEncontrada
	}
	return v, nil
}

// ObtenerImagen returns an image's metadata and blob. Raw paths that do not
// map to a storage key never reach the store.
func (s *Service) ObtenerImagen(ctx context.Context, ventaID uuid.UUID, imgID string) (outbound.Imagen, outbound.Objeto, error) {
	if _, err := s.ObtenerVenta(ctx, ventaID); err != nil {
		return outbound.Imagen{}, outbound.Objeto{}, err
	}
	img, ok, err := s.reader.Imagen(ctx, ventaID, imgID)
	if err != nil {
		return outbound.Imagen{}, outbound.Objeto{}, fmt.Errorf("archivo: obtener imagen: %w", err)
	}
	if !ok {
		return outbound.Imagen{}, outbound.Objeto{}, ErrArchivoImagenNoEncontrada
	}
	key, ok := outbound.ImagenKey(img.Path)
	if !ok {
		return outbound.Imagen{}, outbound.Objeto{}, ErrArchivoImagenNoEncontrada
	}
	obj, err := s.store.Get(ctx, key)
	if err != nil {
		if errors.Is(err, outbound.ErrObjetoNoEncontrado) {
			return outbound.Imagen{}, outbound.Objeto{}, ErrArchivoImagenNoEncontrada
		}
		return outbound.Imagen{}, outbound.Objeto{}, fmt.Errorf("archivo: leer imagen: %w", err)
	}
	return img, obj, nil
}
