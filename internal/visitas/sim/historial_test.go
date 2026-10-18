package sim

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// Evento es una línea del historial. El mismo formato JSON lo escribe la
// simulación Kotlin (Tarea 17): {"paso":1,"tipo":"captura","visita_id":"…","detalle":"…"}.
//
// Tipos y su detalle (pares clave=valor separados por espacio):
//
//	captura            fotos=a,b,c sin_archivo=c   (filas de foto; sin_archivo: sin archivo local)
//	foto_agregada      foto=x archivo=0|1     (foto insertada en una visita ya capturada)
//	falla              foto_sin_archivo_local foto=x   (la foto perdió su archivo local)
//	marca_confirmada   estampadas=a,b         (fotos que la marca estampó y borró; obligatorio en VerificarEstricto)
//	envio              intento=n multipart=0|1
//	respuesta          http=201 eco=<id>|- cabecera=0|1   o   io
//	get                http=200|- id=… imagen_ids=a,b|-
//	servidor           filas=0|1 fotos=a,b    (fotos con fila Y archivo en disco, tras cada cambio)
//	bandeja            http=422 entera=0|1 cabecera=0|1
//	falla              <nombre de la falla>
//	marca_confirmada / marca_resguardada / devuelta
//	final              pendiente|confirmada|resguardada
type Evento struct {
	Paso     int    `json:"paso"`
	Tipo     string `json:"tipo"`
	VisitaID string `json:"visita_id"`
	Detalle  string `json:"detalle"`
}

const (
	evCaptura      = "captura"
	evFotoAgregada = "foto_agregada"
	evEnvio        = "envio"
	evRespuesta    = "respuesta"
	evGet          = "get"
	evServidor     = "servidor"
	evBandeja      = "bandeja"
	evFalla        = "falla"
	evConfirmada   = "marca_confirmada"
	evResguardo    = "marca_resguardada"
	evDevuelta     = "devuelta"
	evFinal        = "final"
)

// fallaFotoSinArchivo es el detalle de un evento falla: el teléfono perdió el
// archivo local de una foto ya capturada y sin SUBIDA_EN (perder_foto_local,
// E-VIS-027 nota 2026-10-17). Detalle completo: "foto_sin_archivo_local foto=<id>".
const fallaFotoSinArchivo = "foto_sin_archivo_local"

// campos lee "a=1 b=x,y" a un mapa.
func campos(detalle string) map[string]string {
	out := map[string]string{}
	for _, par := range strings.Fields(detalle) {
		k, v, _ := strings.Cut(par, "=")
		out[k] = v
	}
	return out
}

func lista(v string) []string {
	if v == "" || v == "-" {
		return nil
	}
	return strings.Split(v, ",")
}

// InvarianteError es el error de Verificar; Inv dice cuál (I1, I2, I3, I3-foto).
type InvarianteError struct {
	Inv     string
	Paso    int
	Visita  string
	Mensaje string
}

func (e *InvarianteError) Error() string {
	return fmt.Sprintf("%s (paso %d, visita %s): %s", e.Inv, e.Paso, e.Visita, e.Mensaje)
}

type vistaVisita struct {
	fotos         []string // fotos con archivo local en algún momento: las que el servidor debe tener
	filas         int
	enDisco       []string
	bandejaEntera bool
	estado        string // pendiente | confirmada | resguardada
	finalVisto    bool
	// deuda: fotos con archivo agregadas DESPUÉS de confirmar (E-APP-079).
	// Se cobran al final: la visita tiene que haber vuelto a pendiente
	// (barrido de la reconciliación inversa) o la foto llegado al servidor.
	deuda []string
}

func (v *vistaVisita) completaEnServidor() bool {
	if v.filas < 1 {
		return false
	}
	for _, f := range v.fotos {
		if !slices.Contains(v.enDisco, f) {
			return false
		}
	}
	return true
}

