package sim

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"sort"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/infra/visitasfb"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── El mundo de la bajada (P2 Tarea 12, E-VIS-070) ────────────────────────
//
// La simulación de P1 (sim_test.go) modela el ENVÍO con fotos. Este mundo
// modela lo que P2 agrega encima, con tiempo virtual:
//
//   - la escritura con compromiso por el app.Service REAL (tabla 5.2.3 de
//     reenvío: rellena, igual, ausente, distinto; spec §5.2.3) sobre un
//     repositorio falso que sigue las reglas de escritura de E-VIS-056: la
//     estampa se lee dentro del intento; si al final del intento ya pasó N/2
//     (reloj de pared) se revierte y reintenta; tope de 3 intentos y luego
//     domain.ErrVisitaEscrituraReintentosAgotados (el 503 capturado de T9); un
//     bloqueo se corta a N/4; tras un COMMIT que regresa con la estampa ya
//     vieja se reestampa;
//   - la bajada por zona por el app.Service REAL (SyncVisitasZona, digest,
//     ids, by-ids; T10) sobre un repositorio falso cuya marca y cuyo cursor
//     son las funciones de producción visitasfb.MarcaSeguraEn y
//     visitasfb.CursorTrasPagina;
//   - un teléfono con `visita_zona`, cursor par (UPDATED_AT, AFTER_ID), epoch y
//     su tabla de salida `Visit`, que no debe tocar nada de la bajada (I8);
//   - la agenda del servidor y la conciliación por el app.Service REAL (T11).
//
// Lo que NO es código de producción, dicho en voz alta: las reglas de
// escritura están MODELADAS aquí (el bucle real es visitasfb.Repo.RunInTx, que
// solo se puede manejar desde su propio paquete; lo prueban
// escritura_segura_test.go y la integración de E-VIS-056). El umbral N/2 y el
// tope salen de las constantes de producción (RetrasoBajadaPorOmision,
// IntentosEscrituraMax).
//
// Tiempo: m.ahora es el tiempo verdadero; el reloj del API es m.ahora +
// m.desfase (un solo proceso: la estampa y la marca leen el mismo reloj,
// E-VIS-062). Una escritura calcula al empezar cuándo aterriza y cuándo
// regresa su COMMIT; las lecturas ven solo lo que ya aterrizó. Un salto de
// reloj espera a que no haya escrituras en vuelo (limitación del modelo: el
// salto DURANTE una transacción lo cubre TestEVIS056_UmbralUsaRelojDePared…).

const (
	nBajada = visitasfb.RetrasoBajadaPorOmision
	zonaA   = 7
	zonaB   = 8
	// ventanaBajada es V (DA-3).
	ventanaBajada = 92
)

// Motivos por los que una versión queda DECLARADA fuera de la marca
// (E-VIS-056, "lo que NO cubre"): solo el inventario la encuentra.
const (
	cubiertaCommitAmbiguo = "commit_ambiguo"
	cubiertaSaltoReloj    = "salto_reloj"
	// cubiertaReestampaFallida: la autocomprobación pasó con la estampa
	// fresca, el COMMIT tardó en regresar y la reestampa falló (se registra
	// `visitas.escritura.reestampa_fallida` y no se reintenta; el comentario
	// de reestamparSiTardo en escritura_segura.go la deja al inventario).
	// No está en la lista de E-VIS-056 "lo que NO cubre": E-VIS-070 lo dice.
	cubiertaReestampaFallida = "reestampa_fallida"
)

// versionB es una versión confirmada (o por aterrizar) de una fila de
// MSP_VISITAS.
type versionB struct {
	visita   *domain.Visita
	estampa  *time.Time // nil = binario P1 (UPDATED_AT nulo, E-VIS-060)
	visible  time.Time  // cuándo aterriza el COMMIT
	cubierta string     // motivo declarado, o ""
	// regreso: cuándo el API recibió la respuesta de su COMMIT. Una fila está
	// asentada cuando todas sus versiones aterrizaron y regresaron: antes de
	// eso la reestampa puede estar en camino y el verificador no la juzga.
	regreso time.Time
	orden   int
}

type filaB struct {
	id        string
	versiones []versionB
}

