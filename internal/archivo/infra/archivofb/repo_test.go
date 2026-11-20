//nolint:paralleltest // serie: comparten la tx de rollback.
package archivofb_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/archivo/infra/archivofb"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/microsipseed"
)

func requireFBEnv(t *testing.T) {
	t.Helper()
	if os.Getenv("FB_DATABASE") == "" {
		t.Skip("FB_DATABASE not set; skipping Firebird integration tests")
	}
}

// win1252 encodes the Latin-1 subset used in the tests as Windows-1252 bytes.
func win1252(s string) []byte {
	out := make([]byte, 0, len(s))
	for _, r := range s {
		out = append(out, byte(r)) // every rune used here is <= U+00FF
	}
	return out
}

type semilla struct {
	id     string
	nombre []byte
	tipo   any
	parc   int
	engan  any
}

func sembrarVenta(ctx context.Context, t *testing.T, q firebird.Querier, s semilla) {
	t.Helper()
	zona := microsipseed.PrimeraZona(t, q) // FK_LOCAL_SALE_ZONA needs a real zone
	_, err := q.ExecContext(ctx, `INSERT INTO MSP_LOCAL_SALE
 (LOCAL_SALE_ID, NOMBRE_CLIENTE, FECHA_VENTA, LATITUD, LONGITUD, DIRECCION, NUMERO, COLONIA, POBLACION,
  CIUDAD, PARCIALIDAD, TELEFONO, FREC_PAGO, DIA_COBRANZA, PRECIO_TOTAL, TIEMPO_A_CORTO_PLAZOMESES,
  MONTO_A_CORTO_PLAZO, ENGANCHE, AVAL_O_RESPONSABLE, NOTA, USER_EMAIL, TIPO_VENTA, ZONA_CLIENTE_ID)
 VALUES (?, ?, ?, 18.5, -98.5, 'CALLE 5 DE MAYO', '12', 'CENTRO', 'ACATLAN', 'PUEBLA', ?, '2441234567',
  'SEMANAL', 'LUNES', 9400, 3, 4500, ?, 'MARIA LOPEZ', 'NOTA', 'vendedor@msp.test', ?, ?)`,
		s.id, s.nombre, firebird.ToWallClock(time.Date(2024, 3, 4, 15, 0, 0, 0, time.UTC)), s.parc, s.engan, s.tipo, zona)
	require.NoError(t, err, "sembrando venta")
}

func nuevaSemilla(nombre string) semilla {
	return semilla{
		id: strings.ToUpper(uuid.NewString()), nombre: []byte(nombre),
		tipo: "CREDITO", parc: 150, engan: 500,
	}
}

