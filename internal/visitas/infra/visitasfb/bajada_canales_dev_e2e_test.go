// Los cuatro canales de la bajada (sync, digest, ids y by-ids) de visitas y
// de tareas, y el epoch de la bajada, contra Firebird dev y DENTRO de
// fbtestutil.WithTestTransaction: se revierte todo, no se confirma nada.
//
// Por qué existen junto a las pruebas que confirman filas
// (tareas_paridad_e2e_test.go, sync_contrato_evis061_e2e_test.go): esas
// necesitan dos conexiones y un COMMIT de verdad, así que solo corren contra
// la base desechable (VISITAS_FB_DESECHABLE=1), y en dev los canales quedaban
// sin ejercitar por ninguna prueba de este paquete. Los canales leen con la
// transacción del ctx cuando la hay (firebird.RunInReadTx es reentrante), así
// que lo que se mide aquí —el conjunto entregado, el orden, el cursor par con
// empates, los lotes de by-ids, los errores de entrada— no depende del COMMIT.
// Lo que sí depende (commit tardío, marca leída antes del BEGIN) sigue
// guardado solo por las pruebas de la desechable.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"math/rand/v2"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// idsDesconocidos son n ids que no existen en ninguna tabla: relleno para que
// by-ids cruce la frontera de su lote de 100 (lote.go).
func idsDesconocidos(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = uuid.NewString()
	}
	return out
}

func codigoApp(t *testing.T, err error) string {
	t.Helper()
	ae, ok := apperror.As(err)
	require.True(t, ok, "se esperaba un apperror: %v", err)
	return ae.Code
}

