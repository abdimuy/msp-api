# Ventas de Archivo: verifica la carpeta de fotos contra MSP_LOCAL_SALE_IMAGES.
# SOLO LECTURA: no copia, no mueve, no borra y no escribe ningun archivo; solo
# imprime en la consola. (Ruling R13: las fotos se leen en sitio desde la
# carpeta de uploads de Node; no se copian.)
#
# Escrito para Windows PowerShell 5.1 (Windows Server 2016). Texto en ASCII a
# proposito: PowerShell 5.1 lee un .ps1 sin BOM como ANSI.
#
# Entrada:
#   -Salida   la salida de isql de scripts/medicion/archivo-fotos.sql
#             (SET LIST ON: lineas "IMG_PATH   <valor>" y "FILAS_IMAGENES  <n>")
#   -Carpeta  ARCHIVO_FOTOS_DIR (la carpeta con los archivos de
#             /uploads/ventas-locales/)
#
# Regla de la ruta -> archivo: la MISMA que archivooutbound.ImagenKey
# (internal/archivo/ports/outbound/archivo.go). IMG_PATH debe empezar con
# "/uploads/ventas-locales/" y el resto debe ser un nombre de archivo solo: no
# vacio, sin "/", "\", ":", NUL ni "..", distinto de "." y sin espacios en los
# bordes. Si no cumple, la API nunca la sirve: se cuenta como "ruta no valida".
# Si cambia ImagenKey, este script cambia con ella.
#
# Ojo: el API ademas rechaza nombres que terminan en "." o en espacio y los
# nombres de dispositivo de Windows (archivofs.bareName). Este script NO los
# detecta: un archivo asi cuenta como "con archivo" aqui, pero el API lo
# responde 404.
#
# Salida: 0 aunque falten fotos (decidir si el faltante es aceptable es del
# dueno). 2 si la salida de isql trae un error o no trae FILAS_IMAGENES, porque
# entonces los numeros no valen.
param(
  [Parameter(Mandatory = $true)][string]$Salida,
  [Parameter(Mandatory = $true)][string]$Carpeta
)
$ErrorActionPreference = 'Stop'
$prefijo = '/uploads/ventas-locales/'
$maxLista = 20

function Nombre-De-Ruta([string]$ruta) {
  if ($ruta -eq $null) { return $null }
  if (-not $ruta.StartsWith($prefijo, [System.StringComparison]::Ordinal)) { return $null }
  $resto = $ruta.Substring($prefijo.Length)
  if ($resto -eq '') { return $null }
  if ($resto.IndexOfAny([char[]]@('/', '\', ':', [char]0)) -ge 0) { return $null }
  if ($resto.Contains('..')) { return $null }
  if ($resto -eq '.') { return $null }
  if ($resto.Trim() -ne $resto) { return $null }
  return $resto
}

# -- Leer la salida de isql
$filasTabla = $null
$rutas = New-Object System.Collections.ArrayList
foreach ($linea in [System.IO.File]::ReadAllLines($Salida, [System.Text.Encoding]::UTF8)) {
  if ($linea -match '^(SQLSTATE|Statement failed)') {
    Write-Output "ERROR: la consulta fallo, los numeros no valen: $linea"
    exit 2
  }
  if ($linea -match '^FILAS_IMAGENES\s+(\d+)\s*$') { $filasTabla = [int]$Matches[1]; continue }
  if ($linea -match '^IMG_PATH\s+(.*)$') {
    $valor = $Matches[1].TrimEnd()
    if ($valor -eq '<null>') { $valor = $null }
    [void]$rutas.Add($valor)
  }
}
if ($filasTabla -eq $null) {
  Write-Output 'ERROR: la salida no trae FILAS_IMAGENES; corra archivo-fotos.sql completo'
  exit 2
}

# -- Comparar contra la carpeta (Windows no distingue mayusculas en nombres)
$cmp = [System.StringComparer]::OrdinalIgnoreCase
$referenciados = New-Object 'System.Collections.Generic.HashSet[string]' $cmp
$conArchivo = 0
$sinArchivo = New-Object System.Collections.ArrayList
$noValidas = New-Object System.Collections.ArrayList
$carpetaExiste = Test-Path -LiteralPath $Carpeta -PathType Container
foreach ($ruta in $rutas) {
  $nombre = Nombre-De-Ruta $ruta
  if ($nombre -eq $null) { [void]$noValidas.Add([string]$ruta); continue }
  [void]$referenciados.Add($nombre)
  if ($carpetaExiste -and (Test-Path -LiteralPath (Join-Path $Carpeta $nombre) -PathType Leaf)) {
    $conArchivo++
  } else {
    [void]$sinArchivo.Add($ruta)
  }
}

$enCarpeta = @()
if ($carpetaExiste) {
  $enCarpeta = @(Get-ChildItem -LiteralPath $Carpeta -File | ForEach-Object { $_.Name })
}
$huerfanos = @($enCarpeta | Where-Object { -not $referenciados.Contains($_) })

$validas = $rutas.Count - $noValidas.Count
$pct = 0
if ($validas -gt 0) { $pct = [math]::Round(100.0 * $conArchivo / $validas, 1) }

Write-Output "carpeta: $Carpeta"
if (-not $carpetaExiste) { Write-Output 'AVISO: la carpeta no existe; todas las fotos salen sin archivo' }
Write-Output "filas en MSP_LOCAL_SALE_IMAGES (COUNT): $filasTabla"
Write-Output "rutas leidas: $($rutas.Count)"
if ($rutas.Count -ne $filasTabla) {
  Write-Output 'AVISO: rutas leidas distinto del COUNT; la salida de isql puede estar incompleta'
}
Write-Output "con archivo: $conArchivo"
Write-Output "sin archivo: $($sinArchivo.Count)"
Write-Output "ruta no valida: $($noValidas.Count)"
Write-Output ("porcentaje con archivo (de las validas): {0}%" -f $pct)
Write-Output "archivos en la carpeta: $($enCarpeta.Count)"
Write-Output "archivos en la carpeta sin fila: $($huerfanos.Count)"

if ($sinArchivo.Count -gt 0) {
  Write-Output "-- sin archivo (hasta $maxLista):"
  $sinArchivo | Select-Object -First $maxLista | ForEach-Object { Write-Output "  $_" }
}
if ($noValidas.Count -gt 0) {
  Write-Output "-- ruta no valida (hasta $maxLista):"
  $noValidas | Select-Object -First $maxLista | ForEach-Object { Write-Output "  [$_]" }
}
if ($huerfanos.Count -gt 0) {
  Write-Output "-- en la carpeta sin fila (hasta $maxLista):"
  $huerfanos | Select-Object -First $maxLista | ForEach-Object { Write-Output "  $_" }
}
exit 0
