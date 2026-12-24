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
// still covers today, its account state and the open folio it already has,
// with the band of the cobrador's app; the client's open folios without a sale
// come apart, por vincular, and a piso folio of the client in neither.
func TestConsultas_VentasDeCliente(t *testing.T) {
	t.Parallel()
	cliente, venta := 77, 9001
	ahora := time.Date(2026, 12, 23, 18, 0, 0, 0, time.UTC)
	abierto := folioClienteConArticulo(domain.EstadoFolioListoEntrega, cliente, &venta, domain.EtapaListoEntrega, ahora.Add(-6*24*time.Hour))
	segundo := folioClienteConArticulo(domain.EstadoFolioEnProceso, cliente, &venta, domain.EtapaEnRevision, ahora.Add(-24*time.Hour))
	sinVenta := folioClienteConArticulo(domain.EstadoFolioAbierto, cliente, nil, domain.EtapaRegistrado, ahora.Add(-30*time.Hour))
	piso := domain.HydrateGarantia(domain.HydrateGarantiaParams{
		ID: uuid.New(), Folio: domain.Folio("GA-002790"), Origen: domain.OrigenFolioPiso, ClienteID: &cliente,
		Estado: domain.EstadoFolioAbierto, Description: "piso", AbiertoPor: "x", CreatedAt: ahora, UpdatedAt: ahora,
	})
	listo := ahora.Add(-2 * 24 * time.Hour)
	bandeja := &fakeConsultaBandejaRepo{
		abiertas: []*domain.Garantia{abierto, segundo, sinVenta, piso},
		eventos:  map[uuid.UUID][]*domain.Evento{abierto.ID(): {eventoDe(abierto.ID(), domain.TipoEventoFolioListoEntrega, listo)}},
	}
	identity := identidadLectora()
	c := consultasConVentas(identity, bandeja, nuevasVentasFake(), ahora)

	got, err := c.VentasDeCliente(context.Background(), cliente, "")
	require.NoError(t, err)
	require.Equal(t, domain.PermisoCrear, identity.ultimoPermiso)
	require.Equal(t, "Mariana Quintero Salas", got.Cliente.Nombre)
	require.Equal(t, cliente, bandeja.abiertosClienteID)
	require.Zero(t, bandeja.calls, "ya no pagina la bandeja para buscar folios abiertos")
	require.ElementsMatch(t, []uuid.UUID{abierto.ID(), segundo.ID(), sinVenta.ID(), piso.ID()}, bandeja.eventosIDs,
		"los eventos de todos los folios en una sola consulta")
	require.Len(t, got.Ventas, 2)

	nueva := got.Ventas[0]
	require.Equal(t, 9001, nueva.Venta.VentaID)
	require.Equal(t, time.Date(2027, 3, 14, 0, 0, 0, 0, time.UTC), nueva.VigenciaHasta)
	require.True(t, nueva.Vigente)
	require.Equal(t, domain.EstadoCuentaSaldoPendiente, nueva.EstadoCuenta)
	require.NotNil(t, nueva.GarantiaAbierta)
	require.Equal(t, abierto.ID(), nueva.GarantiaAbierta.ID, "el más antiguo de la venta")
	require.Equal(t, domain.ResumenCobrador{
		Estado: domain.GrupoAppPorEntregar, Paso: 4, PasosTotal: 5, Etiqueta: "Listo para entregar",
		Desde: listo, DiasEnFase: 2, Tono: domain.TonoCobradorLista, TeToca: domain.TeTocaEntregar,
	}, nueva.GarantiaAbierta.Resumen)

	vieja := got.Ventas[1]
	require.False(t, vieja.Vigente, "2 ago 2025 venció el 2 ago 2026")
	require.Equal(t, domain.EstadoCuentaLiquidada, vieja.EstadoCuenta)
	require.Nil(t, vieja.GarantiaAbierta)

	require.Len(t, got.PorVincular, 1, "el de piso no es por vincular")
	require.Equal(t, sinVenta.ID(), got.PorVincular[0].ID)
	require.Equal(t, domain.ResumenCobrador{
		Estado: domain.GrupoAppPorRecolectar, Paso: 1, PasosTotal: 5, Etiqueta: "Abierto",
		Desde: sinVenta.CreatedAt(), DiasEnFase: 1, Tono: domain.TonoCobradorTeToca, TeToca: domain.TeTocaRecolectar,
	}, got.PorVincular[0].Resumen)
}

