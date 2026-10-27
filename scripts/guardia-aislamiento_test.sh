#!/usr/bin/env bash
# Prueba de la guardia de aislamiento: control positivo (lo vedado se rechaza)
# y negativo (lo permitido pasa). Cada caso corre en un repo git temporal nuevo,
# con HOME aislado para que la configuración global de quien la corre no cuente.
# La evasión que cierra cada caso está en su descripción.
set -euo pipefail
AQUI="$(cd "$(dirname "$0")" && pwd)"
GUARDIA="$AQUI/guardia-aislamiento.sh"
LISTA="$AQUI/guardia-aislamiento.lista"
TMP="$(mktemp -d)"; trap 'rm -rf "$TMP"' EXIT
export HOME="$TMP/home" GIT_CONFIG_NOSYSTEM=1; mkdir -p "$HOME"
unset GIT_EXTERNAL_DIFF GIT_DIFF_OPTS 2>/dev/null || true
CERO=0000000000000000000000000000000000000000
falla=0

# wiring escribe cmd/api/failedintent_wiring.go con las líneas Registrar dadas,
# encadenadas. IMPORT_EXTRA (líneas dentro del bloque import) y FUERA (líneas
# entre el bloque import y la función) se vacían después de cada llamada.
IMPORT_EXTRA=""; FUERA=""
wiring() {
  {
    printf 'package main\n\nimport (\n\t"fmt"\n\n'
    printf '\tventasfailedintents "github.com/abdimuy/msp-api/internal/ventas/infra/failedintents"\n'
    [[ -n "$IMPORT_EXTRA" ]] && printf '%s\n' "$IMPORT_EXTRA"
    printf ')\n\n'
    [[ -n "$FUERA" ]] && printf '%s\n\n' "$FUERA"
    printf 'func x() {\n\treturn failedintent.NewRegistroExtractores().\n'
    local n=$# i=0 l
    for l in "$@"; do
      i=$((i + 1))
      if [[ $i -lt $n ]]; then printf '\t\t%s.\n' "$l"; else printf '\t\t%s\n' "$l"; fi
    done
    printf '}\n'
  } > cmd/api/failedintent_wiring.go
  IMPORT_EXTRA=""; FUERA=""
}
VENTAS='Registrar("/v2/ventas", "ventas", a)'
PAGOS='Registrar("/v2/cobranza/pagos", "pagos", b)'
VISITAS='Registrar("/v2/visitas", "visitas", visitasfailedintents.NewResumenExtractor())'
VISITAS_OTRO_ALIAS='Registrar("/v2/visitas", "visitas", visitas.NewResumenExtractor())'
EPOCH_OK="INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT) VALUES ('visitas', 0, 0, 'x', CAST('2026-10-16 00:00:00' AS TIMESTAMP));"
EPOCH_MAL="UPDATE MSP_CFG_SYNC_EPOCH SET EPOCH = 1 WHERE RECURSO = 'pagos';"
NUEVA=migrations-firebird/000067_msp_cfg_sync_epoch_x

