#!/usr/bin/env bash
# Medición SOLO LECTURA de M4 (spec 2026-10-15-desempeno-pulido-2 §7; plan
# Tarea 2; E-INF-022): % de cobro y "por cobrar" de Patricio de la Luz (R/03)
# contra un usuario de control cuyas dos cifras sí cuadran.
#
# La corre EL DUEÑO con su propio token (el agente nunca lo ve):
#   MSP_TOKEN='<token>' API='https://apidev.loclx.io' \
#   UID_PATRICIO='<uid>' UID_CONTROL='<uid>' ./m4-desglose.sh
#
# Los uid salen del tablero que ya bajó capturar.sh:
#   jq -r '.usuarios[] | "\(.uid)  \(.zona_nombre)  \(.nombre)"' tablero_semana.json
#
# Sólo GET. Descarga, para los dos usuarios y en la misma pasada, el desglose
# de rutas (Cobranza semanal), las cuentas de desempeño y el tablero, para que
# las tres lecturas compartan el mismo momento.
set -euo pipefail
: "${MSP_TOKEN:?falta MSP_TOKEN}"
: "${API:?falta API}"
: "${UID_PATRICIO:?falta UID_PATRICIO}"
: "${UID_CONTROL:?falta UID_CONTROL}"
SALIDA="${SALIDA:-$HOME/Documents/msp-gestion/mediciones/2026-10-16-desempeno}"
mkdir -p "$SALIDA"

get() {
  local tmp="$2.parcial"
  printf 'Authorization: Bearer %s\n' "$MSP_TOKEN" |
    curl -fsS --max-time 180 -H @- "$API$1" -o "$tmp" && mv "$tmp" "$2"
}

date -u +%FT%TZ > "$SALIDA/m4_fecha.txt"
get "/v2/desempeno/usuarios?periodo=semana" "$SALIDA/m4_tablero.json"
for u in "$UID_PATRICIO" "$UID_CONTROL"; do
  get "/v2/rutas/usuarios/$u/cobranza" "$SALIDA/m4_rutas_$u.json"
  get "/v2/desempeno/usuarios/$u/cuentas" "$SALIDA/m4_cuentas_$u.json"
done
printf '%s\n%s\n' "$UID_PATRICIO" "$UID_CONTROL" > "$SALIDA/m4_uids.txt"
echo "listo: $SALIDA (m4_*)"
