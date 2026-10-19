//nolint:misspell // vocabulario español por convención del proyecto.
package desempenohttp

import (
	desempenoapp "github.com/abdimuy/msp-api/internal/desempeno/app"
	"github.com/abdimuy/msp-api/internal/desempeno/domain"
)

func aEjeDTO(e domain.Eje) EjeDTO { return EjeDTO{DesdeHora: e.DesdeHora, HastaHora: e.HastaHora} }

func aTableroV22DTO(t desempenoapp.Tablero) TableroV22DTO {
	dto := TableroV22DTO{
		GeneradoAt: hora(t.GeneradoAt), Hoy: t.Hoy.String(), Periodo: string(t.Periodo), PausaMin: t.PausaMin,
		Eje: aEjeDTO(t.Eje), Usuarios: make([]UsuarioTableroV22DTO, 0, len(t.Filas)),
	}
	for _, f := range t.Filas {
		dto.Usuarios = append(dto.Usuarios, aFilaV22DTO(f))
	}
	return dto
}

// aFilaV22DTO parte de la fila v2.1 para no duplicar la lógica de nulos y dinero.
func aFilaV22DTO(f desempenoapp.FilaTablero) UsuarioTableroV22DTO {
	b := aFilaDTO(f)
	dto := UsuarioTableroV22DTO{
		UID: b.UID, Nombre: b.Nombre, Email: b.Email, ZonaID: b.ZonaID, ZonaNombre: b.ZonaNombre,
		Configurado: b.Configurado, MotivoNoConfigurado: b.MotivoNoConfigurado, InicioSemana: b.InicioSemana,
		VentasUniverso: b.VentasUniverso, EstadoAhora: b.EstadoAhora, EstadoDesde: b.EstadoDesde, Ultima: b.Ultima,
		PrimeraActividad: b.PrimeraActividad, UltimaActividad: b.UltimaActividad, MinutosActivos: b.MinutosActivos,
		Pausas: b.Pausas, Pagos: b.Pagos, PagosPorForma: b.PagosPorForma, Condonaciones: b.Condonaciones,
		NoAplicados: b.NoAplicados, Visitas: b.Visitas, Cobertura: b.Cobertura, Cobro: b.Cobro, Lineas: b.Lineas,
		CoberturaPorColumna: CoberturaPorColumnaDTO{
			PorVisitar: f.PorColumna.PorVisitar, NoPaga: f.PorColumna.NoPaga,
			Pagados: f.PorColumna.Pagados, SinNada: f.PorColumna.SinNada,
		},
		SemanaVencida: f.SemanaVencida,
	}
	if m := f.UltimoMovimiento; m != nil {
		dto.UltimoMovimiento = &MovimientoDTO{ID: m.ID, Tipo: string(m.Tipo), Hora: hora(m.Hora)}
	}
	if p := f.PromedioDiario; p != nil {
		dto.PromedioDiario = &PromedioDiarioDTO{
			Dias: p.Dias, MinutosActivos: p.MinutosActivos, PagosImporte: dinero(p.PagosImporte),
			Visitas: p.Visitas.InexactFloat64(),
		}
	}
	return dto
}

func aUsuarioV22DTO(v desempenoapp.VistaUsuario) UsuarioV22DTO {
	dto := UsuarioV22DTO{
		GeneradoAt: hora(v.GeneradoAt), Hoy: v.Hoy.String(), Periodo: string(v.Periodo), PausaMin: v.PausaMin,
		Eje: aEjeDTO(v.Eje), Usuario: aFilaV22DTO(v.Fila), DiasNavegables: make([]string, 0, len(v.DiasNavegables)),
	}
	if v.InicioSemanaDia != nil {
		s := v.InicioSemanaDia.String()
		dto.InicioSemanaDia = &s
	}
	for _, d := range v.DiasNavegables {
		dto.DiasNavegables = append(dto.DiasNavegables, d.String())
	}
	return dto
}

// aJornadaV22DTO parte de la jornada v2.1 para no duplicar actividades, línea
// ni señales.
func aJornadaV22DTO(v desempenoapp.VistaJornada) JornadaV22DTO {
	b := aJornadaDTO(v)
	r := v.Jornada.Resumen
	dto := JornadaV22DTO{
		UID: b.UID, Fecha: b.Fecha, Hoy: v.Hoy.String(), PausaMin: b.PausaMin, GeneradoAt: b.GeneradoAt,
		Eje: aEjeDTO(v.Eje), Actividades: b.Actividades, Linea: b.Linea, Senales: b.Senales,
		Resumen: ResumenJornadaV22DTO{
			PrimeraActividad: b.Resumen.PrimeraActividad, UltimaActividad: b.Resumen.UltimaActividad,
			MinutosActivos: b.Resumen.MinutosActivos, Pausas: b.Resumen.Pausas, Pagos: b.Resumen.Pagos,
			Visitas: b.Resumen.Visitas, Condonaciones: conteo(r.Condonaciones), Clientes: b.Resumen.Clientes,
		},
	}
	if h := v.Horario; h != nil {
		dto.Horario = &HorarioDTO{DesdeHora: h.Desde.String(), HastaHora: h.Hasta.String()}
	}
	return dto
}

// aCuentasV22DTO parte de las cuentas v2.1 y cambia segmento por columna.
func aCuentasV22DTO(v desempenoapp.VistaCuentas) CuentasV22DTO {
	b := aCuentasDTO(v)
	dto := CuentasV22DTO{
		InicioSemana: b.InicioSemana,
		Conteos: ConteosColumnasDTO{
			PorVisitar: v.Columnas.PorVisitar, NoPaga: v.Columnas.NoPaga, Pagados: v.Columnas.Pagados,
			SinNada: v.Columnas.SinNada, Total: v.Columnas.Total,
		},
		Cuentas: make([]CuentaV22DTO, 0, len(b.Cuentas)),
	}
	for i, c := range b.Cuentas {
		dto.Cuentas = append(dto.Cuentas, CuentaV22DTO{
			VentaID: c.VentaID, DoctoPVID: c.DoctoPVID, Folio: c.Folio, ClienteID: c.ClienteID,
			ClienteNombre: c.ClienteNombre, Producto: c.Producto, Estado: c.Estado, Trato: c.Trato,
			Etiqueta: c.Etiqueta, Detalle: c.Detalle, Columna: string(v.Cuentas[i].Columna), ConAlgo: c.ConAlgo,
			DeterminadoPor: c.DeterminadoPor, UltimaActividad: c.UltimaActividad, Saldo: c.Saldo,
			Parcialidad: c.Parcialidad, AbonoSemana: c.AbonoSemana, NumAtrasos: c.NumAtrasos, Nueva: c.Nueva,
		})
	}
	return dto
}

// aUltimosMovimientosDTO mapea el lote (contrato §8, E-INF-023); usuarios
// nunca es null.
func aUltimosMovimientosDTO(v desempenoapp.VistaUltimosMovimientos) UltimosMovimientosDTO {
	dto := UltimosMovimientosDTO{GeneradoAt: hora(v.GeneradoAt), Usuarios: make([]UltimoMovimientoUsuarioDTO, 0, len(v.Usuarios))}
	for _, u := range v.Usuarios {
		e := UltimoMovimientoUsuarioDTO{UID: u.UID}
		if m := u.UltimoMovimiento; m != nil {
			e.UltimoMovimiento = &MovimientoDTO{ID: m.ID, Tipo: string(m.Tipo), Hora: hora(m.Hora)}
		}
		dto.Usuarios = append(dto.Usuarios, e)
	}
	return dto
}
