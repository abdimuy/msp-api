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
#   3. conteo de solo lectura por día; se detiene si algún día pasa de 10,000
#      filas (spec §5.1.2) y pide un tamaño de tanda de 12 horas o menos.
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
# Variables (con sus valores por omisión):
#   FB_SNAPSHOTS_DIR  /Volumes/M2-1TB/Developer/msp-api/data/firebird-snapshots
#                     Ruta FUERA del worktree, para que el snapshot no se
#                     borre con él. Es la ruta que fija el arreglo del Makefile
#                     (fix/makefile-migrate-bail); mientras no esté fusionado,
#                     este guion la pasa a make por línea de comandos.
#   FB_CONTAINER      mueblera-firebird
#   FB_DATABASE       /firebird/data/MUEBLERA.FDB
#   FB_USER, FB_PASSWORD  los del .env (SYSDBA / masterkey en dev)
#   ENV_FILE          .env del repositorio (se carga si existe)

set -euo pipefail

RAIZ="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
cd "$RAIZ"

ENV_FILE="${ENV_FILE:-$RAIZ/.env}"
if [[ -f "$ENV_FILE" ]]; then
  set -a
  # shellcheck disable=SC1090
  source "$ENV_FILE"
  set +a
fi

# Depende de fix/makefile-migrate-bail: ahí el Makefile toma esta misma ruta.
FB_SNAPSHOTS_DIR="${FB_SNAPSHOTS_DIR:-/Volumes/M2-1TB/Developer/msp-api/data/firebird-snapshots}"
FB_CONTAINER="${FB_CONTAINER:-mueblera-firebird}"
FB_DATABASE="${FB_DATABASE:-/firebird/data/MUEBLERA.FDB}"
FB_USER="${FB_USER:-SYSDBA}"
FB_PASSWORD="${FB_PASSWORD:-masterkey}"
ISQL=/usr/local/firebird/bin/isql
SNAPSHOT=antes-000067
TOPE_FILAS_POR_TANDA=10000
RESTAURAR="make fb-restore NAME=$SNAPSHOT FB_SNAPSHOTS_DIR=$FB_SNAPSHOTS_DIR"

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

alto() { # $1 = motivo
  echo "ALTO: $1" >&2
  exit 1
}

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
make fb-snapshot NAME="$SNAPSHOT" FB_SNAPSHOTS_DIR="$FB_SNAPSHOTS_DIR" \
  || alto "el snapshot falló; no se aplicó nada"
[[ -s "$FB_SNAPSHOTS_DIR/$SNAPSHOT.fbk" ]] \
  || alto "no está el snapshot $FB_SNAPSHOTS_DIR/$SNAPSHOT.fbk; no se aplicó nada"

# ── 2. migraciones ────────────────────────────────────────────────────────
echo "▶ 2/5 make fb-migrate-up"
salida_mig="$trabajo/migrate.log"
rc_mig=0
make fb-migrate-up >"$salida_mig" 2>&1 || rc_mig=$?
cat "$salida_mig"
[[ $rc_mig -eq 0 ]] || alto_con_restauracion "make fb-migrate-up salió con código $rc_mig"
if grep -q 'SQLSTATE' "$salida_mig"; then
  alto_con_restauracion "hay SQLSTATE en la salida de las migraciones (isql no se detiene solo)"
fi

# ── 3. conteo ─────────────────────────────────────────────────────────────
echo "▶ 3/5 conteo de solo lectura, $desde a $hoy"
bash scripts/visitas-relleno-updated-at.sh --conteo "$desde" "$hoy" >"$trabajo/conteo.sql"
salida_conteo="$trabajo/conteo.out"
isql_archivo "$trabajo/conteo.sql" visitas-p2-conteo.sql "$salida_conteo" \
  || { cat "$salida_conteo"; alto "falló el conteo"; }
cat "$salida_conteo"
if grep -q 'SQLSTATE' "$salida_conteo"; then alto "hay SQLSTATE en el conteo"; fi
maximo="$(awk '$1 ~ /^[0-9][0-9][0-9][0-9]-[0-9][0-9]-[0-9][0-9]$/ && $2 ~ /^[0-9]+$/ { if ($2 > m) m = $2 } END { print m + 0 }' "$salida_conteo")"
echo "  máximo de filas en un día: $maximo"
if [[ $horas -eq 24 && $maximo -gt $TOPE_FILAS_POR_TANDA ]]; then
  alto "un día tiene $maximo filas (> $TOPE_FILAS_POR_TANDA por tanda); vuelve a correr con --horas 12 o menos (tercer argumento de visitas-relleno-updated-at.sh)"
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
