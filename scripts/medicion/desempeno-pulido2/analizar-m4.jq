# Recomputa a mano pct y falta de UN usuario (M4, E-INF-022) con lo que
# bajó m4-desglose.sh, y lo compara contra lo que el servidor reporta.
#
# Uso, desde el directorio de la medición, una vez por uid (Patricio y control):
#   jq -n -f analizar-m4.jq --arg uid "$U" \
#      --slurpfile r "m4_rutas_$U.json" --slurpfile t m4_tablero.json
#
# Fórmulas (LEÍDO): pct = Σ aporte de las ventas que aplican / n que aplican × 100
# (internal/rutas/domain/desglose.go:48-65); cobrado = Σ abono_semana de TODAS
# las ventas, esperado = Σ parcialidad de las que aplican, falta =
# max(0, esperado − cobrado) (internal/desempeno/domain/cobro.go:22-31).
# La tabla por venta lleva folio, no nombre de cliente.
def n: tonumber;
def r2: . * 100 | round / 100;
def casi(a; b): ((a - b) | fabs) < 0.011;

($r[0]) as $d
| ([$t[0].usuarios[] | select(.uid == $uid)][0]) as $fila
| ($d.items) as $vs
| ([$vs[] | select(.aplica_ponderado)]) as $ap
| ([$ap[] | .aporte | n] | add // 0) as $num
| ($ap | length) as $den
| (if $den > 0 then ($num / $den * 100) else null end) as $pct
| ([$ap[] | .parcialidad | n] | add // 0) as $esperado
| ([$vs[] | .abono_semana | n] | add // 0) as $cobrado
| ([0, $esperado - $cobrado] | max) as $falta
| {
  uid: $uid,
  zona_id: $d.zona_id,
  fecha_inicio_semana: $d.fecha_inicio_semana,
  tablero_generado_at: $t[0].generado_at,
  ventas: ($vs | length),
  ventas_que_aplican: $den,
  a_mano: {pct: (if $pct == null then null else ($pct | r2) end), esperado: ($esperado | r2),
           cobrado: ($cobrado | r2), falta: ($falta | r2), numerador_aporte: $num},
  rutas_resumen: $d.resumen,
  tablero_cobro: $fila.cobro,
  cuadra: {
    pct_rutas: (if $pct == null then $d.resumen.pct_ponderado == null else casi($pct; $d.resumen.pct_ponderado | n) end),
    pct_tablero: (if $pct == null then $fila.cobro.pct == null else casi($pct; ($fila.cobro.pct // "NaN") | n) end),
    esperado_tablero: casi($esperado; $fila.cobro.esperado | n),
    cobrado_tablero: casi($cobrado; $fila.cobro.cobrado | n),
    falta_tablero: casi($falta; $fila.cobro.falta | n),
    # Identidad: falta = max(0, faltante en las que aplican − sobrepago en las
    # que aplican − cobrado en las que no aplican). Si no cuadra, el desglose
    # por venta no explica la cifra y no se concluye nada.
    identidad_falta: casi($falta; [0, ([$ap[] | select((.abono_semana | n) < (.parcialidad | n)) | (.parcialidad | n) - (.abono_semana | n)] | add // 0)
        - ([$ap[] | select((.abono_semana | n) > (.parcialidad | n)) | (.abono_semana | n) - (.parcialidad | n)] | add // 0)
        - ([$vs[] | select(.aplica_ponderado | not) | .abono_semana | n] | add // 0)] | max)
  },
  # Piezas que explican pct < 100 con falta 0: sobrepago en unas ventas que
  # tapa en pesos lo que otras no pagaron, sin subir el promedio de aportes
  # (el aporte de una venta se topa en vencidas + 1).
  piezas: {
    aplican_sin_abono: ([$ap[] | select((.abono_semana | n) == 0)] | length),
    aplican_abono_menor_a_parcialidad: ([$ap[] | select((.abono_semana | n) > 0 and (.abono_semana | n) < (.parcialidad | n))] | length),
    aplican_sobrepago: ([$ap[] | select((.abono_semana | n) > (.parcialidad | n))] | length),
    pesos_sobrepago: ([$ap[] | select((.abono_semana | n) > (.parcialidad | n)) | (.abono_semana | n) - (.parcialidad | n)] | add // 0 | r2),
    pesos_faltantes_en_aplican: ([$ap[] | select((.abono_semana | n) < (.parcialidad | n)) | (.parcialidad | n) - (.abono_semana | n)] | add // 0 | r2),
    cobrado_de_ventas_que_no_aplican: ([$vs[] | select(.aplica_ponderado | not) | .abono_semana | n] | add // 0 | r2)
  },
  hipotesis_sobrepago_tapa_falta: ($pct != null and $pct < 100 and $falta == 0),
  por_venta: [$vs[] | {folio, venta_id, parcialidad, abono_semana, vencidas, aporte, aplica_ponderado}]
}
