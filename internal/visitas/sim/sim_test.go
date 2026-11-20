//nolint:misspell // visitas vocabulary is Spanish (imagen, descripcion) per project convention.
package sim

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"pgregory.net/rapid"
)

// ─── El mundo ──────────────────────────────────────────────────────────────

// Accion es un paso del guion. Fallas, cuando viene, FUERZA las fallas de ese
// intento (y apaga el sorteo): así se escriben a mano las semillas del
// catálogo de fallas.
type Accion struct {
	Nombre string   `json:"accion"`
	N      int      `json:"n,omitempty"`
	M      int      `json:"m,omitempty"`
	Si     bool     `json:"si,omitempty"`
	K      int      `json:"k,omitempty"`
	Fallas []string `json:"fallas,omitempty"`
}

// Guion es una corrida reproducible: semilla, probabilidades y acciones. Es
// el formato de testdata/semillas/*.json.
type Guion struct {
	Nombre   string             `json:"nombre"`
	Por      string             `json:"por,omitempty"`
	Semilla  uint64             `json:"semilla"`
	Prob     map[string]float64 `json:"prob,omitempty"`
	Acciones []Accion           `json:"acciones"`
	// Exige: texto que debe aparecer en alguna línea "tipo detalle" del
	// historial. Es el control positivo de la semilla: prueba que la falla
	// que dice ejercer de verdad ocurrió.
	Exige []string `json:"exige,omitempty"`
	// PendientesAntesDeDrenar, si viene, es cuántas visitas deben seguir
	// pendientes al terminar las acciones y antes de reparar la red (p. ej.
	// "30 intentos con 503 no sueltan").
	PendientesAntesDeDrenar *int `json:"pendientes_antes_de_drenar,omitempty"`
}

type mundo struct {
	srv   *Servidor
	red   *Red
	tel   *Telefono
	ids   *rand.Rand
	h     []Evento
	paso  int
	ahora time.Time
	fecha time.Time

	ultimoSrv     map[string]string
	filasBandeja  int
	guion         Guion
	forzadas      map[Falla]string
	forzarActivas bool
	// reflejarProximo: el próximo POST lo contesta un intermediario que
	// devuelve 200 con el cuerpo de la PETICIÓN (que trae el id), sin llegar
	// al servidor. Agente adversario, Tarea 19 (E-VIS-033): solo por guion.
	reflejarProximo bool
}

var ahoraSim = time.Date(2026, 10, 16, 18, 0, 0, 0, time.UTC)

type relojFijo struct{ t time.Time }

func (r relojFijo) Now() time.Time { return r.t }

func nuevoMundo(semilla uint64, prob [numFallas]float64) *mundo {
	return nuevoMundoCon(nuevoServidorFalso(relojFijo{ahoraSim}), semilla, prob, ahoraSim.Add(-time.Hour))
}

func nuevoMundoCon(srv *Servidor, semilla uint64, prob [numFallas]float64, fecha time.Time) *mundo {
	g := Guion{Semilla: semilla, Prob: map[string]float64{}}
	for f := range numFallas {
		if prob[f] > 0 {
			g.Prob[f.String()] = prob[f]
		}
	}
	return &mundo{
		srv: srv, red: nuevaRed(semilla, prob), tel: nuevoTelefono(),
		ids:   rand.New(rand.NewPCG(semilla^0xa5a5, semilla)),
		ahora: ahoraSim, fecha: fecha, ultimoSrv: map[string]string{}, guion: g,
	}
}

func (m *mundo) evento(tipo, visita, detalle string) {
	m.paso++
	m.h = append(m.h, Evento{Paso: m.paso, Tipo: tipo, VisitaID: visita, Detalle: detalle})
}

func (m *mundo) nuevoUUID() string {
	var b [16]byte
	for i := range b {
		b[i] = byte(m.ids.UintN(256))
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return uuid.UUID(b).String()
}

// observar emite el estado del servidor de cada visita que cambió y las filas
// nuevas de la bandeja.
func (m *mundo) observar() {
	for _, id := range m.tel.orden {
		fila, fotos := m.srv.estadoDe(id)
		filas := 0
		if fila {
			filas = 1
		}
		d := "filas=" + strconv.Itoa(filas) + " fotos=" + strings.Join(fotos, ",")
		if m.ultimoSrv[id] != d {
			m.ultimoSrv[id] = d
			m.evento(evServidor, id, d)
		}
	}
	m.srv.bandeja.mu.Lock()
	nuevas := slices.Clone(m.srv.bandeja.filas[m.filasBandeja:])
	m.filasBandeja = len(m.srv.bandeja.filas)
	m.srv.bandeja.mu.Unlock()
	for _, f := range nuevas {
		m.evento(evBandeja, f.visitaID, "http="+strconv.Itoa(f.status)+" entera="+btoa(f.entera))
	}
}

// ─── Acciones ──────────────────────────────────────────────────────────────

// capturar crea una visita con fotos con archivo local y sinArchivo fotos
// cuya fila existe pero cuyo archivo no (se omiten del envío).
func (m *mundo) capturar(rechazable bool, p peso, fotos, sinArchivo int) string {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "capturar", N: int(p), M: fotos, Si: rechazable, K: sinArchivo})
	id := m.nuevoUUID()
	v := &VisitaLocal{ID: id, Fotos: map[string]*FotoLocal{}, Rechazable: rechazable, Peso: p}
	var sin []string
	for range fotos {
		v.Fotos[m.nuevoUUID()] = &FotoLocal{Archivo: true}
	}
	for range sinArchivo {
		f := m.nuevoUUID()
		v.Fotos[f] = &FotoLocal{}
		sin = append(sin, f)
	}
	slices.Sort(sin)
	m.tel.salida[id] = v
	m.tel.orden = append(m.tel.orden, id)
	m.evento(evCaptura, id, "fotos="+strings.Join(v.pendientes(), ",")+" sin_archivo="+strings.Join(sin, ","))
	m.ultimoSrv[id] = "filas=0 fotos="
	return id
}

// agregarFoto inserta una foto en una visita pendiente entre intentos.
func (m *mundo) agregarFoto(cual int, archivo bool) {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "agregar_foto", N: cual, Si: archivo})
	pend := m.tel.pendientes()
	if len(pend) == 0 {
		return
	}
	m.insertarFoto(m.tel.salida[pend[cual%len(pend)]], archivo)
}

func (m *mundo) insertarFoto(v *VisitaLocal, archivo bool) {
	f := m.nuevoUUID()
	v.Fotos[f] = &FotoLocal{Archivo: archivo}
	m.evento(evFotoAgregada, v.ID, "foto="+f+" archivo="+btoa(archivo))
}

// perderFotoLocal: el teléfono pierde el archivo de una foto que tenía
// archivo y todavía no tiene SUBIDA_EN (la galería la borró, se llenó el
// almacenamiento). Distinto de capturar con sin_archivo: la foto pudo haber
// viajado ya en un intento que no confirmó. El worker real la omite desde
// el siguiente envío, no la estampa ni la borra (ComprobantesDeLaVisita.kt:
// 84-89). Que esto ocurra en la flota es INFERIDO, no medido (E-VIS-027).
func (m *mundo) perderFotoLocal(cual int) {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "perder_foto_local", N: cual})
	type cand struct{ visita, foto string }
	var cs []cand
	for _, id := range m.tel.orden {
		v := m.tel.salida[id]
		for _, f := range v.viajan(v.pendientes()) {
			cs = append(cs, cand{id, f})
		}
	}
	if len(cs) == 0 {
		return
	}
	c := cs[cual%len(cs)]
	m.tel.salida[c.visita].Fotos[c.foto].Archivo = false
	m.evento(evFalla, c.visita, fallaFotoSinArchivo+" foto="+c.foto)
}

// fotoTardia arma la carrera: en el próximo intento se inserta una foto
// después de leer las pendientes y antes de la marca.
func (m *mundo) fotoTardia() {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "foto_tardia"})
	m.tel.fotoTardiaProxima = true
}