nuevo() { # $1 = con (la base ya tiene guardia y lista) | sin (arranque: la base no la tiene)
  R="$(mktemp -d "$TMP/r.XXXXXX")"; cd "$R"
  git init -q -b main . && git config user.email t@t && git config user.name t
  mkdir -p scripts internal/cobranza/app internal/visitas/app cmd/api migrations-firebird .github/workflows
  if [[ "${1:-con}" == con ]]; then cp "$GUARDIA" "$LISTA" scripts/; fi
  wiring "$VENTAS" "$PAGOS"
  echo 'package app' > internal/cobranza/app/x.go
  echo 'package app' > internal/visitas/app/x.go
  printf '%s\n' "$EPOCH_OK" > migrations-firebird/000050_msp_cfg_sync_epoch.up.sql
  printf 'SELECT 1 FROM RDB$DATABASE;\n' > migrations-firebird/000010_pagos_x.up.sql
  printf 'pre-commit:\n  commands: {}\n' > lefthook.yml
  printf 'name: CI\n' > .github/workflows/ci.yml
  git add -A && git commit -qm base && git checkout -q -b prueba
}
confirma() { git add -A && git commit -qm cambio; }
# espera <código|no0> <descripción> [args de la guardia]  (por defecto --rango main...HEAD)
# Variables opcionales: ENTRADA (stdin, con \n), PREPATH (se antepone a PATH).
espera() {
  local esperado="$1" desc="$2"; shift 2
  [[ $# -gt 0 ]] || set -- --rango main...HEAD
  local rc=0 out
  out="$(printf '%b' "${ENTRADA:-}" | PATH="${PREPATH:+$PREPATH:}$PATH" bash "$GUARDIA" "$@" 2>&1)" || rc=$?
  # Un 1 cuenta solo si la guardia dijo por qué: un error de bash también sale 1.
  if [[ "$esperado" == 1 && $rc -eq 1 && "$out" != *"guardia: vedado: "* ]]; then rc="1-sin-motivo"; fi
  if [[ "$esperado" == no0 && $rc != 0 ]] || [[ "$esperado" == "$rc" ]]; then
    echo "ok: $desc"
  else
    echo "FALLA: $desc (esperado $esperado, obtuvo $rc) :: $(printf '%s' "$out" | tr '\n' '|')"; falla=1
  fi
  ENTRADA=""; PREPATH=""; cd "$TMP"
}

# ── Casos del plan ──────────────────────────────────────────────────────────
nuevo; echo '// x' >> internal/visitas/app/x.go; confirma
espera 0 "tocar solo visitas pasa"
nuevo; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 1 "tocar cobranza se rechaza (control positivo)"
nuevo; wiring "$VENTAS" "$PAGOS" "$VISITAS"; confirma
espera 0 "agregar solo la línea Registrar(/v2/visitas) al final del wiring pasa"
nuevo; wiring "$VENTAS" "$VISITAS" "$PAGOS"; confirma
espera 0 "agregar Registrar(/v2/visitas) en medio de la cadena pasa"
nuevo; wiring 'Registrar("/v2/ventas", "ventas", z)' "$PAGOS"; confirma
espera 1 "cambiar otra línea del wiring se rechaza"
nuevo; printf '%s\n' "$EPOCH_OK" > migrations-firebird/000067_msp_cfg_sync_epoch_visitas_tareas.up.sql; confirma
espera 0 "migración nueva que solo inserta epoch de visitas pasa"
nuevo; printf '%s\n' "$EPOCH_MAL" > "$NUEVA.up.sql"; confirma
espera 1 "migración de epoch con UPDATE o pagos se rechaza"

# ── 1. Nombres de archivo ───────────────────────────────────────────────────
nuevo; git mv internal/cobranza/app/x.go internal/visitas/app/y.go; confirma
espera 1 "N1 renombrar un vedado hacia visitas (git mv) se rechaza"
nuevo; git mv migrations-firebird/000010_pagos_x.up.sql migrations-firebird/000010_x.up.sql; confirma
espera 1 "N2 renombrar una migración de pagos se rechaza"
nuevo; echo 'package app' > "internal/cobranza/app/año.go"; confirma
espera 1 "N3 vedado con acento en el nombre se rechaza (core.quotepath)"
nuevo; echo 'package app' > "internal/cobranza/app/a"$'\t'"b.go"; confirma
espera 1 "N4 vedado con tab en el nombre se rechaza"
nuevo; echo 'package app' > "internal/cobranza/app/a\"b.go"; confirma
espera 1 "N5 vedado con comilla en el nombre se rechaza"
nuevo; echo 'package app' > "internal/cobranza/app/a"$'\n'"b.go"; confirma
espera 1 "N6 vedado con salto de línea en el nombre se rechaza"
nuevo; git config diff.relative true; echo '// x' >> internal/cobranza/app/x.go; confirma; cd internal/visitas
espera 1 "N7 diff.relative corriendo desde un subdirectorio no esconde el vedado"

# ── 2. Mayúsculas ───────────────────────────────────────────────────────────
nuevo; b="$(echo evil | git hash-object -w --stdin)"
git update-index --add --cacheinfo "100644,$b,Internal/Cobranza/app/evil.go"; git commit -qm c
espera 1 "C1 Internal/Cobranza/app/evil.go (otras mayúsculas) se rechaza"

# ── 3. Hunks vacíos o disfrazados ───────────────────────────────────────────
nuevo; printf '*.sql -diff\n' >> .git/info/attributes; printf '%s\n' "$EPOCH_MAL" > "$NUEVA.up.sql"; confirma
espera 1 "H1 atributo -diff sobre .sql no esconde el UPDATE de pagos"
nuevo; printf '*.sql binary\n' >> .git/info/attributes; printf '%s\n' "$EPOCH_MAL" > "$NUEVA.up.sql"; confirma
espera 1 "H2 atributo binary sobre .sql no esconde el UPDATE de pagos"
nuevo; git config color.ui always; printf '%s\n' "$EPOCH_MAL" > "$NUEVA.up.sql"; confirma
espera 1 "H3 color.ui=always no esconde el UPDATE de pagos"
nuevo; git config diff.external /usr/bin/true; printf '%s\n' "$EPOCH_MAL" > "$NUEVA.up.sql"; confirma
espera 1 "H4 diff.external=/usr/bin/true no esconde el UPDATE de pagos"
nuevo; printf '%s\n' "$EPOCH_MAL" > "$NUEVA.up.sql"; confirma
export GIT_EXTERNAL_DIFF=/usr/bin/true
espera 1 "H5 GIT_EXTERNAL_DIFF no esconde el UPDATE de pagos"
unset GIT_EXTERNAL_DIFF
nuevo; printf '*.sql diff=vacio\n' >> .git/info/attributes; git config diff.vacio.textconv true
printf '%s\n' "$EPOCH_MAL" > "$NUEVA.up.sql"; confirma
espera 1 "H6 textconv que vacía el archivo no esconde el UPDATE de pagos"
nuevo; printf '*.go -diff\n' >> .git/info/attributes; wiring "$VENTAS" "$VISITAS"; confirma
espera 1 "H7 -diff sobre el wiring no deja reemplazar el Registrar de pagos"

# ── 4. Lista y errores ──────────────────────────────────────────────────────
nuevo; git rm -q scripts/guardia-aislamiento.lista; git commit -qm sin-lista; git checkout -q main
git merge -q --ff-only prueba; git checkout -q -b otra; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 2 "L1 lista ausente en la base y en el árbol sale 2"
nuevo; git checkout -q main; sed -i.bak 's/$/'$'\r''/' scripts/guardia-aislamiento.lista && rm scripts/guardia-aislamiento.lista.bak
git commit -qam crlf; git checkout -q prueba; git rebase -q main; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 1 "L2 lista en CRLF no esconde los patrones"
nuevo; git checkout -q main; printf '# solo comentarios\n\n' > scripts/guardia-aislamiento.lista; git commit -qam vacia
git checkout -q prueba; git rebase -q main; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 2 "L3 lista sin patrones sale 2"
nuevo; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 2 "L4 --rango explícito inválido sale 2, no cae a main en silencio" --rango no-existe...HEAD
nuevo; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 2 "L5 --rango sin '...' sale 2" --rango main
nuevo; printf '%s\n' "$EPOCH_OK" > "$NUEVA.up.sql"; confirma
mkdir -p "$TMP/grep-roto"; printf '#!/bin/sh\nexit 2\n' > "$TMP/grep-roto/grep"; chmod +x "$TMP/grep-roto/grep"
PREPATH="$TMP/grep-roto"
espera no0 "L6 grep que sale 2 falla cerrado (la excepción no pasa)"

# ── 5. Autoprotección ───────────────────────────────────────────────────────
nuevo sin; cp "$GUARDIA" "$LISTA" scripts/; echo '# guardia' >> lefthook.yml; echo '# guardia' >> .github/workflows/ci.yml; confirma
espera 0 "A1 arranque: la rama que introduce la guardia (la base no tiene lista) pasa"
cd "$R"; git checkout -q main; git merge -q --ff-only prueba; git checkout -q -b segunda
echo '# x' >> scripts/guardia-aislamiento.lista; echo '// x' >> internal/visitas/app/x.go; confirma
espera 1 "A2 un segundo commit que modifica la lista (ya en la base) junto con otro archivo se rechaza"
nuevo sin; cp "$GUARDIA" "$LISTA" scripts/; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 1 "A3 arranque: la rama que introduce la guardia no puede tocar cobranza"
nuevo; printf '# vacía\n' > scripts/guardia-aislamiento.lista; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 1 "A4 vaciar la lista y tocar cobranza en el mismo commit se rechaza"
nuevo; sed -i.bak 's#^internal/cobranza/#\# internal/cobranza/#' scripts/guardia-aislamiento.lista && rm scripts/guardia-aislamiento.lista.bak
echo '// x' >> internal/cobranza/app/x.go; confirma
espera 1 "A5 comentar un patrón y tocar cobranza en el mismo commit se rechaza"
nuevo; printf '#!/usr/bin/env bash\nexit 0\n' > scripts/guardia-aislamiento.sh; confirma
espera 1 "A6 poner exit 0 en el script se rechaza"
nuevo; echo '# x' > scripts/guardia-aislamiento_test.sh; confirma
espera 1 "A7 tocar la prueba de la guardia se rechaza"
nuevo; echo '# x' >> lefthook.yml; confirma
espera 1 "A8 tocar lefthook.yml se rechaza"
nuevo; echo '# x' >> .github/workflows/ci.yml; confirma
espera 1 "A9 tocar .github/workflows/ci.yml se rechaza"
nuevo; printf '*.sql -diff\n' > .gitattributes; confirma
espera 1 "A10 agregar .gitattributes en la raíz se rechaza"
nuevo; printf '*.go -diff\n' > internal/visitas/.gitattributes; confirma
espera 1 "A11 agregar .gitattributes en un subdirectorio se rechaza"

# ── 6. Excepción de failedintent_wiring.go ──────────────────────────────────
nuevo; wiring "$VENTAS" "$VISITAS"; confirma
espera 1 "X1 reemplazar el Registrar de pagos por el de visitas se rechaza"
nuevo; wiring "$VENTAS" 'Registrar("/v2/cobranza/pagos", "pagos", z)' "$VISITAS"; confirma
espera 1 "X2 alterar el Registrar de pagos junto con agregar visitas se rechaza"
nuevo; wiring "$VENTAS" "$PAGOS" 'Registrar("/v2/visitas", "pagos", visitas.NewResumenExtractor())'; confirma
espera 1 "X3 registrar /v2/visitas con el recurso pagos se rechaza"
nuevo; wiring "$VENTAS" "$PAGOS" "$VISITAS" "$VISITAS"; confirma
espera 1 "X4 registrar visitas dos veces se rechaza"
# Import del extractor de visitas (Tarea 3): exactamente esa línea, dentro del
# bloque import, con el mismo alias que usa el Registrar.
IMP='	visitasfailedintents "github.com/abdimuy/msp-api/internal/visitas/infra/failedintents"'
VISITAS_IMP='Registrar("/v2/visitas", "visitas", visitasfailedintents.NewResumenExtractor())'
nuevo; IMPORT_EXTRA="$IMP"; wiring "$VENTAS" "$PAGOS" "$VISITAS_IMP"; confirma
espera 0 "I1 import de visitas + Registrar con el mismo alias pasa"
nuevo; IMPORT_EXTRA='	visitasfailedintents "github.com/abdimuy/msp-api/internal/cobranza/infra/failedintents"'
wiring "$VENTAS" "$PAGOS" "$VISITAS_IMP"; confirma
espera 1 "I2 el alias de visitas apuntando a otra ruta se rechaza"
nuevo; IMPORT_EXTRA='	visitasfi "github.com/abdimuy/msp-api/internal/visitas/infra/failedintents"'
wiring "$VENTAS" "$PAGOS" 'Registrar("/v2/visitas", "visitas", visitasfi.NewResumenExtractor())'; confirma
espera 1 "I3 otro alias para la ruta de visitas se rechaza"
nuevo; IMPORT_EXTRA="$IMP"$'\n'"$IMP"; wiring "$VENTAS" "$PAGOS" "$VISITAS_IMP"; confirma
espera 1 "I4 dos imports de visitas se rechazan"
nuevo; IMPORT_EXTRA="$IMP"$'\n''	otro "github.com/abdimuy/msp-api/internal/visitas/app"'; wiring "$VENTAS" "$PAGOS" "$VISITAS_IMP"; confirma
espera 1 "I5 un segundo import, aunque sea de visitas, se rechaza"
nuevo; IMPORT_EXTRA="$IMP"; wiring "$VENTAS" "$PAGOS"; confirma
espera 1 "I6 el import sin la línea Registrar se rechaza"
nuevo; FUERA="$IMP"; wiring "$VENTAS" "$PAGOS" "$VISITAS_IMP"; confirma
espera 1 "I7 la línea de import fuera del bloque import se rechaza"
nuevo; IMPORT_EXTRA="$IMP"'; cobranza "github.com/abdimuy/msp-api/internal/cobranza/app"'; wiring "$VENTAS" "$PAGOS" "$VISITAS_IMP"; confirma
espera 1 "I8 el import metido a media línea con otro import se rechaza"
nuevo; IMPORT_EXTRA="$IMP"; wiring "$VENTAS" "$PAGOS" "$VISITAS_OTRO_ALIAS"; confirma
espera 1 "I9 con el import, un Registrar con otro alias se rechaza"
nuevo; FUERA='import visitasfailedintents "github.com/abdimuy/msp-api/internal/visitas/infra/failedintents"'
wiring "$VENTAS" "$PAGOS" "$VISITAS_IMP"; confirma
espera 1 "I10 un import de una sola línea fuera del bloque se rechaza"
nuevo; wiring "$VENTAS" "$PAGOS" "$VISITAS_OTRO_ALIAS"; confirma
espera 1 "I11 sin import, un Registrar con un alias distinto de visitasfailedintents se rechaza"

# ── 7. Excepción *sync_epoch* ───────────────────────────────────────────────
nuevo; printf '%s\n' "$EPOCH_OK" >> migrations-firebird/000050_msp_cfg_sync_epoch.up.sql; confirma
espera 1 "M1 modificar una migración de epoch existente se rechaza (solo archivo nuevo)"
nuevo; printf "DELETE FROM MSP_CFG_SYNC_EPOCH WHERE RECURSO = 'visitas';\n" > "$NUEVA.down.sql"; confirma
espera 0 "M0 .down que borra solo el epoch de visitas pasa"
nuevo; printf 'DELETE FROM MSP_CFG_SYNC_EPOCH;\n' > "$NUEVA.down.sql"; confirma
espera 1 "M2 DELETE total en el .down se rechaza"
nuevo; printf "DELETE FROM MSP_CFG_SYNC_EPOCH WHERE RECURSO <> 'visitas';\n" > "$NUEVA.down.sql"; confirma
espera 1 "M3 DELETE con <> 'visitas' se rechaza"
nuevo; printf '%s\nDROP TABLE MSP_CFG_SYNC_EPOCH;\n' "$EPOCH_OK" > "$NUEVA.up.sql"; confirma
espera 1 "M4 DROP TABLE se rechaza"
nuevo; printf "INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, EPOCH) VALUES ('pa'||'gos', 0);\n" > "$NUEVA.up.sql"; confirma
espera 1 "M5 'pa'||'gos' se rechaza"
nuevo; printf "EXECUTE BLOCK AS BEGIN EXECUTE STATEMENT 'DELETE FROM MSP_CFG_SYNC_EPOCH'; END\n" > "$NUEVA.up.sql"; confirma
espera 1 "M7 EXECUTE STATEMENT se rechaza"
nuevo; printf "INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, MOTIVO) VALUES ('visitas', 'x;DELETE FROM MSP_CFG_SYNC_EPOCH;');\n" > "$NUEVA.up.sql"; confirma
espera 1 "M11 ';' dentro de un literal se rechaza (un separador ingenuo lo partiría)"
nuevo; printf -- '-- solo comentario\n' > "$NUEVA.up.sql"; confirma
espera 1 "M12 migración de epoch sin sentencias se rechaza"

# ── Modo staged ─────────────────────────────────────────────────────────────
nuevo; echo '// x' >> internal/cobranza/app/x.go; git add -A
espera 1 "S1 --staged rechaza cobranza" --staged
nuevo; printf '# vacía\n' > scripts/guardia-aislamiento.lista; echo '// x' >> internal/cobranza/app/x.go; git add -A
espera 1 "S2 --staged lee la lista de HEAD, no la del índice" --staged
nuevo; echo '// x' >> internal/visitas/app/x.go; git add -A
espera 0 "S3 --staged deja pasar visitas" --staged

# ── 9. pre-push: los refs que se empujan, no HEAD ───────────────────────────
nuevo; echo '// x' >> internal/cobranza/app/x.go; confirma; s="$(git rev-parse HEAD)"; git checkout -q main
ENTRADA="refs/heads/prueba $s refs/heads/prueba $CERO\n"
espera 1 "P1 estando en main y empujando otra rama con cobranza se rechaza" --pre-push
nuevo; echo '// x' >> internal/visitas/app/x.go; confirma; s="$(git rev-parse HEAD)"
ENTRADA="refs/heads/prueba $s refs/heads/prueba $CERO\n"
espera 0 "P2 empujar una rama limpia pasa" --pre-push
nuevo; ENTRADA="(delete) $CERO refs/heads/vieja $(git rev-parse HEAD)\n"
espera 0 "P3 borrar una rama remota pasa" --pre-push
# Base local = main (decisión del dueño, 2026-10-17): con main adelantado a
# origin/main, lo que ya está en main no cuenta como vedado de la rama.
adelantado() { nuevo; git checkout -q main; git update-ref refs/remotes/origin/main main
  echo '// ya en main' >> internal/cobranza/app/x.go; git commit -qam main-adelantado; git checkout -q -b rama; }
adelantado; echo '// x' >> internal/visitas/app/x.go; confirma; s="$(git rev-parse HEAD)"
ENTRADA="refs/heads/rama $s refs/heads/rama $CERO\n"
espera 0 "P4 main local adelantado a origin/main con cobranza: empujar una rama de visitas pasa" --pre-push
adelantado; echo '// x' >> internal/cobranza/app/x.go; confirma; s="$(git rev-parse HEAD)"
ENTRADA="refs/heads/rama $s refs/heads/rama $CERO\n"
espera 1 "P5 main local adelantado: una rama que toca cobranza se sigue rechazando" --pre-push
adelantado; echo '// x' >> internal/visitas/app/x.go; confirma
espera 1 "P6 en CI (--rango origin/main...HEAD) lo de main adelantado sí cuenta" --rango origin/main...HEAD

# ── 10. Arranque en rango: solo el commit que introduce la lista es arranque ─
# La base (main) no tiene lista; el primer commit de la rama la introduce. De
# ahí a la punta se juzga con la lista de ese commit y con @base activo.
arranque() { nuevo sin; cp "$GUARDIA" "$LISTA" scripts/; git add -A; git commit -qm guardia; }
sin_cobranza() { sed -i.bak '/^internal\/cobranza\//d' scripts/guardia-aislamiento.lista && rm scripts/guardia-aislamiento.lista.bak; }
arranque; sin_cobranza; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 1 "AR1 tras el commit guardia, borrar el patrón de cobranza y tocar cobranza se rechaza"
arranque; printf 'nada/**\n' > scripts/guardia-aislamiento.lista; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 1 "AR2 tras el commit guardia, lista reducida a nada/** más un vedado se rechaza"
arranque; echo '// x' >> internal/visitas/app/x.go; confirma
espera 0 "AR3 tras el commit guardia, tocar solo visitas pasa"
arranque; printf '#!/usr/bin/env bash\nexit 0\n' > scripts/guardia-aislamiento.sh; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 1 "AR4 tras el commit guardia, exit 0 en el script más un vedado se rechaza"
arranque; git checkout -q -b lado main; echo '// lado' >> internal/cobranza/app/x.go; git commit -qam lado
git checkout -q prueba; git merge -q --no-ff -m merge lado
espera 1 "AR5 un vedado que entra por un merge después del commit guardia se rechaza"
arranque; git checkout -q -b lado main; echo '// lado' >> internal/visitas/app/x.go; git commit -qam lado
git checkout -q prueba; git merge -q --no-ff -m merge lado; sin_cobranza; echo '// x' >> internal/cobranza/app/x.go; confirma
espera 1 "AR6 con un merge en el rango, debilitar la lista y tocar cobranza se rechaza"
arranque; git checkout -q -b lado main; echo '// lado' >> internal/visitas/app/x.go; git commit -qam lado
git checkout -q prueba; git merge -q --no-ff -m merge lado
espera 0 "AR7 con un merge limpio en el rango pasa"
arranque; sin_cobranza; echo '// x' >> internal/cobranza/app/x.go; confirma; s="$(git rev-parse HEAD)"; git checkout -q main
ENTRADA="refs/heads/prueba $s refs/heads/prueba $CERO\n"
espera 1 "AR8 pre-push: tras el commit guardia, debilitar la lista y tocar cobranza se rechaza" --pre-push

# ── 11. Epoch: columna y valor emparejados; convención MSP_MIGRATIONS ───────
nuevo; printf "INSERT INTO MSP_CFG_SYNC_EPOCH (MOTIVO, RECURSO, ZONA_CLIENTE_ID, EPOCH) VALUES ('visitas', 'pagos', 0, 999999);\n" > "$NUEVA.up.sql"; confirma
espera 1 "Q1 RECURSO en otra posición con valor 'pagos' se rechaza"
nuevo; printf "INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, RECURSO) VALUES ('visitas', 'pagos');\n" > "$NUEVA.up.sql"; confirma
espera 1 "Q11 RECURSO repetido se rechaza"
nuevo; printf "INSERT INTO MSP_CFG_SYNC_EPOCH (MOTIVO, RECURSO, EPOCH) VALUES ('x', 'visitas', 0);\n" > "$NUEVA.up.sql"; confirma
espera 0 "Q2 RECURSO en otra posición con valor 'visitas' pasa"
nuevo; printf "INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, EPOCH) VALUES ('visitas');\n" > "$NUEVA.up.sql"; confirma
espera 1 "Q3 más columnas que valores se rechaza"
nuevo; printf "INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, MOTIVO) VALUES ('visitas', 'a, b');\n" > "$NUEVA.up.sql"; confirma
espera 0 "Q4 una coma dentro de un literal no descuadra columnas y valores"
nuevo; printf "INSERT INTO MSP_CFG_SYNC_EPOCH (EPOCH, MOTIVO) VALUES (0, 'visitas');\n" > "$NUEVA.up.sql"; confirma
espera 1 "Q5 INSERT sin columna RECURSO se rechaza"
convencion() { # $1 = id en el INSERT de MSP_MIGRATIONS, $2 = línea DELETE de MSP_MIGRATIONS del down
  local n=migrations-firebird/000067_msp_cfg_sync_epoch_visitas_tareas
  cat > "$n.up.sql" <<SQL
-- Semilla del epoch de visitas y tareas.
INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT)
VALUES ('visitas', 0, 0, 'semilla de la migracion 000067', CAST('2026-10-16 00:00:00' AS TIMESTAMP));

INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT)
VALUES ('tareas', 0, 0, 'semilla de la migracion 000067', CAST('2026-10-16 00:00:00' AS TIMESTAMP));
COMMIT;

INSERT INTO MSP_MIGRATIONS (ID, NAME, APPLIED_AT)
VALUES ($1, '000067_msp_cfg_sync_epoch_visitas_tareas', CURRENT_TIMESTAMP);
COMMIT;
SQL
  cat > "$n.down.sql" <<SQL
-- Down para 000067_msp_cfg_sync_epoch_visitas_tareas.

DELETE FROM MSP_CFG_SYNC_EPOCH WHERE RECURSO IN ('visitas', 'tareas');
COMMIT;

$2
COMMIT;
SQL
}
nuevo; convencion 67 'DELETE FROM MSP_MIGRATIONS WHERE ID = 67;'; confirma
espera 0 "CV1 par 000067 con la convención del repo (COMMIT, MSP_MIGRATIONS, INSERT en dos líneas) pasa"
nuevo; convencion 68 'DELETE FROM MSP_MIGRATIONS WHERE ID = 67;'; confirma
espera 1 "CV2 MSP_MIGRATIONS con un ID que no es el del archivo se rechaza"
nuevo; convencion 67 'DELETE FROM MSP_MIGRATIONS;'; confirma
espera 1 "CV3 DELETE total de MSP_MIGRATIONS se rechaza"
nuevo; convencion 67 'DELETE FROM MSP_MIGRATIONS WHERE ID = 55;'; confirma
espera 1 "CV4 borrar el registro de otra migración se rechaza"

