// Command semanas es la herramienta operativa del historial de semanas.
//
//	semanas migrar [--project msp-dev-96ff5] [--cred ruta.json] [--dry-run] [--permitir-produccion]
//
// "migrar" lee la colección `users` de Firestore (SOLO LECTURA: este comando
// no escribe nada en Firestore) y crea, en Firebird, el calendario de cada
// usuario y su semana de migración (diseno-historial-semanas.md, fase 1,
// punto 2). Es idempotente: correrlo dos veces no duplica nada. Con --dry-run
// cuenta lo que haría sin escribir.
//
// GUARDIA DURA: por omisión sólo corre contra el proyecto de DEV. Si
// --project es el de producción (o cualquier otro), el comando se niega antes
// de leer la configuración, abrir Firebird o conectar con Firestore. La
// bandera EXPLÍCITA --permitir-produccion abre la guardia sólo al proyecto de
// producción; Firestore sigue siendo de SOLO LECTURA (no hay escrituras en el
// puerto) y se escribe únicamente en Firebird.
//
//nolint:misspell // vocabulario en español por convención del proyecto.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"google.golang.org/api/option"

	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/semanas/app"
	"github.com/abdimuy/msp-api/internal/semanas/infra/semanasfb"
	"github.com/abdimuy/msp-api/internal/semanas/infra/semanasfirestore"
	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

var errConErrores = errors.New("la migración terminó con errores")

var errUso = errors.New("uso: semanas migrar [--project msp-dev-96ff5] [--cred ruta.json] [--dry-run] [--permitir-produccion]")

// migrador es lo que el comando necesita del servicio (se sustituye en pruebas).
type migrador interface {
	Migrar(ctx context.Context, dryRun bool) (app.ResultadoMigracion, error)
}

// fabrica arma el migrador real. Devuelve también cómo cerrarlo.
type fabrica func(ctx context.Context, proyecto, cred string, permitirProduccion bool) (migrador, func(), error)

func main() { os.Exit(correr()) }

// correr existe para que stop() corra antes de os.Exit.
func correr() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := ejecutar(ctx, os.Args[1:], os.Stdout, fabricaReal); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "semanas: %v\n", err)
		return 1
	}
	return 0
}

// ejecutar interpreta los argumentos y corre el subcomando. La guardia de
// producción va ANTES de llamar a fab: contra un proyecto no autorizado no se
// construye nada.
func ejecutar(ctx context.Context, args []string, out io.Writer, fab fabrica) error {
	if len(args) == 0 || args[0] != "migrar" {
		return errUso
	}
	fs := flag.NewFlagSet("migrar", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	proyecto := fs.String("project", outbound.ProyectoFirestoreDev, "proyecto de Firestore (en esta fase sólo "+outbound.ProyectoFirestoreDev+")")
	cred := fs.String("cred", "", "ruta del JSON de la cuenta de servicio (default: FIREBASE_SERVICE_ACCOUNT_PATH)")
	permitirProd := fs.Bool("permitir-produccion", false,
		"abre la guardia al proyecto de producción "+outbound.ProyectoFirestoreProduccion+" (sigue siendo SOLO LECTURA de Firestore)")
	dry := fs.Bool("dry-run", false, "cuenta lo que haría sin escribir nada")
	if err := fs.Parse(args[1:]); err != nil {
		return fmt.Errorf("%w (%w)", errUso, err)
	}
	var guardia []outbound.OpcionProyecto
	if *permitirProd {
		guardia = append(guardia, outbound.PermitirProduccion())
	}
	if err := outbound.ValidarProyectoFirestore(*proyecto, guardia...); err != nil {
		return err
	}
	if *permitirProd && outbound.EsProduccion(*proyecto) {
		_, _ = fmt.Fprintln(out, "semanas: modo producción habilitado explícitamente")
	}
	m, cerrar, err := fab(ctx, *proyecto, *cred, *permitirProd)
	if err != nil {
		return err
	}
	defer cerrar()
	modo := "REAL"
	if *dry {
		modo = "EN SECO (no se escribe nada)"
	}
	_, _ = fmt.Fprintf(out, "migración de semanas, proyecto %s, modo %s\n", *proyecto, modo)
	res, err := m.Migrar(ctx, *dry)
	imprimir(out, res)
	if err != nil {
		return err
	}
	if res.Errores > 0 {
		return fmt.Errorf("%w: %d", errConErrores, res.Errores)
	}
	return nil
}

func imprimir(out io.Writer, r app.ResultadoMigracion) {
	_, _ = fmt.Fprintf(out,
		"usuarios leídos:         %d\nsemanas creadas:         %d\ncalendarios sin semana:  %d\nya existían:             %d\nomitidos:                %d\nerrores:                 %d\n",
		r.Usuarios, r.Creados, r.CalendariosSinSemana, r.YaExistian, r.Omitidos, r.Errores)
	for _, i := range r.Incidencias {
		_, _ = fmt.Fprintf(out, "  - %s: %s\n", i.UID, i.Motivo)
	}
}

func fabricaReal(ctx context.Context, proyecto, cred string, permitirProd bool) (migrador, func(), error) {
	var guardia []outbound.OpcionProyecto
	if permitirProd {
		guardia = append(guardia, outbound.PermitirProduccion())
	}
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, err
	}
	if cred == "" {
		cred = cfg.Firebase.ServiceAccountPath
	}
	fsClient, err := semanasfirestore.AbrirConOpciones(ctx, proyecto, guardia, option.WithCredentialsFile(cred))
	if err != nil {
		return nil, nil, err
	}
	pool, err := firebird.New(cfg.Firebird)
	if err != nil {
		_ = fsClient.Cerrar()
		return nil, nil, err
	}
	if err := pool.Start(ctx); err != nil {
		_ = fsClient.Cerrar()
		return nil, nil, err
	}
	m, err := app.NewMigrador(proyecto, fsClient, semanasfb.NewCalendarioRepo(pool), outbound.ProductionClock{}, slog.Default(), guardia...)
	if err != nil {
		_ = pool.Stop(ctx)
		_ = fsClient.Cerrar()
		return nil, nil, err
	}
	return m, func() {
		_ = pool.Stop(context.WithoutCancel(ctx))
		_ = fsClient.Cerrar()
	}, nil
}
