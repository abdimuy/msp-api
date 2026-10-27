# E-VIS-026 · SOLO LECTURA. Clasifica las filas de visitas-p1-prod-blobs.sql
# según el cuerpo que de verdad quedó en disco, y arma la lista de pagos y
# ventas con cuerpo incompleto que no llegaron por ningún camino.
#
# Escrito para Windows PowerShell 5.1 (Windows Server 2016). No escribe en la
# base; solo lee los blobs y escribe tres archivos junto a este script:
#   visitas-p1-prod-blobs.out             conteos, SIN datos personales (se devuelve)
#   visitas-p1-prod-pagos-perdidos.out    lista CON datos personales (se devuelve al
#                                         dueño; NO se versiona ni se pega en evidencia)
#   visitas-p1-prod-pagos-perdidos-gen.sql consultas de solo lectura que el .bat corre
#                                         para nombre del cliente, folio del cargo y
#                                         posibles capturas del mismo importe
#
# Clases:
#   COMPLETO           multipart con su cierre "--<boundary>--"
#   SIN_CIERRE         multipart sin cierre: cortado (p. ej. por el límite raíz)
#   CERO_BYTES         el archivo existe y pesa 0 B
#   SIN_ARCHIVO        la fila apunta a un archivo que no está
#   BLOB_NO_MULTIPART  hay archivo pero la fila no dice multipart (no debería)
#   SIN_BLOB_TRUNCADA  sin archivo y BODY_TRUNCATED = 'S' con content-type multipart
#                      (Blob.Save falló: failedintent.go:1057-1058)
#   JSON_TRUNCADO      cuerpo JSON en línea truncado a 256 KiB
# La tabla no guarda Content-Length: no hay tamaño esperado contra qué comparar.
param(
  [Parameter(Mandatory = $true)][string]$Filas,
  [Parameter(Mandatory = $true)][string]$Dir
)
$ErrorActionPreference = 'Stop'
$conteos = Join-Path $Dir 'visitas-p1-prod-blobs.out'
$perdidos = Join-Path $Dir 'visitas-p1-prod-pagos-perdidos.out'
$gen = Join-Path $Dir 'visitas-p1-prod-pagos-perdidos-gen.sql'
$aviso = 'el janitor borra intentos cerrados a los 7 dias y todos a los 90 (janitor.go:14-31, :408-416): lo anterior ya no se ve'

# ── Parseo de la salida SET LIST ON de isql: "NOMBRE   valor", un registro por INTENTO.
$registros = New-Object System.Collections.ArrayList
$actual = $null
foreach ($linea in [System.IO.File]::ReadAllLines($Filas, [System.Text.Encoding]::UTF8)) {
  if ($linea -match '^(SQLSTATE|Statement failed)') { throw "la consulta fallo: $linea" }
  if ($linea -notmatch '^([A-Z_]+)\s+(.*)$') { continue }
  $nombre = $Matches[1]; $valor = $Matches[2].Trim()
  if ($valor -eq '<null>') { $valor = $null }
  if ($nombre -eq 'INTENTO') { $actual = @{}; [void]$registros.Add($actual) }
  if ($actual -ne $null) { $actual[$nombre] = $valor }
}

function Leer-Bytes([string]$ruta, [long]$desde, [int]$cuantos) {
  $fs = [System.IO.File]::OpenRead($ruta)
  try {
    [void]$fs.Seek($desde, 'Begin')
    $buf = New-Object byte[] $cuantos
    $n = $fs.Read($buf, 0, $cuantos)
    return [System.Text.Encoding]::UTF8.GetString($buf, 0, $n)
  } finally { $fs.Close() }
}

