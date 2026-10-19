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
#   1. UN solo snapshot (make fb-snapshot NAME=antes-visitas-p2-000067-000068)
#      para las dos migraciones; antes se verifica que no exista ya un archivo
#      con ese nombre, y después, que el archivo quedó.
#   2. make fb-migrate-up conservando su código de salida; ante cualquier
#      SQLSTATE en la salida se detiene e imprime el comando de restauración.
#      Requiere el Makefile con isql -bail (fix/makefile-migrate-bail, en main
#      como 2fdc4b2): sin él, una migración que falla igual queda registrada.
#      La búsqueda de SQLSTATE se queda como segunda red.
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
# Nada los desvía (medido por el revisor en versiones anteriores: un
# FB_DATABASE en el entorno, un .env con «prueba=1», un MAKEFILES con
# override y un .env que era enlace a otro archivo llevaron isql o gbak a otra
# base). Por eso:
#   - el guion NO ejecuta el .env: lee con grep solo FB_USER y FB_PASSWORD;
#   - el .env tiene que ser $RAIZ/.env, archivo regular, no enlace (realpath
#     del archivo mismo), y cada renglón tiene que ser comentario, vacío o
#     CLAVE=valor sin «$», «`» ni «\»; el Makefile hace «include .env» y
#     cualquier otra cosa sería sintaxis de make;
#   - el .env solo puede traer las claves de CLAVES_ENV (abajo): las de
#     .env.example más las que el .env de dev ya trae (PG_* y llaves de LLM).
#     Cualquier otra clave detiene el guion; así ni PATH, SHELL, MAKE*,
#     DOCKER_HOST, DOCKER_CONTEXT ni HOME llegan a make (el Makefile hace
#     «include .env» y «export», Makefile:48-50). FB_DATABASE solo puede valer
#     lo fijo;
#   - make y docker se llaman con «env -i» por ruta absoluta: PATH mínimo,
#     HOME y DOCKER_CONFIG en un directorio temporal vacío, DOCKER_CONTEXT=
#     default, sin DOCKER_HOST, MAKEFILES, MAKEFLAGS ni GNUMAKEFLAGS; contenedor
#     y base van en la línea de comandos de make;
#   - antes del snapshot se verifica la identidad: «docker context show» da
#     default, ese contexto apunta a un socket unix local y «docker inspect
#     mueblera-firebird» muestra ese contenedor corriendo;
#   - una FB_DATABASE con «:» (host remoto) se rechaza siempre.
#
# Modelo de amenaza: el ERROR ACCIDENTAL (un .env o un entorno de otra
# máquina, un contexto de docker que quedó apuntando a otro lado), no un
# atacante local: quien puede escribir en el repositorio o en el PATH puede
# cambiar el guion mismo.
#
# Variables:
#   FB_SNAPSHOTS_DIR  /Volumes/M2-1TB/Developer/msp-api/data/firebird-snapshots
#                     Ruta FUERA del worktree, para que el snapshot no se
#                     borre con él. Es la ruta que fija el arreglo del Makefile
#                     (fix/makefile-migrate-bail); el guion la pasa además a
#                     make por línea de comandos.
#   MSP_GUION_PRUEBA=1    SOLO para la prueba automática (docker y make
#                     falsos): permite FB_CONTAINER y FB_DATABASE propios
#                     (sin «:»). Se lee una vez del entorno y queda readonly.
#                     Nunca se usa a mano.

set -euo pipefail

RAIZ="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd -P)"
readonly RAIZ
cd "$RAIZ"

alto() { # $1 = motivo
  echo "ALTO: $1" >&2
  exit 1
}

readonly CONTENEDOR_FIJO=mueblera-firebird
readonly BASE_FIJA=/firebird/data/MUEBLERA.FDB
if [[ "${MSP_GUION_PRUEBA:-}" == "1" ]]; then readonly PRUEBA=1; else readonly PRUEBA=0; fi

# ── contenedor y base ─────────────────────────────────────────────────────
if [[ $PRUEBA -eq 1 ]]; then
  contenedor="${FB_CONTAINER:-$CONTENEDOR_FIJO}"
  base="${FB_DATABASE:-$BASE_FIJA}"
