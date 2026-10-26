//nolint:misspell // vocabulario español por convención del proyecto.
package app

import (
	"context"
	"sort"
	"time"

	"github.com/shopspring/decimal"
	"golang.org/x/sync/errgroup"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/desempeno/ports/outbound"
)

// Periodo del tablero (contrato §2).
type Periodo string

// Periodos.
const (
	PeriodoHoy    Periodo = "hoy"
	PeriodoSemana Periodo = "semana"
)

// TableroInput lleva los parámetros crudos de GET /desempeno/usuarios.
type TableroInput struct {
	Periodo   string
	PausaMin  string
	DesdeHora string
	HastaHora string
	// Contrato: "" o "2.1" sirve v2.1 congelado; "2.2" el contrato nuevo (spec §6.1).
	Contrato string
}

// Tablero tiene una fila por usuario, sin totales del equipo (D14).
type Tablero struct {
	GeneradoAt time.Time
	// Hoy es el día de negocio del mismo ahora de la respuesta (v2.2).
	Hoy      domain.Fecha
	Periodo  Periodo
	PausaMin int
	Contrato Contrato
	// Eje es uno solo para todas las filas (v2.2, D21); en v2.1 es el fijo 7–20.
	Eje   domain.Eje
	Filas []FilaTablero
}

// PagosPorForma cuenta solo efectivo, transferencia y cheque (no existe "depósito").
type PagosPorForma struct {
	Efectivo      domain.ConteoImporte
	Transferencia domain.ConteoImporte
	Cheque        domain.ConteoImporte
}

// CoberturaPorSegmento cuenta de la semana por segmento + sin nada.
type CoberturaPorSegmento struct {
	SinVisitar int
	Volver     int
	Despues    int
	Pagados    int
	SinNada    int
}

// CoberturaPorColumna cuenta de la semana por columna (v2.2, D18, E-INF-018):
// por_visitar + no_paga + pagados == cobertura.total; sin_nada es un filtro.
type CoberturaPorColumna struct {
	PorVisitar int
	NoPaga     int
	Pagados    int
	SinNada    int
}

// PromedioDiario son los totales de la semana entre los días transcurridos
// (v2.2, D26-3). Sólo en periodo semana.
type PromedioDiario struct {
	Dias           int
	MinutosActivos int
	PagosImporte   decimal.Decimal
	Visitas        decimal.Decimal
}

// UltimoMovimiento es la actividad más reciente que registró el usuario
// dentro del alcance de la consulta (v2.2, D19, E-INF-020, E-INF-023): en el
// tablero nil = nada en 7 días; en la ficha y el lote, nada en 92 días.
type UltimoMovimiento struct {
	ID   string
	Tipo domain.TipoActividad
	Hora time.Time
}

// UltimaActividad es `ultima {id, tipo, hora, cliente_nombre}`.
type UltimaActividad struct {
	ID            string
	Tipo          domain.TipoActividad
	Hora          time.Time
	ClienteNombre string
}

// FilaTablero lleva las cifras de UN usuario. Pagos, visitas y pausas son del
// periodo y solo de lo que ESTE usuario registró; cobertura y cobro son de la
// semana del usuario (contrato §2) sobre toda la actividad de su zona
// (decisión D-API-5).
type FilaTablero struct {
	Usuario             domain.UsuarioCobranza
	Configurado         bool
	MotivoNoConfigurado string
	VentasUniverso      int
	EstadoAhora         domain.EstadoAhora
	EstadoDesde         *time.Time
	Ultima              *UltimaActividad
	PrimeraActividad    *time.Time
	UltimaActividadHora *time.Time
	MinutosActivos      int
	Pausas              domain.ResumenPausas
	Pagos               domain.ConteoImporte
	PagosPorForma       PagosPorForma
	Condonaciones       domain.ConteoImporte
	NoAplicados         domain.ConteoImporte
	Visitas             int
	CoberturaConAlgo    int
	CoberturaTotal      int
	PorSegmento         CoberturaPorSegmento
	PorColumna          CoberturaPorColumna
	Cobro               domain.Cobro
	Lineas              []domain.LineaDelDia
	PromedioDiario      *PromedioDiario
	SemanaVencida       bool
	UltimoMovimiento    *UltimoMovimiento
}

