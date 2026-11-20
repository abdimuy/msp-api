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
	indice outbound.Indice
}

var _ archivo.ResumenesReader = (*Service)(nil)

// NewService builds a Service.
func NewService(reader outbound.Reader, store outbound.ImagenStore) *Service {
	return &Service{reader: reader, store: store}
}

// WithIndice attaches the search index written by IndexarArchivo and returns
// the Service. Without it IndexarArchivo is a no-op.
func (s *Service) WithIndice(indice outbound.Indice) *Service {
	s.indice = indice
	return s
}
