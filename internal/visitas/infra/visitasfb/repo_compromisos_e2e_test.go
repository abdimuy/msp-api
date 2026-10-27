// Pruebas de integración del contrato de visitas 3 en el repositorio (P2
// Tarea 7): columnas de compromiso, UPDATED_AT estampado dentro de la
// transacción (spec §5.4.4-2), CREATED_BY, relleno compare-and-set (tabla
// 5.2.3) y lectura tolerante de filas legadas.
//
// Todas se revierten: casi todas corren en fbtestutil.WithTestTransaction, y
// TestE2E_Estampa_DentroDeLaTransaccion_EVIS043, que necesita que el
// repositorio abra SU transacción, la hace fallar después de leer el reloj
// para que RunInTx la revierta. Ninguna prueba de este archivo confirma.
//
//nolint:misspell // vocabulario español por convención del proyecto.
package visitasfb_test

import (
	"context"
	"database/sql"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
)

// relojFijo es un outbound.Clock que devuelve valores en secuencia (el último
// se repite). Milisegundos redondos: TIMESTAMP de Firebird guarda décimas de
// milisegundo.
type relojFijo struct {
	mu      sync.Mutex
	valores []time.Time
	llamado int
}

func (r *relojFijo) Now() time.Time {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := min(r.llamado, len(r.valores)-1)
	r.llamado++
	return r.valores[i]
}

func reloj(vs ...time.Time) *relojFijo { return &relojFijo{valores: vs} }

var (
	t1 = time.Date(2026, 10, 18, 17, 5, 9, 123_000_000, time.UTC)
	t2 = time.Date(2026, 10, 18, 17, 6, 0, 456_000_000, time.UTC)
)

func p[T any](v T) *T { return &v }

func promesaDe(t *testing.T, fecha string) *domain.Promesa {
	t.Helper()
	pr, err := domain.NuevaPromesa(p(13914738), p(fecha), p(int64(15000)))
	require.NoError(t, err)
	return pr
}

func citaDe(t *testing.T, fecha string, hora *string) *domain.Cita {
	t.Helper()
	c, err := domain.NuevaCita(p(fecha), hora)
	require.NoError(t, err)
	return c
}

// visitaCon arma una visita válida con los bloques dados. now es el "now" de
// la ENTIDAD (lo que el servicio toma antes de blobs y transacción).
func visitaCon(t *testing.T, now time.Time, by uuid.UUID, promFecha, citaFecha, citaHora *string) *domain.Visita {
	t.Helper()
	params := domain.CrearVisitaParams{
		ID:            uuid.New(),
		Cobrador:      markedCobrador("Gutiérrez Ortega, Rosa"),
		CobradorID:    42,
		Fecha:         now.Add(-time.Hour),
		FormaCobroID:  87327,
		Lat:           19.432608,
		Lng:           -99.133209,
		Nota:          "prometió pagar el viernes",
		TipoVisita:    string(testTipoVisita),
		ZonaClienteID: 7,
		ClienteID:     11486,
		CreatedBy:     by,
		Now:           now,
		PromesaFecha:  promFecha,
		CitaFecha:     citaFecha,
		CitaHora:      citaHora,
	}
	if promFecha != nil {
		params.PromesaVentaID = p(13914738)
		params.PromesaMontoCentavos = p(int64(15000))
	}
	v, err := domain.NewVisita(params)
	require.NoError(t, err)
	return v
}

func updatedAtCrudo(ctx context.Context, t *testing.T, pool *firebird.Pool, id uuid.UUID) sql.NullTime {
	t.Helper()
	var raw any
	require.NoError(t, firebird.GetQuerier(ctx, pool.DB).QueryRowContext(ctx,
		`SELECT UPDATED_AT FROM MSP_VISITAS WHERE ID = ?`, id.String()).Scan(&raw))
	nt, err := firebird.ScanNullUTCTime(raw)
	require.NoError(t, err)
	return nt
}

