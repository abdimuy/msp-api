package lifecycle

import (
	"context"
	"log/slog"
	"strings"
	"sync"
	"time"

	"go.uber.org/fx/fxevent"
)

// EventLogger is an fxevent.Logger that writes only fx's failures to slog.
//
// fx.NopLogger used to swallow them, and the one that mattered most was the
// boot timeout: when the OnStart hooks outlive fx's StartTimeout, fx stops
// waiting, returns context.DeadlineExceeded and the process exits without a
// single line in api.log. Successful events (provided, invoking, hook
// executed...) are dropped on purpose so a healthy boot leaves the log as it
// was; lifecycle.Append already narrates the normal path.
type EventLogger struct {
	log *slog.Logger

	mu      sync.Mutex
	running map[string]time.Time // "OnStart callee (caller)" → entered at
}

var _ fxevent.Logger = (*EventLogger)(nil)

// NewEventLogger builds an EventLogger that writes to log.
func NewEventLogger(log *slog.Logger) *EventLogger {
	return &EventLogger{log: log, running: map[string]time.Time{}}
}

// LogEvent implements fxevent.Logger.
func (l *EventLogger) LogEvent(event fxevent.Event) {
	switch e := event.(type) {
	case *fxevent.OnStartExecuting:
		l.enter("OnStart", e.FunctionName, e.CallerName)
	case *fxevent.OnStartExecuted:
		l.leave("OnStart", e.FunctionName, e.CallerName)
		l.hookFailed("fx: falló un hook de arranque", e.FunctionName, e.CallerName, e.Runtime, e.Err)
	case *fxevent.OnStopExecuting:
		l.enter("OnStop", e.FunctionName, e.CallerName)
	case *fxevent.OnStopExecuted:
		l.leave("OnStop", e.FunctionName, e.CallerName)
		l.hookFailed("fx: falló un hook de apagado", e.FunctionName, e.CallerName, e.Runtime, e.Err)
	case *fxevent.Started:
		l.phaseFailed("fx: el arranque falló", e.Err)
	case *fxevent.Stopped:
		l.phaseFailed("fx: el apagado falló", e.Err)
	case *fxevent.RollingBack:
		l.failed("fx: el arranque falló, deteniendo lo que ya había arrancado", e.StartErr)
	case *fxevent.RolledBack:
		l.failed("fx: falló la reversión del arranque", e.Err)
	default:
		l.graphFailed(event)
	}
}

// graphFailed logs errors raised while building the dependency graph
// (constructors, invokes, decorators), before any hook runs.
func (l *EventLogger) graphFailed(event fxevent.Event) {
	const msg = "fx: falló la construcción de la aplicación"
	switch e := event.(type) {
	case *fxevent.Provided:
		l.failed(msg, e.Err, slog.String("constructor", e.ConstructorName))
	case *fxevent.Supplied:
		l.failed(msg, e.Err, slog.String("type", e.TypeName))
	case *fxevent.Decorated:
		l.failed(msg, e.Err, slog.String("decorator", e.DecoratorName))
	case *fxevent.Replaced:
		l.failed(msg, e.Err)
	case *fxevent.Invoked:
		l.failed(msg, e.Err, slog.String("function", e.FunctionName))
	case *fxevent.Run:
		l.failed(msg, e.Err, slog.String("function", e.Name), slog.String("kind", e.Kind))
	case *fxevent.LoggerInitialized:
		l.failed(msg, e.Err, slog.String("constructor", e.ConstructorName))
	}
}

// appendFuncName identifies hooks registered through Append, whose fx callee
// name ("lifecycle.Append.func1") says nothing; InFlight names them.
const appendFuncName = "/platform/lifecycle.Append"

func hookKey(kind, callee, caller string) string {
	return kind + " " + callee + " (" + caller + ")"
}

func (l *EventLogger) enter(kind, callee, caller string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.running[hookKey(kind, callee, caller)] = time.Now()
}

func (l *EventLogger) leave(kind, callee, caller string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.running, hookKey(kind, callee, caller))
}

// pendingHooks lists the fx hooks entered but not returned, with how long
// each has been running. It covers hooks appended straight to fx.Lifecycle;
// InFlight covers the ones registered through Append by component name.
func (l *EventLogger) pendingHooks() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	parts := make([]string, 0, len(l.running))
	for k, since := range l.running {
		if strings.Contains(k, appendFuncName) {
			continue // named in pending_components instead
		}
		parts = append(parts, k+" "+now.Sub(since).Round(time.Millisecond).String())
	}
	return strings.Join(parts, "; ")
}

func (l *EventLogger) hookFailed(msg, callee, caller string, runtime time.Duration, err error) {
	if err == nil {
		return
	}
	l.failed(msg, err,
		slog.String("callee", callee),
		slog.String("caller", caller),
		slog.Duration("runtime", runtime),
	)
}

func (l *EventLogger) phaseFailed(msg string, err error) {
	if err == nil {
		return
	}
	l.failed(msg, err,
		slog.String("pending_hooks", l.pendingHooks()),
		slog.String("pending_components", FormatInFlight(InFlight())),
	)
}

func (l *EventLogger) failed(msg string, err error, attrs ...slog.Attr) {
	if err == nil {
		return
	}
	attrs = append(attrs, slog.String("error", err.Error()))
	l.log.LogAttrs(context.Background(), slog.LevelError, msg, attrs...)
}

// FormatInFlight renders hooks as "component (phase, 15s)" joined by "; ",
// the shape boot-failure log lines use.
func FormatInFlight(hooks []InFlightHook) string {
	parts := make([]string, 0, len(hooks))
	for _, h := range hooks {
		parts = append(parts, h.Component+" ("+string(h.Phase)+", "+h.Elapsed.Round(time.Millisecond).String()+")")
	}
	return strings.Join(parts, "; ")
}
