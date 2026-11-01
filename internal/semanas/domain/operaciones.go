package domain

import (
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
)

// MigracionParams son los datos de la migración inicial (caso 4.34): una
// semana por usuario con ORIGEN=migracion e INICIO = FECHA_CARGA_INICIAL.
type MigracionParams struct {
	// EventoID debe ser EventoIDMigracion(uid, Valor) para que repetir la
	// migración no duplique nada. Si es uuid.Nil se calcula.
	EventoID uuid.UUID
	// Valor es el FECHA_CARGA_INICIAL actual del usuario.
	Valor time.Time
	// EscritoEn es el update_time del documento de Firestore del que sale el
	// valor. Opcional: si no es cero queda en la bitácora (DATOS).
	EscritoEn time.Time
	// Ahora es el reloj del servidor.
	Ahora time.Time
	// TopeFuturo es el margen sobre Ahora; 0 usa TopeFuturoPorDefecto.
	TopeFuturo time.Duration
}

// IncorporarMigracion crea la única semana de migración de un calendario vacío.
// Devuelve (nil, nil) si esa misma migración (mismo EventoID) ya estaba
// incorporada: es idempotente y no escribe nada. Un calendario que ya tiene
// otras semanas no se migra (ErrCalendarNotEmpty).
func (c *CalendarioDeSemanas) IncorporarMigracion(p MigracionParams) (*EventoDeSemana, error) {
	valor, ahora := p.Valor.UTC(), p.Ahora.UTC()
	id := p.EventoID
	if id == uuid.Nil {
		id = EventoIDMigracion(c.uid, valor)
	}
	if c.semanaPorEventoCreador(id) != nil {
		return nil, nil //nolint:nilnil // no-op idempotente documentado: nil = nada que registrar
	}
	if len(c.semanas) > 0 {
		return nil, ErrCalendarNotEmpty
	}
	if c.estadoUsuario != UsuarioActivo {
		return nil, ErrUserOnLeave
	}
	if valor.Before(InicioMinimo) {
		return nil, ErrExternalValueInvalid
	}
	if valor.After(ahora.Add(topeFuturo(p.TopeFuturo))) {
		return nil, ErrStartInFuture
	}
	w := c.clone()
	nueva := nuevaSemana(c.uid, valor, OrigenMigracion, ActorSistema, id, ahora, RevisionNinguna)
	w.semanas = append(w.semanas, nueva)
	w.semanaVigenteID = &nueva.id
	datos := datosDe("migracion", &datosExtra{EscritoEn: p.EscritoEn}, nueva)
	ev := eventoAplicado(c, eventoBase{
		id: id, tipo: TipoMigrada, canal: CanalSistema, actor: ActorSistema, ahora: ahora,
		huella: HuellaDe("migracion", c.uid, valor.Format(time.RFC3339Nano)), datos: datos,
	})
	ev.semanaID = &nueva.id
	ev.inicioDespues = &valor
	return c.confirmar(w, ev, ahora)
}

// ExternoParams describe una escritura directa a Firestore detectada por el
// vigilante del espejo (§3.7, caso 4.24).
type ExternoParams struct {
	EventoID uuid.UUID
	// Valor es el FECHA_CARGA_INICIAL que apareció en Firestore.
	Valor time.Time
	// EscritoEn es el update_time del documento en Firestore.
	EscritoEn time.Time
	// Ahora es el reloj del servidor (RECIBIDO_EN).
	Ahora time.Time
	// FueraDePolitica lo indica quien llama cuando el inicio además viola la
	// regla de días del teléfono. El dominio nunca rechaza por política.
	FueraDePolitica bool
	// PosiblePerdida marca que pudo haber una escritura intermedia perdida (4.25).
	PosiblePerdida bool
	// RechazarAnteriorAVigente aplica la lectura estricta de 4.48: un valor
	// anterior al inicio de la semana vigente (una escritura tardía de un
	// teléfono viejo) se rechaza como externa en vez de incorporarse como
	// "corregida" (4.24b literal). El valor por defecto (false) es 4.24b.
	RechazarAnteriorAVigente bool
	AppVersion               string
	DispositivoID            string
	Huella                   string
	TopeFuturo               time.Duration
}

