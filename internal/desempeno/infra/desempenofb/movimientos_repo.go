//nolint:misspell // vocabulario español por convención del proyecto.
package desempenofb

import (
	"context"
	"database/sql"
	"log/slog"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/abdimuy/msp-api/internal/desempeno/domain"
	"github.com/abdimuy/msp-api/internal/desempeno/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

var _ outbound.MovimientosRepo = (*ActividadesRepo)(nil)

const (
	// tandaMovimientos es cuántos elementos lleva un IN (Firebird acepta 1,500).
	tandaMovimientos = 500
	// lotePagosCandidatos es cuántas capturas se miran por vuelta cuando la
	// más reciente de un usuario no es visible en Actividad.
	lotePagosCandidatos = 50
	// vueltasMaximas topa esas vueltas: pasado el tope, el usuario queda sin
	// último movimiento de pago (y se deja constancia en el log).
	vueltasMaximas = 4
)

// MovimientosRecientes implementa outbound.MovimientosRepo (D19, E-INF-020,
// E-INF-023). La regla: lo que devuelve es lo que Actividad(uid) mostraría
// primero para ese usuario, con su misma visibilidad, id, hora, tipo y zona.
//
// Para no traer las ~57 mil filas de 92 días (1.5 s MEDIDO), se hace así:
//  1. UNA sentencia de pagos y UNA de visitas con GROUP BY sobre el rango
//     completo, sin IN de claves y sin JOIN (el costo ya no crece con el número
//     de usuarios); las claves se filtran en Go. CREATED_BY → FIREBASE_UID se
//     resuelve en Go con una lectura chica de MSP_USUARIOS.
//  2. Las filas con exactamente la fecha máxima de cada clave.
//  3. Los pagos candidatos se validan SÓLO ellos contra las mismas sentencias de
//     Actividad (queryPagosAplicados / queryPagosPendientes): una captura con
//     abono cancelado, concepto ajeno, ya liberada del pendiente, de otra
//     captura (MIN(pr.ID)) o de otra zona no cuenta. Si el candidato no es
//     visible, se sigue con las capturas anteriores de ESE usuario y de SU zona
//     (el filtro de zona va en la sentencia de candidatos, con cursor
//     (FECHA, ID) para no saltar empates); tras vueltasMaximas se lee la zona
//     completa como Actividad (fallbackActividad), nunca se devuelve vacío si
//     Actividad tiene un item.
func (r *ActividadesRepo) MovimientosRecientes(
	ctx context.Context, c outbound.ConsultaMovimientos,
) ([]domain.Actividad, error) {
	var out []domain.Actividad
	err := firebird.RunInReadTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		desde, hasta := firebird.ToWallClock(c.Desde), firebird.ToWallClock(c.Hasta)
		m := &movimientos{q: q, repo: r, c: c, desde: desde, hasta: hasta, usuarios: c.Usuarios}
		pagos, err := m.pagos(ctx)
		if err != nil {
			return err
		}
		visitas, err := m.visitas(ctx)
		if err != nil {
			return err
		}
		out = append(out, pagos...)
		out = append(out, visitas...)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].Hora.Equal(out[j].Hora) {
			return out[i].Hora.After(out[j].Hora)
		}
		return out[i].ID > out[j].ID
	})
	return out, nil
}

type movimientos struct {
	q            firebird.Querier
	repo         *ActividadesRepo
	c            outbound.ConsultaMovimientos
	desde, hasta time.Time // hora de pared, ya convertidas
	usuarios     []outbound.UsuarioMovimientos
}

// ─── visitas ─────────────────────────────────────────────────────────────────