function Campo([string]$texto, [string]$llave) {
  # número o cadena después de "llave": tolera comillas escapadas del cuerpo en línea.
  if ($texto -eq $null) { return $null }
  # cadena entre comillas (puede llevar comas) o valor suelto hasta , } o espacio.
  $m = [regex]::Match($texto, [regex]::Escape($llave) + '\\?"\s*:\s*(?:\\?"([^"\\]*)|([^,}\s"\\]+))')
  if (-not $m.Success) { return $null }
  if ($m.Groups[1].Success) { return $m.Groups[1].Value.Trim() }
  return $m.Groups[2].Value.Trim()
}

$filas = New-Object System.Collections.ArrayList
foreach ($r in $registros) {
  $clase = $null; $bytes = $null; $datos = $null; $nota = ''
  try {
    $boundary = $null
    if ($r['CT'] -ne $null -and $r['CT'] -match 'boundary="?([^";]+)"?') { $boundary = $Matches[1] }
    $esMultipart = ($r['CT'] -ne $null -and $r['CT'] -like 'multipart/*')
    if ($r['BLOB_RUTA'] -eq $null) {
      if ($esMultipart) { $clase = 'SIN_BLOB_TRUNCADA' } else { $clase = 'JSON_TRUNCADO' }
    } elseif (-not (Test-Path -LiteralPath $r['BLOB_RUTA'])) {
      $clase = 'SIN_ARCHIVO'
    } else {
      $bytes = (Get-Item -LiteralPath $r['BLOB_RUTA']).Length
      if ($bytes -eq 0) {
        $clase = 'CERO_BYTES'
      } elseif (-not $esMultipart -or $boundary -eq $null) {
        $clase = 'BLOB_NO_MULTIPART'
      } else {
        $cola = Leer-Bytes $r['BLOB_RUTA'] ([Math]::Max(0, $bytes - 512)) 512
        if ($cola.Contains('--' + $boundary + '--')) { $clase = 'COMPLETO' } else { $clase = 'SIN_CIERRE' }
        # el campo datos: primera parte con name="datos", hasta el siguiente boundary o el final.
        $cabeza = Leer-Bytes $r['BLOB_RUTA'] 0 ([int][Math]::Min($bytes, 4MB))
        $m = [regex]::Match($cabeza, '(?s)name="datos"[^\r\n]*\r\n(?:[^\r\n]+\r\n)*\r\n(.*?)(?:\r\n--' + [regex]::Escape($boundary) + '|$)')
        if ($m.Success) { $datos = $m.Groups[1].Value }
      }
    }
  } catch { $clase = 'ERROR_AL_LEER'; $nota = $_.Exception.Message }

  $ruta = $r['RUTA']
  $base = 'otra'
  if ($ruta -like '/v2/cobranza/pagos*') { $base = 'pagos' }
  elseif ($ruta -eq '/v2/ventas') { $base = 'ventas' }
  elseif ($ruta -like '/v2/ventas*') { $base = 'ventas-sub' }
  elseif ($ruta -like '/v2/visitas*') { $base = 'visitas' }

  # Lo que se pueda leer del pago o la venta: datos del blob, fragmentos en
  # línea y, al final, el resumen que la captura ya había extraído.
  $fuente = $datos
  if ($fuente -eq $null) {
    $fuente = ($r['FRAG_IMPORTE'], $r['FRAG_CLIENTE'], $r['FRAG_CARGO'], $r['FRAG_COBRADOR'], $r['FRAG_FECHA']) -join ' '
  }
  $importe = Campo $fuente 'importe'
  $cliente = Campo $fuente 'cliente_id'
  $cargo = Campo $fuente 'cargo_docto_cc_id'
  $cobrador = Campo $fuente 'cobrador'
  $fecha = Campo $fuente 'fecha_hora_pago'
  if ($base -eq 'ventas') {
    $fecha = Campo $fuente 'fecha_venta'
    $mm = [regex]::Match([string]$fuente, '"cliente"\s*:\s*\{[^}]*"nombre"\s*:\s*"([^"]*)"')
    if ($mm.Success) { $cliente = $mm.Groups[1].Value }
  }
  $res = $r['RESUMEN_TXT']
  if ($importe -eq $null) { $importe = Campo $res 'monto' }
  if ($cliente -eq $null) { if ($base -eq 'ventas') { $cliente = Campo $res 'titulo' } else { $cliente = Campo $res 'cliente_id' } }
  if ($cobrador -eq $null -and $base -eq 'pagos') { $cobrador = Campo $res 'titulo' }

  [void]$filas.Add([pscustomobject]@{
    Base = $base; Ruta = $ruta; Intento = $r['INTENTO']; Llave = $r['LLAVE']; Recibida = $r['RECIBIDA']
    Estado = $r['ESTADO']; Http = $r['HTTP']; Clase = $clase; Bytes = $bytes
    EnNegocio = $r['EN_NEGOCIO']; EnMicrosip = $r['EN_MICROSIP']
    Importe = $importe; Cliente = $cliente; Cargo = $cargo; Cobrador = $cobrador; Fecha = $fecha; Nota = $nota
  })
}