// TestE2E_Compromisos_IdaYVuelta — promesa y cita completas vuelven iguales,
// incluidas las fechas civiles en los bordes de E-VIS-014 (cambios de horario
// de EE. UU./MX histórico, fin de año). DATE se liga como texto y se lee con
// Format sin conversión de zona (condición dura de E-VIS-014).
//
// La zona del proceso se FIJA en cada subprueba (time.Local), porque el driver
// entrega el DATE como medianoche en time.Local: UTC, la del negocio (UTC−6) y
// una de desfase POSITIVO (Asia/Tokyo, UTC+9). Con desfase positivo, leer con
// .UTC() corre el día hacia atrás; con las otras dos no se nota, y por eso
// antes esa mutación sobrevivía salvo con TZ=Asia/Tokyo.
//
//nolint:paralleltest // serial: shares rollback-only tx y cambia time.Local.
func TestE2E_Compromisos_IdaYVuelta(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	original := time.Local
	t.Cleanup(func() { time.Local = original })
	for _, zona := range []string{"UTC", "America/Mexico_City", "Asia/Tokyo"} {
		loc, err := time.LoadLocation(zona)
		require.NoError(t, err)
		for _, fecha := range []string{"2026-03-08", "2026-04-05", "2026-10-25", "2026-11-01", "2026-12-31", "2027-01-01"} {
			t.Run(zona+"/"+fecha, func(t *testing.T) {
				time.Local = loc
				defer func() { time.Local = original }()
				idaYVuelta(t, pool, fecha)
			})
		}
	}
}

func diaSiguiente(t *testing.T, fecha string) string {
	t.Helper()
	d, err := time.Parse(time.DateOnly, fecha)
	require.NoError(t, err)
	return d.AddDate(0, 0, 1).Format(time.DateOnly)
}

func idaYVuelta(t *testing.T, pool *firebird.Pool, fecha string) {
	t.Helper()
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		by := uuid.New()
		repo := visitasfb.New(pool, reloj(t1))
		// La cita va un día después de la promesa: con fechas iguales, ligar
		// CITA_FECHA con la fecha de la promesa pasaba inadvertido.
		citaFecha := diaSiguiente(t, fecha)
		v := visitaCon(t, t1, by, p(fecha), p(citaFecha), p("23:30"))
		require.NoError(t, repo.Insert(ctx, v))

		got, err := repo.FindByID(ctx, v.ID())
		require.NoError(t, err)

		require.NotNil(t, got.Promesa())
		assert.True(t, v.Promesa().Igual(got.Promesa()), "promesa: %s", got.Promesa().Fecha())
		assert.Equal(t, fecha, got.Promesa().Fecha().String())
		require.NotNil(t, got.Cita())
		assert.True(t, v.Cita().Igual(got.Cita()))
		assert.Equal(t, citaFecha, got.Cita().Fecha().String())
		assert.Equal(t, "23:30", got.Cita().Hora().String())
		require.NotNil(t, got.CreatedBy())
		assert.Equal(t, by, *got.CreatedBy())
		require.NotNil(t, got.UpdatedAt())
		assert.True(t, t1.Equal(*got.UpdatedAt()), "UPDATED_AT %s", got.UpdatedAt())

		// A nivel SQL cada fecha es un DATE con su día exacto.
		var txtPromesa, txtCita string
		require.NoError(t, firebird.GetQuerier(ctx, pool.DB).QueryRowContext(ctx,
			`SELECT CAST(PROMESA_FECHA AS VARCHAR(10)), CAST(CITA_FECHA AS VARCHAR(10)) FROM MSP_VISITAS WHERE ID = ?`,
			v.ID().String()).Scan(&txtPromesa, &txtCita))
		assert.Equal(t, fecha, txtPromesa)
		assert.Equal(t, citaFecha, txtCita)
	})
}