// actual es la versión visible en r: la que aterrizó al último.
func (f *filaB) actual(r time.Time) (versionB, bool) {
	var (
		mejor versionB
		hay   bool
	)
	for _, v := range f.versiones {
		if v.visible.After(r) {
			continue
		}
		if !hay || v.visible.After(mejor.visible) || (v.visible.Equal(mejor.visible) && v.orden > mejor.orden) {
			mejor, hay = v, true
		}
	}
	return mejor, hay
}

// asentadaEn: ninguna versión de la fila está por aterrizar ni por regresar.
func (f *filaB) asentadaEn(r time.Time) bool {
	for _, v := range f.versiones {
		if v.visible.After(r) || v.regreso.After(r) {
			return false
		}
	}
	return true
}

// pendienteEn es la versión más vieja que todavía no aterriza en r: un
// candado sobre la PK para otra transacción.
func (f *filaB) pendienteEn(r time.Time) (time.Time, bool) {
	var (
		t   time.Time
		hay bool
	)
	for _, v := range f.versiones {
		if v.visible.After(r) && (!hay || v.visible.Before(t)) {
			t, hay = v.visible, true
		}
	}
	return t, hay
}

// planEscritura son los tiempos y fallas de la próxima petición de escritura.
type planEscritura struct {
	trabajo   []time.Duration // por intento: del inicio a la autocomprobación
	aterriza  time.Duration   // de la autocomprobación a que el COMMIT se ve
	regresa   time.Duration   // de que se ve a que el cliente recibe la respuesta
	ambiguo   bool            // el COMMIT aterriza y el cliente recibe error
	bloqueos  int             // intentos cortados por un candado ajeno (N/4 cada uno)
	reestampa time.Duration   // lo que tarda la transacción de la reestampa
	// reestampaFalla: la transacción de la reestampa falla (se registra y no
	// se reintenta).
	reestampaFalla bool
}

func (p planEscritura) trabajoDe(intento int) time.Duration {
	if intento < len(p.trabajo) {
		return p.trabajo[intento]
	}
	return 0
}

// telVisita es una fila de la tabla de salida `Visit` del teléfono.
type telVisita struct {
	id         string
	k          int
	promesa    bool
	cita       bool
	apkViejo   bool // la subió un APK sin contrato 3: sin bloques
	guardado   bool
	resguardo  bool
	compromiso string // huella de lo que el teléfono tiene; I8 la compara
}

// filaZona es una fila de `visita_zona`.
type filaZona struct {
	estampa time.Time
	visita  *domain.Visita
}

type telefonoB struct {
	zona     int
	cursor   *time.Time
	afterID  *string
	epoch    int
	zonaRows map[string]filaZona
	salida   map[string]*telVisita
	orden    []string
}

type opcionesBajada struct {
	sinAutocomprobacion  bool // regla 2 apagada
	sinReestampa         bool // regla 3 apagada
	sinMarca             bool // Upper = ahora (E-VIS-013)
	afterIDCero          bool // el teléfono no persiste AFTER_ID
	cursorSoloTiempo     bool // el servidor compara solo UPDATED_AT > cursor
	bajadaEscribeSalida  bool // la bajada hace INSERT REPLACE en Visit (I8)
	reenvioBorra         bool // el repositorio pisa la fila con el reenvío (I10)
	rellenoSinEpoch      bool // el relleno de T6 tras el paso 7 sin subir el epoch (E-VIS-060)
	inventarioSinRescate bool // el inventario compara pero no rescata
	cambioZonaConCursor  bool // cambiar de zona conserva el cursor
	epochIgnorado        bool // el teléfono no reinicia con otro epoch
	agendaOtraZona       bool // la agenda del servidor lee también la otra zona (I5)
}

type mundoB struct {
	srvSvc  *app.Service
	repo    *repoB
	tel     *telefonoB
	ahora   time.Time
	desfase time.Duration
	// relojMax es lo más adelante que llegó el reloj del API: un salto atrás
	// de N o más bajo esto es el hueco declarado.
	relojMax time.Time
	epoch    int
	ids      *rand.Rand
	h        []Evento
	paso     int
	op       opcionesBajada
	guion    GuionB
	k        int
	// enVuelo: hasta cuándo hay escrituras sin regresar (el salto de reloj
	// espera).
	enVuelo time.Time
	// errAccion: la primera violación que detectó una acción.
	errAccion error
	// cursorPrevio/afterPrevio: el último cursor par que vio el verificador
	// (I6: no retrocede salvo reinicio por epoch o zona).
	cursorPrevio *time.Time
	afterPrevio  *string
	// compromisosFinales: cuántos compromisos derivó I5 (cobertura).
	compromisosFinales int
}

