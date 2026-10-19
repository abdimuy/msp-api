package domain_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"pgregory.net/rapid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// ─── Generador de historiales ────────────────────────────────────────────────

type historial struct {
	cuentas []domain.CuentaCompromiso
	visitas []domain.VisitaCompromiso
	pagos   []domain.PagoCompromiso
	hoy     domain.FechaCivil
	loc     *time.Location
}

var origenHistorial = time.Date(2026, 9, 1, 6, 0, 0, 0, time.UTC)

func genFecha(rt *rapid.T, etiqueta string) domain.FechaCivil {
	d := rapid.IntRange(0, 60).Draw(rt, etiqueta)
	return domain.FechaCivilDe(origenHistorial.AddDate(0, 0, d), time.UTC)
}

func genInstante(rt *rapid.T, etiqueta string) time.Time {
	// Saltos de 30 min en 45 días: provoca empates de instante a propósito.
	return origenHistorial.Add(time.Duration(rapid.IntRange(0, 45*48).Draw(rt, etiqueta)) * 30 * time.Minute)
}

func genHistorial(loc *time.Location) *rapid.Generator[historial] {
	return rapid.Custom(func(rt *rapid.T) historial {
		var h historial
		h.loc = loc
		h.hoy = genFecha(rt, "hoy")
		nVentas := rapid.IntRange(1, 6).Draw(rt, "nVentas")
		for v := 1; v <= nVentas; v++ {
			h.cuentas = append(h.cuentas, domain.CuentaCompromiso{VentaID: v, ClienteID: rapid.IntRange(1, 3).Draw(rt, "cliente")})
		}
		tipos := domain.TiposVisitaValidos()
		nVisitas := rapid.IntRange(0, 12).Draw(rt, "nVisitas")
		for i := range nVisitas {
			v := domain.VisitaCompromiso{
				ID:         fmt.Sprintf("00000000-0000-3000-8000-%012d", rapid.IntRange(0, 999).Draw(rt, "id")*1000+i),
				ClienteID:  rapid.IntRange(1, 4).Draw(rt, "vcliente"),
				TipoVisita: string(rapid.SampledFrom(tipos).Draw(rt, "tipo")),
				Instante:   genInstante(rt, "instante"),
			}
			if rapid.Bool().Draw(rt, "conVenta") {
				venta := rapid.IntRange(1, 7).Draw(rt, "vventa")
				v.VentaID = &venta
			}
			if rapid.IntRange(0, 2).Draw(rt, "conPromesa") == 0 {
				f := genFecha(rt, "pfecha").String()
				var pv *int
				if rapid.Bool().Draw(rt, "pconVenta") {
					x := rapid.IntRange(1, 7).Draw(rt, "pventa")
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
			if rapid.IntRange(0, 2).Draw(rt, "conCita") == 0 {
				f := genFecha(rt, "cfecha").String()
				var hora *string
				if rapid.Bool().Draw(rt, "cconHora") {
					s := fmt.Sprintf("%02d:%02d", rapid.IntRange(0, 23).Draw(rt, "hh"), rapid.IntRange(0, 59).Draw(rt, "mm"))
					hora = &s
				}
				c, err := domain.NuevaCita(&f, hora)
				if err != nil {
					rt.Fatalf("cita generada inválida: %v", err)
				}
				v.Cita = c
			}
			h.visitas = append(h.visitas, v)
		}
		nPagos := rapid.IntRange(0, 8).Draw(rt, "nPagos")
		for range nPagos {
			p := domain.PagoCompromiso{
				VentaID:   rapid.IntRange(1, 7).Draw(rt, "pagoVenta"),
				Rechazado: rapid.IntRange(0, 3).Draw(rt, "rech") == 0,
			}
			if rapid.Bool().Draw(rt, "conHora") {
				t := genInstante(rt, "pinstante")
				p.Instante = &t
				p.Fecha = domain.FechaCivilDe(t, loc)
			} else {
				p.Fecha = genFecha(rt, "pagoFecha")
			}
			h.pagos = append(h.pagos, p)
		}
		return h
	})
}

func derivar(h historial) map[int]domain.CompromisoVigente {
	return domain.DerivarCompromisos(h.cuentas, h.visitas, h.pagos, h.hoy, h.loc)
}

// ─── Propiedades (E-VIS-036) ─────────────────────────────────────────────────

// (a) total: ninguna venta fuera de cuentas aparece; cada entrada viene de una
// visita del historial que aplica a esa venta, y su columna es coherente.
func TestDerivar_Propiedad_SoloVentasDeCuentas_EVIS036(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	rapid.Check(t, func(rt *rapid.T) {
		h := genHistorial(loc).Draw(rt, "h")
		clienteDe := map[int]int{}
		for _, c := range h.cuentas {
			clienteDe[c.VentaID] = c.ClienteID
		}
		visitas := map[string]domain.VisitaCompromiso{}
		for _, v := range h.visitas {
			visitas[v.ID] = v
		}
		for venta, cv := range derivar(h) {
			cliente, ok := clienteDe[venta]
			if !ok {
				rt.Fatalf("venta %d no está en cuentas", venta)
			}
			if cv.VentaID != venta {
				rt.Fatalf("clave %d y VentaID %d difieren", venta, cv.VentaID)
			}
			v, ok := visitas[cv.VisitaID]
			if !ok {
				rt.Fatalf("visita %s inventada", cv.VisitaID)
			}
			aplica := (domain.AlcanceDe(v.TipoVisita, v.Cita != nil) == domain.AlcanceCliente && v.ClienteID == cliente) ||
				(domain.AlcanceDe(v.TipoVisita, v.Cita != nil) == domain.AlcanceVenta && v.VentaID != nil && *v.VentaID == venta)
			if !aplica {
				rt.Fatalf("la visita %s no aplica a la venta %d", v.ID, venta)
			}
			if (cv.Tipo == domain.TipoCita) != (v.Cita != nil) {
				rt.Fatalf("tipo %s y cita %v no cuadran", cv.Tipo, v.Cita != nil)
			}
			if cv.Tipo == domain.TipoCita && cv.Estado == domain.EstadoCumplida {
				rt.Fatalf("una cita no es 'cumplida' sino 'cita_cumplida'")
			}
			if cv.Tipo == domain.TipoPromesa && cv.Estado == domain.EstadoCitaCumplida {
				rt.Fatalf("una promesa no es 'cita_cumplida'")
			}
		}
	})
}

// (b) idempotencia y (c) el orden de entrada no importa: barajar visitas,
// pagos y cuentas no cambia nada (fija el desempate por id).
func TestDerivar_Propiedad_IdempotenteYSinOrden_EVIS036(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	rapid.Check(t, func(rt *rapid.T) {
		h := genHistorial(loc).Draw(rt, "h")
		primera := derivar(h)
		assert.Equal(rt, primera, derivar(h), "idempotente")
		b := h
		b.visitas = rapid.Permutation(h.visitas).Draw(rt, "visitas")
		b.pagos = rapid.Permutation(h.pagos).Draw(rt, "pagos")
		b.cuentas = rapid.Permutation(h.cuentas).Draw(rt, "cuentas")
		if got := derivar(b); !assert.ObjectsAreEqual(primera, got) {
			rt.Fatalf("barajar cambió el resultado:\n%v\n%v", primera, got)
		}
	})
}

// No muta la entrada: la derivación ordena copias.
func TestDerivar_Propiedad_NoMutaLaEntrada(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	rapid.Check(t, func(rt *rapid.T) {
		h := genHistorial(loc).Draw(rt, "h")
		antes := append([]domain.VisitaCompromiso(nil), h.visitas...)
		_ = derivar(h)
		if !assert.ObjectsAreEqual(antes, h.visitas) {
			rt.Fatalf("la derivación reordenó o cambió las visitas de entrada")
		}
	})
}

// Sin pagos no hay "cumplida": solo un pago la produce.
func TestDerivar_Propiedad_SinPagosNoHayCumplida(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	rapid.Check(t, func(rt *rapid.T) {
		h := genHistorial(loc).Draw(rt, "h")
		h.pagos = nil
		for venta, cv := range derivar(h) {
			if cv.Estado == domain.EstadoCumplida {
				rt.Fatalf("venta %d cumplida sin pagos", venta)
			}
		}
	})
}

// (d) I9 / "ninguna función de dominio lee el reloj": prueba de forma sobre el
// AST de cada archivo no-prueba del paquete. Busca la llamada time.Now (o
// Since/Until, que lo leen por dentro) y time.Local, con el alias que tenga el
// import. Control positivo: el mismo buscador sí encuentra time.Now en un
// archivo real de la plataforma y en uno sintético con alias.
func usosDelReloj(t *testing.T, archivo string, src any) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, archivo, src, 0)
	require.NoError(t, err, archivo)
	alias := map[string]bool{}
	for _, imp := range f.Imports {
		ruta, _ := strconv.Unquote(imp.Path.Value)
		if ruta != "time" {
			continue
		}
		nombre := "time"
		if imp.Name != nil {
			nombre = imp.Name.Name
		}
		alias[nombre] = true
	}
	var usos []string
	ast.Inspect(f, func(n ast.Node) bool {
		sel, ok := n.(*ast.SelectorExpr)
		if !ok {
			return true
		}
		id, ok := sel.X.(*ast.Ident)
		if !ok || !alias[id.Name] {
			return true
		}
		switch sel.Sel.Name {
		case "Now", "Since", "Until", "Local":
			usos = append(usos, fmt.Sprintf("%s: %s.%s", fset.Position(sel.Pos()), id.Name, sel.Sel.Name))
		}
		return true
	})
	return usos
}

