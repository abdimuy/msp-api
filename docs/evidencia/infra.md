# Evidencia — infraestructura y entorno

Registro de hechos y su prueba sobre el entorno: la máquina de desarrollo, el
build, las herramientas de prueba y el servidor de producción. Son las trampas
que hacen que un verde no signifique nada, o que un comando parezca haber
corrido cuando no corrió.

El diseño y las reglas viven en
[`../registro-de-evidencia.md`](../registro-de-evidencia.md).

## Los cuatro niveles

| Nivel | Qué significa | Qué tiene que enseñar |
|---|---|---|
| **MEDIDO** | Se ejecutó y hay salida | La salida, el comando o la consulta, la fecha, **dónde** (dev / producción / prueba) y un **control positivo** |
| **LEÍDO** | Está escrito en el código | `archivo:línea`. No se ejecutó |
| **INFERIDO** | Se deduce de lo leído | De qué se deduce, y **qué lo volvería MEDIDO** |
| **SUPUESTO** | Nadie lo revisó | Nada. Es una creencia, y se marca como tal |

Aquí la regla dura de dinero no aplica directamente, pero sí su corolario, y es
el que cobra factura: **una ausencia no es un hallazgo** hasta enseñar el
control positivo que demuestre que la búsqueda o la prueba habría encontrado el
caso. Casi todo lo de este archivo existe porque alguien confió en un verde.

## Cómo se cita desde el código

El identificador (`E-INF-003`) se cita desde el comentario que explica por qué
una prueba está configurada de una forma rara, o desde el mensaje del commit:

```kotlin
@GraphicsMode(GraphicsMode.Mode.NATIVE) // sin esto las métricas son basura: E-INF-003
```

Los números son correlativos y **nunca se reutilizan ni se renumeran**. Lo
refutado **no se borra**: cambia de estado a REFUTADA y se queda.

**Siguiente identificador libre: `E-INF-034`.** (Hasta E-INF-033 están tomados o
mencionados en alguna rama; verificado con `git grep` en todas las ramas el 2026-10-27.)

---

### E-INF-030 · La bandeja de intentos fallidos guarda el código y el detalle reales aunque la respuesta 5xx sea genérica; si nadie los entrega, la fila sale idéntica a antes

- **Nivel:** MEDIDO (pruebas de unidad, sin Firebird, 2026-10-20) · **Estado:** VIGENTE
- **Problema:** desde E-VIS-110 visitas responde un 5xx con el mensaje
  genérico ("ocurrió un error interno"). `CaptureMiddleware` saca
  `ERROR_CODE`/`ERROR_MESSAGE` del **cuerpo** de la respuesta
  (`parseProblemJSON`, LEÍDO `failedintent.go`, medido por la compuerta
  "antes"), así que la fila de `MSP_FAILED_INTENTS` perdía el mensaje real
  (p. ej. `visita_escritura_reintentos_agotados`). Pérdida rechazada.
- **Arreglo:** `failedintent.SetErrorDetail(ctx, code, message)`
  (`internal/platform/failedintent/detalle_error.go`). `handle` planta un
  portador mutable en el contexto (uno solo aunque haya dos instancias
  anidadas) y `buildIntent`/`buildMultipartIntent` lo prefieren, campo por
  campo, sobre el cuerpo (`errorFields`). Código que no es token ASCII se
  ignora; código >80 se recorta; mensaje >1000 bytes se recorta sin partir
  runas. Visitas lo llena en `errorPublico` **sólo para 5xx**: el código real y
  `mensaje del apperror (causa: <clase>)`, donde la clase es "plazo agotado",
  "petición cancelada" o el tipo Go del error más interno — **nunca el texto
  de la causa**, que puede citar valores de la fila (nombres). Un error no
  apperror queda `internal_error` / `error no tipificado (causa: <tipo>)`. El
  cuerpo HTTP no cambia.
- **Golden pagos y ventas (MEDIDO):** `TestFailedIntentGolden_EINF030_Pagos`
  y `_Ventas` reproducen las 26 líneas del golden "antes" (main `2fdc4b2`,
  13 casos por módulo: 2xx, 401, 403, 422, 409, 500, 503, error crudo, envuelto,
  Huma JSON, `X-Internal-Replay`). Las líneas emitidas con el cambio, comparadas
  con `cmp` contra el golden: idénticas byte por byte.
- **Rojo al revertir (MEDIDO):** M-a, portador vacío pisa el cuerpo → golden
  pagos y ventas ROJOS. M-b, `buildIntent` vuelve a `parseProblemJSON` → 4/6
  pruebas `TestSetErrorDetail_EINF030_*` y 4/4 subcasos de visitas ROJOS (golden
  verde, como debe). M-c, visitas no llena el portador → 4/4 subcasos ROJOS.
  M-d, cada instancia planta su portador → `InstanciasAnidadasCompartenPortador`
  ROJA. M-e, la causa va con su texto → ROJA por el nombre en la fila.
  Restaurado; `git diff` limpio contra lo commiteado.
- **Consumidores enumerados (`grep -rn SetErrorDetail`, `errorPublico`):**
  `SetErrorDetail` sólo lo llama `visitashttp.errorPublico`; éste lo usan
  `mapAppError` (rutas Huma de visitas) y `obtenerImagenVisita` (chi, GET: no
  se captura). Pagos y ventas no lo llaman.
- **Lo que NO se midió:** el INSERT en Firebird del `ERROR_MESSAGE` nuevo
  (columna BLOB UTF8; LEÍDO migración 000031, no medido); producción; que la
  pantalla del escritorio muestre el detalle; la dedup (`UPDATE` de una fila
  pendiente) con el detalle nuevo (LEÍDO `firebird/store.go`, no medido).
- **Caduca si:** otro módulo empieza a llamar `SetErrorDetail` (su golden
  debe regrabarse), o cambia la forma en que `parseProblemJSON` lee el cuerpo.

---

### E-INF-001 · `timeout` no existe en macOS

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-23, Mac del desarrollador (Darwin 25.2.0), zsh y bash
- **Cómo y salida:**

  ```
  $ which timeout
  timeout not found

  $ timeout 2 echo hola
  zsh: command not found: timeout
  exit=127

  $ bash -c 'timeout 2 echo hola; echo exit=$?'
  bash: timeout: command not found
  exit=127
  ```

- **Consecuencia:** cualquier comando envuelto en `timeout ...` **no se ejecuta**.
  El comando de adentro nunca corre, y lo que se lee después es el efecto de que
  no corriera, no su resultado.
- **CORRECCIÓN a la versión que circulaba:** se venía diciendo que *"sale 0 sin
  ejecutar"*. **Eso no se reprodujo:** el shell devuelve **127**, no 0. La parte
  peligrosa de la afirmación —el comando no corre— sí es cierta; la parte del
  código de salida, no. Si alguien construyó una tubería asumiendo que el 0
  ocultaba el fallo, el supuesto era otro.
- **Alternativa:** `gtimeout` (coreutils de Homebrew) si está instalado, o
  correr el comando en segundo plano y vigilarlo.
- **Caduca si:** se instalan las coreutils de GNU en el `PATH` por defecto

### E-INF-002 · `testDebugUnitTest` no graba ni verifica goldens de Roborazzi

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-22, `msp-app-kt`
- **Procedencia:** nota de memoria del proyecto
  (`reference_roborazzi_verde_no_prueba_nada`). **La salida cruda no está en el
  árbol.**
- **Qué dice:** `captureRoboImage` es un **no-op sin `-P`**. Correr
  `:modulo:testDebugUnitTest` y verlo verde **no compara ni una imagen**. Las
  tareas reales son `recordRoborazziDebug` (graba los PNG) y
  `verifyRoborazziDebug` (compara contra lo grabado).
- **La trampa de encima:** `verify` corre contra lo que `record` acabó de
  escribir, así que **encadenar los dos también da verde siempre**. Un golden
  regenerado y "verificado" no dice si la pantalla quedó bien; dice que el
  archivo coincide consigo mismo.
- **La revisión de verdad es el `git diff` de los PNG** — abrirlos y mirarlos.
  Cuando un agente reporte "goldens verdes", la pregunta correcta es **qué vio en
  las imágenes**, no si la tarea pasó.
- **Corroboración LEÍDO (2026-09-23):** `msp-app-kt/INTEGRACION.md:216-217` y
  `:233-235` listan `verifyRoborazziDebug` como tarea **aparte** de
  `testDebugUnitTest` dentro de la compuerta pre-push, lo que confirma que son
  dos cosas distintas.
- **Caduca si:** se cablea la verificación de goldens dentro de
  `testDebugUnitTest`

### E-INF-003 · Sin `@GraphicsMode(NATIVE)` las métricas de fuente de Robolectric son basura

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **Dónde:**
  `msp-app-kt/core/designsystem/src/test/kotlin/.../component/MoneyNoTruncationTest.kt:68-74`,
  literal: *"verificado en debug que sin Robolectric Native Graphics las métricas
  de fuente son basura (un `TextLayoutResult` de ~14×35px para un string que mide
  cientos de px reales) — este test necesita medidas de layout REALES"*.
- **Consecuencia:** una aserción sobre ancho, alto o truncación de texto puede
  dar **verde contra código roto** si el test no activa RNG. El modo legacy basta
  para semántica (`MspStatusChipTest` y compañía) y no para medidas.
- **PRECISIÓN sobre la cifra:** la versión que circulaba hablaba de *"8 dp
  reportados"*. **Esa cifra no aparece en este archivo** y pertenece a otra
  trampa distinta, la de `boundsInRoot` (E-INF-004). Lo que este código documenta
  es `~14×35 px`. Se registran separadas a propósito: son dos mecanismos, y
  confundirlos lleva a poner `@GraphicsMode` donde el problema era el recorte, o
  al revés.
- **Nivel, con honestidad:** esto es un **comentario de código** que reporta una
  medición ajena. Es LEÍDO, no MEDIDO. **Qué lo volvería MEDIDO:** quitar
  `@GraphicsMode(NATIVE)` de ese test y enseñar el `TextLayoutResult` que sale.
- **Caduca si:** Robolectric cambia el comportamiento del modo legacy

### E-INF-004 · `boundsInRoot` viene recortado por los padres, así que un nodo fuera del viewport "cabe"

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-22, `msp-app-kt`
- **Procedencia:** nota de memoria del proyecto
  (`reference_roborazzi_verde_no_prueba_nada`). **La salida cruda no está en el
  árbol.**
- **El mecanismo:** un nodo **completamente** fuera del viewport devuelve
  `Rect.Zero`, y una aserción del tipo
  `left >= pantalla.left && right <= pantalla.right` **la cumple un rectángulo
  vacío sin esfuerzo**. Perverso: *el chip que menos se veía era el que más fácil
  pasaba*. Uno parcialmente fuera reportaba **8 px de sus 214** y también
  "cabía". Y `assertTextContains` lee la semántica, que trae el texto completo
  aunque no se pinte un solo píxel.
- **La forma honesta de medirlo:** comparar `boundsInRoot` (recortado) **contra
  `size`** (sin recortar). Si no coinciden, el nodo está cortado.
- **Corolario del degradado de orilla:** uno que va de `Transparent` a
  `colors.surface` **sobre** `colors.surface` pinta **cero píxeles** donde no cae
  un glifo debajo. Se diagnostica leyendo la luminancia del PNG, no mirándolo.
- **Y al revés:** un fallo de toque bajo Robolectric no es defecto de producción
  hasta reproducirlo en el aparato. Un `clip(RoundedCornerShape)` con esquinas
  desiguales mata el hit-test de los descendientes **sin gráficos nativos** —
  condición que Robolectric cumple y un teléfono no.
- **Caduca si:** cambia la semántica de `boundsInRoot` en Compose