# ── Conteos (sin datos personales).
$sal = New-Object System.Collections.ArrayList
[void]$sal.Add($aviso)
[void]$sal.Add("FILAS_LEIDAS $($registros.Count)")
[void]$sal.Add('BASE | CLASE | EN_NEGOCIO | EN_MICROSIP | ESTADO | FILAS')
$filas | Group-Object Base, Clase, EnNegocio, EnMicrosip, Estado | Sort-Object Name | ForEach-Object {
  [void]$sal.Add(($_.Name -replace ', ', ' | ') + " | $($_.Count)")
}
$errores = @($filas | Where-Object { $_.Clase -eq 'ERROR_AL_LEER' })
[void]$sal.Add("ERRORES_AL_LEER $($errores.Count)")
foreach ($e in $errores) { [void]$sal.Add("  $($e.Intento): $($e.Nota)") }
$incompletas = 'SIN_CIERRE', 'CERO_BYTES', 'SIN_ARCHIVO', 'SIN_BLOB_TRUNCADA', 'JSON_TRUNCADO'
$lista = @($filas | Where-Object { ($_.Base -eq 'pagos' -or $_.Base -eq 'ventas') -and $_.EnNegocio -ne 'S' -and ($incompletas -contains $_.Clase) })
[void]$sal.Add("PAGOS_Y_VENTAS_INCOMPLETOS_SIN_LLEGAR $($lista.Count)")
[System.IO.File]::WriteAllLines($conteos, [string[]]$sal, (New-Object System.Text.UTF8Encoding $false))

# ── Lista con datos personales y las consultas de apoyo.
$p = New-Object System.Collections.ArrayList
[void]$p.Add('*** DATOS PERSONALES: no versionar, no pegar en evidencia. Solo para recuperar pagos con la nota fisica. ***')
[void]$p.Add($aviso)
[void]$p.Add('BASE | RECIBIDA | INTENTO | LLAVE | ESTADO | HTTP | CLASE | BYTES | FECHA_DEL_TELEFONO | CLIENTE | CARGO | COBRADOR | IMPORTE')
foreach ($f in ($lista | Sort-Object Recibida)) {
  $imp = $f.Importe; if ($imp -eq $null -or $imp -eq '') { $imp = 'no legible' }
  [void]$p.Add("$($f.Base) | $($f.Recibida) | $($f.Intento) | $($f.Llave) | $($f.Estado) | $($f.Http) | $($f.Clase) | $($f.Bytes) | $($f.Fecha) | $($f.Cliente) | $($f.Cargo) | $($f.Cobrador) | $imp")
}
[void]$p.Add('==== nombre del cliente, folio del cargo y posibles capturas del mismo importe (salida de isql a continuacion) ====')
[System.IO.File]::WriteAllLines($perdidos, [string[]]$p, (New-Object System.Text.UTF8Encoding $false))

