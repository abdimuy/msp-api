package domain_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/abdimuy/msp-api/internal/visitas/domain"
)

// Juego de casos de compromisos compartido con msp-app-kt (spec §5.3.4, I5;
// E-VIS-036). La fuente es este repo; msp-app-kt guarda una copia byte a byte
// en core/common/src/test/resources/compromisos/ y comprueba el MISMO VERSION.
// Mismo mecanismo que internal/desempeno/domain/casos_compartidos_test.go.
const dirCasosCompromisos = "../../../testdata/compromisos"

const regenerarVersion = "cd testdata/compromisos && ls *.json | LC_ALL=C sort | xargs cat | shasum -a 256 | cut -d' ' -f1 > VERSION"

var (
	nombreCasoCompromiso = regexp.MustCompile(`^[0-9]{3}-[a-z0-9-]+\.json$`)
	hexVersionCompromiso = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func listarCasosCompromisos(dir string) ([]string, error) {
	entradas, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var casos, intrusos []string
	for _, e := range entradas {
		n := e.Name()
		switch {
		case strings.HasPrefix(n, "."), n == "VERSION":
			continue
		case !e.IsDir() && nombreCasoCompromiso.MatchString(n):
			casos = append(casos, n)
		default:
			intrusos = append(intrusos, n)
		}
	}
	if len(intrusos) > 0 {
		return nil, fmt.Errorf("archivos fuera de formato en %s: %v", dir, intrusos)
	}
	sort.Strings(casos)
	return casos, nil
}

func casosCompromisos(t *testing.T) []string {
	t.Helper()
	casos, err := listarCasosCompromisos(dirCasosCompromisos)
	require.NoError(t, err)
	return casos
}

func hashDeCasosCompromisos(t *testing.T, dir string, casos []string) string {
	t.Helper()
	h := sha256.New()
	for _, n := range casos {
		b, err := os.ReadFile(filepath.Join(dir, n))
		require.NoError(t, err)
		_, _ = h.Write(b)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func versionCompromisos(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, "VERSION"))
	require.NoError(t, err)
	v := strings.TrimSuffix(string(b), "\n")
	require.Regexp(t, hexVersionCompromiso, v, "VERSION debe ser 64 hex minúsculas con \\n final opcional")
	return v
}

func TestCasosCompromisos_VersionCorrespondeAlHash(t *testing.T) {
	t.Parallel()
	casos := casosCompromisos(t)
	require.GreaterOrEqual(t, len(casos), 30, "el juego exige al menos 30 casos")
	assert.Equal(t, versionCompromisos(t, dirCasosCompromisos), hashDeCasosCompromisos(t, dirCasosCompromisos, casos),
		"cambió un caso sin actualizar VERSION: "+regenerarVersion)
}

// Control positivo del verificador: un byte de más cambia el hash.
func TestCasosCompromisos_ControlPositivoDelHash(t *testing.T) {
	t.Parallel()
	casos := casosCompromisos(t)
	tmp := t.TempDir()
	for i, n := range casos {
		b, err := os.ReadFile(filepath.Join(dirCasosCompromisos, n))
		require.NoError(t, err)
		if i == len(casos)-1 {
			b = append(b, ' ')
		}
		require.NoError(t, os.WriteFile(filepath.Join(tmp, n), b, 0o600))
	}
	assert.NotEqual(t, versionCompromisos(t, dirCasosCompromisos), hashDeCasosCompromisos(t, tmp, casos))
}

func TestCasosCompromisos_ArchivoIntrusoSeRechaza(t *testing.T) {
	t.Parallel()
	for _, intruso := range []string{"1-caso.json", "README.md", "002-Con-Mayusculas.json", "003-con espacio.json"} {
		tmp := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(tmp, "001-bueno.json"), []byte("{}"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(tmp, intruso), []byte("{}"), 0o600))
		_, err := listarCasosCompromisos(tmp)
		require.Error(t, err, intruso)
		assert.Contains(t, err.Error(), intruso)
	}
	tmp := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "001-bueno.json"), []byte("{}"), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(tmp, "VERSION"), []byte("x"), 0o600))
	casos, err := listarCasosCompromisos(tmp)
	require.NoError(t, err, "control positivo: un caso bien nombrado y VERSION pasan")
	assert.Equal(t, []string{"001-bueno.json"}, casos)
}

