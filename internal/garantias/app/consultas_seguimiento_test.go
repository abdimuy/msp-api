package app_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
)

type relojConsulta struct{ t time.Time }

func (r relojConsulta) Now() time.Time { return r.t }

func identidadLectora() *fakeConsultaIdentity {
	return &fakeConsultaIdentity{
		usuario:   outbound.Usuario{ID: "u-7", Nombre: "Rubén Ortiz Medina"},
		permitido: true,
	}
}

// folioHidratado rebuilds a folio in estado with one article per stage.
func folioHidratado(estado domain.EstadoFolio, origen domain.OrigenFolio, creado time.Time, etapas ...domain.Etapa) *domain.Garantia {
	id := uuid.New()
	arts := make([]*domain.Articulo, 0, len(etapas))
	for _, e := range etapas {
		arts = append(arts, domain.HydrateArticulo(domain.HydrateArticuloParams{
			ID: uuid.New(), GarantiaID: id, Rol: domain.RolArticuloOriginal, Description: "Comedor Lyon 6 sillas",
			Etapa: e, Ubicacion: domain.UbicacionAlmacenRevision, CreatedAt: creado, UpdatedAt: creado,
		}))
	}
	return domain.HydrateGarantia(domain.HydrateGarantiaParams{
		ID: id, Folio: domain.Folio("GA-002801"), Origen: origen, VentaID: ventaDeFixture(origen), Estado: estado,
		Description: "pata floja", AbiertoPor: "Rubén Ortiz Medina", CreatedAt: creado, UpdatedAt: creado, Articulos: arts,
	})
}

// TestConsultas_Bandeja_MiosFiltraPorQuienAbrio: "Mis folios" filters by the
// authenticated user's name, never by a value from the request.
func TestConsultas_Bandeja_MiosFiltraPorQuienAbrio(t *testing.T) {
	t.Parallel()
	bandeja := &fakeConsultaBandejaRepo{}
	c := app.NewConsultas(app.ConsultasDeps{Bandeja: bandeja, Identity: identidadLectora()})

	_, err := c.Bandeja(context.Background(), app.BandejaQuery{FiltrosBandeja: app.FiltrosBandeja{Mios: true}})
	require.NoError(t, err)
	require.NotNil(t, bandeja.filtros.AbiertoPor)
	require.Equal(t, "Rubén Ortiz Medina", *bandeja.filtros.AbiertoPor)

	_, err = c.Bandeja(context.Background(), app.BandejaQuery{})
	require.NoError(t, err)
	require.Nil(t, bandeja.filtros.AbiertoPor)
	require.Nil(t, bandeja.filtros.IDs)
}

// TestConsultas_Bandeja_VistaPasaSusIDs: the view is resolved in Go from the
// summary and reaches the list as an IDs filter; an empty view is an empty
// (non-nil) list, so the list matches nothing instead of everything.
func TestConsultas_Bandeja_VistaPasaSusIDs(t *testing.T) {
	t.Parallel()
	enRevision := uuid.New()
	bandeja := &fakeConsultaBandejaRepo{resumen: []outbound.FolioResumido{
		{ID: enRevision, ResumenFolio: domain.ResumenFolio{Estado: domain.EstadoFolioEnProceso, Etapas: []domain.Etapa{domain.EtapaEnRevision}}},
		{ID: uuid.New(), ResumenFolio: domain.ResumenFolio{Estado: domain.EstadoFolioEntregado}},
	}}
	c := app.NewConsultas(app.ConsultasDeps{Bandeja: bandeja, Identity: identidadLectora()})

	vista := domain.VistaEnRevision
	_, err := c.Bandeja(context.Background(), app.BandejaQuery{Vista: &vista})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{enRevision}, bandeja.filtros.IDs)

	vista = domain.VistaProveedorTaller
	_, err = c.Bandeja(context.Background(), app.BandejaQuery{Vista: &vista})
	require.NoError(t, err)
	require.NotNil(t, bandeja.filtros.IDs)
	require.Empty(t, bandeja.filtros.IDs)
}

