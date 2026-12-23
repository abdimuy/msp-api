package domain_test

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// comandoFolio is one folio command of the vocabulary, run on a fresh folio
// with a request body the command accepts (motivo, actor with GPS and a valid
// key), so a rejection can only come from a state rule.
type comandoFolio struct {
	accion domain.Accion
	llamar func(g *domain.Garantia) error
}

func comandosFolio() []comandoFolio {
	return []comandoFolio{
		{domain.AccionAgregarArticulo, func(g *domain.Garantia) error {
			return g.AgregarArticulo(domain.AgregarArticuloParams{Clave: "SILLA-01", Description: "silla"}, actor("juan"), fixed)
		}},
		{domain.AccionVincularVenta, func(g *domain.Garantia) error {
			return g.VincularVenta(domain.VincularVentaParams{
				VentaID: 9001, VentaFolio: "S00118233",
				EstadoCuenta: domain.EstadoCuentaLiquidada, VigenciaHasta: fixed.AddDate(1, 0, 0),
			}, actor("juan"), fixed)
		}},
		{domain.AccionIniciarProceso, func(g *domain.Garantia) error {
			return g.IniciarProceso(actor("juan"), fixed)
		}},
		{domain.AccionMarcarListoEntrega, func(g *domain.Garantia) error {
			return g.MarcarListoEntrega(actor("juan"), fixed)
		}},
		{domain.AccionEntregar, func(g *domain.Garantia) error {
			return g.Entregar("", actorEntrega("juan"), fixed)
		}},
		{domain.AccionCerrar, func(g *domain.Garantia) error {
			// No points: the audit is sin_ubicacion, which never demands a
			// justification, so only the state rule can refuse.
			return g.Cerrar(nil, nil, "", actor("juan"), fixed)
		}},
		{domain.AccionCancelar, func(g *domain.Garantia) error {
			return g.Cancelar("el cliente desistió", actor("juan"), fixed)
		}},
	}
}

func accionesFolioListadas(g *domain.Garantia) []domain.Accion {
	out := []domain.Accion{}
	for _, a := range domain.AccionesDisponiblesFolio(g) {
		out = append(out, a.Accion)
	}
	return out
}

// articulosDePrueba are the article sets the property walks: none, one article
// in every stage × location, and a two-article mix (original in standby plus
// its replacement in each stage), a superset of the reachable shapes.
func articulosDePrueba() [][]articuloHidratado {
	sets := [][]articuloHidratado{nil}
	for _, etapa := range domain.Etapas() {
		for _, u := range domain.Ubicaciones() {
			sets = append(sets, []articuloHidratado{{etapa: etapa, ubicacion: u}})
		}
		sets = append(sets, []articuloHidratado{
			{etapa: domain.EtapaStandby, ubicacion: domain.UbicacionAlmacenRevision},
			{rol: domain.RolArticuloReemplazo, etapa: etapa, ubicacion: domain.UbicacionAlmacenRevision},
		})
	}
	return sets
}

func describirArticulos(arts []articuloHidratado) string {
	if len(arts) == 0 {
		return "sin_articulos"
	}
	partes := make([]string, 0, len(arts))
	for _, a := range arts {
		partes = append(partes, string(a.etapa)+"@"+string(a.ubicacion))
	}
	return strings.Join(partes, "+")
}

