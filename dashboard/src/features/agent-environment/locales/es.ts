const esAgentEnvironment: Record<string, string> = {
  "agentEnvironment.title": "Agentes",
  "agentEnvironment.description":
    "Cómo acceden a la red las sesiones de agente de este espacio de trabajo y qué modelo usan. Se aplica a todas las sesiones nuevas.",
  "agentEnvironment.loadFailed":
    "No se pudo cargar la configuración de los agentes.",
  "agentEnvironment.retry": "Reintentar",
  "agentEnvironment.readOnlyNote":
    "Solo los administradores del espacio de trabajo pueden cambiar la configuración de los agentes.",
  "agentEnvironment.networkTitle": "Acceso a la red",
  "agentEnvironment.networkDescription":
    "GitHub y el proveedor del modelo siempre son accesibles. Elige a qué más puede acceder el sandbox del agente.",
  "agentEnvironment.tierRegistriesTitle": "Registros de paquetes (recomendado)",
  "agentEnvironment.tierRegistriesDescription":
    "El agente puede instalar dependencias desde npm, PyPI, Go, Maven, crates, RubyGems, Docker Hub, Quay, GitHub Container Registry y Alpine, para poder compilar y probar tu código.",
  "agentEnvironment.tierCustomTitle": "Personalizado",
  "agentEnvironment.tierCustomDescription":
    "Los registros de paquetes más los nombres de host que indiques abajo.",
  "agentEnvironment.tierFullTitle": "Internet completo",
  "agentEnvironment.tierFullDescription":
    "Cualquier sitio web público por HTTP(S) a través del proxy de salida de bex. Las llamadas directas a las API de proveedores de modelos siguen bloqueadas (el modelo propio del agente sigue funcionando), y SSH y otros protocolos que no son HTTP no están disponibles.",
  "agentEnvironment.registryHostsSummary_one":
    "Registros de paquetes incluidos ({count} host)",
  "agentEnvironment.registryHostsSummary_many":
    "Registros de paquetes incluidos ({count} de hosts)",
  "agentEnvironment.registryHostsSummary_other":
    "Registros de paquetes incluidos ({count} hosts)",
  "agentEnvironment.hostsLabel": "Nombres de host adicionales",
  "agentEnvironment.hostsHelp":
    "Un nombre de host por línea, hasta {max}. Solo nombres exactos: sin esquema, puerto, ruta ni comodín.",
  "agentEnvironment.hostsError.too_many_entries":
    "Indica como máximo {max} nombres de host.",
  "agentEnvironment.hostsError.empty":
    "Los nombres de host no pueden estar vacíos.",
  "agentEnvironment.hostsError.whitespace":
    "“{entry}” tiene espacios alrededor.",
  "agentEnvironment.hostsError.not_a_hostname":
    "“{entry}” no es un nombre de host exacto. Usa un nombre como api.example.com, sin esquema, puerto, ruta ni comodín.",
  "agentEnvironment.hostsError.ip_literal":
    "“{entry}” es una dirección IP. Usa un nombre de host.",
  "agentEnvironment.hostsError.private_name":
    "“{entry}” es un nombre privado o local del clúster y no se puede permitir.",
  "agentEnvironment.hostsError.already_baseline":
    "“{entry}” ya es accesible (o solo es accesible a través del proxy del modelo). Quítalo de la lista.",
  "agentEnvironment.hostsError.duplicate": "“{entry}” aparece más de una vez.",
  "agentEnvironment.hostsError.invalid":
    "La lista de nombres de host no es válida.",
  "agentEnvironment.modelLabel": "Modelo predeterminado",
  "agentEnvironment.modelPlaceholder": "Predeterminado del proveedor",
  "agentEnvironment.modelHelp":
    "ID del modelo que usan las sesiones nuevas, como claude-sonnet-4-5. Déjalo vacío para usar el predeterminado del proveedor.",
  "agentEnvironment.modelPlatformDefault":
    "Predeterminado de la plataforma ({model})",
  "agentEnvironment.modelCatalogHelp":
    "Las sesiones y automatizaciones nuevas que no indican un modelo usan este. Los miembros aún pueden elegir otro modelo del catálogo de la plataforma para una sesión.",
  "agentEnvironment.modelInvalid":
    "Usa un ID de modelo sin espacios (máximo 255 caracteres).",
  "agentEnvironment.modelNotOfferedError":
    "El modelo de la plataforma no ofrece {model}. Elige uno de la lista.",
  "agentEnvironment.templateLabel": "Sandbox predeterminado",
  "agentEnvironment.templateHelp":
    "Las sesiones y automatizaciones nuevas que no indican un sandbox se ejecutan en este. Se aplica a las sesiones iniciadas después; los miembros aún pueden elegir otro para una sesión.",
  "agentEnvironment.templateInvalidError":
    "{template} no es una plantilla de sandbox. Elige una de: {templates}.",
  "agentEnvironment.tierInvalid":
    "Esa opción de acceso a la red no es compatible.",
  "agentEnvironment.forbidden":
    "Solo los administradores del espacio de trabajo pueden cambiar la configuración de los agentes.",
  "agentEnvironment.saveFailed":
    "No se pudo guardar la configuración de los agentes. Inténtalo de nuevo.",
  "agentEnvironment.saveFailedReason":
    "No se pudo guardar la configuración de los agentes: {reason}",
  "agentEnvironment.save": "Guardar",
  "agentEnvironment.saved": "Configuración de los agentes guardada",
  "agentEnvironment.modelKeyTitle": "Proveedor del modelo",
  "agentEnvironment.modelKeyDescription":
    "Las sesiones de agente usan el modelo que proporciona bex, salvo que el espacio de trabajo añada su propia clave de proveedor. Con tu propia clave, las sesiones llaman directamente a tu proveedor y bex solo factura el cómputo del sandbox.",
  "agentEnvironment.modelSourceLabel": "Origen del modelo:",
  "agentEnvironment.modelSourcePlatform":
    "Proporcionado por bex (se factura al coste del proveedor del modelo + 30 %)",
  "agentEnvironment.modelSourceByo": "Tu propia clave (bex no cobra tokens)",
  "agentEnvironment.modelSourceNone":
    "Ninguno: añade una clave de proveedor para iniciar sesiones de agente",
  "agentEnvironment.modelKeyLabel": "Clave de API del proveedor",
  "agentEnvironment.modelKeyReplaceLabel":
    "Reemplazar la clave de API del proveedor",
  "agentEnvironment.modelKeyPlaceholder": "sk-ant-…",
  "agentEnvironment.modelKeyPlaceholderSet":
    "Hay una clave guardada; introduce una nueva para reemplazarla",
  "agentEnvironment.modelKeyHelp":
    "Solo escritura: la clave se almacena de forma segura y no se vuelve a mostrar.",
  "agentEnvironment.modelKeySave": "Guardar clave",
  "agentEnvironment.modelKeyClear": "Quitar clave",
  "agentEnvironment.modelKeyClearTitle":
    "¿Quitar la clave del proveedor del modelo?",
  "agentEnvironment.modelKeyClearBody":
    "Las sesiones de agente dejan de usar esta clave a partir de su siguiente solicitud al modelo. La clave no se puede volver a mostrar, así que tendrías que pegarla para restaurarla.",
  "agentEnvironment.modelKeyClearConfirm": "Quitar clave",
  "agentEnvironment.modelKeySaved": "Clave del modelo guardada",
  "agentEnvironment.modelKeyCleared": "Clave del modelo quitada",
  "agentEnvironment.modelKeyInvalid":
    "Introduce la clave sin espacios (máximo 4096 caracteres).",
  "agentEnvironment.modelKeySaveFailed":
    "No se pudo guardar la clave del modelo. Inténtalo de nuevo.",
  "agentEnvironment.spendTitle": "Gasto del modelo del agente",
  "agentEnvironment.spendPricing":
    "Se factura al coste del proveedor del modelo + 30 %. El límite detiene las nuevas solicitudes al modelo durante el resto del mes.",
  "agentEnvironment.spendSummary": "{used} de {cap} este mes",
  "agentEnvironment.spendSummaryCeiling":
    "{used} de {cap} más allá de los créditos de facturación, {total} este mes",
  "agentEnvironment.spendMeterValue": "{used} de {cap}",
  "agentEnvironment.spendUnavailable":
    "El gasto no está disponible en este momento.",
  "agentEnvironment.spendTierNextCharge":
    "Nivel de confianza {tier}: los créditos de facturación pagan primero el gasto del modelo del agente; se cobra a tu tarjeta cuando el gasto que dejan sin cubrir alcanza {amount}.",
  "agentEnvironment.spendTierNextChargeCredit":
    "Nivel de confianza {tier}: los créditos de facturación cubren los primeros {credit} de gasto del modelo del agente en este período de facturación; se cobra a tu tarjeta cuando el gasto que los supera alcanza {amount}.",
  "agentEnvironment.spendTierMonthEnd":
    "Nivel de confianza {tier}: el gasto del modelo del agente se cobra a final de mes.",
  "agentEnvironment.spendTierNoCharge":
    "Nivel de confianza {tier}: el gasto del modelo del agente no se cobra a una tarjeta a mitad de ciclo.",
  "agentEnvironment.spendTierNew":
    "A los espacios de trabajo nuevos se les cobra cuando el gasto del modelo del agente, más allá de los créditos de facturación, alcanza {amount}: la tarjeta se cobra en ese momento, las sesiones siguen ejecutándose en cuanto el cobro se realiza y el límite sube al tope de tu plan.",
  "agentEnvironment.spendTierLocked":
    "Un pago fallido o disputado limita este espacio de trabajo; resuélvelo en Facturación para quitar el límite.",
  "agentEnvironment.spendCapLabel": "Límite de gasto mensual (USD)",
  "agentEnvironment.spendCapSave": "Guardar límite",
  "agentEnvironment.spendCapReset": "Restablecer al predeterminado del plan",
  "agentEnvironment.spendCapHelp":
    "Predeterminado del plan: {plan}. Los administradores pueden establecer hasta {max}.",
  "agentEnvironment.spendCapInvalid":
    "Introduce una cantidad mayor que $0 y de {max} como máximo.",
  "agentEnvironment.spendCapSaved": "Límite de gasto guardado",
  "agentEnvironment.spendCapResetDone":
    "Límite de gasto restablecido al predeterminado del plan",
  "agentEnvironment.spendCapSaveFailed":
    "No se pudo guardar el límite de gasto. Inténtalo de nuevo.",
  "agentEnvironment.secrets.title": "Secretos de agente",
  "agentEnvironment.secrets.description":
    "Claves de API y tokens que se pueden entregar a una sesión como variables de entorno. Los valores son de solo escritura: nadie puede volver a leerlos y se ocultan en las transcripciones.",
  "agentEnvironment.secrets.loadFailed":
    "No se pudieron cargar los secretos de agente.",
  "agentEnvironment.secrets.empty": "Aún no hay secretos de agente.",
  "agentEnvironment.secrets.deleteLabel": "Eliminar {name}",
  "agentEnvironment.secrets.deleteTitle": "¿Eliminar {name}?",
  "agentEnvironment.secrets.deleteBody":
    "Las sesiones que usan este secreto fallan en su siguiente turno hasta que se vuelva a establecer.",
  "agentEnvironment.secrets.deleteConfirm": "Eliminar secreto",
  "agentEnvironment.secrets.nameLabel": "Nombre del secreto",
  "agentEnvironment.secrets.namePlaceholder": "STRIPE_API_KEY",
  "agentEnvironment.secrets.valueLabel": "Valor del secreto",
  "agentEnvironment.secrets.valuePlaceholder": "Valor",
  "agentEnvironment.secrets.save": "Guardar",
  "agentEnvironment.secrets.help":
    "Guardar un nombre existente reemplaza su valor. Las sesiones recogen los cambios a partir de su siguiente turno.",
  "agentEnvironment.secrets.readOnly":
    "Solo los administradores del espacio de trabajo pueden añadir, cambiar o eliminar secretos de agente.",
  "agentEnvironment.secrets.saved": "{name} guardado",
  "agentEnvironment.secrets.deleted": "{name} eliminado",
  "agentEnvironment.secrets.nameInvalid":
    "Usa letras, dígitos y _, empezando por una letra o _ (máximo 128).",
  "agentEnvironment.secrets.nameReserved":
    "bex establece esta variable de entorno por sí mismo, así que un secreto no puede usar ese nombre.",
  "agentEnvironment.secrets.valueRequired": "Introduce un valor.",
  "agentEnvironment.secrets.valueInvalid":
    "Un valor puede tener como máximo 32 KiB.",
  "agentEnvironment.secrets.limitExceeded":
    "Se alcanzó el límite de secretos de agente.",
  "agentEnvironment.secrets.notFound":
    "Este secreto ya no existe; puede que alguien lo haya eliminado hace un momento.",
  "agentEnvironment.secrets.unavailable":
    "Los secretos de agente no están disponibles en este despliegue.",
  "agentEnvironment.secrets.forbidden":
    "Solo los administradores del espacio de trabajo pueden cambiar los secretos de agente.",
  "agentEnvironment.secrets.saveFailed":
    "No se pudo guardar el cambio. Inténtalo de nuevo.",
  "agentEnvironment.secrets.valueKeepPlaceholder": "Mantener el valor actual",
  "agentEnvironment.secrets.editLabel": "Editar {name}",
  "agentEnvironment.secrets.scopeLabel": "Ámbito",
  "agentEnvironment.secrets.scopeWorkspace": "Todas las sesiones",
  "agentEnvironment.secrets.scopeRepo": "Un repositorio",
  "agentEnvironment.secrets.scopeExplicit": "Solo cuando se selecciona",
  "agentEnvironment.secrets.scopeBadgeRepo": "Repositorio: {repo}",
  "agentEnvironment.secrets.repoLabel": "Repositorio",
  "agentEnvironment.secrets.repoPlaceholder": "owner/name",
  "agentEnvironment.secrets.repoEmpty":
    "Ningún repositorio conectado coincide.",
  "agentEnvironment.secrets.repoInvalid":
    "Introduce el repositorio como owner/name.",
  "agentEnvironment.repoEnvs.title": "Entornos de repositorio",
  "agentEnvironment.repoEnvs.description":
    "Cómo preparan las sesiones de agente cada repositorio. Los pasos de configuración se ejecutan en orden desde la raíz del repositorio antes de que arranque el agente de cada sesión, con los secretos de la sesión. Las comprobaciones son los comandos que el agente ejecuta antes de entregar, como lint y test.",
  "agentEnvironment.repoEnvs.loadFailed":
    "No se pudieron cargar los entornos de repositorio.",
  "agentEnvironment.repoEnvs.emptyList": "Aún no hay entornos de repositorio.",
  "agentEnvironment.repoEnvs.setupSummary": "Configuración: {names}",
  "agentEnvironment.repoEnvs.checksSummary": "Comprobaciones: {names}",
  "agentEnvironment.repoEnvs.noSetup": "Sin pasos de configuración",
  "agentEnvironment.repoEnvs.noChecks": "Sin comprobaciones",
  "agentEnvironment.repoEnvs.noEnvironmentSummary":
    "Sin entorno · las sesiones arrancan desde un clon del repositorio",
  "agentEnvironment.repoEnvs.editLabel": "Editar {repo}",
  "agentEnvironment.repoEnvs.viewLabel": "Ver {repo}",
  "agentEnvironment.repoEnvs.deleteLabel": "Eliminar el entorno de {repo}",
  "agentEnvironment.repoEnvs.deleteTitle": "¿Eliminar el entorno de {repo}?",
  "agentEnvironment.repoEnvs.deleteBody":
    "A partir de su siguiente turno, las sesiones de este repositorio arrancan sin sus pasos de configuración ni comprobaciones.",
  "agentEnvironment.repoEnvs.deleteConfirm": "Eliminar entorno",
  "agentEnvironment.repoEnvs.add": "Añadir entorno",
  "agentEnvironment.repoEnvs.help":
    "Al guardar se reemplaza todo el entorno del repositorio. Las sesiones recogen los cambios a partir de su siguiente turno.",
  "agentEnvironment.repoEnvs.readOnly":
    "Solo los administradores del espacio de trabajo pueden añadir, cambiar o eliminar entornos de repositorio.",
  "agentEnvironment.repoEnvs.saved": "Entorno de {repo} guardado",
  "agentEnvironment.repoEnvs.deleted": "Entorno de {repo} eliminado",
  "agentEnvironment.repoEnvs.createTitle": "Añadir entorno de repositorio",
  "agentEnvironment.repoEnvs.editTitle": "Editar {repo}",
  "agentEnvironment.repoEnvs.dialogDescription":
    "Los pasos de configuración se ejecutan en orden desde la raíz del repositorio antes de que arranque el agente de cada sesión, con los secretos de la sesión. Si un paso falla, el turno termina antes de que arranque el agente. Las comprobaciones son lo que el agente ejecuta antes de entregar.",
  "agentEnvironment.repoEnvs.repoLabel": "Repositorio",
  "agentEnvironment.repoEnvs.repoPlaceholder": "owner/name",
  "agentEnvironment.repoEnvs.repoEmpty":
    "Ningún repositorio conectado coincide.",
  "agentEnvironment.repoEnvs.setupTitle": "Pasos de configuración",
  "agentEnvironment.repoEnvs.setupHint":
    "Instala herramientas y dependencias. Cada paso se ejecuta con bash, en orden; máximo 10 pasos, de 10 minutos cada uno.",
  "agentEnvironment.repoEnvs.checksTitle": "Comprobaciones",
  "agentEnvironment.repoEnvs.checksHint":
    "Comandos como lint, test y build. El agente ejecuta cada uno desde la raíz del repositorio antes de entregar e informa de los resultados; bex no los ejecuta por sí mismo. Máximo 10.",
  "agentEnvironment.repoEnvs.addSetup": "Añadir paso de configuración",
  "agentEnvironment.repoEnvs.addCheck": "Añadir comprobación",
  "agentEnvironment.repoEnvs.setupNameLabel":
    "Nombre del paso de configuración {position}",
  "agentEnvironment.repoEnvs.setupRunLabel":
    "Comando del paso de configuración {position}",
  "agentEnvironment.repoEnvs.setupMoveUp":
    "Subir el paso de configuración {position}",
  "agentEnvironment.repoEnvs.setupMoveDown":
    "Bajar el paso de configuración {position}",
  "agentEnvironment.repoEnvs.setupRemove":
    "Quitar el paso de configuración {position}",
  "agentEnvironment.repoEnvs.checkNameLabel":
    "Nombre de la comprobación {position}",
  "agentEnvironment.repoEnvs.checkRunLabel":
    "Comando de la comprobación {position}",
  "agentEnvironment.repoEnvs.checkMoveUp": "Subir la comprobación {position}",
  "agentEnvironment.repoEnvs.checkMoveDown": "Bajar la comprobación {position}",
  "agentEnvironment.repoEnvs.checkRemove": "Quitar la comprobación {position}",
  "agentEnvironment.repoEnvs.setupNamePlaceholder": "deps",
  "agentEnvironment.repoEnvs.setupRunPlaceholder": "npm ci",
  "agentEnvironment.repoEnvs.checkNamePlaceholder": "test",
  "agentEnvironment.repoEnvs.checkRunPlaceholder": "npm test",
  "agentEnvironment.repoEnvs.close": "Cerrar",
  "agentEnvironment.repoEnvs.cancel": "Cancelar",
  "agentEnvironment.repoEnvs.save": "Guardar",
  "agentEnvironment.repoEnvs.nameRequired": "Introduce un nombre.",
  "agentEnvironment.repoEnvs.nameInvalid":
    "Un nombre empieza por una letra o un dígito y usa letras, dígitos, espacios, '.', '_' o '-' (máximo 64).",
  "agentEnvironment.repoEnvs.nameDuplicate":
    "Otra fila de esta lista ya usa este nombre.",
  "agentEnvironment.repoEnvs.runRequired": "Introduce un comando.",
  "agentEnvironment.repoEnvs.setupRunTooLong":
    "Un comando de configuración puede tener como máximo 8 KiB.",
  "agentEnvironment.repoEnvs.checkRunTooLong":
    "Un comando de comprobación puede tener como máximo 2 KiB.",
  "agentEnvironment.repoEnvs.setupTooMany":
    "Un entorno puede tener como máximo 10 pasos de configuración.",
  "agentEnvironment.repoEnvs.checksTooMany":
    "Un entorno puede tener como máximo 10 comprobaciones.",
  "agentEnvironment.repoEnvs.environmentEmpty":
    "Añade al menos un paso de configuración o una comprobación. Para quitarlos todos, elimina el entorno.",
  "agentEnvironment.repoEnvs.environmentTooLarge":
    "Los comandos de un entorno suman como máximo 64 KiB. Acorta un comando para guardar.",
  "agentEnvironment.repoEnvs.repoInvalid":
    "Introduce el repositorio como owner/name.",
  "agentEnvironment.repoEnvs.repoExists":
    "Este repositorio ya tiene un entorno. Edítalo desde la lista.",
  "agentEnvironment.repoEnvs.setupRefused":
    "Se rechazó un paso de configuración. Comprueba que cada nombre sea válido y único y que cada comando tenga como máximo 8 KiB.",
  "agentEnvironment.repoEnvs.checksRefused":
    "Se rechazó una comprobación. Comprueba que cada nombre sea válido y único y que cada comando tenga como máximo 2 KiB.",
  "agentEnvironment.repoEnvs.invalid":
    "Se rechazó este entorno. Comprueba su repositorio, sus pasos de configuración y sus comprobaciones.",
  "agentEnvironment.repoEnvs.limitExceeded":
    "Este espacio de trabajo alcanzó su límite de 50 entornos de repositorio. Elimina uno para añadir otro.",
  "agentEnvironment.repoEnvs.notFound":
    "Este repositorio ya no tiene un entorno; puede que alguien lo haya eliminado hace un momento.",
  "agentEnvironment.repoEnvs.unavailable":
    "Los entornos de repositorio no están disponibles en este despliegue.",
  "agentEnvironment.repoEnvs.forbidden":
    "Solo los administradores del espacio de trabajo pueden cambiar los entornos de repositorio.",
  "agentEnvironment.repoEnvs.saveFailed":
    "No se pudo guardar el cambio. Inténtalo de nuevo.",
  "agentEnvironment.repoEnvs.builds.status.queued": "En cola",
  "agentEnvironment.repoEnvs.builds.status.building": "Compilando",
  "agentEnvironment.repoEnvs.builds.status.success": "Listo",
  "agentEnvironment.repoEnvs.builds.status.failed": "Fallido",
  "agentEnvironment.repoEnvs.builds.status.cancelled": "Cancelado",
  "agentEnvironment.repoEnvs.builds.trigger.environmentSaved":
    "Cambiaron los pasos de configuración",
  "agentEnvironment.repoEnvs.builds.trigger.secretChanged":
    "Cambió un secreto del repositorio",
  "agentEnvironment.repoEnvs.builds.trigger.manual": "Build manual",
  "agentEnvironment.repoEnvs.builds.trigger.refresh": "Actualización diaria",
  "agentEnvironment.repoEnvs.builds.trigger.firstUse": "Primera sesión",
  "agentEnvironment.repoEnvs.builds.failure.setupFailed":
    "Falló un paso de configuración.",
  "agentEnvironment.repoEnvs.builds.failure.stepTimeout":
    "Un paso de configuración superó su límite de 3 horas.",
  "agentEnvironment.repoEnvs.builds.failure.buildTimeout":
    "El build superó su límite de 3 horas.",
  "agentEnvironment.repoEnvs.builds.failure.checkoutFailed":
    "No se pudo hacer checkout de la rama predeterminada del repositorio.",
  "agentEnvironment.repoEnvs.builds.failure.storageLimitReached":
    "La instantánea superaría el límite de almacenamiento de sandbox de este espacio de trabajo.",
  "agentEnvironment.repoEnvs.builds.failure.internalError":
    "bex no pudo terminar el build por su parte. Inténtalo de nuevo.",
  "agentEnvironment.repoEnvs.builds.failure.unknown": "El build falló.",
  "agentEnvironment.repoEnvs.builds.title": "Builds de {repo}",
  "agentEnvironment.repoEnvs.builds.openLabel": "Builds de {repo}",
  "agentEnvironment.repoEnvs.builds.description":
    "Las sesiones arrancan desde el build correcto más reciente cuyos pasos de configuración coinciden con los actuales. Si ninguno coincide, ejecutan los pasos de configuración al inicio de cada turno.",
  "agentEnvironment.repoEnvs.builds.buildNow": "Hacer build ahora",
  "agentEnvironment.repoEnvs.builds.snapshotNote":
    "Los archivos que escriben los pasos de configuración se conservan en la instantánea, así que no escribas credenciales en archivos. Los secretos llegan a los pasos como variables de entorno, que no se conservan.",
  "agentEnvironment.repoEnvs.builds.readOnly":
    "Solo los administradores del espacio de trabajo pueden iniciar un build.",
  "agentEnvironment.repoEnvs.builds.forbidden":
    "Solo los administradores del espacio de trabajo pueden iniciar un build.",
  "agentEnvironment.repoEnvs.builds.queued": "Build de {repo} en cola",
  "agentEnvironment.repoEnvs.builds.rateLimited":
    "Este repositorio ya inició 12 builds en las últimas 24 horas. Inténtalo de nuevo más tarde.",
  "agentEnvironment.repoEnvs.builds.rateLimitedUntil":
    "Este repositorio ya inició 12 builds en las últimas 24 horas. El siguiente build puede empezar a las {time}.",
  "agentEnvironment.repoEnvs.builds.unavailable":
    "Los builds de entorno no están disponibles en este despliegue.",
  "agentEnvironment.repoEnvs.builds.buildFailed":
    "No se pudo iniciar el build. Inténtalo de nuevo.",
  "agentEnvironment.repoEnvs.builds.loadFailed":
    "No se pudieron cargar los builds.",
  "agentEnvironment.repoEnvs.builds.none": "Aún no hay builds.",
  "agentEnvironment.repoEnvs.builds.noneLog":
    "Este repositorio aún no tiene builds. Hacer build ahora lo clona, ejecuta sus pasos de configuración si los tiene y guarda el resultado como instantánea.",
  "agentEnvironment.repoEnvs.builds.historyLabel": "Historial de builds",
  "agentEnvironment.repoEnvs.builds.logTitle": "Log del build",
  "agentEnvironment.repoEnvs.builds.logFailed":
    "No se pudo cargar el log de este build.",
  "agentEnvironment.repoEnvs.builds.took": "tardó {duration}",
  "agentEnvironment.repoEnvs.builds.imageRemoved": "instantánea eliminada",
  "agentEnvironment.repoEnvs.builds.notBuilt": "Aún sin build",
  "agentEnvironment.repoEnvs.builds.noSteps.queued":
    "Este build está esperando para empezar. Los builds comparten con las sesiones el límite de sandboxes de agente del espacio de trabajo.",
  "agentEnvironment.repoEnvs.builds.noSteps.building":
    "Los pasos de configuración se están ejecutando. Su log aparecerá aquí cuando termine el build.",
  "agentEnvironment.repoEnvs.builds.noSteps.success":
    "Este build no ejecutó pasos de configuración: su instantánea es un clon del repositorio.",
  "agentEnvironment.repoEnvs.builds.noSteps.cancelled":
    "Este build se canceló: lo reemplazó un build más reciente, o su entorno se eliminó o ya no tiene pasos de configuración.",
  "agentEnvironment.repoEnvs.builds.noSteps.failed":
    "No se ejecutó ningún paso de configuración.",
  "agentEnvironment.repoEnvs.builds.noSteps.other":
    "Este build no registró ningún paso.",
  "agentEnvironment.repoEnvs.builds.stepExit": "salida {code}",
  "agentEnvironment.repoEnvs.builds.stepKilled": "detenido",
  "agentEnvironment.repoEnvs.builds.noOutput": "Sin salida.",
  "agentEnvironment.skills.title": "Skills de agente",
  "agentEnvironment.skills.description":
    "Instrucciones reutilizables que recibe cada sesión de agente de este espacio de trabajo, como archivos SKILL.md. El agente aplica un skill cuando encaja con la tarea, o solo cuando se le pide.",
  "agentEnvironment.skills.loadFailed":
    "No se pudieron cargar los skills de agente.",
  "agentEnvironment.skills.empty": "Aún no hay skills de agente.",
  "agentEnvironment.skills.onlyWhenAsked": "Solo cuando se pide",
  "agentEnvironment.skills.enabledLabel": "Habilitar {name}",
  "agentEnvironment.skills.editLabel": "Editar {name}",
  "agentEnvironment.skills.viewLabel": "Ver {name}",
  "agentEnvironment.skills.exportLabel": "Descargar {name} como SKILL.md",
  "agentEnvironment.skills.deleteLabel": "Eliminar {name}",
  "agentEnvironment.skills.deleteTitle": "¿Eliminar el skill {name}?",
  "agentEnvironment.skills.deleteBody":
    "Los nuevos turnos del agente dejan de recibirlo. Las sesiones que ya se ejecutaron conservan su transcripción.",
  "agentEnvironment.skills.deleteConfirm": "Eliminar skill",
  "agentEnvironment.skills.new": "Nuevo skill",
  "agentEnvironment.skills.import": "Importar SKILL.md",
  "agentEnvironment.skills.help":
    "Los miembros pueden usar skills; solo los administradores pueden añadirlos o cambiarlos.",
  "agentEnvironment.skills.readOnly":
    "Solo los administradores del espacio de trabajo pueden añadir o cambiar skills de agente.",
  "agentEnvironment.skills.createTitle": "Nuevo skill",
  "agentEnvironment.skills.editTitle": "Editar {name}",
  "agentEnvironment.skills.viewTitle": "{name}",
  "agentEnvironment.skills.dialogDescription":
    "El agente lee la descripción para decidir cuándo se aplica el skill y sigue las instrucciones cuando se aplica.",
  "agentEnvironment.skills.nameLabel": "Nombre",
  "agentEnvironment.skills.namePlaceholder": "run-integration-tests",
  "agentEnvironment.skills.descriptionLabel": "Descripción",
  "agentEnvironment.skills.descriptionPlaceholder":
    "Cuándo usar este skill, en una línea",
  "agentEnvironment.skills.onlyWhenAskedLabel": "Solo cuando yo lo pida",
  "agentEnvironment.skills.onlyWhenAskedHint":
    "Invócalo desde el compositor o con @skills:name en un prompt.",
  "agentEnvironment.skills.bodyLabel": "Instrucciones",
  "agentEnvironment.skills.bodyPlaceholder":
    "Pasos que sigue el agente, en Markdown.",
  "agentEnvironment.skills.contentLabel": "SKILL.md",
  "agentEnvironment.skills.editAsFile": "Editar como SKILL.md",
  "agentEnvironment.skills.editAsFields": "Editar campos",
  "agentEnvironment.skills.history.tab": "Historial de versiones",
  "agentEnvironment.skills.history.editTab": "Editar",
  "agentEnvironment.skills.history.current": "Actual",
  "agentEnvironment.skills.history.changes": "Cambios",
  "agentEnvironment.skills.history.content": "Contenido",
  "agentEnvironment.skills.history.load": "Cargar en el editor",
  "agentEnvironment.skills.history.loadMore": "Cargar más",
  "agentEnvironment.skills.history.noChanges": "Esta versión no cambió nada.",
  "agentEnvironment.skills.history.loadFailed":
    "No se pudo cargar el historial de versiones.",
  "agentEnvironment.skills.history.versionFailed":
    "No se pudo cargar esta versión.",
  "agentEnvironment.skills.history.loadedNotice":
    "Se cargó la versión {version}. Guarda para conservarla como una versión nueva.",
  "agentEnvironment.skills.viewTab": "Vista previa",
  "agentEnvironment.skills.save": "Guardar skill",
  "agentEnvironment.skills.cancel": "Cancelar",
  "agentEnvironment.skills.close": "Cerrar",
  "agentEnvironment.skills.saved": "{name} guardado",
  "agentEnvironment.skills.deleted": "{name} eliminado",
  "agentEnvironment.skills.readFailed":
    "No se pudo abrir el skill. Inténtalo de nuevo.",
  "agentEnvironment.skills.importFailed": "No se pudo leer ese archivo.",
  "agentEnvironment.skills.nameRequired": "Introduce un nombre.",
  "agentEnvironment.skills.nameInvalid":
    "Usa letras minúsculas, dígitos y guiones simples, hasta 64 caracteres.",
  "agentEnvironment.skills.descriptionRequired":
    "Introduce una descripción de una línea.",
  "agentEnvironment.skills.descriptionInvalid":
    "Mantén la descripción en una sola línea de 1024 caracteres como máximo.",
  "agentEnvironment.skills.bodyInvalid":
    "Las instrucciones están limitadas a 64 KiB.",
  "agentEnvironment.skills.invalid":
    "El skill no es válido. Comprueba su nombre, descripción e instrucciones.",
  "agentEnvironment.skills.limitExceeded":
    "Se alcanzó un límite de skills de agente (100 por espacio de trabajo, 1 MiB habilitado en total).",
  "agentEnvironment.skills.conflict":
    "Este skill cambió desde que lo abriste, o el nombre ya está en uso. Ciérralo y vuelve a abrirlo para ver lo más reciente.",
  "agentEnvironment.skills.notFound": "Ese skill ya no existe.",
  "agentEnvironment.skills.unavailable":
    "Los skills de agente no están disponibles en este despliegue.",
  "agentEnvironment.skills.forbidden":
    "Solo los administradores del espacio de trabajo pueden cambiar los skills de agente.",
  "agentEnvironment.skills.saveFailed":
    "No se pudo guardar el cambio. Inténtalo de nuevo.",
  "agentEnvironment.agentsTitle": "Agentes disponibles",
  "agentEnvironment.agentsDescription":
    "Elige con qué agentes pueden iniciar sesiones los miembros. Las sesiones en curso siguen ejecutándose cuando desactivas un agente.",
  "agentEnvironment.agentsDataUseNote":
    "Su proveedor de modelos puede entrenar con lo que envían sus sesiones.",
  "agentEnvironment.agentsDataUseTitle": "¿Activar {agent}?",
  "agentEnvironment.agentsDataUseBody":
    "El proveedor de modelos de este agente puede usar los prompts, el código, los archivos y el contexto que envían sus sesiones, y las respuestas que reciben, para entrenar sus modelos. Al activarlo se registra que tú, como administrador, lo reconoces en nombre del espacio de trabajo.",
  "agentEnvironment.agentsDataUseConfirm": "Reconocer y activar",
  "agentEnvironment.agentsSaved": "Agentes disponibles actualizados",
  "agentEnvironment.agentsSaveFailed":
    "No se pudieron actualizar los agentes disponibles. Inténtalo de nuevo.",
  "agentEnvironment.githubCliLabel": "GitHub CLI (gh)",
  "agentEnvironment.githubCliHelp":
    "Si lo desactivas, gh deja de estar disponible en todas las sesiones de agente de este espacio de trabajo, incluidas las que están en curso; los push de Git a la rama de la sesión y las herramientas de pull request de bex siguen funcionando.",
  "agentEnvironment.githubCliTurnedOn":
    "GitHub CLI activado para las sesiones de agente",
  "agentEnvironment.githubCliTurnedOff":
    "GitHub CLI desactivado para las sesiones de agente",
  "agentEnvironment.githubCliSaveFailed":
    "No se pudo cambiar la configuración de GitHub CLI. Inténtalo de nuevo.",
  "agentEnvironment.githubCliMandatoryLabel":
    "Hacer obligatoria la desactivación",
  "agentEnvironment.githubCliMandatoryHelp":
    "Se aplica mientras GitHub CLI está desactivado: entonces ninguna automatización ni sesión puede volver a activar gh.",
  "agentEnvironment.githubCliMandatoryTurnedOn":
    "La desactivación de GitHub CLI ahora es obligatoria",
  "agentEnvironment.githubCliMandatoryTurnedOff":
    "La desactivación de GitHub CLI ya no es obligatoria",
  "agentEnvironment.githubCliMandatorySaveFailed":
    "No se pudo cambiar si la desactivación de GitHub CLI es obligatoria. Inténtalo de nuevo.",
  "agentEnvironment.githubCliAutomationsLabel":
    "GitHub CLI para automatizaciones",
  "agentEnvironment.githubCliAutomationsHelp":
    "El gh de las sesiones que inician las automatizaciones, salvo que una automatización defina el suyo. “Heredar” sigue el interruptor de arriba.",
  "agentEnvironment.githubCliAutomationsInherited":
    "Las automatizaciones ahora heredan la configuración de GitHub CLI",
  "agentEnvironment.githubCliAutomationsTurnedOn":
    "GitHub CLI activado para las automatizaciones",
  "agentEnvironment.githubCliAutomationsTurnedOff":
    "GitHub CLI desactivado para las automatizaciones",
  "agentEnvironment.githubCliAutomationsSaveFailed":
    "No se pudo cambiar GitHub CLI para las automatizaciones. Inténtalo de nuevo.",
  "agentEnvironment.githubCliAutomationsLocked":
    "La desactivación de GitHub CLI es obligatoria, así que las automatizaciones no pueden activar gh.",
  "agentEnvironment.modelsTitle": "Modelos que pueden elegir los miembros",
  "agentEnvironment.modelsDescription":
    "Elige qué modelos de la plataforma pueden usar los miembros en sesiones, mensajes y automatizaciones: todos, o solo algunos, por modelo o por proveedor. Una sesión o automatización que ya usa un modelo que desactivas pasa al modelo predeterminado desde su siguiente turno.",
  "agentEnvironment.modelsDefaultLocked":
    "El modelo predeterminado de la plataforma siempre sigue activado, porque las sesiones recurren a él.",
  "agentEnvironment.modelsNew": "Nuevo en el catálogo",
  "agentEnvironment.modelsTurnedOn": "{model} activado para los miembros",
  "agentEnvironment.modelsTurnedOff": "{model} desactivado para los miembros",
  "agentEnvironment.modelsInvalid":
    "No se pudieron actualizar los modelos: el modelo predeterminado de la plataforma debe seguir activado y la lista solo puede incluir modelos del catálogo de la plataforma. Recarga la página para ver el catálogo actual.",
  "agentEnvironment.modelsSaveFailed":
    "No se pudieron actualizar los modelos que pueden elegir los miembros. Inténtalo de nuevo.",
  "agentEnvironment.modelsFilterLabel":
    "Filtrar los modelos que pueden elegir los miembros",
  "agentEnvironment.modelsAll": "Todos",
  "agentEnvironment.modelsByModel": "Por modelo",
  "agentEnvironment.modelsByProvider": "Por proveedor",
  "agentEnvironment.modelsAllHelp":
    "Los miembros pueden elegir cualquier modelo de la plataforma, incluidos los que la plataforma añada después. Para desactivar modelos, filtra por modelo o por proveedor.",
  "agentEnvironment.modelsByModelHelp":
    "Los miembros solo pueden elegir los modelos que actives aquí. Un modelo que la plataforma añada después sigue desactivado hasta que lo actives, aunque todos los modelos de aquí estén activados.",
  "agentEnvironment.modelsByProviderHelp":
    "Los miembros pueden elegir cualquier modelo de los proveedores que permitas, incluidos los que la plataforma añada después. Los modelos de otros proveedores siguen desactivados.",
  "agentEnvironment.modelsProviderDefault":
    "{model} (el predeterminado, siempre activado)",
  "agentEnvironment.modelsProviderLastLocked":
    "Al menos un proveedor sigue permitido. Para ofrecer solo el modelo predeterminado, filtra por modelo.",
  "agentEnvironment.modelsProviderTurnedOn":
    "Modelos de {provider} activados para los miembros",
  "agentEnvironment.modelsProviderTurnedOff":
    "Modelos de {provider} desactivados para los miembros",
  "agentEnvironment.modelsAllowedAll":
    "Ahora los miembros eligen entre todos los modelos, incluidos los que la plataforma añada después",
  "agentEnvironment.modelsFilteredByProvider":
    "Ahora los miembros eligen entre los modelos de los proveedores que permites",
  "agentEnvironment.modelsFilteredByModel":
    "Ahora los miembros eligen entre los modelos que permites",
  "agentEnvironment.modelsProvidersInvalid":
    "No se pudieron actualizar los proveedores: la lista debe incluir al menos un proveedor del catálogo de la plataforma. Recarga la página para ver el catálogo actual.",
  "agentEnvironment.modelsAllowAllInvalid":
    "No se pudieron cambiar los modelos que pueden elegir los miembros: este espacio de trabajo ya no usa el catálogo de modelos de la plataforma. Recarga la página para ver la configuración actual.",
  "agentEnvironment.modelOffOption": "{model} (desactivado)",
  "agentEnvironment.modelDefaultOffNote":
    "{model} está desactivado, así que las sesiones y automatizaciones que no indican un modelo usan el predeterminado de la plataforma, {fallback}, hasta que un administrador elija un modelo activado o vuelva a activar {model}.",
  "agentEnvironment.modelDefaultRetiredNote":
    "{model} ya no está en el catálogo de la plataforma, así que las sesiones y automatizaciones que no indican un modelo usan el predeterminado de la plataforma, {fallback}, hasta que un administrador elija otro modelo.",
  "agentEnvironment.idleTimeoutTitle": "Tiempo de inactividad",
  "agentEnvironment.idleTimeoutDescription":
    "Cuánto tiempo sigue activo el sandbox de una sesión después de que termina su turno o se desconecta su último editor. Un mensaje a una sesión cerrada inicia un sandbox nuevo que continúa la conversación. Los sandboxes de las automatizaciones y de las sesiones que inició otra sesión se cierran en cuanto termina su turno.",
  "agentEnvironment.idleTimeoutLabel": "Minutos",
  "agentEnvironment.idleTimeoutSave": "Guardar tiempo",
  "agentEnvironment.idleTimeoutHelp":
    "De {min} a {max} minutos. Los espacios de trabajo que no lo configuran usan {min}.",
  "agentEnvironment.idleTimeoutInvalid":
    "Introduce un número entero de minutos entre {min} y {max}.",
  "agentEnvironment.idleTimeoutEnterpriseOnly":
    "Solo los espacios de trabajo Enterprise pueden cambiar el tiempo de inactividad.",
  "agentEnvironment.idleTimeoutSaved":
    "Tiempo de inactividad fijado en {minutes} minutos",
  "agentEnvironment.idleTimeoutSaveFailed":
    "No se pudo guardar el tiempo de inactividad. Inténtalo de nuevo.",
};

export default esAgentEnvironment;
