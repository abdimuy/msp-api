#!/usr/bin/env bash
#
# visitas-relleno-updated-at.sh — genera el SQL que rellena MSP_VISITAS.UPDATED_AT
# en las filas viejas, en tandas. Spec visitas §5.1.2; plan P2 Tarea 6; E-VIS-039.
#
# Solo GENERA texto en la salida estándar: no se conecta a ninguna base. Quien
# lo corre decide contra qué base aplica el SQL (isql -i), y en producción eso
# lo autoriza el dueño y se hace fuera de horario (spec §11 paso 4).
#
# Por qué en tandas: una sentencia larga de lectura-escritura congela la marca
# de agua del sync de pagos para toda la flota (incidente 2026-08-17). Cada
# tanda es un UPDATE y un COMMIT, y tras cada COMMIT se cuentan las sentencias
# atoradas (MON$STATEMENTS con MON$STATE = 2): debe salir 0.
#
# Qué escribe: UPDATED_AT = FECHA, solo donde UPDATED_AT es nulo. Es un relleno
# de dato (como el VERSION = 0 de 000064), no lógica en la base. Repetirlo no
# cambia nada: una fila ya rellenada no vuelve a cumplir el WHERE. FECHA y
# UPDATED_AT siguen la misma convención (wall-clock de BusinessTZ,
# docs/module-standards/DATETIME_HANDLING.md), así que el valor es coherente
# con lo que Go escribe con firebird.ToWallClock.
#
# Rompe §5.4.4-2 a propósito: ese requisito (UPDATED_AT estampado en Go dentro
# de la transacción, para la marca segura por tiempo) es para las escrituras
# del API; este relleno de dato lo pide §5.1.2 y pone valores del pasado.
#
# Cuándo es seguro: UPDATED_AT = FECHA solo es seguro ANTES de que algún
# teléfono tenga cursor de visitas (paso 7 del spec §11). Con un cursor ya
# adelante, una fila rellenada con su FECHA queda por detrás y el sync no la
# entrega. Se corre en el paso 4 y se VUELVE A CORRER después del paso 5 y
# antes del 7: las visitas que mete el binario viejo entre 4 y 5 quedan con
# UPDATED_AT en NULL. Después del paso 7 no se corre.
#
# Uso:
#   scripts/visitas-relleno-updated-at.sh <desde YYYY-MM-DD> <hasta YYYY-MM-DD> [horas_por_tanda]
#     desde            primer día incluido (spec: hoy - V, V = 92 días, DA-3)
#     hasta            último día incluido
#     horas_por_tanda  24 (por omisión), 12, 8, 6, 4, 3, 2 o 1. Tope de spec:
#                      10,000 filas por COMMIT; si el conteo de un día lo
#                      pasa, se parte el día con este argumento.
#   scripts/visitas-relleno-updated-at.sh --conteo <desde> <hasta> [horas_por_tanda]
#     genera una consulta de SOLO LECTURA con las filas por día que el relleno
#     tocaría (o por tanda, si se da horas_por_tanda), para elegir el tamaño
#     de tanda antes de correrlo.
#
# Ejemplo (dev; macOS):
#   scripts/visitas-relleno-updated-at.sh $(date -v-92d +%F) $(date +%F) > relleno.sql

set -euo pipefail

uso() {
  sed -n '/^# Uso:/,/^# Ejemplo/p' "$0" | sed 's/^# \{0,1\}//' >&2
  exit 2
}

conteo=0
if [[ "${1:-}" == "--conteo" ]]; then
  conteo=1
  shift
