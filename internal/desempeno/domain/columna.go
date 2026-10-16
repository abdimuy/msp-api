//nolint:misspell // vocabulario español por convención del proyecto.
package domain

// Columna es la columna de la lista de cuentas en contrato v2.2 (D18,
// E-INF-018): la misma en el teléfono (msp-app-kt core/common
// ColumnaDeCobranza.kt) y en el escritorio. Reemplaza a Segmento, que se
// conserva sin cambios sólo para servir v2.1.
type Columna string

// Las tres columnas, en el orden en que se pintan.
const (
	ColumnaPorVisitar Columna = "por_visitar"
	ColumnaNoPaga     Columna = "no_paga"
	ColumnaPagados    Columna = "pagados"
)

// Columnas devuelve las tres en orden de pantalla.
func Columnas() []Columna { return []Columna{ColumnaPorVisitar, ColumnaNoPaga, ColumnaPagados} }

// ParseColumna valida un código del contrato v2.2.
func ParseColumna(s string) (Columna, error) {
	for _, c := range Columnas() {
		if string(c) == s {
			return c, nil
		}
	}
	return "", ErrParametroInvalido.WithField("parametro", "columna")
}

// ColumnaDe es total: toda cuenta cae en exactamente una columna. La pregunta
// de la lista es "¿a qué puerta voy?": todo lo que pide ir —negativas, citas
// de cualquier fecha, promesas vencidas o de hoy— va a por visitar; sólo la
// promesa con fecha posterior a hoy se aparta (no paga). Pagado y abono
// parcial van a pagados (la etiqueta del parcial sigue siendo "Abonó parcial").
// hoy es el día de negocio (America/Mexico_City). Decisión D18 del dueño,
// 2026-10-15; evidencia E-INF-018.
func ColumnaDe(r ResultadoCuenta, hoy Fecha) Columna {
	trato := TratoDe(r)
	if trato == TratoPagado || trato == TratoParcial {
		return ColumnaPagados
	}
	if trato == TratoDiferido && r.FechaPromesa != nil && r.FechaPromesa.Despues(hoy) {
		return ColumnaNoPaga
	}
	return ColumnaPorVisitar
}
