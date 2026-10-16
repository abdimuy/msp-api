package domain_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/ventas/domain"
)

// Juego de casos compartido con msp-app-kt para la regla de orden de precios
// (E-VEN-006). La fuente es este repo; msp-app-kt guarda una copia byte a
// byte en core/common/src/test/resources/precios-orden/casos.json y comprueba
// la MISMA version.
//
// Cambiar casos.json exige subir "version" Y actualizar las dos constantes de
// abajo; así ninguna edición pasa sin que el teléfono se entere.
const (
	rutaCasosPrecios    = "testdata/precios-orden/casos.json"
	versionCasosPrecios = 3
	sha256CasosPrecios  = "c5b3d9bec30dbbb9985450a5acbd3315e89c1f2a57feea8a64b1b9ca70c27cbe"
)

type lineaCaso struct {
	Tipo          string `json:"tipo"`
	DentroDeCombo *bool  `json:"dentro_de_combo"`
	Cantidad      string `json:"cantidad"`
	PrecioContado string `json:"precio_contado"`
	PrecioCorto   string `json:"precio_corto"`
	PrecioAnual   string `json:"precio_anual"`
}

type casoPrecios struct {
	Nombre    string      `json:"nombre"`
	TipoVenta string      `json:"tipo_venta"`
	Lineas    []lineaCaso `json:"lineas"`
	Esperado  struct {
		OK     bool    `json:"ok"`
		Codigo *string `json:"codigo"`
	} `json:"esperado"`
	Nota string `json:"nota"`
}

type archivoCasosPrecios struct {
	Version     int           `json:"version"`
	Descripcion string        `json:"descripcion"`
	Casos       []casoPrecios `json:"casos"`
}

func leerCasosPrecios(t *testing.T) archivoCasosPrecios {
	t.Helper()
	raw, err := os.ReadFile(rutaCasosPrecios)
	require.NoError(t, err)
	sum := sha256.Sum256(raw)
	require.Equalf(t, sha256CasosPrecios, hex.EncodeToString(sum[:]),
		"casos.json cambió: suba \"version\", actualice versionCasosPrecios y sha256CasosPrecios, y avise a msp-app-kt")
	var f archivoCasosPrecios
	dc := json.NewDecoder(bytes.NewReader(raw))
	dc.DisallowUnknownFields()
	require.NoError(t, dc.Decode(&f))
	require.Equal(t, versionCasosPrecios, f.Version)
	return f
}

func dec(t *testing.T, s string) decimal.Decimal {
	t.Helper()
	d, err := decimal.NewFromString(s)
	require.NoError(t, err, s)
	return d
}

// paramsDeCaso builds a real CrearVentaParams for the case's lines on top of
// the suite's valid CONTADO / CREDITO params.
func paramsDeCaso(t *testing.T, c casoPrecios) domain.CrearVentaParams {
	t.Helper()
	var p domain.CrearVentaParams
	switch c.TipoVenta {
	case "CONTADO":
		p = validCrearVentaParams(t)
	case "CREDITO":
		p = validCreditoParams(t)
	default:
		t.Fatalf("tipo_venta desconocido %q", c.TipoVenta)
	}
	plantilla := p.Productos[0]
	p.Productos, p.Combos = nil, nil
	var ultimoCombo *uuid.UUID
	for i, l := range c.Lineas {
		require.NotNilf(t, l.DentroDeCombo, "%s línea %d: falta dentro_de_combo", c.Nombre, i)
		// NewMontoSnapshot validates scale and cap only; the price rules are
		// what the venta constructor applies, which is what we test.
		m, err := domain.NewMontoSnapshot(dec(t, l.PrecioAnual), dec(t, l.PrecioCorto), dec(t, l.PrecioContado))
		require.NoError(t, err)
		switch {
		case l.Tipo == "combo":
			require.Falsef(t, *l.DentroDeCombo, "%s línea %d: un combo no va dentro de otro", c.Nombre, i)
			id := uuid.New()
			ultimoCombo = &id
			p.Combos = append(p.Combos, domain.CrearVentaComboInput{
				ID: id, Nombre: "Combo " + c.Nombre, Precios: m,
				Cantidad: dec(t, l.Cantidad), AlmacenOrigen: 1, AlmacenDestino: 2,
			})
		case l.Tipo == "producto" && *l.DentroDeCombo:
			// Child of the immediately preceding combo; children carry no
			// almacén (the combo does) and do not add to the totals.
			require.NotNilf(t, ultimoCombo, "%s línea %d: hijo sin combo anterior", c.Nombre, i)
			hijo := plantilla
			hijo.ID, hijo.ArticuloID, hijo.Precios, hijo.Cantidad = uuid.New(), 1000+i, m, dec(t, l.Cantidad)
			hijo.ComboID = ultimoCombo
			hijo.AlmacenOrigen, hijo.AlmacenDestino = nil, nil
			p.Productos = append(p.Productos, hijo)
		case l.Tipo == "producto":
			pr := plantilla
			pr.ID, pr.ArticuloID, pr.Precios, pr.Cantidad = uuid.New(), i+1, m, dec(t, l.Cantidad)
			p.Productos = append(p.Productos, pr)
		default:
			t.Fatalf("tipo de línea desconocido %q", l.Tipo)
		}
	}
	return p
}

// TestE_VEN_006_CasosCompartidosOrdenPrecios corre cada caso del archivo
// compartido contra el dominio real (domain.CrearVenta).
func TestE_VEN_006_CasosCompartidosOrdenPrecios(t *testing.T) {
	t.Parallel()
	f := leerCasosPrecios(t)
	require.GreaterOrEqual(t, len(f.Casos), 25)
	nombres := map[string]bool{}
	for _, c := range f.Casos {
		require.Falsef(t, nombres[c.Nombre], "caso repetido %s", c.Nombre)
		nombres[c.Nombre] = true
		require.Equalf(t, c.Esperado.OK, c.Esperado.Codigo == nil, "%s: ok y codigo se contradicen", c.Nombre)
		t.Run(c.Nombre, func(t *testing.T) {
			t.Parallel()
			_, err := domain.CrearVenta(paramsDeCaso(t, c))
			if c.Esperado.OK {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			var ae *apperror.Error
			require.ErrorAsf(t, err, &ae, "%v", err)
			assert.Equal(t, *c.Esperado.Codigo, ae.Code)
		})
	}
}
