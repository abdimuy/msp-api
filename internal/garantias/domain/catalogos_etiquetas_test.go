package domain_test

import (
	"slices"
	"testing"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// Estas pruebas guardan que cada código que un cliente puede ver (en el
// detalle, en la bandeja o en la línea de tiempo) tenga una etiqueta propia en
// el dominio. El escritorio dejaba de pintar bien un valor cada vez que el
// dominio crecía y su mapa a mano no.

// par es un renglón de la tabla código → etiqueta.
type par struct{ codigo, etiqueta string }

// tablaDe proyecta una lista del dominio a su tabla código → etiqueta.
func tablaDe[T interface {
	~string
	Etiqueta() string
}](valores []T) []par {
	out := make([]par, 0, len(valores))
	for _, v := range valores {
		out = append(out, par{string(v), v.Etiqueta()})
	}
	return out
}

// TestEtiquetas_ListasCompletasYValidas: cada lista del catálogo tiene el
// número de valores del diseño, cada valor pasa su Parse, ninguno se repite y
// cada uno tiene etiqueta no vacía y distinta de su código. Un valor nuevo
// sin etiqueta en Etiqueta() regresa su código y pone roja esta prueba.
func TestEtiquetas_ListasCompletasYValidas(t *testing.T) {
	t.Parallel()

	revisarLista(t, "etapas", domain.Etapas(), domain.ParseEtapa, 19)
	revisarLista(t, "ubicaciones", domain.Ubicaciones(), domain.ParseUbicacion, 8)
	revisarLista(t, "estados", domain.EstadosFolio(), domain.ParseEstadoFolio, 6)
	revisarLista(t, "tipos_evento", domain.TiposEvento(), domain.ParseTipoEvento, 19)
	revisarLista(t, "origenes", domain.OrigenesFolio(), domain.ParseOrigenFolio, 2)
	revisarLista(t, "estados_cuenta", domain.EstadosCuenta(), domain.ParseEstadoCuenta, 2)
	revisarLista(t, "roles_articulo", domain.RolesArticulo(), domain.ParseRolArticulo, 2)
	revisarLista(t, "auditorias_gps", domain.AuditoriasGPS(), domain.ParseAuditoriaGPS, 4)
	revisarLista(t, "tipos_imagen", domain.TiposImagen(), domain.ParseTipoImagen, 2)
}

// TestEtiquetas_ListasCoincidenConLasConstantes cruza cada lista del catálogo
// contra las constantes escritas a mano en las pruebas que ya existían: si
// alguien declara una etapa o un tipo de evento y no lo agrega a la lista, el
// catálogo lo pierde y esta prueba lo dice.
func TestEtiquetas_ListasCoincidenConLasConstantes(t *testing.T) {
	t.Parallel()

	if got := domain.Etapas(); !slices.Equal(got, todasLasEtapas()) {
		t.Errorf("Etapas() = %v, want %v", got, todasLasEtapas())
	}
	if got := domain.TiposEvento(); !slices.Equal(got, todosLosTiposEvento()) {
		t.Errorf("TiposEvento() = %v, want %v", got, todosLosTiposEvento())
	}
	if got := domain.OrigenesFolio(); !slices.Equal(got, todosLosOrigenes()) {
		t.Errorf("OrigenesFolio() = %v, want %v", got, todosLosOrigenes())
	}
}

// TestEtiquetas_TablaFija fija cada etiqueta a mano. Es la tabla que lee la
// oficina: cambiar un texto es decisión de negocio, no un efecto colateral.
func TestEtiquetas_TablaFija(t *testing.T) {
	t.Parallel()

	casos := []struct {
		nombre string
		got    []par
		quiero []par
	}{
		{"etapas", tablaDe(domain.Etapas()), []par{
			{"registrado", "Registrado"},
			{"pendiente_recoleccion", "Pendiente de recolección"},
			{"recolectado", "Recolectado"},
			{"en_revision", "En revisión"},
			{"orden_generada", "Orden a proveedor generada"},
			{"enviado_proveedor", "Enviado a proveedor"},
			{"dictamen_recibido", "Dictamen recibido"},
			{"reparado_proveedor", "Reparado por proveedor"},
			{"espera_respuesta_cliente", "Esperando respuesta del cliente"},
			{"en_taller", "En taller"},
			{"reparado_taller", "Reparado en taller"},
			{"cambio_autorizado", "Cambio autorizado"},
			{"listo_entrega", "Listo para entrega"},
			{"entregado", "Entregado"},
			{"reingresado_inventario", "Reingresado a inventario"},
			{"standby", "En espera de destino"},
			{"segunda_mano", "Segunda mano"},
			{"desarmado", "Desarmado"},
			{"merma", "Merma"},
		}},
		{"ubicaciones", tablaDe(domain.Ubicaciones()), []par{
			{"domicilio_cliente", "Domicilio del cliente"},
			{"en_transito", "En tránsito"},
			{"almacen_revision", "Almacén de revisión"},
			{"taller", "Taller"},
			{"proveedor", "Proveedor"},
			{"almacen_segunda_mano", "Almacén de segunda mano"},
			{"entregado", "Entregado al cliente"},
			{"baja", "Dado de baja"},
		}},
		{"estados", tablaDe(domain.EstadosFolio()), []par{
			{"abierto", "Abierto"},
			{"en_proceso", "En proceso"},
			{"listo_entrega", "Listo para entrega"},
			{"entregado", "Entregado"},
			{"cerrado", "Cerrado"},
			{"cancelado", "Cancelado"},
		}},
		{"tipos_evento", tablaDe(domain.TiposEvento()), []par{
			{"folio_abierto", "Folio abierto"},
			{"folio_en_proceso", "Folio en proceso"},
			{"folio_listo_entrega", "Folio listo para entrega"},
			{"articulo_agregado", "Artículo agregado"},
			{"articulo_movido", "Artículo movido"},
			{"etapa_avanzada", "Etapa avanzada"},
			{"diagnostico_registrado", "Diagnóstico registrado"},
			{"dictamen_registrado", "Dictamen registrado"},
			{"cambio_autorizado", "Cambio autorizado"},
			{"desenlace_registrado", "Desenlace registrado"},
			{"devolucion_fallida", "No se pudo devolver"},
			{"folio_entregado", "Folio entregado"},
			{"folio_cerrado", "Folio cerrado"},
			{"folio_cancelado", "Folio cancelado"},
			{"evidencia_adjuntada", "Evidencia adjuntada"},
			{"correccion", "Corrección"},
			{"nota", "Nota"},
			{"entrega_fallida", "No se pudo entregar"},
			{"venta_vinculada", "Venta vinculada"},
		}},
		{"origenes", tablaDe(domain.OrigenesFolio()), []par{
			{"cliente", "Cliente"},
			{"piso", "Piso"},
		}},
		{"estados_cuenta", tablaDe(domain.EstadosCuenta()), []par{
			{"liquidada", "Liquidada"},
			{"saldo_pendiente", "Saldo pendiente"},
		}},
		{"roles_articulo", tablaDe(domain.RolesArticulo()), []par{
			{"original", "Original"},
			{"reemplazo", "Reemplazo"},
		}},
		{"auditorias_gps", tablaDe(domain.AuditoriasGPS()), []par{
			{"sin_desvio", "Sin desvío"},
			{"con_desvio", "Con desvío"},
			{"no_aplica", "No aplica"},
			{"sin_ubicacion", "Sin ubicación"},
		}},
		{"tipos_imagen", tablaDe(domain.TiposImagen()), []par{
			{"evidencia", "Evidencia"},
			{"firma", "Firma"},
		}},
	}

	for _, c := range casos {
		if !slices.Equal(c.got, c.quiero) {
			t.Errorf("%s:\n got   %v\n quiero %v", c.nombre, c.got, c.quiero)
		}
	}
}

// TestEtiquetas_DesconocidoRegresaSuCodigo: un valor que no es del dominio
// (una fila vieja, un error) se pinta con su código, nunca vacío.
func TestEtiquetas_DesconocidoRegresaSuCodigo(t *testing.T) {
	t.Parallel()

	const x = "no_existe"
	got := []string{
		domain.Etapa(x).Etiqueta(),
		domain.Ubicacion(x).Etiqueta(),
		domain.EstadoFolio(x).Etiqueta(),
		domain.TipoEvento(x).Etiqueta(),
		domain.OrigenFolio(x).Etiqueta(),
		domain.EstadoCuenta(x).Etiqueta(),
		domain.RolArticulo(x).Etiqueta(),
		domain.AuditoriaGPS(x).Etiqueta(),
		domain.TipoImagen(x).Etiqueta(),
	}
	for i, e := range got {
		if e != x {
			t.Errorf("lista %d: Etiqueta(%q) = %q, want su código", i, x, e)
		}
	}
	if domain.EstadoFolio(x).IsValid() || domain.TipoEvento(x).IsValid() {
		t.Error("un valor desconocido no puede ser válido")
	}
}

// TestEtiquetas_DevuelvenCopia: quien reordene la lista entregada no cambia
// lo que IsValid acepta.
func TestEtiquetas_DevuelvenCopia(t *testing.T) {
	t.Parallel()

	estados := domain.EstadosFolio()
	estados[0] = "otro"
	tipos := domain.TiposEvento()
	tipos[0] = "otro"
	origenes := domain.OrigenesFolio()
	origenes[0] = "otro"
	cuentas := domain.EstadosCuenta()
	cuentas[0] = "otro"
	roles := domain.RolesArticulo()
	roles[0] = "otro"
	auditorias := domain.AuditoriasGPS()
	auditorias[0] = "otro"
	imagenes := domain.TiposImagen()
	imagenes[0] = "otro"

	if !domain.EstadoFolioAbierto.IsValid() || !domain.TipoEventoFolioAbierto.IsValid() ||
		!domain.OrigenFolioCliente.IsValid() || !domain.EstadoCuentaLiquidada.IsValid() ||
		!domain.RolArticuloOriginal.IsValid() || !domain.AuditoriaGPSSinDesvio.IsValid() ||
		!domain.TipoImagenEvidencia.IsValid() {
		t.Fatal("modificar una copia invalidó un valor del dominio")
	}
}