func parsePeriodo(s string) (Periodo, error) {
	switch Periodo(s) {
	case "", PeriodoHoy:
		return PeriodoHoy, nil
	case PeriodoSemana:
		return PeriodoSemana, nil
	}
	return "", domain.ErrParametroInvalido.WithField("parametro", "periodo")
}

// Tablero arma una fila por usuario. Las lecturas son por lote y no por
// usuario ni por zona: una de actividades (tres sentencias), una de universo
// (una sentencia) y una de cobro de rutas (dos sentencias) para TODA la flota,
// las tres a la vez,
// sea cual sea el número de zonas; el reparto por zona, inicio de semana y
// usuario se hace en Go con las mismas reglas de ventana de la lectura por
// zona (E-INF-014: antes 220 sentencias y 8–9 s por petición con 44 zonas
// en dev; por lote 6 sentencias y 1.6–1.9 s). Un error de Firebird falla la consulta
// completa: el tablero nunca muestra cifras a medias.
func (s *Service) Tablero(ctx context.Context, in TableroInput) (Tablero, error) {
	periodo, err := parsePeriodo(in.Periodo)
	if err != nil {
		return Tablero{}, err
	}
	c, err := ParseContrato(in.Contrato)
	if err != nil {
		return Tablero{}, err
	}
	p, err := domain.NuevosParametrosJornada(in.PausaMin, in.DesdeHora, in.HastaHora)
	if err != nil {
		return Tablero{}, err
	}
	p = c.Parametros(p)
	todos, err := s.usuarios.ListarUsuarios(ctx)
	if err != nil {
		return Tablero{}, err
	}
	// El índice de registradores lleva a TODOS: la atribución de una actividad
	// no depende de que su autor se liste.
	ix := domain.NuevoIndiceUsuarios(todos)
	excluidas, err := s.zonas.ZonasExcluidas(ctx)
	if err != nil {
		return Tablero{}, err
	}
	us := make([]domain.UsuarioCobranza, 0, len(todos))
	for _, u := range todos {
		if u.ZonaID > 0 && excluidas[u.ZonaID] {
			continue
		}
		us = append(us, u)
	}
	ahora := s.clock.Now()
	// El tablero no corre la etapa de 92 días: null = sin movimiento en 7
	// días (contrato §8, E-INF-023).
	filas, err := s.calcularFilas(ctx, us, ix, ahora, periodo, p, c, alcanceSieteDias)
	if err != nil {
		return Tablero{}, err
	}
	t := Tablero{
		GeneradoAt: ahora, Hoy: domain.DiaDe(ahora, s.loc), Periodo: periodo, PausaMin: p.PausaMin,
		Contrato: c, Eje: domain.EjePorOmision, Filas: filas,
	}
	if c == Contrato22 {
		t.Eje = domain.EjeDe(p.Horario, horasDeFilas(t.Filas), s.loc)
		for i := range t.Filas {
			for j := range t.Filas[i].Lineas {
				t.Filas[i].Lineas[j] = t.Filas[i].Lineas[j].EnEje(t.Eje)
			}
		}
	}
	sort.SliceStable(t.Filas, func(i, j int) bool {
		a, b := t.Filas[i].Usuario, t.Filas[j].Usuario
		if a.ZonaNombre != b.ZonaNombre {
			return a.ZonaNombre < b.ZonaNombre
		}
		return a.Nombre < b.Nombre
	})
	return t, nil
}

// calcularFilas lee la flota por lote y arma una fila por usuario en el orden
// recibido. v2.2 suma promedio_diario en semana y ultimo_movimiento hasta el
// alcance pedido (tablero 7 días, ficha 92; E-INF-023).
func (s *Service) calcularFilas(
	ctx context.Context, us []domain.UsuarioCobranza, ix domain.IndiceUsuarios, ahora time.Time,
	periodo Periodo, p domain.ParametrosJornada, c Contrato, alcance alcanceUltimoMovimiento,
) ([]FilaTablero, error) {
	semanas, err := s.semanasDelTablero(ctx, us, ix, ahora, c == Contrato22)
	if err != nil {
		return nil, err
	}
	filas := make([]FilaTablero, len(us))
	for i, u := range us {
		filas[i] = s.filaTablero(semanas, contexto{usuario: u, indice: ix, ahora: ahora}, periodo, p, c)
	}
	if c == Contrato22 {
		if err := s.llenarUltimoMovimiento(ctx, filas, ix, ahora, alcance, true); err != nil {
			return nil, err
		}
	}
	return filas, nil
}