$q = New-Object System.Collections.ArrayList
[void]$q.Add('-- Generado por visitas-p1-prod-blobs.ps1. SOLO LECTURA.')
[void]$q.Add('SET TRANSACTION READ ONLY ISOLATION LEVEL READ COMMITTED;')
[void]$q.Add('SET LIST ON;')
foreach ($f in ($lista | Where-Object { $_.Base -eq 'pagos' })) {
  # Solo enteros y decimales validados: nada del blob entra crudo a la consulta.
  $cli = -1; if ($f.Cliente -match '^\d+$') { $cli = [int64]$f.Cliente }
  $car = -1; if ($f.Cargo -match '^\d+$') { $car = [int64]$f.Cargo }
  $imp = 'NULL'; if ($f.Importe -match '^\d+(\.\d+)?$') { $imp = $f.Importe }
  $dia = 'NULL'; if ($f.Fecha -match '^(\d{4}-\d{2}-\d{2})') { $dia = "DATE '" + $Matches[1] + "'" }
  elseif ($f.Recibida -match '^(\d{4}-\d{2}-\d{2})') { $dia = "DATE '" + $Matches[1] + "'" }
  $intento = $f.Intento -replace '[^0-9a-fA-F-]', ''
  [void]$q.Add(@"
SELECT '$intento' AS INTENTO, $cli AS CLIENTE_ID,
  (SELECT FIRST 1 c.NOMBRE FROM CLIENTES c WHERE c.CLIENTE_ID = $cli) AS CLIENTE,
  $car AS CARGO_DOCTO_CC_ID,
  (SELECT FIRST 1 d.FOLIO FROM DOCTOS_CC d WHERE d.DOCTO_CC_ID = $car) AS FOLIO_CARGO,
  CAST($imp AS NUMERIC(18,2)) AS IMPORTE,
  (SELECT COUNT(*) FROM MSP_PAGOS_RECIBIDOS p WHERE p.CARGO_DOCTO_CC_ID = $car AND p.IMPORTE = $imp
     AND p.FECHA >= DATEADD(-7 DAY TO $dia) AND p.FECHA < DATEADD(31 DAY TO $dia)) AS MSP_MISMO_CARGO_E_IMPORTE,
  (SELECT COUNT(*) FROM MSP_PAGOS_RECIBIDOS p WHERE p.CLIENTE_ID = $cli AND p.IMPORTE = $imp
     AND p.FECHA >= DATEADD(-7 DAY TO $dia) AND p.FECHA < DATEADD(31 DAY TO $dia)) AS MSP_MISMO_CLIENTE_E_IMPORTE,
  (SELECT COUNT(*) FROM IMPORTES_DOCTOS_CC i WHERE i.DOCTO_CC_ACR_ID = $car AND i.IMPORTE = $imp
     AND i.TIPO_IMPTE = 'R' AND i.CANCELADO = 'N'
     AND i.FECHA >= DATEADD(-7 DAY TO $dia) AND i.FECHA < DATEADD(31 DAY TO $dia)) AS MICROSIP_MISMO_CARGO_E_IMPORTE,
  (SELECT COUNT(*) FROM IMPORTES_DOCTOS_CC i JOIN DOCTOS_CC d ON d.DOCTO_CC_ID = i.DOCTO_CC_ID
     WHERE d.CLIENTE_ID = $cli AND i.IMPORTE = $imp AND i.TIPO_IMPTE = 'R' AND i.CANCELADO = 'N'
     AND i.FECHA >= DATEADD(-7 DAY TO $dia) AND i.FECHA < DATEADD(31 DAY TO $dia)) AS MICROSIP_MISMO_CLIENTE_E_IMPORTE
FROM RDB`$DATABASE;
"@)
}
[void]$q.Add('COMMIT;')
[System.IO.File]::WriteAllLines($gen, [string[]]$q, (New-Object System.Text.UTF8Encoding $false))
