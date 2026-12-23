package domain

import "github.com/abdimuy/msp-api/internal/platform/apperror"

// Sentinel errors for the garantías domain value objects. English
// snake_case codes, Spanish lowercase messages without a trailing period
// (CLAUDE.md §3).
var (
	// ErrOrigenFolioInvalido is returned by NewOrigenFolio when the input is
	// not "piso" or "cliente".
	ErrOrigenFolioInvalido = apperror.NewValidation(
		"warranty_origin_invalid",
		"origen de folio inválido",
	)

	// ErrEstadoCuentaInvalido is returned by NewEstadoCuenta when the input
	// is not "liquidada" or "saldo_pendiente".
	ErrEstadoCuentaInvalido = apperror.NewValidation(
		"warranty_account_state_invalid",
		"estado de cuenta inválido",
	)

	// ErrEstadoFolioInvalido is returned by NewEstadoFolio when the input is
	// not one of the six recognized folio states.
	ErrEstadoFolioInvalido = apperror.NewValidation(
		"warranty_folio_state_invalid",
		"estado de folio inválido",
	)

	// ErrRutaReparacionInvalida is returned by NewRutaReparacion when the
	// input is not "proveedor" or "taller".
	ErrRutaReparacionInvalida = apperror.NewValidation(
		"warranty_repair_route_invalid",
		"ruta de reparación inválida",
	)

	// ErrDictamenInvalido is returned by NewDictamen when the input is not
	// "aceptada", "rechazada", or "sin_falla".
	ErrDictamenInvalido = apperror.NewValidation(
		"warranty_verdict_invalid",
		"dictamen inválido",
	)

	// ErrRolArticuloInvalido is returned by NewRolArticulo when the input is
	// not "original" or "reemplazo".
	ErrRolArticuloInvalido = apperror.NewValidation(
		"warranty_item_role_invalid",
		"rol de artículo inválido",
	)

	// ErrRolDecisorInvalido is returned by NewRolDecisor when the input is
	// not "carpinteria", "oficina", or "tecnica".
	ErrRolDecisorInvalido = apperror.NewValidation(
		"warranty_decider_role_invalid",
		"rol de quien decide inválido",
	)

	// ErrEtapaInvalida is returned by ParseEtapa when the input is not one
	// of the 19 recognized stages.
	ErrEtapaInvalida = apperror.NewValidation(
		"warranty_stage_invalid",
		"etapa inválida",
	)

	// ErrUbicacionInvalida is returned by ParseUbicacion when the input is
	// not one of the 8 recognized locations.
	ErrUbicacionInvalida = apperror.NewValidation(
		"warranty_location_invalid",
		"ubicación inválida",
	)

	// ErrDesenlaceInvalido is returned by ParseDesenlace when the input is
	// not one of the 6 recognized outcomes.
	ErrDesenlaceInvalido = apperror.NewValidation(
		"warranty_outcome_invalid",
		"desenlace inválido",
	)

	// ErrFolioInvalido is returned by NewFolio/ParseFolio when the folio is
	// not in the canonical GA-XXXXXX form.
	ErrFolioInvalido = apperror.NewValidation(
		"warranty_folio_invalid",
		"folio inválido",
	)

	// ErrTipoEventoInvalido is returned by ParseTipoEvento when the input is
	// not one of the 13 recognized event types.
	ErrTipoEventoInvalido = apperror.NewValidation(
		"warranty_event_type_invalid",
		"tipo de evento inválido",
	)

	// ErrDescriptionObligatoria is returned by AbrirGarantia when the
	// reported-issue description is empty.
	ErrDescriptionObligatoria = apperror.NewValidation(
		"warranty_description_required",
		"descripción obligatoria",
	)

	// ErrAbiertoPorObligatorio is returned by AbrirGarantia when the
	// operator who opens the folio is missing.
	ErrAbiertoPorObligatorio = apperror.NewValidation(
		"warranty_operator_required",
		"operador que abre el folio obligatorio",
	)

	// ErrClienteIDObligatorio is returned by AbrirGarantia for a cliente
	// folio without a client.
	ErrClienteIDObligatorio = apperror.NewValidation(
		"warranty_customer_required",
		"cliente id obligatorio para folio de cliente",
	)

	// ErrVentaIDObligatorio is returned by AbrirGarantia for a cliente
	// folio without a sale.
	ErrVentaIDObligatorio = apperror.NewValidation(
		"warranty_sale_required",
		"venta id obligatoria para folio de cliente",
	)

	// ErrEstadoCuentaObligatorio is returned by AbrirGarantia for a cliente
	// folio without an account balance state.
	ErrEstadoCuentaObligatorio = apperror.NewValidation(
		"warranty_account_state_required",
		"estado de cuenta obligatorio para folio de cliente",
	)

	// ErrDomicilioObligatorio is returned by AbrirGarantia for a cliente
	// folio without a home address.
	ErrDomicilioObligatorio = apperror.NewValidation(
		"warranty_address_required",
		"domicilio obligatorio para folio de cliente",
	)

	// ErrClienteIDNoPermitido is returned by AbrirGarantia for a piso
	// folio carrying client data.
	ErrClienteIDNoPermitido = apperror.NewValidation(
		"warranty_customer_not_allowed",
		"cliente id no permitido en folio de piso",
	)

	// ErrVentaIDNoPermitido is returned by AbrirGarantia for a piso folio
	// carrying sale data.
	ErrVentaIDNoPermitido = apperror.NewValidation(
		"warranty_sale_not_allowed",
		"venta id no permitida en folio de piso",
	)

	// ErrEstadoCuentaNoPermitido is returned by AbrirGarantia for a piso
	// folio carrying an account balance state.
	ErrEstadoCuentaNoPermitido = apperror.NewValidation(
		"warranty_account_state_not_allowed",
		"estado de cuenta no permitido en folio de piso",
	)

	// ErrDomicilioNoPermitido is returned by AbrirGarantia for a piso folio
	// carrying a domicile or GPS data.
	ErrDomicilioNoPermitido = apperror.NewValidation(
		"warranty_address_not_allowed",
		"domicilio no permitido en folio de piso",
	)

	// ErrDomicilioGPSInvalido is returned by AbrirGarantia when the folio's
	// coordinates fail the same rule as the event's (gpsValido): the pair
	// complete or absent, both in range and finite (R12).
	ErrDomicilioGPSInvalido = apperror.NewValidation(
		"warranty_address_gps_invalid",
		"coordenadas gps del domicilio inválidas",
	)

	// ErrTransicionEtapaNoPermitida is returned when an article cannot move
	// from its current stage to the requested one. The stage machine lives
	// in transiciones.go and is the single source of truth.
	ErrTransicionEtapaNoPermitida = apperror.NewValidation(
		"warranty_stage_transition_forbidden",
		"transición de etapa no permitida",
	)

	// ErrTransicionEstadoNoPermitida is returned when the folio state
	// machine forbids the requested state change.
	ErrTransicionEstadoNoPermitida = apperror.NewValidation(
		"warranty_state_transition_forbidden",
		"transición de estado no permitida",
	)

	// ErrArticuloNoEncontrado is returned when a method references an
	// article that does not belong to the folio.
	ErrArticuloNoEncontrado = apperror.NewValidation(
		"warranty_article_not_found",
		"artículo no encontrado",
	)

	// ErrGarantiaSinArticulos is returned by IniciarProceso when the folio
	// has no articles to repair.
	ErrGarantiaSinArticulos = apperror.NewValidation(
		"warranty_no_articles",
		"el folio necesita al menos un artículo para iniciar el proceso",
	)

	// ErrArticulosNoListosParaEntrega is returned by MarcarListoEntrega when
	// an article is not in a stage the folio origin admits for delivery.
	ErrArticulosNoListosParaEntrega = apperror.NewValidation(
		"warranty_article_not_ready",
		"hay artículos que todavía no están listos para entrega",
	)

	// ErrArticuloPisoSinReingresar is returned by MarcarListoEntrega and
	// Entregar when a piso article is still in a stage that does not count for
	// a floor folio — above all listo_entrega, which counts only for cliente.
	// A floor item must be reinstated (AvanzarArticulo → reingresado_inventario)
	// before the folio is marked ready: R4 freezes every non-standby article
	// once the folio is delivered, so one left in listo_entrega would be
	// stranded with no outcome.
	ErrArticuloPisoSinReingresar = apperror.NewValidation(
		"warranty_floor_article_not_reinstated",
		"en un folio de piso, todos los artículos deben estar reingresados al inventario, en standby o con su desenlace",
	)

	// ErrFolioPisoSinEntrega is returned by Entregar and RegistrarEntregaFallida
	// on a piso folio. Its articles are already back in the inventory, so nobody
	// delivers it: it closes straight from listo_entrega (Cerrar), with no
	// signature, GPS or delivery audit.
	ErrFolioPisoSinEntrega = apperror.NewValidation(
		"warranty_floor_folio_not_deliverable",
		"un folio de piso no se entrega: se cierra directamente desde listo para entrega",
	)

	// ErrArticuloDictamenSoloProveedor is returned when a dictamen is
	// recorded for an article whose route is not proveedor.
	ErrArticuloDictamenSoloProveedor = apperror.NewValidation(
		"warranty_verdict_supplier_only",
		"el dictamen solo aplica a la ruta proveedor",
	)

	// ErrArticuloDesenlaceSoloParalelo is returned when a desenlace not
	// reachable from standby is recorded for an article.
	ErrArticuloDesenlaceSoloParalelo = apperror.NewValidation(
		"warranty_outcome_not_from_standby",
		"desenlace no aplicable desde standby",
	)

	// ErrArticuloDescriptionObligatoria is returned by newArticulo when the
	// article description is empty.
	ErrArticuloDescriptionObligatoria = apperror.NewValidation(
		"warranty_article_description_required",
		"descripción del artículo obligatoria",
	)

	// ErrMotivoCancelacionObligatorio is returned by Cancelar when the
	// cancellation reason is empty.
	ErrMotivoCancelacionObligatorio = apperror.NewValidation(
		"warranty_cancel_reason_required",
		"motivo de cancelación obligatorio",
	)

	// ErrFolioNoAdmiteArticulos is returned by AgregarArticulo when the
	// folio state is not abierto or en_proceso.
	ErrFolioNoAdmiteArticulos = apperror.NewValidation(
		"warranty_folio_not_open",
		"el folio no admite artículos en su estado actual",
	)

	// ErrEventoUsuarioObligatorio is returned by newEvento when the actor
	// who registers the event is missing.
	ErrEventoUsuarioObligatorio = apperror.NewValidation(
		"warranty_event_user_required",
		"usuario del evento obligatorio",
	)

	// ErrEventoClaveIdempotenciaObligatoria is returned by newEvento when
	// the idempotency key is missing.
	ErrEventoClaveIdempotenciaObligatoria = apperror.NewValidation(
		"warranty_event_idempotency_required",
		"clave de idempotencia del evento obligatoria",
	)

	// ErrEventoDeviceCreatedAtObligatorio is returned by newEvento when the
	// device timestamp is missing.
	ErrEventoDeviceCreatedAtObligatorio = apperror.NewValidation(
		"warranty_event_device_time_required",
		"fecha del dispositivo del evento obligatoria",
	)

	// ErrGarantiaNoEncontrada is returned by the repository and the
	// commands when the folio does not exist.
	ErrGarantiaNoEncontrada = apperror.NewNotFound(
		"warranty_not_found",
		"garantía no encontrada",
	)

	// ErrClaveIdempotenciaDuplicada is returned by the repository when the
	// idempotency key already exists. A command treats it as a repetition
	// (brief decision 6), not as a failure: the phone re-sent the same
	// request.
	ErrClaveIdempotenciaDuplicada = apperror.NewConflict(
		"warranty_idempotency_key_duplicate",
		"clave de idempotencia duplicada",
	)

	// ErrClaveIdempotenciaDeOtroFolio is returned when the idempotency key
	// belongs to a DIFFERENT folio. Unlike the plain duplicate, this is a
	// real error: the caller is confused about which folio it is writing
	// to, and hiding that would write the change to the wrong expediente.
	ErrClaveIdempotenciaDeOtroFolio = apperror.NewConflict(
		"warranty_idempotency_key_other_folio",
		"la clave de idempotencia pertenece a otro folio",
	)

	// ErrClaveIdempotenciaMismatch is returned when the idempotency key
	// already has an event on THIS folio, but that event does not describe
	// the operation this call is asking for. The reuse may come from the
	// same command with other content or from a different command on the
	// same folio: either way the key is a repeat, its content is not.
	// Treating it as a plain repetition would answer "already done" and
	// silently drop the second operation (review of the B, 20-oct: the same
	// key with "ROPERO" and later with "COMEDOR" answered success and never
	// stored the comedor). It is a conflict, not a validation error: the key
	// itself is well formed, it is the reuse that is wrong.
	ErrClaveIdempotenciaMismatch = apperror.NewConflict(
		"warranty_idempotency_key_mismatch",
		"la clave de idempotencia ya se usó con otro contenido",
	)

	// ErrRolDecisorObligatorio is returned by the three decision methods
	// (RegistrarDiagnostico, AutorizarCambioFisico, RegistrarDesenlace)
	// when the actor carries no role. Permission says WHETHER someone may
	// decide; the role says FROM WHICH area they did, and without it the
	// expediente cannot say who authorized an expensive swap.
	ErrRolDecisorObligatorio = apperror.NewValidation(
		"warranty_decision_role_required",
		"rol de quien decide obligatorio",
	)

	// ErrEventoGPSInvalido is returned by newEvento when the coordinates
	// are half a pair, out of range, or not finite.
	ErrEventoGPSInvalido = apperror.NewValidation(
		"warranty_event_gps_invalid",
		"coordenadas gps inválidas",
	)

	// ErrPermisoInvalido is returned by ParsePermiso when the input is not
	// one of the five recognized permission codes.
	ErrPermisoInvalido = apperror.NewValidation(
		"warranty_permission_invalid",
		"permiso inválido",
	)

	// ErrPermisoDenegado is returned by the commands when the authenticated
	// user does not hold the permission the action requires.
	ErrPermisoDenegado = apperror.NewForbidden(
		"warranty_permission_denied",
		"sin permiso para esta acción",
	)

	// ErrUsuarioNoAutenticado is returned by the commands when there is no
	// authenticated user behind the request. No event can be written
	// without one, so it fails before the folio is even loaded.
	ErrUsuarioNoAutenticado = apperror.NewUnauthorized(
		"warranty_user_unauthenticated",
		"usuario no autenticado",
	)

	// ErrImagenRutaInvalida is returned by NewImagen when the blob path is
	// empty, absolute, or escapes STORAGE_DIR through a ".." segment.
	ErrImagenRutaInvalida = apperror.NewValidation(
		"warranty_image_path_invalid",
		"ruta de imagen inválida",
	)

	// ErrImagenSubidaPorObligatorio is returned by NewImagen when the
	// operator who uploaded the evidence is missing.
	ErrImagenSubidaPorObligatorio = apperror.NewValidation(
		"warranty_image_uploader_required",
		"quien sube la imagen obligatorio",
	)

	// ErrImagenEventoObligatorio is returned by NewImagen when the event the
	// evidence hangs from is missing (uuid.Nil).
	ErrImagenEventoObligatorio = apperror.NewValidation(
		"warranty_image_event_required",
		"evento de la imagen obligatorio",
	)

	// ErrImagenCreatedAtObligatorio is returned by NewImagen when the
	// registration timestamp is missing.
	ErrImagenCreatedAtObligatorio = apperror.NewValidation(
		"warranty_image_time_required",
		"fecha de la imagen obligatoria",
	)

	// ErrEventoUsuarioMuyLargo is returned by newEvento when the actor
	// name exceeds the 64-character column width (MSP_GA_EVENTO.USUARIO).
	ErrEventoUsuarioMuyLargo = apperror.NewValidation(
		"warranty_event_user_too_long",
		"usuario del evento demasiado largo",
	)

	// ErrAbiertoPorMuyLargo is returned by AbrirGarantia when the operator
	// name exceeds the 64-character column width (MSP_GA_GARANTIA.ABIERTO_POR).
	ErrAbiertoPorMuyLargo = apperror.NewValidation(
		"warranty_operator_too_long",
		"operador que abre el folio demasiado largo",
	)

	// ErrImagenSubidaPorMuyLargo is returned by NewImagen when the uploader
	// name exceeds the 64-character column width (MSP_GA_IMAGEN.SUBIDA_POR).
	ErrImagenSubidaPorMuyLargo = apperror.NewValidation(
		"warranty_image_uploader_too_long",
		"quien sube la imagen demasiado largo",
	)

	// ErrImagenRutaMuyLarga is returned by NewImagen when the blob path
	// exceeds the 500-character column width (MSP_GA_IMAGEN.RUTA).
	ErrImagenRutaMuyLarga = apperror.NewValidation(
		"warranty_image_path_too_long",
		"ruta de imagen demasiado larga",
	)

	// ErrImagenDescriptionMuyLarga is returned by NewImagen when the caption
	// exceeds the 500-character column width (MSP_GA_IMAGEN.DESCRIPCION).
	//nolint:misspell // column name in Spanish per project vocabulary
	ErrImagenDescriptionMuyLarga = apperror.NewValidation(
		"warranty_image_caption_too_long",
		"descripción de imagen demasiado larga",
	)

	// ErrArticuloClaveMuyLarga is returned by newArticulo when the article
	// key exceeds the 30-character column width (MSP_GA_ARTICULO.CLAVE).
	ErrArticuloClaveMuyLarga = apperror.NewValidation(
		"warranty_article_key_too_long",
		"clave del artículo demasiado larga",
	)

	// ErrEventoClaveIdempotenciaInvalida is returned by newEvento when the
	// idempotency key is not a UUID. The phone generates it as a UUID and
	// the column is CHAR(36); anything else is a client bug that would
	// poison the UNIQUE index with garbage. The key is stored in canonical
	// form so every spelling of the same retry collapses into one value.
	ErrEventoClaveIdempotenciaInvalida = apperror.NewValidation(
		"warranty_event_idempotency_invalid",
		"clave de idempotencia del evento inválida",
	)

	// ErrCalleMuyLarga is returned by AbrirGarantia when the street line
	// exceeds the 300-character column width (MSP_GA_GARANTIA.CALLE).
	ErrCalleMuyLarga = apperror.NewValidation(
		"warranty_street_too_long",
		"calle demasiado larga",
	)

	// ErrNumeroExteriorMuyLargo is returned by AbrirGarantia when the
	// exterior number exceeds the 20-character column width.
	ErrNumeroExteriorMuyLargo = apperror.NewValidation(
		"warranty_street_number_too_long",
		"número exterior demasiado largo",
	)

	// ErrColoniaMuyLarga is returned by AbrirGarantia when the neighborhood
	// exceeds the 100-character column width (MSP_GA_GARANTIA.COLONIA).
	ErrColoniaMuyLarga = apperror.NewValidation(
		"warranty_neighborhood_too_long",
		"colonia demasiado larga",
	)

	// ErrLocalidadMuyLarga is returned by AbrirGarantia when the locality
	// exceeds the 100-character column width (MSP_GA_GARANTIA.LOCALIDAD).
	ErrLocalidadMuyLarga = apperror.NewValidation(
		"warranty_locality_too_long",
		"localidad demasiado larga",
	)

	// ErrCiudadMuyLarga is returned by AbrirGarantia when the city exceeds
	// the 100-character column width (MSP_GA_GARANTIA.CIUDAD).
	ErrCiudadMuyLarga = apperror.NewValidation(
		"warranty_city_too_long",
		"ciudad demasiado larga",
	)

	// ErrCodigoPostalMuyLargo is returned by AbrirGarantia when the postal
	// code exceeds the 10-character column width (MSP_GA_GARANTIA.CODIGO_POSTAL).
	ErrCodigoPostalMuyLargo = apperror.NewValidation(
		"warranty_postal_code_too_long",
		"código postal demasiado largo",
	)

	// ErrArticuloDescriptionMuyLarga is returned by newArticulo when the
	// article description exceeds the 300-character column width
	// (MSP_GA_ARTICULO.DESCRIPCION).
	//nolint:misspell // column name in Spanish per project vocabulary
	ErrArticuloDescriptionMuyLarga = apperror.NewValidation(
		"warranty_article_description_too_long",
		"descripción del artículo demasiado larga",
	)

	// ErrFolioNoAdmiteOperacion is returned when the folio state does not allow
	// the requested article operation (R4). The single rule lives in
	// folioAdmiteOperacion; this sentinel is what the caller sees.
	ErrFolioNoAdmiteOperacion = apperror.NewValidation(
		"warranty_folio_operation_not_allowed",
		"el folio no admite esa operación en su estado actual",
	)

	// ErrFolioConArticuloFuera is returned by Cancelar when an article is still
	// at the supplier or in transit (R5): the item must come back before the
	// folio is voided.
	ErrFolioConArticuloFuera = apperror.NewValidation(
		"warranty_folio_item_outside",
		"no se puede cancelar el folio con un artículo fuera del taller",
	)

	// ErrUbicacionManualNoPermitida is returned by MoverArticulo when the target
	// location is not one a manual move may set (R3): entregado and baja belong
	// to a stage, never to a direct call.
	ErrUbicacionManualNoPermitida = apperror.NewValidation(
		"warranty_location_manual_not_allowed",
		"esa ubicación no se asigna a mano",
	)

	// ErrUbicacionSinCambio is returned by MoverArticulo when the article is
	// already in the requested location (R3); a move that moves nothing is not
	// a fact worth recording.
	ErrUbicacionSinCambio = apperror.NewValidation(
		"warranty_location_unchanged",
		"el artículo ya está en esa ubicación",
	)

	// ErrArticuloTerminalNoSeMueve is returned by MoverArticulo when the article
	// has reached a terminal stage (R3): its path is over.
	ErrArticuloTerminalNoSeMueve = apperror.NewValidation(
		"warranty_article_terminal",
		"un artículo en etapa terminal no se mueve",
	)
)

