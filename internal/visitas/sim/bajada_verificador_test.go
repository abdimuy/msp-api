package sim

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"sort"
	"time"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Verificador del mundo de la bajada (E-VIS-070) ────────────────────────
//
// Corre después de CADA acción:
//
//   - I-bajada: ninguna visita confirmada (asentada: su COMMIT aterrizó y
//     regresó, y la reestampa, si hubo, también) queda en o por debajo del
//     cursor par que el teléfono ya guardó sin estar en su visita_zona con esa
//     misma versión — salvo las DECLARADAS fuera de la marca por E-VIS-056:
//     commit ambiguo y salto del reloj hacia atrás de N o más. Un cursor de
//     otro epoch no cuenta: el teléfono lo tira en la siguiente página.
//   - I-inventario (en la acción de inventario): esas declaradas, el
//     inventario SÍ las encuentra.
//   - I4: sync drenado, ids, by-ids y digest dan el mismo conjunto por zona.
//   - I6: el cursor es par, no retrocede salvo reinicio, y la fila del cursor
//     está aplicada.
//   - I8 (en las acciones de bajada): ninguna toca Visit con GUARDADO = 0.
//   - I10: ninguna versión deja nulo un bloque que la anterior tenía.
//   - 5.2.3 (en la acción de reenvío distinto): 422 visita_compromiso_distinto.
//
// Al final, con todo aterrizado: inventario + sync hasta agotar, y el
// teléfono tiene EXACTAMENTE lo que dan los canales; la agenda del servidor
// concilia con la derivación del teléfono sobre lo bajado sin diferencias
// (I5, por el app.Service real).

func (m *mundoB) verificar() error {
	if m.errAccion != nil {
		return m.errAccion
	}
	for _, f := range []func() error{m.verificarI10, m.verificarI6, m.verificarEntrega, m.verificarI4} {
		if err := f(); err != nil {
			return err
		}
	}
	return nil
}

// verificarI10: en el orden en que se VEN (instante en que aterrizan, y a
// igual instante la escrita después), ninguna versión pierde un bloque que la
// anterior visible tenía. El orden de escritura no basta: una reestampa que
// se escribe antes y aterriza después de un relleno podría borrar el bloque
// sin que el orden de escritura lo muestre (revisión de T12).
func (m *mundoB) verificarI10() error {
	for _, id := range slices.Sorted(maps.Keys(m.repo.filas)) {
		vs := slices.Clone(m.repo.filas[id].versiones)
		sort.Slice(vs, func(i, j int) bool {
			if !vs[i].visible.Equal(vs[j].visible) {
				return vs[i].visible.Before(vs[j].visible)
			}
			return vs[i].orden < vs[j].orden
		})
		for i := 1; i < len(vs); i++ {
			a, b := vs[i-1].visita, vs[i].visita
			if (a.Promesa() != nil && b.Promesa() == nil) || (a.Cita() != nil && b.Cita() == nil) {
				return &InvarianteError{"I10", m.paso, id, "un reenvío dejó nulo un bloque que la fila tenía"}
			}
		}
	}
	return nil
}

// noDespues: (u, id) ≤ (cu, cid) en el orden de la consulta.
func noDespues(u time.Time, id string, cu time.Time, cid string) bool {
	if !u.Equal(cu) {
		return u.Before(cu)
	}
	return id <= cid
}

func (m *mundoB) verificarI6() error {
	t := m.tel
	defer func() { m.cursorPrevio, m.afterPrevio = copiarT(t.cursor), copiarS(t.afterID) }()
	if (t.cursor == nil) != (t.afterID == nil) {
		return &InvarianteError{"I6", m.paso, "", "el cursor no es par: CURSOR y AFTER_ID deben escribirse juntos"}
	}
	if t.cursor == nil {
		return nil
	}
	if m.cursorPrevio != nil && m.afterPrevio != nil && !noDespues(*m.cursorPrevio, *m.afterPrevio, *t.cursor, *t.afterID) {
		return &InvarianteError{"I6", m.paso, *t.afterID, "el cursor retrocedió sin reinicio"}
	}
	// La fila del cursor está aplicada. Su UPDATED_AT puede quedar por
	// DEBAJO del cursor: el inventario rescata una versión estampada tras un
	// salto de reloj hacia atrás (hueco declarado; semilla
	// rapid-salto-atras-el-inventario-baja-la-estampa-de-la-fila-del-cursor).
	if _, ok := t.zonaRows[*t.afterID]; !ok {
		return &InvarianteError{"I6", m.paso, *t.afterID, "el cursor va por delante de lo aplicado en visita_zona"}
	}
	return nil
}

