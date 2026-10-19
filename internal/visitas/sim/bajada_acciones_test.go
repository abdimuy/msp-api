package sim

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/visitas/app"
	"github.com/abdimuy/msp-api/internal/visitas/domain"
	"github.com/abdimuy/msp-api/internal/visitas/ports/outbound"
)

// ─── Guion ─────────────────────────────────────────────────────────────────

// AccionB es un paso del guion del mundo de la bajada. Los tiempos van en
// milisegundos para que el JSON de testdata/semillas/bajada se lea a mano.
type AccionB struct {
	Nombre string `json:"accion"`
	Cual   int    `json:"cual,omitempty"`
	// Escritura.
	Trabajo  []int64 `json:"trabajo_ms,omitempty"`
	Aterriza int64   `json:"aterriza_ms,omitempty"`
	Regresa  int64   `json:"regresa_ms,omitempty"`
	Ambiguo  bool    `json:"ambiguo,omitempty"`
	Bloqueos int     `json:"bloqueos,omitempty"`
	// FallasReestampa: cuántas transacciones de reestampa fallan (la primera
	// y los reintentos de fondo); 6 o más la abandonan al inventario.
	FallasReestampa int `json:"fallas_reestampa,omitempty"`
	// Reestampa: lo que tarda cada intento de la reestampa (ms).
	Reestampa int64 `json:"reestampa_ms,omitempty"`
	Promesa   bool  `json:"promesa,omitempty"`
	Cita      bool  `json:"cita,omitempty"`
	Viejo     bool  `json:"apk_viejo,omitempty"`
	// Tiempo y bajada.
	D       int64 `json:"d_ms,omitempty"`
	Limite  int   `json:"limite,omitempty"`
	Paginas int   `json:"paginas,omitempty"`
	Matar   bool  `json:"matar_antes_del_cursor,omitempty"`
}

// GuionB es una corrida reproducible del mundo de la bajada: el formato de
// testdata/semillas/bajada/*.json.
type GuionB struct {
	Nombre   string    `json:"nombre"`
	Por      string    `json:"por,omitempty"`
	Semilla  uint64    `json:"semilla"`
	Acciones []AccionB `json:"acciones"`
	// Exige: texto que debe aparecer en alguna línea "tipo detalle" del
	// historial (control positivo de que la falla ocurrió).
	Exige []string `json:"exige,omitempty"`
}

func ms(d int64) time.Duration { return time.Duration(d) * time.Millisecond }

func (a AccionB) plan() planEscritura {
	p := planEscritura{
		aterriza: ms(a.Aterriza), regresa: ms(a.Regresa), ambiguo: a.Ambiguo, bloqueos: a.Bloqueos,
		fallasReestampa: a.FallasReestampa, reestampa: ms(a.Reestampa),
	}
	for _, t := range a.Trabajo {
		p.trabajo = append(p.trabajo, ms(t))
	}
	return p
}

// aplicar ejecuta una acción, la anota en el guion y deja en m.errAccion la
// violación que la propia acción detecte.
func (m *mundoB) aplicar(a AccionB) {
	m.guion.Acciones = append(m.guion.Acciones, a)
	m.correrReestampas(m.ahora)
	defer m.correrReestampas(m.ahora)
	switch a.Nombre {
	case "capturar":
		m.capturar(a.Promesa, a.Cita, a.Viejo)
	case "enviar":
		m.enviarPropia(a.Cual, a.plan(), modoEnvioNormal)
	case "reenvio_viejo":
		m.enviarPropia(a.Cual, a.plan(), modoEnvioViejo)
	case "relleno":
		m.enviarPropia(a.Cual, a.plan(), modoEnvioRelleno)
	case "reenvio_distinto":
		m.enviarPropia(a.Cual, a.plan(), modoEnvioDistinto)
	case "reinyectar":
		m.reinyectar(a.Cual, a.plan())
	case "ajena":
		m.ajena(a.Cual, a.Promesa, a.Cita, a.plan())
	case "avanzar":
		m.avanzar(ms(a.D))
	case "salto_reloj":
		m.saltoReloj(ms(a.D))
	case "bajar":
		m.bajar(a.Limite, a.Paginas, a.Matar)
	case "inventario":
		m.inventario()
	case "subir_epoch":
		m.subirEpoch()
	case "cambiar_zona":
		m.cambiarZona()
	case "fila_p1":
		m.filaP1(a.Cual)
	case "relleno_t6":
		m.rellenoT6()
	default:
		m.falla(&InvarianteError{"formato", m.paso, "", "acción desconocida " + a.Nombre})
	}
}