// Verificar comprueba los invariantes sobre un historial, sin mirar nada más
// que el historial (spec §8.6: verificador fuera de línea):
//
//   - formato: el historial no está vacío y Paso es estrictamente creciente;
//   - I1 (spec §2.3): toda visita capturada tiene un evento final y termina
//     pendiente en el teléfono, completa en el servidor (fila y cada foto con
//     archivo) o con una fila ENTERA en la bandeja;
//   - I2: una captura aparece una sola vez y el servidor nunca informa dos
//     filas. En la simulación Go esto último no se puede alcanzar (estadoDe
//     devuelve un bool y no se modela "una captura con dos UUID"): solo
//     protege los historiales de Kotlin (Tarea 17);
//   - I3: una marca_confirmada exige que, en ese paso, el servidor tenga la
//     visita completa; una marca_resguardada, una fila entera en la bandeja;
//   - I3-foto (pedido del dueño): nunca CONFIRMADA en el teléfono con una foto
//     que tuvo archivo local y que el servidor no tiene en disco. Se mira en la
//     marca, en cada cambio posterior del servidor mientras siga confirmada, y
//     en el final si quedó una foto con archivo agregada después de confirmar
//     que nunca se mandó (deuda, E-APP-079: el barrido de la inversa la cobra). Una foto sin
//     archivo local (sin_archivo) no cuenta: el worker real la omite y no
//     bloquea la confirmación (msp-app-kt 06f2d937, tras2xx), y ningún reenvío
//     podría entregarla. Tampoco la que pierde su archivo antes de la marca
//     (falla foto_sin_archivo_local), salvo que la marca la estampe
//     (estampadas=): estampada = borrada del teléfono, y se exige siempre;
//
// NO se modelan: el I4 del spec (sync, digest y by-ids idénticos), I5–I10, ni
// la parte "con sus campos de compromiso" del I3 del spec (P2).
//
// La firma difiere de la del plan (mapas aparte): el estado del servidor y de
// la bandeja viaja en el propio historial (eventos servidor y bandeja), para
// que el historial de Kotlin se verifique igual sin compartir memoria.
func Verificar(h []Evento) error { return verificar(h, false) }

// VerificarEstricto es Verificar exigiendo `estampadas=` en CADA
// marca_confirmada (E-APP-076, pedido de los revisores de la Tarea 17). Es
// la regla para todo historial que escribe una simulación: la Go y la Kotlin
// lo emiten siempre. Sin la exigencia, una falla foto_sin_archivo_local
// seguida de una marca que no dice qué estampó eximiría a una foto que el
// teléfono sí estampó y borró. Los historiales hechos a mano de este archivo
// se verifican con Verificar.
func VerificarEstricto(h []Evento) error { return verificar(h, true) }

