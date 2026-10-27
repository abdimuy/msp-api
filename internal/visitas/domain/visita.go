//nolint:misspell // "IMPORTES_DOCTOS_CC" is the real Microsip table name (Spanish); not a typo of "IMPORTS".
package domain

import (
	"math"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/audit"
)

// Column-width limits matching MSP_VISITAS (migration 000047).
const (
	maxCobradorLength   = 150
	maxTipoVisitaLength = 100
	maxNotaLength       = 10000
)

// fechaFuturaTolerancia is how far into the future FECHA may sit relative to
// the reference "now" before it is rejected as implausible client-clock
// drift. Deliberately generous: an offline visit captured by the mobile app
// may be uploaded hours or days late (no connectivity on the route), and the
// domain must NOT reject a late-but-valid old date — only a date that is
// suspiciously ahead of the server's clock.
const fechaFuturaTolerancia = 48 * time.Hour

// Visita is the writable aggregate root for a cobranza visit captured by the
// mobile app and persisted 1:1 into MSP_VISITAS — a PREEXISTING legacy
// Firebird table created by the old Node backend (~226k rows in test/prod;
// see migration 000047's header comment). It records that a cobrador visited
// a cliente on their route, whether or not the visit produced a payment.
//
// Visita is a Tipo-A CRUD entity per family convention and therefore embeds
// audit.Auditable for consistency with the rest of the codebase. BUT:
// MSP_VISITAS has NO CREATED_AT/UPDATED_AT/CREATED_BY/UPDATED_BY columns —
// the backend Node never modeled them, and this migration deliberately does
// not add them to the legacy table. The embedded audit subrecord is
// therefore IN-MEMORY ONLY:
//
//   - NewVisita stamps it from the caller-supplied Now/CreatedBy so a
//     same-request response can echo a "created_at", but nothing persists it.
//   - RehydrateVisita always returns a zero-valued audit subrecord — there is
//     no column to read it back from, so fabricating one would be dishonest.
//   - The repository (Task 2 of this plan) does not write or read any audit
//     column for this entity.
//
// Contract 3 (visitas P2, spec §5.1) adds two REAL columns, kept apart from
// the in-memory audit subrecord on purpose: UPDATED_AT (the sync cursor) and
// CREATED_BY (the authenticated uploader). Both are nullable — legacy rows
// predate them — so they travel as pointers:
//
//   - updatedAt is NEVER set by NewVisita. The repository stamps it inside the
//     write transaction, after a trivial read that forces the transaction to
//     start (spec §5.4.4-2); a "now" taken before the transaction would let a
//     late commit hide behind the safe mark. RehydrateVisita reads it back.
//   - createdBy is set by NewVisita from CreatedBy (nil when it is uuid.Nil).
//
// The promesa and cita blocks (compromiso.go) are facts of the visit; their
// derived state (vigente, cumplida…) is never stored (I9, E-VIS-035).
type Visita struct {
	id             uuid.UUID
	cobrador       string
	cobradorID     int
	fecha          time.Time
	formaCobroID   int
	lat            float64
	lng            float64
	nota           string
	tipoVisita     TipoVisita
	zonaClienteID  int
	clienteID      int
	impteDoctoCCID *int

	// imagenes are the photos attached to this visita in the SAME request
	// that created it (see AdjuntarImagen). The collection is only ever
	// populated on the write path: RehydrateVisita leaves it nil because
	// GET /v2/visitas/{id} projects only the image IDS (imagen_ids), read
	// separately through VisitasImagenesRepo.ListImagenes and filtered to the
	// ones whose file is on disk (E-VIS-022) — never the Imagen entities
	// themselves.
	imagenes []*Imagen

	promesa   *Promesa
	cita      *Cita
	updatedAt *time.Time
	createdBy *uuid.UUID

	audit audit.Auditable
}

// CrearVisitaParams carries the inputs to NewVisita. ID is the
// client-generated UUID and acts as the idempotency key end-to-end (the
// mobile app mints it offline; the repo — Task 2 — rejects a duplicate
// insert with ErrVisitaYaExiste). Now/CreatedBy seed the in-memory audit
// subrecord only — see the Visita doc comment.
type CrearVisitaParams struct {
	ID             uuid.UUID
	Cobrador       string
	CobradorID     int
	Fecha          time.Time
	FormaCobroID   int
	Lat            float64
	Lng            float64
	Nota           string
	TipoVisita     string
	ZonaClienteID  int
	ClienteID      int
	ImpteDoctoCCID *int
	CreatedBy      uuid.UUID
	Now            time.Time

	// Compromiso (contract 3, spec §5.2.2). All optional and flat, same names
	// as the phone's Room columns. A nil block means "not sent".
	PromesaVentaID       *int
	PromesaFecha         *string
	PromesaMontoCentavos *int64
	CitaFecha            *string
	CitaHora             *string
}