func promedioDe(f FilaTablero, dias int) *PromedioDiario {
	if dias <= 0 {
		return nil
	}
	d := decimal.NewFromInt(int64(dias))
	return &PromedioDiario{
		Dias:           dias,
		MinutosActivos: int(decimal.NewFromInt(int64(f.MinutosActivos)).Div(d).Round(0).IntPart()),
		PagosImporte:   f.Pagos.Importe.Div(d).Round(2),
		Visitas:        decimal.NewFromInt(int64(f.Visitas)).Div(d).Round(2),
	}
}

func horasDeFilas(fs []FilaTablero) []time.Time {
	var ls []domain.LineaDelDia
	for _, f := range fs {
		ls = append(ls, f.Lineas...)
	}
	return domain.HorasDeLineas(ls)
}

func filaVacia(u domain.UsuarioCobranza, motivo string) FilaTablero {
	cero := domain.ConteoImporte{Importe: decimal.Zero}
	return FilaTablero{
		Usuario: u, MotivoNoConfigurado: motivo, EstadoAhora: domain.EstadoAhoraNoHaEmpezado,
		Pagos: cero, Condonaciones: cero, NoAplicados: cero,
		PagosPorForma: PagosPorForma{Efectivo: cero, Transferencia: cero, Cheque: cero},
		Cobro:         domain.Cobro{Cobrado: decimal.Zero, Esperado: decimal.Zero},
		Lineas:        []domain.LineaDelDia{},
	}
}

// claveSemana identifica una semana compartible: la misma zona con el mismo
// inicio da el mismo universo, las mismas actividades y el mismo cobro de rutas
// (rutas app/cobranza_usuarios.go CobranzaDeUsuario solo usa ZonaID e
// InicioSemana del usuario).
type claveSemana struct {
	zona   int
	inicio int64
}

func claveSemanaDe(u domain.UsuarioCobranza) claveSemana {
	return claveSemana{zona: u.ZonaID, inicio: u.InicioSemana.UnixNano()}
}

// semanaDeZona es de solo lectura una vez armada: cada fila filtra con
// registradasPor, que copia.
type semanaDeZona struct {
	sem   semana
	cobro domain.Cobro
	hoy   []domain.Actividad // actividades de hoy de TODA la zona
}

// semanasDelTablero arma la semana de cada (zona, inicio) de los usuarios
// configurados con tres lecturas por lote. Las de hoy: si la semana empezó
// antes de hoy ya están en la semana; si empezó hoy a media jornada, se piden
// desde las 00:00 como una ventana más del mismo lote.
func (s *Service) semanasDelTablero(
	ctx context.Context, us []domain.UsuarioCobranza, ix domain.IndiceUsuarios, ahora time.Time, vencidasFuera bool,
) (map[claveSemana]*semanaDeZona, error) {
	inicioHoy := domain.DiaDe(ahora, s.loc).InicioDelDia(s.loc)
	var (
		claves    []claveSemana
		ventanas  []domain.Ventana
		repres    []domain.UsuarioCobranza
		consAct   []outbound.ConsultaActividades
		consUni   []outbound.ConsultaUniverso
		hoyAparte = map[int]int{} // índice de clave → índice de su consulta de hoy
		vistas    = map[claveSemana]bool{}
	)
	for _, u := range us {
		if ok, _ := u.ConfiguracionEn(ahora); !ok {
			continue
		}
		if vencidaFueraDelLote(u, ahora, vencidasFuera) {
			continue
		}
		k := claveSemanaDe(u)
		if vistas[k] {
			continue
		}
		vistas[k] = true
		v, err := ventanaDe(contexto{usuario: u, indice: ix, ahora: ahora})
		if err != nil {
			return nil, err
		}
		claves, ventanas, repres = append(claves, k), append(ventanas, v), append(repres, u)
		consUni = append(consUni, outbound.ConsultaUniverso{ZonaID: u.ZonaID, InicioSemana: v.Inicio()})
		consAct = append(consAct, outbound.ConsultaActividades{ZonaID: u.ZonaID, Desde: v.Inicio(), Hasta: v.Fin()})
	}
	for i, v := range ventanas {
		if v.Inicio().After(inicioHoy) {
			hoyAparte[i] = len(consAct)
			consAct = append(consAct, outbound.ConsultaActividades{ZonaID: claves[i].zona, Desde: inicioHoy, Hasta: ahora})
		}
	}
	out := make(map[claveSemana]*semanaDeZona, len(claves))
	if len(claves) == 0 {
		return out, nil
	}
	// Las tres lecturas van a la vez, cada una en su conexión (E-INF-014,
	// TestMedirLoteParalelo con 55 usuarios / 44 zonas: en serie 3.1 s, en
	// paralelo 1.6 s). Si una falla, la consulta completa falla.
	var (
		universos [][]domain.CuentaUniverso
		acts      [][]domain.Actividad
		cobros    []domain.CobroSemana
	)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() error {
		var err error
		universos, err = s.universoLote(gctx, consUni)
		return err
	})
	g.Go(func() error {
		var err error
		acts, err = s.actividadesLote(gctx, ix, consAct)
		return err
	})
	g.Go(func() error {
		var err error
		cobros, err = s.cobrosLote(gctx, repres)
		return err
	})
	if err := g.Wait(); err != nil {
		return nil, err
	}
	for i, k := range claves {
		e := &semanaDeZona{sem: armarSemana(ventanas[i], universos[i], acts[i]), cobro: domain.CalcularCobro(cobros[i])}
		e.hoy = e.sem.actividades
		if j, ok := hoyAparte[i]; ok {
			e.hoy = acts[j]
		}
		out[k] = e
	}
	return out, nil
}

