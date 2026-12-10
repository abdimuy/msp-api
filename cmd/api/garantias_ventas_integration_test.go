//nolint:paralleltest // Firebird integration tests must run serially.
package main

import (
	"context"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	clientesfb "github.com/abdimuy/msp-api/internal/clientes/infra/clientesfb"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
)

// TestGarantiasVentasAdapter_Firebird reads a seeded client through the real
// clientes reader: its two sales newest first, the calendar date of the
// sale, the balance and the article line; and the single-sale lookup refuses a
// sale of another client.
func TestGarantiasVentasAdapter_Firebird(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	adapter := &garantiasVentasAdapter{reader: clientesfb.NewVentasConArticulosReader(pool)}

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := microsipseed.Cliente(t, q, "ANA KAREN VILLANUEVA")
		otroID := microsipseed.Cliente(t, q, "FRANCISCO JAVIER PÉREZ")
		total := decimal.NewFromInt(8900)
		vieja := microsipseed.VentaCredito(t, q, clienteID, microsipseed.OpcionesVenta{Fecha: time.Date(2025, 8, 2, 0, 0, 0, 0, time.UTC), Total: total})
		nueva := microsipseed.VentaCredito(t, q, clienteID, microsipseed.OpcionesVenta{Fecha: time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC), Total: total})
		ajena := microsipseed.VentaCredito(t, q, otroID, microsipseed.OpcionesVenta{Fecha: time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC), Total: total})

		got, ok, err := adapter.VentasDeCliente(ctx, clienteID, nil)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, "ANA KAREN VILLANUEVA", got.Nombre)
		require.Len(t, got.Ventas, 2)
		require.Equal(t, nueva.DoctoPVID, got.Ventas[0].VentaID)
		require.Equal(t, vieja.DoctoPVID, got.Ventas[1].VentaID)
		require.Equal(t, time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC), got.Ventas[0].Fecha)
		require.True(t, got.Ventas[0].Saldo.Equal(total), "saldo = %s", got.Ventas[0].Saldo)
		require.Len(t, got.Ventas[0].Articulos, 1)
		require.Equal(t, nueva.ArticuloID, got.Ventas[0].Articulos[0].ArticuloID)

		got, ok, err = adapter.VentasDeCliente(ctx, clienteID, &ajena.DoctoPVID)
		require.NoError(t, err)
		require.True(t, ok)
		require.Empty(t, got.Ventas)

		_, ok, err = adapter.VentasDeCliente(ctx, -1, nil)
		require.NoError(t, err)
		require.False(t, ok)
	})
}
