//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package sim

import (
	"context"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/fbtestutil"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// Versión lenta (spec §8.1): el mismo mundo, pero el servidor es el repo REAL
// (visitasfb) contra Firebird dev, dentro de fbtestutil.WithTestTransaction:
// todo se revierte al final y nada se confirma en la base.
//
// Lo que esta versión NO puede ejercer, y por qué: dentro de la transacción de
// prueba, firebird.RunInTx es reentrante y no abre una transacción propia, así
// que no hay commit que falle ni candado que esperar. Retener, commit fallido,
// commit ambiguo y "archivo que desaparece tras el commit" quedan en la
// versión rápida (baseFalsa). Ejercerlos aquí exigiría confirmar en la base de
// dev, y eso no se hace.
//
// Run: FB_DATABASE=/firebird/data/MUEBLERA.FDB go test ./internal/visitas/sim/ -run Firebird -p 1 -count=1.

// nuevoServidorFirebird arma el servidor de la versión lenta: repo real
// (visitasfb) y TxManager real sobre la transacción de prueba. El disco es el
// discoFalso (respeta la falla de Store de la petición): lo que esta versión
// prueba de verdad es el SQL.
func nuevoServidorFirebird(ctx context.Context, pool *firebird.Pool) *Servidor {
	repo := visitasfb.New(pool, outbound.ProductionClock{})
	disco := nuevoDiscoFalso()
	svc := app.NewService(repo, outbound.ProductionClock{},
		app.WithImagenes(repo, disco, firebird.NewTxManager(pool.DB)),
		app.WithLogger(slog.New(slog.DiscardHandler)))
	s := &Servidor{repo: repo, imgs: repo, disco: disco, borrar: disco.borrar, bandeja: &bandejaFalsa{}, baseCtx: ctx}
	s.h = montar(svc)
	return s
}

// fallasFirebird son las que la versión lenta sí ejerce.
var fallasFirebird = []Falla{
	PerderPeticion, PerderRespuesta, Duplicar, CortarSubida, Cuerpo200Truncado, Proxy200Ajeno,
	Status503, CapturaFalla, StoreFalla, GetPerdido, Get503, ByIDsFalla,
}

func TestSim_Firebird_SemillasFijas(t *testing.T) {
	t.Parallel()
	pool := fbtestutil.NewTestFirebirdPool(t)
	cob := &cobertura{}
	for semilla := uint64(1); semilla <= 20; semilla++ {
		g := guionAleatorio(semilla, 40, fallasFirebird, false)
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			nuevo := func(s uint64, p [numFallas]float64) *mundo {
				return nuevoMundoCon(nuevoServidorFirebird(ctx, pool), s, p, time.Now().UTC().Add(-time.Hour))
			}
			m, err := correrGuion(g, opcionesMundo{}, nuevo)
			if err != nil {
				t.Errorf("%s: %v\nhistorial:\n%s", g.Nombre, err, volcar(m.finales()))
				return
			}
			conf, resg := 0, 0
			for _, id := range m.tel.orden {
				switch m.tel.salida[id].estado() {
				case "confirmada":
					conf++
				case "resguardada":
					resg++
				}
			}
			t.Logf("%s: visitas=%d confirmadas=%d resguardadas=%d eventos=%d", g.Nombre, len(m.tel.orden), conf, resg, len(m.h))
			cob.anotar(m.h)
			guardarHistorial(t, m)
		})
	}
	// Control positivo de la versión lenta: las 20 semillas tienen que haber
	// pasado de verdad por el SQL real de cada camino (reparación con
	// ReemplazarStorageImagen incluida).
	cob.exigir(t, []string{
		"salida:confirmada", "salida:confirmada_con_fotos", "salida:resguardada",
		"falla:archivo_borrado", "falla:store_falla", "falla:captura_falla", "falla:perder_respuesta",
		"falla:duplicar", "falla:cortar_subida", "servidor:foto_puesta_en_fila_existente",
	})
}

// compatibleConFirebird dice si un guion congelado solo usa fallas que la
// versión lenta puede ejercer.
func compatibleConFirebird(g Guion) bool {
	permitidas := map[string]bool{"ninguna": true}
	for _, f := range fallasFirebird {
		permitidas[f.String()] = true
	}
	for nombre, p := range g.Prob {
		if p > 0 && !permitidas[nombre] {
			return false
		}
	}
	for _, a := range g.Acciones {
		if a.Nombre == "liberar" || a.Nombre == "reintentar_retenida" {
			return false
		}
		for _, f := range a.Fallas {
			nombre, _, _ := strings.Cut(f, ":")
			if !permitidas[nombre] {
				return false
			}
		}
	}
	return true
}

// TestSim_Firebird_SemillasCongeladas corre contra Firebird dev (revertido)
// cada semilla del catálogo que no necesite fallas de transacción.
func TestSim_Firebird_SemillasCongeladas(t *testing.T) {
	t.Parallel()
	pool := fbtestutil.NewTestFirebirdPool(t)
	corridas := 0
	for _, g := range cargarGuiones(t) {
		if !compatibleConFirebird(g) {
			continue
		}
		corridas++
		fbtestutil.WithTestTransaction(t, pool, func(ctx context.Context) {
			nuevo := func(s uint64, p [numFallas]float64) *mundo {
				return nuevoMundoCon(nuevoServidorFirebird(ctx, pool), s, p, time.Now().UTC().Add(-time.Hour))
			}
			m, err := correrGuion(g, opcionesMundo{}, nuevo)
			if err != nil {
				t.Errorf("%s: %v\nhistorial:\n%s", g.Nombre, err, volcar(m.finales()))
				return
			}
			if falta := faltantes(m.finales(), g.Exige); len(falta) > 0 {
				t.Errorf("%s: la semilla no ejerció %q", g.Nombre, falta)
			}
		})
	}
	if corridas < 15 {
		t.Fatalf("solo %d semillas compatibles con Firebird; se esperaban al menos 15", corridas)
	}
	t.Logf("semillas congeladas corridas contra Firebird: %d", corridas)
}