// fotoTardiaTrasRelectura arma la misma carrera pero entre la relectura y el
// UPDATE de la marca (E-VIS-027, nota 2026-10-17 de la marca condicional).
func (m *mundo) fotoTardiaTrasRelectura() {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "foto_tardia_tras_relectura"})
	m.tel.fotoTardiaTrasRelectura = true
}

func (m *mundo) intentarUna(cual int, forzadas []string) {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "intentar", N: cual, Fallas: forzadas})
	pend := m.tel.pendientes()
	if len(pend) == 0 {
		return
	}
	m.intento(pend[cual%len(pend)], forzadas)
}

func (m *mundo) reintentarLaRetenida() {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "reintentar_retenida"})
	if m.srv.retenida != nil {
		m.intento(m.srv.retenida.visitaID, nil)
	}
}

func (m *mundo) matarProceso() {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "matar"})
	m.tel.matarAntesDeMarcar = true
}

func (m *mundo) liberarRetenida(sigue bool) {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "liberar", Si: sigue})
	if id, ok := m.srv.resolverRetenida(sigue); ok {
		m.evento(evFalla, id, "retenida_resuelta sigue="+btoa(sigue))
	}
	m.observar()
}

// borrarArchivo es la falla "el archivo desaparece después del commit", por
// fuera del servidor. Solo sobre visitas que el teléfono NO ha confirmado:
// después de confirmar el teléfono ya no tiene la foto y nada puede
// reponerla, así que un borrado externo ahí no es un defecto del código.
func (m *mundo) borrarArchivo(cual int) {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "borrar_archivo", N: cual})
	type cand struct{ visita, key string }
	var cs []cand
	for _, id := range m.tel.orden {
		if m.tel.salida[id].estado() == "confirmada" {
			continue
		}
		for _, k := range m.srv.clavesDeFotos(id) {
			cs = append(cs, cand{id, k})
		}
	}
	if len(cs) == 0 {
		return
	}
	c := cs[cual%len(cs)]
	m.srv.borrar(c.key)
	m.evento(evFalla, c.visita, "archivo_borrado")
	m.observar()
}

// reconciliarPendientes modela el reconciliador de pendientes por by-ids
// (VisitsReconcileWorker → RoomPendingVisitsStore.markSynced → VisitDao, que
// retiene la visita con una foto sin SUBIDA_EN).
func (m *mundo) reconciliarPendientes() {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "reconciliar_pendientes"})
	ids := m.tel.pendientes()
	if len(ids) == 0 {
		return
	}
	existentes, ok := m.byIDs(ids)
	if !ok {
		return
	}
	for _, id := range ids {
		v := m.tel.salida[id]
		if slices.Contains(existentes, id) && len(v.pendientes()) == 0 {
			m.marcar(v, Confirmada, nil)
		}
	}
}