func TestRepo_Obtener_MapeaTodo(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		repo := archivofb.NewRepo(pool)

		utf := nuevaSemilla("JOSÉ LUIS GARCÍA RAMOS")
		sembrarVenta(ctx, t, q, utf)
		win := nuevaSemilla("")
		win.nombre = win1252("NUÑEZ PÉREZ")
		sembrarVenta(ctx, t, q, win)

		for _, st := range []string{
			`INSERT INTO MSP_LOCAL_SALE_PRODUCT (LOCAL_SALE_ID, ARTICULO_ID, ARTICULO, CANTIDAD, PRECIO_LISTA, PRECIO_CORTO_PLAZO, PRECIO_CONTADO, COMBO_ID) VALUES ('%[1]s', 1, 'RECAMARA', 1, 3000, 2800, 2500, NULL)`,
			`INSERT INTO MSP_LOCAL_SALE_PRODUCT (LOCAL_SALE_ID, ARTICULO_ID, ARTICULO, CANTIDAD, PRECIO_LISTA, PRECIO_CORTO_PLAZO, PRECIO_CONTADO, COMBO_ID) VALUES ('%[1]s', 2, 'COMEDOR', 2, 2000, 1700, 1500, 'combo-1')`,
			`INSERT INTO MSP_LOCAL_SALE_COMBO (COMBO_ID, LOCAL_SALE_ID, NOMBRE_COMBO, PRECIO_LISTA, PRECIO_CORTO_PLAZO, PRECIO_CONTADO) VALUES ('combo-1', '%[1]s', 'COMBO HOGAR', 2000.50, 1700.25, 1500.75)`,
			`INSERT INTO MSP_LOCAL_SALE_VENDEDOR (LOCAL_SALE_ID, VENDEDOR_EMAIL, NOMBRE_VENDEDOR) VALUES ('%[1]s', 'a@msp.test', 'ANA')`,
			`INSERT INTO MSP_LOCAL_SALE_VENDEDOR (LOCAL_SALE_ID, VENDEDOR_EMAIL, NOMBRE_VENDEDOR) VALUES ('%[1]s', 'b@msp.test', 'BETO')`,
			`INSERT INTO MSP_LOCAL_SALE_IMAGES (ID, LOCAL_SALE_ID, IMG_PATH, IMG_MIME, FECHA_SUBIDA) VALUES ('img-b', '%[1]s', '/uploads/ventas-locales/b.jpg', 'image/jpeg', '2024-03-05 10:00:00')`,
			`INSERT INTO MSP_LOCAL_SALE_IMAGES (ID, LOCAL_SALE_ID, IMG_PATH, IMG_MIME, FECHA_SUBIDA) VALUES ('img-a', '%[1]s', '/uploads/ventas-locales/a.jpg', 'image/jpeg', '2024-03-04 10:00:00')`,
		} {
			_, err := q.ExecContext(ctx, fmt.Sprintf(st, utf.id))
			require.NoError(t, err)
		}

		v, ok, err := repo.Obtener(ctx, uuid.MustParse(utf.id))
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, "JOSÉ LUIS GARCÍA RAMOS", v.NombreCliente)
		assert.Equal(t, uuid.MustParse(utf.id), v.ID)
		assert.Equal(t, "12", v.NumeroExterior)
		assert.Equal(t, "MARIA LOPEZ", v.Aval)
		assert.Equal(t, "vendedor@msp.test", v.CapturadoPorEmail)
		assert.Equal(t, 3, v.PlazoCortoMeses)
		assert.Equal(t, "4500", v.MontoCortoPlazo.String())
		assert.Equal(t, "9400", v.PrecioTotal.String())
		assert.Equal(t, "150", v.Parcialidad.String())
		assert.Equal(t, "500", v.Enganche.String())
		assert.Equal(t, microsipseed.PrimeraZona(t, q), v.ZonaClienteID)
		require.NotNil(t, v.TipoVenta)
		assert.Equal(t, "CREDITO", *v.TipoVenta)
		require.NotNil(t, v.Latitud)
		assert.InDelta(t, 18.5, *v.Latitud, 1e-9)
		assert.Equal(t, time.UTC, v.FechaVenta.Location())
		assert.True(t, v.FechaVenta.Equal(time.Date(2024, 3, 4, 15, 0, 0, 0, time.UTC)),
			"instante UTC exacto, obtuvo %s", v.FechaVenta)
		require.Len(t, v.Articulos, 2)
		var combos int
		for _, a := range v.Articulos {
			if a.ComboID == "combo-1" {
				combos++
				assert.Equal(t, "COMEDOR", a.Nombre)
				assert.Equal(t, "2", a.Cantidad.String())
			}
		}
		assert.Equal(t, 1, combos)
		require.Len(t, v.Combos, 1)
		assert.Equal(t, "COMBO HOGAR", v.Combos[0].Nombre)
		assert.Equal(t, "1700.25", v.Combos[0].PrecioCortoPlazo.String())
		require.Len(t, v.Vendedores, 2)
		require.Len(t, v.Imagenes, 2)
		assert.Equal(t, "img-a", v.Imagenes[0].ID)
		assert.Equal(t, "img-b", v.Imagenes[1].ID)
		assert.Equal(t, "/uploads/ventas-locales/a.jpg", v.Imagenes[0].Path)

		w, ok, err := repo.Obtener(ctx, uuid.MustParse(win.id))
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, "NUÑEZ PÉREZ", w.NombreCliente)
	})
}