// TestConsultas_Bandeja_Seguimiento: every item carries the seguimiento
// computed with the injected clock and the folio's own events.
func TestConsultas_Bandeja_Seguimiento(t *testing.T) {
	t.Parallel()
	creado := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	g := folioHidratado(domain.EstadoFolioListoEntrega, domain.OrigenFolioCliente, creado, domain.EtapaListoEntrega)
	bandeja := &fakeConsultaBandejaRepo{pagina: outbound.Pagina[*domain.Garantia]{Items: []*domain.Garantia{g}}}
	c := app.NewConsultas(app.ConsultasDeps{
		Bandeja: bandeja, Identity: identidadLectora(),
		Clock: relojConsulta{creado.Add(3 * 24 * time.Hour)},
	})

	pagina, err := c.Bandeja(context.Background(), app.BandejaQuery{})
	require.NoError(t, err)
	require.Equal(t, []uuid.UUID{g.ID()}, bandeja.eventosIDs)
	s := pagina.Items[0].Seguimiento
	require.Equal(t, 3, s.DiasEnFase)
	require.True(t, s.Detenido, "listo_entrega 3 d es el umbral")
	require.Equal(t, domain.AccionEntregar, s.SiguientePaso.Accion)
	require.Equal(t, domain.GrupoAppPorEntregar, s.GrupoApp)
}

// TestConsultas_Contadores counts per view over the summary and totals every
// folio; Mios narrows it to the user's folios.
func TestConsultas_Contadores(t *testing.T) {
	t.Parallel()
	// Resumir ya no trae cerrados ni cancelados; "todas" sale de Contar.
	bandeja := &fakeConsultaBandejaRepo{total: 3, resumen: []outbound.FolioResumido{
		{ID: uuid.New(), ResumenFolio: domain.ResumenFolio{Estado: domain.EstadoFolioListoEntrega}},
		{ID: uuid.New(), ResumenFolio: domain.ResumenFolio{Estado: domain.EstadoFolioListoEntrega}},
	}}
	c := app.NewConsultas(app.ConsultasDeps{Bandeja: bandeja, Identity: identidadLectora()})

	got, err := c.Contadores(context.Background(), app.ContadoresQuery{Mios: true})
	require.NoError(t, err)
	require.Equal(t, 3, got.Todas)
	require.Equal(t, "Rubén Ortiz Medina", *bandeja.contarFiltros.AbiertoPor)
	require.Equal(t, 2, got.Vistas[domain.VistaPorEntregar])
	require.Equal(t, 0, got.Vistas[domain.VistaPorCerrar])
	require.Equal(t, "Rubén Ortiz Medina", *bandeja.filtros.AbiertoPor)

	sinPermiso := &fakeConsultaIdentity{usuario: outbound.Usuario{Nombre: "x"}, permitido: false}
	c = app.NewConsultas(app.ConsultasDeps{Bandeja: bandeja, Identity: sinPermiso})
	_, err = c.Contadores(context.Background(), app.ContadoresQuery{})
	require.ErrorIs(t, err, domain.ErrPermisoDenegado)
}