func (m *mundoB) falla(err error) {
	if m.errAccion == nil {
		m.errAccion = err
	}
}

// ─── Escrituras ────────────────────────────────────────────────────────────

const (
	modoEnvioNormal = iota
	modoEnvioViejo
	modoEnvioRelleno
	modoEnvioDistinto
)

func (m *mundoB) capturar(promesa, cita, viejo bool) {
	m.k++
	id := m.nuevoUUID()
	v := &telVisita{id: id, k: m.k, promesa: promesa, cita: cita, apkViejo: viejo}
	v.compromiso = huellaPropia(v)
	m.tel.salida[id] = v
	m.tel.orden = append(m.tel.orden, id)
	m.evento(evCaptura, id, "promesa="+btoa(promesa)+" cita="+btoa(cita)+" apk_viejo="+btoa(viejo))
}

func huellaPropia(v *telVisita) string {
	return "g=" + btoa(v.guardado) + " r=" + btoa(v.resguardo) + " p=" + btoa(v.promesa) + " c=" + btoa(v.cita)
}

func ventaDe(k int) int { return 1000 + k%4 }

// entrada arma el cuerpo de la visita k. conBloques=false es el APK viejo;
// distinta cambia el día de la promesa (5.2.3: bloque distinto).
func (m *mundoB) entrada(id string, k, zona int, promesa, cita, conBloques, distinta bool) app.RegistrarVisitaInput {
	venta := ventaDe(k)
	in := app.RegistrarVisitaInput{
		ID: uuid.MustParse(id), Cobrador: "Hernández López, María (SIM_BAJADA)", CobradorID: 42,
		Fecha: ahoraSim.Add(-time.Hour).Add(time.Duration(k) * time.Minute), FormaCobroID: 87327,
		Lat: 19.432608, Lng: -99.133209, TipoVisita: string(domain.TipoVisitaPideTiempo),
		ZonaClienteID: zona, ClienteID: clienteDeVenta(venta), ImpteDoctoCCID: &venta,
	}
	if !conBloques {
		return in
	}
	if promesa {
		dia := "2026-10-2" + strconv.Itoa(k%3)
		if distinta {
			dia = "2026-11-0" + strconv.Itoa(1+k%3)
		}
		monto := int64(15000 + 100*k)
		in.PromesaVentaID, in.PromesaFecha, in.PromesaMontoCentavos = &venta, &dia, &monto
	}
	if cita {
		dia, hora := "2026-10-1"+strconv.Itoa(7+k%3), "10:00"
		in.CitaFecha, in.CitaHora = &dia, &hora
	}
	return in
}

// registrar manda una petición al app.Service real con el plan de fallas.
func (m *mundoB) registrar(in app.RegistrarVisitaInput, p planEscritura) error {
	m.repo.plan = p
	m.repo.tReq = m.ahora
	_, err := m.srvSvc.RegistrarVisita(context.Background(), in, uuid.Nil)
	return err
}

func (m *mundoB) propia(cual int) *telVisita {
	if len(m.tel.orden) == 0 {
		return nil
	}
	return m.tel.salida[m.tel.orden[cual%len(m.tel.orden)]]
}

func (m *mundoB) enviarPropia(cual int, p planEscritura, modo int) {
	v := m.propia(cual)
	if v == nil {
		return
	}
	switch modo {
	case modoEnvioNormal:
		if v.guardado {
			return // el worker no vuelve a mandar lo entregado
		}
	case modoEnvioRelleno:
		if v.apkViejo {
			v.apkViejo = false // §5.2.5: el APK nuevo reenvía con los bloques
		}
	}
	conBloques := modo != modoEnvioViejo && !v.apkViejo
	in := m.entrada(v.id, v.k, zonaA, v.promesa, v.cita, conBloques, modo == modoEnvioDistinto)
	antes := m.vigenteServidor(v.id)
	err := m.registrar(in, p)
	m.evento(evEnvio, v.id, "modo="+strconv.Itoa(modo)+" resultado="+codigoDe(err))
	if enviada, _ := domain.NuevaPromesa(in.PromesaVentaID, in.PromesaFecha, in.PromesaMontoCentavos); antes != nil &&
		antes.Promesa() != nil && enviada != nil && !antes.Promesa().Igual(enviada) {
		// 5.2.3: bloque presente y distinto → 422 y la fila no cambia.
		if !errors.Is(err, domain.ErrVisitaCompromisoDistinto) && !errors.Is(err, domain.ErrVisitaEscrituraReintentosAgotados) {
			m.falla(&InvarianteError{"5.2.3", m.paso, v.id, "reenvío con promesa distinta respondió " + codigoDe(err)})
		}
		if despues := m.vigenteServidor(v.id); despues == nil || !despues.Promesa().Igual(antes.Promesa()) {
			m.falla(&InvarianteError{"5.2.3", m.paso, v.id, "un reenvío con promesa distinta cambió la promesa de la fila"})
		}
	}
	if modo == modoEnvioDistinto || modo == modoEnvioViejo {
		return // son reenvíos de prueba: no cambian lo que el teléfono sabe
	}
	switch {
	case err == nil:
		v.guardado, v.resguardo = true, false
	case errors.Is(err, domain.ErrVisitaEscrituraReintentosAgotados), errors.Is(err, domain.ErrVisitaCompromisoDistinto):
		// 503 capturado o 422 con custodia: el teléfono v3 la resguarda
		// (E-VIS-058) y la oficina la reinyecta desde la bandeja.
		v.guardado, v.resguardo = true, true
	default:
		// Commit incierto (500): sigue pendiente y se reintenta.
	}
	v.compromiso = huellaPropia(v)
}

