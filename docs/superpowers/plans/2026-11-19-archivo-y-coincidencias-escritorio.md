# Archivo y coincidencias en Ventas Locales (escritorio) Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Que Ventas Locales del escritorio muestre las ventas de Archivo (solo consulta, con galería de fotos), el filtro de origen con conteos y la información de coincidencia del buscador en cada fila.

**Architecture:** El API ya manda `origen`, `coincidencias` (segmentos) y `conteo_origen`; el escritorio solo pinta (regla "lógica en el servidor"). Se extiende el contrato del listado en las capas existentes (DTO -> adapter -> puerto -> hook), se agregan componentes puros de presentación (`TextoResaltado`, motivos, `ArchivoBadge`, `OrigenFiltro`, `ArchivoPanel`) y la fila `VentasTableRow` ramifica por `ORIGEN` sin tocar `FaseCell`/`FaseAnillo`. El detalle de Archivo es un panel lateral nuevo; las ventas de la app siguen abriendo `VentaDetalleModal`.

**Tech Stack:** React + TypeScript, Tauri, shadcn/tailwind, lucide-react (`Archive`), axios (`ventaV2Http`), vitest + Testing Library.

**Spec:** `/Volumes/M2-1TB/Developer/msp-api/docs/superpowers/specs/2026-11-19-ventas-archivo-y-coincidencias-design.md` (§5.3 y §5.4). Mock aprobado (referencia visual; datos falsos): `/private/tmp/claude-501/-Volumes-M2-1TB-Developer-msp-api/e3d3046c-26d0-4968-9472-42a92c6af97a/scratchpad/mock-buscador/project/Main.dc.html`. Repo de trabajo: `/Volumes/M2-1TB/Developer/sistema-cobro-web` (el plan vive en msp-api; no se modifica nada del repo desktop al escribirlo). Rutas de abajo son relativas a `src/modules/ventasLocales/` salvo que empiecen por `src/`.

## Global Constraints

- `FaseCell.tsx` y `FaseAnillo.tsx` **no se modifican**. Las filas de Archivo renderizan `ArchivoBadge` en la columna Fase y **no** llaman `useVentaEventos` (ni montan `FaseCell`).
- Resaltado: segmentos como `<mark>`; **nunca** `dangerouslySetInnerHTML`.
- Exacta: fondo `#dbeafe`, texto `#1e3a8a`, `font-weight: 600`. Aproximada: sin fondo, texto `#1e40af`, subrayado discontinuo `#2563eb`. Chip "aprox.": fondo blanco, borde discontinuo `#93c5fd`, texto `#1e40af`, tooltip = `aproximada_detalle`. **Nada de amarillo.** Modo oscuro: equivalentes azules con contraste >= 4.5:1.
- Etiquetas de motivo por campo coincidente excepto `cliente`; textos exactos: `teléfono`, `folio`, `dirección`, `artículos`. Línea "Coincide en <campo>: ...segmentos..." solo si el campo no es columna visible.
- Archivo: etiqueta "Archivo" con ícono `Archive` (lucide) en lugar del anillo; Situación "Solo consulta"; Folio "—"; tono de fila `#fafaf9` (equivalente oscuro); **sin miniaturas en la fila**; panel lateral solo lectura, **sin botones de acción**; encabezado "Venta del sistema anterior · solo consulta · capturada el <fecha> por <capturada_por>".
- Fotos: leyenda "Foto n de m" + fecha de subida; **no** mostrar la descripción ("IMAGEN N"). 404 `archivo_imagen_no_encontrada` -> placeholder "Foto no disponible".
- Filtro de origen `Todas | App | Archivo` con conteos; `conteo_origen.archivo === null` -> "Archivo —".
- Animaciones cortas (fila 0.2 s, resaltado 0.25 s) y `prefers-reduced-motion: reduce` las anula.
- Fechas en hora de oficina con `src/utils/tiempoDeNegocio.ts` (`enRelojDeNegocio`), nunca `slice` ni zona del navegador.
- Todo texto de UI en español, mínimo, sin punto final en mensajes. Código/identificadores nuevos en inglés cuando el módulo ya lo hace; los DTO del API conservan sus nombres snake_case.
- Contrato HTTP fijo (no inventar campos): listado con `origen` (query `todas|app|archivo`), items con `origen`, `coincidencias[{campo,segmentos[{texto,coincide}],aproximada,recortado}]`, `aproximada_detalle`; respuesta con `conteo_origen {app:number|null, archivo:number|null}`; `GET /v2/ventas/archivo/{id}`; `GET /v2/ventas/archivo/{id}/imagenes/{img_id}`.
- Lint del repo: `eslint --max-warnings 0` (incluye `react-refresh/only-export-components`: un archivo de componente no exporta constantes no-componente).
- No publicar ni hacer release (decide el dueño).

