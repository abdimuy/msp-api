package domain_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// Recolectar en domicilio: the cobrador opens a cliente warranty at the
// client's home and takes the article right then. The server offers
// avanzar_articulo -> recolectado on the registrado article and the command
// walks, in one call, what the office used to run as three steps.

func folioClienteRegistrado(t *testing.T, estado domain.EstadoFolio) (*domain.Garantia, *domain.Articulo) {
	t.Helper()
	return hidratarFolio(t, hidratarParams{
		origen: domain.OrigenFolioCliente, estado: estado,
		etapa: domain.EtapaRegistrado, ubicacion: domain.UbicacionDomicilioCliente,
	})
}

// actorCobrador is the field actor: device time and the GPS of the home.
func actorCobrador() domain.ActorParams {
	a := actor("cobrador")
	lat, lon := 19.427, -99.17
	a.GPSLat, a.GPSLon = &lat, &lon
	return a
}

func eventosPendientes(g *domain.Garantia) []*domain.Evento {
	return slices.Collect(g.EventosPendientes())
}

func destinosListados(g *domain.Garantia, a *domain.Articulo) []domain.Etapa {
	out := []domain.Etapa{}
	for _, ad := range domain.AccionesDisponibles(g, a) {
		if ad.Accion == domain.AccionAvanzarArticulo {
			out = append(out, *ad.EtapaDestino)
		}
	}
	return out
}

func etapaPtr(p *domain.Etapa) string {
	if p == nil {
		return "nil"
	}
	return p.String()
}

func ubicPtr(p *domain.Ubicacion) string {
	if p == nil {
		return "nil"
	}
	return p.String()
}

func TestRecolectarEnDomicilio_FolioAbierto(t *testing.T) {
	t.Parallel()
	g, a := folioClienteRegistrado(t, domain.EstadoFolioAbierto)

	if got, want := accionesTexto(domain.AccionesDisponibles(g, a)), []string{"avanzar_articulo:recolectado:Recolectar"}; !slices.Equal(got, want) {
		t.Fatalf("acciones del artículo = %v, want %v", got, want)
	}
	// The folio keeps its own buttons: iniciar_proceso is still offered.
	if !slices.ContainsFunc(domain.AccionesDisponiblesFolio(g), func(ad domain.AccionDisponible) bool {
		return ad.Accion == domain.AccionIniciarProceso
	}) {
		t.Fatal("iniciar_proceso dejó de listarse en el folio abierto")
	}

	act := actorCobrador()
	if err := g.AvanzarArticulo(a.ID(), domain.EtapaRecolectado, act, fixed); err != nil {
		t.Fatalf("AvanzarArticulo(-> recolectado) en folio abierto: %v", err)
	}
	if g.Estado() != domain.EstadoFolioEnProceso {
		t.Fatalf("estado del folio = %q, want en_proceso", g.Estado())
	}
	if a.Etapa() != domain.EtapaRecolectado || a.Ubicacion() != domain.UbicacionEnTransito {
		t.Fatalf("artículo = %q/%q, want recolectado/en_transito", a.Etapa(), a.Ubicacion())
	}

	evs := eventosPendientes(g)
	type fila struct{ tipo, art, desde, hasta, ubicDesde, ubicHasta string }
	got := make([]fila, 0, len(evs))
	for _, e := range evs {
		art := "folio"
		if e.ArticuloRef() != nil {
			art = "articulo"
		}
		got = append(got, fila{e.Tipo().String(), art, etapaPtr(e.EtapaDesde()), etapaPtr(e.EtapaHasta()), ubicPtr(e.UbicacionDesde()), ubicPtr(e.UbicacionHasta())})
	}
	want := []fila{
		{"folio_en_proceso", "folio", "nil", "nil", "nil", "nil"},
		{"etapa_avanzada", "articulo", "registrado", "pendiente_recoleccion", "nil", "nil"},
		{"etapa_avanzada", "articulo", "pendiente_recoleccion", "recolectado", "domicilio_cliente", "en_transito"},
	}
	if !slices.Equal(got, want) {
		t.Fatalf("eventos =\n%v\nwant\n%v", got, want)
	}

	claves := map[string]bool{}
	for i, e := range evs {
		if e.Usuario() != "cobrador" || !e.DeviceCreatedAt().Equal(act.DeviceCreatedAt) || !e.CreatedAt().Equal(fixed) {
			t.Errorf("evento %d: usuario %q device %v created %v", i, e.Usuario(), e.DeviceCreatedAt(), e.CreatedAt())
		}
		if e.GPSLat() == nil || *e.GPSLat() != *act.GPSLat || e.GPSLon() == nil || *e.GPSLon() != *act.GPSLon {
			t.Errorf("evento %d sin el GPS del domicilio", i)
		}
		if e.ArticuloRef() != nil && *e.ArticuloRef() != a.ID() {
			t.Errorf("evento %d apunta a otro artículo", i)
		}
		claves[e.ClaveIdempotencia()] = true
	}
	if len(claves) != len(evs) {
		t.Fatalf("claves repetidas entre eventos: %v (CLAVE_IDEMPOTENCIA es UNIQUE)", claves)
	}
	// The command key goes on the first article hop, the row a replay finds.
	if evs[1].ClaveIdempotencia() != act.ClaveIdempotencia {
		t.Fatalf("clave del primer salto = %q, want la del comando %q", evs[1].ClaveIdempotencia(), act.ClaveIdempotencia)
	}
}

