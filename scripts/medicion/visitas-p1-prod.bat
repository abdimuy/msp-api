@echo off
REM Mediciones P1 visitas (E-VIS-001, -005, -008, -011, -021, -024, -025, -026). SOLO LECTURA.
REM Lo corre el dueño o con su autorización. No escribe en la base ni en disco
REM salvo los .out junto a este .bat.
REM
REM Uso:  visitas-p1-prod.bat "<STORAGE_DIR>"
REM       (STORAGE_DIR es el valor de "set STORAGE_DIR=" en C:\msp-api\run.bat)
REM Antes: set ISC_USER=... y set ISC_PASSWORD=... en la misma consola.
REM ISC_USER debe ser SYSDBA (o un usuario con MONITOR_ANY_ATTACHMENT): sin eso
REM MON$ solo ve las conexiones propias y Q6b/Q6e/Q6f no valen.
setlocal
set "AQUI=%~dp0"
set "ISQL=C:\PROGRA~1\Firebird\Firebird_5_0\isql.exe"
set "BASE=localhost:C:\MICROS~1\MUEBLERA_SNP.FDB"
set "STORAGE=%~1"
if "%STORAGE%"=="" (
  echo falta el argumento STORAGE_DIR
  exit /b 1
)

"%ISQL%" -user %ISC_USER% -password %ISC_PASSWORD% -ch UTF8 -i "%AQUI%visitas-p1-prod.sql" -o "%AQUI%visitas-p1-prod.out" -m "%BASE%"
"%ISQL%" -user %ISC_USER% -password %ISC_PASSWORD% -ch UTF8 -i "%AQUI%visitas-p1-prod-claves.sql" -o "%AQUI%visitas-p1-prod-claves.out" -m "%BASE%"
REM Tarea 6b (E-VIS-024): filas 401/403 sin usuario y truncadas, por ruta.
"%ISQL%" -user %ISC_USER% -password %ISC_PASSWORD% -ch UTF8 -i "%AQUI%visitas-p1-t06b-prod.sql" -o "%AQUI%visitas-p1-t06b-prod.out" -m "%BASE%"
REM E-VIS-025: los 401 de pagos y ventas, ¿llegaron por otro camino, por la bandeja o nunca?
"%ISQL%" -user %ISC_USER% -password %ISC_PASSWORD% -ch UTF8 -i "%AQUI%visitas-p1-prod-401.sql" -o "%AQUI%visitas-p1-prod-401.out" -m "%BASE%"

REM E-VIS-026: filas de la bandeja con cuerpo posiblemente incompleto, contra
REM el archivo real en disco, y si el pago/venta/visita llego por otro camino.
REM visitas-p1-prod-blobs-filas.out y visitas-p1-prod-pagos-perdidos.out llevan
REM DATOS PERSONALES: no se versionan ni se pegan en evidencia. El primero se
REM queda en el servidor; el segundo es para el dueno (recuperar pagos con la
REM nota fisica).
"%ISQL%" -user %ISC_USER% -password %ISC_PASSWORD% -ch UTF8 -i "%AQUI%visitas-p1-prod-blobs.sql" -o "%AQUI%visitas-p1-prod-blobs-filas.out" -m "%BASE%"
powershell -NoProfile -ExecutionPolicy Bypass -File "%AQUI%visitas-p1-prod-blobs.ps1" -Filas "%AQUI%visitas-p1-prod-blobs-filas.out" -Dir "%AQUI%." > "%AQUI%visitas-p1-prod-blobs-ps.log" 2>&1
"%ISQL%" -user %ISC_USER% -password %ISC_PASSWORD% -ch UTF8 -i "%AQUI%visitas-p1-prod-pagos-perdidos-gen.sql" -m "%BASE%" >> "%AQUI%visitas-p1-prod-pagos-perdidos.out" 2>&1

REM Q4c: cada clave de MSP_VISITAS_IMAGENES contra el disco. Se agrega una clave
REM inventada como control positivo: tiene que salir "SIN ARCHIVO".
powershell -NoProfile -Command ^
  "$dir = '%STORAGE%';" ^
  "$claves = @(Get-Content '%AQUI%visitas-p1-prod-claves.out' | ForEach-Object { $_.Trim() } | Where-Object { $_ -like 'visitas/*' });" ^
  "$claves += 'visitas/00000000-0000-0000-0000-000000000000/x.jpg';" ^
  "$faltan = @($claves | Where-Object { -not (Test-Path -LiteralPath (Join-Path $dir ($_ -replace '/', '\'))) });" ^
  "$enDisco = @(Get-ChildItem -Recurse -File (Join-Path $dir 'visitas') -ErrorAction SilentlyContinue);" ^
  "'CLAVES_EN_TABLA (sin el control) ' + ($claves.Count - 1);" ^
  "'ARCHIVOS_EN_DISCO ' + $enDisco.Count;" ^
  "'SIN_ARCHIVO (incluye el control) ' + $faltan.Count;" ^
  "$faltan | ForEach-Object { 'SIN ARCHIVO ' + $_ }" > "%AQUI%visitas-p1-prod-disco.out"

REM Q6f: 30 muestras de conexiones (Q6b) y de quién toca MSP_VISITAS (Q6e), una
REM cada ~10 s (~5 min). Una muestra con CONEXIONES_DEL_API = 0 es inválida.
REM ping como espera: timeout /t falla cuando la consola viene de ssh.
echo ==== Q6f muestreo ==== > "%AQUI%visitas-p1-prod-muestreo.out"
for /L %%i in (1,1,30) do (
  "%ISQL%" -user %ISC_USER% -password %ISC_PASSWORD% -ch UTF8 -i "%AQUI%visitas-p1-prod-muestreo.sql" -m "%BASE%" >> "%AQUI%visitas-p1-prod-muestreo.out" 2>&1
  ping -n 11 127.0.0.1 > nul
)

REM E-VIS-001: el valor de MIN_APP_VERSION con que corre el API (solo esa línea).
echo ==== MIN_APP_VERSION en run.bat ==== > "%AQUI%visitas-p1-prod-minversion.out"
findstr /i "MIN_APP_VERSION" C:\msp-api\run.bat >> "%AQUI%visitas-p1-prod-minversion.out" 2>&1

type "%AQUI%visitas-p1-prod.out"
echo ==== Q4c disco ====
type "%AQUI%visitas-p1-prod-disco.out"
type "%AQUI%visitas-p1-prod-muestreo.out"
type "%AQUI%visitas-p1-prod-minversion.out"
echo ==== Tarea 6b ====
type "%AQUI%visitas-p1-t06b-prod.out"
echo ==== 401 pagos y ventas ====
type "%AQUI%visitas-p1-prod-401.out"
echo ==== E-VIS-026 cuerpos incompletos (conteos; la lista con datos personales va en visitas-p1-prod-pagos-perdidos.out) ====
type "%AQUI%visitas-p1-prod-blobs.out"
type "%AQUI%visitas-p1-prod-blobs-ps.log"
endlocal
