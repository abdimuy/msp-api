package app

import (
	"context"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/garantias/domain"
)

// VincularVentaCmd contains the input to link a "venta por vincular" folio to
// its sale. The account state and the validity are derived by the server from
// the sale, never sent.
type VincularVentaCmd struct {
	GarantiaID        uuid.UUID
	VentaID           int
	ClaveIdempotencia string
	DeviceCreatedAt   time.Time
	GPSLat            *float64
	GPSLon            *float64
}

// VincularVenta links a cliente folio opened without its sale to a sale of the
// same client. The sale is read before the transaction opens (like
// AbrirGarantia): a folio that cannot take a sale, a client that does not
// exist or a sale that is not the client's fails without locking anything. The
// one-open-folio-per-sale rule runs inside the transaction with the folio
// locked.
//
// Accepted window: two folios linking the same sale at the same time can both
// pass exigirVentaLibre, because each sees the other only once it commits and
// there is no UNIQUE in the database, by decision (the same window
// exigirVentaSinFolioAbierto documents for an opening). The window is the
// length of one transaction; the rule is not a guarantee against that race.
//
// Linking the same sale a folio already has is a success without a write, for
// any key: the phone that lost the answer retries with a fresh key and must
// not see a refusal for what already happened. Another sale is
// ErrVentaYaVinculada.
func (s *Service) VincularVenta(ctx context.Context, cmd VincularVentaCmd) (*domain.Garantia, error) {
	huella := huellaDe(cmd)
	if _, err := s.usuario(ctx); err != nil {
		return nil, err
	}
	if err := s.exigirPermiso(ctx, domain.PermisoCrear); err != nil {
		return nil, err
	}
	if err := s.exigirVerClientes(ctx, domain.OrigenFolioCliente); err != nil {
		return nil, err
	}
	clave, err := normalizarClave(cmd.ClaveIdempotencia)
	if err != nil {
		return nil, err
	}
	// A replay answers with the folio as it is, even if the sales system is
	// down or the sale changed since.
	vista, err := s.eventos.ObtenerPorClaveIdempotencia(ctx, clave)
	if err != nil {
		return nil, err
	}
	repite, err := revisarClave(vista, cmd.GarantiaID, huella)
	if err != nil {
		return nil, err
	}
	if repite {
		return s.garantias.Obtener(ctx, cmd.GarantiaID)
	}

	if g, err := s.garantias.Obtener(ctx, cmd.GarantiaID); err == nil &&
		g.VentaID() != nil && *g.VentaID() == cmd.VentaID {
		return g, nil
	}

	venta, err := s.ventaParaVincular(ctx, cmd)
	if err != nil {
		return nil, err
	}
	clienteID := venta.clienteID
	return s.ejecutarFolio(ctx, cmd.GarantiaID, domain.PermisoCrear,
		actorDe(cmd.ClaveIdempotencia, cmd.DeviceCreatedAt, cmd.GPSLat, cmd.GPSLon, huella),
		huella,
		func(ctx context.Context, g *domain.Garantia, actor domain.ActorParams) error {
			if err := g.PuedeVincularVenta(); err != nil {
				return err
			}
			if err := s.exigirVentaLibre(ctx, clienteID, venta.params.VentaID); err != nil {
				return err
			}
			return g.VincularVenta(venta.params, actor, s.clock.Now())
		})
}

// ventaDeVinculo is the sale read for a link and the client it belongs to.
type ventaDeVinculo struct {
	clienteID int
	params    domain.VincularVentaParams
}

// ventaParaVincular reads the folio (no lock) to refuse early what the state
// already refuses, then reads the sale among the folio's client's sales.
func (s *Service) ventaParaVincular(ctx context.Context, cmd VincularVentaCmd) (ventaDeVinculo, error) {
	g, err := s.garantias.Obtener(ctx, cmd.GarantiaID)
	if err != nil {
		return ventaDeVinculo{}, err
	}
	if err := g.PuedeVincularVenta(); err != nil {
		return ventaDeVinculo{}, err
	}
	if g.ClienteID() == nil {
		return ventaDeVinculo{}, domain.ErrClienteIDObligatorio
	}
	if s.ventas == nil {
		return ventaDeVinculo{}, errVentasSinConfigurar
	}
	ventaID := cmd.VentaID
	cliente, ok, err := s.ventas.VentasDeCliente(ctx, *g.ClienteID(), &ventaID)
	if err != nil {
		return ventaDeVinculo{}, err
	}
	if !ok {
		return ventaDeVinculo{}, domain.ErrClienteNoEncontrado
	}
	if len(cliente.Ventas) == 0 {
		return ventaDeVinculo{}, domain.ErrVentaNoEsDelCliente
	}
	venta := cliente.Ventas[0]
	return ventaDeVinculo{
		clienteID: *g.ClienteID(),
		params: domain.VincularVentaParams{
			VentaID:       venta.VentaID,
			VentaFolio:    venta.Folio,
			EstadoCuenta:  domain.EstadoCuentaDeSaldo(venta.Saldo),
			VigenciaHasta: domain.VigenciaDeVenta(venta.Fecha),
		},
	}, nil
}