// TestConsultas_VentasDeCliente_SinFolios: with no open folio there is no
// timeline to read, and por vincular is empty, not nil.
func TestConsultas_VentasDeCliente_SinFolios(t *testing.T) {
	t.Parallel()
	bandeja := &fakeConsultaBandejaRepo{}
	c := consultasConVentas(identidadLectora(), bandeja, nuevasVentasFake(), time.Now())
	got, err := c.VentasDeCliente(context.Background(), 77, "")
	require.NoError(t, err)
	require.NotNil(t, got.PorVincular)
	require.Empty(t, got.PorVincular)
	require.Nil(t, bandeja.eventosIDs)

	caido := errors.New("firebird no responde")
	c = consultasConVentas(identidadLectora(), &fakeConsultaBandejaRepo{abiertasErr: caido}, nuevasVentasFake(), time.Now())
	_, err = c.VentasDeCliente(context.Background(), 77, "")
	require.ErrorIs(t, err, caido)
}

// TestConsultas_VentasDeCliente_Errores: unknown client, a failing port, and
// the permission to open folios.
func TestConsultas_VentasDeCliente_Errores(t *testing.T) {
	t.Parallel()
	c := consultasConVentas(identidadLectora(), &fakeConsultaBandejaRepo{}, nuevasVentasFake(), time.Now())
	_, err := c.VentasDeCliente(context.Background(), 404, "")
	require.ErrorIs(t, err, domain.ErrClienteNoEncontrado)

	caido := errors.New("microsip no responde")
	c = consultasConVentas(identidadLectora(), &fakeConsultaBandejaRepo{}, &fakeVentas{err: caido}, time.Now())
	_, err = c.VentasDeCliente(context.Background(), 77, "")
	require.ErrorIs(t, err, caido)

	sinPermiso := &fakeConsultaIdentity{usuario: outbound.Usuario{Nombre: "x"}}
	ventas := nuevasVentasFake()
	c = consultasConVentas(sinPermiso, &fakeConsultaBandejaRepo{}, ventas, time.Now())
	_, err = c.VentasDeCliente(context.Background(), 77, "")
	require.ErrorIs(t, err, domain.ErrPermisoDenegado)
	require.Zero(t, ventas.calls)

	// Con garantias:crear pero sin clientes:leer tampoco: son datos del cliente.
	sinClientes := nuevasVentasFake()
	sinClientes.sinPermiso = true
	c = consultasConVentas(identidadLectora(), &fakeConsultaBandejaRepo{}, sinClientes, time.Now())
	_, err = c.VentasDeCliente(context.Background(), 77, "")
	require.ErrorIs(t, err, domain.ErrPermisoDenegado)
	require.Zero(t, sinClientes.calls)
}

// folioClienteConArticulo is a cliente folio of clienteID (sale optional) with
// one original article in etapa, created at creado.
func folioClienteConArticulo(estado domain.EstadoFolio, clienteID int, ventaID *int, etapa domain.Etapa, creado time.Time) *domain.Garantia {
	id := uuid.New()
	art := domain.HydrateArticulo(domain.HydrateArticuloParams{
		ID: uuid.New(), GarantiaID: id, Rol: domain.RolArticuloOriginal, Description: "Lavadora 19 kg",
		Etapa: etapa, Ubicacion: domain.UbicacionDomicilioCliente, CreatedAt: creado, UpdatedAt: creado,
	})
	return domain.HydrateGarantia(domain.HydrateGarantiaParams{
		ID: id, Folio: domain.Folio("GA-002781"), Origen: domain.OrigenFolioCliente,
		ClienteID: &clienteID, VentaID: ventaID, Estado: estado, Description: "no centrifuga",
		AbiertoPor: "Rubén Ortiz Medina", CreatedAt: creado, UpdatedAt: creado, Articulos: []*domain.Articulo{art},
	})
}

// eventoDe is a folio event of tipo recorded by the device at cuando.
func eventoDe(garantiaID uuid.UUID, tipo domain.TipoEvento, cuando time.Time) *domain.Evento {
	return domain.HydrateEvento(domain.HydrateEventoParams{
		ID: uuid.New(), GarantiaID: garantiaID, Tipo: tipo, Usuario: "Rubén Ortiz Medina",
		CreatedAt: cuando, DeviceCreatedAt: cuando, ClaveIdempotencia: uuid.NewString(),
	})
}