## Review Focus

Entradas/condiciones que el spec implica y ninguna tarea cubriría sola; cada una tiene su prueba en la tarea indicada:

1. API anterior al cambio (sin `origen`/`coincidencias`/`conteo_origen`) -> las filas se tratan como app, sin chips, sin romper (orden de despliegue). Task 1.
2. Texto con `<script>`/`&lt;` dentro de un segmento se pinta como texto literal. Task 4.
3. `campo` desconocido en `coincidencias` (API más nuevo) se ignora sin romper. Task 5.
4. Cliente oculto como columna: el bloque de motivos / "Coincide en" no desaparece. Task 6.
5. Archivo sin fotos, con foto 404, sin lat/long (0 o null), sin teléfono y detalle 404/falla de red: el panel muestra estado claro, no se rompe. Task 8.

---

### Task 1: Contrato del listado (tipos, adapter, puerto)

**Files:**
- Create: `domain/values/Coincidencia.ts` (exportar también desde `domain/values/index.ts`)
- Modify: `src/services/api/getVentasLocales.ts` (`VentaV2DTO`, `ListV2Response`, `VentaLocal`, `adaptVentaV2ToLocal`)
- Modify: `application/dto/BuscarVentasInput.ts`, `application/dto/BuscarVentasOutput.ts`
- Modify: `infrastructure/http/HttpVentasListAdapter.ts`
- Test: `infrastructure/http/HttpVentasListAdapter.test.ts`, `application/__tests__/fakeVentasListPort.ts` (default `conteoOrigen`)

**Interfaces:**
- Produces (`Coincidencia.ts`):
  - `type OrigenVenta = "app" | "archivo"`; `type FiltroOrigen = "todas" | OrigenVenta`
  - `type CampoCoincidencia = "cliente" | "telefono" | "folio" | "direccion" | "articulos"`
  - `interface Segmento { texto: string; coincide: boolean }`
  - `interface Coincidencia { campo: CampoCoincidencia; segmentos: Segmento[]; aproximada: boolean; recortado: boolean }`
  - `interface ConteoOrigen { app: number | null; archivo: number | null }`
- `VentaLocal` gana: `ORIGEN?: OrigenVenta` (ausente = app), `COINCIDENCIAS?: Coincidencia[]`, `APROXIMADA_DETALLE?: string`.
- `BuscarVentasInput.origen?: FiltroOrigen`; `BuscarVentasOutput.conteoOrigen?: ConteoOrigen` (ausente = API viejo).
- Adapter: `params.origen` solo si definido; `situacion`/`sincronizacion`/`microsip_folio` `null` -> `undefined` en `VentaLocal`; campo `campo` desconocido se descarta en el mapeo (`campo` fuera de `CampoCoincidencia` no llega a `VentaLocal`).

- [ ] **Step 1: Write the failing tests** en `HttpVentasListAdapter.test.ts`:

```ts
it("manda origen=archivo como query param y no lo manda si no se pide")
  // get.mock.calls[0][1].params.origen === "archivo"; sin input.origen -> "origen" in params === false
it("mapea origen, coincidencias y aproximada_detalle al VentaLocal")
  // item {origen:"archivo", coincidencias:[{campo:"cliente",segmentos:[{texto:"GARCÍA",coincide:true}],aproximada:false,recortado:false}], aproximada_detalle:"Escribiste “garcia” · se encontró “Gracia”"}
  // -> out.items[0].ORIGEN==="archivo"; COINCIDENCIAS[0].segmentos[0].coincide===true; APROXIMADA_DETALLE igual
it("item de Archivo con situacion/sincronizacion/folio null queda sin esos campos")
  // SITUACION/SINCRONIZACION/MICROSIP_FOLIO === undefined
it("API anterior sin origen/coincidencias/conteo_origen: ORIGEN undefined, COINCIDENCIAS [] y conteoOrigen undefined")
it("devuelve conteoOrigen {app:3, archivo:null} tal cual")
it("descarta coincidencias de un campo desconocido")  // campo:"vendedor" -> COINCIDENCIAS.length===0
```

