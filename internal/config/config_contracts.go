// Package config is the cross-module surface of the config bounded context.
// Other modules import only this package — never internal/config/domain,
// internal/config/app or internal/config/infra (depguard).
package config

import "context"

// ZonasExcluidasDesempenoReader lee las zonas que no aparecen en "Desempeño de
// cobradores" (D20, tabla MSP_CFG_DESEMPENO_ZONAS_EXCLUIDAS). Lo satisface
// *configapp.Service; la prueba de su paquete lo amarra.
type ZonasExcluidasDesempenoReader interface {
	// ZonasExcluidasDesempeno devuelve los ZONA_ID excluidos de desempeño, en orden ascendente.
	ZonasExcluidasDesempeno(ctx context.Context) ([]int, error)
}