// ─── El repositorio falso ──────────────────────────────────────────────────

type repoB struct {
	m     *mundoB
	filas map[string]*filaB
	plan  planEscritura
	// tReq es el instante verdadero de la petición en curso: cada paso del
	// repositorio lo mueve.
	tReq  time.Time
	orden int
}

func (r *repoB) reloj(t time.Time) time.Time { return t.Add(r.m.desfase) }

func (r *repoB) fila(id string) *filaB {
	f, ok := r.filas[id]
	if !ok {
		f = &filaB{id: id}
		r.filas[id] = f
	}
	return f
}

// escribir es el bucle de E-VIS-056 sobre una fila: aplicar arma la versión
// nueva a partir de la vigente (nil si no hay); devuelve false si el
// compare-and-set no afecta filas.
func (r *repoB) escribir(id string, aplicar func(vigente *domain.Visita) (*domain.Visita, bool, error)) (bool, error) {
	f := r.fila(id)
	p := r.plan
	t := r.tReq
	umbral := nBajada / 2
	for intento := range visitasfb.IntentosEscrituraMax {
		if intento < p.bloqueos {
			t = t.Add(nBajada / 4)
			r.m.evento(evBajadaEscritura, id, "intento="+strconv.Itoa(intento+1)+" motivo=bloqueo_tiempo_agotado")
			continue
		}
		if fin, hay := f.pendienteEn(t); hay {
			// Otra transacción tiene la PK sin confirmar: el statement timeout
			// de N/4 corta la espera (E-VIS-057).
			if fin.After(t.Add(nBajada / 4)) {
				t = t.Add(nBajada / 4)
				r.m.evento(evBajadaEscritura, id, "intento="+strconv.Itoa(intento+1)+" motivo=bloqueo_tiempo_agotado")
				continue
			}
			t = fin
		}
		t1 := r.reloj(t)
		vigente, hayVigente := f.actual(t)
		var base *domain.Visita
		if hayVigente {
			base = vigente.visita
		}
		nueva, afecta, err := aplicar(base)
		if err != nil {
			r.tReq = t
			return false, err
		}
		if !afecta {
			r.tReq = t
			return false, nil
		}
		fin := t.Add(p.trabajoDe(intento))
		if !r.m.op.sinAutocomprobacion && r.reloj(fin).Sub(t1) >= umbral {
			r.m.evento(evBajadaEscritura, id, "intento="+strconv.Itoa(intento+1)+" motivo=estampa_vieja")
			t = fin
			continue
		}
		aterriza := fin.Add(p.aterriza)
		v := versionB{visita: conEstampa(nueva, t1), estampa: &t1, visible: aterriza}
		if r.m.relojMax.Sub(t1) >= nBajada {
			v.cubierta = cubiertaSaltoReloj
		}
		if p.ambiguo {
			v.cubierta = cubiertaCommitAmbiguo
		}
		regreso := aterriza.Add(p.regresa)
		v.regreso = regreso
		r.agregar(f, v)
		r.m.extenderVuelo(regreso)
		r.tReq = regreso
		detalle := "estampa=" + fmtT(t1) + " aterriza=" + fmtT(aterriza) + " intentos=" + strconv.Itoa(intento+1)
		if p.ambiguo {
			r.m.evento(evBajadaEscritura, id, detalle+" commit=ambiguo")
			return false, errCommitAmbiguoB
		}
		r.m.evento(evBajadaEscritura, id, detalle+" commit=ok")
		if !r.m.op.sinReestampa && r.reloj(regreso).Sub(t1) >= umbral {
			r.reestampar(f, nueva, t1, fin, regreso)
		}
		return true, nil
	}
	r.tReq = t
	r.m.evento(evBajadaEscritura, id, "reintentos_agotados")
	return false, domain.ErrVisitaEscrituraReintentosAgotados
}

