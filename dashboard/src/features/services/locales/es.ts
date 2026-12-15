import type { TranslationEntry } from "@/i18n";

const esServices: Record<string, TranslationEntry> = {
  "services.protectedConfirmationTitle": {
    message: "Confirmación de entorno protegido",
    description: "Title of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationBody": {
    message:
      "“{name}” pertenece a un entorno protegido. Introduce el comando sudo exacto devuelto por bex-api para continuar.",
    description: "Body of a protected-service destructive-action retry dialog",
  },
  "services.protectedConfirmationPrompt": {
    message: "Escribe {phrase} a continuación para confirmar.",
    description:
      "Body prompt naming the exact protected-action confirmation phrase (rendered bold by SudoCommandField)",
  },
  "services.connect": {
    message: "Conectar",
    description: "Open the service connection menu",
  },
  "services.connectSSH": {
    message: "SSH",
    description: "SSH section label in the service connection menu",
  },
  "services.openBrowserTerminal": {
    message: "Abrir un terminal en el navegador",
    description:
      "RequiresSshKey gate — zero-setup second door to the Web Shell (no SSH key)",
  },
  "services.connectInternal": {
    message: "Interna",
    description:
      "Internal-address section label in the service connection menu (Render's Connect → Internal tab)",
  },
  "services.connectInternalLead": {
    message:
      "Todos tus servicios de bex en este espacio de trabajo pueden comunicarse internamente a través de su red privada, salvo que un entorno bloquee el tráfico que cruza su límite.",
    description:
      "Connect menu's Internal section, under its title: Render's line on its Connect → Internal tab, with bex's network scope in place of Render's 'in the same region'. The private network is one per workspace, and an environment that blocks traffic across its boundary is its own (ADR128 D5, w10/064)",
  },
  "services.connectInternalFreeNote": {
    message:
      "Los Web Services gratuitos no pueden recibir tráfico de red privada. Mejora tu plan para usar la dirección interna.",
    description:
      "Connect → Internal note for a free public web service: Render's Free plan does not support receiving private network traffic, so a sibling's internal call never reaches it (w8/m130)",
  },
  "services.headerServiceAddress": {
    message: "Dirección del servicio",
    description:
      "Label before a private service's internal address in the detail header (Render's private-service wording)",
  },
  "services.openPorts": {
    message: "Puertos abiertos",
    description:
      "Label before the TCP ports a private service's hostname serves, beside its Service Address and in Connect → Internal (Render's serviceDetails.openPorts, w6/m148)",
  },
  "services.openPortsPrimary": {
    message: "principal",
    description:
      "Marker on the open port that is the service's primary port — the <slug>:<port> suffix of its Service Address (w6/m148)",
  },
  "services.internalCopy": {
    message: "Copiar dirección interna",
    description: "Copy service internal address button",
  },
  "services.internalCopied": {
    message: "Dirección interna copiada",
    description: "Successful internal address copy",
  },
  "services.internalCopyError": {
    message: "No se pudo copiar la dirección interna",
    description: "Failed internal address copy",
  },
  "services.sshCopy": {
    message: "Copiar comando SSH",
    description: "Copy service SSH command button",
  },
  "services.sshCopied": {
    message: "Comando SSH copiado",
    description: "Successful SSH command copy",
  },
  "services.sshCopyError": {
    message: "No se pudo copiar el comando SSH",
    description: "Failed SSH command copy",
  },
  "services.sshUnavailable": {
    message: "SSH no está disponible",
    description: "Service header state when no SSH address is advertised",
  },
  "services.sshUnavailableHint": {
    message:
      "SSH requiere un Web Service, Private Service o Background Worker de pago en ejecución y un gateway activo.",
    description: "Explanation for a service without an SSH address",
  },
  "services.sshUnavailableSuspended": {
    message:
      "Este servicio está suspendido. Reanúdalo para conectarte por SSH.",
    description: "Why SSH is unavailable on a suspended service (w4/143)",
  },
  "services.sshUnavailableSuspendedFree": {
    message:
      "Este servicio está suspendido y SSH necesita un plan de cómputo de pago. Reanudarlo restablece el tráfico; los servicios gratuitos siguen sin incluir acceso a shell.",
    description:
      "Why SSH is unavailable on a suspended Free service: both blockers, without implying a resume grants SSH (w4/m183)",
  },
  "services.sshUnavailableFree": {
    message:
      "SSH necesita un plan de cómputo de pago. Los servicios gratuitos no incluyen acceso a shell.",
    description: "Why SSH is unavailable on a Free-plan service (w4/143)",
  },
  "services.sshRemedyResume": {
    message: "Reanudar servicio",
    description:
      "Link from an SSH-unavailable state to the service's suspend/resume setting (w4/143)",
  },
  "services.sshRemedyChangePlan": {
    message: "Cambiar plan de cómputo",
    description:
      "Link from an SSH-unavailable state on a Free service to its compute-plan page (w4/143)",
  },
  "services.shellDescription": {
    message:
      "Abre un shell en una instancia en ejecución del servicio desde tu terminal.",
    description: "Running-instance SSH connection page description",
  },
  "services.upgradeShellTitle": {
    message: "Habilitar acceso a shell",
    description:
      "Title of the upgrade dialog a Free service's Shell tab opens (Render's \"Enable Shell Access\", w1/m693)",
  },
  "services.upgradeDiskTitle": {
    message: "Habilitar acceso a disco",
    description:
      "Title of the upgrade dialog a Free service's Disk tab opens (Render's \"Enable Disk Access\", w1/m693)",
  },
  "services.upgradeDescription": {
    message: "Mejora tu instancia y saca más partido a bex.",
    description:
      "Description under the upgrade dialog's title on a Free service's Shell and Disk tabs (Render's words with bex's name, w1/m693)",
  },
  "services.upgradeShellUnsupported": {
    message: "La shell no está disponible en los planes de cómputo gratuitos.",
    description:
      "Why a Free service has no Shell, the first sentence of the Shell's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeDiskUnsupported": {
    message:
      "Los discos no están disponibles en los planes de cómputo gratuitos.",
    description:
      "Why a Free service has no disk, the first sentence of the Disk tab's upgrade dialog (Render's words, w1/m693); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeBody": {
    message: "{unsupported} Pasar al plan de cómputo {plan} también incluye:",
    description:
      "The upgrade dialog's sentence above its list (Render's words, w1/m693): {unsupported} is services.upgradeShellUnsupported or services.upgradeDiskUnsupported, {plan} is the plan's name, Starter, in bold",
  },
  "services.upgradeIncludesZeroDowntime": {
    message: "Sin tiempo de inactividad",
    description:
      'List line in the upgrade dialog: a Starter service never spins down (Render\'s "Zero downtime", w1/m693)',
  },
  "services.upgradeIncludesShell": {
    message: "Shell web y acceso SSH",
    description:
      'List line in the upgrade dialog: Starter has the Shell and SSH (Render\'s "Web shell and SSH access", w1/m693)',
  },
  "services.upgradeIncludesDisks": {
    message: "Discos persistentes",
    description:
      'List line in the upgrade dialog: Starter can attach a persistent disk (Render\'s "Persistent Disks", w1/m693)',
  },
  "services.upgradeIncludesScaling": {
    message: "Escalado",
    description:
      'List line in the upgrade dialog: Starter scales past one instance (Render\'s "Scaling", w1/m693)',
  },
  "services.upgradeReview": {
    message: "Ver opciones de mejora",
    description:
      "The upgrade dialog's primary button, which opens the service's Compute page (Render's words, w1/m693)",
  },
  "services.upgradeBadgeNotice": {
    message: "{link} para usar esta función.",
    description:
      "Popover of the upgrade badge beside a Free service's Shell and Disk sidebar items (Render's words, w1/m693); {link} is a link whose text is services.upgradeBadgeLink, to the service's Compute page",
  },
  "services.upgradeBadgeLink": {
    message: "Mejora tu plan de cómputo",
    description:
      "Link text inside services.upgradeBadgeNotice, opening the service's Compute page (Render's words, w1/m693)",
  },
  "services.shellSampleWelcome": {
    message: "Te damos la bienvenida a bex Shell.",
    description:
      "First line of the sample terminal behind a Free service's Shell upgrade dialog, after a green ==> (Render's \"Welcome to Render Shell.\" with bex's name, w1/m693)",
  },
  "services.shellSampleIntro": {
    message: "Estas son algunas cosas que puedes hacer con la shell:",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog (Render's words, w1/m693)",
  },
  "services.shellSampleInteract": {
    message: "Interactuar de forma remota con tu servicio",
    description:
      "Bullet line of the sample terminal behind a Free service's Shell upgrade dialog, after \" - \" (Render's words, w1/m693)",
  },
  "services.shellSampleCareful": {
    message:
      "¡Cuidado, astronauta! Ahora estás en un entorno de producción en vivo.",
    description:
      "Line of the sample terminal behind a Free service's Shell upgrade dialog, after an astronaut emoji (Render's words, w1/m693)",
  },
  "services.shellManageKeys": {
    message: "Gestionar claves públicas SSH",
    description: "Link from a service shell page to account SSH key settings",
  },
  "services.shellUnavailableTitle": {
    message: "El acceso a shell no está disponible",
    description: "Unavailable SSH connection card title",
  },
  "services.shellUnavailableBody": {
    message:
      "El acceso a shell requiere un Web Service, Private Service o Background Worker de pago en ejecución y un gateway SSH activo.",
    description: "Unavailable SSH connection card explanation",
  },
  "services.shellWebTitle": {
    message: "Shell web",
    description: "In-browser terminal card title",
  },
  "services.shellHeaderCommand": {
    message: "Comando SSH:",
    description:
      "Label before the copy-ready ssh command in the Shell page's header line (Render's \"SSH command:\", w1/198)",
  },
  "services.shellHeaderWithoutSsh": {
    message: "Ejecuta comandos dentro de tu servicio sin configurar SSH.",
    description:
      "The Shell page's header line when the caller may not open a shell, so no ssh command is shown (Render's words, w1/198)",
  },
  "services.shellHeaderNeedsKey": {
    message: "{intro} Para que SSH esté disponible, {link}",
    description:
      "The Shell page's header line when the caller has no SSH key (Render's words, w1/198); {link} is a link whose text is services.shellHeaderAddKeyLink, to the add-key form in Settings",
  },
  "services.shellHeaderAddKeyLink": {
    message: "añade una clave pública SSH.",
    description:
      "Link text inside services.shellHeaderNeedsKey, opening the add-key form in Settings (Render's words, w1/198)",
  },
  "services.shellHeaderRedeploy": {
    message:
      "{intro} Vuelve a desplegar tu servicio para habilitar el acceso {link}.",
    description:
      "The Shell page's header line when the caller may use the shell but no release of the service has gone live (Render's words, w1/251); {link} is a link reading SSH, to the SSH docs",
  },
  "services.shellHeaderCronRedeploy": {
    message:
      "{intro} Vuelve a desplegar tu Cron Job para habilitar el acceso a shell.",
    description:
      "The Shell page's header line for a cron job when the caller may use the shell but no release has gone live (w38/m1053; cron jobs do not support SSH)",
  },
  "services.shellHeaderOffline": {
    message:
      "{intro} Solo puedes conectarte por {link} a un servicio en ejecución. Tu servicio no está en ejecución.",
    description:
      "Shell header for a released service with no ready instance. {link} is SSH documentation.",
  },
  "services.shellNoRunningInstance": {
    message: "El servicio aún no tiene ninguna instancia en ejecución.",
    description: "Reason in the Shell terminal when no release has gone live.",
  },
  "services.shellConnecting": {
    message: "Conectando…",
    description:
      "Web shell: beside the spinner at the terminal's cursor while a session starts (Render's words, w1/203)",
  },
  "services.shellStillConnecting": {
    message: "Todavía conectando…",
    description:
      "Web shell: replaces services.shellConnecting beside the spinner once a session has been starting for 6 seconds (Render's words, w1/203)",
  },
  "services.shellReconnecting": {
    message: "Reconectando…",
    description:
      "Web shell status bar while a dropped session tries again (Render's words)",
  },
  "services.shellDisconnected": {
    message: "El shell se desconectó.",
    description:
      "Web shell status bar line after the last reconnect try failed (Render's words)",
  },
  "services.shellExited": {
    message: "El shell terminó.",
    description:
      "Web shell status bar line when the shell exited cleanly (Render's words)",
  },
  "services.shellExitedWithCode": {
    message: "El shell terminó con el código {code}.",
    description:
      "Web shell status bar line when the shell exited with a non-zero code; {code} is the exit code (Render's words)",
  },
  "services.shellNoShell": {
    message:
      "Esta imagen no tiene /bin/sh, así que el shell no puede iniciarse.",
    description:
      "Web shell status bar line when the service's image has no /bin/sh; the session ends for good (Render's words)",
  },
  "services.shellStartNew": {
    message: "Iniciar un shell nuevo",
    description:
      "Button beside a web shell end line that opens a new session in the same terminal (Render's words)",
  },
  "services.shellMinimize": {
    message: "Minimizar",
    description:
      "Button that takes a maximized web shell terminal back into the page, beside its Maximize (Render's word)",
  },
  "services.shellConnect": {
    message: "Iniciar shell",
    description: "Button that opens a web shell session",
  },
  "services.shellErrorGeneric": {
    message: "No se pudo iniciar el shell.",
    description:
      "Web shell status bar line when the last reconnect try's shell never started (Render's words)",
  },
  "services.shellErrorUnavailable": {
    message:
      "El shell en el navegador no está activado en esta plataforma. Usa el comando SSH de arriba.",
    description:
      "Web shell: the reason shown as services.shellRefusedError's {message} when the browser transport is unconfigured (503); the SSH command is in the header above the terminal",
  },
  "services.shellAccessLimited": {
    message: "El acceso a shell está limitado",
    description:
      "Web shell: title of the permission block in the terminal's place for a caller who may not open a shell, over the reason (Render's words, w1/253); a protected environment's refusal is titled environments.protectedDescription instead",
  },
  "services.shellRefusedForbidden": {
    message: "No tienes permiso para abrir un shell en este servicio.",
    description:
      "Web shell: in the terminal's place when bex-api refused the caller a shell ticket (Render's words, w1/203)",
  },
  "services.shellRefusedGeneric": {
    message:
      "No pudimos iniciar tu shell. Prueba a recargar la página o a desplegar de nuevo tu servicio manualmente.",
    description:
      "Web shell: in the terminal's place when bex-api refused a shell ticket for any other reason (Render's words, w1/203)",
  },
  "services.shellRefusedError": {
    message: "Error: {message}",
    description:
      "Web shell: under services.shellRefusedGeneric; {message} is the server's reason for refusing the shell ticket (Render's words, w1/203)",
  },
  "services.shellInstanceLabel": {
    message: "Instancia",
    description:
      "Words inside the Web Shell's instance picker, before the instance's suffix, as Render's button reads (w1/199)",
  },
  "services.shellInstancePickerLabel": {
    message: "Selecciona una instancia",
    description:
      "The Web Shell's instance picker's label, read only by assistive technology (Render's visually hidden words, w1/199)",
  },
  "services.shellInstanceOnlyOne": {
    message:
      "Este servicio solo tiene una instancia. Si lo escalas, podrás conectarte por SSH a distintas instancias.",
    description:
      "Tooltip on the Web Shell's read-only instance picker when the service runs one instance (Render's words)",
  },
  "services.shellInstanceUnavailable": {
    message: "{instance} no está disponible.",
    description:
      "Toast title when the instance the Shell was asked for, or was on, is gone; {instance} is the instance id's last part (Render's words)",
  },
  "services.shellInstanceConnected": {
    message: "La conexión ahora es con {instance}.",
    description:
      "Toast text under shellInstanceUnavailable: the instance the Shell went to instead (Render's words)",
  },
  "services.actions": {
    message: "Acciones",
    description: "Accessible heading for service configuration row actions",
  },
  "services.statTotal": {
    message: "Total de servicios",
    description: "Services page stat card label",
  },
  "services.statRunning": {
    message: "En ejecución",
    description: "Services page stat card label",
  },
  "services.statSuspended": {
    message: "Suspendidos",
    description: "Services page stat card label",
  },
  "services.cardTitle": {
    message: "Servicios",
    description:
      "Services table card title, also used as the metrics page back-link",
  },
  "services.colName": {
    message: "Nombre",
    description: "Services table column header",
  },
  "services.colStatus": {
    message: "Estado",
    description: "Services table column header",
  },
  "services.colUrl": {
    message: "URL",
    description: "Services table column header",
  },
  "services.colBlueprintName": {
    message: "Nombre en el Blueprint",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.blueprintNameHelp": {
    message:
      "Usa este nombre inmutable en services[].name en el manifiesto de tu Blueprint. Los nombres para mostrar y los nombres de host públicos pueden ser distintos.",
    description: "Immutable service name used to match Blueprint resources.",
  },
  "services.colSlug": {
    message: "Slug",
    description:
      "Service detail header fact (globally-unique platform-host segment, Render's slug field)",
  },
  "services.instancesSuspended": {
    message: "0 ({n} al reanudar)",
    description:
      "The header's Instances fact for a suspended service, which runs none; n is its configured count (w4/547)",
  },
  "services.instancesSleeping": {
    message: "0 ({n} al despertar)",
    description:
      "The header's Instances fact for a sleeping Free service, which runs none; n is its configured count (w4/547)",
  },
  "services.colInstances": {
    message: "Instancias",
    description: "Services table column header (replica count — bex-native)",
  },
  "services.colRevision": {
    message: "Revisión",
    description: "Services table column header (active revision — bex-native)",
  },
  "services.colCreated": {
    message: "Creado",
    description: "Services table column header (relative age from createdAt)",
  },
  "services.colActions": {
    message: "Acciones",
    description: "Services table actions column header (screen-reader only)",
  },
  "services.statusRunning": {
    message: "En ejecución",
    description: "Services table status badge",
  },
  "services.statusSuspended": {
    message: "Suspendido",
    description: "Services table status badge",
  },
  "services.statusSleeping": {
    message: "En reposo",
    description:
      "Services status badge: a free-tier App auto-hibernated after idle (bex extension)",
  },
  "services.undeployedChangesSuspendedHint": {
    message:
      "Los cambios guardados aún no están activos. Reanuda el servicio y luego despliega para aplicarlos.",
    description:
      "Notice when a suspended service has saved settings that differ from the release it serves: no deploy can run until it resumes",
  },
  "services.undeployedChangesHint": {
    message:
      "Los cambios guardados aún no están activos. Usa un despliegue estándar para aplicarlos.",
    description:
      "Notice when saved settings differ from the running release, including Save only, cancellation, rollback or restart",
  },
  "services.undeployedChangesApplyingHint": {
    message:
      "Los cambios guardados se activarán cuando termine el despliegue en curso.",
    description:
      "Notice while an in-flight deploy already carries the saved settings, so no further deploy is needed (w4/m184)",
  },
  "services.undeployedChangesOverrideHint": {
    message:
      "Este despliegue ejecuta {running}, elegido para este despliegue. La imagen guardada es {saved}; un despliegue estándar vuelve a ella.",
    description:
      "Notice when a per-deploy image override (imageUrl/imgURL) runs a different image than the saved one: nothing was saved, and a standard deploy reverts to the saved image (w4/414)",
  },
  "services.statusSleepingHint": {
    message:
      "En reposo para ahorrar recursos: se activa con la siguiente solicitud a su URL pública.",
    description:
      "Hint next to the Sleeping badge explaining free-tier auto-sleep + wake-on-request",
  },
  "services.statusPending": {
    message: "Pendiente",
    description: "Services table status badge",
  },
  "services.statusBuilding": {
    message: "Compilando",
    description: "Services table status badge",
  },
  "services.statusDeploying": {
    message: "Desplegando",
    description: "Services table status badge",
  },
  "services.statusCanceled": {
    message: "Cancelado",
    description:
      "Services table status badge for a service whose first-ever deploy the user canceled",
  },
  "services.statusDeleting": {
    message: "Eliminando",
    description:
      "Services status badge for a service whose deletion is finalizing",
  },
  "services.statusFailed": {
    message: "Fallido",
    description: "Services table status badge",
  },
  "services.statusUnknown": {
    message: "Desconocido",
    description: "Services table status badge for an unrecognized phase",
  },
  "services.actionsMenu": {
    message: "Acciones de {name}",
    description: "Accessible label for the per-row actions trigger",
  },
  "services.actionSuspend": {
    message: "Suspender",
    description: "Row action: park the service",
  },
  "services.actionResume": {
    message: "Reanudar",
    description: "Row action: bring a suspended service back",
  },
  "services.actionRestart": {
    message: "Reiniciar",
    description:
      "Row action: restart the service on the commit or image it is running",
  },
  "services.confirmSuspendTitle": {
    message: "¿Suspender {name}?",
    description: "Suspend confirmation dialog title",
  },
  "services.confirmSuspendBody": {
    message:
      "El servicio se reduce a cero y deja de atender tráfico. Su URL y sus certificados se conservan, y puedes reanudarlo en cualquier momento.",
    description:
      "Suspend confirmation dialog body, for the types served at a public host",
  },
  "services.confirmSuspendBodyNoUrl": {
    message:
      "El servicio se reduce a cero y deja de ejecutarse. Puedes reanudarlo en cualquier momento.",
    description:
      "Suspend confirmation dialog body, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.confirmSuspendBodyStatic": {
    message:
      "El sitio deja de servirse y responde 503 mientras esté suspendido. Su URL y sus certificados se conservan, y puedes reanudarlo en cualquier momento.",
    description:
      "Suspend confirmation dialog body for a static site, which has no instances to scale to zero (w4/380)",
  },
  "services.suspendCronDescription": {
    message:
      "Suspender este Cron Job cancela la ejecución en curso y pausa las próximas ejecuciones programadas. Puedes reanudarlo en cualquier momento.",
    description:
      "Cron suspension explanation in Settings and suspend confirmations; a suspend cancels the run in progress, as Render's does (w5/m775)",
  },
  "services.confirmRestartTitle": {
    message: "¿Reiniciar {name}?",
    description: "Restart confirmation dialog title",
  },
  "services.confirmRestartBody": {
    message:
      "{name} se reinicia con el commit o la imagen que ejecuta ahora. Los commits enviados desde entonces no se despliegan. Las instancias nuevas reemplazan a las antiguas cuando están en buen estado.",
    description:
      "Restart confirmation dialog body (service header and services list). A restart keeps the running release, as on Render; it never picks up newer commits",
  },
  "services.confirmCancel": {
    message: "Cancelar",
    description: "Confirmation dialog cancel button",
  },
  "services.toastSuspendSuccess": {
    message: "Suspendiendo {name}…",
    description: "Toast shown after a suspend request is accepted",
  },
  "services.toastResumed": {
    message: "{name} se ha reanudado.",
    description:
      "Toast after a resume is accepted, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastResumeError": {
    message: "Se produjo un error al reanudar {name}. Inténtalo de nuevo.",
    description:
      "Toast when a resume fails and the server names no reason, Render's words (w3/m643); {name} is drawn in bold",
  },
  "services.toastRestartSuccess": {
    message: "Reiniciando {name}…",
    description: "Toast shown after a restart request is accepted",
  },
  "services.toastError": {
    message: "No se pudo actualizar {name}. Inténtalo de nuevo.",
    description: "Toast shown when a lifecycle action fails",
  },
  "services.errorTitle": {
    message: "No se pudieron cargar los servicios",
    description: "Services list error card title",
  },
  "services.errorBody": {
    message:
      "Falló la solicitud a bex-api. Comprueba tu conexión y vuelve a intentarlo.",
    description: "Services list error card body",
  },
  "services.emptyTitle": {
    message: "Aún no hay servicios",
    description: "Services list empty state title",
  },
  "services.emptyBody": {
    message: "Despliega tu primera App y aparecerá aquí.",
    description: "Services list empty state body",
  },
  "services.headerServiceId": {
    message: "ID del servicio:",
    description: "Service-detail header metadata label for the service id",
  },
  "services.headerServicePhase": {
    message: "Servicio",
    description:
      "Service-detail header label distinguishing operator/App phase from deploy status",
  },
  "services.headerLatestDeploy": {
    message: "Último despliegue",
    description: "Service-detail header label for the newest deploy status",
  },
  "services.headerDeployInstances": {
    message: "Instancias:",
    description:
      "Service-detail header (w1/168, Render's most-recent-deploy bar): label before how many of the service's instances run its latest deploy, shown as \"1 / 2\"",
  },
  "services.headerDeployInstance": {
    message: "Instancia:",
    description:
      'Service-detail header (w1/168): the same label when the service needs one instance in all ("1 / 1")',
  },
  "services.headerRuntime": {
    message: "Runtime",
    description: "Service-detail header label for the selected runtime",
  },
  "services.headerMoreFacts": {
    message: "Detalles",
    description:
      "Service-detail header toggle, phones only, that shows or hides the slug, instances, revision and age line",
  },
  "services.headerLastRun": {
    message: "Última ejecución correcta",
    description:
      "Service-detail header: a cron job's second fact line, before the last successful run's date (Render's \"Last successful run <date>\", w3/m555)",
  },
  "services.headerLastRunUtc": {
    message: "UTC: {time}",
    description:
      'Service-detail header: the tooltip on a cron job\'s last successful run date, shown only when the viewer\'s zone is not UTC; {time} is the instant in UTC as "Nov 21 05:00:00 PM" (Render\'s "UTC: <date>", w3/m643)',
  },
  "services.headerRuns": {
    message: "Ejecuta",
    description:
      "Service-detail header: the word before a cron job's command on its first fact line (Render's \"Runs <command> <schedule>\", w3/m555)",
  },
  "services.headerRunsDockerCmd": {
    message: "{cmd} de {dockerfile}",
    description:
      "Service-detail header: what a Docker or image cron job with no command override runs; {cmd} is the code word CMD and {dockerfile} the Dockerfile's path, both shown as code (Render's \"CMD in Dockerfile\", w3/m555)",
  },
  "services.headerNoSuccessfulRuns": {
    message: "Aún no hay ejecuciones correctas.",
    description:
      "Service-detail header: a cron job's second fact line before its first successful run (Render's text, w3/m555)",
  },
  "services.suspendedNoticeManual": {
    message: "Suspendido manualmente",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it (Render's \"Manually suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByYou": {
    message: "Suspendido por ti",
    description:
      "Title of the notice under a suspended service's header when its owner suspended it in a Hobby workspace; every other plan reads services.suspendedNoticeManual (Render's \"Suspended by you\", w3/m643)",
  },
  "services.suspendedNoticeTitle": {
    message: "Suspendido",
    description:
      "Title of the notice under a suspended service's header when no suspender is known (Render's fallback \"Suspended\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeByPlatform": {
    message: "Suspendido por bex",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for billing and the answer names no allowance (Render's \"Suspended by Render\", w3/107, w3/125)",
  },
  "services.suspendedNoticeCrashLoop": {
    message: "Este servicio se suspendió por fallos repetidos",
    description:
      "Title of the notice under a suspended service's header when the platform suspended it for a crash loop (stuck_crashlooping; Render's title, w3/107)",
  },
  "services.suspendedNoticeBody": {
    message: "No se te cobra por los servicios suspendidos.",
    description:
      "Body of the notice under a suspended service's header (Render's text, w3/m555, w3/107)",
  },
  "services.suspendedNoticeResume": {
    message: "Reanudar servicio",
    description:
      "The notice's inline action that resumes a suspended service (Render's \"Resume service\", w3/m555, w3/107)",
  },
  "services.suspendedNoticeCrashLoopBody": {
    message:
      "Como tu servicio registró varios fallos en un periodo de 24 horas, lo suspendimos automáticamente para pausar la facturación de su uso. Consulta los logs de tu servicio para diagnosticar el problema. Una vez resuelto, puedes reanudar el servicio y usar Despliegue manual para {link}. Si tienes preguntas, {support}.",
    description:
      "Message of the notice under a crash-looped service's header ({link} = services.deployMenuClearCache, a link to bex's build-cache docs; Render's Stuck Crashlooping banner, w3/125)",
  },
  "services.suspendedNoticeViewLogs": {
    message: "Ver logs del servicio",
    description:
      "A crash-looped service's notice action that opens its Logs (Render's \"View Service Logs\", w3/125)",
  },
  "services.suspendedNoticeResumeType": {
    message: "Reanudar {type}",
    description:
      "A crash-looped service's notice action that resumes it ({type} = the service-type badge label, e.g. Web Service; Render's \"Resume <type>\", w3/125)",
  },
  "services.suspendedNoticeFreeUsage": {
    message: "Límite de uso gratuito alcanzado",
    description:
      "Title of the notice under a service's header when spent Free instance hours suspended it (Render's Free Tier Usage Exceeded banner, w3/125)",
  },
  "services.suspendedNoticeFreeUsageBody": {
    message:
      "Tu servicio queda suspendido hasta el próximo periodo de facturación. Para reanudarlo de inmediato, mejora su plan de cómputo.",
    description:
      "Message of the notice for a service spent Free instance hours suspended (Render's text, w3/125)",
  },
  "services.suspendedNoticeUpgradePlan": {
    message: "Mejorar plan de cómputo",
    description:
      "The free-usage notice's action that opens the service's compute plan (Render's \"Upgrade compute plan\", w3/125)",
  },
  "services.suspendedNoticeHighEgress": {
    message: "Servicio suspendido",
    description:
      "Title of the notice under a Free web service's header when its traffic to the public internet suspended it (Render's \"Service suspended\", Free Tier High Egress, w5/m777)",
  },
  "services.suspendedNoticeHighEgressBody": {
    message:
      "Tu servicio se suspendió por un volumen elevado de tráfico iniciado por el servicio. Para reanudarlo de inmediato, mejora su plan de cómputo.",
    description:
      'Message of the high-egress notice (Render\'s text, whose "service-initiated traffic" links to its Free docs; bex has no such page, so it is plain text, w5/m777)',
  },
  "services.suspendedNoticeBandwidth": {
    message: "Servicio suspendido por bex",
    description:
      "Title of the notice under a service's header when its workspace used its included bandwidth without a payment method (Render's \"Service suspended by Render\", Monthly Quota Exceeded, w3/125)",
  },
  "services.suspendedNoticeBandwidthBody": {
    message:
      "El servicio está suspendido porque has usado todo el ancho de banda del workspace Hobby",
    description:
      "Message of the bandwidth notice (Render's text, which names the Hobby plan, w3/125)",
  },
  "services.headerCopyServiceId": {
    message: "Copiar ID del servicio",
    description: "Accessible label for the header's service-id copy button",
  },
  "services.headerCopyUrl": {
    message: "Copiar URL del servicio",
    description: "Accessible label for the header's live-URL copy button",
  },
  "services.headerMoreUrls": {
    message: "Mostrar más URL",
    description:
      "Accessible label for the header's button that lists a service's other URLs (Render's \"Show more URLs\")",
  },
  "services.headerMoreUrlsList": {
    message: "Más URL",
    description:
      "Accessible name of the header's list of a service's other URLs",
  },
  "services.headerInternalAddress": {
    message: "Dirección interna",
    description:
      "Label before a paid public service's internal <slug>:<port> under its URLs in the detail header, when it lists more than one (Render's \"Internal Address\", w4/835)",
  },
  "services.headerInternalAddresses": {
    message: "Direcciones internas",
    description:
      'The same label when the service has more than one open port (Render\'s "Internal Addresses", w4/835)',
  },
  "services.headerInternalAddressHelp": {
    message:
      "Valor host:port privado que se usa para conectarse a este servicio.",
    description:
      "Tooltip on the info icon beside the header's Internal Address label (Render's note, w4/835)",
  },
  "services.headerInternalAddressesHelp": {
    message:
      "Valores host:port privados que se usan para conectarse a este servicio.",
    description:
      "The same tooltip when the service has more than one open port (Render's note, w4/835)",
  },
  "services.headerInternalAddressesShowMore": {
    message: "Mostrar {count} más",
    description:
      "After the header's first 12 internal addresses, as Render's: shows the rest; count is how many are hidden (w4/835)",
  },
  "services.headerInternalAddressesShowLess": {
    message: "Mostrar menos",
    description:
      "At the end of the header's opened internal-address list of more than 12, as Render's: hides all but the first 12 again (w4/835)",
  },
  "services.headerCopied": {
    message: "Copiado al portapapeles",
    description: "Toast after copying a value from the service-detail header",
  },
  "services.headerCopyError": {
    message: "No se pudo copiar al portapapeles",
    description: "Toast when a service-detail header copy fails",
  },
  "services.navLogs": {
    message: "Logs",
    description: "Service-detail nav item (logs tab)",
  },
  "services.navMetrics": {
    message: "Métricas",
    description: "Service-detail nav item (metrics tab)",
  },
  "services.navRedirects": {
    message: "Redirecciones/Reescrituras",
    description:
      "Service-detail nav item (static-site route rules page, Render's label)",
  },
  "services.navHeaders": {
    message: "Encabezados",
    description:
      "Service-detail nav item (static-site response headers page, Render's label)",
  },
  "services.scalingTitle": {
    message: "Escalado automático",
    description: "Scaling tab section heading",
  },
  "services.autoscaleMinInstances": {
    message: "Instancias mínimas",
    description:
      "Accessible name of the minimum-instances number input beside the autoscaling range slider",
  },
  "services.autoscaleMaxInstances": {
    message: "Instancias máximas",
    description:
      "Accessible name of the maximum-instances number input beside the autoscaling range slider",
  },
  "services.scalingEnabled": {
    message: "Activar escalado automático",
    description: "Autoscaling enable/disable toggle label",
  },
  "services.scalingMinInstances": {
    message: "Mín. de instancias",
    description: "Autoscaling min instances input label",
  },
  "services.scalingMaxInstances": {
    message: "Máx. de instancias",
    description: "Autoscaling max instances input label",
  },
  "services.scalingTargetCPU": {
    message: "% objetivo de CPU",
    description: "Autoscaling target CPU utilization input label",
  },
  "services.scalingTargetMemory": {
    message: "% objetivo de memoria",
    description: "Autoscaling target memory utilization input label",
  },
  "services.scalingValidationMinMax": {
    message: "El mínimo de instancias debe ser ≤ el máximo de instancias.",
    description: "Autoscaling form validation when min exceeds max",
  },
  "services.scalingSave": {
    message: "Guardar",
    description: "Autoscaling form save button",
  },
  "services.scalingSaved": {
    message: "Configuración de escalado automático guardada.",
    description: "Autoscaling save success toast",
  },
  "services.scalingDisabled": {
    message: "Escalado automático desactivado.",
    description: "Autoscaling disable success toast",
  },
  "services.scalingError": {
    message: "No se pudo actualizar la configuración de escalado automático.",
    description: "Autoscaling save error toast",
  },
  "services.scalingDescription": {
    message:
      "Escala este servicio automáticamente hacia arriba o hacia abajo según la utilización de CPU y memoria.",
    description: "Autoscaling card description",
  },
  "services.scalingOn": {
    message: "Escalado automático activado",
    description: "Autoscaling main toggle label when enabled",
  },
  "services.scalingPaidOnly": {
    message:
      "El escalado automático está disponible en los planes de pago. Mejora tu plan para activarlo.",
    description: "Autoscaling card explanation for a free service",
  },
  "services.computePlanPendingDeploy": {
    message:
      "Actualmente en ejecución en {runningPlan}. {savedPlan} entrará en vigor en el próximo despliegue.",
    description:
      "Notice in the Compute section when a save-only compute plan change awaits deploy (w6/m795)",
  },
  "services.scalingPendingPaidDeploy": {
    message:
      "Este servicio sigue ejecutándose en el plan Free. Despliega el plan de cómputo guardado para activar el escalado automático.",
    description:
      "Autoscaling card explanation when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPendingFreeDeploy": {
    message:
      "Hay una bajada al plan Free guardada para el próximo despliegue. El escalado automático no está disponible en el plan Free.",
    description:
      "Autoscaling card explanation when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingPaidDeploy": {
    message:
      "Este servicio sigue ejecutando una sola instancia Free. Despliega el plan de cómputo guardado para escalar a varias instancias.",
    description:
      "Manual Scaling card description when a Free-running service has a saved paid upgrade awaiting deploy (w6/m795)",
  },
  "services.scalingManualPendingFreeDeploy": {
    message:
      "Hay una bajada al plan Free guardada para el próximo despliegue. No se puede escalar a más de una instancia mientras esté pendiente.",
    description:
      "Manual Scaling card description when a paid-running service has a saved Free downgrade awaiting deploy (w6/m795)",
  },
  "services.scalingPaidOnlyInactive": {
    message:
      "La configuración de escalado automático está guardada pero inactiva en el plan Free. Se aplicará cuando este servicio pase a un plan de pago. Desactiva el escalado automático para quitar la configuración guardada.",
    description:
      "Autoscaling card explanation for a free service carrying a stored autoscaling config (w4/365)",
  },
  "services.scalingProPlanOnly": {
    message:
      "El escalado automático está disponible en el plan de espacio de trabajo Pro y superiores. Este espacio de trabajo está en Hobby.",
    description:
      "Autoscaling card notice on a Hobby workspace, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingProPlanOnlyRunning": {
    message:
      "El escalado automático requiere el plan Pro o superior para el espacio de trabajo. Desactiva la política activa de abajo para volver al número de instancias configurado manualmente.",
    description:
      "Autoscaling card notice on a Hobby workspace whose service already autoscales, followed by an Open Billing link (w7/m429)",
  },
  "services.scalingMetricsUnavailableTitle": {
    message:
      "El escalado automático está en pausa: las métricas de utilización no están disponibles",
    description:
      "Autoscaling card notice title while the operator cannot read the service's CPU and memory utilization (w4/m364)",
  },
  "services.scalingMetricsUnavailableBody": {
    message:
      "El servicio mantiene su número actual de instancias hasta que se pueda volver a leer la utilización de CPU y memoria. Tu configuración de escalado automático está guardada.",
    description:
      "Autoscaling card notice body while utilization metrics are unavailable (w4/m364)",
  },
  "services.scalingOff": {
    message: "Escalado automático desactivado",
    description: "Autoscaling main toggle label when disabled",
  },
  "services.scalingInstancesTitle": {
    message: "Número de instancias",
    description: "Autoscaling instances range-slider section heading",
  },
  "services.scalingInstancesHint": {
    message:
      "bex escala el número de instancias de este servicio dentro del intervalo que especifiques.",
    description: "Autoscaling instances range-slider section description",
  },
  "services.scalingRunningInstances_one": {
    message: "En ejecución: {count} instancia",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingRunningInstances_many": {
    message: "En ejecución: {count} de instancias",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingRunningInstances_other": {
    message: "En ejecución: {count} instancias",
    description:
      "Autoscaling card indicator showing the live running instance count (w10/m802)",
  },
  "services.scalingCPUTitle": {
    message: "Utilización de CPU objetivo",
    description: "Autoscaling CPU metric section heading",
  },
  "services.scalingCPUHint": {
    message:
      "Si la utilización media de CPU está muy por encima o por debajo de este valor, bex añade o quita instancias en consecuencia.",
    description: "Autoscaling CPU metric section description",
  },
  "services.scalingMemoryTitle": {
    message: "Utilización de memoria objetivo",
    description: "Autoscaling memory metric section heading",
  },
  "services.scalingMemoryHint": {
    message:
      "Si la utilización media de memoria está muy por encima o por debajo de este valor, bex añade o quita instancias en consecuencia.",
    description: "Autoscaling memory metric section description",
  },
  "services.scalingCancel": {
    message: "Cancelar",
    description: "Autoscaling form cancel button",
  },
  "services.scalingSaveChanges": {
    message: "Guardar cambios",
    description: "Autoscaling form save-changes button",
  },
  "services.scalingDisableConfirmTitle": {
    message: "¿Desactivar el escalado automático?",
    description: "Autoscaling disable confirmation dialog title (w7/m43)",
  },
  "services.scalingDisableConfirmBody": {
    message:
      "Tu servicio ejecutará el número fijo de instancias especificado en Escalado manual.",
    description: "Autoscaling disable confirmation dialog body",
  },
  "services.scalingDisableConfirmAction": {
    message: "Desactivar",
    description: "Autoscaling disable confirmation dialog confirm button",
  },
  "services.scalingEnableConfirmTitle": {
    message: "¿Activar el escalado automático?",
    description:
      "Autoscaling enable confirmation dialog title, Render's (w4/m696)",
  },
  "services.scalingEnableConfirmBody": {
    message:
      "Cuando tu servicio escala, cada instancia en ejecución usa el mismo plan de cómputo y se factura en consecuencia.",
    description:
      "Autoscaling enable confirmation dialog body: the billing note, Render's wording (w4/m696)",
  },
  "services.scalingEnableConfirmAction": {
    message: "Activar",
    description: "Autoscaling enable confirmation dialog confirm button",
  },
  "services.scalingDisableCPUConfirmBody": {
    message:
      "Desactivar el escalado automático por CPU desactivará por completo el escalado automático de este servicio. ¿Seguro?",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target CPU while Target Memory is already off (w4/m696)",
  },
  "services.scalingDisableMemoryConfirmBody": {
    message:
      "Desactivar el escalado automático por memoria desactivará por completo el escalado automático de este servicio. ¿Seguro?",
    description:
      "Autoscaling disable confirmation dialog body when the user turns off Target Memory while Target CPU is already off (w4/m696)",
  },
  "services.scalingManualTitle": {
    message: "Escalado manual",
    description: "Scaling page: manual instance-count card title (w7/m43)",
  },
  "services.scalingManualDescription": {
    message:
      "Ejecuta varias instancias con balanceo de carga automático. Todas las instancias usan el mismo plan de cómputo y se facturan en consecuencia.",
    description: "Scaling page: manual instance-count card description",
  },
  "services.scalingManualDescriptionFree": {
    message:
      "Los servicios gratuitos ejecutan una sola instancia. Mejora a un plan de pago para ejecutar varias instancias con balanceo de carga.",
    description:
      "Scaling page: manual instance-count card description on the free plan",
  },
  "services.scalingManualInstances": {
    message: "Instancias",
    description: "Scaling page: manual instance-count slider label",
  },
  "services.scalingDiskUnsupported": {
    message: "El escalado no es compatible con servidores con discos.",
    description:
      "Compute page notice replacing Autoscaling and Manual Scaling on a disk-backed service, Render's copy (w4/753)",
  },
  "services.scalingDiskChangeSettings": {
    message: "Cambiar la configuración del disco",
    description:
      "Link after scalingDiskUnsupported to the service's Disk page, Render's copy (w4/753)",
  },
  "services.scalingMetricsTitle": {
    message: "Métricas recientes",
    description: "Scaling page: recent-metrics section title (w7/m43)",
  },
  "services.scalingMetricsNote": {
    message: "Mostrando las métricas de las últimas 48 horas.",
    description: "Scaling page: recent-metrics window note",
  },
  "services.scalingMetricsNoteWindow": {
    message: "Mostrando las métricas de {window}.",
    description:
      "Scaling page: recent-metrics window note while a drag zooms the card; window is the zoomed span, e.g. Dec 9, 3:04 PM – 5:10 PM (Render's wording, w37/005)",
  },
  "services.scalingMetricsViewAll": {
    message: "Ver todas las métricas.",
    description: "Scaling page: link to the full Metrics tab",
  },
  "services.scalingMetricsMemory": {
    message: "Utilización media de memoria",
    description: "Scaling page: averaged memory utilization chart title",
  },
  "services.scalingMetricsCPU": {
    message: "Utilización media de CPU",
    description: "Scaling page: averaged CPU utilization chart title",
  },
  "services.scalingMetricsAcross": {
    message: "En todas las instancias",
    description: "Scaling page: recent-metrics chart subtitle",
  },
  "services.scalingMetricsEmpty": {
    message: "No se capturaron datos en las últimas 48 horas",
    description: "Scaling page: recent-metrics empty state",
  },
  "services.navEnvironment": {
    message: "Entorno",
    description: "Service-detail nav item (environment variables tab)",
  },
  "services.envTitle": {
    message: "Variables de entorno",
    description: "Environment tab card title",
  },
  "services.envDescription": {
    message:
      "Define la configuración y los secretos específicos del entorno y lee esos valores desde tu código.",
    description: "Environment tab card description",
  },
  "services.envColKey": {
    message: "Clave",
    description: "Environment table column header (variable name)",
  },
  "services.envColValue": {
    message: "Valor",
    description: "Environment table column header (variable value)",
  },
  "services.envShowMore": {
    message: "Mostrar más",
    description:
      "Under an environment list of 10 or more rows: opens the list, which scrolls in a capped box until then",
  },
  "services.envShowLess": {
    message: "Mostrar menos",
    description:
      "Under an opened environment list of 10 or more rows: caps its height again",
  },
  "services.envManifestManaged": {
    message: "Gestionada por el Blueprint",
    description:
      "Badge on an environment row the service's render.yaml declares with a value, which the next Blueprint sync writes back",
  },
  "services.envManifestManagedBody": {
    message:
      "Esta variable está declarada en el render.yaml del servicio. Puedes cambiarla aquí, pero la próxima sincronización del Blueprint la devuelve al valor del archivo.",
    description:
      "Note under an environment row the service's render.yaml declares: it can be edited here, and the next Blueprint sync restores the file's value",
  },
  "services.envShowSecret": {
    message: "Mostrar secreto",
    description:
      "Linked environment group row button to reveal a masked value (Render's Show secret)",
  },
  "services.envShowSecretOne": {
    message: "Mostrar secreto de {name}",
    description:
      "Accessible name of a linked environment group row's Show secret button naming the variable",
  },
  "services.envHideSecret": {
    message: "Ocultar secreto",
    description:
      "Linked environment group row button to re-mask a revealed value (Render's Hide secret)",
  },
  "services.envHideSecretOne": {
    message: "Ocultar secreto de {name}",
    description:
      "Accessible name of a linked environment group row's Hide secret button naming the variable",
  },
  "services.envCopyValue": {
    message: "Copiar valor",
    description:
      "Linked environment group row button to copy one variable's value (Render's Copy value)",
  },
  "services.envCopyValueOne": {
    message: "Copiar valor de {name}",
    description:
      "Accessible name of a linked environment group row's Copy value button naming the variable",
  },
  "services.envRevealError": {
    message: "No se pudo cargar el valor.",
    description: "Environment row inline error when a value reveal fails",
  },
  "services.envEmptyTitle": {
    message: "Sin variables de entorno",
    description: "Environment tab empty-state title",
  },
  "services.envEmptyBody": {
    message: "Añade una variable para configurar este servicio.",
    description: "Environment tab empty-state body",
  },
  "services.envUnavailableTitle": {
    message: "Variables de entorno no disponibles",
    description:
      "Environment tab state when the secret store is unconfigured (503)",
  },
  "services.envUnavailableBody": {
    message: "El almacén de secretos no está configurado en este despliegue.",
    description: "Environment tab unavailable-state body",
  },
  "services.envForbiddenTitle": {
    message: "No autorizado",
    description: "Environment tab state when the caller lacks permission (403)",
  },
  "services.envForbiddenBody": {
    message:
      "No tienes permiso para ver las variables de entorno de este servicio.",
    description: "Environment tab forbidden-state body",
  },
  "services.envErrorTitle": {
    message: "No se pudieron cargar las variables de entorno",
    description: "Environment tab generic error title",
  },
  "services.envErrorBody": {
    message: "Algo salió mal. Inténtalo de nuevo.",
    description: "Environment tab generic error body",
  },
  "services.envAdd": {
    message: "Añadir variable",
    description: "Environment tab button to open the add-variable form",
  },
  "services.envExport": {
    message: "Exportar",
    description:
      "Environment tab button that downloads all service variables as dotenv",
  },
  "services.envExportSuccess": {
    message: "Se descargó {file}",
    description:
      'Toast after Download .env saved the file, naming it, in Render\'s words ("Downloaded <file>", w4/771); {file} is the file name',
  },
  "services.envExportError": {
    message:
      "No se pudo exportar el entorno completo. No se descargó ningún archivo.",
    description:
      "Fail-closed toast when any environment value cannot be revealed",
  },
  "services.envEdit": {
    message: "Editar",
    description: "Environment row button to edit a variable's value",
  },
  "services.envDelete": {
    message: "Eliminar",
    description: "Environment row button to remove a variable",
  },
  "services.envValueFor": {
    message: "Valor de {name}",
    description:
      "Accessible name for a Value textbox once its Key is set (m101/t013)",
  },
  "services.envDeleteOne": {
    message: "Eliminar {name}",
    description:
      "Accessible name for a Delete button once its Key is set (m101/t013)",
  },
  "services.envSave": {
    message: "Guardar",
    description: "Environment add/edit form save button",
  },
  "services.envCancel": {
    message: "Cancelar",
    description: "Environment add/edit form cancel button",
  },
  "services.envKeyPlaceholder": {
    message: "NAME_OF_VARIABLE",
    description: "Environment add-variable key input placeholder",
  },
  "services.envValuePlaceholder": {
    message: "valor",
    description: "Environment value input placeholder",
  },
  "services.envGenerate": {
    message: "Generar",
    description: "Generate a cryptographically random environment value",
  },
  "services.envGeneratePlaceholder": {
    message: "Se genera de forma segura al guardar",
    description:
      "Environment value placeholder while server generation is selected",
  },
  "services.envInvalidKey": {
    message:
      "Usa hasta 253 letras, dígitos, puntos, guiones y guiones bajos; no “.” ni empezar con “..”.",
    description:
      "Environment add-variable validation message for an invalid key",
  },
  "services.envKeyRule": {
    message:
      "Las claves de las variables de entorno solo pueden contener letras, dígitos, '_', '-' o '.', y no pueden empezar por un dígito.",
    description:
      "Environment add-variable validation message: Render's key rule (no leading digit), in Render's words (w4/m739)",
  },
  "services.envKeySingle": {
    message: "La clave no puede ser un solo guion bajo ni un solo punto.",
    description:
      "Environment add-variable validation message: a key that is a lone _ or . (Render's rule, w4/m739)",
  },
  "services.envDeleteConfirmTitle": {
    message: "¿Quitar {key}?",
    description: "Environment delete-confirmation dialog title",
  },
  "services.envDeleteConfirmBody": {
    message: "El servicio se volverá a desplegar sin esta variable.",
    description: "Environment delete-confirmation dialog body",
  },
  "services.envRolloutNote": {
    message:
      "El servicio se está volviendo a desplegar para aplicar el cambio.",
    description:
      "Toast description after an env-var write (bex rolls the pods)",
  },
  "services.envSaveSuccess": {
    message: "{key} guardada",
    description: "Toast on a successful env-var add/update",
  },
  "services.envSaveError": {
    message: "No se pudo guardar {key}",
    description: "Toast on a failed env-var add/update",
  },
  "services.envDeleteSuccess": {
    message: "{key} quitada",
    description: "Toast on a successful env-var delete",
  },
  "services.envDeleteError": {
    message: "No se pudo quitar {key}",
    description: "Toast on a failed env-var delete",
  },
  "services.secretFilesTitle": {
    message: "Archivos secretos",
    description: "Environment tab secret-files section title",
  },
  "services.secretFilesDescription": {
    message:
      "Guarda archivos de texto plano con datos secretos (como un archivo .env o una clave privada). Accede a ellos durante las compilaciones y en tiempo de ejecución desde la raíz de tu app o desde /etc/secrets/<nombre-de-archivo>.",
    description:
      "Environment tab secret-files section description: Render's Secret Files card for a service that has its files during builds and at runtime (w4/m738)",
  },
  "services.secretFilesDescriptionBuild": {
    message:
      "Guarda archivos de texto plano con datos secretos (como un archivo .env o una clave privada). Accede a ellos durante las compilaciones desde la raíz de tu app o desde /etc/secrets/<nombre-de-archivo>.",
    description:
      "Secret Files description for a static site or a build source, which have their files during builds only, as Render's card says (w4/m738)",
  },
  "services.secretFilesDescriptionRuntime": {
    message:
      "Guarda archivos de texto plano con datos secretos (como un archivo .env o una clave privada). Accede a ellos en tiempo de ejecución desde la raíz de tu app o desde /etc/secrets/<nombre-de-archivo>.",
    description:
      "Secret Files description for an image service or a service a build source builds, which have their files at runtime only, as Render's card says (w4/m738)",
  },
  "services.secretFileColName": {
    message: "Nombre del archivo",
    description: "Secret-files table column header (file name)",
  },
  "services.secretFileColContent": {
    message: "Contenido",
    description: "Secret-files table column header (file body)",
  },
  "services.secretFileLoadError": {
    message: "No se pudo cargar el contenido de este archivo secreto.",
    description:
      "Toast when one secret file's contents cannot be read outside its dialog",
  },
  "services.secretFileRevealError": {
    message:
      "No se pudo cargar el contenido de este archivo secreto. Cierra el diálogo e inténtalo de nuevo.",
    description:
      "Shown in the secret-file dialog when reading the stored contents fails.",
  },
  "services.secretFilesEmptyTitle": {
    message: "Sin archivos secretos",
    description: "Secret-files empty-state title",
  },
  "services.secretFilesEmptyBody": {
    message: "Añade un archivo para montar contenido secreto en este servicio.",
    description: "Secret-files empty-state body",
  },
  "services.secretFilesUnavailableTitle": {
    message: "Archivos secretos no disponibles",
    description:
      "Secret-files state when the secret store is unconfigured (503)",
  },
  "services.secretFilesUnavailableBody": {
    message: "El almacén de secretos no está configurado en este despliegue.",
    description: "Secret-files unavailable-state body",
  },
  "services.secretFilesForbiddenTitle": {
    message: "No autorizado",
    description: "Secret-files state when the caller lacks permission (403)",
  },
  "services.secretFilesForbiddenBody": {
    message:
      "No tienes permiso para ver los archivos secretos de este servicio.",
    description: "Secret-files forbidden-state body",
  },
  "services.secretFilesErrorTitle": {
    message: "No se pudieron cargar los archivos secretos",
    description: "Secret-files generic error title",
  },
  "services.secretFilesErrorBody": {
    message: "Algo salió mal. Inténtalo de nuevo.",
    description: "Secret-files generic error body",
  },
  "services.secretFileAdd": {
    message: "Añadir archivo secreto",
    description: "Secret-files button to open the add-file form",
  },
  "services.secretFileNamePlaceholder": {
    message: "filename.ext",
    description: "Secret-files add-file name input placeholder",
  },
  "services.secretFileContentPlaceholder": {
    message: "contenido del archivo",
    description: "Secret-files content input placeholder",
  },
  "services.secretFileInvalidName": {
    message:
      "Usa hasta 253 letras, dígitos, puntos, guiones y guiones bajos; no “.” ni “..”.",
    description: "Secret-files add-file validation message for an invalid name",
  },
  "services.secretFileNameRule": {
    message:
      "Los nombres de archivo solo pueden contener letras, dígitos, '_', '-' o '.', y deben empezar por una letra o '.'.",
    description:
      "Secret-file name rule (starts with a letter or .), in Render's words: the validation message, and the neutral hint under a new row before the user types (w4/m739)",
  },
  "services.secretFileDeleteConfirmTitle": {
    message: "¿Quitar {name}?",
    description: "Secret-file delete-confirmation dialog title",
  },
  "services.secretFileDeleteConfirmBody": {
    message: "El servicio se volverá a desplegar sin este archivo.",
    description: "Secret-file delete-confirmation dialog body",
  },
  "services.secretFileSaveSuccess": {
    message: "{name} guardado",
    description: "Toast on a successful secret-file add/update",
  },
  "services.secretFileSaveError": {
    message: "No se pudo guardar {name}",
    description: "Toast on a failed secret-file add/update",
  },
  "services.secretFileDeleteSuccess": {
    message: "{name} quitado",
    description: "Toast on a successful secret-file delete",
  },
  "services.secretFileDeleteError": {
    message: "No se pudo quitar {name}",
    description: "Toast on a failed secret-file delete",
  },
  "services.envGroupsTitle": {
    message: "Grupos de entorno",
    description: "Environment tab env-groups section title",
  },
  "services.envGroupsDescription": {
    message:
      "Conjuntos reutilizables de variables de entorno y archivos secretos que puedes vincular a este y a otros servicios.",
    description: "Environment tab env-groups section description",
  },
  "services.envGroupsEmptyTitle": {
    message: "Sin grupos de entorno",
    description: "Env-groups empty-state title",
  },
  "services.envGroupsEmptyBody": {
    message: "Crea un grupo para compartir configuración entre servicios.",
    description: "Env-groups empty-state body",
  },
  "services.envGroupsUnavailableTitle": {
    message: "Grupos de entorno no disponibles",
    description: "Env-groups state when the secret store is unconfigured (503)",
  },
  "services.envGroupsUnavailableBody": {
    message: "El almacén de secretos no está configurado en este despliegue.",
    description: "Env-groups unavailable-state body",
  },
  "services.envGroupsForbiddenTitle": {
    message: "No autorizado",
    description: "Env-groups state when the caller lacks permission (403)",
  },
  "services.envGroupsForbiddenBody": {
    message: "No tienes permiso para ver los grupos de entorno.",
    description: "Env-groups forbidden-state body",
  },
  "services.envGroupsErrorTitle": {
    message: "No se pudieron cargar los grupos de entorno",
    description: "Env-groups generic error title",
  },
  "services.envGroupsErrorBody": {
    message: "Algo salió mal. Inténtalo de nuevo.",
    description: "Env-groups generic error body",
  },
  "services.envGroupCreateSubmit": {
    message: "Crear",
    description: "Env-groups create-group form submit button",
  },
  "services.envGroupNamePlaceholder": {
    message: "group-name",
    description: "Env-groups create-group name input placeholder",
  },
  "services.envGroupNameLabel": {
    message: "Nombre del grupo",
    description: "Env-groups create-group name input accessible label",
  },
  "services.envGroupInvalidName": {
    message: "Introduce un nombre de grupo.",
    description:
      "Env-groups create-group validation message for an invalid name",
  },
  "services.envGroupLinked": {
    message: "Vinculado",
    description:
      "Env-groups badge: this group is linked to the current service",
  },
  "services.envGroupWorkspaceScope": {
    message: "Espacio de trabajo",
    description: "Scope label for a workspace-scoped environment group",
  },
  "services.envGroupOutOfScope": {
    message:
      "Con alcance {groupScope}, pero este servicio está en {serviceScope}; sus variables y archivos se siguen aplicando.",
    description:
      "Notice on a linked group whose scope no longer matches the service (w4/m238)",
  },
  "services.envGroupOutOfScopeNoEnvironment": {
    message:
      "Con alcance {groupScope}, pero este servicio no tiene entorno; sus variables y archivos se siguen aplicando.",
    description:
      "Notice on a linked group scoped to an environment while the service has none (w4/m238)",
  },
  "services.envGroupEmptyContents": {
    message: "Aún no hay variables ni archivos.",
    description: "Env-groups: shown when a group has no vars or secret files",
  },
  "services.envGroupKeyOverridden": {
    message: "Anulada por la variable de entorno {key} del propio servicio",
    description:
      "Tooltip on a linked group's key badge when a service variable of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupFileOverridden": {
    message: "Anulado por el archivo secreto {name} del propio servicio",
    description:
      "Tooltip on a linked group's secret-file badge when a service secret file of the same name shadows it at runtime (service wins)",
  },
  "services.envGroupKeyShadowedByGroup": {
    message: "Reemplazada por {group}, que se creó más tarde",
    description:
      "Tooltip on a linked group's key badge when a MORE recently created linked group defines the same key and wins it",
  },
  "services.envGroupFileShadowedByGroup": {
    message: "Reemplazado por {group}, que se creó más tarde",
    description:
      "Tooltip on a linked group's secret-file badge when a MORE recently created linked group defines the same file name and wins it",
  },
  "services.envGroupOverriddenNote": {
    message:
      "Las claves tachadas están anuladas por las variables de entorno del propio servicio.",
    description:
      "Legend under a linked group's key list when at least one key is shadowed by a service variable",
  },
  "services.envGroupLink": {
    message: "Vincular",
    description: "Env-groups button: attach this group to the current service",
  },
  "services.envGroupUnlink": {
    message: "Desvincular",
    description:
      "Env-groups button: detach this group from the current service",
  },
  "services.envGroupUnlinkAria": {
    message: "Desvincular {name}",
    description:
      "Accessible name of an env-group row's Unlink button on the service Environment tab, naming the group (w4/537)",
  },
  "services.envGroupLinkChoiceAria": {
    message: "{choice}: {name}",
    description:
      "Accessible name of the Link control's face and of a suspended service's plain Link/Unlink button: the choice it shows, then the group it acts on (w4/m740, w4/537)",
  },
  "services.envGroupLinkOptionsAria": {
    message: "Más formas de vincular {name}",
    description:
      "Accessible name of the chevron that opens the Link control's other choices (w4/m740)",
  },
  "services.envGroupUnlinkOptionsAria": {
    message: "Más formas de desvincular {name}",
    description:
      "Accessible name of the chevron that opens the Unlink dialog's other choices (w4/m740)",
  },
  "services.envGroupUnlinkConfirmTitle": {
    message: "Desvincular grupo de entorno",
    description:
      'Title of the dialog an Unlink opens first, Render\'s "Unlink Environment Group" (w4/m740)',
  },
  "services.envGroupUnlinkConfirmBody": {
    message: "¿Seguro que quieres desvincular {name}?",
    description:
      "Body of the Unlink dialog, Render's; {name} is the group, shown bold (w4/m740)",
  },
  "services.linkChoiceRebuildDeploy": {
    message: "Vincular, recompilar y desplegar",
    description:
      "Link control choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.linkChoiceDeploy": {
    message: "Vincular y desplegar",
    description:
      "Link control choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.linkChoiceRebuild": {
    message: "Vincular y recompilar",
    description:
      "Link control choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.linkChoiceRebuildApply": {
    message: "Vincular, recompilar y aplicar en la próxima ejecución",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.linkChoiceApply": {
    message: "Vincular y aplicar en la próxima ejecución",
    description:
      "Link control choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.linkChoiceOnly": {
    message: "Solo vincular",
    description:
      "Link control choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.unlinkChoiceRebuildDeploy": {
    message: "Desvincular, recompilar y desplegar",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group, rebuilds the service and deploys it (w4/m740)",
  },
  "services.unlinkChoiceDeploy": {
    message: "Desvincular y desplegar",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group and deploys the build the service serves (a static site rebuilds) (w4/m740)",
  },
  "services.unlinkChoiceRebuild": {
    message: "Desvincular y recompilar",
    description:
      "Unlink dialog choice, Render's: a build source's choice: links (or unlinks) the group and builds the source (w4/m740)",
  },
  "services.unlinkChoiceRebuildApply": {
    message: "Desvincular, recompilar y aplicar en la próxima ejecución",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group, rebuilds, and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceApply": {
    message: "Desvincular y aplicar en la próxima ejecución",
    description:
      "Unlink dialog choice, Render's: a cron job's choice: links (or unlinks) the group and the next run uses it (w4/m740)",
  },
  "services.unlinkChoiceOnly": {
    message: "Solo desvincular",
    description:
      "Unlink dialog choice, Render's: links (or unlinks) the group with no deploy; the service takes it at its next deploy (w4/m740)",
  },
  "services.envGroupDelete": {
    message: "Eliminar",
    description: "Env-groups action: delete the group",
  },
  "services.envGroupDeleteConfirmTitle": {
    message: "¿Eliminar {name}?",
    description: "Env-group delete-confirmation dialog title",
  },
  "services.envGroupDeleteConfirmBody": {
    message:
      "El grupo se quita de todos los servicios a los que está vinculado. Esta acción no se puede deshacer.",
    description: "Env-group delete-confirmation dialog body",
  },
  "services.envGroupCreateSuccess": {
    message: "{name} creado",
    description: "Toast on a successful env-group create",
  },
  "services.envGroupCreateError": {
    message: "No se pudo crear {name}",
    description: "Toast on a failed env-group create",
  },
  "services.envGroupDeleteSuccess": {
    message: "Grupo eliminado",
    description: "Toast on a successful env-group delete",
  },
  "services.envGroupDeleteError": {
    message: "No se pudo eliminar el grupo",
    description: "Toast on a failed env-group delete",
  },
  "services.envGroupLinkSuccess": {
    message: "Grupo vinculado",
    description: "Toast on a successful env-group link",
  },
  "services.envGroupLinkError": {
    message: "No se pudo vincular el grupo",
    description: "Toast on a failed env-group link",
  },
  "services.envGroupUnlinkSuccess": {
    message: "Grupo desvinculado",
    description: "Toast on a successful env-group unlink",
  },
  "services.envGroupUnlinkError": {
    message: "No se pudo desvincular el grupo",
    description: "Toast on a failed env-group unlink",
  },
  "services.navSettings": {
    message: "Configuración",
    description: "Service-detail nav item (settings tab)",
  },
  "services.settingsNavigation": {
    message: "Secciones de configuración",
    description: "Accessible label for the service settings section navigation",
  },
  "services.settingsDescription": {
    message:
      "Configura el nombre, el tamaño de instancia y otros ajustes de este servicio.",
    description: "Settings tab card description",
  },
  "services.generalTitle": {
    message: "General",
    description:
      "Settings tab: first card heading, Render's 'General' section (w5/m52)",
  },
  "services.dataCenterHint": {
    message:
      "Dónde se ejecuta tu servicio. Todos los recursos de bex se ejecutan en este centro de datos, sea cual sea la región con la que se crearon.",
    description:
      "Hint under the service Settings → General card's read-only Data center row, which replaces Render's Region row (w10/m1021, ADR128)",
  },
  "services.editRowSave": {
    message: "Guardar cambios",
    description:
      "Shared editable-field row: save button shown while editing (Render parity)",
  },
  "services.editRowCancel": {
    message: "Cancelar",
    description: "Shared editable-field row: cancel button shown while editing",
  },
  "services.editRowOptional": {
    message: "Opcional",
    description:
      "Shared editable-field row: badge next to a label for an optional field",
  },
  "services.displayNameLabel": {
    message: "Nombre del servicio",
    description:
      "Settings tab row label for the mutable human-facing service name",
  },
  "services.displayNameHint": {
    message:
      "El ID del servicio sigue siendo {id}; las URL y la infraestructura no cambian.",
    description:
      "Settings tab explanation that a display-name change preserves identity",
  },
  "services.displayNameEdit": {
    message: "Editar nombre del servicio",
    description: "Accessible label for the service-name edit button",
  },
  "services.displayNameSuccess": {
    message: "Servicio renombrado a “{name}”.",
    description: "Toast after setDisplayName succeeds",
  },
  "services.displayNameCleared": {
    message: "Nombre personalizado del servicio borrado.",
    description: "Toast after clearing displayName",
  },
  "services.displayNameRefreshFailed": {
    message:
      "Renombrado a “{name}”, pero esta página no pudo actualizarse. Inténtalo de nuevo o recarga para ver el nombre guardado.",
    description:
      "Warning after a service rename committed but the page could not re-read the saved name; offers Try again",
  },
  "services.displayNameUnpublished": {
    message:
      "El nuevo nombre se guardó, pero esta página aún no pudo mostrarlo. Usa Intentar de nuevo en el aviso o recarga antes de volver a editarlo.",
    description:
      "Why the service name row is locked after a rename saved but its re-read failed",
  },
  "services.displayNameError": {
    message: "No se pudo renombrar el servicio. Inténtalo de nuevo.",
    description: "Toast after setDisplayName fails",
  },
  "services.settingsInstanceType": {
    message: "Plan de cómputo",
    description: "Settings tab row label for the App's current plan/tier",
  },
  "services.settingsNoInstanceType": {
    message: "Sin plan de cómputo definido",
    description: "Settings tab state for an untiered (bare-CR) App",
  },
  "services.settingsUpdate": {
    message: "Actualizar",
    description: "Settings tab link to the compute-plan picker",
  },
  "services.settingsMaxShutdownDelay": {
    message: "Retraso máximo de apagado",
    description: "Settings row label for the graceful SIGTERM window",
  },
  "services.settingsMaxShutdownDelayHint": {
    message:
      "Espera de 1 a 300 segundos tras SIGTERM antes de forzar la detención del proceso (por defecto 30).",
    description: "Settings row help for the shutdown-delay range",
  },
  "services.maxShutdownDelayDiskReason": {
    message:
      "No puedes cambiar el retraso de apagado de un servicio con un disco persistente.",
    description:
      "Settings hint replacing the range on a service with a disk (Render's rule, render.com/docs/disks); a link to the Disk tab follows",
  },
  "services.maxShutdownDelayDiskLink": {
    message: "Ver disco",
    description:
      "Link after maxShutdownDelayDiskReason to the service's Disk tab",
  },
  "services.maxShutdownDelayEdit": {
    message: "Editar retraso máximo de apagado",
    description: "Accessible label for the shutdown-delay edit button",
  },
  "services.maxShutdownDelaySuccess": {
    message:
      "Retraso máximo de apagado actualizado. Se inició un nuevo despliegue.",
    description: "Toast after setMaxShutdownDelay succeeds",
  },
  "services.maxShutdownDelayRangeError": {
    message: "Introduce un número entero de segundos entre {min} y {max}.",
    description:
      "Inline validation message for a max shutdown delay outside 1–300 or not a whole number (w4/494)",
  },
  "services.maxShutdownDelayError": {
    message: "No se pudo actualizar el retraso máximo de apagado.",
    description: "Toast after setMaxShutdownDelay fails",
  },
  "services.settingsHealthChecksTitle": {
    message: "Comprobaciones de estado",
    description: "Settings tab: Health Checks section card title",
  },
  "services.settingsHealthChecksDescription": {
    message:
      "Configura la ruta HTTP que bex consulta periódicamente para supervisar tu servicio.",
    description: "Settings tab: Health Checks section card description",
  },
  "services.settingsHealthCheckPath": {
    message: "Ruta de comprobación de estado",
    description: "Settings tab: health-check path row label",
  },
  "services.settingsHealthCheckPathHint": {
    message:
      "Una ruta HTTP que bex consulta para decidir si tu servicio está en buen estado; debe responder 2xx o 3xx en 5 segundos, y 60 segundos de fallos consecutivos reinician la instancia: apúntala a una ruta barata. Déjala vacía para comprobar solo que el proceso escucha en su puerto, la opción adecuada cuando el servicio no tiene una ruta barata que devuelva 2xx.",
    description: "Settings tab: health-check path row hint text",
  },
  "services.settingsHealthCheckPathPlaceholder": {
    message: "Vacía: comprobar solo el puerto",
    description: "Settings tab: health-check path input placeholder",
  },
  "services.settingsHealthCheckPathEdit": {
    message: "Editar ruta de comprobación de estado",
    description:
      "Settings tab: accessible label for the health-check path edit-pencil button",
  },
  "services.healthCheckPathSuccess": {
    message:
      "Ruta de comprobación de estado actualizada. Se inició un nuevo despliegue.",
    description: "Toast after setHealthCheckPath succeeds",
  },
  "services.healthCheckPathError": {
    message: "No se pudo actualizar la ruta de comprobación de estado.",
    description: "Toast after setHealthCheckPath fails",
  },
  "services.settingsPortTitle": {
    message: "Puerto",
    description: "Settings tab: Port section card title",
  },
  "services.settingsPortDescription": {
    message:
      "El puerto en el que escucha tu contenedor. bex dirige el tráfico hacia él y lo inyecta como $PORT.",
    description: "Settings tab: Port section card description",
  },
  "services.settingsPort": {
    message: "Puerto",
    description: "Settings tab: service port row label",
  },
  "services.settingsPortHint": {
    message:
      "El puerto en el que escucha tu contenedor (por defecto {port}). bex dirige el tráfico hacia él y lo inyecta como $PORT. Una variable de entorno PORT en el servicio lo anula, como en Render. Guardar inicia un nuevo despliegue y reinicia las instancias.",
    description: "Settings tab: service port row hint text",
  },
  "services.settingsPortDetected": {
    message: "Detectado: {port}",
    description:
      "Settings tab: port placeholder for a service whose serving port bex detected from the listener its process binds, while it names no port of its own (w8/338)",
  },
  "services.settingsPortDetectedHint": {
    message:
      "bex detectó que tu servicio escucha en el puerto {port} y dirige el tráfico hacia él. $PORT sigue siendo {defaultPort}, como en Render. Introduce un puerto para fijarlo: bex dirigirá el tráfico hacia él y lo inyectará como $PORT. Guardar inicia un nuevo despliegue y reinicia las instancias.",
    description:
      "Settings tab: service port row hint for a service serving on a detected port; PORT stays the default (w8/177, w8/267, w8/338)",
  },
  "services.settingsPortImageHint": {
    message:
      "Este servicio toma sus puertos de las instrucciones EXPOSE de su imagen. Definir un puerto aquí selecciona el listener principal (el puerto al que bex dirige el tráfico, comprueba el estado e inyecta como $PORT), mientras que los demás puertos TCP declarados por la imagen siguen publicados. Bórralo para volver a usar el puerto de la imagen. Guardar inicia un nuevo despliegue y reinicia las instancias.",
    description:
      "Settings tab: service port row hint for an image-port service (a Docker-built or prebuilt-image web or private service) whose ports come from its image's EXPOSE instructions; a blank port returns it to the image's (w6/m148, w4/m243, w4/m323)",
  },
  "services.settingsPortEdit": {
    message: "Editar puerto",
    description:
      "Settings tab: accessible label for the service port edit-pencil button",
  },
  "services.portRangeError": {
    message: "Introduce un puerto entre {min} y {max}.",
    description:
      "Validation message for a port outside the range the container can bind",
  },
  "services.portSuccess": {
    message: "Puerto actualizado. Se está desplegando una nueva versión.",
    description: "Toast after setPort succeeds",
  },
  "services.portError": {
    message: "No se pudo actualizar el puerto.",
    description: "Toast after setPort fails",
  },
  "services.settingsNotificationsTitle": {
    message: "Notificaciones",
    description: "Settings tab: Notifications section card title",
  },
  "services.settingsNotificationsDescription": {
    message:
      "Elige qué notificaciones de despliegue recibir para este servicio.",
    description: "Settings tab: Notifications section card description",
  },
  "services.notificationsLabel": {
    message: "Notificaciones del servicio",
    description: "Settings tab: service notification policy label",
  },
  "services.notificationsHint": {
    message:
      "Elige las notificaciones que recibirás para tu servicio. Esta opción anula la configuración predeterminada de tu espacio de trabajo.",
    description:
      "Settings tab: the service notification row's help, Render's words for every type but a cron job (w1/m1125)",
  },
  "services.notificationsLabelCron": {
    message: "Notificaciones del Cron Job",
    description:
      "Settings tab: a cron job's notification row label, Render's \"Cron Job Notifications\" (w1/m1125)",
  },
  "services.notificationsHintCron": {
    message:
      "Elige las notificaciones que recibirás para tu Cron Job. Esta opción anula la configuración predeterminada de tu espacio de trabajo.",
    description:
      "Settings tab: a cron job's notification row help, Render's words (w1/m1125)",
  },
  "services.notificationsEdit": {
    message: "Editar notificaciones del servicio",
    description: "Accessible label for the service-notifications edit button",
  },
  "services.notificationsEditCron": {
    message: "Editar notificaciones del Cron Job",
    description:
      "Accessible label for a cron job's notification row edit button (w1/m1125)",
  },
  "services.notificationsOptionDefault": {
    message: "Usar el valor predeterminado del espacio de trabajo ({level})",
    description:
      "Service notification option: inherit workspace default; {level} is the workspace's saved level (e.g. Only failure notifications)",
  },
  "services.notificationsOptionDefaultUnknown": {
    message: "Usar el valor predeterminado del espacio de trabajo",
    description:
      "Service notification option: inherit workspace default, while the workspace level is loading or unreadable",
  },
  "services.notificationsOptionAll": {
    message: "Todas las notificaciones",
    description: "Service notification option: all lifecycle mail",
  },
  "services.notificationsOptionFailure": {
    message: "Solo notificaciones de fallos",
    description: "Service notification option: failures only",
  },
  "services.notificationsOptionNone": {
    message: "Ninguna",
    description: "Service notification option: no mail",
  },
  "services.notificationsSuccess": {
    message: "Configuración de notificaciones del servicio actualizada.",
    description: "Toast after notification policy update succeeds",
  },
  "services.notificationsError": {
    message:
      "No se pudo actualizar la configuración de notificaciones del servicio.",
    description: "Toast after notification policy update fails",
  },
  "services.notifyOnFailLabel": {
    message: "Notificaciones de fallos de despliegue",
    description: "Settings tab: notifyOnFail row label",
  },
  "services.notifyOnFailHint": {
    message:
      "Por defecto se respeta la preferencia de notificaciones de cada miembro; puedes forzarla a activada o desactivada solo para este servicio.",
    description: "Settings tab: notifyOnFail row hint text",
  },
  "services.notifyOnFailOptionDefault": {
    message: "Usar la preferencia del miembro",
    description: "notifyOnFail select option: default",
  },
  "services.notifyOnFailOptionNotify": {
    message: "Notificar siempre",
    description: "notifyOnFail select option: notify",
  },
  "services.notifyOnFailOptionIgnore": {
    message: "No notificar nunca",
    description: "notifyOnFail select option: ignore",
  },
  "services.notifyOnFailSuccess": {
    message: "Configuración de notificaciones actualizada.",
    description: "Toast after setNotifyOnFail succeeds",
  },
  "services.notifyOnFailError": {
    message: "No se pudo actualizar la configuración de notificaciones.",
    description: "Toast after setNotifyOnFail fails",
  },
  "services.planPickerTitle": {
    message: "Plan de cómputo",
    description:
      "Accessible name of the Compute section's plan cards, shown after Edit (w6/m483)",
  },
  "services.computeTitle": {
    message: "Cómputo",
    description:
      "Compute page: title of the section holding the service's compute plan (Render: 'Under Compute, click Edit', w6/m483)",
  },
  "services.computeStaticSiteNoPlan": {
    message:
      "Un Static Site no ejecuta ninguna instancia de cómputo, así que no tiene plan de cómputo.",
    description:
      "Compute page: a static site's Compute section in place of its plan and Edit; bex-api refuses a static site a plan (w4/840)",
  },
  "services.computePlanEdit": {
    message: "Editar",
    description:
      "Compute section button that opens the compute plan cards (w6/m483)",
  },
  "services.planPickerFreeGroup": {
    message: "Gratuito",
    description:
      "Plan-picker section label separating the Free tier from paid tiers",
  },
  "services.planPickerFreeSmtp": {
    message:
      "Los servicios gratuitos no pueden enviar correo por los puertos SMTP 25, 465 ni 587.",
    description:
      "Plan picker note under the Free group: free instances are refused outbound SMTP, as on Render (w8/m127)",
  },
  "services.planPickerFreeLimits": {
    message:
      "Las instancias gratuitas entran en reposo tras periodos de inactividad. No admiten acceso SSH, escalado, trabajos puntuales ni discos persistentes.",
    description:
      "Render's Free note on the web service plan pickers (its `freePlanNotice` for servers, without Render's \"one-off jobs\", which bex does not offer): beside the Free group's SMTP note on the Compute page, above the plan list on the create page with Free chosen (w4/m727)",
  },
  "services.freeSpinDownNotice": {
    message:
      "Tu instancia gratuita entrará en reposo por inactividad, lo que puede retrasar las solicitudes 50 segundos o más.",
    description:
      "Render's notice at the top of a Free, not suspended web service's Events and Deploys pages (component `qN` in Render's dashboard bundle, w4/m727)",
  },
  "services.freeSpinDownUpgrade": {
    message: "Mejorar ahora",
    description:
      "The spin-down notice's action, Render's \"Upgrade now\": opens the service's Compute page (w4/m727)",
  },
  "services.freeUsageNotice": {
    message: "Consulta tu {link}.",
    description:
      "Render's notice on a Free service's Settings → General, under its compute plan. {link} is services.freeUsageNoticeLink, a link to the Billing page's included usage. Render's sentence goes on \", or learn about free service limits\" with a link to its Free docs page, which bex's docs do not have yet (w4/m727)",
  },
  "services.freeUsageNoticeLink": {
    message: "uso gratuito restante",
    description:
      "The link in services.freeUsageNotice, Render's \"remaining free usage\": the Billing page's included usage (w4/m727)",
  },
  "services.planPickerPaidSmtp": {
    message:
      "Los servicios de pago pueden enviar correo por el puerto 587 o 2525 con STARTTLS. Los puertos 25 y 465 no están disponibles en ningún plan.",
    description:
      "Plan picker note under the Paid group: outbound SMTP ports paid services may use (w8/m127)",
  },
  "services.planPickerLegacyFreeWorker": {
    message:
      "Este Background Worker está en el plan gratuito, que ya no pueden usar los Background Workers. Sigue en ejecución. Al elegir un plan de cómputo de pago sale del plan gratuito y no puede volver.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredWorker": {
    message:
      "Este Background Worker no tiene plan de cómputo, y los Background Workers ya no pueden usar el plan gratuito. Sigue en ejecución. Elige un plan de cómputo de pago para asignarle uno.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreePrivateService": {
    message:
      "Este Private Service está en el plan gratuito, que ya no pueden usar los Private Services. Sigue en ejecución. Al elegir un plan de cómputo de pago sale del plan gratuito y no puede volver.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredPrivateService": {
    message:
      "Este Private Service no tiene plan de cómputo, y los Private Services ya no pueden usar el plan gratuito. Sigue en ejecución. Elige un plan de cómputo de pago para asignarle uno.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerLegacyFreeCronJob": {
    message:
      "Este Cron Job está en el plan gratuito, que ya no pueden usar los Cron Jobs. Sigue en ejecución. Al elegir un plan de cómputo de pago sale del plan gratuito y no puede volver.",
    description:
      "Plan picker notice: this legacy service type is still on Free, which is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerUntieredCronJob": {
    message:
      "Este Cron Job no tiene plan de cómputo, y los Cron Jobs ya no pueden usar el plan gratuito. Sigue en ejecución. Elige un plan de cómputo de pago para asignarle uno.",
    description:
      "Plan picker notice: this service type has no compute plan, and Free is no longer offered to it (ADR030 §7)",
  },
  "services.planPickerPaidGroup": {
    message: "De pago",
    description: "Plan-picker section label for the paid tier ladder",
  },
  "services.planCurrent": {
    message: "Actual",
    description:
      "Plan picker: badge on the instance type the service is on now",
  },
  "services.planPickerCancel": {
    message: "Cancelar",
    description: "Plan-picker footer button: discard the selection",
  },
  "services.planPickerSave": {
    message: "Guardar",
    description:
      'Compute section footer button: confirm the plan change ("Select a new compute plan and click Save", render.com/docs/compute-plans)',
  },
  "services.reviewComputeLead": {
    message: "Revisa tu selección de cómputo.",
    description:
      "Service and cron job plan review: the lead of a compute plan change's review (Render's copy, w3/132)",
  },
  "services.reviewAdditionalInstances": {
    message: "Instancias adicionales",
    description:
      "Service plan review: label of the line item pricing every fixed instance beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_one": {
    message: "{count} instancia",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_many": {
    message: "{count} de instancias",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewInstanceCount_other": {
    message: "{count} instancias",
    description:
      "Service plan review: the Additional instances line's figure, the count of instances beyond the first (Render's copy, w3/132)",
  },
  "services.reviewUpdateCompute": {
    message: "Actualizar cómputo",
    description:
      "Service and cron job plan review: the button that applies a compute plan change (Render's copy, w3/132)",
  },
  "services.reviewPreDeployDisabled": {
    message:
      "Cambiar al plan de cómputo Gratuito desactivará el comando previo al despliegue de tu servicio (disponible solo en planes de cómputo de pago).",
    description:
      "Service plan review: the warning shown when a paid service with a pre-deploy command moves to Free, which clears the command (Render's copy, its ServerUpdatePlan dialog, w4/762)",
  },
  "services.instanceTypePausedReason": {
    message:
      "“{name}” no está disponible temporalmente; elige {largest} o un plan de cómputo menor.",
    description:
      "A paused compute plan's tooltip and screen-reader reason, composed in the dashboard's language from the tier and the largest still offered; matches bex-api's English unavailableReason (w4/552)",
  },
  "services.createFieldPlanCronHint": {
    message:
      "Un Cron Job se factura por segundo mientras se ejecuta. El cargo mínimo es de ${minimum} al mes por Cron Job.",
    description:
      "Under the create form's compute plans for a cron job, which are priced per minute of run time (w4/546); minimum is the cron job minimum in USD without the currency symbol (w9/m448)",
  },
  "services.planPickerSuccess": {
    message: "Plan de cómputo actualizado a {name}",
    description: "Toast on a successful plan change",
  },
  "services.planPickerError": {
    message: "No se pudo actualizar el plan de cómputo. Inténtalo de nuevo.",
    description: "Toast on a failed plan change",
  },
  "services.planPickerErrorTitle": {
    message: "No se pudieron cargar los planes de cómputo",
    description: "Plan-picker error state title (instanceTypes query failed)",
  },
  "services.planPickerErrorBody": {
    message:
      "Falló la solicitud a bex-api. Comprueba tu conexión y vuelve a intentarlo.",
    description: "Plan-picker error state body",
  },
  "services.domainsTitle": {
    message: "Dominios personalizados",
    description: "Settings tab custom-domains section title",
  },
  "services.domainsDescription": {
    message:
      "Apunta a este servicio los dominios personalizados de tu propiedad.",
    description: "Settings tab custom-domains section description",
  },
  "services.domainColName": {
    message: "Nombre",
    description: "Custom-domains table column header (the FQDN)",
  },
  "services.domainColVerified": {
    message: "Estado de verificación",
    description: "Custom-domains table column header (DNS verification)",
  },
  "services.domainColCertificate": {
    message: "Estado del certificado",
    description:
      "Custom-domains table column header (TLS certificate serving state)",
  },
  "services.domainColActions": {
    message: "Acciones",
    description:
      "Custom-domains table actions column header (screen-reader only)",
  },
  "services.domainVerified": {
    message: "Verificado",
    description:
      "Custom-domains status badge: DNS or TLS verification is complete",
  },
  "services.domainWaitingForDns": {
    message: "Esperando el DNS",
    description:
      "Custom-domains Verified Status badge while the traffic DNS record does not point at the service yet (Render's word, w4/m968)",
  },
  "services.domainVerificationError": {
    message: "Error de verificación",
    description:
      "Custom-domains Verified Status badge once a check found a conflicting record or left the domain unverified (Render's word, w4/m968)",
  },
  "services.domainWaitingForVerification": {
    message: "Esperando la verificación",
    description:
      "Custom-domains Certificate Status badge while the domain's DNS is not verified (Render's word, w4/m968)",
  },
  "services.domainCertPending": {
    message: "Certificado pendiente",
    description:
      "Custom-domains Certificate Status badge while the TLS certificate is being issued (Render's word, w4/m968)",
  },
  "services.domainCertIssued": {
    message: "Certificado emitido",
    description:
      "Custom-domains Certificate Status badge once the TLS certificate is issued (Render's word, w4/m968)",
  },
  "services.domainCertError": {
    message: "Error de certificado",
    description:
      "Custom-domains Certificate Status badge when TLS issuance failed (Render's word, w4/m968)",
  },
  "services.domainVerify": {
    message: "Verificar",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button, on an unverified domain (Render's word, w4/m968)",
  },
  "services.domainRetryVerification": {
    message: "Reintentar verificación",
    description:
      "Tooltip of a custom domain's Verify control and the DNS details' button once verification or the certificate failed (Render's words, w4/m968)",
  },
  "services.domainVerifying": {
    message: "Verificando...",
    description:
      "Tooltip of a custom domain's Verify control while its check runs (Render's word, w4/m968)",
  },
  "services.domainVerifyAria": {
    message: "{action} ({domain})",
    description:
      "Accessible name of a custom domain's Verify control: its tooltip (Verify, Retry Verification or Verifying...) and the domain it checks (w4/m968)",
  },
  "services.domainViewDnsDetails": {
    message: "Ver detalles de DNS",
    description:
      "Custom-domain row menu item that opens the domain's DNS details (Render's words, w4/m968)",
  },
  "services.domainRemove": {
    message: "Quitar dominio",
    description:
      "Custom-domain row menu item that removes the domain; absent on the redirecting half of a www/apex pair (Render's words, w4/m968)",
  },
  "services.domainDnsRecordsTitle": {
    message: "Registros DNS del dominio personalizado",
    description:
      "Title of a verified custom domain's DNS details dialog (Render's words, w4/m968)",
  },
  "services.domainDnsVerifyTitle": {
    message: "Añadir dominio personalizado",
    description:
      "Title of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainDnsVerifyDescription": {
    message: "Verifica un dominio nuevo para tu servicio.",
    description:
      "Description of the Add Custom Domain dialog and of an unverified custom domain's DNS details (Render's words, w4/m968, w4/m989)",
  },
  "services.domainClose": {
    message: "Cerrar",
    description:
      "Button closing a custom domain's DNS details dialog (w4/m968)",
  },
  "services.domainNotVerifiedNotice": {
    message: "No pudimos verificar {name}",
    description:
      "DNS details notice once a check left the domain unverified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCheckRecords": {
    message:
      "Comprueba que tus registros DNS sean correctos y sigue las instrucciones especiales para {aaaa} y {caa}.",
    description:
      "DNS details troubleshooting line; aaaa and caa are links to the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainAaaaRecords": {
    message: "registros AAAA",
    description:
      "Link text inside services.domainCheckRecords to the docs on AAAA records (w4/m968)",
  },
  "services.domainCaaRecords": {
    message: "registros CAA",
    description:
      "Link text inside services.domainCheckRecords to the docs on CAA records (w4/m968)",
  },
  "services.domainPropagationSupport": {
    message:
      "Los cambios de DNS pueden tardar 24 horas o más en {propagate}. Si el problema persiste, {support}.",
    description:
      "DNS details troubleshooting line after a failed check (Render's words, w4/m968)",
  },
  "services.domainPropagateLink": {
    message: "propagarse",
    description:
      "Link text for {propagate} in the DNS details line; opens the custom-domains docs section on speeding up verification (w4/848)",
  },
  "services.domainPropagation": {
    message: "Los cambios de DNS pueden tardar 24 horas o más en propagarse.",
    description:
      "DNS details notice, in bold, while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainReturnAnyTime": {
    message:
      "Puedes volver a esta página en cualquier momento para completar la verificación.",
    description:
      "DNS details notice while a domain waits for its DNS (Render's words, w4/m968)",
  },
  "services.domainVerifiedNotice": {
    message: "Verificamos {name}",
    description:
      "DNS details notice once the domain is verified; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertFailedNotice": {
    message: "No pudimos emitir un certificado para {name}",
    description:
      "DNS details notice when TLS issuance failed; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuingNotice": {
    message: "Estamos emitiendo un certificado para {name}",
    description:
      "DNS details notice while the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainCertIssuedNotice": {
    message: "Emitimos un certificado para {name}",
    description:
      "DNS details notice once the TLS certificate is issued; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainReadDocs": {
    message: "Leer la documentación",
    description:
      "Button in a DNS details notice that opens the custom-domains docs (Render's words, w4/m968)",
  },
  "services.domainRemoveTitle": {
    message: "Quitar dominio personalizado",
    description:
      "Title and confirm button of the typed custom-domain removal (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingSupport": {
    message:
      "Por favor, {support} antes de quitar este dominio si su verificación está tardando más de lo esperado.",
    description:
      "Removal dialog, an unverified domain: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveVerifyingDelay": {
    message:
      "Verificar tus registros DNS puede tardar 24 horas o más. Quitar el dominio y volver a añadirlo puede retrasar este proceso.",
    description:
      "Removal dialog, an unverified domain: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingSupport": {
    message:
      "Por favor, {support} antes de quitar este dominio si su certificado TLS está tardando más de lo esperado.",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: first line (Render's words, w4/m968)",
  },
  "services.domainRemoveIssuingDelay": {
    message:
      "Emitir tu certificado puede tardar una hora o más. Quitar el dominio y volver a añadirlo puede retrasar este proceso.",
    description:
      "Removal dialog, a verified domain whose certificate is not issued: second line (Render's words, w4/m968)",
  },
  "services.domainRemoveConfirmNamed": {
    message: "¿Seguro que quieres quitar el dominio {name}?",
    description:
      "Removal dialog, a domain not yet serving: last line; name is the domain, in bold (Render's words, w4/m968)",
  },
  "services.domainRemoveStopsServing": {
    message: "bex dejará de atender todas las solicitudes de {name}.",
    description:
      "Removal dialog, a domain with an issued certificate: first line; name is the domain, in bold (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveConfirm": {
    message: "¿Seguro que quieres quitar este dominio?",
    description:
      "Removal dialog, a domain with an issued certificate: last line (Render's words, w4/m968)",
  },
  "services.domainRemovePartner": {
    message: "{sibling}, que redirige a este dominio, se quita junto con él.",
    description:
      "Removal dialog, a domain whose auto-added www/apex partner redirects to it: bex-api removes the partner too; sibling is the partner, in bold (w4/m968)",
  },
  "services.domainRemoveDnsAdvice": {
    message:
      "Por motivos de seguridad, te recomendamos quitar también todos los registros DNS de este dominio que apunten a bex.",
    description:
      "Removal dialog: the advice to remove the domain's DNS records (Render's words with bex for Render, w4/m968)",
  },
  "services.domainRemoveSudoPrompt": {
    message: "Escribe {phrase} a continuación para confirmar.",
    description:
      "Removal dialog: the instruction naming the exact sudo remove <name> phrase (rendered bold by SudoCommandField, w4/m968)",
  },
  "services.domainCertRefreshRequested": {
    message: "Se solicitó renovar el certificado de {name}",
    description:
      "Toast when Verify on a verified domain asked for its certificate again (Render's words, w4/m968)",
  },
  "services.domainCertRefreshError": {
    message:
      "No pudimos renovar el certificado de {name}. ¿Quieres intentarlo de nuevo?",
    description:
      "Toast when Verify on a verified domain failed (Render's words, w4/m968)",
  },
  "services.domainsLoadError": {
    message:
      "Lo sentimos, no pudimos cargar los dominios personalizados de este servicio. Actualiza la página para intentarlo de nuevo.",
    description:
      "Custom-domains section when the list cannot be read (Render's words, w4/m968)",
  },
  "services.domainActionsMenu": {
    message: "Acciones de {domain}",
    description: "Accessible label for the per-domain actions trigger",
  },
  "services.domainCancel": {
    message: "Cancelar",
    description: "Custom-domains dialog cancel button",
  },
  "services.domainAdd": {
    message: "Añadir dominio personalizado",
    description: "Custom-domains button to open the add-domain dialog",
  },
  "services.domainPlaceholder": {
    message: "www.example.com",
    description: "Add-domain FQDN input placeholder",
  },
  "services.domainInvalid": {
    message: "Debe ser un nombre de dominio válido",
    description:
      "Add Custom Domain validation message for a name that is not a domain (Render's words, w4/m989)",
  },
  "services.domainAddButton": {
    message: "Añadir dominio",
    description: "Add-domain dialog submit button",
  },
  "services.domainStepChooseName": {
    message: "Elige el nombre de dominio",
    description:
      "First step of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepAddDns": {
    message: "Añade los registros DNS",
    description:
      "Second step of the Add Custom Domain stepper, shown in an unverified domain's DNS details (Render's words, w4/m989)",
  },
  "services.domainSetupProgress": {
    message: "Progreso de la configuración del dominio",
    description:
      "Accessible name of the Add Custom Domain stepper (Render's words, w4/m989)",
  },
  "services.domainStepCompleted": {
    message: "Completado",
    description:
      "Screen-reader note after a completed step of the Add Custom Domain stepper (w4/m989)",
  },
  "services.domainNameLabel": {
    message: "Nombre de dominio",
    description:
      "Label of the Add Custom Domain dialog's field (Render's words, w4/m989)",
  },
  "services.domainRequired": {
    message: "Obligatorio",
    description:
      "Add Custom Domain validation message for an empty field (Render's word, w4/m989)",
  },
  "services.domainRedirectPreview": {
    message: "bex {redirect} {from} a {to}",
    description:
      "Add Custom Domain dialog, before submit, for an apex or www name: the www/apex redirect the add will create; redirect is services.domainRedirectLink, linked to the custom-domains docs, and from and to are domain names (Render's words with bex for Render, w4/m989)",
  },
  "services.domainRedirectLink": {
    message: "redirigirá",
    description:
      "The linked verb inside services.domainRedirectPreview (Render's word, w4/m989)",
  },
  "services.domainPairRecords": {
    message:
      "Para verificar tu dominio raíz y el subdominio {www}, necesitamos que añadas estos dos registros DNS.",
    description:
      "DNS details of a www/apex pair not yet verified: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainPairRecordsVerified": {
    message:
      "Verificamos tu dominio raíz y el subdominio {www} con estos dos registros DNS.",
    description:
      "DNS details of a verified www/apex pair: the line above both domains' records; www is the word www in code style (Render's words, w4/m989)",
  },
  "services.domainSearch": {
    message: "Buscar dominios",
    description:
      "Custom Domains list: the search field's placeholder and name (Render's words, w4/m989)",
  },
  "services.domainSearchClear": {
    message: "Borrar búsqueda",
    description:
      "Custom Domains list: the search field's clear button, for assistive tech (w4/m989)",
  },
  "services.domainNoMatch": {
    message: "Ningún dominio coincide con tu búsqueda.",
    description:
      "Custom Domains list when the search matches no domain (Render's words, w4/m989)",
  },
  "services.domainResetSearch": {
    message: "Restablecer búsqueda",
    description:
      "Custom Domains list: the link that clears a search that matched nothing (Render's words, w4/m989)",
  },
  "services.domainAddPairSuccess": {
    message: "Se añadieron {name} y {sibling}",
    description:
      "Toast on a custom-domain add that auto-paired its www/apex sibling (w4/618)",
  },
  "services.domainAddSuccess": {
    message: "Se añadió {name}",
    description: "Toast on a successful custom-domain add",
  },
  "services.domainAddError": {
    message: "No se pudo añadir {name}",
    description: "Toast on a failed custom-domain add",
  },
  "services.domainAddConflict": {
    message: "{name} ya lo usa otro servicio",
    description:
      "Toast when a custom-domain add is rejected because the host is registered on another service (409)",
  },
  "services.domainAddConflictHolder": {
    message:
      "Este dominio ya está en uso en {service}. Elimínalo de ese servicio e inténtalo de nuevo.",
    description:
      "Inline error in the Add Custom Domain dialog when another service in the workspace already holds the domain (Render's sentence); {service} is that service's name, linked to its page",
  },
  "services.domainAddReserved": {
    message: "{name} es un nombre de host reservado de la plataforma",
    description:
      "Toast when a custom-domain add is rejected because the host is a platform-owned name (400)",
  },
  "services.domainAddOwnPlatformHost": {
    message:
      "{name} ya es el subdominio de plataforma de este servicio, por lo que no se puede añadir como dominio personalizado",
    description:
      "Toast when a custom-domain add names the service's own platform subdomain (400 CUSTOM_DOMAIN_OWN_PLATFORM_HOST, w4/558)",
  },
  "services.domainAddPaymentRequired": {
    message:
      "{name} superaría los dominios personalizados que incluye tu plan. Añade un método de pago para añadirlo.",
    description:
      "Inline error in the Add Custom Domain dialog when the add would be charged past the plan's included custom domains and the workspace has no payment method (402 payment_info_required, w33/m919); followed by an Open Billing link",
  },
  "services.domainLimitBanner": {
    message:
      "Has usado {used} {customDomains} incluidos en el plan de tu workspace.",
    description:
      "Render's Custom Domains usage line once every included domain is used (w4/m967); {used} is the bold 'N / N', {customDomains} the linked domainLimitDocsLink",
  },
  "services.domainLimitBannerExtra": {
    message:
      "Has usado {used} {customDomains} incluidos en el plan de tu workspace, más {extra} adicionales.",
    description:
      "Usage line with domains past the plan while bex charges none for them (w4/m967); {extra} is how many more, bold",
  },
  "services.domainLimitBannerExtraPriced": {
    message:
      "Has usado {used} {customDomains} incluidos en el plan de tu workspace, más {extra} adicionales a {price} al mes cada uno.",
    description:
      "Usage line with domains past the plan and their price (w4/m967); {price} is a dollar amount like $0.175, bold",
  },
  "services.domainLimitDocsLink": {
    message: "dominios personalizados",
    description:
      "Link text inside the custom-domain usage line, to the custom domains docs (w4/m967)",
  },
  "services.domainLimitHelp": {
    message: "Acerca del uso de dominios personalizados",
    description:
      "Accessible name of the help button beside the custom-domain usage line (w4/m967)",
  },
  "services.domainLimitWorkspace": {
    message: "Este workspace",
    description:
      "Popover title when the workspace's name is not loaded (w4/m967)",
  },
  "services.domainLimitServicesHeading": {
    message: "Los siguientes servicios tienen dominios personalizados:",
    description:
      "Custom-domain popover: heading of the list of services that have custom domains (w4/m967)",
  },
  "services.domainLimitServiceCount_one": {
    message: "({count} dominio)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitServiceCount_many": {
    message: "({count} dominios)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitServiceCount_other": {
    message: "({count} dominios)",
    description:
      "Custom-domain popover: how many custom domains a listed service has (w4/m967)",
  },
  "services.domainLimitMoreServices": {
    message: "y más servicios",
    description:
      "Custom-domain popover: shown after the first ten services (w4/m967)",
  },
  "services.domainLimitPrice": {
    message: "Los dominios personalizados adicionales cuestan {price} al mes.",
    description:
      "Custom-domain popover: what each domain past the plan costs; {price} is a dollar amount, bold (w4/m967)",
  },
  "services.domainLimitUpgrade": {
    message: "Mejora el plan de tu workspace para incluir más dominios.",
    description: "Custom-domain popover on Hobby and Pro (w4/m967)",
  },
  "services.domainAdditionalChargesTitle": {
    message: "Cargos adicionales",
    description:
      "Add Custom Domain dialog: heading of Render's Additional Charges box (w4/m967)",
  },
  "services.domainAdditionalCharges": {
    message:
      "Has usado {used} dominios personalizados incluidos en el plan de tu workspace. Añadir este dominio costará {price} al mes.",
    description:
      "Add Custom Domain dialog: the domain about to be added will be charged; {used} is the bold 'N / N', {price} a dollar amount (w4/m967)",
  },
  "services.domainRefusedPayment": {
    message:
      "Tu workspace necesita un método de pago para añadir más dominios personalizados.",
    description:
      "Replaces the Add button when an add would need a payment method (PAYMENT_METHOD_REQUIRED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedBilling": {
    message:
      "Ahora mismo no se pueden facturar más dominios personalizados a tu workspace.",
    description:
      "Replaces the Add button when billing refuses an add (BILLING_BLOCKED, w4/m967); followed by an Open Billing link",
  },
  "services.domainRefusedPaymentAdmin": {
    message:
      "Para añadir más dominios personalizados, primero añade una tarjeta a tu workspace.",
    description:
      "Popover of a refused Add Custom Domain button, to a billing manager: a payment method is needed (w4/m967)",
  },
  "services.domainRefusedPaymentMember": {
    message:
      "Para añadir más dominios personalizados, pide a un administrador del workspace que añada un método de pago.",
    description:
      "Popover of a refused Add Custom Domain button, to a member who cannot manage billing (w4/m967)",
  },
  "services.domainRefusedPaymentCta": {
    message: "Añadir tarjeta",
    description:
      "Button in the refused-add popover that opens Billing to add a card (w4/m967)",
  },
  "services.domainRefusedBillingAdmin": {
    message:
      "Ahora mismo no se pueden facturar más dominios personalizados a tu workspace. Revisa tu configuración de facturación o {support} si el problema persiste.",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a billing manager (w4/m967)",
  },
  "services.domainRefusedBillingMember": {
    message:
      "Ahora mismo no se pueden facturar más dominios personalizados a tu workspace. Pide a un administrador del workspace que revise su configuración de facturación.",
    description:
      "Popover of a refused Add Custom Domain button under billing enforcement, to a member (w4/m967)",
  },
  "services.domainRefusedBillingCta": {
    message: "Ver facturación",
    description:
      "Button in the refused-add popover that opens Billing (w4/m967)",
  },
  "services.domainDeletePairSuccess": {
    message: "Se quitaron {name} y {sibling}",
    description:
      "Toast on a custom-domain delete that also removed its auto-paired sibling (w4/618)",
  },
  "services.domainDeleteSuccess": {
    message: "Se quitó {name}",
    description: "Toast on a successful custom-domain delete",
  },
  "services.domainDeleteError": {
    message: "No se pudo quitar {name}",
    description: "Toast on a failed custom-domain delete",
  },
  "services.domainPropagateNote": {
    message: "El DNS y el certificado TLS se propagan en segundo plano.",
    description:
      "Toast description after a custom-domain add (async convergence)",
  },
  "services.domainDnsSubdomainGuidance": {
    message:
      "Crea este registro en la zona {zone} de tu proveedor de DNS. El host es relativo a esa zona. La verificación y el certificado TLS se hacen automáticamente cuando resuelva.",
    description:
      "Guidance line above the DNS record for a subdomain — names the zone Host is relative to (w4/092)",
  },
  "services.domainDnsWildcardChallenge": {
    message:
      "Un dominio comodín también necesita este registro. Permite a bex emitir y renovar el certificado TLS del dominio.",
    description:
      "Above a wildcard custom domain's second DNS record, its _acme-challenge CNAME (w4/m326; Render's docs say it enables certificate issuance and renewal)",
  },
  "services.domainDnsApexFallback": {
    message:
      "¿Sin ALIAS/ANAME ni aplanamiento de CNAME? Crea en su lugar este registro A para @. Apunta tu dominio raíz a la IP del balanceador de carga de bex.",
    description:
      "A-record fallback under an apex domain's DNS instructions, shown with the one committed edge address, bex's load balancer IP, as Render's DNS pages name 216.24.57.1 (w4/740)",
  },
  "services.domainDnsAaaaHint": {
    message:
      "Elimina cualquier registro AAAA (IPv6) existente de tu dominio para que el tráfico y la validación del certificado lleguen a bex.",
    description:
      "Under every custom domain's DNS records: Render's DNS guides tell tenants to remove existing AAAA records (w6/237; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsCaaHint": {
    message:
      "Si tu dominio tiene registros CAA, añade registros para las autoridades de certificación de bex: Let's Encrypt (letsencrypt.org) y Google Trust Services (pki.goog). Un dominio comodín también necesita un registro issuewild para cada una.",
    description:
      "Under every custom domain's DNS records: the CAA values bex's two certificate authorities need, as Render's custom-domains page names its own (w21/m618; the bex-domains CLI skill says the same)",
  },
  "services.domainDnsApexGuidance": {
    message:
      "Los dominios raíz no pueden usar un CNAME simple: crea este registro ALIAS/ANAME (o de aplanamiento de CNAME) en la zona {zone} (@ significa la raíz de la zona). La verificación y TLS se hacen automáticamente cuando resuelva, y bex configura por ti la redirección www ↔ dominio raíz.",
    description:
      "Guidance line above the DNS record for an apex domain — names the zone Host is relative to (w4/092)",
  },
  "services.domainRecordType": {
    message: "Tipo",
    description: "Label for the DNS record type field (CNAME/ALIAS)",
  },
  "services.domainRecordHost": {
    message: "Host",
    description: "Label for the DNS record host/name field",
  },
  "services.domainRecordTarget": {
    message: "Destino",
    description: "Label for the DNS record target/value field",
  },
  "services.domainCopyHost": {
    message: "Copiar el host {type} de {domain}",
    description: "Accessible label for copying a DNS host field",
  },
  "services.domainCopyTarget": {
    message: "Copiar el destino {type} de {domain}",
    description: "Accessible label for copying a DNS target/value field",
  },
  "services.domainDnsUnavailable": {
    message:
      "El destino DNS aún no está disponible; vuelve a comprobarlo cuando el servicio esté en ejecución.",
    description: "Shown when the backend couldn't derive the DNS record target",
  },
  "services.domainCopied": {
    message: "Copiado al portapapeles",
    description: "Toast when a DNS record value is copied",
  },
  "services.domainCopyError": {
    message: "No se pudo copiar al portapapeles",
    description: "Toast when copying a DNS record value fails",
  },
  "services.domainRedirectsTo": {
    message: "redirige a {canonical}",
    description:
      "Note under an auto-paired sibling domain showing its canonical redirect target",
  },
  "services.domainVerifySuccess": {
    message: "{name} verificado",
    description:
      "Toast when Verify verified the domain (Render's words, w4/m968)",
  },
  "services.domainVerifyError": {
    message: "No pudimos verificar {name}. ¿Quieres intentarlo de nuevo?",
    description:
      "Toast when Verify on an unverified domain failed (Render's words, w4/m968)",
  },
  "services.platformSubdomainTitle": {
    message: "Subdominio de la plataforma",
    description: "Settings tab platform-subdomain section title",
  },
  "services.platformSubdomainDescription": {
    message:
      "Si está activado, tu servicio sigue accesible en su subdominio de la plataforma además de en todos los dominios personalizados. Desactívalo para servir exclusivamente desde dominios personalizados.",
    description: "Settings tab platform-subdomain section description",
  },
  "services.platformSubdomainEnabled": {
    message: "Activado",
    description: "Platform-subdomain toggle label when the subdomain is active",
  },
  "services.platformSubdomainDisabled": {
    message: "Desactivado",
    description:
      "Platform-subdomain toggle label when the subdomain is disabled",
  },
  "services.platformSubdomainPending": {
    message:
      "La URL de la plataforma se asigna cuando el servicio está en ejecución.",
    description: "Platform-subdomain state when the service has no URL yet",
  },
  "services.platformSubdomainReachable": {
    message: "Tu servicio es accesible en {url}.",
    description:
      'Line under the platform-subdomain switch while the subdomain is on; {url} is the platform URL, a link (Render\'s "Your service is reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainNotReachable": {
    message: "Tu servicio no es accesible en {url}.",
    description:
      'Line under the platform-subdomain switch while the subdomain is off; {url} is the platform URL, still a link (Render\'s "Your service is not reachable at <url>.", w4/844)',
  },
  "services.platformSubdomainToggleLabel": {
    message: "Alternar el subdominio de la plataforma",
    description: "Accessible label for the platform-subdomain Switch",
  },
  "services.platformSubdomainNeedsCustomDomain": {
    message:
      "Añade un dominio personalizado antes de quitar el subdominio de la plataforma.",
    description:
      'Hint beside the platform-subdomain switch when the service has no custom domain, Render\'s "Add a custom domain before removing the Render subdomain." (w4/m965)',
  },
  "services.platformSubdomainDisableTitle": {
    message: "Desactivar el subdominio de la plataforma",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain off, Render\'s "Disable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainEnableTitle": {
    message: "Activar el subdominio de la plataforma",
    description:
      'Title and confirm button of the typed confirmation that turns the platform subdomain back on, Render\'s "Enable Render Subdomain" (w4/m965)',
  },
  "services.platformSubdomainDisableBody": {
    message:
      "Este servicio dejará de ser accesible desde internet en {url}. bex seguirá sirviendo tráfico para todos los dominios personalizados.",
    description:
      "Body of the disable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainEnableBody": {
    message:
      "Esto reanudará el tráfico público de internet hacia tu servicio en {url}.",
    description:
      "Body of the enable confirmation; {url} is the platform URL, or platformSubdomainItsSubdomain when the service has none yet (w4/m965)",
  },
  "services.platformSubdomainSudoPrompt": {
    message: "Escribe {phrase} a continuación para confirmar.",
    description:
      "Prompt naming Render's exact 'sudo subdomain <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.platformSubdomainItsSubdomain": {
    message: "su subdominio de la plataforma",
    description:
      "Stands in for {url} in the platform-subdomain confirmation bodies when the service has no URL yet",
  },
  "services.subdomainPolicyEnabled": {
    message: "Se activó el subdominio de la plataforma para {name}.",
    description:
      'Toast after the platform subdomain is enabled; {name} is the service name (Render\'s "Render subdomain has been enabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyDisabled": {
    message: "Se desactivó el subdominio de la plataforma para {name}.",
    description:
      'Toast after the platform subdomain is disabled; {name} is the service name (Render\'s "Render subdomain has been disabled for <name>.", w4/844)',
  },
  "services.subdomainPolicyEnableError": {
    message:
      "Se produjo un error al activar el subdominio de la plataforma. Inténtalo de nuevo.",
    description:
      "Inline error under the platform-subdomain switch when enabling fails and the server gave no reason (w4/844)",
  },
  "services.subdomainPolicyDisableError": {
    message:
      "Se produjo un error al desactivar el subdominio de la plataforma. Inténtalo de nuevo.",
    description:
      "Inline error under the platform-subdomain switch when disabling fails and the server gave no reason (w4/844)",
  },
  "services.maintenanceModeTitle": {
    message: "Modo de mantenimiento",
    description: "Settings tab maintenance-mode section title",
  },
  "services.maintenanceModeDescription": {
    message:
      "Deja este servicio fuera de línea tras una página de mantenimiento sin suspenderlo: sus pods siguen en ejecución y solo se redirige el tráfico público.",
    description: "Settings tab maintenance-mode section description",
  },
  "services.maintenanceModeEnabled": {
    message: "Activado",
    description: "Maintenance-mode toggle label when active",
  },
  "services.maintenanceModeDisabled": {
    message: "Desactivado",
    description: "Maintenance-mode toggle label when inactive",
  },
  "services.maintenanceModeSwitchHint": {
    message:
      "Todos los hosts que sirve este servicio responderán con la página de mantenimiento.",
    description: "Maintenance-mode section hint text next to the switch",
  },
  "services.maintenanceModePaidOnly": {
    message:
      "El modo de mantenimiento solo está disponible para instancias de pago.",
    description:
      "Footer of a Free web service's Maintenance Mode section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.paidOnlyBadge": {
    message: "De pago",
    description:
      "Badge in the footer of a Free service's paid-only Settings section (Render's PAID badge, w1/m1126)",
  },
  "services.paidOnlyUpgrade": {
    message: "Mejorar plan",
    description:
      "Button in the footer of a Free service's paid-only Settings section that opens its Compute page (Render's words, w1/m1126)",
  },
  "services.gatedFeature": {
    message: "Función restringida",
    description:
      "Accessible name of the lock inside a Settings field that the service's plan does not allow (Render's GatedInput, w1/m1126)",
  },
  "services.maintenanceModeToggleLabel": {
    message: "Alternar el modo de mantenimiento",
    description: "Accessible label for the maintenance-mode Switch",
  },
  "services.maintenanceModeUriLabel": {
    message: "URL de la página de mantenimiento personalizada",
    description: "Label for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriPlaceholder": {
    message: "https://status.example.com/maintenance (opcional)",
    description: "Placeholder for the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriHint": {
    message:
      "Se obtiene y se sirve en lugar de la página predeterminada. Déjalo vacío para usar la página de mantenimiento predeterminada de bex. No debe apuntar a la propia URL de este servicio.",
    description: "Hint text under the maintenance-mode custom-page URL field",
  },
  "services.maintenanceModeUriEdit": {
    message: "Editar URL de la página de mantenimiento",
    description:
      "Accessible label for the maintenance-page URL edit-pencil button",
  },
  "services.maintenanceModeEnableAction": {
    message: "Activar el modo de mantenimiento",
    description: "Confirm-dialog action button for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeTitle": {
    message: "¿Activar el modo de mantenimiento?",
    description: "Confirm-dialog title for enabling maintenance mode",
  },
  "services.confirmMaintenanceModeBody": {
    message:
      "{name} mostrará una página de mantenimiento a todos los visitantes hasta que lo desactives. Los pods del servicio siguen en ejecución.",
    description: "Confirm-dialog body for enabling maintenance mode",
  },
  "services.maintenanceModeEnabledSuccess": {
    message: "Modo de mantenimiento activado.",
    description: "Toast on successfully enabling maintenance mode",
  },
  "services.maintenanceModeDisabledSuccess": {
    message: "Modo de mantenimiento desactivado.",
    description: "Toast on successfully disabling maintenance mode",
  },
  "services.maintenancePageSavedSuccess": {
    message: "Página de mantenimiento guardada.",
    description: "Toast on saving only the custom maintenance page URL",
  },
  "services.maintenancePageClearedSuccess": {
    message: "Página de mantenimiento predeterminada restaurada.",
    description: "Toast on clearing the custom maintenance page URL",
  },
  "services.maintenanceModeError": {
    message:
      "No se pudo actualizar el modo de mantenimiento. Inténtalo de nuevo.",
    description: "Toast on failed setMaintenanceMode mutation",
  },
  "services.edgeCachingTitle": {
    message: "Caché de borde",
    description: "Settings tab edge-caching section title (Render parity)",
  },
  "services.edgeCachingDescription": {
    message:
      "Sirve contenido estático desde el borde para mejorar el rendimiento y reducir la carga del servicio.",
    description:
      "Settings tab edge-caching section description (Render's words, w1/m1127)",
  },
  "services.edgeCachingFileTypesLabel": {
    message: "Tipos de archivo almacenables en caché",
    description: "Edge-caching radio group label",
  },
  "services.edgeCachingFileTypesHelp": {
    message:
      "Especifica qué tipos de archivo puede almacenar en caché bex para tu servicio. Puedes ajustar este comportamiento con encabezados {header}.",
    description:
      "Help under the Cacheable File Types label (Render's words with bex for Render, w1/m1127); {header} is the code-formatted Cache-Control header name",
  },
  "services.edgeCachingFileTypesEdit": {
    message: "Editar tipos de archivo almacenables en caché",
    description:
      "Accessible label for the Cacheable File Types edit-pencil button",
  },
  "services.edgeCachingOptionNone": {
    message: "Ninguno",
    description: "Edge-caching option: no-cache profile",
  },
  "services.edgeCachingOptionNoneDesc": {
    message:
      "Desactiva la caché de borde y sirve todo el contenido directamente desde tu servicio.",
    description:
      "Edge-caching no-cache option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionStatic": {
    message: "Archivos estáticos comunes",
    description: "Edge-caching option: origin-controlled profile",
  },
  "services.edgeCachingOptionStaticDesc": {
    message:
      "Solo almacena en caché tipos de archivo que suelen ser estáticos, como imágenes y PDF. Incluye JS y CSS, pero no HTML ni JSON.",
    description:
      "Edge-caching origin-controlled option description in the open list (Render's words)",
  },
  "services.edgeCachingOptionAll": {
    message: "Todos los archivos (avanzado)",
    description:
      "Edge-caching option: origin-controlled-all profile (Render's words)",
  },
  "services.edgeCachingOptionAllDesc": {
    message:
      "Almacena en caché todas las respuestas de este servicio, salvo que lo impida un encabezado Cache-Control o Set-Cookie.",
    description:
      "Edge-caching origin-controlled-all option description in the open list (Render's words)",
  },
  "services.edgeCachingPaidOnly": {
    message: "La caché de borde solo está disponible para instancias de pago.",
    description:
      "Footer of a Free web service's Edge Caching section, beside the Paid badge and Upgrade (Render's words, w1/m1126)",
  },
  "services.edgeCachingLastPurged": {
    message: "Última purga",
    description:
      "Label of the row beside Purge cache that says when the edge cache was last purged (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedHelp": {
    message:
      "Purgar la caché invalida al instante los archivos en caché para mostrar el contenido más reciente. Ideal después de correcciones urgentes o cuando el contenido está desactualizado.",
    description: "Tooltip on the Last purged label (Render's words, w1/m1127)",
  },
  "services.edgeCachingLastPurgedNever": {
    message: "Nunca",
    description:
      "Last purged value when nothing has purged the cache since caching was turned on (Render's words)",
  },
  "services.edgeCachingLastPurgedBy": {
    message: "{time} por {member}",
    description:
      'Last purged value after a member purged the cache or deployed by hand: {time} is a relative time such as "2 minutes ago", {member} the member\'s avatar and email',
  },
  "services.edgeCachingSaved": {
    message: "Caché de borde actualizada.",
    description: "Toast on successful setCacheProfile mutation",
  },
  "services.edgeCachingError": {
    message: "No se pudo actualizar la caché de borde. Inténtalo de nuevo.",
    description: "Toast on failed setCacheProfile mutation",
  },
  "services.edgeCachingPurgeAction": {
    message: "Purgar caché",
    description: "Edge-caching purge button and confirm action",
  },
  "services.edgeCachingPurgeConfirmTitle": {
    message: "¿Purgar la caché de borde?",
    description: "Confirm-dialog title for purging the edge cache",
  },
  "services.edgeCachingPurgeConfirmBody": {
    message:
      "Esta acción eliminará todos los archivos en caché del borde para que los usuarios reciban el contenido más reciente. No puedes deshacer esta acción.",
    description:
      "Confirm-dialog body for purging the edge cache (Render's words)",
  },
  "services.edgeCachingPurgeConfirmAction": {
    message: "Confirmar y purgar",
    description: "Primary button of the purge confirm dialog (Render's words)",
  },
  "services.edgeCachingPurged": {
    message: "Purga de caché iniciada.",
    description: "Toast on successful purgeServiceCache mutation",
  },
  "services.edgeCachingPurgeError": {
    message: "No se pudo purgar la caché. Inténtalo de nuevo.",
    description: "Toast on failed purgeServiceCache mutation",
  },
  "services.edgeCachingEnableConfirmTitle": {
    message: "¿Activar el almacenamiento en caché perimetral?",
    description:
      "Confirm-dialog title when enabling edge caching from no-cache",
  },
  "services.edgeCachingEnableConfirmHeaders": {
    message:
      "Los recursos estáticos se almacenarán en caché en el borde según los encabezados Cache-Control de tu aplicación.",
    description:
      "First paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmRedeploy": {
    message: "La caché se purgará automáticamente al volver a desplegar.",
    description:
      "Second paragraph of the Enable edge caching? dialog (Render's words)",
  },
  "services.edgeCachingEnableConfirmOrigin": {
    message:
      "Las respuestas en caché no llegarán al servidor de tu aplicación.",
    description:
      "Third paragraph of the Enable edge caching? dialog: Render's one sentence of its Note on Logs and Metrics that is true of bex, whose request logs and metrics still count cached hits (w1/m1127)",
  },
  "services.edgeCachingEnableConfirmAction": {
    message: "Confirmar",
    description:
      "Primary button of the Enable edge caching? dialog (Render's words); the choice is then saved with Save changes",
  },
  "services.edgeCachingPendingActivate": {
    message:
      "Entrará en vigor después de que tu próximo despliegue active el plan de cómputo de pago.",
    description:
      "Notice when an edge-caching profile is saved while the service still runs Free awaiting a paid-plan deploy",
  },
  "services.edgeCachingPendingStop": {
    message:
      "La caché perimetral permanece activa hasta que tu próximo despliegue aplique el plan Free.",
    description:
      "Notice when a paid-running service with active edge caching has a saved downgrade to Free",
  },
  "services.runtimeLabel": {
    message: "Runtime",
    description: "Settings runtime select label",
  },
  "services.runtimeNote": {
    message:
      "Cambiar el runtime recompila y vuelve a desplegar el servicio. Los runtimes nativos usan el comando de build y el comando de inicio de abajo.",
    description: "Note beside the Settings runtime select",
  },
  "services.runtimePlaceholder": {
    message: "Selecciona un runtime",
    description:
      "Settings runtime select placeholder for a legacy service with no runtime recorded",
  },
  "services.runtimeSave": {
    message: "Guardar runtime",
    description: "Settings runtime save button",
  },
  "services.runtimeSaving": {
    message: "Guardando…",
    description: "Settings runtime save button while the mutation is in flight",
  },
  "services.runtimeConfirmTitle": {
    message: "¿Cambiar el runtime a {runtime}?",
    description: "Confirm-dialog title for changing a service's runtime",
  },
  "services.runtimeConfirmBody": {
    message:
      "El servicio se recompila con el runtime {runtime} y se vuelve a desplegar. Esto inicia un nuevo despliegue.",
    description: "Confirm-dialog body for changing a service's runtime",
  },
  "services.runtimeConfirmAction": {
    message: "Cambiar runtime",
    description: "Confirm-dialog action for changing a service's runtime",
  },
  "services.runtimeSaved": {
    message: "Runtime actualizado. Se inició un nuevo despliegue.",
    description: "Toast on successful setRuntime mutation",
  },
  "services.runtimeError": {
    message: "No se pudo cambiar el runtime. Inténtalo de nuevo.",
    description: "Toast on failed setRuntime mutation without a server message",
  },
  "services.maintenanceModeBannerTitle": {
    message: "El modo de mantenimiento está activado",
    description: "Service-detail header banner title while in maintenance",
  },
  "services.maintenanceModeBannerBody": {
    message:
      "Los visitantes ven una página de mantenimiento en lugar de este servicio. Los pods siguen en ejecución: desactiva el modo de mantenimiento en Configuración para reanudar el servicio normal.",
    description: "Service-detail header banner body while in maintenance",
  },
  "services.autoDeployDisabledTitle": {
    message:
      "Auto-Deploy se ha desactivado para evitar despliegues accidentales.",
    description:
      "Service-detail header banner title when a rollback or specific-commit deploy turned auto-deploy off (Render parity)",
  },
  "services.autoDeployDisabledRollback": {
    message: "Este servicio se revirtió a un despliegue anterior.",
    description: "Banner body after a dashboard rollback",
  },
  "services.autoDeployDisabledManualDeploy": {
    message: "Este servicio se desplegó con un commit específico.",
    description: "Banner body after a dashboard deploy of a specific commit",
  },
  "services.autoDeployDisabledSettings": {
    message: "Configuración de Auto-Deploy",
    description: "Banner button to the Deploy section of Settings",
  },
  "services.deployTitle": {
    message: "Despliegue",
    description: "Cron job Settings tab: Deploy section title (Render parity)",
  },
  "services.deployDescription": {
    message: "Cómo se ejecuta este Cron Job.",
    description: "Cron job Settings tab: Deploy section description",
  },
  "services.deploySuccess": {
    message: "Configuración del Cron Job guardada.",
    description: "Toast after updateCronJob succeeds",
  },
  "services.cronScheduleSaved": {
    message: "La próxima ejecución sigue la nueva programación.",
    description:
      "Toast description after saving a cron job's schedule alone: the next run follows it, nothing deploys (w4/593)",
  },
  "services.cronCommandSaved": {
    message:
      "Un despliegue está aplicando el nuevo comando; las ejecuciones posteriores lo usan.",
    description:
      "Toast description after saving a cron job's command: the save rolls a deploy that applies it (w4/593)",
  },
  "services.deployError": {
    message:
      "No se pudo guardar la configuración del Cron Job. Inténtalo de nuevo.",
    description: "Toast after updateCronJob fails",
  },
  "services.deployRefreshFailed": {
    message:
      "Configuración del Cron Job guardada, pero esta página no pudo actualizarse. Inténtalo de nuevo o recarga para ver la configuración guardada.",
    description:
      "Warning after a cron save committed but its authoritative re-read failed; the save must not be retried or reported as failed (w4/276)",
  },
  "services.deployRefreshPending": {
    message:
      "Configuración guardada: esperando una lectura reciente antes de más ediciones.",
    description:
      "Reason shown while cron rows stay unwritable after a committed save whose refresh failed (w4/276)",
  },
  "services.deployScheduleLabel": {
    message: "Programación",
    description: "Cron job Settings tab: Deploy section schedule field label",
  },
  "services.cronScheduleHelp": {
    message: "La programación del comando como {link}",
    description:
      "Cron schedule field help text with a link to Wikipedia's cron expression section",
  },
  "services.cronScheduleHelpLink": {
    message: "expresión cron.",
    description:
      "Link text inside services.cronScheduleHelp pointing to Wikipedia's cron expression section",
  },
  "services.deploySchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Cron job Deploy section: schedule input placeholder",
  },
  "services.deployScheduleEdit": {
    message: "Editar programación",
    description: "Accessible label for the cron schedule edit button",
  },
  "services.deployCommandEdit": {
    message: "Editar comando",
    description: "Accessible label for the cron command edit button",
  },
  "services.cronScheduleNeverFires": {
    message:
      "Esta programación nunca se activa: ninguna fecha coincide con su día del mes y mes (p. ej., 31 2 es el 31 de febrero).",
    description:
      "Cron schedule validation error when the schedule parses but no date ever matches (w4/197)",
  },
  "services.deployScheduleError": {
    message:
      "Introduce una expresión cron válida de 5 campos, p. ej. 0 * * * *.",
    description: "Cron job Deploy section: schedule validation error",
  },
  "services.deployScheduleRequired": {
    message: "La programación es obligatoria.",
    description: "Cron job Deploy section: schedule required validation error",
  },
  "services.deployCommandLabel": {
    message: "Comando",
    description: "Cron job Settings tab: Deploy section command field label",
  },
  "services.deployCommandPlaceholder": {
    message: "p. ej. python script.py",
    description: "Cron job Deploy section: command input placeholder",
  },
  "services.deployCommandHint": {
    message:
      "Opcional: anula las instrucciones CMD y ENTRYPOINT de tu Dockerfile con otro comando para iniciar tu servicio.",
    description: "Cron job Deploy section: command field help text",
  },
  "services.deployCommandNativeHint": {
    message: "El comando que se ejecuta periódicamente.",
    description:
      "Cron job Deploy section: command field help text for a native-runtime cron, whose command is its start command (w8/m69)",
  },
  "services.deployCommandRequired": {
    message: "El comando es obligatorio.",
    description:
      "Cron job Deploy section: command required validation error for a native-runtime cron (w8/m69)",
  },
  "services.buildTitle": {
    message: "Build",
    description:
      "Settings tab: Build card title, Render's split Build section (w5/m52)",
  },
  "services.buildDescription": {
    message:
      "Configura cómo bex compila tu servicio a partir de tu repositorio.",
    description: "Settings tab: Build card description",
  },
  "services.deploySectionTitle": {
    message: "Despliegue",
    description:
      "Settings tab: Deploy card title, Render's split Deploy section (w5/m52)",
  },
  "services.deploySectionDescription": {
    message: "Configura cómo bex despliega y ejecuta tu servicio.",
    description: "Settings tab: Deploy card description",
  },
  "services.buildDeploySourceLabel": {
    message: "Origen",
    description: "Build & Deploy: repo field label",
  },
  "services.buildDeploySourceHint": {
    message:
      "El repositorio Git a partir del cual se compila este servicio. Elige uno de tus repositorios conectados o pega la URL de un repositorio.",
    description: "Build & Deploy: Source (repo) field help text (w5/m54)",
  },
  "services.buildDeploySourcePlaceholder": {
    message: "https://github.com/owner/repo",
    description: "Build & Deploy: Source combobox input placeholder",
  },
  "services.buildDeploySourceEdit": {
    message: "Editar origen",
    description: "Accessible label for the Source edit-pencil button",
  },
  "services.buildDeploySourceConfirmTitle": {
    message: "¿Cambiar el origen a {value}?",
    description: "Build & Deploy: Source-change confirm dialog title",
  },
  "services.buildDeployBranchLabel": {
    message: "Rama",
    description: "Build & Deploy: branch field label",
  },
  "services.buildDeployBranchHint": {
    message: "La rama de Git que se compila y despliega.",
    description: "Build & Deploy: branch field hint (Render's copy)",
  },
  "services.buildDeployBranchEmpty": {
    message: "main",
    description:
      "Build & Deploy: branch value shown when unset (the backend default)",
  },
  "services.buildDeployBranchPlaceholder": {
    message: "main",
    description: "Build & Deploy: branch input placeholder",
  },
  "services.buildDeployBranchEdit": {
    message: "Editar rama",
    description: "Build & Deploy: branch edit-button aria label",
  },
  "services.buildDeployBranchConfirmTitle": {
    message: "¿Cambiar la rama a “{value}”?",
    description: "Build & Deploy: branch confirm-dialog title",
  },
  "services.buildDeployRootDirLabel": {
    message: "Directorio raíz",
    description: "Build & Deploy: root-directory field label",
  },
  "services.buildDeployRootDirOptional": {
    message: "Opcional",
    description:
      "Build & Deploy: badge next to the Root Directory label (Render parity)",
  },
  "services.buildDeployRootDirHint": {
    message:
      "Si se define, los comandos se ejecutan desde este directorio en lugar de la raíz del repositorio. Los cambios de código fuera de él no activan un despliegue automático a menos que coincidan con una ruta incluida en los filtros de compilación. Se usa sobre todo con un monorepo.",
    description: "Build & Deploy: root-directory field help text",
  },
  "services.buildDeployRootDirPlaceholder": {
    message: "p. ej. backend",
    description: "Build & Deploy: root-directory input placeholder",
  },
  "services.buildDeployEdit": {
    message: "Editar directorio raíz",
    description: "Build & Deploy: accessible label for the edit-pencil button",
  },
  "services.buildDeployCancel": {
    message: "Cancelar",
    description: "Build & Deploy: root-directory inline-edit cancel button",
  },
  "services.verifyRootDirTitle": {
    message: "Verificar configuración",
    description:
      "Verify Settings dialog title opened when changing Root Directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirDescription": {
    message:
      "La configuración siguiente es relativa al directorio raíz. Revísala y actualízala según sea necesario.",
    description:
      "Verify Settings dialog description explaining fields run relative to the root directory (Render parity, w35/m1081)",
  },
  "services.verifyRootDirSubmit": {
    message: "Actualizar campos",
    description:
      "Primary submit button label in the Root Directory Verify Settings dialog (Render parity, w35/m1081)",
  },
  "services.buildDeploySuccess": {
    message: "Directorio raíz actualizado.",
    description: "Toast after setRootDir succeeds",
  },
  "services.buildDeployError": {
    message: "No se pudo actualizar el directorio raíz. Inténtalo de nuevo.",
    description: "Toast after setRootDir fails",
  },
  "services.sourceUpdateSuccess": {
    message: "Origen actualizado.",
    description:
      "Toast after a repository, branch, or image source update saves without triggering a deploy (e.g. suspended service or unbuilt build source)",
  },
  "services.sourceUpdateDeploying": {
    message: "Origen actualizado. Iniciando un nuevo despliegue.",
    description:
      "Toast after Update Source saves and immediately triggers a new deploy",
  },
  "services.sourceUpdateError": {
    message: "No se pudo actualizar el origen. Inténtalo de nuevo.",
    description:
      "Fallback toast when a source update fails without a server reason",
  },
  "services.sourceImageTitle": {
    message: "Imagen",
    description:
      "Settings section heading for a service deployed from an image",
  },
  "services.sourceBuildDescription": {
    message: "El origen de compilación de tu {type}",
    description:
      "Settings Source row help for a repository or linked build source",
  },
  "services.sourceCredentialLabel": {
    message: "Credencial",
    description:
      "Settings Image section: the registry credential used by the service",
  },
  "services.sourceNoCredentials": {
    message: "Sin credenciales",
    description: "Settings Image section: no registry credential is attached",
  },
  "services.sourceImageDescription": {
    message: "El origen de la imagen de tu {type}",
    description:
      "Settings' Source card description for an image-backed service ({type} = the service-type badge label, e.g. Web Service; Render's Settings > Image > Source help text: 'The image source for your <userFacingType>', without a full stop, w1/234)",
  },
  "services.sourceDialogDescription": {
    message:
      "Selecciona un repositorio Git, un origen de build existente o una imagen Docker. Al enviar se inicia un nuevo despliegue.",
    description:
      "Update Source dialog description for non-static services (Render parity)",
  },
  "services.sourceDialogDescriptionStatic": {
    message:
      "Selecciona un repositorio Git para este Static Site. Al enviar se inicia un nuevo despliegue.",
    description:
      "Update Source dialog description for static sites (Render parity)",
  },
  "services.sourceMissing": {
    message: "No configurado",
    description: "Source card fallback when no source value is available",
  },
  "services.sourceRepoAccessLostTitle": {
    message: "La app de GitHub de bex no puede leer este repositorio",
    description:
      "Settings → Source warning title: the GitHub App connected this service's repository and can no longer read it (repoAccessLost, w10/m490)",
  },
  "services.sourceRepoAccessLostBody": {
    message:
      "Los pushes ya no despliegan este servicio. Si el repositorio se movió a otra cuenta de GitHub, instala la app de GitHub en esa cuenta; si no, vuelve a dar a la app acceso al repositorio.",
    description:
      "Settings → Source warning body: pushes stop reaching bex once the GitHub App loses the repository (moved to an account without the app, or the grant was revoked); what to do (w10/m490)",
  },
  "services.sourceEdit": {
    message: "Editar",
    description: "Button opening the Update Source dialog",
  },
  "services.sourceDialogTitle": {
    message: "Actualizar origen",
    description: "Update Source dialog title",
  },
  "services.sourcePickerLabel": {
    message: "Elige un origen",
    description: "Label above the source kind picker in Update Source",
  },
  "services.sourceBranchHint": {
    message: "Elige una rama o introduce una que no aparezca en la lista.",
    description: "Branch picker free-text fallback hint",
  },
  "services.sourceBranchEmpty": {
    message: "Ninguna rama coincide. Introduce el nombre de una rama.",
    description: "Empty state for the Update Source branch picker",
  },
  "services.sourceTabBuildSource": {
    message: "Origen de build",
    description: "Update Source tab: build the service from a build source",
  },
  "services.sourceBuildSourceLabel": {
    message: "Origen de build",
    description: "Source card and Update Source: build source field label",
  },
  "services.sourceBuildSourceBuildsFrom": {
    message: "Se compila desde",
    description:
      "Source card: the repository or image the linked build source builds from",
  },
  "services.sourceBuildSourceEmpty": {
    message:
      "Este espacio de trabajo aún no tiene orígenes de build. Crea uno con la API o MCP y luego vincula aquí los servicios a él.",
    description: "Update Source build source tab: empty state",
  },
  "services.sourceBuildSourceLoadError": {
    message:
      "No se pudieron cargar los orígenes de build de este espacio de trabajo. Cierra el diálogo e inténtalo de nuevo.",
    description: "Update Source build source tab: the list failed to load",
  },
  "services.sourceBuildSourcePlaceholder": {
    message: "Selecciona un origen de build",
    description: "Update Source build source picker placeholder",
  },
  "services.sourceBuildSourceStartHint": {
    message:
      "Este origen de build usa un runtime nativo, por lo que el servicio necesita su propio comando de inicio.",
    description:
      "Update Source: why a native-runtime build source needs a start command",
  },
  "services.sourceBuildCommandOptionalHint": {
    message:
      "Opcional. Déjalo vacío para publicar directamente los archivos del repositorio.",
    description:
      "Update Source static-site Build Command helper: build command is optional",
  },
  "services.sourcePublishDirectoryRequired": {
    message: "Introduce un directorio de publicación.",
    description:
      "Update Source static-site Publish Directory validation error when blank",
  },
  "services.sourceDeploy": {
    message: "Desplegar",
    description:
      "Primary submit button in Update Source for Git and Build Source tabs",
  },
  "services.sourceDeploying": {
    message: "Desplegando",
    description:
      "In-flight submit button label in Update Source for Git and Build Source tabs",
  },
  "services.sourceConnect": {
    message: "Conectar",
    description:
      "Primary submit button in Update Source for the Existing Image tab",
  },
  "services.sourceConnecting": {
    message: "Conectando",
    description:
      "In-flight submit button label in Update Source for the Existing Image tab",
  },
  "services.startCommandLabel": {
    message: "Comando de inicio",
    description: "Build & Deploy: native-runtime start-command label",
  },
  "services.dockerCommandLabel": {
    message: "Comando de Docker",
    description: "Build & Deploy: Docker CMD override label (Render wording)",
  },
  "services.startCommandHint": {
    message: "El comando que inicia este servicio tras un build correcto.",
    description: "Build & Deploy: native start-command help text",
  },
  "services.dockerCommandHint": {
    message:
      "Anula el CMD del Dockerfile. Déjalo en blanco para usar el comando predeterminado de la imagen.",
    description: "Build & Deploy: Docker Command help text",
  },
  "services.startCommandConfirmEmpty": {
    message: "el comando predeterminado",
    description: "Build & Deploy: empty command phrase in confirmation title",
  },
  "services.startCommandPlaceholder": {
    message: "p. ej. npm start",
    description: "Build & Deploy: start-command input placeholder",
  },
  "services.startCommandEdit": {
    message: "Editar comando de inicio",
    description: "Build & Deploy: accessible command edit button label",
  },
  "services.dockerCommandEdit": {
    message: "Editar comando de Docker",
    description: "Build & Deploy: accessible Docker Command edit button label",
  },
  "services.dockerCommandPlaceholder": {
    message: "p. ej. bin/server",
    description: "Build & Deploy: Docker Command input placeholder",
  },
  "services.startCommandConfirmTitle": {
    message: "¿Cambiar el comando de inicio a {value}?",
    description: "Build & Deploy: command-change confirmation title",
  },
  "services.dockerCommandConfirmTitle": {
    message: "¿Cambiar el comando de Docker a {value}?",
    description: "Build & Deploy: Docker Command confirmation title",
  },
  "services.startCommandConfirmBody": {
    message:
      "El servicio se vuelve a desplegar con el nuevo comando. Las solicitudes en curso terminan antes de reemplazar las instancias antiguas.",
    description: "Build & Deploy: command-change confirmation body",
  },
  "services.startCommandConfirmBodyNeverLive": {
    message:
      "El servicio se despliega con el nuevo comando. Aún no sirve nada: pasa a estar activo cuando un despliegue tenga éxito.",
    description:
      "Deploy: command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.startCommandSuccess": {
    message: "Comando de inicio actualizado.",
    description: "Toast after setStartCommand succeeds",
  },
  "services.startCommandError": {
    message: "No se pudo actualizar el comando de inicio. Inténtalo de nuevo.",
    description: "Toast after setStartCommand fails",
  },
  "services.dockerCommandSuccess": {
    message: "Comando de Docker actualizado.",
    description:
      "Toast after a Dockerfile or Existing Image service's Docker Command is saved",
  },
  "services.dockerCommandError": {
    message: "No se pudo actualizar el comando de Docker. Inténtalo de nuevo.",
    description:
      "Toast when saving a Dockerfile or Existing Image service's Docker Command fails",
  },
  "services.buildCommandLabel": {
    message: "Comando de build",
    description:
      "Build & Deploy: build-command field label (all service types' settings + the New Service form)",
  },
  "services.buildCommandHint": {
    message:
      "El comando que compila tu servicio (p. ej., npm run build). Déjalo en blanco para usar el valor predeterminado del runtime.",
    description:
      "Build & Deploy: build-command help text — shown for every service type, so it must not assume static-site output",
  },
  "services.buildCommandConfirmEmpty": {
    message: "Valor predeterminado del runtime",
    description:
      "Build & Deploy: empty build-command phrase in confirmation title",
  },
  "services.buildCommandBlank": {
    message: "No puede estar vacío",
    description:
      "Build & Deploy: inline error when a non-static service's build command is saved blank (Render's \"Cannot be blank\")",
  },
  "services.buildCommandPlaceholder": {
    message: "npm run build",
    description: "Build & Deploy: build-command input placeholder",
  },
  "services.buildCommandEdit": {
    message: "Editar comando de build",
    description: "Build & Deploy: accessible build-command edit button label",
  },
  "services.buildCommandConfirmTitle": {
    message: "¿Cambiar el comando de build a {value}?",
    description: "Build & Deploy: build-command change confirmation title",
  },
  "services.buildCommandConfirmBody": {
    message:
      "El servicio se volverá a desplegar con el nuevo comando de build. Las solicitudes existentes se drenarán antes de reemplazar las instancias antiguas.",
    description: "Build & Deploy: build-command change confirmation body",
  },
  "services.buildCommandConfirmBodyNeverLive": {
    message:
      "El servicio se compila y despliega con el nuevo comando de build. Aún no sirve nada: pasa a estar activo cuando un despliegue tenga éxito.",
    description:
      "Build & Deploy: build-command change confirm body for a service that has never gone live (w4/548)",
  },
  "services.buildCommandConfirmBodyStatic": {
    message:
      "Esto inicia una recompilación con el nuevo comando de build. Tu sitio sigue sirviendo su versión publicada actual hasta que el nuevo build se publique correctamente.",
    description:
      "Build & Deploy: static-site build-command change confirmation body (atomic publish, no instances)",
  },
  "services.buildCommandConfirmBodyCron": {
    message:
      "Esto inicia una recompilación con el nuevo comando de build. Las futuras ejecuciones programadas usarán el nuevo build cuando tenga éxito.",
    description:
      "Build & Deploy: cron-job build-command change confirmation body (no long-running instances to drain)",
  },
  "services.staticBuildConfirmBodyNeverLive": {
    message:
      "Esto inicia un build con el cambio. Tu sitio aún no está publicado: pasa a estar activo cuando este build tenga éxito.",
    description:
      "Build & Deploy: a static site's build-command or root-directory change confirm body when the site has never been published (w4/548)",
  },
  "services.buildCommandSuccess": {
    message: "Comando de build actualizado.",
    description: "Toast after setBuildCommand succeeds",
  },
  "services.buildCommandError": {
    message: "No se pudo actualizar el comando de build. Inténtalo de nuevo.",
    description: "Toast after setBuildCommand fails",
  },
  "services.dockerfilePathLabel": {
    message: "Ruta del Dockerfile",
    description: "Build & Deploy: Dockerfile-path field label",
  },
  "services.dockerfilePathHint": {
    message:
      "Ruta al Dockerfile, relativa al directorio raíz. Déjala en blanco para usar Dockerfile.",
    description: "Build & Deploy: Dockerfile-path help text",
  },
  "services.dockerfilePathConfirmEmpty": {
    message: "el Dockerfile predeterminado",
    description: "Build & Deploy: empty Dockerfile-path confirmation phrase",
  },
  "services.dockerfilePathPlaceholder": {
    message: "p. ej. docker/Dockerfile.prod",
    description: "Build & Deploy: Dockerfile-path input placeholder",
  },
  "services.dockerfilePathEdit": {
    message: "Editar ruta del Dockerfile",
    description: "Build & Deploy: accessible Dockerfile-path edit label",
  },
  "services.dockerfilePathConfirmTitle": {
    message: "¿Cambiar la ruta del Dockerfile a {value}?",
    description: "Build & Deploy: Dockerfile-path confirmation title",
  },
  "services.dockerfilePathConfirmBody": {
    message:
      "El servicio se recompila desde el Dockerfile seleccionado y despliega la imagen resultante.",
    description: "Build & Deploy: Dockerfile-path confirmation body",
  },
  "services.dockerfilePathSuccess": {
    message: "Ruta del Dockerfile actualizada.",
    description: "Toast after setDockerfilePath succeeds",
  },
  "services.dockerfilePathError": {
    message:
      "No se pudo actualizar la ruta del Dockerfile. Inténtalo de nuevo.",
    description: "Toast after setDockerfilePath fails",
  },
  "services.dockerContextLabel": {
    message: "Directorio de contexto de build de Docker",
    description: "Build & Deploy: Docker build context field label (w8/m128)",
  },
  "services.dockerContextHint": {
    message:
      "Contexto de build, relativo al directorio raíz. Déjalo en blanco para usar el directorio raíz.",
    description: "Build & Deploy: Docker build context help text",
  },
  "services.dockerContextConfirmEmpty": {
    message: "el directorio raíz",
    description:
      "Build & Deploy: empty Docker build context confirmation phrase",
  },
  "services.dockerContextPlaceholder": {
    message: "p. ej. .",
    description: "Build & Deploy: Docker build context input placeholder",
  },
  "services.dockerContextEdit": {
    message: "Editar directorio de contexto de build de Docker",
    description: "Build & Deploy: accessible Docker build context edit label",
  },
  "services.dockerContextConfirmTitle": {
    message: "¿Cambiar el directorio de contexto de build de Docker a {value}?",
    description: "Build & Deploy: Docker build context confirmation title",
  },
  "services.dockerContextConfirmBody": {
    message:
      "El servicio se recompila con el nuevo contexto de build y despliega la imagen resultante.",
    description: "Build & Deploy: Docker build context confirmation body",
  },
  "services.dockerContextSuccess": {
    message: "Directorio de contexto de build de Docker actualizado.",
    description: "Toast after setDockerContext succeeds",
  },
  "services.dockerContextError": {
    message:
      "No se pudo actualizar el directorio de contexto de build de Docker. Inténtalo de nuevo.",
    description: "Toast after setDockerContext fails",
  },
  "services.buildFilterLabel": {
    message: "Filtros de build",
    description: "Build & Deploy: label for the build-filters editor",
  },
  "services.buildFilterHint": {
    message:
      "Activa un despliegue solo cuando un push de git cambie archivos coincidentes. Las rutas son patrones glob relativos a la raíz del repositorio, aunque haya un directorio raíz definido (p. ej. src/**, **/*.md).",
    description: "Build & Deploy: help text for the build-filters editor",
  },
  "services.buildFilterIncludedTitle": {
    message: "Rutas incluidas",
    description: "Build & Deploy: title for the included-paths list",
  },
  "services.buildFilterIncludedHint": {
    message:
      "Un push despliega solo si un archivo modificado coincide con alguna de estas, incluso fuera del directorio raíz. Vacío significa que se incluyen todas las rutas dentro del directorio raíz.",
    description: "Build & Deploy: help text for the included-paths list",
  },
  "services.buildFilterIncludedPlaceholder": {
    message: "p. ej. src/**",
    description: "Build & Deploy: placeholder for an included-path input",
  },
  "services.buildFilterAddIncluded": {
    message: "Añadir ruta incluida",
    description: "Build & Deploy: add-row button for the included-paths list",
  },
  "services.buildFilterRemoveIncluded": {
    message: "Quitar ruta incluida",
    description: "Build & Deploy: remove-row label for an included path",
  },
  "services.buildFilterIgnoredTitle": {
    message: "Rutas ignoradas",
    description: "Build & Deploy: title for the ignored-paths list",
  },
  "services.buildFilterIgnoredHint": {
    message:
      "Un archivo modificado que coincida con alguna de estas nunca activa un despliegue, aunque también coincida con una ruta incluida.",
    description: "Build & Deploy: help text for the ignored-paths list",
  },
  "services.buildFilterIgnoredPlaceholder": {
    message: "p. ej. docs/**",
    description: "Build & Deploy: placeholder for an ignored-path input",
  },
  "services.buildFilterAddIgnored": {
    message: "Añadir ruta ignorada",
    description: "Build & Deploy: add-row button for the ignored-paths list",
  },
  "services.buildFilterRemoveIgnored": {
    message: "Quitar ruta ignorada",
    description: "Build & Deploy: remove-row label for an ignored path",
  },
  "services.buildPathTooLong": {
    message: "Máximo 512 bytes",
    description:
      "Inline error under a Root Directory, Dockerfile Path, Docker Build Context or Build Filter pattern over the server's 512-byte limit; a Chinese character is 3 bytes (w21/045)",
  },
  "services.buildPathControlChar": {
    message: "No debe contener un carácter de control ni una tabulación",
    description:
      "Inline error under a build path or Build Filter pattern with a control character (w21/045)",
  },
  "services.buildPathBackslash": {
    message: "Usa / como separador de ruta, no \\",
    description:
      "Inline error under a build path or Build Filter pattern with a backslash (w21/045)",
  },
  "services.buildPathAbsolute": {
    message: "Debe ser relativa al repositorio y no empezar con /",
    description:
      "Inline error under a build path or Build Filter pattern that starts with / (w21/045)",
  },
  "services.buildPathDotDot": {
    message: "Debe permanecer dentro del repositorio: sin segmentos ..",
    description:
      "Inline error under a build path or Build Filter pattern with a .. segment (w21/045)",
  },
  "services.buildPathEmptySegment": {
    message: "No debe tener segmentos vacíos: sin // ni / al final",
    description:
      "Inline error under a Dockerfile Path or Docker Build Context with an empty path segment; the Root Directory normalizes these away (w21/045)",
  },
  "services.buildFilterUnclosedClass": {
    message: "Un [ nunca se cierra con un ]",
    description:
      "Inline error under a Build Filter glob with an unclosed character class (w21/045)",
  },
  "services.healthCheckPathSlash": {
    message:
      "Debe empezar con /, o estar vacía para una comprobación solo del puerto",
    description:
      "Inline error under a Health Check Path that does not start with / (w21/045)",
  },
  "services.buildFilterSave": {
    message: "Guardar filtros de build",
    description: "Build & Deploy: save button for the build-filters editor",
  },
  "services.buildFilterSuccess": {
    message: "Filtros de build actualizados.",
    description: "Toast after setBuildFilter succeeds",
  },
  "services.buildFilterError": {
    message:
      "No se pudieron actualizar los filtros de build. Inténtalo de nuevo.",
    description: "Toast after setBuildFilter fails",
  },
  "services.preDeployLabel": {
    message: "Comando previo al despliegue",
    description: "Build & Deploy: label for the pre-deploy command field",
  },
  "services.preDeployHint": {
    message:
      "Se ejecuta una vez sobre la nueva imagen antes de que sirva tráfico (p. ej. una migración de base de datos). Un código de salida distinto de cero hace fallar el despliegue y mantiene activa la versión anterior.",
    description: "Build & Deploy: help text for the pre-deploy command field",
  },
  "services.preDeployPaidOnly": {
    message:
      "El comando previo al despliegue solo está disponible para instancias de pago.",
    description:
      "Tooltip on the lock of a Free service's Pre-Deploy Command field, and the create form's note under it (Render's words; paid web services, private services and background workers, w8/m131, w1/m1126)",
  },
  "services.preDeployPlaceholder": {
    message: "p. ej. npm run migrate",
    description: "Build & Deploy: placeholder for the pre-deploy command input",
  },
  "services.preDeployEdit": {
    message: "Editar comando previo al despliegue",
    description:
      "Build & Deploy: accessible label for the pre-deploy edit-pencil button",
  },
  "services.healthCheckPathConfirmTitle": {
    message: "¿Cambiar la ruta de comprobación de estado a {value}?",
    description:
      "Settings: Health Check Path change confirmation title (w4/616)",
  },
  "services.healthCheckPathConfirmEmpty": {
    message: "una comprobación TCP",
    description:
      "Settings: empty Health Check Path phrase in its confirmation title",
  },
  "services.maxShutdownDelayConfirmTitle": {
    message: "¿Cambiar el retraso máximo de apagado a {value} segundos?",
    description:
      "Settings: Max shutdown delay change confirmation title (w4/616)",
  },
  "services.preDeployConfirmTitle": {
    message: "¿Cambiar el comando previo al despliegue a {value}?",
    description:
      "Settings: Pre-Deploy Command change confirmation title (w4/616)",
  },
  "services.preDeployConfirmEmpty": {
    message: "ningún comando previo al despliegue",
    description:
      "Settings: empty Pre-Deploy Command phrase in its confirmation title",
  },
  "services.settingRedeployConfirmBody": {
    message:
      "El servicio se vuelve a desplegar con la nueva configuración. Las solicitudes en curso terminan antes de reemplazar las instancias antiguas.",
    description:
      "Settings: confirmation body for a setting whose save starts a deploy (w4/616)",
  },
  "services.settingRedeployConfirmBodyNeverLive": {
    message:
      "El servicio se despliega con la nueva configuración. Aún no sirve nada: pasa a estar activo cuando un despliegue tenga éxito.",
    description:
      "Settings: deploying-setting confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeployConfirmBody": {
    message:
      "El servicio se vuelve a desplegar y el nuevo comando se ejecuta antes de que la nueva versión pase a estar activa. Las solicitudes en curso terminan antes de reemplazar las instancias antiguas.",
    description:
      "Settings: Pre-Deploy Command change confirmation body (w4/616)",
  },
  "services.preDeployConfirmBodyNeverLive": {
    message:
      "El servicio se despliega y el nuevo comando se ejecuta antes de que la versión pase a estar activa. Aún no sirve nada: pasa a estar activo cuando un despliegue tenga éxito.",
    description:
      "Settings: Pre-Deploy Command confirmation body for a service that has never gone live (w4/616)",
  },
  "services.preDeploySuccess": {
    message:
      "Comando previo al despliegue actualizado. Se inició un nuevo despliegue.",
    description: "Toast after setPreDeployCommand succeeds",
  },
  "services.preDeployError": {
    message:
      "No se pudo actualizar el comando previo al despliegue. Inténtalo de nuevo.",
    description: "Toast after setPreDeployCommand fails",
  },
  "services.autoDeployLabel": {
    message: "Despliegue automático",
    description: "Build & Deploy: label for the auto-deploy toggle",
  },
  "services.autoDeployOnCommit": {
    message: "En cada commit",
    description:
      "Auto-Deploy select option: redeploy on every matching git push (Render's autoDeployTrigger 'commit', w5/m53)",
  },
  "services.autoDeployAfterChecks": {
    message: "Tras superar las comprobaciones de CI",
    description:
      "Auto-Deploy select option: redeploy a pushed commit once all its GitHub checks pass (Render's autoDeployTrigger 'checksPass', w1/m181)",
  },
  "services.autoDeployOn": {
    message: "Activado",
    description:
      "Auto-Deploy select option for a Build-Source-linked service: deploy whenever a new build of the Build Source succeeds",
  },
  "services.autoDeployOff": {
    message: "Desactivado",
    description:
      "Auto-Deploy select option: never redeploy on push (Render's autoDeployTrigger 'off')",
  },
  "services.autoDeployEdit": {
    message: "Editar despliegue automático",
    description:
      "Accessible label for the Auto-Deploy select's edit-pencil button",
  },
  "services.autoDeployViaGitHub": {
    message:
      "Un push a la rama seguida vuelve a desplegar automáticamente mediante la app de GitHub.",
    description:
      "Build & Deploy: source indicator when the connected GitHub App installation grants THIS repo (pushDeliveryMethod github_app)",
  },
  "services.autoDeployViaWebhook": {
    message:
      "Un push solo vuelve a desplegar si el webhook de git manual del repositorio está configurado con el BEX_WEBHOOK_SECRET de esta instalación.",
    description:
      "Build & Deploy: source indicator when the GitHub App cannot deliver a push for this repo — no connection, another git host, or a repo the installation does not grant (pushDeliveryMethod manual_webhook)",
  },
  "services.autoDeployUnavailable": {
    message:
      "El despliegue automático no puede ejecutarse para este repositorio: GitHub no envía sus pushes a bex. Conecta el repositorio mediante la app de GitHub o activa los despliegues con el Deploy Hook.",
    description:
      "Build & Deploy: source indicator when no push can reach bex for this repo — the GitHub App does not cover it and this install rejects the shared manual webhook key (pushDeliveryMethod unavailable, w4/483)",
  },
  "services.autoDeployDeliveryUnknown": {
    message:
      "Comprobando cómo llega a bex un push a la rama seguida… Si esto persiste, GitHub no es accesible y no se puede confirmar el método de entrega.",
    description:
      "Build & Deploy: source indicator while the per-repo push-delivery check is loading or returned unknown (GitHub unreachable) — states the uncertainty instead of naming a mechanism (w6/m99)",
  },
  "services.autoDeployOnSuccess": {
    message: "Despliegue automático activado.",
    description: "Toast after enabling auto-deploy",
  },
  "services.autoDeployChecksSuccess": {
    message:
      "El despliegue automático ahora espera a que pasen las comprobaciones de CI.",
    description: "Toast after choosing After CI Checks Pass",
  },
  "services.autoDeployOffSuccess": {
    message: "Despliegue automático desactivado.",
    description: "Toast after disabling auto-deploy",
  },
  "services.autoDeployError": {
    message: "No se pudo cambiar el despliegue automático. Inténtalo de nuevo.",
    description: "Toast after setAutoDeploy fails",
  },
  "services.deployHookTitle": {
    message: "Deploy Hook",
    description: "Settings tab: secret Deploy Hook section title",
  },
  "services.deployHookDescription": {
    message: "Activa un despliegue desde CI con una única URL secreta.",
    description: "Settings tab: Deploy Hook section description",
  },
  "services.deployHookURLLabel": {
    message: "URL del Deploy Hook",
    description: "Accessible label for the secret Deploy Hook URL field",
  },
  "services.deployHookReveal": {
    message: "Mostrar la URL del Deploy Hook",
    description: "Accessible label for the reveal-secret button",
  },
  "services.deployHookHide": {
    message: "Ocultar la URL del Deploy Hook",
    description: "Accessible label for the hide-secret button",
  },
  "services.deployHookCopy": {
    message: "Copiar la URL del Deploy Hook",
    description: "Accessible label for the Deploy Hook copy button",
  },
  "services.deployHookCopied": {
    message: "URL del Deploy Hook copiada.",
    description: "Toast after copying the Deploy Hook URL",
  },
  "services.deployHookCopyError": {
    message: "No se pudo copiar la URL del Deploy Hook.",
    description: "Toast after Deploy Hook URL clipboard failure",
  },
  "services.deployHookSecretHint": {
    message:
      "Mantén esta URL en secreto. Cualquiera que la tenga puede desplegar este servicio sin una clave de API.",
    description: "Security warning below the Deploy Hook URL",
  },
  "services.deployHookRegenerate": {
    message: "Regenerar Hook",
    description: "Deploy Hook rotation button",
  },
  "services.deployHookRegenerateTitle": {
    message: "¿Regenerar el Deploy Hook?",
    description: "Deploy Hook rotation confirmation title",
  },
  "services.deployHookRegenerateWarning": {
    message:
      "La URL actual dejará de funcionar de inmediato. Actualiza todos los sistemas de CI, cron jobs e integraciones que la usen.",
    description: "Deploy Hook rotation confirmation warning",
  },
  "services.deployHookCancel": {
    message: "Cancelar",
    description: "Deploy Hook rotation confirmation cancel button",
  },
  "services.deployHookRegenerateConfirm": {
    message: "Regenerar",
    description: "Deploy Hook rotation confirmation action",
  },
  "services.deployHookRegenerated": {
    message: "Deploy Hook regenerado. La URL anterior ya no funciona.",
    description: "Toast after successful Deploy Hook rotation",
  },
  "services.deployHookRegenerateError": {
    message: "No se pudo regenerar el Deploy Hook. Inténtalo de nuevo.",
    description: "Toast after Deploy Hook rotation fails",
  },
  "services.deployHookLoadError": {
    message: "No se pudo cargar la URL del Deploy Hook.",
    description: "Deploy Hook section query error",
  },
  "services.colType": {
    message: "Tipo",
    description: "Services table column header (service type)",
  },
  "services.typeWeb": {
    message: "Web Service",
    description: "Service-type badge: an HTTP service exposed at a URL",
  },
  "services.typePrivate": {
    message: "Private Service",
    description:
      "Service-type badge: an HTTP service reachable only in-cluster",
  },
  "services.typeWorker": {
    message: "Background Worker",
    description: "Service-type badge: runs with no HTTP port/URL",
  },
  "services.typeCron": {
    message: "Cron Job",
    description: "Service-type badge: runs a command on a schedule",
  },
  "services.typeStatic": {
    message: "Static Site",
    description:
      "Service-type badge: built output served from the object-store origin",
  },
  "services.staticTitle": {
    message: "Static Site",
    description:
      "Settings section title for a static site's publish dir + edge rules",
  },
  "services.staticDescription": {
    message:
      "El directorio de salida publicado y las reglas de borde que se aplican al servirlo.",
    description: "Static Site settings section description",
  },
  "services.staticEdgeRulesHint": {
    message:
      "Las redirecciones/reescrituras y los encabezados de respuesta tienen sus propias páginas:",
    description:
      "Settings hint pointing at the dedicated Redirects/Rewrites + Headers pages",
  },
  "services.staticCancel": {
    message: "Cancelar",
    description: "Cancel an inline edit",
  },
  "services.publishPathEscapes": {
    message:
      "Esta ruta sale del repositorio. Un directorio de publicación se resuelve desde el directorio raíz, así que quita los segmentos ..",
    description:
      "Inline error under a repo-backed static site's publish directory whose .. segments leave the checkout (w21/050)",
  },
  "services.publishPathControlChar": {
    message: "No debe contener un carácter de control ni un salto de línea",
    description:
      "Inline error under a static site's publish directory with a control character (w21/050)",
  },
  "services.publishPathLabel": {
    message: "Directorio de publicación",
    description: "Label for a static site's publishPath",
  },
  "services.publishPathPlaceholder": {
    message: "dist",
    description: "Placeholder for the publish directory input",
  },
  "services.publishPathEdit": {
    message: "Editar directorio de publicación",
    description:
      "Accessible label for the publish-directory edit-pencil button",
  },
  "services.publishPathHint": {
    message:
      "El directorio de salida del build que se sirve como raíz del sitio (p. ej. dist, build, public). Cambiarlo vuelve a publicar el sitio.",
    description: "Help text under the publish directory field",
  },
  "services.publishPathSaved": {
    message: "Directorio de publicación actualizado",
    description: "Toast after saving a static site's publishPath",
  },
  "services.publishPathRepublishNote": {
    message: "El sitio se volverá a publicar en breve.",
    description: "Toast description after changing publishPath",
  },
  "services.publishPathError": {
    message: "No se pudo actualizar el directorio de publicación",
    description: "Error toast for a failed publishPath change",
  },
  "services.routesTitle": {
    message: "Redirecciones y reescrituras",
    description: "Title for the static-site routes editor",
  },
  "services.routesHint": {
    message:
      "Se evalúan en orden y gana la primera coincidencia. Una redirección devuelve 301; una reescritura sirve otra ruta (un fallback de SPA reescribe /* a /index.html). Un segmento :name captura un segmento de ruta, p. ej. /blog/posts/:postid → /blog/:postid.",
    description: "Help text for the routes editor",
  },
  "services.routeAdd": {
    message: "Añadir regla",
    description: "Add a route rule",
  },
  "services.routeType": {
    message: "Acción",
    description: "Route action column (Redirect or Rewrite)",
  },
  "services.routeSource": {
    message: "Origen",
    description: "Route source-path column",
  },
  "services.routeDestination": {
    message: "Destino",
    description: "Route destination-path column",
  },
  "services.routeRewrite": {
    message: "Reescritura",
    description: "Route type: rewrite",
  },
  "services.routeRedirect": {
    message: "Redirección",
    description: "Route type: redirect",
  },
  "services.routeTypeAria": {
    message: "Acción de la regla {n}",
    description:
      "A route rule's action select (aria-label), named by its row as Remove rule {n} is (w4/541)",
  },
  "services.routeSourceAria": {
    message: "Origen de la regla {n}",
    description:
      "A route rule's source field (aria-label), named by its row (w4/541)",
  },
  "services.routeDestinationAria": {
    message: "Destino de la regla {n}",
    description:
      "A route rule's destination field (aria-label), named by its row (w4/541)",
  },
  "services.routeMoveUp": {
    message: "Subir la regla {n}",
    description: "Move a route rule higher in priority order (aria-label)",
  },
  "services.routeMoveDown": {
    message: "Bajar la regla {n}",
    description: "Move a route rule lower in priority order (aria-label)",
  },
  "services.routeRemove": {
    message: "Quitar la regla {n}",
    description: "Remove a route rule (aria-label)",
  },
  "services.routesLimitReached": {
    message: "Se alcanzó el máximo de {max} reglas.",
    description:
      "Helper note shown when the static-site routes editor reaches the 100-rule limit",
  },
  "services.routesLimitExceeded": {
    message:
      "Se permiten como máximo {max} reglas. Quita las reglas sobrantes para guardar.",
    description:
      "Inline error blocking Save when a static-site routes draft exceeds the 100-rule limit",
  },
  "services.routesSave": {
    message: "Guardar rutas",
    description: "Save the routes list",
  },
  "services.staticRuleRequired": {
    message: "Obligatorio",
    description: "Inline error under an empty static-site rule field (w4/145)",
  },
  "services.staticRulePathSlash": {
    message: "Debe ser una ruta que empiece con /",
    description:
      "Inline error under a static-site rule path that doesn't start with / (w4/145)",
  },
  "services.staticRuleExternalHost": {
    message:
      "Usa una URL http(s) simple con un host fijo, p. ej. https://example.org/new",
    description:
      "Inline error under a redirect destination that is an absolute URL without a literal host (w8/162)",
  },
  "services.staticRuleRewritePublicHost": {
    message:
      "Debe ser un host accesible públicamente, no una dirección privada, de bucle local, link-local ni interna",
    description:
      "Inline error under an external rewrite destination targeting a non-public or cluster-internal host (ADR103 #4)",
  },
  "services.staticRuleLocalPath": {
    message: "Debe ser una ruta de este sitio, no //host",
    description:
      "Inline error under a redirect/rewrite destination that is a network-path reference (w4/145)",
  },
  "services.staticRuleDestinationPathOrUrl": {
    message: "Debe ser una ruta o una URL http(s)",
    description:
      "Inline error under a redirect/rewrite destination whose first segment reads as a scheme other than http(s), such as javascript: (w33/007)",
  },
  "services.staticRuleFixRows": {
    message: "Corrige las filas marcadas para guardar.",
    description:
      "Note beside a disabled Save while a static-site rule row is invalid (w4/145)",
  },
  "services.staticRuleEmptyRow": {
    message: "Rellena o quita la fila vacía para guardar.",
    description:
      "Note beside a disabled Save while a static-site rule row is still completely empty (w4/145)",
  },
  "services.staticRuleRow": {
    message: "Fila {row}:",
    description:
      "Prefix naming the 1-based rule row in a server refusal, replacing its zero-based wire index (w4/145)",
  },
  "services.staticRulePathTooLong": {
    message: "Máximo 2048 bytes",
    description:
      "Inline error under an over-long static-site rule path; the server counts UTF-8 bytes, so a Chinese character is 3 (w4/402, w21/043)",
  },
  "services.staticRuleSourceRepeatsPlaceholder": {
    message: "Cada :name solo puede aparecer una vez en el origen",
    description:
      "Inline error under a redirect/rewrite source that declares the same :name placeholder twice (w21/043)",
  },
  "services.staticRuleUndeclaredPlaceholder": {
    message: "Usa un :name que el origen no declara",
    description:
      "Inline error under a redirect/rewrite destination whose :name placeholder (other than :splat) the source never declares (w21/043)",
  },
  "services.staticRuleHeaderNameTooLong": {
    message: "Máximo 256 caracteres",
    description: "Inline error under an over-long header name (w4/402)",
  },
  "services.staticRuleHeaderNameInvalid": {
    message: "No es un nombre de encabezado HTTP válido",
    description:
      "Inline error under a header name with characters a header name can't hold (w4/402)",
  },
  "services.staticRuleHeaderNameReserved": {
    message: "Este encabezado lo define el servidor y no se puede anular",
    description:
      "Inline error under a reserved header name such as Content-Length (w4/402)",
  },
  "services.staticRuleHeaderValueTooLong": {
    message: "Máximo 4096 bytes",
    description: "Inline error under an over-long header value (w4/402)",
  },
  "services.staticRuleHeaderValueInvalid": {
    message: "Contiene un carácter que un valor de encabezado no admite",
    description:
      "Inline error under a header value with a control character (w4/402)",
  },
  "services.staticRuleCookieDomain": {
    message: "Set-Cookie no puede definir un Domain en alojamiento compartido",
    description:
      "Inline error under a Set-Cookie value carrying a Domain attribute (w4/402)",
  },
  "services.staticRoutesSaved": {
    message: "Rutas actualizadas",
    description: "Toast after saving routes",
  },
  "services.staticRoutesError": {
    message: "No se pudieron actualizar las rutas",
    description: "Error toast for a failed routes save",
  },
  "services.headersTitle": {
    message: "Encabezados de respuesta",
    description: "Title for the static-site custom-headers editor",
  },
  "services.headersHint": {
    message:
      "Encabezados de respuesta personalizados que se añaden a las respuestas cuya ruta coincide. Los encabezados de estructura del cuerpo y de conexión, como Content-Length, los define el servidor y no se pueden anular. Define Content-Encoding solo en archivos que estén realmente almacenados comprimidos.",
    description: "Help text for the headers editor",
  },
  "services.headerAdd": {
    message: "Añadir encabezado",
    description: "Add a custom header",
  },
  "services.headerPath": {
    message: "Ruta",
    description: "Header path column",
  },
  "services.headerName": {
    message: "Nombre",
    description: "Header name column",
  },
  "services.headerValue": {
    message: "Valor",
    description: "Header value column",
  },
  "services.headerPathAria": {
    message: "Ruta del encabezado {n}",
    description:
      "A header rule's path field (aria-label), named by its row as Remove header {n} is (w4/541)",
  },
  "services.headerNameAria": {
    message: "Nombre del encabezado {n}",
    description:
      "A header rule's name field (aria-label), named by its row (w4/541)",
  },
  "services.headerValueAria": {
    message: "Valor del encabezado {n}",
    description:
      "A header rule's value field (aria-label), named by its row (w4/541)",
  },
  "services.headerRemove": {
    message: "Quitar el encabezado {n}",
    description: "Remove a header (aria-label)",
  },
  "services.headersLimitReached": {
    message: "Se alcanzó el máximo de {max} encabezados.",
    description:
      "Helper note shown when the static-site headers editor reaches the 100-header limit",
  },
  "services.headersLimitExceeded": {
    message:
      "Se permiten como máximo {max} encabezados. Quita los encabezados sobrantes para guardar.",
    description:
      "Inline error blocking Save when a static-site headers draft exceeds the 100-header limit",
  },
  "services.headersSave": {
    message: "Guardar encabezados",
    description: "Save the headers list",
  },
  "services.staticHeadersSaved": {
    message: "Encabezados actualizados",
    description: "Toast after saving headers",
  },
  "services.staticHeadersError": {
    message: "No se pudieron actualizar los encabezados",
    description: "Error toast for a failed headers save",
  },
  "services.typeUnknown": {
    message: "Servicio",
    description: "Service-type badge fallback for an unrecognized type",
  },
  "services.cronRunColDuration": {
    message: "Duración",
    description:
      "Cron Runs page: the Duration column's header, and a row's duration for assistive tech (Render's DURATION, w3/m556)",
  },
  "services.cronRunStatusSucceeded": {
    message: "Ejecución correcta",
    description:
      "Cron Runs page: a successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusFailed": {
    message: "Ejecución fallida",
    description:
      "Cron Runs page: a failed run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusCanceled": {
    message: "Cancelada",
    description:
      "Cron Runs page: a canceled run's status in its icon's tooltip, and its line when no one is named as canceling it (Render's text, w3/m556)",
  },
  "services.cronRunStatusInProgress": {
    message: "En curso",
    description:
      "Cron Runs page: the status of a run that has not ended, started or not, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunStatusLastSuccessful": {
    message: "Última ejecución correcta",
    description:
      "Cron Runs page: the newest successful run's status, in its icon's tooltip (Render's text, w3/m556)",
  },
  "services.cronRunCancel": {
    message: "Cancelar",
    description:
      "Cron Runs page: a run in progress's Cancel button, which cancels it at once (Render's text, w3/m556)",
  },
  "services.cronRunCancelError": {
    message: "No se pudo cancelar la ejecución de cron.",
    description: "Toast after cron run cancellation fails",
  },
  "services.cronTriggerRun": {
    message: "Iniciar ejecución",
    description: "Button that fires an immediate cron run (Render parity)",
  },
  "services.cronTriggerError": {
    message:
      "No se pudo iniciar una ejecución. Inténtalo de nuevo en un momento.",
    description:
      "Toast, kept until dismissed, when Trigger Run fails and the server gave no message (Render's text, w3/m555)",
  },
  "services.cronTriggerForbidden": {
    message: "No tienes permiso para ejecutar este Cron Job.",
    description:
      "Toast, kept until dismissed, when Trigger Run is refused for permission (Render's text, w3/m555)",
  },
  "services.cronTriggerNoBuild": {
    message: "No se detectó ninguna build correcta. Consulta {deploys}.",
    description:
      "Tooltip of a disabled Trigger Run on a repo-backed cron job whose build never succeeded; {deploys} is a link to its Deploys page, named by services.navDeploys (Render's text, w3/m555)",
  },
  "services.cronTriggerSuspended": {
    message: "Reanuda este Cron Job para iniciar una ejecución.",
    description:
      "Tooltip of a disabled Trigger Run while the cron job is suspended, shown in the Runs page's empty states (Render's text, w3/m556)",
  },
  "services.cronRunsLoadMore": {
    message: "Cargar más",
    description: "Cron run history pagination button",
  },
  "services.cronRunsLoadingMore": {
    message: "Cargando…",
    description: "Cron run history pagination busy label",
  },
  "services.cronRunsLoadError": {
    message: "No se pudieron cargar las ejecuciones de cron.",
    description: "Cron run history read error",
  },
  "services.cronRunsLoadFailed": {
    message:
      "Lo sentimos. No pudimos cargar las ejecuciones de este Cron Job. ¿Recargas e intentas de nuevo?",
    description:
      "Cron Runs page: the warning shown in place of the list when the runs could not be read (Render's text, w3/m556)",
  },
  "services.cronRunsSearchPlaceholder": {
    message: "Buscar ejecuciones del Cron Job",
    description:
      "Cron Runs page: the search field's placeholder and name (Render's text, w3/m556)",
  },
  "services.cronRunsSearchClear": {
    message: "Borrar búsqueda",
    description:
      "Cron Runs page: the search field's clear button, for assistive tech (w3/m556)",
  },
  "services.cronRunsColRun": {
    message: "Ejecución",
    description:
      "Cron Runs page: the list's first column header, before the count (Render's RUN, w3/m556)",
  },
  "services.cronRunsColTrigger": {
    message: "Origen",
    description:
      "Cron Runs page: the Trigger column's header, and a row's trigger for assistive tech (Render's TRIGGER, w3/m556)",
  },
  "services.cronRunTitle": {
    message: "Ejecución del Cron Job",
    description: "Cron Runs page: a run row's title (Render's text, w3/m556)",
  },
  "services.cronRunStartedAgo": {
    message: "Ejecutado {timestamp}",
    description:
      'Cron Runs page: when a run started, under its title; {timestamp} is elapsed text like "2 hours ago" (Render\'s "Run 21h ago", w3/m556)',
  },
  "services.cronRunBy": {
    message: "por {user}",
    description:
      'Cron Runs page: after when a run started, the email of the user who triggered it (Render\'s "by <user>", w3/m556)',
  },
  "services.cronRunByYou": {
    message: "por ti",
    description:
      'Cron Runs page: after when a run started, when the viewer triggered it (Render\'s "by you", w3/m556)',
  },
  "services.cronRunCanceledBy": {
    message: "Cancelada por {user}",
    description:
      "Cron Runs page: a canceled run's line naming the email of the user who canceled it (Render's text, w3/m556)",
  },
  "services.cronRunCanceledByYou": {
    message: "Cancelada por ti",
    description:
      "Cron Runs page: a canceled run's line when the viewer canceled it (Render's \"Canceled by you\", w3/m556)",
  },
  "services.cronRunTriggerScheduled": {
    message: "Programada",
    description:
      "Cron Runs page: the trigger of a run the schedule started (Render's text, w3/m556)",
  },
  "services.cronRunTriggerManual": {
    message: "Manual",
    description:
      "Cron Runs page: the trigger of a run a user started (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchTitle": {
    message: "No hay resultados",
    description:
      "Cron Runs page: title when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsNoMatchBody": {
    message:
      "¿No encuentras lo que buscas? Prueba a ajustar la búsqueda y revisa si hay errores tipográficos.",
    description:
      "Cron Runs page: body when the search matches none of the loaded runs (Render's text, w3/m556)",
  },
  "services.cronRunsResetSearch": {
    message: "Restablecer búsqueda",
    description:
      "Cron Runs page: the button that clears a search that matched nothing (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentTitle": {
    message: "Este Cron Job no se ha ejecutado en los últimos 90 días.",
    description:
      "Cron Runs page: title when a cron job whose build succeeded lists no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyRecentBody": {
    message:
      "Puedes iniciar una ejecución manualmente o esperar a la siguiente ejecución programada.",
    description:
      "Cron Runs page: body when a cron job whose build succeeded lists no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverTitle": {
    message: "Este Cron Job aún no se ha ejecutado.",
    description:
      "Cron Runs page: title when a cron job whose build never succeeded has no runs (Render's text, w3/m556)",
  },
  "services.cronRunsEmptyNeverBody": {
    message:
      "Se ejecutará cuando termine su primera build, o puedes iniciar una ejecución manualmente.",
    description:
      "Cron Runs page: body when a cron job whose build never succeeded has no runs, above Trigger Run (Render's text, w3/m556)",
  },
  "services.cronRunsCount_one": {
    message: "{count} ejecución",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.cronRunsCount_many": {
    message: "{count} de ejecuciones",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.cronRunsCount_other": {
    message: "{count} ejecuciones",
    description:
      "Cron Runs page: the list's count, for assistive tech, beside RUN (Render's \"30 runs\", w3/m556)",
  },
  "services.suspendCardDescription": {
    message:
      "Suspender tu servicio lo apaga y deja de servir tráfico. Su URL y sus certificados se conservan, y puedes reanudarlo en cualquier momento.",
    description:
      "Settings tab suspend section description, for the types served at a public host",
  },
  "services.suspendCardDescriptionNoUrl": {
    message:
      "Suspender tu servicio lo apaga y deja de ejecutarse. Puedes reanudarlo en cualquier momento.",
    description:
      "Settings tab suspend section description, for private services and background workers — neither has a public URL or certificates to keep",
  },
  "services.resumeCardDescription": {
    message:
      "Reanudar tu servicio lo vuelve a poner en línea y empieza a servir tráfico de nuevo.",
    description: "Settings tab resume section description",
  },
  "services.resumeCardDescriptionCrashLoop": {
    message:
      "Suspendimos este servicio porque no logró iniciarse ni estar en buen estado de forma repetida durante 24 horas. Suele deberse a un error de configuración, un fallo en el código de la aplicación o un plan de cómputo demasiado pequeño. Corrige la causa y luego reanúdalo para volver a ponerlo en línea.",
    description:
      "Settings tab resume section description for a service the platform suspended for a crash loop (stuck_crashlooping)",
  },
  "services.resumeCardDescriptionCron": {
    message: "Reanudar este Cron Job reanuda las ejecuciones programadas.",
    description: "Settings tab resume section description for a cron job",
  },
  "services.deleteOrSuspendTitle": {
    message: "Eliminar o suspender",
    description:
      "Settings tab: the last section's title, Render's \"Delete or suspend\": the delete row, then the suspend or resume row (w1/m1125)",
  },
  "services.dangerZoneDescription": {
    message:
      "Eliminar un servicio lo quita de forma permanente, junto con su despliegue y su URL. Esta acción no se puede deshacer.",
    description:
      "Settings tab delete section description, for the types served at a public host",
  },
  "services.dangerZoneDescriptionNoUrl": {
    message:
      "Eliminar un servicio lo quita de forma permanente, junto con su despliegue. Esta acción no se puede deshacer.",
    description:
      "Settings tab delete section description, for private services, background workers and cron jobs — none of which have a URL to remove",
  },
  "services.deleteButton": {
    message: "Eliminar servicio",
    description: "Danger-zone button that opens the delete-confirm dialog",
  },
  "services.deleteConfirmTitle": {
    message: "¿Eliminar {name}?",
    description: "Delete-confirm dialog title",
  },
  "services.deleteConfirmBody": {
    message:
      "Esta acción no se puede deshacer. ¿Seguro que quieres eliminar este servicio ({type})?",
    description:
      "Delete-confirm dialog body ({type} = lowercase Render type words, e.g. 'web service')",
  },
  "services.deleteConfirmPrompt": {
    message: "Escribe {phrase} a continuación para confirmar.",
    description:
      "Body prompt naming Render's exact 'sudo delete <type> <name>' phrase (rendered bold by SudoCommandField)",
  },
  "services.deleteCancel": {
    message: "Cancelar",
    description: "Delete-confirm dialog cancel button",
  },
  "services.deleteConfirm": {
    message: "Eliminar servicio",
    description:
      "Delete-confirm dialog submit button (armed once the name matches)",
  },
  "services.deleteSuccess": {
    message: "{name} eliminado",
    description: "Toast on a successful service delete",
  },
  "services.deleteError": {
    message: "No se pudo eliminar {name}",
    description: "Toast on a failed service delete",
  },
  "services.newServiceButton": {
    message: "Nuevo servicio",
    description:
      "Button on the services list page that opens the create wizard",
  },
  "services.createTitle": {
    message: "Nuevo servicio",
    description: "Create-wizard page title",
  },
  "services.createWebTitle": {
    message: "Nuevo Web Service",
    description:
      "Create-wizard page title when the web_service type is selected",
  },
  "services.createWebDescription": {
    message:
      "Despliega un Web Service desde un repositorio Git o una imagen de Docker.",
    description:
      "Create-wizard page subtitle when the web_service type is selected",
  },
  "services.createPrivateTitle": {
    message: "Nuevo Private Service",
    description:
      "Create-wizard page title when the private_service type is selected",
  },
  "services.createPrivateDescription": {
    message:
      "Despliega un Private Service desde un repositorio Git o una imagen de Docker.",
    description:
      "Create-wizard page subtitle when the private_service type is selected",
  },
  "services.createWorkerTitle": {
    message: "Nuevo Background Worker",
    description:
      "Create-wizard page title when the background_worker type is selected",
  },
  "services.createWorkerDescription": {
    message:
      "Despliega un Background Worker desde un repositorio Git o una imagen de Docker.",
    description:
      "Create-wizard page subtitle when the background_worker type is selected",
  },
  "services.createStaticTitle": {
    message: "Nuevo Static Site",
    description:
      "Create-wizard page title when the static_site type is selected",
  },
  "services.createStaticDescription": {
    message: "Compila y despliega un Static Site desde un repositorio Git.",
    description:
      "Create-wizard page subtitle when the static_site type is selected",
  },
  "services.createCronTitle": {
    message: "Nuevo Cron Job",
    description: "Create-wizard page title when the cron_job type is selected",
  },
  "services.createCronDescription": {
    message: "Ejecuta un comando de forma recurrente según una programación.",
    description:
      "Create-wizard page subtitle when the cron_job type is selected",
  },
  "services.createSourceTitle": {
    message: "Código fuente",
    description: "Create-wizard source-picker section label",
  },
  "services.createTabGitHub": {
    message: "GitHub",
    description: "Create-wizard source-tab label for connected GitHub repos",
  },
  "services.createTabPublicGit": {
    message: "URL de Git pública",
    description: "Create-wizard source-tab label for a public git URL",
  },
  "services.createTabImage": {
    message: "Imagen existente",
    description: "Create-wizard source-tab label for a pre-built Docker image",
  },
  "services.createRepoSearchShort": {
    message: "Buscar…",
    description:
      "Repository search placeholder where the field is narrow (a phone); the field keeps its full accessible name",
  },
  "services.createRepoCurrent": {
    message: "Actual",
    description:
      "Update Source repository list: tag on the repository the service uses now, shown once another one is chosen",
  },
  "services.createRepoSearchPlaceholder": {
    message: "Buscar repositorios…",
    description: "Create-wizard GitHub tab repo-search input placeholder",
  },
  "services.createRepoPrivateBadge": {
    message: "Privado",
    description: "Badge on a private GitHub repo row in the repo picker",
  },
  "services.createRepoEmpty": {
    message: "No se encontraron repositorios.",
    description:
      "Create-wizard GitHub tab empty state (no repos in the installation)",
  },
  "services.createRepoNoMatch": {
    message: "Ningún repositorio coincide con tu búsqueda.",
    description:
      "Create-wizard GitHub tab empty state when the search filter returns nothing",
  },
  "services.createRepoEmptyHint": {
    message:
      "Da a bex acceso a un repositorio en GitHub o conecta otra cuenta.",
    description:
      "Source picker GitHub tab, under the empty state: what to do when the connected accounts grant no repository. Credentials is the menu beside the search field",
  },
  "services.createRepoLoadError": {
    message: "No se pudieron cargar tus repositorios.",
    description:
      "Source picker GitHub tab: the repository list could not be read, shown with a Try again button. Not the same as having no repositories",
  },
  "services.createRepoListLabel": {
    message: "Repositorios",
    description:
      "Accessible name of the repository list in the source picker's GitHub tab",
  },
  "services.createRepoClearSearch": {
    message: "Borrar búsqueda",
    description:
      "Source picker GitHub tab: button under the no-match message that empties the repository search field",
  },
  "services.sourceNoChangesDeploy": {
    message: "No hay cambios que desplegar.",
    description:
      "Update Source dialog footer, beside a disabled Deploy button (the GitHub, Public Git and Build source tabs): the dialog still shows the service's current source and build settings, so there is nothing to deploy",
  },
  "services.sourceNoChangesConnect": {
    message: "No hay cambios que conectar.",
    description:
      "Update Source dialog footer, beside a disabled Connect button (the Existing Image tab): the dialog still shows the image and registry credential the service already runs, so there is nothing to connect",
  },
  "services.sourceSelectRepo": {
    message: "Selecciona un repositorio.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the GitHub tab before a repository is picked",
  },
  "services.sourceSelectBuildSource": {
    message: "Selecciona un origen de build.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab before one is picked",
  },
  "services.sourceEnterRepoUrl": {
    message: "Introduce la URL de un repositorio.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Public Git URL tab while the URL field is empty",
  },
  "services.sourceEnterImage": {
    message: "Introduce una imagen.",
    description:
      "Update Source dialog footer: why Connect is disabled on the Existing Image tab while the image field is empty",
  },
  "services.createRepoOpenCredentials": {
    message: "Abrir Credenciales",
    description:
      "Source picker GitHub tab: button under the empty repository list that opens the Credentials menu beside the search field",
  },
  "services.sourcePending": {
    message: "Nuevo origen: {source}",
    description:
      "Update Source dialog footer: names what the primary button (Deploy, or Connect on the Existing Image tab) will deploy. {source} is a repository and branch, an image, or a build source's name",
  },
  "services.sourceBranchLocked": {
    message: "Disponible cuando elijas un repositorio.",
    description:
      "Update Source dialog: helper under the disabled Branch field before a repository is picked or a valid URL entered",
  },
  "services.sourceNoBuildSources": {
    message: "No hay ningún origen de build para elegir.",
    description:
      "Update Source dialog footer: why Deploy is disabled on the Build source tab when the workspace has no build sources",
  },
  "services.sourceFixField": {
    message: "Completa los campos de arriba para continuar.",
    description:
      "Update Source dialog footer: why the primary button (Deploy, or Connect on the Existing Image tab) is disabled while a field is malformed (its own message is under it) or a required one is empty",
  },
  "services.createRepoNoMatchHint": {
    message:
      "¿No aparece? Da a bex acceso a él en GitHub o conecta otra cuenta.",
    description:
      "Source picker GitHub tab, under the no-match message: the usual cause is a repository the connected accounts do not grant. Shown with Clear search and Open Credentials buttons",
  },
  "services.sourceBranchLockedUrl": {
    message: "Disponible cuando introduzcas la URL de un repositorio.",
    description:
      "Update Source dialog, Public Git URL tab: helper under the disabled Branch field before a valid URL is entered",
  },
  "services.createGitConnectPromptTitle": {
    message: "Conectar GitHub",
    description:
      "Create-wizard GitHub tab connect-prompt heading (no GitHub connection yet)",
  },
  "services.createGitConnectPromptBody": {
    message:
      "Conecta tu cuenta de GitHub para desplegar desde repositorios privados o públicos.",
    description:
      "Create-wizard GitHub tab connect-prompt body (no GitHub connection yet)",
  },
  "services.createPublicUrlLabel": {
    message: "URL del repositorio",
    description: "Create-wizard Public Git URL tab input label",
  },
  "services.createPublicUrlPlaceholder": {
    message: "https://github.com/you/your-repo",
    description: "Create-wizard Public Git URL tab input placeholder",
  },
  "services.createPublicUrlError": {
    message:
      "Introduce una URL https:// o una URL SSH de GitHub (git@github.com:owner/repo.git).",
    description: "Create-wizard Public Git URL tab validation message",
  },
  "services.createPublicUrlFileError": {
    message: "Usa la URL del repositorio, no la de una página de archivo.",
    description:
      "Create-wizard Public Git URL: a GitHub file (blob) page was pasted, which names no repository to build (w4/576)",
  },
  "services.createImageLabel": {
    message: "URL de la imagen",
    description:
      "Image URL label: the Existing Image tab input in the create form, Settings' Update Source and a new Build Source, and a Build Source's Settings input (Render's 'Image URL', w1/173, w1/234)",
  },
  "services.createImagePlaceholder": {
    message: "docker.io/library/nginx:latest",
    description: "Create-wizard Existing Image tab input placeholder",
  },
  "services.createImagePortHint": {
    message:
      "bex usa el puerto que declara la imagen (EXPOSE). Define el puerto abajo solo si la imagen escucha en un puerto que no declara.",
    description:
      "Create-wizard Existing Image tab hint: set the port below to the one the image listens on (w9/011, w6/m149)",
  },
  "services.imageCheckFullName": {
    message: "Indica el nombre completo de la imagen.",
    description:
      "Under the Image URL field: the value is not an image reference, so it is not checked (Render's 'Please supply the full name of the image.', w1/173)",
  },
  "services.imageCheckGitRepository": {
    message:
      "URL de imagen no válida: ¿querías desplegar un repositorio Git en su lugar?",
    description:
      "Settings > Update Source, under the Image URL field: a refused URL that looks like a GitHub or GitLab repository (Render's Update Image hint, w1/173)",
  },
  "services.imageUrlDescription": {
    message: "La URL de tu imagen externa.",
    description:
      "Settings > Update Source, under the Image URL label (Render's Update Image dialog: 'The image URL for your external image.', w1/173)",
  },
  "services.imageCheckHelper": {
    message: "Despliega una imagen desde un registro de Docker",
    description:
      "Helper line under the Image URL field of the create form's Existing Image tab (Render's 'Deploy an image from a Docker registry', w1/m673)",
  },
  "services.imageCheckChecking": {
    message: "Comprobando la imagen",
    description:
      "Accessible name of the spinner at the end of the Image URL field while bex reads the image from its registry (w1/m673)",
  },
  "services.imageCheckDoesNotExist": {
    message:
      "No se encontró ninguna imagen pública. Parece que estás usando una imagen privada: añade una credencial o revisa si la URL de la imagen tiene errores.",
    description:
      "Under the Image URL field: the registry has no public image at this URL and no credential is chosen (Render's does_not_exist, w1/m673)",
  },
  "services.imageCheckDoesNotExistWithCredential": {
    message:
      "La URL de la imagen y la credencial de registro indicadas no son válidas.",
    description:
      "Under the Image URL field: with the chosen credential the registry still has no image at this URL (Render's does_not_exist with a credential, w1/m673)",
  },
  "services.imageCheckInvalidUrl": {
    message: "La URL de la imagen indicada no es válida.",
    description:
      "Under the Image URL field: the URL cannot name an image bex may pull (Render's invalid_input_url, w1/m673), also said without a check for a reference over 512 bytes or with a private registry host (w1/173)",
  },
  "services.imageCheckInvalidCredential": {
    message: "La credencial de registro indicada no es válida.",
    description:
      "Under the Image URL field: the registry refused the chosen credential (Render's invalid_registry_credential, w1/m673)",
  },
  "services.imageCheckUnsupportedPlatform": {
    message:
      "La URL indicada apunta a una imagen con una plataforma no válida. Las imágenes deben compilarse para la plataforma linux/amd64.",
    description:
      "Under the Image URL field: the image is not built for linux/amd64 (Render's unsupported_platform; keep 'linux/amd64' as is, w1/m673)",
  },
  "services.imageCheckTooLarge": {
    message:
      "El tamaño comprimido de esta imagen de Docker supera el límite permitido.",
    description:
      "Under the Image URL field: the image's compressed size is over the 10 GB limit (Render's image_too_large, w1/m673)",
  },
  "services.imageCheckError": {
    message: "Se produjo un error.",
    description:
      "Under the Image URL field: the image check failed in a way none of the specific messages names (Render's 'An error occurred.', w1/m673)",
  },
  "services.imageCheckPublic": {
    message:
      "Es una imagen pública a la que se puede acceder sin credenciales.",
    description:
      "Settings > Update source, under the Image URL field: the image is public and deployable with no credential (w1/m673)",
  },
  "services.imageCheckAuthorized": {
    message:
      "Pudimos autorizar el acceso a esta imagen con la credencial seleccionada.",
    description:
      "Settings > Update source, under the Image URL field: the chosen credential can pull the image (w1/m673)",
  },
  "services.createBlockedImageChecking": {
    message: "Comprobando la imagen…",
    description:
      "Create-wizard action bar: why Deploy is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createBlockedImage": {
    message:
      "Esta imagen no se puede desplegar. Revisa la URL de la imagen y la credencial.",
    description:
      "Create-wizard action bar: why Deploy is held after the image check failed (w1/m673)",
  },
  "services.sourceCheckingImage": {
    message: "Comprobando la imagen…",
    description:
      "Settings > Update source footer: why Connect is held while bex checks the image against its registry (w1/m673)",
  },
  "services.createFieldPort": {
    message: "Puerto",
    description: "Create wizard: service port field label",
  },
  "services.createFieldPortFromImage": {
    message: "Desde la imagen",
    description:
      "Create wizard: port placeholder for an image-port service (a Docker-built or prebuilt-image web or private service), whose ports come from its image (w6/m148, w4/m243, w4/m323)",
  },
  "services.createFieldPortImageHint": {
    message:
      "Si lo dejas vacío, el puerto que declara la imagen pasa a ser $PORT.",
    description:
      "Create wizard: port hint for an image-port private service (Docker-built or prebuilt image), whose primary is also its $PORT — blank takes the image's declared ports (w6/m148, w4/m323, w4/615)",
  },
  "services.createFieldPortImageHintWeb": {
    message:
      "Déjalo vacío para enrutar el tráfico al puerto que declara la imagen; la variable $PORT sigue siendo 10000 salvo que definas un puerto.",
    description:
      "Create wizard: port hint for an image-port web service (Docker-built or prebuilt image) — the selected port gets the traffic, while $PORT stays Render's 10000 unless set (w4/m243, w4/615)",
  },
  "services.createFieldPortHint": {
    message:
      "Tu contenedor debe escuchar en el puerto {port}; bex enruta el tráfico allí y lo define como $PORT.",
    description: "Create wizard: service port field hint",
  },
  "services.createRegistryCredentialLabel": {
    message: "Credencial de registro",
    description: "Create-wizard private-image registry credential label",
  },
  "services.createRegistryCredentialPlaceholder": {
    message: "Selecciona una credencial de registro",
    description: "Create-wizard registry credential picker placeholder",
  },
  "services.createRegistryCredentialNone": {
    message: "Sin credencial — imagen pública",
    description: "Create-wizard registry credential picker empty option",
  },
  "services.createRegistryCredentialDescription": {
    message:
      "Elige una credencial guardada del espacio de trabajo cuando la imagen o la imagen base del Dockerfile sea privada.",
    description: "Create-wizard registry credential picker help text",
  },
  "services.registryCredentialEmpty": {
    message: "No hay credenciales de registro guardadas.",
    description: "Registry credential selector empty state",
  },
  "services.registryCredentialListError": {
    message: "No se pudieron cargar las credenciales de registro.",
    description: "Registry credential selector load error",
  },
  "services.registryCredentialManage": {
    message: "Gestionar credenciales de registro",
    description: "Link from a service credential selector to account settings",
  },
  "services.registryCredentialAdd": {
    message: "Añadir credencial",
    description:
      "First item of every Credential dropdown: opens the Add Credential dialog in place (w4/m670)",
  },
  "services.registryCredentialSave": {
    message: "Guardar credencial",
    description: "Service Settings registry credential save action",
  },
  "services.registryCredentialSaved": {
    message: "Credencial de registro actualizada.",
    description: "Toast after attaching or changing a registry credential",
  },
  "services.registryCredentialCleared": {
    message: "Credencial de registro eliminada.",
    description: "Toast after clearing a registry credential",
  },
  "services.registryCredentialError": {
    message: "No se pudo actualizar la credencial de registro.",
    description: "Toast after a registry credential update fails",
  },
  "services.headerRegistryCredential": {
    message: "Credencial de registro:",
    description: "Service detail header label for a bound registry credential",
  },
  "services.createSettingsTitle": {
    message: "Configuración",
    description: "Create-wizard settings section heading",
  },
  "services.createFieldName": {
    message: "Nombre",
    description: "Create-wizard name input label",
  },
  "services.createFieldNamePlaceholder": {
    message: "my-service",
    description: "Create-wizard name input placeholder",
  },
  "services.createFieldNameError": {
    message:
      "Introduce un nombre de hasta 100 caracteres, sin saltos de línea ni caracteres de control.",
    description: "Create-wizard name validation message",
  },
  "services.createFieldNameResourceName": {
    message: "Nombre del recurso: {name}",
    description:
      "Create-wizard preview of the resource name (slug) bex derives from a free-form service name (w5/m153)",
  },
  "services.createFieldNameTaken": {
    message: "El nombre ya está en uso",
    description:
      "Create-wizard inline error when the service name is already taken in the current workspace (w4/m19)",
  },
  "services.createFieldNameUseSuggestion": {
    message: "Usar {name}",
    description:
      "Create-wizard button offering the suggested free name in place of a taken one (w4/m19)",
  },
  "services.createFieldNameChecking": {
    message: "Comprobando disponibilidad…",
    description:
      "Create-wizard transient message while the debounced name-availability check is in flight (w4/m19)",
  },
  "services.createFieldBranch": {
    message: "Rama",
    description: "Create-wizard branch input label (git sources)",
  },
  "services.createFieldBranchPlaceholder": {
    message: "Rama predeterminada del repositorio",
    description:
      "Create-wizard branch input placeholder when the repo's default is not known client-side: a blank branch builds the repository's default branch (w8/m76)",
  },
  "services.createFieldRootDir": {
    message: "Directorio raíz",
    description: "Create-wizard root-directory input label",
  },
  "services.createFieldRootDirPlaceholder": {
    message: "p. ej. backend",
    description: "Create-wizard root-directory input placeholder",
  },
  "services.createFieldRootDirHint": {
    message:
      "Subdirectorio desde el que compilar. Déjalo en blanco para usar la raíz del repositorio.",
    description: "Create-wizard root-directory input hint text",
  },
  "services.createFieldRuntime": {
    message: "Entorno de ejecución",
    description: "Create-wizard Render-compatible runtime selector label",
  },
  "services.createFieldBuildCommand": {
    message: "Comando de build",
    description: "Create-wizard Render-compatible build command label",
  },
  "services.createFieldStartCommand": {
    message: "Comando de inicio",
    description: "Create-wizard Render-compatible start command label",
  },
  "services.createFieldDockerfilePath": {
    message: "Ruta del Dockerfile",
    description: "Create-wizard Dockerfile-path label for the Docker runtime",
  },
  "services.createFieldDockerfilePathPlaceholder": {
    message: "Dockerfile",
    description: "Create-wizard Dockerfile-path placeholder",
  },
  "services.createFieldDockerfilePathHint": {
    message:
      "Ruta relativa al directorio raíz. Déjalo en blanco para usar Dockerfile.",
    description: "Create-wizard Dockerfile-path help text",
  },
  "services.createFieldDockerCommand": {
    message: "Comando de Docker",
    description: "Create-wizard Docker CMD override label (Render wording)",
  },
  "services.createFieldDockerCommandPlaceholder": {
    message: "Usar el CMD del Dockerfile",
    description: "Create-wizard optional Docker Command placeholder",
  },
  "services.imageCommandPlaceholder": {
    message: "Usar el comando predeterminado de la imagen",
    description:
      "Create-wizard and settings placeholder for an Existing Image service's optional Docker Command",
  },
  "services.imageCommandHint": {
    message:
      "Reemplaza el comando predeterminado de la imagen (su CMD). Déjalo en blanco para usar el predeterminado.",
    description: "Existing Image service Settings: Docker Command help text",
  },
  "services.createRuntimeNode": {
    message: "Node",
    description: "Create-wizard Node runtime option",
  },
  "services.createRuntimePython": {
    message: "Python 3",
    description: "Create-wizard Python runtime option",
  },
  "services.createRuntimeGo": {
    message: "Go",
    description: "Create-wizard Go runtime option",
  },
  "services.createRuntimeRuby": {
    message: "Ruby",
    description: "Create-wizard Ruby runtime option",
  },
  "services.createRuntimeRust": {
    message: "Rust",
    description: "Create-wizard Rust runtime option",
  },
  "services.createRuntimeElixir": {
    message: "Elixir",
    description: "Create-wizard Elixir runtime option",
  },
  "services.createRuntimeDocker": {
    message: "Docker",
    description: "Create-wizard Docker runtime option",
  },
  "services.createFieldPlan": {
    message: "Plan de cómputo",
    description: "Create-wizard plan-picker section label",
  },
  "services.createFieldAutoDeploy": {
    message: "Despliegue automático al hacer push",
    description: "Create-wizard auto-deploy toggle label",
  },
  "services.createFieldAutoDeployHint": {
    message:
      "Vuelve a desplegar automáticamente cuando haces push a esta rama.",
    description: "Create-wizard auto-deploy toggle hint text",
  },
  "services.createCancel": {
    message: "Cancelar",
    description: "Create-wizard cancel button",
  },
  "services.createSubmit": {
    message: "Desplegar servicio",
    description: "Create-wizard submit button",
  },
  "services.createSuccess": {
    message: "Desplegando {name}…",
    description: "Toast shown after createService succeeds",
  },
  "services.createError": {
    message: "No se pudo crear {name}. Inténtalo de nuevo.",
    description: "Toast shown after createService fails",
  },
  "services.scaleSuccess_one": {
    message: "Escalando a {count} instancia…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (singular)",
  },
  "services.scaleSuccess_many": {
    message: "Escalando a {count} de instancias…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (plural)",
  },
  "services.scaleSuccess_other": {
    message: "Escalando a {count} instancias…",
    description:
      "Toast acknowledging that scaleService accepted the desired count; convergence is still asynchronous (plural)",
  },
  "services.scaleError": {
    message: "No se pudo actualizar el número de instancias.",
    description: "Toast shown after scaleService fails",
  },
  "services.createTypePickerTitle": {
    message: "Tipo de servicio",
    description: "Label above the service type picker in the create wizard",
  },
  "services.createTypeWebDesc": {
    message: "Expón tu servicio en una URL pública",
    description:
      "Description shown under the Web Service type card in the create wizard",
  },
  "services.createTypePrivateDesc": {
    message: "Accesible solo dentro de la red de la plataforma",
    description: "Description shown under the Private Service type card",
  },
  "services.createTypeWorkerDesc": {
    message: "Ejecuta procesamiento en segundo plano sin puerto ni URL",
    description: "Description shown under the Background Worker type card",
  },
  "services.createTypeCronDesc": {
    message: "Ejecuta un comando de forma periódica",
    description: "Description shown under the Cron Job type card",
  },
  "services.createTypeStaticDesc": {
    message:
      "Compila y sirve un sitio estático desde almacenamiento de objetos",
    description: "Description shown under the Static Site type card",
  },
  "services.createFieldSchedule": {
    message: "Programación",
    description: "Label for the cron schedule field in the create wizard",
  },
  "services.createFieldSchedulePlaceholder": {
    message: "*/5 * * * *",
    description: "Placeholder for the cron schedule field",
  },
  "services.createFieldScheduleError": {
    message:
      "Introduce una expresión cron válida de 5 campos, p. ej. 0 0 * * *.",
    description: "Validation error for an invalid cron expression",
  },
  "services.createFieldCommand": {
    message: "Comando",
    description: "Label for the command field in the create wizard",
  },
  "services.createFieldCommandPlaceholder": {
    message: "python script.py",
    description: "Placeholder for the command field",
  },
  "services.createFieldCommandHint": {
    message: "El comando que se ejecuta periódicamente.",
    description: "Hint text under the command field",
  },
  "services.createFieldPublishPath": {
    message: "Directorio de publicación",
    description: "Label for the publish directory field in the create wizard",
  },
  "services.createFieldPublishPathPlaceholder": {
    message: "p. ej., dist",
    description: "Placeholder for the publish directory field",
  },
  "services.createFieldPublishPathHint": {
    message:
      "La carpeta con tu sitio compilado, relativa al directorio raíz (p. ej., dist, o . para el propio directorio raíz).",
    description: "Hint text under the publish directory field",
  },
  "services.createFieldPublishPathRequired": {
    message:
      "Obligatorio. Introduce el directorio de salida compilado que se sirve como raíz del sitio, relativo al directorio raíz (p. ej. dist, build, public, o . para el propio directorio raíz — la raíz del repositorio cuando el directorio raíz está en blanco).",
    description:
      "Hint under the publish directory field while it is blank: the field is required, the placeholder is only an example",
  },
  "services.createNoPublicUrlNote": {
    message: "Este tipo de servicio no tiene URL pública.",
    description:
      "Note shown for private/worker types that don't produce a public URL",
  },
  "services.createFieldEnvVarsTitle": {
    message: "Variables de entorno",
    description: "Section heading for env vars in the create wizard",
  },
  "services.createFieldEnvVarsAdd": {
    message: "Añadir variable",
    description: "Button to add an env var row in the create wizard",
  },
  "services.envRowKey": {
    message: "Clave de la variable {n}",
    description:
      "A create-flow variable row's key field (aria-label), named by its row as its Remove button is (w4/544)",
  },
  "services.envRowValue": {
    message: "Valor de la variable {n}",
    description:
      "A create-flow variable row's value field (aria-label), named by its row (w4/544)",
  },
  "services.envRowGenerate": {
    message: "Generar valor para la variable {n}",
    description:
      "A create-flow variable row's Generate button (aria-label), named by its row (w4/544)",
  },
  "services.envRowRemove": {
    message: "Quitar la variable {n}",
    description:
      "A create-flow variable row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.fileRowName": {
    message: "Nombre del archivo secreto {n}",
    description:
      "A create-flow secret file row's name field (aria-label), named by its row and starting with the dialog's visible \"File name\" label (w4/544)",
  },
  "services.fileRowContent": {
    message: "Contenido del archivo secreto {n}",
    description:
      "A create-flow secret file row's contents field (aria-label), named by its row (w4/544)",
  },
  "services.fileRowRemove": {
    message: "Quitar el archivo secreto {n}",
    description:
      "A create-flow secret file row's Remove button (aria-label), named by its row (w4/544)",
  },
  "services.createFieldEnvVarsKey": {
    message: "Clave",
    description: "Label for the env var key column in the create wizard",
  },
  "services.createFieldEnvVarsValue": {
    message: "Valor",
    description: "Label for the env var value column in the create wizard",
  },
  "services.createFieldEnvVarsKeyPlaceholder": {
    message: "KEY_NAME",
    description: "Placeholder for the env var key input in the create wizard",
  },
  "services.createFieldEnvVarsValuePlaceholder": {
    message: "valor",
    description: "Placeholder for the env var value input in the create wizard",
  },
  "services.createFieldSecretFilesTitle": {
    message: "Archivos secretos",
    description: "Section heading for secret files in the create wizard",
  },
  "services.createFieldSecretFilesAdd": {
    message: "Añadir archivo secreto",
    description: "Button to add a create-time secret file",
  },
  "services.createFieldSecretFilesNamePlaceholder": {
    message: "credentials.json",
    description: "Placeholder for a secret file name",
  },
  "services.createFieldSecretFilesContentPlaceholder": {
    message: "Pega el contenido secreto",
    description: "Placeholder for secret file contents",
  },
  "services.createFieldEnvironmentTitle": {
    message: "Proyecto y entorno",
    description: "Create wizard grouping section title",
  },
  "services.createFieldProject": {
    message: "Proyecto",
    description: "Accessible label for the create project picker",
  },
  "services.createFieldProjectNone": {
    message: "Sin proyecto",
    description: "Unassigned option in the project picker",
  },
  "services.createFieldEnvironment": {
    message: "Entorno",
    description: "Accessible label for the create environment picker",
  },
  "services.createFieldEnvironmentNone": {
    message: "Sin entorno",
    description: "Unassigned option in the environment picker",
  },
  "services.createFieldEnvironmentHint": {
    message:
      "Al seleccionar un entorno, el servicio también se añade a su proyecto principal.",
    description: "Hint for create-time environment assignment",
  },
  "services.navEvents": {
    message: "Eventos",
    description: "Service-detail nav item (events tab)",
  },
  "services.navDeploys": {
    message: "Despliegues",
    description:
      "Service-detail nav item (dedicated deploy-history tab, w9/002)",
  },
  "services.navRuns": {
    message: "Ejecuciones",
    description:
      "Service-detail nav item for a cron job: its run history, Render's Runs page (w2/m360)",
  },
  "services.navDisk": {
    message: "Disco",
    description:
      "Service-detail nav item (persistent disk page); Render's label is singular",
  },
  "services.diskDescription": {
    message:
      "Conecta un SSD para conservar los datos del sistema de archivos de tu servicio entre despliegues. Los discos se cobran a $0.175/GB al mes.",
    description:
      "Disk tab card description; bex's rate is 30% below Render's $0.25",
  },
  "services.diskEmptyTitle": {
    message: "Ningún disco conectado",
    description: "Disk tab empty state title",
  },
  "services.diskEmptyBody": {
    message:
      "Solo se conservan, entre despliegues y reinicios, los archivos que están en la ruta de montaje del disco.",
    description: "Disk tab empty state body",
  },
  "services.diskPaidOnly": {
    message:
      "Los discos requieren un plan de cómputo de pago. Mejora el plan de este servicio para conectar uno.",
    description: "Shown instead of the add button on a free service",
  },
  "services.diskPendingPaidDeploy": {
    message:
      "Este servicio sigue ejecutándose en el plan Free. Despliega el plan de cómputo guardado antes de añadir un disco.",
    description:
      "Disk tab explanation when a Free-running service has a saved paid upgrade awaiting deploy (w35/m825)",
  },
  "services.diskPendingFreeDeploy": {
    message:
      "Hay una bajada al plan Free guardada para el próximo despliegue. Los discos requieren un plan de cómputo de pago.",
    description:
      "Disk tab explanation when a paid-running service has a saved Free downgrade awaiting deploy (w35/m825)",
  },
  "services.diskSingleInstanceOnly": {
    message:
      "Los servicios con un disco persistente solo pueden ejecutar una instancia. Reduce la escala a 1 instancia antes de añadir un disco.",
    description:
      "Disk tab explanation when a service has more than one instance configured (w35/m825)",
  },
  "services.diskAutoscalingUnsupported": {
    message:
      "Los servicios con un disco persistente no pueden usar escalado automático. Desactiva el escalado automático antes de añadir un disco.",
    description:
      "Disk tab explanation when a service has autoscaling enabled (w35/m825)",
  },
  "services.diskAddAction": {
    message: "Añadir disco",
    description: "Button that opens and submits the add-disk form",
  },
  "services.createDiskRemove": {
    message: "Quitar disco",
    description:
      "Create form Advanced: drops the drafted disk (Render's 'Remove disk', w4/m652)",
  },
  "services.createEnvGroupsDescription": {
    message:
      "Los grupos de entorno son colecciones de variables de entorno y archivos secretos que puedes compartir entre varios servicios.",
    description:
      "Create form Advanced: Linked Environment Groups' description, Render's copy (w4/731)",
  },
  "services.createEnvGroupPlaceholder": {
    message: "Selecciona un grupo de entorno…",
    description:
      "Create form Advanced: placeholder of a Linked Environment Groups picker with no group chosen (Render's 'Select an environment group…', w4/731)",
  },
  "services.createEnvGroupRowLabel": {
    message: "Grupo de entorno vinculado {n}",
    description:
      "Create form Advanced: accessible name of the picker holding the nth linked environment group (w4/731)",
  },
  "services.createEnvGroupAddLabel": {
    message: "Vincular un grupo de entorno",
    description:
      "Create form Advanced: accessible name of the empty picker that links one more environment group (w4/731)",
  },
  "services.diskLoadErrorTitle": {
    message: "No se pudo cargar el disco de este servicio",
    description: "Disk tab error state title",
  },
  "services.diskWarningsTitle": {
    message: "Ten en cuenta lo siguiente:",
    description: "Heading above the five add-disk warnings (Render's wording)",
  },
  "services.diskWarningZeroDowntime": {
    message:
      "Conectar un disco desactiva los despliegues sin tiempo de inactividad del servicio.",
    description: "Add-disk warning 1",
  },
  "services.diskWarningSingleInstance": {
    message:
      "Los servicios con un disco conectado no pueden escalar a varias instancias.",
    description: "Add-disk warning 2",
  },
  "services.diskWarningOnePerService": {
    message: "Puedes conectar un máximo de un disco por servicio.",
    description: "Add-disk warning 3",
  },
  "services.diskWarningMountPathOnly": {
    message:
      "Solo se conservan los archivos que están en la ruta de montaje de tu disco.",
    description: "Add-disk warning 4",
  },
  "services.diskWarningNoSharing": {
    message: "Otros servicios no pueden acceder al disco de este servicio.",
    description: "Add-disk warning 5",
  },
  "services.diskMountPathLabel": {
    message: "Ruta de montaje",
    description: "Add-disk form field label",
  },
  "services.diskMountPathHint": {
    message:
      "La ruta de montaje absoluta del disco. Solo se conservan entre despliegues los archivos que están en esta ruta. No puede ser el directorio raíz (/).",
    description: "Add-disk mount path helper text",
  },
  "services.diskMountPathRequired": {
    message: "Introduce una ruta de montaje.",
    description: "Client-side validation: empty mount path",
  },
  "services.diskMountPathAbsolute": {
    message: "La ruta de montaje debe ser absoluta (empezar por /).",
    description: "Client-side validation: relative mount path",
  },
  "services.diskMountPathTooLong": {
    message: "La ruta de montaje debe tener como máximo 255 caracteres.",
    description: "Client-side validation: mount path over bex-api's length cap",
  },
  "services.diskMountPathNotRoot": {
    message:
      "La ruta de montaje no puede ser el directorio raíz ni terminar con una barra.",
    description: "Client-side validation: root or trailing slash",
  },
  "services.diskMountPathReserved": {
    message:
      "Esa ruta está reservada por la plataforma. Monta en su lugar un subdirectorio de ella.",
    description: "Client-side validation: reserved mount path",
  },
  "services.diskMountPathInvalidChars": {
    message:
      "La ruta de montaje no puede contener dos puntos (:) ni caracteres de control.",
    description:
      "Client-side validation: mount path contains a colon or ASCII control character",
  },
  "services.diskMountPathNotCanonical": {
    message:
      "La ruta de montaje debe ser canónica, sin segmentos '//', '.' ni '..'.",
    description:
      "Client-side validation: mount path contains duplicate slashes or relative dot segments",
  },
  "services.diskSizeLabel": {
    message: "Tamaño",
    description: "Add-disk size field label",
  },
  "services.diskSizeHint": {
    message:
      "Puedes aumentar el tamaño más adelante, pero no reducirlo. Te recomendamos empezar con el valor más bajo que sirva para tu caso de uso.",
    description: "Add-disk size helper text (Render's wording)",
  },
  "services.diskSizeRange": {
    message: "Introduce un número entero de GB entre {min} y {max}.",
    description:
      "Create form: the disk size is not a whole number in bex-api's range",
  },
  "services.diskSizeAboveMax": {
    message: "Para tamaños superiores a 1 TB, {support}.",
    description:
      "Disk size above Render's 1 TB cap, on the create form and the Disk page (Render's words); {support} links bex's support contact (w2/m1124)",
  },
  "services.diskSizeChip": {
    message: "{size} GB",
    description: "Size quick-select chip and size display",
  },
  "services.diskAddSuccess": {
    message: "Disco conectado. El servicio se está volviendo a desplegar.",
    description: "Toast after a disk is attached",
  },
  "services.diskGrowLabel": {
    message: "Aumentar tamaño (GB)",
    description: "Grow control label on an attached disk",
  },
  "services.diskGrowAction": {
    message: "Aumentar tamaño",
    description: "Grow button",
  },
  "services.diskGrowHint": {
    message:
      "Aumentar el tamaño no causa tiempo de inactividad, y el almacenamiento añadido está disponible en pocos segundos. Un disco nunca se puede reducir.",
    description: "Grow helper text in Render's wording",
  },
  "services.diskResizeSuccess": {
    message: "Tamaño del disco aumentado.",
    description: "Toast after a successful grow",
  },
  "services.diskDeleteAction": {
    message: "Eliminar disco",
    description: "Destructive action on an attached disk",
  },
  "services.diskDeleteTitle": {
    message: "¿Eliminar este disco?",
    description: "Delete confirmation title",
  },
  "services.diskDeleteWarning": {
    message:
      "Se perderán todos los datos del disco y el servicio perderá el acceso a él de inmediato. Sus snapshots también se eliminan. Esta acción no se puede deshacer.",
    description: "Delete confirmation body",
  },
  "services.diskDeleteConfirm": {
    message: "Eliminar disco",
    description: "Delete confirmation action",
  },
  "services.diskDeleteSuccess": {
    message: "Disco eliminado.",
    description: "Toast after a disk is deleted",
  },
  "services.diskSnapshotsTitle": {
    message: "Snapshots",
    description: "Snapshots card title",
  },
  "services.diskSnapshotsDescription": {
    message:
      "Restaura un disco a un estado capturado previamente. bex captura un snapshot de cada disco una vez cada 24 horas. Los snapshots permanecen disponibles durante siete días tras su captura. {dataLoss}",
    description:
      "Snapshots card description; {dataLoss} is rendered bold as diskSnapshotsDataLossWarning (w35/m827)",
  },
  "services.diskSnapshotsDataLossWarning": {
    message:
      "¡Se perderán todos los cambios en tu disco realizados después del snapshot seleccionado!",
    description:
      "Bold post-snapshot data-loss warning inside the Snapshots card description, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsCadenceNotice": {
    message: "Los snapshots del disco se toman cada 24 horas.",
    description:
      "Info banner inside the Snapshots card stating the automatic snapshot cadence, Render's wording (w35/m827)",
  },
  "services.diskSnapshotsNotConfiguredTitle": {
    message: "Los snapshots no están configurados",
    description:
      "Snapshots card heading when the deployment has no snapshot object store configured (not a failure).",
  },
  "services.diskSnapshotsNotConfiguredBody": {
    message:
      "Este despliegue de bex no tiene configurado un almacén de objetos para los snapshots de disco, por lo que no se toma ninguno. Tus datos no se ven afectados: pide a un operador que los habilite.",
    description:
      "Explains that snapshots are unconfigured rather than broken, and that an operator enables them.",
  },
  "services.diskSnapshotsEmptyTitle": {
    message: "Aún no hay snapshots",
    description: "Snapshots empty state title",
  },
  "services.diskSnapshotsEmptyBody": {
    message: "El primer snapshot se toma en la próxima ejecución nocturna.",
    description: "Snapshots empty state body",
  },
  "services.diskSnapshotsFailedTitle": {
    message: "El último snapshot falló",
    description: "A disk's most recent nightly snapshot attempt failed",
  },
  "services.diskSnapshotsFailedReadBody": {
    message:
      "No se pudo leer una parte de este disco, por lo que no se tomó el snapshot y los cambios recientes no tienen copia de seguridad. Los snapshots existentes no se ven afectados. Si vuelve a ocurrir, {support}.",
    description: "Failed snapshot: the volume could not be read",
  },
  "services.diskSnapshotsFailedUploadBody": {
    message:
      "No se pudo guardar el snapshot en el almacenamiento, por lo que los cambios recientes no tienen copia de seguridad. Los snapshots existentes no se ven afectados; la próxima ejecución nocturna lo intentará de nuevo.",
    description: "Failed snapshot: the object store did not accept it",
  },
  "services.diskSnapshotsFailedConfigBody": {
    message:
      "El trabajo de snapshot no pudo iniciarse correctamente, por lo que los cambios recientes no tienen copia de seguridad. Los snapshots existentes no se ven afectados. {support}.",
    description: "Failed snapshot: the job was misconfigured",
  },
  "services.diskSnapshotsFailedOtherBody": {
    message:
      "El último intento de snapshot falló, por lo que los cambios recientes no tienen copia de seguridad. Los snapshots existentes no se ven afectados. Si vuelve a ocurrir, {support}.",
    description: "Failed snapshot: an unrecognized stage",
  },
  "services.diskSnapshotsOverdueTitle": {
    message: "Ningún snapshot reciente",
    description: "A disk's nightly snapshot did not arrive when expected",
  },
  "services.diskSnapshotsOverdueBody": {
    message:
      "El snapshot nocturno previsto para {dueBy} no se ha tomado, por lo que los cambios recientes en este disco no tienen copia de seguridad. Los snapshots existentes no se ven afectados. Si esto continúa, {support}.",
    description:
      "Explains an overdue nightly snapshot; {dueBy} is a local date/time",
  },
  "services.diskSnapshotsNotRunningTitle": {
    message: "Los snapshots no se están ejecutando",
    description:
      "The platform could not schedule this disk's nightly snapshots",
  },
  "services.diskSnapshotsNotRunningBody": {
    message:
      "bex no pudo programar los snapshots nocturnos de este disco, por lo que los cambios nuevos no tienen copia de seguridad. Los snapshots existentes no se ven afectados. {support}.",
    description:
      "Explains that nightly snapshots cannot be scheduled and whom to contact",
  },
  "services.diskSnapshotsUnavailableTitle": {
    message: "Los snapshots no están disponibles",
    description: "Snapshots error state title",
  },
  "services.diskRestoreDatabaseWarning": {
    message:
      "No restaures un disco para recuperar una base de datos que se ejecuta en él: restaurar archivos bajo una base de datos en ejecución puede dejarla dañada. Usa en su lugar la copia de seguridad y la restauración de esa base de datos.",
    description:
      "Render's database-recovery warning, carried verbatim in meaning",
  },
  "services.diskRestoreAction": {
    message: "Restaurar",
    description: "Restore button on a snapshot row",
  },
  "services.diskRestoreTitle": {
    message: "¿Restaurar este snapshot?",
    description: "Restore confirmation title",
  },
  "services.diskRestoreWarning": {
    message:
      "El servicio se detiene, el disco se reemplaza por este snapshot y el servicio se reinicia. {dataLoss} Esta acción no se puede deshacer.",
    description:
      "Restore confirmation body; {dataLoss} is rendered bold as diskRestoreDataLossClause (w35/m827)",
  },
  "services.diskRestoreDataLossClause": {
    message: "Todo lo escrito después del snapshot se pierde.",
    description:
      "Bold post-snapshot data-loss sentence inside the restore confirmation dialog (w35/m827)",
  },
  "services.diskRestoreConfirm": {
    message: "Restaurar disco",
    description: "Restore confirmation action",
  },
  "services.diskUnsupportedType": {
    message:
      "Los discos persistentes necesitan una instancia de larga duración donde montarse, por lo que están disponibles en Web Services, Private Services y Background Workers.",
    description:
      "Empty-state body on the Disk tab for a service type that cannot have a disk.",
  },
  "services.diskSudoPrompt": {
    message: "Para continuar, escribe {phrase}",
    description:
      "Label above the typed-confirmation input for an irreversible disk action.",
  },
  "services.diskConfigTitle": {
    message: "Configuración del disco",
    description:
      "Heading of the card holding the disk's mount path and size settings.",
  },
  "services.diskConfigDescription": {
    message: "Configura la ruta de montaje y el tamaño de este disco.",
    description: "Subtitle of the disk configuration card.",
  },
  "services.diskSizeUnit": {
    message: "GB",
    description: "Unit suffix shown beside the disk size input.",
  },
  "services.diskEditAction": {
    message: "Editar",
    description: "Button that unlocks the disk size field for editing.",
  },
  "services.diskDeleteCardTitle": {
    message: "Eliminar disco",
    description:
      "Heading of the delete-disk card. Distinct from diskDeleteTitle, which is the confirmation dialog's question.",
  },
  "services.diskDeleteCardDescription": {
    message:
      "El disco se desconectará de este servicio y todos sus datos se eliminarán de forma permanente.",
    description: "Subtitle of the delete-disk card, stating what is lost.",
  },
  "services.diskRestoreStarted": {
    message: "Restaurando el disco. El servicio se detiene hasta que termine.",
    description: "Toast after a restore is requested",
  },
  "services.diskRestorePendingTitle": {
    message: "Restauración de instantánea pendiente",
    description:
      "Status alert title while a disk snapshot restore is queued or stopping the service",
  },
  "services.diskRestoreRunningTitle": {
    message: "Restauración de instantánea en curso",
    description:
      "Status alert title while a disk snapshot restore Job is actively writing the volume",
  },
  "services.diskRestoreActiveBody": {
    message:
      "Tu servicio permanece detenido mientras se restaura la instantánea. No puede iniciarse otra restauración hasta que esta termine.",
    description:
      "Status alert body while a disk snapshot restore is pending or running",
  },
  "services.diskRestoreFailedTitle": {
    message: "Error al restaurar la instantánea",
    description: "Status alert title when a disk snapshot restore failed",
  },
  "services.diskRestoreFailedBody": {
    message:
      "Tu servicio se mantiene en 0 réplicas para proteger el disco de datos parciales. Vuelve a intentar restaurar una instantánea abajo o elimina el disco para recuperarte.",
    description:
      "Status alert body explaining 0-replica hold and recovery actions after a failed disk restore",
  },
  "services.diskRestoreSucceededTitle": {
    message: "Restauración de instantánea completada",
    description:
      "Status alert title after the latest disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBody": {
    message: "La última restauración de instantánea terminó el {completedAt}.",
    description:
      "Status alert body with completion timestamp after a disk snapshot restore succeeded",
  },
  "services.diskRestoreSucceededBodyNoTime": {
    message: "La última restauración de instantánea terminó.",
    description:
      "Status alert body without timestamp after a disk snapshot restore succeeded",
  },
  "services.navShell": {
    message: "Shell",
    description: "Service-detail nav item (running-instance SSH page)",
  },
  "services.navCompute": {
    message: "Cómputo",
    description:
      "Service sidebar link to the Compute page: the compute plan, manual scaling and autoscaling, as on Render (w6/m483)",
  },
  "services.eventsCount_one": {
    message: "{count} evento",
    description:
      "Accessible label for the number of visible service events (singular)",
  },
  "services.eventsCount_many": {
    message: "{count} de eventos",
    description:
      "Accessible label for the number of visible service events (plural)",
  },
  "services.eventsCount_other": {
    message: "{count} eventos",
    description:
      "Accessible label for the number of visible service events (plural)",
  },
  "services.eventsCountAtLeast_one": {
    message: "{count}+ eventos",
    description:
      "Accessible label for the event count badge while older events remain unread (singular)",
  },
  "services.eventsCountAtLeast_many": {
    message: "{count}+ eventos",
    description:
      "Accessible label for the event count badge while older events remain unread (plural)",
  },
  "services.eventsCountAtLeast_other": {
    message: "{count}+ eventos",
    description:
      "Accessible label for the event count badge while older events remain unread (plural)",
  },
  "services.eventsEmptyTitle": {
    message: "Aún no hay eventos",
    description: "Events tab empty-state title",
  },
  "services.eventsEmpty": {
    message: "Los despliegues y cambios del servicio aparecerán aquí.",
    description: "Events tab empty-state description",
  },
  "services.eventsErrorTitle": {
    message: "Los eventos no están disponibles",
    description: "Events tab query-error title",
  },
  "services.eventsErrorDescription": {
    message: "No pudimos cargar los eventos de este servicio.",
    description: "Events tab query-error description",
  },
  "services.eventsRetry": {
    message: "Reintentar",
    description: "Events tab query-error retry button",
  },
  "services.eventsLoadOlder": {
    message: "Cargar eventos anteriores",
    description: "Button that loads the next page or earlier event window",
  },
  "services.eventsLoadingOlder": {
    message: "Cargando eventos anteriores…",
    description: "Busy label while an older service-event page is loading",
  },
  "services.eventsHistoryEnd": {
    message: "Has llegado al principio del historial de este servicio.",
    description: "Terminal label after all retained service events are loaded",
  },
  "services.eventsFilter": {
    message: "Filtrar eventos",
    description: "Button opening the service event-type filter",
  },
  "services.eventsFilterSelected": {
    message: "Tipos de evento: {count}",
    description: "Event filter button with selected-type count",
  },
  "services.eventsFilterSearch": {
    message: "Buscar tipos de evento",
    description: "Search input for service event types",
  },
  "services.eventsFilterShowAll": {
    message: "Mostrar todos los eventos",
    description:
      "Events tab: button in the filtered-to-nothing state that shows every event type again",
  },
  "services.eventsShownOf": {
    message: "Mostrando {shown} de {total}",
    description:
      "Events tab: count over the feed while a filter hides some rows; {total} is the loaded count, '20+' while older events remain",
  },
  "services.eventsFilterAll": {
    message: "Todos los eventos",
    description: "Master service event filter option",
  },
  "services.eventsFilterNoMatches": {
    message: "Ningún tipo de evento coincide con tu búsqueda.",
    description: "Empty search result in the event filter",
  },
  "services.eventsFilterEmptyTitle": {
    message: "Ningún evento coincide",
    description: "Title when loaded history has no selected event types",
  },
  "services.eventsFilterEmpty": {
    message: "Elige más tipos de evento o carga un historial más antiguo.",
    description: "Body when loaded history has no selected event types",
  },
  "services.eventsFilterNoneTitle": {
    message: "No hay tipos de evento seleccionados",
    description:
      "Events tab: title when the filter has every event type deselected",
  },
  "services.eventsFilterNone": {
    message: "Elige al menos un tipo para ver eventos.",
    description:
      "Events tab: body when the filter has every event type deselected",
  },
  "services.eventsFilterGroup.deploy": {
    message: "Despliegue",
    description: "Deploy event filter group",
  },
  "services.eventsFilterGroup.serviceStatus": {
    message: "Estado del servicio",
    description: "Service-status event filter group",
  },
  "services.eventsFilterGroup.scaling": {
    message: "Escalado",
    description: "Scaling event filter group",
  },
  "services.eventsFilterGroup.maintenanceMode": {
    message: "Modo de mantenimiento",
    description: "Maintenance-mode event filter group",
  },
  "services.eventsFilterGroup.edgeCache": {
    message: "Caché perimetral",
    description: "Edge-cache event filter group",
  },
  "services.eventsFilterGroup.configuration": {
    message: "Configuración",
    description: "bex configuration event filter group",
  },
  "services.eventsFilterGroup.other": {
    message: "Otros",
    description:
      "Event filter group holding types the API returned that the dashboard catalog does not know yet",
  },
  "services.eventsActor": {
    message: "por {actor}",
    description: "Actor attribution shown on a service event",
  },
  "services.eventsActorYou": {
    message: "por ti",
    description:
      'Actor attribution shown on a service event when the viewer acted (Render\'s "Suspended by you", w3-routine/246); another member reads services.eventsActor',
  },
  "services.eventsDeployReference": {
    message: "Despliegue {id}",
    description: "Deploy identifier shown on a deploy activity row",
  },
  "services.eventsTriggerRollback": {
    message: "Reversión",
    description: "Deploy event trigger: rollback",
  },
  "services.eventsTriggerApi": {
    message: "Activado mediante {client}",
    description:
      "Deploy event trigger (w1/260): opened with an API key or token by no known person ({client} is the client's User-Agent as sent, or API: keep it literal)",
  },
  "services.eventsTriggerApiBy": {
    message: "Activado por {user} mediante {client}",
    description:
      "Deploy event trigger (w1/260): another person's deploy with an API key or token ({user} is their email, {client} stays literal)",
  },
  "services.eventsTriggerApiByYou": {
    message: "Activado por ti mediante {client}",
    description:
      "Deploy event trigger (w1/260): the viewer's own deploy with an API key or token ({client} stays literal)",
  },
  "services.eventsTriggerManual": {
    message: "Activado manualmente desde el panel",
    description: "Cause of a manual Dashboard deployment",
  },
  "services.eventsTriggerManualByYou": {
    message: "Activado manualmente por ti desde el panel",
    description: "Cause of the viewer's manual Dashboard deployment",
  },
  "services.eventsTriggerManualBy": {
    message: "Activado manualmente por {user} desde el panel",
    description: "Cause of a manual Dashboard deployment by {user}",
  },
  "services.eventsTriggerEnvUpdated": {
    message: "Entorno actualizado",
    description: "Cause of a deployment from an environment change",
  },
  "services.eventsTriggerEnvUpdatedByYou": {
    message: "Entorno actualizado por ti",
    description: "Cause of a deployment from the viewer's environment change",
  },
  "services.eventsTriggerEnvUpdatedBy": {
    message: "Entorno actualizado por {user}",
    description: "Cause of a deployment from an environment change by {user}",
  },
  "services.eventsTriggerProperty": {
    message: "Se actualizó {property}",
    description: "The {property} setting that triggered deployment",
  },
  "services.eventsTriggerPropertyByYou": {
    message: "Actualizaste {property}",
    description: "The {property} the viewer changed",
  },
  "services.eventsTriggerPropertyBy": {
    message: "{user} actualizó {property}",
    description: "The {property} that {user} changed",
  },
  "services.eventsTriggerRollbackTo": {
    message: "Reversión a {target}",
    description: "The rollback destination, where {target} is a deploy ID",
  },
  "services.eventsTriggerRollbackToByYou": {
    message: "Revertiste a {target}",
    description: "The viewer's rollback to deploy {target}",
  },
  "services.eventsTriggerRollbackToBy": {
    message: "{user} revirtió a {target}",
    description: "The rollback to deploy {target} by {user}",
  },
  "services.eventsTriggerNewCommit": {
    message: "Nuevo commit mediante despliegue automático",
    description: "Cause of an automatic deployment from a commit",
  },
  "services.eventsTriggerNewBuild": {
    message: "Nueva compilación mediante despliegue automático",
    description: "Cause of an automatic deployment using a linked build",
  },
  "services.eventsTriggerDeployHook": {
    message: "Activado mediante Deploy Hook",
    description: "Cause of a deployment from a Deploy Hook",
  },
  "services.eventsTriggerClearCache": {
    message: "Caché de compilación borrada",
    description:
      "Independent notice that the deployment cleared its build cache",
  },
  "services.eventsTriggerDeployedByRender": {
    message:
      "La plataforma realiza mantenimiento periódico sin tiempo de inactividad.",
    description: "Cause of a platform maintenance deployment",
  },
  "services.eventsTypeFirstDeployStarted": {
    message: "Primer despliegue iniciado",
    description: "Event title when the first deploy starts",
  },
  "services.eventsTypeFirstBuildStarted": {
    message: "Primera compilación iniciada",
    description: "Event title when the first build starts",
  },
  "services.eventsTypeFirstBuildBlocked": {
    message: "Primera compilación bloqueada",
    description: "Event title when the first build is blocked",
  },
  "services.eventsTypeDeployStarted": {
    message: "Despliegue iniciado",
    description: "Service activity type: deploy started",
  },
  "services.eventsTypeDeployFinished": {
    message: "Despliegue finalizado",
    description: "Service activity type: deploy finished",
  },
  "services.eventsTypeZeroDowntimeRedeployStarted": {
    message: "Redespliegue sin interrupciones iniciado",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy started for a service",
  },
  "services.eventsTypeZeroDowntimeRedeployEnded": {
    message: "Redespliegue sin interrupciones finalizado",
    description:
      "Service activity type: a Bex-initiated zero-downtime deploy completed for a service",
  },
  "services.eventsRedeployTrigger.node_replacement": {
    message: "Nodo reemplazado",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node being replaced",
  },
  "services.eventsRedeployTrigger.node_consolidation": {
    message: "Nodo eliminado por autoescalado",
    description:
      "zero_downtime_redeploy_started trigger: drain-guard rolled the service off a node marked for Cluster Autoscaler scale-down",
  },
  "services.eventsTypePipelineMinutesExhausted": {
    message: "Minutos de pipeline agotados",
    description:
      "Service activity type: a build refused because the workspace used its pipeline minutes",
  },
  "services.eventsTypeEdgeCacheEnabled": {
    message: "Caché perimetral activada",
    description: "Service activity type: edge caching turned on",
  },
  "services.eventsTypeEdgeCacheDisabled": {
    message: "Caché perimetral desactivada",
    description: "Service activity type: edge caching turned off",
  },
  "services.eventsTypeEdgeCachePurged": {
    message: "Caché perimetral purgada",
    description: "Service activity type: edge cache purged",
  },
  "services.eventsTypeImagePullFailed": {
    message: "Falló la descarga de la imagen",
    description: "Service activity type: image pull failed",
  },
  "services.eventsTypeArtifactFetchFailed": {
    message: "Error al obtener el artefacto",
    description:
      "Service activity type: a build published by a build source could not be fetched",
  },
  "services.eventsTypeArtifactSourceChanged": {
    message: "Origen de compilación cambiado",
    description:
      "Service activity type: the service's linked build source changed",
  },
  "services.eventsArtifactSourceChanged": {
    message: "Origen de compilación {from} → {to}",
    description:
      "Detail line on artifact_source_changed when switching between two build sources",
  },
  "services.eventsArtifactSourceLinked": {
    message: "Vinculado al origen de compilación {to}",
    description:
      "Detail line on artifact_source_changed when newly linked to a build source",
  },
  "services.eventsArtifactSourceUnlinked": {
    message: "Desvinculado del origen de compilación {from}",
    description:
      "Detail line on artifact_source_changed when detached from a build source",
  },
  "services.eventsBuildReference": {
    message: "Compilación {id}",
    description:
      "Build identifier shown on an artifact_fetch_failed activity row",
  },
  "services.eventsTypeSuspended": {
    message: "Suspendido",
    description: "Service activity type: service suspended",
  },
  "services.eventsTypeResumed": {
    message: "Reanudado",
    description: "Service activity type: service resumed",
  },
  "services.eventsTypeRestarted": {
    message: "Servidor reiniciado",
    description: "Service activity type: service restarted",
  },
  "services.eventsTypeInstanceFailed": {
    message: "Falló la instancia",
    description: "Service activity type: running instance became unhealthy",
  },
  "services.eventsTypeDiskUsageHigh": {
    message: "Uso de disco alto",
    description:
      "Service activity type: a service disk is over 80% full (service_disk_usage_high)",
  },
  "services.eventsTypeDiskUsageRecovered": {
    message: "Uso de disco recuperado",
    description:
      "Service activity type: a service disk dropped back below 80% (service_disk_usage_recovered)",
  },
  "services.eventsDiskUsage": {
    message:
      "Disco {disk} en {mountPath}: {usage}% usado (umbral {threshold}%)",
    description: "Disk usage event detail line",
  },
  "services.eventsTypeHardwareFailure": {
    message: "Fallo de hardware",
    description:
      "Service activity type: an instance was lost with the machine it ran on",
  },
  "services.eventsTypeServiceSuspended": {
    message: "Servicio suspendido",
    description: "Service activity type: suspension converged",
  },
  "services.eventsTypeServiceResumed": {
    message: "Servicio reanudado",
    description: "Service activity type: resume converged",
  },
  "services.eventsTypeServiceHibernated": {
    message: "El servicio se durmió",
    description:
      "Service activity type: free-tier idle auto-hibernation — deliberately worded apart from a user-driven suspension",
  },
  "services.eventsTypeServiceWoken": {
    message: "El servicio se despertó",
    description:
      "Service activity type: a sleeping free-tier service woke on an incoming request",
  },
  "services.eventsTypeServiceRecovered": {
    message: "Servicio recuperado",
    description: "Service activity type: unhealthy service recovered",
  },
  "services.eventsTypePlanChanged": {
    message: "Tipo de instancia cambiado",
    description: "Service activity type: plan changed",
  },
  "services.eventsTypeInstanceCountChanged": {
    message: "Número de instancias cambiado",
    description: "Service activity type: manual scale",
  },
  "services.eventsTypeAutoscalingChanged": {
    message: "Configuración de escalado automático cambiada",
    description: "Service activity type: autoscaling configuration changed",
  },
  "services.eventsTypeAutoscalingStarted": {
    message: "Escalado automático iniciado",
    description: "Service activity type: autoscaler began a replica change",
  },
  "services.eventsTypeAutoscalingEnded": {
    message: "Escalado automático finalizado",
    description: "Service activity type: autoscaler replica change converged",
  },
  "services.eventsTypeBranchChanged": {
    message: "Rama cambiada",
    description: "Service activity type: tracked Git branch changed",
  },
  "services.eventsTypeCommitIgnored": {
    message: "Commit ignorado",
    description: "Service activity type: matching Git push did not deploy",
  },
  "services.eventsTypeJobStarted": {
    message: "Job iniciado",
    description: "Service activity type: one-off job started",
  },
  "services.eventsTypeJobCanceled": {
    message: "Job cancelado",
    description: "Service activity type: one-off job canceled",
  },
  "services.eventsTypeJobRunEnded": {
    message: "Job finalizado",
    description: "Service activity type: one-off job finished",
  },
  "services.eventsTypeBuildStarted": {
    message: "Build iniciado",
    description: "Service activity type: image build started",
  },
  "services.eventsTypeBuildEnded": {
    message: "Build finalizado",
    description: "Service activity type: image build finished",
  },
  "services.eventsTypePreDeployStarted": {
    message: "Predespliegue iniciado",
    description: "Service activity type: pre-deploy command started",
  },
  "services.eventsTypePreDeployEnded": {
    message: "Predespliegue finalizado",
    description: "Service activity type: pre-deploy command finished",
  },
  "services.eventsTypeInitialDeployHookStarted": {
    message: "Hook de despliegue inicial iniciado",
    description: "Service activity type: initial deploy hook started",
  },
  "services.eventsTypeInitialDeployHookEnded": {
    message: "Hook de despliegue inicial finalizado",
    description: "Service activity type: initial deploy hook finished",
  },
  "services.eventsTypeBranchDeleted": {
    message: "Rama eliminada",
    description: "Service activity type: tracked Git branch deleted",
  },
  "services.eventsTypeMaintenanceModeChanged": {
    message: "Configuración del modo de mantenimiento cambiada",
    description: "Service activity type: maintenance mode setting changed",
  },
  "services.eventsTypeMaintenanceModeUriUpdated": {
    message: "URI del modo de mantenimiento actualizada",
    description: "Service activity type: maintenance mode URI changed",
  },
  "services.eventsInstanceReference": {
    message: "Instancia {id}",
    description: "Instance identifier shown on a service event",
  },
  "services.eventsReplicaChange": {
    message: "Instancias {from} → {to}",
    description:
      "Instance count from/to summary: an autoscaling start/end's replicas or an instance_count_changed event's counts",
  },
  "services.eventsAutoscalingChange": {
    message: "Escalado automático {from} → {to}",
    description:
      "autoscaling_config_changed detail line; from/to are services.eventsAutoscalingOff or services.eventsAutoscalingRange (w4/568)",
  },
  "services.eventsAutoscalingOff": {
    message: "Desactivado",
    description: "One side of an autoscaling change: autoscaling off (w4/568)",
  },
  "services.eventsAutoscalingRange": {
    message: "{min}–{max} instancias",
    description:
      "One side of an autoscaling change: its minimum–maximum instances (w4/568)",
  },
  "services.eventsAutoscalingRangeCPU": {
    message: "{min}–{max} instancias, CPU {cpu}%",
    description:
      "One side of an autoscaling change: its instance range and CPU target (w4/m335)",
  },
  "services.eventsAutoscalingRangeMemory": {
    message: "{min}–{max} instancias, memoria {memory}%",
    description:
      "One side of an autoscaling change: its instance range and memory target (w4/m335)",
  },
  "services.eventsAutoscalingRangeCPUMemory": {
    message: "{min}–{max} instancias, CPU {cpu}%, memoria {memory}%",
    description:
      "One side of an autoscaling change: its instance range and both targets (w4/m335)",
  },
  "services.eventsPlanChange": {
    message: "Plan de cómputo {from} → {to}",
    description:
      "plan_changed detail line, by the compute plans' names (w4/568, w6/m483)",
  },
  "services.eventsBranchChange": {
    message: "Rama {from} → {to}",
    description: "Tracked branch from/to summary",
  },
  "services.eventsAutoDeployDisabledReason.setting_change": {
    message: "Desactivado en la configuración",
    description:
      "auto_deploy_disabled reason: the auto-deploy setting was turned off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.rollback": {
    message:
      "Desactivado por un rollback, para que los pushes posteriores no lo reemplacen",
    description:
      "auto_deploy_disabled reason: a dashboard rollback turned auto-deploy off (w4/m431)",
  },
  "services.eventsAutoDeployDisabledReason.manual_deploy": {
    message:
      "Desactivado por el deploy de un commit específico, para que los pushes posteriores no lo reemplacen",
    description:
      "auto_deploy_disabled reason: a deploy of a specific commit from the dashboard or a deploy hook turned auto-deploy off (w4/m431)",
  },
  "services.eventsBranchDeleted": {
    message: "Rama {branch} eliminada — despliegue automático desactivado",
    description: "Deleted tracked branch summary",
  },
  "services.eventsStatus.succeeded": {
    message: "Correcto",
    description: "Lifecycle-step outcome badge: succeeded",
  },
  "services.eventsStatus.failed": {
    message: "Fallido",
    description: "Lifecycle-step outcome badge: failed",
  },
  "services.eventsStatus.canceled": {
    message: "Cancelado",
    description: "Lifecycle-step outcome badge: canceled",
  },
  "services.eventsReason.superseded": {
    message: "Un despliegue más reciente reemplazó este despliegue.",
    description:
      "Deploy/build ended reason: a newer deploy superseded this one",
  },
  "services.eventsReason.image_pull_backoff": {
    message: "El entorno de ejecución no pudo descargar la imagen configurada.",
    description: "Bounded public image-pull failure reason",
  },
  "services.eventsReason.readiness_failed": {
    message: "Una instancia en ejecución no superó su comprobación de estado.",
    description:
      "Bounded public readiness failure reason; names the health check, as Settings and REST do (w4/m327)",
  },
  "services.eventsReason.root_directory": {
    message:
      "Ningún archivo modificado coincidió con el directorio raíz del servicio.",
    description: "Commit ignored because of root-directory scoping",
  },
  "services.eventsReason.build_filter": {
    message:
      "Los archivos modificados no superaron los filtros de build del servicio.",
    description: "Commit ignored because of build filters",
  },
  "services.eventsReason.skip_phrase": {
    message: "El mensaje del commit pidió omitir este despliegue.",
    description: "Commit ignored because of a Render skip phrase",
  },
  "services.eventsReason.non_zero_exit": {
    message: "La ejecución terminó con el estado {exitCode}.",
    description:
      "Cron run failure reason: the container exited non-zero (w4/m114)",
  },
  "services.eventsReason.oom_killed": {
    message: "La ejecución se quedó sin memoria y se detuvo.",
    description:
      "Cron run failure reason: the container was OOM-killed (w4/m114)",
  },
  "services.eventsReason.instance.non_zero_exit": {
    message:
      "El proceso de la instancia terminó con el estado {exitCode} y se reinició.",
    description:
      "Instance failed reason for a running service: its process crashed (w8/m158)",
  },
  "services.eventsReason.instance.oom_killed": {
    message:
      "La instancia se quedó sin memoria (límite de {memory}) y se reinició.",
    description:
      "Instance failed reason for a running service: killed at its plan's memory limit (w8/m158)",
  },
  "services.eventsReason.instance.readiness_failed_result": {
    message:
      "Una instancia en ejecución no superó su comprobación de estado: {result}.",
    description:
      'Instance failed reason for a running service whose health check failed, naming what the check got back (w6/m634); {result} is Render\'s English message ("HTTP health check failed with status code 503"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.oom_killed_no_limit": {
    message: "La instancia se quedó sin memoria y se reinició.",
    description:
      "Instance failed reason for a running service: killed for memory, limit unknown (w8/m158)",
  },
  "services.eventsReason.build.oom_killed": {
    message: "La compilación se quedó sin memoria (límite de {memory}).",
    description:
      "Build ended reason: the build ran out of its memory limit, {memory} (w33/m590)",
  },
  "services.eventsReason.build.oom_killed_no_limit": {
    message: "La compilación se quedó sin memoria.",
    description:
      "Build ended reason: the build ran out of memory, limit unknown (w33/m590)",
  },
  "services.eventsReason.instance.evicted": {
    message: "La instancia fue expulsada y reemplazada.",
    description:
      "Instance failed reason for a running service: the kubelet evicted the instance and a replacement started, no reason recorded (w10/m780)",
  },
  "services.eventsReason.instance.evicted_reason": {
    message: "La instancia fue expulsada y reemplazada. {result}",
    description:
      'Instance failed reason for a running service the kubelet evicted, naming why (w10/m780); {result} is Render\'s English evictionReason ("Size of ephemeral filesystem exceeded the limit of 1GB."), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.early_exit": {
    message:
      "El proceso de la instancia terminó y se reinició. Se espera que un servicio siga en ejecución.",
    description:
      "Instance failed reason for a running service: its process ended with status 0 (w8/m158)",
  },
  "services.eventsReason.health_check_restart": {
    message:
      "La instancia no superó repetidamente su comprobación de estado y se reinició.",
    description:
      "Instance failed reason for a running service: the platform restarted an instance that had been serving because its health check kept failing (w5/m816)",
  },
  "services.eventsReason.instance.health_check_restart_result": {
    message:
      "La instancia no superó repetidamente su comprobación de estado y se reinició. Último resultado: {result}.",
    description:
      'Instance failed reason for a running service restarted for its failing health check, naming what the check last got back (w5/m816); {result} is Render\'s English message ("HTTP health check failed with status code 500"), shown verbatim in every language as Render shows it',
  },
  "services.eventsReason.instance.health_check_restart_137": {
    message:
      "Código de salida 137 (SIGKILL): la instancia no se cerró correctamente cuando se reinició por fallos repetidos de la comprobación de estado.",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with 137 (w5/m816): Render's own reading of exit code 137 on render.com/docs/troubleshooting-deploys",
  },
  "services.eventsReason.instance.health_check_restart_exit": {
    message: "Su proceso terminó con el estado {exitCode} al reiniciarse.",
    description:
      "How an instance restarted for its failing health check answered the restart when it exited with a status other than 0 or 137 (w5/m816)",
  },
  "services.eventsReason.evicted": {
    message: "La ejecución fue expulsada de su nodo antes de terminar.",
    description: "Cron run failure reason: the run's pod was evicted (w4/m114)",
  },
  "services.eventsReason.timed_out": {
    message: "La ejecución alcanzó el límite de 12 horas y se detuvo.",
    description:
      "Cron run failure reason: the run exceeded its deadline (w4/m114)",
  },
  "services.eventsReason.retries_exhausted": {
    message: "Falló en todos los reintentos.",
    description: "Backup failure reason: all retry attempts failed (w37/m1114)",
  },
  "services.eventsReason.job.non_zero_exit": {
    message: "El job terminó con el estado {exitCode}.",
    description:
      "One-off job failure reason: the container exited non-zero (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed": {
    message: "El job se quedó sin memoria (límite de {memory}) y se detuvo.",
    description:
      "One-off job failure reason: killed at its container memory limit, {memory} (w38/m1052)",
  },
  "services.eventsReason.job.oom_killed_no_limit": {
    message: "El job se quedó sin memoria y se detuvo.",
    description:
      "One-off job failure reason: killed for memory, limit unknown (w38/m1052)",
  },
  "services.eventsReason.job.evicted": {
    message: "El job fue expulsado de su nodo antes de terminar.",
    description:
      "One-off job failure reason: the job's pod was evicted, no reason recorded (w38/m1052)",
  },
  "services.eventsReason.job.evicted_reason": {
    message: "El job fue expulsado de su nodo antes de terminar. {result}",
    description:
      "One-off job failure reason: the job's pod was evicted, naming why (w38/m1052); {result} is Render's English evictionReason (\"Size of ephemeral filesystem exceeded the limit of 1GB.\"), shown verbatim in every language as Render shows it",
  },
  "services.eventsReason.job.timed_out": {
    message: "El job alcanzó el límite de 30 días y se detuvo.",
    description:
      "One-off job failure reason: the job exceeded Render's 30-day deadline (w38/m1052)",
  },
  "services.eventsTypeCronRunStarted": {
    message: "Ejecución de cron iniciada",
    description: "Service activity type: cron run started",
  },
  "services.eventsTypeCronRunFinished": {
    message: "Ejecución de cron finalizada",
    description: "Service activity type: cron run finished",
  },
  "services.eventsTypeEnvVarsChanged": {
    message: "Variables de entorno cambiadas",
    description: "Service activity type: environment variables changed",
  },
  "services.eventsTypeEnvironmentChanged": {
    message: "Configuración del entorno cambiada",
    description:
      "Service activity type: environment variables and secret files changed",
  },
  "services.eventsTypeServiceMoved": {
    message: "Servicio movido",
    description:
      "Service activity type: the service was reassigned between projects or environments (service_moved) — distinct from the env-var fact above",
  },
  "services.eventsProjectChange": {
    message: "Proyecto {from} → {to}",
    description:
      "service_moved detail line: previous and new project name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsEnvironmentChange": {
    message: "Entorno {from} → {to}",
    description:
      "service_moved detail line: previous and new environment name (its id once it no longer exists), or the placement-none placeholder (w4/561)",
  },
  "services.eventsPlacementNone": {
    message: "ninguno",
    description:
      "Placeholder for an absent side of a service_moved event (assigned from / removed to nothing) or of a plan_changed event (no plan before)",
  },
  "services.eventsTypeEnvGroupLinked": {
    message: "Grupo de entorno vinculado",
    description: "Service activity type: environment group linked",
  },
  "services.eventsTypeEnvGroupUnlinked": {
    message: "Grupo de entorno desvinculado",
    description: "Service activity type: environment group unlinked",
  },
  "services.eventsEnvGroupLinkedNamed": {
    message: "Grupo de entorno {name} vinculado",
    description:
      "Service activity title for env_group_linked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsEnvGroupUnlinkedNamed": {
    message: "Grupo de entorno {name} desvinculado",
    description:
      "Service activity title for env_group_unlinked naming the group, by its name at the time (w4/563)",
  },
  "services.eventsCustomDomainAddedNamed": {
    message: "Dominio personalizado {name} añadido",
    description:
      "Service activity title for custom_domain_added naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainRemovedNamed": {
    message: "Dominio personalizado {name} eliminado",
    description:
      "Service activity title for custom_domain_removed naming the domain's hostname (w4/m337)",
  },
  "services.eventsCustomDomainVerifiedNamed": {
    message: "Dominio personalizado {name} verificado",
    description:
      "Service activity title for custom_domain_verified naming the domain's hostname (w4/m337)",
  },
  "services.eventsDisplayNameChange": {
    message: "Nombre {from} → {to}",
    description:
      "display_name_changed detail line: the service's name before and after the rename (w4/m337)",
  },
  "services.eventsTypeAutoDeployChanged": {
    message: "Despliegue automático actualizado",
    description: "Service activity type: auto-deploy setting changed",
  },
  "services.eventsTypeIdleTimeoutChanged": {
    message: "Tiempo de inactividad actualizado",
    description: "Service activity type: idle timeout changed",
  },
  "services.eventsTypeDisplayNameChanged": {
    message: "Nombre visible cambiado",
    description: "Service activity type: display name changed",
  },
  "services.eventsTypeCustomDomainAdded": {
    message: "Dominio personalizado añadido",
    description: "Service activity type: custom domain added",
  },
  "services.eventsTypeCustomDomainRemoved": {
    message: "Dominio personalizado eliminado",
    description: "Service activity type: custom domain removed",
  },
  "services.eventsTypeCustomDomainVerified": {
    message: "Dominio personalizado verificado",
    description: "Service activity type: custom domain verified",
  },
  "services.eventsTypeDiskCreated": {
    message: "Disco creado",
    description: "Service activity type: persistent disk created",
  },
  "services.eventsTypeDiskUpdated": {
    message: "Disco actualizado",
    description: "Service activity type: persistent disk updated",
  },
  "services.eventsTypeDiskDeleted": {
    message: "Disco eliminado",
    description: "Service activity type: persistent disk deleted",
  },
  "services.eventsTypeDiskSnapshotRestored": {
    message: "Snapshot de disco restaurado",
    description:
      "Service activity type: persistent disk restored from a snapshot",
  },
  "services.eventsTypeNotificationsChanged": {
    message: "Notificaciones de fallos actualizadas",
    description: "Service activity type: failure notification setting changed",
  },
  "services.eventsTypeSubdomainPolicyChanged": {
    message: "Subdominio de la plataforma actualizado",
    description: "Service activity type: platform subdomain policy changed",
  },
  "services.eventsTypeStaticSiteChanged": {
    message: "Configuración del sitio estático cambiada",
    description: "Service activity type: static-site configuration changed",
  },
  "services.eventsFilterType.autoDeployEnabled": {
    message: "Despliegue automático activado",
    description: "Events filter option for the auto deploy enabled event type",
  },
  "services.eventsFilterType.autoDeployDisabled": {
    message: "Despliegue automático desactivado",
    description: "Events filter option for the auto deploy disabled event type",
  },
  "services.eventsFilterType.autoDeployChanged": {
    message: "Despliegue automático actualizado (heredado)",
    description: "Events filter option for the auto deploy changed event type",
  },
  "services.eventsFilterType.publishPathChanged": {
    message: "Directorio de publicación cambiado",
    description: "Events filter option for the publish path changed event type",
  },
  "services.eventsFilterType.routesChanged": {
    message: "Redirecciones y reescrituras cambiadas",
    description: "Events filter option for the routes changed event type",
  },
  "services.eventsFilterType.headersChanged": {
    message: "Encabezados cambiados",
    description: "Events filter option for the headers changed event type",
  },
  "services.eventsFilterType.rootDirectoryChanged": {
    message: "Directorio raíz cambiado",
    description:
      "Events filter option for the root directory changed event type",
  },
  "services.eventsFilterType.dockerfilePathChanged": {
    message: "Ruta del Dockerfile cambiada",
    description:
      "Events filter option for the dockerfile path changed event type",
  },
  "services.eventsFilterType.dockerContextChanged": {
    message: "Contexto de build de Docker cambiado",
    description:
      "Events filter option for the docker context changed event type (w8/m128)",
  },
  "services.eventsFilterType.buildFilterChanged": {
    message: "Filtro de build cambiado",
    description: "Events filter option for the build filter changed event type",
  },
  "services.eventsFilterType.commandsChanged": {
    message: "Comandos cambiados",
    description: "Events filter option for the commands changed event type",
  },
  "services.eventsFilterType.sourceChanged": {
    message: "Origen cambiado",
    description: "Events filter option for the source changed event type",
  },
  "services.eventsFilterType.preDeployCommandChanged": {
    message: "Comando previo al despliegue cambiado",
    description:
      "Events filter option for the pre deploy command changed event type",
  },
  "services.eventsFilterType.maxShutdownDelayChanged": {
    message: "Retraso máximo de apagado cambiado",
    description:
      "Events filter option for the max shutdown delay changed event type",
  },
  "services.eventsFilterType.deployHookRegenerated": {
    message: "Hook de despliegue regenerado",
    description:
      "Events filter option for the deploy hook regenerated event type",
  },
  "services.eventsTypeBuildSettingsChanged": {
    message: "Configuración de build y despliegue cambiada",
    description: "Service activity type: build or deploy configuration changed",
  },
  "services.eventsTypePortChanged": {
    message: "Puerto cambiado",
    description: "Service activity type: the service's listening port changed",
  },
  "services.eventsTypeServiceChanged": {
    message: "Configuración del servicio cambiada",
    description: "Fallback service activity type",
  },
  "services.eventsManualDeploy": {
    message: "Despliegue manual",
    description: "Button to trigger a new deploy",
  },
  "services.deployMenuLatestCommit": {
    message: "Desplegar el último commit",
    description:
      "Manual Deploy dropdown item, repo-backed service: rebuild and redeploy from the branch's HEAD",
  },
  "services.deployMenuClearCache": {
    message: "Borrar la caché de build y desplegar",
    description:
      "Manual Deploy dropdown item (Render parity): rebuild without importing prior build-cache layers when registry caching is enabled; still exports a fresh cache for later deploys",
  },
  "services.deployMenuRestart": {
    message: "Reiniciar servicio",
    description:
      "Manual Deploy dropdown item: restart on the commit or image that is running; never deploys newer commits",
  },
  "services.deployMenuSpecificCommit": {
    message: "Desplegar un commit concreto",
    description:
      "Manual Deploy dropdown item, repo-backed service (Render parity): deploy a commit by SHA and turn auto-deploy off",
  },
  "services.deployCommitTitle": {
    message: "Desplegar un commit concreto",
    description: "Title of the dialog that deploys a commit by SHA",
  },
  "services.deployCommitBody": {
    message: "Despliega tu servicio en un commit concreto de cualquier rama.",
    description:
      "Body of the deploy-a-specific-commit dialog. Render's dashboard disables automatic deploys when a specific commit is deployed",
  },
  "services.deployCommitLabel": {
    message: "SHA del commit",
    description:
      "Label of the commit SHA input in the deploy-a-specific-commit dialog",
  },
  "services.deployCommitInvalid": {
    message: "Introduce un SHA de commit: de 7 a 40 caracteres hexadecimales.",
    description: "Inline error when the entered commit SHA is malformed",
  },
  "services.deployCommitConfirm": {
    message: "Desplegar commit",
    description: "Confirm button of the deploy-a-specific-commit dialog",
  },
  "services.deployCommitAutoDeployWarning": {
    message:
      "El {autoDeploy} se desactivará en este servicio para evitar despliegues accidentales.",
    description:
      "The dialog's warning while auto-deploy is on (Render's copy); {autoDeploy} is the bolded services.deployCommitAutoDeploy",
  },
  "services.deployCommitAutoDeploy": {
    message: "Despliegue automático",
    description:
      "The setting's name, bolded inside services.deployCommitAutoDeployWarning",
  },
  "services.deployCommitSearchPlaceholder": {
    message: "Introduce el SHA del commit...",
    description:
      "Placeholder of the deploy-a-specific-commit picker's search field (Render's copy)",
  },
  "services.deployCommitListLabel": {
    message: "Selecciona un commit",
    description: "Accessible name of the picker's list of commits",
  },
  "services.deployCommitColumnCommit": {
    message: "Commit",
    description: "Column header of the picker's short commit SHA",
  },
  "services.deployCommitColumnMessage": {
    message: "Mensaje",
    description: "Column header of the picker's commit message",
  },
  "services.deployCommitLoadError": {
    message: "No se pudieron cargar los últimos commits.",
    description:
      "The picker could not read the branch's latest commits; a Retry button follows",
  },
  "services.deployCommitEmpty": {
    message: "Todavía no hay commits en {branch}.",
    description:
      "The branch has no commits; {branch} is the branch name, set as code",
  },
  "services.deployCommitLookupError": {
    message: "No se pudo buscar {ref}.",
    description:
      "Looking up a typed SHA or ref failed; {ref} is the typed text, set as code; a Retry button follows",
  },
  "services.deployCommitNoMatch": {
    message: "Ningún commit coincide con {ref}.",
    description:
      "The repository has no commit for the typed SHA or ref; {ref} is set as code",
  },
  "services.deployCommitNotACommit": {
    message: "Ese enlace no es un commit. Pega la URL de un commit.",
    description: "The pasted link is not a commit URL",
  },
  "services.deployCommitNoRecentMatch": {
    message:
      "Ningún commit reciente de {branch} coincide con «{text}». Busca un SHA para encontrar un commit más antiguo.",
    description:
      "No listed commit matches the typed words; {branch} is set as code, {text} is the typed text",
  },
  "services.deployCommitLookingUp": {
    message: "Buscando {ref}",
    description: "Screen-reader status while a typed SHA or ref is looked up",
  },
  "services.deployCommitMatches_one": {
    message: "{count} commit coincidente",
    description:
      "Screen-reader status: how many listed commits match the search (one)",
  },
  "services.deployCommitMatches_many": {
    message: "{count} commits coincidentes",
    description:
      "Screen-reader status: how many listed commits match the search (many)",
  },
  "services.deployCommitMatches_other": {
    message: "{count} commits coincidentes",
    description:
      "Screen-reader status: how many listed commits match the search (other)",
  },
  "services.deployCommitRetry": {
    message: "Reintentar",
    description: "Button that reads the commits again after a failure",
  },
  "services.deployCommitResetSearch": {
    message: "Restablecer búsqueda",
    description: "Button that clears the picker's search",
  },
  "services.restartServiceSuccess": {
    message: "Reinicio iniciado en la versión en ejecución.",
    description: "Toast after the header's Restart service is accepted",
  },
  "services.restartServiceError": {
    message: "No se pudo reiniciar el servicio.",
    description:
      "Toast when the header's Restart service fails and the server gave no reason",
  },
  "services.eventsCancelDeploy": {
    message: "Cancelar",
    description: "Button to cancel an in-progress deploy",
  },
  "services.eventsCancelConfirmTitle": {
    message: "¿Cancelar este despliegue?",
    description: "Cancel deploy confirm dialog title",
  },
  "services.eventsCancelConfirmBody": {
    message:
      "Se detendrá el despliegue en curso. Si un despliegue anterior se completó correctamente, sigue activo; si no, no habrá nada sirviéndose. Los cambios que guardaste siguen guardados y se publicarán con el próximo despliegue.",
    description:
      "Cancel deploy confirm dialog body when it is unknown whether an earlier deploy is live, so both outcomes are stated (w4/334)",
  },
  "services.eventsCancelConfirmBodyFirstDeploy": {
    message:
      "Se detendrá el despliegue en curso. Este es el primer despliegue del servicio, por lo que aún no hay ninguna versión activa: al cancelarlo, el servicio quedará sin nada que servir.",
    description:
      "Cancel deploy confirm dialog body — the service's first deploy, nothing is serving yet (w4/103)",
  },
  "services.eventsRollback": {
    message: "Revertir",
    description: "Button to roll back to a specific deploy",
  },
  "services.eventsRollbackAria": {
    message: "Revertir a {target}",
    description:
      "Accessible name of a deploy row's Rollback control, naming the deploy it restores (w4/m141)",
  },
  "services.eventsCancelDeployAria": {
    message: "Cancelar el despliegue {target}",
    description:
      "Accessible name of a deploy row's Cancel control, naming the deploy (w4/m141)",
  },
  "services.eventsDebug": {
    message: "Depurar",
    description:
      "Dropdown trigger on an Instance failed event row opening Logs, Metrics and SSH for that instance (w3/162)",
  },
  "services.eventsDebugAria": {
    message: "Depurar instancia {instance}",
    description:
      "Accessible name of an Instance failed row's Debug dropdown trigger, naming the instance (w3/162)",
  },
  "services.eventsDebugSsh": {
    message: "SSH",
    description:
      "SSH shell menu item inside an Instance failed event's Debug dropdown (w3/162)",
  },
  "services.eventsConfirmProceed": {
    message: "Continuar",
    description: "Confirm dialog proceed button",
  },
  "services.eventsConfirmCancel": {
    message: "Volver",
    description: "Confirm dialog cancel button",
  },
  "services.triggerDeploySuccess": {
    message: "Despliegue iniciado.",
    description: "Toast after triggerDeploy succeeds",
  },
  "services.triggerDeployError": {
    message: "No se pudo iniciar el despliegue.",
    description: "Toast after triggerDeploy fails",
  },
  "services.cancelDeploySuccess": {
    message: "Despliegue cancelado.",
    description: "Toast after cancelDeploy succeeds",
  },
  "services.cancelDeployError": {
    message: "No se pudo cancelar el despliegue.",
    description: "Toast after cancelDeploy fails",
  },
  "services.rollbackSuccess": {
    message: "Reversión iniciada.",
    description: "Toast after rollbackService succeeds",
  },
  "services.rollbackError": {
    message: "No se pudo revertir.",
    description: "Toast after rollbackService fails",
  },
  "services.eventsStatusLive": {
    message: "Activo",
    description: "Deploy status: live",
  },
  "services.eventsStatusInProgress": {
    message: "En curso",
    description: "Deploy status: update_in_progress",
  },
  "services.eventsStatusFailed": {
    message: "Fallido",
    description: "Deploy status: update_failed",
  },
  "services.eventsStatusCanceled": {
    message: "Cancelado",
    description: "Deploy status: canceled",
  },
  "services.eventsPreDeployRunning": {
    message: "Comando previo al despliegue en ejecución",
    description: "Deploy row: the pre-deploy step is in progress",
  },
  "services.eventsPreDeploySucceeded": {
    message: "Comando previo al despliegue completado",
    description: "Deploy row: the pre-deploy step passed",
  },
  "services.eventsPreDeployCanceled": {
    message: "Comando previo al despliegue cancelado",
    description:
      "Deploy row: the deploy ended (superseded or canceled) while its pre-deploy step was still running",
  },
  "services.eventsPreDeployFailed": {
    message: "Comando previo al despliegue fallido",
    description:
      "Deploy row: the pre-deploy step failed (distinct from a health-check failure)",
  },
  "services.eventsRolledBackFrom": {
    message: "Revertido desde {target}",
    description: "Deploy row: provenance note when trigger=rollback",
  },
  "services.capLimitTitle": {
    message: "Límite de servicios alcanzado",
    description:
      "Alert title when the workspace's service creation cap is hit (w7/m9)",
  },
  "services.capLimitUpgrade": {
    message: "Mejorar plan",
    description: "Upgrade CTA button inside the cap-limit Alert (w7/m9)",
  },
  "services.freeInstanceHoursExhausted": {
    message:
      "Has alcanzado tu límite de uso de instancias gratuitas de este mes. Selecciona un plan de cómputo de pago para continuar.",
    description:
      "Create page's form-level error, and the plan review's error on a move to Free, when the workspace's Free instance hours for the month are spent (FREE_INSTANCE_HOURS_EXHAUSTED), Render's own sentence (w4/m725)",
  },
  "services.networkingTitle": {
    message: "Redes",
    description: "Settings Networking card title (w7/m32)",
  },
  "services.networkingDescription": {
    message: "Restringe el tráfico HTTP entrante a estos CIDR de origen.",
    description: "Settings Networking card description (w7/m32)",
  },
  "services.networkingScalePlanOnly": {
    message:
      "Las reglas de IP de entrada para Web Services y Static Sites requieren el plan Scale o superior. Las reglas ya definidas siguen aplicándose y se pueden reemplazar por la regla que permite todo.",
    description:
      "Hint replacing the editable IP rules below the Scale plan (w8/m137)",
  },
  "services.networkingClearAll": {
    message: "Permitir todo el tráfico",
    description:
      "Button replacing every inbound IP rule with the allow-all rule below the Scale plan (w8/m137, w8/m157)",
  },
  "services.networkingHint": {
    message:
      "Introduce un bloque CIDR (p. ej. 203.0.113.0/24) y pulsa Añadir. Sin reglas, se bloquea todo el tráfico entrante; la regla 0.0.0.0/0 permite todas las IP de origen.",
    description: "Hint below the CIDR list in the Networking card (w7/m32)",
  },
  "services.networkingOpen": {
    message: "Abierto a todas las IP de origen",
    description:
      "Shown below the Scale plan when the service has only the allow-all rule (Render default, w7/m32, w8/m157)",
  },
  "services.networkingBlocked": {
    message:
      "Sin reglas: se bloquea todo el tráfico entrante a este servicio. Añade 0.0.0.0/0 para permitir todas las IP de origen.",
    description:
      "Warning shown when a service's inbound IP rule list is empty, saved or about to be saved (w8/m157)",
  },
  "services.networkingAdd": {
    message: "Añadir entrada a la lista de permitidos",
    description: "Button to add a CIDR to the draft list (w7/m32)",
  },
  "services.networkingEntryDescription": {
    message: "Descripción (opcional)",
    description: "Placeholder for a service allowlist entry description",
  },
  "services.networkingCIDR": {
    message: "Nuevo bloque CIDR",
    description: "Accessible label for the add-row CIDR input",
  },
  "services.networkingCIDRRule": {
    message: "Bloque CIDR de la regla {number}",
    description: "Accessible label for an existing allowlist CIDR row",
  },
  "services.networkingDescriptionLabel": {
    message: "Descripción de la nueva regla",
    description: "Accessible label for the add-row description input",
  },
  "services.networkingDescriptionRule": {
    message: "Descripción de la regla {number}",
    description: "Accessible label for an existing allowlist description row",
  },
  "services.networkingInvalid": {
    message: "Introduce un bloque CIDR IPv4 o IPv6 válido.",
    description: "Validation error for an invalid service allowlist CIDR",
  },
  "services.networkingSave": {
    message: "Guardar lista de permitidos",
    description: "Button to persist the CIDR list (w7/m32)",
  },
  "services.networkingRemove": {
    message: "Quitar {cidr}",
    description:
      "Accessible label on the trash icon next to a CIDR tag (w7/m32)",
  },
  "services.networkingMoveUp": {
    message: "Subir {cidr}",
    description: "Accessible label to move an allowlist entry earlier",
  },
  "services.networkingMoveDown": {
    message: "Bajar {cidr}",
    description: "Accessible label to move an allowlist entry later",
  },
  "services.networkingSaved": {
    message: "Lista de IP permitidas actualizada",
    description: "Toast on successful setServiceIpAllowList mutation (w7/m32)",
  },
  "services.networkingError": {
    message:
      "No se pudo actualizar la lista de IP permitidas. Inténtalo de nuevo.",
    description: "Toast on failed setServiceIpAllowList mutation (w7/m32)",
  },
  "services.outboundIpsTitle": {
    message: "Direcciones IP de salida",
    description:
      "Title of the Connect menu's Outbound section, Render's Connect → Outbound tab (w4/m711)",
  },
  "services.outboundIpsLead": {
    message:
      "Las solicitudes de red de tu servicio a internet pública saldrán de una de las siguientes direcciones IP o rangos.",
    description:
      "First line of the Connect menu's Outbound section, Render's words (w4/m711)",
  },
  "services.outboundIpsDescription": {
    message:
      "Direcciones de salida compartidas de este servicio. Son las IP públicas actuales de los nodos del pool del inquilino y pueden cambiar cuando el autoscaler añade o quita nodos.",
    description:
      "Second line of the Connect menu's Outbound section: where bex's shared egress addresses come from (w8/010, w4/m711)",
  },
  "services.outboundIpsCopy": {
    message: "Copiar direcciones IP de salida",
    description:
      "Accessible label on the copy button for the whole outbound IP list in the Connect menu (w4/m711)",
  },
  "services.outboundIpsCopied": {
    message: "Copiado",
    description: "Toast after copying the outbound IP addresses (w8/010)",
  },
  "services.outboundIpsCopyError": {
    message: "No se pudo copiar",
    description:
      "Toast when clipboard write fails for the outbound IP addresses (w8/010)",
  },
  "services.environmentPageDescription": {
    message:
      "Todo lo que este servicio lee en tiempo de ejecución. Los valores permanecen ocultos hasta que muestras uno.",
    description: "Service Environment page introduction",
  },
  "services.environmentEdit": {
    message: "Editar",
    description: "Enter the coherent service environment draft",
  },
  "services.environmentMaskedValue": {
    message: "Valor secreto oculto",
    description: "Accessible label for an unrevealed secret",
  },
  "services.environmentUnchangedMasked": {
    message: "Sin cambios (oculto)",
    description: "Placeholder for an opaque unchanged draft value",
  },
  "services.environmentDuplicateKey": {
    message: 'No se permite la clave duplicada "{key}".',
    description:
      "Draft validation for a variable key or secret file name another row repeats, in Render's words (w4/771); {key} is the repeated name",
  },
  "services.environmentNameRequired": {
    message: "Obligatorio",
    description:
      "Draft validation for a blank variable key or secret file name, in Render's words (w4/771)",
  },
  "services.environmentValueRequired": {
    message: "Introduce un valor para esta variable nueva.",
    description: "Draft validation for a new variable without a value",
  },
  "services.environmentValueNul": {
    message: "El valor no puede contener bytes nulos",
    description:
      "Draft validation under an environment variable value with a NUL byte, in Render's words (w21/047, w4/m739)",
  },
  "services.environmentValueWhitespace": {
    message: "El valor no puede contener solo espacios en blanco",
    description:
      "Draft validation under an environment variable value of only whitespace, in Render's words (w4/m739)",
  },
  "services.environmentValueTooLarge": {
    message:
      "Una entrada KEY=value puede tener como máximo 131.071 bytes: un proceso no puede iniciarse con más. Usa un archivo secreto para cargas grandes.",
    description:
      "Draft validation under an environment variable whose KEY=value entry is over the process limit; the server counts UTF-8 bytes, so a Chinese character is 3 (w21/047)",
  },
  "services.environmentPortInvalid": {
    message:
      "PORT debe ser un número entero de 1 a 65535, y no 18012, 18013 ni 19099, que la plataforma reserva.",
    description:
      "Draft validation under a PORT environment variable the operator would ignore (w21/047)",
  },
  "services.environmentLimit": {
    message:
      "Las variables de entorno están limitadas a 500 y 512 KiB en total por servicio o grupo.",
    description:
      "Draft validation when the environment variables would exceed bex-api's per-service quota",
  },
  "services.environmentStagedDelete": {
    message: "Se quitará",
    description: "Badge on a staged environment deletion",
  },
  "services.environmentUndo": {
    message: "Deshacer",
    description: "Undo a staged environment deletion",
  },
  "services.environmentUnsavedTitle": {
    message: "Cambios sin guardar",
    description: "Combined draft save bar heading",
  },
  "services.environmentRestoredTitle": {
    message: "Cambios sin guardar restaurados",
    description:
      "Heading of the banner shown when an unsaved env draft is recovered in this tab, after a reload or a session-expiry sign-in (w3/m80)",
  },
  "services.environmentRestoredBody": {
    message:
      "Se restauraron tus ediciones de entorno sin guardar. Revísalas y luego guárdalas o descártalas.",
    description:
      "Body of the restored-draft banner. Names no cause: an ordinary reload restores the draft as a sign-in does (w4/337)",
  },
  "services.environmentRestoredDiscard": {
    message: "Descartar cambios restaurados",
    description: "Button that throws away a recovered env draft",
  },
  "services.environmentUnsavedVariables_one": {
    message: "{count} variable modificada",
    description:
      "Draft variable-operation count, composed with the file count at the call site (singular)",
  },
  "services.environmentUnsavedVariables_many": {
    message: "{count} de variables modificadas",
    description:
      "Draft variable-operation count, composed with the file count at the call site (plural)",
  },
  "services.environmentUnsavedVariables_other": {
    message: "{count} variables modificadas",
    description:
      "Draft variable-operation count, composed with the file count at the call site (plural)",
  },
  "services.environmentUnsavedFiles_one": {
    message: "{count} archivo modificado",
    description:
      "Draft file-operation count, composed with the variable count at the call site (singular)",
  },
  "services.environmentUnsavedFiles_many": {
    message: "{count} de archivos modificados",
    description:
      "Draft file-operation count, composed with the variable count at the call site (plural)",
  },
  "services.environmentUnsavedFiles_other": {
    message: "{count} archivos modificados",
    description:
      "Draft file-operation count, composed with the variable count at the call site (plural)",
  },
  "services.environmentSaveOptions": {
    message: "Opciones para guardar el entorno",
    description: "Accessible label for the split save menu",
  },
  "services.environmentSaveOnly": {
    message: "Solo guardar",
    description: "Persist and project without rolling the service",
  },
  "services.environmentSaveDeploy": {
    message: "Guardar y desplegar",
    description: "Persist and roll the current image once",
  },
  "services.environmentSaveRebuild": {
    message: "Guardar, recompilar y desplegar",
    description: "Persist then start one source build and deploy",
  },
  "services.environmentSave": {
    message: "Guardar",
    description:
      "The one save button of a suspended service's Environment, which saves without deploying (Render's plain Save, w1/m700)",
  },
  "services.environmentSaveBuild": {
    message: "Guardar y recompilar",
    description:
      "Build source Environment save choice: persist, then start one build of the build source (Render's Save and rebuild, w1/m700)",
  },
  "services.environmentSaveRebuildApply": {
    message: "Guardar, recompilar y aplicar en la próxima ejecución",
    description:
      "Cron job Environment save choice: persist, rebuild from source, and use the new values from the next run (w1/m700)",
  },
  "services.environmentSaveApply": {
    message: "Guardar y aplicar en la próxima ejecución",
    description:
      "Cron job Environment save choice: persist and use the new values from the next run, without a source build (w1/m700)",
  },
  "services.envVarsUpdatedService": {
    message: "Se actualizaron las variables de entorno de este servicio.",
    description:
      "Toast after an Environment save that changed the variables of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedWebService": {
    message: "Se actualizaron las variables de entorno de este Web Service.",
    description:
      "Toast after an Environment save that changed the variables of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedPrivateService": {
    message:
      "Se actualizaron las variables de entorno de este Private Service.",
    description:
      "Toast after an Environment save that changed the variables of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBackgroundWorker": {
    message:
      "Se actualizaron las variables de entorno de este Background Worker.",
    description:
      "Toast after an Environment save that changed the variables of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedCronJob": {
    message: "Se actualizaron las variables de entorno de este Cron Job.",
    description:
      "Toast after an Environment save that changed the variables of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedStaticSite": {
    message: "Se actualizaron las variables de entorno de este Static Site.",
    description:
      "Toast after an Environment save that changed the variables of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedBuildSource": {
    message:
      "Se actualizaron las variables de entorno de esta fuente de compilación.",
    description:
      "Toast after an Environment save that changed the variables of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.envVarsUpdatedEnvGroup": {
    message:
      "Se actualizaron las variables de entorno de este grupo de entorno.",
    description:
      "Toast after an environment group's save that changed its variables, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.secretFilesUpdatedService": {
    message: "Se actualizaron los archivos secretos de este servicio.",
    description:
      "Toast after an Environment save that changed only the secret files of a service whose type is unknown, Render's fallback; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedWebService": {
    message: "Se actualizaron los archivos secretos de este Web Service.",
    description:
      "Toast after an Environment save that changed only the secret files of a web service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedPrivateService": {
    message: "Se actualizaron los archivos secretos de este Private Service.",
    description:
      "Toast after an Environment save that changed only the secret files of a private service, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBackgroundWorker": {
    message: "Se actualizaron los archivos secretos de este Background Worker.",
    description:
      "Toast after an Environment save that changed only the secret files of a background worker, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedCronJob": {
    message: "Se actualizaron los archivos secretos de este Cron Job.",
    description:
      "Toast after an Environment save that changed only the secret files of a cron job, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedStaticSite": {
    message: "Se actualizaron los archivos secretos de este Static Site.",
    description:
      "Toast after an Environment save that changed only the secret files of a static site, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedBuildSource": {
    message:
      "Se actualizaron los archivos secretos de esta fuente de compilación.",
    description:
      "Toast after an Environment save that changed only the secret files of a build source, Render's; a second line says what the save started or why it could not (w4/793)",
  },
  "services.secretFilesUpdatedEnvGroup": {
    message: "Se actualizaron los archivos secretos de este grupo de entorno.",
    description:
      "Toast after an environment group's save that changed only its secret files, Render's; a second line says what the save started or why it could not (w4/801)",
  },
  "services.environmentSavedRefreshFailed": {
    message:
      "Entorno guardado, pero esta página no pudo actualizarse. Recárgala para comprobar los valores más recientes y el estado del despliegue.",
    description:
      "A committed environment patch must not be retried because a follow-up read failed",
  },
  "services.envVarsSaveError": {
    message:
      "No se pudieron guardar las variables de entorno. Tu borrador sigue aquí.",
    description: "Variables card save failure",
  },
  "services.secretFilesSaveError": {
    message:
      "No se pudieron guardar los archivos secretos. Tu borrador sigue aquí.",
    description: "Secret Files card save failure",
  },
  "services.environmentDraftStale": {
    message:
      "Es posible que este grupo de entorno haya cambiado desde que empezaste tu borrador, por lo que no se guardó. Copia lo que necesites, descarta el borrador y vuelve a editar para partir de la versión más reciente.",
    description:
      "Refusal when a group draft's base revision is no longer current (ENV_GROUP_REVISION_CONFLICT) or predates revision tracking (w4/m161)",
  },
  "services.environmentDiscardTitle": {
    message: "¿Descartar los cambios del entorno?",
    description: "Dirty navigation guard title",
  },
  "services.environmentDiscardBody": {
    message: "Estos cambios no se han guardado y se perderán si te vas.",
    description: "Dirty navigation guard explanation",
  },
  "services.environmentKeepEditing": {
    message: "Seguir editando",
    description: "Cancel dirty navigation",
  },
  "services.environmentDiscard": {
    message: "Descartar y salir",
    description: "Confirm dirty navigation",
  },
  "services.envReveal": {
    message: "Mostrar",
    description: "Reveal one masked environment value",
  },
  "services.envRevealOne": {
    message: "Mostrar {name}",
    description:
      'aria-label of the per-row Reveal button for one env var or secret file; starts with the visible text "Reveal" (w4/499)',
  },
  "services.envHideOne": {
    message: "Ocultar {name}",
    description:
      'aria-label of the per-row Hide button for one env var or secret file; starts with the visible text "Hide" (w4/499)',
  },
  "services.envHide": {
    message: "Ocultar",
    description: "Mask one revealed environment value",
  },
  "services.envCopy": {
    message: "Copiar variables de entorno",
    description: "Copy the complete dotenv export",
  },
  "services.envDownload": {
    message: "Descargar .env",
    description: "Download the complete dotenv export",
  },
  "services.envCreateEnvGroup": {
    message: "Crear grupo de entorno",
    description:
      "Export menu item: open New Environment Group filled with this service's variables, as Render's does (w4/m739)",
  },
  "services.envCopySuccess": {
    message: "Entorno copiado",
    description: "Toast after the complete dotenv export is copied",
  },
  "services.envCopyOne": {
    message: "Copiar {name}",
    description:
      "aria-label of the per-row copy button for one env var or secret file — distinct from the bulk envCopy dotenv export",
  },
  "services.envCopyOneSuccess": {
    message: "{name} copiado",
    description:
      "Toast after one env var value or secret file's contents is copied — distinct from the bulk envCopySuccess",
  },
  "services.envCopyOneError": {
    message: "No se pudo copiar al portapapeles",
    description: "Toast when the clipboard refuses one copied value",
  },
  "services.envGenerateOne": {
    message: "Generar {name}",
    description: "aria-label of one row's Generate button",
  },
  "services.envAddVariable": {
    message: "Añadir variable",
    description: "Add one blank draft variable",
  },
  "services.envAddGenerated": {
    message: "Secreto generado",
    description: "Add one previewable generated secret",
  },
  "services.envImport": {
    message: "Importar desde .env",
    description: "Open the dotenv import dialog",
  },
  "services.envAddDatastoreUrl": {
    message: "URL de almacén de datos",
    description:
      "Add variable menu item that opens Render's datastore picker, which adds a Postgres or Key Value URL as a variable (Render's \"Datastore URL\", w4/m1190)",
  },
  "services.envDatastoreBack": {
    message: "Atrás",
    description:
      "Accessible name of the datastore picker's back button, which returns to the Add variable menu (w4/m1190)",
  },
  "services.envDatastoreSelect": {
    message: "Selecciona un almacén de datos",
    description:
      "Heading of the Add variable › Datastore URL picker (Render's words, w4/m1190)",
  },
  "services.envDatastoreSearchLabel": {
    message: "Búsqueda de almacenes de datos",
    description:
      "Accessible name of the datastore picker's search field (Render's label, w4/m1190)",
  },
  "services.envDatastoreSearchPlaceholder": {
    message: "Buscar",
    description:
      "Placeholder of the datastore picker's search field (w4/m1190)",
  },
  "services.envDatastoreSearching": {
    message: "Buscando almacenes de datos...",
    description:
      "Datastore picker while the workspace's Postgres and Key Value lists load (Render's words, w4/m1190)",
  },
  "services.envDatastoreSameDataCenter": {
    message: "Mismo centro de datos (URL interna)",
    description:
      "Datastore picker group: datastores in the service's data center, which add their Internal URL. Render's \"Same region (internal URL)\", naming the data center as bex's dashboard does where Render's names a region (ADR128, w4/m1190)",
  },
  "services.envDatastoreOtherDataCenter": {
    message: "Otro centro de datos (URL externa)",
    description:
      'Datastore picker group: datastores in another data center, which add their External URL. Render\'s "Cross-region (external URL)" (ADR128, w4/m1190)',
  },
  "services.envDatastoreNoResults": {
    message: "No hay resultados para «{query}»",
    description:
      "Datastore picker empty state heading when a search matches nothing; {query} is the search text (Render's words, w4/m1190)",
  },
  "services.envDatastoreMightBe": {
    message: "Es posible que tu almacén de datos esté:",
    description:
      "Datastore picker empty state: lead-in to the reasons a datastore is not listed (Render's words, w4/m1190)",
  },
  "services.envDatastoreSuspended": {
    message: "Suspendido",
    description:
      "Datastore picker empty state reason: the datastore is suspended (w4/m1190)",
  },
  "services.envDatastoreRestricted": {
    message: "En un entorno {isolated} y/o {protected}",
    description:
      "Datastore picker empty state reason (Render's words, w4/m1190); {isolated} is envDatastoreIsolated and {protected} envDatastoreProtected, each linked to the projects and environments docs",
  },
  "services.envDatastoreIsolated": {
    message: "aislado",
    description:
      "Linked word in envDatastoreRestricted: an environment that blocks cross-environment traffic (w4/m1190)",
  },
  "services.envDatastoreProtected": {
    message: "protegido",
    description:
      "Linked word in envDatastoreRestricted: a protected environment, whose datastores only an Admin may read (w4/m1190)",
  },
  "services.envDatastoreUngrouped": {
    message: "Servicios sin agrupar",
    description:
      "Datastore picker row: the datastore is in no project or environment (Render's words, w4/m1190)",
  },
  "services.envDatastoreUrlError": {
    message:
      "No se pudo leer la URL de este almacén de datos, así que su variable se añadió sin valor.",
    description:
      "Toast when reading a chosen datastore's connection URL failed: its variable is added without a value, as Render's editor adds it (w4/m1190)",
  },
  "services.envExternalUrlWarning": {
    message:
      "Esta variable hace referencia a una URL externa. Las URL externas solo deben usarse desde {link}.",
    description:
      "Warning under an Environment Variables row whose value holds a bex Postgres or Key Value External URL in the service's own region, Render's sentence with bex for Render (w1/m699); {link} is envExternalUrlOutside, linked to the datastore docs' external connections section",
  },
  "services.envExternalUrlOutside": {
    message: "servicios fuera de bex",
    description:
      "The linked words in envExternalUrlWarning (Render links these two words); in other languages, whatever phrase reads naturally as the link",
  },
  "services.envUseInternalUrl": {
    message: "Usar URL interna",
    description:
      "Button beside the External URL warning: opens Review fix, which offers the datastore's Internal URL (w1/m699)",
  },
  "services.envReviewFixTitle": {
    message: "Revisar corrección",
    description:
      "Title of the dialog showing a variable's current value over the Internal URL that would replace it (w1/m699)",
  },
  "services.envReviewFixUpdate": {
    message: "Actualizar",
    description:
      "Review fix dialog's confirm button: puts the Internal URL in the draft; the editor's Save writes it",
  },
  "services.oidcRecommendationTitle": {
    message: "Usa OIDC para una autenticación más segura",
    description:
      "Title of the Managed OIDC recommendation under an Environment card holding long-lived OpenAI, Anthropic, AWS or Google Cloud credentials, Render's words (w1/m701)",
  },
  "services.oidcRecommendationBodyApiKeys": {
    message:
      "Estás usando claves de API de larga duración de {providers}. Para mayor seguridad, te recomendamos cambiar a OIDC gestionado por bex para usar credenciales de corta duración que rotan automáticamente.",
    description:
      "The recommendation's text when every provider found is OpenAI or Anthropic (Render says \"API keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"OpenAI and Anthropic\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationBodyKeys": {
    message:
      "Estás usando claves de larga duración de {providers}. Para mayor seguridad, te recomendamos cambiar a OIDC gestionado por bex para usar credenciales de corta duración que rotan automáticamente.",
    description:
      "The recommendation's text when an AWS or Google Cloud credential is among those found (Render says \"keys\" then); {providers} is the providers' names joined in the viewer's language, e.g. \"AWS, Google Cloud, and OpenAI\"; Render's sentence with bex for Render (w1/m701)",
  },
  "services.oidcRecommendationSetUp": {
    message: "Configurar OIDC",
    description:
      "The recommendation's link to bex's Managed OIDC setup page when one provider is found (w1/m701)",
  },
  "services.oidcRecommendationSetUpProvider": {
    message: "Configurar {provider}",
    description:
      "One link per provider to its section of bex's Managed OIDC setup page when several are found; {provider} is the provider's name, e.g. AWS (w1/m701)",
  },
  "services.oidcRecommendationDismiss": {
    message: "Descartar",
    description:
      "Accessible name of the button that dismisses the OIDC recommendation for the providers it names, in this browser (w1/m701)",
  },
  "services.envImportTitle": {
    message: "Agregar desde .env",
    description: "Dotenv import dialog title, Render's (w4/771)",
  },
  "services.envImportDescription": {
    message:
      "Pega el contenido de tu .env para agregar varias variables de entorno a la vez. Consulta la {docs} para ver la sintaxis correcta.",
    description:
      "Dotenv import dialog explanation, Render's sentence (w4/771); {docs} is the envImportDocsLink link to the environment variables docs",
  },
  "services.envImportDocsLink": {
    message: "documentación",
    description:
      "Dotenv import dialog: the link text of envImportDescription's {docs}, opening the environment variables docs (w4/771)",
  },
  "services.envImportTextLabel": {
    message: "Contenido de dotenv",
    description: "Accessible label for the dotenv import textarea",
  },
  "services.envImportPlaceholder": {
    message: "KEY_1=VALUE_1\nKEY_2=VALUE_2\nKEY_3=VALUE_3",
    description: "Dotenv import textarea placeholder, Render's (w4/771)",
  },
  "services.envImportChooseFile": {
    message: "Elegir un archivo",
    description: "Dotenv file picker button",
  },
  "services.envImportAdd": {
    message: "Añadir variables",
    description: "Stage parsed dotenv variables",
  },
  "services.envImportReading": {
    message: "Leyendo archivo…",
    description:
      "Status while a chosen dotenv file is being read; Add waits for it",
  },
  "services.envImportFileError": {
    message: "Elige un archivo de texto legible de no más de 1 MiB.",
    description: "Dotenv file read or size error",
  },
  "services.envImportInvalid": {
    message: "Archivo .env no válido",
    description:
      "Dotenv import error: no line of the text is an assignment, in Render's words (w4/m739)",
  },
  "services.secretFileUpload": {
    message: "Subir archivos",
    description: "Stage multiple local text files",
  },
  "services.secretFileUnreadContent": {
    message:
      "Este archivo es mayor de 10 MiB, así que su contenido no se leyó. Elimínalo o reemplaza su contenido aquí.",
    description:
      "Secret-file contents dialog: an uploaded file over the 10 MiB read guard was added unread (w4/804)",
  },
  "services.secretFileContentRequired": {
    message: "Añade contenido para este archivo nuevo.",
    description: "Draft validation for missing new-file content",
  },
  "services.secretFileLimit": {
    message:
      "Los archivos secretos están limitados a 500 por servicio o grupo, y su tamaño combinado a 1 MiB.",
    description:
      "Draft validation when the secret files would exceed bex-api's per-service quota: 500 files, 1 MiB of contents (names not counted), Render's 1 MB (w4/m363)",
  },
  "services.secretFileViewContent": {
    message: "Ver contenido",
    description: "Reveal or inspect secret-file contents in a dialog",
  },
  "services.secretFileViewContentOne": {
    message: "Ver contenido de {name}",
    description:
      "Accessible name for View contents once the file has a name (m101/t013)",
  },
  "services.secretFileViewSecretFile": {
    message: "Ver archivo secreto",
    description:
      "Read-only linked environment group row button to open a secret file's contents (Render's View secret file)",
  },
  "services.secretFileViewSecretFileOne": {
    message: "Ver archivo secreto {name}",
    description:
      "Accessible name for View secret file naming the file (starts with the visible label)",
  },
  "services.secretFileEditContent": {
    message: "Editar contenido",
    description: "Edit staged secret-file contents in a dialog",
  },
  "services.secretFileEditContentOne": {
    message: "Editar contenido de {name}",
    description:
      "Accessible name for Edit contents once the file has a name (m101/t013)",
  },
  "services.secretFileContentDialogTitle": {
    message: "Contenido de {name}",
    description: "Secret-file content dialog title",
  },
  "services.secretFileContentDialogDescription": {
    message:
      "Este archivo se monta en modo de solo lectura en /etc/secrets después del próximo despliegue.",
    description: "Secret-file content dialog explanation",
  },
  "services.secretFileContentDialogDescriptionDocker": {
    message:
      "Este archivo se monta en modo de solo lectura en /etc/secrets después del próximo despliegue. Un build de Docker también lo encuentra en la raíz de su contexto de build: inclúyelo en .dockerignore para mantenerlo fuera de tu imagen.",
    description:
      "Secret-file content dialog explanation for a Docker-runtime service: the build context also receives the file, as on Render (w8/253)",
  },
  "services.secretFileLoadingContent": {
    message: "Cargando contenido…",
    description: "Secret-file content reveal progress",
  },
  "services.secretFileContentDone": {
    message: "Listo",
    description: "Close and stage secret-file content edits",
  },
  "services.secretFileUntitled": {
    message: "archivo sin título",
    description: "Fallback title for a new unnamed secret file",
  },
  "services.secretFileDelete": {
    message: "Eliminar archivo secreto",
    description: "Accessible label for a staged secret-file deletion",
  },
  "services.secretFileDeleteOne": {
    message: "Eliminar el archivo secreto {name}",
    description:
      "Accessible name for Delete secret file once the file has a name (m101/t013)",
  },
  "services.envGroupsLinkedTitle": {
    message: "Grupos de entorno vinculados",
    description: "Service-side environment group card title",
  },
  "services.envGroupsLinkedCount": {
    message: "Vinculados ({count})",
    description: "Count of groups linked to this service",
  },
  "services.envGroupsAvailableCount": {
    message: "Disponibles para vincular ({count})",
    description: "Count of groups available to link",
  },
  "services.envGroupsNoneLinked": {
    message: "No hay grupos de entorno vinculados a este servicio.",
    description: "Service group empty linked state",
  },
  "services.envGroupsAvailableTitle": {
    message: "Disponibles para vincular",
    description:
      "Available-groups heading while the service's environment is still resolving (no count yet)",
  },
  "services.envGroupsScopeLoading": {
    message: "Comprobando qué grupos comparten el entorno de este servicio…",
    description:
      "Available groups wait for the service's environment scope (w4/217)",
  },
  "services.envGroupsOrderReading": {
    message: "Confirmando qué grupo prevalece…",
    description:
      "Link order is being re-read after a link change; no winner is claimed until it lands (w4/322)",
  },
  "services.envGroupsOrderFailed": {
    message:
      "Vinculado, pero no se pudo confirmar qué grupo prevalece. Recarga el orden para verlo.",
    description:
      "The post-write Server read failed; the write stands, precedence stays unclaimed until a retry succeeds (w4/322)",
  },
  "services.envGroupsScopeError": {
    message: "No se pudo comprobar qué grupos puede vincular este servicio.",
    description:
      "Scope index failed; nothing is offered until a retry succeeds (w4/217)",
  },
  "services.envGroupsScopeEnvironmentMissing": {
    message:
      "El entorno de este servicio no está en la lista de entornos cargada, por lo que no se ofrece ningún grupo para vincular. Inténtalo de nuevo para actualizarla.",
    description:
      "The service reports an Environment the authorized scope index lacks even after a refresh; never falls back to Workspace (w4/220)",
  },
  "services.envGroupsNoneInScope": {
    message:
      "Ningún grupo sin vincular comparte el entorno de este servicio. Crea uno aquí o mueve un grupo a este entorno.",
    description:
      "Unlinked groups exist, but none in this service's environment scope (w4/217)",
  },
  "services.envGroupsNoneAvailable": {
    message:
      "Todos los grupos de entorno del espacio de trabajo ya están vinculados.",
    description: "Service group empty available state",
  },
  "services.envGroupsNoneAvailableCreate": {
    message:
      "Aún no hay grupos de entorno en el espacio de trabajo. Crea uno a partir de las variables y los archivos secretos de este servicio.",
    description: "Service group create-first empty state",
  },
  "services.envEditingTitle": {
    message: "Editando variables de entorno",
    description:
      "Variables card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.secretFilesEditingTitle": {
    message: "Editando archivos secretos",
    description:
      "Secret Files card footer title while the draft is open and holds no change yet (says Unsaved changes once it does)",
  },
  "services.environmentNoChanges": {
    message: "Aún no hay cambios.",
    description:
      "Edit bar line while the open environment draft holds no change: what to do next",
  },
  "services.envAddOptions": {
    message: "Más formas de añadir una variable",
    description:
      "Accessible name of the chevron beside Add variable that opens the other ways to add (generated secret, .env import)",
  },
  "services.secretFilesReloadWithVariables": {
    message:
      "Se vuelven a cargar con las variables cuando lo intentas de nuevo arriba.",
    description:
      "Secret Files card line when both lists failed to load: the variables card's Try again reloads the files too, so this card has no button of its own",
  },
  "services.createSubmitWeb": {
    message: "Desplegar Web Service",
    description:
      "Create-wizard submit button for a web service (Render's 'Deploy web service')",
  },
  "services.createSubmitPrivate": {
    message: "Desplegar Private Service",
    description: "Create-wizard submit button for a private service",
  },
  "services.createSubmitWorker": {
    message: "Desplegar Background Worker",
    description: "Create-wizard submit button for a background worker",
  },
  "services.createSubmitCron": {
    message: "Desplegar Cron Job",
    description:
      "Create-wizard submit button for a cron job (Render's 'Deploy cron job')",
  },
  "services.createSubmitStatic": {
    message: "Desplegar Static Site",
    description: "Create-wizard submit button for a static site",
  },
  "services.createSourceEdit": {
    message: "Editar",
    description:
      "Button on the chosen repository's summary row that reopens the source picker",
  },
  "services.createSourceEditLabel": {
    message: "Cambiar el origen",
    description:
      "Accessible name of the Edit button on the chosen repository's summary row ({repo} = owner/name)",
  },
  "services.createBlockedSource": {
    message: "Elige un origen para continuar.",
    description:
      "Create-wizard action bar: why Deploy is held while no source is chosen",
  },
  "services.createFieldNameDescription": {
    message: "Un nombre único para este servicio.",
    description: "Create-wizard Name row description",
  },
  "services.createFieldRuntimeDescription": {
    message: "Elige el entorno de ejecución de este servicio.",
    description: "Create-wizard Language/runtime row description",
  },
  "services.createFieldBranchDescription": {
    message: "La rama de Git que se compila y despliega.",
    description: "Create-wizard Branch row description",
  },
  "services.createFieldBuildCommandDescription": {
    message: "Este comando compila tu app antes de cada despliegue.",
    description:
      "Create-wizard Build Command row description (native runtimes)",
  },
  "services.createFieldStartCommandDescription": {
    message: "Este comando inicia tu app en cada despliegue.",
    description: "Create-wizard Start Command row description",
  },
  "services.createFieldDockerCommandDescription": {
    message:
      "Opcional: anula las instrucciones CMD y ENTRYPOINT de tu Dockerfile con otro comando para iniciar tu servicio.",
    description: "Create-wizard Docker Command row description (Advanced)",
  },
  "services.createFieldPlanDescription": {
    message:
      "La instancia en la que se ejecuta tu servicio. Puedes cambiarla en cualquier momento.",
    description: "Create-wizard compute plan row description",
  },
  "services.createEnvVarsDescription": {
    message:
      "Define configuración y secretos específicos del entorno (como claves de API) y lee esos valores desde tu código.",
    description: "Create-wizard Environment Variables card description",
  },
  "services.createBlockedPublishPath": {
    message: "Introduce un directorio de publicación para continuar.",
    description:
      "Create-wizard action bar: Deploy is held until a static site has a publish directory",
  },
  "services.createBlockedSchedule": {
    message: "Introduce una programación válida para continuar.",
    description:
      "Create-wizard action bar: Deploy is held until a cron job has a valid schedule",
  },
  "services.createBlockedCommands": {
    message: "Introduce los comandos de compilación e inicio para continuar.",
    description:
      "Create-wizard action bar: Deploy is held until the native runtime's build and start commands are filled",
  },
  "services.createBlockedPort": {
    message: "Introduce un puerto válido para continuar.",
    description:
      "Create-wizard action bar: Deploy is held while the port is out of range",
  },
  "services.createBlockedDisk": {
    message:
      "Introduce una ruta de montaje y un tamaño de disco válidos para continuar.",
    description:
      "Create-wizard action bar: Deploy is held while a drafted disk has no valid mount path or size (w4/m652)",
  },
  "services.createBuildSourceAutoDeployHint": {
    message:
      "Despliega este servicio automáticamente cada vez que finalice con éxito una nueva compilación del origen de build vinculado.",
    description:
      "Create service wizard: Auto-Deploy toggle description when creating from a Build Source",
  },
  "services.buildSourceKindGit": {
    message: "Repositorio Git",
    description: "Badge or label for a git-backed Build Source",
  },
  "services.buildSourceKindImage": {
    message: "Imagen de contenedor",
    description: "Badge or label for an image-backed Build Source",
  },
  "services.sourceBuildSourceIdLabel": {
    message: "ID del origen de build",
    description: "Accessible field name for copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopied": {
    message: "ID del origen de build copiado",
    description: "Toast shown after copying a Build Source ID",
  },
  "services.sourceBuildSourceIdCopyFailed": {
    message: "No se pudo copiar el ID del origen de build",
    description: "Toast shown when copying a Build Source ID fails",
  },
  "services.deployMenuLatestReference": {
    message: "Desplegar la última referencia",
    description:
      'Manual Deploy dropdown item, image-backed service (Render\'s "Deploy latest reference"): re-pull the saved image tag',
  },
  "services.deployMenuManageBuilds": {
    message: "Administrar builds",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: a link to its Build Source's builds",
  },
  "services.deployMenuMinutesUsedUp": {
    message: "Tu espacio de trabajo ha agotado sus minutos de pipeline.",
    description:
      "Tooltip on a Manual Deploy item disabled because the workspace's pipeline minutes are spent, for a Build-Source-linked service (Render's text)",
  },
  "services.deployCancelTitle": {
    message: "¿Cancelar el despliegue en curso?",
    description:
      "Title of the dialog Manual Deploy opens under the Override policy while a deploy is in progress",
  },
  "services.deployCancelBody": {
    message:
      "Hay otro {deploy} en curso. Iniciar un despliegue nuevo cancelará el despliegue en curso.",
    description:
      "Body of that dialog; {deploy} is a link to the in-progress deploy named by services.deployCancelDeployLink",
  },
  "services.deployCancelDeployLink": {
    message: "despliegue",
    description: "The link text inside services.deployCancelBody",
  },
  "services.deployCancelPolicy": {
    message:
      "Para esperar en cambio a que termine el despliegue en curso, puedes cambiar la {policy} de tu espacio de trabajo.",
    description:
      "Second line of that dialog; {policy} is a link to Workspace Settings named by services.deployCancelPolicyLink",
  },
  "services.deployCancelPolicyLink": {
    message: "política de despliegues superpuestos",
    description: "The link text inside services.deployCancelPolicy",
  },
  "services.deployCancelNeverMind": {
    message: "Cancelar",
    description: "Cancel button of that dialog: triggers nothing",
  },
  "services.deployCancelConfirm": {
    message: "Confirmar",
    description:
      "Confirm button of that dialog: triggers the deploy and cancels the one in progress",
  },
  "services.deployQueuedToast": {
    message: "El despliegue empezará cuando termine el despliegue actual.",
    description:
      "Info toast when Manual Deploy's deploy waits behind the one in progress (Overlapping Deploy Policy Wait)",
  },
  "services.deployQueuedView": {
    message: "Ver los despliegues del servicio.",
    description: "Action on that toast: opens the service's Deploys list",
  },
  "services.deployMenuLatestBuild": {
    message: "Desplegar la última compilación",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: deploy the latest succeeded build from the Build Source",
  },
  "services.deployMenuSpecificBuild": {
    message: "Desplegar una compilación específica…",
    description:
      "Manual Deploy dropdown item for a Build-Source-linked service: pick a specific succeeded build (bld-…) to deploy",
  },
  "services.deployBuildTitle": {
    message: "Desplegar una compilación específica",
    description: "Title of the dialog to pick a specific Build Source build",
  },
  "services.deployBuildBody": {
    message:
      "Elige una compilación exitosa del origen de build vinculado para desplegarla en este servicio.",
    description:
      "Description in the dialog to pick a specific Build Source build",
  },
  "services.deployBuildConfirm": {
    message: "Desplegar compilación",
    description: "Confirm button label in the deploy-a-specific-build dialog",
  },
  "services.deployBuildListLabel": {
    message: "Compilaciones del origen de build vinculado",
    description:
      "Accessible label for the build list inside the deploy-a-specific-build dialog",
  },
  "services.deployBuildEmpty": {
    message:
      "Este origen de build aún no tiene compilaciones. Ejecuta primero una compilación en el origen de build.",
    description:
      "Empty state in the deploy-a-specific-build dialog when no builds exist",
  },
  "services.deployBuildLoadError": {
    message: "No se pudieron cargar las compilaciones de este origen de build.",
    description:
      "Error message in the deploy-a-specific-build dialog when fetching builds fails",
  },
  "services.deployBuildNoSucceeded": {
    message: "Todavía no hay compilaciones exitosas listas para desplegar.",
    description:
      "Notice in the deploy-a-specific-build dialog when builds exist but none succeeded",
  },
  "services.buildStatusCreated": {
    message: "En cola",
    description: "Build Source build status badge: created/queued",
  },
  "services.buildStatusInProgress": {
    message: "Compilando",
    description: "Build Source build status badge: in_progress",
  },
  "services.buildStatusSucceeded": {
    message: "Exitosa",
    description: "Build Source build status badge: succeeded",
  },
  "services.buildStatusFailed": {
    message: "Fallida",
    description: "Build Source build status badge: failed",
  },
  "services.buildStatusCanceled": {
    message: "Cancelada",
    description: "Build Source build status badge: canceled",
  },
  "services.navJobs": {
    message: "Trabajos puntuales",
    description:
      "Service-detail nav item: Render's One-Off Jobs page, under Manage (w6/m999)",
  },
  "services.jobsEmptyTitle": {
    message: "Trabajos puntuales",
    description:
      "Title of the One-Off Jobs page's empty state (Render's words, w6/m999)",
  },
  "services.jobsEmptyDescription": {
    message:
      "Ejecute acciones independientes con la imagen de compilación más reciente de este servicio.",
    description:
      "First sentence of the One-Off Jobs empty state, before its Learn more link (Render's words, w6/m999)",
  },
  "services.jobsLearnMore": {
    message: "Más información.",
    description:
      "Link in the One-Off Jobs empty state to the docs (Render's words, w6/m999)",
  },
  "services.jobsEmptyLine": {
    message: "No hay trabajos puntuales para este servicio ({type}).",
    description:
      "Second line of the One-Off Jobs empty state; {type} is the service type's name in lower case (Render's words, w6/m999)",
  },
  "services.jobsLoadFailed": {
    message:
      "Algo salió mal al cargar los trabajos puntuales de este servicio ({type}).",
    description:
      "Warning on the One-Off Jobs page when the list could not be read; {type} is the service type's name (Render's words, w6/m999)",
  },
  "services.jobsThisService": {
    message: "servicio",
    description:
      "The word for the service while its type is not known yet, in services.jobsLoadFailed (w6/m999)",
  },
  "services.jobsMore": {
    message:
      "¿Quiere ver más trabajos puntuales? Consúltelos mediante la {link}.",
    description:
      "Note under a full page of 100 jobs (Render's words, w6/m999); {link} is a link whose text is services.jobsMoreLink",
  },
  "services.jobsMoreLink": {
    message: "API",
    description:
      "Link text inside services.jobsMore, to the list-jobs API docs (w6/m999)",
  },
  "services.jobStatusPending": {
    message: "Pendiente",
    description:
      "One-off job status badge: created, not started (Render's words, w6/m999)",
  },
  "services.jobStatusRunning": {
    message: "En ejecución",
    description:
      "One-off job status badge: started, not finished (Render's words, w6/m999)",
  },
  "services.jobStatusSucceeded": {
    message: "Correcto",
    description:
      "One-off job status badge: finished with exit 0 (Render's words, w6/m999)",
  },
  "services.jobStatusFailed": {
    message: "Fallido",
    description:
      "One-off job status badge: finished with an error (Render's words, w6/m999)",
  },
  "services.jobStatusCanceled": {
    message: "Cancelado",
    description: "One-off job status badge: canceled (Render's words, w6/m999)",
  },
  "services.jobStatusUnknown": {
    message: "Desconocido",
    description:
      "One-off job status badge: finished with a status the page does not know (Render's words, w6/m999)",
  },
  "services.jobFieldId": {
    message: "ID del trabajo",
    description:
      "Label of a one-off job's id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldPlan": {
    message: "ID del plan",
    description:
      "Label of a one-off job's plan id in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCommand": {
    message: "Comando de inicio",
    description:
      "Label of a one-off job's start command in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldCreated": {
    message: "Creado",
    description:
      "Label of when a one-off job was created in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldStarted": {
    message: "Iniciado",
    description:
      "Label of when a one-off job started in its open row (Render's words, w6/m999)",
  },
  "services.jobFieldFinished": {
    message: "Finalizado",
    description:
      "Label of when a one-off job finished in its open row (Render's words, w6/m999)",
  },
  "services.jobErrorTitle": {
    message: "Error",
    description:
      "Label of the critical notice above a failed one-off job's logs, carrying the job's failure reason (Render's word, w6/265)",
  },
  "services.jobLogsExpired_one": {
    message: "Los logs de los jobs solo se conservan durante {count} día.",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpired_many": {
    message: "Los logs de los jobs solo se conservan durante {count} días.",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpired_other": {
    message: "Los logs de los jobs solo se conservan durante {count} días.",
    description:
      "Notice in a one-off job's open row in place of its logs when the job is older than the workspace plan's log retention; count is that plan's days (w6/265, after Render's 7-day notice)",
  },
  "services.jobLogsExpiredStreams": {
    message:
      "Usa {link} para enviar los logs en tiempo real a tu proveedor de logs.",
    description:
      "Second sentence of the expired-logs notice in a one-off job's open row, after Render's 'Use Log Streams to ship logs in real time to your logging provider.' (w2/m1102); {link} is services.jobLogsExpiredStreamsLink, linking /observability#log-streams",
  },
  "services.jobLogsExpiredStreamsLink": {
    message: "Flujos de logs",
    description:
      "Link text inside services.jobLogsExpiredStreams: Render's name for the Log Streams page",
  },
  "services.jobCopyFailed": {
    message: "No se pudo copiar al portapapeles.",
    description: "Toast when copying a one-off job's field failed (w6/m999)",
  },
  "services.upgradeJobsTitle": {
    message: "Activar trabajos puntuales",
    description:
      "Title of the upgrade dialog a Free service's One-Off Jobs tab opens (Render's \"Enable One-Off Jobs\", w6/m999)",
  },
  "services.upgradeJobsUnsupported": {
    message:
      "Los trabajos puntuales no se admiten en los planes de cómputo gratuitos.",
    description:
      "Why a Free service has no one-off jobs, the first sentence of the One-Off Jobs tab's upgrade dialog (Render's words, w6/m999); fills {unsupported} in services.upgradeBody",
  },
  "services.upgradeIncludesJobs": {
    message: "Trabajos puntuales",
    description:
      'List line in the upgrade dialog: Starter can run one-off jobs (Render\'s "One-off jobs", w6/m999)',
  },
};

export default esServices;
