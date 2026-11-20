//nolint:misspell // nombres de tablas de Microsip.
package outbound

import (
	"context"
	"time"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// AgendaRepo is the READ-ONLY side of the server agenda (P2 Tarea 11, spec
// §5.5): the three inputs of domain.DerivarCompromisos for one zona. Nothing
// behind this port writes; the money tables it reads (MSP_SALDOS_VENTAS,
// MSP_PAGOS_VENTAS, MSP_PAGOS_RECIBIDOS, IMPORTES_DOCTOS_CC, DOCTOS_CC) are
// only SELECTed (TestSinEscriturasDeDinero).
type AgendaRepo interface {
	// VisitasDeAgenda returns the visitas of the zona's download — the SAME
	// WHERE as sync, digest, ids and by-ids (whereBajada: predicate of spec
	// §5.4.2 plus the safe mark), read with the mark taken BEFORE the
	// transaction begins (E-VIS-061). What the phone can download is exactly
	// what the server derives from, so the two derivations can agree (I5).
	VisitasDeAgenda(ctx context.Context, zonaID int, desde time.Time) ([]VisitaBajada, error)
	// CuentasDeAgenda returns the ventas of the zona (MSP_SALDOS_VENTAS, not
	// cancelled, with or without saldo) whose cliente is in clientes or whose
	// id is in ventas. Only those can have a compromiso: the derivation needs
	// an applicable visita, and a visita applies by cliente or by venta.
	CuentasDeAgenda(ctx context.Context, zonaID int, clientes, ventas []int) ([]domain.CuentaCompromiso, error)
	// PagosDeVentas returns the payments to ventas that can close a
	// compromiso captured on or after desde: applied ones (concepts 87327 and
	// 27969, not cancelled) and the app's pending captures (Rechazado =
	// INTENTOS > 0, DA-8).
	PagosDeVentas(ctx context.Context, ventas []int, desde time.Time) ([]domain.PagoCompromiso, error)
}
