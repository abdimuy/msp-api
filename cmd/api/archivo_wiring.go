package main

import (
	"context"
	"log/slog"
	"os"

	"github.com/google/uuid"
	"go.uber.org/fx"

	"github.com/abdimuy/msp-api/internal/archivo"
	archivoapp "github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/infra/archivofb"
	"github.com/abdimuy/msp-api/internal/archivo/infra/archivofs"
	"github.com/abdimuy/msp-api/internal/archivo/infra/archivosearch"
	archivooutbound "github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
	"github.com/abdimuy/msp-api/internal/platform/lifecycle"
	platformmeili "github.com/abdimuy/msp-api/internal/platform/meilisearch"
	"github.com/abdimuy/msp-api/internal/ventas/infra/ventsearch"
	ventasoutbound "github.com/abdimuy/msp-api/internal/ventas/ports/outbound"
)

// provideArchivoReader builds the Firebird-backed read-only archivo reader.
func provideArchivoReader(p *firebird.Pool) archivooutbound.Reader {
	return archivofb.NewRepo(p)
}

// provideArchivoStore builds the read-only in-place photo store (ruling R13:
// photos are read from the old Node backend's folder, never copied). An unset
// or missing ARCHIVO_FOTOS_DIR does not stop the boot: photos show as "no
// disponible".
func provideArchivoStore(cfg *config.Config, logger *slog.Logger) archivooutbound.ImagenStore {
	dir := cfg.Archivo.FotosDir
	if dir == "" {
		logger.Info("archivo: ARCHIVO_FOTOS_DIR no configurado; las fotos saldrán como no disponibles")
	} else if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		logger.Warn("archivo: ARCHIVO_FOTOS_DIR configurado pero la carpeta no existe", "path", dir, "error", err)
	} else {
		logger.Info("archivo: fotos leídas en sitio (solo lectura)", "path", dir)
	}
	return archivofs.NewStore(dir)
}

// provideArchivoIndice builds the writer of Archivo documents into the shared
// Meilisearch ventas index, with exactly the ventas index configuration (the
// two writers must never fight over settings). Same criterion as
// provideVentasSearchIndex: without Meilisearch it returns a LITERAL nil
// interface, never a typed-nil pointer, so IndexarArchivo stays a no-op.
func provideArchivoIndice(client platformmeili.Client, cfg *config.Config) archivooutbound.Indice {
	if cfg.Meilisearch.URL == "" {
		return nil
	}
	return archivosearch.NewIndice(client, ventsearch.DefaultIndexConfig(cfg.Meilisearch.VentasIndexName))
}

// provideArchivoService assembles the archivo application service. indice is
// attached only when non-nil (see provideArchivoIndice).
func provideArchivoService(
	reader archivooutbound.Reader,
	store archivooutbound.ImagenStore,
	indice archivooutbound.Indice,
) *archivoapp.Service {
	svc := archivoapp.NewService(reader, store)
	if indice != nil {
		svc = svc.WithIndice(indice)
	}
	return svc
}

// provideArchivoIndexador builds the periodic worker that keeps the Archivo
// ventas in the shared search index. It only adds or refreshes documents. It
// runs on the same cadence as the ventas reconcile worker.
func provideArchivoIndexador(
	svc *archivoapp.Service,
	cfg *config.Config,
	logger *slog.Logger,
) *archivoapp.IndexadorArchivo {
	return archivoapp.NewIndexadorArchivo(
		svc,
		archivoapp.IndexadorConfig{Interval: cfg.Meilisearch.SyncInterval},
		logger,
	)
}

// registerArchivoIndexadorLifecycle hooks the Archivo indexer into the fx
// lifecycle.
func registerArchivoIndexadorLifecycle(lc fx.Lifecycle, w *archivoapp.IndexadorArchivo) {
	lifecycle.Append(lc, "archivo-indexador", w)
}

// ventasArchivoAdapter bridges the ventas module's
// outbound.ArchivoResumenReader port to the archivo.ResumenesReader contract,
// field by field, so neither module imports the other (same pattern as
// ventasInventarioAdapter).
type ventasArchivoAdapter struct {
	inner archivo.ResumenesReader
}

var _ ventasoutbound.ArchivoResumenReader = (*ventasArchivoAdapter)(nil)

func (a *ventasArchivoAdapter) Resumenes(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]ventasoutbound.ArchivoResumen, error) {
	src, err := a.inner.Resumenes(ctx, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[uuid.UUID]ventasoutbound.ArchivoResumen, len(src))
	for id, r := range src {
		vend := make([]ventasoutbound.ArchivoVendedor, 0, len(r.Vendedores))
		for _, v := range r.Vendedores {
			vend = append(vend, ventasoutbound.ArchivoVendedor{Email: v.Email, Nombre: v.Nombre})
		}
		imgs := make([]ventasoutbound.ArchivoImagen, 0, len(r.Imagenes))
		for _, im := range r.Imagenes {
			imgs = append(imgs, ventasoutbound.ArchivoImagen{ID: im.ID, Descripcion: im.Descripcion, Mime: im.Mime, Fecha: im.Fecha})
		}
		out[id] = ventasoutbound.ArchivoResumen{
			ID:             r.ID,
			NombreCliente:  r.NombreCliente,
			Telefono:       r.Telefono,
			Calle:          r.Calle,
			NumeroExterior: r.NumeroExterior,
			Colonia:        r.Colonia,
			Poblacion:      r.Poblacion,
			Ciudad:         r.Ciudad,
			CapturadaPor:   r.CapturadaPor,
			ZonaClienteID:  r.ZonaClienteID,
			Latitud:        r.Latitud,
			Longitud:       r.Longitud,
			FechaVenta:     r.FechaVenta,
			TipoVenta:      r.TipoVenta,
			PrecioTotal:    r.PrecioTotal,
			Vendedores:     vend,
			Imagenes:       imgs,
		}
	}
	return out, nil
}

// provideVentasArchivoResumenes exposes the archivo service to the ventas
// listing through ventasArchivoAdapter.
func provideVentasArchivoResumenes(svc *archivoapp.Service) ventasoutbound.ArchivoResumenReader {
	return &ventasArchivoAdapter{inner: svc}
}
