#!/usr/bin/env bash
#
# visitas-p2-aplicar-dev.sh — aplica en la base de DEV las migraciones 000067 y
# 000068 de visitas P2 y corre el relleno de UPDATED_AT en tandas, con un alto
# en cuanto algo sale mal. Plan P2 Tarea 6; E-VIS-039.
#
# SOLO DEV y SOLO con autorización del dueño. Nunca contra producción (allá
# las migraciones se aplican a mano por el runbook, spec §11 paso 4).
#
# Pasos, en orden; si uno falla, no corre el siguiente:
#   0. aviso: detener msp-api-dev durante el ALTER (riesgo de «object in use»,
#      INFERIDO, sin medir). Pide confirmación o la bandera --ya-detuve-api.
#   1. snapshot (make fb-snapshot NAME=antes-000067) y comprobación de que el
#      archivo existe.
#   2. make fb-migrate-up conservando su código de salida; ante cualquier
#      SQLSTATE en la salida se detiene e imprime el comando de restauración:
#      isql corre sin -bail y una migración que falla igual queda registrada
#      (Makefile:176-178).
#   3. conteo de solo lectura por tanda; se detiene si alguna tanda pasa de
#      10,000 filas (spec §5.1.2) y pide un tamaño de tanda menor.
#   4. relleno en tandas; se detiene ante un SQLSTATE o una tanda con
#      ATORADAS distinto de 0.
#   5. consulta de catálogo (scripts/medicion/visitas-p2-t06-catalogo.sql).
#
# El relleno UPDATED_AT = FECHA solo es seguro antes de que algún teléfono
# tenga cursor de visitas: ver el encabezado de visitas-relleno-updated-at.sh.
#
# Uso:
#   scripts/visitas-p2-aplicar-dev.sh [--ya-detuve-api] [--horas N]
#     --ya-detuve-api  no pregunta: msp-api-dev ya está detenido.
#     --horas N        horas por tanda del relleno (24 por omisión; 12, 8, 6,
#                      4, 3, 2 o 1 si algún día pasa de 10,000 filas).
#
# Contenedor y base FIJOS: mueblera-firebird y /firebird/data/MUEBLERA.FDB.
# Ni el entorno ni el .env los desvían: si traen otro valor, el guion se
# detiene (medido por el revisor: con FB_DATABASE=servidor-prod:/x/BASE.FDB
# la versión anterior corría isql contra esa base remota). Una FB_DATABASE con
# «:» (host remoto) se rechaza siempre. El .env solo se carga desde dentro del
# repositorio.
#
# Variables:
#   FB_SNAPSHOTS_DIR  /Volumes/M2-1TB/Developer/msp-api/data/firebird-snapshots
#                     Ruta FUERA del worktree, para que el snapshot no se
#                     borre con él. Es la ruta que fija el arreglo del Makefile
#                     (fix/makefile-migrate-bail); mientras no esté fusionado,
#                     este guion la pasa a make por línea de comandos.
#   FB_USER, FB_PASSWORD  los del .env (SYSDBA / masterkey en dev).
#   MSP_GUION_PRUEBA=1    SOLO para la prueba automática (docker y make
#                     falsos): permite FB_CONTAINER, FB_DATABASE y ENV_FILE
#                     propios. Nunca se usa a mano.

set -euo pipefail

RAIZ="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
cd "$RAIZ"

alto() { # $1 = motivo
  echo "ALTO: $1" >&2
  exit 1
}

CONTENEDOR_FIJO=mueblera-firebird
BASE_FIJA=/firebird/data/MUEBLERA.FDB
prueba=0
[[ "${MSP_GUION_PRUEBA:-}" == "1" ]] && prueba=1

# fijos_o_alto <origen>: sin la bandera de prueba, contenedor y base solo
# pueden valer lo fijo. Se revisa antes y después de cargar el .env, para que
# ninguno de los dos los desvíe.
fijos_o_alto() {
  [[ $prueba -eq 1 ]] && return 0
  [[ "${FB_CONTAINER:-$CONTENEDOR_FIJO}" == "$CONTENEDOR_FIJO" ]] \
    || alto "FB_CONTAINER=$FB_CONTAINER ($1): este guion solo corre contra $CONTENEDOR_FIJO"
  [[ "${FB_DATABASE:-$BASE_FIJA}" == "$BASE_FIJA" ]] \
    || alto "FB_DATABASE=$FB_DATABASE ($1): este guion solo corre contra $BASE_FIJA"
}
fijos_o_alto "entorno"

