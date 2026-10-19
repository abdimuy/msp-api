//nolint:misspell // vocabulario español por convención del proyecto.
package desempenohttp

// DTOs del contrato v2.2 (docs/superpowers/specs/2026-10-14-desempeno-contratos.md §8).
// Tipos aparte de los de v2.1 a propósito: v2.1 queda congelado byte a byte
// para el escritorio 1.26.0 (spec §6.1). Regla §0: nunca omitempty.

// EjeDTO — horas [desde_hora, hasta_hora) de la línea.
type EjeDTO struct {
	DesdeHora int `json:"desde_hora"`
	HastaHora int `json:"hasta_hora"`
}

// CoberturaPorColumnaDTO — las tres columnas más sin_nada (E-INF-018).
type CoberturaPorColumnaDTO struct {
	PorVisitar int `json:"por_visitar"`
	NoPaga     int `json:"no_paga"`
	Pagados    int `json:"pagados"`
	SinNada    int `json:"sin_nada"`
}

// MovimientoDTO — ultimo_movimiento.
type MovimientoDTO struct {
	ID   string `json:"id"`
	Tipo string `json:"tipo"`
	Hora string `json:"hora"`
}

// PromedioDiarioDTO — totales de la semana entre días transcurridos.
type PromedioDiarioDTO struct {
	Dias           int     `json:"dias"`
	MinutosActivos int     `json:"minutos_activos"`
	PagosImporte   string  `json:"pagos_importe"`
	Visitas        float64 `json:"visitas"`
}

// UsuarioTableroV22DTO — una fila v2.2: la de v2.1 sin cobertura_por_segmento y con los campos nuevos.
type UsuarioTableroV22DTO struct {
	UID                 string                 `json:"uid"`
	Nombre              string                 `json:"nombre"`
	Email               string                 `json:"email"`
	ZonaID              *int                   `json:"zona_id"`
	ZonaNombre          *string                `json:"zona_nombre"`
	Configurado         bool                   `json:"configurado"`
	MotivoNoConfigurado *string                `json:"motivo_no_configurado"`
	InicioSemana        *string                `json:"inicio_semana"`
	VentasUniverso      int                    `json:"ventas_universo"`
	EstadoAhora         string                 `json:"estado_ahora"`
	EstadoDesde         *string                `json:"estado_desde"`
	Ultima              *UltimaDTO             `json:"ultima"`
	PrimeraActividad    *string                `json:"primera_actividad"`
	UltimaActividad     *string                `json:"ultima_actividad"`
	MinutosActivos      int                    `json:"minutos_activos"`
	Pausas              PausasResumenDTO       `json:"pausas"`
	Pagos               ConteoImporteDTO       `json:"pagos"`
	PagosPorForma       PagosPorFormaDTO       `json:"pagos_por_forma"`
	Condonaciones       ConteoImporteDTO       `json:"condonaciones"`
	NoAplicados         ConteoImporteDTO       `json:"no_aplicados"`
	Visitas             int                    `json:"visitas"`
	Cobertura           CoberturaDTO           `json:"cobertura"`
	CoberturaPorColumna CoberturaPorColumnaDTO `json:"cobertura_por_columna"`
	Cobro               CobroDTO               `json:"cobro"`
	Lineas              []LineaDelDiaDTO       `json:"lineas"`
	SemanaVencida       bool                   `json:"semana_vencida"`
	UltimoMovimiento    *MovimientoDTO         `json:"ultimo_movimiento"`
	PromedioDiario      *PromedioDiarioDTO     `json:"promedio_diario"`
}

// TableroV22DTO — GET /desempeno/usuarios?contrato=2.2.
type TableroV22DTO struct {
	GeneradoAt string                 `json:"generado_at"`
	Hoy        string                 `json:"hoy"`
	Periodo    string                 `json:"periodo"`
	PausaMin   int                    `json:"pausa_min"`
	Eje        EjeDTO                 `json:"eje"`
	Usuarios   []UsuarioTableroV22DTO `json:"usuarios"`
}

// UsuarioV22DTO — GET /desempeno/usuarios/{uid}?contrato=2.2 (contrato §8).
type UsuarioV22DTO struct {
	GeneradoAt      string               `json:"generado_at"`
	Hoy             string               `json:"hoy"`
	Periodo         string               `json:"periodo"`
	PausaMin        int                  `json:"pausa_min"`
	Eje             EjeDTO               `json:"eje"`
	Usuario         UsuarioTableroV22DTO `json:"usuario"`
	InicioSemanaDia *string              `json:"inicio_semana_dia"`
	DiasNavegables  []string             `json:"dias_navegables"`
}