// TestE2E_BajadaVisitas_CuatroCanalesEnDev_EVIS066: 7 visitas de la zona en
// la ventana y bajo la marca (5 con el MISMO UPDATED_AT, para que el empate
// cruce páginas de 2) y 4 fuera (FECHA < desde, UPDATED_AT nulo, otra zona,
// sobre la marca). El sync paginado entrega las 7 una sola vez y en orden
// (UPDATED_AT, ID); la página vacía final devuelve el cursor recibido con
// after_id nulo; digest, ids paginados y by-ids (pidiendo las 11, repetidas y
// 150 desconocidas, así cruza dos lotes) dan el mismo conjunto con el mismo
// UPDATED_AT; la nota de la visita no viaja. Errores de entrada: after_id sin
// cursor y limit < 1.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_BajadaVisitas_CuatroCanalesEnDev_EVIS066(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		zona := 900000 + rand.IntN(40000)
		desde := desdeAgenda()
		upper := ahoraAgenda.Add(-retrasoAgendaE2E)
		empate := time.Date(2026, 10, 10, 17, 0, 0, 0, time.UTC)
		despues := empate.Add(time.Minute)

		var esperados, todos []string
		for range 5 {
			esperados = append(esperados, sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: empate, updatedAt: ptrTime(empate)}))
		}
		esperados = append(esperados,
			sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: empate, updatedAt: ptrTime(despues), promesa: "2026-10-20"}),
			sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: desde, updatedAt: ptrTime(upper)}),
		)
		todos = append(todos,
			sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: desde.Add(-time.Second), updatedAt: ptrTime(empate)}),
			sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: empate}),
			sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona + 1, cliente: 11486, fecha: empate, updatedAt: ptrTime(empate)}),
			sembrarVisitaAgenda(ctx, t, q, visitaAgenda{zona: zona, cliente: 11486, fecha: empate, updatedAt: ptrTime(upper.Add(time.Millisecond))}),
		)
		todos = append(todos, esperados...)
		sort.Strings(esperados)
		repo := repoAgenda(pool)

		// Sync paginado de 2 en 2, guardando el cursor como el teléfono.
		var cursor outbound.CursorBajada
		vistos := map[string]time.Time{}
		var orden []visitasfb.PosicionCursor
		for paginas := 0; ; paginas++ {
			require.Less(t, paginas, 10, "el sync no termina")
			pag, err := repo.SyncPorZona(ctx, zona, desde, cursor, 2)
			require.NoError(t, err)
			require.LessOrEqual(t, len(pag.Items), 2)
			assert.True(t, pag.Ahora.Equal(ahoraAgenda), "ahora de la marca")
			assert.True(t, pag.Upper.Equal(upper), "upper de la marca")
			for _, it := range pag.Items {
				_, repetida := vistos[it.IDCrudo]
				require.False(t, repetida, "el sync repitió %s", it.IDCrudo)
				vistos[it.IDCrudo] = it.UpdatedAt
				orden = append(orden, visitasfb.PosicionCursor{UpdatedAt: it.UpdatedAt, ID: it.IDCrudo})
				assert.Empty(t, it.Visita.Nota(), "la nota de la visita no viaja (E-VIS-066)")
			}
			require.NotEmpty(t, pag.Items, "página vacía antes de terminar")
			ultima := pag.Items[len(pag.Items)-1]
			require.NotNil(t, pag.Cursor.UpdatedAt)
			require.NotNil(t, pag.Cursor.AfterID)
			assert.True(t, pag.Cursor.UpdatedAt.Equal(ultima.UpdatedAt), "cursor = UPDATED_AT de la última fila")
			assert.Equal(t, ultima.IDCrudo, *pag.Cursor.AfterID, "after_id = id de la última fila")
			cursor = pag.Cursor
			if !pag.HasMore {
				break
			}
		}
		assert.Equal(t, esperados, llaves(vistos), "sync = predicado + marca")
		assert.True(t, sort.SliceIsSorted(orden, func(i, j int) bool {
			if !orden[i].UpdatedAt.Equal(orden[j].UpdatedAt) {
				return orden[i].UpdatedAt.Before(orden[j].UpdatedAt)
			}
			return orden[i].ID < orden[j].ID
		}), "el sync entrega en orden (UPDATED_AT, ID)")

		// Página vacía tras la última: mismo cursor, after_id nulo.
		vacia, err := repo.SyncPorZona(ctx, zona, desde, cursor, 2)
		require.NoError(t, err)
		assert.Empty(t, vacia.Items)
		assert.False(t, vacia.HasMore)
		require.NotNil(t, vacia.Cursor.UpdatedAt)
		assert.True(t, vacia.Cursor.UpdatedAt.Equal(*cursor.UpdatedAt), "la página vacía devuelve el cursor recibido")
		assert.Nil(t, vacia.Cursor.AfterID, "la página vacía no trae after_id")

		// Página exacta: limit = cuántas hay → todas y has_more falso (el
		// limit+1 de Firebird, no un >= que pediría una página vacía de más).
		exacta, err := repo.SyncPorZona(ctx, zona, desde, outbound.CursorBajada{}, len(esperados))
		require.NoError(t, err)
		assert.Len(t, exacta.Items, len(esperados))
		assert.False(t, exacta.HasMore, "página exacta: has_more falso")
		corta, err := repo.SyncPorZona(ctx, zona, desde, outbound.CursorBajada{}, len(esperados)-1)
		require.NoError(t, err)
		assert.True(t, corta.HasMore, "falta una: has_more verdadero")
		ids, mas, err := repo.IDsZona(ctx, zona, desde, "", len(esperados))
		require.NoError(t, err)
		assert.Len(t, ids, len(esperados))
		assert.False(t, mas, "ids exactos: has_more falso")

		// Digest: mismo conjunto, mismo UPDATED_AT, en orden de ID.
		dig, err := repo.DigestZona(ctx, zona, desde)
		require.NoError(t, err)
		assert.True(t, dig.Upper.Equal(upper))
		assert.True(t, dig.Ahora.Equal(ahoraAgenda))
		require.True(t, sort.SliceIsSorted(dig.Entradas, func(i, j int) bool { return dig.Entradas[i].IDCrudo < dig.Entradas[j].IDCrudo }))
		porDigest := map[string]time.Time{}
		for _, en := range dig.Entradas {
			porDigest[en.IDCrudo] = en.UpdatedAt
			assert.True(t, en.UpdatedAt.Equal(vistos[en.IDCrudo]), "digest y sync: mismo UPDATED_AT de %s", en.IDCrudo)
		}
		assert.Equal(t, esperados, llaves(porDigest), "digest")

		// IDs paginados de 3 en 3.
		var porIDs []string
		after := ""
		for {
			lote, mas, err := repo.IDsZona(ctx, zona, desde, after, 3)
			require.NoError(t, err)
			require.LessOrEqual(t, len(lote), 3)
			for _, id := range lote {
				require.Greater(t, id, after, "ids en orden y sin repetir")
				porIDs = append(porIDs, id)
				after = id
			}
			if !mas {
				break
			}
		}
		assert.Equal(t, esperados, porIDs, "ids")

		// By-ids: 150 desconocidas primero (la tanda 2 trae las sembradas), las
		// 11 sembradas y repetidas.
		pedir := append(idsDesconocidos(150), todos...)
		pedir = append(pedir, todos[:3]...)
		filas, err := repo.ByIDsZona(ctx, zona, desde, pedir)
		require.NoError(t, err)
		var porByIDs []string
		for _, f := range filas {
			porByIDs = append(porByIDs, f.IDCrudo)
			assert.True(t, f.UpdatedAt.Equal(vistos[f.IDCrudo]), "by-ids y sync: mismo UPDATED_AT de %s", f.IDCrudo)
			assert.Empty(t, f.Visita.Nota(), "la nota tampoco viaja por by-ids")
		}
		assert.Equal(t, esperados, porByIDs, "by-ids: solo las de la bajada, sin repetir, en orden de ID")

		vacias, err := repo.ByIDsZona(ctx, zona, desde, nil)
		require.NoError(t, err)
		assert.NotNil(t, vacias)
		assert.Empty(t, vacias)

		// Errores de entrada.
		id := esperados[0]
		_, err = repo.SyncPorZona(ctx, zona, desde, outbound.CursorBajada{AfterID: &id}, 2)
		require.Error(t, err)
		assert.Equal(t, "visitas_sync_after_id_sin_cursor", codigoApp(t, err))
		_, err = repo.SyncPorZona(ctx, zona, desde, outbound.CursorBajada{}, 0)
		require.Error(t, err, "limit 0")
		_, _, err = repo.IDsZona(ctx, zona, desde, "", 0)
		require.Error(t, err, "limit 0")
	})
}