// NewVisita validates the inputs and constructs a fresh Visita. Fecha is the
// client-captured business timestamp (when the cobrador visited); Now is the
// reference instant used both to bound Fecha (ErrVisitaFechaFutura) and to
// seed the in-memory audit subrecord — callers should pass their Clock port's
// Now(), never call time.Now() from inside this package
// (docs/module-standards/DATETIME_HANDLING.md).
func NewVisita(p CrearVisitaParams) (*Visita, error) {
	if p.ID == uuid.Nil {
		return nil, ErrVisitaIDRequerido
	}
	if p.ClienteID <= 0 {
		return nil, ErrVisitaClienteRequerido
	}
	if err := validarCamposInt32(p); err != nil {
		return nil, err
	}
	cobrador, err := requireBounded(p.Cobrador, maxCobradorLength, ErrVisitaCobradorRequerido, ErrVisitaCobradorDemasiadoLargo)
	if err != nil {
		return nil, err
	}
	tipoVisitaRaw, err := requireBounded(p.TipoVisita, maxTipoVisitaLength, ErrVisitaTipoRequerido, ErrVisitaTipoDemasiadoLargo)
	if err != nil {
		return nil, err
	}
	// The WRITE path closes the catalogue. requireBounded has already
	// trimmed and NFC-normalized, which matters: the catalogue literals are
	// NFC, so a decomposed "pagará" from a client would not match without it.
	// The length check above stays as defence in depth even though every
	// catalogue member is well under maxTipoVisitaLength — it keeps an
	// oversized input answering ErrVisitaTipoDemasiadoLargo (the specific
	// error) rather than the generic ErrVisitaTipoInvalido.
	tipoVisita, err := ParseTipoVisita(tipoVisitaRaw)
	if err != nil {
		return nil, err
	}
	if p.Fecha.IsZero() {
		return nil, ErrVisitaFechaRequerida
	}
	if p.Fecha.After(p.Now.Add(fechaFuturaTolerancia)) {
		return nil, ErrVisitaFechaFutura
	}
	nota, err := trimOptionalBounded(p.Nota, maxNotaLength, ErrVisitaNotaDemasiadoLarga)
	if err != nil {
		return nil, err
	}
	// The compromiso blocks are validated AFTER every pre-contract-3 rule, in
	// this order (promesa, then cita): a visit with an old defect and a new
	// one answers the old code first.
	promesa, err := NuevaPromesa(p.PromesaVentaID, p.PromesaFecha, p.PromesaMontoCentavos)
	if err != nil {
		return nil, err
	}
	cita, err := NuevaCita(p.CitaFecha, p.CitaHora)
	if err != nil {
		return nil, err
	}
	var createdBy *uuid.UUID
	if p.CreatedBy != uuid.Nil {
		by := p.CreatedBy
		createdBy = &by
	}

	return &Visita{
		id:             p.ID,
		cobrador:       cobrador,
		cobradorID:     p.CobradorID,
		fecha:          p.Fecha,
		formaCobroID:   p.FormaCobroID,
		lat:            p.Lat,
		lng:            p.Lng,
		nota:           nota,
		tipoVisita:     tipoVisita,
		zonaClienteID:  p.ZonaClienteID,
		clienteID:      p.ClienteID,
		impteDoctoCCID: p.ImpteDoctoCCID,
		promesa:        promesa,
		cita:           cita,
		createdBy:      createdBy,
		audit:          audit.NewAuditable(p.Now, p.CreatedBy),
	}, nil
}

// RehydrateVisitaParams carries the persisted shape of a Visita for
// repository reconstruction — the 11 original MSP_VISITAS business columns
// plus the contract-3 ones (compromiso blocks, UPDATED_AT, CREATED_BY), all
// nil on legacy rows. The blocks arrive already built: the repository builds
// them with NuevaPromesa/NuevaCita or, for a row it cannot parse, leaves them
// nil — this constructor never validates.
type RehydrateVisitaParams struct {
	ID             uuid.UUID
	Cobrador       string
	CobradorID     int
	Fecha          time.Time
	FormaCobroID   int
	Lat            float64
	Lng            float64
	Nota           string
	TipoVisita     string
	ZonaClienteID  int
	ClienteID      int
	ImpteDoctoCCID *int
	Promesa        *Promesa
	Cita           *Cita
	UpdatedAt      *time.Time
	CreatedBy      *uuid.UUID
}

// RehydrateVisita rebuilds a Visita from persistence WITHOUT validation —
// the repo must trust the persisted row was validated on write. The audit
// subrecord is left zero-valued: MSP_VISITAS carries no audit columns to
// rehydrate it from (see the Visita doc comment).
//
// TipoVisita in particular is cast, never parsed. MSP_VISITAS is a legacy
// table with 226k rows written over two years by a backend that enforced no
// catalogue at all — 200 of them hold the empty string, and three retired
// literals account for ~59k more. Validating here would make
// GET /v2/visitas/{id} fail on rows that are perfectly readable, so it does
// not. The catalogue is a WRITE-path rule (NewVisita); this is the read path
// and it accepts anything, exactly as HydrateImagenStorage does for
// StorageKind in the cobranza module.
func RehydrateVisita(p RehydrateVisitaParams) *Visita {
	return &Visita{
		id:             p.ID,
		cobrador:       p.Cobrador,
		cobradorID:     p.CobradorID,
		fecha:          p.Fecha,
		formaCobroID:   p.FormaCobroID,
		lat:            p.Lat,
		lng:            p.Lng,
		nota:           p.Nota,
		tipoVisita:     TipoVisita(p.TipoVisita),
		zonaClienteID:  p.ZonaClienteID,
		clienteID:      p.ClienteID,
		impteDoctoCCID: p.ImpteDoctoCCID,
		promesa:        p.Promesa,
		cita:           p.Cita,
		updatedAt:      copiaTime(p.UpdatedAt),
		createdBy:      copiaUUID(p.CreatedBy),
	}
}

