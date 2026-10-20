package outbound

import (
	"context"
	"testing"
)

// AvisadorNulo es lo que el arranque inyecta cuando FCM está apagado o la
// credencial no carga (cmd/api/visitas_wiring.go). Su contrato es no fallar
// nunca —para ninguna zona y aunque la petición ya se haya cancelado—: un
// error aquí lo registraría el servicio como aviso fallido sin que exista
// aviso alguno.
func TestAvisadorNulo_NuncaFalla(t *testing.T) {
	t.Parallel()

	var avisador AvisadorDeZona = AvisadorNulo{}
	cancelado, cancelar := context.WithCancel(context.Background())
	cancelar()

	for _, c := range []struct {
		ctx  context.Context //nolint:containedctx // tabla de casos.
		zona int
	}{
		{context.Background(), 7},
		{context.Background(), 0},
		{cancelado, 12},
	} {
		if err := avisador.AvisarSync(c.ctx, c.zona); err != nil {
			t.Fatalf("AvisadorNulo.AvisarSync(zona %d) devolvió %v; debe ser nil", c.zona, err)
		}
	}
}