else
  [[ "${FB_CONTAINER:-$CONTENEDOR_FIJO}" == "$CONTENEDOR_FIJO" ]] \
    || alto "FB_CONTAINER=$FB_CONTAINER en el entorno: este guion solo corre contra $CONTENEDOR_FIJO"
  [[ "${FB_DATABASE:-$BASE_FIJA}" == "$BASE_FIJA" ]] \
    || alto "FB_DATABASE=$FB_DATABASE en el entorno: este guion solo corre contra $BASE_FIJA"
  contenedor="$CONTENEDOR_FIJO"
  base="$BASE_FIJA"
fi
[[ "$base" != *:* ]] || alto "FB_DATABASE con host (lleva «:»): $base"
readonly FB_CONTAINER="$contenedor" FB_DATABASE="$base"

# ── .env: se valida y se lee, nunca se ejecuta ────────────────────────────
readonly ENV_REPO="$RAIZ/.env"
[[ -e "$ENV_REPO" ]] || alto "no hay $ENV_REPO (el Makefile lo incluye)"
[[ ! -L "$ENV_REPO" ]] || alto "$ENV_REPO es un enlace; tiene que ser un archivo del repositorio"
[[ "$(realpath "$ENV_REPO")" == "$ENV_REPO" ]] || alto "$ENV_REPO no resuelve a sí mismo"
[[ -f "$ENV_REPO" ]] || alto "$ENV_REPO no es un archivo regular"
if malos="$(grep -nvE '^[[:space:]]*(#.*)?$|^[A-Z][A-Z0-9_]*=[^$`\\]*$' "$ENV_REPO")"; then
  alto ".env con renglones que no son CLAVE=valor simple (renglones: $(cut -d: -f1 <<<"$malos" | tr '\n' ' '))"
fi
# Lista blanca de claves del .env (.env.example más PG_* y llaves de LLM del
# .env de dev). Ninguna cambia a dónde van make o docker.
readonly CLAVES_ENV=" ADMIN_EMAIL ANTHROPIC_API_KEY APP_ENV APP_LOG_FORMAT APP_LOG_LEVEL APP_PORT
 CANAL_FORWARDER_TIMEOUT CANAL_FORWARDER_URL CANAL_SHARED_TOKEN CANAL_SQLITE_PATH CANAL_TIENDA_ALLOWED_IPS
 CORS_ALLOWED_ORIGINS FAILEDINTENT_BLOB_DIR FAILEDINTENT_MAX_MULTIPART_BYTES FAILED_INTENT_BODY_CAP_BYTES
 FAILED_INTENT_RETENTION_DAYS FB_CHARSET FB_DATABASE FB_HOST FB_PASSWORD FB_POOL_SIZE FB_PORT
 FB_STATEMENT_TIMEOUT FB_USER FB_WIRE_COMPRESS FB_WIRE_CRYPT FIREBASE_ALLOW_UNCONFIGURED FIREBASE_DEV_MODE
 FIREBASE_PROJECT_ID FIREBASE_SERVICE_ACCOUNT_PATH FIREBASE_WEB_API_KEY FLOTA_SNAPSHOT_ENABLED
 FLOTA_SNAPSHOT_INTERVAL HTTP_IDLE_TIMEOUT HTTP_MAX_BODY_SIZE_MB HTTP_READ_TIMEOUT HTTP_WRITE_TIMEOUT
 IMAGEPROCESSOR_ENABLED IMAGEPROCESSOR_JPEG_QUALITY IMAGEPROCESSOR_MAX_INPUT_BYTES
 IMAGEPROCESSOR_MAX_LONG_SIDE_PX IMAGEPROCESSOR_PNG_COMPRESSION IMAGEPROCESSOR_PRESERVE_SMALL
 IMAGEPROCESSOR_SMALL_IMAGE_BYTES IMAGEPROCESSOR_WEBP_TO_JPEG INVENTARIO_ALMACEN_DESTINO_VENTAS_ID
 INVENTARIO_CONCEPTO_IN_ENTRADA_ID INVENTARIO_CONCEPTO_IN_SALIDA_ID INVENTARIO_SUCURSAL_ID LLM_API_KEY
 LLM_BASE_URL LLM_ENABLED LLM_MODEL LLM_TIMEOUT MEILISEARCH_ALLOW_UNCONFIGURED MEILISEARCH_API_KEY
 MEILISEARCH_INDEX_NAME MEILISEARCH_SYNC_INTERVAL MEILISEARCH_URL MEILISEARCH_VENTAS_INDEX_NAME
 MICROSIP_CLIENTE_LIMITE_CREDITO MICROSIP_FORMA_COBRO_ENGANCHE MICROSIP_PRICE_LIST_IDS
 MICROSIP_REACTIVAR_CLIENTE_ENABLED MICROSIP_SYNC_BATCH_SIZE MICROSIP_SYNC_ENABLED MICROSIP_SYNC_INTERVAL
 MICROSIP_TIEMPO_CORTO_PLAZO_MESES MICROSIP_VENTA_JUEGOS_ENABLED MICROSIP_VENTA_JUEGOS_LINEA_ARTICULO_ID
 MIN_APP_VERSION OPENAI_API_KEY OTEL_ENABLED OTEL_ENDPOINT OTEL_SERVICE_NAME PG_DATABASE PG_HOST
 PG_MAX_IDLE_CONNS PG_MAX_OPEN_CONNS PG_PASSWORD PG_PORT PG_SSLMODE PG_USER REACTIVACION_SENDER STORAGE_DIR
 VENTAS_CIUDAD_CATALOGO VENTAS_ZONA_OBLIGATORIA WHATSAPP_API_VERSION WHATSAPP_APP_SECRET WHATSAPP_BASE_URL
 WHATSAPP_BUSINESS_ACCOUNT_ID WHATSAPP_ENABLED WHATSAPP_PHONE_NUMBER_ID WHATSAPP_TIMEOUT WHATSAPP_TOKEN
 WHATSAPP_WEBHOOK_VERIFY_TOKEN WINBACK_PORT "
