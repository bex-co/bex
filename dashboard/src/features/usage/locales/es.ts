const esUsage: Record<string, string> = {
  "usage.pageTitle": "Facturación",
  "usage.pageSubtitle":
    "Pago, facturas y consumo del espacio de trabajo en lo que va de mes",
  "usage.sectionNavigation": "Secciones de facturación",
  "usage.resourceCapsServices": "Servicios",
  "usage.resourceCapsPostgres": "Postgres",
  "usage.resourceCapsKeyValues": "Key Value",
  "usage.resourceCapsFree": "Gratis: {used} de {limit}",
  "usage.freeHoursTitle": "Uso mensual incluido",
  "usage.freeHoursDescription":
    "Los Web Services gratuitos comparten una asignación mensual de horas de instancia por espacio de trabajo. El tiempo en reposo no cuenta.",
  "usage.freeHoursUsed":
    "{used} de {included} horas de instancia gratuitas usadas este mes",
  "usage.freeHoursNear":
    "Estás cerca de la asignación. Cuando se agote, tus Web Services gratuitos se suspenden hasta el inicio del próximo mes.",
  "usage.freeHoursSpent":
    "La asignación se ha agotado. Los Web Services gratuitos están suspendidos hasta el inicio del próximo mes; mejora un servicio a un plan de pago para ejecutarlo ahora.",
  "usage.buildMinutesTitle": "Minutos de pipeline",
  "usage.buildMinutesDescription":
    "Los builds y los comandos previos al despliegue consumen minutos de pipeline. Tu plan incluye algunos cada mes; los minutos adicionales se facturan por minuto.",
  "usage.buildMinutesUsed":
    "{used} de {included} minutos de build incluidos usados este mes",
  "usage.buildMinutesNear":
    "Estás cerca de tus minutos de build incluidos. Sin un método de pago, los nuevos builds y comandos previos al despliegue se detienen cuando se agoten, hasta el inicio del próximo mes.",
  "usage.buildMinutesSpent":
    "Los minutos de build incluidos se han agotado. Los minutos adicionales se facturan por minuto; sin un método de pago, los nuevos builds y comandos previos al despliegue se detienen hasta el inicio del próximo mes.",
  "usage.bandwidthTitle": "Ancho de banda de salida",
  "usage.bandwidthDescription":
    "El tráfico que tus servicios envían a internet y las descargas de tu almacenamiento de objetos consumen ancho de banda. Tu plan incluye algo cada mes; el ancho de banda adicional se factura a ${rate} por GB.",
  "usage.bandwidthUsed":
    "{used} de {included} GB de ancho de banda incluido usados este mes",
  "usage.bandwidthNear":
    "Estás cerca de tu ancho de banda incluido. Sin un método de pago, los servicios de tu espacio de trabajo pasan a reposo cuando se agote, hasta el inicio del próximo mes.",
  "usage.bandwidthSpent":
    "El ancho de banda incluido se ha agotado. El ancho de banda adicional se factura por GB; sin un método de pago, los servicios de tu espacio de trabajo pasan a reposo hasta el inicio del próximo mes.",
  "usage.customDomainsTitle": "Dominios personalizados",
  "usage.customDomainsDescription":
    "Tu plan incluye una cantidad de dominios personalizados verificados. Cada dominio adicional se cobra por mes, según el tiempo que esté verificado. Nunca se rechaza añadir un dominio por la cantidad.",
  "usage.customDomainsUsed":
    "{used} de {included} dominios personalizados incluidos en uso",
  "usage.customDomainsNear":
    "Estás cerca de los dominios personalizados incluidos en tu plan. Cada dominio adicional se cobra por mes.",
  "usage.customDomainsSpent":
    "Los dominios personalizados incluidos en tu plan están en uso. Cada dominio verificado adicional se cobra por mes.",
  "usage.categoryCustomDomains": "Dominios personalizados",
  "usage.categoryWorkspacePlan": "Plan del espacio de trabajo",
  "usage.chargePlanFee": "Cuota mensual",
  "usage.chargePlanFeeWaived": "Cuota no cobrada: sin servicios ni actividad",
  "usage.chargePlanFeeRate": "Según el tiempo en el plan",
  "usage.planFeeStarts":
    "La cuota del plan, {price} al mes, se cobra a partir del {date} (UTC). Hasta entonces el plan no cuesta nada y puedes cambiarlo.",
  "usage.planFeeCharged":
    "{price} al mes por el tiempo en el plan, facturado al terminar cada mes. Un mes sin servicios y sin actividad no se cobra.",
  "usage.chargeCronMinimum": "Mínimo del Cron Job",
  "usage.chargeCronMinimumRate": "Mínimo de ${minimum}/mes",
  "usage.chargeCustomDomains": "Dominios personalizados fuera del plan",
  "usage.chargeIncluded": "{included} incluidos",
  "usage.pipelineTitle": "Pipeline de build",
  "usage.pipelineDescription":
    "Los builds y los comandos previos al despliegue consumen minutos de pipeline. Los minutos que superan los incluidos en tu plan se facturan por minuto, hasta el límite de gasto mensual que definas. Cuando se alcanza el límite, los builds se detienen hasta el próximo mes.",
  "usage.pipelineSpendLimitValue": "Límite de gasto: {limit} al mes",
  "usage.pipelineSpendLimitNone": "Sin límite de gasto",
  "usage.pipelineSpendLimitSet": "Definir límite de gasto",
  "usage.pipelineSpendLimitEdit": "Editar",
  "usage.pipelineSpendLimitRemove": "Quitar límite",
  "usage.pipelineSpendLimitDialogTitle": "Definir límite de gasto",
  "usage.pipelineSpendLimitDialogDescription":
    "Lo máximo que este espacio de trabajo gasta al mes en minutos de build que superan los incluidos en su plan. Cuando se alcanza, los nuevos builds y comandos previos al despliegue se detienen hasta el inicio del próximo mes.",
  "usage.pipelineSpendLimitLabel": "Límite mensual (USD)",
  "usage.pipelineSpendLimitInvalid":
    "Introduce un importe en dólares estadounidenses, con dos decimales como máximo.",
  "usage.pipelineSpendLimitSave": "Guardar",
  "usage.pipelineSpendLimitSaved": "Límite de gasto definido en {limit} al mes",
  "usage.pipelineSpendLimitRemoved": "Límite de gasto quitado",
  "usage.pipelineSpendLimitError": "No se pudo actualizar el límite de gasto",
  "usage.pipelineSpendLimitUnreadable":
    "No se pudo cargar el límite de gasto. Recarga para intentarlo de nuevo.",
  "usage.pipelineSpendLimitForbidden":
    "Solo los gestores de facturación pueden ver y cambiar el límite de gasto.",
  "usage.resourceCapsNearLimit": "Cerca del límite",
  "usage.resourceCapsLimitReached": "Límite alcanzado",
  "usage.resourceCapsFinishingDeletion": "{count} terminando de eliminarse",
  "usage.resourceCapsFinishingDeletionHint":
    "Sigue contando para tu límite hasta que se complete la eliminación",
  "usage.billingDetailsDeniedTitle":
    "Los detalles de facturación no están disponibles para tu rol",
  "usage.errorTitle": "No se pudo cargar el uso",
  "usage.monthPickerLabel": "Seleccionar mes",
  "usage.currentMonth": "Mes actual",
  "usage.creditsTitle": "Crédito restante",
  "usage.creditsDescription":
    "Crédito promocional que se aplica a las facturas antes de cobrar tu método de pago",
  "usage.creditsExpiryNote": "{amount} caduca el {date}",
  "usage.creditsCardStillRequired":
    "Sigue siendo necesario un método de pago aunque tengas crédito: el crédito cubre primero las facturas y tu tarjeta paga el resto.",
  "usage.colInvoicePeriod": "Periodo",
  "usage.colInvoiceStatus": "Estado",
  "usage.colInvoiceAmount": "Importe",
  "usage.colInvoiceActions": "Acciones",
  "usage.billingSetupTitle": "Configuración de facturación",
  "usage.billingSetupDescription":
    "Cobro de pagos y preparación fiscal de este espacio de trabajo",
  "usage.billingTestMode": "Stripe en modo de prueba",
  "usage.billingMode": "Stripe Billing",
  "usage.billingReady": "Listo",
  "usage.billingActionNeeded": "Se requiere acción",
  "usage.billingCustomerStatus": "Cliente",
  "usage.billingSubscriptionStatus": "Suscripción medida",
  "usage.billingPaymentStatus": "Método de pago",
  "usage.billingTaxStatus": "Impuestos automáticos",
  "usage.billingLifecycleStatus": "Ciclo de cobro",
  "usage.billingLifecycleGrace":
    "El pago falló ({reason}). El espacio de trabajo sigue disponible durante el periodo de gracia; la suspensión reversible está programada después de {deadline}.",
  "usage.billingLifecycleEnforced":
    "La restricción por facturación está activa ({reason}). El cómputo está suspendido, pero las bases de datos, los datos de Key Value, los secretos y la evidencia de facturación no se han eliminado.",
  "usage.billingLifecycleRecovering":
    "Pago recuperado. bex está restaurando solo los recursos modificados por la restricción de facturación.",
  "usage.billingLifecycleExcluded":
    "Un operador ha excluido este espacio de trabajo del cobro de Stripe.",
  "usage.billingLifecycleComped":
    "Este espacio de trabajo se tarifica, pero un operador lo ha dejado totalmente gratuito.",
  "usage.billingLifecycleUnknown":
    "El estado de facturación es {reason}. Usa el portal de facturación o {support}.",
  "usage.billingNoDeadline": "no se informó ningún plazo",
  "usage.billingOff": "Desactivado",
  "usage.billingAddPayment": "Añadir método de pago",
  "usage.billingUpdatePayment": "Actualizar método de pago",
  "usage.billingAddPaymentTest": "Añadir método de pago de prueba",
  "usage.billingUpdatePaymentTest": "Actualizar método de pago de prueba",
  "usage.billingOpenPortal": "Abrir portal de facturación",
  "usage.billingHostedNote":
    "Los datos de pago se introducen solo en páginas alojadas por Stripe. bex nunca envía una clave de servidor de Stripe a tu navegador.",
  "usage.billingUnavailable":
    "Los detalles de facturación no están disponibles en este momento. Inténtalo de nuevo más tarde.",
  "usage.billingCheckoutError":
    "No se pudo abrir Stripe Checkout. Inténtalo de nuevo.",
  "usage.billingPortalError":
    "No se pudo abrir el portal de facturación de Stripe. Inténtalo de nuevo.",
  "usage.paymentRequiredTitle": "Añade un método de pago para continuar",
  "usage.paymentRequiredDescription":
    "Esta acción necesita un método de pago. Completa Stripe Checkout en la nueva pestaña; la acción se reanudará automáticamente cuando esté listo.",
  "usage.paymentRequiredRetrying":
    "Método de pago encontrado. Reintentando tu acción…",
  "usage.paymentRequiredCancel": "Cancelar",
  "usage.planTitle": "Plan",
  "usage.planChange": "Cambiar de plan",
  "usage.paymentMethodTitle": "Método de pago",
  "usage.paymentMethodCard": "{brand} terminada en {last4}",
  "usage.paymentMethodOnFile": "Método de pago registrado",
  "usage.paymentMethodNone": "Sin método de pago",
  "usage.paymentMethodRemove": "Eliminar tarjeta",
  "usage.paymentMethodRemoveCharges":
    "El uso aún no facturado se cobra primero a esta tarjeta. Después se eliminan todos los métodos de pago guardados.",
  "usage.paymentMethodRemoveWait":
    "Podrás volver a añadir una tarjeta a partir del {date}.",
  "usage.paymentMethodRemoveConfirm":
    "Entiendo que, si elimino mi tarjeta, no podré crear ni restaurar mis servicios y funciones de pago hasta después del {date}",
  "usage.paymentMethodRemoveInUse":
    "Debes tener una tarjeta válida mientras haya un servicio de pago activo en tu espacio de trabajo. Para eliminar tu tarjeta, debes bajar de plan, suspender o eliminar tus servicios de pago.",
  "usage.paymentMethodRemoveInUsePlan":
    "Para eliminar tu tarjeta, cambia este espacio de trabajo al plan Hobby.",
  "usage.paymentMethodRemoveInUseStorage":
    "Un disco, una base de datos Postgres y una instancia de Key Value necesitan la tarjeta incluso suspendidos: elimínalos.",
  "usage.paymentMethodRemoveError":
    "No se pudo eliminar la tarjeta. Inténtalo de nuevo.",
  "usage.paymentMethodRemoved":
    "Tarjeta eliminada. Podrás añadir otra a partir del {date}.",
  "usage.paymentMethodLocked":
    "La tarjeta de este espacio de trabajo se eliminó. Podrás añadir un método de pago a partir del {date}.",
  "usage.billedKind.service": "Servicio",
  "usage.billedKind.disk": "Disco",
  "usage.billedKind.postgres": "Postgres",
  "usage.billedKind.key_value": "Key Value",
  "usage.billedKind.custom_domains": "Dominios personalizados",
  "usage.billedKind.workspace_plan": "Plan del espacio de trabajo",
  "usage.billedKind.sandbox": "Sandbox",
  "usage.billedKind.sandbox_snapshot": "Instantánea de sandbox",
  "usage.billedKind.agent_session": "Sesión de agente",
  "usage.billingEmailTitle": "Correo de facturación",
  "usage.billingEmailDescription":
    "Los avisos de facturación de este espacio de trabajo se envían a esta dirección, y sus facturas van dirigidas a ella.",
  "usage.billingEmailHobbyNote":
    "Los espacios de trabajo Hobby usan el correo de la cuenta del propietario. Un correo de facturación propio está disponible en Pro y superiores.",
  "usage.billingEmailNone": "Sin correo de facturación",
  "usage.billingEmailUnreadable": "No se pudo cargar el correo de facturación.",
  "usage.billingEmailEdit": "Editar",
  "usage.billingEmailDialogTitle": "Editar correo de facturación",
  "usage.billingEmailDialogDescription":
    "Los avisos de facturación también llegan a los administradores del espacio de trabajo en sus propias direcciones.",
  "usage.billingEmailLabel": "Dirección de correo",
  "usage.billingEmailSave": "Guardar",
  "usage.billingEmailSaved": "Correo de facturación cambiado a {email}",
  "usage.billingEmailError": "No se pudo actualizar el correo de facturación",
  "usage.billingInfoTitle": "Datos de facturación",
  "usage.billingInfoDescription":
    "Nombre de la empresa, dirección y número de IVA o identificación fiscal que aparecen en cada factura.",
  "usage.billingInfoBillTo": "Facturar a",
  "usage.billingInfoCompanyName": "Nombre de la empresa",
  "usage.billingInfoAddress": "Dirección",
  "usage.billingInfoTaxId": "Identificación fiscal",
  "usage.billingInfoNotSet": "Sin definir",
  "usage.billingInfoUnreadable":
    "No se pudieron cargar los datos de facturación.",
  "usage.billingInfoCustomerNotReady":
    "Primero añade un método de pago; los datos de facturación se guardan con él.",
  "usage.billingInfoAdd": "Añadir datos de facturación",
  "usage.billingInfoEdit": "Editar",
  "usage.billingInfoDialogTitle": "Datos de facturación",
  "usage.billingInfoDialogDescription":
    "Datos de facturación adicionales, como el nombre de la empresa, la dirección o el número de IVA, que aparecerán en todas las facturas a partir de ahora.",
  "usage.billingInfoCompanyNameHint":
    "Déjalo vacío para facturar a nombre del espacio de trabajo.",
  "usage.billingInfoCountry": "País",
  "usage.billingInfoCountryPlaceholder": "Elige un país",
  "usage.billingInfoNoCountry": "Ningún país",
  "usage.billingInfoCountryRequired": "Elige un país",
  "usage.billingInfoLine1": "Línea 1 de la dirección",
  "usage.billingInfoLine2": "Línea 2 de la dirección",
  "usage.billingInfoCity": "Ciudad",
  "usage.billingInfoState": "Estado / provincia / región",
  "usage.billingInfoPostalCode": "Código postal",
  "usage.billingInfoTaxIdType": "Tipo de identificación fiscal",
  "usage.billingInfoSave": "Guardar",
  "usage.billingInfoSaved":
    "Datos de facturación guardados. Las nuevas facturas se emitirán a nombre de {name}.",
  "usage.billingInfoError": "No se pudieron guardar los datos de facturación",
  "usage.includedUsageTitle": "Uso incluido",
  "usage.includedUsageDescription":
    "Lo que incluye el plan de este espacio de trabajo y cuánto se está usando.",
  "usage.chargesTitle": "Cargos",
  "usage.chargesDescriptionEstimate":
    "Acumulado en lo que va de este periodo, con precios del tarifario de bex. Es una estimación, no una factura.",
  "usage.chargesDescriptionInvoiced":
    "Acumulado en lo que va de este periodo, según la tarificación de Stripe.",
  "usage.amountDueAfterCredits": "Importe a pagar tras créditos",
  "usage.chargesEmpty": "No hay uso en este periodo.",
  "usage.coveragePartial": "Datos parciales",
  "usage.coveragePartialLead": "Esta estimación puede subestimar el uso.",
  "usage.coveragePartialThrough": "Medido hasta {through}.",
  "usage.coveragePartialSources": "Fuentes de medición degradadas: {sources}.",
  "usage.expandAll": "Expandir todo",
  "usage.collapseAll": "Contraer todo",
  "usage.totalToDate": "Total del mes hasta la fecha",
  "usage.totalForPeriod": "Total del periodo",
  "usage.totalBillingPeriodWindow":
    "Total de este periodo de facturación ({start} – {end})",
  "usage.totalBillingPeriod": "Total de este periodo de facturación",
  "usage.breakdownMonthToDate": "Desglose anterior: {month} hasta la fecha",
  "usage.projectedTotal": "Total proyectado para {month}",
  "usage.projectedTotalBillingPeriod":
    "Proyectado para este periodo de facturación",
  "usage.chargeFree": "Incluido",
  "usage.resourceDeleted": "(eliminado)",
  "usage.categoryServices": "Servicios",
  "usage.categoryPostgres": "Postgres",
  "usage.categoryKeyValue": "Key Value",
  "usage.categoryObjectStorage": "Almacenamiento de objetos",
  "usage.categoryAgentSessions": "Sesiones de agente",
  "usage.chargeDisk": "Disco",
  "usage.chargeAgentModelCost": "Uso de modelos",
  "usage.chargeAgentModelRate": "Coste del proveedor + 30%",
  "usage.chargeAgentModelInputTokens": "Tokens de entrada",
  "usage.chargeAgentModelOutputTokens": "Tokens de salida",
  "usage.chargeAgentModelCacheReadTokens": "Tokens de lectura de caché",
  "usage.chargeAgentModelCacheWriteTokens": "Tokens de escritura de caché",
  "usage.categorySandboxes": "Sandboxes",
  "usage.chargeCompute": "Cómputo",
  "usage.chargeCronCompute": "Cómputo del Cron Job",
  "usage.chargeBandwidth": "Ancho de banda",
  "usage.chargeBuild": "Minutos de build",
  "usage.chargeStorage": "Almacenamiento",
  "usage.chargeStorageUsed": "Almacenamiento usado",
  "usage.chargeStorageCapacityUnbilled": "Almacenamiento (aún no facturado)",
  "usage.chargeSandboxCompute": "Cómputo de sandbox",
  "usage.chargeSandboxMemory": "Memoria de sandbox",
  "usage.chargeSandboxMemoryUnbilled":
    "Memoria de sandbox (incluida en el cómputo)",
  "usage.chargeSandboxCpu": "CPU de sandbox",
  "usage.chargeSandboxCpuUnbilled": "CPU de sandbox (incluida en el cómputo)",
  "usage.sandboxUsageBilledFromNote":
    "Desde el {date} UTC, un sandbox en ejecución se factura por la CPU que usa y la memoria que tiene asignada. El uso anterior se facturó como cómputo de sandbox.",
  "usage.agentSandboxUsageBilledFromNote":
    "El sandbox de una sesión de agente se factura así desde el {date} UTC; antes, su uso se factura como cómputo de sandbox.",
  "usage.storageCapacityBilledFromNote":
    "A partir del {date} UTC, una base de datos Postgres se factura por la capacidad de almacenamiento que tiene, como en Render, y su almacenamiento usado se muestra a $0; el almacenamiento de un Key Value no se cobra. Antes, ambos se facturaban por el almacenamiento usado.",
  "usage.chargeSandboxSnapshotStorage":
    "Almacenamiento de snapshots de sandbox",
  "usage.chargeObjectStorage": "Almacenamiento",
  "usage.chargeObjectStorageIngress": "Ancho de banda de entrada",
  "usage.chargeObjectStorageEgress": "Ancho de banda de salida",
  "usage.creditsTotalLabel": "Saldo total",
  "usage.invoiceHistoryTitle": "Historial de facturas",
  "usage.invoiceHistoryDescription": "Tus facturas finalizadas.",
  "usage.invoiceKindAgentModelCharge": "Cargo por modelo de agente",
  "usage.invoiceActionsMenu": "Acciones de la factura de {period}",
  "usage.invoicePayNow": "Pagar ahora",
  "usage.invoiceDownloadPdf": "Descargar PDF",
  "usage.invoiceStatusOpen": "Sin pagar",
  "usage.invoiceStatusPaid": "Pagada",
  "usage.invoiceStatusVoid": "Anulada",
  "usage.invoiceStatusUncollectible": "Incobrable",
  "usage.invoiceHistoryChargesNote":
    "Los cargos por modelo de agente realizados durante un mes se descuentan de la factura de ese mes.",
  "usage.creditsAppliedLine":
    "Créditos aplicados −{applied} → importe a pagar {due}",
  "usage.chargesDescriptionPending":
    "Acumulado en lo que va de este periodo, con precios del tarifario de bex.",
  "usage.paymentMethodRejectedPrepaid":
    "No se aceptan tarjetas prepago; añade una tarjeta de crédito o débito.",
  "usage.paymentMethodRejectedUnpaidBalance":
    "Esta tarjeta está vinculada a un saldo impagado; añade otra tarjeta.",
  "usage.paymentMethodRejectedPrepaidKept":
    "La última tarjeta añadida no se aceptó porque es una tarjeta prepago. El método de pago registrado no ha cambiado.",
  "usage.paymentMethodRejectedUnpaidBalanceKept":
    "La última tarjeta añadida no se aceptó porque está vinculada a un saldo impagado. El método de pago registrado no ha cambiado.",
  "usage.agentModelTitle": "Modelo de agente",
  "usage.agentModelPricing":
    "Se factura al coste del proveedor del modelo + 30%.",
  "usage.agentModelStopped":
    "Un turno detenido se cobra por lo que ya se había generado.",
  "usage.agentModelEstimated_one":
    "Incluye {amount} estimado por {count} solicitud detenida",
  "usage.agentModelEstimated_many":
    "Incluye {amount} estimado por {count} de solicitudes detenidas",
  "usage.agentModelEstimated_other":
    "Incluye {amount} estimado por {count} solicitudes detenidas",
  "usage.agentModelMonthToDate": "Mes hasta la fecha",
  "usage.agentModelPeriodTotal": "Total del mes",
  "usage.agentModelBreakdown_one": "Desglose por modelo ({count} modelo)",
  "usage.agentModelBreakdown_many": "Desglose por modelo ({count} de modelos)",
  "usage.agentModelBreakdown_other": "Desglose por modelo ({count} modelos)",
  "usage.agentModelEmpty": "No hay uso de modelos de agente en este periodo.",
  "usage.lessThanAmount": "<{amount}",
  "usage.pipelineMinutesExceeded":
    "Has agotado el máximo de {minutes} que permite tu límite de gasto. {learnMore}.",
  "usage.pipelineMinutesLink": "minutos de pipeline",
  "usage.pipelineMinutesLearnMore": "Más información",
  "usage.invoicePageTitle": "Factura",
  "usage.usagePageTitle": "Uso",
  "usage.pendingInvoicePageTitle": "Factura pendiente",
  "usage.invoiceForPeriodTitle": "Factura de {period}",
  "usage.usageForPeriodTitle": "Uso de {period}",
  "usage.invoiceDownloadButton": "Descargar",
  "usage.invoiceDownloadCsv": "Descargar como CSV",
  "usage.invoiceDownloadPdfMenu": "Descargar como PDF",
  "usage.unpaidInvoiceBannerTitle": "Factura impaga",
  "usage.unpaidInvoiceBannerBody": "Tu factura de {period} está vencida.",
  "usage.unpaidInvoicePayAction": "Pagar factura",
  "usage.noInvoiceForPeriod": "No hay factura para {period}.",
  "usage.noUsageForPeriod": "No hay uso para {period}.",
  "usage.invoiceHistoryAction": "Historial de facturas",
  "usage.pendingInvoiceEntity": "factura pendiente",
  "usage.invoiceSubtotal": "Subtotal",
  "usage.invoiceCreditsApplied": "Créditos aplicados",
  "usage.invoiceTotal": "Total",
  "usage.invoiceBreakdownMonthTotal": "Desglose medido ({period})",
  "usage.invoiceSummaryDescription": "Factura finalizada del {start} al {end}.",
  "usage.invoiceSummaryDescriptionNoRange": "Resumen de factura finalizada.",
};

export default esUsage;
