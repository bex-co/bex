import type { TranslationEntry } from "@/i18n";

const deCommon: Record<string, TranslationEntry> = {
  "common.navRouter": {
    message: "Router",
    description: "Router navigation item",
  },
  "common.protectedConfirmationTitle": {
    message: "Bestätigung für geschützte Umgebung erforderlich",
    description:
      "Title for the retry dialog shown after a protected environment blocks a destructive action",
  },
  "common.protectedConfirmationBody": {
    message:
      "{name} gehört zu einer geschützten Umgebung. Gib unten den genauen Befehl ein, um fortzufahren.",
    description:
      "Resource-neutral explanation for a protected environment confirmation gate",
  },
  "common.protectedConfirmationPrompt": {
    message: "Gib unten {phrase} zur Bestätigung ein.",
    description:
      "Prompt naming the server-issued protected environment confirmation phrase",
  },
  "common.confirmPhrasePrompt": {
    message: "Gib zum Fortfahren {phrase} ein",
    description:
      "Label above the typed-confirmation input in a phrase-gated confirm dialog.",
  },
  "common.close": {
    message: "Schließen",
    description:
      "Accessible name of the shared dialog's built-in close (X) button.",
  },
  "common.sidebarTitle": {
    message: "Seitenleiste",
    description: "Screen-reader title of the mobile navigation drawer.",
  },
  "common.sidebarMobileDescription": {
    message: "Zeigt die mobile Seitenleiste an.",
    description: "Screen-reader description of the mobile navigation drawer.",
  },
  "common.skipToMainContent": {
    message: "Zum Hauptinhalt springen",
    description:
      "Label of the first-tab skip link that moves keyboard focus past the sidebar and header to the page content.",
  },
  "common.sidebarToggle": {
    message: "Seitenleiste umschalten",
    description:
      "Accessible name of the button that opens or collapses the navigation sidebar.",
  },
  "common.sidebarResize": {
    message: "Größe der Seitenleiste ändern",
    description: "Accessible name of the sidebar's draggable resize separator.",
  },
  "common.sidebarResizeHint": {
    message: "Ziehen zum Ändern der Größe · Doppelklick zum Umschalten",
    description: "Hover tooltip on the sidebar's resize separator.",
  },
  "common.commandSuggestions": {
    message: "Vorschläge",
    description:
      "Accessible name of a search or picker results list (the command menu's listbox).",
  },
  "common.comboboxPlaceholder": {
    message: "Option auswählen",
    description:
      "Fallback placeholder of a searchable picker when its caller supplies none.",
  },
  "common.comboboxEmpty": {
    message: "Keine Ergebnisse gefunden",
    description:
      "Fallback text when a searchable picker's filter matches no option.",
  },
  "common.comboboxUseCustom": {
    message: "Drücke die Eingabetaste, um „{value}“ zu verwenden",
    description:
      "Hint under a picker's empty results: Enter keeps the typed value as entered. {value} is the typed text.",
  },
  "common.comboboxClear": {
    message: "Eingabe löschen",
    description: "Accessible name of a searchable picker's clear (X) button.",
  },
  "common.cancel": {
    message: "Abbrechen",
    description:
      "Generic Cancel button — dismisses a dialog or an inline form without saving.",
  },
  "common.pricePerRunMinute": {
    message: "${price}/Min. Laufzeit",
    description:
      "A cron job's USD price per minute of run time, on a Change Compute Plan card (w4/546): it is billed per second only while a run executes; price is an API-supplied decimal without the currency symbol",
  },
  "common.pricePerMinute": {
    message: "${price}/Min.",
    description:
      "A cron job's USD price per minute of run time on a create-form plan card, short to fit beside the plan name; the form's hint says it is billed only while a run executes (w4/546). price is an API-supplied decimal without the currency symbol",
  },
  "common.pricePerMonth": {
    message: "${price}/Monat",
    description:
      "Monthly USD price shown on a resource plan card; price is an API-supplied decimal without the currency symbol",
  },
  "common.reviewChangesTitle": {
    message: "Änderungen übernehmen?",
    description:
      "Title of Render's plan review dialog, shown before a compute or storage change applies (w3/m674)",
  },
  "common.reviewChangesTotal": {
    message: "Gesamt",
    description:
      "Plan review dialog: the label of the monthly total under the priced lines",
  },
  "common.reviewEditComputePlan": {
    message: "Compute-Plan bearbeiten",
    description:
      "Plan review dialog: accessible name of the Compute plan line's Edit button, which returns to the plan picker",
  },
  "common.planUnavailable": {
    message: "Nicht verfügbar",
    description:
      "Shown in place of the price on a disabled plan card whose compute plan is paused (it cannot be selected for now); the server's full reason is the card's tooltip",
  },
  "common.planConnections_one": {
    message: "{formatted} Verbindung",
    description:
      "A plan card's connection-limit line, under its RAM: the client connections the plan accepts (Render's Key Value cards read \"50 Connections\"); {formatted} is the locale-formatted count",
  },
  "common.planConnections_other": {
    message: "{formatted} Verbindungen",
    description:
      "A plan card's connection-limit line, under its RAM: the client connections the plan accepts (Render's Key Value cards read \"50 Connections\"); {formatted} is the locale-formatted count",
  },
  "common.protectedConfirmationRetry": {
    message: "Bestätigen und speichern",
    description:
      "Confirm button in the protected environment retry dialog raised by a settings save",
  },
  "common.protectedConfirmationCancel": {
    message: "Abbrechen",
    description:
      "Cancel button in the protected environment confirmation dialog",
  },
  "common.navEnvGroups": {
    message: "Umgebungsgruppen",
    description: "Workspace sidebar link to environment groups",
  },
  "common.navBuildSources": {
    message: "Build-Quellen",
    description: "Workspace sidebar link to build sources",
  },
  "common.navSandboxGroups": {
    message: "Sandbox-Gruppen",
    description: "Workspace sidebar link to sandbox groups",
  },
  "common.appName": {
    message: "bex",
    description: "Product name shown in the dashboard chrome",
  },
  "common.headDescription": {
    message:
      "Deploye und betreibe Anwendungen auf Infrastruktur, die du kontrollierst, mit bex, der quelloffenen, KI-nativen Render-Alternative.",
    description:
      "Generic dashboard description used in description, Open Graph, and Twitter metadata",
  },
  "common.headImageAlt": {
    message: "bex-Dashboard-Logo",
    description: "Alternative text for the dashboard's generic social image",
  },
  "common.loading": {
    message: "Wird geladen…",
    description: "Generic loading state label",
  },
  "common.topbarBreadcrumbs": {
    message: "Brotkrümelnavigation",
    description: "Accessible label for the dashboard topbar hierarchy",
  },
  "common.topbarSearch": {
    message: "Suchen",
    description: "Open the workspace-wide topbar search",
  },
  "common.copy": {
    message: "Kopieren",
    description:
      "Accessible name and tooltip of Render's copy control, as on the Shell's SSH command (w1/250)",
  },
  "common.copied": {
    message: "Kopiert!",
    description:
      "Tooltip of Render's copy control for 2 s after a click (w1/250)",
  },
  "common.copyCode": {
    message: "Code kopieren",
    description: "Accessible name of the copy button on a code block",
  },
  "common.topbarSearchPlaceholder": {
    message: "Seiten und Ressourcen durchsuchen…",
    description: "Placeholder in the workspace-wide topbar command search",
  },
  "common.topbarSearchDescription": {
    message: "Durchsuche Dashboard-Seiten und Workspace-Ressourcen.",
    description: "Accessible description for the topbar command search",
  },
  "common.someResourcesUnloaded": {
    message: "Einige Ressourcen konnten nicht geladen werden.",
    description:
      "Line in the search palette and on the Overview when one or more resource lists failed to load, so rows may be missing",
  },
  "common.topbarSearchEmpty": {
    message: "Keine passenden Seiten oder Ressourcen.",
    description: "Empty state in the workspace-wide topbar command search",
  },
  "common.copyField": {
    message: "{field} kopieren",
    description:
      "Accessible name for a copy control when the caller only has a field label (m101/t014)",
  },
  "common.topbarNavigation": {
    message: "Navigation",
    description: "Page-links group in the workspace-wide topbar search",
  },
  "common.topbarResources": {
    message: "Ressourcen",
    description: "Workspace-resources group in the topbar search",
  },
  "common.topbarNew": {
    message: "Neu",
    description: "Persistent topbar menu for creating a resource",
  },
  "common.topbarCreate": {
    message: "Ressource erstellen",
    description: "Heading in the persistent topbar create menu",
  },
  "common.topbarHelp": {
    message: "Hilfe und Ressourcen",
    description: "Accessible label for the topbar help menu",
  },
  "common.topbarDocumentation": {
    message: "Dokumentation",
    description: "Topbar help-menu link to bex documentation",
  },
  "common.topbarApiReference": {
    message: "API-Referenz",
    description: "Topbar help-menu link to the bex API reference",
  },
  "common.topbarMcpServer": {
    message: "MCP-Server",
    description: "Topbar help-menu link to the bex MCP server docs",
  },
  "common.topbarCommunity": {
    message: "Community",
    description: "Topbar help-menu link to the bex community (Discord)",
  },
  "common.topbarFeedback": {
    message: "Feedback",
    description: "Topbar help-menu link to file feedback as a GitHub issue",
  },
  "common.topbarWorkspaceSettings": {
    message: "Workspace-Einstellungen",
    description: "Workspace-settings label in topbar navigation and search",
  },
  "common.searchShortcutEnvVarsDocs": {
    message: "Umgebungsvariablen",
    description:
      "Search shortcut to the docs page on environment variables and secrets (Render's 'Environment variables' shortcut)",
  },
  "common.searchShortcutEnvVarsDocsDescription": {
    message: "Umgebungsvariablen und Secrets für einen Service festlegen",
    description:
      "One-line description beside the environment variables docs search shortcut",
  },
  "common.searchShortcutCustomDomainsDocs": {
    message: "Benutzerdefinierte Domains",
    description: "Search shortcut to the custom domains docs page",
  },
  "common.searchShortcutCustomDomainsDocsDescription": {
    message: "Einem Service eine benutzerdefinierte Domain hinzufügen",
    description:
      "One-line description beside the custom domains docs search shortcut",
  },
  "common.searchShortcutGitCredentials": {
    message: "Git-Zugangsdaten",
    description:
      "Search shortcut to Account Settings → Integrations, where GitHub is connected",
  },
  "common.searchShortcutGitCredentialsDescription": {
    message: "GitHub verbinden",
    description:
      "One-line description beside the Git credentials search shortcut; bex connects GitHub only",
  },
  "common.searchShortcutAuditLogs": {
    message: "Audit-Logs",
    description: "Search shortcut to Workspace Settings → Audit Logs",
  },
  "common.searchShortcutAuditLogsDescription": {
    message: "Audit-Logs exportieren",
    description: "One-line description beside the Audit Logs search shortcut",
  },
  "common.searchShortcutApiKeys": {
    message: "API-Schlüssel",
    description: "Search shortcut to Account Settings → API Keys",
  },
  "common.searchShortcutApiKeysDescription": {
    message: "API-Schlüssel erstellen",
    description: "One-line description beside the API Keys search shortcut",
  },
  "common.searchShortcutSshKeys": {
    message: "SSH-Schlüssel",
    description: "Search shortcut to Account Settings → SSH Public Keys",
  },
  "common.searchShortcutSshKeysDescription": {
    message: "Öffentliche SSH-Schlüssel hinterlegen",
    description: "One-line description beside the SSH Keys search shortcut",
  },
  "common.searchShortcutCliTokens": {
    message: "CLI-Token",
    description:
      "Search shortcut to Account Settings → Connected agents, which lists the CLI's tokens",
  },
  "common.searchShortcutCliTokensDescription": {
    message: "CLI-Token prüfen und widerrufen",
    description: "One-line description beside the CLI Tokens search shortcut",
  },
  "common.searchShortcutRegistryCredentials": {
    message: "Zugangsdaten für Container-Registrys",
    description: "Search shortcut to Workspace Settings → Registry Credentials",
  },
  "common.searchShortcutRegistryCredentialsDescription": {
    message: "Zugangsdaten für externe Images verwalten",
    description:
      "One-line description beside the container registry credentials search shortcut",
  },
  "common.searchShortcutMcpServer": {
    message: "MCP-Server",
    description: "Search shortcut to the MCP server docs page",
  },
  "common.searchShortcutMcpServerDescription": {
    message: "Deine bex-Services aus KI-Apps verwalten",
    description: "One-line description beside the MCP Server search shortcut",
  },
  "common.topbarSwitchProject": {
    message: "Projekt wechseln",
    description: "Heading in a project breadcrumb dropdown",
  },
  "common.topbarSwitchEnvironment": {
    message: "Umgebung wechseln",
    description: "Heading in an environment breadcrumb dropdown",
  },
  "common.topbarSwitchService": {
    message: "Service wechseln",
    description: "Heading in a service breadcrumb dropdown",
  },
  "common.topbarSwitchBlueprint": {
    message: "Blueprint wechseln",
    description: "Heading in a Blueprint breadcrumb dropdown",
  },
  "common.topbarBlueprintSwitcher": {
    message: "{name}: Blueprint wechseln",
    description:
      "Accessible name of the breadcrumb menu that switches to another Blueprint ({name} = the open Blueprint's name)",
  },
  "common.topbarSwitchDeploy": {
    message: "Deployment wechseln",
    description: "Heading in a deploy breadcrumb dropdown (w1/165)",
  },
  "common.topbarDeploySwitcher": {
    message: "{id}: Deployment wechseln",
    description:
      "Accessible name of the breadcrumb menu that switches to another deploy of the service ({id} = the open deploy's id)",
  },
  "common.topbarAllDeploys": {
    message: "Alle Deployments",
    description: "Deploy breadcrumb menu link to the service's deploy list",
  },
  "common.topbarDeploysLoadError": {
    message:
      "Deployments konnten nicht geladen werden. Schließe und öffne das Menü erneut, um es noch einmal zu versuchen.",
    description:
      "Row in the deploy breadcrumb menu when the service's recent deploys could not be read; reopening the menu reads them again",
  },
  "common.topbarAllResources": {
    message: "Alle Ressourcen",
    description: "Service breadcrumb menu link back to workspace resources",
  },
  "common.topbarProjectResource": {
    message: "Projekt",
    description: "Project kind label in workspace-wide search results",
  },
  "common.topbarServiceResource": {
    message: "Service",
    description: "Service kind label in workspace-wide search results",
  },
  "common.sudoCommandLabel": {
    message: "Sudo-Befehl",
    description:
      "Input label on Render-style destructive type-to-confirm gates (live capture: docs/render-artifacts/workspace-lifecycle.md)",
  },
  "common.navIntegrationsGroup": {
    message: "Integrationen",
    description:
      "Sidebar nav section label (webhooks, notifications) — Render's grouping",
  },
  "common.navNetworkingGroup": {
    message: "Netzwerk",
    description:
      "Sidebar nav section label (network access) — Render's grouping (w3/155)",
  },
  "common.navNetworkAccess": {
    message: "Netzwerkzugriff",
    description:
      "Sidebar nav link to the workspace Network Access page (/network-access, w3/155)",
  },
  "common.navWorkspaceGroup": {
    message: "Workspace",
    description:
      "Sidebar nav section label (usage, settings) — Render's grouping",
  },
  "common.navMonitorGroup": {
    message: "Überwachung",
    description:
      "Service sidebar section label (logs, metrics) — Render's grouping",
  },
  "common.navObservability": {
    message: "Observability",
    description: "Sidebar nav link to the Integrations > Observability page",
  },
  "common.navWebhooks": {
    message: "Webhooks",
    description: "Sidebar nav link to the outbound event webhooks page",
  },
  "common.labelInvalid": {
    message:
      "Gib einen Namen mit bis zu 100 Zeichen ein, ohne Zeilenumbrüche oder Steuerzeichen.",
    description:
      "Inline validation under a free-form name field (project, environment, group, webhook, credential, Blueprint)",
  },
  "common.navNotifications": {
    message: "Benachrichtigungen",
    description: "Sidebar nav link to the notification settings page",
  },
  "common.navProjects": {
    message: "Projekte",
    description:
      "Sidebar nav link to the unified projects page (services, databases, key value grouped together)",
  },
  "common.navUsage": {
    message: "Abrechnung",
    description:
      "Sidebar nav link to the workspace billing page (/billing, renamed from Usage in w5/m70; key kept to avoid churn)",
  },
  "common.navBlueprints": {
    message: "Blueprints",
    description:
      "Sidebar nav link to the blueprints management page (IaC stacks auto-registered on deploy)",
  },
  "common.navAgents": {
    message: "Agents",
    description:
      "Sidebar nav link to the cloud coding-agent sessions page (/agents)",
  },
  "common.navAutomations": {
    message: "Automatisierungen",
    description:
      "Sidebar nav link to the scheduled agent automations page (/automations)",
  },
  "common.navSettings": {
    message: "Einstellungen",
    description:
      "Sidebar nav link to the workspace settings page (the sidebar is workspace-scoped; account settings hang off the user menu)",
  },
  "common.navBackToDashboard": {
    message: "Dashboard",
    description:
      "Contextual project sidebar's back link label, shown on a project's Overview page (links up to the workspace Overview)",
  },
  "common.navBackToProject": {
    message: "Projekt",
    description:
      "Contextual project sidebar's back link label, shown on a project's Settings page (links up to the project's Overview)",
  },
  "common.navBackToEnvironment": {
    message: "Umgebung",
    description:
      "Contextual project sidebar's back link label, shown on an environment's settings page (links up to the environment's section on the project page, Render's words, w1/m683)",
  },
  "common.navProjectOverview": {
    message: "Übersicht",
    description:
      "Contextual project sidebar nav link to the project's own Overview page",
  },
  "common.navObservabilityGroup": {
    message: "Observability",
    description:
      "Contextual project sidebar section label above the project's log views (Render's OBSERVABILITY group, w3/m505)",
  },
  "common.navManageGroup": {
    message: "Verwalten",
    description: "Contextual project sidebar section label above Settings",
  },
  "common.changeLanguage": {
    message: "Sprache ändern",
    description: "Accessible label for the language switcher button",
  },
  "common.userMenuSettings": {
    message: "Kontoeinstellungen",
    description:
      "User menu item that navigates to account settings (/settings)",
  },
  "common.userMenuTheme": {
    message: "Design",
    description: "User menu submenu label for theme selection",
  },
  "common.userMenuLanguage": {
    message: "Sprache",
    description: "User menu submenu label for language selection",
  },
  "common.userMenuThemeLight": {
    message: "Hell",
    description: "Light theme option label",
  },
  "common.userMenuThemeDark": {
    message: "Dunkel",
    description: "Dark theme option label",
  },
  "common.userMenuThemeSystem": {
    message: "System",
    description: "System theme option label",
  },
  "common.themeNotSaved": {
    message:
      "Dein Design wurde nicht gespeichert. Das vorherige Design ist wieder aktiv.",
    description:
      "Toast when a theme change could not be saved to the account (w3/m531); the previous theme is put back",
  },
  "common.userMenuLogOut": {
    message: "Abmelden",
    description: "User menu item that signs the user out",
  },
  "common.userMenuOpen": {
    message: "Kontomenü",
    description:
      "Accessible name of the avatar button that opens the account menu (w4/407)",
  },
  "common.userMenuOpenFor": {
    message: "Kontomenü für {name}",
    description:
      "Accessible name of the avatar button that opens the account menu, naming the signed-in identity (w4/407)",
  },
  "common.goHome": {
    message: "Zur Startseite",
    description: "Button label that navigates back to the home page",
  },
  "common.goBack": {
    message: "Zurück",
    description: "Button label that navigates to the previous page",
  },
  "common.planCatalogUnavailable": {
    message:
      "Die Tarife konnten nicht geladen werden, daher kann noch keiner ausgewählt werden. Deine übrigen Eingaben bleiben erhalten.",
    description:
      "A plan picker whose catalog read failed or returned no plans; shown with a Try again button that re-reads only the catalog (w4/m218)",
  },
  "common.refreshError": {
    message:
      "Diese Seite konnte nicht aktualisiert werden. Die zuletzt geladenen Details werden angezeigt.",
    description:
      "Inline notice when a page's background refresh fails while the details already loaded stay on screen",
  },
  "common.tryAgain": {
    message: "Erneut versuchen",
    description: "Button label that retries after an error",
  },
  "common.notFoundTitle": {
    message: "Seite nicht gefunden",
    description: "404 page heading",
  },
  "common.notFoundDescription": {
    message: "Die gesuchte Seite existiert nicht oder wurde verschoben.",
    description: "404 page explanatory text",
  },
  "common.errorTitle": {
    message: "Etwas ist schiefgelaufen",
    description: "Generic error page heading",
  },
  "common.errorDefaultMessage": {
    message: "Etwas ist schiefgelaufen.",
    description: "Fallback error message when none is provided",
  },
  "common.unavailableTitle": {
    message: "Diese Seite konnte nicht geladen werden",
    description:
      "Error page heading when the sign-in check or bex-api failed or did not answer in time; shown with a Try again button (w39/m3)",
  },
  "common.unavailableMessage": {
    message:
      "bex hat gerade Probleme, diese Seite zu laden. Versuche es in ein paar Minuten noch einmal.",
    description:
      "Error page text when the sign-in check or bex-api failed or did not answer in time (w39/m3)",
  },
  "common.loadErrorRetry": {
    message:
      "Beim Laden ist etwas schiefgelaufen. Lade die Seite neu, um es erneut zu versuchen.",
    description:
      "Body of a panel whose read failed with no server reason to show (a network failure or throttling)",
  },
  "common.serviceNotFoundTitle": {
    message: "Service nicht gefunden",
    description:
      "Title of a service page whose id leads nowhere (Render's ResourceNotFound, w3/m706)",
  },
  "common.serviceDeletedTitle": {
    message: "Service gelöscht",
    description:
      "Title of a service page whose service the dashboard had read and is now gone (w3/m706)",
  },
  "common.cronJobNotFoundTitle": {
    message: "Cronjob nicht gefunden",
    description: "Title of a cron job page whose id leads nowhere (w3/m706)",
  },
  "common.cronJobDeletedTitle": {
    message: "Cronjob gelöscht",
    description:
      "Title of a cron job page whose cron job the dashboard had read and is now gone (w3/m706)",
  },
  "common.sandboxGroupNotFoundTitle": {
    message: "Sandbox-Gruppe nicht gefunden",
    description:
      "Title of a sandbox group page whose id leads nowhere (w3/m706)",
  },
  "common.sandboxGroupDeletedTitle": {
    message: "Sandbox-Gruppe gelöscht",
    description:
      "Title of a sandbox group page whose group the dashboard had read and is now gone (w3/m706)",
  },
  "common.deployNotFoundTitle": {
    message: "Deployment nicht gefunden",
    description:
      "Title of a deploy page whose deploy id leads nowhere under a live service (w3/m706)",
  },
  "common.buildNotFoundTitle": {
    message: "Build nicht gefunden",
    description:
      "Title of a build page whose build id leads nowhere under a live build source (w3/m706)",
  },
  "common.databaseNotFoundTitle": {
    message: "Datenbank nicht gefunden",
    description:
      "Title of /resource/<dpg-id> whose database id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.keyValueNotFoundTitle": {
    message: "Key Value-Instanz nicht gefunden",
    description:
      "Title of /resource/<red-id> whose Key Value id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.envGroupNotFoundTitle": {
    message: "Umgebungsgruppe nicht gefunden",
    description:
      "Title of /resource/<evg-id> whose environment group id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.sandboxNotFoundTitle": {
    message: "Sandbox nicht gefunden",
    description:
      "Title of /resource/<sbx-id> whose sandbox id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.buildSourceNotFoundTitle": {
    message: "Build-Quelle nicht gefunden",
    description:
      "Title of /resource/<bds-id> whose build source id leads nowhere (Render's ResourceRedirector, w6/282)",
  },
  "common.sandboxSnapshotNotFoundTitle": {
    message: "Sandbox-Snapshot nicht gefunden",
    description:
      "Title of /resource/<snp-id> whose sandbox snapshot id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.blueprintNotFoundTitle": {
    message: "Blueprint nicht gefunden",
    description:
      "Title of /resource/<exs-id> whose Blueprint id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.webhookNotFoundTitle": {
    message: "Webhook nicht gefunden",
    description:
      "Title of /resource/<whk-id> whose webhook id leads nowhere (Render's ResourceRedirector, w3/159)",
  },
  "common.resourceNotFoundTitle": {
    message: "Ressource nicht gefunden",
    description:
      "Fallback title of /resource/<id> when no type-specific label applies (Render's ResourceRedirector, w3/159)",
  },
  "common.resourceNotFoundBody": {
    message:
      "Wir konnten {id} nicht finden. Es wurde möglicherweise gelöscht, oder der Link ist falsch.",
    description:
      "Body of a resource page whose id leads nowhere; {id} is the id, drawn as a code chip (w3/m706)",
  },
  "common.resourceDeletedBody": {
    message: "{name} ({id}) wurde gelöscht.",
    description:
      "Body of a resource page whose resource the dashboard had read and is now gone; {name} is its name, {id} its id (w3/m706)",
  },
  "common.resourceNotFoundForBody": {
    message:
      "Wir konnten {id} für {parent} nicht finden. Der Link ist möglicherweise falsch.",
    description:
      "Body of a deploy or build page whose id leads nowhere; {id} is the id, {parent} the service or build source it was opened under (w3/m706)",
  },
  "common.goToProject": {
    message: "Zum Projekt",
    description:
      "Button on a missing resource's page that opens the project it was in (w3/m706)",
  },
  "common.returnHome": {
    message: "Zur Startseite",
    description:
      "Button on a missing, denied or failed resource's page that opens the home page (w3/m706)",
  },
  "common.viewDeploys": {
    message: "Deployments anzeigen",
    description:
      "Button on a missing deploy's page that opens its service's deploys (w3/m706)",
  },
  "common.viewBuilds": {
    message: "Builds anzeigen",
    description:
      "Button on a missing build's page that opens its build source's builds (w3/m706)",
  },
  "common.goToWebhooks": {
    message: "Zu den Webhooks",
    description:
      "Button on a missing or denied webhook's page that opens the webhooks list (w3/m706)",
  },
  "common.resourceDoesNotExist": {
    message: "{id} existiert nicht.",
    description:
      "Body of the Page not found state a resource page draws for a dead id; {id} is the id (w3/m706)",
  },
  "common.accessDeniedTitle": {
    message: "Zugriff verweigert",
    description: "Title of a resource page whose read was refused (w3/m706)",
  },
  "common.accessDeniedBody": {
    message: "Sie haben keinen Zugriff auf {id}.",
    description:
      "Body of a resource page whose read was refused; {id} is the id (w3/m706)",
  },
  "common.accessDeniedBodyNoId": {
    message: "Sie haben keinen Zugriff auf diese Ressource.",
    description: "Body of a refused page that names no id (w3/m706)",
  },
  "common.accessDeniedJoinPublic": {
    message:
      "Sie gehört zu {workspace}, einem Arbeitsbereich in {organization}, dem Sie beitreten können.",
    description:
      "Second paragraph on Access denied when the refused resource belongs to a public workspace in one of the caller's organizations (w3/158)",
  },
  "common.accessDeniedJoinPrivate": {
    message:
      "Sie gehört zu {workspace}, einem privaten Arbeitsbereich in {organization}. Bitten Sie einen Administrator um eine Einladung.",
    description:
      "Second paragraph on Access denied when the refused resource belongs to an invite-only workspace in one of the caller's organizations (w3/158)",
  },
  "common.accessDeniedJoinWorkspace": {
    message: "Arbeitsbereich beitreten",
    description:
      "Primary button on Access denied that joins the public org workspace holding the refused resource (w3/158)",
  },
  "common.accessDeniedJoinError": {
    message:
      "Sie konnten diesem Arbeitsbereich nicht hinzugefügt werden. Erneut versuchen?",
    description:
      "Error toast when Join workspace from Access denied fails (w3/158)",
  },
  "common.resourceLoadFailedTitle": {
    message: "Ein Fehler ist aufgetreten",
    description: "Title of a resource page whose read failed (w3/m706)",
  },
  "common.resourceLoadFailedBody": {
    message: "{id} konnte nicht geladen werden.",
    description:
      "Body of a resource page whose read failed; {id} is the id (w3/m706)",
  },
  "common.copyId": {
    message: "ID kopieren",
    description:
      "Accessible name of the copy button beside an id in a resource state (w3/m706)",
  },
  "common.copyIdError": {
    message: "Die ID konnte nicht kopiert werden",
    description:
      "Toast when copying an id from a resource state fails (w3/m706)",
  },
  "common.resourceErrorBody": {
    message:
      "Die Ressource konnte nicht geladen werden. Prüfe die API und versuche es erneut.",
    description:
      "Body text of a detail page's inline error state when the resource query failed",
  },
  "common.sessionExpiredTitle": {
    message: "Deine Sitzung ist abgelaufen",
    description:
      "Heading of the inline state shown when a resource query fails with a 401 (expired session)",
  },
  "common.sessionExpiredBody": {
    message:
      "Melde dich erneut an, um weiterzumachen — du kommst direkt zu dieser Seite zurück.",
    description:
      "Body text of the expired-session inline state, reassuring the user their place is preserved",
  },
  "common.signIn": {
    message: "Anmelden",
    description:
      "Button label that sends an expired session back to the login page",
  },
  "common.colActions": {
    message: "Aktionen",
    description:
      "Screen-reader-only header for a table's trailing row-actions column",
  },
  "common.justNow": {
    message: "gerade eben",
    description:
      'Elapsed-time text for an instant under a minute old ("Deployed just now")',
  },
  "common.timeLocal": {
    message: "Lokal",
    description:
      "Timestamp tooltip: label of the row showing the instant in the viewer's local timezone",
  },
  "common.timeUtc": {
    message: "UTC",
    description:
      "Timestamp tooltip: label of the row showing the instant in UTC",
  },
  "common.timeUnix": {
    message: "Zeitstempel",
    description:
      "Timestamp tooltip: label of the row showing the instant as Unix milliseconds",
  },
  "common.timeFromPrevious": {
    message: "Seit der vorigen Zeile",
    description:
      "Timestamp tooltip (w4/716): label of a log line's row showing the time since the line before it, Render's 'From previous'",
  },
  "common.timeFromStart": {
    message: "Seit dem Start",
    description:
      "Timestamp tooltip (w4/716): label of a deploy log line's row showing the time since the deploy began, Render's 'From start'",
  },
  "common.timeRowLabel": {
    message: "{label}:",
    description:
      "Timestamp tooltip (w4/716): a row's label followed by Render's colon; {label} is the zone ('PST'), UTC, Timestamp, From previous or From start",
  },
  "common.timeCopied": {
    message: "Kopiert!",
    description:
      "Timestamp tooltip (w4/716): toast after a row's copy button copied its value, Render's 'Copied!'",
  },
  "common.timeCopyFailed": {
    message: "Zeit konnte nicht kopiert werden",
    description:
      "Timestamp tooltip (w4/716): toast when the clipboard refused a row's value",
  },
  "common.ipAllowListProxiedTitle_one": {
    message:
      "Die Allowlist kann Clients auf {count} benutzerdefinierten Domain nicht sehen",
    description:
      "Title of the warning shown under an inbound IP allowlist when one of the custom domains it covers is proxied by Cloudflare (w1/m171)",
  },
  "common.ipAllowListProxiedTitle_other": {
    message:
      "Die Allowlist kann Clients auf {count} benutzerdefinierten Domains nicht sehen",
    description:
      "Title of the warning shown under an inbound IP allowlist when several custom domains it covers are proxied by Cloudflare (w1/m171)",
  },
  "common.ipAllowListProxiedBody_one": {
    message:
      "Diese Domain läuft über den Cloudflare-Proxy, daher gleicht die Allowlist dort die Adresse von Cloudflare ab, nicht die des Besuchers. Die Liste ist gespeichert, blockiert auf dieser Domain aber Besucher, die du zulassen wolltest:",
    description:
      "Body of the Cloudflare-proxied allowlist warning, followed by the one proxied hostname (w1/m171)",
  },
  "common.ipAllowListProxiedBody_other": {
    message:
      "Diese Domains laufen über den Cloudflare-Proxy, daher gleicht die Allowlist dort die Adresse von Cloudflare ab, nicht die des Besuchers. Die Liste ist gespeichert, blockiert auf diesen Domains aber Besucher, die du zulassen wolltest:",
    description:
      "Body of the Cloudflare-proxied allowlist warning, followed by the list of proxied hostnames (w1/m171)",
  },
  "common.ipAllowListProxiedFix": {
    message:
      "Um echte Client-Adressen zu filtern, stelle den DNS-Eintrag in Cloudflare auf „Nur DNS“ (graue Wolke).",
    description:
      "How to fix the Cloudflare-proxied allowlist warning: switch the record from proxied (orange cloud) to DNS only (w1/m171)",
  },
  "common.ipAllowListUseMyIp": {
    message: "Meine IP-Adresse verwenden",
    description:
      "Inline button inside an inbound IP rules editor's add CIDR field that fills in the viewer's own IPv4 address as /32 (Render's, w4/759)",
  },
  "common.inboundIpAllowedRanges_one": {
    message: "IP-Bereich ist von außerhalb deines privaten Netzwerks erlaubt.",
    description:
      "Status line of a Networking panel after a count badge (Render's, w4/m710): how many IPv4 ranges every level of inbound IP rules (workspace, environment, the resource's own) allows together",
  },
  "common.inboundIpAllowedRanges_other": {
    message:
      "IP-Bereiche sind von außerhalb deines privaten Netzwerks erlaubt.",
    description:
      "Status line of a Networking panel after a count badge (Render's, w4/m710): how many IPv4 ranges every level of inbound IP rules (workspace, environment, the resource's own) allows together",
  },
  "common.inboundIpValidateLabel": {
    message: "IP-Adresse prüfen",
    description:
      "Label of the Networking panel's address check field (Render's Validate IP address, w4/m710)",
  },
  "common.inboundIpCheckEmpty": {
    message: "Gib eine IP-Adresse ein",
    description:
      "Validate IP address field, nothing typed yet (Render's tooltip, w4/m710)",
  },
  "common.inboundIpCheckInvalid": {
    message: "Diese IP-Adresse ist ungültig",
    description:
      "Validate IP address field: the text is not an IPv4 address (Render's, w4/m710)",
  },
  "common.inboundIpCheckAllowed": {
    message: "Zugriff von dieser IP-Adresse ist erlaubt",
    description:
      "Validate IP address field: every level of inbound IP rules admits the address (Render's, w4/m710)",
  },
  "common.inboundIpRefusedWorkspace": {
    message:
      "Zugriff von dieser IP-Adresse ist laut den eingehenden IP-Regeln deines Workspace nicht erlaubt.",
    description:
      "Validate IP address field: the workspace's inbound IP rules refuse the address (Render's, w4/m710)",
  },
  "common.inboundIpRefusedEnvironment": {
    message:
      "Zugriff von dieser IP-Adresse ist laut den eingehenden IP-Regeln deiner Umgebung nicht erlaubt.",
    description:
      "Validate IP address field: the environment's inbound IP rules refuse the address (Render's, w4/m710)",
  },
  "common.inboundIpRefusedOwn": {
    message:
      "Zugriff von dieser IP-Adresse ist laut den eingehenden IP-Regeln deines {type} nicht erlaubt.",
    description:
      "Validate IP address field: the resource's own (unsaved) inbound IP rules refuse the address; {type} is its type, e.g. Web Service, PostgreSQL, Key Value, Environment (Render's, w4/m710)",
  },
  "common.inboundIpAffectedBy": {
    message: "Betroffen von:",
    description:
      "Label before the breadcrumb of a higher level of inbound IP rules that also applies to this resource (Render's 'Affected by:', w4/m710)",
  },
  "common.inboundIpLevelWorkspace": {
    message: "Workspace",
    description:
      "Breadcrumb item naming the workspace level of inbound IP rules (Render's, w4/m710)",
  },
  "common.inboundIpLevelEnvironment": {
    message: "Umgebung",
    description:
      "Breadcrumb item naming the environment level of inbound IP rules, and an environment's type in the own-rules heading and refusal (Render's, w4/m710)",
  },
  "common.inboundIpViewRules": {
    message: "Regeln ansehen",
    description:
      "Link, opening in a new tab, to where a higher level of inbound IP rules is edited (Render's View rules, w4/m710)",
  },
  "common.inboundIpSource": {
    message: "Quelle",
    description:
      "Column header of a read-only inbound IP rules table: the CIDR range (Render's Source, w4/m710)",
  },
  "common.inboundIpDescription": {
    message: "Beschreibung",
    description:
      "Column header of a read-only inbound IP rules table: the rule's description (Render's, w4/m710)",
  },
  "common.inboundIpBlockedWorkspace": {
    message:
      "Die eingehenden IP-Regeln des Workspace blockieren den gesamten Internet-Traffic.",
    description:
      "Warning in place of the table when the workspace has no inbound IP rule (Render's, w4/m710)",
  },
  "common.inboundIpBlockedEnvironment": {
    message:
      "Die eingehenden IP-Regeln der Umgebung blockieren den gesamten Internet-Traffic.",
    description:
      "Warning in place of the table when the environment has no inbound IP rule (Render's, w4/m710)",
  },
  "common.inboundIpOwnRules": {
    message: "Eingehende IP-Regeln: {type}",
    description:
      "Heading above a resource's own editable inbound IP rules; {type} is its type, e.g. Web Service, PostgreSQL, Key Value, Environment (Render's, w4/m710)",
  },
  "common.inboundIpTypePostgres": {
    message: "PostgreSQL",
    description:
      "A Postgres database's type as the inbound IP rules heading and refusal name it (Render's userFacingType, w4/m710)",
  },
  "common.inboundIpLoadError": {
    message:
      "Die ebenfalls geltenden eingehenden IP-Regeln von Workspace und Umgebung konnten nicht geladen werden. Lade die Seite neu und versuche es noch einmal.",
    description:
      "Shown in place of the workspace and environment inbound IP rules when one of them could not be read (w4/m710)",
  },
  "common.relativeAgeNow": {
    message: "jetzt",
    description: "Compact relative age under one minute (w4/m188)",
  },
  "common.relativeAgeMinutes": {
    message: "{n} Min.",
    description: "Compact relative age in whole minutes, e.g. 4m (w4/m188)",
  },
  "common.relativeAgeHours": {
    message: "{n} Std.",
    description: "Compact relative age in whole hours, e.g. 3h (w4/m188)",
  },
  "common.relativeAgeDays": {
    message: "{n} T.",
    description: "Compact relative age in whole days, e.g. 5d (w4/m188)",
  },
  "common.relativeAgeMonths": {
    message: "{n} Mon.",
    description: "Compact relative age in 30-day months, e.g. 2mo (w4/m188)",
  },
  "common.relativeAgeYears": {
    message: "{n} J.",
    description: "Compact relative age in 365-day years, e.g. 1y (w4/m188)",
  },
  "common.relativeUntilNow": {
    message: "jetzt",
    description:
      "Countdown to a future instant less than one minute away (w4/m188)",
  },
  "common.relativeUntilMinutes": {
    message: "in {n} Min.",
    description: "Compact countdown in whole minutes, e.g. in 5m (w4/m188)",
  },
  "common.relativeUntilHours": {
    message: "in {n} Std.",
    description: "Compact countdown in whole hours, e.g. in 3h (w4/m188)",
  },
  "common.relativeUntilDays": {
    message: "in {n} T.",
    description: "Compact countdown in whole days, e.g. in 83d (w4/m188)",
  },
  "common.openBilling": {
    message: "Abrechnung öffnen",
    description:
      "Link from a plan notice (a Pro-and-higher feature on Hobby) to the Billing page (w8/m138)",
  },
  "common.billingSettlingTitle": {
    message: "Abschließende Nutzung wird abgerechnet…",
    description:
      "Title while a deletion waits for the workspace's final usage to be charged (BILLING_SETTLING); retried automatically",
  },
  "common.billingSettlingDescription": {
    message:
      "bex rechnet zuerst die abschließende Nutzung ab. Das kann ein oder zwei Minuten dauern; es wird automatisch erneut versucht, lass diese Seite also geöffnet.",
    description:
      "Body while a deletion, or the removal of the workspace's card, waits for the final usage to be charged (BILLING_SETTLING)",
  },
  "common.billingSettlingTimeout": {
    message:
      "Die abschließende Nutzung wird noch verarbeitet. Versuche es in einigen Minuten erneut.",
    description:
      "Error after BILLING_SETTLING retries ran out (about three minutes)",
  },
  "common.balanceDueTitle": {
    message: "Offener Betrag",
    description:
      "Title of the alert when a deletion is refused because the workspace has an unpaid balance (BILLING_BALANCE_DUE)",
  },
  "common.balanceDueAmount": {
    message:
      "Dieser Workspace hat einen offenen Betrag von {amount}. Bezahle die Rechnung und versuche es dann erneut.",
    description:
      "Balance-due refusal of a workspace's deletion, or of removing its card, with the amount",
  },
  "common.balanceDue": {
    message:
      "Dieser Workspace hat einen offenen Betrag. Bezahle die Rechnung und versuche es dann erneut.",
    description:
      "Balance-due refusal of a workspace's deletion, or of removing its card, without an amount",
  },
  "common.balanceDueNamedAmount": {
    message:
      "Der Workspace {name} hat einen offenen Betrag von {amount}. Bezahle die Rechnung und lösche dann dein Konto erneut.",
    description:
      "Account-deletion refusal naming the workspace with the unpaid balance and its amount",
  },
  "common.balanceDueNamed": {
    message:
      "Der Workspace {name} hat einen offenen Betrag. Bezahle die Rechnung und lösche dann dein Konto erneut.",
    description:
      "Account-deletion refusal naming the workspace with the unpaid balance",
  },
  "common.balanceDuePay": {
    message: "Rechnung bezahlen",
    description: "Link to Stripe's hosted invoice page, opens in a new tab",
  },
  "common.dataCenterLabel": {
    message: "Rechenzentrum",
    description:
      "Label of the row or column naming the data center a resource runs in, where Render shows its Region (w10/m1021, ADR128)",
  },
  "common.dataCenterFsn1": {
    message: "Falkenstein, Deutschland",
    description:
      "Display name of bex's data center `fsn1` (Hetzner, Falkenstein, Germany), shown where a resource's data center is read (w10/m1021, ADR128)",
  },
  "common.dataCenterCreateDescription": {
    message:
      "Jede bex-Ressource läuft hier. Eine Region aus einem Blueprint, der API oder der CLI wird akzeptiert und diesem Rechenzentrum zugeordnet.",
    description:
      "Description of the create pages' Data center row, which states where the new resource will run; they offer no region (w10/m1021, ADR128)",
  },
  "common.createOptional": {
    message: "Optional",
    description:
      "Mark beside a create-page row label whose field may be left blank (Render's 'Optional')",
  },
  "common.createAdvanced": {
    message: "Erweitert",
    description: "Heading of the collapsed Advanced card on a create page",
  },
  "common.planListShowAll": {
    message: "Alle Pläne anzeigen",
    description: "Button under a create page's plan list that shows every plan",
  },
  "common.planListShowFewer": {
    message: "Weniger Pläne anzeigen",
    description:
      "Button under an expanded plan list that folds it back to the first plans",
  },
  "common.createBlockedName": {
    message: "Geben Sie einen Namen ein, um fortzufahren.",
    description:
      "Create page action bar: why Submit is held while the name is empty or invalid",
  },
  "common.createBlockedFields": {
    message:
      "Füllen Sie die Felder oben aus oder korrigieren Sie sie, um fortzufahren.",
    description:
      "Create page action bar: why Submit is held while a field is missing or invalid",
  },
  "common.createTypePostgres": {
    message: "Postgres",
    description:
      "Postgres in the New menu and a create page's type switcher (Render's product name)",
  },
  "common.createTypeSwitcher": {
    message: "{type}: Servicetyp wählen",
    description:
      "Accessible name of the breadcrumb menu that switches a create page to another resource type ({type} = the current page's heading)",
  },
  "common.createTypeProject": {
    message: "Projekt",
    description: "Project in the New menu (Render's bare 'Project')",
  },
  "common.createTypeBlueprint": {
    message: "Blueprint",
    description: "Blueprint in the New menu (Render's bare 'Blueprint')",
  },
  "common.createTypeBuildSource": {
    message: "Build-Quelle",
    description: "Build Source in the New menu",
  },
  "common.createTypeSandboxGroup": {
    message: "Sandbox-Gruppe",
    description:
      "Sandbox Group in the New menu (Render's bare 'Sandbox Group')",
  },
  "common.createTypeWebhook": {
    message: "Webhook",
    description:
      "Webhook in the New menu (bex's own create, after Render's entries)",
  },
  "common.createBlockedNameTaken": {
    message: "Wählen Sie einen noch nicht verwendeten Namen, um fortzufahren.",
    description:
      "Create page action bar: why Submit is held while the name is already in use",
  },
  "common.createRequired": {
    message: "Erforderlich",
    description:
      "Mark beside a create-page row label whose field must be filled before Submit",
  },
  "common.createBlockedLoadingPlans": {
    message: "Pläne werden geladen …",
    description:
      "Create page action bar: Submit waits only for the plan catalog to load (not the user's fault)",
  },
  "common.datastoreServiceId": {
    message: "Service-ID:",
    description:
      "A Postgres's or Key Value's header metadata label for its immutable resource id (Render's Service ID row, w3/133)",
  },
  "common.datastoreCopyServiceId": {
    message: "Service-ID kopieren",
    description:
      "Accessible label for a Postgres's or Key Value's header Service ID copy button (w3/133)",
  },
  "common.datastoreUpgradeInstance": {
    message: "Instanz upgraden",
    description:
      "Free-plan highlight link beside the plan badge in a Postgres's or Key Value's header (Render's Upgrade your instance, w3/133)",
  },
  "common.datastoreViewDocs": {
    message: "Doku ansehen",
    description:
      "A Postgres's or Key Value's header link to bex's docs for it, opening in a new tab (Render's View docs, w3/m675)",
  },
  "common.datastoreConnect": {
    message: "Verbinden",
    description:
      "A Postgres's or Key Value's header button opening its connection strings (Render's Connect, w3/m675)",
  },
  "common.datastoreConnectInternal": {
    message: "Intern",
    description:
      "Connect menu tab: the private-network URL (Render's Internal tab)",
  },
  "common.datastoreConnectExternal": {
    message: "Extern",
    description:
      "Connect menu tab: the public URL and the CLI command (Render's External tab)",
  },
  "common.datastoreConnectInternalBody": {
    message:
      "Alle deine bex-Services in diesem Workspace können über ihr privates Netzwerk {link}, außer eine Umgebung blockiert den Datenverkehr über ihre Grenze.",
    description:
      "Connect menu's Internal line: Render's line with bex's network scope in place of 'in the same region' (one private network per workspace; an environment that blocks traffic across its boundary is its own, ADR128 D5, w10/064); {link} is common.datastoreConnectInternalLink, linking the docs",
  },
  "common.datastoreConnectInternalLink": {
    message: "intern kommunizieren",
    description: "Linked words inside common.datastoreConnectInternalBody",
  },
  "common.datastoreConnectExternalBody": {
    message: "Verbinde dich von {link} von bex.",
    description:
      "Connect menu's External line once an IP rule admits traffic; {link} is common.datastoreConnectExternalLink, linking the docs",
  },
  "common.datastoreConnectExternalLink": {
    message: "Services außerhalb",
    description: "Linked words inside common.datastoreConnectExternalBody",
  },
  "common.datastoreConnectExternalClosed": {
    message:
      "Externer Traffic ist nicht erlaubt. Füge im Abschnitt {link} IP-Adressen hinzu.",
    description:
      "Connect menu's External tab while no IP rule admits traffic (Render's note); {link} is the Info card holding the IP rules, named as that card is",
  },
  "common.datastoreConnectCliBody": {
    message: "Verbinde dich mit der {link}",
    description:
      "Connect menu's line above the CLI command; {link} is common.datastoreConnectCliLink, linking the CLI docs",
  },
  "common.datastoreConnectCliLink": {
    message: "bex-CLI",
    description:
      "Linked words inside common.datastoreConnectCliBody: the bex command-line tool",
  },
  "common.datastoreConnectRetry": {
    message: "Laden fehlgeschlagen. Erneut versuchen?",
    description:
      "Accessible name and tooltip of the retry button on a Connect menu value that failed to load",
  },
  "common.unsavedChangesTitle": {
    message: "Nicht gespeicherte Änderungen verwerfen?",
    description:
      "Title of the dialog that holds a navigation away from an edited, unsaved settings row (Render's Discard unsaved changes?, w3/118)",
  },
  "common.unsavedChangesBody": {
    message:
      "Du hast {fields} bearbeitet, die Änderungen aber nicht gespeichert. Wenn du die Seite jetzt verlässt, gehen deine Änderungen verloren.",
    description:
      "That dialog's sentence; {fields} is common.unsavedChangesFields, in bold, naming the edited rows",
  },
  "common.unsavedChangesFields_one": {
    message: "das Feld {list}",
    description:
      'The edited rows that dialog names, in bold; {list} is their labels joined as the language joins a list (Render: "the A field", "the A and B fields", "the A, B, and C fields")',
  },
  "common.unsavedChangesFields_other": {
    message: "die Felder {list}",
    description:
      'The edited rows that dialog names, in bold; {list} is their labels joined as the language joins a list (Render: "the A field", "the A and B fields", "the A, B, and C fields")',
  },
  "common.unsavedChangesKeepEditing": {
    message: "Weiter bearbeiten",
    description:
      "That dialog's button that stays on the page and focuses the first edited field",
  },
  "common.unsavedChangesDiscard": {
    message: "Verwerfen",
    description:
      "That dialog's destructive button that leaves the page and drops the edits",
  },
  "common.betaBadge": {
    message: "Beta",
    description:
      "Badge beside Sandbox Group in the New menus and the service-type chooser (Render's Beta badge, w1/m684)",
  },
  "common.paginationPageSize": {
    message: "Einträge pro Seite",
    description:
      "Accessible name of a paged table's page-size select (Render's PaginationBar label, w4/m989)",
  },
  "common.paginationPerPage": {
    message: "{size} pro Seite",
    description:
      "A page-size option in a paged table's bar; size is 25, 50 or 100 (Render's words, w4/m989)",
  },
  "common.paginationRange": {
    message: "{start} – {end} von {total} Einträgen",
    description:
      "A paged table's bar: the rows shown and the total, e.g. 1 – 25 of 100 items (Render's words, w4/m989)",
  },
  "common.paginationCurrentPage": {
    message: "Aktuelle Seite",
    description:
      "Accessible name of a paged table's page select (Render's PaginationBar label, w4/m989)",
  },
  "common.paginationPage": {
    message: "Seite {page}",
    description:
      "A page option in a paged table's page select; page counts from 1 (Render's words, w4/m989)",
  },
  "common.paginationPrevious": {
    message: "Vorherige Seite",
    description:
      "Accessible name of a paged table's previous-page button (Render's words, w4/m989)",
  },
  "common.paginationNext": {
    message: "Nächste Seite",
    description:
      "Accessible name of a paged table's next-page button (Render's words, w4/m989)",
  },
  "common.emailChipRemove": {
    message: "{email} entfernen",
    description:
      "Accessible name of an address chip's remove button in a multi-email field",
  },
  "common.emailChipInvalid": {
    message: "(keine gültige E-Mail-Adresse)",
    description:
      "Screen-reader note after an address chip whose address is malformed",
  },
  "common.contactSupport": {
    message: "wende dich an den Support",
    description:
      "Link text for {support} inside a sentence: opens bex's support contact, as Render links its own on every 'contact support' line (w2/m1124)",
  },
  "common.contactSupportSentence": {
    message: "Wende dich an den Support",
    description:
      "Link text for {support} where a message opens a sentence with it (w2/m1124); the same words as common.contactSupport in a language without case",
  },
  "common.meteringSourceStorage": {
    message: "Datastore-Speicher",
    description:
      "A metering source in the usage and bandwidth caveats: the storage of Postgres and Key Value instances (w42-routine/006)",
  },
  "common.meteringSourcePostgres": {
    message: "Postgres-Bandbreite",
    description:
      "A metering source in the usage and bandwidth caveats: Postgres instances' outbound bandwidth (w42-routine/006)",
  },
  "common.meteringSourceKeyValue": {
    message: "Key-Value-Bandbreite",
    description:
      "A metering source in the usage and bandwidth caveats: Key Value instances' outbound bandwidth (w42-routine/006)",
  },
  "common.meteringSourceOther": {
    message: "Sonstige Quellen",
    description:
      "Stands in the usage and bandwidth caveats for metering sources this dashboard has no name for, and for the rest of a long list (w42-routine/006)",
  },
};

export default deCommon;
