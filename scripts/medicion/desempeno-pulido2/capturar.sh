#!/usr/bin/env bash
# Medición SOLO LECTURA de docs/superpowers/plans/2026-10-16-desempeno-pulido-2.md,
# Tarea 1 (M1, M2, M6 y la parte de producción de M3). Evidencia: E-INF-018,
# E-INF-019, E-INF-020, E-INF-021 en docs/evidencia/infra.md.
#
# La corre EL DUEÑO con su propio token (el agente nunca lo ve):
#   MSP_TOKEN='<token>' API='https://apidev.loclx.io' ./capturar.sh
#
# Sólo hace GET a /v2/desempeno (contrato v2.1 vigente): el tablero de la
# semana y de hoy, y las cuentas de cada usuario configurado. No escribe nada
# en el servidor. Las salidas tienen nombres de clientes: van FUERA del repo,
# en $SALIDA. El token viaja por la entrada estándar de curl (no aparece en
# `ps` ni en la salida).
set -euo pipefail
: "${MSP_TOKEN:?falta MSP_TOKEN}"
: "${API:?falta API}"
command -v jq >/dev/null || { echo "falta jq" >&2; exit 1; }
SALIDA="${SALIDA:-$HOME/Documents/msp-gestion/mediciones/2026-10-16-desempeno}"
mkdir -p "$SALIDA"

# get RUTA DESTINO: escribe sólo si la respuesta fue 2xx (nunca un archivo a medias).
get() {
  local tmp="$2.parcial"
  printf 'Authorization: Bearer %s\n' "$MSP_TOKEN" |
    curl -fsS --max-time 180 -H @- "$API$1" -o "$tmp" && mv "$tmp" "$2"
}

date -u +%FT%TZ > "$SALIDA/fecha.txt"
get "/v2/desempeno/usuarios?periodo=semana" "$SALIDA/tablero_semana.json"
get "/v2/desempeno/usuarios?periodo=hoy" "$SALIDA/tablero_hoy.json"
rm -f "$SALIDA/cuentas_fallidas.txt"
n=0
while read -r uid; do
  if get "/v2/desempeno/usuarios/$uid/cuentas" "$SALIDA/cuentas_$uid.json"; then
    n=$((n + 1))
  else
    rm -f "$SALIDA/cuentas_$uid.json.parcial"
    echo "$uid" >> "$SALIDA/cuentas_fallidas.txt"
  fi
  sleep "${PAUSA_S:-1}"
done < <(jq -r '.usuarios[] | select(.configurado) | .uid' "$SALIDA/tablero_semana.json")
fallidas=0
[ -f "$SALIDA/cuentas_fallidas.txt" ] && fallidas=$(wc -l < "$SALIDA/cuentas_fallidas.txt" | tr -d ' ')
echo "listo: $SALIDA ($n cuentas, $fallidas fallidas)"
