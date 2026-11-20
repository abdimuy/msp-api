//nolint:misspell // Spanish domain names (clientes, etc.) per project convention.
package domain

import "sort"

// Permission is the typed form of a permission code (e.g. "usuarios:listar").
// Permission values are compared by string equality and round-trip via the
// Code() / String() methods.
type Permission string

// Code returns the underlying string representation, suitable for storing in
// Firebird's MSP_PERMISOS.CODIGO column or for serializing in JSON.
func (p Permission) Code() string { return string(p) }

// String implements fmt.Stringer.
func (p Permission) String() string { return string(p) }

// Equals reports whether two permissions are identical.
func (p Permission) Equals(other Permission) bool { return p == other }

// Permission code constants. The full list is the canonical authority for
// the permissions known to the auth module; the AllPermissions catalog
// below pairs each with its human-readable metadata.
//
// Codes are stable identifiers and must not be renamed once shipped — they
// are persisted in MSP_ROLES_PERMISOS rows. Adding new codes is fine; remove
// or rename only via a migration that scrubs the join table.
const (
	// PermUsuariosListar grants listing the usuarios collection.
	PermUsuariosListar Permission = "usuarios:listar"
	// PermUsuariosVer grants reading a single usuario.
	PermUsuariosVer Permission = "usuarios:ver"
	// PermUsuariosCrear grants registering a new usuario from the office,
	// binding the Firebase uid at creation time.
	PermUsuariosCrear Permission = "usuarios:crear"
	// PermUsuariosActualizar grants editing a usuario's mutable fields.
	PermUsuariosActualizar Permission = "usuarios:actualizar"
	// PermUsuariosDesactivar grants soft-deleting a usuario.
	PermUsuariosDesactivar Permission = "usuarios:desactivar"
	// PermUsuariosAsignarRol grants attaching/detaching roles on a usuario.
	PermUsuariosAsignarRol Permission = "usuarios:asignar_rol"

	// PermRolesListar grants listing the roles collection.
	PermRolesListar Permission = "roles:listar"
	// PermRolesCrear grants creating new roles.
	PermRolesCrear Permission = "roles:crear"
	// PermRolesActualizar grants editing a rol's mutable fields.
	PermRolesActualizar Permission = "roles:actualizar"
	// PermRolesAsignarPermiso grants attaching/detaching permisos on a rol.
	PermRolesAsignarPermiso Permission = "roles:asignar_permiso"

	// PermPermisosListar grants listing the permissions catalog.
	PermPermisosListar Permission = "permisos:listar"

	// PermVentasListar grants listing ventas.
	PermVentasListar Permission = "ventas:listar"
	// PermVentasVer grants reading a single venta.
	PermVentasVer Permission = "ventas:ver"
	// PermVentasCrear grants creating new ventas.
	PermVentasCrear Permission = "ventas:crear"
	// PermVentasCancelar grants soft-cancelling a venta.
	PermVentasCancelar Permission = "ventas:cancelar"
	// PermVentasEditar grants editing a venta while it is in 'borrador' status.
	PermVentasEditar Permission = "ventas:editar"
	// PermVentasSubirImagenes grants uploading evidence images to a venta.
	PermVentasSubirImagenes Permission = "ventas:subir_imagenes"
	// PermVentasEliminarImagenes grants deleting evidence images of a venta.
	PermVentasEliminarImagenes Permission = "ventas:eliminar_imagenes"
	// PermVentasRevisar grants sending a venta to revision.
	PermVentasRevisar Permission = "ventas:revisar"
	// PermVentasAprobar grants approving or returning a venta to borrador.
	PermVentasAprobar Permission = "ventas:aprobar"
	// PermVentasAplicar grants materializing (applying) a venta in Microsip.
	PermVentasAplicar Permission = "ventas:aplicar"
	// PermVentasReindexar grants triggering a manual rebuild of the ventas
	// full-text search index.
	PermVentasReindexar Permission = "ventas:reindexar"

	// PermFailedIntentsVer grants reading captured failed intents (full
	// request payload included — see ADR-0005 for the PII trade-off).
	PermFailedIntentsVer Permission = "failed_intents:ver"
	// PermFailedIntentsResolver grants replaying, ignoring and resolving
	// captured failed intents.
	PermFailedIntentsResolver Permission = "failed_intents:resolver"

	// PermCobranzaVerSaldos grants reading materialized cobranza balances.
	PermCobranzaVerSaldos Permission = "cobranza:ver_saldos"
	// PermCobranzaVerPagos grants reading materialized pagos detail (per-importe rows).
	PermCobranzaVerPagos Permission = "cobranza:ver_pagos"
	// PermCobranzaReconciliar grants triggering a manual reconcile and viewing cache errors.
	PermCobranzaReconciliar Permission = "cobranza:reconciliar"
	// PermCobranzaBackfill grants triggering an admin backfill of the balances cache.
	PermCobranzaBackfill Permission = "cobranza:backfill"

	// PermInventarioVer grants reading inventario admin endpoints (almacenes catalog).
	PermInventarioVer Permission = "inventario:ver"
	// PermTraspasosVer grants reading traspaso records linked to ventas.
	PermTraspasosVer Permission = "traspasos:ver"
	// PermStockConsultar grants querying current stock for an articulo/almacen pair.
	PermStockConsultar Permission = "stock:consultar"

	// PermAnalyticsWinbackRead grants reading the winback candidate list and
	// related analytics views.
	PermAnalyticsWinbackRead Permission = "analytics:winback_ver"
	// PermAnalyticsRefresh grants triggering a manual refresh of the analytics
	// materialized tables (winback candidates, refresh state).
	PermAnalyticsRefresh Permission = "analytics:refrescar"
	// PermAnalyticsCarteraRead grants reading the cartera health dashboard:
	// aging distribution, vintage cosechas, cobrador ranking, at-risk accounts,
	// and the roll-rate indicator.
	PermAnalyticsCarteraRead Permission = "analytics:cartera_ver"

	// PermClientesLeer grants read access to the clientes hub: directory, ficha,
	// ventas list, and venta detail.
	PermClientesLeer Permission = "clientes:leer"
	// PermClientesReindexar grants triggering a manual rebuild of the clientes
	// full-text search index.
	PermClientesReindexar Permission = "clientes:reindexar"

	// PermRutasLeer grants read access to the rutas listing endpoint.
	PermRutasLeer Permission = "rutas:leer"

	// PermConfigLeer grants read access to the configuración area.
	PermConfigLeer Permission = "config:leer"
	// PermConfigAdministrar grants write access to configuración.
	PermConfigAdministrar Permission = "config:administrar"

	// PermReactivacionLeer grants read access to the reactivación piloto:
	// cohorte listing and attribution measurement.
	PermReactivacionLeer Permission = "reactivacion:leer"
	// PermReactivacionAdministrar grants triggering a rebuild of the
	// reactivación cohorte snapshot.
	PermReactivacionAdministrar Permission = "reactivacion:administrar"

	// PermGarantiasLeer grants reading warranty lists, detail and catalogs.
	PermGarantiasLeer Permission = "garantias:leer"
	// PermGarantiasCrear grants opening warranty folios and adding articles.
	PermGarantiasCrear Permission = "garantias:crear"
	// PermGarantiasActualizar grants advancing articles and recording evidence.
	PermGarantiasActualizar Permission = "garantias:actualizar"
	// PermGarantiasAutorizar grants authorizing physical changes and outcomes.
	PermGarantiasAutorizar Permission = "garantias:autorizar"
	// PermGarantiasCerrar grants delivering, closing and cancelling warranties.
	PermGarantiasCerrar Permission = "garantias:cerrar"

	// PermDesempenoVer grants read access to the "Desempeño de cobradores"
	// screen: tablero, jornada, actividad de la zona y cuentas de la semana.
	PermDesempenoVer Permission = "desempeno:ver"

	// PermVisitasAsignarTareas grants assigning and cancelling office tareas
	// "visitar esta venta" for the cobradores of a zona (P3, DA-13). It is
	// synced at boot and granted to super_admin; granting it to other roles
	// is a manual decision of the owner in MSP_ROLES_PERMISOS.
	PermVisitasAsignarTareas Permission = "visitas:asignar_tareas"
)