// ─── Parseo estricto ─────────────────────────────────────────────────────────

type casoCompromisoJSON struct {
	Nombre   string                 `json:"nombre"`
	Hoy      string                 `json:"hoy"`
	Ahora    string                 `json:"ahora"`
	Zona     string                 `json:"zona"`
	Regla    string                 `json:"regla_cita_anterior"`
	Cuentas  []cuentaJSON           `json:"cuentas"`
	Visitas  []visitaJSON           `json:"visitas"`
	Pagos    []pagoJSON             `json:"pagos"`
	Esperado []compromisoEsperadoJS `json:"esperado"`
}

type cuentaJSON struct {
	VentaID   *int `json:"venta_id"`
	ClienteID *int `json:"cliente_id"`
}

type visitaJSON struct {
	ID         *string      `json:"id"`
	ClienteID  *int         `json:"cliente_id"`
	VentaID    *int         `json:"venta_id"`
	TipoVisita *string      `json:"tipo_visita"`
	Instante   *string      `json:"instante"`
	Promesa    *promesaJSON `json:"promesa"`
	Cita       *citaJSON    `json:"cita"`
}

type promesaJSON struct {
	VentaID       *int    `json:"venta_id"`
	Fecha         *string `json:"fecha"`
	MontoCentavos *int64  `json:"monto_centavos"`
}

type citaJSON struct {
	Fecha *string `json:"fecha"`
	Hora  *string `json:"hora"`
}

type pagoJSON struct {
	VentaID        *int    `json:"venta_id"`
	Instante       *string `json:"instante"`
	Fecha          *string `json:"fecha"`
	Rechazado      *bool   `json:"rechazado"`
	LocalPendiente *bool   `json:"local_pendiente"`
}

type compromisoEsperadoJS struct {
	VentaID       *int    `json:"venta_id"`
	VisitaID      *string `json:"visita_id"`
	Tipo          *string `json:"tipo"`
	Estado        *string `json:"estado"`
	Dia           *string `json:"dia"`
	Hora          *string `json:"hora"`
	MontoCentavos *int64  `json:"monto_centavos"`
	Columna       *string `json:"columna"`
}

// clavesExactas exige que cada objeto JSON (a cualquier profundidad dentro de
// las listas conocidas) tenga EXACTAMENTE las claves del formato: una clave de
// más la rechaza DisallowUnknownFields; una de menos (que se leería como null y
// daría verde por casualidad) la rechaza esto.
func clavesExactas(raw json.RawMessage, donde string, claves ...string) error {
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return fmt.Errorf("%s: no es un objeto: %w", donde, err)
	}
	for _, c := range claves {
		if _, ok := m[c]; !ok {
			return fmt.Errorf("%s: falta la clave %q", donde, c)
		}
	}
	if len(m) != len(claves) {
		return fmt.Errorf("%s: claves %d, se esperaban %d", donde, len(m), len(claves))
	}
	return nil
}

func listaCruda(raw json.RawMessage, donde string) ([]json.RawMessage, error) {
	var l []json.RawMessage
	if err := json.Unmarshal(raw, &l); err != nil {
		return nil, fmt.Errorf("%s: no es una lista: %w", donde, err)
	}
	return l, nil
}

func esNull(raw json.RawMessage) bool { return bytes.Equal(bytes.TrimSpace(raw), []byte("null")) }

