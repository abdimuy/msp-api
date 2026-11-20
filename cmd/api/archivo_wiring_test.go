package main

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
	"github.com/abdimuy/msp-api/internal/platform/config"
)

func archivoCfg(dir string) *config.Config {
	return &config.Config{Archivo: config.Archivo{FotosDir: dir}}
}

func TestProvideArchivoStore_LeeEnSitio(t *testing.T) { //nolint:paralleltest // sin estado compartido pero barato
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "x.jpg"), []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	st := provideArchivoStore(archivoCfg(dir), slog.New(slog.NewTextHandler(&buf, nil)))
	obj, err := st.Get(context.Background(), "archivo/x.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_ = obj.Body.Close()
	if obj.SizeBytes != 3 {
		t.Fatalf("size = %d", obj.SizeBytes)
	}
	if !strings.Contains(buf.String(), dir) || strings.Contains(buf.String(), "WARN") {
		t.Fatalf("log: %s", buf.String())
	}
}

func TestProvideArchivoStore_NoConfigurado(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	st := provideArchivoStore(archivoCfg(""), slog.New(slog.NewTextHandler(&buf, nil)))
	if _, err := st.Get(context.Background(), "archivo/x.jpg"); !errors.Is(err, outbound.ErrObjetoNoEncontrado) {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(buf.String(), "no configurado") {
		t.Fatalf("log: %s", buf.String())
	}
}

func TestProvideArchivoStore_CarpetaInexistente_AvisaYNoFalla(t *testing.T) {
	t.Parallel()
	var buf bytes.Buffer
	st := provideArchivoStore(archivoCfg(filepath.Join(t.TempDir(), "nope")), slog.New(slog.NewTextHandler(&buf, nil)))
	if st == nil || !strings.Contains(buf.String(), "level=WARN") {
		t.Fatalf("log: %s", buf.String())
	}
}
