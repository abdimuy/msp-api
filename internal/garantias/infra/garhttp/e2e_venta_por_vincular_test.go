//nolint:misspell,paralleltest // vocabulario español por convención del proyecto; las pruebas de Firebird comparten una transacción con rollback.
package garhttp_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/infra/garhttp"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
)

// detalleE2E lee GET /garantias/{id}.
func (e *entornoE2EHTTP) detalleE2E(ctx context.Context, t *testing.T, id string) garhttp.ObtenerGarantiaResponse {
	t.Helper()
	rec := httptest.NewRecorder()
	e.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias/"+id, nil).WithContext(ctx))
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	var out garhttp.ObtenerGarantiaResponse
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &out.Body), rec.Body.String())
	return out
}

func accionesDe(g garhttp.GarantiaDTO) []string {
	out := make([]string, 0, len(g.AccionesDisponibles))
	for _, a := range g.AccionesDisponibles {
		out = append(out, a.Accion)
	}
	return out
}

// TestE2EHTTP_VentaPorVincular contra Firebird: un folio de cliente se abre sin
// venta, recolecta, topa con la compuerta al intentar el diagnóstico, se
// vincula a su venta y sigue. Cubre también las tres formas de abrir, la venta
// ajena, la venta que ya tiene folio abierto, la doble vinculación y el
// reintento de cada comando.
func TestE2EHTTP_VentaPorVincular(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		ent := nuevoEntornoE2EHTTP(t, pool)
		const cliente = 983401

		// 1. Sin venta ni folio: por vincular, con el domicilio de Microsip.
		abrir := ent.cuerpo(map[string]any{
			"origen": "cliente", "cliente_id": cliente, "description": "Comedor con pata floja",
		})
		claveAbrir := uuid.NewString()
		folio := ent.jsonOK(ctx, t, "/garantias", claveAbrir, abrir)
		require.True(t, folio.VentaPorVincular)
		require.Nil(t, folio.VentaID)
		require.Nil(t, folio.EstadoCuenta)
		require.Nil(t, folio.VigenciaHasta)
		require.Nil(t, folio.VentaFolioCapturado)
		require.Equal(t, "Martha Elena Cisneros", *folio.ClienteNombre)
		require.Equal(t, "Reforma", *folio.Calle)
		require.Contains(t, accionesDe(folio), "vincular_venta")
		require.Equal(t, folio.ID, ent.jsonOK(ctx, t, "/garantias", claveAbrir, abrir).ID, "el reintento devuelve el mismo folio")

		det := ent.detalleE2E(ctx, t, folio.ID)
		require.True(t, det.Body.Garantia.VentaPorVincular)
		require.Equal(t, "agregar_articulo", det.Body.Garantia.Seguimiento.SiguientePaso.Accion, "sin artículos aún")

		// 2. Agrega un artículo y lo recolecta: lo que sí se puede sin venta.
		art := ent.jsonOK(ctx, t, "/garantias/"+folio.ID+"/articulos", uuid.NewString(),
			ent.cuerpo(map[string]any{"clave": "COM-6", "description": "Comedor Lyon"}))
		artID := art.Articulos[0].ID
		ent.avanzar(ctx, t, folio.ID, artID, domain.EtapaRecolectado, uuid.NewString(), nil, nil)
		det = ent.detalleE2E(ctx, t, folio.ID)
		require.Equal(t, "vincular_venta", det.Body.Garantia.Seguimiento.SiguientePaso.Accion, "con artículos, lo que falta es la venta")

		// 3. Más allá de recolectado: 422 con su código, y nada se escribe.
		rec := ent.json(ctx, t, "/garantias/"+folio.ID+"/articulos/"+artID+"/avanzar", uuid.NewString(),
			ent.cuerpo(map[string]any{"etapa_destino": "en_revision"}))
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "warranty_sale_not_linked")
		require.Contains(t, rec.Body.String(), "vincula la venta antes de continuar")
		rec = ent.json(ctx, t, "/garantias/"+folio.ID+"/listo-entrega", uuid.NewString(), ent.cuerpo(nil))
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "warranty_sale_not_linked")

		det = ent.detalleE2E(ctx, t, folio.ID)
		require.Equal(t, "recolectado", det.Body.Garantia.Articulos[0].Etapa)
		for _, a := range det.Body.Garantia.Articulos[0].AccionesDisponibles {
			require.NotEqual(t, "avanzar_articulo", a.Accion, "sin venta el artículo recolectado no ofrece avanzar")
		}

		// 4. Vincular: venta ajena, y la venta de otro folio abierto.
		rutaVincular := "/garantias/" + folio.ID + "/vincular-venta"
		rec = ent.json(ctx, t, rutaVincular, uuid.NewString(), ent.cuerpo(map[string]any{"venta_id": ventaAjena}))
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "warranty_sale_not_of_client")

		otro := ent.jsonOK(ctx, t, "/garantias", uuid.NewString(), ent.cuerpo(map[string]any{
			"origen": "cliente", "cliente_id": cliente, "venta_id": 983403, "description": "Sala con descosido",
		}))
		rec = ent.json(ctx, t, rutaVincular, uuid.NewString(), ent.cuerpo(map[string]any{"venta_id": 983403}))
		require.Equal(t, http.StatusConflict, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "warranty_sale_has_open_folio")
		require.Contains(t, rec.Body.String(), otro.Folio)

		// 5. Vincular a su venta, con reintento idéntico.
		claveVincular := uuid.NewString()
		cuerpoVincular := ent.cuerpo(map[string]any{"venta_id": 983402})
		vinculado := ent.jsonOK(ctx, t, rutaVincular, claveVincular, cuerpoVincular)
		require.False(t, vinculado.VentaPorVincular)
		require.Equal(t, 983402, *vinculado.VentaID)
		require.Equal(t, "liquidada", *vinculado.EstadoCuenta)
		require.Equal(t, "2027-01-31", *vinculado.VigenciaHasta)
		require.NotContains(t, accionesDe(vinculado), "vincular_venta")
		repetido := ent.jsonOK(ctx, t, rutaVincular, claveVincular, cuerpoVincular)
		require.Equal(t, vinculado.UpdatedAt, repetido.UpdatedAt, "el reintento no escribe")

		rec = ent.json(ctx, t, rutaVincular, uuid.NewString(), ent.cuerpo(map[string]any{"venta_id": 983404}))
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "warranty_sale_already_linked")

		// La misma venta con otra clave: ya está hecho, 200 sin escribir.
		mismaVenta := ent.jsonOK(ctx, t, rutaVincular, uuid.NewString(), cuerpoVincular)
		require.Equal(t, 983402, *mismaVenta.VentaID)
		require.Equal(t, vinculado.UpdatedAt, mismaVenta.UpdatedAt)

		// 6. Ya con venta, el folio sigue: diagnóstico en revisión.
		ent.avanzar(ctx, t, folio.ID, artID, domain.EtapaEnRevision, uuid.NewString(), nil, nil)
		det = ent.detalleE2E(ctx, t, folio.ID)
		require.Equal(t, "en_revision", det.Body.Garantia.Articulos[0].Etapa)
		require.False(t, det.Body.Garantia.VentaPorVincular)
		var tipos []string
		for _, e := range det.Body.Eventos {
			tipos = append(tipos, e.Tipo)
		}
		require.Contains(t, tipos, "venta_vinculada")
	})
}

