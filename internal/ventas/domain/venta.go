//nolint:misspell // domain vocabulary is Spanish (productos, etc.) per project convention.
package domain

import (
	"iter"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"

	"github.com/abdimuy/msp-api/internal/platform/audit"
)

// maxNotaLength is the byte width of the nota column on MSP_VENTAS.
const maxNotaLength = 500

// Venta is the aggregate root of the ventas module. It snapshots the cliente,
// dirección, vendedores and pricing at the moment of sale, and owns the
// child Combos / Productos / Vendedores / Imagenes collections.
//
// Lifecycle is tracked across three independent dimensions: EstadoRegistro
// (active|deleted), Situacion (borrador→revisada→aprobada→cancelada), and
// Sincronizacion (pendiente→aplicada). A venta is born active/borrador/
// pendiente and is freely editable only while active+borrador. Approval
// (Aprobar) unlocks materialization in Microsip (MarcarAplicada).
type Venta struct {
	id                 uuid.UUID
	clienteID          *int
	cliente            ClienteSnapshot
	direccion          Direccion
	gps                GPSCoords
	fechaVenta         time.Time
	tipoVenta          TipoVenta
	montos             MontoSnapshot
	planCredito        *PlanCredito
	diaCobranza        *DiaCobranza
	nota               *string
	estado             EstadoRegistro
	situacion          Situacion
	sincroniza         Sincronizacion
	microsipDoctoPVID  *int
	microsipFolio      *string
	microsipAplicadaAt *time.Time
	combos             []*Combo
	productos          []*Producto
	vendedores         []*Vendedor
	imagenes           []*Imagen
	audit              audit.Auditable
	cancelacion        *Cancelacion
	aprobacion         *Aprobacion
	version            int // current/effective version — what the next write will persist.
	persistedVersion   int // version this aggregate believes is currently on disk — the CAS precondition.
	pendingEvents      []Event
}

// CrearVentaProductoInput is one producto line submitted to CrearVenta.
type CrearVentaProductoInput struct {
	ID             uuid.UUID
	ArticuloID     int
	Articulo       string
	Cantidad       decimal.Decimal
	Precios        MontoSnapshot
	ComboID        *uuid.UUID
	AlmacenOrigen  *int
	AlmacenDestino *int
}

// CrearVentaComboInput is one combo submitted to CrearVenta.
type CrearVentaComboInput struct {
	ID             uuid.UUID
	Nombre         string
	Precios        MontoSnapshot
	Cantidad       decimal.Decimal
	AlmacenOrigen  int
	AlmacenDestino int
}

// CrearVentaVendedorInput is one vendedor submitted to CrearVenta.
type CrearVentaVendedorInput struct {
	ID        uuid.UUID
	UsuarioID uuid.UUID
	Email     string
	Nombre    string
}

// CrearVentaParams aggregates every field needed to build a fresh Venta.
// Montos (header totals) are no longer accepted here — they are derived
// automatically from the line items via recomputarMontos.
type CrearVentaParams struct {
	ID          uuid.UUID
	ClienteID   *int
	Cliente     ClienteSnapshot
	Direccion   Direccion
	GPS         GPSCoords
	FechaVenta  time.Time
	TipoVenta   TipoVenta
	PlanCredito *PlanCredito
	DiaCobranza *DiaCobranza
	Nota        *string
	Combos      []CrearVentaComboInput
	Productos   []CrearVentaProductoInput
	Vendedores  []CrearVentaVendedorInput
	CreatedBy   uuid.UUID
	Now         time.Time
}

// CrearVenta validates the inputs, builds the aggregate in StatusBorrador,
// and emits a VentaCreadaEvent.
func CrearVenta(p CrearVentaParams) (*Venta, error) {
	if err := validateHeader(p); err != nil {
		return nil, err
	}
	if err := validateCreditoCoherencia(p); err != nil {
		return nil, err
	}
	nota, err := validateNota(p.Nota)
	if err != nil {
		return nil, err
	}
	combos, productos, vendedores, err := buildChildren(p)
	if err != nil {
		return nil, err
	}
	if err := validateProductoComboReferences(productos, combos); err != nil {
		return nil, err
	}
	v := &Venta{
		id:          p.ID,
		clienteID:   p.ClienteID,
		cliente:     p.Cliente,
		direccion:   p.Direccion,
		gps:         p.GPS,
		fechaVenta:  p.FechaVenta,
		tipoVenta:   p.TipoVenta,
		planCredito: p.PlanCredito,
		diaCobranza: p.DiaCobranza,
		nota:        nota,
		estado:      EstadoActive,
		situacion:   SituacionBorrador,
		sincroniza:  SincronizacionPendiente,
		combos:      combos,
		productos:   productos,
		vendedores:  vendedores,
		imagenes:    nil,
		audit:       audit.NewAuditable(p.Now, p.CreatedBy),
	}
	if err := v.instalarLineas(combos, productos); err != nil {
		return nil, err
	}
	v.pendingEvents = []Event{NewVentaCreadaEvent(v.id, v.tipoVenta, p.CreatedBy, p.Now)}
	return v, nil
}

// validateHeader checks the venta header invariants that do not depend on
// the CONTADO/CREDITO coherence rules.
func validateHeader(p CrearVentaParams) error {
	if !p.TipoVenta.IsValid() {
		return ErrTipoVentaInvalido
	}
	if p.FechaVenta.IsZero() {
		return ErrFechaVentaZero
	}
	if p.Cliente.Nombre().IsZero() {
		return ErrNombreClienteRequerido
	}
	if len(p.Productos) == 0 {
		return ErrVentaProductosVacios
	}
	if len(p.Vendedores) == 0 {
		return ErrVentaVendedoresVacios
	}
	return nil
}