func (m *movimientos) visitas(ctx context.Context) ([]domain.Actividad, error) {
	type clave struct{ cobrador, zona int }
	quiere := map[clave]bool{}
	for _, u := range m.usuarios {
		if u.CobradorID > 0 {
			quiere[clave{u.CobradorID, u.ZonaID}] = true
		}
	}
	if len(quiere) == 0 {
		return nil, nil
	}
	maximas, err := consultar(ctx, m.q, `
SELECT v.COBRADOR_ID, v.ZONA_CLIENTE_ID, MAX(v.FECHA) FROM MSP_VISITAS v
WHERE v.FECHA >= ? AND v.FECHA <= ? GROUP BY v.COBRADOR_ID, v.ZONA_CLIENTE_ID`,
		[]any{m.desde, m.hasta}, func(rows *sql.Rows) (grupoMax[clave], error) {
			var cob, zona sql.NullInt64
			var raw any
			if err := rows.Scan(&cob, &zona, &raw); err != nil {
				return grupoMax[clave]{}, err
			}
			t, err := firebird.ScanUTCTime(raw)
			return grupoMax[clave]{clave{int(cob.Int64), int(zona.Int64)}, t}, err
		})
	if err != nil {
		return nil, err
	}
	candidatas := map[clave]time.Time{}
	var fechas []any
	vistas := map[time.Time]bool{}
	for _, g := range maximas {
		if !quiere[g.clave] {
			continue
		}
		candidatas[g.clave] = g.fecha
		if !vistas[g.fecha] {
			vistas[g.fecha] = true
			fechas = append(fechas, firebird.ToWallClock(g.fecha))
		}
	}
	var out []domain.Actividad
	for _, tanda := range tandas(fechas) {
		filas, err := consultar(ctx, m.q, `
SELECT v.ID, v.FECHA, v.COBRADOR_ID, v.ZONA_CLIENTE_ID FROM MSP_VISITAS v
WHERE v.FECHA IN (`+marcas(len(tanda))+`)`, tanda, func(rows *sql.Rows) (filaVisita, error) {
			var f filaVisita
			var raw any
			var zona sql.NullInt64
			if err := rows.Scan(&f.id, &raw, &f.cobrador, &zona); err != nil {
				return f, err
			}
			f.zona = int(zona.Int64)
			var err error
			f.hora, err = firebird.ScanUTCTime(raw)
			return f, err
		})
		if err != nil {
			return nil, err
		}
		for _, f := range filas {
			if candidatas[clave{f.cobrador, f.zona}].Equal(f.hora) {
				out = append(out, domain.Actividad{
					ID: domain.IDVisita(strings.TrimSpace(f.id)), Tipo: domain.TipoVisita, Hora: f.hora,
					RegistradoPor: domain.RegistradoPor{CobradorID: f.cobrador, Origen: domain.OrigenApp},
				})
			}
		}
	}
	return out, nil
}

type filaVisita struct {
	id             string
	hora           time.Time
	cobrador, zona int
}

type grupoMax[K comparable] struct {
	clave K
	fecha time.Time
}

// ─── pagos ───────────────────────────────────────────────────────────────────

// captura es una fila de MSP_PAGOS_RECIBIDOS con lo necesario para validarla.
type captura struct {
	id         string
	impte      int // 0 = sin importe ligado
	docto      int
	cobradorID int
	uid        string // FIREBASE_UID de CREATED_BY ("" = sin autor)
	fecha      time.Time
}

func (c captura) esDe(u outbound.UsuarioMovimientos) bool {
	if c.uid != "" {
		return c.uid == u.UID
	}
	return u.CobradorID > 0 && c.cobradorID == u.CobradorID
}

func (m *movimientos) pagos(ctx context.Context) ([]domain.Actividad, error) {
	uids, err := m.uidsPorCreador(ctx)
	if err != nil {
		return nil, err
	}
	// Paso 1: una fila por (COBRADOR_ID, CREATED_BY) con su fecha máxima.
	grupos, err := consultar(ctx, m.q, `
SELECT pr.COBRADOR_ID, pr.CREATED_BY, MAX(pr.FECHA) FROM MSP_PAGOS_RECIBIDOS pr
WHERE pr.FECHA >= ? AND pr.FECHA <= ? GROUP BY pr.COBRADOR_ID, pr.CREATED_BY`,
		[]any{m.desde, m.hasta}, func(rows *sql.Rows) (grupoPago, error) {
			var g grupoPago
			var cob sql.NullInt64
			var creador sql.NullString
			var raw any
			if err := rows.Scan(&cob, &creador, &raw); err != nil {
				return g, err
			}
			g.cobrador, g.uid = int(cob.Int64), uids[strings.TrimSpace(creador.String)]
			g.fecha, err = firebird.ScanUTCTime(raw)
			return g, err
		})
	if err != nil {
		return nil, err
	}
	candidata, fechas := m.fechasCandidatas(grupos)
	// Paso 2: las capturas con esas fechas exactas.
	var delasFechas []captura
	for _, tanda := range tandas(fechas) {
		cs, err := m.capturas(ctx, uids, `pr.FECHA IN (`+marcas(len(tanda))+`)`, tanda)
		if err != nil {
			return nil, err
		}
		delasFechas = append(delasFechas, cs...)
	}
	// Paso 3: validar los candidatos contra Actividad; si no sirven, retroceder.
	var out []domain.Actividad
	for i, u := range m.usuarios {
		if candidata[i].IsZero() {
			continue
		}
		var cands []captura
		for _, c := range delasFechas {
			if c.fecha.Equal(candidata[i]) && c.esDe(u) {
				cands = append(cands, c)
			}
		}
		act, err := m.primeraVisible(ctx, uids, u, cands, cursorCaptura{fecha: candidata[i]})
		if err != nil {
			return nil, err
		}
		if act != nil {
			out = append(out, *act)
		}
	}
	return out, nil
}