// reestampar es la regla 3: tras un COMMIT que regresó con la estampa t1 ya
// vieja, UPDATED_AT se mueve a "ahora" en una transacción nueva.
func (r *repoB) reestampar(f *filaB, nueva *domain.Visita, t1, fin, regreso time.Time) {
	p := r.plan
	if p.reestampaFalla {
		if r.reloj(fin).Sub(t1) < nBajada/2 {
			f.versiones[len(f.versiones)-1].cubierta = cubiertaReestampaFallida
		}
		r.m.evento(evBajadaEscritura, f.id, "reestampa_fallida")
		return
	}
	t2 := r.reloj(regreso)
	fin2 := regreso.Add(p.reestampa)
	rv := versionB{visita: conEstampa(nueva, t2), estampa: &t2, visible: fin2, regreso: fin2}
	if r.m.relojMax.Sub(t2) >= nBajada {
		rv.cubierta = cubiertaSaltoReloj
	}
	r.agregar(f, rv)
	r.m.extenderVuelo(fin2)
	r.m.evento(evBajadaEscritura, f.id, "reestampa="+fmtT(t2))
}

var errCommitAmbiguoB = errors.New("sim: error de COMMIT con el COMMIT aterrizado")

func (r *repoB) agregar(f *filaB, v versionB) {
	r.orden++
	v.orden = r.orden
	f.versiones = append(f.versiones, v)
}

// paramsCompletos es paramsDe con los bloques, la estampa y el autor.
func paramsCompletos(v *domain.Visita) domain.RehydrateVisitaParams {
	p := paramsDe(v)
	p.Promesa, p.Cita, p.UpdatedAt, p.CreatedBy = v.Promesa(), v.Cita(), v.UpdatedAt(), v.CreatedBy()
	return p
}

func conEstampa(v *domain.Visita, t time.Time) *domain.Visita {
	p := paramsCompletos(v)
	p.UpdatedAt = &t
	return domain.RehydrateVisita(p)
}

func (r *repoB) Insert(_ context.Context, v *domain.Visita) error {
	id := v.ID().String()
	_, err := r.escribir(id, func(vigente *domain.Visita) (*domain.Visita, bool, error) {
		if vigente != nil {
			if r.m.op.reenvioBorra {
				return v, true, nil // control: pisa la fila con lo que llegó
			}
			return nil, false, domain.ErrVisitaYaExiste
		}
		return v, true, nil
	})
	return err
}

func (r *repoB) FindByID(_ context.Context, id uuid.UUID) (*domain.Visita, error) {
	f, ok := r.filas[id.String()]
	if !ok {
		return nil, domain.ErrVisitaNoEncontrada
	}
	v, hay := f.actual(r.tReq)
	if !hay {
		return nil, domain.ErrVisitaNoEncontrada
	}
	return v.visita, nil
}

// RellenarCompromiso es el compare-and-set por bloque (`WHERE <bloque> IS
// NULL`), bajo las mismas reglas de escritura.
func (r *repoB) RellenarCompromiso(_ context.Context, id uuid.UUID, p *domain.Promesa, c *domain.Cita) (int64, error) {
	var n int64
	_, err := r.escribir(id.String(), func(vigente *domain.Visita) (*domain.Visita, bool, error) {
		n = 0
		if vigente == nil {
			return nil, false, nil
		}
		pp := paramsCompletos(vigente)
		if p != nil && pp.Promesa == nil {
			pp.Promesa = p
			n++
		}
		if c != nil && pp.Cita == nil {
			pp.Cita = c
			n++
		}
		return domain.RehydrateVisita(pp), n > 0, nil
	})
	if err != nil {
		return 0, err
	}
	if n > 0 {
		r.m.evento(evBajadaRelleno, id.String(), "bloques="+strconv.FormatInt(n, 10))
	}
	return n, nil
}

func (r *repoB) FindExistingIDs(_ context.Context, ids []uuid.UUID) ([]uuid.UUID, error) {
	var out []uuid.UUID
	for _, id := range ids {
		if f, ok := r.filas[id.String()]; ok {
			if _, hay := f.actual(r.m.ahora); hay {
				out = append(out, id)
			}
		}
	}
	return out, nil
}

