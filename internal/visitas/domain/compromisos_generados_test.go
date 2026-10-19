package domain_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// Paridad Go↔Kotlin con historiales generados (plan visitas P2, Tarea 17; I5;
// H-t17-1). Los 1000 historiales salen, con semillas fijas, la mitad (1..500)
// del MISMO generador de las propiedades (genHistorial) y la otra mitad
// (501..1000) de genHistorialFrontera, que apunta a los bordes de la regla; se escriben en el formato de
// testdata/compromisos/ con el resultado de Go como "esperado", y msp-app-kt
// los corre contra Compromisos.kt en `generadosCoincidenConGo` (con
// MSP_API_DIR apuntando a este repo). Toda discrepancia se congela como caso
// nuevo NNN-generado-<semilla>.json en testdata/compromisos/.
//
// Sin COMPROMISOS_GENERADOS=1 la prueba escribe en un directorio temporal: así
// corre en CI y en lefthook sin ensuciar el repo, y aun así comprueba que cada
// archivo generado lo acepta el parser estricto y deriva lo que dice.
const (
	dirCompromisosGenerados = "../../../testdata/compromisos-generados"
	historialesGenerados    = 1000
)

func casoGeneradoJSON(semilla int, h historial, resultado map[int]domain.CompromisoVigente) casoCompromisoJSON {
	ptr := func(s string) *string { return &s }
	falso := false
	ahora := h.hoy.InicioEn(h.loc).Add(12 * time.Hour).Format(time.RFC3339)
	c := casoCompromisoJSON{
		Nombre:   fmt.Sprintf("generado por rapid, semilla %d (paridad Go-Kotlin, H-t17-1)", semilla),
		Hoy:      h.hoy.String(),
		Ahora:    ahora,
		Zona:     h.loc.String(),
		Cuentas:  []cuentaJSON{},
		Visitas:  []visitaJSON{},
		Pagos:    []pagoJSON{},
		Esperado: []compromisoEsperadoJS{},
	}
	for _, cu := range h.cuentas {
		c.Cuentas = append(c.Cuentas, cuentaJSON{VentaID: &cu.VentaID, ClienteID: &cu.ClienteID})
	}
	for _, v := range h.visitas {
		vj := visitaJSON{
			ID:         ptr(v.ID),
			ClienteID:  &v.ClienteID,
			VentaID:    v.VentaID,
			TipoVisita: ptr(v.TipoVisita),
			Instante:   ptr(v.Instante.UTC().Format(time.RFC3339)),
		}
		if v.Promesa != nil {
			vj.Promesa = &promesaJSON{
				VentaID:       v.Promesa.VentaID(),
				Fecha:         ptr(v.Promesa.Fecha().String()),
				MontoCentavos: v.Promesa.MontoCentavos(),
			}
		}
		if v.Cita != nil {
			cj := &citaJSON{Fecha: ptr(v.Cita.Fecha().String())}
			if hc := v.Cita.Hora(); hc != nil {
				cj.Hora = ptr(hc.String())
			}
			vj.Cita = cj
		}
		c.Visitas = append(c.Visitas, vj)
	}
	for _, p := range h.pagos {
		pj := pagoJSON{
			VentaID:        &p.VentaID,
			Fecha:          ptr(p.Fecha.String()),
			Rechazado:      &p.Rechazado,
			LocalPendiente: &falso,
		}
		if p.Instante != nil {
			pj.Instante = ptr(p.Instante.UTC().Format(time.RFC3339))
		}
		c.Pagos = append(c.Pagos, pj)
	}
	ventas := make([]int, 0, len(resultado))
	for venta := range resultado {
		ventas = append(ventas, venta)
	}
	sort.Ints(ventas)
	for _, venta := range ventas {
		cv := resultado[venta]
		e := compromisoEsperadoJS{
			VentaID:       &cv.VentaID,
			VisitaID:      ptr(cv.VisitaID),
			Tipo:          ptr(string(cv.Tipo)),
			Estado:        ptr(string(cv.Estado)),
			Dia:           ptr(cv.Dia.String()),
			MontoCentavos: cv.MontoCentavos,
			Columna:       ptr(string(domain.ColumnaSugeridaDe(cv))),
		}
		if cv.Hora != nil {
			e.Hora = ptr(cv.Hora.String())
		}
		c.Esperado = append(c.Esperado, e)
	}
	return c
}

