// Package app contains the use cases of the garantias module.
package app

import (
	"context"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
	"github.com/abdimuy/msp-api/internal/garantias/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
)

// AbrirGarantiaCmd contains the input to open a warranty folio.
//
// For a cliente folio only ClienteID, VentaID or VentaFolio (or neither: the
// folio opens "venta por vincular"), the description and the agent GPS count: the client's name, the account state, the validity and the
// address (with its GPS) are derived by the server from the sale (diseño de garantías 2026-12), and
// whatever the caller sends in EstadoCuenta, VigenciaHasta, the address
// fields or DomicilioGPS* is ignored. For a piso folio those fields are still
// rejected by the domain.
//
// The two GPS pairs are different data (spec §3.1 and §3.3): GPSLat/GPSLon is
// where the agent was when saving, and it belongs to the folio_abierto event
// on any origin, piso included. DomicilioGPSLat/DomicilioGPSLon is where the
// client lives, it belongs to the folio's address, and the domain rejects it
// on piso folios along with the rest of the address.
type AbrirGarantiaCmd struct {
	Origen    domain.OrigenFolio
	ClienteID *int
	VentaID   *int
	// VentaFolio is the sale folio the phone has locally. The server looks it
	// up among the client's sales; when none carries it the folio opens "venta
	// por vincular" and the text is kept. Mutually exclusive with VentaID.
	VentaFolio        string
	EstadoCuenta      *domain.EstadoCuenta
	Description       string
	VigenciaHasta     *time.Time
	Calle             string
	NumeroExterior    string
	Colonia           string
	Localidad         string
	Ciudad            string
	CodigoPostal      string
	GPSLat            *float64
	GPSLon            *float64
	DomicilioGPSLat   *float64
	DomicilioGPSLon   *float64
	ClaveIdempotencia string
	DeviceCreatedAt   time.Time
}

// AbrirGarantia opens a new warranty folio.
//
// It is the one command that cannot use ejecutarFolio: there is no folio to
// lock yet. It still runs the whole write inside one transaction — folio
// number, aggregate and pending events land together or not at all (§4.4) —
// and it treats a repeated key as the success it is (§3.3), returning the folio
// that key opened. A key counts as a replay only when the fingerprint stored
// behind it matches this request; anything else is a mismatch.
func (s *Service) AbrirGarantia(ctx context.Context, cmd AbrirGarantiaCmd) (*domain.Garantia, error) {
	huella := huellaDe(cmd)
	actor, err := s.actorDeApertura(ctx, cmd, huella)
	if err != nil {
		return nil, err
	}
	// Normalized after identity and permission, so an unauthenticated or
	// unauthorized request fails with its own sentinel, before touching the
	// key. Once here, every lookup below uses the canonical spelling.
	clave, err := normalizarClave(cmd.ClaveIdempotencia)
	if err != nil {
		return nil, err
	}
	actor.ClaveIdempotencia = clave

	// The key is looked up before the sale is read: a replay answers with the
	// folio it already opened even if the sales system is down or the sale
	// changed since. The same check runs again inside the transaction, which
	// is the one that settles a race between two first attempts.
	if previa, err := s.repeticionDeApertura(ctx, clave, huella); err != nil || previa != nil {
		return previa, err
	}

	derivado, err := s.derivarDeLaVenta(ctx, cmd)
	if err != nil {
		return nil, err
	}

	var creada *domain.Garantia
	err = s.tx.RunInTx(ctx, func(ctx context.Context) error {
		vista, err := s.eventos.ObtenerPorClaveIdempotencia(ctx, actor.ClaveIdempotencia)
		if err != nil {
			return err
		}
		// There is no folio to compare against yet, so uuid.Nil skips the
		// ownership check: the fingerprint alone decides replay or mismatch.
		repite, err := revisarClave(vista, uuid.Nil, huella)
		if err != nil {
			return err
		}
		if repite {
			return nil // replay: its folio is re-read below, not rebuilt
		}

		params, err := s.aplicarReglaDeVentaUnica(ctx, cmd, derivado)
		if err != nil {
			return err
		}
		derivado = params
		abierta, err := s.crearFolio(ctx, derivado, actor)
		if err != nil {
			return err
		}
		creada = abierta
		return nil
	})
	if err != nil && !errors.Is(err, domain.ErrClaveIdempotenciaDuplicada) {
		return nil, err
	}
	if creada == nil {
		// The write rolled back; whoever owns the key now wins. AbrirGarantia has
		// no folio to compare against — it was about to create one — so the
		// fingerprint alone decides between a replay and a mismatch.
		return s.resolverDuplicada(ctx, actor.ClaveIdempotencia, uuid.Nil, huella)
	}
	// Answer with the re-read folio, like every other command: an aggregate
	// still in memory and one read back from the store can differ in timestamp
	// precision, and the replay of this same command already answers with the
	// second shape.
	return s.garantias.Obtener(ctx, creada.ID())
}