func verificar(h []Evento, exigirEstampadas bool) error {
	vs := map[string]*vistaVisita{}
	orden := []string{}
	get := func(e Evento) (*vistaVisita, error) {
		v, ok := vs[e.VisitaID]
		if !ok {
			return nil, &InvarianteError{"I2", e.Paso, e.VisitaID, "evento " + e.Tipo + " de una visita nunca capturada"}
		}
		return v, nil
	}
	if len(h) == 0 {
		return &InvarianteError{"formato", 0, "", "historial vacío"}
	}
	pasoAnterior := 0
	for i, e := range h {
		if i > 0 && e.Paso <= pasoAnterior {
			return &InvarianteError{"formato", e.Paso, e.VisitaID, fmt.Sprintf("paso %d después de %d: los pasos deben crecer", e.Paso, pasoAnterior)}
		}
		pasoAnterior = e.Paso
		c := campos(e.Detalle)
		switch e.Tipo {
		case evCaptura:
			if _, ok := vs[e.VisitaID]; ok {
				return &InvarianteError{"I2", e.Paso, e.VisitaID, "capturada dos veces"}
			}
			var conArchivo []string
			sin := lista(c["sin_archivo"])
			for _, f := range lista(c["fotos"]) {
				if !slices.Contains(sin, f) {
					conArchivo = append(conArchivo, f)
				}
			}
			vs[e.VisitaID] = &vistaVisita{fotos: conArchivo, estado: "pendiente"}
			orden = append(orden, e.VisitaID)
		case evFotoAgregada:
			v, err := get(e)
			if err != nil {
				return err
			}
			if c["archivo"] != "1" {
				continue
			}
			// E-APP-079: ya no es violación en el acto; es deuda que se cobra
			// en el evento final (ver evFinal).
			if v.estado == "confirmada" {
				v.deuda = append(v.deuda, c["foto"])
				continue
			}
			v.fotos = append(v.fotos, c["foto"])
		case evServidor:
			v, err := get(e)
			if err != nil {
				return err
			}
			v.filas, _ = strconv.Atoi(c["filas"])
			v.enDisco = lista(c["fotos"])
			if v.filas > 1 {
				return &InvarianteError{"I2", e.Paso, e.VisitaID, "el servidor tiene la visita más de una vez"}
			}
			if v.estado == "confirmada" && !v.completaEnServidor() {
				return &InvarianteError{"I3-foto", e.Paso, e.VisitaID, "confirmada en el teléfono y el servidor ya no la tiene completa: " + e.Detalle}
			}
		case evBandeja:
			v, err := get(e)
			if err != nil {
				return err
			}
			if c["entera"] == "1" {
				v.bandejaEntera = true
			}
		case evConfirmada:
			v, err := get(e)
			if err != nil {
				return err
			}
			if _, dice := c["estampadas"]; exigirEstampadas && !dice {
				return &InvarianteError{"formato", e.Paso, e.VisitaID, "marca_confirmada sin estampadas=: no se sabe qué fotos borró el teléfono"}
			}
			if v.filas < 1 {
				return &InvarianteError{"I3", e.Paso, e.VisitaID, "confirmada sin estar en el servidor"}
			}
			// Una foto estampada se borró del teléfono: el servidor tiene que
			// tenerla aunque haya perdido antes su archivo local.
			for _, f := range lista(c["estampadas"]) {
				if !slices.Contains(v.fotos, f) {
					v.fotos = append(v.fotos, f)
				}
			}
			if !v.completaEnServidor() {
				return &InvarianteError{"I3-foto", e.Paso, e.VisitaID, fmt.Sprintf("confirmada con fotos %v y en disco solo %v", v.fotos, v.enDisco)}
			}
			v.deuda = slices.DeleteFunc(v.deuda, func(f string) bool { return slices.Contains(v.fotos, f) })
			v.estado = "confirmada"
		case evResguardo:
			v, err := get(e)
			if err != nil {
				return err
			}
			if !v.bandejaEntera {
				return &InvarianteError{"I3", e.Paso, e.VisitaID, "resguardada sin una fila entera en la bandeja"}
			}
			v.estado = "resguardada"
		case evDevuelta:
			v, err := get(e)
			if err != nil {
				return err
			}
			v.estado = "pendiente"
			// Una fila de bandeja anterior ya no prueba nada: resguardar otra
			// vez exige una bandeja nueva (R4 del revisor, E-APP-079).
			v.bandejaEntera = false
			// La deuda vuelve a ser una foto pendiente normal: el reenvío la exige.
			for _, f := range v.deuda {
				if !slices.Contains(v.fotos, f) {
					v.fotos = append(v.fotos, f)
				}
			}
			v.deuda = nil
		case evFinal:
			v, err := get(e)
			if err != nil {
				return err
			}
			v.finalVisto = true
			if e.Detalle != v.estado {
				return &InvarianteError{"I3", e.Paso, e.VisitaID, "estado final " + e.Detalle + " no sale de las marcas (" + v.estado + ")"}
			}
			if v.estado == "confirmada" && len(v.deuda) > 0 {
				return &InvarianteError{"I3-foto", e.Paso, e.VisitaID, fmt.Sprintf("foto con archivo agregada después de confirmar y nunca enviada: %v", v.deuda)}
			}
			if e.Detalle == "pendiente" || v.bandejaEntera || v.completaEnServidor() {
				continue
			}
			return &InvarianteError{"I1", e.Paso, e.VisitaID, "no está pendiente, ni completa en el servidor, ni entera en la bandeja"}
		case evFalla:
			nombre, _, _ := strings.Cut(e.Detalle, " ")
			if nombre != fallaFotoSinArchivo {
				continue
			}
			v, err := get(e)
			if err != nil {
				return err
			}
			// E-VIS-027 (nota 2026-10-17): la foto que pierde su archivo local
			// antes de la marca deja de exigirse, como la capturada sin archivo:
			// el envío ya no puede llevarla y no la borró. Después de confirmar
			// no cambia nada: lo exigido en la marca se sigue exigiendo.
			if v.estado != "confirmada" {
				v.fotos = slices.DeleteFunc(v.fotos, func(f string) bool { return f == c["foto"] })
			}
			// Una deuda que pierde su archivo ya no la puede mandar nadie.
			v.deuda = slices.DeleteFunc(v.deuda, func(f string) bool { return f == c["foto"] })
		case evEnvio, evRespuesta, evGet:
		default:
			return &InvarianteError{"formato", e.Paso, e.VisitaID, "tipo desconocido " + strconv.Quote(e.Tipo)}
		}
	}
	for _, id := range orden {
		if !vs[id].finalVisto {
			return &InvarianteError{"I1", 0, id, "capturada y sin estado final"}
		}
	}
	return nil
}

