@echo off
REM Ventas de Archivo: conteos, inventario de columnas y fotos. SOLO LECTURA.
REM Lo corre el dueño en el servidor. No escribe en la base; en disco solo deja
REM archivo-fotos.out y archivo-fotos-verificacion.out junto a este .bat.
REM No copia, no mueve y no borra ninguna foto.
REM
REM Uso:  archivo-fotos-prod.bat "<ARCHIVO_FOTOS_DIR>"
REM       (la carpeta que contiene los archivos de /uploads/ventas-locales/ de Node;
REM        el mismo valor que "set ARCHIVO_FOTOS_DIR=" en C:\msp-api\run.bat)
REM Antes: set ISC_USER=... y set ISC_PASSWORD=... en la misma consola.
setlocal
set "AQUI=%~dp0"
set "ISQL=C:\PROGRA~1\Firebird\Firebird_5_0\isql.exe"
set "BASE=localhost:C:\MICROS~1\MUEBLERA_SNP.FDB"
set "FOTOS=%~1"
if "%FOTOS%"=="" (
  echo falta el argumento ARCHIVO_FOTOS_DIR
  exit /b 1
)

"%ISQL%" -user %ISC_USER% -password %ISC_PASSWORD% -ch UTF8 -i "%AQUI%archivo-fotos.sql" -o "%AQUI%archivo-fotos.out" -m "%BASE%"

powershell -NoProfile -ExecutionPolicy Bypass -File "%AQUI%..\ops\verificar-fotos-archivo.ps1" -Salida "%AQUI%archivo-fotos.out" -Carpeta "%FOTOS%" > "%AQUI%archivo-fotos-verificacion.out"
type "%AQUI%archivo-fotos-verificacion.out"
endlocal
