package domain

import "slices"

// EstadoCuenta represents the client account state snapshot taken when a
// client-origin warranty folio is opened.
type EstadoCuenta string

// EstadoCuenta values represent the client account state snapshot.
const (
	EstadoCuentaLiquidada      EstadoCuenta = "liquidada"
	EstadoCuentaSaldoPendiente EstadoCuenta = "saldo_pendiente"
)

// estadosCuentaOrdenados lists both account-state snapshots once. It is the
// single source of truth: IsValid accepts exactly these values and the catalog
// endpoint hands out exactly these, with their labels (R11).
var estadosCuentaOrdenados = []EstadoCuenta{
	EstadoCuentaLiquidada, EstadoCuentaSaldoPendiente,
}

// EstadosCuenta returns both account-state snapshots in a stable order, as a
// fresh slice the caller may keep or reorder.
func EstadosCuenta() []EstadoCuenta { return slices.Clone(estadosCuentaOrdenados) }

// ParseEstadoCuenta validates and returns an EstadoCuenta.
// Returns ErrEstadoCuentaInvalido if s is not "liquidada" or "saldo_pendiente".
func ParseEstadoCuenta(s string) (EstadoCuenta, error) {
	e := EstadoCuenta(s)
	if !e.IsValid() {
		return "", ErrEstadoCuentaInvalido
	}
	return e, nil
}

// IsValid reports whether e is a known EstadoCuenta value: exactly the values of
// estadosCuentaOrdenados, so the catalog and the validation cannot drift apart.
func (e EstadoCuenta) IsValid() bool {
	return slices.Contains(estadosCuentaOrdenados, e)
}

// Etiqueta returns the Spanish label the screens show for e. An unknown value
// comes back as its own code so a screen never renders an empty cell.
func (e EstadoCuenta) Etiqueta() string {
	switch e {
	case EstadoCuentaLiquidada:
		return "Liquidada"
	case EstadoCuentaSaldoPendiente:
		return "Saldo pendiente"
	}
	return string(e)
}

// String returns the string representation of e.
func (e EstadoCuenta) String() string { return string(e) }

// EsLiquidada reports whether the account had no outstanding balance.
func (e EstadoCuenta) EsLiquidada() bool { return e == EstadoCuentaLiquidada }