// TestConsultas_Detalle_AuditoriaPrevia: an entregado folio shows the audit it
// would get on closing — here, a delivery saved without location — and a
// folio before delivery shows none.
func TestConsultas_Detalle_AuditoriaPrevia(t *testing.T) {
	t.Parallel()
	creado := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	g := folioHidratado(domain.EstadoFolioEntregado, domain.OrigenFolioCliente, creado, domain.EtapaEntregado)
	entregado := domain.HydrateEvento(domain.HydrateEventoParams{
		ID: uuid.New(), GarantiaID: g.ID(), Tipo: domain.TipoEventoFolioEntregado, Usuario: "Rubén Ortiz Medina",
		CreatedAt: creado.Add(time.Hour), DeviceCreatedAt: creado.Add(time.Hour),
	})
	garantias := &fakeConsultaGarantiaRepo{garantia: g, eventos: []*domain.Evento{entregado}}
	c := app.NewConsultas(app.ConsultasDeps{
		Garantias: garantias, Imagenes: &fakeConsultaImagenRepo{}, Identity: identidadLectora(),
		Clock: relojConsulta{creado.Add(48 * time.Hour)},
	})

	d, err := c.Detalle(context.Background(), g.ID())
	require.NoError(t, err)
	require.NotNil(t, d.Auditoria)
	require.Equal(t, domain.AuditoriaGPSSinUbicacion, d.Auditoria.Resultado)
	require.False(t, d.Auditoria.RequiereJustificacion)
	require.Equal(t, creado.Add(time.Hour), *d.Auditoria.EntregadoEn)
	require.Len(t, d.Rutas, 1)
	require.Equal(t, domain.AccionCerrar, d.Seguimiento.SiguientePaso.Accion)

	g2 := folioHidratado(domain.EstadoFolioEnProceso, domain.OrigenFolioPiso, creado, domain.EtapaEnRevision)
	garantias.garantia, garantias.eventos = g2, nil
	d, err = c.Detalle(context.Background(), g2.ID())
	require.NoError(t, err)
	require.Nil(t, d.Auditoria)
	require.Equal(t, domain.AccionRegistrarDiagnostico, d.PasosArticulo[g2.ArticulosForRepo()[0].ID()].Accion)
}

// TestConsultas_Detalle_AuditoriaGuardadaAlCerrar: a cerrado folio shows what
// its folio_cerrado recorded, not a recomputation.
func TestConsultas_Detalle_AuditoriaGuardadaAlCerrar(t *testing.T) {
	t.Parallel()
	creado := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	g := folioHidratado(domain.EstadoFolioCerrado, domain.OrigenFolioCliente, creado, domain.EtapaEntregado)
	conDesvio := domain.AuditoriaGPSConDesvio
	distancia := 812.5
	cerrado := domain.HydrateEvento(domain.HydrateEventoParams{
		ID: uuid.New(), GarantiaID: g.ID(), Tipo: domain.TipoEventoFolioCerrado, Usuario: "Rubén Ortiz Medina",
		CreatedAt: creado, DeviceCreatedAt: creado, AuditoriaGPS: &conDesvio, DistanciaEntregaM: &distancia,
	})
	c := app.NewConsultas(app.ConsultasDeps{
		Garantias: &fakeConsultaGarantiaRepo{garantia: g, eventos: []*domain.Evento{cerrado}},
		Imagenes:  &fakeConsultaImagenRepo{}, Identity: identidadLectora(),
	})
	d, err := c.Detalle(context.Background(), g.ID())
	require.NoError(t, err)
	require.Equal(t, domain.AuditoriaGPSConDesvio, d.Auditoria.Resultado)
	require.InDelta(t, 812.5, *d.Auditoria.DistanciaM, 0.001)
	require.False(t, d.Auditoria.RequiereJustificacion)
}