func (m *mundoB) reinyectar(cual int, p planEscritura) {
	v := m.propia(cual)
	if v == nil || !v.resguardo {
		return
	}
	err := m.registrar(m.entrada(v.id, v.k, zonaA, v.promesa, v.cita, !v.apkViejo, false), p)
	m.evento(evEnvio, v.id, "modo=reinyeccion resultado="+codigoDe(err))
}

// ajena es la visita de otro cobrador en la zona A o B.
func (m *mundoB) ajena(cual int, promesa, cita bool, p planEscritura) {
	m.k++
	id := m.nuevoUUID()
	zona := zonaA
	if cual%3 == 2 {
		zona = zonaB
	}
	err := m.registrar(m.entrada(id, m.k, zona, promesa, cita, true, false), p)
	m.evento(evEnvio, id, "ajena zona="+strconv.Itoa(zona)+" resultado="+codigoDe(err))
}

func codigoDe(err error) string {
	switch {
	case err == nil:
		return "ok"
	case errors.Is(err, errCommitAmbiguoB):
		return "commit_incierto"
	case errors.Is(err, domain.ErrVisitaEscrituraReintentosAgotados):
		return "503_reintentos_agotados"
	case errors.Is(err, domain.ErrVisitaCompromisoDistinto):
		return "422_compromiso_distinto"
	}
	return "error:" + err.Error()
}

func (m *mundoB) vigenteServidor(id string) *domain.Visita {
	f, ok := m.repo.filas[id]
	if !ok {
		return nil
	}
	v, hay := f.actual(m.ahora)
	if !hay {
		return nil
	}
	return v.visita
}

// filaP1 es el binario P1 vivo entre los pasos 4 y 5: inserta sin estampa
// (E-VIS-060). No pasa por el servicio de P2.
func (m *mundoB) filaP1(cual int) {
	m.k++
	id := m.nuevoUUID()
	zona := zonaA
	if cual%2 == 1 {
		zona = zonaB
	}
	in := m.entrada(id, m.k, zona, false, false, false, false)
	v, err := domain.NewVisita(domain.CrearVisitaParams{
		ID: in.ID, Cobrador: in.Cobrador, CobradorID: in.CobradorID, Fecha: in.Fecha, FormaCobroID: in.FormaCobroID,
		Lat: in.Lat, Lng: in.Lng, TipoVisita: in.TipoVisita, ZonaClienteID: in.ZonaClienteID, ClienteID: in.ClienteID,
		ImpteDoctoCCID: in.ImpteDoctoCCID, Now: m.repo.reloj(m.ahora),
	})
	if err != nil {
		m.falla(err)
		return
	}
	m.repo.agregar(m.repo.fila(id), versionB{visita: v, visible: m.ahora, regreso: m.ahora})
	m.evento(evBajadaEscritura, id, "binario_p1 sin_estampa zona="+strconv.Itoa(zona))
}

// rellenoT6 es scripts/visitas-relleno-updated-at.sh corrido DESPUÉS del
// paso 7: UPDATED_AT = FECHA en las filas sin estampa, por debajo del cursor
// de los teléfonos. Por eso el runbook sube el epoch (E-VIS-060).
func (m *mundoB) rellenoT6() {
	n := 0
	for _, id := range slices.Sorted(maps.Keys(m.repo.filas)) {
		f := m.repo.filas[id]
		v, hay := f.actual(m.ahora)
		if !hay || v.estampa != nil {
			continue
		}
		t := v.visita.Fecha().UTC()
		m.repo.agregar(f, versionB{visita: conEstampa(v.visita, t), estampa: &t, visible: m.ahora, regreso: m.ahora})
		n++
	}
	if n > 0 && !m.op.rellenoSinEpoch {
		m.epoch++
	}
	m.evento(evBajadaAccion, "", "relleno_t6 filas="+strconv.Itoa(n)+" epoch="+strconv.Itoa(m.epoch))
}