// Sentinels added by the contract of tareas 9 y 10 (firma de conformidad,
// auditoría GPS, imágenes idempotentes y huella de la petición).
var (
	// ErrTipoImagenInvalido is returned by ParseTipoImagen and NewImagen when
	// the type is not "evidencia" or "firma".
	ErrTipoImagenInvalido = apperror.NewValidation(
		"warranty_image_type_invalid",
		"tipo de imagen inválido",
	)

	// ErrAuditoriaGPSInvalida is returned by ParseAuditoriaGPS and newEvento
	// when the audit outcome is not one of the three known values.
	ErrAuditoriaGPSInvalida = apperror.NewValidation(
		"warranty_gps_audit_invalid",
		"resultado de auditoría gps inválido",
	)

	// ErrHuellaInvalida is returned by newEvento and NewImagen when the
	// fingerprint is not empty and not 64 lowercase hex characters.
	ErrHuellaInvalida = apperror.NewValidation(
		"warranty_fingerprint_invalid",
		"huella de la petición inválida",
	)

	// ErrImagenIDInvalido is returned by NewImagen when the caller supplies
	// an explicit ID and it is the nil UUID.
	ErrImagenIDInvalido = apperror.NewValidation(
		"warranty_image_id_invalid",
		"identificador de imagen inválido",
	)

	// ErrImagenDuplicada is returned by the repository when an image ID is
	// already registered and the replay could not be resolved as the same
	// upload (two uploads raced on the same Idempotency-Key).
	ErrImagenDuplicada = apperror.NewConflict(
		"warranty_image_duplicate",
		"la imagen ya está registrada",
	)

	// ErrImagenEventoAjeno is returned when the event named in the route does
	// not exist or belongs to another folio. Both answer the same on purpose:
	// the caller learns nothing about events outside the folio it named.
	ErrImagenEventoAjeno = apperror.NewNotFound(
		"warranty_image_event_not_in_folio",
		"el evento no pertenece a la garantía",
	)

	// ErrImagenNoEncontrada is returned by ImagenRepo.Obtener and by the image
	// download when the image does not exist under that folio and event.
	ErrImagenNoEncontrada = apperror.NewNotFound(
		"warranty_image_not_found",
		"imagen no encontrada",
	)

	// ErrImagenVacia is returned when an upload carries no bytes.
	ErrImagenVacia = apperror.NewValidation(
		"warranty_image_empty",
		"la imagen está vacía",
	)

	// ErrImagenFormatoInvalido is returned when the bytes of an upload are not
	// a JPEG or a PNG (sniffed from the content, not from the declared type).
	ErrImagenFormatoInvalido = apperror.NewValidation(
		"warranty_image_format_invalid",
		"la imagen debe ser jpeg o png",
	)

	// ErrImagenMuyGrande is returned when an upload exceeds the size limit of
	// its type (evidence or signature).
	ErrImagenMuyGrande = apperror.NewValidation(
		"warranty_image_too_large",
		"la imagen excede el tamaño permitido",
	)

	// ErrJustificacionDesvioRequerida is returned by Cerrar when the delivery
	// GPS is farther from the pickup GPS than the threshold and no
	// justification came with the request (spec §4.1).
	ErrJustificacionDesvioRequerida = apperror.NewValidation(
		"warranty_deviation_justification_required",
		"la entrega se desvió del punto de recolección: se requiere justificación",
	)
)

