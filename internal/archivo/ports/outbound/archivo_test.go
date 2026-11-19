package outbound

import "testing"

func TestImagenKey(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name   string
		in     string
		want   string
		wantOK bool
	}{
		{"valida", "/uploads/ventas-locales/venta-a-b.jpg", "archivo/venta-a-b.jpg", true},
		{"vacia", "", "", false},
		{"otro prefijo", "/etc/passwd", "", false},
		{"dotdot", "/uploads/ventas-locales/../x.jpg", "", false},
		{"subdirectorio", "/uploads/ventas-locales/a/b.jpg", "", false},
		{"backslash", "/uploads/ventas-locales/a\\b.jpg", "", false},
		{"sin nombre", "/uploads/ventas-locales/", "", false},
		{"nul", "/uploads/ventas-locales/a\x00b.jpg", "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got, ok := ImagenKey(tc.in)
			if got != tc.want || ok != tc.wantOK {
				t.Fatalf("ImagenKey(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