// TestE2E_Compromisos_SinBloquesYSinUsuario — una visita sin compromiso deja
// las cinco columnas en NULL y, sin usuario (uuid.Nil), CREATED_BY en NULL.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_Compromisos_SinBloquesYSinUsuario(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := visitasfb.New(pool, reloj(t1))
		v := visitaCon(t, t1, uuid.Nil, nil, nil, nil)
		require.NoError(t, repo.Insert(ctx, v))

		got, err := repo.FindByID(ctx, v.ID())
		require.NoError(t, err)
		assert.Nil(t, got.Promesa())
		assert.Nil(t, got.Cita())
		assert.Nil(t, got.CreatedBy())

		var nulas int
		require.NoError(t, firebird.GetQuerier(ctx, pool.DB).QueryRowContext(ctx, `
SELECT IIF(PROMESA_VENTA_ID IS NULL, 1, 0) + IIF(PROMESA_FECHA IS NULL, 1, 0)
     + IIF(PROMESA_MONTO_CENTAVOS IS NULL, 1, 0) + IIF(CITA_FECHA IS NULL, 1, 0)
     + IIF(CITA_HORA IS NULL, 1, 0) + IIF(CREATED_BY IS NULL, 1, 0)
FROM MSP_VISITAS WHERE ID = ?`, v.ID().String()).Scan(&nulas))
		assert.Equal(t, 6, nulas)
	})
}

// TestE2E_Insert_UpdatedAtNoReusaElNowDeLaEntidad — RCI:100: el servicio toma
// su "now" ANTES de blobs y transacción. El repo nunca lo usa: UPDATED_AT es
// el de su propio reloj, leído dentro de la transacción.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_Insert_UpdatedAtNoReusaElNowDeLaEntidad(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		nowDeLaEntidad := t1.Add(-10 * time.Minute)
		repo := visitasfb.New(pool, reloj(t1))
		v := visitaCon(t, nowDeLaEntidad, uuid.New(), nil, nil, nil)
		require.NoError(t, repo.Insert(ctx, v))

		got := updatedAtCrudo(ctx, t, pool, v.ID())
		require.True(t, got.Valid)
		assert.True(t, t1.Equal(got.Time), "UPDATED_AT=%s; reloj del repo=%s; now de la entidad=%s", got.Time, t1, nowDeLaEntidad)
	})
}

// TestE2E_RellenarCompromiso_CASAfecta1YLuego0 — fila 2 de 5.2.3: el relleno
// es compare-and-set por bloque. La primera vez afecta 1 y mueve UPDATED_AT;
// la segunda, con otro valor, afecta 0 y no cambia nada (ni UPDATED_AT).
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_RellenarCompromiso_CASAfecta1YLuego0(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := visitasfb.New(pool, reloj(t1, t2, t2.Add(time.Minute)))
		v := visitaCon(t, t1, uuid.New(), nil, nil, nil)
		require.NoError(t, repo.Insert(ctx, v)) // UPDATED_AT = t1

		n, err := repo.RellenarCompromiso(ctx, v.ID(), promesaDe(t, "2026-10-20"), nil)
		require.NoError(t, err)
		assert.Equal(t, int64(1), n)
		assert.True(t, t2.Equal(updatedAtCrudo(ctx, t, pool, v.ID()).Time), "el relleno estampa UPDATED_AT")

		n, err = repo.RellenarCompromiso(ctx, v.ID(), promesaDe(t, "2026-10-21"), nil)
		require.NoError(t, err)
		assert.Equal(t, int64(0), n, "el bloque ya no es nulo: el CAS no aplica")
		assert.True(t, t2.Equal(updatedAtCrudo(ctx, t, pool, v.ID()).Time), "un CAS sin efecto no mueve UPDATED_AT")

		got, err := repo.FindByID(ctx, v.ID())
		require.NoError(t, err)
		assert.Equal(t, "2026-10-20", got.Promesa().Fecha().String(), "gana el primero")
		assert.Nil(t, got.Cita())
	})
}