// TestE2EHTTP_VentaFolio contra Firebird: venta_folio resuelto abre con la venta
// de ese folio; sin resolver, abre por vincular y guarda el texto, que viaja en
// el detalle y en la bandeja; con venta_id y venta_folio juntos, 422.
func TestE2EHTTP_VentaFolio(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		ent := nuevoEntornoE2EHTTP(t, pool)
		const cliente = 983411
		abrirCon := func(extras map[string]any) *httptest.ResponseRecorder {
			base := map[string]any{"origen": "cliente", "cliente_id": cliente, "description": "Sala descosida"}
			for k, v := range extras {
				base[k] = v
			}
			return ent.json(ctx, t, "/garantias", uuid.NewString(), ent.cuerpo(base))
		}

		resuelto := folioDeRespuesta(t, abrirCon(map[string]any{"venta_folio": " s00000080 "}))
		require.False(t, resuelto.VentaPorVincular)
		require.Equal(t, 80, *resuelto.VentaID)
		require.Nil(t, resuelto.VentaFolioCapturado)
		require.NotNil(t, resuelto.EstadoCuenta)

		// La venta resuelta ya tiene un folio abierto (el de arriba): el teléfono ya
		// recolectó, así que no es 409; abre por vincular y conserva el texto.
		repetida := folioDeRespuesta(t, abrirCon(map[string]any{"venta_folio": "S00000080"}))
		require.True(t, repetida.VentaPorVincular)
		require.Nil(t, repetida.VentaID)
		require.Equal(t, "S00000080", *repetida.VentaFolioCapturado)
		porID := abrirCon(map[string]any{"venta_id": 80})
		require.Equal(t, http.StatusConflict, porID.Code, porID.Body.String())

		sinResolver := folioDeRespuesta(t, abrirCon(map[string]any{"venta_folio": "NOEXISTE-7"}))
		require.True(t, sinResolver.VentaPorVincular)
		require.Nil(t, sinResolver.VentaID)
		require.Equal(t, "NOEXISTE-7", *sinResolver.VentaFolioCapturado)

		det := ent.detalleE2E(ctx, t, sinResolver.ID)
		require.Equal(t, "NOEXISTE-7", *det.Body.Garantia.VentaFolioCapturado)
		rec := httptest.NewRecorder()
		ent.router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/garantias?cliente_id=983411", nil).WithContext(ctx))
		require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
		var lista garhttp.ListarGarantiasResponse
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &lista.Body))
		var enBandeja *garhttp.GarantiaDTO
		for i := range lista.Body.Items {
			if lista.Body.Items[i].ID == sinResolver.ID {
				enBandeja = &lista.Body.Items[i]
			}
		}
		require.NotNil(t, enBandeja, "el folio por vincular aparece en la bandeja")
		require.True(t, enBandeja.VentaPorVincular)
		require.Equal(t, "NOEXISTE-7", *enBandeja.VentaFolioCapturado)

		// Vinculado, el texto deja de viajar.
		vinc := ent.jsonOK(ctx, t, "/garantias/"+sinResolver.ID+"/vincular-venta", uuid.NewString(),
			ent.cuerpo(map[string]any{"venta_id": 983412}))
		require.Nil(t, vinc.VentaFolioCapturado)
		require.Nil(t, ent.detalleE2E(ctx, t, sinResolver.ID).Body.Garantia.VentaFolioCapturado)

		rec = abrirCon(map[string]any{"venta_id": 983413, "venta_folio": "S00000080"})
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "warranty_sale_id_and_folio_exclusive")

		rec = abrirCon(map[string]any{"cliente_id": clienteNoExiste})
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "warranty_client_not_found")
	})
}

