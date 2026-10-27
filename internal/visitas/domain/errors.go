// Package domain holds the visitas module's aggregate and sentinel errors.
// It depends only on the standard library, uuid, golang.org/x/text/unicode/norm,
// and platform/{apperror,audit} — never on app, infra, or other modules.
package domain

import "github.com/abdimuy/msp-api/internal/platform/apperror"

// Sentinel errors for the visitas domain. All are produced via apperror.New*
// constructors so they participate in the typed error model and so the
// err113 linter does not flag them.
//
// Error codes are snake_case English; messages are lowercase Spanish without
// a trailing period, per project conventions.
var (
	// ErrVisitaIDRequerido is returned when the client-provided UUID is the
	// zero value. The ID doubles as the idempotency key end-to-end (mobile
	// app generates it, the repo — Task 2 — rejects a duplicate insert with
	// ErrVisitaYaExiste).
	ErrVisitaIDRequerido = apperror.NewValidation(
		"visita_id_requerido",
		"el id de la visita es obligatorio",
	)

	// ErrVisitaClienteRequerido is returned when ClienteID is non-positive.
	ErrVisitaClienteRequerido = apperror.NewValidation(
		"visita_cliente_requerido",
		"el cliente de la visita es obligatorio",
	)

	// ErrVisitaCobradorRequerido is returned when the cobrador name is blank
	// after trimming.
	ErrVisitaCobradorRequerido = apperror.NewValidation(
		"visita_cobrador_requerido",
		"el nombre del cobrador es obligatorio",
	)

	// ErrVisitaCobradorDemasiadoLargo is returned when the cobrador name
	// exceeds MSP_VISITAS.COBRADOR's column width (VARCHAR(150)).
	ErrVisitaCobradorDemasiadoLargo = apperror.NewValidation(
		"visita_cobrador_demasiado_largo",
		"el nombre del cobrador es demasiado largo",
	)

	// ErrVisitaTipoRequerido is returned when tipoVisita is blank after
	// trimming.
	ErrVisitaTipoRequerido = apperror.NewValidation(
		"visita_tipo_requerido",
		"el tipo de visita es obligatorio",
	)

	// ErrVisitaTipoDemasiadoLargo is returned when tipoVisita exceeds
	// MSP_VISITAS.TIPO_VISITA's column width (VARCHAR(100)).
	ErrVisitaTipoDemasiadoLargo = apperror.NewValidation(
		"visita_tipo_demasiado_largo",
		"el tipo de visita es demasiado largo",
	)

	// ErrVisitaTipoInvalido is returned by ParseTipoVisita — and therefore by
	// NewVisita, the WRITE path — when tipoVisita is not in the closed
	// catalogue declared in tipo_visita.go. It is a validation error, so it
	// surfaces as a 422 with a distinguishable code and never as a 500: a
	// client sending an unknown literal gets an actionable answer.
	//
	// The READ path never produces this. RehydrateVisita does not validate, so
	// a legacy row holding a value outside the catalogue still loads cleanly.
	ErrVisitaTipoInvalido = apperror.NewValidation(
		"visita_tipo_invalido",
		"el tipo de visita no está en el catálogo permitido",
	)

	// ErrVisitaNotaDemasiadoLarga is returned when nota exceeds
	// MSP_VISITAS.NOTA's column width (VARCHAR(10000)).
	ErrVisitaNotaDemasiadoLarga = apperror.NewValidation(
		"visita_nota_demasiado_larga",
		"la nota de la visita es demasiado larga",
	)

	// ErrVisitaFechaRequerida is returned when fecha is the zero time.Time.
	ErrVisitaFechaRequerida = apperror.NewValidation(
		"visita_fecha_requerida",
		"la fecha de la visita es obligatoria",
	)

	// ErrVisitaFechaFutura is returned when fecha is more than
	// fechaFuturaTolerancia ahead of the reference "now". Old dates are
	// ALWAYS accepted — an offline visit may be uploaded days later, and
	// rejecting it would be data loss.
	ErrVisitaFechaFutura = apperror.NewValidation(
		"visita_fecha_futura",
		"la fecha de la visita no puede ser futura",
	)

	// ErrVisitaStringCaracteresInvalidos is returned by validateSafeChars
	// when a string contains characters that would corrupt persistence.
	ErrVisitaStringCaracteresInvalidos = apperror.NewValidation(
		"visita_string_caracteres_invalidos",
		"el texto contiene caracteres no permitidos",
	)

	// ErrVisitaYaExiste is returned by CrearVisita (app/repo layer, Task 2)
	// when a visita with the same client-provided ID already exists in
	// MSP_VISITAS (idempotency collision). Declared here — a sentinel error
	// belongs with the aggregate it protects — but no logic in this package
	// produces it; there is nothing to check against without a repository.
	ErrVisitaYaExiste = apperror.NewConflict(
		"visita_ya_existe",
		"la visita con ese id ya existe",
	)

	// ErrVisitaNoEncontrada is returned by the repo's FindByID (Task 2) when no
	// row matches the given ID.
	ErrVisitaNoEncontrada = apperror.NewNotFound(
		"visita_not_found",
		"no se encontró la visita",
	)

	// ErrImagenNoEncontrada: la imagen no existe o no es de ESA visita. Las
	// dos se responden igual (404) para no revelar fotos de otra visita.
	ErrImagenNoEncontrada = apperror.NewNotFound(
		"visita_imagen_no_encontrada",
		"imagen no encontrada",
	)

	// ─── Campos base INTEGER (E-VIS-045, E-VIS-046) ─────────────────────────.
	//
	// CLIENTE_ID, COBRADOR_ID, FORMA_COBRO_ID, ZONA_CLIENTE_ID e
	// IMPTE_DOCTO_CC_ID son INTEGER (int32) en MSP_VISITAS. Un valor que no
	// cabe llegaba al INSERT y el servidor lo rechazaba (-303): HTTP 500, que
	// el teléfono reintenta para siempre. Un dato que nunca va a caber es un
	// 422 con su código, resguardado en la bandeja. Un código por campo porque
	// la respuesta HTTP solo lleva el código, no el campo.

	// ErrVisitaClienteIDFueraDeRango: cliente_id > MaxInt32 (<= 0 sigue siendo
	// ErrVisitaClienteRequerido).
	ErrVisitaClienteIDFueraDeRango = apperror.NewValidation(
		"visita_cliente_id_out_of_range",
		"el id del cliente no es válido",
	)

	// ErrVisitaCobradorIDFueraDeRango: cobrador_id fuera de int32.
	ErrVisitaCobradorIDFueraDeRango = apperror.NewValidation(
		"visita_cobrador_id_out_of_range",
		"el id del cobrador no es válido",
	)

	// ErrVisitaFormaCobroIDFueraDeRango: forma_cobro_id fuera de int32.
	ErrVisitaFormaCobroIDFueraDeRango = apperror.NewValidation(
		"visita_forma_cobro_id_out_of_range",
		"la forma de cobro no es válida",
	)

	// ErrVisitaZonaClienteIDFueraDeRango: zona_cliente_id fuera de int32.
	ErrVisitaZonaClienteIDFueraDeRango = apperror.NewValidation(
		"visita_zona_cliente_id_out_of_range",
		"la zona del cliente no es válida",
	)

	// ErrVisitaImpteDoctoCCIDFueraDeRango: impte_docto_cc_id fuera de int32.
	ErrVisitaImpteDoctoCCIDFueraDeRango = apperror.NewValidation(
		"visita_impte_docto_cc_id_out_of_range",
		"el pago vinculado a la visita no es válido",
	)

	// ─── Compromiso (promesa y cita, spec §5.2.2) ──────────────────────────.

	// ErrFechaCivilInvalida: la cadena no es exactamente "YYYY-MM-DD" con un
	// día que existe. Interno de ParseFechaCivil; los bloques lo traducen al
	// código de su campo (ErrVisitaPromesaFechaInvalida, ErrVisitaCitaInvalida).
	ErrFechaCivilInvalida = apperror.NewValidation(
		"fecha_civil_invalida",
		"la fecha no es válida",
	)

	// ErrHoraCivilInvalida: la cadena no es exactamente "HH:MM" en 00:00–23:59.
	ErrHoraCivilInvalida = apperror.NewValidation(
		"hora_civil_invalida",
		"la hora no es válida",
	)

	// ErrVisitaPromesaFechaInvalida: promesa_fecha no es "YYYY-MM-DD" válida.
	ErrVisitaPromesaFechaInvalida = apperror.NewValidation(
		"visita_promesa_fecha_invalida",
		"la fecha de la promesa no es válida",
	)

	// ErrVisitaPromesaIncompleta: llegó algún promesa_* sin promesa_fecha
	// (DA-16: una promesa sin fecha no es compromiso).
	ErrVisitaPromesaIncompleta = apperror.NewValidation(
		"visita_promesa_incompleta",
		"la promesa necesita fecha",
	)

	// ErrVisitaPromesaMontoInvalido: promesa_monto_centavos <= 0.
	ErrVisitaPromesaMontoInvalido = apperror.NewValidation(
		"visita_promesa_monto_invalido",
		"el monto prometido debe ser mayor a cero",
	)

	// ErrVisitaPromesaVentaInvalida: promesa_venta_id <= 0 o que no cabe en
	// INTEGER (> MaxInt32; PROMESA_VENTA_ID es int32).
	ErrVisitaPromesaVentaInvalida = apperror.NewValidation(
		"visita_promesa_venta_invalida",
		"la venta de la promesa no es válida",
	)

	// ErrVisitaCitaIncompleta: llegó cita_hora sin cita_fecha.
	ErrVisitaCitaIncompleta = apperror.NewValidation(
		"visita_cita_incompleta",
		"la hora de la cita necesita fecha",
	)

	// ErrVisitaCitaInvalida: cita_fecha o cita_hora mal formadas.
	ErrVisitaCitaInvalida = apperror.NewValidation(
		"visita_cita_invalida",
		"la fecha u hora de la cita no es válida",
	)

	// ErrVisitaCompromisoDistinto: reenvío del mismo id con un bloque presente
	// en el servidor y DISTINTO en la petición (tabla 5.2.3). 422 y no 409 por
	// DA-1: un 409 el teléfono lo reintenta para siempre; con 422 suelta, la
	// petición queda resguardada y la oficina decide.
	ErrVisitaCompromisoDistinto = apperror.NewValidation(
		"visita_compromiso_distinto",
		"esta visita ya tiene otro compromiso registrado",
	)

	// ─── Tarea de oficina (spec §6.1, §6.2; plan P3 Tarea 3) ────────────────.

	// ErrTareaIDRequerido: el UUID de la tarea es cero. Lo genera el
	// escritorio al abrir el formulario y es la llave de idempotencia.
	ErrTareaIDRequerido = apperror.NewValidation(
		"tarea_id_requerido",
		"el id de la tarea es obligatorio",
	)

	// ErrTareaVentaInvalida: venta_id <= 0 o fuera de INTEGER (int32).
	ErrTareaVentaInvalida = apperror.NewValidation(
		"tarea_venta_invalida",
		"la venta de la tarea no es válida",
	)

	// ErrTareaClienteInvalido: cliente_id <= 0 o fuera de int32.
	ErrTareaClienteInvalido = apperror.NewValidation(
		"tarea_cliente_invalido",
		"el cliente de la tarea no es válido",
	)

	// ErrTareaZonaInvalida: zona_cliente_id <= 0 o fuera de int32.
	ErrTareaZonaInvalida = apperror.NewValidation(
		"tarea_zona_invalida",
		"la zona de la tarea no es válida",
	)

	// ErrTareaUsuarioRequerido: el usuario que asigna es cero.
	ErrTareaUsuarioRequerido = apperror.NewValidation(
		"tarea_usuario_requerido",
		"el usuario que asigna la tarea es obligatorio",
	)

	// ErrTareaFechaInvalida: la fecha no es "YYYY-MM-DD" con un día que existe.
	ErrTareaFechaInvalida = apperror.NewValidation(
		"tarea_fecha_invalida",
		"la fecha de la tarea no es válida",
	)

	// ErrTareaFechaPasada: la fecha es anterior a hoy (civil). La oficina
	// está en línea y corrige en el acto (spec §6.2).
	ErrTareaFechaPasada = apperror.NewValidation(
		"tarea_fecha_pasada",
		"la fecha de la tarea ya pasó",
	)

	// ErrTareaHoraInvalida: la hora no es "HH:MM" en 00:00–23:59.
	ErrTareaHoraInvalida = apperror.NewValidation(
		"tarea_hora_invalida",
		"la hora de la tarea no es válida",
	)

	// ErrTareaNotaDemasiadoLarga: la nota pasa de 500 caracteres
	// (MSP_TAREAS_VISITA.NOTA es VARCHAR(500) UTF8).
	ErrTareaNotaDemasiadoLarga = apperror.NewValidation(
		"tarea_nota_demasiado_larga",
		"la nota no puede pasar de 500 caracteres",
	)

	// ErrTareaReemplazaASiMisma: reemplaza_a es el mismo id de la tarea.
	ErrTareaReemplazaASiMisma = apperror.NewValidation(
		"tarea_reemplaza_a_si_misma",
		"la tarea no puede reemplazarse a sí misma",
	)

	// ErrTareaContenidoDistinto: el mismo id ya existe con otro contenido
	// (Tarea.MismoContenido). 422: el escritorio no reintenta.
	ErrTareaContenidoDistinto = apperror.NewValidation(
		"tarea_contenido_distinto",
		"esta tarea ya existe con otros datos",
	)

	// ErrTareaYaExisteSinComparar: el INSERT chocó con la llave primaria pero
	// la tarea guardada no se pudo leer para compararla (E-VIS-107). 409: el
	// escritorio reintenta con el mismo id y cae en la regla de reenvío (201
	// si es el mismo contenido, tarea_contenido_distinto si no). Nunca sale el
	// sentinel interno del repositorio.
	ErrTareaYaExisteSinComparar = apperror.NewConflict(
		"tarea_already_exists",
		"la tarea ya existe",
	)

	// ErrTareaReemplazaInexistente: reemplaza_a no es una tarea guardada. Lo
	// produce la capa de aplicación, que es la que puede buscarla.
	ErrTareaReemplazaInexistente = apperror.NewValidation(
		"tarea_reemplaza_inexistente",
		"la tarea que se reemplaza no existe",
	)

	// ErrTareaVentaNoEncontrada: la venta no existe en Microsip. Lo produce la
	// capa de aplicación.
	ErrTareaVentaNoEncontrada = apperror.NewValidation(
		"tarea_venta_no_encontrada",
		"la venta no existe",
	)

	// ErrTareaNoEncontrada: cancelar una tarea que no existe (404).
	ErrTareaNoEncontrada = apperror.NewNotFound(
		"tarea_no_encontrada",
		"la tarea no existe",
	)

	// ─── Imagen (hija de Visita) ───────────────────────────────────────────.

	// ErrImagenIDRequerido is returned when the imagen UUID is the zero value.
	// Every imagen carries an id because that id is what makes a retry
	// idempotent per image: the phone sends the same UUID again and the row is
	// recognized instead of duplicated.
	ErrImagenIDRequerido = apperror.NewValidation(
		"visita_imagen_id_requerido",
		"el id de la imagen es obligatorio",
	)

	// ErrImagenMimeNoPermitido is returned for a MIME outside the whitelist
	// declared in imagen_storage.go (image/jpeg, image/png, image/gif,
	// image/webp, application/pdf). A validation error, so a phone sending an
	// unexpected type gets a distinguishable 4xx and never a 500.
	ErrImagenMimeNoPermitido = apperror.NewValidation(
		"visita_imagen_mime_no_permitido",
		"tipo de archivo no permitido",
	)

	// ErrImagenSizeBytesNegativo is returned for a negative declared size.
	// There is deliberately NO upper bound — see AdjuntarImagenParams.
	ErrImagenSizeBytesNegativo = apperror.NewValidation(
		"visita_imagen_size_bytes_negativo",
		"tamaño de archivo inválido",
	)

	// ErrImagenDescripcionDemasiadoLarga is returned when the per-image note
	// exceeds MSP_VISITAS_IMAGENES.DESCRIPCION's width (200 runes).
	ErrImagenDescripcionDemasiadoLarga = apperror.NewValidation(
		"visita_imagen_descripcion_demasiado_larga", //nolint:misspell // Spanish error code by project convention.
		"la descripción de la imagen es demasiado larga",
	)

	// ErrImagenStorageKindInvalido is returned for an unrecognized StorageKind.
	ErrImagenStorageKindInvalido = apperror.NewValidation(
		"visita_imagen_storage_kind_invalido",
		"tipo de almacenamiento inválido",
	)

	// ErrImagenStorageKeyInvalida is returned when the storage key is empty,
	// too long, or carries one of the structural patterns that would let it
	// escape STORAGE_DIR (NUL, leading slash, backslash, "..").
	ErrImagenStorageKeyInvalida = apperror.NewValidation(
		"visita_imagen_storage_key_invalida",
		"clave de almacenamiento inválida",
	)

	// ErrImagenIDDuplicado is returned when a single request carries the same
	// imagen UUID more than once. The client must deduplicate before retrying;
	// silently collapsing them would hide a bug in the uploader.
	ErrImagenIDDuplicado = apperror.NewValidation(
		"visita_imagen_id_duplicado",
		"el id de imagen aparece más de una vez en la solicitud",
	)

	// ErrImagenYaExiste is returned by InsertImagen when the imagen UUID is
	// already stored. Like ErrVisitaYaExiste it is a CONFLICT the caller
	// absorbs rather than surfaces: a retry that carries the same image ids
	// simply finds them present and answers success.
	ErrImagenYaExiste = apperror.NewConflict(
		"visita_imagen_ya_existe",
		"la imagen con ese id ya existe",
	)

	// ErrImagenIDDeOtraVisita is returned when a request carries an imagen
	// UUID that is already a photo of ANOTHER visita (E-VIS-051). The PK of
	// MSP_VISITAS_IMAGENES is ID alone (migration 000063), so the INSERT
	// collides like a retry would; unlike a retry it must NOT be absorbed:
	// answering 2xx without the photo makes the phone let go of it. It is a
	// 422, NOT a 409: the v3 phone retries every 409 forever before looking at
	// X-Intent-Captured (msp-app-kt UploadDecision.kt:36,72). A 422 with
	// X-Intent-Captured is RESGUARDADA there (UploadDecision.kt:75,
	// DecisionDeEnvio.kt:70, PendingVisitsWorker.kt:291-296), like
	// visita_compromiso_distinto.
	ErrImagenIDDeOtraVisita = apperror.NewValidation(
		"visita_imagen_id_de_otra_visita",
		"el id de la foto ya pertenece a otra visita",
	)

	// ErrImagenStorageCambiado is returned by ReemplazarStorageImagen when the
	// row no longer points at the key the caller read (E-VIS-004): another
	// attempt already put the photo back first. Like ErrImagenYaExiste the
	// caller absorbs it — the photo is on disk, just not under this attempt's
	// key.
	ErrImagenStorageCambiado = apperror.NewConflict(
		"visita_imagen_storage_cambiado",
		"el archivo de la imagen ya fue repuesto por otro intento",
	)

	// ErrVisitaEscrituraReintentosAgotados is returned when every attempt of
	// a write on MSP_VISITAS was rolled back by the stamp self-check (spec
	// §5.4.4, E-VIS-056): the transaction lived N/2 or more past the instant
	// stamped as UPDATED_AT, or a statement waited on a lock past N/4.
	// Nothing was committed — each attempt rolled back for certain — so it is
	// a 503: the phone keeps the visita and retries. The failed-intent
	// capture middleware still keeps the request in the tray (decision (a) of
	// the coordinator, 2026-10-18); the code is the filter for that tray row
	// (runbook del canario P1). With APK 2.20.0 the phone marks the visita
	// done after 10 such 5xx and deletes it later (PendingVisitsWorker.kt
	// 133-146 at 44fe4593), so for that APK the protection is the office
	// re-injecting it from the tray.
	ErrVisitaEscrituraReintentosAgotados = apperror.NewServiceUnavailable(
		"visita_escritura_reintentos_agotados",
		"no se pudo guardar la visita a tiempo, intente de nuevo",
	)
)