// actorDeApertura resolves the user from Identity and checks the permisos. The
// user's name never comes from the command.
func (s *Service) actorDeApertura(ctx context.Context, cmd AbrirGarantiaCmd, huella string) (domain.ActorParams, error) {
	actor := actorDe(cmd.ClaveIdempotencia, cmd.DeviceCreatedAt, cmd.GPSLat, cmd.GPSLon, huella)
	usuario, err := s.usuario(ctx)
	if err != nil {
		return domain.ActorParams{}, err
	}
	if err := s.exigirPermiso(ctx, domain.PermisoCrear); err != nil {
		return domain.ActorParams{}, err
	}
	if err := s.exigirVerClientes(ctx, cmd.Origen); err != nil {
		return domain.ActorParams{}, err
	}
	actor.Usuario = usuario
	return actor, nil
}

// errVentasSinConfigurar is a wiring defect: the composition root did not hand
// the module a VentasClientes. It is an internal error, never a 4xx.
var errVentasSinConfigurar = apperror.NewInternal("warranty_sales_unavailable", "no se pudo consultar la venta")

// derivarDeLaVenta builds the opening parameters. A piso folio takes the
// command as it came (the domain rejects any client data on it). A cliente
// folio reads its sale before the transaction opens — an unknown client or a
// sale that is not the client's fails without locking or numbering anything —
// and takes the account state, the validity and the address from there.
func (s *Service) derivarDeLaVenta(ctx context.Context, cmd AbrirGarantiaCmd) (domain.AbrirGarantiaParams, error) {
	ventaFolio := strings.TrimSpace(cmd.VentaFolio)
	params := domain.AbrirGarantiaParams{
		Origen:         cmd.Origen,
		ClienteID:      cmd.ClienteID,
		VentaID:        cmd.VentaID,
		EstadoCuenta:   cmd.EstadoCuenta,
		Description:    cmd.Description,
		VigenciaHasta:  cmd.VigenciaHasta,
		Calle:          cmd.Calle,
		NumeroExterior: cmd.NumeroExterior,
		Colonia:        cmd.Colonia,
		Localidad:      cmd.Localidad,
		Ciudad:         cmd.Ciudad,
		CodigoPostal:   cmd.CodigoPostal,
		GPSLat:         cmd.DomicilioGPSLat,
		GPSLon:         cmd.DomicilioGPSLon,
		// Only a piso folio keeps the text as it came, so the domain rejects
		// it; a cliente folio decides below whether the text is kept.
		VentaFolioCapturado: textoSiPiso(cmd.Origen, ventaFolio),
	}
	if !cmd.Origen.EsCliente() || cmd.ClienteID == nil {
		// Missing client id: the domain answers with its own sentinel.
		return params, nil
	}
	if cmd.VentaID != nil && ventaFolio != "" {
		return domain.AbrirGarantiaParams{}, domain.ErrVentaIDYFolioExcluyentes
	}
	if s.ventas == nil {
		return domain.AbrirGarantiaParams{}, errVentasSinConfigurar
	}
	cliente, ok, err := s.leerVentaDeApertura(ctx, *cmd.ClienteID, cmd.VentaID, ventaFolio)
	if err != nil {
		return domain.AbrirGarantiaParams{}, err
	}
	if !ok {
		return domain.AbrirGarantiaParams{}, domain.ErrClienteNoEncontrado
	}
	d := cliente.Domicilio
	params.ClienteNombre = cliente.Nombre
	params.Calle, params.NumeroExterior, params.Colonia = calleConRespaldo(d.Calle, cmd.Calle), d.NumeroExterior, d.Colonia
	params.Localidad, params.Ciudad, params.CodigoPostal = d.Localidad, d.Ciudad, d.CodigoPostal
	params.GPSLat, params.GPSLon = d.GPSLat, d.GPSLon
	if len(cliente.Ventas) == 0 {
		if cmd.VentaID != nil {
			return domain.AbrirGarantiaParams{}, domain.ErrVentaNoEsDelCliente
		}
		// Venta por vincular: no sale, so nothing to derive an account state
		// or a validity from; the phone's folio text is only a note.
		params.VentaID, params.EstadoCuenta, params.VigenciaHasta = nil, nil, nil
		params.VentaFolioCapturado = ventaFolio
		return params, nil
	}
	venta := cliente.Ventas[0]
	estado := domain.EstadoCuentaDeSaldo(venta.Saldo)
	vigencia := domain.VigenciaDeVenta(venta.Fecha)
	ventaID := venta.VentaID
	params.VentaID = &ventaID
	params.EstadoCuenta = &estado
	params.VigenciaHasta = &vigencia
	params.VentaFolioCapturado = ""
	return params, nil
}

