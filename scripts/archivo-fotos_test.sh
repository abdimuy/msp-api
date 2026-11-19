#!/usr/bin/env bash
# archivo-fotos_test.sh — guarda los scripts de verificación de fotos de Archivo.
#
# Qué comprueba:
#   (a) verificar-fotos-archivo.ps1 es de solo lectura: ningún cmdlet o comando
#       que copie, mueva, borre o escriba archivos (control positivo: el mismo
#       patrón acierta sobre una línea que sí escribe).
#   (b) archivo-fotos.sql es de solo lectura y sin las trampas de isql: sin
#       INSERT/UPDATE/DELETE/DROP/ALTER/CREATE/MERGE/EXECUTE/GRANT, sin CAST ni
#       COALESCE, sin CTE; abre transacción READ ONLY y termina en COMMIT
#       (control positivo: el patrón acierta sobre una sentencia que escribe).
#   (c) si hay PowerShell (pwsh nativo, o la imagen local
#       mcr.microsoft.com/powershell:7.4-ubuntu-22.04 — nunca se descarga):
#       chequeo de sintaxis y corrida contra una carpeta temporal de 4 archivos
#       con una salida de isql de 5 rutas (3 con archivo, 1 sin archivo,
#       1 no válida) ⇒ "con archivo: 3", "sin archivo: 1", "ruta no valida: 1",
#       "archivos en la carpeta sin fila: 1", exit 0 y la carpeta intacta; y una
#       salida con SQLSTATE ⇒ exit 2. Sin PowerShell, (c) queda en SKIP y se dice
#       que NO se ejecutó.
set -uo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
PS1="$REPO_ROOT/scripts/ops/verificar-fotos-archivo.ps1"
SQL="$REPO_ROOT/scripts/medicion/archivo-fotos.sql"
PWSH_IMAGE="mcr.microsoft.com/powershell:7.4-ubuntu-22.04"
fallas=0

ok() { echo "ok   $1"; }
falla() { echo "FAIL $1"; fallas=$((fallas + 1)); }

# ── (a) ps1 de solo lectura ─────────────────────────────────────────────
escribe='Remove-Item|Move-Item|Copy-Item|Rename-Item|New-Item|Set-Content|Add-Content|Clear-Content|Out-File|robocopy|xcopy|cmd.*/c del|WriteAll|\.Delete\(|\.MoveTo\(|\.CopyTo\(|Tee-Object|Export-|[[:space:]]>>?[[:space:]]'
if [ ! -f "$PS1" ]; then
	falla "(a) falta $PS1"
elif printf 'Remove-Item -LiteralPath x\n' | grep -Eq "$escribe"; then
	# control positivo pasó; ahora el archivo real, sin comentarios
	if grep -v '^\s*#' "$PS1" | grep -Eq "$escribe"; then
		falla "(a) el .ps1 contiene una operación de escritura:"
		grep -nEv '^\s*#' "$PS1" | grep -E "$escribe"
	else
		ok "(a) el .ps1 no escribe, copia, mueve ni borra"
	fi
else
	falla "(a) control positivo: el patrón no acierta sobre Remove-Item"
fi

# ── (b) sql de solo lectura y sin trampas de isql ───────────────────────
prohibido='\b(INSERT|UPDATE|DELETE|DROP|ALTER|CREATE|MERGE|EXECUTE|GRANT|REVOKE|RECREATE|CAST|COALESCE)\b|^[[:space:]]*WITH[[:space:]]'
sin_comentarios() { sed -E 's/--.*$//' "$1"; }
if [ ! -f "$SQL" ]; then
	falla "(b) falta $SQL"
elif printf 'UPDATE MSP_LOCAL_SALE SET X = 1;\n' | grep -Eiq "$prohibido"; then
	if sin_comentarios "$SQL" | grep -Eiq "$prohibido"; then
		falla "(b) el .sql contiene una palabra prohibida:"
		sin_comentarios "$SQL" | grep -nEi "$prohibido"
	else
		ok "(b) el .sql no escribe ni usa CAST/COALESCE/CTE"
	fi
	if sin_comentarios "$SQL" | grep -q 'SET TRANSACTION READ ONLY'; then
		ok "(b) el .sql abre transacción READ ONLY"
	else
		falla "(b) el .sql no abre transacción READ ONLY"
	fi
	if [ "$(sin_comentarios "$SQL" | grep -v '^\s*$' | tail -1)" = "COMMIT;" ]; then
		ok "(b) el .sql termina en COMMIT"
	else
		falla "(b) el .sql no termina en COMMIT"
	fi