- [ ] **Step 2: Run** `npx vitest run src/modules/ventasLocales/infrastructure/http/HttpVentasListAdapter.test.ts` — Expected: FAIL (tipos/campos inexistentes).
- [ ] **Step 3: Implement** los tipos y el mapeo (helper local `mapCoincidencias(raw?: CoincidenciaV2[]): Coincidencia[]` en `getVentasLocales.ts`, defensivo ante `undefined`). `VentaV2DTO.origen/coincidencias/aproximada_detalle` opcionales; `ListV2Response.conteo_origen?`.
- [ ] **Step 4: Run** el mismo comando — Expected: PASS; luego `npx tsc --noEmit` sin errores (ajustar `fakeVentasListPort` y cualquier mock de `VentaV2DTO`).
- [ ] **Step 5: Commit** `feat(ventas-locales): contrato de origen y coincidencias en el listado`

### Task 2: Origen en el hook y en los parámetros

**Files:**
- Modify: `src/services/api/getVentasLocales.ts` (`VentasParams.origen?: FiltroOrigen`)
- Modify: `presentation/hooks/useBuscarVentas.ts` (`toBuscarVentasInput`, deps del efecto, estado `conteoOrigen`, retorno)
- Test: `presentation/hooks/useBuscarVentas.test.tsx`

**Interfaces:**
- Consumes: Task 1 (`FiltroOrigen`, `ConteoOrigen`, `BuscarVentasInput.origen`).
- Produces: `UseVentasReturn.conteoOrigen: ConteoOrigen | undefined`; `setParams({origen})` dispara nueva primera página; `loadMore` conserva el `origen` (cursor).

- [ ] **Step 1: Write failing tests**:

```ts
it("reenvía origen al puerto cuando cambia con setParams")
  // fake.buscarCalls.at(-1).input.origen === "archivo" tras act(setParams({origen:"archivo"}))
it("expone conteoOrigen de la última primera página y lo conserva en loadMore")
it("conteoOrigen es undefined con un API anterior")
it("no manda origen por defecto")  // buscarCalls[0].input.origen === undefined
```