// HorarioDTO — eco del horario de la consulta (jornada v2.2).
type HorarioDTO struct {
	DesdeHora string `json:"desde_hora"`
	HastaHora string `json:"hasta_hora"`
}

// ResumenJornadaV22DTO — el resumen v2.1 con condonaciones {n, importe}.
type ResumenJornadaV22DTO struct {
	PrimeraActividad *string          `json:"primera_actividad"`
	UltimaActividad  *string          `json:"ultima_actividad"`
	MinutosActivos   int              `json:"minutos_activos"`
	Pausas           PausasResumenDTO `json:"pausas"`
	Pagos            ConteoImporteDTO `json:"pagos"`
	Visitas          int              `json:"visitas"`
	Condonaciones    ConteoImporteDTO `json:"condonaciones"`
	Clientes         int              `json:"clientes"`
}

// JornadaV22DTO — jornada con hoy, eje y horario.
type JornadaV22DTO struct {
	UID         string               `json:"uid"`
	Fecha       string               `json:"fecha"`
	Hoy         string               `json:"hoy"`
	PausaMin    int                  `json:"pausa_min"`
	GeneradoAt  string               `json:"generado_at"`
	Eje         EjeDTO               `json:"eje"`
	Horario     *HorarioDTO          `json:"horario"`
	Actividades []ActividadDTO       `json:"actividades"`
	Linea       LineaDelDiaDTO       `json:"linea"`
	Senales     []SenalDTO           `json:"senales"`
	Resumen     ResumenJornadaV22DTO `json:"resumen"`
}

// ConteosColumnasDTO — conteos de cuentas v2.2 (E-INF-018).
type ConteosColumnasDTO struct {
	PorVisitar int `json:"por_visitar"`
	NoPaga     int `json:"no_paga"`
	Pagados    int `json:"pagados"`
	SinNada    int `json:"sin_nada"`
	Total      int `json:"total"`
}

// CuentaV22DTO — CuentaDTO con columna (nunca null) en lugar de segmento.
type CuentaV22DTO struct {
	VentaID         int                 `json:"venta_id"`
	DoctoPVID       *int                `json:"docto_pv_id"`
	Folio           *string             `json:"folio"`
	ClienteID       int                 `json:"cliente_id"`
	ClienteNombre   string              `json:"cliente_nombre"`
	Producto        *string             `json:"producto"`
	Estado          string              `json:"estado"`
	Trato           string              `json:"trato"`
	Etiqueta        string              `json:"etiqueta"`
	Detalle         string              `json:"detalle"`
	Columna         string              `json:"columna"`
	ConAlgo         bool                `json:"con_algo"`
	DeterminadoPor  *string             `json:"determinado_por"`
	UltimaActividad *ActividadCuentaDTO `json:"ultima_actividad"`
	Saldo           string              `json:"saldo"`
	Parcialidad     string              `json:"parcialidad"`
	AbonoSemana     string              `json:"abono_semana"`
	NumAtrasos      int                 `json:"num_atrasos"`
	Nueva           bool                `json:"nueva"`
}

// CuentasV22DTO — GET /desempeno/usuarios/{uid}/cuentas?contrato=2.2.
type CuentasV22DTO struct {
	InicioSemana string             `json:"inicio_semana"`
	Conteos      ConteosColumnasDTO `json:"conteos"`
	Cuentas      []CuentaV22DTO     `json:"cuentas"`
}

// UltimoMovimientoUsuarioDTO — un elemento del lote; ultimo_movimiento null =
// sin movimiento en 92 días (contrato §8, E-INF-023).
type UltimoMovimientoUsuarioDTO struct {
	UID              string         `json:"uid"`
	UltimoMovimiento *MovimientoDTO `json:"ultimo_movimiento"`
}

// UltimosMovimientosDTO — GET /desempeno/ultimo-movimiento?contrato=2.2&uids=….
type UltimosMovimientosDTO struct {
	GeneradoAt string                       `json:"generado_at"`
	Usuarios   []UltimoMovimientoUsuarioDTO `json:"usuarios"`
}