// reconciliacionInversa modela la Tarea 13: las entregadas
// (VisitDao.entregadasDesde: GUARDADO = 1 y RESGUARDADA_EN nulo, plan
// línea 1108) se preguntan a by-ids; una tanda fallida no decide; la que falta
// vuelve a pendiente.
func (m *mundo) reconciliacionInversa() {
	m.guion.Acciones = append(m.guion.Acciones, Accion{Nombre: "reconciliacion_inversa"})
	var ids []string
	for _, id := range m.tel.orden {
		if v := m.tel.salida[id]; v.Guardado && v.ResguardadaEn == nil {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		return
	}
	existentes, ok := m.byIDs(ids)
	if !ok {
		return
	}
	for _, id := range ids {
		v := m.tel.salida[id]
		switch {
		case !slices.Contains(existentes, id):
			v.Guardado, v.ConfirmadaEn, v.ResguardadaEn = false, nil, nil
			m.evento(evDevuelta, id, "")
		case v.ConfirmadaEn == nil && len(v.pendientes()) == 0:
			m.marcar(v, Confirmada, nil)
		}
	}
}

func (m *mundo) byIDs(ids []string) ([]string, bool) {
	if m.pasaFalla(ByIDsFalla) {
		m.evento(evFalla, "", ByIDsFalla.String())
		return nil, false
	}
	return m.srv.ByIDs(ids)
}

// ─── Un intento del worker v3 ──────────────────────────────────────────────

func (m *mundo) pasaFalla(f Falla) bool {
	if m.forzarActivas {
		m.red.pasa(f) // consume igual
		_, ok := m.forzadas[f]
		return ok
	}
	return m.red.pasa(f)
}

func (m *mundo) forzar(fallas []string) {
	m.forzadas = map[Falla]string{}
	m.forzarActivas = fallas != nil
	for _, s := range fallas {
		nombre, arg, _ := strings.Cut(s, ":")
		if nombre == "ninguna" {
			continue
		}
		for f := range numFallas {
			if f.String() == nombre {
				m.forzadas[f] = arg
			}
		}
	}
}

func (m *mundo) sortearServidor() FallasServidor {
	var f FallasServidor
	if m.pasaFalla(Retener) {
		f.RetenerEn = puntoAntesDeTx
		arg := m.forzadas[Retener]
		donde, destino, _ := strings.Cut(arg, ":")
		if donde == "en_tx" || (!m.forzarActivas && m.red.entero(2) == 1) {
			f.RetenerEn = puntoEnTx
		}
		if donde == "tras_commit" {
			f.RetenerEn = puntoTrasCommit
		}
		switch destino {
		case "cancela":
			f.Destino = new(bool)
		case "sigue":
			sigue := true
			f.Destino = &sigue
		}
	}
	switch {
	case m.pasaFalla(CommitFallido):
		f.Commit = commitFallido
	case m.pasaFalla(CommitAmbiguo):
		f.Commit = commitAmbiguo
		if m.forzadas[CommitAmbiguo] == "tardio" {
			f.Commit = commitTardio
		}
	}
	f.BorrarTrasCommit = m.pasaFalla(ArchivoTrasCommit)
	if m.pasaFalla(StoreFalla) {
		f.StoreFallaEn = 1
	}
	f.CapturaFalla = m.pasaFalla(CapturaFalla)
	f.CortarSubida = m.pasaFalla(CortarSubida)
	return f
}

// destinoRetenida sortea si la retenida sigue (confirma) o se cancela (su
// cliente se fue). Un guion puede fijarlo con "retener:<punto>:cancela|sigue"
// (FallasServidor.Destino), y entonces el sorteo se ignora.
func (m *mundo) destinoRetenida() bool { return m.red.entero(2) == 0 }

// enviar hace pasar el POST por la red. io=true: el teléfono no recibió nada.
func (m *mundo) enviar(v *VisitaLocal, viajan []string) (Respuesta, bool) {
	req := m.peticion(v, viajan)
	perder := m.pasaFalla(PerderPeticion)
	proxy := m.pasaFalla(Proxy200Ajeno)
	caido := m.pasaFalla(Status503)
	fs := m.sortearServidor()
	duplicar := m.pasaFalla(Duplicar)
	perderResp := m.pasaFalla(PerderRespuesta)
	truncar := m.pasaFalla(Cuerpo200Truncado)
	verCorte := m.red.entero(2) == 0
	// Sin fotos no hay transacción, ni blob, ni archivo que borrar: esas
	// fallas no aplican y no se anotan. Una sola retenida a la vez.
	if len(viajan) == 0 {
		fs.RetenerEn, fs.BorrarTrasCommit, fs.StoreFallaEn = puntoNinguno, false, 0
	}
	if m.srv.retenida != nil {
		fs.RetenerEn = puntoNinguno
	}
	if m.reflejarProximo {
		m.reflejarProximo = false
		m.evento(evFalla, v.ID, "proxy_refleja_peticion")
		return Respuesta{Status: http.StatusOK, Eco: pstr(v.ID)}, false
	}
	switch {
	case perder:
		m.evento(evFalla, v.ID, PerderPeticion.String())
		return Respuesta{}, true
	case proxy:
		m.evento(evFalla, v.ID, Proxy200Ajeno.String())
		return Respuesta{Status: http.StatusOK, Eco: pstr(m.nuevoUUID())}, false
	case caido:
		m.evento(evFalla, v.ID, Status503.String())
		return Respuesta{Status: http.StatusServiceUnavailable}, false
	}
	for _, s := range nombresServidor(fs) {
		m.evento(evFalla, v.ID, s)
	}
	r := m.srv.Post(req, fs, m.destinoRetenida)
	m.notarResueltas()
	if duplicar && !r.retenida {
		m.evento(evFalla, v.ID, Duplicar.String())
		r = m.srv.Post(req, FallasServidor{}, m.destinoRetenida)
		m.notarResueltas()
	}
	m.observar()
	switch {
	case r.retenida:
		return Respuesta{}, true
	case perderResp:
		m.evento(evFalla, v.ID, PerderRespuesta.String())
		return Respuesta{}, true
	case fs.CortarSubida && !verCorte:
		return Respuesta{}, true
	}
	resp := r.resp
	if truncar && resp.Status >= 200 && resp.Status < 300 {
		m.evento(evFalla, v.ID, Cuerpo200Truncado.String())
		resp.Eco = nil
	}
	return resp, false
}

func (m *mundo) notarResueltas() {
	for _, r := range m.srv.resueltas {
		m.evento(evFalla, r.visitaID, "retenida_resuelta_por_candado sigue="+btoa(r.sigue))
	}
	m.srv.resueltas = nil
}

func nombresServidor(f FallasServidor) []string {
	var out []string
	if f.RetenerEn != puntoNinguno {
		out = append(out, Retener.String()+":"+f.RetenerEn.String())
	}
	switch f.Commit {
	case commitFallido:
		out = append(out, CommitFallido.String())
	case commitAmbiguo:
		out = append(out, CommitAmbiguo.String())
	case commitTardio:
		out = append(out, CommitAmbiguo.String()+":tardio")
	case commitNormal:
	}
	if f.BorrarTrasCommit {
		out = append(out, ArchivoTrasCommit.String())
	}
	if f.StoreFallaEn > 0 {
		out = append(out, StoreFalla.String())
	}
	if f.CapturaFalla {
		out = append(out, CapturaFalla.String())
	}
	if f.CortarSubida {
		out = append(out, CortarSubida.String())
	}
	return out
}

func (m *mundo) getExistencia(id string) *ResultadoGet {
	switch {
	case m.pasaFalla(GetPerdido):
		m.evento(evFalla, id, GetPerdido.String())
		m.evento(evGet, id, "http=-")
		return get(nil, nil)
	case m.pasaFalla(Get503):
		m.evento(evFalla, id, Get503.String())
		m.evento(evGet, id, "http=503")
		return get(pint(http.StatusServiceUnavailable), nil)
	}
	g := m.srv.Get(id)
	out := &ResultadoGet{Codigo: g.Codigo}
	imgs := "-"
	if g.HayCuerpo {
		out.Visita = vis(g.ID, g.ImagenIDs)
		if g.ImagenIDs != nil {
			imgs = strings.Join(g.ImagenIDs, ",")
		}
	}
	m.evento(evGet, id, "http="+strconv.Itoa(*g.Codigo)+" imagen_ids="+imgs)
	return out
}

// intento replica el worker v3 real (msp-app-kt 06f2d937,
// PendingVisitsWorker.enviarV3/tras2xx/trasError), con la opción A. Sin tope
// de intentos: REINTENTA no tiene fin (spec §4.2-4).
//
//   - Lee las pendientes UNA vez al empezar; viajan las que tienen archivo.
//   - 2xx con eco: decide salidaTras2xx con las fotos que VIAJARON; al
//     confirmar estampa solo esas (una omitida sin archivo se queda pendiente
//     y no bloquea).
//   - 2xx sin eco o error: decide la existencia con TODAS las pendientes leídas.
//   - Una marca que afecta 0 filas reintenta (confirmarTrasSubida/resguardar);
//     en el modelo no ocurre: la visita no se borra ni se marca por otro lado
//     durante el intento.
func (m *mundo) intento(id string, forzadas []string) {
	v := m.tel.salida[id]
	if v.estado() != "pendiente" {
		return // ya entregada o resguardada: no se vuelve a mandar
	}
	m.forzar(forzadas)
	defer m.forzar(nil)
	v.Intentos++
	pend := v.pendientes()
	viajan := v.viajan(pend)
	m.evento(evEnvio, id, "intento="+strconv.Itoa(v.Intentos)+" multipart="+btoa(len(viajan) > 0))
	resp, io := m.enviar(v, viajan)
	if io {
		m.evento(evRespuesta, id, "io")
	} else {
		eco := "-"
		if resp.Eco != nil {
			eco = *resp.Eco
		}
		m.evento(evRespuesta, id, "http="+strconv.Itoa(resp.Status)+" eco="+eco+" cabecera="+btoa(resp.Cabecera != ""))
	}
	if m.tel.fotoTardiaProxima {
		m.tel.fotoTardiaProxima = false
		m.evento(evFalla, id, "foto_tardia")
		m.insertarFoto(v, true)
	}
	if m.tel.defectoH1 {
		m.decidirH1(v, resp, io)
		return
	}
	if io {
		return // red: REINTENTA, sin GET (Tarea 11)
	}
	var s SalidaDeEnvio
	estampar := pend
	if resp.Status >= 200 && resp.Status <= 299 {
		s, estampar = m.tras2xx(v, resp, pend, viajan)
	} else {
		s = m.verificarYDecidir(v, pend, resp.Status, resp.Cabecera != "")
	}
	if m.tel.matarAntesDeMarcar {
		m.tel.matarAntesDeMarcar = false
		m.evento(evFalla, id, "proceso_muerto_antes_de_marcar")
		return
	}
	if s == Confirmada && m.tel.releerAntesDeConfirmar && v.fotoFuera(pend) {
		m.evento(evFalla, id, "relectura_foto_nueva")
		return // REINTENTA: apareció una foto que este envío no llevó (apareceFotoNueva)
	}
	if s == Confirmada && m.tel.fotoTardiaTrasRelectura {
		m.tel.fotoTardiaTrasRelectura = false
		m.evento(evFalla, id, "foto_tardia_tras_relectura")
		m.insertarFoto(v, true)
	}
	if s == Confirmada && m.tel.marcaCondicional && v.fotoFuera(pend) {
		// UPDATE ... WHERE NOT EXISTS (pendiente fuera de pend): 0 filas,
		// REINTENTA. Las que viajaron NO se estampan: el teléfono conserva su
		// archivo mientras la visita no se confirme. estamparAntesDeLaMarca
		// (solo control) las estampa antes del UPDATE, como hoy markUploaded
		// antes de confirmarTrasSubida, y la simulación se pone roja
		// (E-VIS-027, nota 2026-10-17).
		if m.tel.estamparAntesDeLaMarca {
			for _, f := range estampar {
				v.Fotos[f].Subida, v.Fotos[f].Archivo = true, false
			}
		}
		m.evento(evFalla, id, "marca_condicional_sin_filas")
		return
	}
	m.marcar(v, s, estampar)
}

// tras2xx es PendingVisitsWorker.tras2xx: decide con las fotos que viajaron
// y, al confirmar, estampa solo esas. Sin eco del mismo id decide la
// existencia con todas las pendientes.
func (m *mundo) tras2xx(v *VisitaLocal, resp Respuesta, pend, viajan []string) (SalidaDeEnvio, []string) {
	ecoBueno := resp.Eco != nil && *resp.Eco == v.ID
	if m.tel.sinOpcionA {
		return salidaTras2xx(v.ID, resp.Eco, nil, nil), viajan
	}
	var g *ResultadoGet
	if ecoBueno && len(viajan) > 0 {
		g = m.getExistencia(v.ID)
	}
	if s := salidaTras2xx(v.ID, resp.Eco, viajan, g); s != Reintenta || ecoBueno {
		return s, viajan
	}
	return m.verificarYDecidir(v, pend, http.StatusOK, false), pend
}

func (m *mundo) verificarYDecidir(v *VisitaLocal, pend []string, codigo int, cab bool) SalidaDeEnvio {
	g := m.getExistencia(v.ID)
	return salidaTrasError(existenciaCompleta(v.ID, g.Visita, pend, g.Codigo), codigo, cab)
}

// marcar aplica la salida. estampar son las fotos a las que se pone
// SUBIDA_EN (y cuyo archivo local se borra) al confirmar.
func (m *mundo) marcar(v *VisitaLocal, s SalidaDeEnvio, estampar []string) {
	m.ahora = m.ahora.Add(time.Minute)
	t := m.ahora
	switch s {
	case Confirmada:
		v.Guardado, v.ConfirmadaEn = true, &t
		for _, f := range estampar {
			v.Fotos[f].Subida, v.Fotos[f].Archivo = true, false
		}
		m.evento(evConfirmada, v.ID, "estampadas="+strings.Join(slices.Sorted(slices.Values(estampar)), ","))
	case Resguardada:
		v.Guardado, v.ResguardadaEn = true, &t
		m.evento(evResguardo, v.ID, "")
	case Reintenta:
	}
}

// decidirH1 es VisitUploadClassifier (E-VIS-001): marca sin prueba.
func (m *mundo) decidirH1(v *VisitaLocal, r Respuesta, io bool) {
	switch {
	case io:
	case r.Status >= 200 && r.Status <= 299:
		m.marcar(v, Confirmada, nil)
	case r.Status == 401 || r.Status == 408 || r.Status == 425 || r.Status == 429:
	case r.Status >= 500 && v.Intentos < 10:
	case r.Status >= 400:
		m.marcar(v, Resguardada, nil)
	}
}

// ─── El cuerpo ─────────────────────────────────────────────────────────────

func (m *mundo) peticion(v *VisitaLocal, viajan []string) Peticion {
	tipo := "No se encontraba"
	if v.Rechazable {
		tipo = "Visita inventada" // fuera del catálogo: 422 visita_tipo_invalido real
	}
	datos := `{"id":"` + v.ID + `","cliente_id":11486,"cobrador_id":42,"cobrador":"Ramírez García, Jorge (SIM_VISITAS_T16)",` +
		`"forma_cobro_id":87327,"lat":19.432608,"lng":-99.133209,"nota":"María salió, vuelve mañana",` +
		`"tipo_visita":"` + tipo + `","zona_cliente_id":7,"fecha":"` + m.fecha.Format(time.RFC3339) + `"}`
	pend := viajan
	if len(pend) == 0 {
		return Peticion{VisitaID: v.ID, Cuerpo: []byte(datos), ContentType: "application/json", Peso: v.Peso}
	}
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("datos", datos)
	for i, f := range pend {
		hd := make(textproto.MIMEHeader)
		hd.Set("Content-Disposition", `form-data; name="imagen"; filename="foto.jpg"`)
		hd.Set("Content-Type", "image/jpeg")
		part, _ := mw.CreatePart(hd)
		_, _ = part.Write([]byte("\xff\xd8\xff\xe0JFIF-" + f))
		_ = mw.WriteField("id_"+strconv.Itoa(i), f)
	}
	_ = mw.Close()
	return Peticion{VisitaID: v.ID, Cuerpo: buf.Bytes(), ContentType: mw.FormDataContentType(), Peso: v.Peso}
}

// ─── Cierre ────────────────────────────────────────────────────────────────

func (m *mundo) finales() []Evento {
	out := slices.Clone(m.h)
	p := m.paso
	for _, id := range m.tel.orden {
		p++
		out = append(out, Evento{Paso: p, Tipo: evFinal, VisitaID: id, Detalle: m.tel.salida[id].estado()})
	}
	return out
}

// verificar corre Verificar sobre lo que va del historial más los finales de
// hoy. Un mundo sin ningún evento todavía no tiene nada que verificar (Verificar
// rechaza el historial vacío, que en disco sería un archivo roto).
func (m *mundo) verificar() error {
	if len(m.h) == 0 {
		return nil
	}
	return VerificarEstricto(m.finales())
}

// repararRedYDrenar quita todas las fallas, suelta la retenida y deja que el
// worker corra hasta que nada cambie.
func (m *mundo) repararRedYDrenar() {
	m.red.perfecta = true
	m.tel.matarAntesDeMarcar = false
	if m.srv.retenida != nil {
		m.liberarRetenida(m.destinoRetenida())
	}
	for range 4 {
		for _, id := range m.tel.pendientes() {
			m.intento(id, nil)
		}
	}
	m.reconciliacionInversa()
}

var (
	errPendienteTrasDrenar = &simError{"liveness"}
	errSemilla             = &simError{"semilla"}
)

// verificarFinal exige I1–I3 e I3-foto y, con la red reparada, que no quede pendiente
// ninguna visita salvo las que el servidor no puede guardar ni rechazar con
// custodia (413 _to_capture: el teléfono la conserva para siempre, a propósito).
func (m *mundo) verificarFinal() error {
	if err := m.verificar(); err != nil {
		return err
	}
	for _, id := range m.tel.pendientes() {
		if m.tel.salida[id].Peso != pesoIncapturable {
			return fmt.Errorf("%w: %s sigue pendiente con la red reparada (intentos=%d)", errPendienteTrasDrenar, id, m.tel.salida[id].Intentos)
		}
	}
	return nil
}

func (m *mundo) aplicar(a Accion) {
	switch a.Nombre {
	case "capturar":
		m.capturar(a.Si, peso(a.N), a.M, a.K)
	case "agregar_foto":
		m.agregarFoto(a.N, a.Si)
	case "foto_tardia":
		m.fotoTardia()
	case "foto_tardia_tras_relectura":
		m.fotoTardiaTrasRelectura()
	case "perder_foto_local":
		m.perderFotoLocal(a.N)
	case "intentar":
		m.intentarUna(a.N, a.Fallas)
	case "matar":
		m.matarProceso()
	case "reintentar_retenida":
		m.reintentarLaRetenida()
	case "liberar":
		m.liberarRetenida(a.Si)
	case "borrar_archivo":
		m.borrarArchivo(a.N)
	case "reconciliar_pendientes":
		m.reconciliarPendientes()
	case "reconciliacion_inversa":
		m.reconciliacionInversa()
	case "proxy_refleja":
		m.guion.Acciones = append(m.guion.Acciones, a)
		m.reflejarProximo = true
	}
}

// ─── rapid: máquina de estados ─────────────────────────────────────────────

type maquina struct{ m *mundo }

func (q *maquina) Capturar(t *rapid.T) {
	p := peso(rapid.IntRange(0, 2).Draw(t, "peso"))
	if rapid.IntRange(0, 5).Draw(t, "peso_raro") != 0 {
		p = pesoNormal
	}
	sin := 0
	if rapid.IntRange(0, 5).Draw(t, "con_foto_sin_archivo") == 0 {
		sin = 1
	}
	q.m.capturar(rapid.IntRange(0, 4).Draw(t, "rechazable") == 0, p, rapid.IntRange(0, 2).Draw(t, "fotos"), sin)
}

func (q *maquina) Intentar(t *rapid.T) { q.m.intentarUna(rapid.IntRange(0, 1000).Draw(t, "cual"), nil) }

func (q *maquina) Intentar2(t *rapid.T) {
	q.m.intentarUna(rapid.IntRange(0, 1000).Draw(t, "cual"), nil) // doble peso a intentar
}

// ReintentarLaRetenida manda otra vez la visita cuya petición quedó retenida:
// es el teléfono que reintenta tras el timeout mientras el servidor sigue con
// la primera (H11, E-VIS-004). Sin esta acción el orden (c) casi no sale.
func (q *maquina) ReintentarLaRetenida(*rapid.T) {
	if q.m.srv.retenida == nil {
		return
	}
	q.m.reintentarLaRetenida()
}

func (q *maquina) ReconciliarPendientes(*rapid.T) { q.m.reconciliarPendientes() }

// AgregarFoto inserta una foto (con o sin archivo) en una visita pendiente
// entre intentos.
// FotoTardia y FotoTardiaTrasRelectura arman la carrera de la foto tardía
// para el próximo intento, en las dos ventanas (E-VIS-027).
func (q *maquina) FotoTardia(*rapid.T)              { q.m.fotoTardia() }
func (q *maquina) FotoTardiaTrasRelectura(*rapid.T) { q.m.fotoTardiaTrasRelectura() }

func (q *maquina) PerderFotoLocal(t *rapid.T) {
	q.m.perderFotoLocal(rapid.IntRange(0, 1000).Draw(t, "cual"))
}

func (q *maquina) AgregarFoto(t *rapid.T) {
	q.m.agregarFoto(rapid.IntRange(0, 1000).Draw(t, "cual"), rapid.IntRange(0, 3).Draw(t, "sin_archivo") != 0)
}
func (q *maquina) ReconciliacionInversa(*rapid.T) { q.m.reconciliacionInversa() }
func (q *maquina) MatarProceso(*rapid.T)          { q.m.matarProceso() }
func (q *maquina) LiberarRetenida(t *rapid.T)     { q.m.liberarRetenida(rapid.Bool().Draw(t, "sigue")) }

func (q *maquina) BorrarArchivo(t *rapid.T) {
	q.m.borrarArchivo(rapid.IntRange(0, 1000).Draw(t, "cual"))
}

func (q *maquina) Check(t *rapid.T) {
	if err := q.m.verificar(); err != nil {
		q.m.congelar(t, err)
		t.Fatal(err)
	}
}

// congelar escribe el guion que falló en SIM_CONGELAR (si está definida) para
// copiarlo a testdata/semillas/. rapid corre el caso mínimo al final, así que
// el archivo termina con el guion reducido.
func (m *mundo) congelar(t *rapid.T, err error) {
	t.Logf("guion que falla: %s\nhistorial:\n%s", m.guionJSON(), volcar(m.finales()))
	if ruta := os.Getenv("SIM_CONGELAR"); ruta != "" {
		g := m.guion
		g.Nombre = "fallo"
		g.Por = err.Error()
		if b, err := json.MarshalIndent(g, "", "  "); err == nil {
			_ = os.WriteFile(ruta, b, 0o600)
		}
	}
}

func (m *mundo) guionJSON() string {
	b, err := json.Marshal(m.guion)
	if err != nil {
		return err.Error()
	}
	return string(b)
}

func probDe(t *rapid.T) [numFallas]float64 {
	var p [numFallas]float64
	for f := range numFallas {
		p[f] = float64(rapid.IntRange(0, 30).Draw(t, "prob_"+f.String())) / 100
	}
	return p
}

// opcionesMundo permite a los controles positivos activar un defecto.
type opcionesMundo struct {
	defectoH1, sinOpcionA, cabeceraConCuerpoCortado bool
	// sinRelectura y sinMarcaCondicional apagan las dos defensas contra la
	// foto tardía (Telefono.releerAntesDeConfirmar y marcaCondicional): solo
	// para controles positivos.
	sinRelectura, sinMarcaCondicional bool
	// estamparAntes estampa (y borra) las fotos que viajaron antes del UPDATE
	// condicional aunque este dé 0 filas (Telefono.estamparAntesDeLaMarca).
	estamparAntes bool
}

func (o opcionesMundo) aplicar(m *mundo) {
	m.tel.defectoH1 = o.defectoH1
	m.tel.sinOpcionA = o.sinOpcionA
	m.srv.cabeceraConCuerpoCortado = o.cabeceraConCuerpoCortado
	m.tel.releerAntesDeConfirmar = !o.sinRelectura
	m.tel.marcaCondicional = !o.sinMarcaCondicional
	m.tel.estamparAntesDeLaMarca = o.estamparAntes
}

// cobertura cuenta qué fallas y salidas alcanzó la simulación. Es el control
// positivo de la propia simulación: una corrida verde que nunca retuvo una
// petición ni confirmó una visita con fotos no prueba nada.
type cobertura struct {
	mu sync.Mutex
	n  map[string]int
}

func (c *cobertura) anotar(h []Evento) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.n == nil {
		c.n = map[string]int{}
	}
	conFotos := map[string]bool{}
	sinArchivo := map[string]bool{}
	enDisco := map[string]int{}
	for _, e := range h {
		switch e.Tipo {
		case evServidor:
			n := len(lista(campos(e.Detalle)["fotos"]))
			if prev, ok := enDisco[e.VisitaID]; ok && n > prev && strings.HasPrefix(e.Detalle, "filas=1") {
				c.n["servidor:foto_puesta_en_fila_existente"]++
			}
			if strings.HasPrefix(e.Detalle, "filas=1") {
				enDisco[e.VisitaID] = n
			}
		case evFalla:
			nombre, _, _ := strings.Cut(e.Detalle, " ")
			nombre, _, _ = strings.Cut(nombre, ":")
			c.n["falla:"+nombre]++
			if strings.HasPrefix(e.Detalle, "retenida_resuelta sigue=") {
				c.n["falla:"+e.Detalle]++
			}
		case evCaptura:
			conFotos[e.VisitaID] = len(lista(campos(e.Detalle)["fotos"])) > 0
			sinArchivo[e.VisitaID] = len(lista(campos(e.Detalle)["sin_archivo"])) > 0
		case evFotoAgregada:
			c.n["foto_agregada"]++
		case evConfirmada:
			c.n["salida:confirmada"]++
			if conFotos[e.VisitaID] {
				c.n["salida:confirmada_con_fotos"]++
			}
			if sinArchivo[e.VisitaID] {
				c.n["salida:confirmada_con_foto_sin_archivo"]++
			}
		case evResguardo:
			c.n["salida:resguardada"]++
		case evDevuelta:
			c.n["salida:devuelta"]++
		case evRespuesta:
			c.n["respuesta:"+strings.Fields(e.Detalle)[0]]++
		}
	}
}