- [ ] **Step 2: Run** `npx vitest run src/modules/ventasLocales/presentation/hooks/useBuscarVentas.test.tsx` — Expected: FAIL.
- [ ] **Step 3: Implement**: `origen` en `toBuscarVentasInput` (se manda solo si está definido; `todas` es el default del API) y en el arreglo de dependencias; `setConteoOrigen(out.conteoOrigen)` solo en la primera página.
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas-locales): origen y conteos en useBuscarVentas`

### Task 3: Cliente del detalle de Archivo + imágenes autenticadas

**Files:**
- Create: `src/services/api/getVentaArchivo.ts`, `presentation/hooks/useVentaArchivo.ts`
- Modify: `components/detalle/AuthenticatedImage.tsx` (props opcionales `origen?: "app" | "archivo"` y `textoError?: string`; el default no cambia el comportamiento actual)
- Test: `src/services/api/getVentaArchivo.test.ts`, `presentation/hooks/useVentaArchivo.test.tsx`, `components/detalle/AuthenticatedImage.test.tsx` (nuevo)

**Interfaces:**
- Produces (`getVentaArchivo.ts`):
  - `interface VentaArchivoDTO` con exactamente los campos del contrato (`id, nombre_cliente, telefono, direccion, numero_exterior, colonia, poblacion, ciudad, latitud, longitud, aval, nota, fecha_venta, tipo_venta, plan_texto, precio_total, enganche, parcialidad, frec_pago, dia_cobranza, monto_corto_plazo, plazo_corto_meses, articulos[], combos[], vendedores[], capturada_por, imagenes[{id,mime,fecha_subida}]`); los nullables del contrato como `| null`.
  - `getVentaArchivo(id: string, signal?: AbortSignal): Promise<VentaArchivoDTO>` -> `ventaV2Http.get(`/ventas/archivo/${id}`)`.
  - `rutaImagenArchivo(id: string, imgId: string): string` -> `/ventas/archivo/${id}/imagenes/${imgId}`.
- Produces (`useVentaArchivo.ts`): `useVentaArchivo(id: string | null): { venta: VentaArchivoDTO | null; loading: boolean; error: string | null; reintentar: () => void }` (aborta al cambiar de id; no pide con `id === null`).
- `AuthenticatedImage` con `origen="archivo"` pide `rutaImagenArchivo` y su llave de caché lleva prefijo `archivo:`; en error muestra `textoError` (por defecto sigue solo el ícono).

- [ ] **Step 1: Write failing tests**:

```ts
// getVentaArchivo.test.ts
it("pide GET /ventas/archivo/{id}")
it("rutaImagenArchivo arma /ventas/archivo/{id}/imagenes/{img}")
// useVentaArchivo.test.tsx
it("no hace petición con id null")
it("cambia de id y descarta la respuesta de la anterior (abort)")
it("expone error y reintentar vuelve a pedir")
// AuthenticatedImage.test.tsx
it("origen archivo pide la ruta de archivo")                       // ventaV2Http.get llamado con "/ventas/archivo/v1/imagenes/i1"
it("sin origen sigue pidiendo /ventas/{id}/imagenes/{img}")         // regresión del comportamiento actual
it("404 con textoError muestra 'Foto no disponible'")
it("sin textoError el error sigue siendo solo el ícono")
```

- [ ] **Step 2: Run** `npx vitest run src/services/api/getVentaArchivo.test.ts src/modules/ventasLocales/presentation/hooks/useVentaArchivo.test.tsx src/modules/ventasLocales/components/detalle/AuthenticatedImage.test.tsx` — Expected: FAIL.
- [ ] **Step 3: Implement** lo anterior. `fetchImage` recibe la ruta ya armada; mantener el límite de 4 en vuelo.
- [ ] **Step 4: Run** mismo comando + `npx vitest run src/modules/ventasLocales/components/detalle` — Expected: PASS (los tests existentes del detalle siguen verdes).
- [ ] **Step 5: Commit** `feat(ventas-locales): detalle e imágenes de Archivo`

### Task 4: Paleta de coincidencia, CSS y `TextoResaltado`

**Files:**
- Create: `components/coincidencia/paleta.ts` (`PALETA_COINCIDENCIA = { claro: {...}, oscuro: {...} }` con hex y `contraste(a, b): number`), `components/coincidencia/TextoResaltado.tsx`
- Modify: `src/index.css` (clases `.coincide`, `.coincide-aprox`, `.coincide-chip`, `.fila-aparece`, `@keyframes`, variantes `.dark`, bloque `@media (prefers-reduced-motion: reduce)`)
- Test: `components/coincidencia/paleta.test.ts`, `components/coincidencia/TextoResaltado.test.tsx`

**Interfaces:**
- Produces: `TextoResaltado({ segmentos, aproximada, texto }: { segmentos?: Segmento[]; aproximada?: boolean; texto: string })` — sin `segmentos` pinta `texto` plano; con segmentos pinta `<mark class="coincide">` (exacta) o `<mark class="coincide-aprox">` (aproximada) para los `coincide:true` y `<span>` para el resto. El `texto` es el respaldo cuando el campo no coincidió.
- Colores claro: exacta `bg #dbeafe / fg #1e3a8a`, aprox `fg #1e40af / línea #2563eb`, chip `borde #93c5fd / fg #1e40af`. Oscuro: exacta `bg #1e3a8a / fg #dbeafe`, aprox `fg #93c5fd / línea #60a5fa`, chip `borde #3b82f6 / fg #93c5fd` (valores iniciales; el test de contraste manda).

- [ ] **Step 1: Write failing tests**:

```ts
// paleta.test.ts
it("cada par texto/fondo cumple contraste >= 4.5 en claro y oscuro")   // exacta, aprox sobre card (#ffffff / #0a0a0a), chip
it("la paleta clara es la del spec")                                    // '#dbeafe','#1e3a8a','#1e40af','#2563eb','#93c5fd'
it("index.css declara los mismos hex y no usa amarillo")                // lee src/index.css con fs; contiene cada hex; no contiene '#fde' ni 'yellow'
it("index.css anula las animaciones bajo prefers-reduced-motion")       // /prefers-reduced-motion:\s*reduce/ y animation: none
// TextoResaltado.test.tsx
it("pinta los segmentos coincide:true como <mark> exacta con peso 600")
it("aproximada usa la clase coincide-aprox y no la exacta")
it("un segmento con <script>alert(1)</script> se pinta como texto, sin elementos script")  // container.querySelector("script") === null; textContent contiene el literal
it("sin segmentos pinta el texto plano sin <mark>")
it("segmentos vacíos o texto vacío no rompen")
```