else
	falla "(b) control positivo: el patrón no acierta sobre UPDATE"
fi

# ── (c) corrida real con PowerShell ─────────────────────────────────────
correr=""
if command -v pwsh >/dev/null 2>&1; then
	correr="nativo"
elif command -v docker >/dev/null 2>&1 && docker image inspect "$PWSH_IMAGE" >/dev/null 2>&1; then
	correr="docker"
fi

if [ -z "$correr" ]; then
	echo "SKIP (c): no hay pwsh ni la imagen local $PWSH_IMAGE — la corrida del .ps1 NO se ejecutó"
else
	tmp="$(mktemp -d)"
	trap 'rm -rf "$tmp"' EXIT
	mkdir -p "$tmp/fotos"
	for f in a.jpg b.jpg c.png sobrante.jpg; do printf 'x' >"$tmp/fotos/$f"; done
	cat >"$tmp/ok.out" <<'EOF'
FILAS_VENTAS                    2231
ULTIMA_FECHA_VENTA              2025-08-31 10:00:00.0000

FILAS_IMAGENES                  5

IMG_PATH                        /uploads/ventas-locales/a.jpg

IMG_PATH                        /uploads/ventas-locales/b.jpg

IMG_PATH                        /uploads/ventas-locales/c.png

IMG_PATH                        /uploads/ventas-locales/falta.jpg

IMG_PATH                        /otra/carpeta/x.jpg
EOF
	cat >"$tmp/error.out" <<'EOF'
FILAS_IMAGENES                  5
Statement failed, SQLSTATE = 22001
EOF
	antes="$(cd "$tmp/fotos" && ls -la | md5sum 2>/dev/null || ls -la | md5)"

	ps() {
		if [ "$correr" = "nativo" ]; then
			pwsh -NoProfile "$@"
		else
			docker run --rm --platform linux/amd64 -v "$tmp:/w" -v "$REPO_ROOT/scripts/ops:/s:ro" "$PWSH_IMAGE" pwsh -NoProfile "$@"
		fi
	}
	if [ "$correr" = "nativo" ]; then
		s="$PS1"
		w="$tmp"
	else
		s="/s/verificar-fotos-archivo.ps1"
		w="/w"
	fi

	sintaxis="\$e=\$null; [void][System.Management.Automation.Language.Parser]::ParseFile('$s',[ref]\$null,[ref]\$e); if (\$e) { \$e | ForEach-Object { \$_.ToString() }; exit 1 }"
	if ps -Command "$sintaxis"; then ok "(c) sintaxis del .ps1 ($correr)"; else falla "(c) sintaxis del .ps1"; fi

	salida="$(ps -File "$s" -Salida "$w/ok.out" -Carpeta "$w/fotos")"
	codigo=$?
	echo "$salida" | sed 's/^/     | /'
	[ "$codigo" -eq 0 ] && ok "(c) exit 0 con faltantes" || falla "(c) exit $codigo, se esperaba 0"
	for esperado in "con archivo: 3" "sin archivo: 1" "ruta no valida: 1" \
		"archivos en la carpeta: 4" "archivos en la carpeta sin fila: 1" \
		"filas en MSP_LOCAL_SALE_IMAGES (COUNT): 5" "rutas leidas: 5" "  sobrante.jpg" \
		"  /uploads/ventas-locales/falta.jpg"; do
		if echo "$salida" | grep -qxF "$esperado"; then ok "(c) \"$esperado\""; else falla "(c) falta la línea \"$esperado\""; fi
	done

	ps -File "$s" -Salida "$w/error.out" -Carpeta "$w/fotos" >/dev/null
	codigo=$?
	[ "$codigo" -eq 2 ] && ok "(c) salida con SQLSTATE ⇒ exit 2" || falla "(c) salida con SQLSTATE ⇒ exit $codigo, se esperaba 2"

	despues="$(cd "$tmp/fotos" && ls -la | md5sum 2>/dev/null || ls -la | md5)"
	[ "$antes" = "$despues" ] && ok "(c) la carpeta quedó intacta" || falla "(c) la carpeta cambió"
fi

if [ "$fallas" -gt 0 ]; then
	echo "FAIL: $fallas comprobaciones"
	exit 1
fi
echo "PASS"