func (c *cobertura) exigir(t *testing.T, claves []string) {
	t.Helper()
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range claves {
		if c.n[k] == 0 {
			t.Errorf("cobertura: la simulación nunca alcanzó %q", k)
		}
	}
	t.Logf("cobertura: %v", c.n)
}

func propiedad(o opcionesMundo) func(*rapid.T) {
	return func(t *rapid.T) {
		semilla := rapid.Uint64().Draw(t, "semilla")
		m := nuevoMundo(semilla, probDe(t))
		o.aplicar(m)
		t.Repeat(rapid.StateMachineActions(&maquina{m}))
		m.repararRedYDrenar()
		if err := m.verificarFinal(); err != nil {
			m.congelar(t, err)
			t.Fatal(err)
		}
		guardarHistorial(t, m)
	}
}

func guardarHistorial(t interface{ Logf(string, ...any) }, m *mundo) {
	dir := os.Getenv("SIM_HISTORIAL_DIR")
	if dir == "" || len(m.h) == 0 {
		return
	}
	sum := sha256.Sum256([]byte(m.guionJSON()))
	ruta := filepath.Join(dir, "go-"+hex.EncodeToString(sum[:8])+".jsonl")
	if err := escribirJSONL(ruta, m.finales()); err != nil {
		t.Logf("no se escribió el historial: %v", err)
	}
}

