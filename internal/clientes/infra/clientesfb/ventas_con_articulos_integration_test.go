//nolint:paralleltest // Firebird integration tests must run serially.
package clientesfb_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/clientes/infra/clientesfb"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
)

// TestVentasConArticulosReader_ClienteSembrado reads a seeded client: its main
// address and GPS, its two sales newest first with their article lines and
// balances, the single-sale filter, a sale of another client that must not
// leak, and an unknown client.
func TestVentasConArticulosReader_ClienteSembrado(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)
	reader := clientesfb.NewVentasConArticulosReader(pool)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		clienteID := microsipseed.Cliente(t, q, "GUADALUPE ÁVILA ÑUÑEZ")
		otroID := microsipseed.Cliente(t, q, "JOSÉ LUIS RAMÍREZ OCHOA")
		sembrarDireccion(ctx, t, q, clienteID)

		total := decimal.NewFromInt(8900)
		vieja := microsipseed.VentaCredito(t, q, clienteID, microsipseed.OpcionesVenta{
			Fecha: time.Date(2025, 8, 2, 0, 0, 0, 0, time.UTC), Total: total,
		})
		nueva := microsipseed.VentaCredito(t, q, clienteID, microsipseed.OpcionesVenta{
			Fecha: time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC), Total: total,
		})
		ajena := microsipseed.VentaCredito(t, q, otroID, microsipseed.OpcionesVenta{
			Fecha: time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC), Total: total,
		})

		got, ok, err := reader.ClienteConVentas(ctx, clienteID, nil, 50)
		require.NoError(t, err)
		require.True(t, ok)
		require.Equal(t, "GUADALUPE ÁVILA ÑUÑEZ", got.Nombre)
		require.Equal(t, "AV 15 DE MAYO OTE", got.Domicilio.Calle)
		require.Equal(t, "106", got.Domicilio.NumeroExterior)
		require.Equal(t, "SAN ISIDRO", got.Domicilio.Colonia)
		require.Equal(t, "SANTIAGO MIAHUATLÁN", got.Domicilio.Poblacion)
		require.Equal(t, "75820", got.Domicilio.CodigoPostal)
		require.NotEmpty(t, got.Domicilio.Ciudad)

		require.Len(t, got.Ventas, 2)
		require.Equal(t, nueva.DoctoPVID, got.Ventas[0].DoctoPVID, "la más reciente primero")
		require.Equal(t, vieja.DoctoPVID, got.Ventas[1].DoctoPVID)
		require.True(t, got.Ventas[0].Total.Equal(total), "total = %s", got.Ventas[0].Total)
		require.True(t, got.Ventas[0].Saldo.Equal(total), "sin abonos el saldo es el total: %s", got.Ventas[0].Saldo)
		require.Equal(t, time.Date(2026, 3, 14, 0, 0, 0, 0, time.UTC).Format("2006-01-02"),
			firebird.ToWallClock(got.Ventas[0].Fecha).Format("2006-01-02"))
		require.Len(t, got.Ventas[0].Articulos, 1)
		require.Equal(t, nueva.ArticuloID, got.Ventas[0].Articulos[0].ArticuloID)
		require.Equal(t, nueva.ArticuloNombre, got.Ventas[0].Articulos[0].Nombre)
		require.True(t, got.Ventas[0].Articulos[0].Unidades.IsPositive())

		una, ok, err := reader.ClienteConVentas(ctx, clienteID, &vieja.DoctoPVID, 50)
		require.NoError(t, err)
		require.True(t, ok)
		require.Len(t, una.Ventas, 1)
		require.Equal(t, vieja.DoctoPVID, una.Ventas[0].DoctoPVID)

		ninguna, ok, err := reader.ClienteConVentas(ctx, clienteID, &ajena.DoctoPVID, 50)
		require.NoError(t, err)
		require.True(t, ok)
		require.Empty(t, ninguna.Ventas, "la venta de otro cliente no se entrega")

		_, ok, err = reader.ClienteConVentas(ctx, -1, nil, 50)
		require.NoError(t, err)
		require.False(t, ok)

		// Por folio: entre todas las ventas del cliente (aquí la más vieja, que
		// con limite 1 no saldría en la lista), sin importar mayúsculas ni
		// espacios; la venta de otro cliente no se entrega.
		porFolio, ok, err := reader.ClienteConVentaPorFolio(ctx, clienteID, "  "+strings.ToLower(vieja.Folio)+" ")
		require.NoError(t, err)
		require.True(t, ok)
		require.Len(t, porFolio.Ventas, 1)
		require.Equal(t, vieja.DoctoPVID, porFolio.Ventas[0].DoctoPVID)
		require.Len(t, porFolio.Ventas[0].Articulos, 1)
		require.Equal(t, "AV 15 DE MAYO OTE", porFolio.Domicilio.Calle)

		ajenaPorFolio, ok, err := reader.ClienteConVentaPorFolio(ctx, clienteID, ajena.Folio)
		require.NoError(t, err)
		require.True(t, ok)
		require.Empty(t, ajenaPorFolio.Ventas)

		sinFolio, ok, err := reader.ClienteConVentaPorFolio(ctx, clienteID, "  ")
		require.NoError(t, err)
		require.True(t, ok)
		require.Empty(t, sinFolio.Ventas, "un folio en blanco no trae ventas")
		require.Equal(t, "GUADALUPE ÁVILA ÑUÑEZ", sinFolio.Nombre)

		_, ok, err = reader.ClienteConVentaPorFolio(ctx, -1, vieja.Folio)
		require.NoError(t, err)
		require.False(t, ok)
	})
}