// TestE2E_BajadaTareas_CuatroCanalesEnDev_EVIS093: lo de
// TestE2E_ParidadCanales_Tareas_EVIS093 sin confirmar filas. 7 tareas de la
// zona con la misma estampa (empate que cruza páginas de 2), 2 canceladas
// después; fuera: 2 con FECHA < desde, 2 de otra zona y 2 sobre la marca. Los
// cuatro canales entregan las 7 con el mismo UPDATED_AT; las canceladas viajan
// con su cancelación; by-ids cruza dos lotes y no repite. Errores: after_id
// sin cursor y limit < 1.
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_BajadaTareas_CuatroCanalesEnDev_EVIS093(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		requireTablaTareas(ctx, t, firebird.GetQuerier(ctx, pool.DB))
		zona := 900000 + rand.IntN(40000)
		otra := zona + 50000
		t0 := time.Date(2026, 10, 19, 18, 0, 0, 0, time.UTC)
		reloj := &relojTareas{t: t0}
		repo := repoTareas(pool, reloj)
		desde := time.Date(2026, 1, 1, 6, 0, 0, 0, time.UTC) // 2026-01-01 civil

		var esperados, todos []string
		var canceladas []uuid.UUID
		for i := range 7 {
			x := tareaPrueba{zona: zona, fecha: "2026-10-20", nota: ptr("tocar en el zaguán, preguntar por Doña Rocío")}.tarea(t)
			require.NoError(t, repo.Insertar(ctx, x))
			esperados = append(esperados, x.ID().String())
			if i < 2 {
				canceladas = append(canceladas, x.ID())
			}
		}
		reloj.t = t0.Add(time.Second)
		for _, id := range canceladas {
			cambio, err := repo.Cancelar(ctx, id, uuid.New())
			require.NoError(t, err)
			require.True(t, cambio)
		}
		for _, x := range []*domain.Tarea{
			tareaPrueba{zona: zona, fecha: "2025-12-31"}.tarea(t),
			tareaPrueba{zona: zona, fecha: "2025-06-01"}.tarea(t),
			tareaPrueba{zona: otra, fecha: "2026-10-20"}.tarea(t),
			tareaPrueba{zona: otra, fecha: "2026-10-21"}.tarea(t),
		} {
			require.NoError(t, repo.Insertar(ctx, x))
			todos = append(todos, x.ID().String())
		}
		upper := t0.Add(5 * time.Second)
		reloj.t = t0.Add(10 * time.Second) // estas dos quedan sobre la marca
		for range 2 {
			x := tareaPrueba{zona: zona, fecha: "2026-10-20"}.tarea(t)
			require.NoError(t, repo.Insertar(ctx, x))
			todos = append(todos, x.ID().String())
		}
		todos = append(todos, esperados...)
		sort.Strings(esperados)

		// Sync como lo pagina el servicio: limit+1, cursor par de CursorTrasPagina.
		m := visitasfb.MarcaSeguraEn(upper.Add(nIntegracion), nIntegracion)
		require.True(t, m.Upper.Equal(upper))
		const limit = 2
		var cursor visitasfb.Cursor
		vistos := map[string]*domain.Tarea{}
		for paginas := 0; ; paginas++ {
			require.Less(t, paginas, 10, "el sync no termina")
			filas, err := repo.SyncTareasPorZona(ctx, zona, desde, cursor.UpdatedAt, cursor.AfterID, limit+1, m.Upper)
			require.NoError(t, err)
			hayMas := len(filas) > limit
			if hayMas {
				filas = filas[:limit]
			}
			for _, f := range filas {
				_, repetida := vistos[f.ID().String()]
				require.False(t, repetida, "el sync repitió %s", f.ID())
				vistos[f.ID().String()] = f
			}
			var ultima *visitasfb.PosicionCursor
			if n := len(filas); n > 0 {
				ultima = &visitasfb.PosicionCursor{UpdatedAt: filas[n-1].UpdatedAt(), ID: filas[n-1].ID().String()}
			}
			nuevo, err := visitasfb.CursorTrasPagina(cursor, ultima, m)
			require.NoError(t, err, "el cursor nunca pasa la marca ni retrocede")
			if nuevo.AfterID != nil {
				cursor = nuevo
			}
			if !hayMas {
				break
			}
		}
		assert.Equal(t, esperados, llaves(vistos), "sync = predicado + marca")
		for _, id := range canceladas {
			require.NotNil(t, vistos[id.String()].CanceladaAt(), "la cancelada viaja con su cancelación")
			assert.True(t, vistos[id.String()].UpdatedAt().Equal(t0.Add(time.Second)), "la cancelación movió UPDATED_AT")
		}

		dig, err := repo.DigestTareasZona(ctx, zona, desde, upper)
		require.NoError(t, err)
		require.True(t, sort.SliceIsSorted(dig.Entradas, func(i, j int) bool { return dig.Entradas[i].IDCrudo < dig.Entradas[j].IDCrudo }))
		porDigest := map[string]time.Time{}
		for _, en := range dig.Entradas {
			porDigest[en.IDCrudo] = en.UpdatedAt
			assert.True(t, en.UpdatedAt.Equal(vistos[en.IDCrudo].UpdatedAt()), "digest y sync: mismo UPDATED_AT de %s", en.IDCrudo)
		}
		assert.Equal(t, esperados, llaves(porDigest), "digest")

		var porIDs []string
		after := ""
		for {
			lote, mas, err := repo.IDsTareasZona(ctx, zona, desde, upper, after, 3)
			require.NoError(t, err)
			require.LessOrEqual(t, len(lote), 3)
			for _, id := range lote {
				require.Greater(t, id, after, "ids en orden y sin repetir")
				porIDs = append(porIDs, id)
				after = id
			}
			if !mas {
				break
			}
		}
		assert.Equal(t, esperados, porIDs, "ids")
		exactos, mas, err := repo.IDsTareasZona(ctx, zona, desde, upper, "", len(esperados))
		require.NoError(t, err)
		assert.Len(t, exactos, len(esperados))
		assert.False(t, mas, "ids exactos: has_more falso")
		_, mas, err = repo.IDsTareasZona(ctx, zona, desde, upper, "", len(esperados)-1)
		require.NoError(t, err)
		assert.True(t, mas, "falta una: has_more verdadero")

		pedir := append(idsDesconocidos(150), todos...)
		pedir = append(pedir, todos[:3]...)
		filas, err := repo.ByIDsTareasZona(ctx, zona, desde, upper, pedir)
		require.NoError(t, err)
		var porByIDs []string
		for _, f := range filas {
			porByIDs = append(porByIDs, f.ID().String())
			assert.True(t, f.UpdatedAt().Equal(vistos[f.ID().String()].UpdatedAt()), "by-ids y sync: mismo UPDATED_AT")
			require.NotNil(t, f.Nota(), "la nota de la TAREA sí viaja (E-VIS-093)")
			assert.True(t, strings.HasPrefix(*f.Nota(), "tocar en el zaguán"), "nota íntegra: %q", *f.Nota())
		}
		assert.Equal(t, esperados, porByIDs, "by-ids: solo las de la bajada, sin repetir, en orden de ID")

		vacias, err := repo.ByIDsTareasZona(ctx, zona, desde, upper, nil)
		require.NoError(t, err)
		assert.NotNil(t, vacias)
		assert.Empty(t, vacias)

		id := esperados[0]
		_, err = repo.SyncTareasPorZona(ctx, zona, desde, nil, &id, 3, upper)
		require.Error(t, err)
		assert.Equal(t, "visitas_sync_after_id_sin_cursor", codigoApp(t, err))
		_, err = repo.SyncTareasPorZona(ctx, zona, desde, nil, nil, 0, upper)
		require.Error(t, err, "limit 0")
		_, _, err = repo.IDsTareasZona(ctx, zona, desde, upper, "", 0)
		require.Error(t, err, "limit 0")
	})
}