// TestSim_EnvioDeVisitas es la simulación (spec §8.1) con rapid
// (StateMachineActions): capturas, intentos con fallas, reconciliaciones,
// procesos muertos, retenidas y archivos que desaparecen, con I1–I3 e I3-foto
// verificados después de CADA acción, y al final la red reparada y la
// exigencia de que nada quede pendiente sin razón. Es la parte exploradora:
// su semilla cambia en cada corrida. Lo que tiene que salir siempre igual
// (cobertura y controles positivos) va en pruebas deterministas aparte.
//
// Run: go test ./internal/visitas/sim/ -run TestSim_EnvioDeVisitas -race -rapid.checks=2000.
func TestSim_EnvioDeVisitas(t *testing.T) {
	t.Parallel()
	rapid.Check(t, propiedad(opcionesMundo{}))
}

// guionAleatorio arma un guion determinista a partir de la semilla, sin
// rapid: las mismas semillas dan siempre las mismas corridas, también con
// -short. fallas son las que se sortean; retener habilita las acciones de la
// petición retenida.
func guionAleatorio(semilla uint64, pasos int, fallas []Falla, retener bool) Guion {
	r := rand.New(rand.NewPCG(semilla, 77))
	// perder_foto_local sale de su propio RNG y se intercala: las acciones que
	// sortea r son las mismas que antes de agregarla.
	rp := rand.New(rand.NewPCG(semilla, 2027))
	// Igual para las dos ventanas de la foto tardía.
	rt := rand.New(rand.NewPCG(semilla, 2028))
	g := Guion{Nombre: "aleatorio-" + strconv.FormatUint(semilla, 10), Semilla: semilla, Prob: map[string]float64{}}
	for _, f := range fallas {
		g.Prob[f.String()] = float64(r.IntN(25)) / 100
	}
	for range pasos {
		var a Accion
		switch k := r.IntN(12); {
		case k < 3:
			a = Accion{Nombre: "capturar", Si: r.IntN(5) == 0, M: r.IntN(3)}
			if r.IntN(8) == 0 {
				a.N = 1 + r.IntN(2)
			}
			if r.IntN(6) == 0 {
				a.K = 1
			}
		case k < 7:
			a = Accion{Nombre: "intentar", N: r.IntN(1000)}
		case k == 7:
			a = Accion{Nombre: "borrar_archivo", N: r.IntN(1000)}
		case k == 8 && r.IntN(2) == 0:
			a = Accion{Nombre: "matar"}
		case k == 8:
			a = Accion{Nombre: "agregar_foto", N: r.IntN(1000), Si: r.IntN(4) != 0}
		case k == 9 && retener:
			a = Accion{Nombre: "reintentar_retenida"}
		case k == 10 && retener:
			a = Accion{Nombre: "liberar", Si: r.IntN(2) == 0}
		default:
			a = Accion{Nombre: []string{"reconciliar_pendientes", "reconciliacion_inversa"}[r.IntN(2)]}
		}
		g.Acciones = append(g.Acciones, a)
		if rp.IntN(12) == 0 {
			g.Acciones = append(g.Acciones, Accion{Nombre: "perder_foto_local", N: rp.IntN(1000)})
		}
		switch rt.IntN(30) {
		case 0:
			g.Acciones = append(g.Acciones, Accion{Nombre: "foto_tardia"})
		case 1:
			g.Acciones = append(g.Acciones, Accion{Nombre: "foto_tardia_tras_relectura"})
		}
	}
	return g
}

