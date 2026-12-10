package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

func consultasConVentas(identity *fakeConsultaIdentity, bandeja *fakeConsultaBandejaRepo, ventas *fakeVentas, ahora time.Time) *app.Consultas {
	return app.NewConsultas(app.ConsultasDeps{
		Bandeja: bandeja, Identity: identity, Ventas: ventas, Clock: relojConsulta{ahora},
	})
}

// TestConsultas_VentasDeCliente: each sale comes with its validity, whether it
// still covers today, its account state and the open folio it already has.
func TestConsultas_VentasDeCliente(t *testing.T) {
	t.Parallel()
	cliente, venta := 77, 9001
	abierto := folioHidratadoDeVenta(domain.EstadoFolioEnProceso, cliente, venta)
	cerrado := folioHidratadoDeVenta(domain.EstadoFolioCerrado, cliente, 8500)
	bandeja := &fakeConsultaBandejaRepo{pagina: outbound.Pagina[*domain.Garantia]{Items: []*domain.Garantia{abierto, cerrado}}}
	identity := identidadLectora()
	c := consultasConVentas(identity, bandeja, nuevasVentasFake(), time.Date(2026, 12, 9, 18, 0, 0, 0, time.UTC))

	got, err := c.VentasDeCliente(context.Background(), cliente)
	require.NoError(t, err)
	require.Equal(t, domain.PermisoCrear, identity.ultimoPermiso)
	require.Equal(t, "Mariana Quintero Salas", got.Cliente.Nombre)
	require.Equal(t, cliente, *bandeja.filtros.ClienteID)
	require.Len(t, got.Ventas, 2)

	nueva := got.Ventas[0]
	require.Equal(t, 9001, nueva.Venta.VentaID)
	require.Equal(t, time.Date(2027, 3, 14, 0, 0, 0, 0, time.UTC), nueva.VigenciaHasta)
	require.True(t, nueva.Vigente)
	require.Equal(t, domain.EstadoCuentaSaldoPendiente, nueva.EstadoCuenta)
	require.NotNil(t, nueva.GarantiaAbierta)
	require.Equal(t, abierto.ID(), nueva.GarantiaAbierta.ID)

	vieja := got.Ventas[1]
	require.False(t, vieja.Vigente, "2 ago 2025 venció el 2 ago 2026")
	require.Equal(t, domain.EstadoCuentaLiquidada, vieja.EstadoCuenta)
	require.Nil(t, vieja.GarantiaAbierta, "un folio cerrado no es garantía abierta")
}

// TestConsultas_VentasDeCliente_Errores: unknown client, a failing port, and
// the permission to open folios.
func TestConsultas_VentasDeCliente_Errores(t *testing.T) {
	t.Parallel()
	c := consultasConVentas(identidadLectora(), &fakeConsultaBandejaRepo{}, nuevasVentasFake(), time.Now())
	_, err := c.VentasDeCliente(context.Background(), 404)
	require.ErrorIs(t, err, domain.ErrClienteNoEncontrado)

	caido := errors.New("microsip no responde")
	c = consultasConVentas(identidadLectora(), &fakeConsultaBandejaRepo{}, &fakeVentas{err: caido}, time.Now())
	_, err = c.VentasDeCliente(context.Background(), 77)
	require.ErrorIs(t, err, caido)

	sinPermiso := &fakeConsultaIdentity{usuario: outbound.Usuario{Nombre: "x"}}
	ventas := nuevasVentasFake()
	c = consultasConVentas(sinPermiso, &fakeConsultaBandejaRepo{}, ventas, time.Now())
	_, err = c.VentasDeCliente(context.Background(), 77)
	require.ErrorIs(t, err, domain.ErrPermisoDenegado)
	require.Zero(t, ventas.calls)

	// Con garantias:crear pero sin clientes:leer tampoco: son datos del cliente.
	sinClientes := nuevasVentasFake()
	sinClientes.sinPermiso = true
	c = consultasConVentas(identidadLectora(), &fakeConsultaBandejaRepo{}, sinClientes, time.Now())
	_, err = c.VentasDeCliente(context.Background(), 77)
	require.ErrorIs(t, err, domain.ErrPermisoDenegado)
	require.Zero(t, sinClientes.calls)
}

func folioHidratadoDeVenta(estado domain.EstadoFolio, clienteID, ventaID int) *domain.Garantia {
	return domain.HydrateGarantia(domain.HydrateGarantiaParams{
		ID: uuid.New(), Folio: domain.Folio("GA-002781"), Origen: domain.OrigenFolioCliente,
		ClienteID: &clienteID, VentaID: &ventaID, Estado: estado, Description: "no centrifuga",
		AbiertoPor: "Rubén Ortiz Medina", CreatedAt: time.Now(), UpdatedAt: time.Now(),
	})
}
