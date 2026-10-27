package visitasfb

// Ganchos solo para las pruebas del paquete externo visitasfb_test.

// PredicadoZonaParaPruebas expone el predicado único a las pruebas de
// integración, que leen la bajada con él (E-VIS-056).
var PredicadoZonaParaPruebas = predicadoZona

// ArgsPredicadoParaPruebas expone los argumentos del predicado.
var ArgsPredicadoParaPruebas = argsPredicado

// WithSinReestampaParaPruebas apaga la regla 3 (reestampa tras un COMMIT
// tardío) para aislar la regla 2 en una prueba.
func WithSinReestampaParaPruebas() Opcion {
	return func(r *Repo) { r.sinReestampa = true }
}

// WithMarcaApagadaParaPruebas apaga la marca segura de la bajada (Upper =
// ahora): el control positivo de E-VIS-013, que debe perder el commit tardío.
func WithMarcaApagadaParaPruebas() Opcion {
	return func(r *Repo) { r.sinMarca = true }
}