// fechasCandidatas da, por usuario, la fecha máxima entre los grupos que le
// tocan, y las fechas distintas listas para enlazar.
func (m *movimientos) fechasCandidatas(grupos []grupoPago) ([]time.Time, []any) {
	candidata := make([]time.Time, len(m.usuarios))
	var fechas []any
	vistas := map[time.Time]bool{}
	for i, u := range m.usuarios {
		for _, g := range grupos {
			ok := (g.uid != "" && g.uid == u.UID) || (g.uid == "" && u.CobradorID > 0 && g.cobrador == u.CobradorID)
			if ok && g.fecha.After(candidata[i]) {
				candidata[i] = g.fecha
			}
		}
		if !candidata[i].IsZero() && !vistas[candidata[i]] {
			vistas[candidata[i]] = true
			fechas = append(fechas, firebird.ToWallClock(candidata[i]))
		}
	}
	return candidata, fechas
}

type grupoPago struct {
	cobrador int
	uid      string
	fecha    time.Time
}

// uidsPorCreador resuelve MSP_USUARIOS.ID → FIREBASE_UID (tabla chica).
func (m *movimientos) uidsPorCreador(ctx context.Context) (map[string]string, error) {
	filas, err := consultar(ctx, m.q, `SELECT u.ID, u.FIREBASE_UID FROM MSP_USUARIOS u WHERE u.FIREBASE_UID IS NOT NULL`,
		nil, func(rows *sql.Rows) ([2]string, error) {
			var id, uid string
			err := rows.Scan(&id, &uid)
			return [2]string{strings.TrimSpace(id), strings.TrimSpace(uid)}, err
		})
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(filas))
	for _, f := range filas {
		out[f[0]] = f[1]
	}
	return out, nil
}

// capturas lee capturas con un filtro y sus argumentos.
func (m *movimientos) capturas(ctx context.Context, uids map[string]string, filtro string, args []any) ([]captura, error) {
	return consultar(ctx, m.q, `
SELECT pr.ID, pr.IMPTE_DOCTO_CC_ID, pr.DOCTO_CC_ID, pr.COBRADOR_ID, pr.CREATED_BY, pr.FECHA
FROM MSP_PAGOS_RECIBIDOS pr WHERE `+filtro, args, func(rows *sql.Rows) (captura, error) {
		var c captura
		var impte, docto, cob sql.NullInt64
		var creador sql.NullString
		var raw any
		if err := rows.Scan(&c.id, &impte, &docto, &cob, &creador, &raw); err != nil {
			return c, err
		}
		c.id, c.impte, c.docto, c.cobradorID = strings.TrimSpace(c.id), int(impte.Int64), int(docto.Int64), int(cob.Int64)
		c.uid = uids[strings.TrimSpace(creador.String)]
		var err error
		c.fecha, err = firebird.ScanUTCTime(raw)
		return c, err
	})
}

// cursorCaptura es la posición (FECHA, ID) hasta donde se leyeron las capturas
// de un usuario; la siguiente lectura sigue estrictamente antes. Sin id, sólo
// cuenta la fecha (todas las capturas de esa fecha ya se miraron).
type cursorCaptura struct {
	fecha time.Time
	id    string
}