func todasLasFallas() []Falla {
	out := make([]Falla, 0, numFallas)
	for f := range numFallas {
		out = append(out, f)
	}
	return out
}

// TestSim_Cobertura corre 400 guiones deterministas con todas las fallas,
// verifica I1–I3 e I3-foto en cada paso y exige que la simulación haya alcanzado cada
// falla y cada salida. Es el control positivo de la simulación misma: una
// corrida verde que nunca retuvo una petición no prueba nada sobre H11.
func TestSim_Cobertura(t *testing.T) {
	t.Parallel()
	cob := &cobertura{}
	for semilla := uint64(1); semilla <= 400; semilla++ {
		g := guionAleatorio(semilla, 40, todasLasFallas(), true)
		m, err := correrGuion(g, opcionesMundo{}, nuevoMundo)
		if err != nil {
			t.Fatalf("%s: %v\nhistorial:\n%s", g.Nombre, err, volcar(m.finales()))
		}
		cob.anotar(m.h)
	}
	req := []string{
		"salida:confirmada", "salida:confirmada_con_fotos", "salida:resguardada",
		"respuesta:io", "falla:retenida_resuelta sigue=0", "falla:retenida_resuelta sigue=1",
		"falla:retenida_resuelta_por_candado", "falla:proceso_muerto_antes_de_marcar", "falla:archivo_borrado",
		"servidor:foto_puesta_en_fila_existente", "salida:confirmada_con_foto_sin_archivo", "foto_agregada",
		"falla:" + fallaFotoSinArchivo,
		"falla:relectura_foto_nueva", "falla:marca_condicional_sin_filas",
	}
	for f := range numFallas {
		req = append(req, "falla:"+f.String())
	}
	cob.exigir(t, req)
}

// ─── Controles positivos: la simulación DEBE ponerse roja ──────────────────

// rojoEn corre guiones deterministas con un defecto activado y exige que
// alguno rompa el invariante quiere. Determinista: no depende de -short ni de
// la semilla de rapid.
func rojoEn(t *testing.T, o opcionesMundo, quiere string) {
	t.Helper()
	for semilla := uint64(1); semilla <= 400; semilla++ {
		g := guionAleatorio(semilla, 40, todasLasFallas(), true)
		if _, err := correrGuion(g, o, nuevoMundo); err != nil {
			if !strings.Contains(err.Error(), quiere) {
				t.Fatalf("control positivo: %s falló por otra razón (quería %s): %v", g.Nombre, quiere, err)
			}
			t.Logf("rojo como debe en %s: %v", g.Nombre, err)
			return
		}
	}
	t.Fatalf("control positivo: 400 guiones no encontraron %s", quiere)
}

// TestSim_ControlPositivo_DefectoH1EsCazado: con el clasificador de hoy
// (E-VIS-001) la simulación encuentra una visita marcada sin prueba.
func TestSim_ControlPositivo_DefectoH1EsCazado(t *testing.T) {
	t.Parallel()
	rojoEn(t, opcionesMundo{defectoH1: true}, "I3")
}

// TestSim_ControlPositivo_SinOpcionAEsCazado: sin la opción A, un 2xx con eco
// confirma una visita cuyo archivo ya no está (E-VIS-022).
func TestSim_ControlPositivo_SinOpcionAEsCazado(t *testing.T) {
	t.Parallel()
	rojoEn(t, opcionesMundo{sinOpcionA: true}, "I3-foto")
}

// TestSim_ControlPositivo_CabeceraConCuerpoCortadoEsCazada: con la cabecera
// sobre una fila cortada (antes de E-VIS-024) se resguarda algo que la
// oficina no puede reconstruir.
func TestSim_ControlPositivo_CabeceraConCuerpoCortadoEsCazada(t *testing.T) {
	t.Parallel()
	rojoEn(t, opcionesMundo{cabeceraConCuerpoCortado: true}, "I3")
}

// ─── Semillas congeladas ───────────────────────────────────────────────────