// ─── Getters ────────────────────────────────────────────────────────────────

// ID returns the visita's UUID (idempotency key end-to-end).
func (v *Visita) ID() uuid.UUID { return v.id }

// Cobrador returns the cobrador's free-text name.
func (v *Visita) Cobrador() string { return v.cobrador }

// CobradorID returns the Microsip cobrador_id, or zero if not resolved.
func (v *Visita) CobradorID() int { return v.cobradorID }

// Fecha returns the client-captured visit timestamp (FECHA in DB).
func (v *Visita) Fecha() time.Time { return v.fecha }

// FormaCobroID returns the Microsip forma_cobro_id, or zero if the visit did
// not produce a payment.
func (v *Visita) FormaCobroID() int { return v.formaCobroID }

// Lat returns the latitude where the visit was captured.
func (v *Visita) Lat() float64 { return v.lat }

// Lng returns the longitude where the visit was captured.
func (v *Visita) Lng() float64 { return v.lng }

// Nota returns the cobrador's free-text note. Empty string means NULL/no
// note (MSP_VISITAS.NOTA is nullable).
func (v *Visita) Nota() string { return v.nota }

// TipoVisita returns the visit outcome. On an entity built by NewVisita this
// is always a member of the closed catalogue (see tipo_visita.go). On one
// built by RehydrateVisita it is whatever the row held — legacy rows are read
// back verbatim and are NOT guaranteed to be catalogue members.
func (v *Visita) TipoVisita() TipoVisita { return v.tipoVisita }

// ZonaClienteID returns the cliente's zona at the time of the visit, or zero
// if not resolved.
func (v *Visita) ZonaClienteID() int { return v.zonaClienteID }

// ClienteID returns the Microsip cliente_id visited.
func (v *Visita) ClienteID() int { return v.clienteID }

// ImpteDoctoCCID returns the Microsip IMPORTES_DOCTOS_CC.IMPTE_DOCTO_CC_ID
// linked to this visit's payment, or nil if the visit did not produce one.
func (v *Visita) ImpteDoctoCCID() *int { return v.impteDoctoCCID }

// Promesa returns the promesa block, or nil if the visit carries none.
func (v *Visita) Promesa() *Promesa { return v.promesa }

// Cita returns the cita block, or nil if the visit carries none.
func (v *Visita) Cita() *Cita { return v.cita }

// UpdatedAt returns MSP_VISITAS.UPDATED_AT (UTC), or nil on a legacy row not
// yet backfilled and on a fresh entity (the repository stamps it in the
// transaction — see the Visita doc comment).
func (v *Visita) UpdatedAt() *time.Time { return copiaTime(v.updatedAt) }

// CreatedBy returns the authenticated uploader, or nil on legacy rows.
func (v *Visita) CreatedBy() *uuid.UUID { return copiaUUID(v.createdBy) }

func copiaTime(p *time.Time) *time.Time {
	if p == nil {
		return nil
	}
	t := *p
	return &t
}

func copiaUUID(p *uuid.UUID) *uuid.UUID {
	if p == nil {
		return nil
	}
	u := *p
	return &u
}

// Audit returns a copy of the audit subrecord. IN-MEMORY ONLY for this
// entity — see the Visita doc comment. A Visita built via RehydrateVisita
// always returns a zero-valued Auditable.
func (v *Visita) Audit() audit.Auditable { return v.audit }

// cabeEnInt32 dice si v cabe en una columna INTEGER de Firebird.
func cabeEnInt32(v int) bool { return v >= math.MinInt32 && v <= math.MaxInt32 }

// validarCamposInt32 rechaza los campos base INTEGER que no caben en int32
// (E-VIS-045, E-VIS-046): sin esta regla llegaban al INSERT y salían como un
// 500 del driver. ClienteID ya es > 0 aquí; solo falta su tope.
func validarCamposInt32(p CrearVisitaParams) error {
	switch {
	case p.ClienteID > math.MaxInt32:
		return ErrVisitaClienteIDFueraDeRango
	case !cabeEnInt32(p.CobradorID):
		return ErrVisitaCobradorIDFueraDeRango
	case !cabeEnInt32(p.FormaCobroID):
		return ErrVisitaFormaCobroIDFueraDeRango
	case !cabeEnInt32(p.ZonaClienteID):
		return ErrVisitaZonaClienteIDFueraDeRango
	case p.ImpteDoctoCCID != nil && !cabeEnInt32(*p.ImpteDoctoCCID):
		return ErrVisitaImpteDoctoCCIDFueraDeRango
	}
	return nil
}