// PermissionMeta is a catalog entry pairing a permission code with the
// description and category that will be persisted in MSP_PERMISOS. Mirrors
// the MSP_PERMISOS row shape but lives in domain code to keep the catalog
// the single source of truth.
type PermissionMeta struct {
	Code        Permission
	Description string
	Categoria   string
}

// Categoria constants — short enough to fit MSP_PERMISOS.CATEGORIA (30
// chars). Used internally by AllPermissions to keep the catalog DRY.
const (
	categoriaUsuarios      = "usuarios"
	categoriaRoles         = "roles"
	categoriaPermisos      = "permisos"
	categoriaVentas        = "ventas"
	categoriaFailedIntents = "failed_intents"
	categoriaCobranza      = "cobranza"
	categoriaInventario    = "inventario"
	categoriaAnalytics     = "analytics"
	categoriaClientes      = "clientes"
	categoriaConfig        = "configuracion"
	categoriaReactivacion  = "reactivacion"
	categoriaGarantias     = "garantias"
	categoriaDesempeno     = "desempeno"
)

// AllPermissions returns every permission known to the auth module, sorted
// by Code for deterministic output. The slice is freshly allocated on every
// call so callers can safely mutate it.
func AllPermissions() []PermissionMeta {
	perms := []PermissionMeta{
		{PermUsuariosListar, "listar usuarios", categoriaUsuarios},
		{PermUsuariosVer, "ver un usuario", categoriaUsuarios},
		{PermUsuariosCrear, "crear usuarios", categoriaUsuarios},
		{PermUsuariosActualizar, "actualizar un usuario", categoriaUsuarios},
		{PermUsuariosDesactivar, "desactivar un usuario", categoriaUsuarios},
		{PermUsuariosAsignarRol, "asignar o revocar roles a un usuario", categoriaUsuarios},

		{PermRolesListar, "listar roles", categoriaRoles},
		{PermRolesCrear, "crear roles", categoriaRoles},
		{PermRolesActualizar, "actualizar roles", categoriaRoles},
		{PermRolesAsignarPermiso, "asignar o revocar permisos a un rol", categoriaRoles},

		{PermPermisosListar, "listar el catálogo de permisos", categoriaPermisos},

		{PermVentasListar, "listar ventas", categoriaVentas},
		{PermVentasVer, "ver una venta", categoriaVentas},
		{PermVentasCrear, "crear una venta", categoriaVentas},
		{PermVentasCancelar, "cancelar una venta", categoriaVentas},
		{PermVentasEditar, "editar una venta en borrador", categoriaVentas},
		{PermVentasSubirImagenes, "subir imágenes de evidencia a una venta", categoriaVentas},
		{PermVentasEliminarImagenes, "eliminar imágenes de evidencia de una venta", categoriaVentas},
		{PermVentasRevisar, "enviar una venta a revisión", categoriaVentas},
		{PermVentasAprobar, "aprobar o regresar a borrador una venta", categoriaVentas},
		{PermVentasAplicar, "aplicar (materializar) una venta en Microsip", categoriaVentas},
		{PermVentasReindexar, "reconstruir el índice de búsqueda de ventas", categoriaVentas},

		{PermFailedIntentsVer, "ver intents fallidos y sus payloads", categoriaFailedIntents},
		{PermFailedIntentsResolver, "reproducir, ignorar y resolver intents fallidos", categoriaFailedIntents},

		{PermCobranzaVerSaldos, "ver saldos materializados de cobranza", categoriaCobranza},
		{PermCobranzaVerPagos, "ver pagos materializados (detalle por importe)", categoriaCobranza},
		{PermCobranzaReconciliar, "disparar reconcile y ver errores del cache de saldos", categoriaCobranza},
		{PermCobranzaBackfill, "disparar backfill manual del cache de saldos", categoriaCobranza},

		{PermInventarioVer, "ver el catálogo de almacenes y endpoints administrativos de inventario", categoriaInventario},
		{PermTraspasosVer, "ver traspasos asociados a una venta", categoriaInventario},
		{PermStockConsultar, "consultar existencia de un artículo en un almacén", categoriaInventario},

		{PermAnalyticsWinbackRead, "ver la lista de candidatos winback y vistas de analytics", categoriaAnalytics},
		{PermAnalyticsRefresh, "disparar un refresh manual de las tablas materializadas de analytics", categoriaAnalytics},
		{PermAnalyticsCarteraRead, "ver el dashboard de salud de cartera y cobranza", categoriaAnalytics},

		{PermClientesLeer, "ver el directorio, ficha, ventas y detalle de clientes", categoriaClientes},
		{PermClientesReindexar, "reconstruir el índice de búsqueda de clientes", categoriaClientes},

		{PermRutasLeer, "ver el listado de zonas (rutas) con cobrador, clientes y saldo", categoriaClientes},

		{PermConfigLeer, "ver la configuración del sistema", categoriaConfig},
		{PermConfigAdministrar, "administrar la configuración del sistema", categoriaConfig},

		{PermReactivacionLeer, "ver la cohorte y atribución del piloto de reactivación", categoriaReactivacion},
		{PermReactivacionAdministrar, "reconstruir la cohorte del piloto de reactivación", categoriaReactivacion},

		{PermGarantiasLeer, "ver la bandeja y consultar garantías", categoriaGarantias},
		{PermGarantiasCrear, "abrir folios y agregar artículos", categoriaGarantias},
		{PermGarantiasActualizar, "avanzar artículos, registrar diagnóstico, dictamen y evidencia", categoriaGarantias},
		{PermGarantiasAutorizar, "autorizar cambio físico y desenlaces del standby", categoriaGarantias},
		{PermGarantiasCerrar, "entregar, cerrar y cancelar garantías", categoriaGarantias},

		{PermDesempenoVer, "ver el desempeño de cobradores (tablero, jornada, actividad y cuentas)", categoriaDesempeno},

		{PermVisitasAsignarTareas, "asignar y cancelar visitas a cobradores", categoriaCobranza},
	}
	sort.Slice(perms, func(i, j int) bool { return perms[i].Code < perms[j].Code })
	return perms
}