// verificarEntrega es I-bajada.
func (m *mundoB) verificarEntrega() error {
	t := m.tel
	if t.cursor == nil || t.epoch != m.epoch {
		return nil
	}
	after := ""
	if t.afterID != nil {
		after = *t.afterID
	}
	desde := m.desde()
	for _, id := range slices.Sorted(maps.Keys(m.repo.filas)) {
		f := m.repo.filas[id]
		v, hay := f.actual(m.ahora)
		if !hay || v.estampa == nil || !m.asentada(f) || v.cubierta != "" {
			continue
		}
		if v.visita.ZonaClienteID() != t.zona || v.visita.Fecha().Before(desde) {
			continue
		}
		if !noDespues(*v.estampa, id, *t.cursor, after) {
			continue
		}
		if z, ok := t.zonaRows[id]; !ok || !z.estampa.Equal(*v.estampa) {
			return &InvarianteError{"I-bajada", m.paso, id, fmt.Sprintf(
				"confirmada con UPDATED_AT %s bajo el cursor entregado %s y el teléfono no la tiene",
				fmtT(*v.estampa), fmtT(*t.cursor))}
		}
	}
	return nil
}

type conjuntoCanal map[string]time.Time

// lecturaCanales es lo que dan los cuatro canales de una zona en un instante.
type lecturaCanales struct {
	sync, ids, byids conjuntoCanal
	digestIgual      bool
}

// canales lee los cuatro canales de una zona por el servicio real, sin que
// la lectura cuente como un lector que avanzó el reloj visto.
func (m *mundoB) canales(zona int) (lecturaCanales, error) {
	relojMax := m.relojMax
	defer func() { m.relojMax = relojMax }()
	ctx := context.Background()
	sync, ids, byids := conjuntoCanal{}, conjuntoCanal{}, conjuntoCanal{}
	var entradas []outbound.EntradaInventario
	cur := outbound.CursorBajada{}
	for range 10000 {
		p, e := m.srvSvc.SyncVisitasZona(ctx, zona, nil, cur, 2)
		if e != nil {
			return lecturaCanales{}, e
		}
		for _, it := range p.Items {
			sync[it.IDCrudo] = it.UpdatedAt
			entradas = append(entradas, outbound.EntradaInventario{IDCrudo: it.IDCrudo, UpdatedAt: it.UpdatedAt})
		}
		if p.Cursor.AfterID != nil {
			cur = p.Cursor
		}
		if !p.HasMore {
			break
		}
	}
	var lista []string
	after := ""
	for range 10000 {
		pag, more, e := m.srvSvc.IDsVisitasZona(ctx, zona, nil, after, 3)
		if e != nil {
			return lecturaCanales{}, e
		}
		lista = append(lista, pag...)
		if !more || len(pag) == 0 {
			break
		}
		after = pag[len(pag)-1]
	}
	// by-ids con todo lo que existe en el servidor (de cualquier zona y
	// estado): el canal debe devolver solo lo de la bajada.
	todos := slices.Sorted(maps.Keys(m.repo.filas))
	for len(todos) > 0 {
		n := min(len(todos), app.MaxIDsByIDsBajada)
		items, e := m.srvSvc.ByIDsVisitasZona(ctx, zona, nil, todos[:n])
		if e != nil {
			return lecturaCanales{}, e
		}
		for _, it := range items {
			byids[it.IDCrudo] = it.UpdatedAt
		}
		todos = todos[n:]
	}
	for _, id := range lista {
		ids[id] = time.Time{}
	}
	d, e := m.srvSvc.DigestVisitasZona(ctx, zona, nil)
	if e != nil {
		return lecturaCanales{}, e
	}
	return lecturaCanales{sync: sync, ids: ids, byids: byids, digestIgual: d.Hash == app.HashInventario(entradas) && d.Count == len(entradas)}, nil
}