// primeraVisible devuelve la actividad de la primera captura (de más reciente a
// más antigua) que Actividad mostraría para u. Si tras vueltasMaximas no la
// halla, NO devuelve vacío: cae a la lectura completa de Actividad de la zona
// (fallbackActividad), que es la definición.
func (m *movimientos) primeraVisible(
	ctx context.Context, uids map[string]string, u outbound.UsuarioMovimientos, cands []captura, cur cursorCaptura,
) (*domain.Actividad, error) {
	for vuelta := 0; ; vuelta++ {
		if act, err := m.visibleDe(ctx, u, cands); err != nil || act != nil {
			return act, err
		}
		if vuelta >= vueltasMaximas {
			slog.Warn("desempenofb: último movimiento sin captura visible tras el tope; se lee la zona completa",
				"vueltas", vuelta, "cobrador_id", u.CobradorID, "zona_id", u.ZonaID)
			return m.fallbackActividad(ctx, u)
		}
		l, err := m.anteriores(ctx, uids, u, cur)
		if err != nil || len(l.leidas) == 0 {
			return nil, err
		}
		cands, cur = l.propias, l.siguiente
		if !l.mas { // última tanda: se valida y se acaba
			return m.visibleDe(ctx, u, cands)
		}
	}
}

type lote struct {
	leidas    []captura // todas las leídas (de la zona del usuario)
	propias   []captura // las que se le atribuyen, de más reciente a más antigua
	siguiente cursorCaptura
	mas       bool // se llenó el lote: puede haber más
}

// anteriores lee el siguiente lote de capturas del usuario antes del cursor, de
// SU zona (el filtro va en la propia sentencia: las de otras zonas nunca
// ocupan el lote), con orden total (FECHA, ID) para no saltar empates.
func (m *movimientos) anteriores(
	ctx context.Context, uids map[string]string, u outbound.UsuarioMovimientos, cur cursorCaptura,
) (lote, error) {
	filtro := `pr.FECHA >= ? AND ` +
		`EXISTS (SELECT 1 FROM MSP_SALDOS_VENTAS s WHERE s.DOCTO_CC_ID = pr.CARGO_DOCTO_CC_ID AND s.ZONA_CLIENTE_ID = ?)`
	args := []any{m.desde, u.ZonaID}
	if cur.id != "" {
		filtro += ` AND (pr.FECHA < ? OR (pr.FECHA = ? AND pr.ID < ?))`
		args = append(args, firebird.ToWallClock(cur.fecha), firebird.ToWallClock(cur.fecha), cur.id)
	} else {
		filtro += ` AND pr.FECHA < ?`
		args = append(args, firebird.ToWallClock(cur.fecha))
	}
	var quien []string
	if u.CobradorID > 0 {
		quien = append(quien, `pr.COBRADOR_ID = ?`)
		args = append(args, u.CobradorID)
	}
	var creadores []any
	for id, uid := range uids {
		if uid == u.UID && u.UID != "" {
			creadores = append(creadores, id)
		}
	}
	if len(creadores) > 0 {
		quien = append(quien, `pr.CREATED_BY IN (`+marcas(len(creadores))+`)`)
		args = append(args, creadores...)
	}
	if len(quien) == 0 {
		return lote{}, nil
	}
	filtro += ` AND (` + strings.Join(quien, ` OR `) + `)`
	todas, err := m.capturas(ctx, uids, filtro+` ORDER BY pr.FECHA DESC, pr.ID DESC ROWS `+strconv.Itoa(lotePagosCandidatos), args)
	if err != nil || len(todas) == 0 {
		return lote{}, err
	}
	ultima := todas[len(todas)-1]
	l := lote{leidas: todas, siguiente: cursorCaptura{fecha: ultima.fecha, id: ultima.id}, mas: len(todas) == lotePagosCandidatos}
	for _, c := range todas {
		if c.esDe(u) {
			l.propias = append(l.propias, c)
		}
	}
	return l, nil
}

// visibleDe valida las capturas contra las sentencias de Actividad y devuelve
// la actividad visible, de la zona y del usuario, que Actividad mostraría
// primero (hora desc, id desc): la hora de Actividad puede no seguir el orden
// de FECHA de la captura, así que se elige entre todas las del lote.
func (m *movimientos) visibleDe(ctx context.Context, u outbound.UsuarioMovimientos, cands []captura) (*domain.Actividad, error) {
	if len(cands) == 0 {
		return nil, nil //nolint:nilnil // nada que validar
	}
	visibles, err := m.visiblesPorCaptura(ctx, u.ZonaID, cands)
	if err != nil {
		return nil, err
	}
	var mejor *domain.Actividad
	for _, c := range cands {
		a, ok := visibles[c.id]
		if !ok || !domain.RegistradaPor(a, domain.UsuarioCobranza{UID: u.UID, CobradorID: u.CobradorID}) {
			continue
		}
		if mejor == nil || a.Hora.After(mejor.Hora) || (a.Hora.Equal(mejor.Hora) && a.ID > mejor.ID) {
			a := a
			mejor = &a
		}
	}
	return mejor, nil
}