// TestConsultas_Detalle_PisoCerradoSinEntrega: a piso folio closes straight
// from listo_entrega, so its timeline has a folio_cerrado and no
// folio_entregado. The detail shows the stored no_aplica with no delivery date
// and no distance; before closing, the piso folio in listo_entrega shows no
// audit and suggests cerrar.
func TestConsultas_Detalle_PisoCerradoSinEntrega(t *testing.T) {
	t.Parallel()
	creado := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	g := folioHidratado(domain.EstadoFolioCerrado, domain.OrigenFolioPiso, creado, domain.EtapaReingresadoInventario)
	noAplica := domain.AuditoriaGPSNoAplica
	cerrado := domain.HydrateEvento(domain.HydrateEventoParams{
		ID: uuid.New(), GarantiaID: g.ID(), Tipo: domain.TipoEventoFolioCerrado, Usuario: "Rubén Ortiz Medina",
		CreatedAt: creado, DeviceCreatedAt: creado, AuditoriaGPS: &noAplica,
	})
	garantias := &fakeConsultaGarantiaRepo{garantia: g, eventos: []*domain.Evento{cerrado}}
	c := app.NewConsultas(app.ConsultasDeps{
		Garantias: garantias, Imagenes: &fakeConsultaImagenRepo{}, Identity: identidadLectora(),
		Clock: relojConsulta{creado.Add(time.Hour)},
	})
	d, err := c.Detalle(context.Background(), g.ID())
	require.NoError(t, err)
	require.NotNil(t, d.Auditoria)
	require.Equal(t, domain.AuditoriaGPSNoAplica, d.Auditoria.Resultado)
	require.Nil(t, d.Auditoria.EntregadoEn)
	require.Nil(t, d.Auditoria.DistanciaM)
	require.False(t, d.Auditoria.RequiereJustificacion)
	require.Equal(t, domain.GrupoAppTerminado, d.Seguimiento.GrupoApp)

	g2 := folioHidratado(domain.EstadoFolioListoEntrega, domain.OrigenFolioPiso, creado, domain.EtapaReingresadoInventario)
	garantias.garantia, garantias.eventos = g2, nil
	d, err = c.Detalle(context.Background(), g2.ID())
	require.NoError(t, err)
	require.Nil(t, d.Auditoria)
	require.Equal(t, domain.AccionCerrar, d.Seguimiento.SiguientePaso.Accion)
	require.Equal(t, domain.VistaPorCerrar, *d.Seguimiento.Vista)
}

// TestConsultas_Bandeja_MiosNormalizaComoAlGuardar: ABIERTO_POR se guarda
// recortado y en NFC; el filtro de "Mis folios" compara con el mismo texto,
// aunque la identidad llegue con espacios o con acentos descompuestos.
func TestConsultas_Bandeja_MiosNormalizaComoAlGuardar(t *testing.T) {
	t.Parallel()
	bandeja := &fakeConsultaBandejaRepo{}
	identity := &fakeConsultaIdentity{
		usuario:   outbound.Usuario{ID: "u-9", Nombre: "  Rubén Ortiz Medina "},
		permitido: true,
	}
	c := app.NewConsultas(app.ConsultasDeps{Bandeja: bandeja, Identity: identity})

	_, err := c.Bandeja(context.Background(), app.BandejaQuery{FiltrosBandeja: app.FiltrosBandeja{Mios: true}})
	require.NoError(t, err)
	require.Equal(t, "Rubén Ortiz Medina", *bandeja.filtros.AbiertoPor)
}

// TestConsultas_Busqueda: q llega normalizado al repositorio en la bandeja y en
// los contadores; vacío no filtra; demasiado largo es 422 sin tocar la base.
func TestConsultas_Busqueda(t *testing.T) {
	t.Parallel()
	bandeja := &fakeConsultaBandejaRepo{}
	c := app.NewConsultas(app.ConsultasDeps{Bandeja: bandeja, Identity: identidadLectora()})

	_, err := c.Bandeja(context.Background(), app.BandejaQuery{FiltrosBandeja: app.FiltrosBandeja{Q: "  Pérez "}})
	require.NoError(t, err)
	require.Equal(t, "Pérez", *bandeja.filtros.Q)

	_, err = c.Contadores(context.Background(), app.ContadoresQuery{Q: "toscana"})
	require.NoError(t, err)
	require.Equal(t, "toscana", *bandeja.contarFiltros.Q)

	_, err = c.Bandeja(context.Background(), app.BandejaQuery{FiltrosBandeja: app.FiltrosBandeja{Q: "   "}})
	require.NoError(t, err)
	require.Nil(t, bandeja.filtros.Q)

	llamadas := bandeja.calls
	_, err = c.Bandeja(context.Background(), app.BandejaQuery{FiltrosBandeja: app.FiltrosBandeja{Q: strings.Repeat("a", domain.BusquedaMaxRunes+1)}})
	require.ErrorIs(t, err, domain.ErrBusquedaMuyLarga)
	require.Equal(t, llamadas, bandeja.calls)
	_, err = c.Contadores(context.Background(), app.ContadoresQuery{Q: strings.Repeat("a", domain.BusquedaMaxRunes+1)})
	require.ErrorIs(t, err, domain.ErrBusquedaMuyLarga)
}