func (r *repoB) FindByIDs(_ context.Context, ids []uuid.UUID) ([]*domain.Visita, error) {
	var out []*domain.Visita
	for _, id := range ids {
		if f, ok := r.filas[id.String()]; ok {
			if v, hay := f.actual(r.m.ahora); hay {
				out = append(out, v.visita)
			}
		}
	}
	return out, nil
}

// ── lado de lectura: el mismo WHERE para los cuatro canales y la agenda ──

// filasBajada son las filas de la zona que cumplen el predicado y la marca en
// el instante verdadero m.ahora, en el orden de la consulta.
func (r *repoB) filasBajada(zona int, desde time.Time, marca visitasfb.MarcaSegura) []outbound.VisitaBajada {
	var out []outbound.VisitaBajada
	for id, f := range r.filas {
		v, hay := f.actual(r.m.ahora)
		if !hay || v.estampa == nil || v.visita.ZonaClienteID() != zona || v.visita.Fecha().Before(desde) {
			continue
		}
		if !r.m.op.sinMarca && v.estampa.After(marca.Upper) {
			continue
		}
		out = append(out, outbound.VisitaBajada{Visita: v.visita, IDCrudo: id, UpdatedAt: *v.estampa})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].UpdatedAt.Equal(out[j].UpdatedAt) {
			return out[i].UpdatedAt.Before(out[j].UpdatedAt)
		}
		return out[i].IDCrudo < out[j].IDCrudo
	})
	return out
}

func (r *repoB) marca() visitasfb.MarcaSegura {
	m := visitasfb.MarcaSeguraEn(r.reloj(r.m.ahora), nBajada)
	if r.m.op.sinMarca {
		m.Upper = m.Ahora
	}
	r.m.notarReloj(m.Ahora)
	return m
}

func (r *repoB) SyncPorZona(_ context.Context, zona int, desde time.Time, cur outbound.CursorBajada, limit int) (outbound.PaginaBajada, error) {
	marca := r.marca()
	var pagina []outbound.VisitaBajada
	for _, f := range r.filasBajada(zona, desde, marca) {
		if cur.UpdatedAt != nil {
			c := *cur.UpdatedAt
			after := ""
			if cur.AfterID != nil {
				after = *cur.AfterID
			}
			pasa := f.UpdatedAt.After(c) || (f.UpdatedAt.Equal(c) && f.IDCrudo > after)
			if r.m.op.cursorSoloTiempo {
				pasa = f.UpdatedAt.After(c)
			}
			if !pasa {
				continue
			}
		}
		pagina = append(pagina, f)
	}
	hasMore := len(pagina) > limit
	if hasMore {
		pagina = pagina[:limit]
	}
	var ultima *visitasfb.PosicionCursor
	if len(pagina) > 0 {
		u := pagina[len(pagina)-1]
		ultima = &visitasfb.PosicionCursor{UpdatedAt: u.UpdatedAt, ID: u.IDCrudo}
	}
	marcaCursor := marca
	if r.m.op.sinMarca {
		marcaCursor.Upper = marca.Ahora.Add(1000 * time.Hour)
	}
	c, err := visitasfb.CursorTrasPagina(cur, ultima, marcaCursor)
	if err != nil {
		return outbound.PaginaBajada{}, err
	}
	return outbound.PaginaBajada{Items: pagina, Cursor: c, HasMore: hasMore, Ahora: marca.Ahora, Upper: marca.Upper}, nil
}

func (r *repoB) DigestZona(_ context.Context, zona int, desde time.Time) (outbound.InventarioBajada, error) {
	marca := r.marca()
	inv := outbound.InventarioBajada{Ahora: marca.Ahora, Upper: marca.Upper}
	for _, f := range r.filasBajada(zona, desde, marca) {
		inv.Entradas = append(inv.Entradas, outbound.EntradaInventario{IDCrudo: f.IDCrudo, UpdatedAt: f.UpdatedAt})
	}
	return inv, nil
}

func (r *repoB) IDsZona(_ context.Context, zona int, desde time.Time, after string, limit int) ([]string, bool, error) {
	var ids []string
	for _, f := range r.filasBajada(zona, desde, r.marca()) {
		if f.IDCrudo > after {
			ids = append(ids, f.IDCrudo)
		}
	}
	slices.Sort(ids)
	if len(ids) > limit {
		return ids[:limit], true, nil
	}
	return ids, false, nil
}