// TestE2E_RellenarCompromiso_CASCitaAfecta1YLuego0 — el mismo compare-and-set
// para el bloque cita: la segunda vez, con otra hora, afecta 0 y la cita que
// ganó primero se queda (sin esta prueba quitar "AND CITA_FECHA IS NULL"
// sobrevivía).
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_RellenarCompromiso_CASCitaAfecta1YLuego0(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		repo := visitasfb.New(pool, reloj(t1, t2, t2.Add(time.Minute)))
		v := visitaCon(t, t1, uuid.New(), nil, nil, nil)
		require.NoError(t, repo.Insert(ctx, v))

		n, err := repo.RellenarCompromiso(ctx, v.ID(), nil, citaDe(t, "2026-10-18", p("16:30")))
		require.NoError(t, err)
		assert.Equal(t, int64(1), n)

		n, err = repo.RellenarCompromiso(ctx, v.ID(), nil, citaDe(t, "2026-10-19", p("09:00")))
		require.NoError(t, err)
		assert.Equal(t, int64(0), n, "la cita ya no es nula: el CAS no aplica")
		assert.True(t, t2.Equal(updatedAtCrudo(ctx, t, pool, v.ID()).Time), "un CAS sin efecto no mueve UPDATED_AT")

		got, err := repo.FindByID(ctx, v.ID())
		require.NoError(t, err)
		require.NotNil(t, got.Cita())
		assert.Equal(t, "2026-10-18", got.Cita().Fecha().String(), "gana la primera")
		assert.Equal(t, "16:30", got.Cita().Hora().String())
		assert.Nil(t, got.Promesa())
	})
}

// TestE2E_RellenarCompromiso_LosDosBloquesEnUnaTransaccion — promesa y cita
// nulas: una llamada, dos UPDATE, 2 filas afectadas, un solo UPDATED_AT.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_RellenarCompromiso_LosDosBloquesEnUnaTransaccion(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		rl := reloj(t1, t2, t2.Add(time.Minute))
		repo := visitasfb.New(pool, rl)
		v := visitaCon(t, t1, uuid.New(), nil, nil, nil)
		require.NoError(t, repo.Insert(ctx, v))

		n, err := repo.RellenarCompromiso(ctx, v.ID(), promesaDe(t, "2026-10-20"), citaDe(t, "2026-10-18", nil))
		require.NoError(t, err)
		assert.Equal(t, int64(2), n)
		assert.Equal(t, 2, rl.llamado, "un solo now para los dos bloques")
		got, err := repo.FindByID(ctx, v.ID())
		require.NoError(t, err)
		require.NotNil(t, got.Cita())
		assert.Nil(t, got.Cita().Hora(), "cita sin hora")
		assert.True(t, t2.Equal(*got.UpdatedAt()))
	})
}

