const esDeploys: Record<string, string> = {
  "deploys.statusCreated": "Iniciado",
  "deploys.statusQueued": "En cola",
  "deploys.statusBuildInProgress": "Compilando",
  "deploys.statusBuildFailed": "Build fallido",
  "deploys.statusPreDeployInProgress": "Pre-despliegue",
  "deploys.statusPreDeployFailed": "Pre-despliegue fallido",
  "deploys.statusUpdateInProgress": "En curso",
  "deploys.statusUpdateFailed": "Fallido",
  "deploys.statusLive": "Activo",
  "deploys.statusCanceled": "Cancelado",
  "deploys.statusDeactivated": "Despliegue exitoso",
  "deploys.statusDeployFailed": "Despliegue fallido",
  "deploys.listCanceledWhenStarted": "Cancelado cuando se inició {deploy}",
  "deploys.listCanceledWhenNewerStarted":
    "Cancelado cuando se inició un despliegue más reciente",
  "deploys.statusUnknown": "Desconocido",
  "deploys.imageDigestCopy": "Copiar digest de la imagen",
  "deploys.imageDigestCopied": "Digest de la imagen copiado",
  "deploys.imageDigestCopyError": "No se pudo copiar al portapapeles",
  "deploys.duration": "Duración",
  "deploys.factStatus": "Estado",
  "deploys.factDeployed": "Desplegado",
  "deploys.factSource": "Fuente",
  "deploys.factScaling": "Escalado",
  "deploys.scalingInstances_one": "{deployed} de {total} instancia",
  "deploys.scalingInstances_many": "{deployed} de {total} de instancias",
  "deploys.scalingInstances_other": "{deployed} de {total} instancias",
  "deploys.factPreDeploy": "Previo al despliegue",
  "deploys.factImage": "Imagen",
  "deploys.preDeployRunning": "En ejecución",
  "deploys.preDeploySucceeded": "Completado",
  "deploys.preDeployFailed": "Falló",
  "deploys.preDeployCanceled": "Cancelado",
  "deploys.idLabel": "ID del despliegue",
  "deploys.idCopyFailed": "No se pudo copiar el ID del despliegue",
  "deploys.loadErrorTitle": "No se pudo cargar este despliegue",
  "deploys.loadErrorBody":
    "No se pudo leer este despliegue en este momento. El despliegue en sí no se ve afectado.",
  "deploys.durationActive": "En curso",
  "deploys.deployedAt": "Desplegado {timestamp}",
  "deploys.createdAt": "Creado {timestamp}",
  "deploys.canceledAt": "Cancelado {timestamp}",
  "deploys.failedAt": "Falló {timestamp}",
  "deploys.listTriggeredBy": "por {user}",
  "deploys.listTriggeredByYou": "por ti",
  "deploys.notYet": "—",
  "deploys.triggerCreate": "Primer despliegue",
  "deploys.triggerApi": "Despliegue por API",
  "deploys.triggerManual": "Despliegue manual",
  "deploys.triggerRollback": "Reversión a {deployId}",
  "deploys.triggerManualBy": "Desplegado manualmente desde el panel",
  "deploys.triggerManualByYou": "Desplegado manualmente por ti desde el panel",
  "deploys.triggerApiBy": "Desplegado mediante la API",
  "deploys.triggerApiByYou": "Desplegado por ti mediante la API",
  "deploys.triggerRollbackBy": "Revertido desde el panel",
  "deploys.triggerRollbackByYou": "Revertido por ti desde el panel",
  "deploys.triggerApiViaClientBy": "Desplegado mediante {client}",
  "deploys.triggerApiViaClientByYou": "Desplegado por ti mediante {client}",
  "deploys.triggerRollbackApiBy": "Revertido mediante la API",
  "deploys.triggerRollbackApiByYou": "Revertido por ti mediante la API",
  "deploys.triggerRollbackViaClientBy": "Revertido mediante {client}",
  "deploys.triggerRollbackViaClientByYou": "Revertido por ti mediante {client}",
  "deploys.triggerConfigChangeBy": "Entorno actualizado",
  "deploys.triggerConfigChangeByYou": "Entorno actualizado por ti",
  "deploys.triggerDeployHook": "Deploy Hook",
  "deploys.triggerBlueprint": "Sincronización de Blueprint",
  "deploys.triggerNewCommit": "Nuevo commit",
  "deploys.triggerConfigChange": "Cambio de configuración",
  "deploys.triggerSettingsChange": "Cambio de configuración",
  "deploys.triggerRestart": "Reinicio",
  "deploys.triggerServiceResumed": "Servicio reanudado",
  "deploys.triggerDeployedByRender": "Reconstrucción de la plataforma",
  "deploys.logTypeFilter": "Tipo de log",
  "deploys.logTypeAll": "Todos los logs",
  "deploys.logTypeApp": "Logs de la aplicación",
  "deploys.logTypeBuild": "Logs de build",
  "deploys.buildLogsStoreUnavailable":
    "Los logs de build históricos no están disponibles",
  "deploys.buildLogsStoreUnavailableBody":
    "Este panel no está conectado a un almacenamiento de logs duradero. Aun así, pueden aparecer los logs de la aplicación de este despliegue.",
  "deploys.detailRefreshError":
    "No se pudo actualizar este despliegue. Se muestran los últimos detalles cargados.",
  "deploys.logStepEndMissing":
    "Este despliegue se canceló antes de que terminara su paso de pre-despliegue y no se registró la hora de finalización del paso, por lo que su salida posterior puede quedar fuera de esta ventana. Elige un intervalo más amplio en Opciones de log para verla.",
  "deploys.logStepEndUnavailable":
    "No se pudo comprobar cuándo terminó el paso de pre-despliegue de este despliegue, por lo que la salida posterior del paso puede quedar fuera de esta ventana. Inténtalo de nuevo o elige un intervalo más amplio en Opciones de log.",
  "deploys.timelineTitle": "Cronología de estados",
  "deploys.timelineCreated": "Despliegue creado",
  "deploys.timelineStarted": "Despliegue iniciado",
  "deploys.timelineInProgress": "Despliegue en curso",
  "deploys.timelineLive": "Despliegue activo",
  "deploys.timelineFailed": "Despliegue fallido",
  "deploys.timelineCanceled": "Despliegue cancelado",
  "deploys.timelineDeactivated": "Despliegue exitoso",
  "deploys.timelineEventsUnavailable":
    "Los eventos del servicio no están disponibles; solo se muestran las marcas de tiempo del despliegue.",
  "deploys.deploysManualTitle": "Los despliegues son manuales",
  "deploys.deploysManualBody":
    "bex no recibe los push de este repositorio, por lo que no despliegan este servicio. Despliégalo manualmente o con el Deploy Hook, o conecta el repositorio mediante la app de GitHub.",
  "deploys.deploysManualBodyCron":
    "bex no recibe los push de este repositorio, por lo que no despliegan este cron job. Despliégalo con Build manual o conecta el repositorio mediante la app de GitHub.",
  "deploys.columnDeploy": "Despliegue",
  "deploys.columnTrigger": "Origen",
  "deploys.columnDuration": "Duración",
  "deploys.columnActions": "Acciones",
  "deploys.listEmpty": "Aún no hay despliegues.",
  "deploys.listEmptyFiltered":
    "Ningún despliegue coincide con el estado seleccionado.",
  "deploys.listStatusFilterLabel": "Filtrar por estado",
  "deploys.listStatusAll": "Todos los estados",
  "deploys.listSearchPlaceholder": "Buscar despliegues y commits",
  "deploys.listSearchLabel": "Buscar en despliegues y commits cargados",
  "deploys.manualBuild": "Build manual",
  "deploys.listClearSearch": "Borrar búsqueda",
  "deploys.listMatchCount": "Coincidencias: {matched} de {total} cargados",
  "deploys.listLoadErrorTitle": "No se pudieron cargar los despliegues",
  "deploys.listLoadErrorBody":
    "Tus despliegues no se ven afectados. Revisa tu conexión e inténtalo de nuevo.",
  "deploys.listEmptySearch":
    "Ningún despliegue cargado coincide con tu búsqueda.",
  "deploys.listCount_one": "{count} despliegue",
  "deploys.listCount_many": "{count} de despliegues",
  "deploys.listCount_other": "{count} despliegues",
  "deploys.listCountLoaded_one": "{count} despliegue cargado",
  "deploys.listCountLoaded_many": "{count} de despliegues cargados",
  "deploys.listCountLoaded_other": "{count} despliegues cargados",
  "deploys.listLoadMore": "Cargar más",
  "deploys.listLoadMoreError":
    "No se pudieron cargar los despliegues anteriores.",
  "deploys.logRangeLabel": "Intervalo de tiempo",
  "deploys.logRangeDeploy": "Ventana del despliegue",
  "deploys.logRangeLast15m": "Últimos 15 minutos",
  "deploys.logRangeLast1h": "Última hora",
  "deploys.logRangeLast6h": "Últimas 6 horas",
  "deploys.logRangeLast24h": "Últimas 24 horas",
  "deploys.logRangeLast7d": "Últimos 7 días",
  "deploys.logWrap": "Ajustar líneas",
  "deploys.logTimestamps": "Mostrar marcas de tiempo",
  "deploys.reason.http_port_waiting":
    "Esperando a que el contenedor se inicie antes de detectar su puerto HTTP",
  "deploys.reason.http_port_detecting":
    "Detectando el puerto HTTP del contenedor",
  "deploys.reason.http_port_limit":
    "El puerto HTTP detectado supera el límite de 75 puertos del servicio; define PORT explícitamente",
  "deploys.reason.http_port_detected":
    "Se detectó HTTP en el puerto {port}; se está sirviendo",
  "deploys.reason.http_port_not_answering":
    "El puerto {port} aceptó una conexión pero aún no ha respondido por HTTP; se sigue explorando mientras el contenedor se inicia",
  "deploys.reason.http_port_none_yet":
    "Ningún puerto responde aún por HTTP; se sigue explorando mientras el contenedor se inicia",
  "deploys.reason.http_port_fallback":
    "Ningún puerto respondió por HTTP; se usa el puerto alternativo {port}. Define PORT con el listener HTTP si se enlaza en otro puerto",
  "deploys.reason.http_port_localhost_only":
    "No se detectó ningún puerto abierto en 0.0.0.0, pero hay puertos abiertos en localhost ({ports}); enlaza el servidor al host 0.0.0.0. Se sigue explorando mientras el contenedor se inicia",
  "deploys.reason.http_port_none_http":
    "Hay puertos abiertos en 0.0.0.0 ({ports}), pero ninguno responde aún por HTTP; se sigue explorando mientras el contenedor se inicia. Si el servicio no necesita recibir tráfico HTTP público, crea un Private Service en su lugar",
  "deploys.reason.image_not_found":
    "La imagen {image} no se encontró en su registro: el repositorio o la etiqueta no existe. Comprueba la URL y la etiqueta de la imagen, o despliega un digest que exista",
  "deploys.reason.image_credential_refused":
    "{host} rechazó la credencial de registro de este servicio para la imagen {image} (HTTP {status}). Comprueba el nombre de usuario y el token de la credencial, o quita la credencial de este servicio para descargar una imagen pública de forma anónima",
  "deploys.reason.image_access_refused":
    "El registro rechazó el acceso a la imagen {image}. Si la imagen es privada, añade una credencial de registro para {host} a este servicio",
  "deploys.reason.image_source_credential_refused":
    "{host} rechazó la credencial de registro de la fuente de compilación de este servicio para la imagen {image} (HTTP {status}). Comprueba el nombre de usuario y el token de la credencial, o quita la credencial de la fuente de compilación para descargar una imagen pública de forma anónima",
  "deploys.reason.image_source_access_refused":
    "El registro rechazó el acceso a la imagen {image}. Si la imagen es privada, añade una credencial de registro para {host} a la fuente de compilación de este servicio",
  "deploys.reason.image_read_refused":
    "El registro rechazó leer la imagen {image} (HTTP {status}). Comprueba la URL y la etiqueta de la imagen",
  "deploys.reason.image_registry_unreachable":
    "El registro {host} no respondió a la lectura de la imagen {image} durante {minutes} minutos. Espera y vuelve a desplegar, o consulta la página de estado del proveedor del registro",
  "deploys.reason.image_registry_unavailable":
    "El registro {host} no está disponible y no pudo servir la imagen {image}. Espera y vuelve a desplegar, o consulta la página de estado del proveedor del registro",
  "deploys.reason.image_registry_rate_limited":
    "El registro {host} limitó la descarga de la imagen {image} por su límite de solicitudes (HTTP 429). Espera a que se restablezca el límite, usa una credencial de registro de una cuenta con un límite más alto o replica la imagen en otro registro",
  "deploys.reason.image_pull_internal_retrying":
    "No se pudo descargar la imagen {image} debido a un error interno del sistema, no a un problema con tu código o configuración. La descarga se reintenta",
  "deploys.reason.image_pull_internal_failed":
    "No se pudo descargar la imagen {image} debido a un error interno del sistema, no a un problema con tu código o configuración. Vuelve a desplegar para reintentarlo",
  "deploys.reason.image_too_large":
    "La imagen {image} ocupa {size} GB comprimida, por encima del límite de 10 GB para el tamaño comprimido de una imagen. Reduce el tamaño de la imagen, por ejemplo con una compilación multietapa o una imagen base más pequeña, y vuelve a desplegar",
  "deploys.reason.image_platform_unsupported":
    "La imagen {image} no está compilada para {platform}, la plataforma en la que se ejecutan los servicios. Compílala para esa plataforma, por ejemplo con docker build --platform {platform}, súbela y vuelve a desplegar",
  "deploys.reason.image_unreadable":
    "No se pudo leer la imagen {image}: {cause}. Comprueba la imagen y su registro, vuelve a subir la imagen si está dañada y vuelve a desplegar",
  "deploys.reason.image_user_unknown":
    "La imagen {image} configura el usuario {user}, que no se pudo encontrar en /etc/passwd ni en /etc/group de la imagen. Define USER como un uid:gid numérico o un usuario definido en la imagen, y vuelve a desplegar",
  "deploys.reason.image_unavailable_serving":
    "{cause}. Las instancias en ejecución no se ven afectadas, pero cualquier acción que vuelva a descargar la imagen, como un reinicio o un escalado, fallará hasta que la imagen vuelva a estar accesible",
  "deploys.reason.build_timed_out":
    "El build no terminó dentro de su ventana de tiempo; revisa los logs de build",
  "deploys.reason.build_out_of_memory":
    "Se agotó la memoria (más de {memory} en uso) al compilar tu código. Reduce la memoria que usa tu compilación: saca de ella el trabajo que no necesita, como la comprobación de tipos, o limita el heap de una compilación de Node.js con NODE_OPTIONS=--max-old-space-size",
  "deploys.reason.pre_deploy_timed_out":
    "El comando previo al despliegue no terminó dentro de su ventana de tiempo; revisa los logs de pre-despliegue",
  "deploys.reason.health_timed_out":
    "El despliegue no pasó a estado saludable dentro de la ventana de la comprobación de estado; revisa los logs del servicio",
  "deploys.reason.startup_out_of_memory":
    "La instancia se quedó sin memoria durante el arranque (límite de {memory} en su plan de cómputo; código de salida {code}): reduce el uso de memoria o elige un plan de cómputo mayor",
  "deploys.reason.startup_crash_restarting":
    "El contenedor terminó poco después de arrancar y se está reiniciando repetidamente (último código de salida {code}): revisa los logs del servicio para ver la salida del fallo.{hint}",
  "deploys.reason.startup_crash_stopped":
    "El contenedor terminó poco después de arrancar y su instancia se detuvo (último código de salida {code}): revisa los logs del servicio para ver la salida del fallo.{hint}",
  "deploys.reason.startup_early_exit_restarting":
    "El contenedor terminó poco después de arrancar y se está reiniciando repetidamente (último código de salida 0): el proceso terminó «correctamente», pero antes de tiempo. Un servicio se ejecuta de forma continua y no debe terminar hasta recibir SIGTERM; usa un Cron Job para una tarea que termina cuando completa su trabajo. Revisa los logs del servicio para ver por qué terminó.{hint}",
  "deploys.reason.startup_early_exit_stopped":
    "El contenedor terminó poco después de arrancar y su instancia se detuvo (último código de salida 0): el proceso terminó «correctamente», pero antes de tiempo. Un servicio se ejecuta de forma continua y no debe terminar hasta recibir SIGTERM; usa un Cron Job para una tarea que termina cuando completa su trabajo. Revisa los logs del servicio para ver por qué terminó.{hint}",
  "deploys.reason.start_program_missing":
    "El contenedor no pudo iniciarse: el programa de inicio «{program}» no existe en esta imagen. El programa nunca se ejecutó, por lo que no hay salida de la aplicación en los logs. Revisa el comando de Docker y el entrypoint de la imagen.",
  "deploys.reason.start_program_not_executable":
    "El contenedor no pudo iniciarse: el programa de inicio «{program}» no es ejecutable en esta imagen. El programa nunca se ejecutó, por lo que no hay salida de la aplicación en los logs. Revisa el comando de Docker y el entrypoint de la imagen.",
  "deploys.reason.start_program_not_executed":
    "El contenedor no pudo iniciarse: el entorno de ejecución de contenedores no pudo ejecutar el programa de inicio «{program}». El programa nunca se ejecutó, por lo que no hay salida de la aplicación en los logs. Revisa el comando de Docker y el entrypoint de la imagen.",
  "deploys.reason.start_shell_missing":
    "El contenedor no pudo iniciarse: el programa de inicio «{program}» no existe en esta imagen. El programa nunca se ejecutó, por lo que no hay salida de la aplicación en los logs. Un comando de Docker se ejecuta mediante {program} -c: borra el comando de Docker para usar el programa predeterminado de la imagen, o usa una imagen que incluya {program}.",
  "deploys.reason.start_shell_not_executable":
    "El contenedor no pudo iniciarse: el programa de inicio «{program}» no es ejecutable en esta imagen. El programa nunca se ejecutó, por lo que no hay salida de la aplicación en los logs. Un comando de Docker se ejecuta mediante {program} -c: borra el comando de Docker para usar el programa predeterminado de la imagen, o usa una imagen que incluya {program}.",
  "deploys.reason.start_shell_not_executed":
    "El contenedor no pudo iniciarse: el entorno de ejecución de contenedores no pudo ejecutar el programa de inicio «{program}». El programa nunca se ejecutó, por lo que no hay salida de la aplicación en los logs. Un comando de Docker se ejecuta mediante {program} -c: borra el comando de Docker para usar el programa predeterminado de la imagen, o usa una imagen que incluya {program}.",
  "deploys.reason.start_environment_too_large":
    "El contenedor no pudo iniciarse: el entorno es demasiado grande para iniciar «{program}»: una variable puede tener como máximo 128 KiB y todo el entorno, unos 2 MiB. El programa nunca se ejecutó, por lo que no hay salida de la aplicación en los logs. Mueve los valores grandes a archivos secretos o desvincula un grupo de entorno.",
  "deploys.reason.start_could_not_launch":
    "El contenedor no pudo iniciarse: el entorno de ejecución de contenedores no pudo lanzar el programa de inicio. El programa nunca se ejecutó, por lo que no hay salida de la aplicación en los logs. Revisa el comando de Docker y el entrypoint de la imagen.",
  "deploys.reason.probe_http_waiting":
    "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: GET {path} en el puerto {port}. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
  "deploys.reason.probe_http_waiting_restarted":
    "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: GET {path} en el puerto {port}. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
  "deploys.reason.probe_http_failed":
    "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: GET {path} en el puerto {port}. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
  "deploys.reason.probe_http_failed_restarted":
    "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: GET {path} en el puerto {port}. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
  "deploys.reason.probe_tcp_waiting":
    "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: una conexión TCP al puerto {port}. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en ese puerto.{hint}",
  "deploys.reason.probe_tcp_waiting_restarted":
    "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: una conexión TCP al puerto {port}. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en ese puerto.{hint}",
  "deploys.reason.probe_tcp_failed":
    "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: una conexión TCP al puerto {port}. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en ese puerto.{hint}",
  "deploys.reason.probe_tcp_failed_restarted":
    "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: una conexión TCP al puerto {port}. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en ese puerto.{hint}",
  "deploys.reason.rollout_deadline_exceeded":
    "El despliegue no pasó a estado saludable dentro del plazo de progreso",
  "deploys.reason.pre_deploy_window_exceeded":
    "El comando previo al despliegue no terminó dentro de su ventana de {minutes} minutos; revisa los logs de pre-despliegue",
  "deploys.reason.pre_deploy_out_of_memory":
    "El comando previo al despliegue se quedó sin memoria (código de salida {code}); revisa los logs de pre-despliegue",
  "deploys.reason.pre_deploy_exited":
    "El comando previo al despliegue terminó con el código {code}; revisa los logs de pre-despliegue",
  "deploys.reason.pre_deploy_failed":
    "El comando previo al despliegue falló; revisa los logs de pre-despliegue",
  "deploys.reason.pre_deploy_could_not_launch":
    "El comando previo al despliegue no pudo iniciarse: el entorno de ejecución de contenedores no pudo lanzar su programa; el programa nunca se ejecutó, por lo que no hay logs de pre-despliegue",
  "deploys.reason.pre_deploy_program_missing":
    "El comando previo al despliegue no pudo iniciarse: el programa «{program}» no existe en esta imagen; el programa nunca se ejecutó, por lo que no hay logs de pre-despliegue",
  "deploys.reason.pre_deploy_program_not_executable":
    "El comando previo al despliegue no pudo iniciarse: el programa «{program}» no es ejecutable en esta imagen; el programa nunca se ejecutó, por lo que no hay logs de pre-despliegue",
  "deploys.reason.pre_deploy_program_not_executed":
    "El comando previo al despliegue no pudo iniciarse: el entorno de ejecución de contenedores no pudo ejecutar «{program}»; el programa nunca se ejecutó, por lo que no hay logs de pre-despliegue",
  "deploys.reason.build_never_started": "El build nunca se inició: {cause}",
  "deploys.reason.build_abandoned":
    "El build no terminó dentro de su ventana de tiempo y no se pudo leer el registro App de este servicio para explicar el motivo",
  "deploys.reason.deploy_abandoned":
    "El despliegue no terminó dentro de su ventana de tiempo y no se pudo leer el registro App de este servicio para explicar el motivo",
  "deploys.reason.platform_error":
    "bex no pudo aplicar esta versión debido a un error de la plataforma, no a un problema con tu código o configuración. {support} con la referencia {ref}",
  "deploys.reason.canceled_suspended":
    "Cancelado cuando se suspendió el servicio",
  "deploys.reason.superseded_by_newer_release":
    "Reemplazado por una versión más reciente",
  "deploys.reason.superseded_by": "Reemplazado por {deploy}",
  "deploys.reason.canceled_by_restart":
    "Cancelado por el reinicio {deploy}, que mantuvo la versión en ejecución: lo que este despliegue estaba aplicando no se desplegó",
  "deploys.reason.canceled_along_with": "Cancelado junto con {deploy}",
  "deploys.reason.canceled_along_with_newer":
    "Cancelado junto con un despliegue más reciente",
  "deploys.reason.restart_service_gone": "El servicio ya no existe",
  "deploys.reason.restart_wait_timed_out":
    "El despliegue que este reinicio esperaba no terminó dentro de {wait}",
  "deploys.reason.deploy_wait_timed_out":
    "El despliegue que este esperaba no terminó en {wait}",
  "deploys.reason.probe_other_waiting":
    "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: la comprobación de estado configurada. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
  "deploys.reason.probe_other_waiting_restarted":
    "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: la comprobación de estado configurada. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
  "deploys.reason.probe_other_failed":
    "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: la comprobación de estado configurada. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
  "deploys.reason.probe_other_failed_restarted":
    "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: la comprobación de estado configurada. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. Comprueba que la ruta devuelva un estado 2xx o 3xx en el puerto propio del servicio.{hint}",
  "deploys.reason.probe_open_port_waiting":
    "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: una conexión TCP a cualquier puerto abierto de la instancia. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en al menos un puerto.{hint}",
  "deploys.reason.probe_open_port_waiting_restarted":
    "El contenedor está en ejecución pero su comprobación de estado {kind} no ha tenido éxito, por lo que el despliegue está esperando: una conexión TCP a cualquier puerto abierto de la instancia. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en al menos un puerto.{hint}",
  "deploys.reason.probe_open_port_failed":
    "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: una conexión TCP a cualquier puerto abierto de la instancia. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en al menos un puerto.{hint}",
  "deploys.reason.probe_open_port_failed_restarted":
    "El contenedor está en ejecución pero su comprobación de estado {kind} nunca tuvo éxito dentro de la ventana del despliegue, por lo que este falló: una conexión TCP a cualquier puerto abierto de la instancia. La comprobación de liveness ya ha reiniciado el contenedor {restarts} vez/veces, por lo que la comprobación está fallando y no es simplemente lenta. No hay ninguna Health Check Path definida, así que la comprobación es una conexión TCP, que solo verifica si el proceso está escuchando en al menos un puerto.{hint}",
  "deploys.reason.hint_image_default_port":
    " Nada aceptó una conexión TCP en el puerto {port}, el predeterminado porque la imagen no declara puertos TCP. El servidor debe enlazarse al host 0.0.0.0 en el puerto indicado en PORT ({port}).",
  "deploys.reason.hint_image_declared_ports":
    " Nada aceptó una conexión TCP en el puerto {port}, el puerto principal elegido entre los puertos TCP declarados por la imagen ({ports}). Enlaza el servidor a 0.0.0.0 en uno de esos puertos o define la variable de entorno PORT con el puerto en el que escucha.",
  "deploys.reason.hint_web_image_declared_ports":
    " Nada aceptó una conexión TCP en el puerto {port}, el puerto principal elegido entre los puertos TCP declarados por la imagen ({ports}). El servidor debe enlazarse al host 0.0.0.0 en el puerto indicado en PORT ({env}) o en uno de los puertos declarados por la imagen.",
  "deploys.reason.hint_env_port_only":
    " Nada aceptó una conexión TCP en el puerto {port}, definido por la variable de entorno PORT del servicio; la imagen no declara ningún otro puerto TCP. Enlaza el servidor a 0.0.0.0 en el puerto {port} o define la variable de entorno PORT con el puerto en el que escucha.",
  "deploys.reason.hint_env_port_closed":
    " Nada aceptó una conexión TCP en el puerto {port}, definido por la variable de entorno PORT del servicio. Enlaza el servidor a 0.0.0.0 en el puerto {port} o cambia la variable de entorno PORT por el puerto en el que escucha.",
  "deploys.reason.hint_last_result": " Último resultado: {result}.",
  "deploys.reason.hint_configured_port_only":
    " Nada aceptó una conexión TCP en el puerto {port}, definido por el puerto configurado del servicio; la imagen no declara ningún otro puerto TCP. Enlaza el servidor a 0.0.0.0 en el puerto {port} o define la variable de entorno PORT con el puerto en el que escucha.",
  "deploys.reason.hint_env_port_declared":
    " Nada aceptó una conexión TCP en el puerto {port}, definido por la variable de entorno PORT del servicio; la imagen declara puertos TCP ({ports}). Cambia la variable de entorno PORT por el puerto en el que escucha o elimínala para usar el puerto de la imagen.",
  "deploys.reason.hint_configured_port_declared":
    " Nada aceptó una conexión TCP en el puerto {port}, definido por el puerto configurado del servicio; la imagen declara puertos TCP ({ports}). Define la variable de entorno PORT con el puerto en el que escucha.",
  "deploys.reason.hint_background_worker":
    " Si el servicio no necesita recibir tráfico en ningún puerto, crea un Background Worker en su lugar.",
  "deploys.reason.hint_no_http_discovered":
    " Ningún puerto respondió por HTTP durante la detección al iniciar.",
  "deploys.reason.hint_listening":
    " El proceso está escuchando en el puerto {port}.",
  "deploys.reason.hint_listening_adopted":
    " El proceso está escuchando en el puerto {port}, que el servicio usa ahora.",
  "deploys.reason.hint_listening_ports":
    " El proceso está escuchando en los puertos {ports}, no en el puerto {port}; define la variable de entorno PORT con el que sirve HTTP.",
  "deploys.reason.hint_listening_primary":
    " El proceso está escuchando en el puerto {port}, que el servicio usa ahora como su puerto principal.",
  "deploys.reason.hint_no_open_port":
    " No se detectó ningún puerto abierto en la instancia: el servidor debe enlazarse al host 0.0.0.0 en el puerto indicado en PORT ({port}).",
  "deploys.reason.hint_no_open_port_before":
    " No se detectó ningún puerto abierto en la instancia: el servidor debe enlazarse al host 0.0.0.0 en el puerto indicado en PORT ({port}); antes escuchaba en el puerto {previous}.",
  "deploys.reason.hint_no_open_service_port":
    " No se detectó ningún puerto abierto en la instancia: el servidor debe enlazarse al host 0.0.0.0 en el puerto del servicio ({port}).",
  "deploys.reason.hint_no_open_port_localhost":
    " No se detectó ningún puerto abierto en 0.0.0.0, pero hay puertos abiertos en localhost ({ports}): el servidor debe enlazarse al host 0.0.0.0 en el puerto indicado en PORT ({port}).",
  "deploys.reason.hint_no_open_http_port":
    " Hay puertos abiertos en 0.0.0.0 ({ports}), pero ninguno responde por HTTP: el servidor debe servir HTTP en el puerto indicado en PORT ({port}). Si el servicio no necesita recibir tráfico HTTP público, crea un Private Service en su lugar.",
  "deploys.reason.hint_reserved_port":
    " El proceso sirve HTTP en el puerto {reserved}, que está reservado: enlaza el servidor a 0.0.0.0 en el puerto indicado en PORT ({port}). Los puertos reservados son 18012, 18013 y 19099.",
  "deploys.reason.hint_crash_port_bind":
    " Si el fallo se debe al enlace del puerto: el proceso debe escuchar en $PORT ({port}).",
  "deploys.reason.hint_early_exit_port":
    " El servidor debe seguir escuchando en $PORT ({port}) hasta recibir SIGTERM.",
  "deploys.reason.queued_build_limit":
    "El {noun} tiene {active}/{limit} builds simultáneos activos; esperando un hueco",
  "deploys.reason.queued_cluster_full":
    "La capacidad de build del clúster está llena; esperando un hueco",
  "deploys.reason.queued_slot_taken":
    "Un envío simultáneo ocupó el último hueco de build; esperando un hueco",
  "deploys.reason.queued_database":
    "Esperando a que la base de datos vinculada {database} esté disponible antes de compilar",
  "deploys.reason.queued_key_value":
    "Esperando a que el Key Value vinculado {keyvalue} esté disponible antes de compilar",
  "deploys.reason.queued_service":
    "Esperando a que el servicio vinculado {service} esté activo antes de compilar",
  "deploys.reason.queued_datastore":
    "Esperando los detalles de conexión de un almacén de datos vinculado antes de compilar",
  "deploys.reason.waiting_database":
    "Esperando a que la base de datos vinculada {database} esté disponible",
  "deploys.reason.waiting_key_value":
    "Esperando a que el Key Value vinculado {keyvalue} esté disponible",
  "deploys.reason.waiting_service":
    "Esperando a que el servicio vinculado {service} esté activo",
  "deploys.reason.queued_build_credential":
    "Esperando a que el registro acepte la credencial de build de esta app",
  "deploys.reason.queued_pull_credential":
    "Esperando a que el registro acepte la credencial de descarga de esta app",
  "deploys.reason.queued_capacity": "Esperando capacidad de build: {detail}",
  "deploys.reason.queued_capacity_pod":
    "Esperando capacidad de build: trabajo de build enviado; esperando a que se cree su pod de build",
  "deploys.reason.queued_capacity_no_node":
    "Esperando capacidad de build: ningún nodo de build tiene espacio todavía",
  "deploys.reason.queued_capacity_short":
    "Esperando capacidad de build: ningún nodo de build tiene espacio todavía (no hay suficiente {resources} libre)",
  "deploys.reasonParam.kind.startup": "de inicio",
  "deploys.reasonParam.kind.readiness": "de preparación",
  "deploys.reasonParam.noun.workspace": "espacio de trabajo",
  "deploys.reasonWait.duration": "{units}",
  "deploys.reasonWait.hours": "{hours} h",
  "deploys.reasonWait.minutes": "{minutes} min",
  "deploys.reasonWait.seconds": "{seconds} s",
  "deploys.factBuild": "Compilación",
  "deploys.factBuildSource": "Origen de build",
  "deploys.buildIdLabel": "ID de la compilación",
  "deploys.buildIdCopied": "ID de la compilación copiado",
  "deploys.buildIdCopyFailed": "No se pudo copiar el ID de la compilación",
  "deploys.buildSourceIdLabel": "ID del origen de build",
  "deploys.buildSourceIdCopyFailed":
    "No se pudo copiar el ID del origen de build",
  "deploys.noticesTitle": "Avisos",
  "deploys.noticeTroubleshoot":
    "Consulta nuestra {link} para ver formas habituales de resolver problemas con tu despliegue.",
  "deploys.noticeTroubleshootLink": "documentación",
  "deploys.noticeRebuildSource":
    "El build de este despliegue viene del origen de build {source}.",
  "deploys.noticeRebuildBody":
    "Recompila el último commit y despliégalo en este servicio y en los demás servicios vinculados.",
  "deploys.noticeBuildCacheCleared": "Caché de build borrada",
  "deploys.noticeFreePlan": "Cambiado a un plan de cómputo gratuito",
  "deploys.noticeMaintenance":
    "bex realiza periódicamente mantenimientos sin tiempo de inactividad para garantizar la fiabilidad de la plataforma.",
  "deploys.noticeRolledBackTo": "Revertido a {deploy}",
  "deploys.noticeBuildGone":
    "La reversión no está disponible porque este build ya no existe.",
  "deploys.noticeSettingsGone":
    "La reversión no está disponible porque las variables de entorno, los archivos secretos y los comandos de este despliegue ya no están almacenados.",
  "deploys.noticeSyncedFrom": "Sincronizado desde {blueprint}",
  "deploys.noticeCanceledByYou": "Cancelado por ti",
  "deploys.noticeCanceledByYouViaApi": "Cancelado por ti mediante la API",
  "deploys.noticeCanceledBy": "Cancelado por {user}",
  "deploys.noticeCanceledByViaApi": "Cancelado por {user} mediante la API",
  "deploys.noticeInProgress": "{deploy} está en curso",
  "deploys.noticeAnotherDeploy": "Otro despliegue",
  "deploys.noticeCancelPolicy":
    "Para evitar cancelar despliegues activos cuando se inician otros nuevos, ajusta tu {policy}",
  "deploys.noticeQueuePolicy":
    "Para evitar que los despliegues queden en cola, ajusta tu {policy}",
  "deploys.noticePolicyLink": "política de despliegues superpuestos.",
  "deploys.noticeHealthWaiting":
    "Esperando a que la {link} interna devuelva un código de respuesta correcto",
  "deploys.noticeHealthWaitingAt":
    "Esperando a que la {link} interna devuelva un código de respuesta correcto en: {address}",
  "deploys.noticeHealthTimedOut":
    "Se agotó el tiempo esperando a que la {link} interna devolviera un código de respuesta correcto",
  "deploys.noticeHealthTimedOutAt":
    "Se agotó el tiempo esperando a que la {link} interna devolviera un código de respuesta correcto en: {address}",
  "deploys.noticeHealthLink": "comprobación de estado",
  "deploys.reservedPortWarning":
    "Parece que tu servicio podría estar escuchando en el puerto {port}, que es un puerto reservado para {link} Configura tu servicio para que escuche en un puerto que no esté entre nuestros puertos reservados: {ports}.",
  "deploys.reservedPortWarningLink": "planes de cómputo gratuitos.",
  "deploys.rollbackTitle": "Confirmar reversión",
  "deploys.rollbackLead":
    "Al revertir se deshacen ciertos cambios de configuración.",
  "deploys.rollbackLearnMore": "Más información.",
  "deploys.rollbackLoading": "Cargando los cambios de configuración",
  "deploys.rollbackUnavailable":
    "No se pudo cargar la configuración del despliegue activo actual. Revertir a este despliegue podría causar cambios de configuración inesperados.",
  "deploys.rollbackNoChanges":
    "No hay cambios de configuración desde este despliegue.",
  "deploys.rollbackRowStartCommand": "Comando de inicio",
  "deploys.rollbackRowPreDeployCommand": "Comando previo al despliegue",
  "deploys.rollbackRowDockerCommand": "Comando de Docker",
  "deploys.rollbackRowHealthCheckPath": "Ruta de comprobación de estado",
  "deploys.rollbackRowInstances": "Instancias",
  "deploys.rollbackRowEnvVars": "Variables de entorno",
  "deploys.rollbackRowEnvGroup": "Grupo de entorno",
  "deploys.rollbackRowSecretFiles": "Archivos secretos",
  "deploys.rollbackRowPlan": "Plan",
  "deploys.rollbackNone": "ninguno",
  "deploys.rollbackChange": "Cambio de configuración",
  "deploys.rollbackRemoved": "Eliminado",
  "deploys.rollbackAdded": "Añadido",
  "deploys.rollbackEnvKey": "Clave",
  "deploys.rollbackEnvValue": "Valor",
  "deploys.rollbackSecretFileAdded":
    "El archivo secreto {name} se añadió después de este despliegue. La reversión lo ignorará.",
  "deploys.rollbackSecretFileDeleted":
    "El archivo secreto {name} se eliminó después de este despliegue. La reversión restaurará el archivo.",
  "deploys.rollbackSecretFileChanged":
    "El archivo secreto {name} se modificó después de este despliegue. La reversión restaurará el contenido original.",
  "deploys.rollbackGroupUnlink":
    "La reversión desvinculará el grupo de entorno {name}, que se vinculó al servicio después de este despliegue.",
  "deploys.rollbackGroupLink":
    "La reversión vinculará el grupo de entorno {name}, que se desvinculó del servicio después de este despliegue.",
  "deploys.rollbackGroupDeleted_one":
    "Este despliegue estaba vinculado a {n} grupo de entorno que se ha eliminado desde entonces. No se puede restaurar.",
  "deploys.rollbackGroupDeleted_many":
    "Este despliegue estaba vinculado a {n} de grupos de entorno que se han eliminado desde entonces. No se pueden restaurar.",
  "deploys.rollbackGroupDeleted_other":
    "Este despliegue estaba vinculado a {n} grupos de entorno que se han eliminado desde entonces. No se pueden restaurar.",
  "deploys.rollbackGroupCurrentValues":
    "La reversión usará las claves y los valores actuales de los grupos de entorno vinculados a este despliegue.",
  "deploys.rollbackStaticGroupNotUse":
    "La reversión no usará el grupo de entorno {name}, que se vinculó al sitio después de esta compilación.",
  "deploys.rollbackStaticGroupUse":
    "La reversión usará el grupo de entorno {name}, que se desvinculó del sitio después de esta compilación.",
  "deploys.rollbackStaticGroupDeleted_one":
    "Esta compilación usó {n} grupo de entorno que se ha eliminado desde entonces. La reversión usará sus valores originales.",
  "deploys.rollbackStaticGroupDeleted_many":
    "Esta compilación usó {n} de grupos de entorno que se han eliminado desde entonces. La reversión usará sus valores originales.",
  "deploys.rollbackStaticGroupDeleted_other":
    "Esta compilación usó {n} grupos de entorno que se han eliminado desde entonces. La reversión usará sus valores originales.",
  "deploys.rollbackStaticGroupOriginalValues":
    "La reversión usará los valores originales de los grupos de entorno que usó esta compilación.",
  "deploys.rollbackPlanWarning":
    "Tu plan actual tiene asignaciones de CPU y memoria menores que el plan que usó originalmente este despliegue. Es posible que tengas que cambiar a otro plan para que la reversión tenga éxito.",
  "deploys.rollbackStaticNotice": "Los cambios en {what} no se revertirán.",
  "deploys.rollbackStaticNoticeWhat":
    "redirecciones, reescrituras y encabezados",
  "deploys.rollbackAutoDeployTitle": "Despliegue automático",
  "deploys.rollbackAutoDeployBody":
    "Se desactivará en este servicio para evitar despliegues accidentales.",
  "deploys.rollbackConfirm": "Revertir a este despliegue",
  "deploys.rollbackCancel": "Cancelar",
  "deploys.rollbackErrorTitle": "Error:",
};

export default esDeploys;
