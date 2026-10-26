#!/usr/bin/env bash
# Corrida ÚNICA de producción, SOLO LECTURA (sólo GET), de las mediciones del
# plan 2026-10-16-desempeno-pulido-2, Tareas 1 y 2 (E-INF-018…022). La corre
# EL DUEÑO con su propio token; el agente nunca lo ve.
#
#   cd scripts/medicion/desempeno-pulido2
#   MSP_TOKEN='<token>' API='https://apidev.loclx.io' UID_CONTROL='<uid>' ./medir-produccion.sh
#
# 1. capturar.sh: tablero semana/hoy y las cuentas de cada usuario configurado.
# 2. analizar.jq → analisis.json (M1, M2, M3, M6; sin nombres de clientes).
# 3. M4: el uid de Patricio de la Luz se toma del tablero (zona R/03 y nombre
#    con "patricio"); UID_PATRICIO lo fija a mano. UID_CONTROL lo elige el
#    dueño: un usuario cuyas cifras de % y por cobrar sí cuadran. Sin
#    UID_CONTROL el paso 3 no corre y se imprime la lista para elegirlo.
#
# Todo queda en $SALIDA (fuera del repo; las cuentas traen nombres de clientes).
set -euo pipefail
: "${MSP_TOKEN:?falta MSP_TOKEN}"
: "${API:?falta API}"
AQUI="$(cd "$(dirname "$0")" && pwd)"
export SALIDA="${SALIDA:-$HOME/Documents/msp-gestion/mediciones/2026-10-16-desempeno}"

"$AQUI/capturar.sh"
cd "$SALIDA"
jq -n -f "$AQUI/analizar.jq" --slurpfile t tablero_semana.json \
  --slurpfile c <(jq -s . cuentas_*.json) > analisis.json
echo "analisis.json listo"

if [ -z "${UID_PATRICIO:-}" ]; then
  UID_PATRICIO="$(jq -r '[.usuarios[] | select(.zona_nombre == "R/03" and (.nombre | ascii_downcase | test("patricio")))]
    | if length == 1 then .[0].uid else "" end' tablero_semana.json)"
fi
if [ -z "$UID_PATRICIO" ] || [ -z "${UID_CONTROL:-}" ]; then
  echo
  echo "M4 no corrió: falta $( [ -z "$UID_PATRICIO" ] && echo 'UID_PATRICIO (no hay uno solo en R/03 con "patricio")' ) $( [ -z "${UID_CONTROL:-}" ] && echo 'UID_CONTROL' )."
  echo "Elija de esta lista y vuelva a correr con UID_CONTROL='<uid>' (y UID_PATRICIO si hizo falta):"
  jq -r '.usuarios[] | select(.configurado) | [.uid, .zona_nombre, .nombre, ("pct=" + (.cobro.pct // "null")), ("falta=" + .cobro.falta)] | @tsv' tablero_semana.json
  exit 0
fi
export UID_PATRICIO UID_CONTROL
"$AQUI/m4-desglose.sh"
for u in "$UID_PATRICIO" "$UID_CONTROL"; do
  jq -n -f "$AQUI/analizar-m4.jq" --arg uid "$u" \
    --slurpfile r "m4_rutas_$u.json" --slurpfile t m4_tablero.json > "analisis_m4_$u.json"
done
echo "listo: $SALIDA (analisis.json, analisis_m4_$UID_PATRICIO.json, analisis_m4_$UID_CONTROL.json)"
