package main

import (
	"log/slog"
	"os"

	archivoapp "github.com/abdimuy/msp-api/internal/archivo/app"
	"github.com/abdimuy/msp-api/internal/archivo/infra/archivofb"
	"github.com/abdimuy/msp-api/internal/archivo/infra/archivofs"
	archivooutbound "github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/config"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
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

// provideArchivoService assembles the archivo application service.
func provideArchivoService(reader archivooutbound.Reader, store archivooutbound.ImagenStore) *archivoapp.Service {
	return archivoapp.NewService(reader, store)
}