### E-INF-005 · `run.bat` trunca `api.log` en cada arranque

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-23
- **Dónde:** `docs/ops/pendientes-2026-09-11.md:33-34` (*"El log los tiene, pero
  `run.bat` trunca `api.log` en cada arranque"*) y
  `docs/ops/despliegue-pagos-perdidos-2026-09-02.md:105`, que por eso incluye el
  paso *"respaldar el log ANTES de reiniciar: run.bat lo TRUNCA en cada
  arranque"*, con el `copy /Y` de la línea 108.
- **El mecanismo:** el arranque es
  `msp-api.exe serve > C:\msp-api\api.log 2>&1` — la redirección `>` trunca.
  (La forma se ve en `docs/deploy-test-server-runbook.md:134` para el servidor de
  prueba.)
- **Consecuencia:** reiniciar el servicio para investigar un incidente **destruye
  la evidencia del incidente**. El respaldo del log va antes del reinicio,
  siempre.
- **Límite de esta lectura:** `run.bat` **no está en el repositorio** — vive en
  el servidor Windows. Lo verificado es lo que dicen los runbooks, no el archivo.
  **Qué lo volvería MEDIDO:** un `type C:\msp-api\run.bat` por SSH.
- **Caduca si:** se cambia `>` por `>>` o se mete el arranque en `nssm`

### E-INF-006 · KSP truena con módulos en paralelo

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-22, `msp-app-kt`
- **Procedencia:** nota de memoria del proyecto
  (`reference_gradle_ksp_paralelo_y_goldens`). **La salida cruda no está en el
  árbol.**
- **Qué dice:** KSP falla con `Wrong plugin option format: null` cuando dos
  módulos corren a la vez (`kspDebugUnitTestKotlin`). **Siempre `--no-parallel`,
  un módulo a la vez.** Reintentar basta para que pase.
- **Corroboración parcial LEÍDO (2026-09-23):** `msp-app-kt/gradle.properties:13`
  tiene `org.gradle.parallel=true` **comentado**. *Honestamente:* esa línea viene
  comentada desde la plantilla de Android Studio y **no trae ninguna nota que la
  ligue a KSP**, así que corrobora el estado (el paralelo está apagado) y **no**
  la causa.
- **Dos trampas hermanas de la misma nota:**
  - **El worktree compartido pega.** Con varios agentes encima, el árbol se rompe
    a ratos por ediciones en vuelo de otro agente. **Un rojo puede no ser tuyo:**
    verificar antes de investigar.
  - **Un verde cacheado no prueba nada.** Usar `--rerun-tasks` y **contar las
    pruebas reportadas en el XML** antes de confiar en un resultado.
- **Caduca si:** sube la versión de KSP o del plugin de Kotlin

### E-INF-007 · `config/db_debug.blockDangerousQueries` está en `true`, no en `false`

- **Nivel:** LEÍDO (el código) + MEDIDO por sus efectos (la corrida del
  2026-09-24) · **Estado:** VIGENTE (es una **corrección a una nota de entorno**)
- **Leído / medido:** 2026-09-24, `msp-app-kt`, rama `feat/notas-visibles`
  (`d88dfb8c`)
- **Qué se venía diciendo:** que el depurador remoto del Room tenía
  `blockDangerousQueries` en **`false`** —es decir, que aceptaría escrituras—.
  **No es así.**
- **Dónde está escrito:**
  - `app/.../core/debug/models/DebugConfig.kt:11` —
    `val blockDangerousQueries: Boolean = true` (valor por omisión del modelo);
  - `DebugConfig.kt:20` — al leer el documento de Firestore,
    `blockDangerousQueries = map["blockDangerousQueries"] as? Boolean ?: true`.
    **El `?: true` es lo que manda:** si la clave falta en `config/db_debug`, o
    viene con otro tipo, **el bloqueo se queda encendido**. Para apagarlo hay que
    escribir `false` explícitamente y del tipo correcto.
  - `app/.../core/debug/DebugCommandExecutor.kt:91` —
    `if (config.blockDangerousQueries && isDangerousQuery(query))` es quien lo
    aplica, antes de `executeRawQuery` (`:99`).
- **Corroboración de campo:** la lectura del 2026-09-24 (E-APP-029 y siguientes,
  `app-android.md`) se hizo **sólo con `SELECT`**, que es lo único que ese
  camino admite con el bloqueo puesto. Ninguna consulta de escritura se intentó,
  así que **no hay control positivo de que el bloqueo rechace** — lo que hay es
  que la ruta permitida funcionó. **Qué lo volvería MEDIDO del todo:** mandar un
  `UPDATE` de prueba y enseñar el rechazo.
- **Por qué importa, en las dos direcciones:** creerlo en `false` invita a
  planear una corrección de datos por el depurador que **va a rebotar**; y
  creerlo en `false` cuando está en `true` también hace pensar que el aparato
  está más expuesto de lo que está. El estado real es el conservador.
- **Caduca si:** alguien escribe `blockDangerousQueries: false` en
  `config/db_debug`, o cambia el `?: true` de `DebugConfig.kt:20`

### E-INF-008 · El truncamiento del depurador remoto es SILENCIOSO: se calcula y se tira

- **Nivel:** LEÍDO · **Estado:** VIGENTE
- **Leído:** 2026-09-24, `msp-app-kt`, rama `feat/notas-visibles` (`d88dfb8c`)
- **El corte existe y está bien hecho:**
  `app/.../core/debug/DebugCommandExecutor.kt:145` —
  `while (cursor.moveToNext() && rowCount < maxRows)`, con
  `maxRows = config.maxQueryRows` (`:99`), cuyo valor por omisión es **1000**
  (`DebugConfig.kt:10` y `:19`).
- **Y la señal del corte se calcula:** `DebugCommandExecutor.kt:163-164` —
  `val totalRows = if (cursor.moveToLast()) cursor.position + 1 else 0` y
  `val truncated = totalRows > maxRows`; las dos viajan en el
  `QueryResult` (`:170-171`), que las declara en `:211-212`.
- **Y ahí se pierde. La cita exacta es `DebugCommandExecutor.kt:56-66`**, donde
  el `QueryResult` se convierte en el `DebugResult` que va a Firestore:

  ```kotlin
  DebugResult(
      commandId = command.id,
      status = if (result.success) CommandStatus.SUCCESS else CommandStatus.ERROR,
      columnNames = result.columnNames,
      data = result.data,
      rowCount = result.data?.size,
      ...
  )
  ```

  **`result.truncated` y `result.totalRows` no se pasan.** No es que `toMap()`
  los omita: **`DebugResult` no tiene esos campos** (`DebugResult.kt:9-19`), así
  que `toMap()` (`:21-34`) no tiene nada que copiar. La pérdida ocurre **una
  capa antes** de donde se venía señalando.
- **Y `rowCount` remata el engaño:** es `result.data?.size`, o sea **el tamaño
  de lo que sobrevivió al corte**. Un resultado cortado en 1000 reporta
  `rowCount = 1000` y **se lee igual que un resultado completo de 1000 filas**.
- **Consecuencia operativa, y es la que cuesta dinero:** una consulta de censo
  —"cuántos pagos hay", "cuántas condonaciones tiene este cargo"— puede volver
  cortada y **nunca anunciarlo**. Una ausencia leída sobre un resultado cortado
  es una ausencia falsa, que es exactamente lo que el corolario de
  `registro-de-evidencia.md` §4.1 prohíbe dar por hallazgo.
- **La defensa que funciona, y hay que usarla siempre:** un **canario** —mandar
  `COUNT(*)` en la misma tanda y cruzarlo contra el `rowCount` del resultado—.
  Es lo que hizo la lectura del 2026-09-24 (`COUNT(*) = 24` contra
  `rowCount = 24`, **E-APP-029** en `app-android.md`), y sin él esa medición no
  valdría nada.
- **Caduca si:** `DebugResult` gana `truncated`/`totalRows` y
  `DebugCommandExecutor.kt:56-66` los pasa, o desaparece `maxQueryRows`

### E-INF-009 · Una prueba que lee la constante que debería fijar NO puede fallar

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24, `msp-app-kt`, módulo nuevo `:core:geo`
- **Qué pasó.** La prueba que debía fijar el radio de agrupación de 30 m estaba
  escrita así:

  ```kotlin
  medicion(desplazado(PUERTA, AgrupadorDeLugares.RADIO_DE_AGRUPACION_M - 1))  // "29 m"
  medicion(desplazado(PUERTA, AgrupadorDeLugares.RADIO_DE_AGRUPACION_M + 1))  // "31 m"
  ```

  Se mutó la constante de `30.0` a `60.0` para comprobar el rojo. **La suite
  pasó**: 36 casos, 0 fallos, `BUILD SUCCESSFUL`. La prueba medía 59 y 61 metros
  contra un radio de 60 y seguía cumpliéndose.
- **El mecanismo:** una aserción escrita **en términos del valor que verifica**
  es una tautología. Se mueve junto con el código y por construcción nunca lo
  contradice. Es la versión sutil del golden regenerado que se compara consigo
  mismo (E-INF-002): el archivo coincide con el archivo, la prueba coincide con
  la constante.
- **El arreglo, y el control:** distancias **literales** (29.0 y 31.0). Con la
  constante todavía en `60.0`, la suite dio `36 tests completed, 1 failed` y el
  XML nombró `el radio corta en treinta metros, ni mas ni menos`. Restaurada a
  `30.0`: 36 casos, 0 fallos, y `diff -r` contra el respaldo **vacío** — sin
  restos de la mutación.
- **Corroboración por contraste (control positivo del método):** las otras dos
  reglas del módulo sí estaban escritas con literales y sí se cayeron al
  mutarlas. Quitar `!it.esCompartido && !it.esSoloDeTransferencias` de
  `LugaresDelCliente` puso **3 rojas**; bajar `MINIMO_PARA_EL_CIRCULO` de 5 a 2
  puso **2 rojas**. O sea: el problema no era la suite, era esa prueba.
- **Consecuencia, y por qué se registra:** el repo ya exige *"cada arreglo con
  una prueba que se ponga ROJA al revertirlo, compruébelo de verdad"*
  (`msp-app-kt/CLAUDE.md` §2). Este caso añade **cuál** es la forma de fallar
  que no se ve: la prueba existe, tiene buen nombre, cubre la línea, entra en la
  cobertura — y no puede fallar. **Una prueba que importa una constante del
  código bajo prueba hay que mirarla dos veces.**
- **Nota de honestidad sobre esta misma corrida:** en el primer intento de la
  mutación el build salió `FAILED` sin que ningún XML registrara fallos. No se
  reprodujo en las dos corridas siguientes (las dos `BUILD SUCCESSFUL` con la
  constante mutada), así que **la causa quedó sin probar** y lo que vale es el
  resultado reproducible: con la prueba tautológica, mutar la constante no la
  rompe.
- **Caduca si:** se agrega un linter o una regla de detekt que prohíba importar
  constantes de producción en las aserciones que las fijan

### E-INF-010 · Una prueba que depende de archivos escritos por otra prueba de la misma corrida valida la corrida anterior

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24, `msp-app-kt`, módulo nuevo `:feature:ubicacion`
- **Qué se escribió.** Para fijar un defecto que los goldens acababan de
  destapar (ver **E-INF-011**), se escribió una prueba que comparaba el **SHA-1
  de dos PNG**:

  ```kotlin
  assertNotEquals(
      "la hoja no distingue un punto compartido de un lugar de puras transferencias",
      File(carpeta, "ubicacion_compartido_light.png").sha1(),
      File(carpeta, "ubicacion_transferencias_light.png").sha1()
  )
  ```

  Los PNG los produce **otra clase de prueba del mismo módulo**
  (`LaHojaDiceLoQueSabeTest`, vía `recordRoborazziDebug`).
- **Los dos comportamientos, los dos medidos en la misma sesión:**
  - Con los goldens **ya en disco** de una corrida previa: **verde**. Pero lo que
    validaba eran **las imágenes viejas**, no las que esa corrida acababa de
    producir.
  - Tras `rm src/test/screenshots/*.png` y regrabar en la misma invocación de
    Gradle: **`28 tests completed, 2 failed`**, con
    `java.lang.AssertionError: no hay goldens grabados` y
    `java.lang.AssertionError: falta ubicacion_compartido_light.png`. La prueba
    del hash corrió **antes** de que la de captura escribiera los archivos.
- **El mecanismo:** **JUnit no garantiza el orden entre clases de prueba**, así
  que una prueba que lee un artefacto producido por otra de la misma corrida
  tiene dos finales, y **los dos son malos**: si gana la carrera, falla por
  archivos ausentes; si la pierde —o si quedaron restos de antes— pasa validando
  el estado **anterior**. El verde no dice nada del código que se acaba de
  cambiar.
- **Por qué cuenta como falso verde y no como test flaky:** un flaky falla a
  veces sin motivo. Éste **pasa a veces sin mirar lo que dice mirar**, que es
  peor, porque nadie investiga un verde.
- **La forma correcta, y es la que quedó:** montar la pieza y **leer lo que
  pinta** (`createComposeRule` + `onNodeWithText`), en vez de comparar
  subproductos en disco. Determinista, sin archivos, sin orden. Verificada por
  mutación: revertir el arreglo del defecto pone **3 rojas** que lo nombran.
- **Alcance:** aplica a cualquier prueba que lea un artefacto de `build/` o de
  `src/test/screenshots/` que produzca otra prueba. **No** aplica a los goldens
  de Roborazzi en sí, cuyo `verify` es una tarea de Gradle aparte con dependencia
  declarada — ése tiene su propia trampa distinta, **E-INF-002**.
- **Guardada por:** — (se retiró la prueba frágil; la lección vive aquí y en el
  KDoc de `LaHojaDiceLasDosCuentasTest`)
- **Caduca si:** el módulo declara un orden explícito entre esas pruebas y una
  dependencia de tarea real entre producir y comparar

### E-INF-011 · El productor probado no prueba al consumidor: quince pruebas verdes sobre una función a medio cablear

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24, `msp-app-kt`, `:feature:ubicacion`
- **La regla de negocio.** Decisión cerrada del dueño: un punto de cobro
  compartido por muchos clientes **no se nombra** ("la tienda", "la casa del
  cobrador" son conclusiones que la app no puede sostener). En su lugar la hoja
  enseña **las dos cuentas**: *"Aquí cobran 30 cobradores a 381 clientes"*.
- **Lo que había:** quince pruebas verdes, entre ellas una que afirmaba
  exactamente esa frase sobre `LugarEnElMapa.detalle` — el **productor** del
  texto.
- **Lo que NO había:** una sola prueba de que la **hoja** lo pintara. Y no lo
  pintaba: `HojaDeLosLugares` sólo mostraba `puerta.detalle`, y en un punto
  compartido no hay puerta (ese es el punto), así que caía en el aviso genérico
  *"Sin punto propio medido"* y **los dos números no aparecían en ninguna
  parte** salvo el globo del marcador, detrás de un toque que el cobrador no
  tiene por qué adivinar.
- **Consecuencia:** la decisión aprobada estaba **construida a medias**, con
  **quince pruebas de dominio y nueve goldens en verde** sobre ella.
- **Qué lo cazó, y no fue un aserto:** dos goldens salieron **idénticos byte a
  byte** (`4ab8daed…` para `ubicacion_compartido_light.png` y
  `ubicacion_transferencias_light.png`). Dos estados que deben decir cosas
  distintas produciendo el mismo píxel. **Mirar cada imagen por separado no lo
  habría delatado**: las dos se veían perfectamente razonables.
- **La lección, que es la que hay que recordar:** **una prueba que verifica que
  el dato EXISTE no dice nada sobre si LLEGA A LOS OJOS DE ALGUIEN.** Probar el
  productor —la función que arma la cadena, el mapper, el use case— deja
  descubierto todo el tramo entre él y el pixel. Cuando una regla de negocio se
  expresa como *"el usuario ve X"*, la prueba tiene que **montar la pantalla y
  leer X**, no comprobar que alguien sabe calcular X.
- **Por qué es el peor de los cuatro falsos verdes de esta semana:** las otras
  tres variantes (**E-INF-002** golden comparado consigo mismo, **E-INF-009**
  prueba que lee la constante que fija, **E-INF-010** prueba que valida la
  corrida anterior) **se ven raras al leerlas**. Ésta se ve impecable: nombre
  correcto, aserto sobre el string exacto de la regla, cubre la línea, entra en
  la cobertura. Lo único que le falta es el consumidor, y eso no se nota leyendo
  la prueba — se nota comparando dos imágenes.

**Nota hermana, misma enfermedad desde otro ángulo: la prueba que repite la
suposición del código.**

En la misma pasada, el texto salía como *"Aquí cobra 30 cobradores a 381
clientes"* — sin concordancia. Estaba **verde**, porque la prueba afirmaba
`assertEquals("Aquí cobra 30 cobradores a 381 clientes", …)`: quien escribió el
código y quien escribió el aserto cometieron **el mismo error, copiado**. El
aserto no fijaba la propiedad (*el verbo concuerda con el número*), sino que
repetía la salida observada.

Se encontró **mirando el PNG**. El arreglo trae una prueba que fija la propiedad
en los dos extremos (singular con un cobrador, plural con varios) en vez de
clavar una cadena.

**Nota 2 — la misma enfermedad con el consumidor siendo una COMPUERTA.**

El 2026-09-24 se reportó *"el árbol está verde"* tras verificar los módulos
propios (`:core:geo`, `:feature:ubicacion`) y las pruebas de navegación. El hook
de pre-commit corre otra cosa: `ktlintCheck` **en la raíz** y
`testDevlocalDebugUnitTest` **en la raíz** — 1,723 pruebas. Ahí había **cinco
rojas**, una de ellas propia (un control tocable de 75 px contra el mínimo de
100 del repo). El commit de otro agente quedó bloqueado, con 98 archivos
esperando.

El error no fue no correr las pruebas: fue **correr las que yo elegí en vez de
las que cobran**. Verificar al productor —mis módulos— y no al consumidor —la
compuerta real—. Desde entonces la comprobación es leer `.git/hooks/pre-commit`
y ejecutar sus pasos tal cual.

**Nota 3 — una regla escrita que ninguna prueba cobra es una regla que no
existe.**

El KDoc de `MSP_SOFT_EDGE_FADE` documentaba haber **abandonado** el criterio
blando (el saldo arriba del *punto opaco*, el 44 % de la banda) por uno duro (el
saldo arriba de donde la banda **empieza**), y explicaba por qué: con el blando,
un golden mostraba el `$3,550` gris y desenfocado.

**Las tres afirmaciones de `ElDineroNoSeMeteBajoLaBarraTest` seguían midiendo
contra el punto opaco.** Medido:

```
saldo.bottom = 568.0     banda.top = 568.0     puntoOpaco = 645.44
```

**77 dp de holgura falsa.** Con `FONDO_NORMAL` subido a **120 dp** —muy por
encima del presupuesto `M + fade ≤ 162`— las tres seguían **verdes**. La regla
dura estaba escrita en la documentación y **no la cobraba nadie**.

Es la variante más cara de todas las de esta familia, porque el KDoc **da
confianza**: quien lo lee cree que la propiedad está garantizada, y lo que está
garantizado es otra cosa más floja. Guardada ahora por
`ElDineroNoSeMeteBajoLaBarraTest::el SALDO TOTAL queda arriba de donde la banda
EMPIEZA`, que se pone roja con **un solo dp** de más.

- **Guardada por:**
  `msp-app-kt/feature/ubicacion/src/test/.../ui/LaHojaDiceLasDosCuentasTest.kt`
  (monta la hoja con `createComposeRule` y lee el texto; revertir el arreglo
  pone **3 rojas**) y
  `.../domain/RotulosTest.kt::el verbo concuerda con el numero de cobradores`.
- **Caduca si:** — (es una lección de método; no caduca con una versión)

### E-INF-012 · Un contador de píxeles sobre goldens da una respuesta limpia y falsa en tema oscuro

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-09-24, `msp-app-kt`, goldens de `:feature:pagos`
- **Qué se quería medir:** si al bajar `FONDO_NORMAL` de 118 a 82 dp la calle del
  fondo del detalle de cliente quedaba cortada. Se escribió un contador sobre el
  PNG: recorrer las filas de arriba y quedarse con las que tienen **píxeles
  oscuros** (`< 120` de luminancia), o sea "tinta".
- **Lo que devolvió:**

  ```
  light_1_0   antes= 17.5dp   ahora=  4.0dp   -> CORTADA
  dark_1_0    antes= 70.0dp   ahora= 70.0dp   -> ok        <-- FALSO
  light_2_0   antes= 16.5dp   ahora= 16.5dp   -> ok
  ```

  La conclusión que se leía sola: *"sólo afecta al tema claro"*. **Es falsa.** Al
  abrir `pagos_cliente_dark_1_0.png` la calle estaba **igual de partida** que en
  claro.
- **El mecanismo:** en tema oscuro **el fondo es oscuro y la tinta es clara**. El
  criterio `< 120` no contaba glifos: contaba **el fondo**, así que toda fila
  daba positivo y el "bloque de texto" medía 70 dp — el alto de la franja
  entera— idéntico antes y después. Una métrica que mide lo contrario de lo que
  cree devuelve un número **estable**, y la estabilidad se lee como ausencia de
  cambio.
- **Lo que lo cazó:** abrir el PNG. Nada más.
- **El arreglo, para quien vuelva a escribir uno:** el criterio de "tinta"
  **depende del tema**. `< 120` en claro, `> 140` en oscuro. Con eso, las cuatro
  escalas dieron lo mismo que la versión commiteada (17.5 / 17.5 / 16.5 / 16.5) y
  el número volvió a significar algo.
- **Por qué se registra, y no como anécdota:** contar píxeles sobre un golden es
  la forma **correcta** de convertir "se ve cortado" en un número, y se va a
  volver a hacer. El riesgo no es que falle ruidosamente: es que devuelva una
  cifra redonda y plausible. **Un contador de píxeles se valida contra un caso
  donde se sabe la respuesta antes de creerle** — aquí habría bastado correrlo
  sobre el golden commiteado en oscuro y notar que 70 dp no es el alto de una
  línea de texto.
- **Parentesco:** es la familia de `E-INF-011` desde el otro lado. Allá una regla
  cierta no tenía quien la cobrara; aquí **la medición sí existe y miente**.
- **Guardada por:** — (es una lección de método sobre análisis de imágenes; no
  hay prueba automática que la fije)
- **Caduca si:** los goldens dejan de tener variante oscura, o se adopta una
  utilidad compartida de análisis que resuelva el umbral por tema

---

### E-INF-013 · Ninguna sentencia sin `WithStatementTimeout` corre con el tope corto

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-10-14 ~23:14 hora de México (2026-10-15 05:14 UTC), **dev**
  (`mueblera-firebird`, imagen `jacobalberty/firebird:v4.0`), rama
  `perf/desempeno-robustez`. **No medido en producción (Firebird 5.0).**
- **Contexto.** El driver ignora la cancelación del contexto a propósito (la
  cancelación envenenaba el pool), así que un 503 a los 30 s dejaba la
  sentencia corriendo en Firebird (se midió un 503 de 78 s en producción).
  `firebird.WithStatementTimeout(ctx, d)` lo arregla con `SET STATEMENT
  TIMEOUT d` **por sesión**: `nakagami/firebirdsql v0.9.19` manda el tope por
  sentencia del protocolo 16 fijo en 0 (`wireprotocol.go:1163-1166`,
  `1193-1196`, LEÍDO). Ser por sesión es justo el riesgo: que una sentencia de
  **otro módulo** (el sync de teléfonos, una escritura de cobranza) herede los
  25 s del tablero. Esta entrada es la evidencia de que no pasa.
- **Afirmación:** una sentencia emitida sin la opción corre con el tope del
  proceso (`FB_STATEMENT_TIMEOUT`), y lo que el mecanismo hace en la sesión no
  altera ni cursores abiertos ni la transacción en curso.
- **Mediciones** (`internal/platform/firebird/statement_timeout_e_inf_013_integration_test.go`
  y `statement_timeout_integration_test.go`; `go test -count=1 -run
  'TestE_INF_013|TestWithStatementTimeout_Firebird' -v ./internal/platform/firebird/`
  con `.env` de dev):
  1. **Un `ExecContext` sin la opción restaura, visto desde otra conexión.**
     Conexión fija `c1` (attachment 44474); tras una lectura con tope de 2 s,
     otra conexión lee `MON$ATTACHMENTS.MON$STATEMENT_TIMEOUT` de ese
     attachment: **2000 ms** (control positivo: la consulta sí ve el tope
     corto). Tras `c1.ExecContext(EXECUTE BLOCK AS BEGIN END)` sin opción:
     **600000 ms** = el tope del proceso.
  2. **Restaurar no alarga un cursor abierto con 2 s.** En una transacción, un
     cursor abierto con tope de 2 s; en la misma transacción, un `ExecContext`
     sin opción (manda `SET ... 600`) con el cursor abierto. El cursor **murió
     a los 4.48 s** con *"operation was cancelled / Attachment level timeout
     expired"*: el tope que vale es el de cuando se **ejecutó**. Los 2.48 s de
     más son, INFERIDO, el lote de filas que el driver ya tenía en memoria
     (la prueba duerme 5 ms por fila) antes del siguiente `op_fetch`; lo
     volvería MEDIDO registrar en qué fila llega el error.
  3. **Un SET posterior no acota un cursor ya abierto.** Cursor abierto con el
     tope del proceso; en la misma transacción una lectura con tope de 2 s
     (sesión en 2 s); el primer cursor siguió leyendo **5.0 s sin error**. El
     bucle de lectura es el mismo que en la medición 2 sí vio el aborto
     (control positivo).
  4. **El SET dentro de una transacción de escritura no la cambia.**
     `CURRENT_TRANSACTION` antes / tras `SET 2` / tras `SET 600` =
     **13848027 / 13848027 / 13848027**, y una variable `USER_TRANSACTION`
     puesta antes del primer SET sigue ahí (no hubo commit). Control positivo:
     una transacción nueva da otro número y la variable vacía.
  5. **El tope vencido a mitad del fetch se mapea a `firebird_timeout`**
     (`firebird.MapError`, misma ruta que el aborto en ejecución), así que el
     cliente recibe 503 y no un 500 con texto del driver.
- **Defensas en el código** (`driverwrap.go`, `cancelProofConn`):
  `ResetSession` restaura el tope al sacar la conexión del pool (si falla:
  `ErrBadConn`, que `database/sql` reintenta con otra; nunca falla la sentencia
  de otro dentro de su transacción). `syncStatementTimeout` vuelve a restaurar
  antes de cada sentencia (segunda defensa). Un SET fallido deja la sesión en
  estado **desconocido** y la siguiente sentencia manda su SET sí o sí; si
  falla también, la conexión queda condenada (`IsValid`/`ResetSession`).
- **Trampas encontradas al medir:**
  - Las tablas `MON$` son una foto que vive hasta que **termina** la
    transacción, y la transacción implícita del driver sólo hace commit
    retaining: una lectura simple del pool devolvió una foto vieja (vio la
    sentencia abortada "todavía corriendo" y el tope sin restaurar). Toda
    lectura de `MON$` va en una transacción propia.
  - El driver se registra **una vez por proceso** con el primer `firebird.New`;
    en el binario de pruebas de `platform/firebird` lo gana a veces una prueba
    con `StatementTimeout` 0. Comparar contra el `cfg` propio dio un falso rojo
    (esperaba 600000, el proceso tenía 0). Las pruebas comparan contra
    `RegisteredDefaultStatementTimeout()`.
- **Guardada por:** `TestE_INF_013_*` (integración) y
  `TestStatementTimeout_E_INF_013_*` (unitarias). Mutaciones rojas: `ExecContext`
  que sólo revisa `broken` sin restaurar; `ResetSession` que no restaura;
  override fallido sin marcar desconocido; estado desconocido que no fuerza el
  SET; desconocido + SET fallido que no condena.
- **Caduca si:** el driver empieza a mandar el tope por sentencia del protocolo
  (entonces se usa ése y no hay estado de sesión), se cambia de driver, o
  producción mide distinto en Firebird 5.0 — lo que la volvería MEDIDA allá es
  correr estas mismas pruebas contra una copia con 5.0.

### E-INF-014 · El tablero de desempeño leído por lote da EXACTAMENTE lo mismo que zona por zona, con 6 sentencias en vez de 220

- **Nivel:** MEDIDO · **Estado:** VIGENTE
- **Medido:** 2026-10-14/15, base de **desarrollo** (`mueblera-firebird`, datos
  reales hasta feb-2026), reloj fijo 18-feb-2026 20:00 CDMX. Rama
  `perf/desempeno-lote`. **Ojo:** a mitad de la medición otro carril creó en la
  misma base `IDX_MSP_VISITAS_ZONA_FECHA`, `IDX_MSP_PAGOS_REC_IMPTE_ID` e
  `IDX_MSP_PAGOS_REC_DOCTO_IMPTE_ID`; las cifras de antes y después de abajo se
  tomaron una tras otra con esos índices ya presentes. Producción no se tocó.
- **Antes / después** (`TestMedirTablero`, 55 usuarios sintéticos en 44 zonas,
  semana de 6 días; binario de `873a81c` contra esta rama, 00:28–00:31):

  | | sentencias | tiempo por petición |
  |---|---|---|
  | `873a81c` (por zona, 4 filas en paralelo) | 220 (44 × 5) | 7.9 – 9.0 s |
  | por lote, 3 lecturas en paralelo | 6 | 1.6 – 1.9 s |
  | por lote, con UN usuario de semana de 30 días | 6 | 1.8 – 2.7 s |

  Por sentencia (44 zonas): aplicados 0.8 s, visitas 0.23 s, pendientes 0.01 s,
  universo 1.1 s, cobro de rutas ≈ 1.3 s. Las tres lecturas en serie suman
  3.1 s; a la vez (tres conexiones) 1.6 s — Firebird de dev **no** serializa.
- **Equivalencia** (`TestEquivalenciaDesempeno`): 48 zonas reales, 173
  usuarios (uid real de app, COBRADOR_ID compartido, inicios de hace 6 días,
  hace 2 días, HOY 10:00 —la consulta aparte de "hoy"—, hace 30 días, y tres
  sin configurar), 791 casos (tablero hoy y semana, jornada de hoy y de una
  fecha pasada, cuentas con y sin filtro, actividad paginada completa en los
  cinco órdenes y seis filtros): **2,927,700 líneas de JSON, 0 diferencias**
  contra el código anterior con el desempate de abajo. Rutas
  (`TestCobranzaRepo_VentasPorZonas_EquivaleZonaPorZona`): 192 consultas (48
  zonas × 4 inicios) × 2 cortes, 45,860 filas idénticas campo por campo, 23,172
  con abono en la ventana y 1,436 de ellas **saldadas** (la rama que sale de
  los pagos); `CobranzaDeUsuarios` = `CobranzaDeUsuario` =
  `DesglosePorUsuario` para 98 usuarios, 22,438 ventas.
- **Controles positivos:** quitar del universo las saldadas por fecha → el
  arnés falla (`VentasUniverso` 174 → 169); quitar el desempate → falla en 3
  casos; contar condonaciones en el abono de rutas → la equivalencia de rutas
  falla en la primera zona. Cada prueba unitaria nueva se puso roja con su
  mutación (truncado a 100 µs, hora de pared, tolerancia de grupo, regla
  saldo/abono, deduplicado).
- **Empates (hallazgo):** ninguna de las tres consultas de actividades tiene
  ORDER BY y la derivación resuelve empates por orden de entrada
  (`deriver.go` `masReciente`, visitas "la primera de la entrada"), así que
  quién "determina" una venta en un empate exacto dependía del plan. En la
  ventana de 30 días de dev: 1 grupo de 2 pagos de la misma venta a la misma
  hora, 52 grupos (104 visitas) del mismo cliente a la misma hora, 0
  pendientes. Desempate fijado: (hora, id), gana el id **menor en orden
  lexicográfico** del ID completo (`visita:<uuid>`, `pago:<n>`), el mismo
  criterio que ya usan `domain.OrdenarActividades` y el cursor de la
  actividad; no se hace numérico porque los ids de visitas y pendientes son
  UUID. **CORRECCIÓN (compuerta 2):** la versión anterior de esta entrada
  decía "una venta"; son **tres**. Contra la salida del código anterior **sin**
  desempate cambian `DeterminadoPor`, `UltimaActividadID` y
  `ultima_actividad.id` de las ventas 13914738, 14394018 y 14719574 (zona
  2990693) en `cuentas/equiv-a` (las 3), `equiv-b` (las 3) y `equiv-c` (1,
  por su inicio de hoy). Ningún caso de tablero, jornada ni actividad cambia;
  estado, etiqueta, segmento y hora de última actividad son iguales. En los
  tres casos son dos visitas **duplicadas**: mismo cliente, misma venta, mismo
  segundo, mismo cobrador (2991009), "No se encontraba", sin nota ni fotos
  (consultado en `MSP_VISITAS` el 2026-10-15); solo cambia cuál de los dos IDs
  se muestra.
- **Trampa medida:** un OR por zona en el WHERE (`(zona = ? AND fecha >= ?) OR
  …`) para no ensanchar la ventana hace que Firebird deje de usar el rango de
  fechas del índice: con un usuario de 30 días, aplicados 0.8 → 15.9 s y cobro
  de rutas 29 s. Con una rama `UNION ALL` por grupo de zonas (inicios a menos
  de 24 h entre sí) vuelve a 0.9 s.
- **Límite de 256 contextos (compuerta 2, MEDIDO en dev FB 4.0.2):** cada
  rama `UNION ALL` repite los contextos de su consulta; con 16 o más grupos de
  inicio los aplicados fallaban con `Too many Contexts of
  Relation/Procedure/Views. Maximum allowed is 256` y el tablero entero daba
  500. Arreglo: sentencias de a lo más `ramasPorSentencia` ramas (mitad del
  límite / contextos de la rama). Prueba con 48 grupos (un inicio por zona a
  25 h del anterior más un segundo inicio escalonado: 0, 5 h, 23:59, 24 h,
  24 h + 150 µs, 30 h, 47 h, 49 h, 3 d, 5 d 7 h): roja antes con ese error,
  verde después, 58,417 actividades, 23,538 cuentas y 23,409 filas de rutas
  idénticas a la lectura consulta por consulta. Tablero en el peor caso (55
  usuarios, cada uno con su inicio a 25 h del anterior): 22 sentencias,
  **6.0–10.3 s** (base compartida con otros carriles, de ahí el rango). Correr
  las sentencias de actividades a la vez se midió peor: 10.9–11.2 s.
- **Lo que NO se midió:** producción (índices distintos: dev tiene
  `IDX_MSP_PAGOS_RECIBIDOS_DOCTO_CC`, producción `IDX_PAGOS_REC_DOCTO_CC` e
  `IDX_MSP_PAGOS_DOCTO_CC_ID`; no se fijó ningún `PLAN`); la base sin los
  índices del otro carril (se crearon durante la medición); el tablero con
  usuarios reales de Firestore.
- **Guardada por:** `TestEquivalenciaDesempeno` (con `EQUIV_GRABAR` /
  `EQUIV_COMPARAR`, grabación fuera del repo), las dos pruebas de equivalencia
  de rutas, `lote_internal_test.go`, `cobranza_lote_internal_test.go` y
  `TestTablero_PorLoteUnaLecturaDeCadaTipoYMismoResultado`.
- **Caduca si:** cambian las consultas por zona de desempeño o
  `queryVentasPorZona` de rutas sin volver a correr el arnés.

### E-INF-015 · Con la migración 000065 las subconsultas `MIN(ID)` sobre `MSP_PAGOS_RECIBIDOS` navegan el índice compuesto y no la PK, con resultados idénticos

- **Nivel:** MEDIDO (dev) · INFERIDO (producción) · **Estado:** VIGENTE
- **Nota de numeración:** `E-INF-013` aparece reclamado a la vez en las ramas
  `perf/desempeno-lote` y `perf/desempeno-robustez`, y `E-INF-014` sería el
  siguiente de una de ellas; este registro toma `E-INF-015` para no chocar. Si
  al fusionar queda un hueco, el hueco se queda (los números no se reutilizan).
- **Medido:** 2026-10-15, base de dev (`mueblera-firebird`, Firebird **4.0.2**,
  `MON$PAGE_BUFFERS` = 2048 × 8 KB = 16 MB, `DefaultDbCachePages` sin fijar),
  después del respaldo `data/firebird-snapshots/antes_idx_desempeno_20261014.fbk`.
- **El defecto (antes de 000065):** `queryPagosAplicados`
  (`internal/desempeno/infra/desempenofb/actividades_repo.go`) y
  `pagoRecibidoDelAbono` (`internal/clientes/infra/clientesfb/queries.go`) se
  resolvían con `PLAN (PR2 ORDER PK_MSP_PAGOS_RECIBIDOS INDEX
  (IDX_MSP_PAGOS_RECIB_IMPTE))` y `PLAN (PR3 ORDER PK_MSP_PAGOS_RECIBIDOS INDEX
  (IDX_MSP_PAGOS_RECIBIDOS_DOCTO_CC))`: recorrer la PK en orden hasta el primer
  ID que pase el filtro, y entera cuando no hay ninguno.
- **Recalcular sólo las estadísticas NO lo arregla** (medido): con
  `IDX_MSP_PAGOS_RECIB_IMPTE` en 0.05 (antes 0.333) y el índice de
  `DOCTO_CC_ID` en 2.9e-6, el plan de `PR2`/`PR3` siguió en `ORDER
  PK_MSP_PAGOS_RECIBIDOS`. Sí arregla pendientes (abajo).
- **Después de 000065:** `PLAN (PR2 ORDER IDX_MSP_PAGOS_REC_IMPTE_ID)` y
  `PLAN (PR3 ORDER IDX_MSP_PAGOS_REC_DOCTO_IMPTE_ID)` — navegación acotada por
  el prefijo de igualdad, incluido `IMPTE_DOCTO_CC_ID IS NULL` como segundo
  segmento de `(DOCTO_CC_ID, IMPTE_DOCTO_CC_ID, ID)`. Visitas pasa a
  `V INDEX (IDX_MSP_VISITAS_ZONA_FECHA)`; pendientes, con estadísticas al día, a
  `PR INDEX (IDX_MSP_PAGOS_RECIBIDOS, IDX_MSP_PAGOS_REC_ESTADO)`.
- **Cifras, base quieta (sin otras sentencias activas), A/B intercalado; el
  "antes" es el mismo texto con el plan viejo forzado por `PLAN` en la
  subconsulta (los índices viejos siguen existiendo):**

  | Consulta (zona, ventana) | Filas | Antes: s / fetches / reads | Después: s / fetches / reads |
  |---|---|---|---|
  | aplicados 21552, 13–19 feb 2026 | 206 | 1.50–1.57 / 916,599 / 496,896 | 0.039–0.044 / 21,590 / 1,347 |
  | aplicados 21552, 92 días | 2,820 | 24.4 / 13,918,297 / 8,356,971 | 0.36–0.40 / 232,439 / 9,515 |
  | pendientes 21563, desde 20 nov 2025 | 0 | 0.53–0.55 / 952,220 / 4,841 | 0.010 / 4,189 / 372 |
  | visitas 21557, 92 días | 3,919 | 0.34–0.37 / 170,083 | 0.22–0.24 / 116,433 |
  | visitas 21552, 7 días | 205 | 0.027–0.028 / 13,117 | 0.018–0.020 / 8,746 |
  | detalle de pago (lote), 7 días | 210 | 0.52 / 313,361 / 174,392 | 0.011 / 6,640 / 490 |
  | detalle de pago (lote), 92 días | 2,909 | 8.39 / 4,804,536 / 2,962,466 | 0.093 / 62,015 / 4,935 |

  Lecturas de registro (`MON$RECORD_IDX_READS`) de `MSP_PAGOS_RECIBIDOS` en
  pendientes: 84,873 → 2. De `MSP_VISITAS` en visitas 92 días: 55,881 → 3,919.
- **Trampa de método encontrada al medir:** con otro agente corriendo 4–9
  consultas pesadas en paralelo contra la misma base, **los fetches no son
  estables** (aplicados 92 días, mismo plan nuevo: 232 mil en quieto, 1.5 y 2.2
  millones con carga; el plan viejo llegó a 86.9 millones y 719 s). Sólo valen
  las cifras de la tabla, tomadas con `MON$STATEMENTS` vacío. Y en el script
  de producción la zona NO puede ir como subconsulta dentro de cada consulta:
  esa subconsulta sola cuesta 5.35 millones de fetches en dev.
- **Control positivo de equivalencia:** salida `SET LIST` completa de cada
  consulta (con `ORDER BY` añadido sólo para comparar) **idéntica byte a byte**
  antes de 000065, después, y con el plan viejo forzado, en las siete
  consultas; `cmp` sí distingue dos salidas distintas. Las salidas no son
  triviales: aplicados 7 días trae 199 de 206 filas con captura ligada; 92
  días, 2,729 de 2,820; detalle 92 días, 2,730 de 2,909. Como en dev casi todas
  las capturas ligan por `DOCTO_CC_ID` (sólo 19 claves no nulas de
  `IMPTE_DOCTO_CC_ID`), cada rama se probó además sobre la tabla entera contra
  una agregación por recorrido natural (`PLAN (... NATURAL)`): `PR2`, 19 de 19
  claves iguales; `PR3`, 348,012 `DOCTO_CC_ID` con captura iguales y 19 sin
  captura de ese tipo (las que sólo tienen capturas con importe). Pendientes
  da 0 filas en dev; su control es la misma condición sin la zona: 2 filas
  iguales con el plan viejo forzado y con el nuevo.
- **Qué lo volvería MEDIDO en producción:** correr
  `scripts/medicion/desempeno-indices-produccion.sql` antes y después de
  aplicar 000065 (Firebird **5.0**, con otro optimizador y otra distribución de
  `IMPTE_DOCTO_CC_ID`) y ver en `P4a`/`P4b`/`P5` las líneas `PLAN (PR2 ORDER
  IDX_MSP_PAGOS_REC_IMPTE_ID)` y `PLAN (PR3 ORDER IDX_MSP_PAGOS_REC_DOCTO_IMPTE_ID)`.
- **Caduca si:** cambia la forma de las subconsultas (`MIN` → otra cosa), se
  borran o renombran los índices de 000065, o producción muestra otro plan


### E-INF-016 · En el escritorio el abono parcial cuenta en "pagados", no en "volver" (divergencia deliberada con el teléfono)

- **Nivel:** MEDIDO (dev) · **Estado:** VIGENTE SÓLO EN v2.1 — caduca al retiro de v2.1 (spec §6.3)
- **Por qué cambió de estado (2026-10-18):** se cumplió su "Caduca si: el
  teléfono adopta la misma regla". En contrato v2.2 la regla es la de
  **E-INF-018** (`ColumnaDe`, tres columnas, el parcial en `pagados`), igual en
  el teléfono (E-APP-070) y en el escritorio, así que en v2.2 ya no hay
  divergencia. Esta entrada sólo describe lo que sigue sirviendo `SegmentoDe`
  a los escritorios 1.26.0 (contrato v2.1), que se congela sin cambios (spec
  §3.1). Se vuelve histórica cuando se retire v2.1 (spec §6.3: 7 días seguidos
  sin peticiones v2.1, MEDIDO sobre el log de producción) y se borre
  `SegmentoDe`.
- **Decisión del dueño, 2026-10-15:** en la pantalla "Desempeño de cobradores"
  del escritorio, una cuenta con trato `parcial` (`EstadoAbonoParcial`) cae en
  el segmento `pagados`. Su trato, etiqueta ("Abonó parcial") y detalle no
  cambian. El teléfono **no** cambia: `SegmentoDeCobranza.kt` de msp-app-kt
  —la fuente que porta `internal/desempeno/domain/presentacion.go`— sigue
  mandando el parcial a "volver". Desde hoy `SegmentoDe` y
  `SegmentoDeCobranza.contiene` ya no son idénticos en ese único caso.
- **Caso que la originó:** Noé Cortero, R/25, semana del 2026-10-15.
  Y00002299 (parcialidad 150) pagó 200 → pagó; Y00002364 (parcialidad 250)
  pagó 200 y Y00001500 (parcialidad 150) pagó 100 → abono parcial, mostrados
  en "volver". Con la regla nueva: pagados = 3, volver = 0.
- **Única fuente de la regla (LEÍDO 2026-10-15, enumerado con `grep -rn` de
  `SegmentoDe(`, `SegmentoVolver`, `SegmentoPagados` y `TratoParcial` sobre
  todo el `.go` del repo):** `domain.SegmentoDe` (`presentacion.go`). Sus dos
  consumidores, `app/cuentas.go` (`Cuentas` → `contarSegmento`, conteos y
  filtro `segmento`) y `app/tablero.go` (`llenarCobertura` →
  `cobertura_por_segmento`), cuentan el segmento que devuelve, sin copia propia
  de la regla. `infra/desempenohttp` sólo copia los conteos al DTO;
  `infra/desempenofb` no conoce segmentos. Fuera de `internal/desempeno` no hay
  ningún consumidor.
- **Prueba roja/verde (MEDIDO 2026-10-15, unitaria):**
  `TestCuentasYTablero_E_INF_016_AbonoParcialCuentaComoPagados` (caso de Noé:
  conteos de cuentas, filtro `volver` vacío, `cobertura_por_segmento` del
  tablero) y la fila "abono parcial" de
  `TestPresentacion_TratoEtiquetaDetalleSegmento`. Con `presentacion.go`
  regresado a `564bd74`: rojas (`Volver:2, Pagados:1` en vez de
  `Volver:0, Pagados:3`); con el cambio, verdes. También se pusieron rojas
  `TestTablero_Hoy_CifrasDeJuan`, `TestCuentas_EstadoPorVentaYConteos` y
  `TestCuentas_FiltrosYOrden`, que afirmaban parcial → volver y se
  actualizaron.
- **Arnés de equivalencia (MEDIDO 2026-10-15, base de dev, reloj 18-feb-2026
  20:00 CDMX):** `TestEquivalenciaDesempeno` grabado con `564bd74` (791 casos,
  48 zonas, 173 usuarios) y comparado con el cambio: 280 casos distintos
  (tablero hoy y semana, 139 `cuentas/`, 139 `cuentas-sin-nada/`); 0 casos de
  jornada ni de actividad. Comparación estructural completa (no sólo la primera
  línea que muestra el arnés): las únicas rutas JSON que cambian son
  `Cuentas[].Segmento` (3,624 veces, **todas** `volver → pagados` y **todas**
  de cuentas con trato `parcial`), `Conteos.Volver/Pagados` y
  `Filas[].PorSegmento.Volver/Pagados`; en los 280 grupos de conteo, `Volver`
  baja exactamente lo que sube `Pagados`, y en los 159 casos `cuentas/` sin
  error la baja de `Volver` es igual al número de parciales. Tablero semana,
  suma de la flota: volver 5,811 → 2,187, pagados 13,347 → 16,971. Control
  positivo: el mismo arnés sí detecta la diferencia (falla con 280 casos), y
  ninguna cuenta parcial quedó fuera de `pagados`.
- **La referencia regrabada** quedó fuera del repo (contiene nombres de
  clientes de dev), como manda el arnés; quien vuelva a correr la equivalencia
  debe grabar con el código de este cambio en adelante.
- **Lo que NO se midió:** producción; el caso de Noé con sus datos reales (dev
  llega a feb-2026; el caso se reprodujo con sus montos en la prueba unitaria);
  el escritorio pintando el segmento nuevo; si algún otro cliente del API (el
  teléfono no consume estos endpoints, INFERIDO de que es pantalla de
  escritorio) lee `segmento`.
- **Caduca si:** el dueño revierte la decisión, o el teléfono adopta la misma
  regla (entonces deja de ser divergencia y el comentario de `SegmentoDe` debe
  decirlo).

### E-INF-018 · Tres columnas: misma lista en teléfono y escritorio

- **Nivel:** MEDIDO (dev) · producción no requerida (decisión del dueño 2026-10-17: es presentación, no mueve dinero) · **Estado:** VIGENTE
- **Qué se mide (spec `2026-10-15-desempeno-pulido-2` §7 M1):** en qué
  segmento v2.1 cae hoy cada cuenta, por par `trato|segmento`, y a qué columna
  D18 (`por_visitar` · `no_paga` · `pagados`) pasaría con la regla nueva.
- **Cómo:** `scripts/medicion/desempeno-pulido2/medir-produccion.sh` (sólo GET:
  `capturar.sh` + `analizar.jq`), campos `m1_*` de `analisis.json`.
- **Control positivo del procedimiento (MEDIDO 2026-10-16, dev):**
  `TestMedirPulido2_ScriptsDeProduccion`
  (`internal/desempeno/infra/desempenohttp/medicion_pulido2_test.go`) levanta un
  servidor HTTP con el cableado de producción de desempeño y rutas
  (repositorios Firebird reales; sólo el calendario de Firestore y el reloj son
  falsos: 55 usuarios sintéticos en 44 zonas, reloj 2026-02-19T02:00Z), corre
  los scripts tal cual los correrá el dueño y exige los controles. Resultado:
  14,648 cuentas (= Σ `conteos.total`, cuadra); por trato `pagado` 6,471,
  `parcial` 1,804, `sin_trabajar` 3,381, `escalar` 2,049, `nadie` 793,
  `regresas` 150; **`diferido` 0 y `cita` 0**. Pares: `parcial|pagados` 1,804
  (E-INF-016 vigente: el control aparece), `escalar|despues` 2,049,
  `nadie|volver` 793, `regresas|volver` 150, ninguna cuenta con segmento nulo.
  Proyección D18: `pagados` 8,275, `por_visitar` 6,373, `no_paga` **0**.
  Cambian de lugar: `despues → por_visitar` 2,049 (todas `escalar`),
  `volver → por_visitar` 943, `sin_visitar → por_visitar` 3,381.
- **Hallazgo que la medición de producción debe confirmar:** `no_paga` sale 0
  en dev y saldrá 0 en producción mientras el servidor no tenga fecha de
  promesa: `deriver.go:53-56` dice que `FechaPromesa`, `FechaCita` y `HoraCita`
  "siempre llegan nil" y ningún repositorio de `internal/desempeno/infra` las
  llena (LEÍDO, `grep -rn -i "promesa\|cita"` sobre `desempenofb` sin
  coincidencias en código no de prueba). El teléfono sí tiene esas fechas, así
  que una promesa futura cae en `no_paga` en el teléfono y en `por_visitar` en
  el escritorio. INFERIDO; lo vuelve MEDIDO el conteo `diferido` de producción
  (si es > 0, el análisis lo marca `REVISAR_FECHA`).
- **Producción:** **[SUSTITUIDO 2026-10-17 por decisión del dueño: es presentación, no mueve dinero; se sustituyó por la medición en dev]** pendiente; la corre el dueño (comando en la Tarea 1 del plan).
- **Compuerta antes:** **[SUSTITUIDO 2026-10-17 por decisión del dueño: es presentación, no mueve dinero; se sustituyó por la medición en dev]** pendiente (Tarea 3, agente independiente).
- **Límite conocido (decisión del dueño 2026-10-19, opción B):** la columna "No paga" queda oculta
  en el escritorio hasta P2 (sin fecha de promesa en el servidor sale vacía allí, ver el hallazgo de
  arriba). El
  servidor NO cambia: sigue clasificando y entregando `no_paga` igual que hoy.

- **Arnés de equivalencia, Tarea 14 (MEDIDO 2026-10-19, dev).** Arnés: `TestEquivalenciaDesempeno` / `TestEquivalenciaColumnasV22` (`internal/desempeno/infra/desempenofb/equivalencia_tablero_test.go`), reloj 18-feb-2026 20:00 CDMX, 48 zonas, 173 usuarios sintéticos, 791 casos; referencia grabada con `e1762f5` (la API en producción) en un worktree desechable y comparada con `06b78b7` (punta integrada de pulido 2) en la MISMA sesión contra la misma base dev, 2026-10-19 05:07–05:36 UTC; grabaciones fuera del repo (`~/Documents/msp-gestion/mediciones/2026-10-18-desempeno-t14/`, traen nombres de dev). Deriva de la base: la referencia regrabada al final (B) es idéntica a la primera (A), 0 de 791.
  - v2.1 de `06b78b7` contra `e1762f5`: **0 de 791 casos distintos** tras quitar sólo los campos que
    v2.1 no serializa (`camposV22`, contados: `Columna` 56,424 —una por venta—, `PorColumna`,
    `PromedioDiario`, `SemanaVencida`, `UltimoMovimiento` 346 c/u, `Hoy`/`Eje` 320, `Contrato` 638,
    `Columnas`/`Horario` 318) y `pct` con esperado 0 (E-INF-019). La referencia no trae ninguna de
    esas claves (la prueba lo exige). Control positivo: sin la proyección, **638** casos distintos
    (los 153 restantes son páginas de actividad y errores, que no tienen campos v2.2).
  - v2.2 contra v2.1, con el código actual (`TestEquivalenciaColumnasV22`): 36,187 ventas con mismos
    `Cuenta`, `Resultado`, `Trato`, `Etiqueta`, `Detalle`, `UltimaActividad`, `NumAtrasos` y `Nueva`;
    `Columna` igual a la tabla del spec escrita en la prueba (`columnaDeLaTabla`, sin `ColumnaDe`).
    Matriz segmento v2.1 → columna v2.2: `sin_visitar→por_visitar` 16,318, `pagados→pagados` 13,715,
    `despues→por_visitar` 4,080, `volver→por_visitar` 2,074; ninguna otra (`no_paga` 0, como en el
    hallazgo de arriba). Conteos por columna suman el total y `sin_nada` coincide con v2.1. Tablero
    hoy y semana: 158 filas no vencidas iguales en todo lo común salvo `PorHora` fuera de 7–19
    (semana: eje 7–21, 558 líneas con horas de más; hoy: eje 7–20, 0), `UltimoMovimiento` y
    `PromedioDiario` (144 filas en semana); `PorColumna` cumple las dos sumas.
  - Rojo al revertir (MEDIDO): `ColumnaDe` sin `TratoParcial` (regla v2.1) → roja (`equiv-a-12271
    venta 14047559: trato parcial`, esperado `pagados`, obtuvo `por_visitar`); control del plan,
    `TratoParcial` → `ColumnaPorVisitar` en la tabla de la prueba → roja en la misma venta. Restaurado,
    `git diff` limpio en el código de producción.
- **Compuerta después:** pendiente (la lanza el coordinador con un agente independiente).

### E-INF-019 · `pct` es null cuando no hay nada esperado

- **Nivel:** MEDIDO (dev) · producción no requerida (decisión del dueño 2026-10-17: es presentación, no mueve dinero) · **Estado:** VIGENTE
- **Qué se mide (spec §7 M2):** usuarios con `cobro.esperado = 0` y `pct` no
  nulo, de qué zonas son, y el control: ningún usuario con `esperado > 0`
  cambiaría si `pct` se vuelve null sólo con `esperado = 0`.
- **Cómo:** `medir-produccion.sh`, campos `m2_*` de `analisis.json`.
- **Dev (MEDIDO 2026-10-16, mismo arnés que E-INF-018):** 3 usuarios con
  `esperado = 0`: los 2 de la zona 23301 (MAYOREO, 174 cuentas de universo,
  169 ventas en rutas) con `pct = "0.00"`, y 1 de la zona 71190 (0 ventas) con
  `pct = null`. Control: 52 usuarios con `esperado > 0`, **0** de ellos con
  `pct` null. Por qué 23301 da "0.00": rutas promedia aportes de las ventas que
  aplican (`internal/rutas/domain/desglose.go:48-65`) y con parcialidad 0 el
  aporte es 0 (`internal/rutas/domain/aporte.go:76-78`); 71190 no tiene ventas
  que apliquen y rutas ya da null. Confirmado también por
  `TestMedirCobradoContraRutas` (fila de 23301: rutas `pct=0.00`).
- **Producción:** **[SUSTITUIDO 2026-10-17 por decisión del dueño: es presentación, no mueve dinero; se sustituyó por la medición en dev]** pendiente (¿sólo 23301?).
- **Compuerta antes:** sustituida por decisión del dueño 2026-10-17 (presentación, no dinero).
- **Prueba roja/verde (MEDIDO 2026-10-17, unitaria, dev):**
  `TestCalcularCobro_E_INF_019_SinEsperadoNoHayPct` roja sin el arreglo
  (`Expected nil, but got: &decimal.Decimal{...}` en cobro_test.go:50 y :65),
  verde con él; al revertir el `if` de `CalcularCobro` vuelve a ponerse roja.
  `go test -short ./internal/desempeno/...` verde.
- **Consumidores (LEÍDO, `grep -rn "CalcularCobro\|\.Pct\b" internal/desempeno`,
  control positivo: el grep encuentra los lectores de rutas en
  `rutashttp/cobranza_handlers.go:40,76`):** `app/tablero.go:249,272` (único
  llamador de `CalcularCobro`); `desempenohttp/mapper.go:164-166` ya maneja nil
  (`*string` → `pct: null`, `dto.go:165`); fixtures `testdata/tablero_*.json`
  ya traen `pct: null` y `"65.90"` (esperado > 0), sin cambio;
  `app/tablero_test.go:73` (esperado 300) sin cambio;
  `desempenofb/medicion_tablero_test.go:461` comparaba contra rutas y se
  ajusta: con esperado 0 espera `null`. Rutas y Cobranza semanal no cambian.

- **Arnés de equivalencia, Tarea 14 (MEDIDO 2026-10-19, dev, mismo arnés que E-INF-018).**
  Con `EQUIV_PCT_ESPERADO_CERO=1` v2.1 queda en 0 de 791 distintos; la normalización actuó en **6**
  objetos de la referencia y en 0 de la de ahora. Control positivo: sin ella, **2** casos distintos
  (`tablero/hoy` y `tablero/semana`), los dos sólo en `Pct` `"0"` → `null` de las 3 filas de la zona
  23301 (`equiv-a/b/c-23301`, `CoberturaTotal` 174): coincide con E-INF-019 en dev (sólo 23301 tiene
  esperado 0 con `pct` no nulo; las otras 22 filas con esperado 0 por periodo ya traían `null`).
- **Compuerta después (2026-10-19): APTO CON CAMBIOS.** Hueco medido por el revisor: como la
  normalización anula `Pct` en las DOS grabaciones, un `Pct` no nulo con esperado 0 en la grabación
  actual pasaba. Arreglo: `compararNormalizadas` exige 0 anulaciones en la grabación actual (en la
  anterior siguen permitidas, las 6 de 23301). Prueba sin base
  `TestCompararNormalizadas_PctNoNuloConEsperadoCeroEnDespuesFalla_E_INF_019`: roja antes del
  arreglo y al revertirlo (`Should NOT be empty`), verde con él; su control (actual `null`) pasa.
  Arnés completo contra `e1762f5` regrabada en la misma sesión (2026-10-19 06:05–06:08 UTC, dev):
  0 de 791 distintos, sin y con `EQUIV_ZONAS_EXCLUIDAS=23301`; 6 anulaciones en la anterior, 0 en la actual.

### E-INF-020 · Semana vencida (> 14 d) fuera del lote del tablero

- **Nivel:** MEDIDO (dev) · producción no requerida (decisión del dueño 2026-10-17: es presentación, no mueve dinero) · **Estado:** VIGENTE
- **Qué se mide (spec §7 M6):** cuántos usuarios configurados cumplen
  `ahora − inicio_semana > 14 × 24 h` y, de ellos, cuántos puntos de actividad
  propia tienen en los últimos 14 días (`lineas[].puntos` del tablero semana,
  que son sólo lo que ese usuario registró: `registradasPor`,
  `app/tablero.go`). **Si alguno tiene actividad propia, se detiene la Tarea
  12 y se reporta al dueño con el uid y el número de puntos.**
- **Cómo:** `medir-produccion.sh`, campos `m6_*` de `analisis.json`.
- **Corrección al procedimiento del plan (MEDIDO 2026-10-16):** el plan medía
  los días contra `fecha.txt` (hora de la máquina que corre el script). En dev
  eso da **55 de 55** vencidos (reloj del servidor en feb-2026); el análisis
  usa ahora `generado_at` del tablero, el mismo `ahora` de la respuesta (D19),
  y da 2. En producción la diferencia sería de segundos, pero el control de
  dev no habría distinguido nada con el procedimiento original.
- **Dev (MEDIDO 2026-10-16, mismo arnés):** 2 vencidos de 55: `med-00` (30 d,
  COBRADOR_ID sintético) con 0 puntos propios, y `med-01` (20 d, con el
  COBRADOR_ID real que más visitas registró en su zona en esos 14 días) con
  **649** puntos propios — control positivo: el contador sí ve actividad
  propia cuando la hay. 53 no vencidos.
- **Producción:** no requerida (decisión del dueño 2026-10-17: presentación, no mueve dinero).
- **Compuerta antes:** sustituida por esa misma decisión (basta la medición de dev). El caso
  que la compuerta vigilaba —vencidos CON actividad propia— existe en dev
  (`med-01`, 649 puntos), y por eso el cambio de la Tarea 12 NO descarta a esos usuarios: su
  fila sale vacía y marcada, y su actividad se consulta aparte (`ultimo_movimiento`).
- **Cambio (Tarea 12, 2026-10-17):** en v2.2 el usuario con `SemanaVencidaEn(ahora)`
  no entra a ninguna lectura del lote (`app/tablero.go`, `vencidaFueraDelLote`); su fila
  sale `configurado = true`, `semana_vencida = true`, sin líneas ni cobro. v2.1 no cambia
  (se sigue calculando completa, costo aceptado, spec §6.1).
- **Prueba roja/verde (MEDIDO 2026-10-17, unitaria, dev):**
  `TestTablero_V22_SemanaVencidaFueraDelLote_E_INF_020`,
  `TestTablero_V22_VencidoEnZonaCompartidaNoTocaAlVigente_E_INF_020` y
  `TestTablero_V22_BordeDe14Dias_E_INF_020`. Al hacer que `vencidaFueraDelLote` devuelva
  siempre `false` las tres se ponen rojas; restaurado, verdes.
- **Consumidores (LEÍDO, `grep -rn --include='*.go' -E 'SemanaVencida\b|SemanaVencidaEn|vencidaFueraDelLote' internal cmd`,
  excluidas las pruebas; control positivo: el mismo grep encuentra los 3 sitios de
  `domain/semana_vencida.go` que ya existían antes de la tarea):**
  `app/tablero.go` (los dos usos de la tarea: `semanasDelTablero` y `filaTablero`),
  `desempenohttp/mapper_v22.go:36` y `dto_v22.go:64` (sólo mapean el campo),
  `domain/semana_vencida.go:29` (`DiasNavegables`, no tocado **[SUPERADO 2026-10-19 por E-INF-020 /
  `8c59fa3`: la ficha de una semana vencida trae `dias_navegables = []`, ver "Decisión del dueño
  2026-10-19 (ficha sin días)" abajo]**). Jornada, Actividad y Cuentas de un
  usuario vencido NO cambian en esta tarea (otras tareas del plan).
- **Decisión del dueño 2026-10-19 (ficha sin días):** con semana vencida
  `GET /v2/desempeno/usuarios/{uid}?contrato=2.2` entrega `dias_navegables = []` (nunca null);
  sólo el aviso. Cambio en `domain/semana_vencida.go` (`DiasNavegables`), cuyo único consumidor
  de producción es `app/usuario.go:65` (LEÍDO 2026-10-18, `git grep -n -i 'DiasNavegables\|dias_navegables' -- '*.go'`;
  control positivo: el mismo grep encuentra la definición, `usuario.go:65` y el DTO/mapper v2.2).
  La ventana de 14 d de Actividad de un vencido NO usa esta función (`app/actividad.go:187` usa
  `DiasSemanaVencida`) y Jornada no valida el día contra ella: no cambian.
  **Prueba roja/verde (MEDIDO 2026-10-18, unitaria):** `TestDiasNavegables_E_INF_020`,
  `TestUsuario_V22_SemanaVencida_E_INF_020`, `TestUsuario_V22_DiasNavegablesBordeDe14Dias_E_INF_020`,
  `TestContratoV22_FichaSemanaVencidaSinDiasNavegables_E_INF_020` (golden
  `testdata/usuario_v22_semana_vencida.json`) y `TestContratoV22_CuentasSemanaVencida409_E_INF_020`;
  al restaurar la versión anterior de `semana_vencida.go` las cinco se ponen rojas; restaurado,
  verdes. El caso de 14 d exactos (no vencida, 15 días) pasa con y sin el cambio: es el control.

- **Arnés de equivalencia, Tarea 14 (MEDIDO 2026-10-19, dev, mismo arnés que E-INF-018).**
  Diferencias v2.2 enumeradas por `TestEquivalenciaColumnasV22`: 15 usuarios vencidos configurados
  (`equiv-d-*`, inicio hace 30 d): fila del tablero vacía y marcada sólo en v2.2 (hoy y semana) y
  Cuentas v2.2 = 409 `desempeno_semana_vencida` (v2.1 sirve sus cuentas); el 16.º (`equiv-d--9003`,
  zona −9003) es `sin_zona` en las dos. Ficha v2.2 de los 173: la fila es la del tablero v2.2 salvo
  `UltimoMovimiento` y el eje; `dias_navegables` del inicio a hoy y **`[]` (no null) en los 16
  vencidos**. Jornada 2.1 contra 2.2: 318 iguales salvo eje (2 con horas fuera de 7–19), 28 con el
  mismo error. Rojo al revertir (MEDIDO): `vencidaFueraDelLote` siempre `false` → roja
  (`hoy/equiv-d-71190` sin `SemanaVencida`); restaurado.
  Zonas excluidas (D20) con `EQUIV_ZONAS_EXCLUIDAS=23301` (conjunto fijo en el arnés: la tabla de dev
  está vacía y no se escribe): v2.1 queda en 0 de 791 tras quitar **6** filas del tablero (3 usuarios
  × 2 periodos) y pasar **13** casos por usuario de 23301 al 409 `desempeno_zona_excluida`. Control:
  la misma grabación sin esa normalización da **15** casos distintos (13 + 2 tableros).
- **Compuerta después:** pendiente (la lanza el coordinador).

### E-INF-021 · Cobrado sobre ventanas de varios días

- **Nivel:** MEDIDO (dev) · producción no requerida (decisión del dueño 2026-10-17: es presentación, no mueve dinero) · **Estado:** VIGENTE
- **Qué se mide (spec §7 M3, DA-4: sólo medir):** largo de ventana y
  `cobrado/esperado` por usuario; que el cobrado de desempeño es el de
  Cobranza semanal.
- **Dev, cobrado/esperado contra el largo de ventana (MEDIDO 2026-10-16):**
  semanas de 6 días: 50 usuarios con `esperado > 0`, máximo **93 %**; 20 días:
  **190 %**; 30 días: **290 %** (`cobrado` 199,280 contra `esperado` 68,600,
  `falta` 0, `pct` 149.44); 338 días (`MEDIR_DIAS_VIEJO=338`): **1,712 %**.
  `cobro.go:22-31` suma `AbonoSemana` de toda la ventana contra UNA
  parcialidad por venta. Un usuario de 6 días en la misma zona (R/14) que el de
  30 días sale con 65 %: la ventana larga no contamina a los demás.
- **El "330 % medido en dev" del spec no se reprodujo** con este procedimiento
  (30 d → 290 %, 338 d → 1,712 %). La memoria del proyecto lo atribuye a la
  auditoría de "55 usuarios × 338 d"; no hay comando guardado que lo produzca.
  El fenómeno queda MEDIDO; la cifra 330 % queda sin fuente.
- **Igualdad con rutas (MEDIDO 2026-10-16, dev):** `TestMedirCobradoContraRutas`
  (`internal/desempeno/infra/desempenofb/medicion_tablero_test.go`) compara, por
  usuario, el cobro del tablero (lectura por lote) con
  `rutas.CobranzaDeUsuario` (una zona a la vez, lo que sirve
  `/v2/rutas/usuarios/{uid}/cobranza`): **55 de 55** filas idénticas en
  `cobrado`, `esperado` y `pct`, con y sin `MEDIR_UNO_VIEJO=1`. Un arreglo sólo
  en desempeño divergiría de Cobranza semanal (D-API-1). Control: sin el
  usuario viejo ninguna fila pasa de 94 % (redondeado; `analizar.jq` trunca: 93 %).
- **Nota del reloj:** rutas usa `time.Now()` real
  (`internal/rutas/app/cobranza_usuarios.go:64,76`), no el reloj del servicio
  de desempeño; en dev el fin de ventana queda en octubre de 2026, sin datos
  después de febrero (INFERIDO de que las cifras coinciden con las del reloj
  fijo). En producción los dos relojes son el mismo.
- **Opciones del spec §7 M3, sin elegir:** esperado proporcional a las semanas
  de la ventana; cobrado limitado a 7 días; sólo rotular. **Decisión: dueño**,
  con las cifras de producción en la mano.
- **Producción:** **[SUSTITUIDO 2026-10-17 por decisión del dueño: es presentación, no mueve dinero; se sustituyó por la medición en dev]** pendiente (distribución de largo y de `cobrado/esperado`).

### E-INF-022 · % cobro y "por cobrar" de Patricio de la Luz (R/03)

- **Nivel:** MEDIDO (dev, el procedimiento) · producción no requerida (decisión del dueño 2026-10-17: es presentación, no mueve dinero) ·
  **Estado:** VIGENTE
- **Hipótesis (INFERIDA, spec §7 M4):** `pct` es el promedio de aportes por
  venta (`desglose.go:48-65`, aporte topado en vencidas + 1, `aporte.go:94`) y
  `falta` es `max(0, esperado − cobrado)` en pesos y agregado (`cobro.go:30`);
  un sobrepago en unas ventas tapa en pesos lo que otras no pagaron y lleva
  `falta` a 0 sin subir el promedio.
- **Cómo:** `medir-produccion.sh` con `UID_CONTROL` (Patricio se detecta solo:
  zona R/03 y "patricio" en el nombre) → `m4-desglose.sh` + `analizar-m4.jq`,
  que recomputa a mano `pct`, `esperado`, `cobrado` y `falta` por venta (folio,
  sin nombre de cliente) y exige que cuadren con rutas y con el tablero.
- **Dev (MEDIDO 2026-10-16, mismo arnés):** el recómputo cuadra al centavo
  en dos usuarios: zona R/03 (314 ventas, `pct` 54.09, `falta` 17,350) y zona
  21505 (328 ventas, `pct` 65.06, `falta` 21,755). El mecanismo se ve en dev
  sin llegar al extremo: en R/39 (`pct` 60.18) `cobrado/esperado` es 93.7 % y
  `falta` = 33,700 faltantes − 29,400 de sobrepago en 47 ventas = 4,300. En
  dev, a este reloj, **ninguna** fila tiene `pct < 100` con `falta = 0`
  (`m4_pct_bajo_falta_cero` vacío), así que la rama "hipótesis cierta" del
  análisis sólo se comprobó sobre un archivo de rutas modificado a mano.
- **Lo que NO se midió:** producción; el caso de Patricio. La hipótesis sigue
  INFERIDA hasta la corrida del dueño; si el control no cuadra, no se concluye
  nada.
- **Ningún cambio de código** sale de esta medición.

### E-INF-023 · Último movimiento (92 d) y tablero con la flota vencida

- **Nivel:** MEDIDO (dev) · producción no requerida (decisión del dueño 2026-10-17: presentación, no
  mueve dinero; la compuerta T3/M6 queda sustituida por la medición de dev) · **Estado:** VIGENTE
  · **[SUSTITUIDO 2026-10-18 por la decisión del coordinador, ver "Tablero a 7 días, ficha y lote"]
  Pendiente de decisión del dueño:** el criterio "±20 % de v2.1" NO se cumple (ver "Costo con
  etapas", 2026-10-18); ningún índice lo resuelve sin cambiar la consulta compartida (ver "Índice,
  re-evaluado"). · **Vigente:** el tablero mira 7 días; la ficha y el lote nuevo, 92 (contrato §8).
- **[REFUTADA 2026-10-18 por la segunda re-revisión independiente; sustituida por el diseño vigente de abajo] Qué cambia (Tarea 12, spec `2026-10-14-desempeno-contratos.md` §8):** `ultimo_movimiento` del
  tablero v2.2 = la actividad más reciente que el usuario registró en los últimos 92 días
  (`RangoMaximo`); `null` si no hay. Sale de la ventana ya leída cuando hay una propia (semana; en
  hoy, la de hoy y si no la de la semana) y, para el resto, de UNA llamada por lote a
  `MovimientosRepo.MovimientosRecientes` (`desempenofb/movimientos_repo.go`). Si el repositorio no
  la implementa el tablero falla con `ErrLoteIncompleto` (nunca degrada en silencio).
- **[SUSTITUIDO 2026-10-18 por "Etapas y filtro por registradores", abajo: la igualdad
  estructural se conserva, el costo de leer 92 días por zona no] DISEÑO (2026-10-18, decidido por el dueño tras la segunda re-revisión):**
  `ultimo_movimiento` sale de la MISMA consulta que Actividad, por construcción. Para quien no
  trae una propia en su ventana (vencidos y quien no hizo nada en su periodo) el servicio hace UNA
  lectura en lote de `ActividadesZona` sobre `[ahora − 92 d, ahora]` por zona distinta
  (`app/movimientos.go`) y toma el primer item atribuido (`Completar` + `RegistradaPor`) tras el
  orden de Actividad. Se eliminaron `MovimientosRepo`, `MovimientosRecientes`, el retroceso por
  capturas y el respaldo: no hay una segunda implementación de visibilidad, hora, id ni zona, así
  que la igualdad con Actividad es estructural y la propiedad solo la confirma.
  Motivo: la segunda re-revisión midió que el filtro por `CARGO_DOCTO_CC_ID` perdía las capturas
  con cargo NULL (87,938 de 87,938 en dev), que la prueba F tenía las capturas ajenas MÁS ANTIGUAS
  que la válida, y que quitar `OrdenarActividades` o cambiar `visibleDe` a "la primera" no ponía
  nada rojo.
- **Costo del diseño sin etapas (MEDIDO 2026-10-18, dev, reloj 18-feb-2026, 55 usuarios sintéticos
  sin actividad propia, servicio, tibio):**

  | Escenario | v2.1 | v2.2 | v2.2, 55 vencidos |
  |---|---|---|---|
  | zona más grande (1 zona) | 0.13–0.27 s | 0.62–0.89 s | 0.46–0.53 s |
  | 44 zonas (peor caso) | 2.3–2.9 s | **19–28 s** | 12–14 s |

  En la zona más grande la lectura de 92 días añade ~0.5 s. En el peor caso (55 usuarios en 44
  zonas distintas, ninguno con actividad propia) son 44 ventanas de 92 días: **8–10 veces v2.1**
  y mucho más que el diseño anterior (0.3 s). Mejora contra el tablero v2.1 con la flota vencida
  (67–72 s, 20.9 MB) pero NO cumple "dentro de ±20 % de v2.1". En producción el costo depende de
  cuántas zonas distintas tengan usuarios sin actividad propia en su ventana: INFERIDO, no medido.
- **Pruebas del diseño vigente, rojas al revertir (MEDIDO 2026-10-18):** el falso del repositorio
  devuelve en orden descendente, como el real (`fakeActividades.descendente`).
  `TestTablero_V22_UltimoMovimientoOrdenaComoActividad_E_INF_020`: sin `OrdenarActividades` roja;
  `ultimoDe` tomando la primera, roja (también `…UltimoMovimiento_E_INF_020`);
  `Desde` a 30 d, rojas 4; sin `RegistradaPor`, roja `…SeAtribuyePorUsuario…`; una ventana por
  usuario en vez de por zona, roja por la misma prueba (`lotes[1]` con 1 consulta). Integración
  (rollback) `TestUltimoMovimientoIgualAPrimeraActividad_E_INF_023`: igualdad con
  `svc.Actividad(uid)` y el id esperado de 8 casos sembrados (abono cancelado, otra zona, F con
  260 capturas ajenas MÁS RECIENTES que la válida, abono con fecha distinta a la captura, captura
  aplicada con cargo NULL más una invisible reciente); sin `RegistradaPor`, con la primera en
  lugar de la última, o sin ordenar, roja.
- **[REFUTADA 2026-10-18 por la segunda re-revisión independiente; sustituida por el diseño vigente de abajo] Diseño del repositorio, por la cifra (reescrito tras la revisión independiente, 2026-10-17):**
  - Versión 1: traía todas las filas de 92 días y se quedaba con la última de cada usuario:
    **1.5 s tibio y 56,979 filas** para 39 cobradores reales (MEDIDO).
  - Versión 2 (dos pasos con `IN (?,…)` de claves en el paso 1): 39 filas, **0.93 s frío / 1.09 s
    tibio** con 39 cobradores y 0.45 s con 5; el costo crecía con la lista `IN`.
    En el tablero sumaba 1.6–2.1 s a v2.2 (MEDIDO).
  - **Versión vigente:** el paso 1 ya no lleva `IN` de claves: UNA sentencia de pagos
    (`GROUP BY pr.COBRADOR_ID, pr.CREATED_BY`, sin JOIN) y UNA de visitas
    (`GROUP BY COBRADOR_ID, ZONA_CLIENTE_ID`) sobre el rango completo; las claves se filtran
    en Go y `CREATED_BY → FIREBASE_UID` sale de una lectura de `MSP_USUARIOS`. Después, las
    filas con la fecha máxima exacta y la validación de los candidatos (siguiente punto).
    **MEDIDO 2026-10-17, dev, `TestMedirUltimoMovimiento`:** 39 cobradores reales 0.37 s frío /
    0.34 s tibio, 5 cobradores 0.34 / 0.35 s (4 sentencias): **el costo ya no depende del número de
    claves**. La cifra por sentencia que se había anotado (0.11–0.29 s en `isql` para
    sentencias de 2 claves) NO es válida para la lista completa: dependía del tamaño del `IN`.
    En `isql`: contar las 84,680 capturas del rango 0.17–0.22 s, las visitas 0.11 s.
  - Control positivo de la rama de visitas: 39 de 39 cobradores con visitas reales devuelven
    fila. **La rama de pagos NO tiene control positivo con datos reales en dev:** las 84,680
    capturas del rango tienen `CREATED_BY` y `COBRADOR_ID` nulos (MEDIDO con `isql`), así que
    ningún usuario real casa con ellas. Su control es el sembrado en transacción con rollback
    (`TestMovimientosRecientes_VisibleComoActividad_E_INF_023`).
- **[REFUTADA 2026-10-18 por la segunda re-revisión independiente; sustituida por el diseño vigente de abajo] Defecto de visibilidad (MEDIDO por la prueba, 2026-10-17):** la versión 1 y 2 contaban
  capturas cuyo abono está cancelado, que Actividad no muestra (el revisor midió 2,877 de 87,936
  capturas en dev; yo NO reproduje esa cifra con mi consulta —2 con `IMPORTES_DOCTOS_CC.CANCELADO='S'`
  unidas por `DOCTO_CC_ID` en el rango del reloj— así que esa cifra queda como del revisor). La
  prueba de integración siembra una captura reciente con abono `CANCELADO='S'` y una visita
  anterior válida: la versión anterior devolvía la captura, la actual la visita.
  **Regla vigente:** `ultimo_movimiento` es la primera fila que `Actividad(uid)` mostraría en
  [ahora − 92 d, ahora]: se valida SÓLO el candidato con las mismas sentencias de Actividad
  (`queryPagosAplicados` por `IMPTE_DOCTO_CC_ID`, resuelto por `IMPORTES_DOCTOS_CC` en las
  capturas viejas ligadas sólo por `DOCTO_CC_ID`; `queryPagosPendientes` por `pr.ID`), de modo
  que cuentan la visibilidad (abono vivo, concepto 87327/27969, o `ESTADO='P'` sin abono vivo),
  el id (`pago:<impte>`), la `MIN(pr.ID)` y la zona. Si el candidato no es visible se retrocede
  en lotes de 50 con cursor (FECHA, ID) (los empates no se saltan) y con el filtro de zona en la
  propia sentencia de candidatos (`EXISTS … MSP_SALDOS_VENTAS … ZONA_CLIENTE_ID`: las capturas de
  otra zona nunca ocupan el lote). Tras **4 vueltas** se cae a la lectura de Actividad de la zona
  (`fallbackActividad`, la definición misma) con un `slog.Warn`; nunca se devuelve vacío si
  Actividad tiene un item (la versión anterior sí: MEDIDO por el revisor con 260 capturas
  invisibles posteriores). INFERIDO: que la zona del abono (`p.ZONA_CLIENTE_ID`) coincide con la del
  saldo del cargo de la captura; el filtro de zona del SQL se apoya en eso (la validación posterior
  usa la zona real, así que un desacuerdo sólo cuesta el respaldo, no un resultado distinto).
  Entre las visibles de un lote gana la de (hora, id) mayor de Actividad, no la de FECHA mayor.
- **[REFUTADA 2026-10-18 por la segunda re-revisión independiente; sustituida por el diseño vigente de abajo] Plan de las sentencias (MEDIDO, `isql` `SET PLANONLY ON`, 2026-10-17; de la versión 2, con
  `IN`):** pagos `PLAN JOIN (PR INDEX (IDX_MSP_PAGOS_RECIBIDOS), U INDEX (PK_MSP_USUARIOS))`;
  visitas `PLAN (V INDEX (IDX_MSP_VISITAS))`; ninguna `NATURAL`. Los `GROUP BY` vigentes
  recorren el mismo rango por el mismo índice de fecha; su plan exacto no se volvió a obtener.
- **[REFUTADA 2026-10-18: contradecía la línea "Pendiente de decisión" de arriba y sus cifras son
  de la versión 3 del repositorio, eliminada; la volvería cierta un diseño que vuelva a costar
  ≤ 0.4 s sin índice, medido] Índice (Paso 6 del plan) — NO se creó, y no hace falta:** con la reescritura el costo
  medido es 0.34–0.37 s y ya no crece con las claves; el índice `(COBRADOR_ID, FECHA)` sólo
  ayudaba al `IN` por clave que se eliminó. Además dev es de solo lectura para esta tarea y
  su efecto no se puede medir sin crearlo. No existe `000067`.
- **[REFUTADA 2026-10-18 como cifra del diseño actual: la tabla y el párrafo que la sigue son de
  las versiones 2 y 3 del repositorio (`MovimientosRepo`), que ya no existen; la volvería cierta
  repetir `TestMedirTablero`/`TestMedirTableroTamano_E_INF_023` con el código vigente. El control
  positivo v2.1 con vencidos (67–72 s, 20.9 MB) no depende del diseño y sigue valiendo] Tablero con la flota vencida (spec §8.4), MEDIDO 2026-10-17, dev, reloj 18-feb-2026 20:00
  CDMX, 55 usuarios sintéticos (sin actividad propia) en 44 zonas, vía `TestMedirTablero` (servicio,
  sentencias) y `TestMedirTableroTamano_E_INF_023` (HTTP, bytes):**

  | Escenario | Servicio (hoy / semana, tibio) | Sentencias | HTTP semana: tiempo / bytes |
  |---|---|---|---|
  | v2.1, ninguno vencido | 1.5 s / 1.7 s | 6 | 5.5 s / 651,836 |
  | v2.2, ninguno vencido | 3.9 s / 3.8 s | 9 | 7.2 s / 413,513 |
  | v2.1, 55 vencidos (338 d) | 72.4 s / 67.1 s | 6 | 69.8 s / **20,907,473** |
  | v2.2, 55 vencidos (338 d) | 1.5 s / 1.6 s | 3 | 1.9 s / **51,353** |

  **Tras la reescritura del repositorio (MEDIDO 2026-10-17, servicio, tibio, corridas limpias):**
  v2.1 sin vencidos 1.38–1.42 s (6 sentencias); v2.2 sin vencidos 1.70–1.78 s hoy y 1.70–2.39 s
  semana (9 sentencias): **+25–28 % sobre v2.1 en las corridas limpias, por lo que el criterio
  "dentro de ±20 % de v2.1" NO queda cumplido**; es el peor caso (los 55 sintéticos no tienen
  actividad propia y todos pasan por la lectura, ~0.35 s) y una corrida con la máquina cargada
  (3.6–5.5 s en v2.1 y 3.9–4.8 s en v2.2) se descarta. v2.2 con 55 vencidos: 0.31–0.40 s,
  3 sentencias. Las cifras de la tabla de arriba son de la versión 2 del repositorio.

  Control positivo (v2.1 con vencidos): reproduce el orden de magnitud del spec (44 s / 16.7 MB;
  aquí 67–72 s y 20.9 MB). **El criterio "v2.2 con vencidos ±20 % de v2.2 sin vencidos" NO se
  cumple en el sentido literal: cuesta mucho MENOS (1.5 s contra 3.9 s).** La diferencia es
  de la propia medición: los 55 sintéticos no tienen actividad propia, así que en "v2.2 sin
  vencidos" los 55 pasan por la lectura de último movimiento (+2.1 s, +3 sentencias); en producción
  sólo la pagan quienes no hicieron nada en su ventana. Esa suposición queda INFERIDA hasta medir
  producción (o dev con cobradores reales).
- **[REFUTADA 2026-10-18 por la segunda re-revisión independiente; sustituida por el diseño vigente de abajo] Prueba roja/verde (MEDIDO 2026-10-17, unitarias, dev), cada una revirtiendo una pieza:**
  sin el salto de vencidos: `…SemanaVencidaFueraDelLote`, `…ZonaCompartida…` y `…BordeDe14Dias…`
  rojas; sin el atajo de la ventana (`ultimoDe` siempre `nil`): `TestTablero_V22_UltimoMovimiento_E_INF_020`
  y `…EnHoySaleDeLaSemana…` rojas; sin el respaldo de la semana en hoy: `…EnHoySaleDeLaSemana…` roja;
  con `Desde` a 30 d en vez de 92: `…UltimoMovimiento…` y `…SemanaVencidaFueraDelLote…` rojas;
  sin `RegistradaPor` en la asignación: `…SeAtribuyePorUsuario…` roja; sin `OrdenarActividades`
  o sin la inversión en `app/movimientos.go`: `TestTablero_V22_UltimoMovimientoOrdenaComoActividad_E_INF_020`
  roja (repositorio que devuelve en orden ascendente y empate de hora). Restaurado: verdes.
  Integración (rollback): `TestMovimientosRecientes_VisibleComoActividad_E_INF_023` y la propiedad
  `TestUltimoMovimientoIgualAPrimeraActividad_E_INF_023` (9 usuarios sembrados: abono cancelado,
  retroceso, otra zona, 260 capturas posteriores de otra zona, 55 empates de fecha, 260 invisibles
  de su zona que agotan el tope, y un abono cuya fecha contradice la de su captura). Rojas al
  revertir, cada una: sin respaldo con Actividad → caso H; sin respaldo y sin filtro de zona en
  SQL → caso F (con respaldo, F pasa por él: el filtro de zona se ve en el costo, no en el
  resultado); cursor sólo por fecha → caso G; sin validar visibilidad, sin zona en la validación,
  sin retroceso → casos A, E y D.
- **[REFUTADA 2026-10-18 por la segunda re-revisión independiente; sustituida por el diseño vigente de abajo] Abono con fecha distinta a la de su captura (caso I):** MEDIDO en el sembrado: la propiedad
  contra Actividad da el mismo id con la captura de `pr.FECHA` mayor aunque su abono sea de un
  día antes, es decir, Actividad ordena ese pago por la fecha de la captura. Sólo se probó con
  fechas de abono a nivel de día; con otras combinaciones en producción queda no verificado.
- **[REFUTADA 2026-10-18 por la segunda re-revisión independiente; sustituida por el diseño vigente de abajo] Costo con los candidatos filtrados (MEDIDO 2026-10-17, dev, máquina con ruido):**
  `TestMedirUltimoMovimiento` 0.35–0.40 s (4 sentencias, sin retrocesos) con 39 o 5 cobradores. En
  dev no hay cobradores con pagos propios (capturas con `CREATED_BY`/`COBRADOR_ID` nulos), así que
  el costo de la rama de pagos con retrocesos y con respaldo (de 2 a 3 sentencias más hasta 4
  vueltas por usuario, y una lectura de zona en el respaldo) queda **INFERIDO**; lo volvería MEDIDO
  una corrida con cobradores reales con capturas propias. Tablero tibio: v2.1 1.8–2.5 s contra v2.2
  1.95–2.4 s en esta tanda (dos tandas con máquina cargada; la anterior limpia dio 1.4 s contra
  1.7 s): el criterio ±20 % sigue sin quedar MEDIDO a favor.
- **[REFUTADA 2026-10-18: cita `MovimientosRepo`, `movimientos_repo.go` y un cableado que exige
  `MovimientosRepo`, eliminados en `007ef0c`; la lista vigente está en "Consumidores (vigente)"]
  Consumidores (LEÍDO, `grep -rn --include='*.go' -E 'UltimoMovimiento|MovimientosRepo|MovimientosRecientes|llenarUltimoMovimiento|ultimoDe' internal cmd`,
  sin pruebas; control positivo: el grep de `ClasificarTipoPago` encuentra sus 2 usos previos en
  `actividades_repo.go:459,514`):** `app/tablero.go` (3 puntos de asignación y la llamada a
  `llenarUltimoMovimiento`), `app/movimientos.go`, `ports/outbound/ports.go`,
  `desempenofb/movimientos_repo.go` (único implementador), `desempenohttp/mapper_v22.go:38-39` y
  `dto_v22.go:65` (ya mapeaban el campo; la prueba de contrato v2.2 no cambia). Cableado:
  `cmd/api/desempeno_wiring_test.go` exige que el repositorio del API sea `MovimientosRepo`.
  Ficha por usuario (`/usuarios/{uid}`) y los demás consumidores de `ultimo_movimiento` son de
  tareas posteriores.
- **[SUSTITUIDA 2026-10-18 por la de abajo] No medido:** producción; cobradores reales con actividad propia en el tablero completo; el
  efecto del índice propuesto; el costo de los retrocesos con pagos reales.
- **Etapas y filtro por registradores (VIGENTE, 2026-10-18, rama `feat/desempeno-p2-t12`; en el
  tablero la etapa de 92 d quedó SUSTITUIDA el mismo día, ver "Tablero a 7 días, ficha y lote"):**
  - `app/movimientos.go`: para quien no trae una propia en su ventana se leen ventanas
    crecientes `[ahora − d, ahora]`, `d` ∈ {1 d, 7 d, 92 d} (`etapasUltimoMovimiento`), una
    lectura por etapa para todas las zonas que faltan, y se detiene por usuario en la primera que
    trae una atribuida. Igual que leer 92 días: todas terminan en `ahora` y filtran por la misma
    columna que da la hora, así que la ventana corta contiene la de hora mayor y sus empates. Una
    etapa dentro de la semana ya leída del usuario (`[InicioSemana, ahora]`, sin nada propio) se salta.
  - Repositorio: `ActividadesZonasDe` (`outbound.ActividadesRegistradasLoteRepo`) corre las MISMAS
    sentencias, escaneo y reparto que `ActividadesZonas` (Actividad) —`queryPagosAplicados`,
    `queryPagosPendientes`, `queryVisitas`, `lecturasActividades`: visibilidad, hora, id y zona en
    un solo lugar— con un AND más por rama (`conRegistradores`, `zonas.go`):
    `pr.COBRADOR_ID IN (…) OR u.FIREBASE_UID IN (…)` en pagos y `v.COBRADOR_ID IN (…)` en visitas.
    Es condición necesaria de `RegistradaPor` tras `Completar`; la atribución y el orden siguen en
    Go (`registradasPor`, `OrdenarActividades`). Sin el adaptador, el servicio lee sin filtro
    (mismo resultado); el cableado exige el adaptador (`cmd/api/desempeno_wiring_test.go`).
  - Alternativa no elegida: `FIRST 1 … ORDER BY FECHA DESC` por usuario. INFERIDO (no se midió esa
    sentencia): con el índice ascendente `(ZONA_CLIENTE_ID, FECHA)` Firebird tiene que recorrer y
    ordenar el rango completo, y lo MEDIDO abajo pone el costo de los aplicados en la liga con la
    captura, que `FIRST 1` no evita; además el desempate por id de Actividad es lexicográfico y un
    `ORDER BY` numérico no lo reproduce. Lo volvería MEDIDO cronometrar esa sentencia.
- **Dónde está el costo (MEDIDO 2026-10-18, dev, reloj 18-feb-2026, 44 zonas, 92 días, 55 claves
  sintéticas, `SELECT COUNT(*)` con el mismo FROM/WHERE de aplicados):** con `CLIENTES` 8.5–9.2 s,
  sin `CLIENTES` 7.6–7.8 s, sólo la liga `MSP_PAGOS_RECIBIDOS` por `COALESCE(MIN…)` + `MSP_USUARIOS`
  6.3–6.9 s, sin la liga 1.5–1.7 s (86,051 filas). El filtro por registradores se evalúa DESPUÉS de
  la liga, así que en 92 días no abarata los aplicados (sin filtro 11.5–15.1 s, con filtro 7.5–8.7 s);
  las visitas sí (3.7–4.2 s → 0.9 s). En 1 día: aplicados 0.16–0.21 s, visitas 0.02–0.03 s; en 7: 0.6 s y 0.06–0.11 s.
- **Costo con etapas (MEDIDO 2026-10-18 02:35–02:41 UTC, dev, `TestMedirTablero`, servicio, 55
  usuarios en 44 zonas, v2.1 y v2.2 intercalados en procesos alternos, 3 repeticiones × 2 corridas,
  n = 6 por celda; control positivo: la fase "ultimo mov." aparece sólo en v2.2 y sus filas
  devueltas son > 0 en E2/E3):**

  | Escenario | periodo | v2.1 mediana (rango) | v2.2 mediana (rango) | v2.2 / v2.1 |
  |---|---|---|---|---|
  | E1 sintéticos sin actividad (el del revisor) | hoy | 1.73 s (1.40–1.99) | 10.54 s (8.86–11.53) | 6.1× |
  | E1 | semana | 1.45 s (1.38–2.58) | 11.26 s (9.41–17.72) | 7.8× |
  | E2 cobradores reales (49 de 55) | hoy | 1.47 s (1.42–1.70) | 2.05 s (2.00–2.15) | +39 % **[REFUTADA]** |
  | E2 | semana | 1.50 s (1.46–3.37) | 2.11 s (2.02–2.24) | +41 % **[REFUTADA]** |
  | E3 inicio de semana: lunes 16-feb 08:00, semana de hace 1 h, reales | hoy | 1.13 s (1.10–1.17) | 1.82 s (1.75–2.01) | +61 % |
  | E3 | semana | 1.15 s (1.10–1.21) | 1.77 s (1.70–2.05) | +54 % |

  Etapas (mediana): E1 7 d 0.66 s y 92 d **8.0 s** (44 zonas, 0 filas); E2 7 d 0.06 s, 92 d 0.53 s
  (9 zonas); E3 1 d 0.15 s (38 zonas), 7 d 0.21 s (17), 92 d 0.29 s (7). Antes de las etapas, la
  misma prueba del diseño anterior dio 16.8–19.9 s en E1 (corrida del 2026-10-18, misma máquina).
  **El criterio "±20 % de v2.1" NO se cumple en ningún escenario.** El costo restante es ~0.2 s
  por zona con algún usuario sin actividad propia en 7 días (los aplicados de 92 días) más ~0.15–0.2 s
  fijos por etapa. Cuántos usuarios así hay en producción: INFERIDO; lo volvería MEDIDO un conteo de
  sólo lectura de usuarios configurados sin actividad en 7 días.
- **[REFUTADA 2026-10-18 por el revisor independiente] las filas E2 de la tabla anterior (+39 % hoy,
  +41 % semana, medidas por el autor):** el revisor, con el mismo arnés en dev el 2026-10-18, midió
  v2.2 **+63 % en Hoy y +79 % en Semana sobre v2.1, con picos de 8.8 s**, y en E1 v2.1 1.6 s contra
  v2.2 11.7 s, de los que la etapa de 92 d eran 9.3 s con 0 filas. Las cifras del autor se dejan
  como estaban; las volvería ciertas una corrida independiente que las reproduzca. Esta medición es
  la que motivó la decisión de abajo.
- **Índice, re-evaluado (2026-10-18, no escrito, dev de sólo lectura):** `MSP_PAGOS_RECIBIDOS` NO
  tiene índice por `COBRADOR_ID` ni por `CREATED_BY` (LEÍDO de `RDB$INDEX_SEGMENTS` en dev), y
  recorrerla entera (348,033 filas) cuesta 3.5–3.7 s por `COBRADOR_ID` y 7.0–7.5 s con el uid
  (MEDIDO). Un índice sobre esas columnas NO abarata la consulta compartida, que entra por
  `MSP_PAGOS_VENTAS (ZONA_CLIENTE_ID, FECHA)` y filtra la captura después de la liga (INFERIDO del
  desglose de arriba; lo volvería MEDIDO el `PLAN` con el índice creado). Sólo serviría a una
  compuerta previa "este usuario no tiene ninguna captura ni visita": abarataría E1 (usuarios sin
  historia), no a usuarios reales inactivos con capturas viejas. Propuesta, para decisión del dueño:
  `CREATE INDEX IDX_MSP_PAGOS_REC_COBRADOR ON MSP_PAGOS_RECIBIDOS (COBRADOR_ID);`
  `CREATE INDEX IDX_MSP_PAGOS_REC_CREATED_BY ON MSP_PAGOS_RECIBIDOS (CREATED_BY);`
  `CREATE INDEX IDX_MSP_VISITAS_COB_FECHA ON MSP_VISITAS (COBRADOR_ID, FECHA);` más
  `SET STATISTICS` de los tres; en producción sólo con el API detenido. No existe `000067`.
- **Pruebas, rojas al revertir (MEDIDO 2026-10-18, dev):** unitarias (`app/tablero_vencidas_test.go`):
  `Hasta` = `ahora − 1 h` → `TestTablero_V22_UltimoMovimientoLlegaHastaAhora_E_INF_023` roja (la
  mutación que el revisor dejó viva); sin detenerse en la primera etapa → `…SeDetieneEnLaPrimeraEtapa…`
  y `…PideLosRegistradoresQueFaltan…` rojas; sin el salto de la semana leída →
  `…NoReleeLaSemana…` roja; sin uids en el filtro → `…PideLosRegistradoresQueFaltan…` roja; última
  etapa 30 d en vez de 92 → 5 rojas. Integración (rollback): sin la rama uid de `conRegistradores`
  → `TestUltimoMovimientoIgualAPrimeraActividad_E_INF_023` (caso K: captura atribuida sólo por uid,
  hace 3 días) y `TestActividadesZonasDe_SubconjuntoPorRegistradores_E_INF_023` rojas; sin la rama
  de cobrador → las dos rojas (visita de L, hace 30 días, etapa de 92 d). La propiedad tiene ahora
  10 casos. Restaurado: verdes.
- **Siembra sin escrituras a tablas de dinero desde la prueba (2026-10-18):** el `UPDATE` con nombre
  de tabla armado sobre `MSP_PAGOS_VENTAS`/`IMPORTES_DOCTOS_CC` se sustituyó por
  `microsipseed.CancelarAbono` (sólo `IMPORTES_DOCTOS_CC`; la caché la sigue su trigger, y la prueba
  lo comprueba leyendo `MSP_PAGOS_VENTAS`); los `UPDATE MSP_PAGOS_RECIBIDOS` de `CREATED_BY` y
  `CARGO_DOCTO_CC_ID` pasaron a la siembra (`sinCreador`, `sinCargo`). Sin `CancelarAbono` del caso A
  ambas pruebas de integración se ponen rojas (la caché sigue viva).
- **Consumidores (vigente, LEÍDO 2026-10-18, `grep -rn --include='*.go' -E 'UltimoMovimiento|llenarUltimoMovimiento|ultimoDe|ultimoEnVentana|ActividadesZonasDe|ActividadesRegistradasLoteRepo|Registradores|conRegistradores|etapasUltimoMovimiento|semanaYaLeidaCubre' internal cmd`,
  sin pruebas; control positivo: el mismo grep encuentra `desempenohttp/mapper_v22.go:38-39`, que
  existía antes):** `app/tablero.go` (tipo, 3 asignaciones y la llamada), `app/movimientos.go`,
  `app/lote.go` (`actividadesRegistradas`), `ports/outbound/ports.go`, `desempenofb/actividades_repo.go`
  (único implementador; `ActividadesZonas` comparte `actividadesZonas`/`lecturasActividades` con
  `reg = nil`, SQL idéntico al de antes), `desempenofb/zonas.go`, `desempenohttp/mapper_v22.go:38-39`,
  `dto_v22.go:65`. `microsipseed.CancelarAbono`: sólo `movimientos_repo_test.go`.
- **No medido:** producción; cuántos usuarios sin actividad en 7 días hay allá; el efecto de los
  índices propuestos.
- **Tablero a 7 días, ficha y lote (VIGENTE, decisión del coordinador 2026-10-18, rama
  `feat/desempeno-p2-t12b`, contrato §8 "`ultimo_movimiento`: tablero, ficha y lote"):**
  - Tablero `GET /usuarios?contrato=2.2`: `ultimo_movimiento` sólo con las etapas de 1 y 7 días
    (`app/movimientos.go`, `alcanceSieteDias`); `null` = sin movimiento en 7 días. Ficha
    `GET /usuarios/{uid}`: etapas 1, 7 y 92 (`alcanceNoventaYDosDias`); `null` = nada en 92 días.
    El alcance es un parámetro explícito de `calcularFilas`, no un booleano.
  - Lote nuevo `GET /desempeno/ultimo-movimiento?contrato=2.2&uids=…` (`app/ultimo_movimiento.go`):
    1–100 uids distintos, mismo `ahora`, permiso del tablero, zonas excluidas; ausentes los que no
    existen, no están configurados o tienen la zona excluida; 422 `query.contrato` / `query.uids`.
    Una pasada: una lectura por etapa para todo el lote (`llenarUltimoMovimiento` con
    `semanaLeida = false`, porque el lote no leyó ninguna semana).
  - **Costo MEDIDO 2026-10-19 03:53–04:14 UTC (18-oct CDMX), dev, `TestMedirTablero`, servicio,
    reloj 18-feb-2026 20:00 CDMX, 55 usuarios en 44 zonas, v2.1 y v2.2 intercalados en procesos
    alternos (ABBA), 3 repeticiones × 2 corridas (frío y tibio), n = 6 por celda; un binario
    compilado una vez; máquina compartida con otros agentes. Control positivo: la fase
    "ultimo mov." aparece sólo en v2.2, la etapa de 92 d no aparece nunca en el tablero, y v2.1 con
    la flota vencida reproduce el orden de magnitud de antes (47–116 s):**

    | Escenario | periodo | v2.1 mediana (rango) | v2.2 mediana (rango) | v2.2 / v2.1 | pico v2.2 / mediana v2.1 |
    |---|---|---|---|---|---|
    | E1 sintéticos sin actividad | hoy | 2.03 s (1.70–4.29) | 3.00 s (2.34–4.67) | +48 % | 2.30× |
    | E1 | semana | 2.25 s (1.44–4.07) | 2.99 s (2.55–4.34) | +33 % | 1.93× |
    | E2 cobradores reales (`MEDIR_COBRADORES_REALES`) | hoy | 1.84 s (1.58–3.25) | 2.06 s (1.88–3.65) | +12 % | 1.98× |
    | E2 | semana | 1.84 s (1.51–2.21) | 2.56 s (1.74–4.40) | +39 % | 2.40× |
    | Flota vencida, 55 × 338 d (`MEDIR_TODOS_VIEJOS`) | hoy | 50.66 s (47.35–116.10) | 0.82 s (0.79–1.16) | −98 % | 0.02× |
    | Flota vencida | semana | 59.61 s (51.91–74.52) | 0.82 s (0.75–1.09) | −99 % | 0.02× |

    Sentencias: v2.1 6, v2.2 9 (E1, E2) y 6 (vencida). Etapas en el tablero (mediana): E1 7 d
    0.80 s (44 zonas, 0 filas); E2 7 d 0.08–0.09 s (9 zonas); vencida 1 d 0.19 s + 7 d 0.63 s.
    **[SUPERADO 2026-10-18 por "Picos, re-medidos por el revisor", abajo: la lectura de los picos
    de este párrafo no separaba la etapa de v2.2 de las fases compartidas]** **Meta del coordinador (v2.2 ≤ +60 % en la mediana): se cumple en las cuatro celdas E1/E2**
    (antes: E1 6.1–7.8×; E2 +63/+79 % medido por el revisor). **"Ningún pico por encima de 2×
    v2.1": NO se cumple si "v2.1" es su mediana** (E1 hoy 2.30×, E2 semana 2.40×); sí si es el
    pico de v2.1 en la misma celda (4.67/4.29, 4.34/4.07, 3.65/3.25 y 4.40/2.21 = 1.99×). Los
    picos de las dos versiones son la corrida fría o un proceso con la máquina cargada; v2.1 tiene
    los suyos (4.29 s con mediana 2.03 s). No se agregaron índices ni migraciones.
  - **Picos, re-medidos por el revisor (VIGENTE, MEDIDO 2026-10-18 22:30–22:55 CDMX, dev, revisor
    independiente de la Tarea 12b, veredicto APTO CON CAMBIOS; mismo arnés `TestMedirTablero`, v2.1 y
    v2.2 intercalados, ronda 1 r1–r3 con carga ajena y ronda 2 r4–r6 con la máquina quieta, n = 6
    por celda y ronda):** los picos son ruido de las fases compartidas por v2.1 y v2.2 (rutas,
    actividades y universo), no de la etapa propia de v2.2: la fase "ultimo mov." del tablero v2.2 es
    estable entre **0.08 y 0.84 s** (medianas por celda: E1 7 d 0.79–0.84 s, E2 7 d 0.08–0.09 s,
    vencida 1 d 0.22 s + 7 d 0.69–0.71 s). En la ronda quieta las medianas de v2.2 sobre v2.1 van
    de **+8 % a +33 %** (E1 hoy +33 %, E1 semana +21 %, E2 hoy +8 %, E2 semana +20 %) y pico v2.2
    contra pico v2.1 en la misma celda da **≤ 1.86×** (1.65×, 1.86×, 0.89×, 1.33×). **La meta del
    coordinador (mediana ≤ +60 % y ningún pico por encima de 2× v2.1, pico contra pico) se cumple.**
    En la ronda con carga ajena hubo un pico de 12.02 s (E2 hoy, r2, corrida fría): rutas cobro
    11.30 s y universo 11.90 s, "ultimo mov." 0.10 s (control positivo de la lectura por fase: la
    misma celda en la corrida tibia da 2.42 s total con 0.08 s de "ultimo mov."). Flota vencida: v2.1 58–60 s contra
    v2.2 0.91–0.93 s (−98 %). Resumen y logs del revisor: scratchpad de la sesión de integración
    (`rev-t12b/resumen.txt`, `log-TestMedirTablero-*`), no versionados.
  - **Lote MEDIDO (mismo día, mismo reloj, `TestMedirUltimoMovimientoLote_E_INF_023`, 55 uids,
    n = 6):** E1 sintéticos sin historia **12.17 s (10.04–17.10)**, 9 sentencias, 0 con movimiento:
    la etapa de 92 d sobre 44 zonas cuesta 11.1 s (es el costo que salió del tablero); flota
    vencida sintética (`MEDIR_TODOS_VIEJOS`) 8.11 s (7.93–8.98), etapa de 92 d 7.3 s; E2 cobradores
    reales 0.93 s (0.85–2.34), 49 de 55 con movimiento (1 d: 44 zonas, 7 d: 10, 92 d: 9).
    El peor caso del lote (usuarios sin ninguna historia en 44 zonas) queda en ~12 s; en
    producción depende de cuántos vencidos visibles no tienen nada en 7 días: INFERIDO.
  - **Pruebas (MEDIDO 2026-10-18, rojas al revertir, `git diff` limpio tras cada una):**
    tablero con alcance de 92 d → 4 rojas (`TestUltimoMovimiento_TableroSieteDiasFichaYLote92_E_INF_023`,
    `TestContratoV22_TableroSieteDiasFichaYLote92_E_INF_023`, `…SemanaVencidaFueraDelLote…`,
    `TestTablero_V22_UltimoMovimiento_E_INF_020`) y la integración
    `TestUltimoMovimientoIgualAPrimeraActividad_E_INF_023` (caso L, hace 30 días); ficha con 7 d → 5;
    lote con 7 d → 7 y la integración; lote saltando la semana no leída → 5; sin deduplicar → 3;
    sin tope de 100 → 2; lote sin zonas excluidas → 3 (incluida la de cableado
    `TestDesempenoWiring_LoteUltimoMovimientoExcluyeZonas_E_INF_023`); sin exigir configurado → 2;
    sin exigir contrato 2.2 → 2; alcance de 7 d sin la etapa de 7 → 7. La igualdad del lote (y de la
    ficha) con la primera fila de Actividad en 92 días la amarran
    `TestUltimosMovimientos_IgualAPrimeraFilaDeActividad_E_INF_023` (unitaria, control positivo 3
    con fecha y 1 null) y la propiedad de integración con 10 casos sembrados (control positivo: los
    diez con actividad y L sólo en el lote).
  - **Consumidores (LEÍDO 2026-10-18, `grep -rn --include='*.go' -E 'UltimosMovimientos|VistaUltimosMovimientos|alcanceSieteDias|alcanceNoventaYDosDias|calcularFilas\(|llenarUltimoMovimiento\(|aUltimosMovimientosDTO' internal cmd`,
    sin pruebas; control positivo: el mismo tipo de grep encuentra `ultimoEnVentana`, que ya
    existía):** `app/tablero.go` (Tablero → 7 d), `app/usuario.go` (ficha → 92 d),
    `app/ultimo_movimiento.go` (lote → 92 d), `app/movimientos.go`, `desempenohttp/{handlers,routes,
    dto_v22,mapper_v22}.go`, montado por `cmd/api/server.go` vía `MountRouter`. El escritorio
    (`dtos.ts`) es de otra tarea.
  - **No medido:** producción; el lote por HTTP (sólo el servicio); cuántos vencidos sin nada en
    7 días hay en producción; el lote con más de 55 uids.
- **Rendimiento final sobre la rama integrada (Tarea 14, MEDIDO 2026-10-19 05:16–05:33 UTC, dev,
  `TestMedirTablero`, servicio, reloj 18-feb-2026 20:00 CDMX, 55 usuarios en 44 zonas; binarios
  compilados una vez de `06b78b7` y de `e1762f5`; v2.1 y v2.2 intercalados (ABBA), 3 repeticiones ×
  2 corridas (frío y tibio), n = 6 por celda; máquina con carga ajena, load average 6.6–19.2,
  Android Studio activo):**

  | Escenario | periodo | `e1762f5` v2.1 | `06b78b7` v2.1 | `06b78b7` v2.2 | v2.2 / v2.1 (misma rama) |
  |---|---|---|---|---|---|
  | E1 sintéticos sin actividad | hoy | 1.57 s (1.48–2.43) | 1.98 s (1.47–2.55) | 2.42 s (1.95–3.45) | +22 % |
  | E1 | semana | 1.72 s (1.41–1.99) | 1.86 s (1.52–2.84) | 2.25 s (1.96–3.26) | +21 % |
  | E2 cobradores reales | hoy | — | 1.69 s (1.43–2.10) | 1.96 s (1.51–2.40) | +16 % |
  | E2 | semana | — | 1.75 s (1.39–1.87) | 1.78 s (1.69–2.94) | +2 % |
  | Flota vencida 55 × 338 d | hoy | — | 69.26 s (52.79–77.54) | 0.88 s (0.76–0.98) | −99 % |
  | Flota vencida | semana | — | 56.30 s (52.90–68.51) | 0.87 s (0.75–0.96) | −98 % |

  Medianas (rango). Sentencias: v2.1 6 en las dos ramas; v2.2 9 (E1, E2) y 6 (vencida). Fase
  "ultimo mov." de v2.2 (mediana): E1 0.65 s (7 d, 44 ventanas, 0 filas), E2 0.08 s, vencida 0.41 s
  (1 d + 7 d); la etapa de 92 d no aparece en el tablero. Control positivo: v2.1 con la flota
  vencida reproduce el orden de magnitud (spec 44 s / 16.7 MB; aquí 53–78 s). La columna `e1762f5`
  (la API en producción, sólo E1: su arnés no tiene `MEDIR_COBRADORES_REALES` ni
  `MEDIR_TODOS_VIEJOS`) es el control de que v2.1 de la rama no se encareció por sí sola: medianas
  1.57/1.72 s contra 1.98/1.86 s, rangos solapados; con esta carga no se distingue +26 %/+8 % de
  ruido (INFERIDO; lo volvería MEDIDO repetir con la máquina quieta). **Meta del coordinador
  (mediana v2.2 ≤ +60 % de v2.1; pico contra pico ≤ 2×): se cumple** en las cuatro celdas E1/E2
  (+2 % a +22 %; picos 1.35×, 1.15×, 1.14×, 1.57×). "v2.2 con vencidos ±20 % de v2.2 sin
  vencidos": no en sentido literal, cuesta menos (0.88 s contra 2.42 s), como ya se explicó arriba.
  Logs: scratchpad de la sesión (`p2t14/log-*.txt`), no versionados.
- **Compuerta después:** pendiente (la lanza el coordinador).

---

### E-INF-028 · Un `RunInTx` anidado dentro de `WithTestTransaction` no confirma nada, pero su error no revierte lo que escribió dentro de la prueba

- **Nivel:** MEDIDO · **Estado:** VIGENTE (límite del método de prueba)
- **Medido:** 2026-10-18 ~20:17-20:19 hora de México, en un **Firebird 5.0.3
  desechable** (`msp-captura-anidada-desechable`, 127.0.0.1:3092, base vacía
  con sólo `MSP_ZZ_ANIDADA` y `MSP_ZZ_CENTINELA`, DDL en
  `scripts/medicion/e-inf-028-anidada-ddl.sql`). **No** en dev ni en
  producción. Contenedor y volumen borrados al terminar.
- **Pregunta:** ¿una prueba envuelta en `fbtestutil.WithTestTransaction` cuyo
  código abre una transacción anidada puede dejar filas confirmadas en la base?
- **LEÍDO:** `internal/platform/firebird/transaction.go:113-116`: si el `ctx`
  ya trae un `*sql.Tx` (`txKey{}`), `runInTx` ejecuta `fn(ctx)` sobre esa
  misma tx, sin SAVEPOINT, sin `BeginTx`, sin `Commit` ni `Rollback` propios.
  `RunInTx`, `RunInTxNoWait`, `RunInReadTx` y `RunInSnapshotTx` pasan por ahí.
  `fbtestutil/fbtesttx.go:25-34` abre la tx, la inyecta con `InjectTx` y
  siempre hace `Rollback`. En el Go de producción no hay otro `BeginTx` que
  salte esa comprobación (grep `.BeginTx(`/`.Begin()`; control positivo: halla
  `transaction.go:117` y `fbtesttx.go:25`).
- **MEDIDO** (`internal/platform/fbtestutil/medicion_anidada_e_inf_028_test.go`,
  sólo con `-tags medicion_desechable`; exige `ZZ_TOKEN` = centinela y
  `FB_PORT` distinto de 3050; 11/11 subpruebas). Filas confirmadas contadas
  después del rollback desde otro `sql.Open`:
  - anidado OK, anidado con error, anidado con panic recuperado, ctx cancelado
    antes y durante, anidado doble y variantes NoWait/Read/Snapshot: **0**.
  - `CURRENT_TRANSACTION`: externa = anidada (119), así que es la misma tx.
  - **Control positivo:** commit por una conexión aparte → **1**.
  - Comprobación independiente con `isql` al final: ninguna fila `anidado_*`.
- **Consecuencia (lo que sí invalida):** cuando el bloque anidado devuelve
  error o hace panic, sus escrituras **siguen visibles** dentro de la tx de la
  prueba (en producción se habrían revertido). Una prueba que afirme "tras el
  error no queda la fila" dentro de `WithTestTransaction` mide algo falso.
  **No deja residuo en la base.**
- **Para quien mida fallos dentro de un bloque anidado:** no lo midas con
  `WithTestTransaction`. El rollback del error, panic o cancelación sólo se
  puede observar con el bloque como transacción **de primer nivel** (sin tx
  inyectada en el ctx), en una base desechable propia, contando desde otra
  conexión, con control positivo de commit. Toda medición previa de "rollback"
  hecha con este arnés queda sin valor como evidencia de reversión.
- **Fuera de la anidación, sí confirman** (MEDIDO, mismo arnés): código que
  pierde la tx del contexto (`context.Background()`) y escrituras directas por
  `pool.DB` sin `GetQuerier`. No se enumeró si alguna prueba real del repo cae
  en esos dos caminos.
- **Lo que NO se midió:** dev usa `jacobalberty/firebird:v4.0` (INFERIDO
  igual: la lógica está en Go, no en el motor).
- **Caduca si:** `runInTx` deja de mirar `txKey`, o `WithTestTransaction` deja
  de usar `InjectTx`, o se agregan SAVEPOINT a la anidación.

---

### E-INF-017 · Precios de `GET /almacenes/{id}/articulos` en orden fijo: arreglo nuevo contado → corto → largo; cadena vieja con contado al final

- **Nivel:** MEDIDO (dev) · **Estado:** VIGENTE
- **Pedido del dueño, 2026-10-16:** la tarjeta de producto pinta los tres
  precios en orden fijo contado → corto plazo (4 meses) → largo plazo.
- **Causa (MEDIDO 2026-10-16, dev `MUEBLERA.FDB`, SELECT READ ONLY):** la
  consulta armaba `precios` con `LIST(NOMBRE || ':' || PRECIO)`; Firebird no
  garantiza el orden de `LIST()`. En dev 5,685 artículos llegaban
  `42,6925,8437` (al revés) y otros en orden distinto.
- **Quién llama a este endpoint (corrección de revisión, 2026-10-16, LEÍDO):**
  los teléfonos **no** llaman a este endpoint de Go: piden el catálogo al API
  Node heredado, `GET /almacenes/{id}`
  (`sys_msp_backend/src/components/almacenes/querys.ts:58`, misma
  `LIST(NOMBRE || ':' || PRECIO)` sin orden), y el orden en que la flota pinta
  los precios lo fija el clasificador de la app, no esta respuesta. Este cambio
  **no** arregla lo que ve el teléfono. Los consumidores reales de la respuesta
  de Go son el escritorio y, dentro del API, reactivación (vía
  `microsip.Catalogo`). Una versión anterior de esta entrada y del spec
  suponía que los APKs leían este endpoint: era falso.
- **Arreglo:** la consulta (`microsipfb/queries.go`) ya no se usa para ordenar:
  entrega cada precio con su `PRECIO_EMPRESA_ID` en formato de máquina
  (separadores ASCII 30/31) y Go clasifica **por id, no por nombre**
  (`domain.TiposPrecio`, config `MICROSIP_PRECIO_TIPO_CONTADO=8437`,
  `..._CORTO_PLAZO=6925`, `..._LARGO_PLAZO=42`) y ordena
  (`domain.OrdenarPrecios`). Se agrega `precios_ordenados`
  `[{tipo, precio_empresa_id, nombre, precio}]` en orden canónico contado →
  corto → largo (sólo los tres tipos; tipo sin precio se omite), para el APK
  nuevo. `precio` es el texto decimal exacto de Firebird (`"3485.000000"`).
- **La cadena `precios` NO va en orden canónico, a propósito (corrección del
  coordinador, 2026-10-16):** los APKs 2.20.0 toman
  `priceMap.values.lastOrNull()` como contado (`ModernProductSelector.kt:282`,
  `SimpleProductSelector.kt:223`). Hoy no leen esta respuesta (ver arriba),
  pero si un cliente con esa lógica llega a apuntar aquí, el orden canónico le
  pondría el largo plazo como contado. La cadena queda en orden fijo: listas
  configuradas fuera de los tres (por id), luego largo (42) → corto (6925) →
  contado (8437) —el orden en que ya llegaban 5,685 artículos en dev—, con el
  contado **siempre al final**, y entradas `NOMBRE:PRECIO` idénticas byte a byte
  a las del `LIST()` viejo. Para el escritorio y reactivación el orden queda
  determinista; reactivación lee por nombre y no depende de él. En dev, 7
  artículos del catálogo (3 del almacén 19) tenían un `LIST()` que no terminaba
  en contado (MEDIDO 2026-10-16).
- **Avisos en el log (WARN):** al arrancar, si algún
  `MICROSIP_PRECIO_TIPO_*` no está en `MICROSIP_PRICE_LIST_IDS`
  (`microsip_precio_tipo_fuera_de_lista`: ese tipo nunca llegaría); y por
  consulta, si un artículo trae precios pero `precios_ordenados` sale vacío
  (`microsip_precios_sin_tipo`: los ids de la config no coinciden con los de la
  base).
  Una línea por consulta, no por artículo. **Pruebas (MEDIDO 2026-10-16,
  dev):** `TestE_INF_017_AvisoAlArrancar_TipoFueraDeLista` (control: la config
  por defecto no avisa) y `TestE_INF_017_AvisoPorConsulta_PreciosSinTipo`
  (control: la config correcta no avisa; con ids que no existen, artículos con
  `precios` y `precios_ordenados` vacío, y una sola línea). Rojas con los dos
  avisos quitados; verdes restaurados.
- **Prueba (MEDIDO 2026-10-16, dev):**
  `TestE_INF_017_ListarArticulos_PreciosEnOrdenCanonico` (almacén 19: 940
  artículos, 934 con tres precios) compara contra `PRECIOS_ARTICULOS` por
  `(ARTICULO_ID, PRECIO_EMPRESA_ID)`: arreglo en orden canónico, ningún precio
  perdido ni inventado, cadena = arreglo al revés, último de la cadena = precio
  de contado en los 934 que lo tienen, y entradas idénticas a las del `LIST()`
  viejo. **Control positivo:** la prueba exige que el `LIST()` viejo entregue
  desordenados artículos de ese almacén (933 de 940). **Roja al revertir:**
  (1) con el comparador de `OrdenarPrecios` anulado, cientos de aserciones
  "no está en orden canónico" y rojas `TestE_INF_017_OrdenarPrecios_*`, la
  propiedad `TestE_INF_017_Propiedad_OrdenIndependienteDeLaLlegada` y
  `TestE_INF_017_ListarArticulos_JSONPreciosOrdenados`; (2) con la cadena vieja
  en orden canónico (como en el primer commit de esta rama), 934 fallas
  "no es el contado" en la de Firebird, más la propiedad
  `TestE_INF_017_Propiedad_LegadoTerminaEnContado` (rapid: para cualquier orden
  de llegada, la última entrada es el contado cuando existe, la cadena no
  depende de la llegada y trae exactamente las entradas de la entrada), los
  casos de dominio y la de HTTP. Restaurado: verdes.
- **Mutaciones dirigidas (MEDIDO 2026-10-16, con `FB_DATABASE` de dev, una a
  la vez y revertida):** 19/19 muertas sobre clasificación por id, rangos,
  comparador, desempate por id, formato de la cadena legado, filtro del
  arreglo, parser, DTO, validación de config y separador SQL (la de desempate
  por id sobrevivió la primera vez; se agregó el caso que la mata); y 3/3 sobre
  el armado de la cadena vieja (listas no clasificadas al principio, sentido
  inverso, último elemento). gremlins
  no se corrió: en paquetes de 0.3 s da TIMED OUT masivo.
- **Consumidores enumerados (LEÍDO 2026-10-16, `grep -rn` de
  `ListarArticulos|ListarEnStock|NewAlmacenRepo|\.Precios\[` en `*.go`):** el
  handler HTTP (`microsiphttp`); `microsip.ServiceAdapter` →
  `ArticuloCatalogoFromDomain` (`microsip_contracts_mapper.go`), que parsea la
  cadena **por nombre** → reactivación `nbp_reader.go` lee
  `Precios["Precio de lista"]`: no le afecta el orden
  (`TestE_INF_017_CatalogoSigueLeyendoPorNombre`, y la smoke de reactivación
  contra dev en verde). No hay otro consumidor Go.
- **Lo que NO se midió:** producción (ids y nombres de `PRECIOS_EMPRESA`); el
  escritorio con la respuesta nueva; si algún cliente además del escritorio
  llama a este endpoint (el de los teléfonos es el de Node, LEÍDO). Con dos
  filas de contado duplicadas para un artículo, el desempate decide cuál queda
  última (las dos son contado). El tope `VARCHAR(2000)` no se probó con listas
  largas.
- **Caduca si:** cambian los `PRECIO_EMPRESA_ID` de los tres tipos sin
  actualizar la config, o ya ningún cliente lee la cadena `precios` (entonces
  se puede retirar), o los teléfonos pasan a leer este endpoint (entonces hay
  que medir su clasificador contra esta respuesta).
