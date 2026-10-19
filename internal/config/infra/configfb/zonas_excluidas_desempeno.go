package configfb

// MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS (migración 000066): nuestra tabla, así que
// todo valor sale de Go (CLAUDE.md §1) y el nombre de la zona se lee de
// ZONAS_CLIENTES, que es CHARACTER SET NONE (firebird.Win1252).

import (
	"context"
	"database/sql"

	"github.com/google/uuid"

	"github.com/abdimuy/msp-api/internal/config/ports/outbound"

	configdomain "github.com/abdimuy/msp-api/internal/config/domain"
	"github.com/abdimuy/msp-api/internal/platform/apperror"
	"github.com/abdimuy/msp-api/internal/platform/firebird"
)

var _ outbound.ZonasExcluidasDesempenoRepo = (*ConfigRepo)(nil)

const selectZonasExcluidasDesempeno = `
SELECT z.ZONA_ID, zc.NOMBRE, z.CREATED_AT, z.CREATED_BY
FROM MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS z
LEFT JOIN ZONAS_CLIENTES zc ON zc.ZONA_CLIENTE_ID = z.ZONA_ID
ORDER BY z.ZONA_ID`

// ListarZonasExcluidasDesempeno devuelve todas las zonas excluidas por ZONA_ID.
func (r *ConfigRepo) ListarZonasExcluidasDesempeno(ctx context.Context) ([]configdomain.ZonaExcluidaDesempeno, error) {
	q := firebird.GetQuerier(ctx, r.pool.DB)
	rows, err := q.QueryContext(ctx, selectZonasExcluidasDesempeno)
	if err != nil {
		return nil, firebird.MapError(err)
	}
	defer func() { _ = rows.Close() }()

	var out []configdomain.ZonaExcluidaDesempeno
	for rows.Next() {
		var (
			z         configdomain.ZonaExcluidaDesempeno
			nombre    firebird.Win1252 // ZONAS_CLIENTES.NOMBRE — NONE; LEFT JOIN: Win1252 maps NULL → ""
			creadoRaw any
			por       string
		)
		if serr := rows.Scan(&z.ZonaID, &nombre, &creadoRaw, &por); serr != nil {
			return nil, firebird.MapError(serr)
		}
		creado, terr := firebird.ScanUTCTime(creadoRaw)
		if terr != nil {
			return nil, terr
		}
		id, perr := uuid.Parse(por)
		if perr != nil {
			return nil, apperror.NewInternal("firebird_scan_error", "no se pudo decodificar valor de base de datos").
				WithSource("firebird").WithField("column", "CREATED_BY")
		}
		z.ZonaNombre = string(nombre)
		z.CreatedAt = creado
		z.CreatedBy = id
		out = append(out, z)
	}
	if err := rows.Err(); err != nil {
		return nil, firebird.MapError(err)
	}
	return out, nil
}

const (
	existeZonaExcluidaDesempeno = `SELECT COUNT(*) FROM MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS WHERE ZONA_ID = ?`
	insertZonaExcluidaDesempeno = `
INSERT INTO MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS (ZONA_ID, CREATED_AT, CREATED_BY)
VALUES (?, ?, ?)`
	deleteZonaExcluidaDesempeno = `DELETE FROM MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS WHERE ZONA_ID = ?`
)

// AgregarZonaExcluidaDesempeno inserta la zona; si ya está no hace nada. Usa
// SELECT COUNT previo y no MERGE (bug de parámetros del driver).
func (r *ConfigRepo) AgregarZonaExcluidaDesempeno(ctx context.Context, z configdomain.ZonaExcluidaDesempeno) error {
	return firebird.RunInTx(ctx, r.pool.DB, func(ctx context.Context) error {
		q := firebird.GetQuerier(ctx, r.pool.DB)
		var n sql.NullInt64
		if err := q.QueryRowContext(ctx, existeZonaExcluidaDesempeno, z.ZonaID).Scan(&n); err != nil {
			return firebird.MapError(err)
		}
		if n.Int64 > 0 {
			return nil
		}
		if _, err := q.ExecContext(ctx, insertZonaExcluidaDesempeno,
			z.ZonaID, firebird.ToWallClock(z.CreatedAt), z.CreatedBy.String()); err != nil {
			return firebird.MapError(err)
		}
		return nil
	})
}

// QuitarZonaExcluidaDesempeno borra la zona; si no está no hace nada.
func (r *ConfigRepo) QuitarZonaExcluidaDesempeno(ctx context.Context, zonaID int) error {
	q := firebird.GetQuerier(ctx, r.pool.DB)
	if _, err := q.ExecContext(ctx, deleteZonaExcluidaDesempeno, zonaID); err != nil {
		return firebird.MapError(err)
	}
	return nil
}