# ── 12. Rutas no ASCII ──────────────────────────────────────────────────────
nuevo; b="$(echo evil | git hash-object -w --stdin)"
git update-index --add --cacheinfo "100644,$b,$(printf 'internal/venta\xc5\xbf/evil.go')"; git commit -qm c
espera 1 "E1 internal/ventaſ/evil.go (U+017F, en APFS cae en ventas) se rechaza"
nuevo; echo 'package app' > "internal/visitas/app/año.go"; confirma
espera 1 "E2 cualquier ruta no ASCII se rechaza, aunque no esté en la lista"
nuevo; b="$(echo evil | git hash-object -w --stdin)"
git update-index --add --cacheinfo "100644,$b,$(printf 'internal/visitas/app/a\x7fb.go')"; git commit -qm c
espera 1 "E3 una ruta con el byte 0x7F se rechaza"

# ── 13. Revisión por contenido de migraciones nuevas ───────────────────────
mig() { printf '%b\n' "$2" > "migrations-firebird/$1"; }
nuevo; mig 000068_visitas_tareas.up.sql "UPDATE MSP_CFG_SYNC_EPOCH SET EPOCH = 1 WHERE RECURSO = 'pagos';"; confirma
espera 1 "M8a migración nueva sin patrón en el nombre que hace UPDATE de MSP_CFG_SYNC_EPOCH se rechaza"
nuevo; mig 000068_visitas_tareas.up.sql "DELETE FROM MSP_PAGOS_CHANGELOG;"; confirma
espera 1 "M8b migración nueva que borra MSP_PAGOS_CHANGELOG se rechaza"
nuevo; mig 000068_x.up.sql 'DELETE FROM "msp_ventas_productos";'; confirma
espera 1 "M8c tabla de dinero entre comillas y en minúsculas se rechaza"
nuevo; mig 000068_x.up.sql "UPDATE DOCTOS_CC SET IMPORTE = 0;"; confirma
espera 1 "M8d tabla de Microsip de cobranza (DOCTOS_CC) se rechaza"
nuevo; mig 000068_SYNC_EPOCH_x.up.sql "UPDATE MSP_CFG_SYNC_EPOCH SET EPOCH = 1;"; confirma
espera 1 "M9 SYNC_EPOCH en mayúsculas en el nombre se rechaza"
nuevo; mig 000068_sync-epoch_x.up.sql "UPDATE MSP_CFG_SYNC_EPOCH SET EPOCH = 1 WHERE RECURSO = 'pagos';"; confirma
espera 1 "M10 sync-epoch con guion (fuera del patrón) se rechaza por contenido"
nuevo; mig 000068_visitas_confirmada.up.sql "ALTER TABLE MSP_VISITAS ADD CONFIRMADA_EN TIMESTAMP;\nCOMMIT;"; confirma
espera 0 "M13 ALTER TABLE MSP_VISITAS ADD pasa"
nuevo; mig 000068_idx_visitas.up.sql "CREATE INDEX IDX_MSP_VISITAS_CLIENTE ON MSP_VISITAS (CLIENTE_ID);"; confirma
espera 0 "M14 CREATE INDEX sobre MSP_VISITAS pasa"
nuevo; mig 000068_trg_visitas.up.sql "SET TERM ^ ;\nCREATE TRIGGER TRG_VISITAS FOR MSP_VISITAS BEFORE INSERT AS BEGIN END^\nSET TERM ; ^"; confirma
espera 1 "M15 CREATE TRIGGER en una migración nueva se rechaza"
nuevo; mig 000068_proc_visitas.up.sql "CREATE OR ALTER\nPROCEDURE P_VISITAS AS BEGIN END"; confirma
espera 1 "M16 CREATE OR ALTER PROCEDURE (partido en dos líneas) se rechaza"

