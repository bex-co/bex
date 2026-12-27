const esServices: Record<string, string> = {
  "services.protectedConfirmationTitle": "Confirmación de entorno protegido",
  "services.protectedConfirmationBody":
    "“{name}” pertenece a un entorno protegido. Introduce el comando sudo exacto devuelto por bex-api para continuar.",
  "services.protectedConfirmationPrompt":
    "Escribe {phrase} a continuación para confirmar.",
  "services.connect": "Conectar",
  "services.connectSSH": "SSH",
  "services.openBrowserTerminal": "Abrir un terminal en el navegador",
  "services.connectInternal": "Interna",
  "services.connectInternalLead":
    "Todos tus servicios de bex en este espacio de trabajo pueden comunicarse internamente a través de su red privada, salvo que un entorno bloquee el tráfico que cruza su límite.",
  "services.connectInternalFreeNote":
    "Los Web Services gratuitos no pueden recibir tráfico de red privada. Mejora tu plan para usar la dirección interna.",
  "services.headerServiceAddress": "Dirección del servicio",
  "services.openPorts": "Puertos abiertos",
  "services.openPortsPrimary": "principal",
  "services.internalCopy": "Copiar dirección interna",
  "services.internalCopied": "Dirección interna copiada",
  "services.internalCopyError": "No se pudo copiar la dirección interna",
  "services.sshCopy": "Copiar comando SSH",
  "services.sshCopied": "Comando SSH copiado",
  "services.sshCopyError": "No se pudo copiar el comando SSH",
  "services.sshUnavailable": "SSH no está disponible",
  "services.sshUnavailableHint":
    "SSH requiere un Web Service, Private Service o Background Worker de pago en ejecución y un gateway activo.",
  "services.sshUnavailableSuspended":
    "Este servicio está suspendido. Reanúdalo para conectarte por SSH.",
  "services.sshUnavailableSuspendedFree":
    "Este servicio está suspendido y SSH necesita un plan de cómputo de pago. Reanudarlo restablece el tráfico; los servicios gratuitos siguen sin incluir acceso a shell.",
  "services.sshUnavailableSuspendedUnpaid":
    "Este servicio está suspendido y SSH necesita un plan de cómputo de pago. Reanudarlo restablece el tráfico; el acceso a shell sigue necesitando un plan de pago.",
  "services.sshUnavailableFree":
    "SSH necesita un plan de cómputo de pago. Los servicios gratuitos no incluyen acceso a shell.",
  "services.sshUnavailablePendingPaidPlan":
    "SSH necesita un plan de cómputo de pago, y este servicio aún se ejecuta en Free. Despliégalo para aplicar su plan de cómputo guardado.",
  "services.sshUnavailableApplyingPaidPlan":
    "SSH necesita un plan de cómputo de pago, y este servicio aún se ejecuta en Free. Su plan de cómputo guardado se aplicará cuando termine el despliegue en curso.",
  "services.sshRemedyResume": "Reanudar servicio",
  "services.sshRemedyChangePlan": "Cambiar plan de cómputo",
  "services.shellDescription":
    "Abre un shell en una instancia en ejecución del servicio desde tu terminal.",
  "services.upgradeShellTitle": "Habilitar acceso a shell",
  "services.upgradeDiskTitle": "Habilitar acceso a disco",
  "services.upgradeDescription":
    "Mejora tu instancia y saca más partido a bex.",
  "services.upgradeShellUnsupported":
    "La shell no está disponible en los planes de cómputo gratuitos.",
  "services.upgradeDiskUnsupported":
    "Los discos no están disponibles en los planes de cómputo gratuitos.",
  "services.upgradeBody":
    "{unsupported} Pasar al plan de cómputo {plan} también incluye:",
  "services.upgradeIncludesZeroDowntime": "Sin tiempo de inactividad",
  "services.upgradeIncludesShell": "Shell web y acceso SSH",
  "services.upgradeIncludesDisks": "Discos persistentes",
  "services.upgradeIncludesScaling": "Escalado",
  "services.upgradeReview": "Ver opciones de mejora",
  "services.upgradeBadgeNotice": "{link} para usar esta función.",
  "services.upgradeBadgeLink": "Mejora tu plan de cómputo",
  "services.shellSampleWelcome": "Te damos la bienvenida a bex Shell.",
  "services.shellSampleIntro":
    "Estas son algunas cosas que puedes hacer con la shell:",
  "services.shellSampleInteract": "Interactuar de forma remota con tu servicio",
  "services.shellSampleCareful":
    "¡Cuidado, astronauta! Ahora estás en un entorno de producción en vivo.",
  "services.shellManageKeys": "Gestionar claves públicas SSH",
  "services.shellUnavailableTitle": "El acceso a shell no está disponible",
  "services.shellUnavailableBody":
    "El acceso a shell requiere un Web Service, Private Service o Background Worker de pago en ejecución y un gateway SSH activo.",
  "services.shellWebTitle": "Shell web",
  "services.shellHeaderCommand": "Comando SSH:",
  "services.shellHeaderWithoutSsh":
    "Ejecuta comandos dentro de tu servicio sin configurar SSH.",
  "services.shellHeaderNeedsKey":
    "{intro} Para que SSH esté disponible, {link}",
  "services.shellHeaderAddKeyLink": "añade una clave pública SSH.",
  "services.shellHeaderRedeploy":
    "{intro} Vuelve a desplegar tu servicio para habilitar el acceso {link}.",
  "services.shellHeaderCronRedeploy":
    "{intro} Vuelve a desplegar tu Cron Job para habilitar el acceso a shell.",
  "services.shellHeaderOffline":
    "{intro} Solo puedes conectarte por {link} a un servicio en ejecución. Tu servicio no está en ejecución.",
  "services.shellNoRunningInstance":
    "El servicio aún no tiene ninguna instancia en ejecución.",
  "services.shellConnecting": "Conectando…",
  "services.shellStillConnecting": "Todavía conectando…",
  "services.shellReconnecting": "Reconectando…",
  "services.shellDisconnected": "El shell se desconectó.",
  "services.shellExited": "El shell terminó.",
  "services.shellExitedWithCode": "El shell terminó con el código {code}.",
  "services.shellNoShell":
    "Esta imagen no tiene /bin/sh, así que el shell no puede iniciarse.",
  "services.shellStartNew": "Iniciar un shell nuevo",
  "services.shellMinimize": "Minimizar",
  "services.shellConnect": "Iniciar shell",
  "services.shellErrorGeneric": "No se pudo iniciar el shell.",
  "services.shellErrorUnavailable":
    "El shell en el navegador no está activado en esta plataforma. Usa el comando SSH de arriba.",
  "services.shellAccessLimited": "El acceso a shell está limitado",
  "services.shellRefusedForbidden":
    "No tienes permiso para abrir un shell en este servicio.",
  "services.shellRefusedGeneric":
    "No pudimos iniciar tu shell. Prueba a recargar la página o a desplegar de nuevo tu servicio manualmente.",
  "services.shellRefusedError": "Error: {message}",
  "services.shellInstanceLabel": "Instancia",
  "services.shellInstancePickerLabel": "Selecciona una instancia",
  "services.shellInstanceOnlyOne":
    "Este servicio solo tiene una instancia. Si lo escalas, podrás conectarte por SSH a distintas instancias.",
  "services.shellInstanceUnavailable": "{instance} no está disponible.",
  "services.shellInstanceConnected": "La conexión ahora es con {instance}.",
  "services.actions": "Acciones",
  "services.statTotal": "Total de servicios",
  "services.statRunning": "En ejecución",
  "services.statSuspended": "Suspendidos",
  "services.cardTitle": "Servicios",
  "services.colName": "Nombre",
  "services.colStatus": "Estado",
  "services.colUrl": "URL",
  "services.colBlueprintName": "Nombre en el Blueprint",
  "services.blueprintNameHelp":
    "Usa este nombre inmutable en services[].name en el manifiesto de tu Blueprint. Los nombres para mostrar y los nombres de host públicos pueden ser distintos.",
  "services.colSlug": "Slug",
  "services.instancesSuspended": "0 ({n} al reanudar)",
  "services.instancesSleeping": "0 ({n} al despertar)",
  "services.colInstances": "Instancias",
  "services.colRevision": "Revisión",
  "services.colCreated": "Creado",
  "services.colActions": "Acciones",
  "services.statusRunning": "En ejecución",
  "services.statusSuspended": "Suspendido",
  "services.statusSleeping": "En reposo",
  "services.undeployedChangesSuspendedHint":
    "Los cambios guardados aún no están activos. Reanuda el servicio y luego despliega para aplicarlos.",
  "services.undeployedChangesHint":
    "Los cambios guardados aún no están activos. Usa un despliegue estándar para aplicarlos.",
  "services.undeployedChangesApplyingHint":
    "Los cambios guardados se activarán cuando termine el despliegue en curso.",
  "services.undeployedChangesOverrideHint":
    "Este despliegue ejecuta {running}, elegido para este despliegue. La imagen guardada es {saved}; un despliegue estándar vuelve a ella.",
  "services.statusSleepingHint":
    "En reposo para ahorrar recursos: se activa con la siguiente solicitud a su URL pública.",
  "services.statusPending": "Pendiente",
  "services.statusBuilding": "Compilando",
  "services.statusDeploying": "Desplegando",
  "services.statusCanceled": "Cancelado",
  "services.statusDeleting": "Eliminando",
  "services.statusFailed": "Fallido",
  "services.statusUnknown": "Desconocido",
  "services.actionsMenu": "Acciones de {name}",
  "services.actionResume": "Reanudar",
  "services.actionRestart": "Reiniciar",
  "services.confirmRestartTitle": "¿Reiniciar {name}?",
  "services.confirmRestartBody":
    "{name} se reinicia con el commit o la imagen que ejecuta ahora. Los commits enviados desde entonces no se despliegan. Las instancias nuevas reemplazan a las antiguas cuando están en buen estado.",
  "services.confirmCancel": "Cancelar",
  "services.toastResumed": "{name} se ha reanudado.",
  "services.toastResumeError":
    "Se produjo un error al reanudar {name}. Inténtalo de nuevo.",
  "services.toastRestartSuccess": "Reiniciando {name}…",
  "services.toastError": "No se pudo actualizar {name}. Inténtalo de nuevo.",
  "services.errorTitle": "No se pudieron cargar los servicios",
  "services.errorBody":
    "Falló la solicitud a bex-api. Comprueba tu conexión y vuelve a intentarlo.",
  "services.emptyTitle": "Aún no hay servicios",
  "services.emptyBody": "Despliega tu primera App y aparecerá aquí.",
  "services.headerServiceId": "ID del servicio:",
  "services.headerServicePhase": "Servicio",
  "services.headerLatestDeploy": "Último despliegue",
  "services.headerDeployInstances": "Instancias:",
  "services.headerDeployInstance": "Instancia:",
  "services.headerRuntime": "Runtime",
  "services.headerMoreFacts": "Detalles",
  "services.headerLastRun": "Última ejecución correcta",
  "services.headerLastRunUtc": "UTC: {time}",
  "services.headerRuns": "Ejecuta",
  "services.headerRunsDockerCmd": "{cmd} de {dockerfile}",
  "services.headerNoSuccessfulRuns": "Aún no hay ejecuciones correctas.",
  "services.suspendedNoticeManual": "Suspendido manualmente",
  "services.suspendedNoticeByYou": "Suspendido por ti",
  "services.suspendedNoticeTitle": "Suspendido",
  "services.suspendedNoticeByPlatform": "Suspendido por bex",
  "services.suspendedNoticeCrashLoop":
    "Este servicio se suspendió por fallos repetidos",
  "services.suspendedNoticeBody":
    "No se te cobra por los servicios suspendidos.",
  "services.suspendedNoticeResume": "Reanudar servicio",
  "services.suspendedNoticeCrashLoopBody":
    "Como tu servicio registró varios fallos en un periodo de 24 horas, lo suspendimos automáticamente para pausar la facturación de su uso. Consulta los logs de tu servicio para diagnosticar el problema. Una vez resuelto, puedes reanudar el servicio y usar Despliegue manual para {link}. Si tienes preguntas, {support}.",
  "services.suspendedNoticeViewLogs": "Ver logs del servicio",
  "services.suspendedNoticeResumeType": "Reanudar {type}",
  "services.suspendedNoticeFreeUsage": "Límite de uso gratuito alcanzado",
  "services.suspendedNoticeFreeUsageBody":
    "Tu servicio queda suspendido hasta el próximo periodo de facturación. Para reanudarlo de inmediato, mejora su plan de cómputo.",
  "services.suspendedNoticeUpgradePlan": "Mejorar plan de cómputo",
  "services.suspendedNoticeHighEgress": "Servicio suspendido",
  "services.suspendedNoticeHighEgressBody":
    "Tu servicio se suspendió por un volumen elevado de tráfico iniciado por el servicio. Para reanudarlo de inmediato, mejora su plan de cómputo.",
  "services.suspendedNoticeBandwidth": "Servicio suspendido por bex",
  "services.suspendedNoticeBandwidthBody":
    "El servicio está suspendido porque has usado todo el ancho de banda del workspace Hobby",
  "services.headerCopyServiceId": "Copiar ID del servicio",
  "services.headerCopyUrl": "Copiar URL del servicio",
  "services.headerMoreUrls": "Mostrar más URL",
  "services.headerMoreUrlsList": "Más URL",
  "services.headerInternalAddress": "Dirección interna",
  "services.headerInternalAddresses": "Direcciones internas",
  "services.headerInternalAddressHelp":
    "Valor host:port privado que se usa para conectarse a este servicio.",
  "services.headerInternalAddressesHelp":
    "Valores host:port privados que se usan para conectarse a este servicio.",
  "services.headerInternalAddressesShowMore": "Mostrar {count} más",
  "services.headerInternalAddressesShowLess": "Mostrar menos",
  "services.headerCopied": "Copiado al portapapeles",
  "services.headerCopyError": "No se pudo copiar al portapapeles",
  "services.navLogs": "Logs",
  "services.navMetrics": "Métricas",
  "services.navRedirects": "Redirecciones/Reescrituras",
  "services.navHeaders": "Encabezados",
  "services.scalingTitle": "Escalado automático",
  "services.autoscaleMinInstances": "Instancias mínimas",
  "services.autoscaleMaxInstances": "Instancias máximas",
  "services.scalingEnabled": "Activar escalado automático",
  "services.scalingMinInstances": "Mín. de instancias",
  "services.scalingMaxInstances": "Máx. de instancias",
  "services.scalingTargetCPU": "% objetivo de CPU",
  "services.scalingTargetMemory": "% objetivo de memoria",
  "services.scalingValidationMinMax":
    "El mínimo de instancias debe ser ≤ el máximo de instancias.",
  "services.scalingSave": "Guardar",
  "services.scalingSaved": "Configuración de escalado automático guardada.",
  "services.scalingDisabled": "Escalado automático desactivado.",
  "services.scalingError":
    "No se pudo actualizar la configuración de escalado automático.",
  "services.scalingDescription":
    "Escala este servicio automáticamente hacia arriba o hacia abajo según la utilización de CPU y memoria.",
  "services.scalingOn": "Escalado automático activado",
  "services.scalingPaidOnly":
    "El escalado automático está disponible en los planes de pago. Mejora tu plan para activarlo.",
  "services.computePlanPendingDeploy":
    "Actualmente en ejecución en {runningPlan}. {savedPlan} entrará en vigor en el próximo despliegue.",
  "services.computePlanApplyingDeploy":
    "Actualmente en ejecución en {runningPlan}. {savedPlan} entrará en vigor cuando termine el despliegue en curso.",
  "services.scalingPendingPaidDeploy":
    "Este servicio sigue ejecutándose en el plan Free. Despliega el plan de cómputo guardado para activar el escalado automático.",
  "services.scalingApplyingPaidDeploy":
    "Este servicio sigue ejecutándose en el plan Free. El plan de cómputo guardado entrará en vigor cuando termine el despliegue en curso.",
  "services.scalingPendingFreeDeploy":
    "Hay una bajada al plan Free guardada para el próximo despliegue. El escalado automático no está disponible en el plan Free.",
  "services.scalingApplyingFreeDeploy":
    "La bajada al plan Free entrará en vigor cuando termine el despliegue en curso. El escalado automático no está disponible en el plan Free.",
  "services.scalingManualPendingPaidDeploy":
    "Este servicio sigue ejecutando una sola instancia Free. Despliega el plan de cómputo guardado para escalar a varias instancias.",
  "services.scalingManualApplyingPaidDeploy":
    "Este servicio sigue ejecutando una sola instancia Free. Podrás escalar a varias instancias cuando termine el despliegue en curso.",
  "services.scalingManualPendingFreeDeploy":
    "Hay una bajada al plan Free guardada para el próximo despliegue. No se puede escalar a más de una instancia mientras esté pendiente.",
  "services.scalingManualApplyingFreeDeploy":
    "La bajada al plan Free entrará en vigor cuando termine el despliegue en curso. No se puede escalar a más de una instancia mientras esté pendiente.",
  "services.scalingPaidOnlyInactive":
    "La configuración de escalado automático está guardada pero inactiva en el plan Free. Se aplicará cuando este servicio pase a un plan de pago. Desactiva el escalado automático para quitar la configuración guardada.",
  "services.scalingProPlanOnly":
    "El escalado automático está disponible en el plan de espacio de trabajo Pro y superiores. Este espacio de trabajo está en Hobby.",
  "services.scalingProPlanOnlyRunning":
    "El escalado automático requiere el plan Pro o superior para el espacio de trabajo. Desactiva la política activa de abajo para volver al número de instancias configurado manualmente.",
  "services.scalingMetricsUnavailableTitle":
    "El escalado automático está en pausa: las métricas de utilización no están disponibles",
  "services.scalingMetricsUnavailableBody":
    "El servicio mantiene su número actual de instancias hasta que se pueda volver a leer la utilización de CPU y memoria. Tu configuración de escalado automático está guardada.",
  "services.scalingOff": "Escalado automático desactivado",
  "services.scalingInstancesTitle": "Número de instancias",
  "services.scalingInstancesHint":
    "bex escala el número de instancias de este servicio dentro del intervalo que especifiques.",
  "services.scalingRunningInstances_one": "En ejecución: {count} instancia",
  "services.scalingRunningInstances_many":
    "En ejecución: {count} de instancias",
  "services.scalingRunningInstances_other": "En ejecución: {count} instancias",
  "services.scalingCPUTitle": "Utilización de CPU objetivo",
  "services.scalingCPUHint":
    "Si la utilización media de CPU está muy por encima o por debajo de este valor, bex añade o quita instancias en consecuencia.",
  "services.scalingMemoryTitle": "Utilización de memoria objetivo",
  "services.scalingMemoryHint":
    "Si la utilización media de memoria está muy por encima o por debajo de este valor, bex añade o quita instancias en consecuencia.",
  "services.scalingCancel": "Cancelar",
  "services.scalingSaveChanges": "Guardar cambios",
  "services.scalingDisableConfirmTitle": "¿Desactivar el escalado automático?",
  "services.scalingDisableConfirmBody":
    "Tu servicio ejecutará el número fijo de instancias especificado en Escalado manual.",
  "services.scalingDisableConfirmAction": "Desactivar",
  "services.scalingEnableConfirmTitle": "¿Activar el escalado automático?",
  "services.scalingEnableConfirmBody":
    "Cuando tu servicio escala, cada instancia en ejecución usa el mismo plan de cómputo y se factura en consecuencia.",
  "services.scalingEnableConfirmAction": "Activar",
  "services.scalingDisableCPUConfirmBody":
    "Desactivar el escalado automático por CPU desactivará por completo el escalado automático de este servicio. ¿Seguro?",
  "services.scalingDisableMemoryConfirmBody":
    "Desactivar el escalado automático por memoria desactivará por completo el escalado automático de este servicio. ¿Seguro?",
  "services.scalingManualTitle": "Escalado manual",
  "services.scalingManualDescription":
    "Ejecuta varias instancias con balanceo de carga automático. Todas las instancias usan el mismo plan de cómputo y se facturan en consecuencia.",
  "services.scalingManualDescriptionFree":
    "Los servicios gratuitos ejecutan una sola instancia. Mejora a un plan de pago para ejecutar varias instancias con balanceo de carga.",
  "services.scalingManualInstances": "Instancias",
  "services.scalingDiskUnsupported":
    "El escalado no es compatible con servidores con discos.",
  "services.scalingDiskChangeSettings": "Cambiar la configuración del disco",
  "services.scalingMetricsTitle": "Métricas recientes",
  "services.scalingMetricsNote":
    "Mostrando las métricas de las últimas 48 horas.",
  "services.scalingMetricsNoteWindow": "Mostrando las métricas de {window}.",
  "services.scalingMetricsViewAll": "Ver todas las métricas.",
  "services.scalingMetricsMemory": "Utilización media de memoria",
  "services.scalingMetricsCPU": "Utilización media de CPU",
  "services.scalingMetricsAcross": "En todas las instancias",
  "services.scalingMetricsEmpty":
    "No se capturaron datos en las últimas 48 horas",
  "services.navEnvironment": "Entorno",
  "services.envTitle": "Variables de entorno",
  "services.envDescription":
    "Define la configuración y los secretos específicos del entorno y lee esos valores desde tu código.",
  "services.envColKey": "Clave",
  "services.envColValue": "Valor",
  "services.envShowMore": "Mostrar más",
  "services.envShowLess": "Mostrar menos",
  "services.envManifestManaged": "Gestionada por el Blueprint",
  "services.envManifestManagedBody":
    "Esta variable está declarada en el render.yaml del servicio. Puedes cambiarla aquí, pero la próxima sincronización del Blueprint la devuelve al valor del archivo.",
  "services.envShowSecret": "Mostrar secreto",
  "services.envShowSecretOne": "Mostrar secreto de {name}",
  "services.envHideSecret": "Ocultar secreto",
  "services.envHideSecretOne": "Ocultar secreto de {name}",
  "services.envCopyValue": "Copiar valor",
  "services.envCopyValueOne": "Copiar valor de {name}",
  "services.envRevealError": "No se pudo cargar el valor.",
  "services.envEmptyTitle": "Sin variables de entorno",
  "services.envEmptyBody": "Añade una variable para configurar este servicio.",
  "services.envUnavailableTitle": "Variables de entorno no disponibles",
  "services.envUnavailableBody":
    "El almacén de secretos no está configurado en este despliegue.",
  "services.envForbiddenTitle": "No autorizado",
  "services.envForbiddenBody":
    "No tienes permiso para ver las variables de entorno de este servicio.",
  "services.envErrorTitle": "No se pudieron cargar las variables de entorno",
  "services.envErrorBody": "Algo salió mal. Inténtalo de nuevo.",
  "services.envAdd": "Añadir variable",
  "services.envExport": "Exportar",
  "services.envExportSuccess": "Se descargó {file}",
  "services.envExportError":
    "No se pudo exportar el entorno completo. No se descargó ningún archivo.",
  "services.envEdit": "Editar",
  "services.envDelete": "Eliminar",
  "services.envValueFor": "Valor de {name}",
  "services.envDeleteOne": "Eliminar {name}",
  "services.envSave": "Guardar",
  "services.envCancel": "Cancelar",
  "services.envKeyPlaceholder": "NAME_OF_VARIABLE",
  "services.envValuePlaceholder": "valor",
  "services.envGenerate": "Generar",
  "services.envGeneratePlaceholder": "Se genera de forma segura al guardar",
  "services.envInvalidKey":
    "Usa hasta 253 letras, dígitos, puntos, guiones y guiones bajos; no “.” ni empezar con “..”.",
  "services.envKeyRule":
    "Las claves de las variables de entorno solo pueden contener letras, dígitos, '_', '-' o '.', y no pueden empezar por un dígito.",
  "services.envKeySingle":
    "La clave no puede ser un solo guion bajo ni un solo punto.",
  "services.envDeleteConfirmTitle": "¿Quitar {key}?",
  "services.envDeleteConfirmBody":
    "El servicio se volverá a desplegar sin esta variable.",
  "services.envRolloutNote":
    "El servicio se está volviendo a desplegar para aplicar el cambio.",
  "services.envSaveSuccess": "{key} guardada",
  "services.envSaveError": "No se pudo guardar {key}",
  "services.envDeleteSuccess": "{key} quitada",
  "services.envDeleteError": "No se pudo quitar {key}",
  "services.secretFilesTitle": "Archivos secretos",
  "services.secretFilesDescription":
    "Guarda archivos de texto plano con datos secretos (como un archivo .env o una clave privada). Accede a ellos durante las compilaciones y en tiempo de ejecución desde la raíz de tu app o desde /etc/secrets/<nombre-de-archivo>.",
  "services.secretFilesDescriptionBuild":
    "Guarda archivos de texto plano con datos secretos (como un archivo .env o una clave privada). Accede a ellos durante las compilaciones desde la raíz de tu app o desde /etc/secrets/<nombre-de-archivo>.",
  "services.secretFilesDescriptionRuntime":
    "Guarda archivos de texto plano con datos secretos (como un archivo .env o una clave privada). Accede a ellos en tiempo de ejecución desde la raíz de tu app o desde /etc/secrets/<nombre-de-archivo>.",
  "services.secretFileColName": "Nombre del archivo",
  "services.secretFileColContent": "Contenido",
  "services.secretFileLoadError":
    "No se pudo cargar el contenido de este archivo secreto.",
  "services.secretFileRevealError":
    "No se pudo cargar el contenido de este archivo secreto. Cierra el diálogo e inténtalo de nuevo.",
  "services.secretFilesEmptyTitle": "Sin archivos secretos",
  "services.secretFilesEmptyBody":
    "Añade un archivo para montar contenido secreto en este servicio.",
  "services.secretFilesUnavailableTitle": "Archivos secretos no disponibles",
  "services.secretFilesUnavailableBody":
    "El almacén de secretos no está configurado en este despliegue.",
  "services.secretFilesForbiddenTitle": "No autorizado",
  "services.secretFilesForbiddenBody":
    "No tienes permiso para ver los archivos secretos de este servicio.",
  "services.secretFilesErrorTitle":
    "No se pudieron cargar los archivos secretos",
  "services.secretFilesErrorBody": "Algo salió mal. Inténtalo de nuevo.",
  "services.secretFileAdd": "Añadir archivo secreto",
  "services.secretFileNamePlaceholder": "filename.ext",
  "services.secretFileContentPlaceholder": "contenido del archivo",
  "services.secretFileInvalidName":
    "Usa hasta 253 letras, dígitos, puntos, guiones y guiones bajos; no “.” ni “..”.",
  "services.secretFileNameRule":
    "Los nombres de archivo solo pueden contener letras, dígitos, '_', '-' o '.', y deben empezar por una letra o '.'.",
  "services.secretFileDeleteConfirmTitle": "¿Quitar {name}?",
  "services.secretFileDeleteConfirmBody":
    "El servicio se volverá a desplegar sin este archivo.",
  "services.secretFileSaveSuccess": "{name} guardado",
  "services.secretFileSaveError": "No se pudo guardar {name}",
  "services.secretFileDeleteSuccess": "{name} quitado",
  "services.secretFileDeleteError": "No se pudo quitar {name}",
  "services.envGroupsTitle": "Grupos de entorno",
  "services.envGroupsDescription":
    "Conjuntos reutilizables de variables de entorno y archivos secretos que puedes vincular a este y a otros servicios.",
  "services.envGroupsEmptyTitle": "Sin grupos de entorno",
  "services.envGroupsEmptyBody":
    "Crea un grupo para compartir configuración entre servicios.",
  "services.envGroupsUnavailableTitle": "Grupos de entorno no disponibles",
  "services.envGroupsUnavailableBody":
    "El almacén de secretos no está configurado en este despliegue.",
  "services.envGroupsForbiddenTitle": "No autorizado",
  "services.envGroupsForbiddenBody":
    "No tienes permiso para ver los grupos de entorno.",
  "services.envGroupsErrorTitle": "No se pudieron cargar los grupos de entorno",
  "services.envGroupsErrorBody": "Algo salió mal. Inténtalo de nuevo.",
  "services.envGroupCreateSubmit": "Crear",
  "services.envGroupNamePlaceholder": "group-name",
  "services.envGroupNameLabel": "Nombre del grupo",
  "services.envGroupInvalidName": "Introduce un nombre de grupo.",
  "services.envGroupLinked": "Vinculado",
  "services.envGroupWorkspaceScope": "Espacio de trabajo",
  "services.envGroupOutOfScope":
    "Con alcance {groupScope}, pero este servicio está en {serviceScope}; sus variables y archivos se siguen aplicando.",
  "services.envGroupOutOfScopeNoEnvironment":
    "Con alcance {groupScope}, pero este servicio no tiene entorno; sus variables y archivos se siguen aplicando.",
  "services.envGroupEmptyContents": "Aún no hay variables ni archivos.",
  "services.envGroupKeyOverridden":
    "Anulada por la variable de entorno {key} del propio servicio",
  "services.envGroupFileOverridden":
    "Anulado por el archivo secreto {name} del propio servicio",
  "services.envGroupKeyShadowedByGroup":
    "Reemplazada por {group}, que se creó más tarde",
  "services.envGroupFileShadowedByGroup":
    "Reemplazado por {group}, que se creó más tarde",
  "services.envGroupOverriddenNote":
    "Las claves tachadas están anuladas por las variables de entorno del propio servicio.",
  "services.envGroupLink": "Vincular",
  "services.envGroupUnlink": "Desvincular",
  "services.envGroupUnlinkAria": "Desvincular {name}",
  "services.envGroupLinkChoiceAria": "{choice}: {name}",
  "services.envGroupLinkOptionsAria": "Más formas de vincular {name}",
  "services.envGroupUnlinkOptionsAria": "Más formas de desvincular {name}",
  "services.envGroupUnlinkConfirmTitle": "Desvincular grupo de entorno",
  "services.envGroupUnlinkConfirmBody":
    "¿Seguro que quieres desvincular {name}?",
  "services.linkChoiceRebuildDeploy": "Vincular, recompilar y desplegar",
  "services.linkChoiceDeploy": "Vincular y desplegar",
  "services.linkChoiceRebuild": "Vincular y recompilar",
  "services.linkChoiceRebuildApply":
    "Vincular, recompilar y aplicar en la próxima ejecución",
  "services.linkChoiceApply": "Vincular y aplicar en la próxima ejecución",
  "services.linkChoiceOnly": "Solo vincular",
  "services.unlinkChoiceRebuildDeploy": "Desvincular, recompilar y desplegar",
  "services.unlinkChoiceDeploy": "Desvincular y desplegar",
  "services.unlinkChoiceRebuild": "Desvincular y recompilar",
  "services.unlinkChoiceRebuildApply":
    "Desvincular, recompilar y aplicar en la próxima ejecución",
  "services.unlinkChoiceApply": "Desvincular y aplicar en la próxima ejecución",
  "services.unlinkChoiceOnly": "Solo desvincular",
  "services.envGroupDelete": "Eliminar",
  "services.envGroupDeleteConfirmTitle": "¿Eliminar {name}?",
  "services.envGroupDeleteConfirmBody":
    "El grupo se quita de todos los servicios a los que está vinculado. Esta acción no se puede deshacer.",
  "services.envGroupCreateSuccess": "{name} creado",
  "services.envGroupCreateError": "No se pudo crear {name}",
  "services.envGroupDeleteSuccess": "Grupo eliminado",
  "services.envGroupDeleteError": "No se pudo eliminar el grupo",
  "services.envGroupLinkSuccess": "Grupo vinculado",
  "services.envGroupLinkError": "No se pudo vincular el grupo",
  "services.envGroupUnlinkSuccess": "Grupo desvinculado",
  "services.envGroupUnlinkError": "No se pudo desvincular el grupo",
  "services.navSettings": "Configuración",
  "services.settingsNavigation": "Secciones de configuración",
  "services.settingsDescription":
    "Configura el nombre, el tamaño de instancia y otros ajustes de este servicio.",
  "services.generalTitle": "General",
  "services.dataCenterHint":
    "Dónde se ejecuta tu servicio. Todos los recursos de bex se ejecutan en este centro de datos, sea cual sea la región con la que se crearon.",
  "services.editRowSave": "Guardar cambios",
  "services.editRowCancel": "Cancelar",
  "services.editRowOptional": "Opcional",
  "services.displayNameLabel": "Nombre del servicio",
  "services.displayNameHint":
    "El ID del servicio sigue siendo {id}; las URL y la infraestructura no cambian.",
  "services.displayNameEdit": "Editar nombre del servicio",
  "services.displayNameSuccess": "Servicio renombrado a “{name}”.",
  "services.displayNameCleared": "Nombre personalizado del servicio borrado.",
  "services.displayNameRefreshFailed":
    "Renombrado a “{name}”, pero esta página no pudo actualizarse. Inténtalo de nuevo o recarga para ver el nombre guardado.",
  "services.displayNameUnpublished":
    "El nuevo nombre se guardó, pero esta página aún no pudo mostrarlo. Usa Intentar de nuevo en el aviso o recarga antes de volver a editarlo.",
  "services.displayNameError":
    "No se pudo renombrar el servicio. Inténtalo de nuevo.",
  "services.settingsInstanceType": "Plan de cómputo",
  "services.settingsNoInstanceType": "Sin plan de cómputo definido",
  "services.settingsUpdate": "Actualizar",
  "services.eventsTriggerPropertyMaxShutdownDelay": "Retraso máximo de apagado",
  "services.settingsHealthChecksTitle": "Comprobaciones de estado",
  "services.settingsHealthChecksDescription":
    "Configura la ruta HTTP que bex consulta periódicamente para supervisar tu servicio.",
  "services.settingsHealthCheckPath": "Ruta de comprobación de estado",
  "services.settingsHealthCheckPathHint":
    "Una ruta HTTP que bex consulta para decidir si tu servicio está en buen estado; debe responder 2xx o 3xx en 5 segundos, y 60 segundos de fallos consecutivos reinician la instancia: apúntala a una ruta barata. Déjala vacía para comprobar solo que el proceso escucha en su puerto, la opción adecuada cuando el servicio no tiene una ruta barata que devuelva 2xx.",
  "services.settingsHealthCheckPathPlaceholder":
    "Vacía: comprobar solo el puerto",
  "services.settingsHealthCheckPathEdit":
    "Editar ruta de comprobación de estado",
  "services.healthCheckPathSuccess":
    "Ruta de comprobación de estado actualizada. Se inició un nuevo despliegue.",
  "services.healthCheckPathError":
    "No se pudo actualizar la ruta de comprobación de estado.",
  "services.eventsTriggerPropertyPort": "Puerto",
  "services.settingsNotificationsTitle": "Notificaciones",
  "services.settingsNotificationsDescription":
    "Elige qué notificaciones de despliegue recibir para este servicio.",
  "services.notificationsLabel": "Notificaciones del servicio",
  "services.notificationsHint":
    "Elige las notificaciones que recibirás para tu servicio. Esta opción anula la configuración predeterminada de tu espacio de trabajo.",
  "services.notificationsLabelCron": "Notificaciones del Cron Job",
  "services.notificationsHintCron":
    "Elige las notificaciones que recibirás para tu Cron Job. Esta opción anula la configuración predeterminada de tu espacio de trabajo.",
  "services.notificationsEdit": "Editar notificaciones del servicio",
  "services.notificationsEditCron": "Editar notificaciones del Cron Job",
  "services.notificationsOptionDefault":
    "Usar el valor predeterminado del espacio de trabajo ({level})",
  "services.notificationsOptionDefaultUnknown":
    "Usar el valor predeterminado del espacio de trabajo",
  "services.notificationsOptionAll": "Todas las notificaciones",
  "services.notificationsOptionFailure": "Solo notificaciones de fallos",
  "services.notificationsOptionNone": "Ninguna",
  "services.notificationsSuccess":
    "Configuración de notificaciones del servicio actualizada.",
  "services.notificationsError":
    "No se pudo actualizar la configuración de notificaciones del servicio.",
  "services.notifyOnFailLabel": "Notificaciones de fallos de despliegue",
  "services.notifyOnFailHint":
    "Por defecto se respeta la preferencia de notificaciones de cada miembro; puedes forzarla a activada o desactivada solo para este servicio.",
  "services.notifyOnFailOptionDefault": "Usar la preferencia del miembro",
  "services.notifyOnFailOptionNotify": "Notificar siempre",
  "services.notifyOnFailOptionIgnore": "No notificar nunca",
  "services.notifyOnFailSuccess":
    "Configuración de notificaciones actualizada.",
  "services.notifyOnFailError":
    "No se pudo actualizar la configuración de notificaciones.",
  "services.planPickerTitle": "Plan de cómputo",
  "services.computeTitle": "Cómputo",
  "services.computeStaticSiteNoPlan":
    "Un Static Site no ejecuta ninguna instancia de cómputo, así que no tiene plan de cómputo.",
  "services.computePlanEdit": "Editar",
  "services.planPickerFreeGroup": "Gratuito",
  "services.planPickerFreeSmtp":
    "Los servicios gratuitos no pueden enviar correo por los puertos SMTP 25, 465 ni 587.",
  "services.planPickerFreeLimits":
    "Las instancias gratuitas entran en reposo tras periodos de inactividad. No admiten acceso SSH, escalado, trabajos puntuales ni discos persistentes.",
  "services.freeSpinDownNotice":
    "Tu instancia gratuita entrará en reposo por inactividad, lo que puede retrasar las solicitudes 50 segundos o más.",
  "services.freeSpinDownUpgrade": "Mejorar ahora",
  "services.freeUsageNotice":
    "Consulta tu {usage} o infórmate sobre los {limits}.",
  "services.freeUsageNoticeLink": "uso gratuito restante",
  "services.freeUsageNoticeLimitsLink": "límites de los servicios gratuitos",
  "services.planPickerPaidSmtp":
    "Los servicios de pago pueden enviar correo por el puerto 587 o 2525 con STARTTLS. Los puertos 25 y 465 no están disponibles en ningún plan.",
  "services.planPickerLegacyFreeWorker":
    "Este Background Worker está en el plan gratuito, que ya no pueden usar los Background Workers. Sigue en ejecución. Al elegir un plan de cómputo de pago sale del plan gratuito y no puede volver.",
  "services.planPickerUntieredWorker":
    "Este Background Worker no tiene plan de cómputo, y los Background Workers ya no pueden usar el plan gratuito. Sigue en ejecución. Elige un plan de cómputo de pago para asignarle uno.",
  "services.planPickerLegacyFreePrivateService":
    "Este Private Service está en el plan gratuito, que ya no pueden usar los Private Services. Sigue en ejecución. Al elegir un plan de cómputo de pago sale del plan gratuito y no puede volver.",
  "services.planPickerUntieredPrivateService":
    "Este Private Service no tiene plan de cómputo, y los Private Services ya no pueden usar el plan gratuito. Sigue en ejecución. Elige un plan de cómputo de pago para asignarle uno.",
  "services.planPickerLegacyFreeCronJob":
    "Este Cron Job está en el plan gratuito, que ya no pueden usar los Cron Jobs. Sigue en ejecución. Al elegir un plan de cómputo de pago sale del plan gratuito y no puede volver.",
  "services.planPickerUntieredCronJob":
    "Este Cron Job no tiene plan de cómputo, y los Cron Jobs ya no pueden usar el plan gratuito. Sigue en ejecución. Elige un plan de cómputo de pago para asignarle uno.",
  "services.planPickerPaidGroup": "De pago",
  "services.planCurrent": "Actual",
  "services.planPickerCancel": "Cancelar",
  "services.planPickerSave": "Guardar",
  "services.reviewComputeLead": "Revisa tu selección de cómputo.",
  "services.reviewAdditionalInstances": "Instancias adicionales",
  "services.reviewInstanceCount_one": "{count} instancia",
  "services.reviewInstanceCount_many": "{count} de instancias",
  "services.reviewInstanceCount_other": "{count} instancias",
  "services.reviewUpdateCompute": "Actualizar cómputo",
  "services.reviewPreDeployDisabled":
    "Cambiar al plan de cómputo Gratuito desactivará el comando previo al despliegue de tu servicio (disponible solo en planes de cómputo de pago).",
  "services.instanceTypePausedReason":
    "“{name}” no está disponible temporalmente; elige {largest} o un plan de cómputo menor.",
  "services.createFieldPlanCronHint":
    "Un Cron Job se factura por segundo mientras se ejecuta. El cargo mínimo es de ${minimum} al mes por Cron Job.",
  "services.planPickerSuccess": "Plan de cómputo actualizado a {name}",
  "services.planPickerError":
    "No se pudo actualizar el plan de cómputo. Inténtalo de nuevo.",
  "services.planPickerErrorTitle":
    "No se pudieron cargar los planes de cómputo",
  "services.planPickerErrorBody":
    "Falló la solicitud a bex-api. Comprueba tu conexión y vuelve a intentarlo.",
  "services.domainsTitle": "Dominios personalizados",
  "services.domainsDescription":
    "Apunta a este servicio los dominios personalizados de tu propiedad.",
  "services.domainColName": "Nombre",
  "services.domainColVerified": "Estado de verificación",
  "services.domainColCertificate": "Estado del certificado",
  "services.domainColActions": "Acciones",
  "services.domainVerified": "Verificado",
  "services.domainWaitingForDns": "Esperando el DNS",
  "services.domainVerificationError": "Error de verificación",
  "services.domainWaitingForVerification": "Esperando la verificación",
  "services.domainCertPending": "Certificado pendiente",
  "services.domainCertIssued": "Certificado emitido",
  "services.domainCertError": "Error de certificado",
  "services.domainVerify": "Verificar",
  "services.domainRetryVerification": "Reintentar verificación",
  "services.domainVerifying": "Verificando...",
  "services.domainVerifyAria": "{action} ({domain})",
  "services.domainViewDnsDetails": "Ver detalles de DNS",
  "services.domainRemove": "Quitar dominio",
  "services.domainDnsRecordsTitle": "Registros DNS del dominio personalizado",
  "services.domainDnsVerifyTitle": "Añadir dominio personalizado",
  "services.domainDnsVerifyDescription":
    "Verifica un dominio nuevo para tu servicio.",
  "services.domainClose": "Cerrar",
  "services.domainNotVerifiedNotice": "No pudimos verificar {name}",
  "services.domainCheckRecords":
    "Comprueba que tus registros DNS sean correctos y sigue las instrucciones especiales para {aaaa} y {caa}.",
  "services.domainAaaaRecords": "registros AAAA",
  "services.domainCaaRecords": "registros CAA",
  "services.domainPropagationSupport":
    "Los cambios de DNS pueden tardar 24 horas o más en {propagate}. Si el problema persiste, {support}.",
  "services.domainPropagateLink": "propagarse",
  "services.domainPropagation":
    "Los cambios de DNS pueden tardar 24 horas o más en propagarse.",
  "services.domainReturnAnyTime":
    "Puedes volver a esta página en cualquier momento para completar la verificación.",
  "services.domainVerifiedNotice": "Verificamos {name}",
  "services.domainCertFailedNotice":
    "No pudimos emitir un certificado para {name}",
  "services.domainCertIssuingNotice":
    "Estamos emitiendo un certificado para {name}",
  "services.domainCertIssuedNotice": "Emitimos un certificado para {name}",
  "services.domainReadDocs": "Leer la documentación",
  "services.domainRemoveTitle": "Quitar dominio personalizado",
  "services.domainRemoveVerifyingSupport":
    "Por favor, {support} antes de quitar este dominio si su verificación está tardando más de lo esperado.",
  "services.domainRemoveVerifyingDelay":
    "Verificar tus registros DNS puede tardar 24 horas o más. Quitar el dominio y volver a añadirlo puede retrasar este proceso.",
  "services.domainRemoveIssuingSupport":
    "Por favor, {support} antes de quitar este dominio si su certificado TLS está tardando más de lo esperado.",
  "services.domainRemoveIssuingDelay":
    "Emitir tu certificado puede tardar una hora o más. Quitar el dominio y volver a añadirlo puede retrasar este proceso.",
  "services.domainRemoveConfirmNamed":
    "¿Seguro que quieres quitar el dominio {name}?",
  "services.domainRemoveStopsServing":
    "bex dejará de atender todas las solicitudes de {name}.",
  "services.domainRemoveConfirm": "¿Seguro que quieres quitar este dominio?",
  "services.domainRemovePartner":
    "{sibling}, que redirige a este dominio, se quita junto con él.",
  "services.domainRemoveDnsAdvice":
    "Por motivos de seguridad, te recomendamos quitar también todos los registros DNS de este dominio que apunten a bex.",
  "services.domainRemoveSudoPrompt":
    "Escribe {phrase} a continuación para confirmar.",
  "services.domainCertRefreshRequested":
    "Se solicitó renovar el certificado de {name}",
  "services.domainCertRefreshError":
    "No pudimos renovar el certificado de {name}. ¿Quieres intentarlo de nuevo?",
  "services.domainsLoadError":
    "Lo sentimos, no pudimos cargar los dominios personalizados de este servicio. Actualiza la página para intentarlo de nuevo.",
  "services.domainActionsMenu": "Acciones de {domain}",
  "services.domainCancel": "Cancelar",
  "services.domainAdd": "Añadir dominio personalizado",
  "services.domainPlaceholder": "www.example.com",
  "services.domainInvalid": "Debe ser un nombre de dominio válido",
  "services.domainAddButton": "Añadir dominio",
  "services.domainStepChooseName": "Elige el nombre de dominio",
  "services.domainStepAddDns": "Añade los registros DNS",
  "services.domainSetupProgress": "Progreso de la configuración del dominio",
  "services.domainStepCompleted": "Completado",
  "services.domainNameLabel": "Nombre de dominio",
  "services.domainRequired": "Obligatorio",
  "services.domainRedirectPreview": "bex {redirect} {from} a {to}",
  "services.domainRedirectLink": "redirigirá",
  "services.domainPairRecords":
    "Para verificar tu dominio raíz y el subdominio {www}, necesitamos que añadas estos dos registros DNS.",
  "services.domainPairRecordsVerified":
    "Verificamos tu dominio raíz y el subdominio {www} con estos dos registros DNS.",
  "services.domainSearch": "Buscar dominios",
  "services.domainSearchClear": "Borrar búsqueda",
  "services.domainNoMatch": "Ningún dominio coincide con tu búsqueda.",
  "services.domainResetSearch": "Restablecer búsqueda",
  "services.domainAddPairSuccess": "Se añadieron {name} y {sibling}",
  "services.domainAddSuccess": "Se añadió {name}",
  "services.domainAddError": "No se pudo añadir {name}",
  "services.domainAddConflict": "{name} ya lo usa otro servicio",
  "services.domainAddConflictHolder":
    "Este dominio ya está en uso en {service}. Elimínalo de ese servicio e inténtalo de nuevo.",
  "services.domainAddReserved":
    "{name} es un nombre de host reservado de la plataforma",
  "services.domainAddOwnPlatformHost":
    "{name} ya es el subdominio de plataforma de este servicio, por lo que no se puede añadir como dominio personalizado",
  "services.domainAddPaymentRequired":
    "{name} superaría los dominios personalizados que incluye tu plan. Añade un método de pago para añadirlo.",
  "services.domainLimitBanner":
    "Has usado {used} {customDomains} incluidos en el plan de tu workspace.",
  "services.domainLimitBannerExtra":
    "Has usado {used} {customDomains} incluidos en el plan de tu workspace, más {extra} adicionales.",
  "services.domainLimitBannerExtraPriced":
    "Has usado {used} {customDomains} incluidos en el plan de tu workspace, más {extra} adicionales a {price} al mes cada uno.",
  "services.domainLimitDocsLink": "dominios personalizados",
  "services.domainLimitHelp": "Acerca del uso de dominios personalizados",
  "services.domainLimitWorkspace": "Este workspace",
  "services.domainLimitServicesHeading":
    "Los siguientes servicios tienen dominios personalizados:",
  "services.domainLimitServiceCount_one": "({count} dominio)",
  "services.domainLimitServiceCount_many": "({count} dominios)",
  "services.domainLimitServiceCount_other": "({count} dominios)",
  "services.domainLimitMoreServices": "y más servicios",
  "services.domainLimitPrice":
    "Los dominios personalizados adicionales cuestan {price} al mes.",
  "services.domainLimitUpgrade":
    "Mejora el plan de tu workspace para incluir más dominios.",
  "services.domainAdditionalChargesTitle": "Cargos adicionales",
  "services.domainAdditionalCharges":
    "Has usado {used} dominios personalizados incluidos en el plan de tu workspace. Añadir este dominio costará {price} al mes.",
  "services.domainRefusedPayment":
    "Tu workspace necesita un método de pago para añadir más dominios personalizados.",
  "services.domainRefusedBilling":
    "Ahora mismo no se pueden facturar más dominios personalizados a tu workspace.",
  "services.domainRefusedPaymentAdmin":
    "Para añadir más dominios personalizados, primero añade una tarjeta a tu workspace.",
  "services.domainRefusedPaymentMember":
    "Para añadir más dominios personalizados, pide a un administrador del workspace que añada un método de pago.",
  "services.domainRefusedPaymentCta": "Añadir tarjeta",
  "services.domainRefusedBillingAdmin":
    "Ahora mismo no se pueden facturar más dominios personalizados a tu workspace. Revisa tu configuración de facturación o {support} si el problema persiste.",
  "services.domainRefusedBillingMember":
    "Ahora mismo no se pueden facturar más dominios personalizados a tu workspace. Pide a un administrador del workspace que revise su configuración de facturación.",
  "services.domainRefusedBillingCta": "Ver facturación",
  "services.domainDeletePairSuccess": "Se quitaron {name} y {sibling}",
  "services.domainDeleteSuccess": "Se quitó {name}",
  "services.domainDeleteError": "No se pudo quitar {name}",
  "services.domainPropagateNote":
    "El DNS y el certificado TLS se propagan en segundo plano.",
  "services.domainDnsSubdomainGuidance":
    "Crea este registro en la zona {zone} de tu proveedor de DNS. El host es relativo a esa zona. La verificación y el certificado TLS se hacen automáticamente cuando resuelva.",
  "services.domainDnsWildcardChallenge":
    "Un dominio comodín también necesita este registro. Permite a bex emitir y renovar el certificado TLS del dominio.",
  "services.domainDnsApexFallback":
    "¿Sin ALIAS/ANAME ni aplanamiento de CNAME? Crea en su lugar este registro A para @. Apunta tu dominio raíz a la IP del balanceador de carga de bex.",
  "services.domainDnsAaaaHint":
    "Elimina cualquier registro AAAA (IPv6) existente de tu dominio para que el tráfico y la validación del certificado lleguen a bex.",
  "services.domainDnsCaaHint":
    "Si tu dominio tiene registros CAA, añade registros para las autoridades de certificación de bex: Let's Encrypt (letsencrypt.org) y Google Trust Services (pki.goog). Un dominio comodín también necesita un registro issuewild para cada una.",
  "services.domainDnsApexGuidance":
    "Los dominios raíz no pueden usar un CNAME simple: crea este registro ALIAS/ANAME (o de aplanamiento de CNAME) en la zona {zone} (@ significa la raíz de la zona). La verificación y TLS se hacen automáticamente cuando resuelva, y bex configura por ti la redirección www ↔ dominio raíz.",
  "services.domainRecordType": "Tipo",
  "services.domainRecordHost": "Host",
  "services.domainRecordTarget": "Destino",
  "services.domainCopyHost": "Copiar el host {type} de {domain}",
  "services.domainCopyTarget": "Copiar el destino {type} de {domain}",
  "services.domainDnsUnavailable":
    "El destino DNS aún no está disponible; vuelve a comprobarlo cuando el servicio esté en ejecución.",
  "services.domainCopied": "Copiado al portapapeles",
  "services.domainCopyError": "No se pudo copiar al portapapeles",
  "services.domainRedirectsTo": "redirige a {canonical}",
  "services.domainVerifySuccess": "{name} verificado",
  "services.domainVerifyError":
    "No pudimos verificar {name}. ¿Quieres intentarlo de nuevo?",
  "services.platformSubdomainTitle": "Subdominio de la plataforma",
  "services.platformSubdomainDescription":
    "Si está activado, tu servicio sigue accesible en su subdominio de la plataforma además de en todos los dominios personalizados. Desactívalo para servir exclusivamente desde dominios personalizados.",
  "services.platformSubdomainEnabled": "Activado",
  "services.platformSubdomainDisabled": "Desactivado",
  "services.platformSubdomainPending":
    "La URL de la plataforma se asigna cuando el servicio está en ejecución.",
  "services.platformSubdomainReachable": "Tu servicio es accesible en {url}.",
  "services.platformSubdomainNotReachable":
    "Tu servicio no es accesible en {url}.",
  "services.platformSubdomainToggleLabel":
    "Alternar el subdominio de la plataforma",
  "services.platformSubdomainNeedsCustomDomain":
    "Añade un dominio personalizado antes de quitar el subdominio de la plataforma.",
  "services.platformSubdomainDisableTitle":
    "Desactivar el subdominio de la plataforma",
  "services.platformSubdomainEnableTitle":
    "Activar el subdominio de la plataforma",
  "services.platformSubdomainDisableBody":
    "Este servicio dejará de ser accesible desde internet en {url}. bex seguirá sirviendo tráfico para todos los dominios personalizados.",
  "services.platformSubdomainEnableBody":
    "Esto reanudará el tráfico público de internet hacia tu servicio en {url}.",
  "services.platformSubdomainSudoPrompt":
    "Escribe {phrase} a continuación para confirmar.",
  "services.platformSubdomainItsSubdomain": "su subdominio de la plataforma",
  "services.subdomainPolicyEnabled":
    "Se activó el subdominio de la plataforma para {name}.",
  "services.subdomainPolicyDisabled":
    "Se desactivó el subdominio de la plataforma para {name}.",
  "services.subdomainPolicyEnableError":
    "Se produjo un error al activar el subdominio de la plataforma. Inténtalo de nuevo.",
  "services.subdomainPolicyDisableError":
    "Se produjo un error al desactivar el subdominio de la plataforma. Inténtalo de nuevo.",
  "services.maintenanceModeTitle": "Modo de mantenimiento",
  "services.maintenanceModeDescription":
    "Deja este servicio fuera de línea tras una página de mantenimiento sin suspenderlo: sus pods siguen en ejecución y solo se redirige el tráfico público.",
  "services.maintenanceModeEnabled": "Activado",
  "services.maintenanceModeDisabled": "Desactivado",
  "services.maintenanceModeSwitchHint":
    "Todos los hosts que sirve este servicio responderán con la página de mantenimiento.",
  "services.maintenanceModePaidOnly":
    "El modo de mantenimiento solo está disponible para instancias de pago.",
  "services.paidOnlyBadge": "De pago",
  "services.paidOnlyUpgrade": "Mejorar plan",
  "services.gatedFeature": "Función restringida",
  "services.maintenanceModePendingPaidPlan":
    "Este servicio aún se ejecuta en Free. Despliégalo para aplicar su plan de cómputo guardado y luego activa el modo de mantenimiento.",
  "services.maintenanceModeApplyingPaidPlan":
    "Este servicio aún se ejecuta en Free. Podrás activar el modo de mantenimiento cuando termine el despliegue en curso.",
  "services.maintenanceModeToggleLabel": "Alternar el modo de mantenimiento",
  "services.maintenanceModeUriLabel":
    "URL de la página de mantenimiento personalizada",
  "services.maintenanceModeUriPlaceholder":
    "https://status.example.com/maintenance (opcional)",
  "services.maintenanceModeUriHint":
    "Se obtiene y se sirve en lugar de la página predeterminada. Déjalo vacío para usar la página de mantenimiento predeterminada de bex. No debe apuntar a la propia URL de este servicio.",
  "services.maintenanceModeUriEdit": "Editar URL de la página de mantenimiento",
  "services.maintenanceModeEnableAction": "Activar el modo de mantenimiento",
  "services.confirmMaintenanceModeTitle": "¿Activar el modo de mantenimiento?",
  "services.confirmMaintenanceModeBody":
    "{name} mostrará una página de mantenimiento a todos los visitantes hasta que lo desactives. Los pods del servicio siguen en ejecución.",
  "services.maintenanceModeEnabledSuccess": "Modo de mantenimiento activado.",
  "services.maintenanceModeDisabledSuccess":
    "Modo de mantenimiento desactivado.",
  "services.maintenancePageSavedSuccess": "Página de mantenimiento guardada.",
  "services.maintenancePageClearedSuccess":
    "Página de mantenimiento predeterminada restaurada.",
  "services.maintenanceModeError":
    "No se pudo actualizar el modo de mantenimiento. Inténtalo de nuevo.",
  "services.edgeCachingTitle": "Caché de borde",
  "services.edgeCachingDescription":
    "Sirve contenido estático desde el borde para mejorar el rendimiento y reducir la carga del servicio.",
  "services.edgeCachingFileTypesLabel":
    "Tipos de archivo almacenables en caché",
  "services.edgeCachingFileTypesHelp":
    "Especifica qué tipos de archivo puede almacenar en caché bex para tu servicio. Puedes ajustar este comportamiento con encabezados {header}.",
  "services.edgeCachingFileTypesEdit":
    "Editar tipos de archivo almacenables en caché",
  "services.edgeCachingOptionNone": "Ninguno",
  "services.edgeCachingOptionNoneDesc":
    "Desactiva la caché de borde y sirve todo el contenido directamente desde tu servicio.",
  "services.edgeCachingOptionStatic": "Archivos estáticos comunes",
  "services.edgeCachingOptionStaticDesc":
    "Solo almacena en caché tipos de archivo que suelen ser estáticos, como imágenes y PDF. Incluye JS y CSS, pero no HTML ni JSON.",
  "services.edgeCachingOptionAll": "Todos los archivos (avanzado)",
  "services.edgeCachingOptionAllDesc":
    "Almacena en caché todas las respuestas de este servicio, salvo que lo impida un encabezado Cache-Control o Set-Cookie.",
  "services.edgeCachingPaidOnly":
    "La caché de borde solo está disponible para instancias de pago.",
  "services.edgeCachingLastPurged": "Última purga",
  "services.edgeCachingLastPurgedHelp":
    "Purgar la caché invalida al instante los archivos en caché para mostrar el contenido más reciente. Ideal después de correcciones urgentes o cuando el contenido está desactualizado.",
  "services.edgeCachingLastPurgedNever": "Nunca",
  "services.edgeCachingLastPurgedBy": "{time} por {member}",
  "services.edgeCachingSaveError":
    "No se pudo guardar el perfil de caché. Inténtalo de nuevo.",
  "services.edgeCachingPurgeAction": "Purgar caché",
  "services.edgeCachingPurgeConfirmTitle": "¿Purgar la caché de borde?",
  "services.edgeCachingPurgeConfirmBody":
    "Esta acción eliminará todos los archivos en caché del borde para que los usuarios reciban el contenido más reciente. No puedes deshacer esta acción.",
  "services.edgeCachingPurgeConfirmAction": "Confirmar y purgar",
  "services.edgeCachingPurgeError":
    "No se pudo purgar la caché. Inténtalo de nuevo.",
  "services.edgeCachingEnableConfirmTitle":
    "¿Activar el almacenamiento en caché perimetral?",
  "services.edgeCachingEnableConfirmHeaders":
    "Los recursos estáticos se almacenarán en caché en el borde según los encabezados Cache-Control de tu aplicación.",
  "services.edgeCachingEnableConfirmRedeploy":
    "La caché se purgará automáticamente al volver a desplegar.",
  "services.edgeCachingEnableConfirmNoteTitle":
    "Nota sobre registros y métricas",
  "services.edgeCachingEnableConfirmNoteLead":
    "Las respuestas en caché no llegarán al servidor de tu aplicación. Estas solicitudes:",
  "services.edgeCachingEnableConfirmNoteAbsent":
    "No aparecerán en los registros del servicio ni en las métricas de solicitudes",
  "services.edgeCachingEnableConfirmNoteLogged":
    "Solo se registrarán si no se encuentran en la caché o si la omiten explícitamente (p. ej., Cache-Control: no-store)",
  "services.edgeCachingEnableConfirmNoteLower":
    "Pueden hacer que el volumen de solicitudes parezca menor en los registros o paneles",
  "services.edgeCachingEnableConfirmAction": "Confirmar",
  "services.edgeCachingPendingActivate":
    "Entrará en vigor después de que tu próximo despliegue active el plan de cómputo de pago.",
  "services.edgeCachingApplyingActivate":
    "Entrará en vigor cuando termine el despliegue en curso y active el plan de cómputo de pago.",
  "services.edgeCachingPendingStop":
    "La caché perimetral permanece activa hasta que tu próximo despliegue aplique el plan Free.",
  "services.edgeCachingApplyingStop":
    "La caché perimetral permanece activa hasta que termine el despliegue en curso y aplique el plan Free.",
  "services.runtimeLabel": "Runtime",
  "services.runtimePlaceholder": "Selecciona un runtime",
  "services.maintenanceModeBannerTitle":
    "El modo de mantenimiento está activado",
  "services.maintenanceModeBannerBody":
    "Los visitantes ven una página de mantenimiento en lugar de este servicio. Los pods siguen en ejecución: desactiva el modo de mantenimiento en Configuración para reanudar el servicio normal.",
  "services.autoDeployDisabledTitle":
    "Auto-Deploy se ha desactivado para evitar despliegues accidentales.",
  "services.autoDeployDisabledRollback":
    "Este servicio se revirtió a un despliegue anterior.",
  "services.autoDeployDisabledManualDeploy":
    "Este servicio se desplegó con un commit específico.",
  "services.autoDeployDisabledSettings": "Configuración de Auto-Deploy",
  "services.deployTitle": "Despliegue",
  "services.deployDescription": "Cómo se ejecuta este Cron Job.",
  "services.deploySuccess": "Configuración del Cron Job guardada.",
  "services.cronScheduleSaved":
    "La próxima ejecución sigue la nueva programación.",
  "services.cronCommandSaved":
    "Un despliegue está aplicando el nuevo comando; las ejecuciones posteriores lo usan.",
  "services.deployError":
    "No se pudo guardar la configuración del Cron Job. Inténtalo de nuevo.",
  "services.deployRefreshFailed":
    "Configuración del Cron Job guardada, pero esta página no pudo actualizarse. Inténtalo de nuevo o recarga para ver la configuración guardada.",
  "services.deployRefreshPending":
    "Configuración guardada: esperando una lectura reciente antes de más ediciones.",
  "services.deployScheduleLabel": "Programación",
  "services.cronScheduleHelp": "La programación del comando como {link}",
  "services.cronScheduleHelpLink": "expresión cron.",
  "services.deploySchedulePlaceholder": "*/5 * * * *",
  "services.deployScheduleEdit": "Editar programación",
  "services.deployCommandEdit": "Editar comando",
  "services.cronScheduleNeverFires":
    "Esta programación nunca se activa: ninguna fecha coincide con su día del mes y mes (p. ej., 31 2 es el 31 de febrero).",
  "services.deployScheduleError":
    "Introduce una expresión cron válida de 5 campos, p. ej. 0 * * * *.",
  "services.deployScheduleRequired": "La programación es obligatoria.",
  "services.deployCommandLabel": "Comando",
  "services.deployCommandPlaceholder": "p. ej. python script.py",
  "services.deployCommandHint":
    "Opcional: anula las instrucciones CMD y ENTRYPOINT de tu Dockerfile con otro comando para iniciar tu servicio.",
  "services.deployCommandNativeHint":
    "El comando que se ejecuta periódicamente.",
  "services.deployCommandRequired": "El comando es obligatorio.",
  "services.buildTitle": "Build",
  "services.buildDescription":
    "Configura cómo bex compila tu servicio a partir de tu repositorio.",
  "services.deploySectionTitle": "Despliegue",
  "services.deploySectionDescription":
    "Configura cómo bex despliega y ejecuta tu servicio.",
  "services.buildDeploySourceLabel": "Origen",
  "services.buildDeploySourceHint":
    "El repositorio Git a partir del cual se compila este servicio. Elige uno de tus repositorios conectados o pega la URL de un repositorio.",
  "services.buildDeploySourcePlaceholder": "https://github.com/owner/repo",
  "services.buildDeploySourceEdit": "Editar origen",
  "services.buildDeploySourceConfirmTitle": "¿Cambiar el origen a {value}?",
  "services.buildDeployBranchLabel": "Rama",
  "services.buildDeployBranchHint":
    "La rama de Git que se compila y despliega.",
  "services.buildDeployBranchEmpty": "main",
  "services.buildDeployBranchPlaceholder": "main",
  "services.buildDeployBranchEdit": "Editar rama",
  "services.buildDeployBranchConfirmTitle": "¿Cambiar la rama a “{value}”?",
  "services.buildDeployRootDirLabel": "Directorio raíz",
  "services.buildDeployRootDirOptional": "Opcional",
  "services.buildDeployRootDirHint":
    "Si se define, los comandos se ejecutan desde este directorio en lugar de la raíz del repositorio. Los cambios de código fuera de él no activan un despliegue automático a menos que coincidan con una ruta incluida en los filtros de compilación. Se usa sobre todo con un monorepo.",
  "services.buildDeployRootDirPlaceholder": "p. ej. backend",
  "services.buildDeployEdit": "Editar directorio raíz",
  "services.buildDeployCancel": "Cancelar",
  "services.verifyRootDirTitle": "Verificar configuración",
  "services.verifyRootDirDescription":
    "La configuración siguiente es relativa al directorio raíz. Revísala y actualízala según sea necesario.",
  "services.verifyRootDirSubmit": "Actualizar campos",
  "services.buildDeploySuccess": "Directorio raíz actualizado.",
  "services.buildDeployError":
    "No se pudo actualizar el directorio raíz. Inténtalo de nuevo.",
  "services.sourceUpdateSuccess": "Origen actualizado.",
  "services.sourceUpdateDeploying":
    "Origen actualizado. Iniciando un nuevo despliegue.",
  "services.sourceUpdateError":
    "No se pudo actualizar el origen. Inténtalo de nuevo.",
  "services.sourceImageTitle": "Imagen",
  "services.sourceBuildDescription": "El origen de compilación de tu {type}",
  "services.sourceCredentialLabel": "Credencial",
  "services.sourceNoCredentials": "Sin credenciales",
  "services.sourceImageDescription": "El origen de la imagen de tu {type}",
  "services.sourceDialogDescription":
    "Selecciona un repositorio Git, un origen de build existente o una imagen Docker. Al enviar se inicia un nuevo despliegue.",
  "services.sourceDialogDescriptionStatic":
    "Selecciona un repositorio Git para este Static Site. Al enviar se inicia un nuevo despliegue.",
  "services.sourceMissing": "No configurado",
  "services.sourceRepoAccessLostTitle":
    "La app de GitHub de bex no puede leer este repositorio",
  "services.sourceRepoAccessLostBody":
    "Los pushes ya no despliegan este servicio. Si el repositorio se movió a otra cuenta de GitHub, instala la app de GitHub en esa cuenta; si no, vuelve a dar a la app acceso al repositorio.",
  "services.sourceEdit": "Editar",
  "services.sourceDialogTitle": "Actualizar origen",
  "services.sourcePickerLabel": "Elige un origen",
  "services.sourceBranchHint":
    "Elige una rama o introduce una que no aparezca en la lista.",
  "services.sourceBranchEmpty":
    "Ninguna rama coincide. Introduce el nombre de una rama.",
  "services.sourceTabBuildSource": "Origen de build",
  "services.sourceBuildSourceLabel": "Origen de build",
  "services.sourceBuildSourceBuildsFrom": "Se compila desde",
  "services.sourceBuildSourceEmpty":
    "Este espacio de trabajo aún no tiene orígenes de build. Crea uno con la API o MCP y luego vincula aquí los servicios a él.",
  "services.sourceBuildSourceLoadError":
    "No se pudieron cargar los orígenes de build de este espacio de trabajo. Cierra el diálogo e inténtalo de nuevo.",
  "services.sourceBuildSourcePlaceholder": "Selecciona un origen de build",
  "services.sourceBuildSourceStartHint":
    "Este origen de build usa un runtime nativo, por lo que el servicio necesita su propio comando de inicio.",
  "services.sourceBuildCommandOptionalHint":
    "Opcional. Déjalo vacío para publicar directamente los archivos del repositorio.",
  "services.sourcePublishDirectoryRequired":
    "Introduce un directorio de publicación.",
  "services.sourceDeploy": "Desplegar",
  "services.sourceDeploying": "Desplegando",
  "services.sourceConnect": "Conectar",
  "services.sourceConnecting": "Conectando",
  "services.startCommandLabel": "Comando de inicio",
  "services.dockerCommandLabel": "Comando de Docker",
  "services.startCommandHint":
    "El comando que inicia este servicio tras un build correcto.",
  "services.startCommandConfirmEmpty": "el comando predeterminado",
  "services.startCommandPlaceholder": "p. ej. npm start",
  "services.startCommandEdit": "Editar comando de inicio",
  "services.dockerCommandEdit": "Editar comando de Docker",
  "services.dockerCommandPlaceholder": "p. ej. bin/server",
  "services.startCommandConfirmTitle":
    "¿Cambiar el comando de inicio a {value}?",
  "services.dockerCommandConfirmTitle":
    "¿Cambiar el comando de Docker a {value}?",
  "services.startCommandConfirmBody":
    "El servicio se vuelve a desplegar con el nuevo comando. Las solicitudes en curso terminan antes de reemplazar las instancias antiguas.",
  "services.startCommandConfirmBodyNeverLive":
    "El servicio se despliega con el nuevo comando. Aún no sirve nada: pasa a estar activo cuando un despliegue tenga éxito.",
  "services.startCommandSuccess": "Comando de inicio actualizado.",
  "services.startCommandError":
    "No se pudo actualizar el comando de inicio. Inténtalo de nuevo.",
  "services.dockerCommandSuccess": "Comando de Docker actualizado.",
  "services.dockerCommandError":
    "No se pudo actualizar el comando de Docker. Inténtalo de nuevo.",
  "services.buildCommandLabel": "Comando de build",
  "services.buildCommandHint":
    "bex ejecuta este comando para compilar tu aplicación antes de cada despliegue.",
  "services.buildCommandHintStatic":
    "bex ejecuta este comando para compilar tu aplicación antes de cada despliegue. Déjalo en blanco para omitir el comando de build.",
  "services.buildCommandConfirmRemoveTitle": "¿Quitar el comando de build?",
  "services.buildCommandBlank": "No puede estar vacío",
  "services.buildCommandPlaceholder": "npm run build",
  "services.buildCommandEdit": "Editar comando de build",
  "services.buildCommandConfirmTitle":
    "¿Cambiar el comando de build a {value}?",
  "services.buildCommandConfirmBody":
    "El servicio se volverá a desplegar con el nuevo comando de build. Las solicitudes existentes se drenarán antes de reemplazar las instancias antiguas.",
  "services.buildCommandConfirmBodyNeverLive":
    "El servicio se compila y despliega con el nuevo comando de build. Aún no sirve nada: pasa a estar activo cuando un despliegue tenga éxito.",
  "services.buildCommandConfirmBodyStatic":
    "Esto inicia una recompilación con el nuevo comando de build. Tu sitio sigue sirviendo su versión publicada actual hasta que el nuevo build se publique correctamente.",
  "services.buildCommandConfirmBodyCron":
    "Esto inicia una recompilación con el nuevo comando de build. Las futuras ejecuciones programadas usarán el nuevo build cuando tenga éxito.",
  "services.staticBuildConfirmBodyNeverLive":
    "Esto inicia un build con el cambio. Tu sitio aún no está publicado: pasa a estar activo cuando este build tenga éxito.",
  "services.buildCommandSuccess": "Comando de build actualizado.",
  "services.buildCommandError":
    "No se pudo actualizar el comando de build. Inténtalo de nuevo.",
  "services.dockerfilePathLabel": "Ruta del Dockerfile",
  "services.dockerfilePathHint":
    "Ruta al Dockerfile, relativa al directorio raíz. Déjala en blanco para usar Dockerfile.",
  "services.dockerfilePathConfirmEmpty": "el Dockerfile predeterminado",
  "services.dockerfilePathPlaceholder": "p. ej. docker/Dockerfile.prod",
  "services.dockerfilePathEdit": "Editar ruta del Dockerfile",
  "services.dockerfilePathConfirmTitle":
    "¿Cambiar la ruta del Dockerfile a {value}?",
  "services.dockerfilePathConfirmBody":
    "El servicio se recompila desde el Dockerfile seleccionado y despliega la imagen resultante.",
  "services.dockerfilePathSuccess": "Ruta del Dockerfile actualizada.",
  "services.dockerfilePathError":
    "No se pudo actualizar la ruta del Dockerfile. Inténtalo de nuevo.",
  "services.dockerContextLabel": "Directorio de contexto de build de Docker",
  "services.dockerContextHint":
    "Contexto de build, relativo al directorio raíz. Déjalo en blanco para usar el directorio raíz.",
  "services.dockerContextConfirmEmpty": "el directorio raíz",
  "services.dockerContextPlaceholder": "p. ej. .",
  "services.dockerContextEdit":
    "Editar directorio de contexto de build de Docker",
  "services.dockerContextConfirmTitle":
    "¿Cambiar el directorio de contexto de build de Docker a {value}?",
  "services.dockerContextConfirmBody":
    "El servicio se recompila con el nuevo contexto de build y despliega la imagen resultante.",
  "services.dockerContextSuccess":
    "Directorio de contexto de build de Docker actualizado.",
  "services.dockerContextError":
    "No se pudo actualizar el directorio de contexto de build de Docker. Inténtalo de nuevo.",
  "services.buildFilterLabel": "Filtros de build",
  "services.buildFilterHint":
    "Activa un despliegue solo cuando un push de git cambie archivos coincidentes. Las rutas son patrones glob relativos a la raíz del repositorio, aunque haya un directorio raíz definido (p. ej. src/**, **/*.md).",
  "services.buildFilterIncludedTitle": "Rutas incluidas",
  "services.buildFilterIncludedHint":
    "Un push despliega solo si un archivo modificado coincide con alguna de estas, incluso fuera del directorio raíz. Vacío significa que se incluyen todas las rutas dentro del directorio raíz.",
  "services.buildFilterIncludedPlaceholder": "p. ej. src/**",
  "services.buildFilterAddIncluded": "Añadir ruta incluida",
  "services.buildFilterRemoveIncluded": "Quitar ruta incluida",
  "services.buildFilterIgnoredTitle": "Rutas ignoradas",
  "services.buildFilterIgnoredHint":
    "Un archivo modificado que coincida con alguna de estas nunca activa un despliegue, aunque también coincida con una ruta incluida.",
  "services.buildFilterIgnoredPlaceholder": "p. ej. docs/**",
  "services.buildFilterAddIgnored": "Añadir ruta ignorada",
  "services.buildFilterRemoveIgnored": "Quitar ruta ignorada",
  "services.buildPathTooLong": "Máximo 512 bytes",
  "services.buildPathControlChar":
    "No debe contener un carácter de control ni una tabulación",
  "services.buildPathBackslash": "Usa / como separador de ruta, no \\",
  "services.buildPathAbsolute":
    "Debe ser relativa al repositorio y no empezar con /",
  "services.buildPathDotDot":
    "Debe permanecer dentro del repositorio: sin segmentos ..",
  "services.buildPathEmptySegment":
    "No debe tener segmentos vacíos: sin // ni / al final",
  "services.buildFilterUnclosedClass": "Un [ nunca se cierra con un ]",
  "services.healthCheckPathSlash":
    "Debe empezar con /, o estar vacía para una comprobación solo del puerto",
  "services.buildFilterSave": "Guardar filtros de build",
  "services.buildFilterSuccess": "Filtros de build actualizados.",
  "services.buildFilterError":
    "No se pudieron actualizar los filtros de build. Inténtalo de nuevo.",
  "services.preDeployLabel": "Comando previo al despliegue",
  "services.preDeployHint":
    "Se ejecuta una vez sobre la nueva imagen antes de que sirva tráfico (p. ej. una migración de base de datos). Un código de salida distinto de cero hace fallar el despliegue y mantiene activa la versión anterior.",
  "services.preDeployPaidOnly":
    "El comando previo al despliegue solo está disponible para instancias de pago.",
  "services.preDeployPlaceholder": "p. ej. npm run migrate",
  "services.preDeployEdit": "Editar comando previo al despliegue",
  "services.healthCheckPathConfirmTitle":
    "¿Cambiar la ruta de comprobación de estado a {value}?",
  "services.healthCheckPathConfirmEmpty": "una comprobación TCP",
  "services.preDeployConfirmTitle":
    "¿Cambiar el comando previo al despliegue a {value}?",
  "services.preDeployConfirmEmpty": "ningún comando previo al despliegue",
  "services.settingRedeployConfirmBody":
    "El servicio se vuelve a desplegar con la nueva configuración. Las solicitudes en curso terminan antes de reemplazar las instancias antiguas.",
  "services.settingRedeployConfirmBodyNeverLive":
    "El servicio se despliega con la nueva configuración. Aún no sirve nada: pasa a estar activo cuando un despliegue tenga éxito.",
  "services.preDeployConfirmBody":
    "El servicio se vuelve a desplegar y el nuevo comando se ejecuta antes de que la nueva versión pase a estar activa. Las solicitudes en curso terminan antes de reemplazar las instancias antiguas.",
  "services.preDeployConfirmBodyNeverLive":
    "El servicio se despliega y el nuevo comando se ejecuta antes de que la versión pase a estar activa. Aún no sirve nada: pasa a estar activo cuando un despliegue tenga éxito.",
  "services.preDeploySuccess":
    "Comando previo al despliegue actualizado. Se inició un nuevo despliegue.",
  "services.preDeployError":
    "No se pudo actualizar el comando previo al despliegue. Inténtalo de nuevo.",
  "services.autoDeployLabel": "Despliegue automático",
  "services.autoDeployOnCommit": "En cada commit",
  "services.autoDeployAfterChecks": "Tras superar las comprobaciones de CI",
  "services.autoDeployOn": "Activado",
  "services.autoDeployOff": "Desactivado",
  "services.autoDeployEdit": "Editar despliegue automático",
  "services.autoDeployViaGitHub":
    "Un push a la rama seguida vuelve a desplegar automáticamente mediante la app de GitHub.",
  "services.autoDeployViaWebhook":
    "Un push solo vuelve a desplegar si el webhook de git manual del repositorio está configurado con el BEX_WEBHOOK_SECRET de esta instalación.",
  "services.autoDeployUnavailable":
    "El despliegue automático no puede ejecutarse para este repositorio: GitHub no envía sus pushes a bex. Conecta el repositorio mediante la app de GitHub o activa los despliegues con el Deploy Hook.",
  "services.autoDeployUnavailableCron":
    "El despliegue automático no puede ejecutarse para este repositorio: GitHub no envía sus pushes a bex. Conecta el repositorio mediante la app de GitHub o despliega con Build manual en la página Despliegues.",
  "services.autoDeployDeliveryUnknown":
    "Comprobando cómo llega a bex un push a la rama seguida… Si esto persiste, GitHub no es accesible y no se puede confirmar el método de entrega.",
  "services.autoDeployOnSuccess": "Despliegue automático activado.",
  "services.autoDeployChecksSuccess":
    "El despliegue automático ahora espera a que pasen las comprobaciones de CI.",
  "services.autoDeployOffSuccess": "Despliegue automático desactivado.",
  "services.autoDeployError":
    "No se pudo cambiar el despliegue automático. Inténtalo de nuevo.",
  "services.deployHookTitle": "Deploy Hook",
  "services.deployHookDescription":
    "Activa un despliegue desde CI con una única URL secreta.",
  "services.deployHookURLLabel": "URL del Deploy Hook",
  "services.deployHookReveal": "Mostrar la URL del Deploy Hook",
  "services.deployHookHide": "Ocultar la URL del Deploy Hook",
  "services.deployHookCopy": "Copiar la URL del Deploy Hook",
  "services.deployHookCopied": "URL del Deploy Hook copiada.",
  "services.deployHookCopyError": "No se pudo copiar la URL del Deploy Hook.",
  "services.deployHookSecretHint":
    "Mantén esta URL en secreto. Cualquiera que la tenga puede desplegar este servicio sin una clave de API.",
  "services.deployHookRegenerate": "Regenerar Hook",
  "services.deployHookRegenerateTitle": "¿Regenerar el Deploy Hook?",
  "services.deployHookRegenerateWarning":
    "La URL actual dejará de funcionar de inmediato. Actualiza todos los sistemas de CI, cron jobs e integraciones que la usen.",
  "services.deployHookCancel": "Cancelar",
  "services.deployHookRegenerateConfirm": "Regenerar",
  "services.deployHookRegenerated":
    "Deploy Hook regenerado. La URL anterior ya no funciona.",
  "services.deployHookRegenerateError":
    "No se pudo regenerar el Deploy Hook. Inténtalo de nuevo.",
  "services.deployHookLoadError": "No se pudo cargar la URL del Deploy Hook.",
  "services.colType": "Tipo",
  "services.typeWeb": "Web Service",
  "services.typePrivate": "Private Service",
  "services.typeWorker": "Background Worker",
  "services.typeCron": "Cron Job",
  "services.typeStatic": "Static Site",
  "services.staticCancel": "Cancelar",
  "services.publishPathEscapes":
    "Esta ruta sale del repositorio. Un directorio de publicación se resuelve desde el directorio raíz, así que quita los segmentos ..",
  "services.publishPathControlChar":
    "No debe contener un carácter de control ni un salto de línea",
  "services.publishPathLabel": "Directorio de publicación",
  "services.publishPathPlaceholder": "dist",
  "services.publishPathEdit": "Editar directorio de publicación",
  "services.publishPathHint":
    "La ruta relativa del directorio que contiene los recursos compilados que se publican. Ejemplos: {build}, {dist} y {frontend}.",
  "services.publishPathSaved": "Directorio de publicación actualizado",
  "services.publishPathRepublishNote":
    "El sitio se volverá a publicar en breve.",
  "services.publishPathError":
    "No se pudo actualizar el directorio de publicación",
  "services.routesTitle": "Redirecciones y reescrituras",
  "services.routesHint":
    "Se evalúan en orden y gana la primera coincidencia. Una redirección devuelve 301; una reescritura sirve otra ruta (un fallback de SPA reescribe /* a /index.html). Un segmento :name captura un segmento de ruta, p. ej. /blog/posts/:postid → /blog/:postid.",
  "services.routeAdd": "Añadir regla",
  "services.routeType": "Acción",
  "services.routeSource": "Origen",
  "services.routeDestination": "Destino",
  "services.routeRewrite": "Reescritura",
  "services.routeRedirect": "Redirección",
  "services.routeTypeAria": "Acción de la regla {n}",
  "services.routeSourceAria": "Origen de la regla {n}",
  "services.routeDestinationAria": "Destino de la regla {n}",
  "services.routeMoveUp": "Subir la regla {n}",
  "services.routeMoveDown": "Bajar la regla {n}",
  "services.routeRemove": "Quitar la regla {n}",
  "services.routesLimitReached": "Se alcanzó el máximo de {max} reglas.",
  "services.routesLimitExceeded":
    "Se permiten como máximo {max} reglas. Quita las reglas sobrantes para guardar.",
  "services.routesSave": "Guardar rutas",
  "services.staticRuleRequired": "Obligatorio",
  "services.staticRulePathSlash": "Debe ser una ruta que empiece con /",
  "services.staticRuleExternalHost":
    "Usa una URL http(s) simple con un host fijo, p. ej. https://example.org/new",
  "services.staticRuleRewritePublicHost":
    "Debe ser un host accesible públicamente, no una dirección privada, de bucle local, link-local ni interna",
  "services.staticRuleLocalPath": "Debe ser una ruta de este sitio, no //host",
  "services.staticRuleDestinationPathOrUrl":
    "Debe ser una ruta o una URL http(s)",
  "services.staticRuleFixRows": "Corrige las filas marcadas para guardar.",
  "services.staticRuleEmptyRow": "Rellena o quita la fila vacía para guardar.",
  "services.staticRuleRow": "Fila {row}:",
  "services.staticRulePathTooLong": "Máximo 2048 bytes",
  "services.staticRuleSourceRepeatsPlaceholder":
    "Cada :name solo puede aparecer una vez en el origen",
  "services.staticRuleUndeclaredPlaceholder":
    "Usa un :name que el origen no declara",
  "services.staticRuleHeaderNameTooLong": "Máximo 256 caracteres",
  "services.staticRuleHeaderNameInvalid":
    "No es un nombre de encabezado HTTP válido",
  "services.staticRuleHeaderNameReserved":
    "Este encabezado lo define el servidor y no se puede anular",
  "services.staticRuleHeaderValueTooLong": "Máximo 4096 bytes",
  "services.staticRuleHeaderValueInvalid":
    "Contiene un carácter que un valor de encabezado no admite",
  "services.staticRuleCookieDomain":
    "Set-Cookie no puede definir un Domain en alojamiento compartido",
  "services.staticRoutesSaved": "Rutas actualizadas",
  "services.staticRoutesError": "No se pudieron actualizar las rutas",
  "services.headersTitle": "Encabezados de respuesta",
  "services.headersHint":
    "Encabezados de respuesta personalizados que se añaden a las respuestas cuya ruta coincide. Los encabezados de estructura del cuerpo y de conexión, como Content-Length, los define el servidor y no se pueden anular. Define Content-Encoding solo en archivos que estén realmente almacenados comprimidos.",
  "services.headerAdd": "Añadir encabezado",
  "services.headerPath": "Ruta",
  "services.headerName": "Nombre",
  "services.headerValue": "Valor",
  "services.headerPathAria": "Ruta del encabezado {n}",
  "services.headerNameAria": "Nombre del encabezado {n}",
  "services.headerValueAria": "Valor del encabezado {n}",
  "services.headerRemove": "Quitar el encabezado {n}",
  "services.headersLimitReached": "Se alcanzó el máximo de {max} encabezados.",
  "services.headersLimitExceeded":
    "Se permiten como máximo {max} encabezados. Quita los encabezados sobrantes para guardar.",
  "services.headersSave": "Guardar encabezados",
  "services.staticHeadersSaved": "Encabezados actualizados",
  "services.staticHeadersError": "No se pudieron actualizar los encabezados",
  "services.typeUnknown": "Servicio",
  "services.cronRunColDuration": "Duración",
  "services.cronRunStatusSucceeded": "Ejecución correcta",
  "services.cronRunStatusFailed": "Ejecución fallida",
  "services.cronRunStatusCanceled": "Cancelada",
  "services.cronRunStatusInProgress": "En curso",
  "services.cronRunStatusLastSuccessful": "Última ejecución correcta",
  "services.cronRunCancel": "Cancelar",
  "services.cronRunCancelError": "No se pudo cancelar la ejecución de cron.",
  "services.cronTriggerRun": "Iniciar ejecución",
  "services.cronTriggerError":
    "No se pudo iniciar una ejecución. Inténtalo de nuevo en un momento.",
  "services.cronTriggerForbidden":
    "No tienes permiso para ejecutar este Cron Job.",
  "services.cronTriggerNoBuild":
    "No se detectó ninguna build correcta. Consulta {deploys}.",
  "services.cronTriggerSuspended":
    "Reanuda este Cron Job para iniciar una ejecución.",
  "services.cronRunsLoadMore": "Cargar más",
  "services.cronRunsLoadingMore": "Cargando…",
  "services.cronRunsLoadError":
    "No se pudieron cargar las ejecuciones de cron.",
  "services.cronRunsLoadFailed":
    "Lo sentimos. No pudimos cargar las ejecuciones de este Cron Job. ¿Recargas e intentas de nuevo?",
  "services.cronRunsSearchPlaceholder": "Buscar ejecuciones del Cron Job",
  "services.cronRunsSearchClear": "Borrar búsqueda",
  "services.cronRunsColRun": "Ejecución",
  "services.cronRunsColTrigger": "Origen",
  "services.cronRunTitle": "Ejecución del Cron Job",
  "services.cronRunStartedAgo": "Ejecutado {timestamp}",
  "services.cronRunBy": "por {user}",
  "services.cronRunByYou": "por ti",
  "services.cronRunCanceledBy": "Cancelada por {user}",
  "services.cronRunCanceledByYou": "Cancelada por ti",
  "services.cronRunTriggerScheduled": "Programada",
  "services.cronRunTriggerManual": "Manual",
  "services.cronRunsNoMatchTitle": "No hay resultados",
  "services.cronRunsNoMatchBody":
    "¿No encuentras lo que buscas? Prueba a ajustar la búsqueda y revisa si hay errores tipográficos.",
  "services.cronRunsResetSearch": "Restablecer búsqueda",
  "services.cronRunsEmptyRecentTitle":
    "Este Cron Job no se ha ejecutado en los últimos 90 días.",
  "services.cronRunsEmptyRecentBody":
    "Puedes iniciar una ejecución manualmente o esperar a la siguiente ejecución programada.",
  "services.cronRunsEmptyNeverTitle": "Este Cron Job aún no se ha ejecutado.",
  "services.cronRunsEmptyNeverBody":
    "Se ejecutará cuando termine su primera build, o puedes iniciar una ejecución manualmente.",
  "services.cronRunsCount_one": "{count} ejecución",
  "services.cronRunsCount_many": "{count} de ejecuciones",
  "services.cronRunsCount_other": "{count} ejecuciones",
  "services.deleteOrSuspendTitle": "Eliminar o suspender",
  "services.deleteConfirmPrompt":
    "Escribe {phrase} a continuación para confirmar.",
  "services.deleteCancel": "Cancelar",
  "services.deleteServiceType": "Eliminar {type}",
  "services.deleteConfirmResources":
    "Todos los recursos de {name} dejarán de funcionar de inmediato. Esta acción no se puede deshacer.",
  "services.deleteConfirmQuestion": "¿Seguro que quieres eliminar este {type}?",
  "services.deleteFailed":
    "No se pudo eliminar el servicio por completo. ¿Intentarlo de nuevo?",
  "services.suspendServiceType": "Suspender {type}",
  "services.resumeServiceType": "Reanudar {type}",
  "services.suspendNotBilled":
    "No se te cobrará por los servicios suspendidos.",
  "services.suspendConfirmBody": "Confirma que quieres suspender {name}.",
  "services.suspendConfirmPrompt":
    "Escribe {phrase} a continuación para confirmar.",
  "services.toastSuspended": "{name} se ha suspendido.",
  "services.toastSuspendError":
    "Se produjo un error al suspender {name}. Inténtalo de nuevo.",
  "services.buildAndDeployTitle": "Build y despliegue",
  "services.deleteSuccess": "{name} eliminado",
  "services.newServiceButton": "Nuevo servicio",
  "services.createTitle": "Nuevo servicio",
  "services.createWebTitle": "Nuevo Web Service",
  "services.createWebDescription":
    "Despliega un Web Service desde un repositorio Git o una imagen de Docker.",
  "services.createPrivateTitle": "Nuevo Private Service",
  "services.createPrivateDescription":
    "Despliega un Private Service desde un repositorio Git o una imagen de Docker.",
  "services.createWorkerTitle": "Nuevo Background Worker",
  "services.createWorkerDescription":
    "Despliega un Background Worker desde un repositorio Git o una imagen de Docker.",
  "services.createStaticTitle": "Nuevo Static Site",
  "services.createStaticDescription":
    "Compila y despliega un Static Site desde un repositorio Git.",
  "services.createCronTitle": "Nuevo Cron Job",
  "services.createCronDescription":
    "Ejecuta un comando de forma recurrente según una programación.",
  "services.createSourceTitle": "Código fuente",
  "services.createTabGitHub": "GitHub",
  "services.createTabPublicGit": "URL de Git pública",
  "services.createTabImage": "Imagen existente",
  "services.createRepoSearchShort": "Buscar…",
  "services.createRepoCurrent": "Actual",
  "services.createRepoSearchPlaceholder": "Buscar repositorios…",
  "services.createRepoPrivateBadge": "Privado",
  "services.createRepoEmpty": "No se encontraron repositorios.",
  "services.createRepoNoMatch": "Ningún repositorio coincide con tu búsqueda.",
  "services.createRepoEmptyHint":
    "Da a bex acceso a un repositorio en GitHub o conecta otra cuenta.",
  "services.createRepoLoadError": "No se pudieron cargar tus repositorios.",
  "services.createRepoListLabel": "Repositorios",
  "services.createRepoClearSearch": "Borrar búsqueda",
  "services.sourceNoChangesDeploy": "No hay cambios que desplegar.",
  "services.sourceNoChangesConnect": "No hay cambios que conectar.",
  "services.sourceSelectRepo": "Selecciona un repositorio.",
  "services.sourceSelectBuildSource": "Selecciona un origen de build.",
  "services.sourceEnterRepoUrl": "Introduce la URL de un repositorio.",
  "services.sourceEnterImage": "Introduce una imagen.",
  "services.createRepoOpenCredentials": "Abrir Credenciales",
  "services.sourcePending": "Nuevo origen: {source}",
  "services.sourceBranchLocked": "Disponible cuando elijas un repositorio.",
  "services.sourceNoBuildSources": "No hay ningún origen de build para elegir.",
  "services.sourceFixField": "Completa los campos de arriba para continuar.",
  "services.createRepoNoMatchHint":
    "¿No aparece? Da a bex acceso a él en GitHub o conecta otra cuenta.",
  "services.sourceBranchLockedUrl":
    "Disponible cuando introduzcas la URL de un repositorio.",
  "services.createGitConnectPromptTitle": "Conectar GitHub",
  "services.createGitConnectPromptBody":
    "Conecta tu cuenta de GitHub para desplegar desde repositorios privados o públicos.",
  "services.createPublicUrlLabel": "URL del repositorio",
  "services.createPublicUrlPlaceholder": "https://github.com/you/your-repo",
  "services.createPublicUrlError":
    "Introduce una URL https:// o una URL SSH de GitHub (git@github.com:owner/repo.git).",
  "services.createPublicUrlFileError":
    "Usa la URL del repositorio, no la de una página de archivo.",
  "services.createImageLabel": "URL de la imagen",
  "services.createImagePlaceholder": "docker.io/library/nginx:latest",
  "services.imageCheckFullName": "Indica el nombre completo de la imagen.",
  "services.imageCheckGitRepository":
    "URL de imagen no válida: ¿querías desplegar un repositorio Git en su lugar?",
  "services.imageUrlDescription": "La URL de tu imagen externa.",
  "services.imageCheckHelper":
    "Despliega una imagen desde un registro de Docker",
  "services.imageCheckChecking": "Comprobando la imagen",
  "services.imageCheckDoesNotExist":
    "No se encontró ninguna imagen pública. Parece que estás usando una imagen privada: añade una credencial o revisa si la URL de la imagen tiene errores.",
  "services.imageCheckDoesNotExistWithCredential":
    "La URL de la imagen y la credencial de registro indicadas no son válidas.",
  "services.imageCheckInvalidUrl": "La URL de la imagen indicada no es válida.",
  "services.imageCheckInvalidCredential":
    "La credencial de registro indicada no es válida.",
  "services.imageCheckUnsupportedPlatform":
    "La URL indicada apunta a una imagen con una plataforma no válida. Las imágenes deben compilarse para la plataforma linux/amd64.",
  "services.imageCheckTooLarge":
    "El tamaño comprimido de esta imagen de Docker supera el límite permitido.",
  "services.imageCheckError": "Se produjo un error.",
  "services.imageCheckPublic":
    "Es una imagen pública a la que se puede acceder sin credenciales.",
  "services.imageCheckAuthorized":
    "Pudimos autorizar el acceso a esta imagen con la credencial seleccionada.",
  "services.createBlockedImageChecking": "Comprobando la imagen…",
  "services.createBlockedImage":
    "Esta imagen no se puede desplegar. Revisa la URL de la imagen y la credencial.",
  "services.sourceCheckingImage": "Comprobando la imagen…",
  "services.createRegistryCredentialLabel": "Credencial de registro",
  "services.createRegistryCredentialPlaceholder":
    "Selecciona una credencial de registro",
  "services.createRegistryCredentialNone": "Sin credencial — imagen pública",
  "services.createRegistryCredentialDescription":
    "Elige una credencial guardada del espacio de trabajo cuando la imagen o la imagen base del Dockerfile sea privada.",
  "services.registryCredentialEmpty":
    "No hay credenciales de registro guardadas.",
  "services.registryCredentialListError":
    "No se pudieron cargar las credenciales de registro.",
  "services.registryCredentialManage": "Gestionar credenciales de registro",
  "services.registryCredentialAdd": "Añadir credencial",
  "services.registryCredentialSave": "Guardar credencial",
  "services.registryCredentialSaved": "Credencial de registro actualizada.",
  "services.registryCredentialCleared": "Credencial de registro eliminada.",
  "services.registryCredentialError":
    "No se pudo actualizar la credencial de registro.",
  "services.headerRegistryCredential": "Credencial de registro:",
  "services.createSettingsTitle": "Configuración",
  "services.createFieldName": "Nombre",
  "services.createFieldNamePlaceholder": "my-service",
  "services.createFieldNameError":
    "Introduce un nombre de hasta 100 caracteres, sin saltos de línea ni caracteres de control.",
  "services.createFieldNameResourceName": "Nombre del recurso: {name}",
  "services.createFieldNameTaken": "El nombre ya está en uso",
  "services.createFieldNameUseSuggestion": "Usar {name}",
  "services.createFieldNameChecking": "Comprobando disponibilidad…",
  "services.createFieldBranch": "Rama",
  "services.createFieldBranchPlaceholder":
    "Rama predeterminada del repositorio",
  "services.createFieldRootDir": "Directorio raíz",
  "services.createFieldRootDirPlaceholder": "p. ej. backend",
  "services.createFieldRootDirHint":
    "Subdirectorio desde el que compilar. Déjalo en blanco para usar la raíz del repositorio.",
  "services.createFieldRuntime": "Entorno de ejecución",
  "services.createFieldBuildCommand": "Comando de build",
  "services.createFieldStartCommand": "Comando de inicio",
  "services.createFieldDockerfilePath": "Ruta del Dockerfile",
  "services.createFieldDockerfilePathPlaceholder": "Dockerfile",
  "services.createFieldDockerfilePathHint":
    "Ruta relativa al directorio raíz. Déjalo en blanco para usar Dockerfile.",
  "services.createFieldDockerCommand": "Comando de Docker",
  "services.createFieldDockerCommandPlaceholder": "Usar el CMD del Dockerfile",
  "services.imageCommandPlaceholder":
    "Usar el comando predeterminado de la imagen",
  "services.createRuntimeNode": "Node",
  "services.createRuntimePython": "Python 3",
  "services.createRuntimeGo": "Go",
  "services.createRuntimeRuby": "Ruby",
  "services.createRuntimeRust": "Rust",
  "services.createRuntimeElixir": "Elixir",
  "services.createRuntimeDocker": "Docker",
  "services.createFieldPlan": "Plan de cómputo",
  "services.createFieldAutoDeploy": "Despliegue automático al hacer push",
  "services.createFieldAutoDeployHint":
    "Vuelve a desplegar automáticamente cuando haces push a esta rama.",
  "services.createCancel": "Cancelar",
  "services.createSubmit": "Desplegar servicio",
  "services.createSuccess": "Desplegando {name}…",
  "services.createError": "No se pudo crear {name}. Inténtalo de nuevo.",
  "services.scaleSuccess_one": "Escalando a {count} instancia…",
  "services.scaleSuccess_many": "Escalando a {count} de instancias…",
  "services.scaleSuccess_other": "Escalando a {count} instancias…",
  "services.scaleError": "No se pudo actualizar el número de instancias.",
  "services.createTypePickerTitle": "Tipo de servicio",
  "services.createTypeWebDesc": "Expón tu servicio en una URL pública",
  "services.createTypePrivateDesc":
    "Accesible solo dentro de la red de la plataforma",
  "services.createTypeWorkerDesc":
    "Ejecuta procesamiento en segundo plano sin puerto ni URL",
  "services.createTypeCronDesc": "Ejecuta un comando de forma periódica",
  "services.createTypeStaticDesc":
    "Compila y sirve un sitio estático desde almacenamiento de objetos",
  "services.createFieldSchedule": "Programación",
  "services.createFieldSchedulePlaceholder": "*/5 * * * *",
  "services.createFieldScheduleError":
    "Introduce una expresión cron válida de 5 campos, p. ej. 0 0 * * *.",
  "services.createFieldCommand": "Comando",
  "services.createFieldCommandPlaceholder": "python script.py",
  "services.createFieldCommandHint":
    "El comando que se ejecuta periódicamente.",
  "services.createFieldPublishPath": "Directorio de publicación",
  "services.createFieldPublishPathPlaceholder": "p. ej., dist",
  "services.createFieldPublishPathHint":
    "La carpeta con tu sitio compilado, relativa al directorio raíz (p. ej., dist, o . para el propio directorio raíz).",
  "services.createFieldPublishPathRequired":
    "Obligatorio. Introduce el directorio de salida compilado que se sirve como raíz del sitio, relativo al directorio raíz (p. ej. dist, build, public, o . para el propio directorio raíz — la raíz del repositorio cuando el directorio raíz está en blanco).",
  "services.createNoPublicUrlNote":
    "Este tipo de servicio no tiene URL pública.",
  "services.createFieldEnvVarsTitle": "Variables de entorno",
  "services.createFieldEnvVarsAdd": "Añadir variable",
  "services.envRowKey": "Clave de la variable {n}",
  "services.envRowValue": "Valor de la variable {n}",
  "services.envRowGenerate": "Generar valor para la variable {n}",
  "services.envRowRemove": "Quitar la variable {n}",
  "services.fileRowName": "Nombre del archivo secreto {n}",
  "services.fileRowContent": "Contenido del archivo secreto {n}",
  "services.fileRowRemove": "Quitar el archivo secreto {n}",
  "services.createFieldEnvVarsKey": "Clave",
  "services.createFieldEnvVarsValue": "Valor",
  "services.createFieldEnvVarsKeyPlaceholder": "KEY_NAME",
  "services.createFieldEnvVarsValuePlaceholder": "valor",
  "services.createFieldSecretFilesTitle": "Archivos secretos",
  "services.createFieldSecretFilesAdd": "Añadir archivo secreto",
  "services.createFieldSecretFilesNamePlaceholder": "credentials.json",
  "services.createFieldSecretFilesContentPlaceholder":
    "Pega el contenido secreto",
  "services.createFieldEnvironmentTitle": "Proyecto y entorno",
  "services.createFieldProject": "Proyecto",
  "services.createFieldProjectNone": "Sin proyecto",
  "services.createFieldEnvironment": "Entorno",
  "services.createFieldEnvironmentNone": "Sin entorno",
  "services.createFieldEnvironmentHint":
    "Al seleccionar un entorno, el servicio también se añade a su proyecto principal.",
  "services.navEvents": "Eventos",
  "services.navDeploys": "Despliegues",
  "services.navRuns": "Ejecuciones",
  "services.navDisk": "Disco",
  "services.diskDescription":
    "Conecta un SSD para conservar los datos del sistema de archivos de tu servicio entre despliegues. Los discos se cobran a $0.175/GB al mes.",
  "services.diskEmptyTitle": "Ningún disco conectado",
  "services.diskEmptyBody":
    "Solo se conservan, entre despliegues y reinicios, los archivos que están en la ruta de montaje del disco.",
  "services.diskPaidOnly":
    "Los discos requieren un plan de cómputo de pago. Mejora el plan de este servicio para conectar uno.",
  "services.diskPendingPaidDeploy":
    "Este servicio sigue ejecutándose en el plan Free. Despliega el plan de cómputo guardado antes de añadir un disco.",
  "services.diskApplyingPaidDeploy":
    "Este servicio sigue ejecutándose en el plan Free. Podrás añadir un disco cuando termine el despliegue en curso.",
  "services.diskPendingFreeDeploy":
    "Hay una bajada al plan Free guardada para el próximo despliegue. Los discos requieren un plan de cómputo de pago.",
  "services.diskApplyingFreeDeploy":
    "La bajada al plan Free entrará en vigor cuando termine el despliegue en curso. Los discos requieren un plan de cómputo de pago.",
  "services.diskSingleInstanceOnly":
    "Los servicios con un disco persistente solo pueden ejecutar una instancia. Reduce la escala a 1 instancia antes de añadir un disco.",
  "services.diskAutoscalingUnsupported":
    "Los servicios con un disco persistente no pueden usar escalado automático. Desactiva el escalado automático antes de añadir un disco.",
  "services.diskAddAction": "Añadir disco",
  "services.createDiskRemove": "Quitar disco",
  "services.createEnvGroupsDescription":
    "Los grupos de entorno son colecciones de variables de entorno y archivos secretos que puedes compartir entre varios servicios.",
  "services.createEnvGroupPlaceholder": "Selecciona un grupo de entorno…",
  "services.createEnvGroupRowLabel": "Grupo de entorno vinculado {n}",
  "services.createEnvGroupAddLabel": "Vincular un grupo de entorno",
  "services.diskLoadErrorTitle": "No se pudo cargar el disco de este servicio",
  "services.diskWarningsTitle": "Ten en cuenta lo siguiente:",
  "services.diskWarningZeroDowntime":
    "Conectar un disco desactiva los despliegues sin tiempo de inactividad del servicio.",
  "services.diskWarningSingleInstance":
    "Los servicios con un disco conectado no pueden escalar a varias instancias.",
  "services.diskWarningOnePerService":
    "Puedes conectar un máximo de un disco por servicio.",
  "services.diskWarningMountPathOnly":
    "Solo se conservan los archivos que están en la ruta de montaje de tu disco.",
  "services.diskWarningNoSharing":
    "Otros servicios no pueden acceder al disco de este servicio.",
  "services.diskMountPathLabel": "Ruta de montaje",
  "services.diskMountPathHint":
    "La ruta de montaje absoluta del disco. Solo se conservan entre despliegues los archivos que están en esta ruta. No puede ser el directorio raíz (/).",
  "services.diskMountPathRequired": "Introduce una ruta de montaje.",
  "services.diskMountPathAbsolute":
    "La ruta de montaje debe ser absoluta (empezar por /).",
  "services.diskMountPathTooLong":
    "La ruta de montaje debe tener como máximo 255 caracteres.",
  "services.diskMountPathNotRoot":
    "La ruta de montaje no puede ser el directorio raíz ni terminar con una barra.",
  "services.diskMountPathReserved":
    "Esa ruta está reservada por la plataforma. Monta en su lugar un subdirectorio de ella.",
  "services.diskMountPathInvalidChars":
    "La ruta de montaje no puede contener dos puntos (:) ni caracteres de control.",
  "services.diskMountPathNotCanonical":
    "La ruta de montaje debe ser canónica, sin segmentos '//', '.' ni '..'.",
  "services.diskSizeLabel": "Tamaño",
  "services.diskSizeHint":
    "Puedes aumentar el tamaño más adelante, pero no reducirlo. Te recomendamos empezar con el valor más bajo que sirva para tu caso de uso.",
  "services.diskSizeRange":
    "Introduce un número entero de GB entre {min} y {max}.",
  "services.diskSizeAboveMax": "Para tamaños superiores a 1 TB, {support}.",
  "services.diskSizeChip": "{size} GB",
  "services.diskAddSuccess":
    "Disco conectado. El servicio se está volviendo a desplegar.",
  "services.diskGrowLabel": "Aumentar tamaño (GB)",
  "services.diskGrowAction": "Aumentar tamaño",
  "services.diskGrowHint":
    "Aumentar el tamaño no causa tiempo de inactividad, y el almacenamiento añadido está disponible en pocos segundos. Un disco nunca se puede reducir.",
  "services.diskResizeSuccess": "Tamaño del disco aumentado.",
  "services.diskDeleteAction": "Eliminar disco",
  "services.diskDeleteTitle": "¿Eliminar este disco?",
  "services.diskDeleteWarning":
    "Se perderán todos los datos del disco y el servicio perderá el acceso a él de inmediato. Sus snapshots también se eliminan. Esta acción no se puede deshacer.",
  "services.diskDeleteConfirm": "Eliminar disco",
  "services.diskDeleteSuccess": "Disco eliminado.",
  "services.diskSnapshotsTitle": "Snapshots",
  "services.diskSnapshotsDescription":
    "Restaura un disco a un estado capturado previamente. bex captura un snapshot de cada disco una vez cada 24 horas. Los snapshots permanecen disponibles durante siete días tras su captura. {dataLoss}",
  "services.diskSnapshotsDataLossWarning":
    "¡Se perderán todos los cambios en tu disco realizados después del snapshot seleccionado!",
  "services.diskSnapshotsCadenceNotice":
    "Los snapshots del disco se toman cada 24 horas.",
  "services.diskSnapshotsNotConfiguredTitle":
    "Los snapshots no están configurados",
  "services.diskSnapshotsNotConfiguredBody":
    "Este despliegue de bex no tiene configurado un almacén de objetos para los snapshots de disco, por lo que no se toma ninguno. Tus datos no se ven afectados: pide a un operador que los habilite.",
  "services.diskSnapshotsEmptyTitle": "Aún no hay snapshots",
  "services.diskSnapshotsEmptyBody":
    "El primer snapshot se toma en la próxima ejecución nocturna.",
  "services.diskSnapshotsFailedTitle": "El último snapshot falló",
  "services.diskSnapshotsFailedReadBody":
    "No se pudo leer una parte de este disco, por lo que no se tomó el snapshot y los cambios recientes no tienen copia de seguridad. Los snapshots existentes no se ven afectados. Si vuelve a ocurrir, {support}.",
  "services.diskSnapshotsFailedUploadBody":
    "No se pudo guardar el snapshot en el almacenamiento, por lo que los cambios recientes no tienen copia de seguridad. Los snapshots existentes no se ven afectados; la próxima ejecución nocturna lo intentará de nuevo.",
  "services.diskSnapshotsFailedConfigBody":
    "El trabajo de snapshot no pudo iniciarse correctamente, por lo que los cambios recientes no tienen copia de seguridad. Los snapshots existentes no se ven afectados. {support}.",
  "services.diskSnapshotsFailedOtherBody":
    "El último intento de snapshot falló, por lo que los cambios recientes no tienen copia de seguridad. Los snapshots existentes no se ven afectados. Si vuelve a ocurrir, {support}.",
  "services.diskSnapshotsOverdueTitle": "Ningún snapshot reciente",
  "services.diskSnapshotsOverdueBody":
    "El snapshot nocturno previsto para {dueBy} no se ha tomado, por lo que los cambios recientes en este disco no tienen copia de seguridad. Los snapshots existentes no se ven afectados. Si esto continúa, {support}.",
  "services.diskSnapshotsNotRunningTitle":
    "Los snapshots no se están ejecutando",
  "services.diskSnapshotsNotRunningBody":
    "bex no pudo programar los snapshots nocturnos de este disco, por lo que los cambios nuevos no tienen copia de seguridad. Los snapshots existentes no se ven afectados. {support}.",
  "services.diskSnapshotsUnavailableTitle":
    "Los snapshots no están disponibles",
  "services.diskRestoreDatabaseWarning":
    "No restaures un disco para recuperar una base de datos que se ejecuta en él: restaurar archivos bajo una base de datos en ejecución puede dejarla dañada. Usa en su lugar la copia de seguridad y la restauración de esa base de datos.",
  "services.diskRestoreAction": "Restaurar",
  "services.diskRestoreTitle": "¿Restaurar este snapshot?",
  "services.diskRestoreWarning":
    "El servicio se detiene, el disco se reemplaza por este snapshot y el servicio se reinicia. {dataLoss} Esta acción no se puede deshacer.",
  "services.diskRestoreDataLossClause":
    "Todo lo escrito después del snapshot se pierde.",
  "services.diskRestoreConfirm": "Restaurar disco",
  "services.diskUnsupportedType":
    "Los discos persistentes necesitan una instancia de larga duración donde montarse, por lo que están disponibles en Web Services, Private Services y Background Workers.",
  "services.diskSudoPrompt": "Para continuar, escribe {phrase}",
  "services.diskConfigTitle": "Configuración del disco",
  "services.diskConfigDescription":
    "Configura la ruta de montaje y el tamaño de este disco.",
  "services.diskSizeUnit": "GB",
  "services.diskEditAction": "Editar",
  "services.diskDeleteCardTitle": "Eliminar disco",
  "services.diskDeleteCardDescription":
    "El disco se desconectará de este servicio y todos sus datos se eliminarán de forma permanente.",
  "services.diskRestoreStarted":
    "Restaurando el disco. El servicio se detiene hasta que termine.",
  "services.diskRestorePendingTitle": "Restauración de instantánea pendiente",
  "services.diskRestoreRunningTitle": "Restauración de instantánea en curso",
  "services.diskRestoreActiveBody":
    "Tu servicio permanece detenido mientras se restaura la instantánea. No puede iniciarse otra restauración hasta que esta termine.",
  "services.diskRestoreFailedTitle": "Error al restaurar la instantánea",
  "services.diskRestoreFailedBody":
    "Tu servicio se mantiene en 0 réplicas para proteger el disco de datos parciales. Vuelve a intentar restaurar una instantánea abajo o elimina el disco para recuperarte.",
  "services.diskRestoreSucceededTitle":
    "Restauración de instantánea completada",
  "services.diskRestoreSucceededBody":
    "La última restauración de instantánea terminó el {completedAt}.",
  "services.diskRestoreSucceededBodyNoTime":
    "La última restauración de instantánea terminó.",
  "services.navShell": "Shell",
  "services.navCompute": "Cómputo",
  "services.eventsCount_one": "{count} evento",
  "services.eventsCount_many": "{count} de eventos",
  "services.eventsCount_other": "{count} eventos",
  "services.eventsCountAtLeast_one": "{count}+ eventos",
  "services.eventsCountAtLeast_many": "{count}+ eventos",
  "services.eventsCountAtLeast_other": "{count}+ eventos",
  "services.eventsEmptyTitle": "Aún no hay eventos",
  "services.eventsEmpty":
    "Los despliegues y cambios del servicio aparecerán aquí.",
  "services.eventsErrorTitle": "Los eventos no están disponibles",
  "services.eventsErrorDescription":
    "No pudimos cargar los eventos de este servicio.",
  "services.eventsRetry": "Reintentar",
  "services.eventsLoadOlder": "Cargar eventos anteriores",
  "services.eventsLoadingOlder": "Cargando eventos anteriores…",
  "services.eventsHistoryEnd":
    "Has llegado al principio del historial de este servicio.",
  "services.eventsFilter": "Filtrar eventos",
  "services.eventsFilterSelected": "Tipos de evento: {count}",
  "services.eventsFilterSearch": "Buscar tipos de evento",
  "services.eventsFilterShowAll": "Mostrar todos los eventos",
  "services.eventsShownOf": "Mostrando {shown} de {total}",
  "services.eventsFilterAll": "Todos los eventos",
  "services.eventsFilterNoMatches":
    "Ningún tipo de evento coincide con tu búsqueda.",
  "services.eventsFilterEmptyTitle": "Ningún evento coincide",
  "services.eventsFilterEmpty":
    "Elige más tipos de evento o carga un historial más antiguo.",
  "services.eventsFilterNoneTitle": "No hay tipos de evento seleccionados",
  "services.eventsFilterNone": "Elige al menos un tipo para ver eventos.",
  "services.eventsFilterGroup.deploy": "Despliegue",
  "services.eventsFilterGroup.serviceStatus": "Estado del servicio",
  "services.eventsFilterGroup.scaling": "Escalado",
  "services.eventsFilterGroup.maintenanceMode": "Modo de mantenimiento",
  "services.eventsFilterGroup.edgeCache": "Caché perimetral",
  "services.eventsFilterGroup.configuration": "Configuración",
  "services.eventsFilterGroup.other": "Otros",
  "services.eventsActor": "por {actor}",
  "services.eventsActorYou": "por ti",
  "services.eventsDeployReference": "Despliegue {id}",
  "services.eventsTriggerRollback": "Reversión",
  "services.eventsTriggerApi": "Activado mediante {client}",
  "services.eventsTriggerApiBy": "Activado por {user} mediante {client}",
  "services.eventsTriggerApiByYou": "Activado por ti mediante {client}",
  "services.eventsTriggerManual": "Activado manualmente desde el panel",
  "services.eventsTriggerManualByYou":
    "Activado manualmente por ti desde el panel",
  "services.eventsTriggerManualBy":
    "Activado manualmente por {user} desde el panel",
  "services.eventsTriggerEnvUpdated": "Entorno actualizado",
  "services.eventsTriggerEnvUpdatedByYou": "Entorno actualizado por ti",
  "services.eventsTriggerEnvUpdatedBy": "Entorno actualizado por {user}",
  "services.eventsTriggerProperty": "Se actualizó {property}",
  "services.eventsTriggerPropertyByYou": "Actualizaste {property}",
  "services.eventsTriggerPropertyBy": "{user} actualizó {property}",
  "services.eventsTriggerRollbackTo": "Reversión a {target}",
  "services.eventsTriggerRollbackToByYou": "Revertiste a {target}",
  "services.eventsTriggerRollbackToBy": "{user} revirtió a {target}",
  "services.eventsTriggerNewCommit":
    "Nuevo commit mediante despliegue automático",
  "services.eventsTriggerNewBuild":
    "Nueva compilación mediante despliegue automático",
  "services.eventsTriggerDeployHook": "Activado mediante Deploy Hook",
  "services.eventsTriggerClearCache": "Caché de compilación borrada",
  "services.eventsTriggerDeployedByRender":
    "La plataforma realiza mantenimiento periódico sin tiempo de inactividad.",
  "services.eventsTypeFirstDeployStarted": "Primer despliegue iniciado",
  "services.eventsTypeFirstBuildStarted": "Primera compilación iniciada",
  "services.eventsTypeFirstBuildBlocked": "Primera compilación bloqueada",
  "services.eventsTypeDeployStarted": "Despliegue iniciado",
  "services.eventsTypeDeployFinished": "Despliegue finalizado",
  "services.eventsTypeZeroDowntimeRedeployStarted":
    "Redespliegue sin interrupciones iniciado",
  "services.eventsTypeZeroDowntimeRedeployEnded":
    "Redespliegue sin interrupciones finalizado",
  "services.eventsRedeployTrigger.node_replacement": "Nodo reemplazado",
  "services.eventsRedeployTrigger.node_consolidation":
    "Nodo eliminado por autoescalado",
  "services.eventsTypePipelineMinutesExhausted": "Minutos de pipeline agotados",
  "services.eventsTypeEdgeCacheEnabled": "Caché perimetral activada",
  "services.eventsTypeEdgeCacheDisabled": "Caché perimetral desactivada",
  "services.eventsTypeEdgeCachePurged": "Caché perimetral purgada",
  "services.eventsTypeImagePullFailed": "Falló la descarga de la imagen",
  "services.eventsTypeArtifactFetchFailed": "Error al obtener el artefacto",
  "services.eventsTypeArtifactSourceChanged": "Origen de compilación cambiado",
  "services.eventsArtifactSourceChanged": "Origen de compilación {from} → {to}",
  "services.eventsArtifactSourceLinked":
    "Vinculado al origen de compilación {to}",
  "services.eventsArtifactSourceUnlinked":
    "Desvinculado del origen de compilación {from}",
  "services.eventsBuildReference": "Compilación {id}",
  "services.eventsTypeSuspended": "Suspendido",
  "services.eventsTypeResumed": "Reanudado",
  "services.eventsTypeRestarted": "Servidor reiniciado",
  "services.eventsTypeInstanceFailed": "Falló la instancia",
  "services.eventsTypeDiskUsageHigh": "Uso de disco alto",
  "services.eventsTypeDiskUsageRecovered": "Uso de disco recuperado",
  "services.eventsDiskUsage":
    "Disco {disk} en {mountPath}: {usage}% usado (umbral {threshold}%)",
  "services.eventsTypeHardwareFailure": "Fallo de hardware",
  "services.eventsTypeServiceSuspended": "Servicio suspendido",
  "services.eventsTypeServiceResumed": "Servicio reanudado",
  "services.eventsTypeServiceHibernated": "El servicio se durmió",
  "services.eventsTypeServiceWoken": "El servicio se despertó",
  "services.eventsTypeServiceRecovered": "Servicio recuperado",
  "services.eventsTypePlanChanged": "Tipo de instancia cambiado",
  "services.eventsTypeInstanceCountChanged": "Número de instancias cambiado",
  "services.eventsTypeAutoscalingChanged":
    "Configuración de escalado automático cambiada",
  "services.eventsTypeAutoscalingStarted": "Escalado automático iniciado",
  "services.eventsTypeAutoscalingEnded": "Escalado automático finalizado",
  "services.eventsTypeBranchChanged": "Rama cambiada",
  "services.eventsTypeCommitIgnored": "Commit ignorado",
  "services.eventsTypeJobStarted": "Job iniciado",
  "services.eventsTypeJobCanceled": "Job cancelado",
  "services.eventsTypeJobRunEnded": "Job finalizado",
  "services.eventsTypeBuildStarted": "Build iniciado",
  "services.eventsTypeBuildEnded": "Build finalizado",
  "services.eventsTypePreDeployStarted": "Predespliegue iniciado",
  "services.eventsTypePreDeployEnded": "Predespliegue finalizado",
  "services.eventsTypeInitialDeployHookStarted":
    "Hook de despliegue inicial iniciado",
  "services.eventsTypeInitialDeployHookEnded":
    "Hook de despliegue inicial finalizado",
  "services.eventsTypeBranchDeleted": "Rama eliminada",
  "services.eventsTypeMaintenanceModeChanged":
    "Configuración del modo de mantenimiento cambiada",
  "services.eventsTypeMaintenanceModeUriUpdated":
    "URI del modo de mantenimiento actualizada",
  "services.eventsInstanceReference": "Instancia {id}",
  "services.eventsReplicaChange": "Instancias {from} → {to}",
  "services.eventsAutoscalingChange": "Escalado automático {from} → {to}",
  "services.eventsAutoscalingOff": "Desactivado",
  "services.eventsAutoscalingRange": "{min}–{max} instancias",
  "services.eventsAutoscalingRangeCPU": "{min}–{max} instancias, CPU {cpu}%",
  "services.eventsAutoscalingRangeMemory":
    "{min}–{max} instancias, memoria {memory}%",
  "services.eventsAutoscalingRangeCPUMemory":
    "{min}–{max} instancias, CPU {cpu}%, memoria {memory}%",
  "services.eventsPlanChange": "Plan de cómputo {from} → {to}",
  "services.eventsBranchChange": "Rama {from} → {to}",
  "services.eventsAutoDeployDisabledReason.setting_change":
    "Desactivado en la configuración",
  "services.eventsAutoDeployDisabledReason.rollback":
    "Desactivado por un rollback, para que los pushes posteriores no lo reemplacen",
  "services.eventsAutoDeployDisabledReason.manual_deploy":
    "Desactivado por el deploy de un commit específico, para que los pushes posteriores no lo reemplacen",
  "services.eventsBranchDeleted":
    "Rama {branch} eliminada — despliegue automático desactivado",
  "services.eventsStatus.succeeded": "Correcto",
  "services.eventsStatus.failed": "Fallido",
  "services.eventsStatus.canceled": "Cancelado",
  "services.eventsReason.superseded":
    "Un despliegue más reciente reemplazó este despliegue.",
  "services.eventsReason.image_pull_backoff":
    "El entorno de ejecución no pudo descargar la imagen configurada.",
  "services.eventsReason.readiness_failed":
    "Una instancia en ejecución no superó su comprobación de estado.",
  "services.eventsReason.root_directory":
    "Ningún archivo modificado coincidió con el directorio raíz del servicio.",
  "services.eventsReason.build_filter":
    "Los archivos modificados no superaron los filtros de build del servicio.",
  "services.eventsReason.skip_phrase":
    "El mensaje del commit pidió omitir este despliegue.",
  "services.eventsReason.non_zero_exit":
    "La ejecución terminó con el estado {exitCode}.",
  "services.eventsReason.oom_killed":
    "La ejecución se quedó sin memoria y se detuvo.",
  "services.eventsReason.instance.non_zero_exit":
    "El proceso de la instancia terminó con el estado {exitCode} y se reinició.",
  "services.eventsReason.instance.oom_killed":
    "La instancia se quedó sin memoria (límite de {memory}) y se reinició.",
  "services.eventsReason.instance.readiness_failed_result":
    "Una instancia en ejecución no superó su comprobación de estado: {result}.",
  "services.eventsReason.instance.oom_killed_no_limit":
    "La instancia se quedó sin memoria y se reinició.",
  "services.eventsReason.build.oom_killed":
    "La compilación se quedó sin memoria (límite de {memory}).",
  "services.eventsReason.build.oom_killed_no_limit":
    "La compilación se quedó sin memoria.",
  "services.eventsReason.instance.evicted":
    "La instancia fue expulsada y reemplazada.",
  "services.eventsReason.instance.evicted_reason":
    "La instancia fue expulsada y reemplazada. {result}",
  "services.eventsReason.early_exit":
    "El proceso de la instancia terminó y se reinició. Se espera que un servicio siga en ejecución.",
  "services.eventsReason.disk_restore_failed":
    "No se pudo restaurar el disco desde una instantánea, por lo que el servicio está detenido.",
  "services.eventsReason.health_check_restart":
    "La instancia no superó repetidamente su comprobación de estado y se reinició.",
  "services.eventsReason.instance.health_check_restart_result":
    "La instancia no superó repetidamente su comprobación de estado y se reinició. Último resultado: {result}.",
  "services.eventsReason.instance.health_check_restart_137":
    "Código de salida 137 (SIGKILL): la instancia no se cerró correctamente cuando se reinició por fallos repetidos de la comprobación de estado.",
  "services.eventsReason.instance.health_check_restart_exit":
    "Su proceso terminó con el estado {exitCode} al reiniciarse.",
  "services.eventsReason.evicted":
    "La ejecución fue expulsada de su nodo antes de terminar.",
  "services.eventsReason.timed_out":
    "La ejecución alcanzó el límite de 12 horas y se detuvo.",
  "services.eventsReason.retries_exhausted": "Falló en todos los reintentos.",
  "services.eventsReason.job.non_zero_exit":
    "El job terminó con el estado {exitCode}.",
  "services.eventsReason.job.oom_killed":
    "El job se quedó sin memoria (límite de {memory}) y se detuvo.",
  "services.eventsReason.job.oom_killed_no_limit":
    "El job se quedó sin memoria y se detuvo.",
  "services.eventsReason.job.evicted":
    "El job fue expulsado de su nodo antes de terminar.",
  "services.eventsReason.job.evicted_reason":
    "El job fue expulsado de su nodo antes de terminar. {result}",
  "services.eventsReason.job.timed_out":
    "El job alcanzó el límite de 30 días y se detuvo.",
  "services.eventsTypeCronRunStarted": "Ejecución de cron iniciada",
  "services.eventsTypeCronRunFinished": "Ejecución de cron finalizada",
  "services.eventsTypeEnvVarsChanged": "Variables de entorno cambiadas",
  "services.eventsTypeEnvironmentChanged": "Configuración del entorno cambiada",
  "services.eventsTypeServiceMoved": "Servicio movido",
  "services.eventsProjectChange": "Proyecto {from} → {to}",
  "services.eventsEnvironmentChange": "Entorno {from} → {to}",
  "services.eventsPlacementNone": "ninguno",
  "services.eventsTypeEnvGroupLinked": "Grupo de entorno vinculado",
  "services.eventsTypeEnvGroupUnlinked": "Grupo de entorno desvinculado",
  "services.eventsEnvGroupLinkedNamed": "Grupo de entorno {name} vinculado",
  "services.eventsEnvGroupUnlinkedNamed":
    "Grupo de entorno {name} desvinculado",
  "services.eventsCustomDomainAddedNamed":
    "Dominio personalizado {name} añadido",
  "services.eventsCustomDomainRemovedNamed":
    "Dominio personalizado {name} eliminado",
  "services.eventsCustomDomainVerifiedNamed":
    "Dominio personalizado {name} verificado",
  "services.eventsDisplayNameChange": "Nombre {from} → {to}",
  "services.eventsTypeAutoDeployChanged": "Despliegue automático actualizado",
  "services.eventsTypeIdleTimeoutChanged": "Tiempo de inactividad actualizado",
  "services.eventsTypeDisplayNameChanged": "Nombre visible cambiado",
  "services.eventsTypeCustomDomainAdded": "Dominio personalizado añadido",
  "services.eventsTypeCustomDomainRemoved": "Dominio personalizado eliminado",
  "services.eventsTypeCustomDomainVerified": "Dominio personalizado verificado",
  "services.eventsTypeDiskCreated": "Disco creado",
  "services.eventsTypeDiskUpdated": "Disco actualizado",
  "services.eventsTypeDiskDeleted": "Disco eliminado",
  "services.eventsTypeDiskSnapshotRestored": "Snapshot de disco restaurado",
  "services.eventsTypeNotificationsChanged":
    "Notificaciones de fallos actualizadas",
  "services.eventsTypeSubdomainPolicyChanged":
    "Subdominio de la plataforma actualizado",
  "services.eventsTypeStaticSiteChanged":
    "Configuración del sitio estático cambiada",
  "services.eventsFilterType.autoDeployEnabled":
    "Despliegue automático activado",
  "services.eventsFilterType.autoDeployDisabled":
    "Despliegue automático desactivado",
  "services.eventsFilterType.autoDeployChanged":
    "Despliegue automático actualizado (heredado)",
  "services.eventsFilterType.publishPathChanged":
    "Directorio de publicación cambiado",
  "services.eventsFilterType.routesChanged":
    "Redirecciones y reescrituras cambiadas",
  "services.eventsFilterType.headersChanged": "Encabezados cambiados",
  "services.eventsFilterType.rootDirectoryChanged": "Directorio raíz cambiado",
  "services.eventsFilterType.dockerfilePathChanged":
    "Ruta del Dockerfile cambiada",
  "services.eventsFilterType.dockerContextChanged":
    "Contexto de build de Docker cambiado",
  "services.eventsFilterType.buildFilterChanged": "Filtro de build cambiado",
  "services.eventsFilterType.commandsChanged": "Comandos cambiados",
  "services.eventsFilterType.sourceChanged": "Origen cambiado",
  "services.eventsFilterType.preDeployCommandChanged":
    "Comando previo al despliegue cambiado",
  "services.eventsFilterType.maxShutdownDelayChanged":
    "Retraso máximo de apagado cambiado",
  "services.eventsFilterType.deployHookRegenerated":
    "Hook de despliegue regenerado",
  "services.eventsTypeBuildSettingsChanged":
    "Configuración de build y despliegue cambiada",
  "services.eventsTypePortChanged": "Puerto cambiado",
  "services.eventsTypeServiceChanged": "Configuración del servicio cambiada",
  "services.eventsManualDeploy": "Despliegue manual",
  "services.deployMenuLatestCommit": "Desplegar el último commit",
  "services.deployMenuClearCache": "Borrar la caché de build y desplegar",
  "services.deployMenuRestart": "Reiniciar servicio",
  "services.deployMenuSpecificCommit": "Desplegar un commit concreto",
  "services.deployCommitTitle": "Desplegar un commit concreto",
  "services.deployCommitBody":
    "Despliega tu servicio en un commit concreto de cualquier rama.",
  "services.deployCommitLabel": "SHA del commit",
  "services.deployCommitInvalid":
    "Introduce un SHA de commit: de 7 a 40 caracteres hexadecimales.",
  "services.deployCommitConfirm": "Desplegar commit",
  "services.deployCommitAutoDeployWarning":
    "El {autoDeploy} se desactivará en este servicio para evitar despliegues accidentales.",
  "services.deployCommitAutoDeploy": "Despliegue automático",
  "services.deployCommitSearchPlaceholder": "Introduce el SHA del commit...",
  "services.deployCommitListLabel": "Selecciona un commit",
  "services.deployCommitColumnCommit": "Commit",
  "services.deployCommitColumnMessage": "Mensaje",
  "services.deployCommitLoadError":
    "No se pudieron cargar los últimos commits.",
  "services.deployCommitEmpty": "Todavía no hay commits en {branch}.",
  "services.deployCommitLookupError": "No se pudo buscar {ref}.",
  "services.deployCommitNoMatch": "Ningún commit coincide con {ref}.",
  "services.deployCommitNotACommit":
    "Ese enlace no es un commit. Pega la URL de un commit.",
  "services.deployCommitNoRecentMatch":
    "Ningún commit reciente de {branch} coincide con «{text}». Busca un SHA para encontrar un commit más antiguo.",
  "services.deployCommitLookingUp": "Buscando {ref}",
  "services.deployCommitMatches_one": "{count} commit coincidente",
  "services.deployCommitMatches_many": "{count} commits coincidentes",
  "services.deployCommitMatches_other": "{count} commits coincidentes",
  "services.deployCommitRetry": "Reintentar",
  "services.deployCommitResetSearch": "Restablecer búsqueda",
  "services.restartServiceSuccess":
    "Reinicio iniciado en la versión en ejecución.",
  "services.restartServiceError": "No se pudo reiniciar el servicio.",
  "services.eventsCancelDeploy": "Cancelar",
  "services.eventsCancelConfirmTitle": "¿Cancelar este despliegue?",
  "services.eventsCancelConfirmBody":
    "Se detendrá el despliegue en curso. Si un despliegue anterior se completó correctamente, sigue activo; si no, no habrá nada sirviéndose. Los cambios que guardaste siguen guardados y se publicarán con el próximo despliegue.",
  "services.eventsCancelConfirmBodyFirstDeploy":
    "Se detendrá el despliegue en curso. Este es el primer despliegue del servicio, por lo que aún no hay ninguna versión activa: al cancelarlo, el servicio quedará sin nada que servir.",
  "services.eventsRollback": "Revertir",
  "services.eventsRollbackAria": "Revertir a {target}",
  "services.eventsCancelDeployAria": "Cancelar el despliegue {target}",
  "services.eventsDebug": "Depurar",
  "services.eventsDebugAria": "Depurar instancia {instance}",
  "services.eventsDebugSsh": "SSH",
  "services.eventsConfirmProceed": "Continuar",
  "services.eventsConfirmCancel": "Volver",
  "services.triggerDeploySuccess": "Despliegue iniciado.",
  "services.triggerDeployError": "No se pudo iniciar el despliegue.",
  "services.repoEmptyNoticeService":
    "Tu servicio no se ha desplegado porque el repositorio está vacío. Haz un commit antes de volver a intentarlo.",
  "services.repoEmptyNoticeCron":
    "Tu cron job no se ha ejecutado porque el repositorio está vacío. Haz un commit antes de volver a intentarlo.",
  "services.deployRepoEmptyError":
    "No se pudo desplegar tu servicio porque el repositorio de Git está vacío. Haz un commit antes de volver a intentarlo.",
  "services.cancelDeploySuccess": "Despliegue cancelado.",
  "services.cancelDeployError": "No se pudo cancelar el despliegue.",
  "services.rollbackSuccess": "Reversión iniciada.",
  "services.rollbackError": "No se pudo revertir.",
  "services.eventsStatusLive": "Activo",
  "services.eventsStatusInProgress": "En curso",
  "services.eventsStatusFailed": "Fallido",
  "services.eventsStatusCanceled": "Cancelado",
  "services.eventsPreDeployRunning":
    "Comando previo al despliegue en ejecución",
  "services.eventsPreDeploySucceeded":
    "Comando previo al despliegue completado",
  "services.eventsPreDeployCanceled": "Comando previo al despliegue cancelado",
  "services.eventsPreDeployFailed": "Comando previo al despliegue fallido",
  "services.eventsRolledBackFrom": "Revertido desde {target}",
  "services.capLimitTitle": "Límite de servicios alcanzado",
  "services.capLimitUpgrade": "Mejorar plan",
  "services.freeInstanceHoursExhausted":
    "Has alcanzado tu límite de uso de instancias gratuitas de este mes. Selecciona un plan de cómputo de pago para continuar.",
  "services.networkingTitle": "Redes",
  "services.networkingDescription":
    "Restringe el tráfico HTTP entrante a estos CIDR de origen.",
  "services.networkingScalePlanOnly":
    "Las reglas de IP de entrada para Web Services y Static Sites requieren el plan Scale o superior. Las reglas ya definidas siguen aplicándose y se pueden reemplazar por la regla que permite todo.",
  "services.networkingClearAll": "Permitir todo el tráfico",
  "services.networkingHint":
    "Introduce un bloque CIDR (p. ej. 203.0.113.0/24) y pulsa Añadir. Sin reglas, se bloquea todo el tráfico entrante; la regla 0.0.0.0/0 permite todas las IP de origen.",
  "services.networkingOpen": "Abierto a todas las IP de origen",
  "services.networkingBlocked":
    "Sin reglas: se bloquea todo el tráfico entrante a este servicio. Añade 0.0.0.0/0 para permitir todas las IP de origen.",
  "services.networkingAdd": "Añadir entrada a la lista de permitidos",
  "services.networkingEntryDescription": "Descripción (opcional)",
  "services.networkingCIDR": "Nuevo bloque CIDR",
  "services.networkingCIDRRule": "Bloque CIDR de la regla {number}",
  "services.networkingDescriptionLabel": "Descripción de la nueva regla",
  "services.networkingDescriptionRule": "Descripción de la regla {number}",
  "services.networkingInvalid": "Introduce un bloque CIDR IPv4 o IPv6 válido.",
  "services.networkingSave": "Guardar lista de permitidos",
  "services.networkingRemove": "Quitar {cidr}",
  "services.networkingMoveUp": "Subir {cidr}",
  "services.networkingMoveDown": "Bajar {cidr}",
  "services.networkingSaved": "Lista de IP permitidas actualizada",
  "services.networkingError":
    "No se pudo actualizar la lista de IP permitidas. Inténtalo de nuevo.",
  "services.outboundIpsTitle": "Direcciones IP de salida",
  "services.outboundIpsLead":
    "Las solicitudes de red de tu servicio a internet pública saldrán de una de las siguientes {link}.",
  "services.outboundIpsLeadLink": "direcciones IP o rangos",
  "services.outboundIpsDescription":
    "Direcciones de salida compartidas de este servicio. Son las IP públicas actuales de los nodos del pool del inquilino y pueden cambiar cuando el autoscaler añade o quita nodos.",
  "services.outboundIpsCopy": "Copiar direcciones IP de salida",
  "services.outboundIpsCopied": "Copiado",
  "services.outboundIpsCopyError": "No se pudo copiar",
  "services.environmentPageDescription":
    "Todo lo que este servicio lee en tiempo de ejecución. Los valores permanecen ocultos hasta que muestras uno.",
  "services.environmentPageDescriptionStatic":
    "Todo lo que leen las compilaciones de este sitio. Los valores permanecen ocultos hasta que muestras uno.",
  "services.environmentEdit": "Editar",
  "services.environmentMaskedValue": "Valor secreto oculto",
  "services.environmentUnchangedMasked": "Sin cambios (oculto)",
  "services.environmentDuplicateKey":
    'No se permite la clave duplicada "{key}".',
  "services.environmentNameRequired": "Obligatorio",
  "services.environmentValueRequired":
    "Introduce un valor para esta variable nueva.",
  "services.environmentValueNul": "El valor no puede contener bytes nulos",
  "services.environmentValueWhitespace":
    "El valor no puede contener solo espacios en blanco",
  "services.environmentValueTooLarge":
    "Una entrada KEY=value puede tener como máximo 131.071 bytes: un proceso no puede iniciarse con más. Usa un archivo secreto para cargas grandes.",
  "services.environmentPortInvalid":
    "PORT debe ser un número entero de 1 a 65535, y no 18012, 18013 ni 19099, que la plataforma reserva.",
  "services.environmentLimit":
    "Las variables de entorno están limitadas a 500 y 512 KiB en total por servicio o grupo.",
  "services.environmentStagedDelete": "Se quitará",
  "services.environmentUndo": "Deshacer",
  "services.environmentUnsavedTitle": "Cambios sin guardar",
  "services.environmentRestoredTitle": "Cambios sin guardar restaurados",
  "services.environmentRestoredBody":
    "Se restauraron tus ediciones de entorno sin guardar. Revísalas y luego guárdalas o descártalas.",
  "services.environmentRestoredDiscard": "Descartar cambios restaurados",
  "services.environmentUnsavedVariables_one": "{count} variable modificada",
  "services.environmentUnsavedVariables_many":
    "{count} de variables modificadas",
  "services.environmentUnsavedVariables_other": "{count} variables modificadas",
  "services.environmentUnsavedFiles_one": "{count} archivo modificado",
  "services.environmentUnsavedFiles_many": "{count} de archivos modificados",
  "services.environmentUnsavedFiles_other": "{count} archivos modificados",
  "services.environmentSaveOptions": "Opciones para guardar el entorno",
  "services.environmentSaveOnly": "Solo guardar",
  "services.environmentSaveDeploy": "Guardar y desplegar",
  "services.environmentSaveRebuild": "Guardar, recompilar y desplegar",
  "services.environmentSave": "Guardar",
  "services.environmentSaveBuild": "Guardar y recompilar",
  "services.environmentSaveRebuildApply":
    "Guardar, recompilar y aplicar en la próxima ejecución",
  "services.environmentSaveApply": "Guardar y aplicar en la próxima ejecución",
  "services.envVarsUpdatedService":
    "Se actualizaron las variables de entorno de este servicio.",
  "services.envVarsUpdatedWebService":
    "Se actualizaron las variables de entorno de este Web Service.",
  "services.envVarsUpdatedPrivateService":
    "Se actualizaron las variables de entorno de este Private Service.",
  "services.envVarsUpdatedBackgroundWorker":
    "Se actualizaron las variables de entorno de este Background Worker.",
  "services.envVarsUpdatedCronJob":
    "Se actualizaron las variables de entorno de este Cron Job.",
  "services.envVarsUpdatedStaticSite":
    "Se actualizaron las variables de entorno de este Static Site.",
  "services.envVarsUpdatedBuildSource":
    "Se actualizaron las variables de entorno de esta fuente de compilación.",
  "services.envVarsUpdatedEnvGroup":
    "Se actualizaron las variables de entorno de este grupo de entorno.",
  "services.secretFilesUpdatedService":
    "Se actualizaron los archivos secretos de este servicio.",
  "services.secretFilesUpdatedWebService":
    "Se actualizaron los archivos secretos de este Web Service.",
  "services.secretFilesUpdatedPrivateService":
    "Se actualizaron los archivos secretos de este Private Service.",
  "services.secretFilesUpdatedBackgroundWorker":
    "Se actualizaron los archivos secretos de este Background Worker.",
  "services.secretFilesUpdatedCronJob":
    "Se actualizaron los archivos secretos de este Cron Job.",
  "services.secretFilesUpdatedStaticSite":
    "Se actualizaron los archivos secretos de este Static Site.",
  "services.secretFilesUpdatedBuildSource":
    "Se actualizaron los archivos secretos de esta fuente de compilación.",
  "services.secretFilesUpdatedEnvGroup":
    "Se actualizaron los archivos secretos de este grupo de entorno.",
  "services.environmentSavedRefreshFailed":
    "Entorno guardado, pero esta página no pudo actualizarse. Recárgala para comprobar los valores más recientes y el estado del despliegue.",
  "services.envVarsSaveError":
    "No se pudieron guardar las variables de entorno. Tu borrador sigue aquí.",
  "services.secretFilesSaveError":
    "No se pudieron guardar los archivos secretos. Tu borrador sigue aquí.",
  "services.environmentDraftStale":
    "Es posible que este grupo de entorno haya cambiado desde que empezaste tu borrador, por lo que no se guardó. Copia lo que necesites, descarta el borrador y vuelve a editar para partir de la versión más reciente.",
  "services.environmentDiscardTitle": "¿Descartar los cambios del entorno?",
  "services.environmentDiscardBody":
    "Estos cambios no se han guardado y se perderán si te vas.",
  "services.environmentKeepEditing": "Seguir editando",
  "services.environmentDiscard": "Descartar y salir",
  "services.envReveal": "Mostrar",
  "services.envRevealOne": "Mostrar {name}",
  "services.envHideOne": "Ocultar {name}",
  "services.envHide": "Ocultar",
  "services.envCopy": "Copiar variables de entorno",
  "services.envDownload": "Descargar .env",
  "services.envCreateEnvGroup": "Crear grupo de entorno",
  "services.envCopySuccess": "Entorno copiado",
  "services.envCopyOne": "Copiar {name}",
  "services.envCopyOneSuccess": "{name} copiado",
  "services.envCopyOneError": "No se pudo copiar al portapapeles",
  "services.envGenerateOne": "Generar {name}",
  "services.envAddVariable": "Añadir variable",
  "services.envAddGenerated": "Secreto generado",
  "services.envImport": "Importar desde .env",
  "services.envAddDatastoreUrl": "URL de almacén de datos",
  "services.envDatastoreBack": "Atrás",
  "services.envDatastoreSelect": "Selecciona un almacén de datos",
  "services.envDatastoreSearchLabel": "Búsqueda de almacenes de datos",
  "services.envDatastoreSearchPlaceholder": "Buscar",
  "services.envDatastoreSearching": "Buscando almacenes de datos...",
  "services.envDatastoreSameDataCenter": "Mismo centro de datos (URL interna)",
  "services.envDatastoreOtherDataCenter": "Otro centro de datos (URL externa)",
  "services.envDatastoreNoResults": "No hay resultados para «{query}»",
  "services.envDatastoreMightBe": "Es posible que tu almacén de datos esté:",
  "services.envDatastoreSuspended": "Suspendido",
  "services.envDatastoreRestricted": "En un entorno {isolated} y/o {protected}",
  "services.envDatastoreIsolated": "aislado",
  "services.envDatastoreProtected": "protegido",
  "services.envDatastoreUngrouped": "Servicios sin agrupar",
  "services.envDatastoreUrlError":
    "No se pudo leer la URL de este almacén de datos, así que su variable se añadió sin valor.",
  "services.envExternalUrlWarning":
    "Esta variable hace referencia a una URL externa. Las URL externas solo deben usarse desde {link}.",
  "services.envExternalUrlOutside": "servicios fuera de bex",
  "services.envUseInternalUrl": "Usar URL interna",
  "services.envReviewFixTitle": "Revisar corrección",
  "services.envReviewFixUpdate": "Actualizar",
  "services.oidcRecommendationTitle":
    "Usa OIDC para una autenticación más segura",
  "services.oidcRecommendationBodyApiKeys":
    "Estás usando claves de API de larga duración de {providers}. Para mayor seguridad, te recomendamos cambiar a OIDC gestionado por bex para usar credenciales de corta duración que rotan automáticamente.",
  "services.oidcRecommendationBodyKeys":
    "Estás usando claves de larga duración de {providers}. Para mayor seguridad, te recomendamos cambiar a OIDC gestionado por bex para usar credenciales de corta duración que rotan automáticamente.",
  "services.oidcRecommendationSetUp": "Configurar OIDC",
  "services.oidcRecommendationSetUpProvider": "Configurar {provider}",
  "services.oidcRecommendationDismiss": "Descartar",
  "services.envImportTitle": "Agregar desde .env",
  "services.envImportDescription":
    "Pega el contenido de tu .env para agregar varias variables de entorno a la vez. Consulta la {docs} para ver la sintaxis correcta.",
  "services.envImportDocsLink": "documentación",
  "services.envImportTextLabel": "Contenido de dotenv",
  "services.envImportPlaceholder":
    "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
  "services.envImportChooseFile": "Elegir un archivo",
  "services.envImportAdd": "Añadir variables",
  "services.envImportReading": "Leyendo archivo…",
  "services.envImportFileError":
    "Elige un archivo de texto legible de no más de 1 MiB.",
  "services.envImportInvalid": "Archivo .env no válido",
  "services.secretFileUpload": "Subir archivos",
  "services.secretFileUnreadContent":
    "Este archivo es mayor de 10 MiB, así que su contenido no se leyó. Elimínalo o reemplaza su contenido aquí.",
  "services.secretFileContentRequired":
    "Añade contenido para este archivo nuevo.",
  "services.secretFileLimit":
    "Los archivos secretos están limitados a 500 por servicio o grupo, y su tamaño combinado a 1 MiB.",
  "services.secretFileViewContent": "Ver contenido",
  "services.secretFileViewContentOne": "Ver contenido de {name}",
  "services.secretFileViewSecretFile": "Ver archivo secreto",
  "services.secretFileViewSecretFileOne": "Ver archivo secreto {name}",
  "services.secretFileEditContent": "Editar contenido",
  "services.secretFileEditContentOne": "Editar contenido de {name}",
  "services.secretFileContentDialogTitle": "Contenido de {name}",
  "services.secretFileContentDialogDescription":
    "Este archivo se monta en modo de solo lectura en /etc/secrets después del próximo despliegue.",
  "services.secretFileContentDialogDescriptionDocker":
    "Este archivo se monta en modo de solo lectura en /etc/secrets después del próximo despliegue. Un build de Docker también lo encuentra en la raíz de su contexto de build: inclúyelo en .dockerignore para mantenerlo fuera de tu imagen.",
  "services.secretFileLoadingContent": "Cargando contenido…",
  "services.secretFileContentDone": "Listo",
  "services.secretFileUntitled": "archivo sin título",
  "services.secretFileDelete": "Eliminar archivo secreto",
  "services.secretFileDeleteOne": "Eliminar el archivo secreto {name}",
  "services.envGroupsLinkedTitle": "Grupos de entorno vinculados",
  "services.envGroupsLinkedCount": "Vinculados ({count})",
  "services.envGroupsAvailableCount": "Disponibles para vincular ({count})",
  "services.envGroupsNoneLinked":
    "No hay grupos de entorno vinculados a este servicio.",
  "services.envGroupsAvailableTitle": "Disponibles para vincular",
  "services.envGroupsScopeLoading":
    "Comprobando qué grupos comparten el entorno de este servicio…",
  "services.envGroupsOrderReading": "Confirmando qué grupo prevalece…",
  "services.envGroupsOrderFailed":
    "Vinculado, pero no se pudo confirmar qué grupo prevalece. Recarga el orden para verlo.",
  "services.envGroupsScopeError":
    "No se pudo comprobar qué grupos puede vincular este servicio.",
  "services.envGroupsScopeEnvironmentMissing":
    "El entorno de este servicio no está en la lista de entornos cargada, por lo que no se ofrece ningún grupo para vincular. Inténtalo de nuevo para actualizarla.",
  "services.envGroupsNoneInScope":
    "Ningún grupo sin vincular comparte el entorno de este servicio. Crea uno aquí o mueve un grupo a este entorno.",
  "services.envGroupsNoneAvailable":
    "Todos los grupos de entorno del espacio de trabajo ya están vinculados.",
  "services.envGroupsNoneAvailableCreate":
    "Aún no hay grupos de entorno en el espacio de trabajo. Crea uno a partir de las variables y los archivos secretos de este servicio.",
  "services.envEditingTitle": "Editando variables de entorno",
  "services.secretFilesEditingTitle": "Editando archivos secretos",
  "services.environmentNoChanges": "Aún no hay cambios.",
  "services.envAddOptions": "Más formas de añadir una variable",
  "services.secretFilesReloadWithVariables":
    "Se vuelven a cargar con las variables cuando lo intentas de nuevo arriba.",
  "services.createSubmitWeb": "Desplegar Web Service",
  "services.createSubmitPrivate": "Desplegar Private Service",
  "services.createSubmitWorker": "Desplegar Background Worker",
  "services.createSubmitCron": "Desplegar Cron Job",
  "services.createSubmitStatic": "Desplegar Static Site",
  "services.createSourceEdit": "Editar",
  "services.createSourceEditLabel": "Cambiar el origen",
  "services.createBlockedSource": "Elige un origen para continuar.",
  "services.createFieldNameDescription": "Un nombre único para este servicio.",
  "services.createFieldRuntimeDescription":
    "Elige el entorno de ejecución de este servicio.",
  "services.createFieldBranchDescription":
    "La rama de Git que se compila y despliega.",
  "services.createFieldBuildCommandDescription":
    "Este comando compila tu app antes de cada despliegue.",
  "services.createFieldStartCommandDescription":
    "Este comando inicia tu app en cada despliegue.",
  "services.createFieldDockerCommandDescription":
    "Opcional: anula las instrucciones CMD y ENTRYPOINT de tu Dockerfile con otro comando para iniciar tu servicio.",
  "services.createFieldPlanDescription":
    "La instancia en la que se ejecuta tu servicio. Puedes cambiarla en cualquier momento.",
  "services.createEnvVarsDescription":
    "Define configuración y secretos específicos del entorno (como claves de API) y lee esos valores desde tu código.",
  "services.createBlockedPublishPath":
    "Introduce un directorio de publicación para continuar.",
  "services.createBlockedSchedule":
    "Introduce una programación válida para continuar.",
  "services.createBlockedCommands":
    "Introduce los comandos de compilación e inicio para continuar.",
  "services.createBlockedDisk":
    "Introduce una ruta de montaje y un tamaño de disco válidos para continuar.",
  "services.createBuildSourceAutoDeployHint":
    "Despliega este servicio automáticamente cada vez que finalice con éxito una nueva compilación del origen de build vinculado.",
  "services.buildSourceKindGit": "Repositorio Git",
  "services.buildSourceKindImage": "Imagen de contenedor",
  "services.sourceBuildSourceIdLabel": "ID del origen de build",
  "services.sourceBuildSourceIdCopied": "ID del origen de build copiado",
  "services.sourceBuildSourceIdCopyFailed":
    "No se pudo copiar el ID del origen de build",
  "services.deployMenuLatestReference": "Desplegar la última referencia",
  "services.deployMenuManageBuilds": "Administrar builds",
  "services.deployMenuMinutesUsedUp":
    "Tu espacio de trabajo ha agotado sus minutos de pipeline.",
  "services.deployCancelTitle": "¿Cancelar el despliegue en curso?",
  "services.deployCancelBody":
    "Hay otro {deploy} en curso. Iniciar un despliegue nuevo cancelará el despliegue en curso.",
  "services.deployCancelDeployLink": "despliegue",
  "services.deployCancelPolicy":
    "Para esperar en cambio a que termine el despliegue en curso, puedes cambiar la {policy} de tu espacio de trabajo.",
  "services.deployCancelPolicyLink": "política de despliegues superpuestos",
  "services.deployCancelNeverMind": "Cancelar",
  "services.deployCancelConfirm": "Confirmar",
  "services.deployQueuedToast":
    "El despliegue empezará cuando termine el despliegue actual.",
  "services.deployQueuedView": "Ver los despliegues del servicio.",
  "services.deployMenuLatestBuild": "Desplegar la última compilación",
  "services.deployMenuSpecificBuild": "Desplegar una compilación específica…",
  "services.deployBuildTitle": "Desplegar una compilación específica",
  "services.deployBuildBody":
    "Elige una compilación exitosa del origen de build vinculado para desplegarla en este servicio.",
  "services.deployBuildConfirm": "Desplegar compilación",
  "services.deployBuildListLabel":
    "Compilaciones del origen de build vinculado",
  "services.deployBuildEmpty":
    "Este origen de build aún no tiene compilaciones. Ejecuta primero una compilación en el origen de build.",
  "services.deployBuildLoadError":
    "No se pudieron cargar las compilaciones de este origen de build.",
  "services.deployBuildNoSucceeded":
    "Todavía no hay compilaciones exitosas listas para desplegar.",
  "services.buildStatusCreated": "En cola",
  "services.buildStatusInProgress": "Compilando",
  "services.buildStatusSucceeded": "Exitosa",
  "services.buildStatusFailed": "Fallida",
  "services.buildStatusCanceled": "Cancelada",
  "services.navJobs": "Trabajos puntuales",
  "services.jobsEmptyTitle": "Trabajos puntuales",
  "services.jobsEmptyDescription":
    "Ejecute acciones independientes con la imagen de compilación más reciente de este servicio.",
  "services.jobsLearnMore": "Más información.",
  "services.jobsEmptyLine":
    "No hay trabajos puntuales para este servicio ({type}).",
  "services.jobsLoadFailed":
    "Algo salió mal al cargar los trabajos puntuales de este servicio ({type}).",
  "services.jobsThisService": "servicio",
  "services.jobsMore":
    "¿Quiere ver más trabajos puntuales? Consúltelos mediante la {link}.",
  "services.jobsMoreLink": "API",
  "services.jobStatusPending": "Pendiente",
  "services.jobStatusRunning": "En ejecución",
  "services.jobStatusSucceeded": "Correcto",
  "services.jobStatusFailed": "Fallido",
  "services.jobStatusCanceled": "Cancelado",
  "services.jobStatusUnknown": "Desconocido",
  "services.jobFieldId": "ID del trabajo",
  "services.jobFieldPlan": "ID del plan",
  "services.jobFieldCommand": "Comando de inicio",
  "services.jobFieldCreated": "Creado",
  "services.jobFieldStarted": "Iniciado",
  "services.jobFieldFinished": "Finalizado",
  "services.jobErrorTitle": "Error",
  "services.jobLogsExpired_one":
    "Los logs de los jobs solo se conservan durante {count} día.",
  "services.jobLogsExpired_many":
    "Los logs de los jobs solo se conservan durante {count} días.",
  "services.jobLogsExpired_other":
    "Los logs de los jobs solo se conservan durante {count} días.",
  "services.jobLogsExpiredStreams":
    "Usa {link} para enviar los logs en tiempo real a tu proveedor de logs.",
  "services.jobLogsExpiredStreamsLink": "Flujos de logs",
  "services.jobCopyFailed": "No se pudo copiar al portapapeles.",
  "services.upgradeJobsTitle": "Activar trabajos puntuales",
  "services.upgradeJobsUnsupported":
    "Los trabajos puntuales no se admiten en los planes de cómputo gratuitos.",
  "services.upgradeIncludesJobs": "Trabajos puntuales",
};

export default esServices;
