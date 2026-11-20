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
		"archivo/a.jpg.", "archivo/a.jpg ", "archivo/CON", "archivo/con.jpg", "archivo/NUL.txt",
		"archivo/Prn.jpg", "archivo/AUX", "archivo/COM1.jpg", "archivo/lpt9", "archivo/LPT3.png",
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

func TestGet_EnlaceSimbolicoHaciaFuera_NoSeSirve(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	root := filepath.Join(base, "uploads")
	write(t, filepath.Join(root, "ok.jpg"), []byte("ok"))
	outside := filepath.Join(base, "secreto.jpg")
	write(t, outside, []byte("secreto"))
	if err := os.Symlink(outside, filepath.Join(root, "enlace.jpg")); err != nil {
		t.Skipf("symlinks no disponibles: %v", err)
	}
	st := archivofs.NewStore(root)
	// control positivo: un archivo regular dentro de la raiz si se sirve
	obj, err := st.Get(context.Background(), "archivo/ok.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_ = obj.Body.Close()
	obj, err = st.Get(context.Background(), "archivo/enlace.jpg")
	if err == nil {
		_ = obj.Body.Close()
		t.Fatal("enlace hacia fuera fue servido")
	}
	if !errors.Is(err, outbound.ErrObjetoNoEncontrado) {
		t.Fatalf("err = %v", err)
	}
}

func TestGet_EnlaceDentroDeLaRaiz_SeSirve(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	write(t, filepath.Join(root, "real.jpg"), []byte("r"))
	if err := os.Symlink(filepath.Join(root, "real.jpg"), filepath.Join(root, "alias.jpg")); err != nil {
		t.Skipf("symlinks no disponibles: %v", err)
	}
	obj, err := archivofs.NewStore(root).Get(context.Background(), "archivo/alias.jpg")
	if err != nil {
		t.Fatal(err)
	}
	_ = obj.Body.Close()
}