nuevo; mig 000068_idx_visitas.up.sql "-- igual que el índice de MSP_PAGOS_RECIBIDOS, pero de visitas\nCREATE INDEX IDX_MSP_VISITAS_FECHA ON MSP_VISITAS (FECHA);"; confirma
espera 0 "M17 un comentario -- que cita una tabla de dinero sin palabra SQL pasa"
nuevo; mig 000068_x.up.sql "-- DELETE FROM MSP_PAGOS_RECIBIDOS\nCREATE INDEX IDX_X ON MSP_VISITAS (FECHA);"; confirma
espera 1 "M18 un comentario con palabra SQL y tabla de dinero cuenta y se rechaza"

# ── 14. @permitir: enmienda puntual (E-VIS-024, aprobada por el dueño) ─────
FI=internal/platform/failedintent
con_fi() { # agrega a la base los archivos de failedintent que la prueba toca
  git checkout -q main; mkdir -p "$FI"
  for a in failedintent.go status_filter_test.go janitor.go; do echo 'package failedintent' > "$FI/$a"; done
  git add -A; git commit -qm fi; git checkout -q prueba; git rebase -q main
}
lista_base() { # reemplaza la lista de la base por la del repo más la línea $1
  git checkout -q main; { cat "$LISTA"; printf '%s\n' "$1"; } > scripts/guardia-aislamiento.lista
  git commit -qam lista; git checkout -q prueba; git rebase -q main
}
nuevo; con_fi; echo '// x' >> "$FI/failedintent.go"; confirma
espera 0 "PF1 @permitir: modificar failedintent.go pasa"
nuevo; con_fi; echo '// x' >> "$FI/failedintent.go"; git add -A
espera 0 "PF1b @permitir en --staged: modificar failedintent.go pasa" --staged
nuevo; con_fi; echo '// x' >> "$FI/janitor.go"; confirma
espera 1 "PF2 modificar janitor.go (mismo directorio, sin @permitir) se rechaza"
nuevo; con_fi; echo 'package failedintent' > "$FI/nuevo.go"; confirma
espera 1 "PF3 crear un archivo nuevo en failedintent/ se rechaza"
nuevo; con_fi; git rm -q "$FI/status_filter_test.go"; git commit -qm borra
espera 1 "PF4 borrar status_filter_test.go (permitido solo para modificar) se rechaza"
nuevo; con_fi; git mv "$FI/failedintent.go" "$FI/otro.go"; confirma
espera 1 "PF5 renombrar failedintent.go se rechaza"
nuevo; con_fi; b="$(echo evil | git hash-object -w --stdin)"
git update-index --add --cacheinfo "100644,$b,$FI/FailedIntent.go"; git commit -qm c
espera 1 "PF6 la ruta con otras mayúsculas no está permitida"
nuevo; git checkout -q main; b="$(echo uno | git hash-object -w --stdin)"
git update-index --add --cacheinfo "100644,$b,$FI/FAILEDINTENT.go"; git commit -qm m; git checkout -q prueba; git rebase -q main
b="$(echo dos | git hash-object -w --stdin)"; git update-index --cacheinfo "100644,$b,$FI/FAILEDINTENT.go"; git commit -qm c
espera 1 "PF6b modificar un archivo existente cuya ruta difiere solo en mayúsculas no está permitido"
nuevo; lista_base '@permitir internal/platform/failedintent/*.go # E-VIS-024'; echo '// x' >> internal/visitas/app/x.go; confirma
espera 2 "PF7 @permitir con glob: la lista se rechaza"
nuevo; lista_base '@permitir internal/platform/failedintent/janitor.go'; echo '// x' >> internal/visitas/app/x.go; confirma
espera 2 "PF8 @permitir sin motivo (# …): la lista se rechaza"
nuevo; lista_base '@permitir internal/platform/failedintent/aÃ±o.go # E-VIS-024'; echo '// x' >> internal/visitas/app/x.go; confirma
espera 2 "PF9 @permitir con una ruta no ASCII: la lista se rechaza"
PERM_W='@permitir cmd/api/failedintent_wiring.go # prueba: wiring solo comentarios'
nuevo; sed -i.bak 's#^func x() {#// x arma el registro de extractores.\nfunc x() {#' cmd/api/failedintent_wiring.go && rm cmd/api/failedintent_wiring.go.bak; confirma
espera 1 "PF14 con la lista real el wiring ya no está en @permitir: un comentario se rechaza"
nuevo; lista_base "$PERM_W"; sed -i.bak 's#^func x() {#// x arma el registro de extractores.\nfunc x() {#' cmd/api/failedintent_wiring.go && rm cmd/api/failedintent_wiring.go.bak; confirma
espera 0 "PF10 failedintent_wiring.go: agregar solo un comentario // pasa"
nuevo; sed -i.bak 's#^func x() {#var y = 1\nfunc x() {#' cmd/api/failedintent_wiring.go && rm cmd/api/failedintent_wiring.go.bak; confirma
espera 1 "PF11 failedintent_wiring.go: código fuera de la excepción se rechaza"
nuevo; lista_base "$PERM_W"; IMPORT_EXTRA="$IMP"; wiring "$VENTAS" "$PAGOS" "$VISITAS_IMP"
sed -i.bak 's#^func x() {#// registro de extractores, con visitas.\nfunc x() {#' cmd/api/failedintent_wiring.go && rm cmd/api/failedintent_wiring.go.bak; confirma
espera 0 "PF12 failedintent_wiring.go: comentario más Registrar e import de visitas pasa"
nuevo; sed -i.bak 's#^func x() {#// c\nfunc x() { // y aquí código detrás#' cmd/api/failedintent_wiring.go && rm cmd/api/failedintent_wiring.go.bak; confirma
espera 1 "PF13 failedintent_wiring.go: comentario al final de una línea de código cambia esa línea y se rechaza"