func (m *mundoB) verificarI4() error {
	for _, zona := range []int{zonaA, zonaB} {
		l, err := m.canales(zona)
		if err != nil {
			return fmt.Errorf("canales zona %d: %w", zona, err)
		}
		if !slices.Equal(slices.Sorted(maps.Keys(l.sync)), slices.Sorted(maps.Keys(l.ids))) ||
			!maps.EqualFunc(l.sync, l.byids, func(a, b time.Time) bool { return a.Equal(b) }) || !l.digestIgual {
			return &InvarianteError{"I4", m.paso, "", fmt.Sprintf("zona %d: sync=%d ids=%d by-ids=%d digest_igual=%v",
				zona, len(l.sync), len(l.ids), len(l.byids), l.digestIgual)}
		}
	}
	return nil
}

// drenar: todo aterriza y regresa, pasa 2N, y el teléfono corre el
// inventario y la bajada hasta agotar.
func (m *mundoB) drenar() {
	m.asentarTodo()
	m.ahora = m.ahora.Add(2 * nBajada)
	// Tras un salto atrás el reloj del API va detrás de estampas ya escritas:
	// esas filas quedan sobre la marca hasta que el reloj las alcanza.
	for _, f := range m.repo.filas {
		for _, v := range f.versiones {
			if v.estampa != nil {
				if falta := v.estampa.Add(2 * nBajada).Sub(m.repo.reloj(m.ahora)); falta > 0 {
					m.ahora = m.ahora.Add(falta)
				}
			}
		}
	}
	m.evento(evBajadaAccion, "", "drenar")
	m.inventario()
	m.bajar(50, 10000, false)
}

func (m *mundoB) verificarFinal() error {
	if err := m.verificar(); err != nil {
		return err
	}
	l, err := m.canales(m.tel.zona)
	if err != nil {
		return err
	}
	s := l.sync
	tel := conjuntoCanal{}
	for id, f := range m.tel.zonaRows {
		tel[id] = f.estampa
	}
	if !maps.EqualFunc(s, tel, func(a, b time.Time) bool { return a.Equal(b) }) {
		return &InvarianteError{"liveness", m.paso, "", fmt.Sprintf("tras drenar el teléfono tiene %d filas y los canales %d (o con otra versión)", len(tel), len(s))}
	}
	return m.verificarI5()
}

// verificarI5: la derivación del teléfono sobre lo bajado y la agenda del
// servidor (app.Service.ConciliarAgenda) no difieren.
func (m *mundoB) verificarI5() error {
	loc := firebird.BusinessTZ()
	hoy := domain.FechaCivilDe(m.repo.reloj(m.ahora), loc)
	var (
		vcs    []domain.VisitaCompromiso
		ventas = map[int]struct{}{}
	)
	for id, f := range m.tel.zonaRows {
		v := f.visita
		vcs = append(vcs, domain.VisitaCompromiso{
			ID: id, ClienteID: v.ClienteID(), VentaID: v.ImpteDoctoCCID(), TipoVisita: v.TipoVisita().String(),
			Instante: v.Fecha().UTC(), Promesa: v.Promesa(), Cita: v.Cita(),
		})
		if x := v.ImpteDoctoCCID(); x != nil {
			ventas[*x] = struct{}{}
		}
		if p := v.Promesa(); p != nil && p.VentaID() != nil {
			ventas[*p.VentaID()] = struct{}{}
		}
	}
	der := domain.DerivarCompromisos(cuentasDe(m.ahora, m.repo, m.tel.zona, slices.Sorted(maps.Keys(ventas))), vcs, nil, hoy, loc)
	items := make([]app.ItemConciliacion, 0, len(der))
	for _, c := range der {
		items = append(items, app.ItemConciliacion{VentaID: c.VentaID, VisitaID: c.VisitaID, Estado: string(c.Estado)})
	}
	relojMax := m.relojMax
	difs, err := m.srvSvc.ConciliarAgenda(context.Background(), m.tel.zona, hoy.String(), items)
	m.relojMax = relojMax
	if err != nil {
		return fmt.Errorf("conciliación: %w", err)
	}
	if len(difs) > 0 {
		return &InvarianteError{"I5", m.paso, "", fmt.Sprintf("%d diferencias entre la agenda del servidor y el teléfono", len(difs))}
	}
	m.compromisosFinales = len(der)
	return nil
}