// genHistorialFrontera concentra el historial en cuatro días y en los bordes de
// la regla, donde el generador de las propiedades casi nunca cae: empates de
// instante (rejilla de 30 min), visitas justo al inicio de la cita (la hora de
// la cita cae en la misma rejilla), pagos un segundo antes, en el instante o un
// segundo después de una visita, pagos sin hora del día civil de una visita o
// del anterior, instantes alrededor de la medianoche local y promesas a hoy−16
// .. hoy+3 (la gracia de 14 días).
func genHistorialFrontera(loc *time.Location) *rapid.Generator[historial] {
	base := time.Date(2026, 10, 10, 0, 0, 0, 0, loc)
	return rapid.Custom(func(rt *rapid.T) historial {
		var h historial
		h.loc = loc
		h.hoy = domain.FechaCivilDe(base.AddDate(0, 0, rapid.IntRange(0, 8).Draw(rt, "hoy")), loc)
		diaRel := func(desde, hasta int, etiqueta string) domain.FechaCivil {
			return domain.FechaCivilDe(h.hoy.InicioEn(loc).In(loc).AddDate(0, 0, rapid.IntRange(desde, hasta).Draw(rt, etiqueta)), loc)
		}
		ranura := func(etiqueta string) time.Time {
			return base.Add(time.Duration(rapid.IntRange(0, 4*48).Draw(rt, etiqueta)) * 30 * time.Minute).UTC()
		}
		nVentas := rapid.IntRange(1, 3).Draw(rt, "nVentas")
		for v := 1; v <= nVentas; v++ {
			h.cuentas = append(h.cuentas, domain.CuentaCompromiso{VentaID: v, ClienteID: rapid.IntRange(1, 2).Draw(rt, "cliente")})
		}
		tipos := domain.TiposVisitaValidos()
		var iniciosDeCita []time.Time
		nVisitas := rapid.IntRange(1, 8).Draw(rt, "nVisitas")
		for i := range nVisitas {
			v := domain.VisitaCompromiso{
				ID:         fmt.Sprintf("00000000-0000-3000-8000-%012d", rapid.IntRange(0, 9).Draw(rt, "id")*100+i),
				ClienteID:  rapid.IntRange(1, 2).Draw(rt, "vcliente"),
				TipoVisita: string(rapid.SampledFrom(tipos).Draw(rt, "tipo")),
				Instante:   ranura("instante"),
			}
			// Una visita alrededor del inicio de una cita anterior: el borde ≥ del
			// punto 5 (−1 s, 0, +1 s) y el desfase de la zona (−6 h es el inicio
			// leído en UTC).
			if len(iniciosDeCita) > 0 && rapid.IntRange(0, 2).Draw(rt, "alInicio") == 0 {
				inicio := iniciosDeCita[rapid.IntRange(0, len(iniciosDeCita)-1).Draw(rt, "cual")]
				desfases := []time.Duration{-6 * time.Hour, -3 * time.Hour, -time.Second, 0, time.Second}
				v.Instante = inicio.Add(rapid.SampledFrom(desfases).Draw(rt, "desfase"))
			}
			if rapid.IntRange(0, 3).Draw(rt, "conVenta") > 0 {
				venta := rapid.IntRange(1, 3).Draw(rt, "vventa")
				v.VentaID = &venta
			}
			if rapid.IntRange(0, 2).Draw(rt, "conPromesa") > 0 {
				f := diaRel(-16, 3, "pfecha").String()
				var pv *int
				if rapid.IntRange(0, 2).Draw(rt, "pconVenta") > 0 {
					x := rapid.IntRange(1, 3).Draw(rt, "pventa")
					pv = &x
				}
				var monto *int64
				if rapid.Bool().Draw(rt, "pconMonto") {
					m := rapid.Int64Range(1, 100_000).Draw(rt, "monto")
					monto = &m
				}
				p, err := domain.NuevaPromesa(pv, &f, monto)
				if err != nil {
					rt.Fatalf("promesa generada inválida: %v", err)
				}
				v.Promesa = p
			}
			if rapid.IntRange(0, 3).Draw(rt, "conCita") == 0 {
				// En la rejilla de las visitas, o a hoy−16 .. hoy+3 (la gracia).
				inicio := ranura("cinicio").In(loc)
				if rapid.Bool().Draw(rt, "citaPorGracia") {
					inicio = diaRel(-16, 3, "cdia").InicioEn(loc).Add(time.Duration(rapid.IntRange(0, 47).Draw(rt, "cmedia")) * 30 * time.Minute).In(loc)
				}
				var empieza time.Time
				v.Cita, empieza = citaFrontera(rt, inicio, loc)
				iniciosDeCita = append(iniciosDeCita, empieza)
			}
			h.visitas = append(h.visitas, v)
		}
		nPagos := rapid.IntRange(0, 4).Draw(rt, "nPagos")
		for range nPagos {
			p := domain.PagoCompromiso{
				VentaID:   rapid.IntRange(1, 3).Draw(rt, "pagoVenta"),
				Rechazado: rapid.IntRange(0, 3).Draw(rt, "rech") == 0,
			}
			junto := h.visitas[rapid.IntRange(0, len(h.visitas)-1).Draw(rt, "junto")].Instante
			if rapid.Bool().Draw(rt, "conHora") {
				t := junto.Add(time.Duration(rapid.IntRange(-1, 1).Draw(rt, "delta")) * time.Second)
				p.Instante = &t
				p.Fecha = domain.FechaCivilDe(t, loc)
			} else {
				p.Fecha = domain.FechaCivilDe(junto.In(loc).AddDate(0, 0, rapid.IntRange(-1, 0).Draw(rt, "pdia")), loc)
			}
			h.pagos = append(h.pagos, p)
		}
		return h
	})
}