func (r *repoB) ByIDsZona(_ context.Context, zona int, desde time.Time, ids []string) ([]outbound.VisitaBajada, error) {
	var out []outbound.VisitaBajada
	for _, f := range r.filasBajada(zona, desde, r.marca()) {
		if slices.Contains(ids, f.IDCrudo) {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IDCrudo < out[j].IDCrudo })
	return out, nil
}

func (r *repoB) VisitasDeAgenda(_ context.Context, zona int, desde time.Time) ([]outbound.VisitaBajada, error) {
	marca := r.marca()
	filas := r.filasBajada(zona, desde, marca)
	if r.m.op.agendaOtraZona {
		otra := zonaA
		if zona == zonaA {
			otra = zonaB
		}
		filas = append(filas, r.filasBajada(otra, desde, marca)...)
	}
	return filas, nil
}

// CuentasDeAgenda: cada venta nombrada es una cuenta del cliente de su visita.
func (r *repoB) CuentasDeAgenda(_ context.Context, zona int, _, ventas []int) ([]domain.CuentaCompromiso, error) {
	return cuentasDe(r.m.ahora, r, zona, ventas), nil
}

func (*repoB) PagosDeVentas(context.Context, []int, time.Time) ([]domain.PagoCompromiso, error) {
	return nil, nil
}

// clienteDeVenta: en el mundo, la venta k pertenece siempre al mismo cliente.
func clienteDeVenta(venta int) int { return 11486 + venta%3 }

func cuentasDe(_ time.Time, _ *repoB, _ int, ventas []int) []domain.CuentaCompromiso {
	out := make([]domain.CuentaCompromiso, 0, len(ventas))
	for _, v := range ventas {
		out = append(out, domain.CuentaCompromiso{VentaID: v, ClienteID: clienteDeVenta(v)})
	}
	return out
}

type epochB struct{ m *mundoB }

func (e epochB) Efectivo(_ context.Context, recurso string, _ int) (int, error) {
	if recurso != app.RecursoEpochVisitas {
		return 0, fmt.Errorf("sim: recurso %q", recurso)
	}
	return e.m.epoch, nil
}

type relojB struct{ m *mundoB }

func (r relojB) Now() time.Time { return r.m.repo.reloj(r.m.ahora) }

// ─── Construcción ──────────────────────────────────────────────────────────

func nuevoMundoB(semilla uint64, op opcionesBajada) *mundoB {
	m := &mundoB{ahora: ahoraSim, relojMax: ahoraSim, op: op, ids: rand.New(rand.NewPCG(semilla^0x5a5a, semilla))}
	m.repo = &repoB{m: m, filas: map[string]*filaB{}}
	m.tel = &telefonoB{zona: zonaA, zonaRows: map[string]filaZona{}, salida: map[string]*telVisita{}}
	m.srvSvc = app.NewService(m.repo, relojB{m},
		app.WithBajada(m.repo, epochB{m}, ventanaBajada, firebird.BusinessTZ()),
		app.WithAgenda(m.repo),
		app.WithLogger(slog.New(slog.DiscardHandler)),
	)
	m.guion = GuionB{Semilla: semilla}
	return m
}

func (m *mundoB) evento(tipo, visita, detalle string) {
	m.paso++
	m.h = append(m.h, Evento{Paso: m.paso, Tipo: tipo, VisitaID: visita, Detalle: detalle})
}

func (m *mundoB) nuevoUUID() string {
	var b [16]byte
	for i := range b {
		b[i] = byte(m.ids.UintN(256))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return uuid.UUID(b).String()
}

func (m *mundoB) extenderVuelo(t time.Time) {
	if t.After(m.enVuelo) {
		m.enVuelo = t
	}
}

func (m *mundoB) notarReloj(t time.Time) {
	if t.After(m.relojMax) {
		m.relojMax = t
	}
}

func fmtT(t time.Time) string { return t.UTC().Format("15:04:05.000") }

const (
	evBajadaEscritura  = "escritura"
	evBajadaPagina     = "pagina"
	evBajadaAccion     = "accion"
	evBajadaInventario = "inventario"
	evBajadaRelleno    = "relleno_bloques"
)
