//nolint:misspell // vocabulario en español por convención del proyecto.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/semanas/domain"
	"github.com/abdimuy/msp-api/internal/semanas/ports/outbound"
)

// PoliticaRetroactiva decide qué hace el vigilante con un valor ANTERIOR al
// inicio de la semana vigente (una escritura tardía de un teléfono viejo sin
// red, 4.48; o una edición a mano que retrocede la fecha, 4.24b).
//
// PUNTO ABIERTO (pendiente del dueño): el diseño se contradice. 4.24b dice que
// un valor dentro del rango corregible de V se incorpora como "corregida";
// 4.48 dice que una escritura tardía que queda "antes de V" se rechaza como
// externa. Esta es la ÚNICA perilla: cambiar PoliticaRetroactivaPorDefecto
// (o pasar ConfigVigilante.Politica) basta; el dominio ya soporta las dos.
type PoliticaRetroactiva int

const (
	// IncorporarComoCorregida es 4.24b literal: el valor se incorpora como
	// "corregida" (si no cruza la semana anterior; si la cruza, 4.24c rechaza).
	IncorporarComoCorregida PoliticaRetroactiva = iota
	// RechazarAnteriorAVigente es la lectura estricta de 4.48: el valor se
	// registra como "externa_rechazada" (ESPEJO_DERIVA=1) y la oficina decide.
	RechazarAnteriorAVigente
)

// PoliticaRetroactivaPorDefecto es la política vigente hasta que el dueño decida.
const PoliticaRetroactivaPorDefecto = IncorporarComoCorregida

// Valores por defecto del vigilante.
const (
	// IntervaloBarridoPorDefecto es la cadencia del barrido completo (§8 fase 1).
	IntervaloBarridoPorDefecto = 15 * time.Minute
	backoffInicialPorDefecto   = time.Second
	backoffMaxPorDefecto       = time.Minute
	// diasBloqueoPorDefecto es DIAS_BLOQUEO de la regla del teléfono (§3.1).
	diasBloqueoPorDefecto = 3
)

// ConfigVigilante ajusta al vigilante. Los ceros usan los valores por defecto.
type ConfigVigilante struct {
	// Intervalo del barrido completo. Default 15 minutos.
	Intervalo time.Duration
	// Politica ante valores anteriores a la vigente. Default PoliticaRetroactivaPorDefecto.
	Politica PoliticaRetroactiva
	// BackoffInicial y BackoffMax acotan la espera entre reintentos del oyente.
	BackoffInicial, BackoffMax time.Duration
	// DiasBloqueo es DIAS_BLOQUEO para marcar fuera_de_politica. Default 3.
	DiasBloqueo int
	// Zona es la zona de negocio para contar días. Default UTC.
	Zona *time.Location
	// Despues es el temporizador inyectable (pruebas). Default time.After.
	Despues func(d time.Duration) <-chan time.Time
}

func (c *ConfigVigilante) aplicarDefaults() {
	if c.Intervalo <= 0 {
		c.Intervalo = IntervaloBarridoPorDefecto
	}
	if c.BackoffInicial <= 0 {
		c.BackoffInicial = backoffInicialPorDefecto
	}
	if c.BackoffMax < c.BackoffInicial {
		c.BackoffMax = max(backoffMaxPorDefecto, c.BackoffInicial)
	}
	if c.DiasBloqueo <= 0 {
		c.DiasBloqueo = diasBloqueoPorDefecto
	}
	if c.Zona == nil {
		c.Zona = time.UTC
	}
	if c.Despues == nil {
		c.Despues = time.After
	}
}

// Metricas son los contadores del vigilante (monotónicos desde el arranque).
type Metricas struct {
	Barridos, BarridosFallidos  int64
	OyenteCaidas, OyenteCambios int64
	Incorporados, Rechazados    int64
	SinCambio, Duplicados       int64
	SinFecha, Errores, Panicos  int64
	PosiblePerdida              int64
}

type fuente int

var (
	errPanicOyente  = errors.New("panic en el oyente")
	errPanicUsuario = errors.New("panic al procesar un usuario")
)

const (
	fuenteOyenteInicial fuente = iota // primera entrega del oyente: foto completa
	fuenteOyenteVivo
	fuenteBarrido
)