- [ ] **Step 2: Run** `npx vitest run src/modules/ventasLocales/components/coincidencia` — Expected: FAIL.
- [ ] **Step 3: Implement**. La paleta es la fuente del test; `index.css` repite los hex (el test los cruza). `font-weight: 600` en `.coincide` vía CSS y comprobado por clase en el test del componente.
- [ ] **Step 4: Run** mismo comando — Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas-locales): resaltado de coincidencias con paleta azul`

### Task 5: Lógica de motivos y "Coincide en"

**Files:**
- Create: `components/coincidencia/coincidencias.ts`, `components/coincidencia/CoincidenciaMotivos.tsx`
- Test: `components/coincidencia/coincidencias.test.ts`, `components/coincidencia/CoincidenciaMotivos.test.tsx`

**Interfaces:**
- Consumes: Task 4 (`TextoResaltado`), Task 1 (tipos), `ColumnId` de `components/columns.ts`.
- Produces (`coincidencias.ts`):
  - `COLUMNA_DE_CAMPO: Record<CampoCoincidencia, ColumnId | null>` = `{ cliente: "cliente", telefono: "telefono", folio: "microsipFolio", direccion: "direccion", articulos: null }`
  - `ETIQUETA_MOTIVO: Record<Exclude<CampoCoincidencia,"cliente">, string>` = `{ telefono: "teléfono", folio: "folio", direccion: "dirección", articulos: "artículos" }`
  - `coincidenciaDe(venta: VentaLocal, campo: CampoCoincidencia): Coincidencia | undefined`
  - `motivosDe(venta: VentaLocal): Array<Exclude<CampoCoincidencia,"cliente">>` (campos con coincidencia, sin `cliente`, orden estable del contrato, sin duplicados)
  - `coincidenciasOcultas(venta: VentaLocal, visibles: ColumnId[]): Coincidencia[]` (campo sin columna o con columna no visible)
  - `columnaDelBloque(visibles: ColumnId[]): ColumnId | undefined` -> `"cliente"` si está visible; si no, la primera visible.
  - `CoincidenciaMotivos({ venta, visibleColumns }: {...})`: chips de motivo, chip "aprox." (con `title={venta.APROXIMADA_DETALLE}`) si alguna coincidencia es `aproximada`, y la línea "Coincide en <b>campo</b>: segmentos" por cada coincidencia oculta (usa `TextoResaltado`). No renderiza nada si `COINCIDENCIAS` está vacío o ausente.

- [ ] **Step 1: Write failing tests**:

```ts
// coincidencias.test.ts
it("motivosDe omite cliente y respeta el orden del contrato")
it("motivosDe ignora campos desconocidos y duplicados")
it("coincidenciasOcultas incluye articulos siempre (no es columna)")
it("coincidenciasOcultas incluye direccion solo si la columna direccion no está visible")
it("columnaDelBloque cae a la primera columna visible si cliente está oculta")
it("columnaDelBloque con 0 columnas visibles devuelve undefined")
// CoincidenciaMotivos.test.tsx
it("chip por motivo con los textos 'teléfono','folio','dirección','artículos'")
it("chip aprox. con title igual a aproximada_detalle")
it("línea 'Coincide en artículos:' con el segmento resaltado como <mark>")
it("no muestra 'Coincide en dirección' si la columna dirección es visible")
it("sin coincidencias no renderiza nada")
```

- [ ] **Step 2: Run** `npx vitest run src/modules/ventasLocales/components/coincidencia` — Expected: FAIL.
- [ ] **Step 3: Implement** (funciones puras en `.ts`; componente en `.tsx`).
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas-locales): motivos y línea Coincide en`

### Task 6: Fila de la tabla (badge Archivo, Solo consulta, resaltado)

**Files:**
- Create: `components/ArchivoBadge.tsx`
- Modify: `components/VentasTableRow.tsx` (casos `fase`, `cliente`, `telefono`, `direccion`, `microsipFolio`, `situacion`; tono de fila), `lib/rowBackground.ts` (`rowBackground(zebra, hovered, archivo = false)`; tokens en `src/index.css`), `components/VentasTable.tsx` (cebra intacta; pasa `visibleColumns`, ya existente)
- Test: `components/VentasTableRow.test.tsx`, `components/ArchivoBadge.test.tsx`, test de `rowBackground`