// TestRecolectarEnDomicilio_EventosComoLosPasosSeparados: the timeline of the
// single command reads the same as IniciarProceso + two AvanzarArticulo.
func TestRecolectarEnDomicilio_EventosComoLosPasosSeparados(t *testing.T) {
	t.Parallel()
	resumen := func(g *domain.Garantia) []string {
		out := []string{}
		for _, e := range eventosPendientes(g) {
			out = append(out, e.Tipo().String()+":"+etapaPtr(e.EtapaDesde())+">"+etapaPtr(e.EtapaHasta())+":"+ubicPtr(e.UbicacionDesde())+">"+ubicPtr(e.UbicacionHasta()))
		}
		return out
	}
	junto, a1 := folioClienteRegistrado(t, domain.EstadoFolioAbierto)
	if err := junto.AvanzarArticulo(a1.ID(), domain.EtapaRecolectado, actor("juan"), fixed); err != nil {
		t.Fatal(err)
	}
	separado, a2 := folioClienteRegistrado(t, domain.EstadoFolioAbierto)
	if err := separado.IniciarProceso(actor("juan"), fixed); err != nil {
		t.Fatal(err)
	}
	for _, hasta := range []domain.Etapa{domain.EtapaPendienteRecoleccion, domain.EtapaRecolectado} {
		if err := separado.AvanzarArticulo(a2.ID(), hasta, actor("juan"), fixed); err != nil {
			t.Fatal(err)
		}
	}
	if got, want := resumen(junto), resumen(separado); !slices.Equal(got, want) {
		t.Fatalf("un comando = %v\npasos separados = %v", got, want)
	}
	if junto.Estado() != separado.Estado() || a1.Etapa() != a2.Etapa() || a1.Ubicacion() != a2.Ubicacion() {
		t.Fatal("el estado final difiere de los pasos separados")
	}
}

func TestRecolectarEnDomicilio_FolioEnProceso(t *testing.T) {
	t.Parallel()
	g, a := folioClienteRegistrado(t, domain.EstadoFolioEnProceso)
	if got, want := destinosListados(g, a), []domain.Etapa{domain.EtapaPendienteRecoleccion, domain.EtapaRecolectado}; !slices.Equal(got, want) {
		t.Fatalf("destinos = %v, want %v", got, want)
	}
	if err := g.AvanzarArticulo(a.ID(), domain.EtapaRecolectado, actor("juan"), fixed); err != nil {
		t.Fatal(err)
	}
	if g.Estado() != domain.EstadoFolioEnProceso || a.Etapa() != domain.EtapaRecolectado {
		t.Fatalf("folio %q artículo %q", g.Estado(), a.Etapa())
	}
	evs := eventosPendientes(g)
	if len(evs) != 2 {
		t.Fatalf("eventos = %d, want 2 (sin folio_en_proceso)", len(evs))
	}
	for _, e := range evs {
		if e.Tipo() != domain.TipoEventoEtapaAvanzada {
			t.Fatalf("evento %q, want etapa_avanzada", e.Tipo())
		}
	}
}