// vencidaFueraDelLote (D19, E-INF-020): en v2.2 la semana vencida no entra a
// ninguna lectura del lote. Se decide por usuario: otro de la misma zona e
// inicio que no esté vencido sigue en el lote (Review Focus 1).
func vencidaFueraDelLote(u domain.UsuarioCobranza, ahora time.Time, activo bool) bool {
	return activo && u.SemanaVencidaEn(ahora)
}

func (s *Service) filaTablero(
	semanas map[claveSemana]*semanaDeZona, c contexto, periodo Periodo, p domain.ParametrosJornada, ct Contrato,
) FilaTablero {
	u := c.usuario
	if ok, motivo := u.ConfiguracionEn(c.ahora); !ok {
		return filaVacia(u, motivo)
	}
	fila := filaVacia(u, "")
	fila.Configurado = true
	if vencidaFueraDelLote(u, c.ahora, ct == Contrato22) {
		fila.SemanaVencida = true
		return fila
	}

	hoy := domain.DiaDe(c.ahora, s.loc)
	e := semanas[claveSemanaDe(u)]
	sem := e.sem
	fila.Cobro = e.cobro
	s.llenarCobertura(&fila, sem, c.ahora)

	propiasHoy := registradasPor(e.hoy, u)
	jHoy := domain.CalcularJornada(propiasHoy, p, hoy, s.loc, c.ahora)
	fila.EstadoAhora, fila.EstadoDesde = domain.CalcularEstadoAhora(jHoy, p, c.ahora)

	if periodo == PeriodoHoy {
		fila.Lineas = []domain.LineaDelDia{jHoy.Linea}
		acumularResumen(&fila, jHoy.Resumen)
		fila.Pausas = jHoy.Resumen.Pausas
		llenarPeriodo(&fila, jHoy.Actividades)
		fila.UltimoMovimiento = ultimoDe(ct, jHoy.Actividades)
		if fila.UltimoMovimiento == nil && ct == Contrato22 {
			// Sin nada hoy: la semana ya leída puede traer la última (D19).
			delaSemana := registradasPor(sem.actividades, u)
			domain.OrdenarActividades(delaSemana)
			fila.UltimoMovimiento = ultimoDe(ct, delaSemana)
		}
		return fila
	}
	// D26-1: en Hoy no se usa la semana propia, así que sólo se filtra aquí.
	propiasSemana := registradasPor(sem.actividades, u)
	dias := 0
	for d := domain.DiaDe(sem.ventana.Inicio(), s.loc); !d.Despues(hoy); d = d.Siguiente() {
		dias++
		j := domain.CalcularJornada(propiasSemana, p, d, s.loc, c.ahora)
		fila.Lineas = append(fila.Lineas, j.Linea)
		acumularResumen(&fila, j.Resumen)
		fila.Pausas.N += j.Resumen.Pausas.N
		fila.Pausas.Minutos += j.Resumen.Pausas.Minutos
		fila.Pausas.EnCurso = fila.Pausas.EnCurso || j.Resumen.Pausas.EnCurso
	}
	domain.OrdenarActividades(propiasSemana)
	llenarPeriodo(&fila, propiasSemana)
	fila.UltimoMovimiento = ultimoDe(ct, propiasSemana)
	if ct == Contrato22 {
		fila.PromedioDiario = promedioDe(fila, dias)
	}
	return fila
}