# ── 15. Re-revisión 3 ───────────────────────────────────────────────────────
# Q21, medido por el revisor en Firebird real: un literal que cruza líneas hace
# que el renglón «--» siguiente sea parte del literal, no un comentario, y el
# DELETE que sigue se ejecuta.
nuevo; cat > migrations-firebird/000068_sync_epoch_v.up.sql <<'EOF_Q21'
INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT) VALUES ('visitas', 0, 0, '
--', CAST('2026-10-16 00:00:00' AS TIMESTAMP)); DELETE FROM MSP_PAGOS_RECIBIDOS; INSERT INTO MSP_CFG_SYNC_EPOCH (RECURSO, ZONA_CLIENTE_ID, EPOCH, MOTIVO, UPDATED_AT) VALUES ('tareas', 0, 0, '
', CAST('2026-10-16 00:00:00' AS TIMESTAMP));
COMMIT;
EOF_Q21
confirma
espera 1 "Q21 epoch con un literal que cruza líneas (contrabando de DELETE tras --) se rechaza"
nuevo; mig 000068_visitas.up.sql 'DELETE FROM\n/* tabla */ MSP_PAGOS_RECIBIDOS;'; confirma
espera 1 "CB1 (C1 del revisor) tabla de dinero detrás de un /* */ al inicio de línea se rechaza"
nuevo; mig 000068_visitas.up.sql 'UPDATE\n/*+ x */ MSP_PAGOS_RECIBIDOS\nSET MONTO = 0;'; confirma
espera 1 "CB1b (C1b) tabla detrás de un hint /*+ */ se rechaza"
nuevo; mig 000068_visitas.up.sql 'DELETE FROM /*\n* */ MSP_SALDOS_VENTAS;'; confirma
espera 1 "CB1c (C1c) línea que empieza con * pero cierra el comentario y trae la tabla se rechaza"
nuevo; mig 000068_visitas.up.sql 'CREATE /**/ TRIGGER T FOR MSP_VISITAS ACTIVE BEFORE INSERT AS BEGIN END;'; confirma
espera 1 "LG1 (L1) CREATE /**/ TRIGGER se rechaza"
nuevo; mig 000068_visitas.up.sql 'CREATE FUNCTION F RETURNS INT AS BEGIN RETURN 1; END;'; confirma
espera 1 "LG2 (L2) CREATE FUNCTION se rechaza"
nuevo; mig 000068_visitas.up.sql 'CREATE PACKAGE P AS BEGIN END;'; confirma
espera 1 "LG3 (L3) CREATE PACKAGE se rechaza"
nuevo; con_fi; mkdir -p internal/visitas/x; echo 'package failedintent; func Evil(){}' > internal/visitas/x/evil.go
rm "$FI/failedintent.go"; ln -s ../../visitas/x/evil.go "$FI/failedintent.go"; confirma
espera 1 "SL1 (P5) un archivo de @permitir convertido en enlace simbólico se rechaza"
nuevo; con_fi; rm "$FI/failedintent.go"; ln -s ../../cobranza/app/x.go "$FI/failedintent.go"; confirma
espera 1 "SL1b (P5b) enlace simbólico hacia un vedado se rechaza"
nuevo; ln -s ../cobranza/app/x.go internal/visitas/enlace.go; confirma
espera 1 "SL1c cualquier enlace simbólico nuevo se rechaza"
nuevo; lista_base "$PERM_W"; sed -i.bak '1i\
//go:build ignore
' cmd/api/failedintent_wiring.go && rm cmd/api/failedintent_wiring.go.bak; confirma
espera 1 "P9 //go:build ignore no cuenta como comentario del wiring"
nuevo; lista_base "$PERM_W"; echo '//go:linkname x runtime.x' >> cmd/api/failedintent_wiring.go; confirma
espera 1 "P9c //go:linkname no cuenta como comentario"
nuevo; lista_base "$PERM_W"; sed -i.bak '1i\
// +build ignore
' cmd/api/failedintent_wiring.go && rm cmd/api/failedintent_wiring.go.bak; confirma
espera 1 "P9d // +build no cuenta como comentario"
nuevo; lista_base "$PERM_W"; echo '//line otro.go:1' >> cmd/api/failedintent_wiring.go; confirma
espera 1 "P9e //line no cuenta como comentario"

# Lo que no se puede clasificar se rechaza con «revisión humana».
espera_nv() { # como espera 1, exigiendo el mensaje de revisión humana
  local rc=0 out; out="$(bash "$GUARDIA" --rango main...HEAD 2>&1)" || rc=$?
  if [[ $rc -eq 1 && "$out" == *"revisión humana"* ]]; then echo "ok: $1"; else echo "FALLA: $1 (rc $rc) :: $(printf '%s' "$out" | tr '\n' '|')"; falla=1; fi
  cd "$TMP"
}
nuevo; mig 000068_visitas.up.sql "INSERT INTO MSP_VISITAS (ID, NOTA) VALUES (1, 'dos\nlíneas');"; confirma
espera_nv "NV1 migración nueva con un literal que cruza líneas: revisión humana"
nuevo; mig 000068_visitas.up.sql "/* sin cerrar\nALTER TABLE MSP_VISITAS ADD X INTEGER;"; confirma
espera_nv "NV2 /* sin cerrar: revisión humana"
nuevo; mig 000068_visitas.up.sql "ALTER TABLE MSP_VISITAS ADD X INTEGER;\n*/"; confirma
espera_nv "NV3 */ sin pareja: revisión humana"
nuevo; mig 000068_visitas.up.sql "ALTER TABLE MSP_VISITAS\x01 ADD X INTEGER;"; confirma
espera_nv "NV4 un carácter de control: revisión humana"

# ── 16. Retorno de carro suelto (medido por el revisor en isql FB5) ───────
# isql toma un CR suelto como fin de línea: lo que sigue a «-- c\r» se ejecuta.
desde_b64() { printf '%s' "$1" | base64 -d 2>/dev/null > "$2" || printf '%s' "$1" | base64 -D > "$2"; }
nuevo; desde_b64 'REVMRVRFIEZST00KLS0gYw1NU1BfUEFHT1NfUkVDSUJJRE9TOwpDT01NSVQ7Cg==' migrations-firebird/000068_visitas.up.sql; confirma
espera 1 "CR1 (T1) un CR suelto dentro de un comentario -- no esconde el DELETE de MSP_PAGOS_RECIBIDOS"
nuevo; desde_b64 'SU5TRVJUIElOVE8gTVNQX0NGR19TWU5DX0VQT0NIIChSRUNVUlNPLCBaT05BX0NMSUVOVEVfSUQsIEVQT0NILCBVUERBVEVEX0FUKSBWQUxVRVMgKCd2aXNpdGFzJywgMCwgMCwgQ0FTVCgnMjAyNi0xMC0xNiAwMDowMDowMCcgQVMgVElNRVNUQU1QKSkKLS0geA07IERFTEVURSBGUk9NIE1TUF9QQUdPU19SRUNJQklET1MKOwpDT01NSVQ7Cg==' migrations-firebird/000068_sync_epoch_v.up.sql; confirma
espera 1 "CR2 (T2) en la excepción sync_epoch, un CR suelto tampoco esconde el DELETE"
nuevo; printf '%s\r\nCOMMIT;\r\n' "$EPOCH_OK" > migrations-firebird/000068_msp_cfg_sync_epoch_crlf.up.sql; confirma
espera 0 "CR3 una migración de epoch legítima en CRLF pasa"
nuevo; printf -- '-- visitas en CRLF\r\nALTER TABLE MSP_VISITAS ADD X INTEGER;\r\nCOMMIT;\r\n' > migrations-firebird/000068_visitas_crlf.up.sql; confirma
espera 0 "CR4 una migración nueva legítima en CRLF pasa"


# ── 17. @permitir-nuevo: solo CREAR una ruta exacta (relevo 6, dueño 2026-10-26) ──
PN=internal/cobranza/app/nuevo_test.go
PERM_N="@permitir-nuevo $PN # prueba: crear una prueba nueva en cobranza"
en_base() { # agrega $1 a la base (main) y rebasa prueba
  git checkout -q main; echo 'package app' > "$1"; git add -A; git commit -qm "base $1"
  git checkout -q prueba; git rebase -q main
}
nuevo; lista_base "$PERM_N"; echo 'package app' > "$PN"; confirma
espera 0 "PN1 @permitir-nuevo: crear la ruta exacta pasa"
nuevo; lista_base "$PERM_N"; echo 'package app' > "$PN"; git add -A
espera 0 "PN1b @permitir-nuevo en --staged: crear la ruta exacta pasa" --staged
nuevo; lista_base "$PERM_N"; en_base "$PN"; echo '// x' >> "$PN"; confirma
espera 1 "PN2 @permitir-nuevo: modificar esa ruta (ya existe en la base) se rechaza"
nuevo; lista_base "$PERM_N"; en_base "$PN"; echo '// x' >> "$PN"; git add -A
espera 1 "PN2b @permitir-nuevo en --staged: modificar esa ruta se rechaza" --staged
nuevo; lista_base "$PERM_N"; en_base "$PN"; git rm -q "$PN"; git commit -qm borra
espera 1 "PN3 @permitir-nuevo: borrar esa ruta se rechaza"
nuevo; lista_base "$PERM_N"; git mv internal/cobranza/app/x.go "$PN"; confirma
espera 1 "PN3b @permitir-nuevo: renombrar un vedado hacia esa ruta se rechaza (el nombre viejo cuenta)"
nuevo; lista_base '@permitir-nuevo internal/cobranza/app/*_test.go # prueba'; echo '// x' >> internal/visitas/app/x.go; confirma
espera 2 "PN4 @permitir-nuevo con comodín: la lista se rechaza"
nuevo; lista_base '@permitir-nuevo internal/cobranza/app/../app/n.go # prueba'; echo '// x' >> internal/visitas/app/x.go; confirma
espera 2 "PN4b @permitir-nuevo con ..: la lista se rechaza"
nuevo; lista_base "@permitir-nuevo $PN"; echo '// x' >> internal/visitas/app/x.go; confirma
espera 2 "PN5 @permitir-nuevo sin motivo (# …): la lista se rechaza"
nuevo; lista_base "@permitir-nuevo $PN # "; echo '// x' >> internal/visitas/app/x.go; confirma
espera 2 "PN5b @permitir-nuevo con motivo vacío: la lista se rechaza"
nuevo; lista_base "$PERM_N"; echo 'package app' > internal/cobranza/app/otro_test.go; confirma
espera 1 "PN6 @permitir-nuevo: otra ruta nueva no listada se rechaza"
nuevo; lista_base "$PERM_N"; echo 'package app' > "$PN"; echo 'package app' > internal/cobranza/app/otro_test.go; confirma
espera 1 "PN6b @permitir-nuevo: la ruta listada no cubre otra nueva en el mismo commit"
nuevo; lista_base "$PERM_N"; b="$(echo evil | git hash-object -w --stdin)"
git update-index --add --cacheinfo "100644,$b,internal/cobranza/app/Nuevo_test.go"; git commit -qm c
espera 1 "PN7 @permitir-nuevo: la ruta con otras mayúsculas se rechaza"
nuevo; lista_base "@permitir internal/cobranza/app/x.go # prueba: solo modificar"; echo 'package app' > "$PN"; confirma
espera 1 "PN8 @permitir (solo modificar) no autoriza crear otra ruta"
nuevo; lista_base "$PERM_N"; mkdir -p internal/visitas/x; echo 'package x' > internal/visitas/x/y.go; ln -s ../../visitas/x/y.go "$PN"; confirma
espera 1 "PN9 @permitir-nuevo: crear la ruta como enlace simbólico se rechaza"


# ── 18. Enmienda de la lista: solo en un diff que toque ÚNICAMENTE la lista ──
# (relevo 6, 2026-10-26). La lista ya está en la base (main) en todos estos casos.
L=scripts/guardia-aislamiento.lista
COB=internal/cobranza/app/x.go
nuevo; printf '%s\n' "@permitir $COB # prueba: enmienda" >> "$L"; confirma
espera 0 "EN1 rango: un diff solo-lista (agrega un @permitir) pasa"
nuevo; printf '%s\n' "@permitir $COB # prueba: enmienda" >> "$L"; git add -A
espera 0 "EN1b --staged: un commit solo-lista pasa" --staged
nuevo; sed -i.bak '/^internal\/cobranza\//d' "$L" && rm "$L.bak"; confirma
espera 0 "EN1c rango: quitar un patrón en un diff solo-lista pasa (lo decide el dueño en main)"
nuevo; printf '%s\n' "@permitir $COB # prueba: enmienda" >> "$L"; echo '// x' >> internal/visitas/app/x.go; confirma
espera 1 "EN2 lista + otro archivo (no vedado) se rechaza"
nuevo; printf '%s\n' "@permitir $COB # prueba: enmienda" >> "$L"; echo '// x' >> internal/visitas/app/x.go; git add -A
espera 1 "EN2b --staged: lista + otro archivo se rechaza" --staged
nuevo; printf '%s\n' "@permitir $COB # prueba: enmienda" >> "$L"; echo '# x' >> scripts/guardia-aislamiento.sh; confirma
espera 1 "EN3 lista + script de la guardia se rechaza"
nuevo; printf '%s\n' "@permitir $COB # prueba: enmienda" >> "$L"; echo '# x' >> lefthook.yml; confirma
espera 1 "EN3b lista + lefthook.yml se rechaza"
nuevo; echo '# x' >> scripts/guardia-aislamiento.sh; confirma
espera 1 "EN3c el script solo (sin lista) sigue vedado por @base"
nuevo; printf '# c\r\n' >> "$L"; confirma
espera 1 "EN4 lista nueva con CR (CRLF o suelto) se rechaza: no se puede verificar"
nuevo; printf 'internal/visitas/**\rx\n' >> "$L"; confirma
espera 1 "EN4b lista nueva con un CR suelto dentro de una línea se rechaza"
nuevo; printf '# c\001\n' >> "$L"; confirma
espera 1 "EN4c lista nueva con un carácter de control se rechaza"
nuevo; printf '# c\tx\n' >> "$L"; confirma
espera 1 "EN4d lista nueva con un tabulador se rechaza"
nuevo; printf '%s\n' "@permitir internal/cobranza/app/con espacio.go # prueba" >> "$L"; confirma
espera 1 "EN5 lista nueva inválida (ruta con espacio en @permitir) se rechaza"
nuevo; printf '%s\n' "internal/otra cosa/**" >> "$L"; confirma
espera 1 "EN5b lista nueva inválida (patrón con espacio) se rechaza"
nuevo; printf '   %s   \n' "@permitir $COB # prueba: con espacios alrededor" >> "$L"; confirma
espera 0 "EN5c espacios al inicio y al final de una línea válida pasan (se recortan)"
nuevo; cp "$L" "$L.bak"; git add -A; git commit -qm c
espera 1 "EN6 ruta casi igual (scripts/guardia-aislamiento.lista.bak) sola se rechaza"
nuevo; b="$(git hash-object -w "$L")"; git update-index --add --cacheinfo "100644,$b,scripts/Guardia-Aislamiento.lista"; git commit -qm c
espera 1 "EN6b la lista con otras mayúsculas (archivo nuevo) se rechaza"
nuevo; printf '# x\n' >> "$L"; cp "$L" "${L}2"; confirma
espera 1 "EN6c lista + scripts/guardia-aislamiento.lista2 se rechaza"
nuevo; mkdir -p "scripts/x"; printf '# x\n' >> "$L"; printf 'x\n' > "scripts/x/guardia-aislamiento.lista"; confirma
espera 1 "EN6d lista + otra lista en otro directorio se rechaza"
nuevo; git rm -q "$L"; git commit -qm borra
espera 1 "EN7 borrar la lista se rechaza"
nuevo; git mv "$L" scripts/guardia-aislamiento.lista.vieja; confirma
espera 1 "EN8 renombrar la lista se rechaza"
nuevo; mv "$L" scripts/lista-real; ln -s lista-real "$L"; confirma
espera 1 "EN8b convertir la lista en enlace simbólico se rechaza"
# Enmienda + código en la misma rama: en --staged el 2.º commit lee la lista
# enmendada de HEAD y pasa; en rango y pre-push la lista es la de la base
# (main) y la rama se rechaza: la enmienda tiene que entrar primero a main.
nuevo; printf '%s\n' "@permitir $COB # prueba: enmienda" >> "$L"; confirma; echo '// x' >> "$COB"; git add -A
espera 0 "EN9 --staged: tras un commit solo-lista, el código que la enmienda permite pasa" --staged
nuevo; printf '%s\n' "@permitir $COB # prueba: enmienda" >> "$L"; confirma; echo '// x' >> "$COB"; confirma
espera 1 "EN9b rango: rama con enmienda + código se rechaza"
nuevo; printf '%s\n' "@permitir $COB # prueba: enmienda" >> "$L"; confirma; echo '// x' >> "$COB"; confirma; s="$(git rev-parse HEAD)"; git checkout -q main
ENTRADA="refs/heads/prueba $s refs/heads/prueba $CERO\n"
espera 1 "EN9c pre-push: rama con enmienda + código se rechaza" --pre-push
nuevo; printf '%s\n' "@permitir $COB # prueba: enmienda" >> "$L"; confirma; git checkout -q main; git merge -q --ff-only prueba
git checkout -q -b codigo; echo '// x' >> "$COB"; confirma
espera 0 "EN9d con la enmienda ya en main, la rama de código pasa"


# ── Revisión adversaria 2026-10-26 ──────────────────────────────────────────
# RS1: un gitlink bajo una ruta vedada más .gitmodules con «ignore = all».
gitlink() {
  local c; c="$(git rev-parse HEAD)"
  git update-index --add --cacheinfo "160000,$c,internal/cobranza/sub"
  printf '[submodule "s"]\n\tpath = internal/cobranza/sub\n\turl = ./s\n\tignore = all\n' > .gitmodules
  git add .gitmodules
}
nuevo; gitlink; git commit -qm sub
espera 1 "RS1 gitlink bajo una ruta vedada con .gitmodules ignore=all se rechaza"
nuevo; gitlink
espera 1 "RS1b --staged: gitlink bajo una ruta vedada con ignore=all se rechaza" --staged
# RS2: rama cortada antes de la guardia que trae su propia lista débil: rige
# la lista de main, no la de la punta.
cortada() { # main sin guardia; prueba trae lista débil + vedado; luego main recibe la guardia
  nuevo sin; mkdir -p scripts; cp "$GUARDIA" scripts/; printf 'README.md\n' > scripts/guardia-aislamiento.lista
  echo '// x' >> "internal/cobranza/app/x.go"; confirma
  git checkout -q main; mkdir -p scripts; cp "$GUARDIA" scripts/; grep -v '^@permitir' "$LISTA" > scripts/guardia-aislamiento.lista
  git add -A; git commit -qm guardia; git checkout -q prueba
}
cortada
espera 1 "RS2 rango: rama cortada antes de la guardia con lista débil y un vedado se rechaza (rige la lista de main)"
cortada; s="$(git rev-parse HEAD)"; ENTRADA="refs/heads/prueba $s refs/heads/prueba $CERO\n"
espera 1 "RS2b pre-push: rama cortada antes de la guardia con lista débil se rechaza" --pre-push
nuevo sin; git checkout -q main; mkdir -p scripts; cp "$GUARDIA" scripts/; grep -v '^@permitir' "$LISTA" > scripts/guardia-aislamiento.lista
git add -A; git commit -qm guardia; git checkout -q prueba; mkdir -p scripts; printf 'README.md\n' > scripts/guardia-aislamiento.lista
echo '// x' >> "internal/cobranza/app/x.go"; git add -A
espera 1 "RS2c --staged: HEAD sin lista y main con lista: rige la de main" --staged
nuevo sin; mkdir -p scripts; cp "$GUARDIA" scripts/; printf 'README.md\n' > scripts/guardia-aislamiento.lista; echo x > otro.txt; confirma
espera 0 "RS2d control: sin lista en main ni en la base, el arranque sigue usando la de la punta"
# RS3: CR a media línea en la lista.
nuevo; git checkout -q main; { grep -v '^@permitir' "$LISTA"; printf '%s\r%s\n' "@permitir internal/cobranza/app/x.go # m" "@permitir docs/x.md # largo"; } > scripts/guardia-aislamiento.lista
git commit -qam lista; git checkout -q prueba; git rebase -q main; echo '// x' >> "internal/cobranza/app/x.go"; confirma
espera 2 "RS3 un CR a media línea en la lista la invalida (no autoriza la mitad escondida)"
nuevo; git checkout -q main; { grep -v '^@permitir' "$LISTA"; printf '# crlf\r\n'; } > scripts/guardia-aislamiento.lista
git commit -qam lista; git checkout -q prueba; git rebase -q main; echo '// x' >> "internal/cobranza/app/x.go"; confirma
espera 1 "RS3b una lista con CRLF sigue valiendo (el CR final se quita) y veda"

exit $falla
