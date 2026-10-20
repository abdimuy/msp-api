package outbound

import "context"

// AvisadorDeZona wakes the phones of a zona so they pull the tareas channel
// (spec §6.4, DA-10). It is ONLY an alarm clock: the message carries no ids
// and no names, and the phone always reads the truth through the cursor
// channel. The service calls it AFTER the COMMIT of crear/cancelar, never
// inside the transaction; an error is logged by the implementation and must
// not change the HTTP answer — the 15-minute periodic sync brings the tarea.
type AvisadorDeZona interface {
	AvisarSync(ctx context.Context, zonaID int) error
}

// AvisadorNulo is the AvisadorDeZona used when TAREAS_FCM_ENABLED=false, when
// FCM_CREDENTIALS_FILE is empty, or when the credential does not load. It
// sends nothing and never fails.
type AvisadorNulo struct{}

// AvisarSync does nothing and returns nil.
func (AvisadorNulo) AvisarSync(context.Context, int) error { return nil }
