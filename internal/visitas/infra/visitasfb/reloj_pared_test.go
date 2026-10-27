package visitasfb

import (
	"testing"
	"time"
	"unsafe"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// tiempoCrudo replica el layout de time.Time (wall, ext, loc) para fabricar
// un instante cuya lectura monotónica difiere de la de pared, como cuando el
// reloj de pared salta durante una transacción. No hay forma limpia de
// inyectarlo: un reloj falso no lleva lectura monotónica, y entonces Sub ya
// usa la pared y la prueba no distinguiría nada. Las precondiciones de abajo
// fallan si el layout de time.Time cambia. (Prueba del revisor de la
// compuerta después de T9.)
type tiempoCrudo struct {
	wall uint64
	ext  int64
	loc  *time.Location
}

// TestEVIS056_UmbralUsaRelojDeParedNoMonotonico: el de pared salta +20 s y el
// monotónico no avanza. La bajada compara relojes de pared, así que para ella
// la estampa ya tiene 20 s (≥ N/2 = 15 s) y debe contar como vieja; un umbral
// monotónico diría que no.
func TestEVIS056_UmbralUsaRelojDeParedNoMonotonico(t *testing.T) {
	t.Parallel()
	if unsafe.Sizeof(time.Time{}) != unsafe.Sizeof(tiempoCrudo{}) {
		t.Fatal("cambió el layout de time.Time")
	}
	t1 := time.Now() // con lectura monotónica
	ahora := t1.Add(20 * time.Second)
	(*tiempoCrudo)(unsafe.Pointer(&ahora)).ext -= int64(20 * time.Second) //nolint:gosec // fabrica el salto de pared
	require.Equal(t, time.Duration(0), ahora.Sub(t1), "precondición: monotónico 0")
	require.Equal(t, 20*time.Second, ahora.Round(0).Sub(t1.Round(0)), "precondición: pared 20 s")

	assert.Equal(t, 20*time.Second, transcurridoPared(ahora, t1))
	assert.True(t, estampaVieja(ahora, t1, 30*time.Second), "E-VIS-056: manda el reloj de pared")
}