// TestAccionesDisponiblesFolio_CoincidenConLosComandos is the property behind
// the folio's acciones_disponibles: for every folio state × origin × article
// set, an action is listed if and only if its command, run on a fresh copy of
// the same folio, returns nil.
func TestAccionesDisponiblesFolio_CoincidenConLosComandos(t *testing.T) {
	t.Parallel()
	for _, estado := range domain.EstadosFolio() {
		for _, origen := range []domain.OrigenFolio{domain.OrigenFolioCliente, domain.OrigenFolioPiso} {
			for _, sinVenta := range []bool{false, true} {
				t.Run(estado.String()+"_"+origen.String()+"_"+nombreVenta(sinVenta), func(t *testing.T) {
					t.Parallel()
					hidratar := func(arts []articuloHidratado) *domain.Garantia {
						venta := ventaDeFixture(origen)
						if sinVenta {
							venta = nil
						}
						g, _ := hidratarFolioConVenta(t, origen, estado, venta, arts...)
						return g
					}
					aceptadas, rechazadas := 0, 0
					for _, arts := range articulosDePrueba() {
						nombre := fmt.Sprintf("%s/%s/%s", estado, origen, describirArticulos(arts))
						g := hidratar(arts)
						acciones := domain.AccionesDisponiblesFolio(g)
						if acciones == nil {
							t.Fatalf("%s: AccionesDisponiblesFolio devolvió nil, want []", nombre)
						}
						listadas := map[domain.Accion]bool{}
						for _, a := range acciones {
							if !slices.Contains(domain.AccionesDeFolio(), a.Accion) {
								t.Errorf("%s: %q fuera del vocabulario", nombre, a.Accion)
							}
							if a.Etiqueta == "" || a.EtapaDestino != nil {
								t.Errorf("%s: %q con forma inválida: %+v", nombre, a.Accion, a)
							}
							if listadas[a.Accion] {
								t.Errorf("%s: %q repetida", nombre, a.Accion)
							}
							listadas[a.Accion] = true
						}
						for _, c := range comandosFolio() {
							g := hidratar(arts)
							err := c.llamar(g)
							switch {
							case listadas[c.accion] && err != nil:
								t.Errorf("%s: %q listada pero el comando la rechaza: %v", nombre, c.accion, err)
							case !listadas[c.accion] && err == nil:
								t.Errorf("%s: %q no listada pero el comando la acepta", nombre, c.accion)
							}
							if err == nil {
								aceptadas++
							} else {
								rechazadas++
							}
						}
					}
					if aceptadas+rechazadas == 0 {
						t.Fatal("control positivo: no se corrió ningún comando")
					}
				})
			}
		}
	}
}

func nombreVenta(sinVenta bool) string {
	if sinVenta {
		return "sin_venta"
	}
	return "con_venta"
}

// TestAccionesDisponiblesFolio_VocabularioCubiertoPorLaPrueba: the property
// drives exactly the vocabulary, so a new folio action cannot escape it.
func TestAccionesDisponiblesFolio_VocabularioCubiertoPorLaPrueba(t *testing.T) {
	t.Parallel()
	cubiertas := make([]domain.Accion, 0, len(comandosFolio()))
	for _, c := range comandosFolio() {
		cubiertas = append(cubiertas, c.accion)
	}
	if !slices.Equal(cubiertas, domain.AccionesDeFolio()) {
		t.Fatalf("la prueba cubre %v, el vocabulario es %v", cubiertas, domain.AccionesDeFolio())
	}
}