type conocido struct {
	valor    time.Time
	ilegible bool
	// escrito es el update_time del documento cuando se procesó.
	escrito time.Time
}

// Vigilante observa `users` de Firestore y copia al historial cada cambio de
// FECHA_CARGA_INICIAL. Es permanente (P9 = C) y SOLO OBSERVA: nunca revierte,
// nunca restaura y nunca escribe en Firestore (el puerto no lo permite).
// Tampoco bloquea a la app vieja.
type Vigilante struct {
	usuarios outbound.UsuariosFirestore
	repo     outbound.CalendarioRepo
	clock    outbound.Clock
	log      *slog.Logger
	cfg      ConfigVigilante

	mu              sync.Mutex // serializa procesar(): oyente y barrido comparten ID de evento, no carreras
	ultimo          map[string]conocido
	oyenteDesde     time.Time // inicio del flujo actual; cero si está caído
	barridoAnterior time.Time // inicio del barrido previo; cero si aún no hubo

	met struct {
		barridos, barridosFallidos, oyenteCaidas, oyenteCambios atomic.Int64
		incorporados, rechazados, sinCambio, duplicados         atomic.Int64
		sinFecha, errores, panicos, posiblePerdida              atomic.Int64
	}

	runMu   sync.Mutex
	running bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// NewVigilante valida el proyecto de Firestore (guardia de producción) y arma
// el vigilante. Se niega con ErrProyectoProduccionVedado si es producción.
func NewVigilante(
	proyecto string, usuarios outbound.UsuariosFirestore, repo outbound.CalendarioRepo,
	clock outbound.Clock, log *slog.Logger, cfg ConfigVigilante, opciones ...outbound.OpcionProyecto,
) (*Vigilante, error) {
	if err := outbound.ValidarProyectoFirestore(proyecto, opciones...); err != nil {
		return nil, err
	}
	if log == nil {
		log = slog.Default()
	}
	if outbound.EsProduccion(proyecto) {
		log.Warn("semanas: modo producción habilitado explícitamente", "proyecto", proyecto)
	}
	cfg.aplicarDefaults()
	return &Vigilante{
		usuarios: usuarios, repo: repo, clock: clock, log: log, cfg: cfg,
		ultimo: map[string]conocido{},
	}, nil
}

// Metricas devuelve una copia de los contadores.
func (v *Vigilante) Metricas() Metricas {
	return Metricas{
		Barridos: v.met.barridos.Load(), BarridosFallidos: v.met.barridosFallidos.Load(),
		OyenteCaidas: v.met.oyenteCaidas.Load(), OyenteCambios: v.met.oyenteCambios.Load(),
		Incorporados: v.met.incorporados.Load(), Rechazados: v.met.rechazados.Load(),
		SinCambio: v.met.sinCambio.Load(), Duplicados: v.met.duplicados.Load(),
		SinFecha: v.met.sinFecha.Load(), Errores: v.met.errores.Load(),
		Panicos: v.met.panicos.Load(), PosiblePerdida: v.met.posiblePerdida.Load(),
	}
}

// Start lanza el oyente y el barrido. Idempotente. Satisface lifecycle.Hooks.
func (v *Vigilante) Start(ctx context.Context) error {
	v.runMu.Lock()
	defer v.runMu.Unlock()
	if v.running {
		return nil
	}
	// El contexto del arranque (fx) muere cuando Start vuelve: el vigilante
	// vive de su propio contexto y se detiene con Stop.
	runCtx, cancel := context.WithCancel(context.WithoutCancel(ctx)) //nolint:gosec // cancel se guarda en v.cancel y Stop lo llama
	v.cancel, v.running = cancel, true
	v.wg.Add(2)
	go func() { defer v.wg.Done(); v.cicloOyente(runCtx) }()
	go func() { defer v.wg.Done(); v.cicloBarrido(runCtx) }()
	v.log.InfoContext(ctx, "semanas.vigilante: arrancó en modo observador",
		"intervalo_barrido", v.cfg.Intervalo.String())
	return nil
}

// Stop cancela los ciclos y espera a que terminen (o a que venza ctx).
func (v *Vigilante) Stop(ctx context.Context) error {
	v.runMu.Lock()
	if !v.running {
		v.runMu.Unlock()
		return nil
	}
	v.cancel()
	v.running = false
	v.runMu.Unlock()
	hecho := make(chan struct{})
	go func() { v.wg.Wait(); close(hecho) }()
	select {
	case <-hecho:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("semanas.vigilante: no terminó a tiempo: %w", ctx.Err())
	}
}

// cicloOyente mantiene viva la escucha en vivo; si se cae, espera con backoff
// exponencial y vuelve a abrirla. Nunca termina por un error ni por un panic.
func (v *Vigilante) cicloOyente(ctx context.Context) {
	espera := v.cfg.BackoffInicial
	for ctx.Err() == nil {
		inicio := v.clock.Now()
		err := v.escucharUnaVez(ctx)
		if ctx.Err() != nil {
			return
		}
		v.mu.Lock()
		v.oyenteDesde = time.Time{}
		v.mu.Unlock()
		v.met.oyenteCaidas.Add(1)
		v.log.WarnContext(ctx, "semanas.vigilante: el oyente en vivo se cayó; el barrido cubre mientras tanto",
			"error", err, "reintento_en", espera.String())
		// Un flujo que vivió más que el backoff máximo estaba sano: empezar de cero.
		if v.clock.Now().Sub(inicio) > v.cfg.BackoffMax {
			espera = v.cfg.BackoffInicial
		}
		select {
		case <-ctx.Done():
			return
		case <-v.cfg.Despues(espera):
		}
		espera = min(espera*2, v.cfg.BackoffMax)
	}
}

func (v *Vigilante) escucharUnaVez(ctx context.Context) (err error) { //nolint:nonamedreturns // recover debe poder fijar el error
	defer func() {
		if r := recover(); r != nil {
			v.met.panicos.Add(1)
			err = fmt.Errorf("%w: %v", errPanicOyente, r)
		}
	}()
	vivo := false
	return v.usuarios.Escuchar(ctx, func(c outbound.CambioUsuario) {
		if !vivo { // el flujo ya entrega: desde aquí cubre los cambios
			vivo = true
			v.mu.Lock()
			v.oyenteDesde = v.clock.Now()
			v.mu.Unlock()
		}
		v.met.oyenteCambios.Add(1)
		f := fuenteOyenteVivo
		if c.Inicial {
			f = fuenteOyenteInicial
		}
		v.alCambiar(ctx, c, f)
	})
}

// alCambiar procesa un cambio del oyente.
func (v *Vigilante) alCambiar(ctx context.Context, c outbound.CambioUsuario, f fuente) {
	if c.Eliminado {
		v.log.InfoContext(ctx, "semanas.vigilante: usuario eliminado en Firestore; el calendario se conserva",
			"uid", c.Usuario.UID)
		return
	}
	v.procesarSeguro(ctx, c.Usuario, f)
}

func (v *Vigilante) cicloBarrido(ctx context.Context) {
	for ctx.Err() == nil {
		if _, err := v.Barrer(ctx); err != nil && ctx.Err() == nil {
			v.log.ErrorContext(ctx, "semanas.vigilante: el barrido falló", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-v.cfg.Despues(v.cfg.Intervalo):
		}
	}
}

// ResultadoBarrido resume un barrido.
type ResultadoBarrido struct {
	Vistos, Incorporados, Rechazados, SinCambio, Duplicados, SinFecha, Errores int
}

// Barrer lee todos los usuarios y procesa cada uno. Nunca entra en pánico: un
// pánico se cuenta como error del usuario y el barrido sigue.
func (v *Vigilante) Barrer(ctx context.Context) (ResultadoBarrido, error) {
	var res ResultadoBarrido
	inicio := v.clock.Now()
	lista, err := v.usuarios.Listar(ctx)
	if err != nil {
		v.met.barridosFallidos.Add(1)
		return res, fmt.Errorf("semanas.vigilante: no se pudo leer users: %w", err)
	}
	for _, u := range lista {
		if ctx.Err() != nil {
			return res, ctx.Err()
		}
		res.Vistos++
		switch v.procesarSeguro(ctx, u, fuenteBarrido) {
		case resIncorporado:
			res.Incorporados++
		case resRechazado:
			res.Rechazados++
		case resSinCambio:
			res.SinCambio++
		case resDuplicado:
			res.Duplicados++
		case resSinFecha:
			res.SinFecha++
		case resError:
			res.Errores++
		}
	}
	v.met.barridos.Add(1)
	v.mu.Lock()
	v.barridoAnterior = inicio
	v.mu.Unlock()
	v.log.InfoContext(ctx, "semanas.vigilante: barrido completo",
		"vistos", res.Vistos, "incorporados", res.Incorporados, "rechazados", res.Rechazados,
		"sin_cambio", res.SinCambio, "duplicados", res.Duplicados, "sin_fecha", res.SinFecha, "errores", res.Errores)
	return res, nil
}

type resProceso int

const (
	resSinCambio resProceso = iota
	resIncorporado
	resRechazado
	resDuplicado
	resSinFecha
	resError
)

func (v *Vigilante) procesarSeguro(ctx context.Context, u outbound.UsuarioFirestore, f fuente) resProceso {
	resultado, err := v.procesarSinPanico(ctx, u, f)
	if err != nil {
		v.met.errores.Add(1)
		v.log.ErrorContext(ctx, "semanas.vigilante: no se pudo incorporar el cambio; se reintenta en el próximo barrido",
			"uid", u.UID, "error", err)
		return resError
	}
	return resultado
}

// procesarSinPanico convierte un pánico al procesar un usuario en un error de
// ese usuario: el barrido y el oyente siguen con los demás.
func (v *Vigilante) procesarSinPanico(ctx context.Context, u outbound.UsuarioFirestore, f fuente) (r resProceso, err error) { //nolint:nonamedreturns // recover debe poder fijar el resultado
	defer func() {
		if p := recover(); p != nil {
			v.met.panicos.Add(1)
			r, err = resError, fmt.Errorf("%w: %v", errPanicUsuario, p)
		}
	}()
	return v.procesar(ctx, u, f)
}

func (v *Vigilante) procesar(ctx context.Context, u outbound.UsuarioFirestore, f fuente) (resProceso, error) {
	if u.Fecha == nil && !u.Ilegible {
		v.met.sinFecha.Add(1)
		return resSinFecha, nil
	}
	var valor time.Time // basura: instante cero, el dominio lo rechaza (I19)
	if u.Fecha != nil {
		valor = normalizar(*u.Fecha)
	}
	escrito := normalizar(u.ActualizadoEn)

	v.mu.Lock()
	defer v.mu.Unlock()
	k, conocidoAntes := v.ultimo[u.UID]
	if conocidoAntes && escrito.Before(k.escrito) {
		// Una foto vieja (un barrido que leyó antes de un cambio que el oyente
		// ya procesó). Aplicarla retrocedería el calendario a un valor superado.
		v.met.duplicados.Add(1)
		return resDuplicado, nil
	}
	if conocidoAntes && k.ilegible == u.Ilegible && k.valor.Equal(valor) {
		v.ultimo[u.UID] = conocido{valor: valor, ilegible: u.Ilegible, escrito: escrito}
		v.met.sinCambio.Add(1)
		return resSinCambio, nil
	}
	id := domain.EventoIDExterno(u.UID, valor, escrito)
	if _, err := v.repo.BuscarEvento(ctx, id); err == nil {
		// Ya incorporado, por el otro canal o antes de un reinicio.
		v.ultimo[u.UID] = conocido{valor: valor, ilegible: u.Ilegible, escrito: escrito}
		v.met.duplicados.Add(1)
		return resDuplicado, nil
	} else if !errors.Is(err, domain.ErrEventNotFound) {
		return resError, fmt.Errorf("buscar evento %s: %w", id, err)
	}

	ahora := v.clock.Now()
	posible := v.puedeHaberPerdidoEscrituras(f)
	r, err := aplicar(ctx, v.repo, ahora, u.UID, false, false, func(c *domain.CalendarioDeSemanas) (*domain.EventoDeSemana, error) {
		return v.incorporar(c, id, valor, escrito, ahora, posible)
	})
	if err != nil {
		return resError, err
	}
	v.ultimo[u.UID] = conocido{valor: valor, ilegible: u.Ilegible, escrito: escrito}
	return v.contabilizar(ctx, u.UID, valor, r.Evento, posible), nil
}

// puedeHaberPerdidoEscrituras es la regla de 4.25: sólo el oyente en vivo y
// sano garantiza haber visto cada escritura. La foto inicial del oyente, y un
// barrido durante el cual el oyente estuvo caído, pudieron saltarse escrituras
// intermedias. Llamar con v.mu tomado.
func (v *Vigilante) puedeHaberPerdidoEscrituras(f fuente) bool {
	return f == fuenteOyenteInicial ||
		(f == fuenteBarrido && (v.oyenteDesde.IsZero() || v.oyenteDesde.After(v.barridoAnterior)))
}

// contabilizar cuenta y registra en el log el resultado de una incorporación.
func (v *Vigilante) contabilizar(
	ctx context.Context, uid string, valor time.Time, ev *domain.EventoDeSemana, posible bool,
) resProceso {
	switch {
	case ev == nil:
		v.met.sinCambio.Add(1)
		return resSinCambio
	case ev.Tipo() == domain.TipoExternaRechazada:
		v.met.rechazados.Add(1)
		v.log.WarnContext(ctx, "semanas.vigilante: escritura externa rechazada; el espejo deriva y la oficina debe revisarla (no se toca Firestore)",
			"uid", uid, "valor", valor, "codigo", ev.CodigoRechazo(), "evento", ev.ID())
		return resRechazado
	default:
		v.met.incorporados.Add(1)
		if posible {
			v.met.posiblePerdida.Add(1)
		}
		v.log.InfoContext(ctx, "semanas.vigilante: cambio externo incorporado",
			"uid", uid, "valor", valor, "tipo", string(ev.Tipo()), "evento", ev.ID())
		return resIncorporado
	}
}

// incorporar aplica la regla 4.24 sobre el calendario cargado.
func (v *Vigilante) incorporar(
	c *domain.CalendarioDeSemanas, id uuid.UUID, valor, escrito, ahora time.Time, posible bool,
) (*domain.EventoDeSemana, error) {
	huella := domain.HuellaDe("externo", c.UID(), valor.Format(time.RFC3339Nano), escrito.Format(time.RFC3339Nano))
	// Usuario sin calendario al que llega un valor: nace con migración.
	if c.EsNuevo() {
		ev, err := c.IncorporarMigracion(domain.MigracionParams{EventoID: id, Valor: valor, EscritoEn: escrito, Ahora: ahora})
		if err == nil || (!errors.Is(err, domain.ErrExternalValueInvalid) && !errors.Is(err, domain.ErrStartInFuture)) {
			return ev, err
		}
		// Valor imposible: el calendario se crea vacío y el rechazo queda en la bitácora.
	}
	return c.IncorporarInicioExterno(domain.ExternoParams{
		EventoID: id, Valor: valor, EscritoEn: escrito, Ahora: ahora,
		FueraDePolitica:          v.fueraDePolitica(c, valor, escrito),
		PosiblePerdida:           posible,
		RechazarAnteriorAVigente: v.cfg.Politica == RechazarAnteriorAVigente,
		Huella:                   huella,
	})
}

// fueraDePolitica marca un inicio que el teléfono habría bloqueado: menos de
// DiasBloqueo días de negocio desde el inicio de la vigente (§3.1). Sólo marca;
// nunca rechaza (3.7).
func (v *Vigilante) fueraDePolitica(c *domain.CalendarioDeSemanas, valor, escrito time.Time) bool {
	vig := c.SemanaVigente()
	if vig == nil || !valor.After(vig.Inicio()) {
		return false
	}
	d := valor.Sub(escrito)
	if d < 0 {
		d = -d
	}
	if d > domain.VentanaInicioExterno { // no es un "inicio", es una corrección
		return false
	}
	return diasDeNegocio(vig.Inicio(), valor, v.cfg.Zona) < v.cfg.DiasBloqueo
}

func diasDeNegocio(desde, hasta time.Time, zona *time.Location) int {
	d, h := desde.In(zona), hasta.In(zona)
	a := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC)
	b := time.Date(h.Year(), h.Month(), h.Day(), 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a) / (24 * time.Hour))
}
