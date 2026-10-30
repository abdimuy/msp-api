@echo off
REM Medicion de UBICACION de pagos y visitas (cobrador por ID, semana por lunes,
REM sin datos personales). SOLO LECTURA: ubicacion-prod.sql son transacciones
REM READ ONLY con COMMIT, sin CAST de concatenacion. Lo corre el dueño o con su
REM autorizacion. No escribe en la base; solo el .out junto a este .bat.
REM
REM Antes: set ISC_USER=... y set ISC_PASSWORD=... en la misma consola
REM (SYSDBA o con MONITOR_ANY_ATTACHMENT para la ultima seccion MON$).
REM Uso:  ubicacion-prod.bat
REM Salida: ubicacion-prod.out. Leer los SQLSTATE / "Statement failed" ANTES que
REM los numeros. Al final, STALLED debe ser 0 (sin transaccion colgada).
setlocal
set "AQUI=%~dp0"
set "ISQL=C:\PROGRA~1\Firebird\Firebird_5_0\isql.exe"
set "BASE=localhost:C:\MICROS~1\MUEBLERA_SNP.FDB"
if not defined ISC_USER goto :falta_credencial
if not defined ISC_PASSWORD goto :falta_credencial
echo ==== ubicacion-prod ====
"%ISQL%" -user %ISC_USER% -password %ISC_PASSWORD% -ch UTF8 -i "%AQUI%ubicacion-prod.sql" -o "%AQUI%ubicacion-prod.out" -m "%BASE%"
echo isql termino con codigo %ERRORLEVEL%
findstr /c:"SQLSTATE" /c:"Statement failed" "%AQUI%ubicacion-prod.out"
echo ==== ubicacion-prod.out escrito junto a este .bat ====
endlocal
exit /b 0

:falta_credencial
echo Falta ISC_USER o ISC_PASSWORD en esta consola.
endlocal
exit /b 1
