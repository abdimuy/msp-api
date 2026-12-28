package main

// Guards the wiring of 2e43cd4c (E-COB-066): the API's fx graph logs its
// failures to api.log, and serve uses runApp, not fx.App.Run. Before that
// commit fx.NopLogger + app.Run made production exit 1 with no reason in the
// log when the listener's OnStart overran the 15 s StartTimeout. The runApp
// and EventLogger behaviour is tested in run_test.go and in
// internal/platform/lifecycle; these tests pin that main.go actually uses them.

import (
	"bytes"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"log/slog"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
)

// TestAppOptions_E_COB_066_FxLoggerEsElDelAPI: exactly one fx.WithLogger in
// appOptions, built by provideFxEventLogger, and no fx.NopLogger anywhere.
func TestAppOptions_E_COB_066_FxLoggerEsElDelAPI(t *testing.T) {
	t.Parallel()

	var loggers []string
	for _, o := range appOptions() {
		s := o.String()
		assert.NotContains(t, s, "NopLogger", "fx.NopLogger esconde por qué no arranca el api")
		if strings.HasPrefix(s, "fx.WithLogger(") {
			loggers = append(loggers, s)
		}
	}
	require.Len(t, loggers, 1, "appOptions debe fijar un solo logger de fx")
	assert.Contains(t, loggers[0], "provideFxEventLogger", "el logger de fx debe ser el del api")
}

// TestProvideFxEventLogger_E_COB_066_EscribeLaFallaEnElLog: the logger that
// appOptions wires writes a failed boot to the API's slog logger.
func TestProvideFxEventLogger_E_COB_066_EscribeLaFallaEnElLog(t *testing.T) {
	t.Parallel()

	buf := &bytes.Buffer{}
	log := slog.New(slog.NewTextHandler(buf, nil))
	boom := errors.New("listener start: pagos max_seq_id: firebird_timeout")

	app := fx.New(
		fx.Supply(log),
		fx.WithLogger(provideFxEventLogger),
		fx.Invoke(func() error { return boom }),
	)

	require.ErrorIs(t, app.Err(), boom)
	assert.Contains(t, buf.String(), "level=ERROR")
	assert.Contains(t, buf.String(), "pagos max_seq_id: firebird_timeout")
}

// TestServeCmd_E_COB_066_ArrancaConRunApp: serveCmd's body calls runApp and
// never calls .Run() — fx.App.Run exits the process on a failed Start and
// reports it only to fx's logger.
func TestServeCmd_E_COB_066_ArrancaConRunApp(t *testing.T) {
	t.Parallel()

	f, err := parser.ParseFile(token.NewFileSet(), "main.go", nil, 0)
	require.NoError(t, err)

	var serve *ast.FuncDecl
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "serveCmd" {
			serve = fd
		}
	}
	require.NotNil(t, serve, "main.go debe declarar serveCmd")

	var callsRunApp, callsRun bool
	ast.Inspect(serve, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fn := call.Fun.(type) {
		case *ast.Ident:
			if fn.Name == "runApp" {
				callsRunApp = true
			}
		case *ast.SelectorExpr:
			if fn.Sel.Name == "Run" {
				callsRun = true
			}
		}
		return true
	})
	assert.True(t, callsRunApp, "serveCmd debe arrancar con runApp")
	assert.False(t, callsRun, "serveCmd no debe llamar a fx.App.Run")
}