// TestAccionesDisponiblesFolio_Casos pins each action in a state that allows
// it and one that refuses it, including the cases the desktop hit.
func TestAccionesDisponiblesFolio_Casos(t *testing.T) {
	t.Parallel()
	en := func(etapa domain.Etapa, u domain.Ubicacion) articuloHidratado {
		return articuloHidratado{etapa: etapa, ubicacion: u}
	}
	reemplazo := func(etapa domain.Etapa) articuloHidratado {
		return articuloHidratado{rol: domain.RolArticuloReemplazo, etapa: etapa, ubicacion: domain.UbicacionAlmacenRevision}
	}
	casos := []struct {
		nombre string
		origen domain.OrigenFolio
		estado domain.EstadoFolio
		arts   []articuloHidratado
		want   []domain.Accion
	}{
		{
			// Folio sin artículos: no se puede iniciar, sí agregar y cancelar.
			nombre: "abierto_sin_articulos", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioAbierto,
			want: []domain.Accion{domain.AccionAgregarArticulo, domain.AccionCancelar},
		},
		{
			nombre: "en_proceso_sin_articulos", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEnProceso,
			want: []domain.Accion{domain.AccionAgregarArticulo, domain.AccionMarcarListoEntrega, domain.AccionCancelar},
		},
		{
			nombre: "abierto_con_articulo", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioAbierto,
			arts: []articuloHidratado{en(domain.EtapaRegistrado, domain.UbicacionDomicilioCliente)},
			want: []domain.Accion{domain.AccionAgregarArticulo, domain.AccionIniciarProceso, domain.AccionCancelar},
		},
		{
			// El caso medido: tras no_devuelto el original queda en standby y
			// MarcarListoEntrega lo acepta (standby cuenta como listo).
			nombre: "en_proceso_standby", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEnProceso,
			arts: []articuloHidratado{en(domain.EtapaStandby, domain.UbicacionAlmacenRevision)},
			want: []domain.Accion{domain.AccionAgregarArticulo, domain.AccionMarcarListoEntrega, domain.AccionCancelar},
		},
		{
			// Tras un cambio físico: original en standby y reemplazo listo.
			nombre: "en_proceso_cambio_fisico", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEnProceso,
			arts: []articuloHidratado{en(domain.EtapaStandby, domain.UbicacionAlmacenRevision), reemplazo(domain.EtapaListoEntrega)},
			want: []domain.Accion{domain.AccionAgregarArticulo, domain.AccionMarcarListoEntrega, domain.AccionCancelar},
		},
		{
			nombre: "en_proceso_articulo_en_taller", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEnProceso,
			arts: []articuloHidratado{en(domain.EtapaEnTaller, domain.UbicacionTaller)},
			want: []domain.Accion{domain.AccionAgregarArticulo, domain.AccionCancelar},
		},
		{
			nombre: "en_proceso_articulo_en_proveedor", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEnProceso,
			arts: []articuloHidratado{en(domain.EtapaEnviadoProveedor, domain.UbicacionProveedor)},
			want: []domain.Accion{domain.AccionAgregarArticulo},
		},
		{
			nombre: "en_proceso_articulo_en_transito", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEnProceso,
			arts: []articuloHidratado{en(domain.EtapaRecolectado, domain.UbicacionEnTransito)},
			want: []domain.Accion{domain.AccionAgregarArticulo},
		},
		{
			nombre: "abierto_articulo_en_proveedor", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioAbierto,
			arts: []articuloHidratado{en(domain.EtapaRegistrado, domain.UbicacionProveedor)},
			want: []domain.Accion{domain.AccionAgregarArticulo, domain.AccionIniciarProceso},
		},
		{
			nombre: "en_proceso_piso_listo_sin_reingresar", origen: domain.OrigenFolioPiso, estado: domain.EstadoFolioEnProceso,
			arts: []articuloHidratado{en(domain.EtapaListoEntrega, domain.UbicacionAlmacenRevision)},
			want: []domain.Accion{domain.AccionAgregarArticulo, domain.AccionCancelar},
		},
		{
			// listo_entrega: se entrega, ya no se cancela ni se agregan artículos.
			nombre: "listo_entrega_cliente", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioListoEntrega,
			arts: []articuloHidratado{en(domain.EtapaListoEntrega, domain.UbicacionAlmacenRevision)},
			want: []domain.Accion{domain.AccionEntregar},
		},
		{
			nombre: "listo_entrega_piso_sin_reingresar", origen: domain.OrigenFolioPiso, estado: domain.EstadoFolioListoEntrega,
			arts: []articuloHidratado{en(domain.EtapaListoEntrega, domain.UbicacionAlmacenRevision)},
			want: []domain.Accion{},
		},
		{
			// Un folio de piso no se entrega: se cierra desde listo_entrega.
			nombre: "listo_entrega_piso_reingresado", origen: domain.OrigenFolioPiso, estado: domain.EstadoFolioListoEntrega,
			arts: []articuloHidratado{en(domain.EtapaReingresadoInventario, domain.UbicacionAlmacenRevision)},
			want: []domain.Accion{domain.AccionCerrar},
		},
		{
			nombre: "entregado", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioEntregado,
			arts: []articuloHidratado{en(domain.EtapaEntregado, domain.UbicacionEntregado)},
			want: []domain.Accion{domain.AccionCerrar},
		},
		{
			nombre: "cerrado_con_standby", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioCerrado,
			arts: []articuloHidratado{en(domain.EtapaStandby, domain.UbicacionAlmacenRevision)},
			want: []domain.Accion{},
		},
		{
			nombre: "cancelado", origen: domain.OrigenFolioCliente, estado: domain.EstadoFolioCancelado,
			arts: []articuloHidratado{en(domain.EtapaEnRevision, domain.UbicacionAlmacenRevision)},
			want: []domain.Accion{},
		},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			t.Parallel()
			g, _ := hidratarFolioCon(t, tc.origen, tc.estado, tc.arts...)
			if got := accionesFolioListadas(g); !slices.Equal(got, tc.want) {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

// TestAccionesDisponiblesFolio_StandbyDifiereDeSiguientePaso pins the bug the
// desktop hit: with the original in standby, siguiente_paso still suggests
// registrar_desenlace (a suggestion), while marcar_listo_entrega is allowed and
// listed, and the command does accept it.
func TestAccionesDisponiblesFolio_StandbyDifiereDeSiguientePaso(t *testing.T) {
	t.Parallel()
	g, _ := hidratarFolioCon(t, domain.OrigenFolioCliente, domain.EstadoFolioEnProceso,
		articuloHidratado{etapa: domain.EtapaStandby, ubicacion: domain.UbicacionAlmacenRevision})

	paso, ok := domain.SiguientePasoFolio(g)
	if !ok || paso.Accion != domain.AccionRegistrarDesenlace {
		t.Fatalf("siguiente_paso = %+v (%v), want registrar_desenlace", paso, ok)
	}
	if !slices.Contains(accionesFolioListadas(g), domain.AccionMarcarListoEntrega) {
		t.Fatal("marcar_listo_entrega no listada con el artículo en standby")
	}
	if err := g.MarcarListoEntrega(actor("juan"), fixed); err != nil {
		t.Fatalf("control positivo: el comando debía aceptarlo: %v", err)
	}
}

// TestAccionesDisponiblesFolio_CancelarIgnoraMotivo: the listing covers state
// rules only. A folio that lists cancelar still needs a reason, and an empty
// one is refused by the command as before.
func TestAccionesDisponiblesFolio_CancelarIgnoraMotivo(t *testing.T) {
	t.Parallel()
	g, _ := hidratarFolioCon(t, domain.OrigenFolioCliente, domain.EstadoFolioEnProceso,
		articuloHidratado{etapa: domain.EtapaEnTaller, ubicacion: domain.UbicacionTaller})
	if !slices.Contains(accionesFolioListadas(g), domain.AccionCancelar) {
		t.Fatal("cancelar no listada")
	}
	if err := g.Cancelar("  ", actor("juan"), fixed); err == nil {
		t.Fatal("el motivo vacío debía rechazarse")
	}
}

// TestAccionesDisponiblesFolio_EtiquetasComoSiguientePaso: an action that is
// also a folio next step carries the same label in both places.
func TestAccionesDisponiblesFolio_EtiquetasComoSiguientePaso(t *testing.T) {
	t.Parallel()
	comparados := 0
	for _, estado := range domain.EstadosFolio() {
		for _, arts := range [][]articuloHidratado{nil, {{etapa: domain.EtapaEntregado, ubicacion: domain.UbicacionEntregado}}} {
			g, _ := hidratarFolioCon(t, domain.OrigenFolioCliente, estado, arts...)
			paso, ok := domain.SiguientePasoFolio(g)
			if !ok {
				continue
			}
			for _, a := range domain.AccionesDisponiblesFolio(g) {
				if a.Accion != paso.Accion {
					continue
				}
				if a.Etiqueta != paso.Etiqueta {
					t.Errorf("%s: %q etiqueta %q, siguiente_paso %q", estado, a.Accion, a.Etiqueta, paso.Etiqueta)
				}
				comparados++
			}
		}
	}
	if comparados < 4 {
		t.Fatalf("control positivo: sólo se compararon %d etiquetas", comparados)
	}
}