func cargarGuiones(t *testing.T) []Guion {
	t.Helper()
	rutas, err := filepath.Glob(filepath.Join("testdata", "semillas", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rutas) == 0 {
		t.Fatal("no hay semillas congeladas en testdata/semillas")
	}
	out := make([]Guion, 0, len(rutas))
	for _, r := range rutas {
		b, err := os.ReadFile(filepath.Clean(r))
		if err != nil {
			t.Fatal(err)
		}
		var g Guion
		if err := json.Unmarshal(b, &g); err != nil {
			t.Fatalf("%s: %v", r, err)
		}
		if g.Nombre == "" {
			g.Nombre = filepath.Base(r)
		}
		out = append(out, g)
	}
	return out
}

func probDeGuion(g Guion) [numFallas]float64 {
	var p [numFallas]float64
	for f := range numFallas {
		p[f] = g.Prob[f.String()]
	}
	return p
}

func correrGuion(g Guion, o opcionesMundo, nuevo func(uint64, [numFallas]float64) *mundo) (*mundo, error) {
	m := nuevo(g.Semilla, probDeGuion(g))
	o.aplicar(m)
	for _, a := range g.Acciones {
		m.aplicar(a)
		if err := m.verificar(); err != nil {
			return m, err
		}
	}
	if g.PendientesAntesDeDrenar != nil && len(m.tel.pendientes()) != *g.PendientesAntesDeDrenar {
		return m, fmt.Errorf("%w: pendientes antes de drenar=%d, se esperaban %d", errSemilla, len(m.tel.pendientes()), *g.PendientesAntesDeDrenar)
	}
	m.repararRedYDrenar()
	return m, m.verificarFinal()
}

// TestSim_SemillasCongeladas re-ejecuta cada guion de testdata/semillas: el
// catálogo de fallas a mano (una semilla por falla, spec §8.1) y los
// contraejemplos que la simulación encontró contra mutaciones dirigidas.
func TestSim_SemillasCongeladas(t *testing.T) {
	t.Parallel()
	for _, g := range cargarGuiones(t) {
		m, err := correrGuion(g, opcionesMundo{}, nuevoMundo)
		if err != nil {
			t.Errorf("%s: %v\nhistorial:\n%s", g.Nombre, err, volcar(m.finales()))
			continue
		}
		if falta := faltantes(m.finales(), g.Exige); len(falta) > 0 {
			t.Errorf("%s: la semilla no ejerció %q\nhistorial:\n%s", g.Nombre, falta, volcar(m.finales()))
		}
		if os.Getenv("SIM_VOLCAR") == "1" {
			t.Logf("%s:\n%s", g.Nombre, volcar(m.finales()))
		}
		guardarHistorial(t, m)
	}
}

func faltantes(h []Evento, exige []string) []string {
	var out []string
	for _, x := range exige {
		visto := false
		for _, e := range h {
			if strings.Contains(e.Tipo+" "+e.Detalle, x) {
				visto = true
				break
			}
		}
		if !visto {
			out = append(out, x)
		}
	}
	return out
}

func volcar(h []Evento) string {
	var b strings.Builder
	for _, e := range h {
		_, _ = fmt.Fprintf(&b, "%4d %-18s %.8s %s\n", e.Paso, e.Tipo, e.VisitaID, e.Detalle)
	}
	return b.String()
}

// TestSim_ControlPositivo_SinTopeConDefectoH1 corre la semilla de 30 intentos
// con 503 con el clasificador de hoy: en el intento 10 marca sin prueba
// (E-VIS-001), y la semilla tiene que ponerse roja. Es el control positivo de
// "reintentos sin tope".
func TestSim_ControlPositivo_SinTopeConDefectoH1(t *testing.T) {
	t.Parallel()
	for _, g := range cargarGuiones(t) {
		if g.Nombre != "falla-status-503-sin-tope" {
			continue
		}
		if _, err := correrGuion(g, opcionesMundo{}, nuevoMundo); err != nil {
			t.Fatalf("sin defecto la semilla debe pasar: %v", err)
		}
		_, err := correrGuion(g, opcionesMundo{defectoH1: true}, nuevoMundo)
		if err == nil || !strings.Contains(err.Error(), "I3") {
			t.Fatalf("con el defecto H1 la semilla debía fallar por I3; salió %v", err)
		}
		t.Logf("rojo como debe: %v", err)
		return
	}
	t.Fatal("no está la semilla falla-status-503-sin-tope")
}

// TestSim_EVIS027_CommitAmbiguoConservaElArchivoYConfirma fija lo que pasa
// cuando el COMMIT confirma pero el cliente de Firebird recibe error (commit
// ambiguo). Antes de T4b (eaceb92) el servicio trataba el error como fallo y
// su cleanupBlobs borraba el archivo de una fila YA confirmada: el GET no
// listaba la foto (E-VIS-022) y, con resguardo, la visita quedaba en la
// bandeja con la fila sin archivo. Con T4b el error posterior a un closure
// exitoso es un commit incierto y el archivo que la fila nombra se conserva:
// el GET lo lista y el teléfono confirma. E-VIS-027.
func TestSim_EVIS027_CommitAmbiguoConservaElArchivoYConfirma(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(27, [numFallas]float64{})
	id := m.capturar(false, pesoNormal, 1, 0)
	m.intentarUna(0, []string{CommitAmbiguo.String()})
	if err := m.verificar(); err != nil {
		t.Fatal(err)
	}
	fila, fotos := m.srv.estadoDe(id)
	v := m.tel.salida[id]
	t.Logf("E-VIS-027 commit ambiguo: fila=%v fotosEnDisco=%d estado=%s bandeja=%d", fila, len(fotos), v.estado(), len(m.srv.bandeja.filas))
	if !fila || len(fotos) != 1 {
		t.Fatalf("se esperaba la fila confirmada CON su archivo; fila=%v fotos=%v", fila, fotos)
	}
	if v.estado() != "confirmada" {
		t.Fatalf("se esperaba confirmada por el GET; estado=%s", v.estado())
	}

	// Control: sin resguardo, el reenvío sigue confirmando.
	m2 := nuevoMundo(27, [numFallas]float64{})
	id2 := m2.capturar(false, pesoNormal, 1, 0)
	m2.intentarUna(0, []string{CommitAmbiguo.String(), CapturaFalla.String()})
	m2.intentarUna(0, []string{"ninguna"})
	fila2, fotos2 := m2.srv.estadoDe(id2)
	if err := m2.verificar(); err != nil || m2.tel.salida[id2].estado() != "confirmada" || !fila2 || len(fotos2) != 1 {
		t.Fatalf("sin resguardo debía confirmar con la foto: err=%v estado=%s fotos=%v", err, m2.tel.salida[id2].estado(), fotos2)
	}
}

// TestSim_ControlPositivo_FotoTardiaSinDefensasEsCazada corre la semilla
// congelada foto-tardia-antes-de-la-marca (la foto entra después de leer las
// pendientes y antes de la relectura). Con el worker real (relectura de
// msp-app-kt 52625e4d y marca condicional) queda verde: lo comprueba
// TestSim_SemillasCongeladas. Aquí: sin relectura la cierra todavía la marca
// condicional; sin las dos DEBE romper I3-foto, como 06f2d937 (E-VIS-027).
func TestSim_ControlPositivo_FotoTardiaSinDefensasEsCazada(t *testing.T) {
	t.Parallel()
	var g Guion
	encontrado := false
	for _, c := range cargarGuiones(t) {
		if c.Nombre == "foto-tardia-antes-de-la-marca" {
			g = c
			encontrado = true
		}
	}
	if !encontrado {
		t.Fatal("no está la semilla foto-tardia-antes-de-la-marca en testdata/semillas")
	}
	m, err := correrGuion(g, opcionesMundo{sinRelectura: true}, nuevoMundo)
	if err != nil {
		t.Fatalf("sin relectura la marca condicional debe cerrarla: %v\n%s", err, volcar(m.finales()))
	}
	if falta := faltantes(m.finales(), []string{"falla marca_condicional_sin_filas"}); len(falta) > 0 {
		t.Fatalf("sin relectura la marca condicional no actuó:\n%s", volcar(m.finales()))
	}
	m, err = correrGuion(g, opcionesMundo{sinRelectura: true, sinMarcaCondicional: true}, nuevoMundo)
	var ei *InvarianteError
	if err == nil || !asInv(err, &ei) || ei.Inv != "I3-foto" {
		t.Fatalf("sin relectura ni marca condicional debe romper I3-foto; salió %v\n%s", err, volcar(m.finales()))
	}
	t.Logf("rojo como debe: %v", err)
}

// TestSim_EVIS027_FotoTardiaTrasRelecturaLaCierraLaMarcaCondicional: la foto
// entra entre la relectura y el UPDATE. La relectura ya pasó; solo el UPDATE
// condicional (WHERE NOT EXISTS una pendiente fuera de las conocidas) evita
// confirmar sin ella. Con la marca condicional: no confirma en ese intento,
// la foto viaja en el siguiente y la visita se confirma completa. Sin ella:
// I3-foto.
func TestSim_EVIS027_FotoTardiaTrasRelecturaLaCierraLaMarcaCondicional(t *testing.T) {
	t.Parallel()
	g := Guion{Nombre: "foto-tardia-tras-relectura", Semilla: 2002, Acciones: []Accion{
		{Nombre: "capturar", M: 1},
		{Nombre: "foto_tardia_tras_relectura"},
		{Nombre: "intentar", Fallas: []string{"ninguna"}},
	}}
	m, err := correrGuion(g, opcionesMundo{}, nuevoMundo)
	if err != nil {
		t.Fatalf("con la marca condicional debe quedar verde: %v\n%s", err, volcar(m.finales()))
	}
	if falta := faltantes(m.finales(), []string{"falla foto_tardia_tras_relectura", "falla marca_condicional_sin_filas", "envio intento=2 multipart=1", "marca_confirmada"}); len(falta) > 0 {
		t.Fatalf("no ejerció %v:\n%s", falta, volcar(m.finales()))
	}
	for _, id := range m.tel.orden {
		if v := m.tel.salida[id]; v.estado() != "confirmada" || len(v.pendientes()) != 0 {
			t.Fatalf("se esperaba confirmada sin pendientes: %s %v", v.estado(), v.pendientes())
		}
	}
	m, err = correrGuion(g, opcionesMundo{sinMarcaCondicional: true}, nuevoMundo)
	var ei *InvarianteError
	if err == nil || !asInv(err, &ei) || ei.Inv != "I3-foto" {
		t.Fatalf("sin la marca condicional debe romper I3-foto; salió %v\n%s", err, volcar(m.finales()))
	}
	t.Logf("rojo como debe sin la condición: %v", err)
}

// TestSim_ControlPositivo_EstamparAntesDeLaMarcaCondicionalEsCazado corre la
// semilla congelada foto-tardia-tras-relectura-servidor-pierde-archivo (el
// contraejemplo que rapid encontró el 2026-10-17): la marca condicional da 0
// filas por una foto tardía, la visita sigue pendiente, y el servidor pierde
// después el archivo de la que sí viajó. Si el teléfono estampó y borró esa
// foto antes del UPDATE, ya no la puede reenviar y el siguiente envío
// confirma sin ella: I3-foto. Estampando solo cuando el UPDATE confirma, el
// reenvío la repara y queda verde (TestSim_SemillasCongeladas).
func TestSim_ControlPositivo_EstamparAntesDeLaMarcaCondicionalEsCazado(t *testing.T) {
	t.Parallel()
	for _, g := range cargarGuiones(t) {
		if g.Nombre != "foto-tardia-tras-relectura-servidor-pierde-archivo" {
			continue
		}
		m, err := correrGuion(g, opcionesMundo{estamparAntes: true}, nuevoMundo)
		var ei *InvarianteError
		if err == nil || !asInv(err, &ei) || ei.Inv != "I3-foto" {
			t.Fatalf("estampando antes del UPDATE debe romper I3-foto; salió %v\n%s", err, volcar(m.finales()))
		}
		t.Logf("rojo como debe: %v", err)
		return
	}
	t.Fatal("no está la semilla foto-tardia-tras-relectura-servidor-pierde-archivo")
}

// guionFotoQueViajoYPierdeSuArchivo: una foto con archivo viaja, el servidor
// pierde su archivo tras el commit (la opción A no confirma: el GET no la
// lista), el teléfono pierde el archivo local y el reenvío ya no la lleva. El
// 2xx con eco confirma con lo que viajó (nada), como el worker real.
func guionFotoQueViajoYPierdeSuArchivo(m *mundo) string {
	id := m.capturar(false, pesoNormal, 1, 0)
	m.intentarUna(0, []string{ArchivoTrasCommit.String()})
	m.perderFotoLocal(0)
	m.intentarUna(0, []string{"ninguna"})
	return id
}

// TestSim_EVIS027_FotoQuePierdeSuArchivoTrasViajarNoSeCuentaComoPerdidaPorElEnvio
// fija la exención de la nota del 2026-10-17 de E-VIS-027. La foto viajó en el
// primer intento y no quedó; después el TELÉFONO pierde el archivo (fuera del
// envío) y el worker real la omite (ComprobantesDeLaVisita.kt:84-89) y
// confirma con lo que viajó (PendingVisitsWorker.tras2xx, 06f2d937). La foto
// SÍ se pierde, pero no por el envío: el verificador ya no la cuenta. Con el
// verificador de 9aac4ad (que exige toda foto que tuvo archivo) este mismo
// historial es I3-foto: es el control positivo de que el caso se ve.
func TestSim_EVIS027_FotoQuePierdeSuArchivoTrasViajarNoSeCuentaComoPerdidaPorElEnvio(t *testing.T) {
	t.Parallel()
	m := nuevoMundo(27, [numFallas]float64{})
	id := guionFotoQueViajoYPierdeSuArchivo(m)
	if err := m.verificar(); err != nil {
		t.Fatalf("E-VIS-027: la pérdida local no debe contar como pérdida del envío: %v\n%s", err, volcar(m.finales()))
	}
	v := m.tel.salida[id]
	fila, enDisco := m.srv.estadoDe(id)
	if v.estado() != "confirmada" || !fila || len(enDisco) != 0 || len(v.pendientes()) != 1 {
		t.Fatalf("se esperaba confirmada con la foto pendiente y fuera del servidor: estado=%s fila=%v disco=%v pend=%v", v.estado(), fila, enDisco, v.pendientes())
	}
	if falta := faltantes(m.finales(), []string{fallaFotoSinArchivo, "falla " + ArchivoTrasCommit.String(), "envio intento=2 multipart=0"}); len(falta) > 0 {
		t.Fatalf("el guion no ejerció %v:\n%s", falta, volcar(m.finales()))
	}
}

// TestSim_EVIS027_ControlPositivo_FotoQueViajaEnElEnvioQueConfirmaYNoQuedaSeCaza:
// la exención no tapa a la foto CON archivo que viaja en el envío que
// confirma. Una foto pierde su archivo local, la otra viaja; el servidor
// pierde el archivo de la que viajó y el teléfono sin la opción A confirma
// con el eco. Debe salir I3-foto; sin la falla del servidor, verde.
func TestSim_EVIS027_ControlPositivo_FotoQueViajaEnElEnvioQueConfirmaYNoQuedaSeCaza(t *testing.T) {
	t.Parallel()
	correr := func(fallas []string) (*mundo, error) {
		m := nuevoMundo(27, [numFallas]float64{})
		opcionesMundo{sinOpcionA: true}.aplicar(m)
		m.capturar(false, pesoNormal, 2, 0)
		m.perderFotoLocal(0)
		m.intentarUna(0, fallas)
		return m, m.verificar()
	}
	if m, err := correr([]string{"ninguna"}); err != nil {
		t.Fatalf("sin la falla el guion debe pasar: %v\n%s", err, volcar(m.finales()))
	}
	m, err := correr([]string{ArchivoTrasCommit.String()})
	var ei *InvarianteError
	if err == nil || !asInv(err, &ei) || ei.Inv != "I3-foto" {
		t.Fatalf("la foto que viajó y no quedó debe ser I3-foto; salió %v\n%s", err, volcar(m.finales()))
	}
	t.Logf("rojo como debe: %v", err)
}