fi
[[ $# -ge 2 && $# -le 3 ]] || uso
desde="$1"
hasta="$2"
horas="${3:-24}"

fecha_valida() {
  [[ "$1" =~ ^[0-9]{4}-[0-9]{2}-[0-9]{2}$ ]] || return 1
  [[ "$(fecha_mas "$1" 0)" == "$1" ]]
}

# fecha_mas <YYYY-MM-DD> <n>: la fecha civil n días después (n puede ser
# negativo), con date de BSD (macOS) o de GNU.
fecha_mas() {
  local n="$2"
  [[ "$n" == -* ]] || n="+$n"
  if date -j -f %F "$1" +%F >/dev/null 2>&1; then
    date -j -v"$n"d -f %F "$1" +%F
  else
    date -d "$1 $n day" +%F
  fi
}

fecha_valida "$desde" || { echo "desde inválido: $desde" >&2; exit 2; }
fecha_valida "$hasta" || { echo "hasta inválido: $hasta" >&2; exit 2; }
[[ ! "$hasta" < "$desde" ]] || { echo "hasta ($hasta) es anterior a desde ($desde)" >&2; exit 2; }
# Spec §5.1.2: solo filas con FECHA >= hoy - V (V = 92 días, DA-3). Una fila
# más vieja nunca la entrega el canal de bajada; rellenarla no sirve de nada.
piso="$(fecha_mas "$(date +%F)" -92)"
[[ ! "$desde" < "$piso" ]] || { echo "desde ($desde) es anterior a hoy - 92 días ($piso)" >&2; exit 2; }
case "$horas" in
  24 | 12 | 8 | 6 | 4 | 3 | 2 | 1) ;;
  *) echo "horas_por_tanda debe dividir 24: $horas" >&2; exit 2 ;;
esac

fin="$(fecha_mas "$hasta" 1)"

if [[ $conteo -eq 1 ]]; then
  if [[ $# -eq 2 ]]; then
    cat <<EOF
-- Conteo de SOLO LECTURA: filas por día que el relleno tocaría ($desde a $hasta).
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SELECT CAST(FECHA AS DATE) AS DIA, COUNT(*) AS FILAS
  FROM MSP_VISITAS
 WHERE UPDATED_AT IS NULL
   AND FECHA >= TIMESTAMP '$desde 00:00:00' AND FECHA < TIMESTAMP '$fin 00:00:00'
 GROUP BY 1 ORDER BY 1;
COMMIT;
EOF
  else
    # Con horas por tanda: filas por TANDA (TANDA = hora de inicio / horas),
    # que es lo que va en cada COMMIT y lo que topa §5.1.2.
    cat <<EOF
-- Conteo de SOLO LECTURA: filas por tanda de $horas h ($desde a $hasta).
SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;
SELECT CAST(FECHA AS DATE) AS DIA, EXTRACT(HOUR FROM FECHA) / $horas AS TANDA, COUNT(*) AS FILAS
  FROM MSP_VISITAS
 WHERE UPDATED_AT IS NULL
   AND FECHA >= TIMESTAMP '$desde 00:00:00' AND FECHA < TIMESTAMP '$fin 00:00:00'
 GROUP BY 1, 2 ORDER BY 1, 2;
COMMIT;
EOF
  fi
  exit 0
fi

echo "-- Relleno de MSP_VISITAS.UPDATED_AT, $desde a $hasta, tandas de $horas h."
echo "-- Generado por scripts/visitas-relleno-updated-at.sh. Spec visitas §5.1.2."
echo "SET AUTODDL OFF;"
echo "SET HEADING OFF;"
echo "SET COUNT ON;"
dia="$desde"
while [[ "$dia" != "$fin" ]]; do
  sig="$(fecha_mas "$dia" 1)"
  for ((h = 0; h < 24; h += horas)); do
    ini="$(printf '%s %02d:00:00' "$dia" "$h")"
    if ((h + horas >= 24)); then
      lim="$sig 00:00:00"
    else
      lim="$(printf '%s %02d:00:00' "$dia" $((h + horas)))"
    fi
    cat <<EOF
SET TRANSACTION READ WRITE ISOLATION LEVEL READ COMMITTED;
UPDATE MSP_VISITAS SET UPDATED_AT = FECHA
 WHERE UPDATED_AT IS NULL AND FECHA >= TIMESTAMP '$ini' AND FECHA < TIMESTAMP '$lim';
COMMIT;
SELECT 'TANDA $ini ATORADAS', COUNT(*) FROM MON\$STATEMENTS WHERE MON\$STATE = 2;
COMMIT;
EOF
  done
  dia="$sig"
done
