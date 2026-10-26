//nolint:misspell // vocabulario español por convención del proyecto.
package clients

import (
	"context"

	"github.com/abdimuy/msp-api/internal/config"
	"github.com/abdimuy/msp-api/internal/desempeno/ports/outbound"
)

// configZonasClient adapta config.ZonasExcluidasDesempenoReader (lo cumple el
// app.Service de config) al puerto outbound.ZonasExcluidas.
type configZonasClient struct {
	r config.ZonasExcluidasDesempenoReader
}

// NewConfigZonasClient envuelve el lector de Configuración.
func NewConfigZonasClient(r config.ZonasExcluidasDesempenoReader) outbound.ZonasExcluidas {
	return &configZonasClient{r: r}
}

// ZonasExcluidas devuelve las zonas excluidas como conjunto por ZONA_ID.
func (c *configZonasClient) ZonasExcluidas(ctx context.Context) (map[int]bool, error) {
	ids, err := c.r.ZonasExcluidasDesempeno(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[int]bool, len(ids))
	for _, id := range ids {
		out[id] = true
	}
	return out, nil
}
