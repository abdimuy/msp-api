@echo off
REM Mediciones P1 visitas (E-VIS-005, E-VIS-008, E-VIS-011). SOLO LECTURA.
REM Lo corre el dueño o con su autorización. No escribe en la base ni en disco
REM salvo los .out junto a este .bat.
REM
REM Uso:  visitas-p1-prod.bat "<STORAGE_DIR>"
REM       (STORAGE_DIR es el valor de "set STORAGE_DIR=" en C:\msp-api\run.bat)
REM Antes: set ISC_USER=... y set ISC_PASSWORD=... en la misma consola.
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

type "%AQUI%visitas-p1-prod.out"
echo ==== Q4c disco ====
type "%AQUI%visitas-p1-prod-disco.out"
endlocal