//nolint:gocognit,cyclop // recorrido lineal del formato, una comprobación por nivel.
func verificarClaves(b []byte) error {
	var top map[string]json.RawMessage
	if err := json.Unmarshal(b, &top); err != nil {
		return err
	}
	if err := clavesExactas(b, "caso", "nombre", "hoy", "ahora", "zona", "regla_cita_anterior", "cuentas", "visitas", "pagos", "esperado"); err != nil {
		return err
	}
	revisar := func(campo string, cada func(json.RawMessage, string) error) error {
		l, err := listaCruda(top[campo], campo)
		if err != nil {
			return err
		}
		for i, e := range l {
			if err := cada(e, fmt.Sprintf("%s[%d]", campo, i)); err != nil {
				return err
			}
		}
		return nil
	}
	if err := revisar("cuentas", func(e json.RawMessage, d string) error {
		return clavesExactas(e, d, "venta_id", "cliente_id")
	}); err != nil {
		return err
	}
	if err := revisar("visitas", func(e json.RawMessage, d string) error {
		if err := clavesExactas(e, d, "id", "cliente_id", "venta_id", "tipo_visita", "instante", "promesa", "cita"); err != nil {
			return err
		}
		var v map[string]json.RawMessage
		_ = json.Unmarshal(e, &v)
		if !esNull(v["promesa"]) {
			if err := clavesExactas(v["promesa"], d+".promesa", "venta_id", "fecha", "monto_centavos"); err != nil {
				return err
			}
		}
		if !esNull(v["cita"]) {
			if err := clavesExactas(v["cita"], d+".cita", "fecha", "hora"); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		return err
	}
	if err := revisar("pagos", func(e json.RawMessage, d string) error {
		return clavesExactas(e, d, "venta_id", "instante", "fecha", "rechazado", "local_pendiente")
	}); err != nil {
		return err
	}
	return revisar("esperado", func(e json.RawMessage, d string) error {
		return clavesExactas(e, d, "venta_id", "visita_id", "tipo", "estado", "dia", "hora", "monto_centavos", "columna")
	})
}

// casoCompromiso es un caso ya convertido a tipos del dominio.
type casoCompromiso struct {
	nombre   string
	hoy      domain.FechaCivil
	loc      *time.Location
	reglas   []domain.ReglaCitaAnterior // opciones contra las que vale el caso
	cuentas  []domain.CuentaCompromiso
	visitas  []domain.VisitaCompromiso
	pagos    []domain.PagoCompromiso
	esperado map[int]esperadoCompromiso
}

type esperadoCompromiso struct {
	vigente domain.CompromisoVigente
	columna domain.ColumnaSugerida
}

func requerido[T any](p *T, donde string) (T, error) {
	var cero T
	if p == nil {
		return cero, fmt.Errorf("%s: no puede ser null", donde)
	}
	return *p, nil
}

func instanteUTC(s, donde string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: instante RFC3339: %w", donde, err)
	}
	if !strings.HasSuffix(s, "Z") {
		return time.Time{}, fmt.Errorf("%s: el instante va en UTC con Z: %q", donde, s)
	}
	return t.UTC(), nil
}

//nolint:gocognit,cyclop,funlen // conversión campo a campo, cada error con su ruta.
func parsearCasoCompromiso(b []byte) (casoCompromiso, error) {
	var c casoCompromiso
	if err := verificarClaves(b); err != nil {
		return c, err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var j casoCompromisoJSON
	if err := dec.Decode(&j); err != nil {
		return c, err
	}
	if strings.TrimSpace(j.Nombre) == "" {
		return c, errors.New("nombre vacío")
	}
	c.nombre = j.Nombre
	loc, err := time.LoadLocation(j.Zona)
	if err != nil || j.Zona != "America/Mexico_City" {
		return c, fmt.Errorf("zona: solo America/Mexico_City: %q", j.Zona)
	}
	c.loc = loc
	if c.hoy, err = domain.ParseFechaCivil(j.Hoy); err != nil {
		return c, fmt.Errorf("hoy: %w", err)
	}
	ahora, err := instanteUTC(j.Ahora, "ahora")
	if err != nil {
		return c, err
	}
	// Review Focus 2: el "hoy" del caso se calcula en la zona del negocio.
	if got := domain.FechaCivilDe(ahora, loc); got != c.hoy {
		return c, fmt.Errorf("hoy %s no es el día de ahora %s en %s (%s)", c.hoy, j.Ahora, j.Zona, got)
	}
	// PENDIENTE DUEÑO (E-VIS-038): "ambas" vale para las dos opciones de la
	// regla de la cita anterior; un valor concreto, solo para esa.
	switch j.Regla {
	case "ambas":
		c.reglas = domain.ReglasCitaAnterior()
	case string(domain.ReglaCitaReemplazadaPorCualquierVisita), string(domain.ReglaCitaSoloDesdeSuInicio):
		c.reglas = []domain.ReglaCitaAnterior{domain.ReglaCitaAnterior(j.Regla)}
	default:
		return c, fmt.Errorf("regla_cita_anterior: %q", j.Regla)
	}
	ventas := map[int]bool{}
	for i, cu := range j.Cuentas {
		d := fmt.Sprintf("cuentas[%d]", i)
		venta, err := requerido(cu.VentaID, d+".venta_id")
		if err != nil {
			return c, err
		}
		cliente, err := requerido(cu.ClienteID, d+".cliente_id")
		if err != nil {
			return c, err
		}
		if ventas[venta] {
			return c, fmt.Errorf("%s: venta %d repetida", d, venta)
		}
		ventas[venta] = true
		c.cuentas = append(c.cuentas, domain.CuentaCompromiso{VentaID: venta, ClienteID: cliente})
	}
	ids := map[string]bool{}
	for i, v := range j.Visitas {
		d := fmt.Sprintf("visitas[%d]", i)
		var vc domain.VisitaCompromiso
		if vc.ID, err = requerido(v.ID, d+".id"); err != nil {
			return c, err
		}
		if ids[vc.ID] {
			return c, fmt.Errorf("%s: id %s repetido", d, vc.ID)
		}
		ids[vc.ID] = true
		if vc.ClienteID, err = requerido(v.ClienteID, d+".cliente_id"); err != nil {
			return c, err
		}
		vc.VentaID = v.VentaID
		if vc.TipoVisita, err = requerido(v.TipoVisita, d+".tipo_visita"); err != nil {
			return c, err
		}
		if !domain.TipoVisita(vc.TipoVisita).IsValid() {
			return c, fmt.Errorf("%s: tipo_visita fuera del catálogo: %q", d, vc.TipoVisita)
		}
		s, err := requerido(v.Instante, d+".instante")
		if err != nil {
			return c, err
		}
		if vc.Instante, err = instanteUTC(s, d+".instante"); err != nil {
			return c, err
		}
		if v.Promesa != nil {
			if vc.Promesa, err = domain.NuevaPromesa(v.Promesa.VentaID, v.Promesa.Fecha, v.Promesa.MontoCentavos); err != nil {
				return c, fmt.Errorf("%s.promesa: %w", d, err)
			}
			if vc.Promesa == nil {
				return c, fmt.Errorf("%s.promesa: objeto con todo null; sin promesa se escribe null", d)
			}
		}
		if v.Cita != nil {
			if vc.Cita, err = domain.NuevaCita(v.Cita.Fecha, v.Cita.Hora); err != nil {
				return c, fmt.Errorf("%s.cita: %w", d, err)
			}
			if vc.Cita == nil {
				return c, fmt.Errorf("%s.cita: objeto con todo null; sin cita se escribe null", d)
			}
		}
		c.visitas = append(c.visitas, vc)
	}
	for i, p := range j.Pagos {
		d := fmt.Sprintf("pagos[%d]", i)
		var pc domain.PagoCompromiso
		if pc.VentaID, err = requerido(p.VentaID, d+".venta_id"); err != nil {
			return c, err
		}
		if p.Instante != nil {
			t, err := instanteUTC(*p.Instante, d+".instante")
			if err != nil {
				return c, err
			}
			pc.Instante = &t
		}
		f, err := requerido(p.Fecha, d+".fecha")
		if err != nil {
			return c, err
		}
		if pc.Fecha, err = domain.ParseFechaCivil(f); err != nil {
			return c, fmt.Errorf("%s.fecha: %w", d, err)
		}
		if pc.Instante != nil && domain.FechaCivilDe(*pc.Instante, loc) != pc.Fecha {
			return c, fmt.Errorf("%s: fecha %s no es el día civil de su instante", d, f)
		}
		if pc.Rechazado, err = requerido(p.Rechazado, d+".rechazado"); err != nil {
			return c, err
		}
		// local_pendiente no cambia la regla (spec §5.3.3: la captura local
		// pendiente cierra salvo rechazada), pero es obligatorio en el formato
		// para que el teléfono pruebe su unión Payment ∪ captura local.
		if _, err = requerido(p.LocalPendiente, d+".local_pendiente"); err != nil {
			return c, err
		}
		c.pagos = append(c.pagos, pc)
	}
	c.esperado = map[int]esperadoCompromiso{}
	for i, e := range j.Esperado {
		d := fmt.Sprintf("esperado[%d]", i)
		var ec esperadoCompromiso
		if ec.vigente.VentaID, err = requerido(e.VentaID, d+".venta_id"); err != nil {
			return c, err
		}
		if !ventas[ec.vigente.VentaID] {
			return c, fmt.Errorf("%s: venta %d no está en cuentas", d, ec.vigente.VentaID)
		}
		if _, dup := c.esperado[ec.vigente.VentaID]; dup {
			return c, fmt.Errorf("%s: venta %d repetida", d, ec.vigente.VentaID)
		}
		if ec.vigente.VisitaID, err = requerido(e.VisitaID, d+".visita_id"); err != nil {
			return c, err
		}
		tipo, err := requerido(e.Tipo, d+".tipo")
		if err != nil {
			return c, err
		}
		if tipo != string(domain.TipoPromesa) && tipo != string(domain.TipoCita) {
			return c, fmt.Errorf("%s.tipo: %q", d, tipo)
		}
		ec.vigente.Tipo = domain.TipoCompromiso(tipo)
		estado, err := requerido(e.Estado, d+".estado")
		if err != nil {
			return c, err
		}
		if !estadoConocido(estado) {
			return c, fmt.Errorf("%s.estado: %q", d, estado)
		}
		ec.vigente.Estado = domain.EstadoCompromiso(estado)
		dia, err := requerido(e.Dia, d+".dia")
		if err != nil {
			return c, err
		}
		if ec.vigente.Dia, err = domain.ParseFechaCivil(dia); err != nil {
			return c, fmt.Errorf("%s.dia: %w", d, err)
		}
		if e.Hora != nil {
			h, err := domain.ParseHoraCivil(*e.Hora)
			if err != nil {
				return c, fmt.Errorf("%s.hora: %w", d, err)
			}
			ec.vigente.Hora = &h
		}
		ec.vigente.MontoCentavos = e.MontoCentavos
		col, err := requerido(e.Columna, d+".columna")
		if err != nil {
			return c, err
		}
		if !columnaConocida(col) {
			return c, fmt.Errorf("%s.columna: %q", d, col)
		}
		ec.columna = domain.ColumnaSugerida(col)
		c.esperado[ec.vigente.VentaID] = ec
	}
	return c, nil
}

func estadoConocido(s string) bool {
	for _, e := range domain.EstadosCompromiso() {
		if string(e) == s {
			return true
		}
	}
	return false
}

func columnaConocida(s string) bool {
	for _, c := range domain.ColumnasSugeridas() {
		if string(c) == s {
			return true
		}
	}
	return false
}

func cargarCasosCompromisos(t *testing.T) map[string]casoCompromiso {
	t.Helper()
	out := map[string]casoCompromiso{}
	for _, n := range casosCompromisos(t) {
		b, err := os.ReadFile(filepath.Join(dirCasosCompromisos, n))
		require.NoError(t, err)
		c, err := parsearCasoCompromiso(b)
		require.NoError(t, err, n)
		out[n] = c
	}
	return out
}

// Control positivo del parser: una clave de menos, una de más, un tipo de
// visita inventado y un "hoy" calculado en UTC se rechazan.
func TestCasosCompromisos_ParserEstricto(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(dirCasosCompromisos, casosCompromisos(t)[0]))
	require.NoError(t, err)
	_, err = parsearCasoCompromiso(b)
	require.NoError(t, err, "control positivo: el caso real se acepta")
	malos := map[string]func(string) string{
		"clave de menos": func(s string) string { return strings.Replace(s, `"monto_centavos": 15000,`, ``, 1) },
		"clave de más":   func(s string) string { return strings.Replace(s, `"nombre":`, `"extra": 1, "nombre":`, 1) },
		"tipo inventado": func(s string) string {
			return strings.Replace(s, `"Pidió que regrese otro día"`, `"Pidió tiempo para pagar"`, 1)
		},
		"hoy no es el de ahora": func(s string) string { return strings.Replace(s, `"hoy": "2026-10-16"`, `"hoy": "2026-10-17"`, 1) },
		"instante sin Z": func(s string) string {
			return strings.Replace(s, `"2026-10-15T17:00:00Z"`, `"2026-10-15T11:00:00-06:00"`, 1)
		},
	}
	for nombre, romper := range malos {
		s := romper(string(b))
		require.NotEqual(t, string(b), s, "la mutación %q debe aplicar", nombre)
		_, err := parsearCasoCompromiso([]byte(s))
		require.Error(t, err, nombre)
	}
}

// El corazón de I5: cada caso contra la derivación (E-VIS-036).
func TestCasosCompromisos_CadaCasoContraLaDerivacion_EVIS036(t *testing.T) {
	t.Parallel()
	for archivo, c := range cargarCasosCompromisos(t) {
		quiero := map[int]domain.CompromisoVigente{}
		for venta, e := range c.esperado {
			quiero[venta] = e.vigente
		}
		for _, regla := range c.reglas {
			got := domain.DerivarCompromisosConRegla(c.cuentas, c.visitas, c.pagos, c.hoy, c.loc, regla)
			assert.Equal(t, quiero, got, "%s [%s]: %s", archivo, regla, c.nombre)
			for venta, e := range c.esperado {
				if cv, ok := got[venta]; ok {
					assert.Equal(t, e.columna, domain.ColumnaSugeridaDe(cv), "%s venta %d: columna", archivo, venta)
				}
			}
		}
		// La función pública usa la opción vigente: debe coincidir con los
		// casos de esa opción (y con los de "ambas").
		for _, regla := range c.reglas {
			if regla == domain.ReglaCitaAnteriorVigente {
				got := domain.DerivarCompromisos(c.cuentas, c.visitas, c.pagos, c.hoy, c.loc)
				assert.Equal(t, quiero, got, "%s [vigente]: %s", archivo, c.nombre)
			}
		}
	}
}

func TestCasosCompromisos_CoberturaMinima(t *testing.T) {
	t.Parallel()
	estados := map[domain.EstadoCompromiso]bool{}
	columnas := map[domain.ColumnaSugerida]bool{}
	tipos := map[domain.TipoCompromiso]bool{}
	vacios := 0
	for _, c := range cargarCasosCompromisos(t) {
		if len(c.esperado) == 0 {
			vacios++
		}
		for _, e := range c.esperado {
			estados[e.vigente.Estado] = true
			columnas[e.columna] = true
			tipos[e.vigente.Tipo] = true
		}
	}
	for _, e := range domain.EstadosCompromiso() {
		assert.True(t, estados[e], "falta un caso con estado %s", e)
	}
	for _, col := range domain.ColumnasSugeridas() {
		assert.True(t, columnas[col], "falta un caso con columna %q", col)
	}
	assert.True(t, tipos[domain.TipoPromesa] && tipos[domain.TipoCita], "promesa y cita")
	assert.Positive(t, vacios, "al menos un caso sin entrada (reemplazada)")
	porRegla := map[domain.ReglaCitaAnterior]int{}
	for _, c := range cargarCasosCompromisos(t) {
		if len(c.reglas) == 1 {
			porRegla[c.reglas[0]]++
		}
	}
	for _, regla := range domain.ReglasCitaAnterior() {
		assert.GreaterOrEqual(t, porRegla[regla], 3, "la opción %s necesita casos propios", regla)
	}
}

// Los dos casos del Review Focus son obligatorios con ese nombre exacto.
func TestCasosCompromisos_CasosObligatoriosDelReviewFocus(t *testing.T) {
	t.Parallel()
	casos := casosCompromisos(t)
	for _, obligatorio := range []string{"021-empate-mismo-segundo.json", "022-visita-2330-local.json"} {
		assert.Contains(t, casos, obligatorio)
	}
}