// Sentinels of "No se pudo entregar" (diseño de garantías 2026-12).
var (
	// ErrMotivoNoEntregaInvalido is returned when the reason of a failed
	// delivery is not one of the catalog values.
	ErrMotivoNoEntregaInvalido = apperror.NewValidation(
		"warranty_no_delivery_reason_invalid",
		"el motivo de no entrega no es válido",
	)

	// ErrNotaNoEntregaMuyLarga is returned when the optional note of a failed
	// delivery exceeds 500 characters.
	ErrNotaNoEntregaMuyLarga = apperror.NewValidation(
		"warranty_no_delivery_note_too_long",
		"la nota no puede exceder 500 caracteres",
	)

	// ErrVistaInvalida is returned when a bandeja view code is unknown.
	ErrVistaInvalida = apperror.NewValidation(
		"warranty_view_invalid",
		"la vista no es válida",
	)

	// ErrVistaDemasiadosFolios is returned when a view holds more folios than
	// the bandeja can pass as a filter in one query.
	ErrVistaDemasiadosFolios = apperror.NewValidation(
		"warranty_view_too_many",
		"la vista tiene demasiados folios: agrega otro filtro",
	)

	// ErrClienteNoEncontrado is returned when a cliente folio names a client
	// the sales system does not have.
	ErrClienteNoEncontrado = apperror.NewValidation(
		"warranty_client_not_found",
		"el cliente no existe",
	)

	// ErrVentaNoEsDelCliente is returned when the sale of a cliente folio does
	// not exist or belongs to another client.
	ErrVentaNoEsDelCliente = apperror.NewValidation(
		"warranty_sale_not_of_client",
		"la venta no existe o no es del cliente",
	)

	// ErrClienteNombreNoPermitido is returned when a piso folio carries a
	// client name.
	ErrClienteNombreNoPermitido = apperror.NewValidation(
		"warranty_client_name_not_allowed",
		"el folio de piso no lleva nombre de cliente",
	)

	// ErrClienteNombreMuyLargo is returned when the client name exceeds 200
	// characters.
	ErrClienteNombreMuyLargo = apperror.NewValidation(
		"warranty_client_name_too_long",
		"el nombre del cliente no puede exceder 200 caracteres",
	)

	// ErrEstadoCuentaSinVenta is returned when a cliente folio without a sale
	// carries an account state: the state comes from the sale.
	ErrEstadoCuentaSinVenta = apperror.NewValidation(
		"warranty_account_state_without_sale",
		"el estado de cuenta sale de la venta; sin venta no se manda",
	)

	// ErrVentaIDYFolioExcluyentes is returned by AbrirGarantia when a cliente
	// folio names its sale twice, by id and by folio.
	ErrVentaIDYFolioExcluyentes = apperror.NewValidation(
		"warranty_sale_id_and_folio_exclusive",
		"manda el id de la venta o su folio, no los dos",
	)

	// ErrVentaFolioNoPermitido is returned when a piso folio carries a sale
	// folio text.
	ErrVentaFolioNoPermitido = apperror.NewValidation(
		"warranty_sale_folio_not_allowed",
		"folio de venta no permitido en folio de piso",
	)

	// ErrVentaFolioMuyLargo is returned when the sale folio the phone sent
	// exceeds 20 characters.
	ErrVentaFolioMuyLargo = apperror.NewValidation(
		"warranty_sale_folio_too_long",
		"el folio de la venta no puede exceder 20 caracteres",
	)

	// ErrVentaYaVinculada is returned by VincularVenta on a folio that already
	// has its sale.
	ErrVentaYaVinculada = apperror.NewValidation(
		"warranty_sale_already_linked",
		"el folio ya tiene una venta vinculada",
	)

	// ErrVentaSinVincular is returned by every command that goes beyond
	// recolectado on a cliente folio that still has no sale.
	ErrVentaSinVincular = apperror.NewValidation(
		"warranty_sale_not_linked",
		"vincula la venta antes de continuar",
	)
)