ENV_FILE="${ENV_FILE:-$RAIZ/.env}"
if [[ $prueba -eq 0 && -e "$ENV_FILE" ]]; then
  env_real="$(cd "$(dirname "$ENV_FILE")" && pwd -P)/$(basename "$ENV_FILE")"
  case "$env_real" in
    "$RAIZ"/*) ;;
    *) alto "ENV_FILE fuera del repositorio: $ENV_FILE" ;;
  esac
fi
if [[ -f "$ENV_FILE" ]]; then
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
fi

fijos_o_alto "$ENV_FILE"
if [[ $prueba -eq 0 ]]; then
  FB_CONTAINER="$CONTENEDOR_FIJO"
  FB_DATABASE="$BASE_FIJA"
else
  FB_CONTAINER="${FB_CONTAINER:-$CONTENEDOR_FIJO}"
  FB_DATABASE="${FB_DATABASE:-$BASE_FIJA}"
fi
[[ "$FB_DATABASE" != *:* ]] || alto "FB_DATABASE con host (lleva «:»): $FB_DATABASE"
export FB_CONTAINER FB_DATABASE

# Depende de fix/makefile-migrate-bail: ahí el Makefile toma esta misma ruta.
FB_SNAPSHOTS_DIR="${FB_SNAPSHOTS_DIR:-/Volumes/M2-1TB/Developer/msp-api/data/firebird-snapshots}"
FB_USER="${FB_USER:-SYSDBA}"
FB_PASSWORD="${FB_PASSWORD:-masterkey}"
ISQL=/usr/local/firebird/bin/isql
SNAPSHOT=antes-000067
TOPE_FILAS_POR_TANDA=10000
# make recibe contenedor y base por línea de comandos: así ni el entorno ni
# el Makefile los cambian.
MAKE_FB=(FB_CONTAINER="$FB_CONTAINER" FB_DATABASE="$FB_DATABASE" FB_SNAPSHOTS_DIR="$FB_SNAPSHOTS_DIR")
RESTAURAR="cd $(printf '%q' "$RAIZ") && make fb-restore NAME=$SNAPSHOT $(printf '%q ' "${MAKE_FB[@]}")"

ya_detuve=0
horas=24
while [[ $# -gt 0 ]]; do
  case "$1" in
    --ya-detuve-api) ya_detuve=1; shift ;;
    --horas) [[ $# -ge 2 ]] || { echo "falta el valor de --horas" >&2; exit 2; }; horas="$2"; shift 2 ;;
    *) echo "argumento desconocido: $1" >&2; exit 2 ;;
  esac
done

case "$horas" in
  24 | 12 | 8 | 6 | 4 | 3 | 2 | 1) ;;
  *) echo "--horas debe dividir 24: $horas" >&2; exit 2 ;;
esac

alto_con_restauracion() { # $1 = motivo
  echo "ALTO: $1" >&2
  echo "Para volver al estado anterior: $RESTAURAR" >&2
  exit 1
}

# isql_archivo <archivo local> <nombre en el contenedor> <salida local>
isql_archivo() {
  docker cp "$1" "$FB_CONTAINER:/tmp/$2"
  docker exec "$FB_CONTAINER" "$ISQL" -u "$FB_USER" -p "$FB_PASSWORD" -ch UTF8 \
    -i "/tmp/$2" "$FB_DATABASE" >"$3" 2>&1
}

hoy="$(date +%F)"
if date -v-92d +%F >/dev/null 2>&1; then
  desde="$(date -v-92d +%F)"
else
  desde="$(date -d '92 days ago' +%F)"
fi

trabajo="$(mktemp -d)"
trap 'rm -rf "$trabajo"' EXIT

# ── 0. aviso ──────────────────────────────────────────────────────────────
echo "AVISO: detén msp-api-dev antes de seguir (docker stop msp-api-dev)."
echo "  El ALTER TABLE de 000067 puede fallar con «object in use» si el API"
echo "  tiene abierta MSP_VISITAS (INFERIDO, sin medir)."
if [[ $ya_detuve -eq 0 ]]; then
  respuesta=""
  read -r -p "Escribe 'detenido' para seguir: " respuesta || true
  [[ "$respuesta" == "detenido" ]] || alto "no se confirmó que msp-api-dev esté detenido"
fi

# ── 1. snapshot ───────────────────────────────────────────────────────────
echo "▶ 1/5 snapshot $SNAPSHOT en $FB_SNAPSHOTS_DIR"
# Un snapshot viejo con el mismo nombre haría pasar la comprobación de abajo
# aunque gbak fallara (con el Makefile de main el fallo no siempre detiene).
if [[ -e "$FB_SNAPSHOTS_DIR/$SNAPSHOT.fbk" ]]; then
  alto "ya existe $FB_SNAPSHOTS_DIR/$SNAPSHOT.fbk; muévelo o bórralo antes de seguir (no se aplicó nada)"
fi
make fb-snapshot NAME="$SNAPSHOT" "${MAKE_FB[@]}" \
  || alto "el snapshot falló; no se aplicó nada"
[[ -s "$FB_SNAPSHOTS_DIR/$SNAPSHOT.fbk" ]] \
  || alto "no está el snapshot $FB_SNAPSHOTS_DIR/$SNAPSHOT.fbk; no se aplicó nada"

# ── 2. migraciones ────────────────────────────────────────────────────────
echo "▶ 2/5 make fb-migrate-up"
salida_mig="$trabajo/migrate.log"
rc_mig=0
make fb-migrate-up "${MAKE_FB[@]}" >"$salida_mig" 2>&1 || rc_mig=$?
cat "$salida_mig"
[[ $rc_mig -eq 0 ]] || alto_con_restauracion "make fb-migrate-up salió con código $rc_mig"
if grep -q 'SQLSTATE' "$salida_mig"; then
  alto_con_restauracion "hay SQLSTATE en la salida de las migraciones (isql no se detiene solo)"
fi

# ── 3. conteo ─────────────────────────────────────────────────────────────
echo "▶ 3/5 conteo de solo lectura por tanda de $horas h, $desde a $hoy"
if [[ $horas -eq 24 ]]; then
  bash scripts/visitas-relleno-updated-at.sh --conteo "$desde" "$hoy" >"$trabajo/conteo.sql"
else
  bash scripts/visitas-relleno-updated-at.sh --conteo "$desde" "$hoy" "$horas" >"$trabajo/conteo.sql"
fi
salida_conteo="$trabajo/conteo.out"
isql_archivo "$trabajo/conteo.sql" visitas-p2-conteo.sql "$salida_conteo" \
  || { cat "$salida_conteo"; alto "falló el conteo"; }
cat "$salida_conteo"
if grep -q 'SQLSTATE' "$salida_conteo"; then alto "hay SQLSTATE en el conteo"; fi
# Cada renglón empieza con el día y termina con las filas (con o sin la
# columna TANDA en medio): el máximo es el de la tanda más grande.
maximo="$(awk '$1 ~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]$/ && $NF ~ /^[0-9]+$/ { if ($NF + 0 > m) m = $NF + 0 } END { print m + 0 }' "$salida_conteo")"
echo "  máximo de filas en una tanda: $maximo"
if [[ $maximo -gt $TOPE_FILAS_POR_TANDA ]]; then
  if [[ $horas -eq 24 ]]; then
    alto "un día tiene $maximo filas (> $TOPE_FILAS_POR_TANDA por tanda); vuelve a correr con --horas 12 o menos (tercer argumento de visitas-relleno-updated-at.sh)"
  fi
  alto "una tanda de $horas h tiene $maximo filas (> $TOPE_FILAS_POR_TANDA); vuelve a correr con un --horas menor"
fi

# ── 4. relleno ────────────────────────────────────────────────────────────
echo "▶ 4/5 relleno de UPDATED_AT, tandas de $horas h"
bash scripts/visitas-relleno-updated-at.sh "$desde" "$hoy" "$horas" >"$trabajo/relleno.sql"
salida_relleno="$trabajo/relleno.out"
isql_archivo "$trabajo/relleno.sql" visitas-p2-relleno.sql "$salida_relleno" \
  || { cat "$salida_relleno"; alto "falló el relleno"; }
grep -E 'ATORADAS|SQLSTATE' "$salida_relleno" || true
if grep -q 'SQLSTATE' "$salida_relleno"; then alto "hay SQLSTATE en el relleno"; fi
if ! grep -q 'ATORADAS' "$salida_relleno"; then alto "el relleno no reportó ninguna tanda"; fi
atoradas="$(awk '/ATORADAS/ { if ($NF != "0") n++ } END { print n + 0 }' "$salida_relleno")"
[[ $atoradas -eq 0 ]] || alto "$atoradas tandas con sentencias atoradas; revisa MON\$STATEMENTS antes de seguir"

# ── 5. catálogo ───────────────────────────────────────────────────────────
echo "▶ 5/5 consulta de catálogo"
salida_cat="$trabajo/catalogo.out"
isql_archivo scripts/medicion/visitas-p2-t06-catalogo.sql visitas-p2-catalogo.sql "$salida_cat" \
  || { cat "$salida_cat"; alto "falló la consulta de catálogo"; }
cat "$salida_cat"
if grep -q 'SQLSTATE' "$salida_cat"; then alto "hay SQLSTATE en la consulta de catálogo"; fi

echo "✔ listo. Vuelve a levantar msp-api-dev (docker start msp-api-dev)."
