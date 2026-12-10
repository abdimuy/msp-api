// Package lifecycle helps wire startup/shutdown hooks via uber-fx.
package lifecycle

import (
	"context"
	"fmt"
	"log/slog"

	"go.uber.org/fx"
)

// Hooks is the minimal interface a long-running component must implement to
// participate in the application lifecycle.
type Hooks interface {
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// Append registers a Hooks implementation with the fx lifecycle, logging
// each phase with the given component name. Errors are wrapped with the
// component name so the boot/shutdown failure says which one failed, and the
// hook is tracked in InFlight while it runs so a timeout can name it too.
func Append(lc fx.Lifecycle, name string, h Hooks) {
	lc.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			slog.InfoContext(ctx, "lifecycle: starting", "component", name)
			markEntered(name, PhaseStart)
			err := h.Start(ctx)
			markReturned(name, PhaseStart)
			if err != nil {
				slog.ErrorContext(ctx, "lifecycle: start failed", "component", name, "error", err)
				return fmt.Errorf("lifecycle %s start: %w", name, err)
			}
			slog.InfoContext(ctx, "lifecycle: started", "component", name)
			return nil
		},
		OnStop: func(ctx context.Context) error {
			slog.InfoContext(ctx, "lifecycle: stopping", "component", name)
			markEntered(name, PhaseStop)
			err := h.Stop(ctx)
			markReturned(name, PhaseStop)
			if err != nil {
				slog.ErrorContext(ctx, "lifecycle: stop failed", "component", name, "error", err)
				return fmt.Errorf("lifecycle %s stop: %w", name, err)
			}
			slog.InfoContext(ctx, "lifecycle: stopped", "component", name)
			return nil
		},
	})
}