// IncorporarInicioExterno clasifica e incorpora una escritura externa:
//
//	(a) valor posterior a la vigente y cercano a EscritoEn (±10 min): inicio
//	    nuevo, evento "iniciada";
//	(b) otro valor dentro del rango corregible de la vigente: "corregida";
//	(c) fuera de invariantes (futuro, basura, cruza la semana anterior, usuario
//	    de baja): "externa_rechazada", ESPEJO_DERIVA=1, ninguna semana cambia.
//
// Nunca se rechaza por la política de días. Devuelve (nil, nil) si el valor ya
// es el de la vigente o si el evento ya estaba incorporado (4.26, idempotencia).
// Un rechazo es un resultado esperado y se devuelve como evento, no como error.
func (c *CalendarioDeSemanas) IncorporarInicioExterno(p ExternoParams) (*EventoDeSemana, error) {
	if p.EventoID == uuid.Nil {
		return nil, ErrEventIDRequired
	}
	valor, ahora := p.Valor.UTC(), p.Ahora.UTC()
	if c.semanaPorEventoCreador(p.EventoID) != nil {
		return nil, nil //nolint:nilnil // no-op idempotente documentado: nil = nada que registrar
	}
	v := c.SemanaVigente()
	base := eventoBase{
		id: p.EventoID, canal: CanalFirestore, actor: ActorDesconocido, ahora: ahora,
		appVersion: p.AppVersion, dispositivo: p.DispositivoID, huella: p.Huella,
	}
	rechazar := func(codigo string) (*EventoDeSemana, error) {
		return c.rechazoExterno(base, codigo, valor, p), nil
	}
	if codigo := c.codigoRechazoPrevio(valor, ahora, p); codigo != "" {
		return rechazar(codigo)
	}
	if v != nil && valor.Equal(v.inicio) {
		return nil, nil //nolint:nilnil // 4.26: mismo valor que la vigente, sin evento
	}
	if v != nil && p.RechazarAnteriorAVigente && valor.Before(v.inicio) {
		return rechazar(ErrLateWriteBeforeCurrentWeek.Code)
	}
	revision := RevisionExternoSinReglas
	if p.FueraDePolitica {
		revision = RevisionFueraDePolitica
	}
	w := c.clone()
	wv := w.SemanaVigente()
	esInicio := v == nil || (valor.After(v.inicio) && absDuracion(valor.Sub(p.EscritoEn.UTC())) <= VentanaInicioExterno)
	var ev *EventoDeSemana
	if esInicio {
		ev = w.aplicarInicioExterno(wv, valor, revision, base, p)
	} else {
		var codigo string
		if ev, codigo = w.aplicarCorreccionExterna(wv, valor, revision, base, p); codigo != "" {
			return rechazar(codigo)
		}
	}
	if err := verificarOperacion(c, w); err != nil {
		return rechazar("calendar_invariant_" + strings.ToLower(InvarianteDe(err)))
	}
	// ev se armó contra w; la secuencia y los números de versión se fijan con c.
	ev.secuencia, ev.versionAntes, ev.versionDespues = c.ultimaSecuencia+1, c.version, c.version+1
	return c.confirmar(w, ev, ahora)
}

// codigoRechazoPrevio devuelve el código del rechazo que no depende de las
// semanas (usuario de baja, valor imposible o futuro), o "" si no hay.
func (c *CalendarioDeSemanas) codigoRechazoPrevio(valor, ahora time.Time, p ExternoParams) string {
	switch {
	case c.estadoUsuario != UsuarioActivo:
		return ErrUserOnLeave.Code
	case valor.Before(InicioMinimo):
		return ErrExternalValueInvalid.Code
	case valor.After(ahora.Add(topeFuturo(p.TopeFuturo))):
		return ErrStartInFuture.Code
	}
	return ""
}

