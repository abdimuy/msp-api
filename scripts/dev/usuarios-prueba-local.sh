#!/usr/bin/env bash
# Da de alta en el msp-api LOCAL dos usuarios para entrar al escritorio en modo
# local (token dev:<uid>:<email>, sin Firebase):
#
#   <correo base>+garantias@...   con garantias:* completo y clientes:leer
#   <correo base>+sin-autorizar@... igual, pero sin garantias:autorizar
#
# Usa el API (no SQL): crea los roles, los permisos y los usuarios con las
# mismas validaciones que la pantalla de Usuarios. Se puede correr las veces
# que sea: lo que ya existe se reutiliza.
#
# Requisitos: msp-api corriendo en local con APP_ENV=development y
# FIREBASE_DEV_MODE=true; curl y jq.
#
# Uso:
#   scripts/dev/usuarios-prueba-local.sh ruben@msp.com
#
# Variables opcionales:
#   API_URL    (por omisión http://localhost:3001)
#   ADMIN_UID  firebase_uid de un usuario super_admin en TU base local
#              (por omisión el de la base de desarrollo compartida)
set -euo pipefail

CORREO="${1:-}"
if [[ -z "$CORREO" || "$CORREO" != *@* ]]; then
  echo "uso: $0 <tu-correo>   (p. ej. ruben@msp.com)" >&2
  exit 2
fi
API_URL="${API_URL:-http://localhost:3001}"
ADMIN_UID="${ADMIN_UID:-3820FRP5gbP7rUHdiRCIC6mkkhG3}"
ADMIN_TOKEN="dev:${ADMIN_UID}"

for bin in curl jq uuidgen; do
  command -v "$bin" >/dev/null || { echo "falta $bin" >&2; exit 2; }
done

usuario="${CORREO%@*}"
dominio="${CORREO#*@}"
slug="$(printf '%s' "$usuario" | tr -c 'A-Za-z0-9' '-' | tr 'A-Z' 'a-z')"

PERMISOS_BASE=(garantias:leer garantias:crear garantias:actualizar garantias:cerrar clientes:leer)

# api METODO RUTA [JSON] -> imprime el cuerpo; falla si el código no es 2xx.
api() {
  local metodo="$1" ruta="$2" cuerpo="${3:-}" salida codigo
  local args=(-sS -o /dev/stdout -w '\n%{http_code}' -X "$metodo"
    -H "Authorization: Bearer ${ADMIN_TOKEN}" -H 'Accept: application/json')
  if [[ -n "$cuerpo" ]]; then
    args+=(-H 'Content-Type: application/json' -H "Idempotency-Key: $(uuidgen)" -d "$cuerpo")
  fi
  salida="$(curl "${args[@]}" "${API_URL}/v2${ruta}")"
  codigo="${salida##*$'\n'}"
  salida="${salida%$'\n'*}"
  if [[ "$codigo" != 2* ]]; then
    echo "error: $metodo $ruta respondió $codigo: $salida" >&2
    return 1
  fi
  printf '%s' "$salida"
}

# listar RUTA -> todos los items, siguiendo next_cursor.
listar() {
  local ruta="$1" despues="" pagina
  while :; do
    pagina="$(api GET "${ruta}?limit=500${despues:+&after=$despues}")"
    jq -c '.items[]' <<<"$pagina"
    despues="$(jq -r '.next_cursor // empty' <<<"$pagina")"
    [[ -z "$despues" ]] && break
  done
}

# Comprobación previa: el API está arriba y el admin entra.
if ! api GET /me >/dev/null; then
  echo "no pude entrar con dev:${ADMIN_UID}. ¿El API corre en ${API_URL} con FIREBASE_DEV_MODE=true y ese uid es super_admin en tu base?" >&2
  exit 1
fi

# rol NOMBRE PERMISO... -> imprime el id del rol, creándolo si falta.
rol() {
  local nombre="$1"; shift
  local id
  id="$(listar /roles/ | jq -r --arg n "$nombre" 'select(.nombre == $n) | .id' | head -1)"
  if [[ -z "$id" ]]; then
    id="$(api POST /roles/ "$(jq -nc --arg n "$nombre" '{nombre:$n, description:"Prueba local del escritorio"}')" | jq -r .id)"
    echo "rol creado: $nombre" >&2
  fi
  local actuales p
  actuales="$(api GET "/roles/${id}/permisos" | jq -r '(.items // .)[] | (.codigo // .)')"
  for p in "$@"; do
    if ! grep -qx "$p" <<<"$actuales"; then
      api POST "/roles/${id}/permisos" "$(jq -nc --arg c "$p" '{codigo:$c}')" >/dev/null
      echo "  permiso $p -> $nombre" >&2
    fi
  done
  printf '%s' "$id"
}

# usuario CORREO UID NOMBRE ROL_ID
usuario() {
  local correo="$1" uid="$2" nombre="$3" rol_id="$4" id
  id="$(listar /usuarios/ | jq -r --arg u "$uid" 'select(.firebase_uid == $u) | .id' | head -1)"
  if [[ -z "$id" ]]; then
    id="$(api POST /usuarios/ "$(jq -nc --arg u "$uid" --arg e "$correo" --arg n "$nombre" \
      '{firebase_uid:$u, email:$e, nombre:$n}')" | jq -r .id)"
    echo "usuario creado: $correo" >&2
  fi
  if ! api GET "/usuarios/${id}/roles" | jq -e --arg r "$rol_id" '(.items // .)[] | select(.id == $r)' >/dev/null; then
    api POST "/usuarios/${id}/roles" "$(jq -nc --arg r "$rol_id" '{rol_id:$r}')" >/dev/null
    echo "  rol asignado" >&2
  fi
  printf '  %-45s token: dev:%s:%s\n' "$correo" "$uid" "$correo"
}

rol_completo="$(rol garantias_prueba_completo "${PERMISOS_BASE[@]}" garantias:autorizar)"
rol_sin="$(rol garantias_prueba_sin_autorizar "${PERMISOS_BASE[@]}")"

echo
echo "Usuarios para el modo local del escritorio:"
usuario "${usuario}+garantias@${dominio}" "dev-${slug}-garantias" "Prueba ${usuario} garantías" "$rol_completo"
usuario "${usuario}+sin-autorizar@${dominio}" "dev-${slug}-sin-autorizar" "Prueba ${usuario} sin autorizar" "$rol_sin"
