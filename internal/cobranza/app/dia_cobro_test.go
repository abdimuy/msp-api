//nolint:misspell // cobranza vocabulary is Spanish per project convention.
package app_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/cobranza/app"
	"github.com/abdimuy/msp-api/internal/cobranza/domain"
)

type fakeDiaCobroRepo struct {
	ventas     []domain.VentaBaseDiaCobro
	pagos      map[int][]time.Time
	errV       error
	errP       error
	zonaV      int
	desdeV     time.Time
	desdeP     time.Time
	pagosDesde time.Time
	llamadas   int
}

func (f *fakeDiaCobroRepo) VentasDeZona(_ context.Context, zona int, desde time.Time) ([]domain.VentaBaseDiaCobro, error) {
	f.llamadas++
	f.zonaV, f.desdeV = zona, desde
	return f.ventas, f.errV
}

func (f *fakeDiaCobroRepo) PagosCobradosPorVenta(_ context.Context, _ int, desde, pagosDesde time.Time) (map[int][]time.Time, error) {
	f.desdeP, f.pagosDesde = desde, pagosDesde
	return f.pagos, f.errP
}

type fakeAcordados struct {
	out map[int]domain.DiaAcordado
	err error
	ids []int
}

func (f *fakeAcordados) DiasAcordados(_ context.Context, ids []int) (map[int]domain.DiaAcordado, error) {
	f.ids = ids
	return f.out, f.err
}

func ptrInt(i int) *int { return &i }

func cdmxLoc(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("America/Mexico_City")
	require.NoError(t, err)
	return loc
}

// sabados devuelve n pagos semanales en sábado (2026-08-08 es sábado), 10:00 CDMX.
func sabados(t *testing.T, n int) []time.Time {
	t.Helper()
	out := make([]time.Time, 0, n)
	for i := range n {
		out = append(out, time.Date(2026, time.August, 8, 10, 0, 0, 0, cdmxLoc(t)).AddDate(0, 0, 7*i).UTC())
	}
	return out
}

func nuevoServicioDiaCobro(t *testing.T, repo *fakeDiaCobroRepo, ac *fakeAcordados, now time.Time) *app.Service {
	t.Helper()
	svc := app.NewService(nil, nil, nil, fixedClock{T: now}, nil, nil, nil, nil, nil, nil)
	svc.WithDiaCobro(repo, ac, cdmxLoc(t))
	return svc
}

func TestDiaDeCobro_ArmaAcordadoYEstimacionPorVenta(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 11, 18, 40, 0, 0, time.UTC)
	repo := &fakeDiaCobroRepo{
		ventas: []domain.VentaBaseDiaCobro{
			{DoctoCCID: 30, DoctoPVID: ptrInt(300)},                // acordado + estimación
			{DoctoCCID: 10},                                        // solo estimación (sin PV)
			{DoctoCCID: 20, DoctoPVID: ptrInt(200)},                // solo acordado (2 pagos)
			{DoctoCCID: 40, DoctoPVID: ptrInt(400)},                // nada: no se manda
			{DoctoCCID: 50, DoctoPVID: ptrInt(500), Mensual: true}, // mensual con pagos: solo acordado
		},
		pagos: map[int][]time.Time{
			30: sabados(t, 6),
			10: sabados(t, 5),
			20: sabados(t, 2),
			50: sabados(t, 8),
		},
	}
	sab, _ := domain.AcordadoSemana("SABADO")
	mes, _ := domain.AcordadoMes(15)
	ac := &fakeAcordados{out: map[int]domain.DiaAcordado{300: sab, 200: sab, 500: mes}}
	svc := nuevoServicioDiaCobro(t, repo, ac, now)

	res, err := svc.DiaDeCobro(context.Background(), 77)
	require.NoError(t, err)

	assert.Equal(t, now, res.CalculadoEn)
	assert.Equal(t, 77, repo.zonaV)
	assert.True(t, repo.desdeV.Equal(now.AddDate(0, 0, -app.DefaultVentanaDias)), "misma ventana por defecto que /sync")
	assert.True(t, repo.desdeP.Equal(repo.desdeV), "ventas y pagos con la MISMA ventana de ventas")
	assert.True(t, repo.pagosDesde.Equal(now.AddDate(0, -domain.MesesHistorialDiaCobro, 0)), "pagos: últimos 6 meses")

	ids := make([]int, 0, len(res.Ventas))
	for _, v := range res.Ventas {
		ids = append(ids, v.DoctoCCID)
	}
	assert.Equal(t, []int{10, 20, 30, 50}, ids, "ordenadas por docto_cc_id; la 40 (nada) no se manda")

	byID := map[int]domain.VentaDiaCobro{}
	for _, v := range res.Ventas {
		byID[v.DoctoCCID] = v
	}
	assert.Nil(t, byID[10].Acordado)
	require.NotNil(t, byID[10].Estimacion)
	assert.Equal(t, 5, byID[10].Estimacion.PagosConsiderados)

	require.NotNil(t, byID[20].Acordado)
	assert.Nil(t, byID[20].Estimacion, "2 pagos: sin estimación")

	require.NotNil(t, byID[30].Acordado)
	require.NotNil(t, byID[30].Estimacion)

	require.NotNil(t, byID[50].Acordado)
	assert.Equal(t, 15, byID[50].Acordado.Mes)
	assert.Nil(t, byID[50].Estimacion, "mensual: nunca estimación")

	assert.ElementsMatch(t, []int{300, 200, 400, 500}, ac.ids, "solo pide los PV de las ventas que tienen")
}

func TestDiaDeCobro_ZonaSinVentas(t *testing.T) {
	t.Parallel()
	repo := &fakeDiaCobroRepo{}
	svc := nuevoServicioDiaCobro(t, repo, &fakeAcordados{}, time.Now().UTC())
	res, err := svc.DiaDeCobro(context.Background(), 1)
	require.NoError(t, err)
	assert.NotNil(t, res.Ventas, "lista vacía, no nula: el JSON debe ser []")
	assert.Empty(t, res.Ventas)
}

func TestDiaDeCobro_PropagaErroresSinResultadoParcial(t *testing.T) {
	t.Parallel()
	boom := errors.New("boom")
	ahora := time.Now().UTC()
	venta := []domain.VentaBaseDiaCobro{{DoctoCCID: 1, DoctoPVID: ptrInt(1)}}

	for nombre, tc := range map[string]struct {
		repo *fakeDiaCobroRepo
		ac   *fakeAcordados
	}{
		"ventas":    {&fakeDiaCobroRepo{errV: boom}, &fakeAcordados{}},
		"pagos":     {&fakeDiaCobroRepo{ventas: venta, errP: boom}, &fakeAcordados{}},
		"acordados": {&fakeDiaCobroRepo{ventas: venta}, &fakeAcordados{err: boom}},
	} {
		t.Run(nombre, func(t *testing.T) {
			t.Parallel()
			res, err := nuevoServicioDiaCobro(t, tc.repo, tc.ac, ahora).DiaDeCobro(context.Background(), 1)
			require.ErrorIs(t, err, boom)
			assert.Nil(t, res.Ventas)
		})
	}
}

func TestDiaDeCobro_SinCablearDevuelveError(t *testing.T) {
	t.Parallel()
	svc := app.NewService(nil, nil, nil, fixedClock{T: time.Now().UTC()}, nil, nil, nil, nil, nil, nil)
	_, err := svc.DiaDeCobro(context.Background(), 1)
	require.Error(t, err)
}