// fallbackActividad es la definición misma: lee la actividad de la zona del
// usuario en el rango (las sentencias de Actividad) y se queda con la primera
// de pago que se le atribuye. Sólo se llega aquí tras agotar las vueltas.
func (m *movimientos) fallbackActividad(ctx context.Context, u outbound.UsuarioMovimientos) (*domain.Actividad, error) {
	acts, err := m.repo.ActividadesZona(ctx, u.ZonaID, m.c.Desde, m.c.Hasta)
	if err != nil {
		return nil, err
	}
	var mejor *domain.Actividad
	for _, a := range acts {
		if a.Pago == nil || a.Pago.PagoRecibidoID == "" || !domain.RegistradaPor(a, domain.UsuarioCobranza{UID: u.UID, CobradorID: u.CobradorID}) {
			continue
		}
		if mejor == nil || a.Hora.After(mejor.Hora) || (a.Hora.Equal(mejor.Hora) && a.ID > mejor.ID) {
			a := a
			mejor = &a
		}
	}
	return mejor, nil
}

// visiblesPorCaptura corre las sentencias de Actividad (aplicados y pendientes)
// SÓLO sobre las capturas dadas y devuelve, por id de captura, la actividad que
// Actividad mostraría en la zona. Una captura cancelada, de otra zona, ya
// resuelta o que no es la MIN(pr.ID) de su abono no aparece.
func (m *movimientos) visiblesPorCaptura(ctx context.Context, zona int, cands []captura) (map[string]domain.Actividad, error) {
	ids := make([]any, 0, len(cands))
	var imptes, sinImpte []any
	for _, c := range cands {
		ids = append(ids, c.id)
		switch {
		case c.impte > 0:
			imptes = append(imptes, c.impte)
		case c.docto > 0:
			sinImpte = append(sinImpte, c.docto)
		}
	}
	// Abonos de las capturas ligadas sólo por DOCTO_CC_ID (capturas viejas).
	if len(sinImpte) > 0 {
		fs, err := consultar(ctx, m.q, `SELECT i.IMPTE_DOCTO_CC_ID FROM IMPORTES_DOCTOS_CC i WHERE i.DOCTO_CC_ID IN (`+marcas(len(sinImpte))+`)`,
			sinImpte, func(rows *sql.Rows) (int, error) {
				var n int
				err := rows.Scan(&n)
				return n, err
			})
		if err != nil {
			return nil, err
		}
		for _, n := range fs {
			imptes = append(imptes, n)
		}
	}
	var filas []filaZona
	if len(imptes) > 0 {
		fs, err := leer(ctx, m.q, queryPagosAplicados(`p.IMPTE_DOCTO_CC_ID IN (`+marcas(len(imptes))+`)`), imptes, scanPagoAplicado)
		if err != nil {
			return nil, err
		}
		filas = append(filas, fs...)
	}
	fs, err := leer(ctx, m.q, queryPagosPendientes(`pr.ID IN (`+marcas(len(ids))+`)`), ids, scanPagoPendiente)
	if err != nil {
		return nil, err
	}
	filas = append(filas, fs...)
	visibles := map[string]domain.Actividad{}
	for _, f := range filas {
		if f.clave.zona == zona && f.act.Pago != nil && f.act.Pago.PagoRecibidoID != "" {
			visibles[f.act.Pago.PagoRecibidoID] = f.act
		}
	}
	return visibles, nil
}

// ─── utilidades ──────────────────────────────────────────────────────────────

func consultar[T any](ctx context.Context, q firebird.Querier, query string, args []any,
	scan func(*sql.Rows) (T, error),
) ([]T, error) {
	rows, err := q.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, firebird.MapError(err)
		}
		out = append(out, v)
	}
	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}
	return out, nil
}

func tandas(xs []any) [][]any {
	var out [][]any
	for len(xs) > 0 {
		n := min(tandaMovimientos, len(xs))
		out, xs = append(out, xs[:n]), xs[n:]
	}
	return out
}

func marcas(n int) string { return strings.TrimSuffix(strings.Repeat("?, ", n), ", ") }