// ─── Tiempo ────────────────────────────────────────────────────────────────

func (m *mundoB) avanzar(d time.Duration) {
	if d < 0 {
		d = 0
	}
	m.ahora = m.ahora.Add(d)
}

// saltoReloj mueve el reloj del API. Espera antes a que no quede escritura en
// vuelo (ver el comentario del mundo).
func (m *mundoB) saltoReloj(d time.Duration) {
	m.asentarTodo()
	m.desfase += d
	m.evento(evFalla, "", "salto_reloj d="+d.String())
}

// ─── El teléfono: bajada, inventario, epoch, zona ─────────────────────────

func huellaSalida(t *telefonoB) map[string]string {
	out := make(map[string]string, len(t.salida))
	for id, v := range t.salida {
		if !v.guardado {
			out[id] = v.compromiso
		}
	}
	return out
}

// conI8 corre una acción de bajada y exige que no toque ninguna fila de Visit
// con GUARDADO = 0 (I8).
func (m *mundoB) conI8(nombre string, fn func()) {
	antes := huellaSalida(m.tel)
	fn()
	for id, h := range antes {
		v, ok := m.tel.salida[id]
		if !ok || v.compromiso != h || v.guardado {
			m.falla(&InvarianteError{"I8", m.paso, id, nombre + " modificó una visita pendiente de la tabla de salida"})
			return
		}
	}
}

func (m *mundoB) aplicarFila(it outbound.VisitaBajada) {
	m.tel.zonaRows[it.IDCrudo] = filaZona{estampa: it.UpdatedAt, visita: it.Visita}
	if m.op.bajadaEscribeSalida {
		if v, ok := m.tel.salida[it.IDCrudo]; ok {
			// control: INSERT REPLACE de lo bajado sobre la tabla de salida.
			v.guardado = true
			v.promesa, v.cita = it.Visita.Promesa() != nil, it.Visita.Cita() != nil
			v.compromiso = huellaPropia(v)
		}
	}
}

// bajar corre hasta `paginas` páginas del sync de la zona por el servicio
// real, con las reglas del teléfono: la página y el cursor par se guardan
// juntos; una página vacía no toca el cursor; un epoch distinto reinicia una
// vez por corrida (borra visita_zona y el cursor, no Visit).
func (m *mundoB) bajar(limite, paginas int, matar bool) {
	if limite <= 0 {
		limite = 3
	}
	if paginas <= 0 {
		paginas = 1
	}
	m.conI8("bajar", func() {
		reiniciado := false
		for i := 0; i < paginas; i++ {
			p, err := m.srvSvc.SyncVisitasZona(context.Background(), m.tel.zona, nil,
				outbound.CursorBajada{UpdatedAt: copiarT(m.tel.cursor), AfterID: copiarS(m.tel.afterID)}, limite)
			if err != nil {
				m.falla(fmt.Errorf("sync: %w", err))
				return
			}
			if p.SyncEpoch != m.tel.epoch && m.op.epochIgnorado {
				m.tel.epoch = p.SyncEpoch // control: adopta el epoch sin reiniciar
			}
			if p.SyncEpoch != m.tel.epoch {
				if reiniciado {
					return
				}
				reiniciado = true
				m.tel.zonaRows = map[string]filaZona{}
				m.tel.cursor, m.tel.afterID, m.tel.epoch = nil, nil, p.SyncEpoch
				m.cursorPrevio, m.afterPrevio = nil, nil
				m.evento(evBajadaPagina, "", "reinicio_por_epoch epoch="+strconv.Itoa(p.SyncEpoch))
				i--
				continue
			}
			for _, it := range p.Items {
				m.aplicarFila(it)
			}
			m.evento(evBajadaPagina, "", "zona="+strconv.Itoa(m.tel.zona)+" filas="+strconv.Itoa(len(p.Items))+" has_more="+btoa(p.HasMore))
			if matar && i == 0 {
				m.evento(evFalla, "", "proceso_muerto_entre_pagina_y_cursor")
				return
			}
			if p.Cursor.AfterID != nil {
				m.tel.cursor = copiarT(p.Cursor.UpdatedAt)
				m.tel.afterID = copiarS(p.Cursor.AfterID)
				if m.op.afterIDCero {
					m.tel.afterID = nil
				}
			}
			if !p.HasMore {
				return
			}
		}
	})
}

