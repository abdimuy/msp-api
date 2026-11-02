//nolint:misspell // vocabulario de semanas en español por convención del proyecto.
package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"go.uber.org/fx"
	"google.golang.org/api/option"

	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/lifecycle"
	semanasapp "github.com/abdimuy/msp-api/internal/semanas/app"
	"github.com/abdimuy/msp-api/internal/semanas/infra/semanasfb"
	"github.com/abdimuy/msp-api/internal/semanas/infra/semanasfirestore"
	semanasoutbound "github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

const (
	// envSemanasVigilante enciende el vigilante del espejo. Apagado por defecto.
	envSemanasVigilante = "SEMANAS_VIGILANTE_ENABLED"
	// envSemanasIntervalo cambia el barrido completo (duración Go, p. ej. "10m").
	envSemanasIntervalo = "SEMANAS_VIGILANTE_INTERVALO"
	// envSemanasPermitirProduccion abre la guardia al proyecto de producción.
	// Por sí sola no enciende nada: hace falta además SEMANAS_VIGILANTE_ENABLED.
	envSemanasPermitirProduccion = "SEMANAS_PERMITIR_PRODUCCION"
)

// semanasVigilanteEncendido lee la bandera. Cualquier valor que no sea un
// booleano verdadero (vacío, "no", basura) la deja apagada.
func semanasVigilanteEncendido(getenv func(string) string) bool {
	v, err := strconv.ParseBool(strings.TrimSpace(getenv(envSemanasVigilante)))
	return err == nil && v
}

// semanasProduccionPermitida lee la opción explícita de producción. Cualquier
// valor que no sea un booleano verdadero la deja apagada.
func semanasProduccionPermitida(getenv func(string) string) bool {
	v, err := strconv.ParseBool(strings.TrimSpace(getenv(envSemanasPermitirProduccion)))
	return err == nil && v
}

// semanasIntervalo devuelve el intervalo configurado, o 0 (usa el default de
// 15 minutos) si no hay o no es válido.
func semanasIntervalo(getenv func(string) string) time.Duration {
	d, err := time.ParseDuration(strings.TrimSpace(getenv(envSemanasIntervalo)))
	if err != nil || d <= 0 {
		return 0
	}
	return d
}

// semanasVigilanteServicio une el vigilante con el cliente de Firestore que
// usa, para que al detenerse se cierre todo.
type semanasVigilanteServicio struct {
	vigilante *semanasapp.Vigilante
	firestore *semanasfirestore.Cliente
}

// Start arranca el vigilante.
func (s *semanasVigilanteServicio) Start(ctx context.Context) error { return s.vigilante.Start(ctx) }

// Stop detiene el vigilante y cierra el cliente de Firestore.
func (s *semanasVigilanteServicio) Stop(ctx context.Context) error {
	err := s.vigilante.Stop(ctx)
	return errors.Join(err, s.firestore.Cerrar())
}

// provideSemanasVigilante arma el vigilante del espejo en modo observador, o
// devuelve nil si no debe correr:
//   - SEMANAS_VIGILANTE_ENABLED no está encendida (el default);
//   - no hay Firestore real configurado (modo dev);
//   - el proyecto configurado no es el de DEV y no se pasó
//     SEMANAS_PERMITIR_PRODUCCION=true (que abre la guardia sólo a producción).
//     Por omisión la guardia niega producción: se registra un error claro y el vigilante NO arranca; la API
//     sigue sirviendo.
//
// El vigilante sólo lee Firestore; nunca lo escribe.
func provideSemanasVigilante(pool *firebird.Pool, cfg *config.Config, logger *slog.Logger) *semanasVigilanteServicio {
	if !semanasVigilanteEncendido(os.Getenv) {
		return nil
	}
	if !firestoreDisponible(cfg) {
		logger.Info("semanas.vigilante: firestore no configurado; el vigilante no arrancará")
		return nil
	}
	proyecto := cfg.Firebase.ProjectID
	var guardia []semanasoutbound.OpcionProyecto
	if semanasProduccionPermitida(os.Getenv) {
		guardia = append(guardia, semanasoutbound.PermitirProduccion())
	}
	if err := semanasoutbound.ValidarProyectoFirestore(proyecto, guardia...); err != nil {
		logger.Error("semanas.vigilante: SE NIEGA A ARRANCAR; en esta fase sólo corre contra el proyecto de dev",
			"proyecto", proyecto, "error", err)
		return nil
	}
	if semanasoutbound.EsProduccion(proyecto) {
		logger.Warn("semanas: modo producción habilitado explícitamente", "proyecto", proyecto)
	}
	ctx := context.Background()
	cliente, err := semanasfirestore.AbrirConOpciones(ctx, proyecto, guardia, option.WithCredentialsFile(cfg.Firebase.ServiceAccountPath))
	if err != nil {
		logger.Error("semanas.vigilante: no se pudo abrir firestore; el vigilante no arrancará", "error", err)
		return nil
	}
	v, err := semanasapp.NewVigilante(proyecto, cliente, semanasfb.NewCalendarioRepo(pool),
		semanasoutbound.ProductionClock{}, logger, semanasapp.ConfigVigilante{
			Intervalo: semanasIntervalo(os.Getenv),
			Zona:      firebird.BusinessTZ(),
		}, guardia...)
	if err != nil {
		_ = cliente.Cerrar()
		logger.Error("semanas.vigilante: no se pudo construir; no arrancará", "error", err)
		return nil
	}
	return &semanasVigilanteServicio{vigilante: v, firestore: cliente}
}

// registerSemanasVigilanteLifecycle engancha el vigilante al ciclo de vida de
// fx. Con el vigilante apagado (nil) no hace nada.
func registerSemanasVigilanteLifecycle(lc fx.Lifecycle, s *semanasVigilanteServicio) {
	if s == nil {
		return
	}
	lifecycle.Append(lc, "semanas-vigilante", s)
}
