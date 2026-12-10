package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"go.uber.org/fx"

	"github.com/abdimuy/msp-api/internal/platform/lifecycle"
)

// errShutdownExitCode is returned when a shutdown was requested through
// fx.Shutdowner with a non-zero exit code.
var errShutdownExitCode = errors.New("shutdown requested with exit code")

// runApp replaces fx.App.Run so a failed boot or shutdown is never silent.
//
// fx.App.Run exits the process with code 1 when Start fails and reports the
// reason only to fx's event logger. With fx.NopLogger that meant production
// died after a server reboot with "lifecycle: starting component=..." as the
// last line of api.log. Here the failure is written to log with the error,
// the components still inside their hook and the elapsed time, and returned
// so the caller exits non-zero. StartTimeout/StopTimeout are fx's, unchanged.
func runApp(app *fx.App, log *slog.Logger) error {
	begun := time.Now()
	startCtx, cancelStart := context.WithTimeout(context.Background(), app.StartTimeout())
	defer cancelStart()

	if err := app.Start(startCtx); err != nil {
		log.LogAttrs(context.Background(), slog.LevelError, "el api no pudo arrancar",
			slog.String("error", err.Error()),
			slog.String("pending_components", lifecycle.FormatInFlight(lifecycle.InFlight())),
			slog.Duration("elapsed", time.Since(begun).Round(time.Millisecond)),
			slog.Duration("start_timeout", app.StartTimeout()),
		)
		return fmt.Errorf("el api no pudo arrancar: %w", err)
	}

	sig := <-app.Wait()
	log.Info("lifecycle: shutdown requested", "signal", sig.Signal.String(), "exit_code", sig.ExitCode)

	stopBegun := time.Now()
	stopCtx, cancelStop := context.WithTimeout(context.Background(), app.StopTimeout())
	defer cancelStop()

	if err := app.Stop(stopCtx); err != nil {
		log.LogAttrs(context.Background(), slog.LevelError, "el api no se detuvo limpiamente",
			slog.String("error", err.Error()),
			slog.String("pending_components", lifecycle.FormatInFlight(lifecycle.InFlight())),
			slog.Duration("elapsed", time.Since(stopBegun).Round(time.Millisecond)),
			slog.Duration("stop_timeout", app.StopTimeout()),
		)
		return fmt.Errorf("el api no se detuvo limpiamente: %w", err)
	}
	if sig.ExitCode != 0 {
		return fmt.Errorf("%w: %d", errShutdownExitCode, sig.ExitCode)
	}
	return nil
}