// TestE2E_SyncEpochRepo_SumaGlobalYZonaYCachea_EVIS066: el epoch efectivo de
// (recurso, zona) es el global (zona 0) MÁS el de la zona, sin mezclar otro
// recurso; dentro del TTL se sirve de la caché aunque la tabla cambie; con
// TTL 0 se relee siempre; y si la lectura falla, se sirve el último valor
// leído (y sin valor previo, el error). Solo filas de los recursos visitas y
// tareas, en la transacción que se revierte; la fila global de visitas queda
// bloqueada mientras dura la prueba (milisegundos).
//
//nolint:paralleltest // serial: comparte la transacción de solo-reversión.
func TestE2E_SyncEpochRepo_SumaGlobalYZonaYCachea_EVIS066(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		zona := 900000 + rand.IntN(40000)
		var global int
		require.NoError(t, q.QueryRowContext(ctx,
			`SELECT COALESCE(SUM(EPOCH), 0) FROM MSP_CFG_SYNC_EPOCH WHERE RECURSO = 'visitas' AND ZONA_CLIENTE_ID = 0`).Scan(&global))
		var deLaZona int
		require.NoError(t, q.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM MSP_CFG_SYNC_EPOCH WHERE ZONA_CLIENTE_ID IN (?, ?)`, zona, zona+1).Scan(&deLaZona))
		require.Zero(t, deLaZona, "las zonas de la prueba no tienen epoch propio")

		ahora := firebird.ToWallClock(time.Now().UTC())
		// El global se sube 3 dentro de la transacción: en dev suele valer 0, y
		// con 0 un repositorio que olvidara sumar el global pasaría igual.
		res, err := q.ExecContext(ctx,
			`UPDATE MSP_CFG_SYNC_EPOCH SET EPOCH = ? WHERE RECURSO = 'visitas' AND ZONA_CLIENTE_ID = 0`, global+3)
		require.NoError(t, err)
		n, err := res.RowsAffected()
		require.NoError(t, err)
		require.Equal(t, int64(1), n, "control positivo: existe la fila global de visitas (migración 000068)")
		global += 3
		const insertEpoch = `INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT) VALUES (?, ?, ?, 'prueba de cobertura', ?)`
		_, err = q.ExecContext(ctx, insertEpoch, "visitas", zona, 5, ahora)
		require.NoError(t, err)
		_, err = q.ExecContext(ctx, insertEpoch, "tareas", zona, 70, ahora)
		require.NoError(t, err)

		sinCache := visitasfb.NewSyncEpochRepoWithTTL(pool, 0)
		e, err := sinCache.Efectivo(ctx, "visitas", zona)
		require.NoError(t, err)
		assert.Equal(t, global+5, e, "global + zona, sin el epoch de tareas")
		e, err = sinCache.Efectivo(ctx, "visitas", zona+1)
		require.NoError(t, err)
		assert.Equal(t, global, e, "zona sin fila propia = el global")

		conCache := visitasfb.NewSyncEpochRepo(pool) // TTL por omisión: 30 s
		e, err = conCache.Efectivo(ctx, "visitas", zona)
		require.NoError(t, err)
		require.Equal(t, global+5, e)

		_, err = q.ExecContext(ctx,
			`UPDATE MSP_CFG_SYNC_EPOCH SET EPOCH = 9 WHERE RECURSO = 'visitas' AND ZONA_CLIENTE_ID = ?`, zona)
		require.NoError(t, err)
		e, err = conCache.Efectivo(ctx, "visitas", zona)
		require.NoError(t, err)
		assert.Equal(t, global+5, e, "dentro del TTL sale de la caché")
		e, err = sinCache.Efectivo(ctx, "visitas", zona)
		require.NoError(t, err)
		assert.Equal(t, global+9, e, "con TTL 0 se relee")

		// Lectura que falla: un pool propio, cerrado después de una lectura
		// buena. La lectura buena usa la transacción del ctx; las de después,
		// sin transacción, intentan abrir una en el pool cerrado.
		cfg := fbtestutil.TestFirebirdConfig(t)
		cfg.PoolSize = 1
		cerrado, err := firebird.New(cfg)
		require.NoError(t, err)
		caido := visitasfb.NewSyncEpochRepoWithTTL(cerrado, 0)
		e, err = caido.Efectivo(ctx, "visitas", zona)
		require.NoError(t, err)
		require.Equal(t, global+9, e)
		require.NoError(t, cerrado.Close())

		e, err = caido.Efectivo(context.Background(), "visitas", zona)
		require.NoError(t, err, "con un valor previo, la falla sirve el último leído")
		assert.Equal(t, global+9, e)
		_, err = caido.Efectivo(context.Background(), "visitas", zona+1)
		require.Error(t, err, "sin valor previo, la falla es error")
	})
}