func (c *CalendarioDeSemanas) aplicarInicioExterno(
	v *Semana, valor time.Time, rev Revision, base eventoBase, p ExternoParams,
) *EventoDeSemana {
	ahora := base.ahora
	nueva := nuevaSemana(c.uid, valor, OrigenExterno, ActorDesconocido, base.id, ahora, rev)
	var vecina *Semana
	var vecinaAntes *time.Time
	if v != nil {
		vecina, vecinaAntes = v, copyTimePtr(v.fin)
		v.fin, v.estado, v.motivoFin, v.updatedAt = &valor, EstadoCerrada, MotivoFinSiguiente, ahora
	}
	c.semanas = append(c.semanas, nueva)
	c.ordenar()
	c.semanaVigenteID = &nueva.id
	// 4.24a: el inicio externo se incorpora como "iniciada" con ORIGEN=externo.
	base.tipo = TipoIniciada
	base.datos = datosDe("externo_iniciada", &datosExtra{FueraDePolitica: p.FueraDePolitica, PosiblePerdida: p.PosiblePerdida, EscritoEn: p.EscritoEn}, nueva, vecina)
	ev := eventoAplicado(c, base)
	ev.semanaID, ev.inicioDespues = &nueva.id, &valor
	if vecina != nil {
		ev.vecinaID, ev.vecinaFinAntes, ev.vecinaFinDespues = &vecina.id, vecinaAntes, copyTimePtr(vecina.fin)
		ev.inicioAntes = utcPtr(&vecina.inicio)
	}
	return ev
}

func (c *CalendarioDeSemanas) aplicarCorreccionExterna(
	v *Semana, valor time.Time, rev Revision, base eventoBase, p ExternoParams,
) (*EventoDeSemana, string) {
	ahora := base.ahora
	validas := c.validas()
	var prev *Semana
	for i, s := range validas {
		if s == v && i > 0 {
			prev = validas[i-1]
		}
	}
	if prev != nil && !valor.After(prev.inicio) {
		return nil, ErrCorrectionCrossesPreviousWeek.Code
	}
	inicioAntes := v.inicio
	var prevFinAntes *time.Time
	v.inicio, v.revision, v.updatedAt = valor, rev, ahora
	if prev != nil {
		prevFinAntes = copyTimePtr(prev.fin)
		if prev.motivoFin == MotivoFinSiguiente {
			prev.fin, prev.updatedAt = &valor, ahora
		}
	}
	c.ordenar()
	base.tipo = TipoCorregida
	base.datos = datosDe("externo_corregida", &datosExtra{FueraDePolitica: p.FueraDePolitica, PosiblePerdida: p.PosiblePerdida, EscritoEn: p.EscritoEn}, v, prev)
	ev := eventoAplicado(c, base)
	ev.semanaID, ev.inicioAntes, ev.inicioDespues = &v.id, &inicioAntes, &valor
	if prev != nil {
		ev.vecinaID, ev.vecinaFinAntes, ev.vecinaFinDespues = &prev.id, prevFinAntes, copyTimePtr(prev.fin)
	}
	return ev, ""
}

func (c *CalendarioDeSemanas) rechazoExterno(base eventoBase, codigo string, valor time.Time, p ExternoParams) *EventoDeSemana {
	base.tipo = TipoExternaRechazada
	base.datos = datosRechazo("externo_rechazada", c, valor, &datosExtra{FueraDePolitica: p.FueraDePolitica, PosiblePerdida: p.PosiblePerdida, EscritoEn: p.EscritoEn})
	ev := eventoRechazado(c, base, codigo)
	if v := c.SemanaVigente(); v != nil {
		ev.semanaBaseID, ev.inicioAntes = &v.id, utcPtr(&v.inicio)
	}
	c.ultimaSecuencia++
	c.espejo.Deriva = true
	c.updatedAt = base.ahora
	c.pendientes = append(c.pendientes, ev)
	return ev
}

// RechazoParams describe un intento que el dominio rechaza y que debe quedar
// en la bitácora (I16: sólo sube ULTIMA_SECUENCIA).
type RechazoParams struct {
	EventoID      uuid.UUID
	Codigo        string
	Canal         Canal
	ActorUID      string
	ActorRol      string
	SemanaBaseID  *uuid.UUID
	DispositivoID string
	AppVersion    string
	Motivo        string
	Huella        string
	Ahora         time.Time
}