// aplicarReglaDeVentaUnica runs the one-open-folio-per-sale rule on the
// derived parameters. The sale was named by its folio text, offline: the item
// is already collected, so a 409 would make the phone drop the capture. That
// opening becomes por vincular and keeps the text; whoever links it later meets
// the rule (409 on vincular). Only the venta_id path answers 409 here.
func (s *Service) aplicarReglaDeVentaUnica(
	ctx context.Context,
	cmd AbrirGarantiaCmd,
	derivado domain.AbrirGarantiaParams,
) (domain.AbrirGarantiaParams, error) {
	err := s.exigirVentaSinFolioAbierto(ctx, derivado)
	if err == nil {
		return derivado, nil
	}
	if !errors.Is(err, domain.ErrVentaConFolioAbierto) || cmd.VentaID != nil {
		return derivado, err
	}
	return comoPorVincular(derivado, strings.TrimSpace(cmd.VentaFolio)), nil
}

// comoPorVincular turns the parameters of an opening into a "venta por
// vincular": no sale and nothing derived from it, the phone's text kept.
func comoPorVincular(p domain.AbrirGarantiaParams, ventaFolio string) domain.AbrirGarantiaParams {
	p.VentaID, p.EstadoCuenta, p.VigenciaHasta = nil, nil, nil
	p.VentaFolioCapturado = ventaFolio
	return p
}

// anchoFolioVenta is the width of DOCTOS_PV.FOLIO (VARCHAR(9), measured in dev
// on 2026-12-23). A longer text can match no sale, and asking Firebird for it
// raises a string truncation, a 500 the phone would retry forever.
const anchoFolioVenta = 9

// textoSiPiso returns texto for a piso folio and "" for any other origin.
func textoSiPiso(origen domain.OrigenFolio, texto string) string {
	if origen.EsPiso() {
		return texto
	}
	return ""
}

// leerVentaDeApertura reads the client and, by the way the phone named the
// sale, that sale: by id, by folio, or none (the client and its address only).
func (s *Service) leerVentaDeApertura(
	ctx context.Context,
	clienteID int,
	ventaID *int,
	ventaFolio string,
) (outbound.ClienteVentas, bool, error) {
	if ventaID != nil {
		return s.ventas.VentasDeCliente(ctx, clienteID, ventaID)
	}
	// A blank folio matches no sale, which is the cheap "client only" read; a
	// text wider than the column cannot match one either, so it is read the
	// same way and never reaches the query (E-GAR: truncation is a 500).
	if utf8.RuneCountInString(ventaFolio) > anchoFolioVenta {
		ventaFolio = ""
	}
	return s.ventas.VentaDeClientePorFolio(ctx, clienteID, ventaFolio)
}