// TestE2E_Lectura_ColumnasNulasDeFilasLegadas — la tabla permite NULL en
// COBRADOR_ID, FORMA_COBRO_ID, LAT, LNG y ZONA_CLIENTE_ID; una fila legada
// así se lee con ceros (antes el scan fallaba), y sin UPDATED_AT/CREATED_BY.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_Lectura_ColumnasNulasDeFilasLegadas(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
		q := firebird.GetQuerier(ctx, pool.DB)
		// La premisa "la tabla los permite nulos" sale del texto de la 000047;
		// la tabla real puede ser la heredada de Node (E-VIS-021). En el
		// artefacto de pruebas las cinco son NOT NULL (E-VIS-044). Se mira el
		// catálogo y solo se dejan en NULL las columnas que lo admiten.
		cols := []string{"COBRADOR_ID", "FORMA_COBRO_ID", "LAT", "LNG", "ZONA_CLIENTE_ID"}
		valores := map[string]any{"COBRADOR_ID": 42, "FORMA_COBRO_ID": 87327, "LAT": 19.43, "LNG": -99.13, "ZONA_CLIENTE_ID": 7}
		var nulas []string
		for _, c := range cols {
			var flag sql.NullInt32
			require.NoError(t, q.QueryRowContext(ctx, `SELECT RDB$NULL_FLAG FROM RDB$RELATION_FIELDS
WHERE RDB$RELATION_NAME = 'MSP_VISITAS' AND RDB$FIELD_NAME = ?`, c).Scan(&flag))
			if !flag.Valid || flag.Int32 == 0 {
				nulas = append(nulas, c)
				valores[c] = nil
			}
		}
		t.Logf("MEDICION columnas que admiten NULL en esta base: %v", nulas)
		if len(nulas) == 0 {
			t.Skip("en esta base las cinco columnas son NOT NULL: no hay fila legada con NULL que leer")
		}
		id := uuid.New()
		_, err := q.ExecContext(ctx, `
INSERT INTO MSP_VISITAS (ID, COBRADOR, FECHA, TIPO_VISITA, CLIENTE_ID,
  COBRADOR_ID, FORMA_COBRO_ID, LAT, LNG, ZONA_CLIENTE_ID)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id.String(), markedCobrador("Legado Node"), firebird.ToWallClock(t1),
			string(testTipoVisita), 11486, valores["COBRADOR_ID"], valores["FORMA_COBRO_ID"], valores["LAT"],
			valores["LNG"], valores["ZONA_CLIENTE_ID"])
		require.NoError(t, err)

		got, err := visitasfb.New(pool, reloj(t2)).FindByID(ctx, id)
		require.NoError(t, err)
		leidos := map[string]any{
			"COBRADOR_ID": got.CobradorID(), "FORMA_COBRO_ID": got.FormaCobroID(),
			"LAT": got.Lat(), "LNG": got.Lng(), "ZONA_CLIENTE_ID": got.ZonaClienteID(),
		}
		for _, c := range nulas {
			assert.Zero(t, leidos[c], c)
		}
		assert.Nil(t, got.UpdatedAt())
		assert.Nil(t, got.CreatedBy())
		assert.Nil(t, got.Promesa())
		assert.Nil(t, got.Cita())
	})
}

// TestE2E_Lectura_CompromisoInvalidoNoTumbaLaLectura — una fila con un
// compromiso que el dominio rechaza (monto ≤ 0, hora mal formada, promesa sin
// fecha) se lee igual: el bloque queda nulo (y se registra
// visitas.lectura.compromiso_invalido). Una fila rara no tumba el sync.
//
//nolint:paralleltest // serial: shares rollback-only tx.
func TestE2E_Lectura_CompromisoInvalidoNoTumbaLaLectura(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	casos := []struct {
		nombre                        string
		ventaID, monto                any
		promFecha, citaFecha, citaHor any
		quierePromesa, quiereCita     bool
	}{
		{"monto negativo", 13914738, -5, "2026-10-20", nil, nil, false, false},
		{"promesa sin fecha", 13914738, nil, nil, nil, nil, false, false},
		{"hora mal formada", nil, nil, nil, "2026-10-18", "9:5", false, false},
		{"cita sin fecha", nil, nil, nil, nil, "16:30", false, false},
		{"válida (control positivo)", 13914738, 100, "2026-10-20", "2026-10-18", "16:30", true, true},
	}
	for _, tc := range casos {
		t.Run(tc.nombre, func(t *testing.T) {
			fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
				id := uuid.New()
				_, err := firebird.GetQuerier(ctx, pool.DB).ExecContext(ctx, `
INSERT INTO MSP_VISITAS (ID, COBRADOR, FECHA, TIPO_VISITA, CLIENTE_ID,
  COBRADOR_ID, FORMA_COBRO_ID, LAT, LNG, ZONA_CLIENTE_ID,
  PROMESA_VENTA_ID, PROMESA_FECHA, PROMESA_MONTO_CENTAVOS, CITA_FECHA, CITA_HORA)
VALUES (?, ?, ?, ?, ?, 42, 87327, 19.43, -99.13, 7, ?, ?, ?, ?, ?)`, id.String(), markedCobrador("Legado"), firebird.ToWallClock(t1),
					string(testTipoVisita), 11486, tc.ventaID, tc.promFecha, tc.monto, tc.citaFecha, tc.citaHor)
				require.NoError(t, err)

				got, err := visitasfb.New(pool, reloj(t2)).FindByID(ctx, id)
				require.NoError(t, err, "la lectura nunca falla por un compromiso raro")
				assert.Equal(t, tc.quierePromesa, got.Promesa() != nil)
				assert.Equal(t, tc.quiereCita, got.Cita() != nil)
			})
		})
	}
}

// TestE2E_Estampa_DentroDeLaTransaccion_EVIS043 — spec §5.4.4-2: el reloj del
// repo se lee DESPUÉS de que su transacción existe en el servidor. El reloj de
// prueba, al ser llamado, mira MON$TRANSACTIONS desde otra conexión: debe
// haber una transacción de lectura-escritura nueva (respecto de una foto
// tomada justo antes) con MON$TIMESTAMP ≤ el now que devuelve. MON$TIMESTAMP
// se lee crudo con .UTC() (E-VIS-019).
//
// Adenda E-VIS-043 (2026-10-20): que la transacción exista NO distingue el
// orden. El driver la abre en el servidor ya en el BEGIN, así que el mutante
// que lee el reloj ANTES de la lectura trivial quedaba verde (MEDIDO, 3 de 3).
// Lo que sí lo distingue es MON$RECORD_STATS: cuando se lee el reloj, alguna
// transacción nueva tiene que llevar ya al menos una lectura de registro (la
// de RDB$DATABASE de iniciarTxSQL); con el mutante todas tienen 0. Mismo
// método que E-VIS-095 para tareas.
//
// Sin COMMIT: el repo tiene que abrir SU transacción (dentro de
// WithTestTransaction el reloj vería la de la prueba y pasaría siempre), así
// que la escritura se hace fallar DESPUÉS de leer el reloj y RunInTx revierte.
// La falla: COBRADOR_ID = MaxInt32+1 en una columna INTEGER, que el servidor
// rechaza al ejecutar el INSERT (-303). Desde P2 Tarea 8 NewVisita ya no deja
// pasar ese valor (E-VIS-045, E-VIS-046), así que la visita se arma con
// RehydrateVisita, que no valida: el repositorio recibe lo que el dominio ya
// no produce y la sentencia que el servidor rechaza sigue siendo la misma, la
// que corre DESPUÉS del reloj. Nunca un COMMIT.
//
//nolint:paralleltest // serial: observa MON$TRANSACTIONS.
func TestE2E_Estampa_DentroDeLaTransaccion_EVIS043(t *testing.T) {
	requireFBEnv(t)
	pool := fbtestutil.NewTestFirebirdPool(t)
	ctx := context.Background()

	promesa, err := domain.NuevaPromesa(nil, p("2026-10-20"), nil)
	require.NoError(t, err)
	// El dominio rechaza este COBRADOR_ID (control: la falla forzada no puede
	// venir de NewVisita, tiene que venir del servidor).
	_, errDominio := domain.NewVisita(domain.CrearVisitaParams{
		ID: uuid.New(), Cobrador: "x", CobradorID: math.MaxInt32 + 1, Fecha: t1.Add(-time.Hour),
		TipoVisita: string(testTipoVisita), ClienteID: 11486, Now: t1,
	})
	require.ErrorIs(t, errDominio, domain.ErrVisitaCobradorIDFueraDeRango)
	quien := uuid.New()
	v := domain.RehydrateVisita(domain.RehydrateVisitaParams{
		ID:         uuid.New(),
		Cobrador:   markedCobrador("Gutiérrez Ortega, Rosa"),
		CobradorID: math.MaxInt32 + 1,
		Fecha:      t1.Add(-time.Hour),
		TipoVisita: string(testTipoVisita),
		ClienteID:  11486,
		Promesa:    promesa,
		CreatedBy:  &quien,
	})

	antes := transaccionesRW(ctx, t, pool)
	espia := &relojEspia{t: t, pool: pool, antes: antes}
	repo := visitasfb.New(pool, espia)

	err = repo.Insert(ctx, v)
	require.Error(t, err, "el INSERT tiene que fallar después del reloj para que la transacción se revierta")
	require.NotErrorIs(t, err, domain.ErrVisitaYaExiste)

	require.Equal(t, 1, espia.llamadas, "el reloj se leyó una vez, antes de la sentencia que falla")
	require.NotEmpty(t, espia.nuevas, "cuando se leyó el reloj NO había transacción nueva: el now se tomó antes de abrirla")
	maxLecturas := int64(0)
	for _, n := range espia.lecturas {
		maxLecturas = max(maxLecturas, n)
	}
	t.Logf("MEDICION E-VIS-043 adenda: lecturas de registro de las transacciones nuevas al leer el reloj = %v", espia.lecturas)
	assert.Positive(t, maxLecturas,
		"E-VIS-043 adenda: al leer el reloj la transacción todavía no hizo la lectura trivial")
	for id, inicio := range espia.nuevas {
		assert.False(t, inicio.After(espia.devuelto.Add(time.Second)),
			"tx %d empezó %s, después del now %s", id, inicio, espia.devuelto)
	}
	_, err = repo.FindByID(ctx, v.ID())
	require.ErrorIs(t, err, domain.ErrVisitaNoEncontrada, "revertida: no quedó fila")
	t.Logf("MEDICION estampa: transacciones nuevas al leer el reloj=%v now=%s error=%v", espia.nuevas, espia.devuelto, err)
}

type relojEspia struct {
	t        *testing.T
	pool     *firebird.Pool
	antes    map[int64]time.Time
	llamadas int
	nuevas   map[int64]time.Time
	lecturas map[int64]int64
	devuelto time.Time
}

func (r *relojEspia) Now() time.Time {
	r.llamadas++
	ahora := transaccionesRW(context.Background(), r.t, r.pool)
	r.nuevas = map[int64]time.Time{}
	for id, inicio := range ahora {
		if _, ya := r.antes[id]; !ya {
			r.nuevas[id] = inicio
		}
	}
	r.lecturas = map[int64]int64{}
	for id, n := range lecturasDeRegistroRW(context.Background(), r.t, r.pool) {
		if _, ya := r.antes[id]; !ya {
			r.lecturas[id] = n
		}
	}
	r.devuelto = time.Now().UTC()
	return r.devuelto
}

// lecturasDeRegistroRW cuenta, por transacción de lectura-escritura abierta
// distinta de la propia, sus lecturas de registro (secuenciales + por índice)
// en MON$RECORD_STATS (adenda E-VIS-043, mismo método que E-VIS-095).
func lecturasDeRegistroRW(ctx context.Context, t *testing.T, pool *firebird.Pool) map[int64]int64 {
	t.Helper()
	out := map[int64]int64{}
	require.NoError(t, firebird.RunInReadTx(ctx, pool.DB, func(ctx context.Context) error {
		rows, err := firebird.GetQuerier(ctx, pool.DB).QueryContext(ctx, `
SELECT t.MON$TRANSACTION_ID, COALESCE(s.MON$RECORD_SEQ_READS, 0) + COALESCE(s.MON$RECORD_IDX_READS, 0)
FROM MON$TRANSACTIONS t LEFT JOIN MON$RECORD_STATS s ON s.MON$STAT_ID = t.MON$STAT_ID
WHERE t.MON$STATE IN (0, 1) AND t.MON$READ_ONLY = 0 AND t.MON$TRANSACTION_ID <> CURRENT_TRANSACTION`)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id, n int64
			if err := rows.Scan(&id, &n); err != nil {
				return err
			}
			out[id] = n
		}
		return rows.Err()
	}))
	return out
}

// transaccionesRW lee, desde una transacción propia, las transacciones de
// lectura-escritura ABIERTAS distintas de ella. MON$TIMESTAMP crudo + .UTC()
// (E-VIS-019).
//
// MON$STATE IN (0, 1), no "= 1": medido en el Firebird desechable de esta
// tarea (4.0.2, 2026-10-18), una transacción abierta ENTRE sentencias se ve
// con MON$STATE = 0 (idle); 1 solo la que está ejecutando una sentencia en
// ese instante (la propia consulta, por ejemplo). Con "= 1" esta prueba no
// veía la transacción del repo. Ver el hallazgo en el reporte de la Tarea 7:
// el filtro que el spec §5.4.4-1 copia de la marca de pagos tiene la misma
// forma (E-VIS-043).
func transaccionesRW(ctx context.Context, t *testing.T, pool *firebird.Pool) map[int64]time.Time {
	t.Helper()
	out := map[int64]time.Time{}
	require.NoError(t, firebird.RunInReadTx(ctx, pool.DB, func(ctx context.Context) error {
		rows, err := firebird.GetQuerier(ctx, pool.DB).QueryContext(ctx, `
SELECT MON$TRANSACTION_ID, MON$TIMESTAMP FROM MON$TRANSACTIONS
WHERE MON$STATE IN (0, 1) AND MON$READ_ONLY = 0 AND MON$TRANSACTION_ID <> CURRENT_TRANSACTION`)
		if err != nil {
			return err
		}
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var id int64
			var ts time.Time
			if err := rows.Scan(&id, &ts); err != nil {
				return err
			}
			out[id] = ts.UTC()
		}
		return rows.Err()
	}))
	return out
}
