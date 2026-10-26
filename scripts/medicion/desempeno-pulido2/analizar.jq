# Análisis de la salida de capturar.sh (plan desempeno-pulido-2, Tarea 1;
# E-INF-018, E-INF-019, E-INF-020, E-INF-021). Sólo lee archivos locales.
#
# Uso, desde el directorio de la medición:
#   jq -n -f analizar.jq --slurpfile t tablero_semana.json \
#      --slurpfile c <(jq -s . cuentas_*.json) > analisis.json
#
# "ahora" es el generado_at del tablero (el mismo `ahora` con el que el
# servidor armó la respuesta, spec D19), NO la hora de la máquina que corre el
# script: con un reloj distinto (dev, o una corrida tardía) los días saldrían
# mal.
def ts: fromdateiso8601;
def dias(a; b): ((b | ts) - (a | ts)) / 86400;
def contar(f): [.[] | f] | group_by(.) | map({key: (.[0] | tostring), value: length}) | from_entries;
# Regla D18 proyectada sobre lo que el servidor v2.1 entrega. El servidor no
# lee fecha de promesa ni de cita (deriver.go:195 las copia de la visita y
# ningún repositorio las llena), así que "diferido" y "cita" deben salir 0;
# si aparecen, el análisis no sabe su fecha y los marca para revisar.
def columna:
  if (.trato == "pagado" or .trato == "parcial") then "pagados"
  elif (.trato == "diferido" or .trato == "cita") then "REVISAR_FECHA"
  else "por_visitar" end;

($t[0].generado_at) as $ahora
| ($t[0].usuarios) as $us
| ([$c[0][] | .cuentas[]]) as $cs
| ([$us[] | select(.configurado)]) as $conf
| (($ahora | ts) - 14 * 86400 | strftime("%Y-%m-%d")) as $dia14
| {
  ahora: $ahora,
  usuarios: ($us | length),
  configurados: ($conf | length),
  usuarios_con_cuentas: ($c[0] | length),

  # M1 — tres columnas.
  m1_cuentas: ($cs | length),
  m1_por_trato: ($cs | contar(.trato)),
  m1_por_segmento_v21: ($cs | contar(.segmento // "null")),
  m1_pares_trato_segmento: ($cs | contar("\(.trato)|\(.segmento // "null")")),
  m1_distribucion_columnas: ($cs | contar(columna)),
  m1_transiciones_segmento_a_columna: ($cs | contar("\(.segmento // "null")→\(columna)")),
  # Control de cuadre: Σ conteos.total de cuentas == número de cuentas leídas.
  m1_suma_conteos_total: ([$c[0][] | .conteos.total] | add // 0),

  # M2 — pct con esperado = 0.
  m2_esperado_cero: ([$conf[] | select(.cobro.esperado == "0.00")] | length),
  m2_esperado_cero_pct_no_nulo: [$conf[] | select(.cobro.esperado == "0.00" and .cobro.pct != null)
       | {uid, zona_id, zona_nombre, pct: .cobro.pct, cobrado: .cobro.cobrado, ventas_universo}],
  m2_esperado_cero_por_zona: ([$conf[] | select(.cobro.esperado == "0.00")] | contar(.zona_id)),
  m2_control_esperado_positivo: ([$conf[] | select(.cobro.esperado != "0.00")] | length),
  m2_control_esperado_positivo_pct_nulo: ([$conf[] | select(.cobro.esperado != "0.00" and .cobro.pct == null)] | length),

  # M6 — semana vencida (> 14 × 24 h) y actividad propia en los últimos 14 días.
  m6_vencidos: [$conf[] | select(.inicio_semana != null and dias(.inicio_semana; $ahora) > 14)
       | {uid, zona_id, zona_nombre, dias: (dias(.inicio_semana; $ahora) | floor),
          actividad_propia_ultimos_14d: ([.lineas[] | select(.dia >= $dia14) | .puntos | length] | add // 0),
          ultima_actividad}],
  m6_no_vencidos: ([$conf[] | select(.inicio_semana != null and dias(.inicio_semana; $ahora) <= 14)] | length),

  # M3 — cobrado sobre ventanas de varios días.
  m3_largo_ventana_dias: ([$conf[] | select(.inicio_semana != null) | dias(.inicio_semana; $ahora) | floor] | contar(.)),
  m3_cobrado_sobre_esperado: ([$conf[] | select(.cobro.esperado != "0.00")
       | {uid, zona_id, zona_nombre, dias: (dias(.inicio_semana; $ahora) | floor),
          cobrado: .cobro.cobrado, esperado: .cobro.esperado,
          razon: (((.cobro.cobrado | tonumber) / (.cobro.esperado | tonumber)) * 100 | floor)}]
       | sort_by(-.razon)),

  # M4 — pct bajo junto a falta 0 (la rareza R/03), en toda la flota.
  m4_pct_bajo_falta_cero: [$conf[] | select(.cobro.pct != null and (.cobro.pct | tonumber) < 100 and .cobro.falta == "0.00"
       and .cobro.esperado != "0.00")
       | {uid, zona_id, zona_nombre, pct: .cobro.pct, cobrado: .cobro.cobrado, esperado: .cobro.esperado}]
}