// citaFrontera arma una cita en el día de inicio, con su hora o sin hora, y
// devuelve el instante (UTC) en que empieza.
func citaFrontera(rt *rapid.T, inicio time.Time, loc *time.Location) (*domain.Cita, time.Time) {
	f := domain.FechaCivilDe(inicio, loc).String()
	var hora *string
	if rapid.Bool().Draw(rt, "cconHora") {
		s := inicio.In(loc).Format("15:04")
		hora = &s
	} else {
		inicio = domain.FechaCivilDe(inicio, loc).InicioEn(loc)
	}
	c, err := domain.NuevaCita(&f, hora)
	if err != nil {
		rt.Fatalf("cita generada inválida: %v", err)
	}
	return c, inicio.UTC()
}

func TestCompromisos_RapidGeneraCasosParaKotlin(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	dir := t.TempDir()
	if os.Getenv("COMPROMISOS_GENERADOS") == "1" {
		dir = dirCompromisosGenerados
		require.NoError(t, os.RemoveAll(dir))
		require.NoError(t, os.MkdirAll(dir, 0o750))
	}
	// La mitad con el generador de las propiedades, la otra mitad en la frontera.
	gen, frontera := genHistorial(loc), genHistorialFrontera(loc)
	conEntrada, estados := 0, map[string]bool{}
	for semilla := 1; semilla <= historialesGenerados; semilla++ {
		h := gen.Example(semilla)
		if semilla > historialesGenerados/2 {
			h = frontera.Example(semilla)
		}
		resultado := derivar(h)
		b, err := json.MarshalIndent(casoGeneradoJSON(semilla, h, resultado), "", "  ")
		require.NoError(t, err)
		b = append(b, '\n')
		// Tres dígitos como exige el formato del juego; la semilla completa
		// va en el nombre y lo hace único.
		nombre := fmt.Sprintf("%03d-generado-%d.json", semilla%1000, semilla)
		require.Regexp(t, nombreCasoCompromiso, nombre)
		require.NoError(t, os.WriteFile(filepath.Join(dir, nombre), b, 0o600))

		// Ida y vuelta: el parser estricto del juego compartido acepta el
		// archivo y la derivación del archivo es la del historial.
		c, err := parsearCasoCompromiso(b)
		require.NoError(t, err, nombre)
		got := domain.DerivarCompromisos(c.cuentas, c.visitas, c.pagos, c.hoy, c.loc)
		require.Len(t, got, len(c.esperado), nombre)
		for venta, e := range c.esperado {
			assert.Equal(t, e.vigente, got[venta], "%s venta %d", nombre, venta)
			estados[string(e.vigente.Estado)] = true
		}
		if len(resultado) > 0 {
			conEntrada++
		}
	}
	casos, err := listarCasosCompromisos(dir)
	require.NoError(t, err)
	assert.Len(t, casos, historialesGenerados)
	// El juego generado no es verde por vacío: la mayoría trae entradas y salen
	// los seis estados.
	assert.Greater(t, conEntrada, historialesGenerados/2, "historiales con alguna entrada")
	for _, e := range domain.EstadosCompromiso() {
		assert.True(t, estados[string(e)], "ningún generado produce %s", e)
	}
}