func copiarT(p *time.Time) *time.Time {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func copiarS(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

// inventario es la red de T10/T18: digest; si difiere, ids paginados y by-ids
// en tandas de 100 para lo que falta o cambió. No poda (decisión de T18).
func (m *mundoB) inventario() {
	m.conI8("inventario", func() {
		ctx := context.Background()
		d, err := m.srvSvc.DigestVisitasZona(ctx, m.tel.zona, nil)
		if err != nil {
			m.falla(fmt.Errorf("digest: %w", err))
			return
		}
		local := make([]outbound.EntradaInventario, 0, len(m.tel.zonaRows))
		for id, f := range m.tel.zonaRows {
			local = append(local, outbound.EntradaInventario{IDCrudo: id, UpdatedAt: f.estampa})
		}
		if d.Hash == app.HashInventario(local) {
			m.evento(evBajadaInventario, "", "digest=igual")
			return
		}
		var ids []string
		after := ""
		for {
			pag, more, err := m.srvSvc.IDsVisitasZona(ctx, m.tel.zona, nil, after, 4)
			if err != nil {
				m.falla(fmt.Errorf("ids: %w", err))
				return
			}
			ids = append(ids, pag...)
			if !more || len(pag) == 0 {
				break
			}
			after = pag[len(pag)-1]
		}
		if m.op.inventarioSinRescate {
			m.evento(evBajadaInventario, "", "digest=distinto sin_rescate")
			return
		}
		rescatadas := 0
		for len(ids) > 0 {
			n := min(len(ids), app.MaxIDsByIDsBajada)
			items, err := m.srvSvc.ByIDsVisitasZona(ctx, m.tel.zona, nil, ids[:n])
			if err != nil {
				m.falla(fmt.Errorf("by-ids: %w", err))
				return
			}
			for _, it := range items {
				if f, ok := m.tel.zonaRows[it.IDCrudo]; !ok || !f.estampa.Equal(it.UpdatedAt) {
					m.aplicarFila(it)
					rescatadas++
					if v, hay := m.repo.filas[it.IDCrudo].actual(m.ahora); hay && v.cubierta != "" {
						m.evento(evBajadaInventario, it.IDCrudo, "rescatada_declarada="+v.cubierta)
					}
				}
			}
			ids = ids[n:]
		}
		m.evento(evBajadaInventario, "", "digest=distinto rescatadas="+strconv.Itoa(rescatadas))
	})
	m.exigirInventario()
}

// exigirInventario es la segunda mitad del contrato: lo declarado fuera de la
// marca (commit ambiguo, salto de reloj ≥ N) el inventario SÍ lo encuentra.
func (m *mundoB) exigirInventario() {
	marca := m.repo.marca()
	desde := m.desde()
	for _, id := range slices.Sorted(maps.Keys(m.repo.filas)) {
		f := m.repo.filas[id]
		v, hay := f.actual(m.ahora)
		if !hay || v.cubierta == "" || v.estampa == nil || !m.asentada(f) {
			continue
		}
		if v.visita.ZonaClienteID() != m.tel.zona || v.visita.Fecha().Before(desde) || v.estampa.After(marca.Upper) {
			continue
		}
		if t, ok := m.tel.zonaRows[id]; !ok || !t.estampa.Equal(*v.estampa) {
			m.falla(&InvarianteError{"I-inventario", m.paso, id, "declarada (" + v.cubierta + ") y el inventario no la encontró"})
			return
		}
	}
}

func (m *mundoB) subirEpoch() {
	m.epoch++
	m.evento(evBajadaAccion, "", "subir_epoch epoch="+strconv.Itoa(m.epoch))
}

// cambiarZona: visita_zona de la zona vieja se borra y el cursor par queda
// nulo en la misma operación; Visit no se toca (I8).
func (m *mundoB) cambiarZona() {
	m.conI8("cambiar_zona", func() {
		if m.tel.zona == zonaA {
			m.tel.zona = zonaB
		} else {
			m.tel.zona = zonaA
		}
		m.tel.zonaRows = map[string]filaZona{}
		if !m.op.cambioZonaConCursor {
			m.tel.cursor, m.tel.afterID = nil, nil
		}
		m.evento(evBajadaAccion, "", "cambiar_zona zona="+strconv.Itoa(m.tel.zona))
	})
	m.cursorPrevio, m.afterPrevio = copiarT(m.tel.cursor), copiarS(m.tel.afterID)
}

func (m *mundoB) desde() time.Time {
	loc := firebird.BusinessTZ()
	return domain.DesdeBajadaPorOmision(domain.FechaCivilDe(m.repo.reloj(m.ahora), loc), ventanaBajada, loc)
}
