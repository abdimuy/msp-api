// Package visitasfcm sends the FCM v1 "alarm clock" for the tareas channel
// (spec §6.4, DA-10): one data message to the topic of a zona, so its phones
// pull the cursor channel. It never carries authority — no ids, no names —
// and it never retries: the phone's 15-minute periodic sync is the fallback.
//
//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitasfcm

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync/atomic"
	"time"

	firebasesdk "firebase.google.com/go/v4"
	"firebase.google.com/go/v4/messaging"
	"google.golang.org/api/option"

	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

const (
	// tiempoMaximoDeEnvio caps the single attempt. It is an HTTPS call to
	// FCM, not Firebird, so cutting it with a deadline cannot poison the
	// connection pool.
	tiempoMaximoDeEnvio = 5 * time.Second
	// vidaDelMensaje is how long FCM keeps an undelivered alarm clock. After
	// that the periodic sync has long since brought the tarea.
	vidaDelMensaje = 4 * time.Hour
)

var errRutaVacia = errors.New("visitasfcm: ruta de credencial vacía")

// enviador is the slice of *messaging.Client the avisador uses, so tests can
// substitute a fake without a credential.
type enviador interface {
	Send(ctx context.Context, m *messaging.Message) (string, error)
}

// Avisador implements outbound.AvisadorDeZona over FCM v1.
type Avisador struct {
	e   enviador
	log *slog.Logger
	// The server exports no metrics: these running counts go out on every
	// tareas.fcm log line, which is where they can be read.
	enviados atomic.Int64
	errores  atomic.Int64
}

var _ outbound.AvisadorDeZona = (*Avisador)(nil)

// New builds an Avisador over any enviador (the real messaging client or a
// fake).
func New(e enviador, log *slog.Logger) *Avisador {
	if log == nil {
		log = slog.Default()
	}
	return &Avisador{e: e, log: log}
}

// NuevoDesdeCredencial loads the service-account credential the owner
// installed on the server and builds the FCM client. The project comes from
// the credential itself. Any failure is returned; the composition root
// falls back to outbound.AvisadorNulo.
func NuevoDesdeCredencial(ctx context.Context, rutaCredencial string, log *slog.Logger) (*Avisador, error) {
	if rutaCredencial == "" {
		return nil, errRutaVacia
	}
	app, err := firebasesdk.NewApp(ctx, nil, option.WithCredentialsFile(rutaCredencial))
	if err != nil {
		return nil, fmt.Errorf("visitasfcm: firebase app: %w", err)
	}
	cliente, err := app.Messaging(ctx)
	if err != nil {
		return nil, fmt.Errorf("visitasfcm: messaging client: %w", err)
	}
	return New(cliente, log), nil
}

// MensajeDeZona is the one message the avisador ever sends: data only (no
// Notification), topic zona-<id>, collapse key tareas-zona-<id> so a burst of
// asignaciones collapses into one wake-up, high priority, TTL 4 h, payload
// exactly {"tipo":"sync"}.
func MensajeDeZona(zonaID int) *messaging.Message {
	zona := strconv.Itoa(zonaID)
	ttl := vidaDelMensaje
	return &messaging.Message{
		Topic: "zona-" + zona,
		Data:  map[string]string{"tipo": "sync"},
		Android: &messaging.AndroidConfig{
			CollapseKey: "tareas-zona-" + zona,
			Priority:    "high",
			TTL:         &ttl,
		},
	}
}

// AvisarSync makes ONE attempt to wake the zona's phones. It runs after the
// COMMIT with the request's ctx, so it detaches from that ctx's cancellation
// (a client that already hung up still gets its zona woken) and caps the
// call at 5 s. No retry loop: on error it logs, counts and returns the error,
// which the service must not turn into a failed response.
func (a *Avisador) AvisarSync(ctx context.Context, zonaID int) error {
	ctxEnvio, cancelar := context.WithTimeout(context.WithoutCancel(ctx), tiempoMaximoDeEnvio)
	defer cancelar()

	if _, err := a.e.Send(ctxEnvio, MensajeDeZona(zonaID)); err != nil {
		errores := a.errores.Add(1)
		a.log.ErrorContext(ctx, "tareas.fcm",
			"resultado", "error",
			"zona_id", zonaID,
			"errores_total", errores,
			"enviados_total", a.enviados.Load(),
			"error", err,
		)
		return fmt.Errorf("visitasfcm: aviso a zona %d: %w", zonaID, err)
	}
	enviados := a.enviados.Add(1)
	a.log.InfoContext(ctx, "tareas.fcm",
		"resultado", "ok",
		"zona_id", zonaID,
		"enviados_total", enviados,
		"errores_total", a.errores.Load(),
	)
	return nil
}

// Enviados is the running count of successful sends in this process.
func (a *Avisador) Enviados() int64 { return a.enviados.Load() }

// Errores is the running count of failed sends in this process.
func (a *Avisador) Errores() int64 { return a.errores.Load() }
