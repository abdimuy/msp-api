# Runbook de integración de P2 (visitas) a main

Complementa la Tarea 24 de `docs/superpowers/plans/2026-10-16-visitas-p2-compromisos.md`.
Los pasos 1 y 2 son **obligatorios** en la lista de cierre de P2. Fecha: 2026-10-18.

## 1. Orden de integración a main

Primero entra desempeño (`feat/desempeno-pulido-2`) y después visitas. La alternativa
es que la guardia de aislamiento tome como base un main que ya tenga desempeño.

Motivo (LEÍDO y MEDIDO el 2026-10-18, dev): `guardia-aislamiento --rango main...feat/desempeno-pulido-2`
rechaza `internal/desempeno/domain/cobro.go` (commit `0a429d8`, E-INF-019). Una rama que
mezcle desempeño y visitas no pasa el hook.

Consecuencia: la Tarea 13 (integración con `ColumnaDe`) se hace **después** de que
desempeño esté en main, nunca antes ni tocando `internal/desempeno` desde la rama de visitas.

## 2. `.gitattributes` para `testdata/compromisos`

En el **mismo PR del dueño** que integra P2 a main, en **los dos repos** (msp-api y msp-app-kt):

- en `.gitattributes`, la línea:
  `testdata/compromisos/** -text`
- en `scripts/guardia-aislamiento.lista`, la línea:
  `@permitir .gitattributes # testdata/compromisos -text, autorizado por el dueño 2026-10-18`

Motivo: la guardia lee la lista de la **base** (main), no de la rama, así que la enmienda
no se puede hacer desde la rama (`scripts/guardia-aislamiento.sh:63-90`). Riesgo hasta entonces:
bajo, porque nadie trabaja en Windows. Sin esa línea, un checkout que convierta fines de línea
cambia los bytes de los casos compartidos y rompe `VERSION` (el hash se calcula sobre bytes crudos).

### Parche de prueba

`docs/superpowers/plans/anexos/gitattributes-compromisos-test.patch` agrega
`TestCasosCompromisos_GitNoTocaFinesDeLinea` a
`internal/visitas/domain/casos_compromisos_test.go`. Solo trae esa prueba (los imports
`os`, `filepath`, `strings` y `require` ya existen en el archivo); **no** trae la línea de
`.gitattributes` ni la de la lista.

Cómo aplicarlo, en el PR del dueño y después de agregar la línea de `.gitattributes`:

```
git apply docs/superpowers/plans/anexos/gitattributes-compromisos-test.patch
go test ./internal/visitas/domain -run GitNoTocaFinesDeLinea
```

Aplicarlo antes de agregar la línea deja la prueba en rojo: es la intención.

Qué verifica: lee `.gitattributes` y exige las líneas exactas `testdata/estado-cuenta/** -text`
(control positivo) y `testdata/compromisos/** -text`. **No** ejecuta `git check-attr`; la
verificación del resultado efectivo (`text: unset`) es un paso manual del PR:

```
git check-attr text -- internal/visitas/domain/testdata/compromisos/<archivo>
# esperado: text: unset
```

(Ajustar la ruta a donde estén los casos en cada repo.)

## Pendiente

Visto en la Tarea 24 del plan P2, solo enumerado (no completado aquí):

- Step 1: suites completas en los tres repos, `bash scripts/casos-compromisos.sh verificar` (mismo `VERSION` en msp-api y msp-app-kt) y `npm test` en el escritorio.
- Step 2: compuerta "después" con agente independiente: rojo al revertir cada arreglo, enumeración con control positivo de consumidores (`MSP_VISITAS`, `Visit` en Room, `visita_zona`, `ColumnaDe`) y lo no verificado dicho en voz alta.
- Step 3: runbook de los pasos 4-8 (spec §11) en `docs/evidencia/visitas.md` `## Runbook P2`: snapshot; migraciones `000066` y `000067` a mano fuera de horario; relleno en tandas con `ATORADAS` tras cada una y vigilancia del sync de pagos (alerta §12-4); binario con `VISITAS_COMPROMISOS_ENABLED=false`; verificación "digest = conteo Q8 por zona"; bandera en `true`; APK canario con `config/visitas_compromisos.bajada = true` (lo crea el dueño); 7 días con cero diferencias antes de la flota.
- Restricción de orden: el APK con cursor par en la flota antes de cualquier subida del epoch `visitas`.
- Step 4: commit `docs(evidencia): compuerta después y runbook de P2`.
- Sin definir: dónde vive este runbook frente a `docs/evidencia/visitas.md` (el plan lo pide allá; este archivo solo cubre los pasos 1 y 2).