fuera_de_lista=""
while IFS= read -r clave; do
  [[ "$CLAVES_ENV" == *[[:space:]]"$clave"[[:space:]]* ]] || fuera_de_lista="$fuera_de_lista $clave"
done < <(grep -oE '^[A-Z][A-Z0-9_]*=' "$ENV_REPO" | tr -d '=')
[[ -z "$fuera_de_lista" ]] || alto ".env con claves fuera de la lista blanca:$fuera_de_lista"
if grep -E '^FB_DATABASE=' "$ENV_REPO" | grep -qvxF "FB_DATABASE=$BASE_FIJA"; then
  alto ".env trae un FB_DATABASE distinto de $BASE_FIJA"
fi
# valor_env <CLAVE>: último valor de la clave, sin comillas que lo envuelvan.
valor_env() {
  local v
  v="$(grep -E "^$1=" "$ENV_REPO" | tail -n 1 | cut -d= -f2-)" || true
  v="${v%$'\r'}"
  if [[ "$v" =~ ^\"(.*)\"$ || "$v" =~ ^\'(.*)\'$ ]]; then v="${BASH_REMATCH[1]}"; fi
  printf '%s' "$v"
}
fb_user="$(valor_env FB_USER)"
fb_password="$(valor_env FB_PASSWORD)"
readonly FB_USER="${fb_user:-SYSDBA}" FB_PASSWORD="${fb_password:-masterkey}"

# ── make y docker, aislados ───────────────────────────────────────────────
unset MAKEFILES MAKEFLAGS GNUMAKEFLAGS
DOCKER_BIN="$(command -v docker)" || alto "no encuentro docker"
MAKE_BIN="$(command -v make)" || alto "no encuentro make"
readonly DOCKER_BIN MAKE_BIN
# PATH mínimo: los directorios de docker y make (las recetas del Makefile
# llaman a docker) más /usr/bin:/bin.
PATH_MIN="$(dirname "$DOCKER_BIN"):$(dirname "$MAKE_BIN"):/usr/bin:/bin"
readonly PATH_MIN
# HOME y DOCKER_CONFIG vacíos: docker no lee ningún config.json ni
# currentContext del usuario.
AISLADO="$(mktemp -d)"
readonly AISLADO
trabajo="$(mktemp -d)"
readonly trabajo
trap 'rm -rf "$AISLADO" "$trabajo"' EXIT
readonly ENTORNO_AISLADO=(PATH="$PATH_MIN" HOME="$AISLADO" DOCKER_CONFIG="$AISLADO" DOCKER_CONTEXT=default)
docker_() { env -i "${ENTORNO_AISLADO[@]}" "$DOCKER_BIN" "$@"; }
make_() { env -i "${ENTORNO_AISLADO[@]}" "$MAKE_BIN" "$@"; }

# Depende de fix/makefile-migrate-bail: ahí el Makefile toma esta misma ruta.
readonly FB_SNAPSHOTS_DIR="${FB_SNAPSHOTS_DIR:-/Volumes/M2-1TB/Developer/msp-api/data/firebird-snapshots}"
readonly ISQL=/usr/local/firebird/bin/isql
readonly SNAPSHOT=antes-visitas-p2-000067-000068
readonly TOPE_FILAS_POR_TANDA=10000
# make recibe contenedor y base por línea de comandos.
readonly MAKE_FB=(FB_CONTAINER="$FB_CONTAINER" FB_DATABASE="$FB_DATABASE" FB_SNAPSHOTS_DIR="$FB_SNAPSHOTS_DIR")
RESTAURAR="cd $(printf '%q' "$RAIZ") && env -u MAKEFILES -u MAKEFLAGS -u GNUMAKEFLAGS make fb-restore NAME=$SNAPSHOT $(printf '%q ' "${MAKE_FB[@]}")"
readonly RESTAURAR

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
  docker_ cp "$1" "$FB_CONTAINER:/tmp/$2"
  docker_ exec "$FB_CONTAINER" "$ISQL" -u "$FB_USER" -p "$FB_PASSWORD" -ch UTF8 \
    -i "/tmp/$2" "$FB_DATABASE" >"$3" 2>&1
}

hoy="$(date +%F)"
if date -v-92d +%F >/dev/null 2>&1; then
  desde="$(date -v-92d +%F)"
else
  desde="$(date -d '92 days ago' +%F)"
fi


# ── 0. aviso ──────────────────────────────────────────────────────────────
echo "AVISO: detén msp-api-dev antes de seguir (docker stop msp-api-dev)."
echo "  El ALTER TABLE de 000067 puede fallar con «object in use» si el API"
echo "  tiene abierta MSP_VISITAS (INFERIDO, sin medir)."
if [[ $ya_detuve -eq 0 ]]; then
  respuesta=""
  read -r -p "Escribe 'detenido' para seguir: " respuesta || true
  [[ "$respuesta" == "detenido" ]] || alto "no se confirmó que msp-api-dev esté detenido"
fi

# Un snapshot viejo con el mismo nombre haría pasar la comprobación de abajo
# aunque gbak fallara (con el Makefile de main el fallo no siempre detiene).
if [[ -e "$FB_SNAPSHOTS_DIR/$SNAPSHOT.fbk" ]]; then
  alto "ya existe $FB_SNAPSHOTS_DIR/$SNAPSHOT.fbk; muévelo o bórralo antes de seguir (no se aplicó nada)"
fi

# ── identidad: docker local, contexto default, el contenedor de dev ───────
echo "▶ identidad de docker y del contenedor"
contexto="$(docker_ context show 2>&1)" || alto "docker context show falló: $contexto"
[[ "$contexto" == "default" ]] || alto "el contexto de docker es «$contexto», no default"
endpoint="$(docker_ context inspect default --format '{{.Endpoints.docker.Host}}' 2>&1)" \
  || alto "docker context inspect default falló: $endpoint"
[[ "$endpoint" == unix://* ]] || alto "el contexto default no apunta a un socket local: $endpoint"
identidad="$(docker_ inspect --format '{{.Name}} {{.State.Running}}' "$FB_CONTAINER" 2>&1)" \
  || alto "docker inspect $FB_CONTAINER falló: $identidad"
[[ "$identidad" == "/$FB_CONTAINER true" ]] || alto "el contenedor no cuadra: «$identidad» (se esperaba «/$FB_CONTAINER true»)"

# ── 1. snapshot ───────────────────────────────────────────────────────────
echo "▶ 1/5 snapshot $SNAPSHOT en $FB_SNAPSHOTS_DIR"
make_ fb-snapshot NAME="$SNAPSHOT" "${MAKE_FB[@]}" \
  || alto "el snapshot falló; no se aplicó nada"
[[ -s "$FB_SNAPSHOTS_DIR/$SNAPSHOT.fbk" ]] \
  || alto "no está el snapshot $FB_SNAPSHOTS_DIR/$SNAPSHOT.fbk; no se aplicó nada"

# ── 2. migraciones ────────────────────────────────────────────────────────
echo "▶ 2/5 make fb-migrate-up"
salida_mig="$trabajo/migrate.log"
rc_mig=0
make_ fb-migrate-up "${MAKE_FB[@]}" >"$salida_mig" 2>&1 || rc_mig=$?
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