// TestE2EHTTP_PorVincularSinSalida contra Firebird: el camino real, sin
// hidratar nada. Recolectar deja el artículo en tránsito, que bloquea Cancelar;
// sin venta el artículo todavía se puede mover, y entonces el folio se cancela.
func TestE2EHTTP_PorVincularSinSalida(t *testing.T) {
	pool := fbtestutil.NewTestFirebirdPool(t)

	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		ent := nuevoEntornoE2EHTTP(t, pool)
		folio := ent.jsonOK(ctx, t, "/garantias", uuid.NewString(), ent.cuerpo(map[string]any{
			"origen": "cliente", "cliente_id": 983421, "description": "Buró sin cajón",
		}))
		art := ent.jsonOK(ctx, t, "/garantias/"+folio.ID+"/articulos", uuid.NewString(),
			ent.cuerpo(map[string]any{"clave": "BUR-2", "description": "Buró"}))
		artID := art.Articulos[0].ID
		ent.avanzar(ctx, t, folio.ID, artID, domain.EtapaRecolectado, uuid.NewString(), nil, nil)

		motivo := map[string]any{"motivo": "la venta no apareció"}
		rec := ent.json(ctx, t, "/garantias/"+folio.ID+"/cancelar", uuid.NewString(), ent.cuerpo(motivo))
		require.Equal(t, http.StatusUnprocessableEntity, rec.Code, rec.Body.String())
		require.Contains(t, rec.Body.String(), "warranty_folio_item_outside")

		det := ent.detalleE2E(ctx, t, folio.ID)
		var ofrece bool
		for _, a := range det.Body.Garantia.Articulos[0].AccionesDisponibles {
			ofrece = ofrece || a.Accion == "mover_articulo"
		}
		require.True(t, ofrece, "el artículo recolectado ofrece mover sin venta")

		ent.jsonOK(ctx, t, "/garantias/"+folio.ID+"/articulos/"+artID+"/mover", uuid.NewString(),
			ent.cuerpo(map[string]any{"ubicacion": "almacen_revision"}))
		cancelado := ent.jsonOK(ctx, t, "/garantias/"+folio.ID+"/cancelar", uuid.NewString(), ent.cuerpo(motivo))
		require.Equal(t, "cancelado", cancelado.Estado)
	})
}