// llenarCobertura cuenta la semana por segmento (v2.1) y por columna (v2.2,
// D18, E-INF-018) a la vez; la serialización decide cuál sale.
func (s *Service) llenarCobertura(fila *FilaTablero, sem semana, ahora time.Time) {
	hoy := domain.DiaDe(ahora, s.loc)
	fila.VentasUniverso = len(sem.universo)
	fila.CoberturaTotal = len(sem.universo)
	for _, r := range sem.derivacion.PorVenta {
		if r.ConAlgo {
			fila.CoberturaConAlgo++
		} else {
			fila.PorSegmento.SinNada++
			fila.PorColumna.SinNada++
		}
		switch domain.ColumnaDe(r, hoy) {
		case domain.ColumnaPorVisitar:
			fila.PorColumna.PorVisitar++
		case domain.ColumnaNoPaga:
			fila.PorColumna.NoPaga++
		case domain.ColumnaPagados:
			fila.PorColumna.Pagados++
		}
		seg, ok := domain.SegmentoDe(r, hoy)
		if !ok {
			continue
		}
		switch seg {
		case domain.SegmentoSinVisitar:
			fila.PorSegmento.SinVisitar++
		case domain.SegmentoVolver:
			fila.PorSegmento.Volver++
		case domain.SegmentoDespues:
			fila.PorSegmento.Despues++
		case domain.SegmentoPagados:
			fila.PorSegmento.Pagados++
		}
	}
}

func acumularResumen(fila *FilaTablero, r domain.ResumenJornada) {
	fila.MinutosActivos += r.MinutosActivos
	fila.Pagos.N += r.Pagos.N
	fila.Pagos.Importe = fila.Pagos.Importe.Add(r.Pagos.Importe)
	fila.Condonaciones.N += r.Condonaciones.N
	fila.Condonaciones.Importe = fila.Condonaciones.Importe.Add(r.Condonaciones.Importe)
	fila.NoAplicados.N += r.NoAplicados.N
	fila.NoAplicados.Importe = fila.NoAplicados.Importe.Add(r.NoAplicados.Importe)
	fila.Visitas += r.Visitas
}

// llenarPeriodo llena primera/última actividad, `ultima` y pagos por forma sobre las
// actividades propias del periodo (ya ordenadas).
func llenarPeriodo(fila *FilaTablero, acts []domain.Actividad) {
	if len(acts) == 0 {
		return
	}
	primera, ultima := acts[0], acts[len(acts)-1]
	fila.PrimeraActividad = &primera.Hora
	fila.UltimaActividadHora = &ultima.Hora
	fila.Ultima = &UltimaActividad{ID: ultima.ID, Tipo: ultima.Tipo, Hora: ultima.Hora, ClienteNombre: ultima.ClienteNombre}
	for _, a := range acts {
		if !a.CuentaComoDinero() {
			continue
		}
		var dst *domain.ConteoImporte
		switch a.Pago.FormaCobroID {
		case domain.FormaCobroEfectivo:
			dst = &fila.PagosPorForma.Efectivo
		case domain.FormaCobroTransferencia:
			dst = &fila.PagosPorForma.Transferencia
		case domain.FormaCobroCheque:
			dst = &fila.PagosPorForma.Cheque
		default:
			// Inalcanzable hoy: CuentaComoDinero ya exige 157/158/52569. Un pago
			// aplicado con forma "otra" queda fuera del dinero y de no_aplicados
			// (ver resumir en domain/jornada.go y la medición C0, consulta M3).
			continue
		}
		dst.N++
		dst.Importe = dst.Importe.Add(a.Importe())
	}
}