// RegistrarRechazo anota un intento rechazado. No cambia ninguna semana ni la
// versión del calendario; sólo sube la secuencia de la bitácora (I16).
func (c *CalendarioDeSemanas) RegistrarRechazo(p RechazoParams) (*EventoDeSemana, error) {
	if p.EventoID == uuid.Nil {
		return nil, ErrEventIDRequired
	}
	if !p.Canal.Valid() || p.Codigo == "" || p.ActorUID == "" || len(p.Huella) != sha256HexLen {
		return nil, ErrEventInvalid
	}
	ahora := p.Ahora.UTC()
	ev := eventoRechazado(c, eventoBase{
		id: p.EventoID, tipo: TipoRechazada, canal: p.Canal, actor: p.ActorUID, actorRol: p.ActorRol,
		dispositivo: p.DispositivoID, appVersion: p.AppVersion, motivo: p.Motivo, huella: p.Huella,
		ahora: ahora, datos: datosRechazo("rechazada", c, time.Time{}, nil),
	}, p.Codigo)
	ev.semanaBaseID = p.SemanaBaseID
	c.ultimaSecuencia++
	c.updatedAt = ahora
	c.pendientes = append(c.pendientes, ev)
	return ev, nil
}

const sha256HexLen = 64

// confirmar adopta el estado de la copia de trabajo w y agrega el evento.
func (c *CalendarioDeSemanas) confirmar(w *CalendarioDeSemanas, ev *EventoDeSemana, ahora time.Time) (*EventoDeSemana, error) {
	if err := verificarOperacion(c, w); err != nil {
		return nil, err
	}
	c.semanas, c.semanaVigenteID = w.semanas, w.semanaVigenteID
	c.version++
	c.ultimaSecuencia++
	c.updatedAt = ahora
	ev.secuencia, ev.versionAntes, ev.versionDespues = c.ultimaSecuencia, c.version-1, c.version
	c.pendientes = append(c.pendientes, ev)
	return ev, nil
}

// verificarOperacion exige Verificar sobre el estado nuevo e I14 contra el anterior.
func verificarOperacion(antes, despues *CalendarioDeSemanas) error {
	if err := Verificar(despues); err != nil {
		return err
	}
	return VerificarInmutables(antes, despues)
}

func nuevaSemana(uid string, inicio time.Time, o Origen, creadaPor string, evento uuid.UUID, ahora time.Time, rev Revision) *Semana {
	return &Semana{
		id: uuid.New(), uid: uid, inicio: inicio, estado: EstadoAbierta, inicioOriginal: inicio,
		origen: o, precision: PrecisionExacta, eventoCreadorID: evento, creadaPor: creadaPor,
		revision: rev, createdAt: ahora, updatedAt: ahora,
	}
}

func topeFuturo(d time.Duration) time.Duration {
	if d <= 0 {
		return TopeFuturoPorDefecto
	}
	return d
}

func absDuracion(d time.Duration) time.Duration {
	if d < 0 {
		return -d
	}
	return d
}

type eventoBase struct {
	id          uuid.UUID
	tipo        TipoEvento
	canal       Canal
	actor       string
	actorRol    string
	dispositivo string
	appVersion  string
	motivo      string
	huella      string
	datos       string
	ahora       time.Time
}

func eventoAplicado(c *CalendarioDeSemanas, b eventoBase) *EventoDeSemana {
	return &EventoDeSemana{
		id: b.id, uid: c.uid, tipo: b.tipo, resultado: ResultadoAplicado, actorUID: b.actor,
		actorRol: b.actorRol, canal: b.canal, dispositivoID: b.dispositivo, appVersion: b.appVersion,
		recibidoEn: b.ahora, motivo: b.motivo, huella: b.huella, datos: b.datos, createdAt: b.ahora,
	}
}

func eventoRechazado(c *CalendarioDeSemanas, b eventoBase, codigo string) *EventoDeSemana {
	e := eventoAplicado(c, b)
	e.resultado, e.codigoRechazo = ResultadoRechazado, codigo
	e.secuencia = c.ultimaSecuencia + 1
	e.versionAntes, e.versionDespues = c.version, c.version
	return e
}

// ---- DATOS (JSON del estado y la regla aplicada) ----