// exigirVerClientes asks a cliente folio for clientes:leer on top of
// garantias:crear: the folio it answers with carries the client's address, its
// GPS and its account state, the same data GET .../ventas guards with that
// permission. A piso folio carries no client data and does not need it.
func (s *Service) exigirVerClientes(ctx context.Context, origen domain.OrigenFolio) error {
	if !origen.EsCliente() {
		return nil
	}
	if s.ventas == nil {
		return errVentasSinConfigurar
	}
	puede, err := s.ventas.PuedeVerClientes(ctx)
	if err != nil {
		return err
	}
	if !puede {
		return domain.ErrPermisoDenegado
	}
	return nil
}

// repeticionDeApertura returns the folio a replayed key already opened, nil
// when the key is new, or the mismatch error when the key carries other
// content.
func (s *Service) repeticionDeApertura(ctx context.Context, clave, huella string) (*domain.Garantia, error) {
	vista, err := s.eventos.ObtenerPorClaveIdempotencia(ctx, clave)
	if err != nil {
		return nil, err
	}
	repite, err := revisarClave(vista, uuid.Nil, huella)
	if err != nil || !repite {
		return nil, err
	}
	return s.garantias.Obtener(ctx, vista.GarantiaID())
}

// crearFolio numbers, builds and inserts the folio inside the transaction. A
// duplicate key surfacing from Crear comes back as ErrClaveIdempotenciaDuplicada
// so RunInTx rolls back the half-written header (the racing twin wins; its
// folio is read afterwards).
func (s *Service) crearFolio(ctx context.Context, params domain.AbrirGarantiaParams, actor domain.ActorParams) (*domain.Garantia, error) {
	num, err := s.folios.Siguiente(ctx)
	if err != nil {
		return nil, err
	}
	folio, err := domain.NewFolio(num)
	if err != nil {
		return nil, err
	}
	params.Folio = folio
	params.Now = s.clock.Now()
	params.Actor = actor
	params.AbiertoPor = actor.Usuario
	abierta, err := domain.AbrirGarantia(params)
	if err != nil {
		return nil, err
	}
	if err := s.garantias.Crear(ctx, abierta); err != nil {
		if errors.Is(err, domain.ErrClaveIdempotenciaDuplicada) {
			return nil, domain.ErrClaveIdempotenciaDuplicada
		}
		return nil, err
	}
	return abierta, nil
}

// calleConRespaldo returns the street of the sales system, or the one the
// phone sent when the sales system has none. Measured in dev (2026-12-09): 28
// of 43,834 main addresses have NOMBRE_CALLE NULL (0 blank or only spaces),
// and 6 clients have no main address at all — 34 clients for whom the folio
// would otherwise be refused with a 422 the cobrador cannot fix. The phone's
// street is only a fallback; it never replaces one the sales system has.
func calleConRespaldo(deVentas, delTelefono string) string {
	if strings.TrimSpace(deVentas) != "" {
		return deVentas
	}
	return strings.TrimSpace(delTelefono)
}

// exigirVentaSinFolioAbierto applies the one-open-folio-per-sale rule to a
// cliente folio. It runs inside the opening transaction, after the key check:
// a replay of the opening that created the open folio has already returned it,
// and a second opening that starts after the first committed sees that folio.
// Two openings whose transactions overlap can still both pass (there is no
// UNIQUE in the database, by decision); the window is the length of one
// opening.
func (s *Service) exigirVentaSinFolioAbierto(ctx context.Context, p domain.AbrirGarantiaParams) error {
	if !p.Origen.EsCliente() || p.ClienteID == nil || p.VentaID == nil {
		return nil
	}
	return s.exigirVentaLibre(ctx, *p.ClienteID, *p.VentaID)
}

// exigirVentaLibre fails with ErrVentaConFolioAbierto when the sale already has
// an open folio.
func (s *Service) exigirVentaLibre(ctx context.Context, clienteID, ventaID int) error {
	if s.bandeja == nil {
		return errVentasSinConfigurar
	}
	abiertos, err := s.bandeja.FoliosAbiertosDeCliente(ctx, clienteID)
	if err != nil {
		return err
	}
	folios := make([]domain.FolioAbiertoDeVenta, 0, len(abiertos))
	for _, f := range abiertos {
		folios = append(folios, domain.FolioAbiertoDeVenta{Folio: f.Folio, VentaID: f.VentaID})
	}
	return domain.ExigirVentaSinFolioAbierto(ventaID, folios)
}
