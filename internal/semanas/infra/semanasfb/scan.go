package semanasfb

import (
	"database/sql"
	"time"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

func errEscaneo(col string) error {
	return apperror.NewInternal("firebird_scan_error", "no se pudo decodificar valor de base de datos").
		WithSource("firebird").WithField("column", col)
}

// tiempoNulo envuelve para escribir: nil si no hay valor, ToWallClock si lo hay.
func tiempoNulo(t *time.Time) any {
	if t == nil {
		return nil
	}
	return firebird.ToWallClock(t.UTC())
}

func uuidNulo(u *uuid.UUID) any {
	if u == nil {
		return nil
	}
	return u.String()
}

func textoNulo(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func intNulo(p *int) any {
	if p == nil {
		return nil
	}
	return *p
}

func boolSmall(b bool) int {
	if b {
		return 1
	}
	return 0
}

func leerTiempoNulo(raw any, col string) (*time.Time, error) {
	nt, err := firebird.ScanNullUTCTime(raw)
	if err != nil {
		return nil, errEscaneo(col)
	}
	if !nt.Valid {
		return nil, nil //nolint:nilnil // nil = columna NULL
	}
	t := nt.Time
	return &t, nil
}

func leerTiempo(raw any, col string) (time.Time, error) {
	t, err := firebird.ScanUTCTime(raw)
	if err != nil {
		return time.Time{}, errEscaneo(col)
	}
	return t, nil
}

func leerUUIDNulo(s sql.NullString, col string) (*uuid.UUID, error) {
	if !s.Valid || s.String == "" {
		return nil, nil //nolint:nilnil // nil = columna NULL
	}
	u, err := uuid.Parse(s.String)
	if err != nil {
		return nil, errEscaneo(col)
	}
	return &u, nil
}

func leerUUID(s, col string) (uuid.UUID, error) {
	u, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, errEscaneo(col)
	}
	return u, nil
}

func leerIntNulo(n sql.NullInt64) *int {
	if !n.Valid {
		return nil
	}
	v := int(n.Int64)
	return &v
}

// leerBlob convierte un BLOB SUB_TYPE TEXT, que el driver entrega como []byte
// o string según la versión, en string.
func leerBlob(raw any) string {
	switch v := raw.(type) {
	case nil:
		return ""
	case []byte:
		return string(v)
	case string:
		return v
	default:
		return ""
	}
}