// validateCreditoCoherencia replicates CK_MSP_VENTAS_TIPO_CREDITO_COHERENTE
// and CK_MSP_VENTAS_DIA_COBRANZA_COHERENTE.
func validateCreditoCoherencia(p CrearVentaParams) error {
	switch p.TipoVenta {
	case TipoVentaContado:
		if p.PlanCredito != nil || p.DiaCobranza != nil {
			return ErrPlanCreditoNoPermitidoEnContado
		}
		return nil
	case TipoVentaCredito:
		if p.PlanCredito == nil {
			return ErrPlanCreditoRequiredEnCredito
		}
		if p.DiaCobranza == nil {
			return ErrDiaCobranzaRequeridoEnCredito
		}
		return validateDiaCobranzaForFrec(p.PlanCredito.FrecPago(), p.DiaCobranza)
	}
	return ErrTipoVentaInvalido
}

// validateDiaCobranzaForFrec enforces the (frec_pago, dia_cobranza) coherence
// matrix mirrored from CK_MSP_VENTAS_DIA_COBRANZA_COHERENTE.
func validateDiaCobranzaForFrec(frec FrecPago, dc *DiaCobranza) error {
	switch frec {
	case FrecPagoSemanal:
		if !dc.IsSemana() || dc.IsMes() {
			return ErrDiaCobranzaIncoherenteSemanal
		}
		return nil
	case FrecPagoQuincenal, FrecPagoMensual:
		if dc.IsSemana() == dc.IsMes() {
			return ErrDiaCobranzaIncoherenteQuincenalMensual
		}
		return nil
	}
	return ErrFrecPagoInvalida
}

// validateNota normalizes the optional nota field: folds to ALL CAPS
// (Microsip convention for captured text), trims, and length-checks. Returns
// the trimmed pointer (nil when blank).
func validateNota(p *string) (*string, error) {
	return trimOptionalBoundedUpper(p, maxNotaLength, ErrNotaDemasiadoLarga)
}

// validateProductoComboReferences ensures every Producto.ComboID points to
// a Combo present in the venta's combos slice.
func validateProductoComboReferences(productos []*Producto, combos []*Combo) error {
	if len(productos) == 0 {
		return nil
	}
	known := make(map[uuid.UUID]struct{}, len(combos))
	for _, c := range combos {
		known[c.ID()] = struct{}{}
	}
	for _, p := range productos {
		cid := p.ComboID()
		if cid == nil {
			continue
		}
		if _, ok := known[*cid]; !ok {
			return ErrProductoComboReferenciaInvalida
		}
	}
	return nil
}

// buildChildren constructs the child collections in one shot.
func buildChildren(p CrearVentaParams) ([]*Combo, []*Producto, []*Vendedor, error) {
	combos, err := buildCombos(p.Combos, p.CreatedBy, p.Now)
	if err != nil {
		return nil, nil, nil, err
	}
	productos, err := buildProductos(p.Productos, p.CreatedBy, p.Now)
	if err != nil {
		return nil, nil, nil, err
	}
	vendedores, err := buildVendedores(p.Vendedores, p.CreatedBy, p.Now)
	if err != nil {
		return nil, nil, nil, err
	}
	return combos, productos, vendedores, nil
}

