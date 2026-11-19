package archivofs_test

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/abdimuy/msp-api/internal/archivo/infra/archivofs"
	"github.com/abdimuy/msp-api/internal/archivo/ports/outbound"
)

func write(t *testing.T, p string, b []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, b, 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestGet_LeeBytesYTamano(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, filepath.Join(root, "a.jpg"), []byte("hola"))
	obj, err := archivofs.NewStore(root).Get(context.Background(), "archivo/a.jpg")
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Body.Close()
	b, _ := io.ReadAll(obj.Body)
	if string(b) != "hola" || obj.SizeBytes != 4 {
		t.Fatalf("got %q size %d", b, obj.SizeBytes)
	}
}

func TestGet_Faltante_NoEncontrado(t *testing.T) {
	t.Parallel()
	_, err := archivofs.NewStore(t.TempDir()).Get(context.Background(), "archivo/x.jpg")
	if !errors.Is(err, outbound.ErrObjetoNoEncontrado) {
		t.Fatalf("err = %v", err)
	}
}

func TestGet_Traversal_NoSirveFueraDeLaRaiz(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	root := filepath.Join(base, "uploads")
	write(t, filepath.Join(root, "ok.jpg"), []byte("ok"))
	outside := filepath.Join(base, "secreto.jpg")
	write(t, outside, []byte("secreto"))
	st := archivofs.NewStore(root)
	// control positivo: el archivo existe y es alcanzable por una ruta relativa
	if _, err := os.Stat(filepath.Join(root, "..", "secreto.jpg")); err != nil {
		t.Fatal(err)
	}
	for _, k := range []string{
		"archivo/../secreto.jpg", "archivo/..", "archivo/.", "archivo/",
		"archivo/..\\secreto.jpg", "archivo/sub/../../secreto.jpg",
		"archivo/%2e%2e/secreto.jpg", "archivo/" + outside, "archivo//" + outside,
		outside, "x/a.jpg", "a.jpg", "", "archivo/C:\\secreto.jpg", "archivo/a\x00.jpg",
	} {
		obj, err := st.Get(context.Background(), k)
		if err == nil {
			obj.Body.Close()
			t.Fatalf("key %q fue servida", k)
		}
		if !errors.Is(err, outbound.ErrObjetoNoEncontrado) {
			t.Fatalf("key %q: err = %v", k, err)
		}
	}
}

func TestGet_Directorio_Rechazado(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "d"), 0o750); err != nil {
		t.Fatal(err)
	}
	_, err := archivofs.NewStore(root).Get(context.Background(), "archivo/d")
	if !errors.Is(err, outbound.ErrObjetoNoEncontrado) {
		t.Fatalf("err = %v", err)
	}
}

func TestGet_RaizVacia_NoEncontrado(t *testing.T) {
	t.Parallel()
	_, err := archivofs.NewStore("").Get(context.Background(), "archivo/a.jpg")
	if !errors.Is(err, outbound.ErrObjetoNoEncontrado) {
		t.Fatalf("err = %v", err)
	}
}
