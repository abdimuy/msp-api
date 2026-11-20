package sim

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// TestSim_EVIS070_I10ComparaLaVersionVisible es la guardia determinista de
// I10 (re-revisión de T12): una reestampa con el contenido viejo (sin
// promesa) que se ESCRIBE primero y ATERRIZA después de un relleno que se
// escribe después y aterriza antes. Por orden de visibilidad la promesa se
// pierde (rojo); por orden de escritura no se nota.
func TestSim_EVIS070_I10ComparaLaVersionVisible(t *testing.T) {
	t.Parallel()
	m := nuevoMundoB(70, opcionesBajada{})
	id := uuid.MustParse("0b9f6c1e-0000-4000-8000-000000000070")
	venta := 1001
	base := domain.RehydrateVisitaParams{
		ID: id, Cobrador: "Hernández López, María (SIM_BAJADA)", CobradorID: 42,
		Fecha: ahoraSim.Add(-time.Hour), FormaCobroID: 87327, TipoVisita: string(domain.TipoVisitaPideTiempo),
		ZonaClienteID: zonaA, ClienteID: clienteDeVenta(venta), ImpteDoctoCCID: &venta,
	}
	sinPromesa := domain.RehydrateVisita(base)
	dia := "2026-10-20"
	p, err := domain.NuevaPromesa(&venta, &dia, nil)
	if err != nil {
		t.Fatal(err)
	}
	conPromesa := base
	conPromesa.Promesa = p
	t0 := ahoraSim
	f := m.repo.fila(id.String())
	m.repo.agregar(f, versionB{visita: conEstampa(sinPromesa, t0), estampa: &t0, visible: t0, regreso: t0})
	tReestampa, tRelleno := t0.Add(40*time.Second), t0.Add(5*time.Second)
	// escrita primero, aterriza después: la reestampa con el contenido viejo.
	m.repo.agregar(f, versionB{visita: conEstampa(sinPromesa, tReestampa), estampa: &tReestampa, visible: tReestampa, regreso: tReestampa})
	// escrita después, aterriza antes: el relleno.
	m.repo.agregar(f, versionB{visita: domain.RehydrateVisita(conPromesa), estampa: &tRelleno, visible: tRelleno, regreso: tRelleno})

	err = m.verificarI10()
	var ei *InvarianteError
	if !errors.As(err, &ei) || ei.Inv != "I10" {
		t.Fatalf("comparando por la versión visible debe romper I10; salió %v", err)
	}
	if err := i10PorOrdenDeEscritura(m); err != nil {
		t.Fatalf("control: por orden de escritura la pérdida no se ve, y salió %v", err)
	}
}

// i10PorOrdenDeEscritura es el I10 anterior (control de la prueba de arriba).
func i10PorOrdenDeEscritura(m *mundoB) error {
	for _, f := range m.repo.filas {
		for i := 1; i < len(f.versiones); i++ {
			a, b := f.versiones[i-1].visita, f.versiones[i].visita
			if (a.Promesa() != nil && b.Promesa() == nil) || (a.Cita() != nil && b.Cita() == nil) {
				return &InvarianteError{"I10", 0, f.id, "por orden de escritura"}
			}
		}
	}
	return nil
}

// TestSim_EVIS070_CongelaLaSemillaAleatoria341: el guion determinista 341
// era el único que cazaba I10 revertido junto con "reestampa al escribir"
// (re-revisión de T12); se congela tal cual en testdata/semillas/bajada y
// esta prueba exige que el archivo siga siendo ese guion.
func TestSim_EVIS070_CongelaLaSemillaAleatoria341(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join("testdata", "semillas", "bajada", "aleatorio-341.json"))
	if err != nil {
		t.Fatal(err)
	}
	var g GuionB
	if err := json.Unmarshal(b, &g); err != nil {
		t.Fatal(err)
	}
	quiere := guionAleatorioB(341, pasosGuionB)
	if len(g.Acciones) != len(quiere.Acciones) || g.Semilla != 341 {
		t.Fatalf("la semilla congelada ya no es el guion 341 de %d pasos", pasosGuionB)
	}
}