func TestRepo_Obtener_NoExiste(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		_, ok, err := archivofb.NewRepo(pool).Obtener(ctx, uuid.New())
		require.NoError(t, err)
		assert.False(t, ok)
	})
}

// PRECIO_TOTAL is NOT NULL in dev (measured 2026-11-19), so the NULL-to-zero
// rule is exercised on ENGANCHE, the nullable numeric column.
func TestRepo_Obtener_TipoVentaNullYParcialidadCero(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		s := nuevaSemilla("CLIENTE SIN TIPO")
		s.tipo, s.parc, s.engan = nil, 0, nil
		sembrarVenta(ctx, t, q, s)

		v, ok, err := archivofb.NewRepo(pool).Obtener(ctx, uuid.MustParse(s.id))
		require.NoError(t, err)
		require.True(t, ok)
		assert.Nil(t, v.TipoVenta)
		assert.True(t, v.Parcialidad.IsZero())
		assert.True(t, v.Enganche.IsZero())
	})
}

func TestRepo_Resumenes_UnaConsultaPorLote(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		repo := archivofb.NewRepo(pool)

		vacio, err := repo.Resumenes(ctx, nil)
		require.NoError(t, err)
		assert.Empty(t, vacio)

		var ids []uuid.UUID
		for i := range 3 {
			s := nuevaSemilla(fmt.Sprintf("CLIENTE %d", i))
			sembrarVenta(ctx, t, q, s)
			ids = append(ids, uuid.MustParse(s.id))
		}
		_, err = q.ExecContext(ctx, `INSERT INTO MSP_LOCAL_SALE_VENDEDOR (LOCAL_SALE_ID, VENDEDOR_EMAIL, NOMBRE_VENDEDOR) VALUES (?, 'a@msp.test', 'ANA')`,
			strings.ToUpper(ids[0].String()))
		require.NoError(t, err)

		_, err = q.ExecContext(ctx, `INSERT INTO MSP_LOCAL_SALE_IMAGES (ID, LOCAL_SALE_ID, IMG_PATH, IMG_MIME, FECHA_SUBIDA)
 VALUES ('img-r', ?, '/uploads/ventas-locales/r.jpg', 'image/jpeg', '2024-03-05 10:00:00')`, strings.ToUpper(ids[0].String()))
		require.NoError(t, err)
		// Control: the image exists and Obtener does return it.
		completa, ok, err := repo.Obtener(ctx, ids[0])
		require.NoError(t, err)
		require.True(t, ok)
		require.Len(t, completa.Imagenes, 1)

		m, err := repo.Resumenes(ctx, append(ids, uuid.New()))
		require.NoError(t, err)
		require.Len(t, m, 3)
		assert.Len(t, m[ids[0]].Vendedores, 1)
		// Resumenes now carries the images (one query per batch).
		require.Len(t, m[ids[0]].Imagenes, 1)
		assert.Equal(t, "img-r", m[ids[0]].Imagenes[0].ID)
		assert.Empty(t, m[ids[1]].Imagenes)
	})
}

