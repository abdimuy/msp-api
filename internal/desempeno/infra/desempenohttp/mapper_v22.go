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