func TestDominio_NingunaFuncionLeeElReloj_EVIS036(t *testing.T) {
	t.Parallel()
	archivos, err := filepath.Glob("*.go")
	require.NoError(t, err)
	revisados := 0
	for _, a := range archivos {
		if strings.HasSuffix(a, "_test.go") {
			continue
		}
		revisados++
		assert.Empty(t, usosDelReloj(t, a, nil), a)
	}
	assert.Contains(t, archivos, "derivar_compromisos.go")
	assert.GreaterOrEqual(t, revisados, 5)

	// Control positivo 1: un archivo real que sí lee el reloj.
	conReloj := filepath.Join("..", "..", "platform", "idempotency", "idempotency.go")
	_, err = os.Stat(conReloj)
	require.NoError(t, err)
	assert.NotEmpty(t, usosDelReloj(t, conReloj, nil), "el buscador debe encontrar time.Now en %s", conReloj)
	// Control positivo 2: con alias y sin llamada (valor de función).
	assert.Len(t, usosDelReloj(t, "x.go", "package x\nimport t \"time\"\nvar f = t.Now\nvar l = t.Local\n"), 2)
}

// ─── Unidades ────────────────────────────────────────────────────────────────

func TestColumnaSugeridaDe(t *testing.T) {
	t.Parallel()
	casos := []struct {
		tipo   domain.TipoCompromiso
		estado domain.EstadoCompromiso
		col    domain.ColumnaSugerida
	}{
		{domain.TipoPromesa, domain.EstadoVigenteHoy, domain.ColumnaPorVisitar},
		{domain.TipoCita, domain.EstadoVigenteHoy, domain.ColumnaPorVisitar},
		{domain.TipoPromesa, domain.EstadoIncumplida, domain.ColumnaPorVisitar},
		{domain.TipoCita, domain.EstadoIncumplida, domain.ColumnaPorVisitar},
		{domain.TipoCita, domain.EstadoVigenteFutura, domain.ColumnaPorVisitar},
		{domain.TipoPromesa, domain.EstadoVigenteFutura, domain.ColumnaNoPaga},
		{domain.TipoPromesa, domain.EstadoCumplida, domain.ColumnaSinOpinion},
		{domain.TipoCita, domain.EstadoCitaCumplida, domain.ColumnaSinOpinion},
		{domain.TipoPromesa, domain.EstadoCerradaSinCumplir, domain.ColumnaSinOpinion},
		{domain.TipoCita, domain.EstadoCerradaSinCumplir, domain.ColumnaSinOpinion},
		// Un estado que no existe no opina (E-VIS-070: rama sin cubrir).
		{domain.TipoPromesa, domain.EstadoCompromiso("desconocido"), domain.ColumnaSinOpinion},
	}
	for _, tc := range casos {
		got := domain.ColumnaSugeridaDe(domain.CompromisoVigente{Tipo: tc.tipo, Estado: tc.estado})
		assert.Equal(t, tc.col, got, "%s %s", tc.tipo, tc.estado)
	}
}

func TestDerivar_SinCuentasNiVisitas(t *testing.T) {
	t.Parallel()
	loc := cdmx(t)
	assert.Empty(t, domain.DerivarCompromisos(nil, nil, nil, fecha(t, "2026-10-16"), loc))
	assert.Empty(t, domain.DerivarCompromisos([]domain.CuentaCompromiso{{VentaID: 1, ClienteID: 1}}, nil, nil, fecha(t, "2026-10-16"), loc))
}