// sembrarDireccion writes a main address like the ventas writer does. The
// text columns are CHARACTER SET NONE, so they travel encoded as Windows-1252.
func sembrarDireccion(ctx context.Context, t *testing.T, q firebird.Querier, clienteID int) {
	t.Helper()
	var id int
	require.NoError(t, q.QueryRowContext(ctx, `SELECT GEN_ID(ID_CATALOGOS, 1) FROM RDB$DATABASE`).Scan(&id))
	primero := func(tabla, columna string) int {
		var v int
		//nolint:gosec // literales de la prueba.
		require.NoError(t, q.QueryRowContext(ctx, "SELECT FIRST 1 "+columna+" FROM "+tabla+" ORDER BY "+columna).Scan(&v))
		return v
	}
	enc := func(s string) any {
		b, err := firebird.EncodeWin1252(s)
		require.NoError(t, err)
		return b
	}
	_, err := q.ExecContext(ctx, `INSERT INTO DIRS_CLIENTES
	  (DIR_CLI_ID, CLIENTE_ID, NOMBRE_CONSIG, CALLE, CIUDAD_ID, ESTADO_ID, PAIS_ID,
	   TELEFONO1, VIA_EMBARQUE_ID, ES_DIR_PPAL, USAR_PARA_ENVIOS, USAR_PARA_FACTURAR,
	   NOMBRE_CALLE, NUM_EXTERIOR, COLONIA, POBLACION, CODIGO_POSTAL)
	VALUES (?, ?, 'Dirección principal', ?, ?, ?, ?, '', ?, 'S', 'S', 'S', ?, ?, ?, ?, ?)`,
		id, clienteID, enc("AV 15 DE MAYO OTE 106"),
		primero("CIUDADES", "CIUDAD_ID"), primero("ESTADOS", "ESTADO_ID"), primero("PAISES", "PAIS_ID"),
		primero("VIAS_EMBARQUE", "VIA_EMBARQUE_ID"),
		enc("AV 15 DE MAYO OTE"), enc("106"), enc("SAN ISIDRO"), enc("SANTIAGO MIAHUATLÁN"), enc("75820"))
	require.NoError(t, err)
}