func TestRepo_Resumenes_ImagenesDeVariasVentasEnOrdenDelDetalle(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		repo := archivofb.NewRepo(pool)

		a, b, vacia := nuevaSemilla("CLIENTE A"), nuevaSemilla("CLIENTE B"), nuevaSemilla("CLIENTE C")
		for _, s := range []semilla{a, b, vacia} {
			sembrarVenta(ctx, t, q, s)
		}
		ins := func(id, venta, path, desc, ts string) {
			_, err := q.ExecContext(ctx, `INSERT INTO MSP_LOCAL_SALE_IMAGES (ID, LOCAL_SALE_ID, IMG_PATH, IMG_MIME, IMG_DESC, FECHA_SUBIDA)
 VALUES (?, ?, ?, 'image/jpeg', ?, ?)`, id, venta, path, desc, ts)
			require.NoError(t, err)
		}
		// Inserted out of order on purpose: the order must be FECHA_SUBIDA, ID.
		ins("a-2", a.id, "/uploads/ventas-locales/a2.jpg", "IMAGEN 2", "2024-03-05 10:00:00")
		ins("a-1", a.id, "/uploads/ventas-locales/a1.jpg", "IMAGEN 1", "2024-03-04 10:00:00")
		ins("b-1", b.id, "/uploads/ventas-locales/b1.jpg", "", "2024-03-04 09:00:00")

		ids := []uuid.UUID{uuid.MustParse(a.id), uuid.MustParse(b.id), uuid.MustParse(vacia.id)}
		m, err := repo.Resumenes(ctx, ids)
		require.NoError(t, err)

		// Control: Obtener (the detail) returns the same order and ids.
		detalle, ok, err := repo.Obtener(ctx, ids[0])
		require.NoError(t, err)
		require.True(t, ok)
		require.Len(t, detalle.Imagenes, 2)

		require.Len(t, m[ids[0]].Imagenes, 2)
		for i := range detalle.Imagenes {
			assert.Equal(t, detalle.Imagenes[i].ID, m[ids[0]].Imagenes[i].ID)
		}
		assert.Equal(t, "a-1", m[ids[0]].Imagenes[0].ID)
		require.NotNil(t, m[ids[0]].Imagenes[0].Descripcion)
		assert.Equal(t, "IMAGEN 1", *m[ids[0]].Imagenes[0].Descripcion)
		require.Len(t, m[ids[1]].Imagenes, 1)
		assert.Equal(t, "b-1", m[ids[1]].Imagenes[0].ID)
		assert.Nil(t, m[ids[1]].Imagenes[0].Descripcion, "IMG_DESC vacio => nil")
		assert.Empty(t, m[ids[2]].Imagenes)
	})
}

func TestRepo_Resumenes_ImagenDescripcionWin1252Decodificada(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		repo := archivofb.NewRepo(pool)
		s := nuevaSemilla("CLIENTE W")
		sembrarVenta(ctx, t, q, s)
		_, err := q.ExecContext(ctx, `INSERT INTO MSP_LOCAL_SALE_IMAGES (ID, LOCAL_SALE_ID, IMG_PATH, IMG_MIME, IMG_DESC, FECHA_SUBIDA)
 VALUES ('img-w', ?, '/uploads/ventas-locales/w.jpg', 'image/jpeg', ?, '2024-03-04 10:00:00')`,
			s.id, win1252("FACHADA DEL DOMICILIO \u00d1"))
		require.NoError(t, err)
		id := uuid.MustParse(s.id)
		m, err := repo.Resumenes(ctx, []uuid.UUID{id})
		require.NoError(t, err)
		require.Len(t, m[id].Imagenes, 1)
		require.NotNil(t, m[id].Imagenes[0].Descripcion)
		assert.Equal(t, "FACHADA DEL DOMICILIO Ñ", *m[id].Imagenes[0].Descripcion)
	})
}