type datosExtra struct {
	FueraDePolitica bool
	PosiblePerdida  bool
	EscritoEn       time.Time
}

type instantanea struct {
	ID              string  `json:"id"`
	UID             string  `json:"uid"`
	Inicio          string  `json:"inicio"`
	Fin             *string `json:"fin"`
	Estado          Estado  `json:"estado"`
	MotivoFin       string  `json:"motivo_fin"`
	InicioOriginal  string  `json:"inicio_original"`
	InicioCliente   *string `json:"inicio_cliente"`
	Origen          Origen  `json:"origen"`
	Precision       string  `json:"precision"`
	EventoCreadorID string  `json:"evento_creador_id"`
	CreadaPor       string  `json:"creada_por"`
	AnuladaEn       *string `json:"anulada_en"`
	AnuladaPor      string  `json:"anulada_por"`
	MotivoAnulacion string  `json:"motivo_anulacion"`
	Revision        string  `json:"revision"`
	CreatedAt       string  `json:"created_at"`
	UpdatedAt       string  `json:"updated_at"`
}

type datosJSON struct {
	Regla            string        `json:"regla"`
	ValorIntentado   string        `json:"valor_intentado,omitempty"`
	FueraDePolitica  bool          `json:"fuera_de_politica,omitempty"`
	PosiblePerdida   bool          `json:"posible_perdida,omitempty"`
	FirestoreEscrito string        `json:"firestore_update_time,omitempty"`
	SemanasDespues   []instantanea `json:"semanas_despues,omitempty"`
	EstadoPrevio     []instantanea `json:"estado_previo,omitempty"`
}

func fmtT(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func fmtEscrito(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return fmtT(t)
}

func fmtTPtr(t *time.Time) *string {
	if t == nil {
		return nil
	}
	s := fmtT(*t)
	return &s
}

func snapshotDe(s *Semana) instantanea {
	return instantanea{
		ID: s.id.String(), UID: s.uid, Inicio: fmtT(s.inicio), Fin: fmtTPtr(s.fin), Estado: s.estado,
		MotivoFin: string(s.motivoFin), InicioOriginal: fmtT(s.inicioOriginal), InicioCliente: fmtTPtr(s.inicioCliente),
		Origen: s.origen, Precision: string(s.precision), EventoCreadorID: s.eventoCreadorID.String(),
		CreadaPor: s.creadaPor, AnuladaEn: fmtTPtr(s.anuladaEn), AnuladaPor: s.anuladaPor,
		MotivoAnulacion: s.motivoAnulacion, Revision: string(s.revision),
		CreatedAt: fmtT(s.createdAt), UpdatedAt: fmtT(s.updatedAt),
	}
}

// datosDe arma el JSON de un evento aplicado: la regla y las semanas tal como
// quedaron (las afectadas), que es lo que permite reproducir el estado (I11).
func datosDe(regla string, extra *datosExtra, afectadas ...*Semana) string {
	d := datosJSON{Regla: regla}
	if extra != nil {
		d.FueraDePolitica, d.PosiblePerdida = extra.FueraDePolitica, extra.PosiblePerdida
		d.FirestoreEscrito = fmtEscrito(extra.EscritoEn)
	}
	for _, s := range afectadas {
		if s != nil {
			d.SemanasDespues = append(d.SemanasDespues, snapshotDe(s))
		}
	}
	return mustJSON(d)
}

func datosRechazo(regla string, c *CalendarioDeSemanas, valor time.Time, extra *datosExtra) string {
	d := datosJSON{Regla: regla}
	if !valor.IsZero() {
		d.ValorIntentado = fmtT(valor)
	}
	if extra != nil {
		d.FueraDePolitica, d.PosiblePerdida = extra.FueraDePolitica, extra.PosiblePerdida
		d.FirestoreEscrito = fmtEscrito(extra.EscritoEn)
	}
	for _, s := range c.semanas {
		d.EstadoPrevio = append(d.EstadoPrevio, snapshotDe(s))
	}
	return mustJSON(d)
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		// Las estructuras de arriba sólo llevan strings y bools: no puede fallar.
		return "{}"
	}
	return string(b)
}
