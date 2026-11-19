// Package app holds the use cases of the read-only archivo module.
package app

import (
	"github.com/abdimuy/msp-api/internal/archivo"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

// Service reads archived sales.
type Service struct {
	reader outbound.Reader
	store  outbound.ImagenStore
}

var _ archivo.ResumenesReader = (*Service)(nil)

// NewService builds a Service.
func NewService(reader outbound.Reader, store outbound.ImagenStore) *Service {
	return &Service{reader: reader, store: store}
}