**Interfaces:**
- Consumes: Task 4-5.
- Produces: `ArchivoBadge({ className }: { className?: string })` -> pill "Archivo" con `<Archive aria-hidden />`.
- Comportamiento de `VentasTableRow` (`venta.ORIGEN === "archivo"`):
  - `fase`: `ArchivoBadge` (no `FaseCell`); `situacion`: texto "Solo consulta"; `microsipFolio`: "—"; fondo `rowBackground(zebra, hovered, true)` (hover conserva el de hover de la app).
  - `cliente`: el nombre es un `<button>` (clase tipo enlace, `onClick` -> `onViewDetails`) para Archivo; para app sigue como `<span>`. Texto resaltado con la coincidencia `cliente`; debajo (en `columnaDelBloque`) `CoincidenciaMotivos`.
  - `telefono`/`direccion`/`microsipFolio`: si hay coincidencia de ese campo, se pinta con `TextoResaltado` (texto del API, sin `formatPhone`); si no, igual que hoy.
  - Filas de app sin `COINCIDENCIAS`: render idéntico al actual (los tests existentes siguen verdes sin cambios).
  - Animación `fila-aparece` en `<tr>` (clase de Task 4).

- [ ] **Step 1: Write failing tests** (en `VentasTableRow.test.tsx`; `vi.mock("../presentation/hooks/useVentaEventos")` como en `FaseCell.test.tsx`):

```ts
it("fila de Archivo muestra el badge Archivo y NO llama useVentaEventos")   // mockUseVentaEventos not called; getByText("Archivo")
it("fila de app sigue montando FaseCell")                                   // mock llamado 1 vez
it("Archivo: Situación 'Solo consulta' y Folio '—'")
it("Archivo: no renderiza ninguna <img> (sin miniaturas)")
it("clic en el nombre de Archivo llama onViewDetails")
it("resalta con <mark> el segmento coincidente del cliente")
it("muestra chip 'teléfono' y resalta el teléfono cuando campo=telefono")
it("muestra 'Coincide en artículos' aunque no sea columna")
it("con cliente oculto el bloque de motivos aparece en la primera columna visible")
it("tono de fila de Archivo distinto al de la app y token propio en hover")  // rowBackground(false,false,true) !== rowBackground(false,false)
it("fila de app sin coincidencias no renderiza <mark> ni chips")
// ArchivoBadge.test.tsx
it("renderiza 'Archivo' con ícono aria-hidden")
```

- [ ] **Step 2: Run** `npx vitest run src/modules/ventasLocales/components/VentasTableRow.test.tsx src/modules/ventasLocales/components/ArchivoBadge.test.tsx` — Expected: FAIL.
- [ ] **Step 3: Implement** ramificando por `venta.ORIGEN === "archivo"`; no tocar `FaseCell*`.
- [ ] **Step 4: Run** mismo comando + `npx vitest run src/modules/ventasLocales/components` — Expected: PASS (incluye `FaseCell.test.tsx` sin cambios).
- [ ] **Step 5: Commit** `feat(ventas-locales): filas de Archivo y coincidencias en la tabla`

### Task 7: Filtro de origen con conteos

**Files:**
- Create: `components/OrigenFiltro.tsx`
- Test: `components/OrigenFiltro.test.tsx`

**Interfaces:**
- Produces: `OrigenFiltro({ value, conteo, onChange }: { value: FiltroOrigen; conteo?: ConteoOrigen; onChange: (o: FiltroOrigen) => void })` — grupo `role="group" aria-label="Origen"` con tres botones `aria-pressed`: `Todas {app+archivo}`, `App {app}`, `Archivo {archivo}`. `archivo === null` -> "Archivo —"; `app === null` -> "App —"; `todas` con algún null -> sin número; sin `conteo` (API viejo) -> solo etiquetas, sin números.

- [ ] **Step 1: Write failing tests**:

```ts
it("muestra Todas 8, App 5, Archivo 3 y marca el activo con aria-pressed")
it("archivo null muestra 'Archivo —' y el botón sigue habilitado")
it("Todas no suma si algún conteo es null")
it("sin conteo muestra solo las etiquetas")
it("clic llama onChange con 'app' | 'archivo' | 'todas'")
```