func TestRepo_ListarParaIndice_KeysetSinSaltosNiRepetidos(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		repo := archivofb.NewRepo(pool)

		var sembrados []string
		for i := 5; i >= 1; i-- { // reverse insertion order: only ORDER BY can sort them
			s := nuevaSemilla(fmt.Sprintf("KEYSET %d", i))
			s.id = fmt.Sprintf("FFFFFFF0-0000-4000-8000-00000000000%d", i)
			sembrarVenta(ctx, t, q, s)
			sembrados = append([]string{s.id}, sembrados...)
		}

		cursor := "FFFFFFF0-0000-4000-8000-000000000000"
		var vistos []string
		for range 10 {
			vs, err := repo.ListarParaIndice(ctx, cursor, 2)
			require.NoError(t, err)
			require.LessOrEqual(t, len(vs), 2)
			if len(vs) == 0 {
				break
			}
			for _, v := range vs {
				vistos = append(vistos, strings.ToUpper(v.ID.String()))
			}
			cursor = strings.ToUpper(vs[len(vs)-1].ID.String())
		}
		// Only seeded rows may live above the prefix; the dev DB holds none there.
		assert.Equal(t, sembrados, vistos)

		sig, err := repo.ListarParaIndice(ctx, sembrados[4], 2)
		require.NoError(t, err)
		for _, v := range sig {
			assert.NotContains(t, sembrados, strings.ToUpper(v.ID.String()))
		}
	})
}

func TestRepo_Imagen(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		repo := archivofb.NewRepo(pool)
		a, b := nuevaSemilla("A"), nuevaSemilla("B")
		sembrarVenta(ctx, t, q, a)
		sembrarVenta(ctx, t, q, b)
		_, err := q.ExecContext(ctx, `INSERT INTO MSP_LOCAL_SALE_IMAGES (ID, LOCAL_SALE_ID, IMG_PATH, IMG_MIME, FECHA_SUBIDA)
 VALUES ('img-x', ?, '/uploads/ventas-locales/x.jpg', 'image/jpeg', '2024-03-05 10:00:00')`, a.id)
		require.NoError(t, err)

		img, ok, err := repo.Imagen(ctx, uuid.MustParse(a.id), "img-x")
		require.NoError(t, err)
		require.True(t, ok)
		assert.Equal(t, "image/jpeg", img.Mime)
		assert.Equal(t, "/uploads/ventas-locales/x.jpg", img.Path)

		_, ok, err = repo.Imagen(ctx, uuid.MustParse(b.id), "img-x")
		require.NoError(t, err)
		assert.False(t, ok)
	})
}

func TestRepo_ListarParaIndice_CursorEnMinusculasYConEspacios(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		for i := 1; i <= 2; i++ {
			s := nuevaSemilla("MINUSCULAS")
			s.id = fmt.Sprintf("FFFFFFF3-0000-4000-8000-00000000000%d", i)
			sembrarVenta(ctx, t, q, s)
		}
		vs, err := archivofb.NewRepo(pool).ListarParaIndice(ctx, " fffffff3-0000-4000-8000-000000000000 ", 5)
		require.NoError(t, err)
		require.Len(t, vs, 2)
		assert.Equal(t, "FFFFFFF3-0000-4000-8000-000000000001", strings.ToUpper(vs[0].ID.String()))
	})
}

// A LOCAL_SALE_ID that is not a UUID must not stop the indexer: it is skipped
// and the cursor chain still reaches the rows after it.
func TestRepo_ListarParaIndice_IdInvalidoNoBloquea(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		ids := []string{
			"FFFFFFF4-0000-4000-8000-000000000001",
			"FFFFFFF4-0000-4000-8000-00000000000X", // not a UUID
			"FFFFFFF4-0000-4000-8000-00000000000Y", // not a UUID
			"FFFFFFF4-0000-4000-8000-000000000002",
		}
		for i, id := range ids {
			s := nuevaSemilla(fmt.Sprintf("BAD %d", i))
			s.id = id
			sembrarVenta(ctx, t, q, s)
		}
		cursor := "FFFFFFF4-0000-4000-8000-000000000000"
		var vistos []string
		for range 10 {
			vs, err := archivofb.NewRepo(pool).ListarParaIndice(ctx, cursor, 1)
			require.NoError(t, err)
			if len(vs) == 0 {
				break
			}
			cursor = strings.ToUpper(vs[len(vs)-1].ID.String())
			vistos = append(vistos, cursor)
		}
		assert.Equal(t, []string{ids[0], ids[3]}, vistos)
	})
}
