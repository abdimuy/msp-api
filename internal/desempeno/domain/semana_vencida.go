//nolint:misspell // vocabulario español por convención del proyecto.
package domain

import "time"

// DiasSemanaVencida es el umbral: un inicio de semana con MÁS de 14 × 24 h respecto de
// ahora es una semana abandonada (D19, E-INF-020). Sus cifras de 300 días no
// se pueden leer y su ventana costaba 44 s y 16.7 MB al tablero (MEDIDO dev).
const DiasSemanaVencida = 14

const duracionSemanaVencida = DiasSemanaVencida * 24 * time.Hour

// SemanaVencidaEn dice si el inicio de semana tiene más de 14 días respecto de
// ahora (el mismo ahora de toda la respuesta). Sin inicio no es vencida: es
// "sin configurar".
func (u UsuarioCobranza) SemanaVencidaEn(ahora time.Time) bool {
	return u.InicioSemana != nil && ahora.Sub(*u.InicioSemana) > duracionSemanaVencida
}

// DiasNavegables son los días que la ficha deja elegir: del día del inicio de
// semana a hoy (≤ 15 por definición). Con semana vencida, ninguno (arreglo
// vacío, no nil): decisión del dueño 2026-10-19, la ficha de un vencido sólo
// muestra el aviso (E-INF-020). Sustituye a "los últimos 14 días de negocio".
// La ventana de 14 d de Actividad de un vencido no sale de aquí
// (app/actividad.go usa DiasSemanaVencida). nil sin inicio de semana.
func DiasNavegables(u UsuarioCobranza, ahora time.Time, loc *time.Location) []Fecha {
	if u.InicioSemana == nil {
		return nil
	}
	out := []Fecha{}
	if u.SemanaVencidaEn(ahora) {
		return out
	}
	hoy := DiaDe(ahora, loc)
	desde := DiaDe(*u.InicioSemana, loc)
	for d := desde; !d.Despues(hoy); d = d.Siguiente() {
		out = append(out, d)
	}
	return out
}