// ─── Historial en disco (JSONL) ────────────────────────────────────────────

func escribirJSONL(ruta string, h []Evento) error {
	f, err := os.Create(ruta)
	if err != nil {
		return err
	}
	w := bufio.NewWriter(f)
	enc := json.NewEncoder(w)
	for _, e := range h {
		if err := enc.Encode(e); err != nil {
			_ = f.Close()
			return err
		}
	}
	if err := w.Flush(); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

func leerJSONL(ruta string) ([]Evento, error) {
	f, err := os.Open(ruta)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Evento
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	for sc.Scan() {
		if strings.TrimSpace(sc.Text()) == "" {
			continue
		}
		var e Evento
		if err := json.Unmarshal(sc.Bytes(), &e); err != nil {
			return nil, fmt.Errorf("%s: %w", ruta, err)
		}
		out = append(out, e)
	}
	return out, sc.Err()
}

// ─── Pruebas del verificador: control positivo ─────────────────────────────

// historialesMalos son historiales armados a mano que DEBEN poner rojo al
// verificador, cada uno con el invariante que rompe. Sin esto, un verificador
// que devuelve nil siempre pasaría todas las simulaciones.
var historialesMalos = []struct {
	nombre string
	inv    string
	h      []Evento
}{
	{"confirmada sin servidor", "I3", []Evento{
		{1, evCaptura, "a", "fotos="}, {2, evConfirmada, "a", ""},
	}},
	{"confirmada antes de que el servidor la tenga", "I3", []Evento{
		{1, evCaptura, "a", "fotos="}, {2, evConfirmada, "a", ""}, {3, evServidor, "a", "filas=1 fotos="},
	}},
	{"resguardada sin bandeja (defecto H1, E-VIS-001)", "I3", []Evento{
		{1, evCaptura, "a", "fotos="}, {2, evRespuesta, "a", "http=422 eco=- cabecera=0"}, {3, evResguardo, "a", ""},
	}},
	{"resguardada con la fila cortada (E-VIS-024)", "I3", []Evento{
		{1, evCaptura, "a", "fotos="}, {2, evBandeja, "a", "http=400 entera=0 cabecera=1"}, {3, evResguardo, "a", ""},
	}},
	// Con I3 e I3-foto en cada marca y cada cambio del servidor, una visita que
	// termina perdida se caza antes de su evento final: aquí, en la marca.
	{"visita perdida: ni pendiente, ni servidor, ni bandeja", "I3", []Evento{
		{1, evCaptura, "a", "fotos="}, {2, evConfirmada, "a", ""}, {3, evFinal, "a", "confirmada"},
	}},
	{"capturada sin estado final", "I1", []Evento{
		{1, evCaptura, "a", "fotos="}, {2, evCaptura, "b", "fotos="}, {3, evFinal, "a", "pendiente"},
	}},
	{"historial vacío", "formato", []Evento{}},
	{"captura sin ningún final", "I1", []Evento{
		{1, evCaptura, "a", "fotos="},
	}},
	{"pasos desordenados", "formato", []Evento{
		{2, evCaptura, "a", "fotos="}, {1, evFinal, "a", "pendiente"},
	}},
	{"pasos repetidos", "formato", []Evento{
		{1, evCaptura, "a", "fotos="}, {1, evFinal, "a", "pendiente"},
	}},
	{"capturada dos veces", "I2", []Evento{
		{1, evCaptura, "a", "fotos="}, {2, evCaptura, "a", "fotos="},
	}},
	{"dos filas en el servidor", "I2", []Evento{
		{1, evCaptura, "a", "fotos="}, {2, evServidor, "a", "filas=2 fotos="},
	}},
	{"confirmada con una foto sin archivo (E-VIS-022)", "I3-foto", []Evento{
		{1, evCaptura, "a", "fotos=f1,f2"}, {2, evServidor, "a", "filas=1 fotos=f1"}, {3, evConfirmada, "a", ""},
	}},
	{"el archivo desaparece después de confirmar (H11, E-VIS-004)", "I3-foto", []Evento{
		{1, evCaptura, "a", "fotos=f1"},
		{2, evServidor, "a", "filas=1 fotos=f1"},
		{3, evConfirmada, "a", ""},
		{4, evServidor, "a", "filas=1 fotos="},
	}},
	{"foto tardía: se confirma sin la foto agregada antes de la marca", "I3-foto", []Evento{
		{1, evCaptura, "a", "fotos=f1 sin_archivo="},
		{2, evServidor, "a", "filas=1 fotos=f1"},
		{3, evFotoAgregada, "a", "foto=f2 archivo=1"},
		{4, evConfirmada, "a", ""},
	}},
	{"foto con archivo agregada a una visita confirmada", "I3-foto", []Evento{
		{1, evCaptura, "a", "fotos= sin_archivo="},
		{2, evServidor, "a", "filas=1 fotos="},
		{3, evConfirmada, "a", ""},
		{4, evFotoAgregada, "a", "foto=f9 archivo=1"},
		// E-APP-079: la deuda se cobra en el final, no en el acto.
		{5, evFinal, "a", "confirmada"},
	}},
	{"devuelta y resguardada con una bandeja vieja (R4 del revisor, E-APP-079)", "I3", []Evento{
		{1, evCaptura, "a", "fotos= sin_archivo="},
		{2, evBandeja, "a", "http=422 entera=1 cabecera=1"},
		{3, evServidor, "a", "filas=1 fotos="},
		{4, evConfirmada, "a", "estampadas="},
		{5, evFotoAgregada, "a", "foto=f9 archivo=1"},
		{6, evDevuelta, "a", ""},
		{7, evResguardo, "a", ""},
		{8, evFinal, "a", "resguardada"},
	}},
	{"devuelta y confirmada otra vez sin la foto agregada tras confirmar (E-APP-079)", "I3-foto", []Evento{
		{1, evCaptura, "a", "fotos= sin_archivo="},
		{2, evServidor, "a", "filas=1 fotos="},
		{3, evConfirmada, "a", "estampadas="},
		{4, evFotoAgregada, "a", "foto=f9 archivo=1"},
		{5, evDevuelta, "a", ""},
		{6, evConfirmada, "a", "estampadas="},
	}},
	// Foto que pierde su archivo local DESPUÉS de capturada (perder_foto_local,
	// E-VIS-027 nota 2026-10-17): la exención no tapa a la que sí viajó, ni a
	// la que el teléfono estampó y borró, ni la pérdida después de confirmar.
	{"pierde archivo: la que viajó en el envío que confirma y no quedó", "I3-foto", []Evento{
		{1, evCaptura, "a", "fotos=f1,f2 sin_archivo="},
		{2, evFalla, "a", fallaFotoSinArchivo + " foto=f2"},
		{3, evServidor, "a", "filas=1 fotos="},
		{4, evConfirmada, "a", "estampadas=f1"},
	}},
	{"pierde archivo: estampada y borrada sin estar en el servidor", "I3-foto", []Evento{
		{1, evCaptura, "a", "fotos=f1 sin_archivo="},
		{2, evFalla, "a", fallaFotoSinArchivo + " foto=f1"},
		{3, evServidor, "a", "filas=1 fotos="},
		{4, evConfirmada, "a", "estampadas=f1"},
	}},
	{"pierde archivo después de confirmar: no exime", "I3-foto", []Evento{
		{1, evCaptura, "a", "fotos=f1 sin_archivo="},
		{2, evServidor, "a", "filas=1 fotos=f1"},
		{3, evConfirmada, "a", "estampadas="},
		{4, evFalla, "a", fallaFotoSinArchivo + " foto=f1"},
		{5, evServidor, "a", "filas=1 fotos="},
	}},
	{"final que no sale de las marcas", "I3", []Evento{
		{1, evCaptura, "a", "fotos="}, {2, evServidor, "a", "filas=1 fotos="}, {3, evFinal, "a", "confirmada"},
	}},
}

var historialesBuenos = []struct {
	nombre string
	h      []Evento
}{
	{"confirmada con el servidor completo", []Evento{
		{1, evCaptura, "a", "fotos=f1"},
		{2, evServidor, "a", "filas=1 fotos=f1"},
		{3, evConfirmada, "a", ""},
		{4, evFinal, "a", "confirmada"},
	}},
	{"resguardada con fila entera", []Evento{
		{1, evCaptura, "a", "fotos="},
		{2, evBandeja, "a", "http=422 entera=1 cabecera=1"},
		{3, evResguardo, "a", ""},
		{4, evFinal, "a", "resguardada"},
	}},
	{"pendiente para siempre es legítimo (I1)", []Evento{
		{1, evCaptura, "a", "fotos=f1"}, {2, evFinal, "a", "pendiente"},
	}},
	{"devuelta a pendiente y luego confirmada", []Evento{
		{1, evCaptura, "a", "fotos="},
		{2, evServidor, "a", "filas=1 fotos="},
		{3, evConfirmada, "a", ""},
		{4, evDevuelta, "a", ""},
		{5, evServidor, "a", "filas=0 fotos="},
		{6, evFinal, "a", "pendiente"},
	}},
	{"una foto sin archivo local no bloquea la confirmación", []Evento{
		{1, evCaptura, "a", "fotos=f1,f2 sin_archivo=f2"},
		{2, evServidor, "a", "filas=1 fotos=f1"},
		{3, evConfirmada, "a", ""},
		{4, evFotoAgregada, "a", "foto=f3 archivo=0"},
		{5, evFinal, "a", "confirmada"},
	}},
	{"pierde archivo antes de la marca y sin estampar: no cuenta (E-VIS-027)", []Evento{
		{1, evCaptura, "a", "fotos=f1,f2 sin_archivo="},
		{2, evFalla, "a", fallaFotoSinArchivo + " foto=f2"},
		{3, evServidor, "a", "filas=1 fotos=f1"},
		{4, evConfirmada, "a", "estampadas=f1"},
		{5, evFinal, "a", "confirmada"},
	}},
	{"foto agregada tras confirmar, barrida y reenviada (E-APP-079)", []Evento{
		{1, evCaptura, "a", "fotos= sin_archivo="},
		{2, evServidor, "a", "filas=1 fotos="},
		{3, evConfirmada, "a", "estampadas="},
		{4, evFotoAgregada, "a", "foto=f9 archivo=1"},
		{5, evDevuelta, "a", ""},
		{6, evServidor, "a", "filas=1 fotos=f9"},
		{7, evConfirmada, "a", "estampadas=f9"},
		{8, evFinal, "a", "confirmada"},
	}},
	{"una foto de más en el servidor no estorba", []Evento{
		{1, evCaptura, "a", "fotos=f1"},
		{2, evServidor, "a", "filas=1 fotos=f0,f1"},
		{3, evConfirmada, "a", ""},
		{4, evFinal, "a", "confirmada"},
	}},
}

func TestVerificador_ControlPositivo(t *testing.T) {
	t.Parallel()
	for _, c := range historialesMalos {
		err := Verificar(c.h)
		var ei *InvarianteError
		if err == nil || !asInv(err, &ei) || ei.Inv != c.inv {
			t.Errorf("%s: se esperaba %s, salió %v", c.nombre, c.inv, err)
		}
	}
	for _, c := range historialesBuenos {
		if err := Verificar(c.h); err != nil {
			t.Errorf("%s: %v", c.nombre, err)
		}
	}
}

// historialEscondeEstampada: el teléfono pierde el archivo local de f1, la
// marca confirma SIN decir qué estampó y el servidor no tiene f1. Laxo pasa
// (la falla exime a f1); estricto debe fallar por formato (E-APP-076).
var historialEscondeEstampada = []Evento{
	{1, evCaptura, "a", "fotos=f1 sin_archivo="},
	{2, evFalla, "a", fallaFotoSinArchivo + " foto=f1"},
	{3, evServidor, "a", "filas=1 fotos="},
	{4, evConfirmada, "a", ""},
	{5, evFinal, "a", "confirmada"},
}

func TestVerificarEstricto_EAPP076_ExigeEstampadas(t *testing.T) {
	t.Parallel()
	if err := Verificar(historialEscondeEstampada); err != nil {
		t.Fatalf("laxo: el historial pasa (por eso se exige en los de disco): %v", err)
	}
	var ei *InvarianteError
	if err := VerificarEstricto(historialEscondeEstampada); err == nil || !asInv(err, &ei) || ei.Inv != "formato" {
		t.Fatalf("estricto: se esperaba formato, salió %v", err)
	}
	dicha := slices.Clone(historialEscondeEstampada)
	dicha[3].Detalle = "estampadas=f1"
	if err := VerificarEstricto(dicha); err == nil || !asInv(err, &ei) || ei.Inv != "I3-foto" {
		t.Fatalf("con estampadas=f1 se esperaba I3-foto, salió %v", err)
	}
	vacia := slices.Clone(historialEscondeEstampada)
	vacia[3].Detalle = "estampadas="
	if err := VerificarEstricto(vacia); err != nil {
		t.Fatalf("estampadas= vacío es válido: %v", err)
	}
}

func asInv(err error, out **InvarianteError) bool {
	ei, ok := err.(*InvarianteError) //nolint:errorlint // Verificar devuelve el tipo directo
	*out = ei
	return ok
}

// escribirControlesEnDisco deja en dir los historiales de control de
// TestVerificarHistorialesEnDisco: los malos hechos a mano, el control del
// modo estricto (pasa laxo, debe fallar estricto; E-APP-076) y los de las
// semillas congeladas.
func escribirControlesEnDisco(t *testing.T, dir string) {
	t.Helper()
	for i, c := range historialesMalos {
		if err := escribirJSONL(filepath.Join(dir, "malo-"+strconv.Itoa(i)+".jsonl"), c.h); err != nil {
			t.Fatal(err)
		}
	}
	if err := escribirJSONL(filepath.Join(dir, "estricto-esconde-estampada.jsonl"), historialEscondeEstampada); err != nil {
		t.Fatal(err)
	}
	for i, g := range cargarGuiones(t) {
		m, err := correrGuion(g, opcionesMundo{}, nuevoMundo)
		if err != nil {
			t.Fatalf("%s: %v", g.Nombre, err)
		}
		if err := escribirJSONL(filepath.Join(dir, "semilla-"+strconv.Itoa(i)+".jsonl"), m.finales()); err != nil {
			t.Fatal(err)
		}
	}
}

// TestVerificarHistorialesEnDisco aplica Verificar a cada .jsonl de
// SIM_HISTORIAL_DIR: los que escriben esta simulación (con la variable
// definida) y la Kotlin (Tarea 17), en el mismo formato.
//
// Sin la variable prueba el propio camino de disco con control positivo: en
// un directorio temporal escribe los historiales malos hechos a mano
// (malo-*.jsonl, deben fallar) y los de las semillas congeladas (deben pasar),
// y los vuelve a leer.
func TestVerificarHistorialesEnDisco(t *testing.T) {
	t.Parallel()
	dir := os.Getenv("SIM_HISTORIAL_DIR")
	controles := dir == ""
	if controles {
		dir = t.TempDir()
		escribirControlesEnDisco(t, dir)
	}
	rutas, err := filepath.Glob(filepath.Join(dir, "*.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if len(rutas) == 0 {
		t.Fatalf("no hay historiales en %s", dir)
	}
	malos, buenos := 0, 0
	for _, r := range rutas {
		h, err := leerJSONL(r)
		if err != nil {
			t.Fatal(err)
		}
		esMalo := controles && strings.HasPrefix(filepath.Base(r), "malo-")
		if controles && strings.HasPrefix(filepath.Base(r), "estricto-") {
			if VerificarEstricto(h) == nil {
				t.Errorf("%s: el control estricto debía fallar", r)
			}
			continue
		}
		// Los historiales de las simulaciones (Go y Kotlin) se verifican
		// ESTRICTOS; solo los malos hechos a mano, laxos (E-APP-076).
		if esMalo {
			err = Verificar(h)
		} else {
			err = VerificarEstricto(h)
		}
		switch {
		case esMalo && err == nil:
			t.Errorf("%s: el historial de control debía fallar", r)
		case esMalo:
			malos++
		case err != nil:
			t.Errorf("%s: %v", r, err)
		default:
			buenos++
		}
	}
	if controles && (malos != len(historialesMalos) || buenos == 0) {
		t.Fatalf("control positivo: malos que fallaron=%d de %d, buenos=%d", malos, len(historialesMalos), buenos)
	}
	t.Logf("historiales verificados=%d (malos que fallan como deben=%d, buenos=%d) en %s", len(rutas), malos, buenos, dir)
}