- [ ] **Step 2: Run** `npx vitest run src/modules/ventasLocales/components/OrigenFiltro.test.tsx` — Expected: FAIL.
- [ ] **Step 3: Implement** con botones segmentados (estilo del mock: contenedor `bg-muted`, activo `bg-card` con borde).
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas-locales): filtro de origen Todas/App/Archivo`

### Task 8: Panel de detalle de Archivo (solo lectura)

**Files:**
- Create: `components/archivo/ArchivoPanel.tsx`, `components/archivo/ArchivoGaleria.tsx`, `components/archivo/formatoArchivo.ts`
- Test: `components/archivo/ArchivoPanel.test.tsx`, `components/archivo/ArchivoGaleria.test.tsx`, `components/archivo/formatoArchivo.test.ts`

**Interfaces:**
- Consumes: Task 3 (`useVentaArchivo`, `VentaArchivoDTO`, `AuthenticatedImage origen="archivo"`), Task 4 (animación `.panel-aparece` en `index.css`), `MapSimple` (`@/components/MapSimple`, mismo uso que `detalle/VentaUbicacionTab.tsx`), `ArchivoBadge`.
- Produces:
  - `ArchivoPanel({ ventaId, onClose }: { ventaId: string; onClose: () => void })` — `<aside aria-label="Detalle de venta de Archivo">`; encabezado (badge, nombre, línea de solo consulta), `ArchivoGaleria`, datos (dirección armada con calle + número exterior + colonia/población/ciudad, teléfono, artículos con cantidad, plan = `plan_texto`, vendedores / capturada por, nota, aval), mapa solo si lat/long válidos y no ambos 0. Único botón: cerrar (`aria-label="Cerrar detalle"`). Estados: cargando (skeleton), error con "Reintentar".
  - `ArchivoGaleria({ ventaId, imagenes }: { ventaId: string; imagenes: VentaArchivoDTO["imagenes"] })` — visor grande, botones `aria-label` "Foto anterior"/"Foto siguiente" (circulares, deshabilitados en los extremos), leyenda "Foto n de m", "subida <fecha>", tira de miniaturas (`aria-label="Ver foto n"`, la actual con `aria-current`); sin fotos: "Sin fotos". Flechas del teclado izquierda/derecha cambian de foto. Foto con error: "Foto no disponible".
  - `formatoArchivo.ts`: `fechaHoraOficina(iso: string): string` -> `dd/MM/yyyy HH:mm` vía `enRelojDeNegocio`; `direccionCompleta(v): string`; `lineaSoloConsulta(v): string` = `Venta del sistema anterior · solo consulta · capturada el <fecha> por <capturada_por>`.

- [ ] **Step 1: Write failing tests** (mockear `useVentaArchivo` y `AuthenticatedImage`):

```ts
// formatoArchivo.test.ts
it("fechaHoraOficina convierte 2026-02-03T22:05:00Z a '03/02/2026 16:05'")   // hora de oficina, no UTC
it("direccionCompleta omite número y colonia vacíos sin dejar comas sueltas")
// ArchivoGaleria.test.tsx
it("muestra 'Foto 1 de 3' y la fecha de subida, y no la descripción")
it("siguiente/anterior cambian la foto y se deshabilitan en los extremos")
it("clic en la miniatura 3 muestra 'Foto 3 de 3'")
it("sin imágenes muestra 'Sin fotos' y ningún botón anterior/siguiente")
it("pasa textoError 'Foto no disponible' a la imagen")
it("flecha derecha del teclado avanza")
// ArchivoPanel.test.tsx
it("muestra la línea 'Venta del sistema anterior · solo consulta · capturada el … por …'")
it("no tiene botones de acción: solo 'Cerrar detalle' y los de la galería")  // getAllByRole('button') nombres ⊆ permitidos
it("sin latitud/longitud (null o 0,0) no renderiza el mapa")
it("con teléfono null y plan_texto '—' no rompe y muestra '—'")
it("detalle 404/falla de red muestra el error y 'Reintentar' vuelve a pedir")
it("cargando muestra skeleton")
it("cerrar llama onClose")
```

- [ ] **Step 2: Run** `npx vitest run src/modules/ventasLocales/components/archivo` — Expected: FAIL.
- [ ] **Step 3: Implement**. Layout del mock: `flex: 1 1 380px; max-width: 520px`; visor `bg` cálido, miniaturas cuadradas pequeñas **solo aquí**.
- [ ] **Step 4: Run** — Expected: PASS.
- [ ] **Step 5: Commit** `feat(ventas-locales): panel de detalle de Archivo con galería`

### Task 9: Cableado de la pantalla

**Files:**
- Modify: `VentasLocales.tsx` (estado `archivoSeleccionadoId`, ramificar `handleViewDetails` por origen, panel junto a la tabla, `OrigenFiltro` en la fila de filtros, `hasFilters`/`handleClearFilters` con `origen`, placeholder de búsqueda), `components/VentasSearchBar.tsx` (placeholder "Buscar cliente, teléfono, dirección, artículo..."), `components/VentasTable.tsx` (`onViewDetails: (venta: VentaLocal) => void` para saber el origen; actualizar test/consumidores), `components/index.ts` si aplica
- Test: `VentasLocales.test.tsx` (nuevo, hook/puerto simulados) y `components/VentasTable` (si existe test, actualizarlo)

**Interfaces:**
- Consumes: Tasks 2, 6, 7, 8.
- Comportamiento: clic en fila/nombre de **app** -> `VentaDetalleModal` (como hoy, sin cambios); de **Archivo** -> `ArchivoPanel` lateral (no modal); abrir otra fila de Archivo reemplaza el panel; cerrar lo oculta; cambiar el filtro de origen no cierra el panel; `Limpiar filtros` restablece `origen` a `todas`; `origen !== "todas"` cuenta en `hasFilters`; `?ventaId=` (deep link) sigue abriendo el modal de app. `origen` **no** se guarda en las vistas (`views.ts` sin cambios; documentado en un comentario).

- [ ] **Step 1: Write failing tests**:

```ts
it("clic en venta de app abre VentaDetalleModal y no el panel")
it("clic en venta de Archivo abre ArchivoPanel y no el modal")
it("abrir otra venta de Archivo reemplaza el panel")
it("elegir 'Archivo' en OrigenFiltro llama setParams({origen:'archivo'})")
it("cambiar el origen con el panel abierto no lo cierra")
it("limpiar filtros restablece origen a 'todas'")
it("con conteoOrigen.archivo null el filtro muestra 'Archivo —'")
it("el deep link ?ventaId= sigue abriendo el modal de app")
```

- [ ] **Step 2: Run** `npx vitest run src/modules/ventasLocales/VentasLocales.test.tsx` — Expected: FAIL.
- [ ] **Step 3: Implement** el cableado; la tabla y el panel comparten un contenedor `flex` (el panel se apila bajo la tabla en anchos chicos, como el `flex-wrap` del mock).
- [ ] **Step 4: Run** `npx vitest run src/modules/ventasLocales` — Expected: PASS toda la carpeta.
- [ ] **Step 5: Commit** `feat(ventas-locales): Archivo y filtro de origen en la pantalla`

### Task 10: Verificación final

**Files:** ninguno nuevo.

- [ ] **Step 1:** `npx tsc --noEmit` — Expected: sin errores.
- [ ] **Step 2:** `npx eslint <todos los archivos tocados/creados por las Tasks 1-9> --max-warnings 0` — Expected: 0 problemas (`git status --short` del repo desktop da la lista; ignorar los cambios ajenos de `failedIntents`).
- [ ] **Step 3:** `npm test` — Expected: todo verde, incluidos `FaseCell.test.tsx` y `fase*.test.ts` sin modificar (`git diff --stat -- src/modules/ventasLocales/components/FaseCell.tsx src/modules/ventasLocales/components/FaseAnillo.tsx` vacío).
- [ ] **Step 4:** `npm run build` — Expected: `tsc && vite build` termina sin errores.
- [ ] **Step 5:** Revisar a mano contra el mock (`Main.dc.html`): colores del resaltado, badge Archivo, tono `#fafaf9`, panel sin botones de acción, fundidos y `prefers-reduced-motion`; informar lo que **no** se pudo medir (el API real y las fotos reales no existen en dev hasta que el API se despliegue). No publicar ni hacer release.

---

## Self-review (hecho)

- **Cobertura del spec §5.3/§5.4:** badge y no `useVentaEventos` (T6), Situación/Folio/tono (T6), sin miniaturas (T6/T8), panel (T8), colores (T4), coincidencias en todas las filas (T5/T6), filtro de origen con conteos y "Archivo —" (T7/T9), animaciones y reduced-motion (T4/T6/T8), app sigue en `VentaDetalleModal` (T9), §5.4-4 y -6 (conteos vienen del API; null -> "—") (T1/T7).
- **Consistencia de tipos:** `Coincidencia`, `ConteoOrigen`, `FiltroOrigen` definidos en T1 y usados igual en T2-T9; `AuthenticatedImage origen/textoError` (T3) usados en T8; `rowBackground(zebra, hovered, archivo)` (T6).
- **Review Focus:** 1->T1, 2->T4, 3->T1/T5, 4->T6, 5->T8.
- **Proporción:** firmas, nombres de prueba y valores del spec; sin cuerpos.
