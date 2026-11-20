package archivofb

import "testing"

func TestDecodeLegacyText(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		raw  []byte
		want string
	}{
		{"nil", nil, ""},
		{"empty", []byte{}, ""},
		{"utf8 valid is respected", []byte("JOSÉ NUÑEZ"), "JOSÉ NUÑEZ"},
		{"win1252 E acute", []byte{0x4A, 0x4F, 0x53, 0xC9}, "JOSÉ"},
		{"win1252 enye", []byte{0x4E, 0x55, 0xD1, 0x45, 0x5A}, "NUÑEZ"},
		{"nfd becomes nfc", []byte("José"), "José"},
		{"win1252 euro", []byte{0x80}, "€"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := decodeLegacyText(tc.raw); got != tc.want {
				t.Errorf("decodeLegacyText(%v) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}
