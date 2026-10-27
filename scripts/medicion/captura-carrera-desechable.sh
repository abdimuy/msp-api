#!/usr/bin/env bash
# Mide la carrera "dos envíos del mismo UUID, el primero CONFIRMA" contra un
# Firebird 5 DESECHABLE y propio. Nunca contra mueblera-firebird (dev).
#
#   scripts/medicion/captura-carrera-desechable.sh up      # crea, restaura, migra, centinela
#   scripts/medicion/captura-carrera-desechable.sh check   # control positivo del destino
#   scripts/medicion/captura-carrera-desechable.sh test    # check + go test de las carreras
#   scripts/medicion/captura-carrera-desechable.sh down    # borra contenedor y volumen
#
# Variables: ARTEFACTO (default /Volumes/M2-1TB/Developer/msp-db-test/msp-test-db.fbk.gz),
# ESTADO (directorio donde se guardan clave y token; default $TMPDIR/captura-carrera).
# No lee ni "sourcea" el .env de dev: las FB_* de la corrida se pasan explícitas.
set -euo pipefail

C=msp-captura-dedupe-desechable
VOL=msp-captura-dedupe-vol
PUERTO=3091
IMG=firebirdsql/firebird:5.0.3
DBF=/var/lib/firebird/data/captura.fdb
ARTEFACTO=${ARTEFACTO:-/Volumes/M2-1TB/Developer/msp-db-test/msp-test-db.fbk.gz}
ESTADO=${ESTADO:-${TMPDIR:-/tmp}/captura-carrera}
REPO=$(cd "$(dirname "$0")/../.." && pwd)
mkdir -p "$ESTADO"

isql() { docker exec -i "$C" /opt/firebird/bin/isql -u SYSDBA -p "$(cat "$ESTADO/clave")" -ch UTF8 -q "localhost:$DBF" "$@"; }

up() {
  docker inspect "$C" >/dev/null 2>&1 && { echo "ya existe $C; corre 'down' primero" >&2; exit 1; }
  head -c 12 /dev/urandom | od -An -tx1 | tr -d ' \n' > "$ESTADO/clave"
  head -c 16 /dev/urandom | od -An -tx1 | tr -d ' \n' > "$ESTADO/token"
  docker run -d --name "$C" -p "127.0.0.1:$PUERTO:3050" -v "$VOL:/var/lib/firebird/data" \
    -e FIREBIRD_ROOT_PASSWORD="$(cat "$ESTADO/clave")" "$IMG" >/dev/null
  for _ in $(seq 1 60); do
    docker exec "$C" sh -c 'ls /opt/firebird/bin/isql' >/dev/null 2>&1 && \
      echo 'SELECT 1 FROM RDB$DATABASE;' | docker exec -i "$C" /opt/firebird/bin/isql -u SYSDBA -p "$(cat "$ESTADO/clave")" -q employee >/dev/null 2>&1 && break
    sleep 1
  done
  docker cp "$ARTEFACTO" "$C:/tmp/a.fbk.gz"
  docker exec "$C" sh -c 'gunzip -f /tmp/a.fbk.gz'
  docker exec "$C" /opt/firebird/bin/gbak -c -user SYSDBA -password "$(cat "$ESTADO/clave")" /tmp/a.fbk "$DBF"
  local aplicadas
  aplicadas=" $(isql <<<'SELECT ID FROM MSP_MIGRATIONS;' 2>/dev/null | awk '$1 ~ /^[0-9]+$/ {print $1}' | tr '\n' ' ') "
  echo "migraciones en el artefacto: [$aplicadas]"
  for f in $(ls "$REPO"/migrations-firebird/*.up.sql | sort); do
    id=$(basename "$f" | sed -E 's/^0*([0-9]+)_.*/\1/')
    if [[ "$aplicadas" == *" $id "* ]]; then continue; fi
    echo "aplicando $(basename "$f")"
    docker exec -i "$C" /opt/firebird/bin/isql -u SYSDBA -p "$(cat "$ESTADO/clave")" -ch UTF8 "localhost:$DBF" < "$f"
  done
  isql <<SQL
CREATE TABLE MSP_CENTINELA_DESECHABLE (TOKEN VARCHAR(64) CHARACTER SET ASCII NOT NULL);
COMMIT;
INSERT INTO MSP_CENTINELA_DESECHABLE (TOKEN) VALUES ('$(cat "$ESTADO/token")');
COMMIT;
SQL
  echo "listo: $C en 127.0.0.1:$PUERTO"
}

check() {
  local q="SET LIST ON; SELECT TOKEN FROM MSP_CENTINELA_DESECHABLE;"
  local got
  got=$(isql <<<"$q" | awk '/TOKEN/ {print $2}')
  [[ "$got" == "$(cat "$ESTADO/token")" ]] || { echo "FALLA: el desechable no devuelve el token" >&2; exit 1; }
  echo "control+: el desechable ($C, puerto $PUERTO) tiene el centinela con el token"
  # MON$ATTACHMENTS del desechable: quién está conectado ahí.
  isql <<<'SET LIST ON; SELECT COUNT(*) AS CONEXIONES FROM MON$ATTACHMENTS;' | grep -v '^$'
}

run_tests() {
  check
  cd "$REPO"
  env -u FB_HOST -u FB_PORT -u FB_DATABASE -u FB_USER -u FB_PASSWORD \
    FB_HOST=127.0.0.1 FB_PORT=$PUERTO FB_DATABASE="$DBF" FB_USER=SYSDBA \
    FB_PASSWORD="$(cat "$ESTADO/clave")" FB_CHARSET=UTF8 FB_POOL_SIZE=10 \
    MSP_DESECHABLE_TOKEN="$(cat "$ESTADO/token")" \
    go test -count=1 -p 1 -race -timeout 1800s -v \
      -run 'TestMedicionCarreraConfirmada_' \
      ./internal/cobranza/infra/cobranzahttp/ ./internal/ventas/infra/venthttp/
}

down() {
  docker rm -f "$C" >/dev/null 2>&1 || true
  docker volume rm "$VOL" >/dev/null 2>&1 || true
  rm -f "$ESTADO/clave" "$ESTADO/token"
  docker ps -a --format '{{.Names}}' | grep -x "$C" && { echo "FALLA: el contenedor sigue" >&2; exit 1; }
  docker volume ls --format '{{.Name}}' | grep -x "$VOL" && { echo "FALLA: el volumen sigue" >&2; exit 1; }
  echo "borrados $C y $VOL"
}

case "${1:-}" in
  up) up ;;
  check) check ;;
  test) run_tests ;;
  down) down ;;
  *) echo "uso: $0 up|check|test|down" >&2; exit 2 ;;
esac
