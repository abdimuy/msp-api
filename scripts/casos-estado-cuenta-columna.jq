# hoy = día de negocio del fin de la ventana (todos los casos actuales terminan el 14 oct, 22:40Z = 16:40 CDMX).
# columna por la tabla del spec §3.1; prometio_proxima queda "REVISAR" y se llena A MANO.
def columna($estado):
  if ($estado == "pago" or $estado == "abono_parcial") then "pagados"
  elif $estado == "prometio_proxima" then "REVISAR"
  else "por_visitar" end;
{nombre, ventana, hoy: "2026-10-14", cuentas, pagos, visitas,
 esperado: [.esperado[] | {venta_id, estado, con_algo, columna: columna(.estado)}]}