// TestRecolectarEnDomicilio_PendienteRecoleccionSigueIgual: the last hop on its
// own works as before, and still only once the process started.
func TestRecolectarEnDomicilio_PendienteRecoleccionSigueIgual(t *testing.T) {
	t.Parallel()
	g, a := hidratarFolio(t, hidratarParams{
		origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEnProceso,
		etapa: domain.EtapaPendienteRecoleccion, ubicacion: domain.UbicacionDomicilioCliente,
	})
	if got := destinosListados(g, a); !slices.Equal(got, []domain.Etapa{domain.EtapaRecolectado}) {
		t.Fatalf("destinos = %v", got)
	}
	if err := g.AvanzarArticulo(a.ID(), domain.EtapaRecolectado, actor("juan"), fixed); err != nil {
		t.Fatal(err)
	}
	if countPending(g) != 1 || a.Etapa() != domain.EtapaRecolectado {
		t.Fatalf("eventos %d etapa %q", countPending(g), a.Etapa())
	}

	g, a = hidratarFolio(t, hidratarParams{
		origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioAbierto,
		etapa: domain.EtapaPendienteRecoleccion, ubicacion: domain.UbicacionDomicilioCliente,
	})
	if got := destinosListados(g, a); len(got) != 0 {
		t.Fatalf("folio abierto, pendiente_recoleccion: destinos = %v, want []", got)
	}
	if err := g.AvanzarArticulo(a.ID(), domain.EtapaRecolectado, actor("juan"), fixed); !errors.Is(err, domain.ErrFolioNoAdmiteOperacion) {
		t.Fatalf("err = %v, want ErrFolioNoAdmiteOperacion", err)
	}
}

// TestRecolectarEnDomicilio_NoAplica covers the folios that keep the old rule:
// piso (no pickup at a home) and every state other than abierto/en_proceso.
func TestRecolectarEnDomicilio_NoAplica(t *testing.T) {
	t.Parallel()
	cases := []struct {
		origen domain.OrigenFolio
		estado domain.EstadoFolio
	}{
		{domain.OrigenFolioPiso, domain.EstadoFolioAbierto},
		{domain.OrigenFolioPiso, domain.EstadoFolioEnProceso},
		{domain.OrigenFolioCliente, domain.EstadoFolioListoEntrega},
		{domain.OrigenFolioCliente, domain.EstadoFolioEntregado},
		{domain.OrigenFolioCliente, domain.EstadoFolioCerrado},
		{domain.OrigenFolioCliente, domain.EstadoFolioCancelado},
	}
	for _, tc := range cases {
		t.Run(tc.origen.String()+"_"+tc.estado.String(), func(t *testing.T) {
			t.Parallel()
			g, a := hidratarFolio(t, hidratarParams{origen: tc.origen, estado: tc.estado, etapa: domain.EtapaRegistrado})
			if slices.Contains(destinosListados(g, a), domain.EtapaRecolectado) {
				t.Fatal("recolectado listado")
			}
			if err := g.AvanzarArticulo(a.ID(), domain.EtapaRecolectado, actor("juan"), fixed); err == nil {
				t.Fatal("el comando aceptó registrado -> recolectado")
			}
			if g.Estado() != tc.estado || a.Etapa() != domain.EtapaRegistrado || countPending(g) != 0 {
				t.Fatalf("el rechazo cambió algo: folio %q artículo %q eventos %d", g.Estado(), a.Etapa(), countPending(g))
			}
		})
	}
}

// TestRecolectarEnDomicilio_RechazoNoTocaNada: an event that cannot be built
// (half a GPS pair) refuses the command before the folio starts the process.
func TestRecolectarEnDomicilio_RechazoNoTocaNada(t *testing.T) {
	t.Parallel()
	g, a := folioClienteRegistrado(t, domain.EstadoFolioAbierto)
	act := actor("juan")
	lat := 19.4
	act.GPSLat = &lat
	if err := g.AvanzarArticulo(a.ID(), domain.EtapaRecolectado, act, fixed); err == nil {
		t.Fatal("control positivo: medio par de GPS debía rechazarse")
	}
	if g.Estado() != domain.EstadoFolioAbierto || a.Etapa() != domain.EtapaRegistrado || countPending(g) != 0 {
		t.Fatalf("el rechazo cambió algo: folio %q artículo %q eventos %d", g.Estado(), a.Etapa(), countPending(g))
	}
}

// TestRecolectarEnDomicilio_RechazoAMedioCaminoNoTocaNada: with an invalid
// idempotency key the folio_en_proceso event (derived key, always a valid
// UUID) builds fine and the first article hop fails. The folio must stay
// abierto with nothing queued: every event is built before anything mutates.
func TestRecolectarEnDomicilio_RechazoAMedioCaminoNoTocaNada(t *testing.T) {
	t.Parallel()
	g, a := folioClienteRegistrado(t, domain.EstadoFolioAbierto)
	act := actor("juan")
	act.ClaveIdempotencia = "no-es-uuid"
	if err := g.AvanzarArticulo(a.ID(), domain.EtapaRecolectado, act, fixed); err == nil {
		t.Fatal("control positivo: una clave inválida debía rechazarse en el primer salto")
	}
	if g.Estado() != domain.EstadoFolioAbierto || a.Etapa() != domain.EtapaRegistrado || countPending(g) != 0 {
		t.Fatalf("el rechazo cambió algo: folio %q artículo %q eventos %d", g.Estado(), a.Etapa(), countPending(g))
	}
}
