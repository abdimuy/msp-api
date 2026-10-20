//nolint:misspell // visitas vocabulary is Spanish per project convention.
package visitasfcm_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"firebase.google.com/go/v4/messaging"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfcm"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// El avisador real satisface el puerto que inyecta el servicio.
var _ outbound.AvisadorDeZona = (*visitasfcm.Avisador)(nil)

// enviadorFalso records every Send and answers with err.
type enviadorFalso struct {
	mu       sync.Mutex
	llamadas int
	mensajes []*messaging.Message
	errCtx   []error
	limites  []time.Time
	err      error
}

func (f *enviadorFalso) Send(ctx context.Context, m *messaging.Message) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.llamadas++
	f.mensajes = append(f.mensajes, m)
	// Read at call time: AvisarSync cancels its own timeout once Send returns.
	f.errCtx = append(f.errCtx, ctx.Err())
	limite, _ := ctx.Deadline()
	f.limites = append(f.limites, limite)
	if f.err != nil {
		return "", f.err
	}
	return "projects/x/messages/1", nil
}

func logDescartado() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

// Spec §6.4: mensaje de DATOS (sin notification) al tema de la zona, con
// collapse key por zona, prioridad alta, TTL 4 h y payload exacto
// {"tipo":"sync"} — sin ids ni nombres.
func TestMensajeDeZona_SoloDespertador(t *testing.T) {
	t.Parallel()

	m := visitasfcm.MensajeDeZona(7)

	crudo, err := json.Marshal(m)
	require.NoError(t, err)
	var plano map[string]any
	require.NoError(t, json.Unmarshal(crudo, &plano))
	_, conNotification := plano["notification"]
	assert.False(t, conNotification, "el despertador no lleva notification: %s", crudo)

	assert.Nil(t, m.Notification)
	assert.Nil(t, m.Webpush)
	assert.Nil(t, m.APNS)
	assert.Equal(t, "zona-7", m.Topic)
	assert.Empty(t, m.Token)
	assert.Empty(t, m.Condition)
	assert.Equal(t, map[string]string{"tipo": "sync"}, m.Data)

	require.NotNil(t, m.Android)
	assert.Nil(t, m.Android.Notification)
	assert.Empty(t, m.Android.Data, "el payload va solo en Data del mensaje")
	assert.Equal(t, "tareas-zona-7", m.Android.CollapseKey)
	assert.Equal(t, "high", m.Android.Priority)
	require.NotNil(t, m.Android.TTL)
	assert.Equal(t, 4*time.Hour, *m.Android.TTL)

	// Otra zona, otro tema y otra collapse key: un aviso de una zona nunca
	// colapsa el de otra.
	otra := visitasfcm.MensajeDeZona(12)
	assert.Equal(t, "zona-12", otra.Topic)
	assert.Equal(t, "tareas-zona-12", otra.Android.CollapseKey)
}

// Spec §6.4: si el envío falla, log + métrica y sin reintentos en bucle. Un
// solo intento, y el error vuelve al servicio (que no lo deja tocar la
// respuesta).
func TestAvisador_ErrorNoReintenta(t *testing.T) {
	t.Parallel()

	causa := errors.New("fcm caído")
	f := &enviadorFalso{err: causa}
	a := visitasfcm.New(f, logDescartado())

	err := a.AvisarSync(context.Background(), 7)

	require.ErrorIs(t, err, causa)
	assert.Equal(t, 1, f.llamadas, "un solo intento, sin reintentos")
	assert.Equal(t, int64(1), a.Errores())
	assert.Equal(t, int64(0), a.Enviados())
}

func TestAvisador_ExitoMandaElMensajeDeZona(t *testing.T) {
	t.Parallel()

	f := &enviadorFalso{}
	a := visitasfcm.New(f, logDescartado())

	require.NoError(t, a.AvisarSync(context.Background(), 7))

	require.Equal(t, 1, f.llamadas)
	assert.Equal(t, visitasfcm.MensajeDeZona(7), f.mensajes[0])
	assert.Equal(t, int64(1), a.Enviados())
	assert.Equal(t, int64(0), a.Errores())
}

// El aviso sale tras el COMMIT con el ctx de la petición: si el cliente HTTP
// ya colgó, el aviso igual se intenta (WithoutCancel), pero nunca más de 5 s.
func TestAvisador_ContextoSinCancelarConTopeDeCincoSegundos(t *testing.T) {
	t.Parallel()

	f := &enviadorFalso{}
	a := visitasfcm.New(f, logDescartado())
	padre, cancelar := context.WithCancel(context.Background())
	cancelar()

	antes := time.Now()
	require.NoError(t, a.AvisarSync(padre, 7))

	require.Len(t, f.errCtx, 1)
	require.NoError(t, f.errCtx[0], "la cancelación del padre no llega al envío")
	require.False(t, f.limites[0].IsZero(), "el envío lleva tope")
	assert.WithinDuration(t, antes.Add(5*time.Second), f.limites[0], time.Second)
}

// registrosCapturados is a slog.Handler that keeps every record, so a test
// can see the log line the server's only "metric" lives on.
type registrosCapturados struct {
	mu        sync.Mutex
	registros []slog.Record
}

func (h *registrosCapturados) Enabled(context.Context, slog.Level) bool { return true }

func (h *registrosCapturados) Handle(_ context.Context, r slog.Record) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.registros = append(h.registros, r.Clone())
	return nil
}

func (h *registrosCapturados) WithAttrs([]slog.Attr) slog.Handler { return h }
func (h *registrosCapturados) WithGroup(string) slog.Handler      { return h }

func atributos(r slog.Record) map[string]string {
	m := map[string]string{}
	r.Attrs(func(a slog.Attr) bool {
		m[a.Key] = a.Value.String()
		return true
	})
	return m
}

// Spec §6.4: el fallo se ve en el log (ERROR tareas.fcm con zona y conteo):
// es la única métrica que exporta el servidor.
func TestAvisador_ErrorDejaLogConConteo(t *testing.T) {
	t.Parallel()

	h := &registrosCapturados{}
	a := visitasfcm.New(&enviadorFalso{err: errors.New("fcm caído")}, slog.New(h))

	require.Error(t, a.AvisarSync(context.Background(), 7))

	var errores []slog.Record
	for _, r := range h.registros {
		if r.Level == slog.LevelError {
			errores = append(errores, r)
		}
	}
	require.Len(t, errores, 1, "un ERROR por envío fallido")
	assert.Equal(t, "tareas.fcm", errores[0].Message)
	attrs := atributos(errores[0])
	assert.Equal(t, "error", attrs["resultado"])
	assert.Equal(t, "7", attrs["zona_id"])
	assert.Equal(t, "1", attrs["errores_total"])
	assert.Contains(t, attrs["error"], "fcm caído")
}