// buildCombos materializes the combo entities from the input rows.
func buildCombos(in []CrearVentaComboInput, createdBy uuid.UUID, now time.Time) ([]*Combo, error) {
	out := make([]*Combo, 0, len(in))
	for _, c := range in {
		combo, err := newCombo(NewComboParams{
			ID: c.ID, Nombre: c.Nombre, Precios: c.Precios,
			Cantidad:       c.Cantidad,
			AlmacenOrigen:  c.AlmacenOrigen,
			AlmacenDestino: c.AlmacenDestino,
			CreatedBy:      createdBy, Now: now,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, combo)
	}
	return out, nil
}

// buildProductos materializes the producto entities from the input rows.
func buildProductos(in []CrearVentaProductoInput, createdBy uuid.UUID, now time.Time) ([]*Producto, error) {
	out := make([]*Producto, 0, len(in))
	for _, pr := range in {
		producto, err := newProducto(NewProductoParams{
			ID:             pr.ID,
			ArticuloID:     pr.ArticuloID,
			Articulo:       pr.Articulo,
			Cantidad:       pr.Cantidad,
			Precios:        pr.Precios,
			ComboID:        pr.ComboID,
			AlmacenOrigen:  pr.AlmacenOrigen,
			AlmacenDestino: pr.AlmacenDestino,
			CreatedBy:      createdBy,
			Now:            now,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, producto)
	}
	return out, nil
}

// buildVendedores materializes the vendedor entities from the input rows.
func buildVendedores(in []CrearVentaVendedorInput, createdBy uuid.UUID, now time.Time) ([]*Vendedor, error) {
	out := make([]*Vendedor, 0, len(in))
	for _, v := range in {
		snapshot, err := NewVendedorSnapshot(NewVendedorSnapshotParams{
			UsuarioID: v.UsuarioID,
			Email:     v.Email,
			Nombre:    v.Nombre,
		})
		if err != nil {
			return nil, err
		}
		out = append(out, newVendedor(NewVendedorParams{
			ID: v.ID, Snapshot: snapshot, CreatedBy: createdBy, Now: now,
		}))
	}
	return out, nil
}

// HydrateVentaParams carries the persisted shape of a Venta for repository
// reconstruction.
type HydrateVentaParams struct {
	ID                 uuid.UUID
	ClienteID          *int
	Cliente            ClienteSnapshot
	Direccion          Direccion
	GPS                GPSCoords
	FechaVenta         time.Time
	TipoVenta          TipoVenta
	Montos             MontoSnapshot
	PlanCredito        *PlanCredito
	DiaCobranza        *DiaCobranza
	Nota               *string
	Estado             EstadoRegistro
	Situacion          Situacion
	Sincronizacion     Sincronizacion
	MicrosipDoctoPVID  *int
	MicrosipFolio      *string
	MicrosipAplicadaAt *time.Time
	Combos             []*Combo
	Productos          []*Producto
	Vendedores         []*Vendedor
	Imagenes           []*Imagen
	Cancelacion        *Cancelacion
	Aprobacion         *Aprobacion
	Version            int
	CreatedAt          time.Time
	UpdatedAt          time.Time
	CreatedBy          uuid.UUID
	UpdatedBy          uuid.UUID
}

// HydrateVenta rebuilds a Venta from persistence without validation.
func HydrateVenta(p HydrateVentaParams) *Venta {
	return &Venta{
		id:                 p.ID,
		clienteID:          p.ClienteID,
		cliente:            p.Cliente,
		direccion:          p.Direccion,
		gps:                p.GPS,
		fechaVenta:         p.FechaVenta,
		tipoVenta:          p.TipoVenta,
		montos:             p.Montos,
		planCredito:        p.PlanCredito,
		diaCobranza:        p.DiaCobranza,
		nota:               p.Nota,
		estado:             p.Estado,
		situacion:          p.Situacion,
		sincroniza:         p.Sincronizacion,
		microsipDoctoPVID:  p.MicrosipDoctoPVID,
		microsipFolio:      p.MicrosipFolio,
		microsipAplicadaAt: p.MicrosipAplicadaAt,
		combos:             p.Combos,
		productos:          p.Productos,
		vendedores:         p.Vendedores,
		imagenes:           p.Imagenes,
		audit:              audit.HydrateAuditable(p.CreatedAt, p.UpdatedAt, p.CreatedBy, p.UpdatedBy),
		cancelacion:        p.Cancelacion,
		aprobacion:         p.Aprobacion,
		version:            p.Version,
		persistedVersion:   p.Version,
	}
}

// ─── Accessors ─────────────────────────────────────────────────────────────

// ID returns the venta's primary key.
func (v *Venta) ID() uuid.UUID { return v.id }

// ClienteID returns the optional Microsip cliente identifier.
func (v *Venta) ClienteID() *int { return v.clienteID }

// ValidarZonaCoincideMicrosip returns ErrVentaZonaNoCoincideCliente when the
// venta's zona_cliente_id differs from the given Microsip zona. Returns nil if
// zona is not set on the venta (defensive; apply path guards this earlier).
func (v *Venta) ValidarZonaCoincideMicrosip(zonaMicrosip int) error {
	if v.direccion.ZonaClienteID() == nil {
		return nil
	}
	if *v.direccion.ZonaClienteID() != zonaMicrosip {
		return ErrVentaZonaNoCoincideCliente
	}
	return nil
}

// Cliente returns the cliente snapshot.
func (v *Venta) Cliente() ClienteSnapshot { return v.cliente }

// Direccion returns the dirección snapshot.
func (v *Venta) Direccion() Direccion { return v.direccion }

// GPS returns the gps coordinates.
func (v *Venta) GPS() GPSCoords { return v.gps }

// FechaVenta returns the sale timestamp.
func (v *Venta) FechaVenta() time.Time { return v.fechaVenta }

// TipoVenta returns the sale type.
func (v *Venta) TipoVenta() TipoVenta { return v.tipoVenta }

// Montos returns the three-price monto snapshot.
func (v *Venta) Montos() MontoSnapshot { return v.montos }

// PlanCredito returns the credit plan or nil for CONTADO ventas.
func (v *Venta) PlanCredito() *PlanCredito { return v.planCredito }

// DiaCobranza returns the cobranza day VO or nil for CONTADO ventas.
func (v *Venta) DiaCobranza() *DiaCobranza { return v.diaCobranza }

// Nota returns the optional free-form note.
func (v *Venta) Nota() *string { return v.nota }

// Estado returns the technical existence dimension (active|deleted).
func (v *Venta) Estado() EstadoRegistro { return v.estado }

// Situacion returns the business-lifecycle dimension.
func (v *Venta) Situacion() Situacion { return v.situacion }

// Sincronizacion returns the Microsip-integration dimension.
func (v *Venta) Sincronizacion() Sincronizacion { return v.sincroniza }

// MicrosipDoctoPVID returns the DOCTOS_PV id produced by materialization, or
// nil when the venta has not been applied.
func (v *Venta) MicrosipDoctoPVID() *int { return v.microsipDoctoPVID }

// MicrosipFolio returns the Microsip folio produced by materialization, or nil
// when the venta has not been applied.
func (v *Venta) MicrosipFolio() *string { return v.microsipFolio }

// MicrosipAplicadaAt returns the moment the venta was materialized, or nil.
func (v *Venta) MicrosipAplicadaAt() *time.Time { return v.microsipAplicadaAt }

// IsAplicada reports whether the venta has been materialized in Microsip.
func (v *Venta) IsAplicada() bool { return v.sincroniza == SincronizacionAplicada }

// Audit returns a copy of the audit subrecord.
func (v *Venta) Audit() audit.Auditable { return v.audit }

// Cancelacion returns the cancellation record or nil when not canceled.
func (v *Venta) Cancelacion() *Cancelacion { return v.cancelacion }

// Aprobacion returns the approval record or nil when not approved.
func (v *Venta) Aprobacion() *Aprobacion { return v.aprobacion }

// Version returns the current/effective optimistic-concurrency counter: it
// starts at 0 for a freshly created venta (or at the persisted value for a
// hydrated one) and increments by exactly 1 on every mutation that routes
// through markUpdated (every edit mutator and every lifecycle transition).
// This is the value the next INSERT/UPDATE will write.
func (v *Venta) Version() int { return v.version }

// PersistedVersion returns the version this aggregate currently believes is
// on disk — the compare-and-swap precondition the repository binds into the
// WHERE clause of its INSERT/UPDATE. It equals Version() right after
// construction (CrearVenta: 0; HydrateVenta: the value read from the row) and
// stays pinned there across any number of in-memory mutations until
// MarkVersionPersisted confirms a write actually landed. This split — rather
// than deriving the precondition as Version()-1 — is what lets a single
// aggregate survive (a) several mutators applied before its first Save, and
// (b) several real Update calls in a row without an intervening FindByID:
// both are exercised by this module's own repository tests.
func (v *Venta) PersistedVersion() int { return v.persistedVersion }

// MarkVersionPersisted confirms that the aggregate's current Version() was
// just written to MSP_VENTAS.VERSION successfully, syncing PersistedVersion
// to match. Called by the repository — never by domain or app code — after
// every successful Save/Update/UpdateHeader/UpdateCliente/touchHeader.
func (v *Venta) MarkVersionPersisted() { v.persistedVersion = v.version }

// IsCanceled reports whether the venta has been canceled.
func (v *Venta) IsCanceled() bool { return v.situacion == SituacionCancelada }

// puedeEditarse reports whether the venta is in a state that accepts edits.
// Only an active venta in 'borrador' allows edits — revisada, aprobada and
// cancelada are terminal for the purposes of mutation.
func (v *Venta) puedeEditarse() bool {
	return v.estado == EstadoActive && v.situacion == SituacionBorrador
}

// checkVersion enforces the optional optimistic-concurrency precondition an
// HTTP caller supplies via If-Match. A nil expected means "no precondition
// sent" and always passes — this is deliberate, not a gap: the desktop app
// does not send If-Match today and must keep working unchanged, so an
// absent precondition can never be treated as "expected version 0" or as a
// blind-write rejection. See
// docs/superpowers/plans/2026-09-21-editar-venta-nivel-2.md, Eje 3.
//
// Compares against PersistedVersion(), not Version(): PersistedVersion is
// what the caller actually read (see its doc comment) and stays pinned
// across any in-memory mutations that have not yet reached a repository
// write, which is exactly the basis an If-Match precondition is checked
// against.
//
// Callers must run this AFTER puedeEditarse() returns ErrVentaNoEditable,
// never before: a venta that already left borrador must answer 409, even
// against a stale If-Match, or the caller would retry a write that can
// never succeed once the state guard evaluates. See
// TestVenta_ExpectedVersion_GuardOrder_EstadoAntesQueVersion.
func (v *Venta) checkVersion(expected *int) error {
	if expected == nil {
		return nil
	}
	if *expected != v.persistedVersion {
		return ErrVentaVersionConflicto
	}
	return nil
}

// markUpdated stamps the audit trail AND bumps the optimistic-concurrency
// counter in the same place, so the two can never drift apart: every write
// this aggregate will ever persist is both audited and versioned. Every edit
// mutator and every lifecycle transition routes its "I just changed this
// venta" moment through this single helper instead of calling
// v.audit.MarkUpdated directly.
//
// Any number of calls may accumulate before the aggregate is ever persisted
// (Version() simply keeps climbing) — the repository's compare-and-swap does
// not assume "exactly one call per write"; see PersistedVersion and
// MarkVersionPersisted. Methods that mutate the in-memory aggregate without
// ever reaching a repository UPDATE on MSP_VENTAS — AdjuntarImagen,
// EliminarImagen, AsignarClienteMicrosip — deliberately do NOT call this
// helper; they keep calling v.audit.MarkUpdated directly, unchanged.
func (v *Venta) markUpdated(by uuid.UUID) {
	v.audit.MarkUpdated(by)
	v.version++
}

// ─── Read-only child iterators ─────────────────────────────────────────────

// Combos returns an iterator over the combos of this venta.
func (v *Venta) Combos() iter.Seq[*Combo] {
	return func(yield func(*Combo) bool) {
		for _, c := range v.combos {
			if !yield(c) {
				return
			}
		}
	}
}

// Productos returns an iterator over the productos of this venta.
func (v *Venta) Productos() iter.Seq[*Producto] {
	return func(yield func(*Producto) bool) {
		for _, p := range v.productos {
			if !yield(p) {
				return
			}
		}
	}
}

// Vendedores returns an iterator over the vendedores of this venta.
func (v *Venta) Vendedores() iter.Seq[*Vendedor] {
	return func(yield func(*Vendedor) bool) {
		for _, vd := range v.vendedores {
			if !yield(vd) {
				return
			}
		}
	}
}

// Imagenes returns an iterator over the imágenes of this venta.
func (v *Venta) Imagenes() iter.Seq[*Imagen] {
	return func(yield func(*Imagen) bool) {
		for _, i := range v.imagenes {
			if !yield(i) {
				return
			}
		}
	}
}

// CombosCount returns the number of combos.
func (v *Venta) CombosCount() int { return len(v.combos) }

// ProductosCount returns the number of productos.
func (v *Venta) ProductosCount() int { return len(v.productos) }

// VendedoresCount returns the number of vendedores.
func (v *Venta) VendedoresCount() int { return len(v.vendedores) }

// ImagenesCount returns the number of imágenes.
func (v *Venta) ImagenesCount() int { return len(v.imagenes) }

// CombosForRepo returns the live combos slice. Intended for the repository
// layer only — callers must not mutate the returned slice.
func (v *Venta) CombosForRepo() []*Combo { return v.combos }

// ProductosForRepo returns the live productos slice. Repo-only, do not
// mutate.
func (v *Venta) ProductosForRepo() []*Producto { return v.productos }

// VendedoresForRepo returns the live vendedores slice. Repo-only, do not
// mutate.
func (v *Venta) VendedoresForRepo() []*Vendedor { return v.vendedores }

// ImagenesForRepo returns the live imagenes slice. Repo-only, do not mutate.
func (v *Venta) ImagenesForRepo() []*Imagen { return v.imagenes }

// ─── Mutators ──────────────────────────────────────────────────────────────

// AdjuntarImagenParams aggregates the inputs to AdjuntarImagen.
type AdjuntarImagenParams struct {
	ID          uuid.UUID
	Storage     ImagenStorage
	Mime        string
	SizeBytes   int64
	Descripcion *string
	By          uuid.UUID
	Now         time.Time
}

// AdjuntarImagen attaches a fresh imagen to the venta and emits an
// ImagenAdjuntadaEvent. Refuses to mutate a canceled venta.
func (v *Venta) AdjuntarImagen(p AdjuntarImagenParams) (*Imagen, error) {
	if v.IsCanceled() {
		return nil, ErrVentaCanceladaInmutable
	}
	img, err := newImagen(NewImagenParams{
		ID:          p.ID,
		Storage:     p.Storage,
		Mime:        p.Mime,
		SizeBytes:   p.SizeBytes,
		Descripcion: p.Descripcion,
		CreatedBy:   p.By,
		Now:         p.Now,
	})
	if err != nil {
		return nil, err
	}
	v.imagenes = append(v.imagenes, img)
	v.audit.MarkUpdated(p.By)
	v.pendingEvents = append(v.pendingEvents, NewImagenAdjuntadaEvent(NewImagenAdjuntadaEventParams{
		VentaID:    v.id,
		ImagenID:   img.ID(),
		StorageKey: img.Storage().Key(),
		Mime:       img.Mime(),
		SizeBytes:  img.SizeBytes(),
		Now:        p.Now,
	}))
	return img, nil
}

// EliminarImagen removes the imagen with the given ID and emits an
// ImagenEliminadaEvent. Refuses to mutate a canceled venta.
func (v *Venta) EliminarImagen(id, by uuid.UUID, now time.Time) error {
	if v.IsCanceled() {
		return ErrVentaCanceladaInmutable
	}
	idx := -1
	for i, img := range v.imagenes {
		if img.ID() == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		return ErrImagenNotFound
	}
	v.imagenes = append(v.imagenes[:idx], v.imagenes[idx+1:]...)
	v.audit.MarkUpdated(by)
	v.pendingEvents = append(v.pendingEvents, NewImagenEliminadaEvent(v.id, id, now))
	return nil
}

// Cancelar soft-cancels the venta and transitions SITUACION to cancelada.
//
// Any non-canceled situación (borrador, revisada, aprobada) may be canceled.
// An already-canceled venta returns ErrVentaYaCancelada. A venta already
// materialized in Microsip returns ErrVentaYaAplicada — reversing an applied
// venta requires reversing the DOCTOS_PV documents, which is out of scope for
// this flow.
func (v *Venta) Cancelar(reason string, by uuid.UUID, now time.Time) error {
	if v.IsCanceled() {
		return ErrVentaYaCancelada
	}
	if v.IsAplicada() {
		return ErrVentaYaAplicada
	}
	c, err := NewCancelacion(now, by, reason)
	if err != nil {
		return err
	}
	v.cancelacion = &c
	v.situacion = SituacionCancelada
	v.markUpdated(by)
	v.pendingEvents = append(v.pendingEvents, NewVentaCanceladaEvent(v.id, by, strings.TrimSpace(reason), now))
	return nil
}

// EnviarARevision transitions the venta from 'borrador' to 'revisada'.
// Returns ErrVentaNoEnviableARevision from any other situación.
func (v *Venta) EnviarARevision(by uuid.UUID, now time.Time) error {
	if v.estado != EstadoActive || v.situacion != SituacionBorrador {
		return ErrVentaNoEnviableARevision
	}
	v.situacion = SituacionRevisada
	v.markUpdated(by)
	v.pendingEvents = append(v.pendingEvents, NewVentaEnviadaARevisionEvent(v.id, by, now))
	return nil
}

// Aprobar transitions the venta from 'revisada' to 'aprobada' and records the
// Aprobacion. Returns ErrVentaNoAprobable from any other situación.
func (v *Venta) Aprobar(by uuid.UUID, now time.Time) error {
	if v.estado != EstadoActive || v.situacion != SituacionRevisada {
		return ErrVentaNoAprobable
	}
	a, err := NewAprobacion(now, by)
	if err != nil {
		return err
	}
	v.aprobacion = &a
	v.situacion = SituacionAprobada
	v.markUpdated(by)
	v.pendingEvents = append(v.pendingEvents, NewVentaAprobadaEvent(v.id, by, now))
	return nil
}

// RegresarABorrador transitions the venta from 'revisada' back to 'borrador'
// (review rejection) and clears any pending Aprobacion. Returns
// ErrVentaNoRegresableABorrador from any other situación.
func (v *Venta) RegresarABorrador(by uuid.UUID, now time.Time) error {
	if v.estado != EstadoActive ||
		(v.situacion != SituacionRevisada && v.situacion != SituacionAprobada) ||
		v.sincroniza == SincronizacionAplicada {
		return ErrVentaNoRegresableABorrador
	}
	v.situacion = SituacionBorrador
	v.aprobacion = nil
	v.markUpdated(by)
	v.pendingEvents = append(v.pendingEvents, NewVentaRegresadaABorradorEvent(v.id, by, now))
	return nil
}

// MarcarAplicada records a successful materialization in Microsip: it sets
// SINCRONIZACION to aplicada and stores the artifact triple (docto id, folio,
// timestamp). Only valid for an active, aprobada, pendiente venta — otherwise
// returns ErrVentaNoAplicable. An empty doctoID or folio returns
// ErrMicrosipArtefactosRequeridos.
func (v *Venta) MarcarAplicada(doctoID int, folio string, at time.Time, by uuid.UUID) error {
	if v.estado != EstadoActive || v.situacion != SituacionAprobada || v.sincroniza != SincronizacionPendiente {
		return ErrVentaNoAplicable
	}
	folio = strings.TrimSpace(folio)
	if doctoID <= 0 || folio == "" {
		return ErrMicrosipArtefactosRequeridos
	}
	atCopy := at
	v.sincroniza = SincronizacionAplicada
	v.microsipDoctoPVID = &doctoID
	v.microsipFolio = &folio
	v.microsipAplicadaAt = &atCopy
	v.markUpdated(by)
	v.pendingEvents = append(v.pendingEvents, NewVentaAplicadaEvent(v.id, doctoID, folio, by, at))
	return nil
}

// AsignarClienteMicrosip links the venta to the Microsip CLIENTE_ID that was
// just created for it. Only valid when ClienteID is nil — re-assignment is not
// permitted. Unlike ActualizarCliente this mutator does NOT require
// SituacionBorrador; it is called during AplicarVenta while the venta is
// already SituacionAprobada.
//
// Returns ErrClienteIDInvalido if id <= 0.
// Returns ErrClienteYaAsignado if a cliente_id is already set.
func (v *Venta) AsignarClienteMicrosip(id int, by uuid.UUID) error {
	if id <= 0 {
		return ErrClienteIDInvalido
	}
	if v.clienteID != nil {
		return ErrClienteYaAsignado
	}
	v.clienteID = &id
	v.audit.MarkUpdated(by)
	return nil
}

// ─── Edit methods (only valid in StatusBorrador) ───────────────────────────

// ActualizarHeaderParams carries the editable header fields. TipoVenta is
// intentionally absent — changing CONTADO↔CREDITO requires cancel + recreate.
// Montos is intentionally absent — header totals are derived from line items
// via recomputarMontos; ActualizarHeader never mutates montos directly.
type ActualizarHeaderParams struct {
	Direccion       Direccion
	GPS             GPSCoords
	FechaVenta      time.Time
	PlanCredito     *PlanCredito
	DiaCobranza     *DiaCobranza
	Nota            *string
	By              uuid.UUID
	Now             time.Time
	ExpectedVersion *int
}

// ActualizarHeader mutates the venta's header fields. Only valid while the
// venta is in StatusBorrador; emits VentaHeaderActualizadoEvent.
func (v *Venta) ActualizarHeader(p ActualizarHeaderParams) error {
	if !v.puedeEditarse() {
		return ErrVentaNoEditable
	}
	if err := v.checkVersion(p.ExpectedVersion); err != nil {
		return err
	}
	if p.FechaVenta.IsZero() {
		return ErrFechaVentaZero
	}
	if err := validateCreditoCoherenciaForTipo(v.tipoVenta, p.PlanCredito, p.DiaCobranza); err != nil {
		return err
	}
	nota, err := validateNota(p.Nota)
	if err != nil {
		return err
	}
	v.direccion = p.Direccion
	v.gps = p.GPS
	v.fechaVenta = p.FechaVenta
	v.planCredito = p.PlanCredito
	v.diaCobranza = p.DiaCobranza
	v.nota = nota
	v.markUpdated(p.By)
	v.pendingEvents = append(v.pendingEvents, NewVentaHeaderActualizadoEvent(v.id, p.By, p.Now))
	return nil
}

// validateCreditoCoherenciaForTipo is the post-creation variant of
// validateCreditoCoherencia: it takes the existing TipoVenta and the new
// plan/dia values rather than a CrearVentaParams.
func validateCreditoCoherenciaForTipo(tipo TipoVenta, plan *PlanCredito, dia *DiaCobranza) error {
	switch tipo {
	case TipoVentaContado:
		if plan != nil || dia != nil {
			return ErrPlanCreditoNoPermitidoEnContado
		}
		return nil
	case TipoVentaCredito:
		if plan == nil {
			return ErrPlanCreditoRequiredEnCredito
		}
		if dia == nil {
			return ErrDiaCobranzaRequeridoEnCredito
		}
		return validateDiaCobranzaForFrec(plan.FrecPago(), dia)
	}
	return ErrTipoVentaInvalido
}

// ActualizarClienteParams carries the editable cliente fields.
type ActualizarClienteParams struct {
	ClienteID       *int
	Cliente         ClienteSnapshot
	By              uuid.UUID
	Now             time.Time
	ExpectedVersion *int
}

// ActualizarCliente mutates the venta's cliente snapshot and optional
// cliente_id link. Only valid in StatusBorrador.
func (v *Venta) ActualizarCliente(p ActualizarClienteParams) error {
	if !v.puedeEditarse() {
		return ErrVentaNoEditable
	}
	if err := v.checkVersion(p.ExpectedVersion); err != nil {
		return err
	}
	if p.Cliente.Nombre().IsZero() {
		return ErrNombreClienteRequerido
	}
	v.clienteID = p.ClienteID
	v.cliente = p.Cliente
	v.markUpdated(p.By)
	v.pendingEvents = append(v.pendingEvents, NewVentaClienteActualizadoEvent(v.id, p.By, p.Now))
	return nil
}

// ReemplazarProductosParams carries the new productos and combos. Because
// productos may reference combos via combo_id, both collections must be
// replaced atomically.
type ReemplazarProductosParams struct {
	Productos       []CrearVentaProductoInput
	By              uuid.UUID
	Now             time.Time
	ExpectedVersion *int
}

// ReemplazarProductos replaces the productos collection wholesale. The
// existing combos collection is preserved; producto.combo_id references
// must still resolve to a known combo.
func (v *Venta) ReemplazarProductos(p ReemplazarProductosParams) error {
	if !v.puedeEditarse() {
		return ErrVentaNoEditable
	}
	if err := v.checkVersion(p.ExpectedVersion); err != nil {
		return err
	}
	if len(p.Productos) == 0 {
		return ErrVentaProductosVacios
	}
	productos, err := buildProductos(p.Productos, p.By, p.Now)
	if err != nil {
		return err
	}
	if err := validateProductoComboReferences(productos, v.combos); err != nil {
		return err
	}
	if err := v.instalarLineas(v.combos, productos); err != nil {
		return err
	}
	v.markUpdated(p.By)
	v.pendingEvents = append(v.pendingEvents, NewVentaProductosReemplazadosEvent(v.id, len(productos), p.By, p.Now))
	return nil
}

// ReemplazarCombosParams carries the new combos collection.
type ReemplazarCombosParams struct {
	Combos          []CrearVentaComboInput
	By              uuid.UUID
	Now             time.Time
	ExpectedVersion *int
}

// ReemplazarCombos replaces the combos collection wholesale. Productos that
// reference dropped combos become invalid — callers must reemplazar
// productos in the same transaction or this method will return
// ErrProductoComboReferenciaInvalida.
func (v *Venta) ReemplazarCombos(p ReemplazarCombosParams) error {
	if !v.puedeEditarse() {
		return ErrVentaNoEditable
	}
	if err := v.checkVersion(p.ExpectedVersion); err != nil {
		return err
	}
	combos, err := buildCombos(p.Combos, p.By, p.Now)
	if err != nil {
		return err
	}
	if err := validateProductoComboReferences(v.productos, combos); err != nil {
		return err
	}
	if err := v.instalarLineas(combos, v.productos); err != nil {
		return err
	}
	v.markUpdated(p.By)
	v.pendingEvents = append(v.pendingEvents, NewVentaCombosReemplazadosEvent(v.id, len(combos), p.By, p.Now))
	return nil
}

// ReemplazarLineasParams carries BOTH line-item collections of a venta so
// they can be replaced as one unit.
type ReemplazarLineasParams struct {
	Combos          []CrearVentaComboInput
	Productos       []CrearVentaProductoInput
	By              uuid.UUID
	Now             time.Time
	ExpectedVersion *int
}

// ReemplazarLineas replaces the combos AND productos collections wholesale in
// a single step, validating producto.combo_id references against the FINAL
// state of both collections rather than against a half-applied mix.
//
// This is the only mutator that can express "drop this combo and create a new
// one, moving its productos to the new id": ReemplazarCombos alone rejects it
// because the still-current productos point at the dropped combo, and
// ReemplazarProductos alone rejects it because the new combo does not exist
// yet. Neither ordering of the two single-collection mutators can succeed —
// the two collections have to move together.
//
// Both collections are replaced unconditionally: an empty Combos slice drops
// every combo (and, since the caller must send the productos that survive,
// their children go with them). An empty Productos slice is rejected with
// ErrVentaProductosVacios — a venta always has at least one producto.
//
// Emits BOTH VentaCombosReemplazadosEvent and VentaProductosReemplazadosEvent
// so the outbox timeline and the search reindex behave exactly as they do for
// the two single-collection endpoints.
func (v *Venta) ReemplazarLineas(p ReemplazarLineasParams) error {
	if !v.puedeEditarse() {
		return ErrVentaNoEditable
	}
	if err := v.checkVersion(p.ExpectedVersion); err != nil {
		return err
	}
	if len(p.Productos) == 0 {
		return ErrVentaProductosVacios
	}
	combos, err := buildCombos(p.Combos, p.By, p.Now)
	if err != nil {
		return err
	}
	productos, err := buildProductos(p.Productos, p.By, p.Now)
	if err != nil {
		return err
	}
	// Validate against the final state of BOTH collections. This is the whole
	// point of the combined mutator.
	if err := validateProductoComboReferences(productos, combos); err != nil {
		return err
	}
	if err := v.instalarLineas(combos, productos); err != nil {
		return err
	}
	v.markUpdated(p.By)
	v.pendingEvents = append(v.pendingEvents,
		NewVentaCombosReemplazadosEvent(v.id, len(combos), p.By, p.Now),
		NewVentaProductosReemplazadosEvent(v.id, len(productos), p.By, p.Now),
	)
	return nil
}

// ReemplazarVendedoresParams carries the new vendedores collection.
type ReemplazarVendedoresParams struct {
	Vendedores      []CrearVentaVendedorInput
	By              uuid.UUID
	Now             time.Time
	ExpectedVersion *int
}

// ReemplazarVendedores replaces the vendedores collection wholesale.
func (v *Venta) ReemplazarVendedores(p ReemplazarVendedoresParams) error {
	if !v.puedeEditarse() {
		return ErrVentaNoEditable
	}
	if err := v.checkVersion(p.ExpectedVersion); err != nil {
		return err
	}
	if len(p.Vendedores) == 0 {
		return ErrVentaVendedoresVacios
	}
	vendedores, err := buildVendedores(p.Vendedores, p.By, p.Now)
	if err != nil {
		return err
	}
	v.vendedores = vendedores
	v.markUpdated(p.By)
	v.pendingEvents = append(v.pendingEvents, NewVentaVendedoresReemplazadosEvent(v.id, len(vendedores), p.By, p.Now))
	return nil
}

// ─── Derived invariants ────────────────────────────────────────────────────

// recomputarMontos derives the header totals from the current line items.
//
// Rule: montos = Σ(standalone productos: precio_tier × cantidad)
//   - Σ(combos: precio_tier × cantidad)
//
// Combo-child productos (ComboID != nil) are NOT counted because their value
// is already captured in the parent combo's price.
//
// Each tier total is rounded to 2 decimal places (half-away-from-zero,
// matching the NUMERIC(14,2) storage scale). HydrateMontoSnapshot is used
// instead of NewMontoSnapshot to bypass re-validation: sums of validated
// non-negative line items are always ≥ 0, and large totals that legitimately
// exceed MaxMontoVenta per-line are not expected at the aggregate level.
func (v *Venta) recomputarMontos() {
	v.montos = sumarMontos(v.combos, v.productos)
}

// sumarMontos is the pure form of recomputarMontos: the header totals the
// given lines produce, without touching the aggregate.
func sumarMontos(combos []*Combo, productos []*Producto) MontoSnapshot {
	var anual, cortoPlazo, contado decimal.Decimal
	for _, p := range productos {
		if p.ComboID() != nil {
			continue // combo-child: value lives in the parent combo price
		}
		qty := p.Cantidad()
		anual = anual.Add(p.Precios().Anual().Mul(qty))
		cortoPlazo = cortoPlazo.Add(p.Precios().CortoPlazo().Mul(qty))
		contado = contado.Add(p.Precios().Contado().Mul(qty))
	}
	for _, c := range combos {
		qty := c.Cantidad()
		anual = anual.Add(c.Precios().Anual().Mul(qty))
		cortoPlazo = cortoPlazo.Add(c.Precios().CortoPlazo().Mul(qty))
		contado = contado.Add(c.Precios().Contado().Mul(qty))
	}
	return HydrateMontoSnapshot(anual.Round(2), cortoPlazo.Round(2), contado.Round(2))
}

// instalarLineas installs both line collections, recomputes the header
// totals, and rejects a result whose tiers are not ordered
// contado ≤ corto plazo ≤ anual.
//
// The previous collections and totals are restored when the check fails, so
// a rejected mutation leaves the aggregate exactly as it was — the caller
// gets an error, not a half-applied venta.
//
// Every line already passed the same rule on its own in newProducto/newCombo,
// but that does NOT make this check redundant: it fires on brand-new ventas
// too (CrearVenta calls it once it has built the lines), because a line
// with a zero tier is skipped in its own check yet still adds 0 to that tier's
// total. A CONTADO venta with a combo 0/0/5000 and a producto 1600/1200/1000
// totals contado 6000 > corto 1200 and is rejected here, at creation, with
// monto_tier_order_invalid (E-VEN-005, measured; case 016 of
// testdata/precios-orden/casos.json). An earlier version of this comment said
// it fired "only over lines that came from persistence"; that was false.
func (v *Venta) instalarLineas(combos []*Combo, productos []*Producto) error {
	if err := lineasConPrecioDelTipo(v.tipoVenta, combos, productos); err != nil {
		return err
	}
	prevCombos, prevProductos, prevMontos := v.combos, v.productos, v.montos
	v.combos, v.productos = combos, productos
	v.recomputarMontos()
	if !montoTierOrderOK(v.montos) {
		totales := v.montos
		v.combos, v.productos, v.montos = prevCombos, prevProductos, prevMontos
		return tierOrderFields(ErrMontoTierOrderInvalid, totales)
	}
	return nil
}

// lineasCreditoConAnual rejects a CREDITO venta with a loose producto or a
// combo whose precio_anual is 0 (E-VEN-007). It runs in instalarLineas, the
// single choke point of every path that builds or rebuilds lines: CrearVenta,
// ReemplazarProductos, ReemplazarCombos and ReemplazarLineas. TipoVenta is
// fixed at creation (no method changes it), so a CONTADO venta never reaches
// this check and its behavior is unchanged. HydrateVenta does not pass here:
// a stored venta still loads; it is rejected only if its lines are rebuilt.
func lineasCreditoConAnual(combos []*Combo, productos []*Producto) error {
	for _, p := range productos {
		if p.ComboID() != nil {
			continue // combo child: priced by the parent combo
		}
		if !p.Precios().Anual().IsPositive() {
			return tierOrderFields(ErrPrecioAnualCreditoRequerido, p.Precios()).
				WithField("articulo", p.Articulo())
		}
	}
	for _, c := range combos {
		if !c.Precios().Anual().IsPositive() {
			return tierOrderFields(ErrPrecioAnualCreditoRequerido, c.Precios()).
				WithField("combo", c.Nombre())
		}
	}
	return nil
}

// lineasContadoConContado rejects a CONTADO venta with a loose producto or a
// combo whose precio_contado is 0 (E-VEN-008): a contado venta is applied to
// Microsip at the contado price, so a zero line ships the article for free.
// Measured by the reviewer in dev, 2026-10-16: a CONTADO venta with a 0/0/0
// line was accepted, and 102 in-stock articles of dev carry catalog 0/0/0.
// Same structure and same choke point as lineasCreditoConAnual.
func lineasContadoConContado(combos []*Combo, productos []*Producto) error {
	for _, p := range productos {
		if p.ComboID() != nil {
			continue // combo child: priced by the parent combo
		}
		if !p.Precios().Contado().IsPositive() {
			return tierOrderFields(ErrPrecioContadoRequerido, p.Precios()).
				WithField("articulo", p.Articulo())
		}
	}
	for _, c := range combos {
		if !c.Precios().Contado().IsPositive() {
			return tierOrderFields(ErrPrecioContadoRequerido, c.Precios()).
				WithField("combo", c.Nombre())
		}
	}
	return nil
}

// lineasConPrecioDelTipo applies the rule of the venta's tipo: CREDITO needs
// anual > 0 (E-VEN-007), CONTADO needs contado > 0 (E-VEN-008), on every
// loose producto and every combo. Productos are checked before combos, so
// with several bad lines the first producto is the one reported (the phone
// reports combos first; the shared cases only ever have one bad line).
func lineasConPrecioDelTipo(tipo TipoVenta, combos []*Combo, productos []*Producto) error {
	switch tipo {
	case TipoVentaCredito:
		return lineasCreditoConAnual(combos, productos)
	case TipoVentaContado:
		return lineasContadoConContado(combos, productos)
	}
	return nil
}

// ValidarPreciosParaAplicar re-runs, over the lines as STORED, every price
// rule a venta must satisfy today: the tier order of each line, the price the
// venta's tipo needs on each loose line and combo, and the tier order of the
// totals. HydrateVenta does not validate, so a venta captured before a rule
// existed would otherwise reach Microsip untouched — e.g. an old crédito venta
// with a line at anual 0 would be applied at $0 (E-VEN-008). AplicarVenta
// calls it before anything is written. Returns the same codes as creation.
func (v *Venta) ValidarPreciosParaAplicar() error {
	for _, p := range v.productos {
		if !montoTierOrderOK(p.Precios()) {
			return tierOrderFields(ErrPrecioTierOrderInvalid, p.Precios()).WithField("articulo", p.Articulo())
		}
	}
	for _, c := range v.combos {
		if !montoTierOrderOK(c.Precios()) {
			return tierOrderFields(ErrPrecioTierOrderInvalid, c.Precios()).WithField("combo", c.Nombre())
		}
	}
	if err := lineasConPrecioDelTipo(v.tipoVenta, v.combos, v.productos); err != nil {
		return err
	}
	if totales := sumarMontos(v.combos, v.productos); !montoTierOrderOK(totales) {
		return tierOrderFields(ErrMontoTierOrderInvalid, totales)
	}
	return nil
}

// ─── Events buffer ─────────────────────────────────────────────────────────

// PendingEvents returns a copy of the events buffered since construction or
// the last ClearPendingEvents call.
func (v *Venta) PendingEvents() []Event {
	out := make([]Event, len(v.pendingEvents))
	copy(out, v.pendingEvents)
	return out
}

// ClearPendingEvents drops every buffered event.
func (v *Venta) ClearPendingEvents() { v.pendingEvents = nil }
