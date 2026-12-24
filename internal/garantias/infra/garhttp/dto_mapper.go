package garhttp

import (
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/app"
	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

func garantiaDTO(g *domain.Garantia) GarantiaDTO {
	dto := GarantiaDTO{
		ID:        g.ID().String(),
		Folio:     g.Folio().String(),
		Origen:    g.Origen().String(),
		ClienteID: g.ClienteID(),
		VentaID:   g.VentaID(),

		VentaPorVincular:    g.PorVincular(),
		VentaFolioCapturado: stringOpcional(g.VentaFolioCapturado()),
		Estado:              g.Estado().String(),
		Description:         g.Description(),
		GPSLat:              g.GPSLat(),
		GPSLon:              g.GPSLon(),
		AbiertoPor:          g.AbiertoPor(),
		CreatedAt:           formatTime(g.CreatedAt()),
		UpdatedAt:           formatTime(g.UpdatedAt()),
		Articulos:           make([]ArticuloDTO, 0, g.ArticulosCount()),

		AccionesDisponibles: accionesFolioDTO(domain.AccionesDisponiblesFolio(g)),
	}

	if estadoCuenta := g.EstadoCuenta(); estadoCuenta != nil {
		v := estadoCuenta.String()
		dto.EstadoCuenta = &v
	}

	if vigencia := g.VigenciaHasta(); vigencia != nil {
		v := vigencia.Format("2006-01-02")
		dto.VigenciaHasta = &v
	}

	dto.ClienteNombre = stringOpcional(g.ClienteNombre())
	dto.Calle = stringOpcional(g.Calle())
	dto.NumeroExterior = stringOpcional(g.NumeroExterior())
	dto.Colonia = stringOpcional(g.Colonia())
	dto.Localidad = stringOpcional(g.Localidad())
	dto.Ciudad = stringOpcional(g.Ciudad())
	dto.CodigoPostal = stringOpcional(g.CodigoPostal())

	if cerrado := g.CerradoEn(); cerrado != nil {
		v := formatTime(*cerrado)
		dto.CerradoEn = &v
	}

	for articulo := range g.Articulos() {
		dto.Articulos = append(dto.Articulos, articuloDTO(g, articulo))
	}

	return dto
}

func articuloDTO(g *domain.Garantia, a *domain.Articulo) ArticuloDTO {
	dto := ArticuloDTO{
		AccionesDisponibles: accionesDisponiblesDTO(domain.AccionesDisponibles(g, a)),
		ID:                  a.ID().String(),
		GarantiaID:          a.GarantiaID().String(),
		Rol:                 a.Rol().String(),
		ArticuloID:          a.ArticuloID(),
		Clave:               a.Clave(),
		Description:         a.Description(),
		Etapa:               a.Etapa().String(),
		Ubicacion:           a.Ubicacion().String(),
		CreatedAt:           formatTime(a.CreatedAt()),
		UpdatedAt:           formatTime(a.UpdatedAt()),
	}

	if reemplazaA := a.ReemplazaA(); reemplazaA != nil {
		v := reemplazaA.String()
		dto.ReemplazaA = &v
	}

	if ruta := a.Ruta(); ruta != nil {
		v := ruta.String()
		dto.Ruta = &v
	}

	if dictamen := a.Dictamen(); dictamen != nil {
		v := dictamen.String()
		dto.Dictamen = &v
	}

	if desenlace := a.Desenlace(); desenlace != nil {
		v := desenlace.String()
		dto.Desenlace = &v
	}

	if cerrado := a.CerradoEn(); cerrado != nil {
		v := formatTime(*cerrado)
		dto.CerradoEn = &v
	}

	return dto
}

// eventoDTO maps an event; articulo is the article it refers to, nil if none
// or unknown, and only feeds the detalle line.
func eventoDTO(e *domain.Evento, articulo *domain.Articulo, imagenes []*domain.Imagen) EventoDTO {
	dto := EventoDTO{
		ID:                e.ID().String(),
		GarantiaID:        e.GarantiaID().String(),
		Tipo:              e.Tipo().String(),
		Etiqueta:          e.EtiquetaLinea(),
		Detalle:           e.DetalleLinea(articulo),
		Description:       e.Description(),
		Usuario:           e.Usuario(),
		GPSLat:            e.GPSLat(),
		GPSLon:            e.GPSLon(),
		CreatedAt:         formatTime(e.CreatedAt()),
		DeviceCreatedAt:   formatTime(e.DeviceCreatedAt()),
		ClaveIdempotencia: e.ClaveIdempotencia(),
		DistanciaEntregaM: e.DistanciaEntregaM(),
		Imagenes:          make([]ImagenDTO, 0, len(imagenes)),
	}

	if articuloRef := e.ArticuloRef(); articuloRef != nil {
		v := articuloRef.String()
		dto.ArticuloRef = &v
	}

	if etapaDesde := e.EtapaDesde(); etapaDesde != nil {
		v := etapaDesde.String()
		dto.EtapaDesde = &v
	}

	if etapaHasta := e.EtapaHasta(); etapaHasta != nil {
		v := etapaHasta.String()
		dto.EtapaHasta = &v
	}

	if rol := e.RolDecisor(); rol != nil {
		v := rol.String()
		dto.RolDecisor = &v
	}

	if auditoria := e.AuditoriaGPS(); auditoria != nil {
		v := auditoria.String()
		dto.AuditoriaGPS = &v
	}

	if motivo := e.Motivo(); motivo != nil {
		v := motivo.String()
		dto.Motivo = &v
	}

	for _, imagen := range imagenes {
		dto.Imagenes = append(
			dto.Imagenes,
			imagenDTO(imagen, e.GarantiaID().String()),
		)
	}

	return dto
}

func imagenDTO(i *domain.Imagen, garantiaID string) ImagenDTO {
	return ImagenDTO{
		ID:          i.ID().String(),
		Tipo:        i.Tipo().String(),
		Description: i.Description(),
		SubidaPor:   i.SubidaPor(),
		CreatedAt:   formatTime(i.CreatedAt()),
		URL: "/garantias/" + garantiaID +
			"/eventos/" + i.EventoID().String() +
			"/imagenes/" + i.ID().String(),
	}
}

func formatTime(t time.Time) string {
	return t.UTC().Format(time.RFC3339Nano)
}

func stringOpcional(s string) *string {
	if s == "" {
		return nil
	}

	return &s
}

func accionesDisponiblesDTO(acciones []domain.AccionDisponible) []AccionDisponibleDTO {
	out := make([]AccionDisponibleDTO, 0, len(acciones))
	for _, a := range acciones {
		dto := AccionDisponibleDTO{Accion: a.Accion.String(), Etiqueta: a.Etiqueta}
		if a.EtapaDestino != nil {
			v := a.EtapaDestino.String()
			dto.EtapaDestino = &v
		}
		out = append(out, dto)
	}
	return out
}

func accionesFolioDTO(acciones []domain.AccionDisponible) []AccionFolioDTO {
	out := make([]AccionFolioDTO, 0, len(acciones))
	for _, a := range acciones {
		out = append(out, AccionFolioDTO{Accion: a.Accion.String(), Etiqueta: a.Etiqueta})
	}
	return out
}

func siguientePasoDTO(p *domain.SiguientePaso) *SiguientePasoDTO {
	if p == nil {
		return nil
	}
	dto := &SiguientePasoDTO{Accion: p.Accion.String(), Etiqueta: p.Etiqueta}
	if p.ArticuloID != nil {
		v := p.ArticuloID.String()
		dto.ArticuloID = &v
	}
	if p.EtapaDestino != nil {
		v := p.EtapaDestino.String()
		dto.EtapaDestino = &v
	}
	return dto
}

func pasosDTO(pasos []domain.PasoRuta) []PasoDTO {
	out := make([]PasoDTO, 0, len(pasos))
	for _, p := range pasos {
		dto := PasoDTO{Codigo: p.Codigo, Etiqueta: p.Etiqueta, Estado: string(p.Estado)}
		if p.Fecha != nil {
			v := formatTime(*p.Fecha)
			dto.Fecha = &v
		}
		out = append(out, dto)
	}
	return out
}

func seguimientoDTO(g *domain.Garantia, s domain.Seguimiento) *SeguimientoDTO {
	dto := &SeguimientoDTO{
		FaseEtiqueta:      g.Estado().Etiqueta(),
		EnFaseDesde:       formatTime(s.EnFaseDesde),
		DiasEnFase:        s.DiasEnFase,
		Detenido:          s.Detenido,
		UltimoMovimiento:  formatTime(s.UltimoMovimiento),
		DiasSinMovimiento: s.DiasSinMovimiento,
		SiguientePaso:     siguientePasoDTO(s.SiguientePaso),
		GrupoApp:          CodigoEtiquetaDTO{Codigo: s.GrupoApp.String(), Etiqueta: s.GrupoApp.Etiqueta()},
		Hitos:             pasosDTO(s.Hitos),
	}
	if s.Fase > 0 {
		f := s.Fase
		dto.Fase = &f
	}
	if s.UmbralDias > 0 {
		u := s.UmbralDias
		dto.UmbralDias = &u
	}
	if s.Vista != nil {
		dto.Vista = &CodigoEtiquetaDTO{Codigo: s.Vista.String(), Etiqueta: s.Vista.Etiqueta()}
	}
	if s.PasoApp != nil {
		dto.PasoApp = &PasoAppDTO{Numero: s.PasoApp.Numero, Etiqueta: s.PasoApp.Etiqueta}
	}
	if s.ArticuloPrincipal != nil {
		v := s.ArticuloPrincipal.Description()
		dto.ArticuloPrincipal = &v
	}
	return dto
}

func rutaDTO(r domain.RutaArticulo) *RutaArticuloDTO {
	return &RutaArticuloDTO{Tipo: r.Tipo.String(), TipoEtiqueta: r.Tipo.Etiqueta(), Pasos: pasosDTO(r.Pasos)}
}

// detalleGarantiaDTO es el folio del detalle: con seguimiento, y cada
// artículo con su ruta y su siguiente paso.
func detalleGarantiaDTO(d app.Detalle) GarantiaDTO {
	dto := garantiaDTO(d.Garantia)
	dto.Seguimiento = seguimientoDTO(d.Garantia, d.Seguimiento)
	for i := range dto.Articulos {
		id, err := uuid.Parse(dto.Articulos[i].ID)
		if err != nil {
			continue
		}
		if r, ok := d.Rutas[id]; ok {
			dto.Articulos[i].RutaArticulo = rutaDTO(r)
		}
		if p, ok := d.PasosArticulo[id]; ok {
			dto.Articulos[i].SiguientePaso = siguientePasoDTO(&p)
		}
	}
	return dto
}

func auditoriaDTO(a *app.AuditoriaEntregaVista) *AuditoriaEntregaDTO {
	if a == nil {
		return nil
	}
	dto := &AuditoriaEntregaDTO{
		Resultado:             a.Resultado.String(),
		ResultadoEtiqueta:     a.Resultado.Etiqueta(),
		DistanciaM:            a.DistanciaM,
		RequiereJustificacion: a.RequiereJustificacion,
	}
	if a.EntregadoEn != nil {
		v := formatTime(*a.EntregadoEn)
		dto.EntregadoEn = &v
	}
	return dto
}
