# Runbook de integración de P2 (visitas) a main

Complementa la Tarea 24 de `docs/superpowers/plans/2026-10-16-visitas-p2-compromisos.md`.
Los pasos 1 y 2 son **obligatorios** en la lista de cierre de P2. Fecha: 2026-10-18.

## 1. Orden de integración a main

Tres pasos, en este orden:

1. **Excepción del dueño para desempeño.** Un PR del dueño agrega a
   `scripts/guardia-aislamiento.lista` en main la línea
   `@permitir internal/desempeno/domain/cobro.go # E-INF-019, aprobado por el dueño <fecha>, PR desempeño`.
2. **Desempeño** (`feat/desempeno-pulido-2`) entra a main.
3. **Visitas** entra a main.

Motivo (MEDIDO el 2026-10-18, dev, por el revisor independiente):
`guardia-aislamiento --rango main...feat/desempeno-pulido-2` veda
`internal/desempeno/domain/cobro.go` (commit `0a429d8`, E-INF-019). Desempeño
**tampoco** pasa la guardia por entrar primero: necesita su propio `@permitir`
en la base, y la guardia lee la lista de la base, no de la rama
(`scripts/guardia-aislamiento.sh:63-90`). Una rama que mezcle desempeño y
visitas tampoco pasa.

Consecuencia: la Tarea 13 (integración con `ColumnaDe`) se hace **después** de que
desempeño esté en main, nunca antes ni tocando `internal/desempeno` desde la rama de visitas.

## 2. `.gitattributes` para los casos de compromisos

### Rutas, por repo

| Repo | Línea de `.gitattributes` | Caso real para `check-attr` |
|---|---|---|
| msp-api | `testdata/compromisos/** -text` | `testdata/compromisos/021-empate-mismo-segundo.json` |
| msp-app-kt | `core/common/src/test/resources/compromisos/** -text` | `core/common/src/test/resources/compromisos/021-empate-mismo-segundo.json` (la copia llega con la Tarea 17) |

La ruta de msp-api se verificó con `git ls-files testdata/compromisos` el
2026-10-18 (los casos están en la raíz, `testdata/compromisos/`, no dentro de
`internal/visitas/domain`). En msp-app-kt, al 2026-10-18 ningún worktree local
tiene aún esa carpeta en `git ls-files`: la ruta es la del plan y del comentario
de `casos_compromisos_test.go`.

### Dos PRs del dueño, en cada repo

`.gitattributes` y su `@permitir` **no** pueden ir en el mismo PR (MEDIDO el
2026-10-18 por el revisor: la guardia sale 1 y veda `.gitattributes` y la
lista). La guardia lee la lista de la **base** y la lista misma está protegida
con `@base` (`scripts/guardia-aislamiento.lista:23`), así que una enmienda que
llega en el mismo PR todavía no rige.

1. **Primer PR**, solo con la línea en `scripts/guardia-aislamiento.lista`:
   `@permitir .gitattributes # testdata/compromisos -text, autorizado por el dueño <fecha>`
2. **Segundo PR**, ya con esa línea en main: el cambio de `.gitattributes`
   (la línea de la tabla) y el parche de prueba de abajo.

Alternativa, **no recomendada**: que el dueño fusione el cambio de
`.gitattributes` por fuera de la guardia. Funciona, pero deja un cambio de
atributos (que puede esconder un diff) sin pasar por el mecanismo que existe
para eso.

Riesgo hasta entonces: bajo, porque nadie trabaja en Windows. Sin esa línea, un
checkout que convierta fines de línea cambia los bytes de los casos compartidos
y rompe `VERSION` (el hash se calcula sobre bytes crudos).

### Parche de prueba

`docs/superpowers/plans/anexos/gitattributes-compromisos-test.patch` agrega
`TestCasosCompromisos_GitNoTocaFinesDeLinea` a
`internal/visitas/domain/casos_compromisos_test.go` (y el import `os/exec`).
**No** trae la línea de `.gitattributes` ni la de la lista.

Qué verifica: corre `git check-attr text --` sobre casos reales y exige
`text: unset` en cada uno; antes exige que cada ruta exista. Control positivo:
`testdata/estado-cuenta/001-ejemplo-contrato-no-estaba-marca-ambas.json`, que
ya tiene `-text`. No lee `.gitattributes`: una línea posterior como
`testdata/** text` anula la nuestra y leer el archivo no lo detecta.

Medido el 2026-10-18 en dev, en una copia desechable (`git worktree add --detach`
sobre esta rama, ya borrada), con el parche aplicado:

- sin la línea: ROJO (`text: unspecified` en los casos de compromisos; el
  control positivo pasa);
- con `testdata/compromisos/** -text`: verde;
- con además `testdata/** text` al final: ROJO (`text: set` en los tres,
  control incluido).

Cómo aplicarlo, en el segundo PR del dueño:

```
git apply docs/superpowers/plans/anexos/gitattributes-compromisos-test.patch
go test ./internal/visitas/domain -run GitNoTocaFinesDeLinea
git check-attr text -- testdata/compromisos/021-empate-mismo-segundo.json
# esperado: testdata/compromisos/021-empate-mismo-segundo.json: text: unset
```

Aplicarlo antes de agregar la línea deja la prueba en rojo: es la intención.
En msp-app-kt la prueba equivalente es de la Tarea 17 y usa la ruta de la tabla.

## 3. Relleno de `UPDATED_AT` repetido (obligatorio, E-VIS-060)

Entre el paso 4 (migración y relleno) y el paso 5 (binario P2) el binario P1
puede seguir vivo e insertar filas con `UPDATED_AT` NULL; `predicadoZona` las
excluye de sync, digest, ids, by-ids y agenda (MEDIDO 2026-10-18, FB 5.0.3).

- **Paso obligatorio:** repetir `scripts/visitas-relleno-updated-at.sh`
  **después del paso 5 y ANTES del paso 7**.
- Si el relleno corre después de que algún teléfono ya tenga cursor, hay que
  **subir el epoch `visitas`**: las filas rellenadas quedan con
  `UPDATED_AT = FECHA`, por debajo del cursor, y solo el inventario las ve.

## Pendiente

Visto en la Tarea 24 del plan P2, solo enumerado (no completado aquí):

- Step 1: suites completas en los tres repos, `bash scripts/casos-compromisos.sh verificar` (mismo `VERSION` en msp-api y msp-app-kt) y `npm test` en el escritorio.
- Step 2: compuerta "después" con agente independiente: rojo al revertir cada arreglo, enumeración con control positivo de consumidores (`MSP_VISITAS`, `Visit` en Room, `visita_zona`, `ColumnaDe`) y lo no verificado dicho en voz alta.
- Step 3: runbook de los pasos 4-8 (spec §11) en `docs/evidencia/visitas.md` `## Runbook P2`: snapshot; migraciones `000066` y `000067` a mano fuera de horario; relleno en tandas con `ATORADAS` tras cada una y vigilancia del sync de pagos (alerta §12-4); binario con `VISITAS_COMPROMISOS_ENABLED=false`; verificación "digest = conteo Q8 por zona"; bandera en `true`; APK canario con `config/visitas_compromisos.bajada = true` (lo crea el dueño); 7 días con cero diferencias antes de la flota.
- Restricción de orden: el APK con cursor par en la flota antes de cualquier subida del epoch `visitas`.
- Step 4: commit `docs(evidencia): compuerta después y runbook de P2`.
- Sin definir: dónde vive este runbook frente a `docs/evidencia/visitas.md` (el plan lo pide allá; este archivo solo cubre los pasos 1 y 2).
